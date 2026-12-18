package genrust

import (
	"strings"
	"testing"
)

const rustSerdeOmissionsFixture = `namespace app;

enum Level {
  LOW,
  HIGH,
}

model Sample {
  text: string;
  flag: boolean;
  count: int32;
  small: int64;
  @encode(string)
  big: int64;
  ratio: float64;
  rate: float32;
  ucount: uint32;
  usmall: uint64;
  @encode(string)
  ubig: uint64;
  data: bytes;
  @Onkt.encode("hex")
  hex: bytes;
  tags: string[];
  maybe_tags?: string[];
  maybe?: string;
  maybe_count?: int32;
  by_name: Record<string>;
  level: Level;
}
`

const rustSerdeOmissionsMain = `
mod generated;

use generated::types::{Level, Sample};

fn main() {
    let default = serde_json::to_value(Sample::default()).unwrap();
    assert_eq!(default, serde_json::json!({"big": "0", "ubig": "0", "level": "LOW"}));
    let decoded: Sample = serde_json::from_value(default).unwrap();
    assert_eq!(decoded, Sample::default());

    let set = Sample {
        text: "t".into(),
        flag: true,
        count: 1,
        small: 2,
        big: 3,
        ratio: 1.5,
        rate: 0.5,
        ucount: 4,
        usmall: 5,
        ubig: 6,
        data: vec![1],
        hex: vec![2],
        tags: vec!["a".into()],
        maybe_tags: vec!["b".into()],
        maybe: Some("m".into()),
        maybe_count: Some(7),
        by_name: std::collections::HashMap::from([("k".into(), "v".into())]),
        level: Level::High,
    };
    let wire = serde_json::to_value(&set).unwrap();
    assert_eq!(wire, serde_json::json!({
        "text": "t", "flag": true, "count": 1, "small": 2, "big": "3", "ratio": 1.5,
        "rate": 0.5, "ucount": 4, "usmall": 5, "ubig": "6", "data": "AQ==", "hex": "02",
        "tags": ["a"], "maybe_tags": ["b"], "maybe": "m", "maybe_count": 7,
        "by_name": {"k": "v"}, "level": "HIGH"
    }));
    let back: Sample = serde_json::from_value(wire).unwrap();
    assert_eq!(back, set);
    println!("OK");
}
`

func serdeAttributeForField(t *testing.T, source, field string) string {
	t.Helper()
	lines := strings.Split(source, "\n")
	for i := 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "pub "+field+":") {
			attr := strings.TrimSpace(lines[i-1])
			if !strings.HasPrefix(attr, "#[serde(") {
				t.Fatalf("field %s has no serde attribute before %q", field, lines[i])
			}
			return attr
		}
	}
	t.Fatalf("field %s not found in generated types:\n%s", field, source)
	return ""
}

func TestGenerateRustSerdeOmissions(t *testing.T) {
	text := string(GenerateTypes(compileRustSchema(t, rustSerdeOmissionsFixture)))
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#[serde(") && strings.Count(line, "skip_serializing_if") > 1 {
			t.Fatalf("duplicate skip_serializing_if in %q:\n%s", line, text)
		}
	}
	for field, want := range map[string]string{
		"text":       `#[serde(default, rename = "text", skip_serializing_if = "String::is_empty")]`,
		"flag":       `#[serde(default, rename = "flag", skip_serializing_if = "__onk_is_false")]`,
		"count":      `#[serde(default, rename = "count", skip_serializing_if = "__onk_is_zero_i32")]`,
		"small":      `#[serde(default, rename = "small", skip_serializing_if = "__onk_is_zero_i64")]`,
		"big":        `#[serde(default, rename = "big", with = "serde_i64_string")]`,
		"ratio":      `#[serde(default, rename = "ratio", skip_serializing_if = "__onk_is_zero_f64")]`,
		"rate":       `#[serde(default, rename = "rate", skip_serializing_if = "__onk_is_zero_f32")]`,
		"ucount":     `#[serde(default, rename = "ucount", skip_serializing_if = "__onk_is_zero_u32")]`,
		"usmall":     `#[serde(default, rename = "usmall", skip_serializing_if = "__onk_is_zero_u64")]`,
		"ubig":       `#[serde(default, rename = "ubig", with = "serde_u64_string")]`,
		"data":       `#[serde(default, rename = "data", with = "serde_bytes_base64", skip_serializing_if = "Vec::is_empty")]`,
		"hex":        `#[serde(default, rename = "hex", with = "serde_bytes_hex", skip_serializing_if = "Vec::is_empty")]`,
		"tags":       `#[serde(default, rename = "tags", skip_serializing_if = "Vec::is_empty")]`,
		"maybe_tags": `#[serde(default, rename = "maybe_tags", skip_serializing_if = "Vec::is_empty")]`,
		"maybe":      `#[serde(default, rename = "maybe", skip_serializing_if = "Option::is_none")]`,
		"level":      `#[serde(default, rename = "level")]`,
	} {
		if got := serdeAttributeForField(t, text, field); got != want {
			t.Errorf("field %s attribute = %q, want %q", field, got, want)
		}
	}
	for _, want := range []string{
		"fn __onk_is_false(value: &bool) -> bool {\n    !*value\n}",
		"fn __onk_is_zero_i32(value: &i32) -> bool {\n    *value == 0 as i32\n}",
		"fn __onk_is_zero_i64(value: &i64) -> bool {\n    *value == 0 as i64\n}",
		"fn __onk_is_zero_u32(value: &u32) -> bool {\n    *value == 0 as u32\n}",
		"fn __onk_is_zero_u64(value: &u64) -> bool {\n    *value == 0 as u64\n}",
		"fn __onk_is_zero_f32(value: &f32) -> bool {\n    *value == 0 as f32\n}",
		"fn __onk_is_zero_f64(value: &f64) -> bool {\n    *value == 0 as f64\n}",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated Rust types missing helper %q:\n%s", want, text)
		}
	}
	for _, unused := range []string{"__onk_is_zero_i8", "__onk_is_zero_u16", "__onk_is_zero_usize", "__onk_is_zero_isize"} {
		if strings.Contains(text, unused) {
			t.Errorf("generated Rust types emitted unused helper %q:\n%s", unused, text)
		}
	}
}

func TestGeneratedRustSerdeOmissionsMatchGoWire(t *testing.T) {
	t.Parallel()
	runRustWSCrate(t, rustSerdeOmissionsFixture, "onekit-rust-serde-omissions", rustSerdeOmissionsMain, true)
}

const rustVecValidationFixture = `namespace app;

model Entry {
  name: string;
}

model Collection {
  @minItems(1)
  @maxItems(2)
  tags?: string[];
  @Onkt.required
  items: Entry[];
  @Onkt.required
  optional_items?: Entry[];
}

interface Collections {
  @post
  @route("/collections")
  create(...Collection): Collection;
}
`

const rustVecValidationMain = `
mod generated;

use generated::types::{Collection, Entry};

fn entry(name: &str) -> Entry {
    Entry { name: name.into() }
}

fn main() {
    let valid = Collection {
        tags: vec!["a".into()],
        items: vec![entry("i")],
        optional_items: vec![entry("o")],
    };
    assert!(valid.validate().is_ok());

    let no_tags = Collection { tags: vec![], ..valid.clone() };
    let error = no_tags.validate().unwrap_err();
    assert_eq!(error.field, "tags");
    assert_eq!(error.message, "has too few items");

    let too_many_tags = Collection { tags: vec!["a".into(), "b".into(), "c".into()], ..valid.clone() };
    let error = too_many_tags.validate().unwrap_err();
    assert_eq!(error.field, "tags");
    assert_eq!(error.message, "has too many items");

    let missing_items = Collection { items: vec![], ..valid.clone() };
    let error = missing_items.validate().unwrap_err();
    assert_eq!(error.field, "items");
    assert_eq!(error.message, "is required");

    let missing_optional_items = Collection { optional_items: vec![], ..valid.clone() };
    let error = missing_optional_items.validate().unwrap_err();
    assert_eq!(error.field, "optional_items");
    assert_eq!(error.message, "is required");

    println!("OK");
}
`

func TestGenerateRustVecValidationUsesSliceChecks(t *testing.T) {
	text := string(GenerateTypes(compileRustSchema(t, rustVecValidationFixture)))
	for _, unwanted := range []string{
		"if self.tags.is_none()",
		"if let Some(value) = &self.tags",
		"if self.items.is_none()",
		"if let Some(value) = &self.items",
		"if self.optional_items.is_none()",
		"if let Some(value) = &self.optional_items",
	} {
		if strings.Contains(text, unwanted) {
			t.Errorf("generated validation still uses Option access for a Vec field (%q):\n%s", unwanted, text)
		}
	}
	for _, want := range []string{
		"{ let value = &self.tags;",
		"if self.items.is_empty() {",
		"if self.optional_items.is_empty() {",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated validation missing %q:\n%s", want, text)
		}
	}
	if got := serdeAttributeForField(t, text, "tags"); got != `#[serde(default, rename = "tags", skip_serializing_if = "Vec::is_empty")]` {
		t.Errorf("optional Vec field attribute = %q", got)
	}
}

func TestGeneratedRustVecValidationCompilesAndRuns(t *testing.T) {
	t.Parallel()
	runRustWSCrate(t, rustVecValidationFixture, "onekit-rust-vec-validation", rustVecValidationMain, true)
}

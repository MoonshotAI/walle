package walle

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestCanonicalBatchFractionalBounds(t *testing.T) {
	for _, count := range []int{19, 20, 21, 100, 1000} {
		t.Run(fmt.Sprintf("%d bounds", count), func(t *testing.T) {
			props := SchemaDict{"keep": SchemaDict{Type: Number, Minimum: 1.5}}
			want := SchemaDict{"keep": SchemaDict{Type: Number, Minimum: 1.5}}
			for i := 0; i < count; i++ {
				key := fmt.Sprintf("field%d", i)
				props[key] = SchemaDict{Type: Integer, Minimum: 1.5}
				want[key] = SchemaDict{Type: Integer, Minimum: 2.0}
			}
			schema := Schema{Type: Object, Properties: props, Required: SchemaList{"keep"}}
			got, warning := schema.Canonical()
			parsed, err := ParseSchema(got)
			expected := Schema{Type: Object, Properties: want, Required: SchemaList{"keep"}}
			if err != nil || warning == nil || !reflect.DeepEqual(parsed, expected) {
				t.Fatalf("unexpected result %s, warning %v, parse error %v", got, warning, err)
			}
			if again, err := parsed.Canonical(); err != nil || again != got {
				t.Fatalf("second canonicalization returned %s, %v", again, err)
			}
		})
	}
}

func TestFractionalBoundsRepairedInOnePass(t *testing.T) {
	schema, err := ParseSchema(`{
		"type":"object",
		"properties":{
			"list":{"type":"array","minItems":0.5,"maxItems":3.5,"items":{"type":["integer"],"minimum":-1.5}},
			"label":{"anyOf":[{"type":"string","minLength":1.2,"maxLength":3.9},{"type":"null"}]},
			"empty":{"type":"integer","minimum":1.2,"maximum":1.8}
		},
		"additionalProperties":{"type":"integer","maximum":2.5},
		"default":{"type":"integer","minimum":1.5}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	want, err := ParseSchema(`{
		"type":"object",
		"properties":{
			"list":{"type":"array","minItems":0,"maxItems":3,"items":{"type":["integer"],"minimum":-1}},
			"label":{"anyOf":[{"type":"string","minLength":1,"maxLength":3},{"type":"null"}]},
			"empty":{"type":"integer","minimum":1.2,"maximum":1.8}
		},
		"additionalProperties":{"type":"integer","maximum":2},
		"default":{"type":"integer","minimum":1.5}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	// One validation triggers the repair, the second must succeed.
	validator := newSchemaValidator(WithValidateLevel(ValidateLevelUltra))
	got, warning := validator.CanonicalWithMaxAttempts(schema, 2)
	parsed, err := ParseSchema(got)
	if err != nil || warning == nil || !reflect.DeepEqual(parsed, want) {
		t.Fatalf("unexpected result %s, warning %v, parse error %v", got, warning, err)
	}
}

func TestCanonicalRoundsFractionalBounds(t *testing.T) {
	cases := []struct {
		name, input, want string
		unchanged         bool
	}{
		{name: `integer minimum`, input: `{"type":"integer","minimum":1.5}`, want: `{"type":"integer","minimum":2}`, unchanged: false},
		{name: `integer maximum`, input: `{"type":"integer","maximum":1.5}`, want: `{"type":"integer","maximum":1}`, unchanged: false},
		{name: `negative integer bounds`, input: `{"type":"integer","minimum":-2.5,"maximum":-0.5}`, want: `{"type":"integer","minimum":-2,"maximum":-1}`, unchanged: false},
		{name: `minimum rounds to negative zero`, input: `{"type":"integer","minimum":-0.5,"maximum":2}`, want: `{"type":"integer","minimum":0,"maximum":2}`, unchanged: false},
		{name: `string bounds`, input: `{"type":"string","minLength":1.2,"maxLength":4.8}`, want: `{"type":"string","minLength":1,"maxLength":4}`, unchanged: false},
		{name: `array bounds`, input: `{"type":"array","items":{"type":"string"},"minItems":0.5,"maxItems":3.1}`, want: `{"type":"array","items":{"type":"string"},"minItems":0,"maxItems":3}`, unchanged: false},
		{name: `maximum below one allows empty values`, input: `{"type":"string","maxLength":0.5}`, want: `{"type":"string","maxLength":0}`, unchanged: false},
		{name: `nested property preserves siblings`, input: `{"type":"object","properties":{"count":{"type":"integer","minimum":1.5,"maximum":9.5,"description":"count"},"name":{"type":"string"}},"required":["count"]}`, want: `{"type":"object","properties":{"count":{"type":"integer","minimum":2,"maximum":9,"description":"count"},"name":{"type":"string"}},"required":["count"]}`, unchanged: false},
		{name: `root array items`, input: `{"type":"array","items":{"type":"integer","minimum":1.5}}`, want: `{"type":"array","items":{"type":"integer","minimum":2}}`, unchanged: false},
		{name: `root additional properties`, input: `{"type":"object","additionalProperties":{"type":"string","maxLength":2.5}}`, want: `{"type":"object","additionalProperties":{"type":"string","maxLength":2}}`, unchanged: false},
		{name: `root anyOf`, input: `{"anyOf":[{"type":"integer","minimum":1.5},{"type":"null"}]}`, want: `{"anyOf":[{"type":"integer","minimum":2},{"type":"null"}]}`, unchanged: false},
		{name: `nested anyOf`, input: `{"type":"object","properties":{"a":{"anyOf":[{"type":"integer","maximum":2.5},{"type":"null"}]}}}`, want: `{"type":"object","properties":{"a":{"anyOf":[{"type":"integer","maximum":2},{"type":"null"}]}}}`, unchanged: false},
		{name: `definition`, input: `{"type":"object","properties":{"a":{"$ref":"#/$defs/A"}},"$defs":{"A":{"type":"integer","minimum":1.5}}}`, want: `{"type":"object","properties":{"a":{"$ref":"#/$defs/A"}},"$defs":{"A":{"type":"integer","minimum":2}}}`, unchanged: false},
		{name: `dotted property name`, input: `{"type":"object","properties":{"a.b":{"type":"integer","maximum":2.5}}}`, want: `{"type":"object","properties":{"a.b":{"type":"integer","maximum":2}}}`, unchanged: false},
		{name: `number keeps fractional bounds`, input: `{"type":"number","minimum":-1.5,"maximum":2.5}`, want: `{"type":"number","minimum":-1.5,"maximum":2.5}`, unchanged: true},
		{name: `integral bounds unchanged`, input: `{"type":"integer","minimum":-2,"maximum":2}`, want: `{"type":"integer","minimum":-2,"maximum":2}`, unchanged: true},
		{name: `empty schema`, input: `{}`, want: `{}`, unchanged: true},
		{name: `negative fractional length keeps existing behavior`, input: `{"type":"string","minLength":-1.5}`, want: `{"type":"string","minLength":0}`, unchanged: false},
		{name: `fractional minimum with negative maximum`, input: `{"type":"string","minLength":1.5,"maxLength":-0.5}`, want: `{"type":"string"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schema, err := ParseSchema(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			got, warning := schema.Canonical()
			parsed, err := ParseSchema(got)
			if err != nil {
				t.Fatalf("canonical output is not a schema: %s: %v", got, err)
			}
			want, err := ParseSchema(tc.want)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(parsed, want) {
				t.Errorf("Canonical() = %s, want %s", got, tc.want)
			}
			if tc.unchanged {
				if warning != nil {
					t.Errorf("unexpected warning: %v", warning)
				}
			} else if warning == nil {
				t.Error("expected a warning for the rewritten bound")
			}
			if err := parsed.Validate(WithValidateLevel(ValidateLevelUltra)); err != nil {
				t.Errorf("canonical output is invalid: %v", err)
			}
			again, againWarning := parsed.Canonical()
			if again != got || againWarning != nil {
				t.Errorf("canonicalization is not idempotent: first %s, second %s, warning %v", got, again, againWarning)
			}
		})
	}
}

func TestFractionalBoundsValidationLevels(t *testing.T) {
	for _, input := range []string{
		`{"type":"integer","minimum":1.5}`,
		`{"type":"integer","maximum":1.5}`,
		`{"type":"string","minLength":1.5}`,
		`{"type":"string","maxLength":1.5}`,
		`{"type":"array","items":{"type":"string"},"minItems":1.5}`,
		`{"type":"array","items":{"type":"string"},"maxItems":1.5}`,
	} {
		schema, err := ParseSchema(input)
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(WithValidateLevel(ValidateLevelLite)); err != nil {
			t.Errorf("%s: lite rejected fractional bound: %v", input, err)
		}
		for _, level := range []ValidateLevel{ValidateLevelStrict, ValidateLevelUltra} {
			err := schema.Validate(WithValidateLevel(level))
			e, ok := err.(*SchemaError)
			if !ok || e.Message != "not a valid integer" {
				t.Errorf("%s: want 'not a valid integer', got %v", input, err)
			}
		}
	}
}

func TestCanonicalFractionalBoundsWithNoInteger(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`{"type":"integer","minimum":1.2,"maximum":1.8}`, `{"type":"integer","minimum":1.2,"maximum":1.8}`},
		{`{"type":"string","minLength":1.2,"maxLength":1.8}`, `{"type":"string","minLength":1,"maxLength":1}`},
		{`{"type":"array","items":{"type":"string"},"minItems":1.2,"maxItems":1.8}`, `{"type":"array","items":{"type":"string"},"minItems":1,"maxItems":1}`},
		{`{"type":"object","properties":{"a":{"type":"integer","minimum":1.2,"maximum":1.8},"b":{"type":"string"}}}`,
			`{"type":"object","properties":{"a":{"type":"integer","minimum":1.2,"maximum":1.8},"b":{"type":"string"}}}`},
	} {
		schema, err := ParseSchema(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		got, warning := schema.Canonical()
		parsed, err := ParseSchema(got)
		if err != nil {
			t.Fatal(err)
		}
		want, err := ParseSchema(tc.want)
		if err != nil {
			t.Fatal(err)
		}
		if warning == nil || !reflect.DeepEqual(parsed, want) {
			t.Errorf("%s: Canonical() = %s, warning %v; want %s and a warning", tc.input, got, warning, tc.want)
		}
	}
}

func TestCanonicalExactDecimalBounds(t *testing.T) {
	for _, tc := range []struct {
		input, want string
		warn        bool
	}{
		{`{"type":"integer","minimum":1.0000000000000000001}`, `{"minimum":2,"type":"integer"}`, true},
		{`{"type":"integer","maximum":-1.0000000000000000001}`, `{"maximum":-2,"type":"integer"}`, true},
		{`{"type":"integer","maximum":0.9999999999999999999}`, `{"maximum":0,"type":"integer"}`, true},
		{`{"type":["integer"],"minimum":9007199254740992.1}`, `{"minimum":9007199254740993,"type":["integer"]}`, true},
		{`{"type":"integer","minimum":1e-1000000000}`, `{"minimum":1,"type":"integer"}`, true},
		{`{"type":"integer","maximum":-1e-1000000000}`, `{"maximum":-1,"type":"integer"}`, true},
		{`{"type":"number","minimum":1.0000000000000000001}`, `{"minimum":1.0000000000000000001,"type":"number"}`, false},
		{`{"type":"integer","minimum":9007199254740993}`, `{"minimum":9007199254740993,"type":"integer"}`, false},
		{`{"type":"integer","minimum":10000000000000000001e-19,"maximum":1.0000000000000000002}`, `{"maximum":1.0000000000000000002,"minimum":10000000000000000001e-19,"type":"integer"}`, true},
		{`{"type":"object","properties":{"v":{"$ref":"#/$defs/N","minimum":1.0000000000000000001}},"$defs":{"N":{"type":"integer","minimum":1}}}`, `{"properties":{"v":{"minimum":2,"type":"integer"}},"type":"object"}`, true},
		{`{"type":"integer","anyOf":[{"minimum":1.0000000000000000001},{"maximum":-1.0000000000000000001}]}`, `{"anyOf":[{"minimum":2,"type":"integer"},{"maximum":-2,"type":"integer"}]}`, true},
		{`{"type":"string","maxLength":-0.5}`, `{"maxLength":0,"type":"string"}`, true},
		{`{"type":"string","maxLength":-1.5}`, `{"maxLength":2147483647,"type":"string"}`, true},
		{`{"type":"array","minItems":4294967297.5}`, `{"minItems":4294967297.5,"type":"array"}`, true},
		{`{"type":"string","maxLength":4294967297.0,"minLength":0.9}`, `{"maxLength":4294967297.0,"minLength":0,"type":"string"}`, true},
		{`{"type":"integer","minimum":1.8,"maximum":1.2}`, `{"maximum":1.2,"minimum":1.8,"type":"integer"}`, true},
	} {
		s, err := ParseSchema(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		got, warning := s.Canonical()
		if got != tc.want || (warning != nil) != tc.warn {
			t.Errorf("%s: got %s, warning %v; want %s, warn=%v", tc.input, got, warning, tc.want, tc.warn)
		}
		parsed, err := ParseSchema(got)
		if err != nil {
			t.Fatal(err)
		}
		if again, _ := parsed.Canonical(); again != got {
			t.Errorf("%s: second canonicalization changed %s to %s", tc.input, got, again)
		}
	}
}

func TestValidateBoundsAtFloat64Precision(t *testing.T) {
	const raw = `{"type":"integer","minimum":1.0000000000000000001}`
	for _, input := range []any{raw, Schema{Type: Integer, Minimum: json.Number("1.0000000000000000001")}} {
		for _, level := range []ValidateLevel{ValidateLevelLite, ValidateLevelStrict, ValidateLevelUltra} {
			if err := newSchemaValidator(WithValidateLevel(level)).Validate(input); err != nil {
				t.Fatalf("%s rejected %v: %v", level, input, err)
			}
		}
	}
}

// Both rewrites must choose the tighter effective bound regardless of which
// side of the merge supplied it. Compare JSON text to catch precision loss.
func TestCanonicalMergeEffectiveBounds(t *testing.T) {
	for _, tc := range []struct{ kind, key, a, b, want string }{
		{Array, MaxItems, "1", "-1.5", "1"},
		{Array, MinItems, "1", "4294967296", "1"},
		{String, MaxLength, "1", "-1.5", "1"},
		{String, MinLength, "1", "4294967296", "1"},
		{Array, MaxItems, "1", "-0.5", "0"},
		{String, MinLength, "1", "2.9", "2"},
		{Array, MaxItems, "2", "4294967297", "4294967297"},
		{String, MaxLength, "2", "9007199254740993", "9007199254740993"},
		{Array, MinItems, "1", "-4294967294", "-4294967294"},
		{Integer, Minimum, "1", "1.0000000000000000001", "2"},
		{Integer, Maximum, "1", "0.9999999999999999999", "0"},
		{Number, Minimum, "1", "1.0000000000000000001", "1.0000000000000000001"},
	} {
		t.Run(tc.key+"/"+tc.b, func(t *testing.T) {
			node := func(value string) string {
				return fmt.Sprintf(`{"%s":%s,"type":"%s"}`, tc.key, value, tc.kind)
			}
			for _, pair := range [][2]string{{tc.a, tc.b}, {tc.b, tc.a}} {
				check := func(raw, want string) {
					t.Helper()
					schema, err := ParseSchema(raw)
					if err != nil {
						t.Fatal(err)
					}
					got, warning := schema.Canonical()
					if got != want {
						t.Errorf("%s: got %s (%v), want %s", raw, got, warning, want)
					}
				}
				check(fmt.Sprintf(`{"$defs":{"N":%s},"$ref":"#/$defs/N","%s":%s}`, node(pair[0]), tc.key, pair[1]), node(tc.want))
				check(fmt.Sprintf(`{"%s":%s,"anyOf":[%s]}`, tc.key, pair[1], node(pair[0])), `{"anyOf":[`+node(tc.want)+`]}`)
			}
		})
	}
}

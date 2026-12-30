package walle

import (
	"reflect"
	"testing"
)

func TestCanonicalRoundsFractionalBounds(t *testing.T) {
	cases := []struct {
		name, input, want string
		unchanged         bool
	}{
		{name: `integer minimum`, input: `{"type":"integer","minimum":1.5}`, want: `{"type":"integer","minimum":2}`, unchanged: false},
		{name: `integer maximum`, input: `{"type":"integer","maximum":1.5}`, want: `{"type":"integer","maximum":1}`, unchanged: false},
		{name: `negative integer bounds`, input: `{"type":"integer","minimum":-2.5,"maximum":-0.5}`, want: `{"type":"integer","minimum":-2,"maximum":-1}`, unchanged: false},
		{name: `minimum rounds to negative zero`, input: `{"type":"integer","minimum":-0.5,"maximum":2}`, want: `{"type":"integer","minimum":0,"maximum":2}`, unchanged: false},
		{name: `string bounds`, input: `{"type":"string","minLength":1.2,"maxLength":4.8}`, want: `{"type":"string","minLength":2,"maxLength":4}`, unchanged: false},
		{name: `array bounds`, input: `{"type":"array","items":{"type":"string"},"minItems":0.5,"maxItems":3.1}`, want: `{"type":"array","items":{"type":"string"},"minItems":1,"maxItems":3}`, unchanged: false},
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
		{`{"type":"integer","minimum":1.2,"maximum":1.8}`, `{}`},
		{`{"type":"string","minLength":1.2,"maxLength":1.8}`, `{}`},
		{`{"type":"array","items":{"type":"string"},"minItems":1.2,"maxItems":1.8}`, `{}`},
		{`{"type":"object","properties":{"a":{"type":"integer","minimum":1.2,"maximum":1.8},"b":{"type":"string"}}}`,
			`{"type":"object","properties":{"a":{},"b":{"type":"string"}}}`},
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

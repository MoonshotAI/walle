package walle

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const validatorJSONLMaxLine = 1024 * 1024

func newJSONLScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), validatorJSONLMaxLine)
	return sc
}

func jsonlScanErr(testName, file string, err error) string {
	if errors.Is(err, bufio.ErrTooLong) {
		return fmt.Sprintf("%s: %s: line longer than %d bytes; split the line or increase validatorJSONLMaxLine",
			testName, file, validatorJSONLMaxLine)
	}
	return fmt.Sprintf("%s: read %s: %v", testName, file, err)
}

func loadValidatorCasePair(t *testing.T, testName string) (
	valid []string,
	invalid []struct {
		schema         string
		expectedErr    string
		isUnmarshalErr bool
	},
) {
	t.Helper()
	base := filepath.Join("testdata", "validator_cases", testName)

	vf, err := os.Open(filepath.Join(base, "valid.jsonl"))
	if err != nil {
		t.Fatalf("%s: open valid.jsonl: %v", testName, err)
	}
	defer vf.Close()
	sc := newJSONLScanner(vf)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		valid = append(valid, line)
	}
	if err = sc.Err(); err != nil {
		t.Fatal(jsonlScanErr(testName, "valid.jsonl", err))
	}

	invf, err := os.Open(filepath.Join(base, "invalid.jsonl"))
	if err != nil {
		t.Fatalf("%s: open invalid.jsonl: %v", testName, err)
	}
	defer invf.Close()
	sc2 := newJSONLScanner(invf)
	for sc2.Scan() {
		line := strings.TrimSpace(sc2.Text())
		if line == "" {
			continue
		}
		var row struct {
			Schema    string `json:"schema"`
			Expect    string `json:"expect"`
			Unmarshal bool   `json:"unmarshal"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			prefix := line
			if len(prefix) > 200 {
				prefix = prefix[:200]
			}
			t.Fatalf("%s: invalid.jsonl line: %v\n%s", testName, err, prefix)
		}
		invalid = append(invalid, struct {
			schema         string
			expectedErr    string
			isUnmarshalErr bool
		}{row.Schema, row.Expect, row.Unmarshal})
	}
	if err := sc2.Err(); err != nil {
		t.Fatal(jsonlScanErr(testName, "invalid.jsonl", err))
	}
	return valid, invalid
}

// validatorJSONLSuiteDirs matches testdata/validator_cases/<name>/; add a directory and entry here for new suites.
var validatorJSONLSuiteDirs = []string{
	"TestBasicTypes",
	"TestSingleTypeInArray",
	"TestAdditionalProperties",
	"TestRequired",
	"TestKeywordsValidation",
	"TestReferences",
	"TestAnyOf",
	"TestDefs",
	"TestNumberFormat",
	"TestRefInProperties",
	"TestTypeLocation",
	"TestNestedDefsDepth",
	"TestRangeConstraints",
	"TestID",
	"TestDescription",
	"TestEnforcerCases",
}

func TestValidatorJSONLSuites(t *testing.T) {
	for _, dir := range validatorJSONLSuiteDirs {
		t.Run(dir, func(t *testing.T) {
			v, inv := loadValidatorCasePair(t, dir)
			runTestCases(t, v, inv)
		})
	}
}

func TestMaxTotalProperties(t *testing.T) {
	validator := newSchemaValidator()

	// Create a schema with too many properties
	properties1 := make(SchemaDict)
	properties2 := make(SchemaDict)
	for i := 1; i <= 10000; i++ {
		properties1[fmt.Sprintf("%d", i)] = SchemaDict{"type": "string"}
		properties2[fmt.Sprintf("k%d", i)] = SchemaDict{"type": "string"}
	}
	properties2["k10001"] = SchemaDict{"type": "string"}

	// schema1 := SchemaDict{
	// 	"type":       "object",
	// 	"properties": properties1,
	// }
	schema2 := SchemaDict{
		"type":       "object",
		"properties": properties2,
	}

	// TODO: MaxSchemaSize maybe too small
	// if err1 := validator.Validate(schema1); err1 != nil {
	// 	t.Errorf("Valid schema failed: %v", err1)
	// }

	if err2 := validator.Validate(schema2); err2 == nil {
		t.Errorf("schema with too many properties should have failed")
	} else {
		expectedErr1 := "total number of properties keys across all objects exceeds maximum"
		expectedErr2 := "schema exceeds maximum allowed size"
		errMsg := strings.ToLower(err2.Error())
		if !strings.Contains(errMsg, strings.ToLower(expectedErr1)) && !strings.Contains(errMsg, strings.ToLower(expectedErr2)) {
			t.Errorf("Expected error containing '%s' or '%s', got '%s'", expectedErr1, expectedErr2, err2.Error())
		}
	}
}

func TestEnumStringLength(t *testing.T) {
	createEnumJSON := func(prefix string, count int) string {
		var values []string
		for i := 0; i < count; i++ {
			values = append(values, fmt.Sprintf(`"%s%d"`, prefix, i))
		}
		return fmt.Sprintf(`{"type": "string", "enum": [%s]}`, strings.Join(values, ", "))
	}

	createNumericEnumJSON := func(count int) string {
		var values []string
		for i := 0; i < count; i++ {
			values = append(values, fmt.Sprintf("%d", i))
		}
		return fmt.Sprintf(`{"type": "number", "enum": [%s]}`, strings.Join(values, ", "))
	}

	createLargeNumericEnumJSON := func(value float64, count int) string {
		var values []string
		for i := 0; i < count; i++ {
			values = append(values, fmt.Sprintf("%f", value))
		}
		return fmt.Sprintf(`{"type": "number", "enum": [%s]}`, strings.Join(values, ", "))
	}

	createLargeIntegerEnumJSON := func(value int64, count int) string {
		var values []string
		for i := 0; i < count; i++ {
			values = append(values, fmt.Sprintf("%d", value))
		}
		return fmt.Sprintf(`{"type": "integer", "enum": [%s]}`, strings.Join(values, ", "))
	}

	validCases := []string{
		// Less than 250 enum values
		createEnumJSON("long_value_", 249),
		// Exactly 250 enum values
		createEnumJSON("long_value_", 250),
		// More than 250 but short string
		createEnumJSON("s_", 300),
		// Numeric enum values
		createNumericEnumJSON(250),
		// Integer enum values
		createNumericEnumJSON(300),
	}

	invalidCases := []struct {
		schema         string
		expectedErr    string
		isUnmarshalErr bool
	}{
		// More than 250 values and long string
		{
			createEnumJSON("very_loooooooooooong_enum_value_", 1001),
			"enum array cannot have more than 1000 items",
			false,
		},
		// Numeric type but value is too large
		{
			createLargeNumericEnumJSON(123456789010.123456789, 1001),
			"enum array cannot have more than 1000 items",
			false,
		},
		// Integer type but value is too large
		{
			createLargeIntegerEnumJSON((1<<53)-1, 1001),
			"enum array cannot have more than 1000 items",
			false,
		},
	}

	runTestCases(t, validCases, invalidCases)
}

func TestConcurrentValidation(t *testing.T) {
	// Test concurrent validation
	concurrentNum := 32
	t.Run("Concurrent validation", func(t *testing.T) {
		schema := `{"type":"object","required":["id","name","details","tags","metadata"],"properties":{"id":{"type":"string","minLength":5,"maxLength":50},"name":{"type":"string","minLength":3,"maxLength":100},"age":{"type":"integer","minimum":0,"maximum":150},"email":{"type":"string"},"details":{"type":"object","required":["description","status"],"properties":{"description":{"type":"string"},"status":{"type":"string","enum":["active","inactive","pending"]},"createdAt":{"type":"string"},"score":{"type":"number","minimum":0,"maximum":10}}},"tags":{"type":"array","minItems":1,"maxItems":10,"items":{"type":"string","minLength":2}},"metadata":{"type":"object","additionalProperties":{"type":"string"}},"settings":{"type":"object","properties":{"notifications":{"type":"boolean"},"theme":{"type":"string","enum":["light","dark","system"]},"fontSize":{"type":"integer","minimum":8,"maximum":24}}}},"additionalProperties":false}`

		// Channel to collect execution times
		timings := make(chan time.Duration, concurrentNum)
		var wg sync.WaitGroup
		wg.Add(concurrentNum)

		for i := 0; i < concurrentNum; i++ {
			go func() {
				defer wg.Done()

				startTime := time.Now()

				validator := newSchemaValidator(WithValidateLevel(ValidateLevelTest))
				if err := validator.Validate(schema); err != nil {
					t.Errorf("Concurrent validation failed: %v", err)
				}

				executionTime := time.Since(startTime)
				timings <- executionTime
			}()
		}

		go func() {
			wg.Wait()
			close(timings)
		}()

		var times []time.Duration
		for duration := range timings {
			times = append(times, duration)
		}

		// Calculate statistics
		var totalTime time.Duration
		minTime := times[0]
		maxTime := times[0]

		for _, duration := range times {
			totalTime += duration
			if duration < minTime {
				minTime = duration
			}
			if duration > maxTime {
				maxTime = duration
			}
		}

		avgTime := totalTime / time.Duration(len(times))

		// Print statistics
		t.Logf("Validation Performance Statistics:")
		t.Logf("  Total goroutines: %d", concurrentNum)
		t.Logf("  Average time: %v", avgTime)
		t.Logf("  Minimum time: %v", minTime)
		t.Logf("  Maximum time: %v", maxTime)
	})

}

func TestLargeSchemaHandling(t *testing.T) {
	// Test large schema handling
	t.Run("Large schema handling", func(t *testing.T) {
		validator := newSchemaValidator()
		// Create a large schema with many properties
		properties := make([]string, 10000)
		for i := 0; i < 10000; i++ {
			properties[i] = fmt.Sprintf(`"prop%d": {"type": "string"}`, i)
		}

		largeSchema := fmt.Sprintf(`{
			"type": "object",
			"properties": {
				%s
			}
		}`, strings.Join(properties, ",\n"))

		err := validator.Validate(largeSchema)
		if err == nil {
			t.Error("Expected error for large schema")
		} else {
			errLower := strings.ToLower(err.Error())
			if !strings.Contains(errLower, "schema exceeds maximum allowed size") &&
				!strings.Contains(errLower, "exceeds maximum") {
				t.Errorf("Expected error about schema size, got: %v", err)
			}
		}
	})
}
func TestValidateAPI(t *testing.T) {
	t.Run("Validate API", func(t *testing.T) {
		must := require.New(t)
		validator := newSchemaValidator()
		err := validator.Validate(make(map[string]struct{}))
		must.Error(err)
		must.Contains(err.Error(), "input schema must be a string or map")
	})
}

func TestSchemaValidatorWithCustomConfig(t *testing.T) {
	t.Run("Custom configuration through options", func(t *testing.T) {
		must := require.New(t)
		// Create a validator with custom options
		validator := newSchemaValidator(
			WithMaxEnumItems(250),
			WithMaxSchemaDepth(10),
			WithMaxSchemaSize(30000),
		)

		// Check if the config values were applied correctly
		must.Equal(250, validator.config.MaxEnumItems)
		must.Equal(10, validator.config.MaxSchemaDepth)
		must.Equal(30000, validator.config.MaxSchemaSize)

		// Default values for others
		must.Equal(75000, validator.config.MaxEnumStringLength)
		must.Equal(2500, validator.config.MaxEnumStringCheckThreshold)
		must.Equal(500, validator.config.MaxAnyOfItems)
		must.Equal(3000, validator.config.MaxTotalPropertiesKeysNum)
	})

	t.Run("MaxEnumStringLength and MaxEnumStringCheckThreshold limit", func(t *testing.T) {
		must := require.New(t)
		validator := newSchemaValidator(
			WithMaxEnumStringCheckThreshold(3),
			WithMaxEnumStringLength(50),
		)

		// Create a schema with multiple enum values and total length exceeding the limit
		longEnumSchema := `{
			"type": "string",
			"enum": [
				"string_value_1",
				"string_value_2", 
				"string_value_3",
				"string_value_4",
				"string_value_5"
			]
    	}`

		// Should fail because total length exceeds the limit
		err := validator.Validate(longEnumSchema)
		must.Error(err)
		must.Contains(err.Error(), "exceeds maximum limit of 50 characters when enum has more than 3 values")

		// Now increase the total length limit but keep the threshold unchanged
		validator = newSchemaValidator(
			WithMaxEnumStringCheckThreshold(3),
			WithMaxEnumStringLength(100),
		)
		err = validator.Validate(longEnumSchema)
		must.NoError(err)

		// Another test: keep low limit but raise threshold to avoid triggering check
		validator = newSchemaValidator(
			WithMaxEnumStringCheckThreshold(10),
			WithMaxEnumStringLength(50),
		)
		err = validator.Validate(longEnumSchema)
		must.NoError(err)
	})

	t.Run("MaxEnumItems limit", func(t *testing.T) {
		must := require.New(t)
		// Create a validator with a low enum item limit
		validator := newSchemaValidator(
			WithMaxEnumItems(3),
		)

		// Schema with more enum items than allowed
		schemaWithLargeEnum := `{
			"type": "string",
			"enum": ["option1", "option2", "option3", "option4", "option5"]
		}`

		// This validation should fail due to too many enum items
		err := validator.Validate(schemaWithLargeEnum)
		must.Error(err)
		must.Contains(err.Error(), "enum array cannot have more than 3 items")

		// Now increase the enum limit and try again
		validator = newSchemaValidator(
			WithMaxEnumItems(5),
		)

		// This should now succeed
		err = validator.Validate(schemaWithLargeEnum)
		must.NoError(err)
	})

	t.Run("MaxAnyOfItems limit", func(t *testing.T) {
		must := require.New(t)
		// Create a validator with a low anyOf item limit
		validator := newSchemaValidator(
			WithMaxAnyOfItems(2),
		)

		// Schema with more anyOf items than allowed
		schemaWithManyAnyOf := `{
			"anyOf": [
				{"type": "string"},
				{"type": "number"},
				{"type": "boolean"}
			]
		}`

		// This validation should fail due to too many anyOf items
		err := validator.Validate(schemaWithManyAnyOf)
		must.Error(err)
		must.Contains(err.Error(), "anyOf must have 1-2 items")

		// Now increase the limit and try again
		validator = newSchemaValidator(
			WithMaxAnyOfItems(3),
		)
		err = validator.Validate(schemaWithManyAnyOf)
		must.NoError(err)
	})

	t.Run("MaxSchemaDepth limit", func(t *testing.T) {
		must := require.New(t)
		// Create a validator with custom depth limit
		validator := newSchemaValidator(
			WithMaxSchemaDepth(3),
		)

		// Create a deeply nested schema that should exceed the depth limit
		deepSchema := `{
			"type": "object",
			"properties": {
				"level1": {
					"type": "object",
					"properties": {
						"level2": {
							"type": "object",
							"properties": {
								"level3": {
									"type": "object",
									"properties": {
										"level4": {
											"type": "string"
										}
									}
								}
							}
						}
					}
				}
			}
		}`

		// This validation should fail due to depth exceeding the limit
		err := validator.Validate(deepSchema)
		must.Error(err)
		must.Contains(err.Error(), "schema depth exceeds maximum limit of 3")

		// Now increase the depth limit and try again
		validator = newSchemaValidator(
			WithMaxSchemaDepth(4),
		)
		err = validator.Validate(deepSchema)
		must.NoError(err)
	})

	t.Run("MaxSchemaSize limit", func(t *testing.T) {
		must := require.New(t)
		// Create a validator with a very low schema size limit
		validator := newSchemaValidator(
			WithMaxSchemaSize(100), // Very small limit
		)

		// Create a schema that exceeds this small size limit
		largeSchema := `{
			"type": "object",
			"properties": {
				"prop1": {"type": "string", "description": "This is property 1 with a somewhat lengthy description"},
				"prop2": {"type": "number", "description": "This is property 2 with another lengthy description"},
				"prop3": {"type": "boolean", "description": "And here we have property 3 with yet another description"}
			},
			"required": ["prop1", "prop2"]
		}`

		// This validation should fail due to size exceeding the limit
		err := validator.Validate(largeSchema)
		must.Error(err)
		must.Contains(err.Error(), "schema exceeds maximum allowed size")

		// Now increase the size limit and try again
		validator = newSchemaValidator(
			WithMaxSchemaSize(1000),
		)
		err = validator.Validate(largeSchema)
		must.NoError(err)
	})

	t.Run("MaxTotalPropertiesKeysNum limit", func(t *testing.T) {
		must := require.New(t)
		// Create a validator with a low property keys limit
		validator := newSchemaValidator(
			WithMaxTotalPropertiesKeysNum(5),
		)

		// Create a schema with more properties than the limit
		schemaWithManyProperties := `{
			"type": "object",
			"properties": {
				"prop1": {"type": "string"},
				"prop2": {"type": "number"},
				"prop3": {"type": "boolean"},
				"prop4": {"type": "array", "items": {"type": "string"}},
				"prop5": {"type": "object", "properties": {"subprop": {"type": "string"}}},
				"prop6": {"type": "integer"}
			}
		}`

		// This validation should fail due to too many properties
		err := validator.Validate(schemaWithManyProperties)
		must.Error(err)
		must.Contains(err.Error(), "total number of properties keys(6) across all objects exceeds maximum limit of 5")

		// Now increase the limit and try again
		validator = newSchemaValidator(
			WithMaxTotalPropertiesKeysNum(7), // 6 + 1
		)
		err = validator.Validate(schemaWithManyProperties)
		must.NoError(err)
	})
}

func runTestCases(t *testing.T, validCases []string, invalidCases []struct {
	schema         string
	expectedErr    string
	isUnmarshalErr bool
}) {
	must := require.New(t)
	validator := newSchemaValidator(
		WithValidateLevel(ValidateLevelTest),
		WithMaxSchemaDepth(5),
	)

	for _, schema := range validCases {
		err := validator.Validate(schema)
		must.NoError(err, "Valid schema failed: %v\nSchema: %v", err, schema)
	}

	for _, tc := range invalidCases {
		err := validator.Validate(tc.schema)
		must.Error(err, "invalid schema should have failed: %s\nSchema: %v", tc.expectedErr, tc.schema)

		if err != nil {
			if tc.isUnmarshalErr {
				must.True(IsUnmarshalError(err),
					"Expected UnmarshalError, got: %T\nSchema: %v", err, tc.schema)
			} else {
				must.True(IsSchemaError(err),
					"Expected SchemaError, got: %T\nSchema: %v", err, tc.schema)
			}

			errLower := strings.ToLower(err.Error())
			expectedLower := strings.ToLower(tc.expectedErr)
			must.Contains(errLower, expectedLower,
				"Expected error containing '%s', got '%s', %v", tc.expectedErr, err.Error(), tc.schema)
		}
	}
}

func TestUltraValidate(t *testing.T) {
	must := require.New(t)
	validator := newSchemaValidator(WithValidateLevel(ValidateLevelUltra))

	invalidCases := []struct {
		schema         string
		expectedErr    string
		isUnmarshalErr bool
	}{
		// required contains duplicate items
		{
			`{
				"type": "object",
				"properties": {
					"name": {"type": "string"}
				},
				"required": ["name", "name"]
			}`,
			"duplicate items in required array",
			false,
		},
		// duplicate types in type array
		{
			`{
				"type": ["string", "string"]
			}`,
			"duplicate types in type array",
			false,
		},
	}

	for _, tc := range invalidCases {
		err := validator.Validate(tc.schema)
		must.Error(err, "invalid schema should have failed: %s\nSchema: %v", tc.expectedErr, tc.schema)

		if err != nil {
			if tc.isUnmarshalErr {
				must.True(IsUnmarshalError(err),
					"Expected UnmarshalError, got: %T\nSchema: %v", err, tc.schema)
			} else {
				must.True(IsSchemaError(err),
					"Expected SchemaError, got: %T\nSchema: %v", err, tc.schema)
			}

			errLower := strings.ToLower(err.Error())
			expectedLower := strings.ToLower(tc.expectedErr)
			must.Contains(errLower, expectedLower,
				"Expected error containing '%s', got '%s', %v", tc.expectedErr, err.Error(), tc.schema)
		}
	}
}

func TestUltraTypeArrayKeywordValidationIsOrderIndependent(t *testing.T) {
	must := require.New(t)
	validator := newSchemaValidator(WithValidateLevel(ValidateLevelUltra))

	schemas := []string{
		`{"type":["integer","string"],"enum":[1,"a"],"minimum":0}`,
		`{"type":["string","integer"],"enum":[1,"a"],"minimum":0}`,
	}

	for _, schema := range schemas {
		err := validator.Validate(schema)
		must.Error(err)
		must.Contains(strings.ToLower(err.Error()), "invalid keywords: minimum")
	}
}

func TestUltraTypeArrayKeywordCheckPrecedesRangeValidation(t *testing.T) {
	must := require.New(t)
	validator := newSchemaValidator(WithValidateLevel(ValidateLevelUltra))

	schema := `{"type":["string","integer"],"enum":[1,"a"],"minimum":"x"}`
	err := validator.Validate(schema)
	must.Error(err)
	must.Contains(strings.ToLower(err.Error()), "invalid keywords: minimum")
}

func TestUltraUnsupportedKeywordsErrorOrderIsStable(t *testing.T) {
	must := require.New(t)
	validator := newSchemaValidator(WithValidateLevel(ValidateLevelUltra))
	schema := `{"type":"object","zzz":1,"aaa":2}`

	for i := 0; i < 30; i++ {
		err := validator.Validate(schema)
		must.Error(err)
		must.Contains(strings.ToLower(err.Error()), "unsupported keywords: aaa, zzz")
	}
}

func TestLiteAcceptsUniqueItems(t *testing.T) {
	must := require.New(t)
	const schema = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"tags": {
				"type": "array",
				"items": {"type": "string"},
				"uniqueItems": true
			}
		},
		"required": ["tags"]
	}`

	validator := newSchemaValidator(WithValidateLevel(ValidateLevelLite))
	must.NoError(validator.Validate(schema), "lite should accept and ignore uniqueItems")
}

func TestLiteAllowsMultipleTypesWithItems(t *testing.T) {
	must := require.New(t)
	schema := `{"additionalProperties": false, "properties": {"files": {"description": "List of files to read; request related files together when allowed", "items": {"additionalProperties": false, "properties": {"line_ranges": {"description": "Optional line ranges to read. Each range is a [start, end] tuple with 1-based inclusive line numbers. Use multiple ranges for non-contiguous sections.", "items": {"items": {"type": "integer"}, "maxItems": 2, "minItems": 2, "type": "array"}, "type": ["array", "null"]}, "path": {"description": "Path to the file to read, relative to the workspace", "type": "string"}}, "required": ["path", "line_ranges"], "type": "object"}, "minItems": 1, "type": "array"}}, "required": ["files"], "type": "object"}`

	lite := newSchemaValidator(WithValidateLevel(ValidateLevelLite))
	must.NoError(lite.Validate(schema), "lite should accept type[] + items")

	for _, level := range []ValidateLevel{ValidateLevelStrict, ValidateLevelUltra, ValidateLevelDefault} {
		v := newSchemaValidator(WithValidateLevel(level))
		err := v.Validate(schema)
		must.Error(err, "level %s should reject", level)
		must.Contains(strings.ToLower(err.Error()), "multiple types")
	}
}

func TestLiteAllowsReservedPropertyNamesInProperties(t *testing.T) {
	must := require.New(t)
	// properties 下存在名为 required 的字段（与 required 关键字同名）
	schema := `{
		"type": "object",
		"properties": {
			"required": { "type": "string", "description": "not the keyword" }
		},
		"additionalProperties": false
	}`

	lite := newSchemaValidator(WithValidateLevel(ValidateLevelLite))
	must.NoError(lite.Validate(schema), "lite should allow reserved-looking property names")

	loose := newSchemaValidator(WithValidateLevel(ValidateLevelLoose))
	must.NoError(loose.Validate(schema), "loose should allow reserved-looking property names")

	ultra := newSchemaValidator(WithValidateLevel(ValidateLevelUltra))
	err := ultra.Validate(schema)
	must.Error(err, "ultra should reject reserved property names")
	must.Contains(strings.ToLower(err.Error()), "reserved")
}

// Termination is about whether a *finite* instance exists, not about whether the
// schema mentions itself. A cycle only makes the schema unsatisfiable when every
// hop is mandatory: a required object property always forces one more level,
// while an array without a positive minItems can stop at the empty array.
//
// This used to be masked twice over: PostValidateRefs skipped the whole check
// whenever the root happened to terminate, and CheckRefTermination treated the
// required properties of an object as "any one of them terminates" instead of
// "all of them must".
func TestRefTerminationDistinguishesFiniteFromInfiniteRecursion(t *testing.T) {
	cases := []struct {
		name string
		// witness is a JSON instance proving satisfiability, or why none exists
		witness string
		schema  string
		reject  bool
	}{
		{
			name:    "optional self reference stops immediately",
			witness: `{"node":{}}`,
			schema:  `{"type":"object","properties":{"node":{"$ref":"#/$defs/N"}},"$defs":{"N":{"type":"object","properties":{"next":{"$ref":"#/$defs/N"}}}}}`,
		},
		{
			name:    "required array self reference stops at the empty array",
			witness: `{"children":[]}`,
			schema:  `{"type":"object","properties":{"children":{"type":"array","items":{"$ref":"#"}}},"required":["children"]}`,
		},
		{
			name:    "mutual recursion through an unbounded array stops at the empty array",
			witness: `{"root":{"level2":[]}}`,
			schema:  `{"type":"object","properties":{"root":{"$ref":"#/$defs/L1"}},"required":["root"],"$defs":{"L1":{"type":"object","properties":{"level2":{"$ref":"#/$defs/L2"}},"required":["level2"]},"L2":{"type":"array","items":{"$ref":"#/$defs/L1"}}}}`,
		},
		{
			name:    "required self reference never bottoms out",
			witness: "none: every instance needs one more 'next'",
			schema:  `{"type":"object","properties":{"node":{"$ref":"#/$defs/N"}},"$defs":{"N":{"type":"object","properties":{"next":{"$ref":"#/$defs/N"}},"required":["next"]}}}`,
			reject:  true,
		},
		{
			name:    "mutual recursion where every hop is required",
			witness: "none: A needs B, B needs A",
			schema:  `{"type":"object","properties":{"root":{"$ref":"#/$defs/A"}},"required":["root"],"$defs":{"A":{"type":"object","properties":{"b":{"$ref":"#/$defs/B"}},"required":["b"]},"B":{"type":"object","properties":{"a":{"$ref":"#/$defs/A"}},"required":["a"]}}}`,
			reject:  true,
		},
		{
			name:    "minItems forces the array cycle to continue",
			witness: "none: the array can never be empty",
			schema:  `{"type":"object","properties":{"root":{"$ref":"#/$defs/L1"}},"required":["root"],"$defs":{"L1":{"type":"object","properties":{"level2":{"$ref":"#/$defs/L2"}},"required":["level2"]},"L2":{"type":"array","minItems":1,"items":{"$ref":"#/$defs/L1"}}}}`,
			reject:  true,
		},
		{
			name:    "non-terminating branch hidden behind a terminating sibling",
			witness: "none: 'loop' is required alongside the harmless 'label'",
			schema:  `{"type":"object","properties":{"label":{"type":"string"},"loop":{"$ref":"#/$defs/N"}},"required":["label","loop"],"$defs":{"N":{"type":"object","properties":{"next":{"$ref":"#/$defs/N"}},"required":["next"]}}}`,
			reject:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := newSchemaValidator(WithValidateLevel(ValidateLevelLite)).Validate(tc.schema)
			if tc.reject {
				if err == nil {
					t.Fatalf("expected rejection (%s)", tc.witness)
				}
				if !strings.Contains(err.Error(), "infinite recursion") {
					t.Fatalf("expected an infinite recursion error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected schema to pass, %s is a valid instance: %v", tc.witness, err)
			}
		})
	}
}

// Strict validation rejects conflicts. Canonical follows the native count
// rules for strings and arrays, keeping the type and unrelated constraints.
func TestBoundConflictsRejectedFromStrictUpwards(t *testing.T) {
	cases := []struct {
		name   string
		schema string
		want   string
	}{
		{
			want:   `{"type":"string"}`,
			name:   "minLength above maxLength",
			schema: `{"type":"object","properties":{"a":{"type":"string","minLength":10,"maxLength":2}}}`,
		},
		{
			want:   `{}`,
			name:   "minimum above maximum",
			schema: `{"type":"object","properties":{"a":{"type":"integer","minimum":10,"maximum":2}}}`,
		},
		{
			want:   `{"type":"array","items":{"type":"string"}}`,
			name:   "minItems above maxItems",
			schema: `{"type":"object","properties":{"a":{"type":"array","minItems":10,"maxItems":2,"items":{"type":"string"}}}}`,
		},
	}

	accepting := []ValidateLevel{ValidateLevelLoose, ValidateLevelLite}
	rejecting := []ValidateLevel{ValidateLevelStrict, ValidateLevelUltra}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, level := range accepting {
				if err := newSchemaValidator(WithValidateLevel(level)).Validate(tc.schema); err != nil {
					t.Errorf("%s should still accept the schema, got %v", level, err)
				}
			}
			for _, level := range rejecting {
				err := newSchemaValidator(WithValidateLevel(level)).Validate(tc.schema)
				if err == nil {
					t.Errorf("%s should reject the schema", level)
					continue
				}
				if !strings.Contains(err.Error(), "cannot be greater than") {
					t.Errorf("%s: expected a bound conflict error, got %v", level, err)
				}
			}

			schema, err := ParseSchema(tc.schema)
			if err != nil {
				t.Fatalf("failed to parse schema: %v", err)
			}
			result, warning := schema.Canonical()
			require.ErrorContains(t, warning, "cannot be greater than")
			require.JSONEq(t, `{"type":"object","properties":{"a":`+tc.want+`}}`, result)
		})
	}
}

// title type errors and $id / pattern JSON null pass lite (least user
// disruption) and are dropped by Canonical. Other non-string $id / pattern
// values stay rejected from lite, matching the original behaviour.
func TestStringKeywordsRejectWrongTypeAtEveryLevel(t *testing.T) {
	cases := []struct {
		name        string
		schema      string
		err         string
		gone        string
		keep        []string
		liteRejects bool
	}{
		{
			name:   "title null",
			schema: `{"type":"string","title":null}`,
			err:    "title must be a string",
			gone:   `"title"`,
			keep:   []string{`"type":"string"`},
		},
		{
			name:   "title number",
			schema: `{"type":"string","title":1}`,
			err:    "title must be a string",
			gone:   `"title"`,
			keep:   []string{`"type":"string"`},
		},
		{
			name:   "title object",
			schema: `{"type":"object","title":{},"properties":{"a":{"type":"string"}}}`,
			err:    "title must be a string",
			gone:   `"title"`,
			keep:   []string{`"type":"object"`, `"type":"string"`},
		},
		{
			name:   "$id null",
			schema: `{"type":"string","$id":null}`,
			err:    "$id must be a string",
			gone:   `"$id"`,
			keep:   []string{`"type":"string"`},
		},
		{
			name:   "pattern null",
			schema: `{"type":"string","pattern":null}`,
			err:    "pattern must be a string",
			gone:   `"pattern"`,
			keep:   []string{`"type":"string"`},
		},
		{
			name:        "$id number",
			schema:      `{"type":"string","$id":123}`,
			err:         "$id must be a string",
			gone:        `"$id"`,
			keep:        []string{`"type":"string"`},
			liteRejects: true,
		},
		{
			name:        "pattern number",
			schema:      `{"type":"string","pattern":1}`,
			err:         "pattern must be a string",
			gone:        `"pattern"`,
			keep:        []string{`"type":"string"`},
			liteRejects: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			liteErr := newSchemaValidator(WithValidateLevel(ValidateLevelLite)).Validate(tc.schema)
			if tc.liteRejects {
				if liteErr == nil {
					t.Errorf("lite should reject the schema")
				} else if !strings.Contains(liteErr.Error(), tc.err) {
					t.Errorf("lite: expected %q, got %v", tc.err, liteErr)
				}
			} else if liteErr != nil {
				t.Errorf("lite should still accept the schema, got %v", liteErr)
			}
			for _, level := range []ValidateLevel{ValidateLevelStrict, ValidateLevelUltra} {
				err := newSchemaValidator(WithValidateLevel(level)).Validate(tc.schema)
				if err == nil {
					t.Errorf("%s should reject the schema", level)
					continue
				}
				if !strings.Contains(err.Error(), tc.err) {
					t.Errorf("%s: expected %q, got %v", level, tc.err, err)
				}
			}

			schema, err := ParseSchema(tc.schema)
			if err != nil {
				t.Fatalf("failed to parse schema: %v", err)
			}
			result, _ := schema.Canonical()
			if result == "{}" {
				t.Fatalf("schema collapsed to {}; expected only the bad keyword to be dropped")
			}
			if strings.Contains(result, tc.gone) {
				t.Errorf("expected %s to be dropped, got %s", tc.gone, result)
			}
			for _, frag := range tc.keep {
				if !strings.Contains(result, frag) {
					t.Errorf("expected %s to survive, got %s", frag, result)
				}
			}
		})
	}
}

// JSON null on a bound keyword is a misspelled value, so lite rejects it.
// A string, a negative number, or a non-integer still pass lite, as before.
func TestNullBoundsRejectedFromLiteUpwards(t *testing.T) {
	cases := []struct {
		name        string
		schema      string
		err         string
		gone        string
		keep        []string
		liteRejects bool
	}{
		{
			name:        "minItems null",
			schema:      `{"type":"array","items":{"type":"string"},"minItems":null}`,
			err:         "minItems must be an integer",
			gone:        `"minItems"`,
			keep:        []string{`"type":"array"`, `"type":"string"`},
			liteRejects: true,
		},
		{
			name:        "maxItems null",
			schema:      `{"type":"array","items":{"type":"string"},"maxItems":null}`,
			err:         "maxItems must be an integer",
			gone:        `"maxItems"`,
			keep:        []string{`"type":"array"`},
			liteRejects: true,
		},
		{
			name:        "minLength null",
			schema:      `{"type":"string","minLength":null}`,
			err:         "minLength must be an integer",
			gone:        `"minLength"`,
			keep:        []string{`"type":"string"`},
			liteRejects: true,
		},
		{
			name:        "maxLength null",
			schema:      `{"type":"string","maxLength":null}`,
			err:         "maxLength must be an integer",
			gone:        `"maxLength"`,
			keep:        []string{`"type":"string"`},
			liteRejects: true,
		},
		{
			name:        "minimum null",
			schema:      `{"type":"number","minimum":null}`,
			err:         "minimum must be a number",
			gone:        `"minimum"`,
			keep:        []string{`"type":"number"`},
			liteRejects: true,
		},
		{
			name:        "maximum null",
			schema:      `{"type":"number","maximum":null}`,
			err:         "maximum must be a number",
			gone:        `"maximum"`,
			keep:        []string{`"type":"number"`},
			liteRejects: true,
		},
		{
			name:        "integer minimum null",
			schema:      `{"type":"integer","minimum":null}`,
			err:         "minimum must be an integer",
			gone:        `"minimum"`,
			keep:        []string{`"type":"integer"`},
			liteRejects: true,
		},
		{
			name:        "integer maximum null",
			schema:      `{"type":"integer","maximum":null}`,
			err:         "maximum must be an integer",
			gone:        `"maximum"`,
			keep:        []string{`"type":"integer"`},
			liteRejects: true,
		},
		{
			name:        "nested minItems null under items",
			schema:      `{"type":"array","items":{"type":"array","items":{"type":"string"},"minItems":null}}`,
			err:         "minItems must be an integer",
			gone:        `"minItems"`,
			keep:        []string{`"type":"array"`, `"type":"string"`},
			liteRejects: true,
		},
		{
			name:   "minimum string",
			schema: `{"type":"number","minimum":"5"}`,
			err:    "minimum must be a number",
			gone:   `"minimum"`,
			keep:   []string{`"type":"number"`},
		},
		{
			name:   "nested minLength string",
			schema: `{"type":"object","properties":{"a":{"type":"string","minLength":"5"}}}`,
			err:    "minLength must be an integer",
			gone:   `"minLength"`,
			keep:   []string{`"type":"object"`, `"type":"string"`},
		},
		{
			name:   "minItems string",
			schema: `{"type":"array","items":{"type":"string"},"minItems":"5"}`,
			err:    "minItems must be an integer",
			gone:   `"minItems"`,
			keep:   []string{`"type":"array"`, `"type":"string"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := newSchemaValidator(WithValidateLevel(ValidateLevelLoose)).Validate(tc.schema); err != nil {
				t.Errorf("loose should still accept the schema, got %v", err)
			}
			liteErr := newSchemaValidator(WithValidateLevel(ValidateLevelLite)).Validate(tc.schema)
			if tc.liteRejects {
				if liteErr == nil {
					t.Errorf("lite should reject the schema")
				} else if !strings.Contains(liteErr.Error(), tc.err) {
					t.Errorf("lite: expected %q, got %v", tc.err, liteErr)
				}
			} else if liteErr != nil {
				t.Errorf("lite should still accept the schema, got %v", liteErr)
			}
			for _, level := range []ValidateLevel{ValidateLevelStrict, ValidateLevelUltra} {
				err := newSchemaValidator(WithValidateLevel(level)).Validate(tc.schema)
				if err == nil {
					t.Errorf("%s should reject the schema", level)
					continue
				}
				if !strings.Contains(err.Error(), tc.err) {
					t.Errorf("%s: expected %q, got %v", level, tc.err, err)
				}
			}

			schema, err := ParseSchema(tc.schema)
			if err != nil {
				t.Fatalf("failed to parse schema: %v", err)
			}
			result, _ := schema.Canonical()
			if result == "{}" {
				t.Fatalf("schema collapsed to {}; expected only the null bound to be dropped")
			}
			if strings.Contains(result, tc.gone) {
				t.Errorf("expected %s to be dropped, got %s", tc.gone, result)
			}
			for _, frag := range tc.keep {
				if !strings.Contains(result, frag) {
					t.Errorf("expected %s to survive, got %s", frag, result)
				}
			}
		})
	}
}

// Bounds that make sense together must survive untouched at every level.
func TestConsistentBoundsAreUntouched(t *testing.T) {
	const schema = `{"type":"object","properties":{"a":{"type":"string","minLength":2,"maxLength":10}}}`

	for _, level := range []ValidateLevel{ValidateLevelLoose, ValidateLevelLite, ValidateLevelStrict, ValidateLevelUltra} {
		if err := newSchemaValidator(WithValidateLevel(level)).Validate(schema); err != nil {
			t.Errorf("%s should accept consistent bounds, got %v", level, err)
		}
	}

	parsed, err := ParseSchema(schema)
	if err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}
	result, warnErr := parsed.Canonical()
	if warnErr != nil {
		t.Fatalf("expected no warning, got %v", warnErr)
	}
	for _, frag := range []string{`"minLength":2`, `"maxLength":10`} {
		if !strings.Contains(result, frag) {
			t.Errorf("expected %s to survive, got %s", frag, result)
		}
	}
}

// The node that started all of this, taken from automation_update.parameters.json.
// The use site restates the definition's type and minLength, adds a description
// and an unsupported format, and points at the definition with $ref. lite used
// to answer 400 because a keyword appeared on both sides at all.
func TestReportedRefSiblingSchemaIsAccepted(t *testing.T) {
	const schema = `{
		"type": "object",
		"properties": {
			"__schema20": {
				"type": "string",
				"minLength": 1,
				"format": "uuid",
				"description": "Target thread UUID for heartbeat automations. Prefer destination=thread for the current local thread instead of inventing or copying raw thread ids.",
				"$ref": "#/$defs/__schema2"
			}
		},
		"$defs": {
			"__schema2": { "type": "string", "minLength": 1 }
		}
	}`

	for _, level := range []ValidateLevel{ValidateLevelLoose, ValidateLevelLite, ValidateLevelStrict} {
		if err := newSchemaValidator(WithValidateLevel(level)).Validate(schema); err != nil {
			t.Errorf("%s must accept the reported node, got %v", level, err)
		}
	}

	if err := newSchemaValidator(WithValidateLevel(ValidateLevelUltra)).Validate(schema); err == nil {
		t.Fatal("ultra must still report the unsupported format")
	} else if !strings.Contains(strings.ToLower(err.Error()), "unsupported keywords") {
		t.Fatalf("expected an unsupported-keyword error, got %v", err)
	}

	parsed, err := ParseSchema(schema)
	if err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}
	result, warnErr := parsed.Canonical()
	if warnErr == nil || !strings.Contains(strings.ToLower(warnErr.Error()), "format") {
		t.Fatalf("expected a warning about format, got %v", warnErr)
	}

	for _, want := range []string{
		`"type":"string"`,
		`"minLength":1`,
		`"description":"Target thread UUID for heartbeat automations. Prefer destination=thread for the current local thread instead of inventing or copying raw thread ids."`,
	} {
		if !strings.Contains(result, want) {
			t.Errorf("expected %s to survive, got %s", want, result)
		}
	}
	if strings.Contains(result, `"format"`) {
		t.Errorf("format is unsupported and must be dropped, got %s", result)
	}
}

// Constraining an instance both directly and through anyOf is a legal conjunction
// under 2020-12, and so is requiring a property the schema does not describe or
// listing an enum value the type rules out. None of them can be handed to the
// enforcer as written, so only the canonicalising levels report them; lite has to
// accept the schema and leave the rewriting to Canonical.
func TestLiteAcceptsStructuralShapesCanonicalCanRewrite(t *testing.T) {
	cases := []struct {
		name string
		in   string
		// want is the complete canonical form, so a rewrite that quietly loosens
		// the schema cannot slip past
		want string
	}{
		{
			name: "type beside anyOf is pushed into the branches",
			in:   `{"type":"object","properties":{"v":{"type":"string","anyOf":[{"minLength":1},{"maxLength":9}]}}}`,
			want: `{"properties":{"v":{"anyOf":[{"minLength":1,"type":"string"},{"maxLength":9,"type":"string"}]}},"type":"object"}`,
		},
		{
			name: "a branch the parent type rules out is dropped",
			in:   `{"type":"object","properties":{"v":{"type":"string","anyOf":[{"minLength":1},{"type":"integer"}]}}}`,
			want: `{"properties":{"v":{"anyOf":[{"minLength":1,"type":"string"}]}},"type":"object"}`,
		},
		{
			name: "every branch ruled out leaves nothing to satisfy",
			in:   `{"type":"object","properties":{"v":{"type":"string","anyOf":[{"type":"integer"},{"type":"boolean"}]}}}`,
			want: `{"properties":{"v":{}},"type":"object"}`,
		},
		{
			name: "a contradiction behind a branch's $ref also empties the node",
			in:   `{"type":"object","properties":{"v":{"type":"string","anyOf":[{"$ref":"#/$defs/S"}]}},"$defs":{"S":{"type":"number"}}}`,
			want: `{"$defs":{"S":{"type":"number"}},"properties":{"v":{}},"type":"object"}`,
		},
		{
			name: "the stricter of the two bounds survives distribution",
			in:   `{"type":"object","properties":{"v":{"minLength":20,"anyOf":[{"type":"string","minLength":10}]}}}`,
			want: `{"properties":{"v":{"anyOf":[{"minLength":20,"type":"string"}]}},"type":"object"}`,
		},
		{
			name: "an annotation beside anyOf stays where it is",
			in:   `{"type":"object","properties":{"v":{"description":"x","anyOf":[{"type":"string"},{"type":"integer"}]}}}`,
			want: `{"properties":{"v":{"anyOf":[{"type":"string"},{"type":"integer"}],"description":"x"}},"type":"object"}`,
		},
		{
			name: "an undeclared required entry is pruned and the declared one kept",
			in:   `{"type":"object","properties":{"a":{"type":"string"}},"required":["a","b"]}`,
			want: `{"properties":{"a":{"type":"string"}},"required":["a"],"type":"object"}`,
		},
		{
			name: "an empty required entry is pruned and the declared one kept",
			in:   `{"type":"object","properties":{"a":{"type":"string"}},"required":["a",""]}`,
			want: `{"properties":{"a":{"type":"string"}},"required":["a"],"type":"object"}`,
		},
		{
			name: "required with nothing left to keep goes away",
			in:   `{"type":"object","properties":{"a":{"type":"string"}},"required":["b"]}`,
			want: `{"properties":{"a":{"type":"string"}},"type":"object"}`,
		},
		{
			name: "required without properties asserts nothing the enforcer can use",
			in:   `{"type":"object","required":["a"]}`,
			want: `{"type":"object"}`,
		},
		{
			name: "required on a non-object is a no-op and is dropped",
			in:   `{"type":"string","required":["a"]}`,
			want: `{"type":"string"}`,
		},
		{
			name: "enum values the type rules out are dropped, the rest kept",
			in:   `{"type":"object","properties":{"v":{"type":"string","enum":["a",1,"b"]}}}`,
			want: `{"properties":{"v":{"enum":["a","b"],"type":"string"}},"type":"object"}`,
		},
		{
			// Nothing satisfies the pair, and one of them has to give. The type is
			// kept because it is the tighter of the two survivors: keeping the enum
			// instead would accept a boolean the schema ruled out.
			name: "an enum the type rules out entirely gives way to the type",
			in:   `{"type":"object","properties":{"v":{"type":["null"],"enum":[false]}}}`,
			want: `{"properties":{"v":{"type":["null"]}},"type":"object"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, level := range []ValidateLevel{ValidateLevelLoose, ValidateLevelLite, ValidateLevelStrict} {
				if err := newSchemaValidator(WithValidateLevel(level)).Validate(tc.in); err != nil {
					t.Errorf("%s must accept the schema, got %v", level, err)
				}
			}

			parsed, err := ParseSchema(tc.in)
			if err != nil {
				t.Fatalf("failed to parse schema: %v", err)
			}
			got, _ := parsed.Canonical()
			if got != tc.want {
				t.Errorf("canonical form\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}

// A path naming an anyOf branch has to be followed into that branch even when it
// is the only part of the path. Treating it as a keyword on the root instead made
// every simplification of a root-level branch fail and throw away the whole
// document.
func TestSimplifyReachesARootLevelAnyOfBranch(t *testing.T) {
	const schema = `{"anyOf":[{"$ref":"#/$defs/S","type":"string"}],"$defs":{"S":{"type":"string","maxLength":3}}}`

	parsed, err := ParseSchema(schema)
	if err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}

	// The branch restates the definition's own type, so dropping it costs nothing.
	// What matters is that the rest of the document is still there: before the fix
	// the failed lookup returned an empty schema.
	got, _ := parsed.Canonical()
	const want = `{"$defs":{"S":{"maxLength":3,"type":"string"}},"anyOf":[{"$ref":"#/$defs/S"}]}`
	if got != want {
		t.Errorf("canonical form\n got %s\nwant %s", got, want)
	}
}

// The empty string is a property name like any other: 2020-12 puts no constraint
// on the keys of properties, and the enforcer generates it, down to {"": ...}.
// walle used to delete such a property while canonicalising, silently dropping a
// field the caller had declared.
func TestEmptyPropertyNameSurvives(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "declared as a property",
			in:   `{"type":"object","properties":{"":{"type":"string"},"a":{"type":"number"}}}`,
			want: `{"properties":{"":{"type":"string"},"a":{"type":"number"}},"type":"object"}`,
		},
		{
			name: "declared and required",
			in:   `{"type":"object","properties":{"":{"type":"string"}},"required":[""],"additionalProperties":false}`,
			want: `{"additionalProperties":false,"properties":{"":{"type":"string"}},"required":[""],"type":"object"}`,
		},
		{
			// Undeclared is the one thing that is still wrong, and it is wrong for
			// the same reason any other undeclared name is: only that entry goes.
			name: "required but never declared",
			in:   `{"type":"object","properties":{"a":{"type":"number"}},"required":["","a"]}`,
			want: `{"properties":{"a":{"type":"number"}},"required":["a"],"type":"object"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, level := range []ValidateLevel{ValidateLevelLite, ValidateLevelStrict} {
				if err := newSchemaValidator(WithValidateLevel(level)).Validate(tc.in); err != nil {
					t.Errorf("%s must accept the schema, got %v", level, err)
				}
			}

			parsed, err := ParseSchema(tc.in)
			if err != nil {
				t.Fatalf("failed to parse schema: %v", err)
			}
			got, _ := parsed.Canonical()
			if got != tc.want {
				t.Errorf("canonical form\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}

// A path whose only part names an anyOf branch, such as "anyOf{0}", has to be
// followed into that branch. Resolving it as a keyword on the root instead made
// every simplification inside a root-level branch fail and empty the whole
// document, which is the opposite of degrading just the field at fault.
func TestSimplifyDegradesInsideARootLevelAnyOfBranch(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "an undeclared required entry inside a branch",
			in:   `{"anyOf":[{"type":"object","properties":{"a":{"type":"string"}},"required":["a","b"]}]}`,
			want: `{"anyOf":[{"properties":{"a":{"type":"string"}},"required":["a"],"type":"object"}]}`,
		},
		{
			name: "required inside a branch with nothing left to keep",
			in:   `{"anyOf":[{"type":"object","properties":{"a":{"type":"string"}},"required":["b"]}]}`,
			want: `{"anyOf":[{"properties":{"a":{"type":"string"}},"type":"object"}]}`,
		},
		{
			name: "an enum value the branch's type rules out",
			in:   `{"anyOf":[{"type":"string","enum":["a",1]}]}`,
			want: `{"anyOf":[{"enum":["a"],"type":"string"}]}`,
		},
		{
			name: "an enum the branch's type rules out entirely",
			in:   `{"anyOf":[{"type":["null"],"enum":[false]}]}`,
			want: `{"anyOf":[{"type":["null"]}]}`,
		},
		{
			name: "a nested anyOf carrying its own parent constraint",
			in:   `{"anyOf":[{"type":"string","anyOf":[{"minLength":1},{"maxLength":9}]}]}`,
			want: `{"anyOf":[{"anyOf":[{"minLength":1,"type":"string"},{"maxLength":9,"type":"string"}]}]}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := ParseSchema(tc.in)
			if err != nil {
				t.Fatalf("failed to parse schema: %v", err)
			}
			got, _ := parsed.Canonical()
			if got != tc.want {
				t.Errorf("canonical form\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}

// A chain of definitions where every level references the next through two
// required properties forms a DAG, not a cycle: every definition terminates,
// so the schema is valid. Walking each sibling's subgraph from scratch costs
// 2^n walks -- n=30 would take hours; reusing expanded definitions brings it
// back to milliseconds.
func TestRefTerminationReusesExpandedDefs(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"type":"object","properties":{"root":{"$ref":"#/$defs/D1"}},"required":["root"],"$defs":{`)
	const levels = 30
	for i := 1; i < levels; i++ {
		if i > 1 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `"D%d":{"type":"object","properties":{"p":{"$ref":"#/$defs/D%d"},"q":{"$ref":"#/$defs/D%d"}},"required":["p","q"]}`, i, i+1, i+1)
	}
	fmt.Fprintf(&sb, `,"D%d":{"type":"string"}}}`, levels)

	schema, err := ParseSchema(sb.String())
	if err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}
	if err := schema.Validate(); err != nil {
		t.Fatalf("chain of terminating definitions should validate: %v", err)
	}
}

// Caching a termination verdict is only sound when computing it never ran into
// the entry stack. Here D2's verdict computed while entering through D1 is cut
// short by the stack (D2 -> D1 -> D2), but standalone D2 terminates because
// D1's second anyOf branch is a plain string. A poisoned cache would reject
// this schema; it is valid: {"p":"s","q":{"y":"s"}} satisfies it.
func TestRefTerminationVerdictIsNotCachedAcrossEntryStacks(t *testing.T) {
	raw := `{
		"type": "object",
		"properties": {
			"p": {"$ref": "#/$defs/D1"},
			"q": {"$ref": "#/$defs/D2"}
		},
		"required": ["p", "q"],
		"$defs": {
			"D1": {
				"anyOf": [
					{"type": "object", "properties": {"x": {"$ref": "#/$defs/D2"}}, "required": ["x"]},
					{"type": "string"}
				]
			},
			"D2": {"type": "object", "properties": {"y": {"$ref": "#/$defs/D1"}}, "required": ["y"]}
		}
	}`

	schema, err := ParseSchema(raw)
	if err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}
	if err := schema.Validate(); err != nil {
		t.Fatalf("schema with a finite instance should validate: %v", err)
	}
}

// A diamond chain that closes a cycle has no finite instance, but proving it by
// walking costs 2^n walks: every path is cut by the cycle guard, so nothing is
// memoizable. The shared step budget fails closed instead of hanging.
func TestRefTerminationFailsClosedBeyondStepBudget(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"type":"object","properties":{"root":{"$ref":"#/$defs/D1"}},"required":["root"],"$defs":{`)
	const levels = 25
	for i := 1; i < levels; i++ {
		if i > 1 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `"D%d":{"type":"object","properties":{"p":{"$ref":"#/$defs/D%d"},"q":{"$ref":"#/$defs/D%d"}},"required":["p","q"]}`, i, i+1, i+1)
	}
	fmt.Fprintf(&sb, `,"D%d":{"type":"object","properties":{"back":{"$ref":"#/$defs/D1"}},"required":["back"]}}}`, levels)

	schema, err := ParseSchema(sb.String())
	if err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}
	err = schema.Validate()
	if err == nil {
		t.Fatal("expected rejection of a cycle with no finite instance")
	}
	if !strings.Contains(err.Error(), "too complex") && !strings.Contains(err.Error(), "infinite recursion") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateEnumAndPatternWithoutType(t *testing.T) {
	schemas := []string{
		`{"type":"object","properties":{"size":{"anyOf":[{"enum":["1024x1024","auto"]},{"pattern":"^[1-9][0-9]*x[1-9][0-9]*$"}]}}}`,
		`{"enum":["a","b"]}`,
		`{"enum":[1,2.5]}`,
		`{"enum":[true,false]}`,
		`{"enum":["a",1]}`,
		`{"pattern":"^a+$"}`,
		`{"type":"object","$defs":{"E":{"enum":["a","b"]}},"properties":{"v":{"$ref":"#/$defs/E"}},"required":["v"]}`,
		`{"type":"object","$defs":{"P":{"pattern":"^a$"}},"properties":{"v":{"$ref":"#/$defs/P"}}}`,
		`{"type":"object","$defs":{"Size":{"anyOf":[{"enum":["1024x1024","auto"]},{"pattern":"^[1-9][0-9]*x[1-9][0-9]*$"}]}},"properties":{"size":{"$ref":"#/$defs/Size"}}}`,
	}
	levels := []ValidateLevel{ValidateLevelLite, ValidateLevelStrict, ValidateLevelUltra, ValidateLevelDefault}
	for _, schemaStr := range schemas {
		for _, level := range levels {
			schema, err := ParseSchema(schemaStr)
			require.NoError(t, err)
			require.NoError(t, schema.Validate(WithValidateLevel(level)),
				"schema %s should pass at level %s", schemaStr, level)
		}
	}
}

// The shape seen in production: type sits beside anyOf and the branches carry
// none. Lite and strict accept it as written; Canonical pushes the parent type
// into each branch.
func TestValidateParentTypeBesideTypelessAnyOfBranches(t *testing.T) {
	schemaStr := `{"type":"object","properties":{"size":{"type":"string","description":"d","anyOf":[{"enum":["1024x1024","auto"]},{"pattern":"^[1-9][0-9]*x[1-9][0-9]*$"}]}}}`
	for _, level := range []ValidateLevel{ValidateLevelLite, ValidateLevelStrict} {
		schema, err := ParseSchema(schemaStr)
		require.NoError(t, err)
		require.NoError(t, schema.Validate(WithValidateLevel(level)), "should pass at level %s", level)
	}

	schema, err := ParseSchema(schemaStr)
	require.NoError(t, err)
	canonical, warnErr := schema.Canonical()
	require.NoError(t, warnErr)
	require.JSONEq(t,
		`{"type":"object","properties":{"size":{"description":"d","anyOf":[{"type":"string","enum":["1024x1024","auto"]},{"type":"string","pattern":"^[1-9][0-9]*x[1-9][0-9]*$"}]}}}`,
		canonical)
}

func TestValidateEnumStringLengthWithoutType(t *testing.T) {
	schemaStr := `{"type":"object","properties":{"v":{"enum":["aaaaaaaaaa","bbbbbbbbbb","cccccccccc"]}}}`
	levels := []ValidateLevel{ValidateLevelLite, ValidateLevelStrict, ValidateLevelUltra, ValidateLevelDefault}
	for _, level := range levels {
		schema, err := ParseSchema(schemaStr)
		require.NoError(t, err)
		err = schema.Validate(
			WithValidateLevel(level),
			WithMaxEnumStringCheckThreshold(2),
			WithMaxEnumStringLength(20),
		)
		require.Error(t, err, "over-length enum without type should still fail at level %s", level)
		require.Contains(t, err.Error(), "exceeds maximum limit")
	}
}

// A typeless node with object or array keywords is walked like its typed
// counterpart: required properties and a positive minItems are followed into
// their subschemas, so only a real cycle is rejected.
func TestRefTerminationTypelessContainers(t *testing.T) {
	terminating := []string{
		`{"type":"object","$defs":{"N":{"properties":{"a":{"type":"string"}},"required":["a"]}},"properties":{"n":{"$ref":"#/$defs/N"}},"required":["n"]}`,
		`{"type":"object","$defs":{"N":{"properties":{"next":{"$ref":"#/$defs/N"}}}},"properties":{"n":{"$ref":"#/$defs/N"}},"required":["n"]}`,
		`{"type":"object","$defs":{"L":{"items":{"$ref":"#/$defs/L"}}},"properties":{"l":{"$ref":"#/$defs/L"}},"required":["l"]}`,
		`{"type":"object","$defs":{"L":{"items":{"enum":["a"]},"minItems":1}},"properties":{"l":{"$ref":"#/$defs/L"}},"required":["l"]}`,
	}
	for _, schemaStr := range terminating {
		schema, err := ParseSchema(schemaStr)
		require.NoError(t, err)
		require.NoError(t, schema.Validate(WithValidateLevel(ValidateLevelLite)), "schema %s should terminate", schemaStr)
	}

	cycles := []string{
		`{"type":"object","$defs":{"N":{"properties":{"next":{"$ref":"#/$defs/N"}},"required":["next"]}},"properties":{"n":{"$ref":"#/$defs/N"}},"required":["n"]}`,
		`{"type":"object","$defs":{"L":{"items":{"$ref":"#/$defs/L"},"minItems":1}},"properties":{"l":{"$ref":"#/$defs/L"}},"required":["l"]}`,
	}
	for _, schemaStr := range cycles {
		schema, err := ParseSchema(schemaStr)
		require.NoError(t, err)
		err = schema.Validate(WithValidateLevel(ValidateLevelLite))
		require.Error(t, err, "schema %s should be rejected", schemaStr)
		require.Contains(t, err.Error(), "infinite recursion")
	}
}

// The structure, anyOf and $ref of one node constrain the same instance, so a
// node whose structure terminates still fails when its anyOf or $ref cannot.
func TestRefTerminationCombinesStructureAnyOfAndRef(t *testing.T) {
	loop := `"Loop":{"type":"object","properties":{"next":{"$ref":"#/$defs/Loop"}},"required":["next"]}`
	wrap := func(def string) string {
		return `{"type":"object","$defs":{` + loop + `,"N":` + def + `},"properties":{"n":{"$ref":"#/$defs/N"}},"required":["n"]}`
	}
	cycles := []string{
		wrap(`{"type":"object","properties":{"x":{"type":"string"}},"anyOf":[{"$ref":"#/$defs/Loop"}]}`),
		wrap(`{"properties":{"x":{"type":"string"}},"anyOf":[{"$ref":"#/$defs/Loop"}]}`),
		wrap(`{"type":"array","items":{"$ref":"#/$defs/Loop"},"minItems":1,"anyOf":[{"type":"array"}]}`),
	}
	for _, schemaStr := range cycles {
		schema, err := ParseSchema(schemaStr)
		require.NoError(t, err)
		err = schema.Validate(WithValidateLevel(ValidateLevelLite))
		require.Error(t, err, "schema %s should be rejected", schemaStr)
		require.Contains(t, err.Error(), "infinite recursion")
	}

	terminating := []string{
		wrap(`{"type":"object","properties":{"x":{"type":"string"}},"anyOf":[{"$ref":"#/$defs/Loop"},{"required":["x"]}]}`),
		`{"type":"object","$defs":{"A":{"type":"string"},"N":{"anyOf":[{"$ref":"#/$defs/A"}],"$ref":"#/$defs/A"}},"properties":{"n":{"$ref":"#/$defs/N"}},"required":["n"]}`,
	}
	for _, schemaStr := range terminating {
		schema, err := ParseSchema(schemaStr)
		require.NoError(t, err)
		require.NoError(t, schema.Validate(WithValidateLevel(ValidateLevelLite)), "schema %s should terminate", schemaStr)
	}
}

// Whether a subtree is checked for termination is decided per key. A sibling
// additionalProperties must not switch the check off for properties, whatever
// order the keys are visited in.
func TestRefTerminationIndependentOfKeyOrder(t *testing.T) {
	schemaStr := `{"type":"object","$defs":{"Loop":{"type":"object","properties":{"next":{"$ref":"#/$defs/Loop"}},"required":["next"]}},"additionalProperties":{"type":"string"},"properties":{"n":{"$ref":"#/$defs/Loop"}},"required":["n"]}`
	for i := 0; i < 50; i++ {
		schema, err := ParseSchema(schemaStr)
		require.NoError(t, err)
		err = schema.Validate(WithValidateLevel(ValidateLevelStrict))
		require.Error(t, err, "run %d accepted a non-terminating required property", i)
		require.Contains(t, err.Error(), "infinite recursion")
	}
}

func TestRecursiveArrayItemBounds(t *testing.T) {
	const cycle = "infinite recursion without termination condition"
	const fractional = "not a valid integer"
	for name, template := range map[string]string{
		"root": `{"type":"object","required":["children"],"properties":{"children":{"type":"array","items":{"$ref":"#"},%s}}}`,
		"defs": `{"$defs":{"N":{"type":"array","items":{"$ref":"#/$defs/N"},%s}},"$ref":"#/$defs/N"}`,
	} {
		for _, tc := range []struct {
			bounds, lite, strict string
		}{
			{`"minItems":0`, "", ""},
			{`"minItems":0.5`, "", fractional},
			{`"minItems":1`, cycle, cycle},
			{`"minItems":1.5`, cycle, fractional},
			{`"minItems":2147483647`, cycle, cycle},
			{`"minItems":2147483648`, "", ""},
			{`"minItems":4294967296`, "", ""},
			{`"minItems":4294967297`, cycle, cycle},
			{`"minItems":9007199254740993`, cycle, cycle},
			{`"minItems":4294967297,"maxItems":4294967296`, "", "cannot be greater than"},
		} {
			t.Run(name+"/"+tc.bounds, func(t *testing.T) {
				raw := fmt.Sprintf(template, tc.bounds)
				for _, level := range []ValidateLevel{ValidateLevelLite, ValidateLevelStrict, ValidateLevelUltra} {
					s, err := ParseSchema(raw)
					require.NoError(t, err)
					want := tc.strict
					if level == ValidateLevelLite {
						want = tc.lite
					}
					err = s.Validate(WithValidateLevel(level))
					if want == "" {
						require.NoError(t, err, level)
					} else {
						require.ErrorContains(t, err, want, level)
					}
				}
				s, err := ParseSchema(raw)
				require.NoError(t, err)
				got, warning := s.Canonical()
				if tc.lite == cycle {
					require.Equal(t, "{}", got)
					require.ErrorContains(t, warning, cycle)
				} else {
					require.JSONEq(t, strings.Replace(raw, "0.5", "0", 1), got)
				}
			})
		}
	}
}

func TestRecursiveArrayFromGoSchema(t *testing.T) {
	s := Schema{Type: Array, MinItems: float64(4294967297), Items: SchemaDict{Ref: "#"}}
	require.ErrorContains(t, s.Validate(WithValidateLevel(ValidateLevelLite)), "infinite recursion")
}

func TestCanonicalCountConflictsAndWarnings(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"type":"string","minLength":5,"maxLength":2.5,"description":"x"}`, `{"type":"string","description":"x"}`},
		{`{"type":"array","minItems":5,"maxItems":2.5,"items":{"type":"string"}}`, `{"type":"array","items":{"type":"string"}}`},
		{`{"type":"string","minLength":2.9,"maxLength":2.1}`, `{"type":"string","minLength":2,"maxLength":2}`},
	} {
		s, err := ParseSchema(tc.raw)
		require.NoError(t, err)
		got, warning := s.Canonical()
		require.Error(t, warning)
		require.JSONEq(t, tc.want, got)
	}
	s, err := ParseSchema(`{"type":["integer","integer"],"minimum":1.2,"maximum":1.8}`)
	require.NoError(t, err)
	got, warning := s.Canonical()
	require.True(t, IsSchemaError(warning))
	require.ErrorContains(t, warning, "duplicate types")
	require.ErrorContains(t, warning, "integer interval contains no integer")
	require.JSONEq(t, `{"type":["integer"],"minimum":1.2,"maximum":1.8}`, got)
	out, err := ParseSchema(got)
	require.NoError(t, err)
	for _, level := range []ValidateLevel{ValidateLevelStrict, ValidateLevelUltra} {
		require.ErrorContains(t, out.Validate(WithValidateLevel(level)), "not a valid integer")
	}
}

func TestCompareMalformedBounds(t *testing.T) {
	for _, bad := range []any{nil, "3", false, json.Number("invalid"), math.NaN(), math.Inf(1)} {
		_, ok := compareBounds(bad, 0.0)
		require.False(t, ok)
		_, ok = compareBounds(0.0, bad)
		require.False(t, ok)
		require.Equal(t, -1.0, stricterBound(bad, -1.0, true))
		require.Equal(t, 1.0, stricterBound(1.0, bad, false))
	}
}

func TestCanonicalMixedIntegerBoundKeepsSiblings(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"type":"object","properties":{"keep":{"type":"string"},"x":{"type":["integer","number"],"enum":[1,2],"minimum":1.5}}}`, `{"type":"object","properties":{"keep":{"type":"string"},"x":{}}}`},
		{`{"anyOf":[{"type":["number","integer"],"enum":[1,2],"maximum":2.5},{"type":"string"}]}`, `{"anyOf":[{},{"type":"string"}]}`},
	} {
		s, err := ParseSchema(tc.raw)
		require.NoError(t, err)
		got, warning := s.Canonical()
		require.Error(t, warning)
		require.JSONEq(t, tc.want, got)
	}
}

func TestLocalRefPreservesExactBounds(t *testing.T) {
	for _, raw := range []string{
		`{"definitions":{"N":{"type":"integer","minimum":1.0000000000000000001}},"$ref":"#/definitions/N"}`,
		`{"components":{"schemas":{"N":{"type":"integer","minimum":1.0000000000000000001}}},"$ref":"#/components/schemas/N"}`,
		`{"custom":[{"a/b":{"type":"integer","minimum":1.0000000000000000001}}],"$ref":"#/custom/0/a~1b"}`,
	} {
		s, err := ParseSchema(raw)
		require.NoError(t, err)
		require.NoError(t, s.Validate(WithValidateLevel(ValidateLevelStrict)))
		got, _ := s.Canonical()
		require.JSONEq(t, `{"type":"integer","minimum":2}`, got)
	}

	// Only the referenced schema carries exact bounds. An instance stored in its
	// default and an unreferenced object in the same container keep float64s.
	parsed, err := ParseSchema(`{"defs":[{"minimum":1.0000000000000000001,"default":{"minimum":1.0000000000000000001}},{"minimum":1.0000000000000000001}],"$ref":"#/defs/0"}`)
	require.NoError(t, err)
	require.Equal(t, "#/defs/0", parsed[Ref])
	objects := parsed["defs"].(SchemaList)
	target := objects[0].(SchemaDict)
	require.Equal(t, json.Number("1.0000000000000000001"), target[Minimum])
	require.Equal(t, 1.0, target[Default].(SchemaDict)[Minimum])
	require.Equal(t, 1.0, objects[1].(SchemaDict)[Minimum])

	s, err := ParseSchema(`{"definitions":{"N":{"type":"array","minItems":9007199254740993,"items":{"$ref":"#/definitions/N"}}},"$ref":"#/definitions/N"}`)
	require.NoError(t, err)
	require.ErrorContains(t, s.Validate(WithValidateLevel(ValidateLevelLite)), "infinite recursion")
	got, warning := s.Canonical()
	require.Equal(t, "{}", got)
	require.ErrorContains(t, warning, "infinite recursion")
}

func TestCountConflictAboveFloatPrecision(t *testing.T) {
	for _, raw := range []string{
		`{"type":"string","minLength":9007199254740993,"maxLength":9007199254740992}`,
		`{"type":"array","items":{"type":"string"},"minItems":9007199254740993,"maxItems":9007199254740992}`,
	} {
		s, err := ParseSchema(raw)
		require.NoError(t, err)
		for _, level := range []ValidateLevel{ValidateLevelStrict, ValidateLevelUltra} {
			require.NoError(t, s.Validate(WithValidateLevel(level)))
		}
		require.NoError(t, s.Validate(WithValidateLevel(ValidateLevelLite)))
		got, warning := s.Canonical()
		require.ErrorContains(t, warning, "outside native int range")
		out, err := ParseSchema(got)
		require.NoError(t, err)
		require.Equal(t, s, out)
	}
}

func TestDirectValidationOfNegativeRecursiveCount(t *testing.T) {
	raw := `{"type":"array","minItems":-4294967295,"items":{"$ref":"#"}}`
	s, err := ParseSchema(raw)
	require.NoError(t, err)
	for _, level := range []ValidateLevel{ValidateLevelLoose, ValidateLevelLite} {
		require.NoError(t, s.Validate(WithValidateLevel(level)), level)
	}
	got, warning := s.Canonical()
	require.Equal(t, "{}", got)
	require.ErrorContains(t, warning, "infinite recursion")
}

func TestSchemaSizeWithRetainedNumericLiteral(t *testing.T) {
	const size = 64
	// Use number so the boundary itself is valid at all validation levels.
	raw := `{"type":"number","minimum":1.` + strings.Repeat("0", size) + `1}`
	s, err := ParseSchema(raw)
	require.NoError(t, err)
	over, err := ParseSchema(`{"type":"number","description":"` + strings.Repeat("x", size) + `","minimum":1.0000000000000000001}`)
	require.NoError(t, err)
	for _, level := range []ValidateLevel{ValidateLevelLite, ValidateLevelStrict, ValidateLevelUltra} {
		opts := []SchemaValidatorOption{WithValidateLevel(level), WithMaxSchemaSize(size)}
		require.NoError(t, s.Validate(opts...), level)
		require.ErrorContains(t, over.Validate(opts...), "schema exceeds maximum allowed size")
	}
	v := newSchemaValidator(WithValidateLevel(ValidateLevelUltra), WithMaxSchemaSize(size))
	got, warning := v.CanonicalWithMaxAttempts(s, 20)
	require.Equal(t, "{}", got)
	require.ErrorContains(t, warning, "schema exceeds maximum allowed size")
	require.Contains(t, s[Minimum].(json.Number).String(), strings.Repeat("0", size))
}

func TestLongIntegerBoundFitsAfterSimplification(t *testing.T) {
	const size = 96
	raw := `{"type":"object","properties":{"keep":{"type":"string"},"x":{"type":"integer","minimum":1.` + strings.Repeat("0", size) + `1}}}`
	s, err := ParseSchema(raw)
	require.NoError(t, err)
	for _, level := range []ValidateLevel{ValidateLevelLoose, ValidateLevelLite, ValidateLevelStrict, ValidateLevelUltra} {
		require.NoError(t, s.Validate(WithValidateLevel(level), WithMaxSchemaSize(size)), level)
	}
	v := newSchemaValidator(WithValidateLevel(ValidateLevelUltra), WithMaxSchemaSize(size))
	got, warning := v.CanonicalWithMaxAttempts(s, 20)
	require.Error(t, warning)
	require.JSONEq(t, `{"type":"object","properties":{"keep":{"type":"string"},"x":{"type":"integer","minimum":2}}}`, got)
}

func TestDirectNumericRangeComparedAtInputPrecision(t *testing.T) {
	s, err := ParseSchema(`{"type":"number","minimum":1.0000000000000000001,"maximum":1}`)
	require.NoError(t, err)
	for _, level := range []ValidateLevel{ValidateLevelLoose, ValidateLevelLite, ValidateLevelStrict, ValidateLevelUltra} {
		require.NoError(t, s.Validate(WithValidateLevel(level)), level)
	}
	got, warning := s.Canonical()
	require.Equal(t, "{}", got)
	require.ErrorContains(t, warning, "cannot be greater than")
}

func TestNullableNumericEnumOrderIndependent(t *testing.T) {
	validSchemas := []string{
		`{"type":["integer","null"],"enum":[1,null]}`,
		`{"type":["null","integer"],"enum":[1,null]}`,
		`{"type":["integer","null"],"enum":[null,1]}`,
		`{"type":["integer","null"],"enum":[null]}`,
		`{"type":["number","null"],"enum":[1,1.5,null]}`,
		`{"type":["null","number"],"enum":[1,1.5,null]}`,
		`{"type":["number","null"],"enum":[null]}`,
		`{"type":"object","properties":{"a":{"type":["integer","null"],"enum":[1,null]},"b":{"type":"string"}}}`,
		`{"anyOf":[{"type":["number","null"],"enum":[1.5,null]},{"type":"string"}]}`,
	}

	levels := []ValidateLevel{
		ValidateLevelLoose,
		ValidateLevelLite,
		ValidateLevelStrict,
		ValidateLevelUltra,
		ValidateLevelTest,
		ValidateLevelDefault,
	}

	for _, raw := range validSchemas {
		t.Run(raw, func(t *testing.T) {
			for _, level := range levels {
				s, err := ParseSchema(raw)
				require.NoError(t, err)
				require.NoError(t, s.Validate(WithValidateLevel(level)), "level=%s", level)
			}

			s, err := ParseSchema(raw)
			require.NoError(t, err)
			got, warning := s.Canonical()
			require.NoError(t, warning)
			require.JSONEq(t, raw, got)

			parsed, err := ParseSchema(got)
			require.NoError(t, err)
			again, warning := parsed.Canonical()
			require.NoError(t, warning)
			require.Equal(t, got, again)
		})
	}

	t.Run("ref type intersection sorting integer before null", func(t *testing.T) {
		raw := `{"type":"object","properties":{"a":{"type":["null","number"],"$ref":"#/$defs/I"}},"$defs":{"I":{"type":["null","integer"],"enum":[1,null]}}}`
		s, err := ParseSchema(raw)
		require.NoError(t, err)
		got, warning := s.Canonical()
		require.NoError(t, warning)
		require.JSONEq(t, `{"type":"object","properties":{"a":{"type":["integer","null"],"enum":[1,null]}}}`, got)
	})
}

func TestCanonicalNumericEnumIntersectsWithType(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		want     string
		ultraErr string
	}{
		{
			name:     "integer enum drops fractional and string values",
			raw:      `{"type":"integer","enum":[1,1.5,"bad"]}`,
			want:     `{"type":"integer","enum":[1]}`,
			ultraErr: "not a valid integer",
		},
		{
			name:     "number enum drops string values",
			raw:      `{"type":"number","enum":[1,"bad"]}`,
			want:     `{"type":"number","enum":[1]}`,
			ultraErr: "not a valid number",
		},
		{
			name:     "number enum drops boolean values",
			raw:      `{"type":"number","enum":[1,2,true]}`,
			want:     `{"type":"number","enum":[1,2]}`,
			ultraErr: "not a valid number",
		},
		{
			name:     "integer enum with no valid values drops only enum",
			raw:      `{"type":"integer","enum":[1.5,"bad"]}`,
			want:     `{"type":"integer"}`,
			ultraErr: "not a valid integer",
		},
		{
			name:     "number enum with no valid values drops only enum",
			raw:      `{"type":"number","enum":["bad",true]}`,
			want:     `{"type":"number"}`,
			ultraErr: "not a valid number",
		},
		{
			name:     "nullable integer enum integer-first drops mismatched values",
			raw:      `{"type":["integer","null"],"enum":[1,1.5,"bad",null]}`,
			want:     `{"type":["integer","null"],"enum":[1,null]}`,
			ultraErr: "does not match any type",
		},
		{
			name:     "nullable integer enum null-first drops mismatched values",
			raw:      `{"type":["null","integer"],"enum":[1,1.5,"bad",null]}`,
			want:     `{"type":["null","integer"],"enum":[1,null]}`,
			ultraErr: "does not match any type",
		},
		{
			name:     "nullable number enum drops mismatched values",
			raw:      `{"type":["number","null"],"enum":[1.5,"bad",null]}`,
			want:     `{"type":["number","null"],"enum":[1.5,null]}`,
			ultraErr: "does not match any type",
		},
		{
			name:     "nullable integer enum with no matching values drops only enum",
			raw:      `{"type":["integer","null"],"enum":[1.5,"bad"]}`,
			want:     `{"type":["integer","null"]}`,
			ultraErr: "does not match any type",
		},
		{
			name:     "nested object property keeps sibling properties",
			raw:      `{"type":"object","properties":{"a":{"type":"integer","enum":[1,1.5,"bad"]},"b":{"type":"string"}}}`,
			want:     `{"type":"object","properties":{"a":{"type":"integer","enum":[1]},"b":{"type":"string"}}}`,
			ultraErr: "not a valid integer",
		},
		{
			name:     "root-level items degrades locally",
			raw:      `{"type":"array","items":{"type":"integer","enum":[1,1.5,"bad"]}}`,
			want:     `{"type":"array","items":{"type":"integer","enum":[1]}}`,
			ultraErr: "not a valid integer",
		},
		{
			name:     "root-level anyOf branch degrades locally",
			raw:      `{"anyOf":[{"type":"integer","enum":[1,1.5,"bad"]},{"type":"string"}]}`,
			want:     `{"anyOf":[{"type":"integer","enum":[1]},{"type":"string"}]}`,
			ultraErr: "not a valid integer",
		},
		{
			name:     "dotted property name degrades locally",
			raw:      `{"type":"object","properties":{"a.b":{"type":"integer","enum":[1,1.5,"bad"]},"keep":{"type":"string"}}}`,
			want:     `{"type":"object","properties":{"a.b":{"type":"integer","enum":[1]},"keep":{"type":"string"}}}`,
			ultraErr: "not a valid integer",
		},
		{
			name:     "brace property name degrades locally",
			raw:      `{"type":"object","properties":{"{x}":{"type":["number","null"],"enum":[1.5,"bad",null]},"keep":{"type":"string"}}}`,
			want:     `{"type":"object","properties":{"{x}":{"type":["number","null"],"enum":[1.5,null]},"keep":{"type":"string"}}}`,
			ultraErr: "does not match any type",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, level := range []ValidateLevel{ValidateLevelLoose, ValidateLevelLite, ValidateLevelStrict} {
				s, err := ParseSchema(tc.raw)
				require.NoError(t, err)
				require.NoError(t, s.Validate(WithValidateLevel(level)), "level=%s", level)
			}

			for _, level := range []ValidateLevel{ValidateLevelUltra, ValidateLevelTest, ValidateLevelDefault} {
				s, err := ParseSchema(tc.raw)
				require.NoError(t, err)
				err = s.Validate(WithValidateLevel(level))
				require.Error(t, err, "level=%s", level)
				if tc.ultraErr != "" {
					require.ErrorContains(t, err, tc.ultraErr, "level=%s", level)
				}
			}

			s, err := ParseSchema(tc.raw)
			require.NoError(t, err)
			got, warning := s.Canonical()
			require.Error(t, warning)
			require.JSONEq(t, tc.want, got)

			parsed, err := ParseSchema(got)
			require.NoError(t, err)
			require.NoError(t, parsed.Validate(WithValidateLevel(ValidateLevelUltra)))
			again, secondWarn := parsed.Canonical()
			require.NoError(t, secondWarn)
			require.Equal(t, got, again)
		})
	}

	t.Run("non-finite Go floats in numeric enums are filtered out", func(t *testing.T) {
		intSchema := Schema{
			Type: Integer,
			Enum: SchemaList{1.0, math.Inf(1), math.Inf(-1), math.NaN()},
		}
		require.ErrorContains(t, intSchema.Validate(WithValidateLevel(ValidateLevelUltra)), "not a valid integer")
		got, warning := intSchema.Canonical()
		require.Error(t, warning)
		require.JSONEq(t, `{"type":"integer","enum":[1]}`, got)

		numSchema := Schema{
			Type: Number,
			Enum: SchemaList{1.5, math.NaN(), math.Inf(1)},
		}
		require.ErrorContains(t, numSchema.Validate(WithValidateLevel(ValidateLevelUltra)), "NaN or Infinity")
		got, warning = numSchema.Canonical()
		require.Error(t, warning)
		require.JSONEq(t, `{"type":"number","enum":[1.5]}`, got)
	})
}

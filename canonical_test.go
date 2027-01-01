package walle

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestCanonicalWithAutoFix(t *testing.T) {
	tests := []struct {
		name             string
		invalidSchema    string
		simplifiedSchema string
	}{
		{
			name: "invalid_properties_type_0",
			invalidSchema: `{
				"type": "object",
				"properties": "invalid_string"
			}`,
			simplifiedSchema: `{
				"type": "object"
			}`,
		},
		{
			name: "invalid_properties_type_1",
			invalidSchema: `{
				"type": "object",
				"properties": "invalid_string",
				"required": "invalid_string"
			}`,
			simplifiedSchema: `{
				"type": "object"
			}`,
		},
		{
			name: "invalid_properties_type_2",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": "object",
						"properties": {
							"last": {
								"type": "string",
								"properties": "invalid_string"
							}
						}
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": "object",
						"properties": {
							"last": {
								"type": "string"
							}
						}
					}
				}
			}`,
		},
		{
			name: "invalid_required_type",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {"type": "string"}
				},
				"required": "invalid_string"
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {"type": "string"}
				}
			}`,
		},
		{
			name: "invalid_eum_type",
			invalidSchema: `{
				"type": "string",
				"enum": "invalid_string"
			}`,
			simplifiedSchema: `{
				"type": "string"
			}`,
		},
		{
			name: "invalid_eum_type_1",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": "string",
						"enum": "invalid_string"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": "string"
					}
				}
			}`,
		},
		{
			name: "invalid_eum_type_2",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": ["null"],
						"enum": [false]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": ["null"]
					}
				}
			}`,
		},
		{
			name: "invalid_defs_type",
			invalidSchema: `{
				"type": "null",
				"$defs": 123
			}`,
			simplifiedSchema: `{
				"type": "null"
			}`,
		},
		{
			name: "invalid_additional_properties_type",
			invalidSchema: `{
				"type": "object",
				"additionalProperties": "invalid"
			}`,
			simplifiedSchema: `{
				"type": "object"
			}`,
		},
		{
			name: "multiple_invalid_fields_0",
			invalidSchema: `{
				"type": "object",
				"properties": "invalid",
				"required": "invalid",
				"enum": "invalid",
				"$defs": 123,
				"additionalProperties": "invalid"
			}`,
			simplifiedSchema: `{
				"type": "object"
			}`,
		},
		{
			name: "multiple_invalid_fields_1",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"x": {
						"type": "object",
						"properties": "invalid",
						"required": "invalid",
						"additionalProperties": "invalid"
					},
					"y": {
						"type": "string",
						"enum": "invalid"
					},
					"z": {
						"type": "array",
						"items": "invalid"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"x": {
						"type": "object"
					},
					"y": {
						"type": "string"
					},
					"z": {
						"type": "array"
					}
				}
			}`,
		},
		{
			// "$ref":"#" points at a root typed as object while the sibling asks for a
			// string, so nothing can satisfy both. Dropping only the sibling type used
			// to leave "$ref":"#" behind, which retypes the field to object and
			// inverts what the schema asked for. Degrading to {} keeps the field
			// unconstrained instead of quietly asserting the opposite type.
			name: "unsatisfiable_type_with_ref",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"user": {
						"$ref": "#",
						"type": "string"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"user": {}
				}
			}`,
		},
		// only work in ultra mode
		// {
		// 	name: "duplicate_type",
		// 	invalidSchema: `{
		// 		"type": ["string", "string"]
		// 	}`,
		// 	simplifiedSchema: `{
		// 		"type": ["string"]
		// 	}`,
		// },
		// {
		// 	name: "duplicate_items_in_required_array",
		// 	invalidSchema: `{
		// 		"type": "object",
		// 		"properties": {
		// 			"name": {"type": "string"}
		// 		},
		// 		"required": ["name", "name"]
		// 	}`,
		// 	simplifiedSchema: `{
		// 		"type": "object",
		// 		"properties": {
		// 			"name": {"type": "string"}
		// 		},
		// 		"required": ["name"]
		// 	}`,
		// },
		{
			name:             "invalid_type_0",
			invalidSchema:    `{"type": 123}`,
			simplifiedSchema: `{}`,
		},
		{
			name: "invalid_type_1",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"user": {
						"type": "xxx"
					},
					"addr": {
						"type": "object",
						"properties": {
							"city": {
								"type": "invalid_type"
							}
						}
					},
					"age": {
						"type": "integer"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"user": {
					},
					"addr": {
						"type": "object",
						"properties": {
							"city": {}
						}
					},
					"age": {
						"type": "integer"
					}
				}
			}`,
		},
		{
			name:             "invalid_type_2",
			invalidSchema:    `{"type": "invalid"}`,
			simplifiedSchema: `{}`,
		},
		{
			name: "invalid_type_3",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"user": {
						"type": "xxx"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"user": {}
				}
			}`,
		},
		{
			name: "invalid_type_4",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"x": {"type": null}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"x": {}
				}
			}`,
		},
		{
			name: "invalid_type_5",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {"type": "xxx"},
					"age": {"type": "integer"}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {},
					"age": {"type": "integer"}
				}
			}`,
		},
		{
			name: "invalid_properties_key_0",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"user": {
						"type": "xxx"
					},
					"required": {
						"type": "object",
						"properties": {
							"city": {
								"type": "invalid_type"
							}
						}
					},
					"age": {
						"type": "integer"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
				}
			}`,
		},
		{
			name: "invalid_properties_key_1",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"user": {
						"type": "xxx"
					},
					"addr": {
						"type": "object",
						"properties": {
							"city": {
								"type": "string"
							},
							"street": {
								"type": "object",
								"properties": {
									"door": {
										"type": "string"
									},
									"required": {
										"type": "string"
									}
								}
							}
						}
					},
					"age": {
						"type": "integer"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"user": {},
					"addr": {
						"type": "object",
						"properties": {
							"city": {
								"type": "string"
							},
							"street": {
								"type": "object",
								"properties": {
								}
							}
						}
					},
					"age": {
						"type": "integer"
					}
				}
			}`,
		},
		{
			name: "invalid_property_schema_must_be_an_object",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"$ref": "#/$defs/User"
					},
					"minLength": 10
				},
				"$defs": {
					"User": {
						"anyOf": [
							{"type": "string"},
							{"type": "object",
								"properties": {
									"name": {"type": "string"}
								}
							}
						]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
				},
				"$defs": {
					"User": {
						"anyOf": [
							{"type": "string"},
							{"type": "object",
								"properties": {
									"name": {"type": "string"}
								}
							}
						]
					}
				}
			}`,
		},
		{
			name: "items_in_required_array_must_be_strings",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {"type": "string"}
				},
				"required": ["name", 123]
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {"type": "string"}
				}
			}`,
		},
		{
			// Only the unusable entry goes; "name" is declared and genuinely required,
			// so releasing it along with the empty string would loosen the schema.
			name: "property_names_in_required_array_cannot_be_empty",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {"type": "string"}
				},
				"required": ["name", ""]
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {"type": "string"}
				},
				"required": ["name"]
			}`,
		},
		{
			name: "type_list_with_enum_0",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": ["string",  "boolean"],
						"enum": [false, true]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {}
				}
			}`,
		},
		{
			name: "type_list_with_enum_1",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": ["object",  "null"],
						"enum": [null]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {}
				}
			}`,
		},
		{
			name: "complex_case_0",
			invalidSchema: `{
				"properties": {
					"start_url": {
						"anyOf": [
							{
								"type": "string"
							},
							{
								"type": "null"
							}
						],
						"description": "The URL to navigate to after the browser\nlaunches. If not provided, the browser will open with a blank\npage. (default: :obj:None)",
						"type": [
							"null"
						]
					}
				},
				"type": "object",
				"additionalProperties": false,
				"required": [
					"start_url"
				]
			}`,
			// The outer "type":["null"] applies on top of whichever branch matches, so
			// the string branch can never be reached and is dropped. Keeping it would
			// let the property accept strings that the outer type ruled out.
			simplifiedSchema: `{
				"properties": {
					"start_url": {
						"anyOf": [
							{
								"type": "null"
							}
						],
						"description": "The URL to navigate to after the browser\nlaunches. If not provided, the browser will open with a blank\npage. (default: :obj:None)"
					}
				},
				"type": "object",
				"additionalProperties": false,
				"required": [
					"start_url"
				]
			}`,
		},
		{
			name: "complex_case_1",
			invalidSchema: `{
				"properties": {
					"textElements": {
					"type": "array",
					"items": {
						"anyOf": [
						{
							"description": "Regular text element with optional styling.",
							"properties": {
							"text": {
								"type": "string",
								"description": "Text content. Provide plain text without markdown syntax; use style object for formatting."
							}
							},
							"type": "object",
							"required": [
							"text"
							],
							"additionalProperties": false
						},
						{
							"description": "Mathematical equation element with optional styling.",
							"properties": {
							"style": {
								"$ref": "#\/properties\/textElements\/items\/anyOf\/0\/properties\/style"
							},
							"equation": {
								"type": "string",
								"description": "Mathematical equation content. The formula or expression to display. Format: LaTeX."
							}
							},
							"type": "object",
							"required": [
							"equation"
							],
							"additionalProperties": false
						}
						]
					},
					"description": "Array of text content objects. A block can contain multiple text segments with different styles. Example: [{text:\"Hello\",style:{bold:true}},{text:\" World\",style:{italic:true}}]"
					}
				},
				"type": "object",
				"required": [
					"textElements"
				],
				"additionalProperties": false
			}`,
			simplifiedSchema: `{
				"properties": {
					"textElements": {
					"type": "array",
					"items": {
						"anyOf": [
						{
							"description": "Regular text element with optional styling.",
							"properties": {
							"text": {
								"type": "string",
								"description": "Text content. Provide plain text without markdown syntax; use style object for formatting."
							}
							},
							"type": "object",
							"required": [
							"text"
							],
							"additionalProperties": false
						},
						{
							"description": "Mathematical equation element with optional styling.",
							"properties": {
							"style": {
							},
							"equation": {
								"type": "string",
								"description": "Mathematical equation content. The formula or expression to display. Format: LaTeX."
							}
							},
							"type": "object",
							"required": [
							"equation"
							],
							"additionalProperties": false
						}
						]
					},
					"description": "Array of text content objects. A block can contain multiple text segments with different styles. Example: [{text:\"Hello\",style:{bold:true}},{text:\" World\",style:{italic:true}}]"
					}
				},
				"type": "object",
				"required": [
					"textElements"
				],
				"additionalProperties": false
			}`,
		},
		{
			name: "invalid_ref_type_0",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {"$ref": 123}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {}
				}
			}`,
		},
		{
			name: "defs_properties_name_0",
			invalidSchema: `{
				"type": "object",
				"$defs": {
					"": {"type": "string"}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"$defs": {
				}
			}`,
		},
		{
			name: "defs_properties_name_1",
			invalidSchema: `{
				"$defs": {
					"positive/integer": {
						"type": "integer"
					},
					"x": {
						"type": "object"
					}
				},
				"type": "object"
			}`,
			simplifiedSchema: `{
				"type": "object",
				"$defs": {
					"x": {"type": "object"}
				}
			}`,
		},
		{
			name: "invalid_ref_type_1",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {"$ref": "#/invalid/path"}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {}
				}
			}`,
		},
		{
			name: "invalid_ref_type_2",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"$ref": "#/$defs/"
					}
				},
				"$defs": {
					"User": {
						"anyOf": [
							{"type": "string"},
							{"type": "object",
								"properties": {
									"name": {"type": "string"}
								}
							}
						]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {}
				},
				"$defs": {
					"User": {
						"anyOf": [
							{"type": "string"},
							{"type": "object",
								"properties": {
									"name": {"type": "string"}
								}
							}
						]
					}
				}
			}`,
		},
		{
			name: "invalid_ref_type_3",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"parent": {
						"$ref": "#/$defs/NonExistent"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"parent": {}
				}
			}`,
		},
		{
			name: "invalid_description_type",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": "object",
						"description": 123
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": "object"
					}
				}
			}`,
		},
		{
			name: "invalid_anyOf_type_0",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": "object",
						"anyOf": 123
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {
					}
				}
			}`,
		},
		{
			name:             "invalid_anyOf_type_1",
			invalidSchema:    `{"anyOf": "not an array"}`,
			simplifiedSchema: `{}`,
		},
		{
			name: "invalid_defs_schema_type_0",
			invalidSchema: `{
				"type": "object",
				"$defs": {
					"User": "not an object"
				}
			}`,
			simplifiedSchema: `{
				"type": "object"
			}`,
		},
		{
			name: "invalid_defs_schema_type_1",
			invalidSchema: `{
				"type": "object",
				"$defs": "not an object"
			}`,
			simplifiedSchema: `{
				"type": "object"
			}`,
		},
		{
			name: "invalid_id_type",
			invalidSchema: `{
				"$id": 123,
				"type": "object"
			}`,
			simplifiedSchema: `{"type": "object"}`,
		},
		// only work in ultra mode
		// {
		// 	name: "negative_items_val_0",
		// 	invalidSchema: `{
		// 		"type": "array",
		// 		"items": {"type": "string"},
		// 		"minItems": -1,
		// 		"maxItems": 5
		// 	}`,
		// 	simplifiedSchema: `{
		// 		"type": "array",
		// 		"items": {"type": "string"},
		// 		"minItems": 0,
		// 		"maxItems": 5
		// 	}`,
		// },
		// {
		// 	name: "negative_items_val_1",
		// 	invalidSchema: `{
		// 		"type": "array",
		// 		"items": {"type": "string"},
		// 		"minItems": -1,
		// 		"maxItems": -2
		// 	}`,
		// 	simplifiedSchema: `{
		// 		"type": "array",
		// 		"items": {"type": "string"},
		// 		"minItems": 0,
		// 		"maxItems": 9223372036854775807
		// 	}`,
		// },
		// {
		// 	name: "negative_items_val_2",
		// 	invalidSchema: `{
		// 		"type": "array",
		// 		"items": {"type": "string"},
		// 		"minItems": 10,
		// 		"maxItems": 5
		// 	}`,
		// 	simplifiedSchema: `{
		// 		"type": "array",
		// 		"items": {"type": "string"}
		// 	}`,
		// },
		// {
		// 	name: "negative_length_val_0",
		// 	invalidSchema: `{
		// 		"type": "string",
		// 		"minLength": -1,
		// 		"maxLength": 5
		// 	}`,
		// 	simplifiedSchema: `{
		// 		"type": "string",
		// 		"minLength": 0,
		// 		"maxLength": 5
		// 	}`,
		// },
		// {
		// 	name: "negative_length_val_1",
		// 	invalidSchema: `{
		// 		"type": "string",
		// 		"minLength": -1,
		// 		"maxLength": -2
		// 	}`,
		// 	simplifiedSchema: `{
		// 		"type": "string",
		// 		"minLength": 0,
		// 		"maxLength": 9223372036854775807
		// 	}`,
		// },
		// {
		// 	name: "negative_length_val_2",
		// 	invalidSchema: `{
		// 		"type": "string",
		// 		"minLength": 10,
		// 		"maxLength": 5
		// 	}`,
		// 	simplifiedSchema: `{
		// 		"type": "string"
		// 	}`,
		// },
		// {
		// 	name: "miminum_greater_than_maximum",
		// 	invalidSchema: `{
		// 		"type": "number",
		// 		"minimum": 10,
		// 		"maximum": 5
		// 	}`,
		// 	simplifiedSchema: `{
		// 		"type": "number"
		// 	}`,
		// },
		{
			// The outer minLength applies on top of whichever branch matches, so it
			// is pushed into both; the branch asking for 10 keeps the stricter 20.
			// The outer description carries no constraint and is simply dropped.
			name: "conflicting_keywords_expand_anyOf_0",
			invalidSchema: `{
				"description": "xxx",
				"minLength": 20,
				"anyOf": [
					{
						"description": "yyy",
						"type": "string",
						"minLength": 20
					},
					{
						"description": "zzz",
						"type": "string",
						"minLength": 10
					}
				]
			}`,
			simplifiedSchema: `{
				"anyOf": [
					{
						"description": "yyy",
						"type": "string",
						"minLength": 20
					},
					{
						"description": "zzz",
						"type": "string",
						"minLength": 20
					}
				]
			}`,
		},
		{
			name: "conflicting_keywords_expand_anyOf_1",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"description": "xxx",
						"minLength": 20,
						"anyOf": [
							{
								"description": "yyy",
								"type": "string",
								"minLength": 20
							},
							{
								"description": "zzz",
								"type": "string",
								"minLength": 10
							}
						]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"anyOf": [
							{
								"description": "yyy",
								"type": "string",
								"minLength": 20
							},
							{
								"description": "zzz",
								"type": "string",
								"minLength": 20
							}
						]
					}
				}
			}`,
		},
		{
			name: "invalid_type_array_0",
			invalidSchema: `{
				"type": ["string", ["number"]]
			}`,
			simplifiedSchema: `{}`,
		},
		{
			name: "invalid_type_array_1",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": ["string", ["number"]]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {}
				}
			}`,
		},
		{
			name:             "invalid_type_array_2",
			invalidSchema:    `{"type": []}`,
			simplifiedSchema: `{}`,
		},
		{
			name: "invalid_type_array_3",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"type": []
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {}
				}
			}`,
		},
		{
			name: "invalid_minLength_string_value",
			invalidSchema: `{
				"type": "string",
				"minLength": "1"
			}`,
			simplifiedSchema: `{
				"type": "string"
			}`,
		},
		{
			name: "enum_without_type_in_anyOf_branch",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"size": {
						"anyOf": [
							{"enum": ["1024x1024", "1536x1024", "auto"]},
							{"pattern": "^[1-9][0-9]*x[1-9][0-9]*$"}
						]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"size": {
						"anyOf": [
							{"type": "string", "enum": ["1024x1024", "1536x1024", "auto"]},
							{"type": "string", "pattern": "^[1-9][0-9]*x[1-9][0-9]*$"}
						]
					}
				}
			}`,
		},
		{
			name: "pattern_without_type",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"size": {"pattern": "^[1-9][0-9]*x[1-9][0-9]*$"}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"size": {"type": "string", "pattern": "^[1-9][0-9]*x[1-9][0-9]*$"}
				}
			}`,
		},
		{
			name:             "enum_without_type_at_root",
			invalidSchema:    `{"enum": ["a", "b"]}`,
			simplifiedSchema: `{"type": "string", "enum": ["a", "b"]}`,
		},
		{
			name: "enum_without_type_number_values",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"n": {"enum": [1, 2.5]}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"n": {"type": "number", "enum": [1, 2.5]}
				}
			}`,
		},
		{
			name: "enum_without_type_boolean_values",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"flag": {"enum": [true, false]}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"flag": {"type": "boolean", "enum": [true, false]}
				}
			}`,
		},
		{
			name: "enum_without_type_mixed_values",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"v": {"enum": ["a", 1]}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"v": {}
				}
			}`,
		},
		{
			name: "enum_without_type_non_scalar_values",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"v": {"enum": [{"a": 1}]}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"v": {}
				}
			}`,
		},
		{
			name: "enum_without_type_null_values",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"v": {"enum": [null]}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"v": {"type": "null", "enum": [null]}
				}
			}`,
		},
		{
			name: "enum_without_type_in_defs_referenced",
			invalidSchema: `{
				"type": "object",
				"$defs": {"S": {"enum": ["a", "b"]}},
				"properties": {
					"v": {"$ref": "#/$defs/S"}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"$defs": {"S": {"type": "string", "enum": ["a", "b"]}},
				"properties": {
					"v": {"$ref": "#/$defs/S"}
				}
			}`,
		},
		{
			name: "default_value_is_not_rewritten",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"path": {"type": "string", "default": {"pattern": "*.go"}}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"path": {"type": "string", "default": {"pattern": "*.go"}}
				}
			}`,
		},
		{
			name: "properties_table_is_not_a_schema",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"pattern": {"type": "string"},
					"enum": {"enum": [1, 2]}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"pattern": {"type": "string"},
					"enum": {"type": "number", "enum": [1, 2]}
				}
			}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schema, err := ParseSchema(tt.invalidSchema)
			if err != nil {
				t.Fatalf("Failed to parse schema: %v", err)
			}

			result, _ := schema.Canonical()
			fixedSchema, err := ParseSchema(result)
			if err != nil {
				t.Errorf("Fixed schema is not valid JSON: %v", err)
				return
			}

			expectedSchema, err := ParseSchema(tt.simplifiedSchema)
			if err != nil {
				t.Errorf("Failed to parse simplified schema: %v", err)
				return
			}

			if !reflect.DeepEqual(expectedSchema, fixedSchema) {
				t.Errorf("Expected simplified schema: %s, but got: %s", expectedSchema, fixedSchema)
			}

			validator := newSchemaValidator(WithValidateLevel(ValidateLevelStrict))
			if err := validator.Validate(fixedSchema); err != nil {
				t.Errorf("Fixed schema should pass validation but failed: %v", err)
			}
		})
	}
}

func TestCanonicalCommonKeywordConflictSimplify(t *testing.T) {
	tests := []struct {
		name             string
		invalidSchema    string
		simplifiedSchema string
	}{
		{
			name: "ref_expansion_removes_outer_description_only",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"variantOptions": {
						"$ref": "#/$defs/VariantOptions",
						"description": "property-level description"
					}
				},
				"$defs": {
					"VariantOptions": {
						"type": "array",
						"description": "defs-level description"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"variantOptions": {
						"$ref": "#/$defs/VariantOptions"
					}
				},
				"$defs": {
					"VariantOptions": {
						"type": "array",
						"description": "defs-level description"
					}
				}
			}`,
		},
		{
			name: "anyOf_with_parent_removes_outer_description_only",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"description": "outer description",
						"anyOf": [
							{ "type": "string", "description": "branch description" }
						]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"anyOf": [
							{ "type": "string", "description": "branch description" }
						]
					}
				}
			}`,
		},
		{
			name: "anyOf_after_ref_expansion_removes_outer_description_only",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"$ref": "#/$defs/Foo",
						"description": "outer description"
					}
				},
				"$defs": {
					"Foo": {
						"anyOf": [
							{ "type": "string", "description": "branch description" }
						]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"$ref": "#/$defs/Foo"
					}
				},
				"$defs": {
					"Foo": {
						"anyOf": [
							{ "type": "string", "description": "branch description" }
						]
					}
				}
			}`,
		},
		{
			name: "chained_ref_removes_outer_defs_description_only",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"foo": { "$ref": "#/$defs/DoubleNested" }
				},
				"$defs": {
					"Simple": { "type": "string" },
					"Nested": {
						"$ref": "#/$defs/Simple",
						"description": "level 1 description"
					},
					"DoubleNested": {
						"$ref": "#/$defs/Nested",
						"description": "level 2 description"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"foo": { "$ref": "#/$defs/DoubleNested" }
				},
				"$defs": {
					"Simple": { "type": "string" },
					"Nested": {
						"$ref": "#/$defs/Simple",
						"description": "level 1 description"
					},
					"DoubleNested": {
						"$ref": "#/$defs/Nested"
					}
				}
			}`,
		},
		{
			name: "title_conflict_removes_outer_title_only",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"foo": {
						"$ref": "#/$defs/Foo",
						"title": "outer title"
					}
				},
				"$defs": {
					"Foo": { "type": "string", "title": "inner title" }
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"foo": { "$ref": "#/$defs/Foo" }
				},
				"$defs": {
					"Foo": { "type": "string", "title": "inner title" }
				}
			}`,
		},
		{
			name: "description_and_title_conflict_removes_both_outer_keys",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"foo": {
						"$ref": "#/$defs/Foo",
						"description": "outer description",
						"title": "outer title"
					}
				},
				"$defs": {
					"Foo": {
						"type": "string",
						"description": "inner description",
						"title": "inner title"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"foo": { "$ref": "#/$defs/Foo" }
				},
				"$defs": {
					"Foo": {
						"type": "string",
						"description": "inner description",
						"title": "inner title"
					}
				}
			}`,
		},
		{
			// A constraint and an annotation clashing at once are handled one at a
			// time: the constraint is pushed into the branch with the stricter value
			// winning, and the annotation's outer copy is dropped.
			name: "mixed_structural_conflict_distributes_and_drops_the_annotation",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"description": "xxx",
						"minLength": 20,
						"anyOf": [
							{ "type": "string", "description": "yyy", "minLength": 10 }
						]
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"name": {
						"anyOf": [
							{ "type": "string", "description": "yyy", "minLength": 20 }
						]
					}
				}
			}`,
		},
		{
			name: "multiple_property_conflicts_are_fixed_across_rounds",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"a": {
						"$ref": "#/$defs/A",
						"description": "outer a"
					},
					"b": {
						"$ref": "#/$defs/B",
						"description": "outer b"
					}
				},
				"$defs": {
					"A": { "type": "string", "description": "inner a" },
					"B": { "type": "number", "description": "inner b" }
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"a": { "$ref": "#/$defs/A" },
					"b": { "$ref": "#/$defs/B" }
				},
				"$defs": {
					"A": { "type": "string", "description": "inner a" },
					"B": { "type": "number", "description": "inner b" }
				}
			}`,
		},
		{
			name: "triple_chained_ref_requires_multiple_simplify_rounds",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"foo": { "$ref": "#/$defs/TripleNested" }
				},
				"$defs": {
					"Simple": { "type": "string" },
					"Nested": {
						"$ref": "#/$defs/Simple",
						"description": "level 1 description"
					},
					"DoubleNested": {
						"$ref": "#/$defs/Nested",
						"description": "level 2 description"
					},
					"TripleNested": {
						"$ref": "#/$defs/DoubleNested",
						"description": "level 3 description"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"foo": { "$ref": "#/$defs/TripleNested" }
				},
				"$defs": {
					"Simple": { "type": "string" },
					"Nested": {
						"$ref": "#/$defs/Simple",
						"description": "level 1 description"
					},
					"DoubleNested": {
						"$ref": "#/$defs/Nested"
					},
					"TripleNested": {
						"$ref": "#/$defs/DoubleNested"
					}
				}
			}`,
		},
		{
			name: "combined_ref_anyof_chained_common_keyword_conflicts",
			invalidSchema: `{
				"type": "object",
				"properties": {
					"variantOptions": {
						"$ref": "#/$defs/VariantOptions",
						"description": "prop variant outer desc",
						"title": "prop variant outer title"
					},
					"contact": {
						"description": "contact outer desc",
						"title": "contact outer title",
						"anyOf": [
							{
								"type": "string",
								"description": "contact branch desc",
								"title": "contact branch title"
							},
							{
								"type": "object",
								"description": "contact obj branch desc"
							}
						]
					},
					"profile": {
						"$ref": "#/$defs/Profile",
						"description": "profile outer desc"
					},
					"chained": {
						"$ref": "#/$defs/TripleNested"
					}
				},
				"$defs": {
					"VariantOptions": {
						"type": "array",
						"description": "defs variant inner desc",
						"title": "defs variant inner title"
					},
					"Profile": {
						"anyOf": [
							{
								"type": "string",
								"description": "profile branch desc",
								"minLength": 1
							},
							{ "type": "number" }
						]
					},
					"Simple": { "type": "string" },
					"Nested": {
						"$ref": "#/$defs/Simple",
						"description": "chain level 1 desc",
						"title": "chain level 1 title"
					},
					"DoubleNested": {
						"$ref": "#/$defs/Nested",
						"description": "chain level 2 desc",
						"title": "chain level 2 title"
					},
					"TripleNested": {
						"$ref": "#/$defs/DoubleNested",
						"description": "chain level 3 desc",
						"title": "chain level 3 title"
					}
				}
			}`,
			simplifiedSchema: `{
				"type": "object",
				"properties": {
					"variantOptions": {
						"$ref": "#/$defs/VariantOptions"
					},
					"contact": {
						"anyOf": [
							{
								"type": "string",
								"description": "contact branch desc",
								"title": "contact branch title"
							},
							{
								"type": "object",
								"description": "contact obj branch desc"
							}
						]
					},
					"profile": {
						"$ref": "#/$defs/Profile"
					},
					"chained": {
						"$ref": "#/$defs/TripleNested"
					}
				},
				"$defs": {
					"VariantOptions": {
						"type": "array",
						"description": "defs variant inner desc",
						"title": "defs variant inner title"
					},
					"Profile": {
						"anyOf": [
							{
								"type": "string",
								"description": "profile branch desc",
								"minLength": 1
							},
							{ "type": "number" }
						]
					},
					"Simple": { "type": "string" },
					"Nested": {
						"$ref": "#/$defs/Simple",
						"description": "chain level 1 desc",
						"title": "chain level 1 title"
					},
					"DoubleNested": {
						"$ref": "#/$defs/Nested"
					},
					"TripleNested": {
						"$ref": "#/$defs/DoubleNested"
					}
				}
			}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schema, err := ParseSchema(tt.invalidSchema)
			if err != nil {
				t.Fatalf("Failed to parse schema: %v", err)
			}

			result, _ := schema.Canonical()
			fixedSchema, err := ParseSchema(result)
			if err != nil {
				t.Errorf("Fixed schema is not valid JSON: %v", err)
				return
			}

			expectedSchema, err := ParseSchema(tt.simplifiedSchema)
			if err != nil {
				t.Errorf("Failed to parse simplified schema: %v", err)
				return
			}

			if !reflect.DeepEqual(expectedSchema, fixedSchema) {
				t.Errorf("Expected simplified schema: %s, but got: %s", expectedSchema, fixedSchema)
			}

			validator := newSchemaValidator(WithValidateLevel(ValidateLevelStrict))
			if err := validator.Validate(fixedSchema); err != nil {
				t.Errorf("Fixed schema should pass validation but failed: %v", err)
			}
		})
	}

	t.Run("exceeding_max_attempts_returns_empty_schema", func(t *testing.T) {
		schema, err := ParseSchema(`{
			"type": "object",
			"properties": {
				"foo": { "$ref": "#/$defs/TripleNested" }
			},
			"$defs": {
				"Simple": { "type": "string" },
				"Nested": {
					"$ref": "#/$defs/Simple",
					"description": "level 1 description"
				},
				"DoubleNested": {
					"$ref": "#/$defs/Nested",
					"description": "level 2 description"
				},
				"TripleNested": {
					"$ref": "#/$defs/DoubleNested",
					"description": "level 3 description"
				}
			}
		}`)
		if err != nil {
			t.Fatalf("Failed to parse schema: %v", err)
		}

		validator := newSchemaValidator(WithValidateLevel(ValidateLevelUltra))
		result, rawErr := validator.CanonicalWithMaxAttempts(schema, 1)
		if rawErr == nil {
			t.Fatal("expected validation error")
		}
		if result != "{}" {
			t.Errorf("Expected {}, but got: %s", result)
		}
	})
}

func TestCanonicalRemovesSchemaKeywordOnly(t *testing.T) {
	schema, err := ParseSchema(`{
		"type": "object",
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"properties": {
			"command": {
				"type": "string",
				"$schema": "https://json-schema.org/draft/2020-12/schema"
			}
		},
		"required": ["command"]
	}`)
	if err != nil {
		t.Fatalf("Failed to parse schema: %v", err)
	}

	result, warnErr := schema.Canonical()
	if warnErr == nil {
		t.Fatal("expected warning after simplifying $schema")
	}
	if result == "{}" {
		t.Fatalf("expected schema to be preserved, got empty object")
	}

	fixed, err := ParseSchema(result)
	if err != nil {
		t.Fatalf("Fixed schema is not valid JSON: %v", err)
	}
	if _, ok := fixed["$schema"]; ok {
		t.Error("root $schema should be removed")
	}
	if fixed["type"] != "object" {
		t.Errorf("type should remain, got %v", fixed["type"])
	}
	props, ok := fixed["properties"].(map[string]any)
	if !ok || props["command"] == nil {
		t.Error("properties.command should remain")
	}
	command, ok := props["command"].(map[string]any)
	if !ok {
		t.Fatalf("properties.command should be a schema, got %T", props["command"])
	}
	if _, ok := command["$schema"]; ok {
		t.Error("nested $schema should be removed")
	}
	if command["type"] != "string" {
		t.Errorf("nested type should remain, got %v", command["type"])
	}
	required, ok := fixed["required"].([]any)
	if !ok || len(required) != 1 || required[0] != "command" {
		t.Errorf("required should remain, got %v", fixed["required"])
	}
}

// Unsupported keywords are dropped individually rather than collapsing the whole
// schema: the enforcer skips keys it does not recognise, so dropping the key alone
// yields the same constrained decoding while keeping every sibling constraint.
func TestCanonicalRemovesUnsupportedKeywordsInsteadOfWiping(t *testing.T) {
	schema, err := ParseSchema(`{
		"type": "object",
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"zzz": true,
		"properties": {
			"command": { "type": "string" }
		},
		"required": ["command"]
	}`)
	if err != nil {
		t.Fatalf("Failed to parse schema: %v", err)
	}

	result, warnErr := schema.Canonical()
	if warnErr == nil {
		t.Fatal("expected warning for unsupported keywords")
	}
	if !strings.Contains(warnErr.Error(), "unsupported keywords: $schema, zzz") {
		t.Fatalf("expected warning to include both unsupported keywords, got %v", warnErr)
	}
	if result == "{}" {
		t.Fatal("expected schema to be preserved, got empty object")
	}

	fixed, err := ParseSchema(result)
	if err != nil {
		t.Fatalf("Fixed schema is not valid JSON: %v", err)
	}
	for _, k := range []string{"$schema", "zzz"} {
		if _, ok := fixed[k]; ok {
			t.Errorf("unsupported keyword %q should be removed", k)
		}
	}
	if fixed["type"] != "object" {
		t.Errorf("type should remain, got %v", fixed["type"])
	}
	props, ok := fixed["properties"].(map[string]any)
	if !ok || props["command"] == nil {
		t.Error("properties.command should remain")
	}
	required, ok := fixed["required"].([]any)
	if !ok || len(required) != 1 || required[0] != "command" {
		t.Errorf("required should remain, got %v", fixed["required"])
	}
}

// Canonical must degrade the offending subschema, never the whole document.
// Each case below used to collapse to "{}" because its error carried
// SimplifyDefault, which is a no-op: the schema never changed, the same error
// resurfaced every round, and the retry loop fell through to the empty fallback.
func TestCanonicalDegradesLocallyNotWholeSchema(t *testing.T) {
	cases := []struct {
		name string
		in   string
		// keep: JSON fragments that must survive; gone: fragments that must not
		keep []string
		gone []string
	}{
		{
			name: "unsupported keyword on a property",
			in:   `{"type":"object","properties":{"a":{"type":"string","format":"uuid"}}}`,
			keep: []string{`"type":"string"`},
			gone: []string{"format"},
		},
		{
			name: "invalid bound on a dotted property name",
			in:   `{"type":"object","properties":{"a.b":{"type":"string","minLength":-1}}}`,
			keep: []string{`"a.b":{"minLength":0,"type":"string"}`},
			gone: []string{`"minLength":-1`},
		},
		{
			name: "enum under a brace property name",
			in:   `{"type":"object","properties":{"{x}":{"type":"string","enum":["a","b"]}}}`,
			keep: []string{`"{x}":{"enum":["a","b"],"type":"string"}`},
		},
		{
			name: "required under a brace property name",
			in:   `{"type":"object","properties":{"user_{id}":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]}}}`,
			keep: []string{`"user_{id}"`, `"required":["a"]`},
		},
		{
			name: "$ref under a brace property name",
			in:   `{"type":"object","properties":{"{x}":{"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","minLength":1}}}`,
			keep: []string{`"{x}":{"$ref":"#/$defs/S"}`},
		},
		{
			name: "anyOf under a brace property name",
			in:   `{"type":"object","properties":{"{x}":{"anyOf":[{"type":"string"},{"type":"number"}]}}}`,
			keep: []string{`"{x}":{"anyOf":[{"type":"string"},{"type":"number"}]}`},
		},
		{
			name: "property name that looks like an anyOf index",
			in:   `{"type":"object","properties":{"anyOf{0}":{"type":"string","enum":["a","b"]}}}`,
			keep: []string{`"anyOf{0}":{"enum":["a","b"],"type":"string"}`},
		},
		{
			name: "unsupported keyword on a brace property name",
			in:   `{"type":"object","properties":{"{x}":{"type":"string","format":"uuid"}}}`,
			keep: []string{`"{x}":{"type":"string"}`},
			gone: []string{"format"},
		},
		{
			name: "invalid bound on a brace property name that looks like an anyOf index",
			in:   `{"type":"object","properties":{"anyOf{0}":{"type":"string","minLength":-1}}}`,
			keep: []string{`"anyOf{0}":{"minLength":0,"type":"string"}`},
			gone: []string{`"minLength":-1`},
		},
		{
			name: "invalid bound inside anyOf branch still repaired",
			in:   `{"type":"object","properties":{"a":{"anyOf":[{"type":"string","minLength":-1},{"type":"number"}]}}}`,
			keep: []string{`"minLength":0`, `{"type":"number"}`},
			gone: []string{`"minLength":-1`},
		},
		{
			name: "unsupported keyword at root",
			in:   `{"type":"object","properties":{"a":{"type":"string"}},"required":["a"],"allOf":[{"title":"x"}]}`,
			keep: []string{`"required":["a"]`, `"type":"string"`},
			gone: []string{"allOf"},
		},
		{
			// The sibling constraint is folded into the definition instead of being
			// deleted, so nothing the schema asked for is lost.
			name: "sibling constraint next to $ref is merged in",
			in:   `{"type":"object","properties":{"t":{"maxLength":9,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","minLength":1}}}`,
			keep: []string{`"maxLength":9`, `"minLength":1`, `"type":"string"`},
			gone: []string{`"$ref"`},
		},
		{
			name: "$defs outside root",
			in:   `{"type":"object","properties":{"a":{"type":"object","$defs":{"X":{"type":"string"}},"properties":{"b":{"type":"string"}}}}}`,
			keep: []string{`"b":{"type":"string"}`},
			gone: []string{"$defs"},
		},
		{
			name: "duplicate required inside an anyOf branch",
			in:   `{"type":"object","properties":{"x":{"anyOf":[{"type":"object","properties":{"a":{"type":"string"}},"required":["a","a"]},{"type":"null"}]},"y":{"type":"integer"}},"required":["y"]}`,
			keep: []string{`"required":["a"]`, `{"type":"null"}`, `"y":{"type":"integer"}`, `"required":["y"]`},
			gone: []string{`["a","a"]`},
		},
		{
			name: "duplicate type inside an anyOf branch",
			in:   `{"type":"object","properties":{"x":{"anyOf":[{"type":["string","string"]},{"type":"null"}]},"y":{"type":"integer"}}}`,
			keep: []string{`{"type":["string"]}`, `{"type":"null"}`, `"y":{"type":"integer"}`},
			gone: []string{`["string","string"]`},
		},
		{
			name: "duplicate required inside a root anyOf branch",
			in:   `{"anyOf":[{"type":"object","properties":{"a":{"type":"string"}},"required":["a","a"]},{"type":"null"}]}`,
			keep: []string{`"required":["a"]`, `{"type":"null"}`},
			gone: []string{`["a","a"]`},
		},
		{
			name: "duplicate type on a property name containing braces",
			in:   `{"type":"object","properties":{"p{0}":{"type":["string","string"]}}}`,
			keep: []string{`"p{0}":{"type":["string"]}`},
		},
		{
			// The empty string is a property name like any other, and the enforcer
			// generates it, so nothing about this node needs rewriting.
			name: "empty property name",
			in:   `{"type":"object","properties":{"":{"type":"string"},"a":{"type":"number"}}}`,
			keep: []string{`"":{"type":"string"}`, `"a":{"type":"number"}`},
		},
		{
			// A single-part path such as "items" names a child schema of the root,
			// not the root itself, so only that child is repaired.
			name: "unsupported keyword inside root-level items",
			in:   `{"type":"array","items":{"type":"string","format":"email"}}`,
			keep: []string{`"items":{"type":"string"}`},
			gone: []string{"format"},
		},
		{
			name: "invalid bound inside root-level additionalProperties",
			in:   `{"type":"object","properties":{"a":{"type":"string"}},"required":["a"],"additionalProperties":{"type":"string","minLength":-1}}`,
			keep: []string{`"required":["a"]`, `"additionalProperties":{"minLength":0,"type":"string"}`},
			gone: []string{`"minLength":-1`},
		},
		{
			name: "non-string description inside root-level items",
			in:   `{"type":"array","items":{"type":"string","description":5}}`,
			keep: []string{`"items":{"type":"string"}`},
			gone: []string{"description"},
		},
		{
			name: "title null is dropped",
			in:   `{"type":"string","title":null}`,
			keep: []string{`"type":"string"`},
			gone: []string{`"title"`},
		},
		{
			name: "$id null is dropped",
			in:   `{"type":"object","$id":null,"properties":{"a":{"type":"string"}}}`,
			keep: []string{`"type":"object"`, `"type":"string"`},
			gone: []string{`"$id"`},
		},
		{
			name: "pattern null is dropped",
			in:   `{"type":"string","pattern":null}`,
			keep: []string{`"type":"string"`},
			gone: []string{`"pattern"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schema, err := ParseSchema(tc.in)
			if err != nil {
				t.Fatalf("failed to parse schema: %v", err)
			}

			result, _ := schema.Canonical()
			if result == "{}" {
				t.Fatalf("schema collapsed to {}; expected only the offending part to be dropped")
			}
			for _, frag := range tc.keep {
				if !strings.Contains(result, frag) {
					t.Errorf("expected %s to survive, got %s", frag, result)
				}
			}
			for _, frag := range tc.gone {
				if strings.Contains(result, frag) {
					t.Errorf("expected %s to be dropped, got %s", frag, result)
				}
			}
		})
	}
}

func TestCanonicalBatchDuplicates(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"required",
			`{"type":"object","properties":{"a":{"type":"integer"},"b":{"type":"string"}},"required":["b","a","b"]}`,
			`{"type":"object","properties":{"a":{"type":"integer"},"b":{"type":"string"}},"required":["b","a"]}`},
		{"type", `{"type":["string","string"]}`, `{"type":["string"]}`},
	} {
		for _, count := range []int{19, 20, 21, 100} {
			t.Run(fmt.Sprintf("%s/%d", tc.name, count), func(t *testing.T) {
				build := func(branch string) Schema {
					props := SchemaDict{"keep": SchemaDict{Type: Integer}}
					for i := 0; i < count; i++ {
						child, err := ParseSchema(`{"anyOf":[` + branch + `,{"type":"null"}]}`)
						if err != nil {
							t.Fatal(err)
						}
						props[fmt.Sprintf("x%d", i)] = SchemaDict(child)
					}
					return Schema{Type: Object, Properties: props, Required: SchemaList{"keep"}}
				}
				got, warning := build(tc.input).Canonical()
				parsed, err := ParseSchema(got)
				if err != nil || warning == nil || !reflect.DeepEqual(parsed, build(tc.want)) {
					t.Fatalf("unexpected result %s, warning %v, parse error %v", got, warning, err)
				}
				if again, err := parsed.Canonical(); err != nil || again != got {
					t.Fatalf("second canonicalization returned %s, %v", again, err)
				}
			})
		}
	}
}

func TestCanonicalDeduplicatesBeforeCheckingTypeRestrictions(t *testing.T) {
	input, err := ParseSchema(`{
		"type":["object","object"],
		"properties":{
			"label":{"anyOf":[{"type":["string","string"],"minLength":2},{"type":"null"}]},
			"tag":{"type":["string","string"],"enum":["a","b"]}
		},
		"required":["tag","label","tag"],
		"default":{"type":["a","a"],"required":["x","x"]}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	want, err := ParseSchema(`{
		"type":["object"],
		"properties":{
			"label":{"anyOf":[{"type":["string"],"minLength":2},{"type":"null"}]},
			"tag":{"type":["string"],"enum":["a","b"]}
		},
		"required":["tag","label"],
		"default":{"type":["a","a"],"required":["x","x"]}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	validator := newSchemaValidator(WithValidateLevel(ValidateLevelUltra))
	got, warning := validator.CanonicalWithMaxAttempts(input, 2)
	parsed, err := ParseSchema(got)
	if err != nil || warning == nil || !reflect.DeepEqual(parsed, want) {
		t.Fatalf("unexpected result %s, warning %v, parse error %v", got, warning, err)
	}
}

func TestCanonicalDuplicateContainerTypesWithEnum(t *testing.T) {
	for _, tc := range []struct{ kind, constraints, values string }{
		{Object, `"properties":{"x":{"type":"string"}},"required":["x"]`, `[{"x":"a"}]`},
		{Array, `"items":{"type":"string"}`, `[["a"]]`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			canonical := func(types ...any) string {
				t.Helper()
				raw := fmt.Sprintf(`{%s,"enum":%s}`, tc.constraints, tc.values)
				schema, err := ParseSchema(raw)
				if err != nil {
					t.Fatal(err)
				}
				schema[Type] = SchemaList(types)
				got, warning := schema.Canonical()
				if warning == nil {
					t.Fatal("expected a warning for unsupported enum")
				}
				return got
			}
			single := canonical(tc.kind)
			want, err := ParseSchema(fmt.Sprintf(`{"type":[%q],%s}`, tc.kind, tc.constraints))
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := ParseSchema(single)
			if err != nil || !reflect.DeepEqual(parsed, want) {
				t.Fatalf("expected only enum to be removed, got %s", single)
			}
			if got := canonical(tc.kind, tc.kind); got != single {
				t.Fatalf("duplicate type produced %s, manually deduplicated produced %s", got, single)
			}
		})
	}
}

// A keyword next to $ref is an independent assertion, so the effective
// constraint is the conjunction of both sides. Canonical folds the definition
// into the use site and keeps whichever value admits fewer instances, rather
// than deleting the sibling and silently accepting whatever the definition says.
func TestCanonicalMergesRefSiblingsKeepingStricterValue(t *testing.T) {
	cases := []struct {
		name string
		in   string
		keep []string
		gone []string
	}{
		{
			name: "lower bound keeps the larger value",
			in:   `{"type":"object","properties":{"t":{"minLength":5,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","minLength":1}}}`,
			keep: []string{`"minLength":5`},
			gone: []string{`"minLength":1`},
		},
		{
			name: "lower bound keeps the larger value when the definition is stricter",
			in:   `{"type":"object","properties":{"t":{"minLength":1,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","minLength":5}}}`,
			keep: []string{`"minLength":5`},
			gone: []string{`"minLength":1`},
		},
		{
			name: "upper bound keeps the smaller value",
			in:   `{"type":"object","properties":{"t":{"maxLength":9,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","maxLength":3}}}`,
			keep: []string{`"maxLength":3`},
			gone: []string{`"maxLength":9`},
		},
		{
			name: "a constraint the definition lacks is preserved",
			in:   `{"type":"object","properties":{"t":{"maxLength":9,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","minLength":1}}}`,
			keep: []string{`"maxLength":9`, `"minLength":1`, `"type":"string"`},
		},
		{
			name: "type narrows to the intersection",
			in:   `{"type":"object","properties":{"t":{"type":"integer","minimum":3,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"number"}}}`,
			keep: []string{`"type":"integer"`, `"minimum":3`},
			gone: []string{`"type":"number"`},
		},
		{
			name: "enum narrows to the intersection",
			in:   `{"type":"object","properties":{"t":{"enum":["a","b"],"minLength":1,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","enum":["b","c"]}}}`,
			keep: []string{`"enum":["b"]`},
		},
		{
			name: "required takes the union",
			in:   `{"type":"object","properties":{"t":{"required":["x"],"minLength":1,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"object","properties":{"x":{"type":"string"},"y":{"type":"string"}},"required":["y"]}}}`,
			keep: []string{`"x"`, `"y"`},
		},
		{
			// Two uses of one definition get their own merged copy, so neither
			// bound leaks into the other.
			name: "each use site is specialised independently",
			in:   `{"type":"object","properties":{"a":{"minLength":5,"$ref":"#/$defs/S"},"b":{"minLength":9,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","minLength":1}}}`,
			keep: []string{`"a":{"minLength":5`, `"b":{"minLength":9`},
		},
		{
			// Inlining a recursive definition would not terminate, so the sibling
			// is dropped as before and the reference stays.
			name: "recursive definition falls back to dropping the sibling",
			in:   `{"type":"object","properties":{"t":{"minLength":5,"$ref":"#/$defs/N"}},"$defs":{"N":{"type":"object","properties":{"next":{"$ref":"#/$defs/N"}}}}}`,
			keep: []string{`"$ref":"#/$defs/N"`},
			gone: []string{`"minLength"`},
		},
		{
			// Nothing would be lost by dropping the duplicate, so the reference is
			// left in place and stays shared.
			name: "identical values keep the reference",
			in:   `{"type":"object","properties":{"t":{"minLength":1,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","minLength":1}}}`,
			keep: []string{`"$ref":"#/$defs/S"`},
		},
		{
			name: "annotation-only siblings keep the reference",
			in:   `{"type":"object","properties":{"t":{"description":"outer","$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","description":"inner"}}}`,
			keep: []string{`"$ref":"#/$defs/S"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schema, err := ParseSchema(tc.in)
			if err != nil {
				t.Fatalf("failed to parse schema: %v", err)
			}

			result, _ := schema.Canonical()
			if result == "{}" {
				t.Fatalf("schema collapsed to {}")
			}
			for _, frag := range tc.keep {
				if !strings.Contains(result, frag) {
					t.Errorf("expected %s in result, got %s", frag, result)
				}
			}
			for _, frag := range tc.gone {
				if strings.Contains(result, frag) {
					t.Errorf("expected %s to be gone, got %s", frag, result)
				}
			}
		})
	}
}

// An unsatisfiable overlap must not be simplified by deleting one of the two
// sides: whichever side survives, the node ends up accepting exactly what the
// original rejected. Only the contradicting keyword goes, so the node keeps
// whatever the two sides still agree on and is left unconstrained in that one
// dimension.
//
// Reporting order matters here: the rules that delete $ref siblings to
// canonicalise a node used to run first, and once the contradicting sibling was
// gone nothing was left to notice the contradiction.
func TestCanonicalDoesNotSimplifyAwayUnsatisfiableRefSiblings(t *testing.T) {
	cases := []struct {
		name string
		in   string
		// wantProperty is the complete canonical form of the contradicting
		// property, so an inverted result cannot slip past
		wantProperty string
	}{
		{
			// Nothing survives an empty type intersection, so the property is left
			// fully unconstrained rather than typed as number.
			name:         "contradicting type",
			in:           `{"type":"object","properties":{"t":{"type":"string","$ref":"#/$defs/S"}},"$defs":{"S":{"type":"number"}}}`,
			wantProperty: `"t":{}`,
		},
		{
			// Constraints either side carries cannot be salvaged once the types
			// disagree: a string length and a numeric minimum in one typeless node
			// describe nothing at all.
			name:         "contradicting type discards both sides' constraints",
			in:           `{"type":"object","properties":{"t":{"type":"string","minLength":3,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"number","minimum":5}}}`,
			wantProperty: `"t":{}`,
		},
		{
			// Both sides agree the value is a string and only disagree on which
			// strings, so the type is kept and only the enum is dropped. Keeping
			// either enum would accept a value the other side ruled out.
			name:         "contradicting enum keeps the agreed type",
			in:           `{"type":"object","properties":{"t":{"type":"string","enum":["x"],"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","enum":["y"]}}}`,
			wantProperty: `"t":{"type":"string"}`,
		},
		{
			// Dropping the enum must not drop everything else the two sides agreed
			// on, and what survives still has to be the stricter of the two bounds.
			name:         "contradicting enum keeps the stricter bound",
			in:           `{"type":"object","properties":{"t":{"type":"string","enum":["x"],"minLength":2,"$ref":"#/$defs/S"}},"$defs":{"S":{"type":"string","enum":["y"],"minLength":9}}}`,
			wantProperty: `"t":{"minLength":9,"type":"string"}`,
		},
		{
			// A recursive definition cannot be inlined, so there is no merged form
			// to keep and the node is emptied instead of adopting the object type.
			name:         "contradicting type against a recursive definition",
			in:           `{"type":"object","properties":{"t":{"type":"string","$ref":"#/$defs/S"}},"$defs":{"S":{"type":"object","properties":{"next":{"$ref":"#/$defs/S"}}}}}`,
			wantProperty: `"t":{}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schema, err := ParseSchema(tc.in)
			if err != nil {
				t.Fatalf("failed to parse schema: %v", err)
			}

			result, warnErr := schema.Canonical()
			if warnErr == nil {
				t.Fatal("expected a warning about the empty intersection")
			}
			if !strings.Contains(warnErr.Error(), "intersection is empty") {
				t.Fatalf("expected an empty-intersection warning, got %v", warnErr)
			}
			if !strings.Contains(result, tc.wantProperty) {
				t.Fatalf("expected the property to become %s, got %s", tc.wantProperty, result)
			}
		})
	}
}

// Both sides describing the same object must end up with both sets of
// properties, and a property both sides describe keeps both sides' constraints.
// Letting the use site win outright would quietly drop whatever the definition
// asserted about that property.
func TestCanonicalMergesPropertiesFromBothSides(t *testing.T) {
	const schema = `{
		"type":"object",
		"properties":{
			"node":{
				"properties":{"shared":{"type":"string"},"onlyHere":{"type":"boolean"}},
				"$ref":"#/$defs/S"
			}
		},
		"$defs":{
			"S":{
				"type":"object",
				"properties":{"shared":{"type":"string","minLength":10},"onlyThere":{"type":"integer"}}
			}
		}
	}`

	parsed, err := ParseSchema(schema)
	if err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}
	result, _ := parsed.Canonical()

	var out map[string]any
	if err := json.Unmarshal([]byte(result), &out); err != nil {
		t.Fatalf("canonical output is not valid JSON: %v", err)
	}

	properties := out["properties"].(map[string]any)["node"].(map[string]any)["properties"]
	merged, ok := properties.(map[string]any)
	if !ok {
		t.Fatalf("expected merged properties, got %s", result)
	}

	for _, name := range []string{"shared", "onlyHere", "onlyThere"} {
		if _, exists := merged[name]; !exists {
			t.Errorf("expected property %q to survive the merge, got %s", name, result)
		}
	}

	shared, ok := merged["shared"].(map[string]any)
	if !ok {
		t.Fatalf("expected shared to be a schema, got %s", result)
	}
	if shared["minLength"] != float64(10) {
		t.Errorf("expected the definition's minLength to survive on shared, got %s", result)
	}
	if shared["type"] != "string" {
		t.Errorf("expected the use site's type to survive on shared, got %s", result)
	}
}

// type is intersected rather than replaced, and integer wins an integer/number
// overlap because every integer is a number but not the reverse.
func TestCanonicalIntersectsTypesWhenMerging(t *testing.T) {
	cases := []struct {
		name       string
		siblings   string
		target     string
		expectType string
	}{
		{
			name:       "integer against number keeps integer",
			siblings:   `"type":"number","minimum":5`,
			target:     `"type":"integer"`,
			expectType: `"type":"integer"`,
		},
		{
			name:       "number against integer keeps integer",
			siblings:   `"type":"integer","minimum":5`,
			target:     `"type":"number"`,
			expectType: `"type":"integer"`,
		},
		{
			name:       "overlapping unions keep the shared members",
			siblings:   `"type":["string","integer","boolean"],"description":"d"`,
			target:     `"type":["string","boolean"]`,
			expectType: `"type":["boolean","string"]`,
		},
		{
			name:       "union narrowed to a single type collapses to a string",
			siblings:   `"type":["string","integer"],"minLength":2`,
			target:     `"type":["string"]`,
			expectType: `"type":"string"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schema := fmt.Sprintf(
				`{"type":"object","properties":{"v":{%s,"$ref":"#/$defs/S"}},"$defs":{"S":{%s}}}`,
				tc.siblings, tc.target,
			)
			parsed, err := ParseSchema(schema)
			if err != nil {
				t.Fatalf("failed to parse schema: %v", err)
			}
			result, _ := parsed.Canonical()
			if !strings.Contains(result, tc.expectType) {
				t.Errorf("expected %s in the merged node, got %s", tc.expectType, result)
			}
		})
	}
}

// Inlining $ref siblings copies the referenced definition at every use site, so
// a chain of definitions referenced twice per level would double the output per
// level -- ~900KB here for a 5KB input. The copy budget stops the inlining
// before the size limit can, the siblings that could not be folded in are
// dropped in one pass, and Canonical returns the loosened schema with a warning
// that names what was lost -- not a {} from the size check.
func TestCanonicalStopsInliningBeyondCopyBudget(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"type":"object","properties":{"root":{"$ref":"#/$defs/D1","description":"use site"}},"$defs":{`)
	const levels = 14
	for i := 1; i < levels; i++ {
		if i > 1 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `"D%d":{"type":"object","properties":{"p":{"$ref":"#/$defs/D%d","additionalProperties":false},"q":{"$ref":"#/$defs/D%d","additionalProperties":false}}}`, i, i+1, i+1)
	}
	fmt.Fprintf(&sb, `,"D%d":{"type":"object","properties":{"x":{"type":"string"}}}}}`, levels)

	schema, err := ParseSchema(sb.String())
	if err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}

	out, canonicalErr := schema.Canonical()
	if canonicalErr == nil {
		t.Fatal("expected a warning listing the dropped constraints")
	}
	if !strings.Contains(canonicalErr.Error(), "additionalProperties") {
		t.Fatalf("warning should name the dropped keyword, got: %v", canonicalErr)
	}
	if out == "{}" {
		t.Fatal("expected a loosened schema, got an empty one")
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("canonical output is not valid JSON: %v", err)
	}
	// Constraints folded in before the budget ran out survive inlined; the ones
	// that did not fit are gone from their $ref nodes.
	if !strings.Contains(out, `"$ref"`) {
		t.Fatalf("references should survive the drop: %s", out)
	}
	if !strings.Contains(out, `"additionalProperties":false`) {
		t.Fatalf("constraints inlined before the budget ran out should survive: %s", out)
	}
}

// Schemas well under the copy budget must still inline fully.
func TestCanonicalInliningBelowCopyBudgetUnchanged(t *testing.T) {
	raw := `{
		"type": "object",
		"properties": {
			"short": {"maxLength": 10, "$ref": "#/$defs/S"},
			"long": {"maxLength": 99, "$ref": "#/$defs/S"}
		},
		"$defs": {"S": {"type": "string", "minLength": 1}}
	}`

	schema, err := ParseSchema(raw)
	if err != nil {
		t.Fatalf("failed to parse schema: %v", err)
	}
	out, err := schema.Canonical()
	if err != nil {
		t.Fatalf("canonical failed: %v", err)
	}
	for _, want := range []string{`"maxLength":10`, `"maxLength":99`, `"minLength":1`} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %s in canonical output, got %s", want, out)
		}
	}
}

func TestCanonicalRefBudgetWithExactBounds(t *testing.T) {
	makeSchema := func(count int, typ, maximum string) (Schema, string) {
		t.Helper()
		minimum := "1." + strings.Repeat("0", 2000) + "1"
		props := make(SchemaDict, count)
		for i := 0; i < count; i++ {
			props[fmt.Sprintf("field%d", i)] = SchemaDict{Ref: "#/$defs/N", Maximum: json.Number(maximum)}
		}
		raw, err := json.Marshal(Schema{Type: Object, Properties: props, Defs: SchemaDict{
			"N": SchemaDict{Type: typ, Minimum: json.Number(minimum)},
		}})
		if err != nil {
			t.Fatal(err)
		}
		s, err := ParseSchema(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		return s, minimum
	}
	for _, n := range []int{60, 120, 1000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s, _ := makeSchema(n, Integer, "10")
			got, warn := s.Canonical()
			if warn == nil || strings.Contains(warn.Error(), "dropped") {
				t.Fatalf("unexpected warning: %v", warn)
			}
			out, err := ParseSchema(got)
			if err != nil {
				t.Fatal(err)
			}
			props, ok := out[Properties].(SchemaDict)
			want := SchemaDict{Type: Integer, Minimum: 2.0, Maximum: 10.0}
			if !ok || len(props) != n {
				t.Fatalf("got %d properties, want %d", len(props), n)
			}
			for name, prop := range props {
				if !reflect.DeepEqual(prop, want) {
					t.Fatalf("%s: got %v, want %v", name, prop, want)
				}
			}
		})
	}
	// These literals survive Canonical. Both the number case and the empty
	// integer interval formed by the use site's upper bound must pay full cost.
	for _, tc := range []struct{ typ, maximum string }{{Number, "10"}, {Integer, "1.5"}} {
		t.Run(tc.typ, func(t *testing.T) {
			s, literal := makeSchema(120, tc.typ, tc.maximum)
			s[Properties].(SchemaDict)["repair"] = SchemaDict{Type: Integer, Minimum: 2.5}
			got, warn := s.Canonical()
			if warn == nil || !strings.Contains(warn.Error(), "maximum at properties.") || !strings.Contains(warn.Error(), "not a valid integer") {
				t.Fatalf("expected dropped-constraint and repair warnings, got %v", warn)
			}
			dropped := 120 - strings.Count(got, `"maximum":`)
			if dropped <= 0 || !strings.Contains(warn.Error(), fmt.Sprintf("%d sibling constraint(s) were dropped", dropped)) {
				t.Fatalf("%d use sites lost their upper bound, warning: %v", dropped, warn)
			}
			if len(got) > DefaultValidatorConfig().MaxSchemaSize || !strings.Contains(got, literal) || !strings.Contains(got, `"$ref"`) {
				t.Fatal("expected a bounded output with retained literals and references")
			}
		})
	}
}

func TestCanonicalRefBudgetWhenInputNeedsRounding(t *testing.T) {
	const limit = 128
	literal := "1." + strings.Repeat("0", 256) + "1"
	for _, raw := range []string{
		`{"$defs":{"N":{"type":"integer","minimum":` + literal + `}},"$ref":"#/$defs/N","maximum":10}`,
		`{"$defs":{"N":{"type":"integer","maximum":10}},"$ref":"#/$defs/N","minimum":` + literal + `}`,
	} {
		s, err := ParseSchema(raw)
		if err != nil {
			t.Fatal(err)
		}
		v := newSchemaValidator(WithValidateLevel(ValidateLevelUltra), WithMaxSchemaSize(limit))
		got, warn := v.CanonicalWithMaxAttempts(s, 20)
		if got != `{"maximum":10,"minimum":2,"type":"integer"}` || warn == nil || strings.Contains(warn.Error(), "dropped") {
			t.Fatalf("got %s, warning %v", got, warn)
		}
	}
}

func TestCanonicalRefExpansionFitsAfterIntegerRounding(t *testing.T) {
	for _, count := range []int{2242, 2243, 2300, 2328} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			props := make(SchemaDict, count)
			want := make(SchemaDict, count)
			for i := 0; i < count; i++ {
				key := fmt.Sprintf("p%d", i)
				props[key] = SchemaDict{Ref: "#/$defs/N", Maximum: 10.0}
				want[key] = SchemaDict{Type: Integer, Minimum: 2.0, Maximum: 10.0}
			}
			s := Schema{Type: Object, Properties: props, Defs: SchemaDict{
				"N": SchemaDict{Type: Integer, Minimum: 1.5},
			}}
			expected, err := json.Marshal(Schema{Type: Object, Properties: want})
			if err != nil {
				t.Fatal(err)
			}
			got, warning := s.Canonical()
			if got != string(expected) {
				t.Fatalf("got %d bytes, want all %d fields in %d bytes; warning: %v", len(got), count, len(expected), warning)
			}
			if warning == nil || !strings.Contains(warning.Error(), "not a valid integer") || strings.Contains(warning.Error(), "size limit") {
				t.Fatalf("expected only a rounding warning, got %v", warning)
			}
		})
	}
}

func TestCanonicalRefBudgetAtLimit(t *testing.T) {
	// A single copy fits exactly. Charging both the copy and its now-unused
	// definition would cause the only upper bound to be dropped.
	const limit = 120000
	target := SchemaDict{Type: Integer, Minimum: 1.5, "description": ""}
	s := Schema{
		Type:       Object,
		Defs:       SchemaDict{"N": target},
		Properties: SchemaDict{"p": SchemaDict{Ref: "#/$defs/N", Maximum: 10.0}},
	}
	field := SchemaDict{Type: Integer, Minimum: 2.0, Maximum: 10.0, "description": ""}
	want := SchemaDict{Type: Object, Properties: SchemaDict{"p": field}}
	padding := strings.Repeat("a", limit-serializedSize(want))
	target["description"], field["description"] = padding, padding
	expected, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, warn := s.Canonical()
	if len(got) != limit || got != string(expected) || warn == nil || strings.Contains(warn.Error(), "dropped") {
		t.Fatalf("got %d bytes, want the complete %d-byte schema; warning: %v", len(got), limit, warn)
	}
}

func TestRefBudgetRetainedDefinitionAndStableFallback(t *testing.T) {
	// A plain reference keeps N alive. Only one of the three constrained
	// references can be expanded without exceeding the limit.
	target := SchemaDict{Type: Integer, Minimum: 2.0, "description": strings.Repeat("a", 256)}
	props := SchemaDict{"keep": SchemaDict{Ref: "#/$defs/N"}}
	for _, name := range []string{"c", "b", "a"} {
		props[name] = SchemaDict{Ref: "#/$defs/N", Maximum: 10.0}
	}
	root := SchemaDict{Type: Object, Defs: SchemaDict{"N": target}, Properties: props}
	before := deepCopyValue(root)
	merged := mergeStricter(SchemaDict{Maximum: 10.0}, target)
	// The retry can expand all three, but cannot remove the definition.
	cost := serializedSize(merged) - serializedSize(props["a"])
	limit := serializedSize(root) + 2*cost - 1
	wantDropped := []string{"maximum at properties.b", "maximum at properties.c"}
	for i := 0; i < 20; i++ {
		got, dropped := inlineConflictingRefSiblings(root, limit)
		if !reflect.DeepEqual(dropped, wantDropped) || serializedSize(got) > limit {
			t.Fatalf("size %d, limit %d, dropped %v", serializedSize(got), limit, dropped)
		}
		out := got[Properties].(SchemaDict)
		if !reflect.DeepEqual(out["a"], merged) || !reflect.DeepEqual(got[Defs], root[Defs]) {
			t.Fatal("lost the first upper bound or a referenced definition")
		}
		for _, name := range []string{"keep", "b", "c"} {
			if !reflect.DeepEqual(out[name], SchemaDict{Ref: "#/$defs/N"}) {
				t.Fatalf("unexpected fallback for %s: %v", name, out[name])
			}
		}
	}
	if !reflect.DeepEqual(root, before) {
		t.Fatal("inlining modified the input")
	}
}

func TestCanonicalNestedRefBudget(t *testing.T) {
	for _, tc := range []struct {
		name        string
		count       int
		description int
	}{
		{"large_description", 2, 40000},
		{"many_properties", 2000, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := SchemaDict{Type: Integer, Minimum: 1.5}
			if tc.description > 0 {
				n["description"] = strings.Repeat("a", tc.description)
			}
			field := deepCopyValue(n).(SchemaDict)
			field[Minimum], field[Maximum] = 2.0, 10.0
			props, wantProps := SchemaDict{}, SchemaDict{}
			for i := 0; i < tc.count; i++ {
				key := fmt.Sprintf("p%d", i)
				if tc.count == 2 {
					key = []string{"p", "q"}[i]
				}
				props[key] = SchemaDict{Ref: "#/$defs/N", Maximum: 10.0}
				wantProps[key] = field
			}
			root := Schema{
				Type:       Object,
				Defs:       SchemaDict{"N": n, "A": SchemaDict{Type: Object, Properties: props}},
				Properties: SchemaDict{"x": SchemaDict{Ref: "#/$defs/A", AdditionalProperties: false}},
			}
			want, err := json.Marshal(SchemaDict{Type: Object, Properties: SchemaDict{
				"x": SchemaDict{Type: Object, Properties: wantProps, AdditionalProperties: false},
			}})
			if err != nil {
				t.Fatal(err)
			}
			got, warn := root.Canonical()
			if got != string(want) || warn == nil || strings.Contains(warn.Error(), "dropped") {
				t.Fatalf("got %d bytes, want all constraints in %d bytes; warning: %v", len(got), len(want), warn)
			}
		})
	}
}

func TestRefRetrySharedAndRecursiveDefinitions(t *testing.T) {
	root := SchemaDict{
		Type: Object,
		Properties: SchemaDict{
			"first":  SchemaDict{Ref: "#/$defs/A"},
			"second": SchemaDict{Ref: "#/$defs/A"},
		},
		Defs: SchemaDict{
			"A": SchemaDict{Type: Object, Properties: SchemaDict{
				"next": SchemaDict{Ref: "#/$defs/A"},
				"x":    SchemaDict{Ref: "#/$defs/Alias", Maximum: 10.0},
			}},
			"Alias": SchemaDict{Ref: "#/$defs/Bound"},
			"Bound": SchemaDict{Ref: "#/$defs/N", Minimum: 3.0},
			"N":     SchemaDict{Type: Integer, Minimum: 1.0},
		},
	}
	before := deepCopyValue(root)
	got, ok := retryInlineFromRoot(root, 1024)
	if !ok || !reflect.DeepEqual(root, before) || !reflect.DeepEqual(got[Properties], root[Properties]) {
		t.Fatal("retry failed or changed the shared references")
	}
	defs := got[Defs].(SchemaDict)
	want := SchemaDict{Type: Object, Properties: SchemaDict{
		"next": SchemaDict{Ref: "#/$defs/A"},
		"x":    SchemaDict{Type: Integer, Minimum: 3.0, Maximum: 10.0},
	}}
	if len(defs) != 1 || !reflect.DeepEqual(defs["A"], want) {
		t.Fatalf("unexpected definitions: %v", defs)
	}
}

func TestRefAliasCycleStopsInlining(t *testing.T) {
	root := SchemaDict{Defs: SchemaDict{
		"A": SchemaDict{Ref: "#/$defs/B"},
		"B": SchemaDict{Ref: "#/$defs/A"},
	}}
	node := SchemaDict{Ref: "#/$defs/A", Maximum: 10.0}
	if _, _, ok := mergeableRefTarget(node, root); ok {
		t.Fatal("cycle should not be inlined")
	}
}

func TestCanonicalRefConflictThroughAliases(t *testing.T) {
	for _, name := range []string{"N", "A", "B"} {
		t.Run(name, func(t *testing.T) {
			raw := fmt.Sprintf(`{
				"$defs": {
					"N": {"type":"string","enum":["foo"],"maxLength":12},
					"A": {"$ref":"#/$defs/N"},
					"B": {"$ref":"#/$defs/A"}
				},
				"type":"object",
				"properties":{
					"p":{"$ref":"#/$defs/%[1]s","type":"string","enum":["bar"],"minLength":2},
					"q":{"type":"string","enum":["bar"],"anyOf":[{"$ref":"#/$defs/%[1]s"},{"type":"string","minLength":2}]}
				}
			}`, name)
			s, err := ParseSchema(raw)
			if err != nil {
				t.Fatal(err)
			}
			got, warn := s.Canonical()
			if warn == nil || !strings.Contains(warn.Error(), "intersection is empty") {
				t.Errorf("expected an enum conflict, got %v", warn)
			}
			// Only p's conflicting enum is removed. q's incompatible branch
			// should be pruned just as it is for a direct reference.
			out, err := ParseSchema(got)
			if err != nil {
				t.Fatal(err)
			}
			want := SchemaDict{
				"p": SchemaDict{Type: String, MinLength: 2.0, MaxLength: 12.0},
				"q": SchemaDict{AnyOf: SchemaList{SchemaDict{Type: String, Enum: SchemaList{"bar"}, MinLength: 2.0}}},
			}
			if !reflect.DeepEqual(out[Properties], want) {
				t.Errorf("got %s, want properties %v", got, want)
			}
		})
	}
}

func TestRefAliasConflictBeforeCanonical(t *testing.T) {
	s, err := ParseSchema(`{
		"$defs":{"N":{"type":"string","enum":["foo"]},"A":{"$ref":"#/$defs/N"}},
		"type":"object","properties":{"p":{"$ref":"#/$defs/A","enum":["bar"]}}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	// Direct Validate retains its original verdicts and error precedence.
	for level, want := range map[ValidateLevel]string{
		ValidateLevelLoose: "", ValidateLevelLite: "",
		ValidateLevelStrict: "intersection is empty",
		ValidateLevelUltra:  "not allowed at the same level as $ref",
	} {
		err := s.Validate(WithValidateLevel(level))
		if (err == nil) != (want == "") || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: got %v, want %q", level, err, want)
		}
	}

	// The budget fallback must leave the conflicting enum for local repair.
	if dropped := stripRefSiblings(SchemaDict(s), SchemaDict(s), nil); len(dropped) != 0 {
		t.Fatalf("removed conflicting siblings before repair: %v", dropped)
	}
}

func TestCanonicalRefConflictThroughRootAliases(t *testing.T) {
	for _, ref := range []string{"#", "#/$defs/A", "#/$defs/B"} {
		t.Run(ref, func(t *testing.T) {
			s := Schema{
				Type: Object,
				Defs: SchemaDict{
					"A": SchemaDict{Ref: "#"},
					"B": SchemaDict{Ref: "#/$defs/A"},
				},
				Properties: SchemaDict{
					"conflict": SchemaDict{Ref: ref, Type: String},
					"child":    SchemaDict{Ref: ref, Type: Object},
				},
			}
			got, warning := s.Canonical()
			out, err := ParseSchema(got)
			if err != nil {
				t.Fatal(err)
			}
			want := SchemaDict{"conflict": SchemaDict{}, "child": SchemaDict{Ref: ref}}
			if warning == nil || !reflect.DeepEqual(out[Properties], want) {
				t.Fatalf("got %s, warning %v; want properties %v", got, warning, want)
			}
		})
	}
}

// Repeated calls on one schema must return one string, whatever order the keys
// are visited in.
func TestCanonicalIndependentOfKeyOrder(t *testing.T) {
	for _, tc := range []struct {
		name, schema, want string
	}{
		{
			name:   "definition rewritten during distribution still rules out a branch",
			schema: `{"$defs":{"Target":{"type":"object","anyOf":[{"properties":{"path":{"type":"string"}},"required":["path"]},{"properties":{"url":{"type":"string"}},"required":["url"]}]}},"type":"object","properties":{"target":{"type":"string","anyOf":[{"enum":["auto"]},{"$ref":"#/$defs/Target"}]}}}`,
			want:   `{"$defs":{"Target":{"anyOf":[{"properties":{"path":{"type":"string"}},"required":["path"],"type":"object"},{"properties":{"url":{"type":"string"}},"required":["url"],"type":"object"}]}},"properties":{"target":{"anyOf":[{"enum":["auto"],"type":"string"}]}},"type":"object"}`,
		},
		{
			name:   "names of hoisted definitions",
			schema: `{"type":"object","properties":{"billing":{"type":"object","properties":{"zip":{"type":"string"}}},"pickup":{"$ref":"#/properties/billing"},"shipping":{"$ref":"#/properties/billing","description":"delivery address"}}}`,
			want:   `{"$defs":{"__ref_properties_billing":{"properties":{"zip":{"type":"string"}},"type":"object"},"__ref_properties_billing_2":{"properties":{"zip":{"type":"string"}},"type":"object"}},"properties":{"billing":{"properties":{"zip":{"type":"string"}},"type":"object"},"pickup":{"$ref":"#/$defs/__ref_properties_billing"},"shipping":{"$ref":"#/$defs/__ref_properties_billing_2","description":"delivery address"}},"type":"object"}`,
		},
		{
			name:   "properties repaired in turn",
			schema: `{"type":"object","properties":{"a":{"anyOf":[{"anyOf":[{"type":"string","minLength":2,"maxLength":1}]}]},"b":{"$ref":"#/properties/a","type":"string","maxLength":5}}}`,
			want:   `{"properties":{"a":{"anyOf":[{"anyOf":[{"type":"string"}]}]},"b":{"anyOf":[{"anyOf":[{"maxLength":5,"type":"string"}]}]}},"type":"object"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := 0; i < 50; i++ {
				s, err := ParseSchema(tc.schema)
				if err != nil {
					t.Fatal(err)
				}
				if got, _ := s.Canonical(); got != tc.want {
					t.Fatalf("run %d: got %s, want %s", i, got, tc.want)
				}
			}
		})
	}
}

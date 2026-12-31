package walle

// validationContext manages state during validation
type validationContext struct {
	canonical            bool
	retainedBoundWarning error
	SchemaRoot           map[string]any      `json:"schema_root,omitempty"`
	RefPaths             map[string]struct{} `json:"ref_paths,omitempty"`
}

func newValidationContext() *validationContext {
	return &validationContext{
		RefPaths: make(map[string]struct{}),
	}
}

func (c *validationContext) RaiseError(message string, path schemaPath) error {
	return NewSchemaError(message, path.String(), nil)
}

func (c *validationContext) RaiseErrorWithSimplify(message string, path schemaPath, simplifyFunc SimplifyFunc) error {
	err := NewSchemaError(message, path.String(), simplifyFunc).(*SchemaError)
	err.pathParts = append([]string(nil), path.Parts...)
	return err
}

// Keep the first retained bound alongside any earlier repair warning.
func (c *validationContext) retainBoundWarning(message string, path schemaPath) {
	if c.retainedBoundWarning == nil {
		c.retainedBoundWarning = c.RaiseError(message, path)
	}
}

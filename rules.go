package alfakit

import (
	"context"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// isArray is PHP's `array` rule: a list or a map.
var isArray = rule.Func(func(_ context.Context, field validation.Field) error {
	switch field.Value.(type) {
	case []any, map[string]any:
		return nil
	}
	return &validation.Failure{Rule: "array"}
})

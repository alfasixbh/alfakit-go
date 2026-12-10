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

// blockLimits refuses more items of a block than its MaxItems.
func blockLimits(blocks []*Block, s *Scope) validation.Rule {
	return rule.Func(func(_ context.Context, field validation.Field) error {
		items, _ := field.Value.([]any)
		for _, block := range blocks {
			if block.maxItems == nil {
				continue
			}
			count := 0
			for _, item := range items {
				if asState(item)["type"] == block.name {
					count++
				}
			}
			if count > *block.maxItems {
				message := translatorOf(s).Choice("forms.builder.block_max_items", *block.maxItems, "block", translateLabel(s, block.translateLabel, block.labelText()))
				return &validation.Failure{Rule: "max", Message: message}
			}
		}
		return nil
	})
}

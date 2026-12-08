package alfakit

import (
	"context"
	"strconv"
	"strings"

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
func blockLimits(blocks []*Block) validation.Rule {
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
				return &validation.Failure{Rule: "max", Message: "The :attribute field may not have more than " + strconv.Itoa(*block.maxItems) + " " + strings.ToLower(block.labelText()) + " blocks."}
			}
		}
		return nil
	})
}

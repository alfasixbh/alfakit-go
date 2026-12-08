package alfakit

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// Option is one choice of a select. Values are sent to the browser as text.
type Option struct {
	Value any
	Label string
}

// Select is a dropdown of options, from a list or a belongs-to relationship.
// PHP: Forms\Components\Select.
type Select struct {
	fieldBase[*Select]

	options               []Option
	optionsUsing          func(s *Scope) []Option
	relationship          string
	titleAttribute        string
	preload               bool
	searchable            bool
	multiple              bool
	native                bool
	selectablePlaceholder bool
	minItems              *int
	maxItems              *int
	reorderable           bool
	boolean               bool
}

// NewSelect returns a select for a state path.
func NewSelect(name string) *Select {
	f := &Select{selectablePlaceholder: true}
	f.fieldBase = newFieldBase(f, name)
	return f
}

// ComponentType is "Select".
func (f *Select) ComponentType() string { return "Select" }

// Options are the choices, in order.
func (f *Select) Options(options ...Option) *Select { f.options = options; return f }

// OptionsUsing computes the choices per scope (`->options(fn (Get $get) => …)`).
func (f *Select) OptionsUsing(options func(s *Scope) []Option) *Select {
	f.optionsUsing = options
	return f
}

// Boolean offers Yes (1) and No (0).
func (f *Select) Boolean() *Select {
	f.options = []Option{{Value: "1", Label: "Yes"}, {Value: "0", Label: "No"}}
	f.boolean = true
	if f.placeholder == "" {
		f.placeholder = "-"
	}
	return f
}

// Relationship offers the records of a belongs-to relationship of the resource's data
// source, named by titleAttribute (the source must implement [OptionsSource]).
func (f *Select) Relationship(name, titleAttribute string) *Select {
	f.relationship, f.titleAttribute = name, titleAttribute
	return f
}

// Preload loads a relationship's options with the form (they always are, for now).
func (f *Select) Preload() *Select { f.preload = true; return f }

// Searchable lets the user filter the options by typing.
func (f *Select) Searchable() *Select { f.searchable = true; return f }

// Multiple accepts several options; the state is a list.
func (f *Select) Multiple() *Select { f.multiple = true; return f }

// Native uses the browser's own select.
func (f *Select) Native() *Select { f.native = true; return f }

// SelectablePlaceholder(false) stops the user choosing the empty placeholder.
func (f *Select) SelectablePlaceholder(selectable bool) *Select {
	f.selectablePlaceholder = selectable
	return f
}

// MinItems is the fewest options a multiple select accepts.
func (f *Select) MinItems(count int) *Select { f.minItems = &count; return f }

// MaxItems is the most options a multiple select accepts.
func (f *Select) MaxItems(count int) *Select { f.maxItems = &count; return f }

// Reorderable lets the user reorder a multiple select's choices.
func (f *Select) Reorderable() *Select { f.reorderable = true; return f }

// OptionsFor are the choices for the scope.
func (f *Select) OptionsFor(s *Scope) []Option {
	switch {
	case f.optionsUsing != nil:
		return f.optionsUsing(s)
	case f.relationship != "":
		return s.relationOptions(f.relationship, f.titleAttribute)
	}
	return f.options
}

// ToSchema is the select in the schema contract.
func (f *Select) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("Select", c.Scope)
	options := []Map{}
	for _, option := range f.OptionsFor(c.Scope) {
		options = append(options, Map{"value": keyString(option.Value), "label": option.Label})
	}
	m["options"] = options
	putBool(m, "multiple", f.multiple)
	putBool(m, "searchable", f.searchable)
	putBool(m, "native", f.native)
	m["selectablePlaceholder"] = f.selectablePlaceholder
	putInt(m, "minItems", f.minItems)
	putInt(m, "maxItems", f.maxItems)
	putBool(m, "reorderable", f.reorderable)
	return m
}

// DefaultState is the default, or null ([] for a multiple select).
func (f *Select) DefaultState(*Scope) any {
	if f.multiple {
		return f.baseDefault([]any{})
	}
	return f.baseDefault(nil)
}

// Hydrate reads the record's value.
func (f *Select) Hydrate(r *Record, _ *Scope) any {
	value := r.Get(f.name)
	if f.multiple && value == nil {
		return []any{}
	}
	return value
}

// Dehydrate saves the chosen value (a list for a multiple select, an empty choice as null).
func (f *Select) Dehydrate(value any, s *Scope) (any, bool) {
	if f.multiple && value == nil {
		value = []any{}
	}
	if value == "" {
		value = nil
	}
	return value, f.keep(s)
}

// Rules accept only the options (`in:`); a multiple select accepts a list of them.
func (f *Select) Rules(s *Scope) FieldRules {
	var own []Rule
	allowed := []string{}
	for _, option := range f.OptionsFor(s) {
		allowed = append(allowed, keyString(option.Value))
	}
	switch {
	case f.multiple:
		own = append(own, NewRule("array", isList))
		if f.minItems != nil {
			own = append(own, NewRule("min:"+strconv.Itoa(*f.minItems), rule.Min(*f.minItems)))
		}
		if f.maxItems != nil {
			own = append(own, NewRule("max:"+strconv.Itoa(*f.maxItems), rule.Max(*f.maxItems)))
		}
		if len(allowed) > 0 || f.relationship != "" {
			// PHP checks each item under `path.*`; its rules list for the path leaves it out.
			own = append(own, Rule{Check: oneOf(allowed)})
		}
	case f.boolean:
		// PHP's boolean select has no rule of its own; its options are fixed.
	case len(allowed) > 0 || f.relationship != "":
		own = append(own, NewRule("in:"+quoted(allowed), oneOf(allowed)))
	}
	return f.baseRules(s, own...)
}

// quoted is a list as PHP's `in:` rule writes it: "draft","published".
func quoted(values []string) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
	}
	return strings.Join(parts, ",")
}

// oneOf accepts a value (or each value of a list) whose text is among allowed, as PHP's
// `in:` compares: the option 2 matches "2".
func oneOf(allowed []string) validation.Rule {
	return rule.Func(func(_ context.Context, field validation.Field) error {
		values, isList := field.Value.([]any)
		if !isList {
			values = []any{field.Value}
		}
		for _, value := range values {
			text, ok := textOf(value)
			if !ok || !contains(allowed, text) {
				return &validation.Failure{Rule: "in"}
			}
		}
		return nil
	})
}

// isList is PHP's `array` rule for a list.
var isList = rule.Func(func(_ context.Context, field validation.Field) error {
	if _, ok := field.Value.([]any); !ok {
		return &validation.Failure{Rule: "array"}
	}
	return nil
})

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

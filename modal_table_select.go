package alfakit

import (
	"context"
	"strconv"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// ModalTableSelect chooses records in a table shown in a modal; the state is the chosen
// key (or keys). PHP: Forms\Components\ModalTableSelect.
//
// Ported: the field's schema, rules and state, with labels of chosen records from a
// relationship or OptionLabelsUsing. Not ported: the picker table itself (`tableConfiguration`
// and the `table=1` options request), which belongs to the tables area.
type ModalTableSelect struct {
	fieldBase[*ModalTableSelect]

	relationship     string
	titleAttribute   string
	multiple         bool
	minItems         *int
	maxItems         *int
	modalHeading     string
	modalSubmitLabel string
	selectLabel      string
	selectIcon       string
	optionLabels     func(values []any, s *Scope) map[string]string
}

// UI text of modal table selects (translatable later).
const (
	modalTableSelectLabel   = "Select"
	modalTableSelectHeading = "Select "
)

// NewModalTableSelect returns a modal table select for a state path.
func NewModalTableSelect(name string) *ModalTableSelect {
	f := &ModalTableSelect{}
	f.fieldBase = newChoiceBase(f, name)
	return f
}

// ComponentType is "ModalTableSelect".
func (f *ModalTableSelect) ComponentType() string { return "ModalTableSelect" }

// Relationship chooses records of a BelongsTo relationship, titled by an attribute.
func (f *ModalTableSelect) Relationship(name, titleAttribute string) *ModalTableSelect {
	f.relationship, f.titleAttribute = name, titleAttribute
	return f
}

// RecordTitleAttribute is the attribute that titles chosen records.
func (f *ModalTableSelect) RecordTitleAttribute(attribute string) *ModalTableSelect {
	f.titleAttribute = attribute
	return f
}

// Multiple chooses several records; the state is a list of keys.
func (f *ModalTableSelect) Multiple() *ModalTableSelect { f.multiple = true; return f }

// MinItems is the fewest records a multiple select accepts.
func (f *ModalTableSelect) MinItems(count int) *ModalTableSelect { f.minItems = &count; return f }

// MaxItems is the most records a multiple select accepts.
func (f *ModalTableSelect) MaxItems(count int) *ModalTableSelect { f.maxItems = &count; return f }

// ModalHeading is the modal's heading (default "Select <label>").
func (f *ModalTableSelect) ModalHeading(heading string) *ModalTableSelect {
	f.modalHeading = heading
	return f
}

// ModalSubmitActionLabel is the modal's submit button label (default "Select").
func (f *ModalTableSelect) ModalSubmitActionLabel(label string) *ModalTableSelect {
	f.modalSubmitLabel = label
	return f
}

// SelectActionLabel is the label of the button that opens the modal (default "Select").
func (f *ModalTableSelect) SelectActionLabel(label string) *ModalTableSelect {
	f.selectLabel = label
	return f
}

// SelectActionIcon is the icon of the button that opens the modal.
func (f *ModalTableSelect) SelectActionIcon(icon string) *ModalTableSelect {
	f.selectIcon = icon
	return f
}

// OptionLabelsUsing names chosen keys (PHP `getOptionLabelsUsing`).
func (f *ModalTableSelect) OptionLabelsUsing(labels func(values []any, s *Scope) map[string]string) *ModalTableSelect {
	f.optionLabels = labels
	return f
}

func (f *ModalTableSelect) chosen(value any) []any {
	if f.multiple {
		return toList(value)
	}
	if value == nil || value == "" {
		return nil
	}
	return []any{value}
}

// OptionLabels names chosen keys: OptionLabelsUsing, or the relationship's records.
func (f *ModalTableSelect) OptionLabels(values []any, s *Scope) map[string]string {
	labels := map[string]string{}
	if len(values) == 0 {
		return labels
	}
	if f.optionLabels != nil {
		for key, label := range f.optionLabels(values, s) {
			labels[key] = label
		}
		return labels
	}
	if f.relationship != "" {
		for _, option := range s.loadOptions(OptionsQuery{Relation: f.relationship, TitleAttribute: f.titleAttribute, Keys: values}) {
			labels[keyString(option.Value)] = option.Label
		}
	}
	return labels
}

// ToSchema is the select in the schema contract.
func (f *ModalTableSelect) ToSchema(c *SchemaContext) Map {
	s := c.Scope
	m := f.baseSchema("ModalTableSelect", s)
	putBool(m, "multiple", f.multiple)
	if labels := f.OptionLabels(f.chosen(s.Get(f.StatePath())), s); len(labels) > 0 {
		m["selectedLabels"] = labels
	} else {
		m["selectedLabels"] = []any{}
	}
	if f.multiple {
		putInt(m, "maxItems", f.maxItems)
		putInt(m, "minItems", f.minItems)
	}
	heading := f.modalHeading
	if heading == "" {
		label, _ := m["label"].(string)
		heading = modalTableSelectHeading + lowerFirst(label)
	}
	m["modalHeading"] = heading
	m["modalSubmitActionLabel"] = orDefault(f.modalSubmitLabel, modalTableSelectLabel)
	m["selectActionLabel"] = orDefault(f.selectLabel, modalTableSelectLabel)
	if f.selectIcon != "" {
		m["selectActionIcon"] = ResolveIcon(f.selectIcon)
	}
	m["tableStateIdentifier"] = "table"
	return m
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// DefaultState is the default, or null (a list for a multiple select).
func (f *ModalTableSelect) DefaultState(*Scope) any {
	if f.multiple {
		return toList(f.baseDefault(nil))
	}
	return f.baseDefault(nil)
}

// Hydrate reads the record's key (or keys).
func (f *ModalTableSelect) Hydrate(r *Record, _ *Scope) any {
	if f.multiple {
		return toList(r.Get(f.StatePath()))
	}
	return r.Get(f.StatePath())
}

// Dehydrate saves the key, or the list of keys.
func (f *ModalTableSelect) Dehydrate(value any, s *Scope) (any, bool) {
	if f.multiple {
		return toList(value), f.keep(s)
	}
	return dehydrateSingle(value, false), f.keep(s)
}

// known refuses keys that name no record.
func (f *ModalTableSelect) known(s *Scope) Rule {
	return Rule{Check: rule.Func(func(_ context.Context, field validation.Field) error {
		values := f.chosen(field.Value)
		labels := f.OptionLabels(values, s)
		for _, value := range values {
			if _, ok := labels[keyString(value)]; !ok {
				return &validation.Failure{Rule: "in"}
			}
		}
		return nil
	})}
}

// Rules are the list's shape and size, and the chosen records must exist.
func (f *ModalTableSelect) Rules(s *Scope) FieldRules {
	if !f.multiple {
		return f.baseRules(s, f.known(s))
	}
	own := []Rule{NewRule("array", rule.Func(func(_ context.Context, field validation.Field) error {
		if _, ok := field.Value.([]any); ok || field.Value == nil {
			return nil
		}
		return &validation.Failure{Rule: "array"}
	}))}
	if f.minItems != nil {
		own = append(own, NewRule("min:"+strconv.Itoa(*f.minItems), rule.Min(*f.minItems)))
	}
	if f.maxItems != nil {
		own = append(own, NewRule("max:"+strconv.Itoa(*f.maxItems), rule.Max(*f.maxItems)))
	}
	rules := f.baseRules(s, own...)
	for i := range toList(s.Get(f.StatePath())) {
		item := FieldRules{OmitPresence: true}
		item.Add(f.known(s))
		rules.Nest(strconv.Itoa(i), item)
	}
	return rules
}

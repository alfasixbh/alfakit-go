package alfakit

import (
	"context"
	"slices"
	"strings"
)

// Form is a resource's form: its components and how many grid columns they share.
type Form struct {
	Components []Component
	columns    any
}

// NewForm returns a form of components.
func NewForm(components ...Component) *Form {
	return &Form{Components: components}
}

// Columns is how many grid columns the components share (default 2 from `lg` up).
func (f *Form) Columns(columns any) *Form { f.columns = columns; return f }

// Fields are the form's visible fields.
func (f *Form) Fields(s *Scope) []Field { return Fields(f.Components, s) }

// DefaultState is the state of a new record: each field's default, nested by state path.
func (f *Form) DefaultState(s *Scope) map[string]any {
	state := map[string]any{}
	for _, field := range f.Fields(s) {
		assign(state, field.StatePath(), field.DefaultState(s))
	}
	return state
}

// StateOf is the state of a record's form.
func (f *Form) StateOf(record *Record, s *Scope) map[string]any {
	state := map[string]any{}
	for _, path := range stateContainers(f.Components, s) {
		assign(state, path, cloneValue(record.Get(path)))
	}
	for _, field := range f.Fields(s) {
		assign(state, field.StatePath(), field.Hydrate(record, s))
	}
	return state
}

// Block is the form block of a page (`FormBlock` in the contract).
func (f *Form) Block(s *Scope, state map[string]any, actions []Map) Map {
	return Map{
		"type":       "Form",
		"key":        "form",
		"component":  "form",
		"operation":  string(s.Operation),
		"components": Schemas(f.Components, s, ""),
		"state":      state,
		"columns":    columnsOf(f.columns, Columns{"default": 1, "lg": 2}),
		"actions":    list(actions),
	}
}

// Rules are each visible field's rules, by state path.
func (f *Form) Rules(s *Scope) map[string]FieldRules {
	rules := map[string]FieldRules{}
	for _, field := range f.Fields(s) {
		rules[field.StatePath()] = field.Rules(s)
	}
	return rules
}

// normalizer is a field that turns its submitted value into what its rules check (a
// numeric input reads "12" as 12).
type normalizer interface {
	normalize(value any) any
}

// Validate checks submitted data with every visible field's rules and returns what is
// saved: each field's dehydrated value, nested by state path. Like Laravel's TrimStrings and
// ConvertEmptyStringsToNull middleware, text is trimmed and empty text is null first.
//
// The error is a rule that could not run; invalid data gives Errors.
func (f *Form) Validate(ctx context.Context, data map[string]any, s *Scope) (map[string]any, Errors, error) {
	input := cleanInput(data).(map[string]any)
	fields := f.Fields(s)
	for _, field := range fields {
		if n, ok := field.(normalizer); ok {
			if value, present := lookup(input, field.StatePath()); present {
				assign(input, field.StatePath(), n.normalize(value))
			}
		}
	}

	failed, err := Validate(ctx, input, f.Rules(s))
	if err != nil || len(failed) > 0 {
		return nil, failed, err
	}

	values := map[string]any{}
	for _, field := range fields {
		value, _ := lookup(input, field.StatePath())
		if saved, keep := field.Dehydrate(value, s); keep {
			assign(values, field.StatePath(), saved)
		}
	}
	return values, nil, nil
}

// untrimmed are the keys Laravel's TrimStrings middleware leaves alone.
var untrimmed = []string{"current_password", "password", "password_confirmation"}

// cleanInput trims text and turns empty text into null, through maps and lists.
func cleanInput(value any) any {
	switch v := value.(type) {
	case nil:
		return map[string]any{}
	case string:
		v = strings.TrimSpace(v)
		if v == "" {
			return nil
		}
		return v
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			switch {
			case item == nil:
				out[key] = nil
			case slices.Contains(untrimmed, key) && item != "":
				// Laravel's TrimStrings leaves passwords as typed.
				out[key] = item
			default:
				out[key] = cleanInput(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			if item != nil {
				out[i] = cleanInput(item)
			}
		}
		return out
	}
	return value
}

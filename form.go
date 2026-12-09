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
		setPath(state, field.StatePath(), field.DefaultState(s))
	}
	return state
}

// StateOf is the state of a record's form: each field's value read from the record
// (`FormatStateUsing` applied).
func (f *Form) StateOf(record *Record, s *Scope) map[string]any {
	state := map[string]any{}
	for _, path := range stateContainers(f.Components, s) {
		assign(state, path, cloneValue(record.Get(path)))
	}
	for _, field := range f.Fields(s) {
		setPath(state, field.StatePath(), hydrateField(field, record, s))
	}
	return state
}

// ServerState is the server's own state for the scope: the record's, or the defaults.
func (f *Form) ServerState(s *Scope) map[string]any {
	if s.Record != nil {
		return f.StateOf(s.Record, s)
	}
	return f.DefaultState(s)
}

// hydrateField reads a field's value from a record.
func hydrateField(field Field, record *Record, s *Scope) any {
	value := field.Hydrate(record, s)
	if base, ok := field.(fieldState); ok {
		value = base.formatHydrated(value, s)
	}
	return value
}

// ClientState is the state the browser sent, limited to the visible fields' paths, with
// read-only and disabled fields (and fields the browser did not have) at the server's value.
func (f *Form) ClientState(data map[string]any, s *Scope) map[string]any {
	var server map[string]any
	state := map[string]any{}
	for _, field := range f.Fields(s) {
		path := field.StatePath()
		value, present := lookup(data, path)
		if !present || isReadOnly(field, s) || isDisabled(field, s) {
			if server == nil {
				server = f.ServerState(s)
			}
			value, _ = lookup(server, path)
		}
		setPath(state, path, value)
	}
	return state
}

// VisibleState is the state without the values of hidden fields (they never reach the
// browser).
func (f *Form) VisibleState(state map[string]any, s *Scope) map[string]any {
	visible := map[string]any{}
	for _, field := range f.Fields(s) {
		value, _ := lookup(state, field.StatePath())
		setPath(visible, field.StatePath(), value)
	}
	return visible
}

// Block is the form block of a page (`FormBlock` in the contract).
func (f *Form) Block(s *Scope, state map[string]any, actions []Map) Map {
	return Map{
		"type":       "Form",
		"key":        "form",
		"component":  "form",
		"operation":  string(s.Operation),
		"components": Schemas(f.Components, s, ""),
		"state":      f.VisibleState(state, s),
		"columns":    columnsOf(f.columns, Columns{"default": 1, "lg": 2}),
		"actions":    list(actions),
	}
}

// Payload is the answer of a refresh (`FormPayload`): components and state for the scope.
func (f *Form) Payload(s *Scope) Map {
	return Map{
		"components": Schemas(f.Components, s, ""),
		"state":      f.VisibleState(s.State, s),
		"columns":    columnsOf(f.columns, Columns{"default": 1, "lg": 2}),
	}
}

// FieldAt is the field whose state path is path, or the one that holds it (a repeater for
// `items.0.name`), or nil.
func (f *Form) FieldAt(path string, s *Scope) Field {
	var holder Field
	for _, field := range f.Fields(s) {
		own := field.StatePath()
		if own == path {
			return field
		}
		if strings.HasPrefix(path, own+".") && (holder == nil || len(own) > len(holder.StatePath())) {
			holder = field
		}
	}
	return holder
}

// Rules are the rules of each visible, enabled field (and the paths under it), by state
// path.
func (f *Form) Rules(s *Scope) map[string]FieldRules {
	rules := map[string]FieldRules{}
	for _, field := range f.Fields(s) {
		if isDisabled(field, s) {
			continue
		}
		field.Rules(s).Flatten(field.StatePath(), rules)
	}
	return rules
}

// Dehydrated is what a save receives from a state: each enabled field's dehydrated value,
// nested by state path.
func (f *Form) Dehydrated(state map[string]any, s *Scope) map[string]any {
	values := map[string]any{}
	for _, field := range f.Fields(s) {
		if saved, keep := dehydrateField(field, state, s); keep {
			setPath(values, field.StatePath(), saved)
		}
	}
	return values
}

// dehydrateField is a field's value as it is saved, and false when it is not.
func dehydrateField(field Field, state map[string]any, s *Scope) (any, bool) {
	value, _ := lookup(state, field.StatePath())
	if base, ok := field.(fieldState); ok {
		if base.IsDisabled(s) && !base.dehydratedWhenDisabled() {
			return nil, false
		}
		value = base.beforeDehydrate(value, s)
	}
	return field.Dehydrate(value, s)
}

func isDisabled(field Field, s *Scope) bool {
	base, ok := field.(fieldState)
	return ok && base.IsDisabled(s)
}

func isReadOnly(field Field, s *Scope) bool {
	base, ok := field.(fieldState)
	return ok && base.IsReadOnly(s)
}

// normalizer is a field that turns its submitted value into what its rules check (a
// numeric input reads "12" as 12).
type normalizer interface {
	normalize(value any) any
}

// saver is a field that does more than return its value when the form is saved (moves
// uploaded files, syncs a relationship). It returns the value to save, and false to leave
// it out of the record's attributes.
type saver interface {
	save(ctx context.Context, value any, s *Scope) (any, bool, error)
}

// Validate checks submitted data with every visible field's rules and returns what is
// saved: each field's dehydrated value, nested by state path. Like Laravel's TrimStrings and
// ConvertEmptyStringsToNull middleware, text is trimmed and empty text is null first;
// read-only and disabled fields keep the server's value.
//
// The error is a rule that could not run; invalid data gives Errors.
func (f *Form) Validate(ctx context.Context, data map[string]any, s *Scope) (map[string]any, Errors, error) {
	input := f.ClientState(cleanInput(data).(map[string]any), s)
	s = s.WithState(input)
	fields := f.Fields(s)
	for _, field := range fields {
		if n, ok := field.(normalizer); ok {
			if value, present := lookup(input, field.StatePath()); present {
				setPath(input, field.StatePath(), n.normalize(value))
			}
		}
	}

	failed, err := Validate(ctx, input, f.Rules(s))
	if err != nil || len(failed) > 0 {
		return nil, failed, err
	}

	values := f.Dehydrated(input, s)
	for _, field := range fields {
		saving, ok := field.(saver)
		if !ok {
			continue
		}
		value, present := lookup(values, field.StatePath())
		if !present {
			continue
		}
		saved, keep, err := saving.save(ctx, value, s)
		if err != nil {
			return nil, nil, err
		}
		if keep {
			setPath(values, field.StatePath(), saved)
		} else {
			forgetPath(values, field.StatePath())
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

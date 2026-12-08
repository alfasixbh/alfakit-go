package alfakit

// fieldBase is what every field shares: label, help, required, disabled, visibility, column
// span, default, live, extra rules. Field types embed fieldBase[*TheirType]; its builder
// methods return the field type itself, so calls chain:
//
//	alfakit.NewTextInput("title").Label("Post title").Required().MaxLength(120)
//
// T is the embedding type (a pointer); self is set by the type's constructor.
type fieldBase[T any] struct {
	self T

	name         string
	label        *string
	helperText   string
	hint         string
	placeholder  string
	required     Condition
	disabled     Condition
	hidden       Condition
	readOnly     bool
	autofocus    bool
	columnSpan   any
	defaultValue any
	hasDefault   bool
	live         bool
	liveOnBlur   bool
	liveDebounce *int
	notSaved     Condition
	rules        []Rule
}

func newFieldBase[T any](self T, name string) fieldBase[T] {
	return fieldBase[T]{self: self, name: name}
}

func fixed(value bool) Condition {
	if !value {
		return nil
	}
	return func(*Scope) bool { return true }
}

func (c Condition) eval(s *Scope) bool {
	return c != nil && c(s)
}

// Label sets the label (default: made from the name, `is_featured` → "Is featured").
func (f *fieldBase[T]) Label(label string) T { f.label = &label; return f.self }

// HelperText is shown under the field.
func (f *fieldBase[T]) HelperText(text string) T { f.helperText = text; return f.self }

// Hint is shown beside the label.
func (f *fieldBase[T]) Hint(text string) T { f.hint = text; return f.self }

// Placeholder is shown in the empty input.
func (f *fieldBase[T]) Placeholder(text string) T { f.placeholder = text; return f.self }

// Required marks the field as required and validates it so.
func (f *fieldBase[T]) Required() T { f.required = fixed(true); return f.self }

// RequiredWhen makes the field required when the condition holds for the scope.
func (f *fieldBase[T]) RequiredWhen(condition Condition) T { f.required = condition; return f.self }

// Disabled disables the input.
func (f *fieldBase[T]) Disabled() T { f.disabled = fixed(true); return f.self }

// DisabledWhen disables the input when the condition holds.
func (f *fieldBase[T]) DisabledWhen(condition Condition) T { f.disabled = condition; return f.self }

// Hidden leaves the field out of the form: its JSON, state and validation.
func (f *fieldBase[T]) Hidden() T { f.hidden = fixed(true); return f.self }

// HiddenWhen hides the field when the condition holds.
func (f *fieldBase[T]) HiddenWhen(condition Condition) T { f.hidden = condition; return f.self }

// VisibleWhen shows the field only when the condition holds.
func (f *fieldBase[T]) VisibleWhen(condition Condition) T {
	f.hidden = func(s *Scope) bool { return !condition(s) }
	return f.self
}

// ReadOnly shows the value without letting the user change it.
func (f *fieldBase[T]) ReadOnly() T { f.readOnly = true; return f.self }

// Autofocus focuses the input when the form opens.
func (f *fieldBase[T]) Autofocus() T { f.autofocus = true; return f.self }

// ColumnSpan is how many grid columns the field takes: 2 (from the `lg` breakpoint up),
// "full", or a map per breakpoint (`alfakit.Columns{"default": 2, "md": 1}`).
func (f *fieldBase[T]) ColumnSpan(span any) T { f.columnSpan = span; return f.self }

// ColumnSpanFull makes the field take a whole row.
func (f *fieldBase[T]) ColumnSpanFull() T { f.columnSpan = "full"; return f.self }

// Default is the value of a new record's form.
func (f *fieldBase[T]) Default(value any) T {
	f.defaultValue, f.hasDefault = value, true
	return f.self
}

// Live makes changes refresh the form on the server, after a 150 ms debounce.
func (f *fieldBase[T]) Live() T { f.live = true; return f.self }

// LiveOnBlur refreshes the form when the input loses focus.
func (f *fieldBase[T]) LiveOnBlur() T { f.live, f.liveOnBlur = true, true; return f.self }

// LiveDebounce refreshes the form after the given milliseconds without typing.
func (f *fieldBase[T]) LiveDebounce(milliseconds int) T {
	f.live, f.liveDebounce = true, &milliseconds
	return f.self
}

// Dehydrated(false) leaves the value out of what is saved.
func (f *fieldBase[T]) Dehydrated(dehydrated bool) T {
	f.notSaved = fixed(!dehydrated)
	return f.self
}

// Rule adds a validation rule beyond the field's own:
//
//	alfakit.NewTextInput("slug").Rule(alfakit.NewRule("alpha_dash", rule.AlphaDash))
func (f *fieldBase[T]) Rule(rules ...Rule) T { f.rules = append(f.rules, rules...); return f.self }

// Name is the field's name.
func (f *fieldBase[T]) Name() string { return f.name }

// StatePath is the field's path in the form state.
func (f *fieldBase[T]) StatePath() string { return f.name }

// Children: a field has none.
func (f *fieldBase[T]) Children() []Component { return nil }

// Visible reports whether the field is shown for the scope.
func (f *fieldBase[T]) Visible(s *Scope) bool { return !f.hidden.eval(s) }

// LabelText is the label, or one made from the name.
func (f *fieldBase[T]) LabelText() string {
	if f.label != nil {
		return *f.label
	}
	return LabelFromName(f.name, false)
}

// baseSchema is the keys every field has (PHP Component::toSchema then Field::toSchema).
func (f *fieldBase[T]) baseSchema(kind string, s *Scope) Map {
	m := Map{
		"type":      kind,
		"key":       f.name,
		"name":      f.name,
		"statePath": f.name,
	}
	putString(m, "label", f.LabelText())
	putBool(m, "disabled", f.disabled.eval(s))
	putValue(m, "columnSpan", spanOf(f.columnSpan))
	putBool(m, "required", f.required.eval(s))
	putBool(m, "readOnly", f.readOnly)
	putBool(m, "autofocus", f.autofocus)
	putString(m, "placeholder", f.placeholder)
	putString(m, "helperText", f.helperText)
	putString(m, "hint", f.hint)
	if f.live {
		live := Map{"onBlur": f.liveOnBlur, "debounce": nil}
		switch {
		case f.liveDebounce != nil:
			live["debounce"] = *f.liveDebounce
		case !f.liveOnBlur:
			live["debounce"] = 150
		}
		m["live"] = live
	}
	return m
}

// baseDefault is the default state, or fallback.
func (f *fieldBase[T]) baseDefault(fallback any) any {
	if f.hasDefault {
		return f.defaultValue
	}
	return fallback
}

// baseRules are `required`/`nullable` and the extra rules; field types add their own
// between them (PHP: required, type rules, then `rules()`).
func (f *fieldBase[T]) baseRules(s *Scope, own ...Rule) FieldRules {
	rules := FieldRules{Label: f.LabelText(), Required: f.required.eval(s)}
	rules.Add(own...)
	rules.Add(f.rules...)
	return rules
}

// keep reports whether the value is saved.
func (f *fieldBase[T]) keep(s *Scope) bool {
	return !f.notSaved.eval(s)
}

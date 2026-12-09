package alfakit

import (
	"strconv"
	"strings"

	"go.laravel.com/validation/rule"
)

// Toggle is an on/off switch, saved as a boolean. PHP: Forms\Components\Toggle.
type Toggle struct {
	fieldBase[*Toggle]
	booleanRules

	inline   bool
	onIcon   string
	offIcon  string
	onColor  string
	offColor string
}

// NewToggle returns a toggle for a state path.
func NewToggle(name string) *Toggle {
	f := &Toggle{inline: true}
	f.fieldBase = newChoiceBase(f, name)
	return f
}

// ComponentType is "Toggle".
func (f *Toggle) ComponentType() string { return "Toggle" }

// Inline puts the switch beside its label (default) or above it.
func (f *Toggle) Inline(inline bool) *Toggle { f.inline = inline; return f }

// OnIcon is shown in the switch when on (a Lucide or `heroicon-o-*` name).
func (f *Toggle) OnIcon(icon string) *Toggle { f.onIcon = icon; return f }

// OffIcon is shown in the switch when off.
func (f *Toggle) OffIcon(icon string) *Toggle { f.offIcon = icon; return f }

// OnColor is the switch's color when on.
func (f *Toggle) OnColor(color string) *Toggle { f.onColor = color; return f }

// OffColor is the switch's color when off.
func (f *Toggle) OffColor(color string) *Toggle { f.offColor = color; return f }

// Accepted requires the toggle to be on.
func (f *Toggle) Accepted() *Toggle { f.accepted = true; return f }

// Declined requires the toggle to be off.
func (f *Toggle) Declined() *Toggle { f.declined = true; return f }

// FixIndistinctState turns the toggle off in the other items of its repeater when it is
// turned on (one item at most is on).
func (f *Toggle) FixIndistinctState() *Toggle {
	return f.Live().AfterStateUpdated(fixIndistinctState)
}

// ToSchema is the toggle in the schema contract.
func (f *Toggle) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("Toggle", c.Scope)
	m["inline"] = f.inline
	if f.onIcon != "" {
		m["onIcon"] = ResolveIcon(f.onIcon)
	}
	if f.offIcon != "" {
		m["offIcon"] = ResolveIcon(f.offIcon)
	}
	putString(m, "onColor", f.onColor)
	putString(m, "offColor", f.offColor)
	return m
}

// DefaultState is the default, or false.
func (f *Toggle) DefaultState(*Scope) any { return f.baseDefault(false) }

// Hydrate reads a stored flag (true, 1, "1") as a boolean.
func (f *Toggle) Hydrate(r *Record, _ *Scope) any { return truthy(r.Get(f.StatePath())) }

// Dehydrate saves a boolean whatever was sent.
func (f *Toggle) Dehydrate(value any, s *Scope) (any, bool) {
	return truthy(value), f.keep(s)
}

// Rules are `boolean` (and `accepted` / `declined`), then the extra rules.
func (f *Toggle) Rules(s *Scope) FieldRules { return f.baseRules(s, f.own()...) }

// Checkbox is a check box, saved as a boolean. PHP: Forms\Components\Checkbox.
type Checkbox struct {
	fieldBase[*Checkbox]
	booleanRules

	inline bool
}

// NewCheckbox returns a check box for a state path.
func NewCheckbox(name string) *Checkbox {
	f := &Checkbox{inline: true}
	f.fieldBase = newChoiceBase(f, name)
	return f
}

// ComponentType is "Checkbox".
func (f *Checkbox) ComponentType() string { return "Checkbox" }

// Inline puts the box beside its label (default) or above it.
func (f *Checkbox) Inline(inline bool) *Checkbox { f.inline = inline; return f }

// Accepted requires the box to be checked (terms of service).
func (f *Checkbox) Accepted() *Checkbox { f.accepted = true; return f }

// Declined requires the box to be unchecked.
func (f *Checkbox) Declined() *Checkbox { f.declined = true; return f }

// FixIndistinctState unchecks the box in the other items of its repeater when it is
// checked (one item at most is checked).
func (f *Checkbox) FixIndistinctState() *Checkbox {
	return f.Live().AfterStateUpdated(fixIndistinctState)
}

// ToSchema is the check box in the schema contract.
func (f *Checkbox) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("Checkbox", c.Scope)
	m["inline"] = f.inline
	return m
}

// DefaultState is the default, or false.
func (f *Checkbox) DefaultState(*Scope) any { return f.baseDefault(false) }

// Hydrate reads a stored flag as a boolean.
func (f *Checkbox) Hydrate(r *Record, _ *Scope) any { return truthy(r.Get(f.StatePath())) }

// Dehydrate saves a boolean whatever was sent.
func (f *Checkbox) Dehydrate(value any, s *Scope) (any, bool) { return truthy(value), f.keep(s) }

// Rules are `boolean` (and `accepted` / `declined`), then the extra rules.
func (f *Checkbox) Rules(s *Scope) FieldRules { return f.baseRules(s, f.own()...) }

// booleanRules are the rules of a boolean field.
type booleanRules struct {
	accepted bool
	declined bool
}

func (b *booleanRules) own() []Rule {
	rules := []Rule{NewRule("boolean", rule.Boolean)}
	if b.accepted {
		rules = append(rules, NewRule("accepted", rule.Accepted))
	}
	if b.declined {
		rules = append(rules, NewRule("declined", rule.Declined))
	}
	return rules
}

// fixIndistinctState sets the same field of the other items of the list to false when the
// field turns on.
func fixIndistinctState(u *StateUpdate) {
	if !truthy(u.State()) {
		return
	}
	parts := strings.Split(u.Path, ".")
	at := -1
	for i := len(parts) - 1; i >= 0; i-- {
		if _, err := strconv.Atoi(parts[i]); err == nil {
			at = i
			break
		}
	}
	if at < 0 {
		return
	}
	listPath := strings.Join(parts[:at], ".")
	relative := strings.Join(parts[at+1:], ".")
	own, _ := strconv.Atoi(parts[at])
	items, _ := lookup(u.state, listPath)
	list, ok := items.([]any)
	if !ok {
		return
	}
	for i := range list {
		if i != own {
			setPath(u.state, listPath+"."+strconv.Itoa(i)+"."+relative, false)
		}
	}
}

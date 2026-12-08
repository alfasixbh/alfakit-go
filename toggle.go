package alfakit

import "go.laravel.com/validation/rule"

// Toggle is an on/off switch, saved as a boolean. PHP: Forms\Components\Toggle.
type Toggle struct {
	fieldBase[*Toggle]

	inline   bool
	onIcon   string
	offIcon  string
	onColor  string
	offColor string
}

// NewToggle returns a toggle for a state path.
func NewToggle(name string) *Toggle {
	f := &Toggle{inline: true}
	f.fieldBase = newFieldBase(f, name)
	return f
}

// ComponentType is "Toggle".
func (f *Toggle) ComponentType() string { return "Toggle" }

// Inline puts the switch beside its label (default) or above it.
func (f *Toggle) Inline(inline bool) *Toggle { f.inline = inline; return f }

// OnIcon is shown in the switch when on (a Lucide icon name).
func (f *Toggle) OnIcon(icon string) *Toggle { f.onIcon = icon; return f }

// OffIcon is shown in the switch when off.
func (f *Toggle) OffIcon(icon string) *Toggle { f.offIcon = icon; return f }

// OnColor is the switch's color when on.
func (f *Toggle) OnColor(color string) *Toggle { f.onColor = color; return f }

// OffColor is the switch's color when off.
func (f *Toggle) OffColor(color string) *Toggle { f.offColor = color; return f }

// ToSchema is the toggle in the schema contract.
func (f *Toggle) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("Toggle", c.Scope)
	m["inline"] = f.inline
	putString(m, "onIcon", f.onIcon)
	putString(m, "offIcon", f.offIcon)
	putString(m, "onColor", f.onColor)
	putString(m, "offColor", f.offColor)
	return m
}

// DefaultState is the default, or false.
func (f *Toggle) DefaultState(*Scope) any { return f.baseDefault(false) }

// Hydrate reads a stored flag (true, 1, "1") as a boolean.
func (f *Toggle) Hydrate(r *Record, _ *Scope) any { return truthy(r.Get(f.name)) }

// Dehydrate saves a boolean whatever was sent.
func (f *Toggle) Dehydrate(value any, s *Scope) (any, bool) {
	return truthy(value), f.keep(s)
}

// Rules are `boolean` and the extra rules.
func (f *Toggle) Rules(s *Scope) FieldRules {
	return f.baseRules(s, NewRule("boolean", rule.Boolean))
}

package alfakit

// Hidden is a value kept in the form state without an input. PHP: Forms\Components\Hidden.
type Hidden struct {
	fieldBase[*Hidden]
}

// NewHidden returns a hidden field for a state path.
func NewHidden(name string) *Hidden {
	f := &Hidden{}
	f.fieldBase = newChoiceBase(f, name)
	f.hiddenLabel = true
	return f
}

// ComponentType is "Hidden".
func (f *Hidden) ComponentType() string { return "Hidden" }

// ToSchema is the hidden field in the schema contract.
func (f *Hidden) ToSchema(c *SchemaContext) Map { return f.baseSchema("Hidden", c.Scope) }

// DefaultState is the default, or null.
func (f *Hidden) DefaultState(*Scope) any { return f.baseDefault(nil) }

// Hydrate reads the record's value.
func (f *Hidden) Hydrate(r *Record, _ *Scope) any { return r.Get(f.StatePath()) }

// Dehydrate saves the value as it is.
func (f *Hidden) Dehydrate(value any, s *Scope) (any, bool) { return value, f.keep(s) }

// Rules are `nullable` (or `required`) and the extra rules.
func (f *Hidden) Rules(s *Scope) FieldRules { return f.baseRules(s) }

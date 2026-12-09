package alfakit

// Group groups components without chrome; with StatePath or Relationship their state nests
// under a path. PHP: Schemas\Components\Group.
type Group struct {
	layoutBase[*Group]
}

// NewGroup returns a group of components.
func NewGroup(components ...Component) *Group {
	c := &Group{}
	c.layoutBase = newLayoutBase(c)
	c.components, c.labelHidden = components, true
	return c
}

// ComponentType is "Group".
func (c *Group) ComponentType() string { return "Group" }

// Schema sets the components (as `->schema([...])`).
func (c *Group) Schema(components ...Component) *Group { c.components = components; return c }

// Components sets the components (as `->components([...])`).
func (c *Group) Components(components ...Component) *Group { return c.Schema(components...) }

// StatePath nests the children's state under a path: `StatePath("meta")` → `meta.seo`.
func (c *Group) StatePath(path string) *Group { return c.setStatePath(path) }

// Relationship nests the children under a singular relationship of the record.
func (c *Group) Relationship(name string) *Group { return c.setRelationship(name) }

// ToSchema is the group in the schema contract.
func (c *Group) ToSchema(ctx *SchemaContext) Map {
	return c.render(layoutSpec{kind: "Group", kebab: "group", defaultColumns: Columns{"default": 1}}, c.keyFor("group", ctx), ctx, nil)
}

// Fieldset is a labelled border around components. PHP: Schemas\Components\Fieldset.
type Fieldset struct {
	layoutBase[*Fieldset]
	notContained bool
}

// NewFieldset returns a fieldset with a label and its components.
func NewFieldset(label string, components ...Component) *Fieldset {
	c := &Fieldset{}
	c.layoutBase = newLayoutBase(c)
	c.label, c.columns, c.columnSpan, c.components = &label, Columns{"default": 1, "lg": 2}, "full", components
	return c
}

// ComponentType is "Fieldset".
func (c *Fieldset) ComponentType() string { return "Fieldset" }

// Schema sets the components (as `->schema([...])`).
func (c *Fieldset) Schema(components ...Component) *Fieldset { c.components = components; return c }

// Contained(false) draws no border.
func (c *Fieldset) Contained(contained bool) *Fieldset { c.notContained = !contained; return c }

// StatePath nests the children's state under a path.
func (c *Fieldset) StatePath(path string) *Fieldset { return c.setStatePath(path) }

// Relationship nests the children under a singular relationship of the record.
func (c *Fieldset) Relationship(name string) *Fieldset { return c.setRelationship(name) }

// ToSchema is the fieldset in the schema contract.
func (c *Fieldset) ToSchema(ctx *SchemaContext) Map {
	var contained any
	if c.notContained {
		contained = false
	}
	return c.render(layoutSpec{kind: "Fieldset", kebab: "fieldset", defaultColumns: Columns{"default": 1}}, c.keyFor("fieldset", ctx), ctx, Map{"contained": contained})
}

// FusedGroup draws fields as one control (a country code and a number). PHP:
// Schemas\Components\FusedGroup.
type FusedGroup struct {
	layoutBase[*FusedGroup]
}

// NewFusedGroup returns a fused group of fields.
func NewFusedGroup(components ...Component) *FusedGroup {
	c := &FusedGroup{}
	c.layoutBase = newLayoutBase(c)
	c.components = components
	return c
}

// ComponentType is "FusedGroup".
func (c *FusedGroup) ComponentType() string { return "FusedGroup" }

// Schema sets the components (as `->schema([...])`).
func (c *FusedGroup) Schema(components ...Component) *FusedGroup {
	c.components = components
	return c
}

// ToSchema is the fused group in the schema contract.
func (c *FusedGroup) ToSchema(ctx *SchemaContext) Map {
	return c.render(layoutSpec{kind: "FusedGroup", kebab: "fused-group", defaultColumns: Columns{"default": 1}}, c.keyFor("fused-group", ctx), ctx, nil)
}

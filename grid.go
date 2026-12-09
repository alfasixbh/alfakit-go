package alfakit

// Grid arranges components in columns. PHP: Schemas\Components\Grid.
type Grid struct {
	layoutBase[*Grid]
}

// NewGrid returns a grid of columns (nil: 2 from `lg` up; 3: 3 from `lg` up; or a map per
// breakpoint) and its components.
func NewGrid(columns any, components ...Component) *Grid {
	c := &Grid{}
	c.layoutBase = newLayoutBase(c)
	c.columns, c.components, c.labelHidden = columns, components, true
	return c
}

// ComponentType is "Grid".
func (c *Grid) ComponentType() string { return "Grid" }

// Schema sets the components (as `->schema([...])`).
func (c *Grid) Schema(components ...Component) *Grid { c.components = components; return c }

// ToSchema is the grid in the schema contract.
func (c *Grid) ToSchema(ctx *SchemaContext) Map {
	return c.render(layoutSpec{kind: "Grid", kebab: "grid", defaultColumns: Columns{"default": 1, "lg": 2}}, c.keyFor("grid", ctx), ctx, nil)
}

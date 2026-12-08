package alfakit

// Grid arranges components in columns. PHP: Schemas\Components\Grid.
type Grid struct {
	columns    any
	columnSpan any
	dense      bool
	noGap      bool
	hidden     Condition
	components []Component
}

// NewGrid returns a grid of columns (nil: 2 from `lg` up; 3: 3 from `lg` up; or a map per
// breakpoint) and its components.
func NewGrid(columns any, components ...Component) *Grid {
	return &Grid{columns: columns, components: components}
}

// ComponentType is "Grid".
func (c *Grid) ComponentType() string { return "Grid" }

// Schema sets the components (as `->schema([...])`).
func (c *Grid) Schema(components ...Component) *Grid { c.components = components; return c }

// ColumnSpan is how many columns of its parent the grid takes.
func (c *Grid) ColumnSpan(span any) *Grid { c.columnSpan = span; return c }

// Dense fills gaps left by wide components.
func (c *Grid) Dense() *Grid { c.dense = true; return c }

// Gap(false) removes the space between components.
func (c *Grid) Gap(gap bool) *Grid { c.noGap = !gap; return c }

// HiddenWhen hides the grid when the condition holds.
func (c *Grid) HiddenWhen(condition Condition) *Grid { c.hidden = condition; return c }

// Children are the grid's components.
func (c *Grid) Children() []Component { return c.components }

// Visible reports whether the grid is shown for the scope.
func (c *Grid) Visible(s *Scope) bool { return !c.hidden.eval(s) }

// ToSchema is the grid in the schema contract.
func (c *Grid) ToSchema(ctx *SchemaContext) Map {
	m := Map{
		"type":    "Grid",
		"key":     ctx.Key,
		"columns": columnsOf(c.columns, Columns{"default": 1, "lg": 2}),
		"schema":  Schemas(c.components, ctx.Scope, ctx.Key),
	}
	putValue(m, "columnSpan", spanOf(c.columnSpan))
	putBool(m, "dense", c.dense)
	if c.noGap {
		m["gap"] = false
	}
	return m
}

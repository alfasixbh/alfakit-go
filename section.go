package alfakit

// Section is a titled group of components. PHP: Schemas\Components\Section.
type Section struct {
	heading          string
	headingUsing     func(s *Scope) string
	description      string
	descriptionUsing func(s *Scope) string
	icon             string
	headingLevel     int
	columns          any
	columnSpan       any
	collapsible      bool
	collapsed        Condition
	persistCollapsed bool
	compact          bool
	aside            bool
	secondary        bool
	hidden           Condition
	components       []Component
}

// NewSection returns a section with a heading ("" for none) and its components.
func NewSection(heading string, components ...Component) *Section {
	return &Section{heading: heading, columns: Columns{"default": 1, "lg": 2}, columnSpan: "full", components: components}
}

// ComponentType is "Section".
func (c *Section) ComponentType() string { return "Section" }

// Schema sets the components (as `->schema([...])`).
func (c *Section) Schema(components ...Component) *Section { c.components = components; return c }

// HeadingUsing computes the heading per scope.
func (c *Section) HeadingUsing(heading func(s *Scope) string) *Section {
	c.headingUsing = heading
	return c
}

// Description is shown under the heading.
func (c *Section) Description(text string) *Section { c.description = text; return c }

// DescriptionUsing computes the description per scope.
func (c *Section) DescriptionUsing(text func(s *Scope) string) *Section {
	c.descriptionUsing = text
	return c
}

// Icon is shown beside the heading (a Lucide icon name).
func (c *Section) Icon(icon string) *Section { c.icon = icon; return c }

// HeadingLevel is the heading's level (default 2).
func (c *Section) HeadingLevel(level int) *Section { c.headingLevel = level; return c }

// Columns is how many grid columns the components share (default 2 from `lg` up).
func (c *Section) Columns(columns any) *Section { c.columns = columns; return c }

// ColumnSpan is how many columns of its parent the section takes (default: all).
func (c *Section) ColumnSpan(span any) *Section { c.columnSpan = span; return c }

// Collapsible lets the user collapse the section.
func (c *Section) Collapsible() *Section { c.collapsible = true; return c }

// Collapsed starts the section collapsed (and makes it collapsible).
func (c *Section) Collapsed() *Section { return c.CollapsedWhen(fixed(true)) }

// CollapsedWhen starts the section collapsed when the condition holds.
func (c *Section) CollapsedWhen(condition Condition) *Section {
	c.collapsed, c.collapsible = condition, true
	return c
}

// PersistCollapsed remembers in the browser whether the section is collapsed.
func (c *Section) PersistCollapsed() *Section {
	c.persistCollapsed, c.collapsible = true, true
	return c
}

// Compact uses less padding.
func (c *Section) Compact() *Section { c.compact = true; return c }

// Aside puts the heading beside the content.
func (c *Section) Aside() *Section { c.aside = true; return c }

// Secondary is a less prominent section.
func (c *Section) Secondary() *Section { c.secondary = true; return c }

// Hidden hides the section and its fields.
func (c *Section) Hidden() *Section { c.hidden = fixed(true); return c }

// HiddenWhen hides the section when the condition holds.
func (c *Section) HiddenWhen(condition Condition) *Section { c.hidden = condition; return c }

// VisibleWhen shows the section only when the condition holds.
func (c *Section) VisibleWhen(condition Condition) *Section {
	c.hidden = func(s *Scope) bool { return !condition(s) }
	return c
}

// Children are the section's components.
func (c *Section) Children() []Component { return c.components }

// Visible reports whether the section is shown for the scope.
func (c *Section) Visible(s *Scope) bool { return !c.hidden.eval(s) }

// headingFor is the heading for the scope.
func (c *Section) headingFor(s *Scope) string {
	if c.headingUsing != nil {
		return c.headingUsing(s)
	}
	return c.heading
}

// ToSchema is the section in the schema contract.
func (c *Section) ToSchema(ctx *SchemaContext) Map {
	heading := c.headingFor(ctx.Scope)
	description := c.description
	if c.descriptionUsing != nil {
		description = c.descriptionUsing(ctx.Scope)
	}
	m := Map{
		"type":       "Section",
		"key":        ctx.Key,
		"columns":    columnsOf(c.columns, Columns{"default": 1}),
		"columnSpan": spanOf(c.columnSpan),
		"schema":     Schemas(c.components, ctx.Scope, ctx.Key),
	}
	if heading != "" {
		level := c.headingLevel
		if level == 0 {
			level = 2
		}
		m["label"], m["heading"], m["headingLevel"] = heading, heading, level
	}
	putString(m, "description", description)
	putString(m, "icon", c.icon)
	putBool(m, "collapsible", c.collapsible)
	putBool(m, "collapsed", c.collapsed.eval(ctx.Scope))
	if c.collapsible && c.persistCollapsed {
		m["persistCollapsed"] = "alfakit.section." + slug(heading)
	}
	putBool(m, "compact", c.compact)
	putBool(m, "aside", c.aside)
	putBool(m, "secondary", c.secondary)
	return m
}

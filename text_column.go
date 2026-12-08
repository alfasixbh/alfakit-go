package alfakit

// Column is a table column: its schema and how it renders a record's cell.
type Column interface {
	// Name is the attribute the column shows: `title`, or `author.name` through a
	// belongs-to relationship.
	Name() string
	// ToSchema is the column in the schema contract.
	ToSchema(s *Scope) Map
	// Cell is a record's cell (`{"state": …}`).
	Cell(r *Record, s *Scope) any
	// IsSortable reports whether the list may be sorted by the column.
	IsSortable() bool
	// IsSearchable reports whether the search box searches the column.
	IsSearchable() bool
	// Visible reports whether the column is shown for the scope.
	Visible(s *Scope) bool
}

// TextColumn shows a record's attribute as text. PHP: Tables\Columns\TextColumn.
type TextColumn struct {
	name        string
	label       *string
	sortable    bool
	searchable  bool
	badge       bool
	placeholder string
	hidden      Condition
	format      func(state any, r *Record) any
}

// NewTextColumn returns a column for an attribute (`author.name` for a relationship).
func NewTextColumn(name string) *TextColumn {
	return &TextColumn{name: name}
}

// Label sets the heading (default: made from the name, `author.name` → "Author").
func (c *TextColumn) Label(label string) *TextColumn { c.label = &label; return c }

// Sortable lets the list be sorted by the column.
func (c *TextColumn) Sortable() *TextColumn { c.sortable = true; return c }

// Searchable makes the search box search the column.
func (c *TextColumn) Searchable() *TextColumn { c.searchable = true; return c }

// Badge shows the text in a badge.
func (c *TextColumn) Badge() *TextColumn { c.badge = true; return c }

// Placeholder is shown in empty cells.
func (c *TextColumn) Placeholder(text string) *TextColumn { c.placeholder = text; return c }

// Hidden hides the column (and leaves it out of the search).
func (c *TextColumn) Hidden() *TextColumn { c.hidden = fixed(true); return c }

// HiddenWhen hides the column when the condition holds.
func (c *TextColumn) HiddenWhen(condition Condition) *TextColumn { c.hidden = condition; return c }

// FormatStateUsing changes what a cell shows.
func (c *TextColumn) FormatStateUsing(format func(state any, r *Record) any) *TextColumn {
	c.format = format
	return c
}

// Name is the column's attribute.
func (c *TextColumn) Name() string { return c.name }

// IsSortable reports whether the column is sortable.
func (c *TextColumn) IsSortable() bool { return c.sortable }

// IsSearchable reports whether the column is searched.
func (c *TextColumn) IsSearchable() bool { return c.searchable }

// LabelText is the heading.
func (c *TextColumn) LabelText() string {
	if c.label != nil {
		return *c.label
	}
	return LabelFromName(c.name, true)
}

// ToSchema is the column in the schema contract.
func (c *TextColumn) ToSchema(*Scope) Map {
	m := Map{"type": "TextColumn", "name": c.name, "label": c.LabelText()}
	putBool(m, "sortable", c.sortable)
	putBool(m, "badge", c.badge)
	putString(m, "placeholder", c.placeholder)
	return m
}

// Cell is `{"state": "text"}`, or [] for an empty value, as the PHP package sends it.
func (c *TextColumn) Cell(r *Record, _ *Scope) any {
	state := r.Get(c.name)
	if c.format != nil {
		state = c.format(state, r)
	}
	if state == nil {
		return []any{}
	}
	if text, ok := textOf(state); ok {
		return Map{"state": text}
	}
	return Map{"state": state}
}

// Visible reports whether the column is shown.
func (c *TextColumn) Visible(s *Scope) bool { return !c.hidden.eval(s) }

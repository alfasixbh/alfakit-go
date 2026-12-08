package alfakit

import "strings"

// Infolist is a record's values shown read-only: entries (and layout components) in a grid,
// on the resource's view page. PHP: an infolist Schema.
type Infolist struct {
	Components []Component
	columns    any
}

// NewInfolist returns an infolist of components.
func NewInfolist(components ...Component) *Infolist {
	return &Infolist{Components: components}
}

// Columns is how many grid columns the components share (default 2 from `lg` up).
func (i *Infolist) Columns(columns any) *Infolist { i.columns = columns; return i }

// Block is the infolist block of a page (`InfolistBlock` in the schema contract).
func (i *Infolist) Block(s *Scope) Map {
	return Map{
		"type":       "Infolist",
		"key":        "infolist",
		"components": Schemas(i.Components, s, ""),
		"columns":    columnsOf(i.columns, Columns{"default": 1, "lg": 2}),
	}
}

// Relations are the relationships the entries read (`category` for `category.name`, and
// repeatable entries' names), for the data source to load with the record.
func (i *Infolist) Relations(s *Scope) []string {
	bare := s.WithRecord(nil)
	found := []string{}
	var collect func(node Map)
	collect = func(node Map) {
		if name, ok := node["name"].(string); ok {
			relation := ""
			if before, _, dotted := strings.Cut(name, "."); dotted {
				relation = before
			} else if node["type"] == "RepeatableEntry" {
				relation = name
			}
			if relation != "" && !containsString(found, relation) {
				found = append(found, relation)
			}
		}
		if children, ok := node["schema"].([]Map); ok {
			for _, c := range children {
				collect(c)
			}
		}
	}
	for _, node := range Schemas(i.Components, bare, "") {
		collect(node)
	}
	return found
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// Infolisted is a resource with a view page (`/{panel}/{slug}/{record}`): its infolist for
// the scope (operation view, the record).
type Infolisted interface {
	Infolist(s *Scope) *Infolist
}

// ---------------------------------------------------------------- RepeatableEntry

// TableColumn is a column heading of a RepeatableEntry shown as a table.
type TableColumn struct {
	Label     string
	Width     string
	Alignment string
}

// RepeatableEntry shows the same entries for each item of a list (related records, a JSON
// array), as cards, a grid or a table. Each item's entries read the item as their record
// (a scalar item as the state `value`). PHP: Infolists\Components\RepeatableEntry.
type RepeatableEntry struct {
	entryBase[*RepeatableEntry]

	components []Component
	columns    any
	contained  bool
	grid       any
	table      []TableColumn
}

// NewRepeatableEntry returns a repeatable entry for a relationship or list attribute.
func NewRepeatableEntry(name string, components ...Component) *RepeatableEntry {
	e := &RepeatableEntry{contained: true, components: components}
	e.entryBase = newEntryBase(e, name)
	return e
}

// ComponentType is "RepeatableEntry".
func (e *RepeatableEntry) ComponentType() string { return "RepeatableEntry" }

// Schema sets the entries shown for each item.
func (e *RepeatableEntry) Schema(components ...Component) *RepeatableEntry {
	e.components = components
	return e
}

// Columns is how many grid columns an item's entries share (default 2 from `lg` up).
func (e *RepeatableEntry) Columns(columns any) *RepeatableEntry { e.columns = columns; return e }

// Contained(false) shows items without a card around each.
func (e *RepeatableEntry) Contained(contained bool) *RepeatableEntry {
	e.contained = contained
	return e
}

// Grid lays the items out in columns (a number from `lg` up, or a map per breakpoint).
func (e *RepeatableEntry) Grid(columns any) *RepeatableEntry {
	if n, ok := columns.(int); ok {
		columns = Columns{"default": 1, "lg": n}
	}
	e.grid = columns
	return e
}

// Table shows the items as table rows, with these column headings (one per entry).
func (e *RepeatableEntry) Table(columns ...TableColumn) *RepeatableEntry {
	e.table = columns
	return e
}

// itemScope is the scope an item's entries are rendered for: the item as the record, or a
// scalar as the state `value`.
func itemScope(s *Scope, item any) *Scope {
	item = plain(item)
	if object := asObject(item); object != nil {
		return s.WithRecord(NewRecord(object["id"], object))
	}
	return s.WithRecord(nil).WithState(map[string]any{"value": item})
}

// ToSchema is the entry in the schema contract.
func (e *RepeatableEntry) ToSchema(ctx *SchemaContext) Map {
	s := ctx.Scope
	state := e.rawState(ctx)
	list, ok := state.([]any)
	if !ok {
		_, list, _ = objectEntries(state)
	}
	items := []any{}
	for _, item := range list {
		items = append(items, Schemas(e.components, itemScope(s, item), ""))
	}
	props := Map{"items": items, "contained": e.contained}
	if len(e.components) > 0 {
		props["columns"] = columnsOf(e.columns, Columns{"default": 1, "lg": 2})
	}
	putValue(props, "grid", e.grid)
	if len(e.table) > 0 {
		table := make([]Map, len(e.table))
		for i, column := range e.table {
			m := Map{"label": column.Label}
			if i < len(e.components) {
				schema := e.components[i].ToSchema(&SchemaContext{Scope: s})
				putValue(m, "name", schema["name"])
			}
			putString(m, "width", column.Width)
			putString(m, "alignment", column.Alignment)
			table[i] = m
		}
		props["table"] = table
	}
	return e.render("RepeatableEntry", ctx, props, nil, nil)
}

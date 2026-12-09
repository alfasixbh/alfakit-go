package alfakit

import (
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/web"
)

// TableWidget is a table of records in a widget (`TableWidget`). Its query-string keys are
// prefixed with the widget id (`latest-posts_page=2`), so it pages and searches apart from
// the page's own table:
//
//	alfakit.NewTableWidget("latest-posts").Heading("Latest posts").ModelLabels("post", "posts").
//		Source(alfakit.NewTableSource("posts")).
//		Table(func(s *alfakit.Scope) *alfakit.Table {
//			return alfakit.NewTable(alfakit.NewTextColumn("title")).Paginated(5)
//		})
type TableWidget struct {
	widgetBase[*TableWidget]
	heading          string
	modelLabel       string
	pluralModelLabel string
	source           DataSource
	table            func(s *Scope) *Table
}

// NewTableWidget is a table widget with an id (also its query-string prefix); it spans the
// full width.
func NewTableWidget(id string) *TableWidget {
	w := &TableWidget{modelLabel: "record", pluralModelLabel: "records"}
	w.widgetBase = newWidgetBase(w, id, "full")
	return w
}

// Heading is the table's heading.
func (w *TableWidget) Heading(heading string) *TableWidget { w.heading = heading; return w }

// ModelLabels name one record and several ("post", "posts").
func (w *TableWidget) ModelLabels(singular, plural string) *TableWidget {
	w.modelLabel, w.pluralModelLabel = singular, plural
	return w
}

// Source is where the rows come from.
func (w *TableWidget) Source(source DataSource) *TableWidget { w.source = source; return w }

// Table builds the table per request.
func (w *TableWidget) Table(table func(s *Scope) *Table) *TableWidget { w.table = table; return w }

// WidgetType is "TableWidget".
func (w *TableWidget) WidgetType() string { return "TableWidget" }

// Props are the widget's component (`widget:<id>`) and table.
func (w *TableWidget) Props(ctx *WidgetContext) (Map, error) {
	if w.source == nil {
		return nil, &web.Error{Status: http.StatusInternalServerError}
	}
	table := NewTable()
	if w.table != nil {
		table = w.table(ctx.Scope)
	}
	if table.modelLabel == "" {
		table.ModelLabel(w.modelLabel)
	}
	if table.pluralModelLabel == "" {
		table.PluralModelLabel(w.pluralModelLabel)
	}
	block, err := table.Load(ctx.Context(), w.source, TableStateFrom(prefixedQuery(ctx.Query, w.id)), ctx.Scope)
	if err != nil {
		return nil, err
	}
	return Map{"component": "widget:" + w.id, "table": embeddedTable(block, w.id, w.heading, nil)}, nil
}

// prefixedQuery are the keys of a query string that start with `{prefix}_`, without the
// prefix.
func prefixedQuery(query url.Values, prefix string) url.Values {
	found := url.Values{}
	for key, values := range query {
		if name, ok := strings.CutPrefix(key, prefix+"_"); ok {
			found[name] = values
		}
	}
	return found
}

// embeddedTable is a table block as a component's table (a widget's, a relation manager's):
// no page `key`, an `identifier` that prefixes its query-string keys, an optional heading
// and header actions.
func embeddedTable(block Map, identifier, heading string, headerActions []Map) Map {
	delete(block, "key")
	delete(block, "component")
	block["identifier"] = identifier
	putString(block, "heading", heading)
	if len(headerActions) > 0 {
		block["headerActions"] = headerActions
	}
	return block
}

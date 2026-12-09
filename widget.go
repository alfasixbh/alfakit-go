package alfakit

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/web"
)

// Widgets: stats, charts, tables and custom components shown in a grid on a dashboard (or
// above and below a resource's list). Each widget describes itself in the schema contract
// (`WidgetSchema`); a page lays them out in a `Widgets` block.
//
// Widgets are shared definitions (a panel or resource holds them). What they show is computed
// per request by their loader callbacks from a [WidgetContext]: the scope (user, record), the
// page's query string and the dashboard's filters.
//
// Lazy widgets (the default) are sent as placeholders on a page's first visit; the renderer
// loads them right after with the `alfakitLazy` deferred prop. Partial reloads of the page (a
// chart filter, a table widget's paging) render them in place, and a poll (`alfakitPoll`
// with the `X-Alfakit-Poll` header) re-renders only the widgets it names.

// The props and header of lazy loads and polls.
const (
	// LazyProp is the deferred prop that carries lazy widgets and relation managers.
	LazyProp = "alfakitLazy"
	// PollProp is the prop a poll asks for.
	PollProp = "alfakitPoll"
	// PollHeader names a poll's targets (`widget:<id>`, comma-separated).
	PollHeader = "X-Alfakit-Poll"
	// maxPollTargets is the most targets a poll may name (PHP's limit).
	maxPollTargets = 50
)

// WidgetContext is what a widget is rendered for: the request's scope, the page's query
// string and the page's filters. Chart widgets add their own filter values before calling
// their loader.
type WidgetContext struct {
	// Scope is the request's panel, user and record.
	Scope *Scope
	// Query is the page's query string, keys as sent (`widgetFilters[sales]`, `latest_page`).
	Query url.Values
	// PageFilters are the dashboard's filters, by field.
	PageFilters map[string]any
	// Filter is a chart's active select filter (`Filters(...)`), or "".
	Filter string
	// Filters are a chart's filters form values (`FiltersForm(...)`).
	Filters map[string]any
}

// NewWidgetContext is a context for a scope, without query or filters.
func NewWidgetContext(s *Scope) *WidgetContext {
	return &WidgetContext{Scope: s, Query: url.Values{}, PageFilters: map[string]any{}, Filters: map[string]any{}}
}

// Context is the request's context (for queries).
func (c *WidgetContext) Context() context.Context { return c.Scope.Context() }

// PageFilter is a dashboard filter as text ("" when empty).
func (c *WidgetContext) PageFilter(name string) string {
	text, _ := textOf(c.PageFilters[name])
	return text
}

// copy is a context a widget may change (a chart's filters) without the next one seeing it.
func (c *WidgetContext) copy() *WidgetContext {
	d := *c
	d.Filters = map[string]any{}
	d.Filter = ""
	return &d
}

// Widget is a widget. Build one with [NewStatsOverviewWidget], [NewChartWidget],
// [NewTableWidget] or [NewCustomWidget].
type Widget interface {
	// ID is the widget's key, its lazy and poll target (`widget:<id>`) and query prefix.
	ID() string
	// WidgetType is the contract's `type` (`StatsOverviewWidget`, `Chart`, `TableWidget`, `View`).
	WidgetType() string
	// SortOrder orders widgets on a page, lower first (-1 without one).
	SortOrder() int
	// IsLazy reports whether the widget loads right after the page.
	IsLazy() bool
	// IsVisible reports whether the user (and record) may see the widget.
	IsVisible(s *Scope) bool
	// ColumnSpanSchema is the grid columns the widget spans (`{"default": "full"}`).
	ColumnSpanSchema() Map
	// Props are the widget's own keys of its schema, after the envelope; nil values are
	// left out.
	Props(ctx *WidgetContext) (Map, error)
}

// viewComponent is a widget rendered by a registered frontend component (`component`).
type viewComponent interface {
	ViewComponent() string
}

// widgetBase is what every widget shares: its id, place and visibility. Widget types embed
// widgetBase[*TheirType]; its builder methods return the widget type itself.
type widgetBase[T any] struct {
	self       T
	id         string
	sort       *int
	eager      bool
	columnSpan any
	visible    Condition
}

func newWidgetBase[T any](self T, id string, span any) widgetBase[T] {
	return widgetBase[T]{self: self, id: id, columnSpan: span}
}

// Sort orders the widget on the page: lower first; widgets without one come first, in the
// order given.
func (w *widgetBase[T]) Sort(sort int) T { w.sort = &sort; return w.self }

// Lazy widgets (the default) load right after the page; `Lazy(false)` renders the widget
// with the page.
func (w *widgetBase[T]) Lazy(lazy bool) T { w.eager = !lazy; return w.self }

// ColumnSpan is how many grid columns the widget spans: `2`, "full", or per breakpoint
// (`alfakit.Columns{"default": "full", "lg": 1}`).
func (w *widgetBase[T]) ColumnSpan(span any) T { w.columnSpan = span; return w.self }

// VisibleWhen shows the widget only to users (and records) the condition accepts
// (`canView()`).
func (w *widgetBase[T]) VisibleWhen(condition Condition) T { w.visible = condition; return w.self }

// ID is the widget's id.
func (w *widgetBase[T]) ID() string { return w.id }

// SortOrder is the widget's place (-1 without one).
func (w *widgetBase[T]) SortOrder() int {
	if w.sort == nil {
		return -1
	}
	return *w.sort
}

// IsLazy reports whether the widget loads right after the page.
func (w *widgetBase[T]) IsLazy() bool { return !w.eager }

// IsVisible reports whether the scope's user may see the widget.
func (w *widgetBase[T]) IsVisible(s *Scope) bool { return w.visible == nil || w.visible(s) }

// ColumnSpanSchema is `{"default": span}`, or the breakpoints as given.
func (w *widgetBase[T]) ColumnSpanSchema() Map {
	if m, ok := w.columnSpan.(Map); ok {
		return m
	}
	return Map{"default": w.columnSpan}
}

// envelope is what every widget schema starts with.
func envelope(w Widget) Map {
	m := Map{"type": w.WidgetType(), "key": w.ID(), "id": w.ID(), "columnSpan": w.ColumnSpanSchema()}
	if view, ok := w.(viewComponent); ok {
		m["component"] = view.ViewComponent()
	}
	return m
}

// WidgetSchema is a widget's full schema for a context.
func WidgetSchema(w Widget, ctx *WidgetContext) (Map, error) {
	props, err := w.Props(ctx.copy())
	if err != nil {
		return nil, err
	}
	m := envelope(w)
	for key, value := range props {
		if value != nil {
			m[key] = value
		}
	}
	return m, nil
}

// LazyWidgetSchema is the stand-in of a lazy widget until its schema arrives.
func LazyWidgetSchema(w Widget) Map {
	m := envelope(w)
	m["lazy"] = true
	return m
}

// VisibleWidgets are the widgets the scope's user may see, in page order.
func VisibleWidgets(widgets []Widget, s *Scope) []Widget {
	var visible []Widget
	for _, w := range widgets {
		if w != nil && w.IsVisible(s) {
			visible = append(visible, w)
		}
	}
	slices.SortStableFunc(visible, func(a, b Widget) int { return a.SortOrder() - b.SortOrder() })
	return visible
}

// WidgetGrid is a grid of widgets (`WidgetsBlock`), or nil when none is visible. With
// placeholders (a first visit), lazy widgets are sent as stand-ins.
func WidgetGrid(key string, columns any, widgets []Widget, ctx *WidgetContext, placeholders bool) (Map, error) {
	shown := VisibleWidgets(widgets, ctx.Scope)
	if len(shown) == 0 {
		return nil, nil
	}
	schemas := make([]Map, 0, len(shown))
	for _, w := range shown {
		if placeholders && w.IsLazy() {
			schemas = append(schemas, LazyWidgetSchema(w))
			continue
		}
		schema, err := WidgetSchema(w, ctx)
		if err != nil {
			return nil, err
		}
		schemas = append(schemas, schema)
	}
	return Map{"type": "Widgets", "key": key, "columns": columnsOf(columns, Columns{"default": 1, "lg": 2}), "widgets": schemas}, nil
}

// hasLazyWidget reports whether any visible widget of the lists is lazy (the page then
// announces `alfakitLazy`).
func hasLazyWidget(lists [][]Widget, s *Scope) bool {
	for _, widgets := range lists {
		for _, w := range VisibleWidgets(widgets, s) {
			if w.IsLazy() {
				return true
			}
		}
	}
	return false
}

// LazyWidgets are the schemas of the lazy widgets, keyed `widget:<id>` (the `alfakitLazy`
// prop).
func LazyWidgets(lists [][]Widget, ctx *WidgetContext) (Map, error) {
	components := Map{}
	for _, widgets := range lists {
		for _, w := range VisibleWidgets(widgets, ctx.Scope) {
			if !w.IsLazy() {
				continue
			}
			schema, err := WidgetSchema(w, ctx)
			if err != nil {
				return nil, err
			}
			components["widget:"+w.ID()] = schema
		}
	}
	return components, nil
}

// PolledWidgets are the fresh schemas of the widgets a poll names (`alfakitPoll`); unknown
// targets are ignored.
func PolledWidgets(lists [][]Widget, targets []string, ctx *WidgetContext) (Map, error) {
	components := Map{}
	for _, widgets := range lists {
		for _, w := range VisibleWidgets(widgets, ctx.Scope) {
			target := "widget:" + w.ID()
			if !slices.Contains(targets, target) {
				continue
			}
			schema, err := WidgetSchema(w, ctx)
			if err != nil {
				return nil, err
			}
			components[target] = schema
		}
	}
	return components, nil
}

// pollTargets are the targets of a request's `X-Alfakit-Poll` header (at most 50).
func pollTargets(r *web.Request) []string {
	var targets []string
	for target := range strings.SplitSeq(r.Header.Get(PollHeader), ",") {
		if target = strings.TrimSpace(target); target != "" && len(targets) < maxPollTargets {
			targets = append(targets, target)
		}
	}
	return targets
}

// isPartialReload reports whether the request is an Inertia partial reload of the panel's
// page (Laravel Go's own test: the partial component is the page's).
func isPartialReload(r *web.Request) bool {
	return r.Header.Get("X-Inertia-Partial-Component") == pageComponent
}

// wantsProp reports whether the request needs a prop: a full visit needs every prop, a
// partial reload only those it names (and not those it excepts).
func wantsProp(r *web.Request, prop string) bool {
	if !isPartialReload(r) {
		return true
	}
	if only := r.Header.Get("X-Inertia-Partial-Data"); only != "" {
		return slices.Contains(splitList(only), prop)
	}
	return !slices.Contains(splitList(r.Header.Get("X-Inertia-Partial-Except")), prop)
}

func splitList(header string) []string {
	var items []string
	for item := range strings.SplitSeq(header, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

// escapeHTML is text as HTML: `&`, `<`, `>`, `"` and `'` escaped (PHP's `e()`).
func escapeHTML(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#039;").Replace(text)
}

// safeURL is a URL the browser may follow (relative, http, https, mailto or tel), or "".
// Anything else (`javascript:`, `data:`) is dropped.
func safeURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	// Browsers ignore whitespace and control characters inside a scheme (`java\tscript:`),
	// and decode entities first (`javascript&colon;`).
	probe := strings.NewReplacer("&colon;", ":", "&#58;", ":", "&#x3a;", ":", "&#x3A;", ":").Replace(trimmed)
	probe = strings.Map(func(r rune) rune {
		if r <= ' ' || r == 0x7f || r == '\u200b' || r == '\ufeff' {
			return -1
		}
		return r
	}, probe)
	beforePath := probe
	if i := strings.IndexAny(probe, "/?#"); i >= 0 {
		beforePath = probe[:i]
	}
	scheme, _, found := strings.Cut(beforePath, ":")
	if !found {
		return trimmed
	}
	switch strings.ToLower(scheme) {
	case "http", "https", "mailto", "tel":
		return trimmed
	}
	return ""
}

// columnsAt normalises a grid's columns: a number applies from a breakpoint up.
func columnsAt(value any, breakpoint string) any {
	switch v := value.(type) {
	case nil:
		return nil
	case int:
		return Columns{"default": 1, breakpoint: v}
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			return Columns{"default": 1, breakpoint: n}
		}
	}
	return value
}

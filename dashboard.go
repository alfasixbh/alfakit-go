package alfakit

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// English UI strings of the dashboard (translatable later).
const (
	dashboardTitle  = "Dashboard"
	dashboardApply  = "Apply filters"
	dashboardReset  = "Reset"
	dashboardFilter = "Filter"
	dashboardCancel = "Cancel"
)

// dashboardPage is the page name in the dashboard's context token.
const dashboardPage = "dashboard"

// FiltersLayout is where a dashboard's filters are edited.
type FiltersLayout int

const (
	// FiltersAsForm is a form above the widgets, with "Apply filters" (`HasFiltersForm`).
	FiltersAsForm FiltersLayout = iota
	// FiltersAsAction is a "Filter" header button opening a slide-over (`HasFiltersAction`).
	FiltersAsAction
)

// Dashboard is the page of widgets at a panel's root, with optional filters the widgets read
// (`ctx.PageFilters`):
//
//	alfakit.NewPanel[models.User]("admin").Dashboard(alfakit.NewDashboard().Columns(2).
//		Widgets(stats, chart).
//		FiltersForm(func(s *alfakit.Scope) *alfakit.Form { return alfakit.NewForm(alfakit.NewSelect("status")…) }))
type Dashboard struct {
	title            string
	navigationIcon   string
	columns          any
	widgets          []Widget
	headerWidgets    []Widget
	footerWidgets    []Widget
	headerColumns    any
	footerColumns    any
	filtersLayout    FiltersLayout
	filtersForm      func(s *Scope) *Form
	filtersInSession bool
}

// NewDashboard is a dashboard titled "Dashboard", two columns, no widgets.
func NewDashboard() *Dashboard {
	return &Dashboard{title: dashboardTitle, navigationIcon: "layout-dashboard", columns: 2, headerColumns: 2, footerColumns: 2, filtersInSession: true}
}

// Title is the page title and navigation label.
func (d *Dashboard) Title(title string) *Dashboard { d.title = title; return d }

// NavigationIcon is the navigation item's Lucide icon.
func (d *Dashboard) NavigationIcon(icon string) *Dashboard { d.navigationIcon = icon; return d }

// Columns is how many grid columns the widgets share: a number (from `lg` up), or per
// breakpoint.
func (d *Dashboard) Columns(columns any) *Dashboard { d.columns = columns; return d }

// Widgets are the widgets of the main grid.
func (d *Dashboard) Widgets(widgets ...Widget) *Dashboard { d.widgets = widgets; return d }

// HeaderWidgets are widgets above the main grid, in a grid of their own.
func (d *Dashboard) HeaderWidgets(widgets ...Widget) *Dashboard { d.headerWidgets = widgets; return d }

// FooterWidgets are widgets below the main grid.
func (d *Dashboard) FooterWidgets(widgets ...Widget) *Dashboard { d.footerWidgets = widgets; return d }

// HeaderWidgetsColumns is the header grid's columns.
func (d *Dashboard) HeaderWidgetsColumns(columns any) *Dashboard { d.headerColumns = columns; return d }

// FooterWidgetsColumns is the footer grid's columns.
func (d *Dashboard) FooterWidgetsColumns(columns any) *Dashboard { d.footerColumns = columns; return d }

// FiltersForm puts a filters form above the widgets (`HasFiltersForm`), built per request.
func (d *Dashboard) FiltersForm(form func(s *Scope) *Form) *Dashboard {
	d.filtersLayout, d.filtersForm = FiltersAsForm, form
	return d
}

// FiltersAction puts the filters in a slide-over behind a "Filter" header button
// (`HasFiltersAction`).
func (d *Dashboard) FiltersAction(form func(s *Scope) *Form) *Dashboard {
	d.filtersLayout, d.filtersForm = FiltersAsAction, form
	return d
}

// PersistsFiltersInSession keeps the filters in the session (the default) or, with false,
// in the URL (`?filters[status]=paid`).
func (d *Dashboard) PersistsFiltersInSession(persists bool) *Dashboard {
	d.filtersInSession = persists
	return d
}

func (d *Dashboard) lists() [][]Widget {
	return [][]Widget{d.headerWidgets, d.widgets, d.footerWidgets}
}

// sessionKey is where a panel's dashboard filters are kept.
func dashboardSessionKey(panel string) string {
	return "alfakit-dashboard-filters." + panel + ".dashboard"
}

// appliedFilters are the filter values that count as set (not nil, "" or empty).
func appliedFilters(filters map[string]any) map[string]any {
	applied := map[string]any{}
	for key, value := range filters {
		if !isEmptyData(value) && value != "" {
			applied[key] = value
		}
	}
	return applied
}

// currentFilters are the filters the widgets read: the session's, or the URL's for the
// form's own fields.
func (d *Dashboard) currentFilters(r *web.Request, panel string, defaults map[string]any, query url.Values) map[string]any {
	if d.filtersInSession {
		if !r.HasSession() {
			return map[string]any{}
		}
		stored, _ := r.Session().Value[map[string]any](dashboardSessionKey(panel))
		if stored == nil {
			stored = map[string]any{}
		}
		return stored
	}
	filters := map[string]any{}
	for field := range defaults {
		if values, ok := query["filters["+field+"]"]; ok && len(values) > 0 {
			filters[field] = values[0]
		}
	}
	return filters
}

// filledState is the form's default state with the stored filters of its own fields.
func filledState(defaults, stored map[string]any) map[string]any {
	state := map[string]any{}
	for key, value := range defaults {
		state[key] = value
		if stored, ok := stored[key]; ok {
			state[key] = stored
		}
	}
	return state
}

// showDashboard is `GET /admin` with a dashboard.
func (p *Panel) showDashboard(r *web.Request) *web.Response {
	user, ok := p.user(r)
	if !ok {
		return web.Abort(http.StatusUnauthorized)
	}
	board := p.board
	scope := NewScope(p.id, user)
	scope.Request = r
	formScope := scope.WithOperation(OperationCreate)

	var form *Form
	var defaults, stored map[string]any
	if board.filtersForm != nil {
		form = board.filtersForm(formScope)
		defaults = form.DefaultState(formScope)
		stored = board.currentFilters(r, p.id, defaults, r.URL.Query())
	}
	ctx := NewWidgetContext(scope)
	ctx.Query = r.URL.Query()
	if stored != nil {
		ctx.PageFilters = stored
	}

	page := Map{"class": dashboardPage, "layout": "app", "title": board.title, "heading": board.title}
	content := []Map{}
	if wantsProp(r, "page") {
		if form != nil {
			switch board.filtersLayout {
			case FiltersAsForm:
				actions := []Map{{"type": "Action", "name": "applyFilters", "label": dashboardApply, "icon": "filter", "iconPosition": "before", "color": "primary", "variant": "button", "hasModal": true, "hasAction": true}}
				if len(appliedFilters(stored)) > 0 {
					actions = append(actions, Map{"type": "Action", "name": "resetFilters", "label": dashboardReset, "color": "gray", "variant": "ghost", "hasAction": true})
				}
				content = append(content, form.Block(formScope, filledState(defaults, stored), actions))
			case FiltersAsAction:
				action := Map{"type": "Action", "name": "filter", "label": dashboardFilter, "icon": "filter", "iconPosition": "before", "color": "gray", "variant": "button", "hasModal": true, "hasAction": true}
				if count := len(appliedFilters(stored)); count > 0 {
					action["badge"] = count
				}
				page["headerActions"] = []Map{action}
			}
		}
		placeholders := !isPartialReload(r)
		grids := []struct {
			key     string
			widgets []Widget
			columns any
		}{
			{"headerWidgets", board.headerWidgets, board.headerColumns},
			{"widgets", board.widgets, board.columns},
			{"footerWidgets", board.footerWidgets, board.footerColumns},
		}
		for _, grid := range grids {
			block, err := WidgetGrid(grid.key, grid.columns, grid.widgets, ctx, placeholders)
			if err != nil {
				return web.Fail(err)
			}
			if block != nil {
				content = append(content, block)
			}
		}
	}
	page["content"] = content

	token, err := PageContext{Panel: p.id, Page: dashboardPage, User: user.KeyString()}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	page["token"] = token
	return p.renderWith(scope, page, widgetProps(r, board.lists(), ctx))
}

// widgetProps are the deferred `alfakitLazy` prop (when a widget is lazy) and the
// optional `alfakitPoll` prop of a page's widget lists.
func widgetProps(r *web.Request, lists [][]Widget, ctx *WidgetContext) inertia.Props {
	props := inertia.Props{}
	// Also on partial reloads: the one that loads the lazy widgets asks for this prop (a
	// deferred prop is only resolved when asked for).
	if hasLazyWidget(lists, ctx.Scope) {
		props[LazyProp] = inertia.Defer(func(context.Context) (Map, error) {
			return LazyWidgets(lists, ctx)
		}, LazyProp)
	}
	if targets := pollTargets(r); len(targets) > 0 {
		props[PollProp] = inertia.Optional(func(context.Context) (Map, error) {
			return PolledWidgets(lists, targets, ctx)
		})
	}
	return props
}

// listWidgets are a list page's content with its header and footer widgets around the
// table, and their props.
func listWidgets(r *web.Request, s *Scope, resource Resource, table Map) ([]Map, inertia.Props, error) {
	var header, footer []Widget
	if widgeted, ok := resource.(HeaderWidgeted); ok {
		header = widgeted.HeaderWidgets()
	}
	if widgeted, ok := resource.(FooterWidgeted); ok {
		footer = widgeted.FooterWidgets()
	}
	if len(header) == 0 && len(footer) == 0 {
		return []Map{table}, nil, nil
	}
	ctx := NewWidgetContext(s)
	ctx.Query = r.URL.Query()
	placeholders := !isPartialReload(r)
	content := []Map{}
	// The lazy load and polls do not ask for the page: its widgets are not rendered for them.
	rendered := wantsProp(r, "page")
	if rendered {
		block, err := WidgetGrid("headerWidgets", 2, header, ctx, placeholders)
		if err != nil {
			return nil, nil, err
		}
		if block != nil {
			content = append(content, block)
		}
	}
	content = append(content, table)
	if rendered {
		block, err := WidgetGrid("footerWidgets", 2, footer, ctx, placeholders)
		if err != nil {
			return nil, nil, err
		}
		if block != nil {
			content = append(content, block)
		}
	}
	return content, widgetProps(r, [][]Widget{header, footer}, ctx), nil
}

// dashboardAction is `POST _alfakit/actions` on the dashboard: apply or reset its filters.
func (p *Panel) dashboardAction(r *web.Request, user PanelUser, name string, data map[string]any) *web.Response {
	board := p.board
	if board == nil || board.filtersForm == nil {
		return web.Abort(http.StatusNotFound)
	}
	scope := NewScope(p.id, user).WithOperation(OperationCreate)
	scope.Request = r
	form := board.filtersForm(scope)

	var values map[string]any
	switch {
	case board.filtersLayout == FiltersAsForm && name == "applyFilters",
		board.filtersLayout == FiltersAsAction && name == "filter":
		if data == nil {
			data = map[string]any{}
		}
		saved, invalid, err := form.Validate(r, data, scope.WithState(data))
		if err != nil {
			return web.Fail(err)
		}
		if len(invalid) > 0 {
			return web.InvalidErrors(invalid)
		}
		values = saved
	case name == "resetFilters",
		board.filtersLayout == FiltersAsAction && name == "filter>resetFilters":
	default:
		return web.Abort(http.StatusNotFound)
	}

	notify(r, name, "")
	back := p.refererURL(r)
	if board.filtersInSession {
		if values != nil {
			r.Session().Put(dashboardSessionKey(p.id), values)
		} else {
			r.Session().Forget(dashboardSessionKey(p.id))
		}
		return web.Redirect(back)
	}
	// Filters kept in the URL: back to the dashboard with the new ones.
	return web.Redirect(urlWithFilters(back, appliedFilters(values)))
}

// refererURL is the page the request came from, as a path in this panel (the panel's
// root when there is none or it is elsewhere).
func (p *Panel) refererURL(r *web.Request) string {
	root := p.URL("")
	referer, err := url.Parse(r.Header.Get("Referer"))
	if err != nil || referer.Path == "" {
		return root
	}
	if referer.Path != root && !strings.HasPrefix(referer.Path, root+"/") {
		return root
	}
	if referer.RawQuery == "" {
		return referer.Path
	}
	return referer.Path + "?" + referer.RawQuery
}

// urlWithFilters is a URL with its `filters[…]` replaced, the other query keys kept in
// order.
func urlWithFilters(raw string, filters map[string]any) string {
	path, query, _ := strings.Cut(raw, "?")
	var pairs []string
	for pair := range strings.SplitSeq(query, "&") {
		if pair == "" {
			continue
		}
		key, _, _ := strings.Cut(pair, "=")
		if decoded, err := url.QueryUnescape(key); err == nil {
			key = decoded
		}
		if key == "filters" || strings.HasPrefix(key, "filters[") {
			continue
		}
		pairs = append(pairs, pair)
	}
	fields := make([]string, 0, len(filters))
	for field := range filters {
		fields = append(fields, field)
	}
	slices.Sort(fields)
	for _, field := range fields {
		value, ok := textOf(filters[field])
		if !ok {
			continue
		}
		pairs = append(pairs, url.QueryEscape("filters["+field+"]")+"="+url.QueryEscape(value))
	}
	if len(pairs) == 0 {
		return path
	}
	return path + "?" + strings.Join(pairs, "&")
}

// dashboardModal is `GET _alfakit/actions/modal` on the dashboard: the filters slide-over.
func (p *Panel) dashboardModal(r *web.Request, user PanelUser) *web.Response {
	board := p.board
	query := r.URL.Query()
	if board == nil || board.filtersForm == nil || board.filtersLayout != FiltersAsAction || query.Get("action") != "filter" {
		return web.Abort(http.StatusNotFound)
	}
	scope := NewScope(p.id, user).WithOperation(OperationCreate)
	scope.Request = r
	form := board.filtersForm(scope)
	defaults := form.DefaultState(scope)
	// Filters kept in the URL: the client sends the page's query string as `tableQuery`.
	pageQuery, _ := url.ParseQuery(strings.TrimPrefix(query.Get("tableQuery"), "?"))
	stored := board.currentFilters(r, p.id, defaults, pageQuery)
	state := filledState(defaults, stored)
	block := form.Block(scope.WithState(state), state, nil)

	modal := Map{
		"name":                "filter",
		"heading":             dashboardFilter,
		"iconColor":           "gray",
		"width":               "md",
		"slideOver":           true,
		"autofocus":           true,
		"closeByClickingAway": true,
		"closeByEscaping":     true,
		"closeButton":         true,
		"submitLabel":         dashboardApply,
		"cancelLabel":         dashboardCancel,
		"submitColor":         "gray",
		"form":                Map{"components": block["components"], "state": block["state"], "columns": block["columns"]},
	}
	if len(appliedFilters(stored)) > 0 {
		modal["extraFooterActions"] = []Map{{"type": "Action", "name": "resetFilters", "label": dashboardReset, "color": "gray", "variant": "link", "hasAction": true, "cancelParentActions": true}}
	}
	return web.JSON(modal)
}

// HeaderWidgeted is a resource with widgets above its list's table.
type HeaderWidgeted interface {
	HeaderWidgets() []Widget
}

// FooterWidgeted is a resource with widgets below its list's table.
type FooterWidgeted interface {
	FooterWidgets() []Widget
}

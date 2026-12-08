package alfakit

import (
	"reflect"
	"slices"
	"strings"
)

// The query-string keys of a chart's filters.
const (
	// ChartFiltersQueryKey holds a chart's filters form values: `chartFilters[{id}][field]`.
	ChartFiltersQueryKey = "chartFilters"
	// WidgetFilterQueryKey holds a chart's select filter: `widgetFilters[{id}]`.
	WidgetFilterQueryKey = "widgetFilters"
)

// English UI strings of chart widgets (translatable later).
const (
	chartApplyLabel = "Apply"
	chartResetLabel = "Reset filters"
)

// ChartWidget is a Chart.js chart: `line`, `bar`, `pie`, `doughnut`, `radar`, `polarArea`,
// `bubble` or `scatter`, with an optional filter select or filters form. Its data loader
// returns Chart.js data:
//
//	alfakit.NewChartWidget("orders", "line").Heading("Orders per month").Data(func(ctx *alfakit.WidgetContext) (any, error) {
//		return alfakit.Map{"datasets": []alfakit.Map{{"label": "Orders", "data": []int{12, 19, 3}}}, "labels": []string{"Jan", "Feb", "Mar"}}, nil
//	})
type ChartWidget struct {
	widgetBase[*ChartWidget]
	chartType        string
	heading          string
	description      string
	data             func(ctx *WidgetContext) (any, error)
	options          Map
	filters          []Option
	pollingInterval  string
	maxHeight        string
	color            string
	collapsible      bool
	assistive        string
	assistiveHTML    bool
	isEmpty          func(data any) bool
	emptyHeading     string
	emptyDescription string
	emptyIcon        string
	emptyActions     []*Action
	emptyView        string
	emptyViewData    Map
	filtersForm      func(s *Scope) *Form
	deferredFilters  bool
	applyAction      func(a *Action) *Action
	resetAction      func(a *Action) *Action
}

// NewChartWidget is a chart of a type: `line`, `bar`, `pie`, `doughnut`, `radar`,
// `polarArea`, `bubble` or `scatter`. It spans one column.
func NewChartWidget(id, chartType string) *ChartWidget {
	w := &ChartWidget{chartType: chartType}
	w.widgetBase = newWidgetBase(w, id, 1)
	return w
}

// Heading is the card's heading.
func (w *ChartWidget) Heading(heading string) *ChartWidget { w.heading = heading; return w }

// Description is text under the heading.
func (w *ChartWidget) Description(text string) *ChartWidget { w.description = text; return w }

// Data computes the Chart.js `data` (`datasets`, `labels`) per request; the loader reads
// `ctx.Filter` and `ctx.Filters`. An empty map or list shows the empty state.
func (w *ChartWidget) Data(data func(ctx *WidgetContext) (any, error)) *ChartWidget {
	w.data = data
	return w
}

// Options are Chart.js `options`.
func (w *ChartWidget) Options(options Map) *ChartWidget { w.options = options; return w }

// Filters is a filter select (value, label); the first is the default. The active value is
// `ctx.Filter`, kept in the query string (`widgetFilters[{id}]`).
func (w *ChartWidget) Filters(options ...Option) *ChartWidget { w.filters = options; return w }

// PollingInterval re-renders the chart every interval ("10s").
func (w *ChartWidget) PollingInterval(interval string) *ChartWidget {
	w.pollingInterval = interval
	return w
}

// MaxHeight is the canvas's maximum height ("300px").
func (w *ChartWidget) MaxHeight(height string) *ChartWidget { w.maxHeight = height; return w }

// Color is the theme colour of datasets that set no colours of their own.
func (w *ChartWidget) Color(color string) *ChartWidget { w.color = color; return w }

// Collapsible lets the user collapse the chart to its header.
func (w *ChartWidget) Collapsible() *ChartWidget { w.collapsible = true; return w }

// AssistiveContent is text for screen readers in place of the canvas (escaped).
func (w *ChartWidget) AssistiveContent(text string) *ChartWidget {
	w.assistive, w.assistiveHTML = text, false
	return w
}

// AssistiveHTML is HTML for screen readers in place of the canvas (a table of the values),
// sent as is.
func (w *ChartWidget) AssistiveHTML(html string) *ChartWidget {
	w.assistive, w.assistiveHTML = html, true
	return w
}

// EmptyWhen decides from the data when to show the empty state (default: an empty map or
// list).
func (w *ChartWidget) EmptyWhen(condition func(data any) bool) *ChartWidget {
	w.isEmpty = condition
	return w
}

// EmptyStateHeading is the empty state's heading.
func (w *ChartWidget) EmptyStateHeading(text string) *ChartWidget { w.emptyHeading = text; return w }

// EmptyStateDescription is the empty state's text.
func (w *ChartWidget) EmptyStateDescription(text string) *ChartWidget {
	w.emptyDescription = text
	return w
}

// EmptyStateIcon is the empty state's Lucide icon.
func (w *ChartWidget) EmptyStateIcon(icon string) *ChartWidget { w.emptyIcon = icon; return w }

// EmptyStateActions are buttons under the empty state's text (links: they open their URL).
func (w *ChartWidget) EmptyStateActions(actions ...*Action) *ChartWidget {
	w.emptyActions = actions
	return w
}

// EmptyStateView is a registered frontend component shown in place of the default empty
// state, with its props.
func (w *ChartWidget) EmptyStateView(component string, data Map) *ChartWidget {
	w.emptyView, w.emptyViewData = component, data
	return w
}

// FiltersForm is a form of filters (`HasFiltersSchema`), built per request. Its values are
// `ctx.Filters`, kept in the query string (`chartFilters[{id}][field]`); values that fail
// the fields' validation fall back to the defaults.
func (w *ChartWidget) FiltersForm(form func(s *Scope) *Form) *ChartWidget {
	w.filtersForm = form
	return w
}

// DeferredFilters applies the filters form when the user clicks "Apply", not on every
// change.
func (w *ChartWidget) DeferredFilters() *ChartWidget { w.deferredFilters = true; return w }

// FiltersApplyAction restyles the filters form's "Apply" button (label, icon, colour;
// VisibleWhen to hide it).
func (w *ChartWidget) FiltersApplyAction(restyle func(a *Action) *Action) *ChartWidget {
	w.applyAction = restyle
	return w
}

// FiltersResetAction restyles the filters form's reset button.
func (w *ChartWidget) FiltersResetAction(restyle func(a *Action) *Action) *ChartWidget {
	w.resetAction = restyle
	return w
}

// WidgetType is "Chart".
func (w *ChartWidget) WidgetType() string { return "Chart" }

// ActiveFilter is the select filter of a request: the query's when it is one of the
// options, else the first ("" without filters).
func (w *ChartWidget) ActiveFilter(ctx *WidgetContext) string {
	if len(w.filters) == 0 {
		return ""
	}
	requested := ctx.Query.Get(WidgetFilterQueryKey + "[" + w.id + "]")
	for _, option := range w.filters {
		if value, _ := textOf(option.Value); value == requested && requested != "" {
			return value
		}
	}
	first, _ := textOf(w.filters[0].Value)
	return first
}

// filterValues are the filters form's state and saved values for a request: the defaults,
// overridden by the query's values for the form's own fields when they pass validation.
func (w *ChartWidget) filterValues(form *Form, ctx *WidgetContext, s *Scope) (state, values map[string]any, err error) {
	defaults := form.DefaultState(s)
	prefix := ChartFiltersQueryKey + "[" + w.id + "]["
	requested := map[string]any{}
	for key, value := range defaults {
		requested[key] = value
	}
	given := false
	for key, items := range ctx.Query {
		field, ok := strings.CutPrefix(key, prefix)
		if !ok || len(items) == 0 {
			continue
		}
		field, ok = strings.CutSuffix(field, "]")
		if _, known := defaults[field]; ok && known {
			requested[field] = items[0]
			given = true
		}
	}
	if !given {
		return defaults, defaults, nil
	}
	saved, invalid, err := form.Validate(ctx.Context(), requested, s.WithState(requested))
	if err != nil {
		return nil, nil, err
	}
	if len(invalid) > 0 {
		// The query string is user input: invalid values fall back to the defaults.
		return defaults, defaults, nil
	}
	return requested, saved, nil
}

// triggerActions are the restyled apply and reset buttons (the others keep the renderer's
// look), or nil.
func (w *ChartWidget) triggerActions(s *Scope) any {
	triggers := Map{}
	buttons := []struct {
		key     string
		restyle func(*Action) *Action
		action  func() *Action
	}{
		{"filtersApply", w.applyAction, func() *Action {
			return NewAction("applyFilters").Label(chartApplyLabel).Color("primary").Button()
		}},
		{"filtersReset", w.resetAction, func() *Action { return NewAction("resetFilters").Label(chartResetLabel).Color("gray") }},
	}
	for _, button := range buttons {
		if button.restyle == nil {
			continue
		}
		action := button.restyle(button.action())
		if !action.IsVisible(nil, s) {
			triggers[button.key] = Map{"hidden": true}
			continue
		}
		look := pickKeys(action.ToSchema(nil, s), "label", "icon", "iconPosition", "color", "variant", "outlined", "size", "badge", "badgeColor", "tooltip", "disabled", "extraAttributes")
		triggers[button.key] = look
	}
	if len(triggers) == 0 {
		return nil
	}
	return triggers
}

func (w *ChartWidget) emptyState(s *Scope) any {
	state := Map{}
	putString(state, "heading", w.emptyHeading)
	putString(state, "description", w.emptyDescription)
	putString(state, "icon", w.emptyIcon)
	var actions []Map
	for _, action := range w.emptyActions {
		if action.IsVisible(nil, s) {
			actions = append(actions, action.ToSchema(nil, s))
		}
	}
	if len(actions) > 0 {
		state["actions"] = actions
	}
	if w.emptyView != "" {
		state["view"] = w.emptyView
		if len(w.emptyViewData) > 0 {
			state["viewData"] = w.emptyViewData
		}
	}
	if len(state) == 0 {
		return nil
	}
	return state
}

// Props are the chart's type, texts, data, filters and empty state.
func (w *ChartWidget) Props(ctx *WidgetContext) (Map, error) {
	ctx.Filter = w.ActiveFilter(ctx)
	m := Map{"chartType": w.chartType}

	if w.filtersForm != nil {
		scope := ctx.Scope.WithOperation(OperationCreate)
		form := w.filtersForm(scope)
		state, values, err := w.filterValues(form, ctx, scope)
		if err != nil {
			return nil, err
		}
		ctx.Filters = values
		block := form.Block(scope.WithState(state), state, nil)
		var deferred any
		if w.deferredFilters {
			deferred = true
		}
		m["filtersForm"] = Map{
			"components":     block["components"],
			"state":          state,
			"columns":        block["columns"],
			"deferred":       deferred,
			"queryKey":       ChartFiltersQueryKey,
			"triggerActions": w.triggerActions(ctx.Scope),
		}
	}

	var data any = []any{}
	if w.data != nil {
		var err error
		if data, err = w.data(ctx); err != nil {
			return nil, err
		}
	}
	empty := isEmptyData(data)
	if w.isEmpty != nil {
		empty = w.isEmpty(data)
	}

	putString(m, "heading", w.heading)
	putString(m, "description", w.description)
	if !empty && w.assistive != "" {
		if w.assistiveHTML {
			m["assistiveContent"] = w.assistive
		} else {
			m["assistiveContent"] = escapeHTML(w.assistive)
		}
	}
	if empty {
		m["data"] = []any{}
		m["empty"] = true
		putValue(m, "emptyState", w.emptyState(ctx.Scope))
	} else {
		m["data"] = data
	}
	if w.options != nil {
		m["options"] = w.options
	}
	if len(w.filters) > 0 {
		filters := make([]Map, 0, len(w.filters))
		for _, option := range w.filters {
			value, _ := textOf(option.Value)
			filters = append(filters, Map{"value": value, "label": option.Label})
		}
		m["filters"] = filters
		m["filter"] = ctx.Filter
	}
	putString(m, "pollingInterval", w.pollingInterval)
	putString(m, "maxHeight", w.maxHeight)
	putString(m, "color", w.color)
	putBool(m, "collapsible", w.collapsible)
	return m, nil
}

// isEmptyData reports whether chart data is nil, or an empty map or list.
func isEmptyData(data any) bool {
	if data == nil {
		return true
	}
	v := reflect.ValueOf(data)
	switch v.Kind() {
	case reflect.Map, reflect.Slice, reflect.Array:
		return v.Len() == 0
	case reflect.Pointer, reflect.Interface:
		return v.IsNil()
	}
	return false
}

// chartTypes are the chart types the renderers draw.
var chartTypes = []string{"line", "bar", "pie", "doughnut", "radar", "polarArea", "bubble", "scatter"}

// IsChartType reports whether a chart type is one the renderers draw.
func IsChartType(chartType string) bool { return slices.Contains(chartTypes, chartType) }

// pickKeys keeps some keys of a map.
func pickKeys(m Map, keys ...string) Map {
	out := Map{}
	for _, key := range keys {
		if value, ok := m[key]; ok {
			out[key] = value
		}
	}
	return out
}

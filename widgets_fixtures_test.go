package alfakit

import (
	"encoding/json"
	"net/url"
	"testing"
)

// Widget schemas against the PHP package's fixtures (testdata/fixtures/widgets). PHP derives
// widget ids from class names (`fx-widgets-kpi-stats`); here they are given.
//
// Skipped: `id_from_class` and the `make_properties_*` cases (ids from PHP classes and
// constructor properties), `live_*` (realtime is not ported), `allowed_column_spans`,
// `library_label_and_description` and `configure_using` (customizable dashboards and
// `configureUsing` are not ported), the Stat cases of Htmlable/Stringable/closure values and
// enum or icon-alias inputs (PHP-only types), and the `filters_schema_*` cases' DatePicker
// (another area's field: the same forms with their Select are compared).

func widgetJSON(t *testing.T, file, name string) any {
	t.Helper()
	return caseOf(t, loadCases(t, "widgets/"+file+".json"), name)["json"]
}

func emptyContext() *WidgetContext {
	return NewWidgetContext(NewScope("admin", PanelUser{Key: int64(1)}))
}

func contextWith(pairs ...string) *WidgetContext {
	ctx := emptyContext()
	for i := 0; i+1 < len(pairs); i += 2 {
		ctx.Query.Add(pairs[i], pairs[i+1])
	}
	return ctx
}

func schemaOf(t *testing.T, w Widget, ctx *WidgetContext) Map {
	t.Helper()
	m, err := WidgetSchema(w, ctx)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestStatsMatchPHP(t *testing.T) {
	cases := map[string]*Stat{
		"minimal_int":                      NewStat("Orders", 120),
		"float_value":                      NewStat("Ratio", 0.25),
		"bool_value":                       NewStat("Paid", true),
		"null_value_kept":                  NewStat("Refunds", nil),
		"null_value_placeholder":           NewStat("Refunds", nil).Placeholder("—"),
		"empty_string_placeholder":         NewStat("Refunds", "").Placeholder("n/a"),
		"placeholder_ignored_when_value":   NewStat("Refunds", 0).Placeholder("n/a"),
		"description_icon_color":           NewStat("Revenue", "$12,340").Description("+12%").DescriptionIcon("trending-up").DescriptionColor("success"),
		"description_icon_after_string":    NewStat("A", 1).Description("x").DescriptionIcon("arrow-down").DescriptionIconPosition("after"),
		"description_icon_before_not_sent": NewStat("A", 1).DescriptionIcon("arrow-up").DescriptionIconPosition("before"),
		"description_icon_bad_position":    NewStat("A", 1).DescriptionIcon("arrow-up").DescriptionIconPosition("sideways"),
		"color_also_chart_color":           NewStat("A", 1).Color("success").Chart(1, 2, 3),
		"chart_color_override":             NewStat("A", 1).Color("success").Chart(1, 2).ChartColor("danger"),
		"chart_keyed_becomes_list":         NewStat("A", 1).Chart(3, 5, 1.5),
		"chart_empty_array":                NewStat("A", 1).Chart(),
		"url_new_tab":                      NewStat("A", 1).URL("https://example.com", true),
		"url_unsafe_dropped":               NewStat("A", 1).URL("javascript:alert(1)", true),
		"extra_attributes":                 NewStat("A", 1).ExtraAttributes(Map{"class": "ring-1", "data-x": "y"}),
		"everything": NewStat("Revenue", 1234).Placeholder("—").Description("Up").DescriptionIcon("trending-up").
			DescriptionIconPosition("after").DescriptionColor("success").Color("primary").Icon("dollar-sign").
			Chart(1, 2).ChartColor("info").URL("/r", false).ExtraAttributes(Map{"id": "rev"}),
	}
	for name, stat := range cases {
		assertJSON(t, name, stat.ToSchema(), widgetJSON(t, "stat", name))
	}
}

func TestUnsafeURLsAreDropped(t *testing.T) {
	for _, raw := range []string{"javascript:alert(1)", "JaVa\tScript:alert(1)", "javascript&colon;alert(1)", "data:text/html,x", "vbscript:x"} {
		if _, ok := NewStat("A", 1).URL(raw, false).ToSchema()["url"]; ok {
			t.Errorf("%q was kept", raw)
		}
	}
	for _, raw := range []string{"/r", "https://example.com", "mailto:a@b.c", "tel:+1", "?page=2", "#top"} {
		if got := NewStat("A", 1).URL(raw, false).ToSchema()["url"]; got != raw {
			t.Errorf("%q became %v", raw, got)
		}
	}
}

func kpiStats() *StatsOverviewWidget {
	return NewStatsOverviewWidget("fx-widgets-kpi-stats").Sort(2).Heading("Key figures").Description("Last 30 days").
		PollingInterval("10s").Columns(3).
		Stats(func(*WidgetContext) ([]*Stat, error) {
			return []*Stat{
				NewStat("Revenue", "$12,340").Description("+12%").DescriptionIcon("trending-up").Color("success").Chart(3, 5, 2, 8),
				NewStat("Orders", 120).Description("3% down").DescriptionIcon("trending-down").DescriptionIconPosition("after").DescriptionColor("danger").Icon("shopping-cart"),
				NewStat("Refunds", nil).Placeholder("—"),
			}, nil
		})
}

func TestStatsOverviewWidgetsMatchPHP(t *testing.T) {
	assertJSON(t, "full", schemaOf(t, kpiStats(), emptyContext()), widgetJSON(t, "stats-overview-widget", "full"))
	assertJSON(t, "lazy", LazyWidgetSchema(kpiStats()), widgetJSON(t, "stats-overview-widget", "lazy_placeholder"))

	responsive := NewStatsOverviewWidget("fx-widgets-responsive-stats").Columns(Columns{"md": 2, "xl": 4}).
		ColumnSpan(Map{"default": "full", "lg": 1}).
		Stats(func(*WidgetContext) ([]*Stat, error) { return []*Stat{NewStat("A", 1), NewStat("B", 2.5)}, nil })
	assertJSON(t, "responsive", schemaOf(t, responsive, emptyContext()), widgetJSON(t, "stats-overview-widget", "responsive_columns_and_span"))

	assertJSON(t, "no stats", schemaOf(t, NewStatsOverviewWidget("fx-widgets-empty-stats"), emptyContext()), widgetJSON(t, "stats-overview-widget", "no_stats"))
}

func salesMap() *CustomWidget {
	return NewCustomWidget("fx-widgets-sales-map", "SalesMap").Sort(3).ColumnSpan(2).
		ViewData(func(ctx *WidgetContext) (Map, error) {
			var record any
			if ctx.Scope.Record != nil {
				record = ctx.Scope.Record.Key
			}
			return Map{"regions": Map{"north": 3, "south": 1}, "record": record}, nil
		})
}

func TestCustomWidgetsMatchPHP(t *testing.T) {
	assertJSON(t, "view", schemaOf(t, salesMap(), emptyContext()), widgetJSON(t, "widget", "custom_component_view"))
	assertJSON(t, "lazy", LazyWidgetSchema(salesMap()), widgetJSON(t, "widget", "lazy_placeholder"))

	withRecord := NewWidgetContext(NewScope("admin", PanelUser{}).WithRecord(NewRecord(int64(1), nil)))
	assertJSON(t, "with record", schemaOf(t, salesMap(), withRecord), widgetJSON(t, "widget", "custom_component_with_record"))

	eager := NewCustomWidget("fx-widgets-eager-map", "EagerMap").Lazy(false).Sort(1)
	if eager.IsLazy() {
		t.Error("Lazy(false) is lazy")
	}
	assertJSON(t, "no props", schemaOf(t, eager, emptyContext())["props"], []any{})

	plain := NewCustomWidget("x", "X")
	if !plain.IsLazy() || plain.SortOrder() != -1 {
		t.Error("defaults: lazy, sort -1")
	}
}

func TestColumnSpansMatchPHP(t *testing.T) {
	span := func(value any) any {
		return LazyWidgetSchema(NewCustomWidget("x", "X").ColumnSpan(value))["columnSpan"]
	}
	spanOf := func(name string) any { return widgetJSON(t, "widget", name).(map[string]any)["columnSpan"] }
	assertJSON(t, "int", span(2), spanOf("column_span_int"))
	assertJSON(t, "full", span("full"), spanOf("column_span_full"))
	assertJSON(t, "array", span(Map{"default": "full", "md": 1, "xl": nil}), spanOf("column_span_array"))
}

func salesData(*WidgetContext) (any, error) {
	return Map{"datasets": []Map{{"label": "Sales", "data": []int{10, 20, 30}}}, "labels": []string{"A", "B", "C"}}, nil
}

func TestChartTypesMatchPHP(t *testing.T) {
	for kind, id := range map[string]string{"line": "line", "bar": "bar", "pie": "pie", "doughnut": "doughnut", "radar": "radar", "polarArea": "polar-area"} {
		chart := NewChartWidget("fx-widgets-"+id+"-type-chart", kind).Data(salesData)
		assertJSON(t, kind, schemaOf(t, chart, emptyContext()), widgetJSON(t, "chart-widget", "type_"+kind))
	}
	for _, kind := range []string{"bubble", "scatter"} {
		chart := NewChartWidget("fx-widgets-"+kind+"-type-chart", kind).Data(func(*WidgetContext) (any, error) {
			return Map{"datasets": []Map{{"label": "Points", "data": []Map{{"x": 1, "y": 2, "r": 5}, {"x": 2.5, "y": -1, "r": 10}}}}}, nil
		})
		assertJSON(t, kind, schemaOf(t, chart, emptyContext()), widgetJSON(t, "chart-widget", "type_"+kind))
	}
	for _, kind := range chartTypes {
		if !IsChartType(kind) {
			t.Errorf("%s", kind)
		}
	}
}

func ordersChart() *ChartWidget {
	return NewChartWidget("fx-widgets-orders-chart", "line").Sort(1).Heading("Orders per month").
		Data(func(*WidgetContext) (any, error) {
			return Map{"datasets": []Map{{"label": "Orders", "data": []int{12, 19, 3}}}, "labels": []string{"Jan", "Feb", "Mar"}}, nil
		})
}

func TestChartOptionsAndDisplayMatchPHP(t *testing.T) {
	assertJSON(t, "minimal", schemaOf(t, ordersChart(), emptyContext()), widgetJSON(t, "chart-widget", "minimal_line"))

	chart := NewChartWidget("fx-widgets-options-chart", "bar").Heading("Revenue").Description("Gross, in USD").
		PollingInterval("5s").MaxHeight("300px").Color("success").Collapsible().
		Options(Map{"plugins": Map{"legend": Map{"display": false}}, "scales": Map{"y": Map{"beginAtZero": true}}}).
		ColumnSpan("full").
		Data(func(*WidgetContext) (any, error) {
			return Map{
				"datasets": []Map{
					{"label": "Gross", "data": []any{1.5, 2, 0}, "backgroundColor": "#36A2EB"},
					{"label": "Net", "data": Map{"Jan": 1, "Feb": 1.2}, "stack": "a"},
				},
				"labels": []string{"Jan", "Feb", "Mar"},
			}, nil
		})
	assertJSON(t, "options", schemaOf(t, chart, emptyContext()), widgetJSON(t, "chart-widget", "options_and_display"))
	assertJSON(t, "lazy", LazyWidgetSchema(chart), widgetJSON(t, "chart-widget", "lazy_placeholder"))
}

func filteredChart() *ChartWidget {
	return NewChartWidget("fx-widgets-filtered-chart", "bar").
		Filters(Option{"week", "Last week"}, Option{"month", "Last month"}, Option{"year", "This year"}).
		Data(func(ctx *WidgetContext) (any, error) {
			return Map{"datasets": []Map{{"label": "Filter: " + ctx.Filter, "data": []int{1}}}, "labels": []string{"x"}}, nil
		})
}

func TestChartSelectFilterMatchesPHP(t *testing.T) {
	assertJSON(t, "default", schemaOf(t, filteredChart(), emptyContext()), widgetJSON(t, "chart-widget", "select_filters_default_first"))
	assertJSON(t, "query", schemaOf(t, filteredChart(), contextWith("widgetFilters[fx-widgets-filtered-chart]", "year")), widgetJSON(t, "chart-widget", "select_filter_from_query"))
	assertJSON(t, "unknown", schemaOf(t, filteredChart(), contextWith("widgetFilters[fx-widgets-filtered-chart]", "decade")), widgetJSON(t, "chart-widget", "select_filter_unknown_value_falls_back"))
	// Another widget's filter is not this one's.
	if got := schemaOf(t, filteredChart(), contextWith("widgetFilters[other]", "year"))["filter"]; got != "week" {
		t.Errorf("another widget's filter: %v", got)
	}
}

func TestChartEmptyStatesMatchPHP(t *testing.T) {
	none := func(*WidgetContext) (any, error) { return []any{}, nil }
	empty := NewChartWidget("fx-widgets-empty-chart", "line").Heading("Nothing yet").
		EmptyStateHeading("No orders").EmptyStateDescription("Orders will show here.").EmptyStateIcon("chart-line").
		AssistiveContent("never sent when empty").
		EmptyStateActions(NewAction("import").Label("Import orders").URL("/admin/import"),
			NewAction("hiddenOne").VisibleWhen(func(*Record, *Scope) bool { return false })).
		Data(none)
	assertJSON(t, "full", schemaOf(t, empty, emptyContext()), widgetJSON(t, "chart-widget", "empty_state_full"))

	bare := NewChartWidget("fx-widgets-bare-empty-chart", "pie").Data(none)
	assertJSON(t, "bare", schemaOf(t, bare, emptyContext()), widgetJSON(t, "chart-widget", "empty_state_bare"))

	view := NewChartWidget("fx-widgets-empty-view-chart", "doughnut").EmptyStateView("NoChartData", Map{"hint": "Try another range"}).Data(none)
	assertJSON(t, "view", schemaOf(t, view, emptyContext()), widgetJSON(t, "chart-widget", "empty_state_view"))

	custom := NewChartWidget("fx-widgets-custom-empty-chart", "line").
		EmptyWhen(func(data any) bool { return len(data.(Map)["datasets"].([]Map)[0]["data"].([]int)) == 0 }).
		Data(func(*WidgetContext) (any, error) {
			return Map{"datasets": []Map{{"label": "A", "data": []int{}}}, "labels": []string{}}, nil
		})
	assertJSON(t, "custom", schemaOf(t, custom, emptyContext()), widgetJSON(t, "chart-widget", "custom_is_empty"))
}

func TestChartAssistiveContentMatchesPHP(t *testing.T) {
	data := func(*WidgetContext) (any, error) {
		return Map{"datasets": []Map{{"data": []int{60, 40}, "backgroundColor": []string{"#f00", "#0f0"}}}, "labels": []string{"Red", "Green"}}, nil
	}
	text := NewChartWidget("fx-widgets-assistive-chart", "pie").AssistiveContent("Red 60% & <Green> 40%").Data(data)
	assertJSON(t, "text", schemaOf(t, text, emptyContext()), widgetJSON(t, "chart-widget", "assistive_content_text_escaped"))
	html := NewChartWidget("fx-widgets-assistive-html-chart", "pie").AssistiveHTML("<table><tr><td>Red</td><td>60</td></tr></table>").Data(data)
	assertJSON(t, "html", schemaOf(t, html, emptyContext()), widgetJSON(t, "chart-widget", "assistive_content_htmlable"))
}

// formFiltersChart is the fixture's chart with its Select only (the DatePicker belongs to
// another area).
func formFiltersChart(deferred bool) *ChartWidget {
	chart := NewChartWidget("fx-widgets-form-filters-chart", "line").Heading("Filtered").
		FiltersForm(func(*Scope) *Form {
			return NewForm(NewSelect("range").Options(Option{"d", "Daily"}, Option{"w", "Weekly"}).Default("d").Required()).Columns(2)
		}).
		Data(func(ctx *WidgetContext) (any, error) {
			label, _ := json.Marshal(ctx.Filters)
			return Map{"datasets": []Map{{"label": string(label), "data": []int{1}}}, "labels": []string{"x"}}, nil
		})
	if deferred {
		chart.DeferredFilters().
			FiltersApplyAction(func(a *Action) *Action { return a.Label("Update chart").Icon("refresh-cw") }).
			FiltersResetAction(func(a *Action) *Action { return a.VisibleWhen(func(*Record, *Scope) bool { return false }) })
	}
	return chart
}

func TestChartFiltersFormFollowsPHP(t *testing.T) {
	want := widgetJSON(t, "chart-widget", "filters_schema_defaults").(map[string]any)["filtersForm"].(map[string]any)
	got := schemaOf(t, formFiltersChart(false), emptyContext())["filtersForm"].(Map)
	assertJSON(t, "state", got["state"], map[string]any{"range": "d"})
	assertJSON(t, "select", got["components"].([]Map)[0], want["components"].([]any)[1])
	for _, key := range []string{"columns", "deferred", "queryKey", "triggerActions"} {
		assertJSON(t, key, got[key], want[key])
	}

	// From the query string, for this widget's own fields; invalid values fall back.
	fromQuery := schemaOf(t, formFiltersChart(false), contextWith(
		"chartFilters[fx-widgets-form-filters-chart][range]", "w", "chartFilters[fx-widgets-form-filters-chart][unknown]", "x"))
	assertJSON(t, "query state", fromQuery["filtersForm"].(Map)["state"], map[string]any{"range": "w"})
	if label := fromQuery["data"].(Map)["datasets"].([]Map)[0]["label"]; label != `{"range":"w"}` {
		t.Errorf("filters given to the loader: %v", label)
	}
	invalid := schemaOf(t, formFiltersChart(false), contextWith("chartFilters[fx-widgets-form-filters-chart][range]", "zzz"))
	assertJSON(t, "invalid state", invalid["filtersForm"].(Map)["state"], map[string]any{"range": "d"})
	other := schemaOf(t, formFiltersChart(false), contextWith("chartFilters[someone-else][range]", "w"))
	assertJSON(t, "other widget", other["filtersForm"].(Map)["state"], map[string]any{"range": "d"})

	deferredWant := widgetJSON(t, "chart-widget", "filters_schema_deferred_trigger_actions").(map[string]any)["filtersForm"].(map[string]any)
	deferred := schemaOf(t, formFiltersChart(true), emptyContext())["filtersForm"].(Map)
	if deferred["deferred"] != true {
		t.Error("not deferred")
	}
	triggers := deferred["triggerActions"].(Map)
	assertJSON(t, "reset hidden", triggers["filtersReset"], deferredWant["triggerActions"].(map[string]any)["filtersReset"])
	// PHP's apply button also has a tooltip, which Go actions do not have yet.
	assertJSON(t, "apply", triggers["filtersApply"], without(deferredWant["triggerActions"].(map[string]any)["filtersApply"].(map[string]any), "tooltip"))
}

// ---------------------------------------------------------------- grids, lazy loads, polls

func dashboardWidgets() []Widget {
	return []Widget{
		kpiStats(),
		ordersChart(),
		salesMap(),
		NewCustomWidget("fx-widgets-eager-map", "EagerMap").Lazy(false).Sort(1),
		NewStatsOverviewWidget("fx-widgets-hidden-stats").VisibleWhen(func(*Scope) bool { return false }),
	}
}

func dashboardCase(t *testing.T, name string) map[string]any {
	return widgetJSON(t, "dashboard", name).(map[string]any)
}

func TestDashboardGridMatchesPHP(t *testing.T) {
	grid, err := WidgetGrid("widgets", 2, dashboardWidgets(), emptyContext(), true)
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "placeholders", []Map{grid}, dashboardCase(t, "panel_widgets_lazy_placeholders")["page.content"])
}

func TestLazyLoadMatchesPHP(t *testing.T) {
	lazy, err := LazyWidgets([][]Widget{dashboardWidgets()}, emptyContext())
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "alfakitLazy", lazy, dashboardCase(t, "panel_widgets_deferred_lazy_load")["alfakitLazy"])
}

func TestPartialReloadRendersLazyWidgetsInPlace(t *testing.T) {
	grid, err := WidgetGrid("widgets", 2, []Widget{kpiStats(), salesMap()}, emptyContext(), false)
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "in place", []Map{grid}, dashboardCase(t, "partial_reload_renders_lazy_in_place")["page.content"])
}

func TestPollRendersOnlyNamedWidgets(t *testing.T) {
	polled, err := PolledWidgets([][]Widget{{kpiStats(), salesMap()}}, []string{"widget:fx-widgets-kpi-stats", "widget:unknown"}, emptyContext())
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "alfakitPoll", polled, dashboardCase(t, "poll_widget")["alfakitPoll"])
}

func TestHiddenWidgetsAndEmptyGridsAreLeftOut(t *testing.T) {
	hidden := []Widget{NewStatsOverviewWidget("secret").VisibleWhen(func(*Scope) bool { return false })}
	grid, err := WidgetGrid("widgets", 2, hidden, emptyContext(), true)
	if err != nil || grid != nil {
		t.Errorf("grid of hidden widgets: %v %v", grid, err)
	}
	if hasLazyWidget([][]Widget{hidden}, emptyContext().Scope) {
		t.Error("hidden widgets announce a lazy load")
	}
	if lazy, _ := LazyWidgets([][]Widget{hidden}, emptyContext()); len(lazy) != 0 {
		t.Errorf("lazy load of hidden widgets: %v", lazy)
	}
}

func TestURLFiltersReplaceThoseOfTheURL(t *testing.T) {
	cases := []struct {
		url     string
		filters map[string]any
		want    string
	}{
		{"/admin?tab=x&filters%5Bstatus%5D=paid", map[string]any{"status": "open", "from": "2026-01-01"}, "/admin?tab=x&filters%5Bfrom%5D=2026-01-01&filters%5Bstatus%5D=open"},
		{"/admin?tab=x&filters[status]=paid", nil, "/admin?tab=x"},
		{"/admin", nil, "/admin"},
	}
	for _, c := range cases {
		if got := urlWithFilters(c.url, c.filters); got != c.want {
			t.Errorf("%s: %s", c.url, got)
		}
	}
	// The fixture's redirect after applying status=open to /admin?tab=x.
	apply := dashboardCase(t, "filters_form_in_url")["apply_redirect"].(map[string]any)["location"].(string)
	u, _ := url.Parse(apply)
	if got := urlWithFilters("/admin?tab=x", map[string]any{"status": "open"}); got != u.RequestURI() {
		t.Errorf("apply redirect: %s, PHP: %s", got, u.RequestURI())
	}
}

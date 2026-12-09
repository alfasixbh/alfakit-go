package alfakit

import (
	"strings"
)

// The UI strings of filters.
const (
	filterSelectPlaceholder = phraseMark + "tables.filters.select.placeholder"
	filterSelectEmpty       = phraseMark + "tables.filters.select.empty"
	filterTernaryAll        = phraseMark + "tables.filters.ternary.all"
	filterTernaryTrue       = phraseMark + "tables.filters.ternary.true"
	filterTernaryFalse      = phraseMark + "tables.filters.ternary.false"
	filterTrashedLabel      = phraseMark + "tables.filters.trashed.label"
	filterTrashedWithout    = phraseMark + "tables.filters.trashed.without"
	filterTrashedWith       = phraseMark + "tables.filters.trashed.with"
	filterTrashedOnly       = phraseMark + "tables.filters.trashed.only"
)

// EmptyOptionValue is the value of the "None" option of a relationship SelectFilter
// (HasEmptyOption).
const EmptyOptionValue = "__empty"

// FilterState is a filter's form state: `{"value": "draft"}`, `{"values": ["a", "b"]}`,
// `{"isActive": "1"}`, or a custom form's fields.
type FilterState = map[string]any

// Indicator is an active filter shown above the table, which the user can remove. PHP:
// Tables\Filters\Indicator.
type Indicator struct {
	label        string
	removeField  string
	notRemovable bool
}

// NewIndicator returns an indicator with a label.
func NewIndicator(label string) *Indicator { return &Indicator{label: label} }

// Label replaces the label.
func (i *Indicator) Label(label string) *Indicator { i.label = label; return i }

// RemoveField is the form field removing the indicator clears (default: all of the
// filter's).
func (i *Indicator) RemoveField(field string) *Indicator { i.removeField = field; return i }

// Removable lets the user remove the indicator (default true).
func (i *Indicator) Removable(removable bool) *Indicator { i.notRemovable = !removable; return i }

// TableFilter is a filter of a table: a form (its fields' state paths start with the
// filter's name, `status.value`), constraints on the list query, and indicators of what it
// filters. PHP: Tables\Filters\BaseFilter.
type TableFilter interface {
	// Name is the filter's name, its key in the query string's `filters`.
	Name() string
	// FilterType is the contract's `type` ("SelectFilter").
	FilterType() string
	// LabelText is the filter's label.
	LabelText() string
	rawLabel() string
	// IsHidden reports whether the filter is left out for the scope.
	IsHidden(s *Scope) bool

	filterShared() *filterConfig
	form(s *Scope, c *columnContext) []Map
	isActive(state FilterState) bool
	applyOwn(state FilterState, q *ListQuery)
	applyInactive(q *ListQuery)
	defaultIndicator(state FilterState, c *columnContext) string
	schemaProps() Map
	completeState(state FilterState, s *Scope) FilterState
}

// filterConfig is what every filter shares.
type filterConfig struct {
	name         string
	label        string
	defaultState FilterState
	columnSpan   any
	hidden       Condition
	query        func(state FilterState) []Constraint
	baseQuery    func(state FilterState) []Constraint
	indicate     func(state FilterState) []*Indicator
}

// filterBase gives a filter type the shared builder methods; T is the filter type.
type filterBase[T any] struct {
	self T
	filterConfig
}

func newFilterBase[T any](self T, name string) filterBase[T] {
	return filterBase[T]{self: self, filterConfig: filterConfig{name: name}}
}

func (f *filterBase[T]) filterShared() *filterConfig { return &f.filterConfig }

// Name is the filter's name.
func (f *filterBase[T]) Name() string { return f.name }

// LabelText is the label (default: made from the name), in English for a translated
// default label.
func (f *filterBase[T]) LabelText() string { return translatePhrase(nil, f.rawLabel()) }

// rawLabel is the label, a phrase for a translated default.
func (f *filterBase[T]) rawLabel() string {
	if f.label != "" {
		return f.label
	}
	return LabelFromName(f.name, true)
}

// IsHidden reports whether the filter is left out.
func (f *filterBase[T]) IsHidden(s *Scope) bool { return f.hidden.eval(s) }

// Label sets the label.
func (f *filterBase[T]) Label(label string) T { f.label = label; return f.self }

// Default is the state until the user changes the filters: `Default(FilterState{"value": "draft"})`.
func (f *filterBase[T]) Default(state FilterState) T { f.defaultState = state; return f.self }

// ColumnSpan is the filter's span in the filters form: 2, "full", or spans per breakpoint.
func (f *filterBase[T]) ColumnSpan(span any) T { f.columnSpan = span; return f.self }

// Hidden leaves the filter out.
func (f *filterBase[T]) Hidden() T { f.hidden = fixed(true); return f.self }

// HiddenWhen leaves the filter out when the condition holds.
func (f *filterBase[T]) HiddenWhen(condition Condition) T { f.hidden = condition; return f.self }

// Query replaces the filter's constraints while it is active.
func (f *filterBase[T]) Query(query func(state FilterState) []Constraint) T {
	f.query = query
	return f.self
}

// BaseQuery adds constraints the list always has, the filter active or not.
func (f *filterBase[T]) BaseQuery(query func(state FilterState) []Constraint) T {
	f.baseQuery = query
	return f.self
}

// IndicateUsing replaces the filter's indicators.
func (f *filterBase[T]) IndicateUsing(indicate func(state FilterState) []*Indicator) T {
	f.indicate = indicate
	return f.self
}

func (f *filterBase[T]) isActive(state FilterState) bool {
	for _, value := range state {
		if filled(value) {
			return true
		}
	}
	return false
}

func filled(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return true
}

func (f *filterBase[T]) applyInactive(*ListQuery) {}

func (f *filterBase[T]) defaultIndicator(_ FilterState, c *columnContext) string {
	return translatePhrase(c.translations(), f.rawLabel())
}

func (f *filterBase[T]) schemaProps() Map { return nil }

func (f *filterBase[T]) completeState(state FilterState, _ *Scope) FilterState { return state }

// applyFilter applies a filter: its base query, then (when active) its Query or its own
// constraints, or its inactive query.
func applyFilter(filter TableFilter, state FilterState, q *ListQuery) {
	shared := filter.filterShared()
	if shared.baseQuery != nil {
		q.Constraints = append(q.Constraints, shared.baseQuery(state)...)
	}
	if !filter.isActive(state) {
		filter.applyInactive(q)
		return
	}
	if shared.query != nil {
		q.Constraints = append(q.Constraints, shared.query(state)...)
		return
	}
	filter.applyOwn(state, q)
}

// filterIndicators are the indicators of an active filter.
func filterIndicators(filter TableFilter, state FilterState, c *columnContext) []*Indicator {
	if !filter.isActive(state) {
		return nil
	}
	if indicate := filter.filterShared().indicate; indicate != nil {
		return indicate(state)
	}
	if label := filter.defaultIndicator(state, c); label != "" {
		return []*Indicator{NewIndicator(label)}
	}
	return nil
}

// filterSchema is the filter in the schema contract.
func filterSchema(filter TableFilter, s *Scope, c *columnContext) Map {
	shared := filter.filterShared()
	m := Map{"type": filter.FilterType(), "name": shared.name, "label": translatePhrase(s, filter.rawLabel())}
	switch span := shared.columnSpan.(type) {
	case nil:
	case map[string]any:
		m["columnSpan"] = span
	default:
		m["columnSpan"] = Map{"default": span}
	}
	if shared.defaultState != nil {
		m["default"] = shared.defaultState
	}
	m["schema"] = filter.form(s, c)
	for key, value := range filter.schemaProps() {
		putValue(m, key, value)
	}
	return m
}

// selectField is a `Select` field of a filter's form.
func selectField(filter, field, label string, options []Map, placeholder string, extra Map) Map {
	path := filter + "." + field
	m := Map{"type": "Select", "key": path, "label": label, "options": options, "selectablePlaceholder": true}
	for key, value := range extra {
		m[key] = value
	}
	m["name"], m["statePath"], m["placeholder"] = field, path, placeholder
	return m
}

// SelectFilter keeps records whose column (or relationship) is one of the chosen values.
// PHP: Tables\Filters\SelectFilter.
type SelectFilter struct {
	filterBase[*SelectFilter]

	options               []Option
	attribute             string
	relationship          string
	multiple              bool
	searchable            bool
	native                bool
	preload               bool
	placeholder           string
	selectablePlaceholder bool
	hasEmptyOption        bool
	emptyOptionLabel      string
}

// NewSelectFilter returns a select filter named after the column it filters.
func NewSelectFilter(name string) *SelectFilter {
	f := &SelectFilter{selectablePlaceholder: true}
	f.filterBase = newFilterBase(f, name)
	return f
}

// FilterType is "SelectFilter".
func (f *SelectFilter) FilterType() string { return "SelectFilter" }

// Options are the choices.
func (f *SelectFilter) Options(options ...Option) *SelectFilter { f.options = options; return f }

// Attribute is the column it filters (default: the filter's name).
func (f *SelectFilter) Attribute(attribute string) *SelectFilter { f.attribute = attribute; return f }

// Relationship filters by a belongs-to relationship of the data source, its records as
// the choices.
func (f *SelectFilter) Relationship(relation string) *SelectFilter {
	f.relationship = relation
	return f
}

// HasEmptyOption adds a "None" choice for records without the related record.
func (f *SelectFilter) HasEmptyOption() *SelectFilter { f.hasEmptyOption = true; return f }

// EmptyRelationshipOptionLabel is the "None" choice's label.
func (f *SelectFilter) EmptyRelationshipOptionLabel(label string) *SelectFilter {
	f.emptyOptionLabel = label
	return f
}

// Multiple lets the user choose several values (`values`), any of which matches.
func (f *SelectFilter) Multiple() *SelectFilter { f.multiple = true; return f }

// Searchable lets the user search the choices.
func (f *SelectFilter) Searchable() *SelectFilter { f.searchable = true; return f }

// Native uses the browser's select.
func (f *SelectFilter) Native() *SelectFilter { f.native = true; return f }

// Preload loads a relationship's choices with the page (they always are here).
func (f *SelectFilter) Preload() *SelectFilter { f.preload = true; return f }

// Placeholder is the empty choice's label ("All").
func (f *SelectFilter) Placeholder(text string) *SelectFilter { f.placeholder = text; return f }

// SelectablePlaceholder lets the user choose the empty choice (default true).
func (f *SelectFilter) SelectablePlaceholder(selectable bool) *SelectFilter {
	f.selectablePlaceholder = selectable
	return f
}

func (f *SelectFilter) field() string {
	if f.multiple {
		return "values"
	}
	return "value"
}

// selected are the chosen values: scalars only.
func (f *SelectFilter) selected(state FilterState) []any {
	raw := state[f.field()]
	values := []any{raw}
	if f.multiple {
		values = listItems(raw)
	}
	var chosen []any
	for _, value := range values {
		if isScalar(value) && !isBlank(value) {
			chosen = append(chosen, value)
		}
	}
	return chosen
}

func (f *SelectFilter) allOptions(c *columnContext) []Option {
	options := f.options
	if f.relationship != "" {
		options = nil
		if c != nil {
			for _, option := range c.relationOptions[f.relationship] {
				options = append(options, Option{Value: phpString(option.Value), Label: option.Label})
			}
		}
		if f.hasEmptyOption {
			options = append([]Option{{Value: EmptyOptionValue, Label: translatePhrase(c.translations(), orDefault(f.emptyOptionLabel, filterSelectEmpty))}}, options...)
		}
	}
	return options
}

func (f *SelectFilter) relationsToPreload() []string {
	if f.relationship == "" {
		return nil
	}
	return []string{f.relationship}
}

func (f *SelectFilter) form(s *Scope, c *columnContext) []Map {
	extra := Map{"selectablePlaceholder": f.selectablePlaceholder}
	putBool(extra, "multiple", f.multiple)
	putBool(extra, "native", f.native)
	if f.searchable {
		extra["selectedLabels"], extra["searchable"], extra["searchDebounce"] = []any{}, true, 300
	}
	options := []Map{}
	// A searchable relationship select without Preload searches the server (schema/options on
	// `{table}.filters`), "None" among the results, as PHP's Select and EmptyOptionSelect do.
	if f.relationship == "" || !f.searchable || f.preload {
		for _, option := range f.allOptions(c) {
			options = append(options, Map{"value": phpString(option.Value), "label": option.Label})
		}
	}
	return []Map{selectField(f.name, f.field(), translatePhrase(s, f.rawLabel()), options, translatePhrase(s, orDefault(f.placeholder, filterSelectPlaceholder)), extra)}
}

func (f *SelectFilter) isActive(state FilterState) bool { return len(f.selected(state)) > 0 }

func (f *SelectFilter) applyOwn(state FilterState, q *ListQuery) {
	values := f.selected(state)
	if f.relationship != "" {
		includesEmpty := false
		var keys []any
		for _, value := range values {
			if f.hasEmptyOption && phpString(value) == EmptyOptionValue {
				includesEmpty = true
			} else {
				keys = append(keys, value)
			}
		}
		if !includesEmpty {
			q.Constraints = append(q.Constraints, Has(f.relationship, In("id", keys...)))
			return
		}
		anyOf := []Constraint{Not(Has(f.relationship))}
		if len(keys) > 0 {
			anyOf = append(anyOf, Has(f.relationship, In("id", keys...)))
		}
		q.Constraints = append(q.Constraints, AnyOf(anyOf...))
		return
	}
	attribute := orDefault(f.attribute, f.name)
	if f.multiple {
		q.Constraints = append(q.Constraints, In(attribute, values...))
	} else {
		q.Constraints = append(q.Constraints, Equals(attribute, values[0]))
	}
}

func (f *SelectFilter) defaultIndicator(state FilterState, c *columnContext) string {
	options := f.allOptions(c)
	var labels []string
	for _, value := range f.selected(state) {
		label := phpString(value)
		for _, option := range options {
			if phpString(option.Value) == label {
				label = option.Label
				break
			}
		}
		labels = append(labels, label)
	}
	return translatePhrase(c.translations(), f.rawLabel()) + ": " + strings.Join(labels, ", ")
}

func (f *SelectFilter) schemaProps() Map {
	m := Map{}
	putBool(m, "multiple", f.multiple)
	return m
}

// TernaryFilter is yes / no / all over a boolean column, or a nullable one (Nullable:
// filled / blank). PHP: Tables\Filters\TernaryFilter.
type TernaryFilter struct {
	filterBase[*TernaryFilter]

	kind        string
	attribute   string
	trueLabel   string
	falseLabel  string
	placeholder string
	nullable    bool
	native      bool
	trueQuery   func(q *ListQuery)
	falseQuery  func(q *ListQuery)
	blankQuery  func(q *ListQuery)
}

// NewTernaryFilter returns a ternary filter named after the column it filters.
func NewTernaryFilter(name string) *TernaryFilter {
	f := &TernaryFilter{kind: "TernaryFilter"}
	f.filterBase = newFilterBase(f, name)
	return f
}

// NewTrashedFilter shows records without (default), with, or only the deleted (trashed)
// ones of a soft-deleting source. PHP: Tables\Filters\TrashedFilter.
func NewTrashedFilter() *TernaryFilter { return NewTrashedFilterNamed("trashed") }

// NewTrashedFilterNamed is NewTrashedFilter under another name.
func NewTrashedFilterNamed(name string) *TernaryFilter {
	f := NewTernaryFilter(name).Label(filterTrashedLabel).Placeholder(filterTrashedWithout).
		TrueLabel(filterTrashedWith).FalseLabel(filterTrashedOnly).
		Queries(func(q *ListQuery) { q.Trashed = WithTrashed }, func(q *ListQuery) { q.Trashed = OnlyTrashed },
			func(q *ListQuery) { q.Trashed = WithoutTrashed })
	f.kind = "TrashedFilter"
	return f
}

// FilterType is "TernaryFilter" (or "TrashedFilter").
func (f *TernaryFilter) FilterType() string { return f.kind }

// Attribute is the column it filters (default: the filter's name).
func (f *TernaryFilter) Attribute(attribute string) *TernaryFilter { f.attribute = attribute; return f }

// TrueLabel is the "Yes" choice's label.
func (f *TernaryFilter) TrueLabel(label string) *TernaryFilter { f.trueLabel = label; return f }

// FalseLabel is the "No" choice's label.
func (f *TernaryFilter) FalseLabel(label string) *TernaryFilter { f.falseLabel = label; return f }

// Placeholder is the "All" choice's label.
func (f *TernaryFilter) Placeholder(text string) *TernaryFilter { f.placeholder = text; return f }

// Nullable makes "Yes" filled and "No" blank (`whereNotNull` / `whereNull`).
func (f *TernaryFilter) Nullable() *TernaryFilter { f.nullable = true; return f }

// Boolean makes "Yes" true and "No" false (the default).
func (f *TernaryFilter) Boolean() *TernaryFilter { f.nullable = false; return f }

// Native uses the browser's select.
func (f *TernaryFilter) Native() *TernaryFilter { f.native = true; return f }

// Queries are what "Yes", "No" and "All" do to the query instead of the column check (nil
// for nothing).
func (f *TernaryFilter) Queries(trueQuery, falseQuery, blankQuery func(q *ListQuery)) *TernaryFilter {
	f.trueQuery, f.falseQuery, f.blankQuery = trueQuery, falseQuery, blankQuery
	if f.trueQuery == nil {
		f.trueQuery = func(*ListQuery) {}
	}
	if f.falseQuery == nil {
		f.falseQuery = func(*ListQuery) {}
	}
	return f
}

func (f *TernaryFilter) form(s *Scope, _ *columnContext) []Map {
	extra := Map{}
	putBool(extra, "native", f.native)
	options := []Map{{"value": "1", "label": translatePhrase(s, orDefault(f.trueLabel, filterTernaryTrue))}, {"value": "0", "label": translatePhrase(s, orDefault(f.falseLabel, filterTernaryFalse))}}
	return []Map{selectField(f.name, "value", translatePhrase(s, f.rawLabel()), options, translatePhrase(s, orDefault(f.placeholder, filterTernaryAll)), extra)}
}

func (f *TernaryFilter) isActive(state FilterState) bool {
	value, ok := state["value"]
	return ok && !isBlank(value) && isScalar(value)
}

func (f *TernaryFilter) applyInactive(q *ListQuery) {
	if f.blankQuery != nil {
		f.blankQuery(q)
	}
}

func (f *TernaryFilter) applyOwn(state FilterState, q *ListQuery) {
	on := validateBool(state["value"])
	if on && f.trueQuery != nil {
		f.trueQuery(q)
		return
	}
	if !on && f.falseQuery != nil {
		f.falseQuery(q)
		return
	}
	attribute := orDefault(f.attribute, f.name)
	switch {
	case f.nullable && on:
		q.Constraints = append(q.Constraints, IsNotNull(attribute))
	case f.nullable:
		q.Constraints = append(q.Constraints, IsNull(attribute))
	default:
		q.Constraints = append(q.Constraints, Equals(attribute, on))
	}
}

func (f *TernaryFilter) defaultIndicator(state FilterState, c *columnContext) string {
	s := c.translations()
	if validateBool(state["value"]) {
		return translatePhrase(s, f.rawLabel()) + ": " + translatePhrase(s, orDefault(f.trueLabel, filterTernaryTrue))
	}
	return translatePhrase(s, f.rawLabel()) + ": " + translatePhrase(s, orDefault(f.falseLabel, filterTernaryFalse))
}

// Filter is a filter with a checkbox (default), a toggle, or a form of its own; what it
// does to the query is given with Query. PHP: Tables\Filters\Filter.
type Filter struct {
	filterBase[*Filter]

	toggle     bool
	components []Component
}

// NewFilter returns a filter.
func NewFilter(name string) *Filter {
	f := &Filter{}
	f.filterBase = newFilterBase(f, name)
	return f
}

// FilterType is "Filter".
func (f *Filter) FilterType() string { return "Filter" }

// Toggle shows a toggle instead of a checkbox.
func (f *Filter) Toggle() *Filter { f.toggle = true; return f }

// Checkbox shows a checkbox (the default).
func (f *Filter) Checkbox() *Filter { f.toggle = false; return f }

// Form gives the filter a form of its own; its state is the fields' values, under the
// filter's name in the query string.
func (f *Filter) Form(components ...Component) *Filter { f.components = components; return f }

func (f *Filter) form(s *Scope, _ *columnContext) []Map {
	if f.components == nil {
		path := f.name + ".isActive"
		kind := "Checkbox"
		if f.toggle {
			kind = "Toggle"
		}
		return []Map{{"type": kind, "key": path, "label": translatePhrase(s, f.rawLabel()), "inline": true, "name": "isActive", "statePath": path}}
	}
	schemas := Schemas(f.components, s, "")
	for _, schema := range schemas {
		prefixPaths(schema, f.name)
	}
	return schemas
}

// prefixPaths prefixes every `statePath` and field `key` of a schema with the filter's
// name.
func prefixPaths(value any, prefix string) {
	switch v := value.(type) {
	case Map:
		if path, ok := v["statePath"].(string); ok {
			v["statePath"] = prefix + "." + path
			if key, ok := v["key"].(string); ok {
				v["key"] = prefix + "." + key
			}
		}
		for key, item := range v {
			if key != "statePath" && key != "key" {
				prefixPaths(item, prefix)
			}
		}
	case []Map:
		for _, item := range v {
			prefixPaths(item, prefix)
		}
	case []any:
		for _, item := range v {
			prefixPaths(item, prefix)
		}
	}
}

func (f *Filter) isActive(state FilterState) bool {
	if f.components == nil {
		return phpTruthy(state["isActive"])
	}
	return f.filterBase.isActive(state)
}

func (f *Filter) applyOwn(FilterState, *ListQuery) {}

func (f *Filter) completeState(state FilterState, s *Scope) FilterState {
	if f.components == nil {
		return state
	}
	complete := FilterState{}
	for _, field := range Fields(f.components, s) {
		name, _, _ := strings.Cut(field.StatePath(), ".")
		complete[name] = nil
	}
	for key, value := range state {
		complete[key] = value
	}
	return complete
}

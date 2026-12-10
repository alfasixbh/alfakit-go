package alfakit

import (
	"encoding/json"
	"strconv"
	"strings"
)

// RowLoop is where a row is on its page (PHP's `$rowLoop`).
type RowLoop struct {
	// Index is 0-based.
	Index int
	// Count is how many rows the page has.
	Count int
}

// Iteration is the 1-based position.
func (l RowLoop) Iteration() int { return l.Index + 1 }

// Remaining is how many rows follow.
func (l RowLoop) Remaining() int { return max(l.Count-l.Index-1, 0) }

// First reports whether the row is the page's first.
func (l RowLoop) First() bool { return l.Index == 0 }

// Last reports whether the row is the page's last.
func (l RowLoop) Last() bool { return l.Index+1 == l.Count }

// Cell is what a column's per-row callbacks receive: the record, the cell's state (one item
// of a list state for item formatting), the scope and the row's position.
type Cell struct {
	Record *Record
	State  any
	Scope  *Scope
	Row    RowLoop
}

// Text is the state as text.
func (c *Cell) Text() string { return phpString(c.State) }

// columnContext is what a table loads before rendering its columns and filters: the
// options of the relationships they show.
// translations is the scope whose translator default texts use (nil: English).
func (c *columnContext) translations() *Scope {
	if c == nil {
		return nil
	}
	return c.scope
}

type columnContext struct {
	relationOptions map[string][]Option
	// scope is the table's scope (its translator for default texts).
	scope *Scope
	// owner is the table's owner, whose update ability editable cells need (nil: allowed).
	owner *ActionOwner
}

// canUpdate reports whether the user may update the record, as the cell endpoint checks
// before saving an editable cell.
func (c *columnContext) canUpdate(r *Record) bool {
	if c == nil || c.owner == nil || r == nil {
		return true
	}
	scope := c.scope
	if scope != nil {
		scope = scope.WithRecord(r)
	}
	return c.owner.Allows(AbilityUpdate, scope)
}

// Column is a table column: its header schema and how it renders a record's cell. Every
// column type embeds columnBase, which gives it the shared builder methods (Label,
// Sortable, Searchable, Toggleable, URL, Tooltip, Summarize, …).
type Column interface {
	// Name is the attribute the column shows: `title`, `author.name` through a belongs-to
	// relationship, or `meta.color` inside a JSON column.
	Name() string
	// ColumnType is the contract's `type` ("TextColumn").
	ColumnType() string
	// LabelText is the heading.
	LabelText() string
	// IsSortable reports whether the list may be sorted by the column.
	IsSortable() bool
	// IsSearchable reports whether a search looks in the column.
	IsSearchable() bool
	// IsHidden reports whether the column is left out for the scope.
	IsHidden(s *Scope) bool

	shared() *columnShared
	schemaProps(c *columnContext) Map
	format(cell *Cell) any
	cellProps(cell *Cell, c *columnContext) Map
}

// columnShared is what every column shares.
type columnShared struct {
	name                   string
	label                  *string
	hidden                 Condition
	sortable               bool
	sortColumns            []string
	searchable             bool
	searchColumns          []string
	globalSearch           bool
	individualSearch       bool
	splitIndividualSearch  *bool
	toggleable             bool
	toggledHiddenByDefault bool
	alignment              string
	verticalAlignment      string
	width                  string
	noGrow                 bool
	wrapHeader             bool
	visibleFrom            string
	hiddenFrom             string
	headerTooltip          string
	extraHeaderAttributes  Map
	extraCellAttributes    []func(c *Cell) Map
	url                    func(c *Cell) string
	openURLInNewTab        bool
	action                 string
	tooltip                func(c *Cell) string
	disabledClick          func(c *Cell) bool
	getState               func(c *Cell) any
	defaultState           any
	summarizers            []*Summarizer
}

// columnBase gives a column type the shared builder methods; T is the column type (a
// pointer), set by its constructor, so calls chain:
//
//	alfakit.NewTextColumn("title").Sortable().Searchable().Badge()
type columnBase[T any] struct {
	self T
	columnShared
}

func newColumnBase[T any](self T, name string) columnBase[T] {
	return columnBase[T]{self: self, columnShared: columnShared{name: name, globalSearch: true}}
}

func (c *columnBase[T]) shared() *columnShared { return &c.columnShared }

func (c *columnBase[T]) schemaProps(*columnContext) Map { return nil }

func (c *columnBase[T]) format(cell *Cell) any { return cell.State }

func (c *columnBase[T]) cellProps(*Cell, *columnContext) Map { return nil }

// Name is the column's attribute.
func (c *columnBase[T]) Name() string { return c.name }

// IsSortable reports whether the column is sortable.
func (c *columnBase[T]) IsSortable() bool { return c.sortable }

// IsSearchable reports whether a search looks in the column.
func (c *columnBase[T]) IsSearchable() bool { return c.searchable }

// IsHidden reports whether the column is left out for the scope.
func (c *columnBase[T]) IsHidden(s *Scope) bool { return c.hidden.eval(s) }

// LabelText is the heading (default: made from the name, `author.name` → "Author").
func (c *columnBase[T]) LabelText() string {
	if c.label != nil {
		return *c.label
	}
	return LabelFromName(c.name, true)
}

// Label sets the heading.
func (c *columnBase[T]) Label(label string) T { c.label = &label; return c.self }

// Hidden leaves the column out (and out of the search).
func (c *columnBase[T]) Hidden() T { c.hidden = fixed(true); return c.self }

// HiddenWhen leaves the column out when the condition holds.
func (c *columnBase[T]) HiddenWhen(condition Condition) T { c.hidden = condition; return c.self }

// VisibleWhen shows the column only when the condition holds.
func (c *columnBase[T]) VisibleWhen(condition Condition) T {
	c.hidden = func(s *Scope) bool { return !condition(s) }
	return c.self
}

// Sortable lets the list be sorted by the column.
func (c *columnBase[T]) Sortable() T { c.sortable = true; return c.self }

// SortableBy sorts by these columns (in order) instead of the column's own.
func (c *columnBase[T]) SortableBy(columns ...string) T {
	c.sortable, c.sortColumns = true, columns
	return c.self
}

// Searchable makes the table's search box look in the column.
func (c *columnBase[T]) Searchable() T { c.searchable = true; return c.self }

// SearchableIn searches these columns (`slug`, `author.email`) instead of the column's own.
func (c *columnBase[T]) SearchableIn(columns ...string) T {
	c.searchable, c.searchColumns = true, columns
	return c.self
}

// SearchableIndividually gives the column a search field of its own (`columnSearch[name]`);
// global keeps it in the table's search box too. PHP: searchable(isIndividual: true).
func (c *columnBase[T]) SearchableIndividually(global bool) T {
	c.searchable, c.individualSearch, c.globalSearch = true, true, global
	return c.self
}

// SplitIndividualSearchTerms splits the column's own search into words, each of which must
// match (default: the table's setting).
func (c *columnBase[T]) SplitIndividualSearchTerms(split bool) T {
	c.splitIndividualSearch = &split
	return c.self
}

// Toggleable lets the column manager hide the column.
func (c *columnBase[T]) Toggleable() T { c.toggleable = true; return c.self }

// ToggledHiddenByDefault is toggleable and hidden until the user shows it.
func (c *columnBase[T]) ToggledHiddenByDefault() T {
	c.toggleable, c.toggledHiddenByDefault = true, true
	return c.self
}

// Alignment is `start`, `center`, `end` or `justify`.
func (c *columnBase[T]) Alignment(alignment string) T { c.alignment = alignment; return c.self }

// AlignStart aligns the cells to the start.
func (c *columnBase[T]) AlignStart() T { return c.Alignment("start") }

// AlignCenter centers the cells.
func (c *columnBase[T]) AlignCenter() T { return c.Alignment("center") }

// AlignEnd aligns the cells to the end.
func (c *columnBase[T]) AlignEnd() T { return c.Alignment("end") }

// VerticalAlignment is `start`, `center` (the default) or `end`.
func (c *columnBase[T]) VerticalAlignment(alignment string) T {
	c.verticalAlignment = alignment
	return c.self
}

// Width is a CSS width (`12rem`).
func (c *columnBase[T]) Width(width string) T { c.width = width; return c.self }

// Grow lets the column take the free width (default true).
func (c *columnBase[T]) Grow(grow bool) T { c.noGrow = !grow; return c.self }

// WrapHeader wraps a long heading.
func (c *columnBase[T]) WrapHeader() T { c.wrapHeader = true; return c.self }

// VisibleFrom shows the column from a breakpoint up (`sm`, `md`, `lg`, `xl`, `2xl`).
func (c *columnBase[T]) VisibleFrom(breakpoint string) T { c.visibleFrom = breakpoint; return c.self }

// HiddenFrom hides the column from a breakpoint up.
func (c *columnBase[T]) HiddenFrom(breakpoint string) T { c.hiddenFrom = breakpoint; return c.self }

// HeaderTooltip is shown over the heading.
func (c *columnBase[T]) HeaderTooltip(tooltip string) T { c.headerTooltip = tooltip; return c.self }

// ExtraHeaderAttributes are attributes of the header cell (`class` is merged by the
// renderer), merged with earlier ones.
func (c *columnBase[T]) ExtraHeaderAttributes(attributes Map) T {
	c.extraHeaderAttributes = merged(c.extraHeaderAttributes, attributes)
	return c.self
}

// ExtraCellAttributes are attributes of every cell, merged with earlier ones.
func (c *columnBase[T]) ExtraCellAttributes(attributes Map) T {
	c.extraCellAttributes = append(c.extraCellAttributes, func(*Cell) Map { return attributes })
	return c.self
}

// ExtraCellAttributesUsing are attributes per record, merged with earlier ones.
func (c *columnBase[T]) ExtraCellAttributesUsing(attributes func(c *Cell) Map) T {
	c.extraCellAttributes = append(c.extraCellAttributes, attributes)
	return c.self
}

// URL links every cell (unsafe URLs are dropped).
func (c *columnBase[T]) URL(url string) T {
	c.url = func(*Cell) string { return url }
	return c.self
}

// URLUsing links each cell to a URL per record ("" for none).
func (c *columnBase[T]) URLUsing(url func(c *Cell) string) T { c.url = url; return c.self }

// OpenURLInNewTab opens the cell's link in a new tab.
func (c *columnBase[T]) OpenURLInNewTab() T { c.openURLInNewTab = true; return c.self }

// Action makes clicking the cell run a record action of the table, by name.
func (c *columnBase[T]) Action(name string) T { c.action = name; return c.self }

// Tooltip is shown over every cell.
func (c *columnBase[T]) Tooltip(tooltip string) T {
	c.tooltip = func(*Cell) string { return tooltip }
	return c.self
}

// TooltipUsing is a tooltip per record ("" for none).
func (c *columnBase[T]) TooltipUsing(tooltip func(c *Cell) string) T {
	c.tooltip = tooltip
	return c.self
}

// DisabledClick drops every cell's URL and action.
func (c *columnBase[T]) DisabledClick() T {
	c.disabledClick = func(*Cell) bool { return true }
	return c.self
}

// DisabledClickWhen drops the cell's URL and action for the records the condition accepts.
func (c *columnBase[T]) DisabledClickWhen(condition func(c *Cell) bool) T {
	c.disabledClick = condition
	return c.self
}

// GetStateUsing computes the state instead of reading the attribute (c.State is nil).
func (c *columnBase[T]) GetStateUsing(state func(c *Cell) any) T { c.getState = state; return c.self }

// State is the same state for every record.
func (c *columnBase[T]) State(state any) T {
	c.getState = func(*Cell) any { return state }
	return c.self
}

// Default is the state when the attribute is blank.
func (c *columnBase[T]) Default(state any) T { c.defaultState = state; return c.self }

// Summarize adds summaries below the column (NewSum, NewAverage, NewCount, NewRange).
func (c *columnBase[T]) Summarize(summarizers ...*Summarizer) T {
	c.summarizers = append(c.summarizers, summarizers...)
	return c.self
}

// isGloballySearchable: the table's search box looks in the column.
func (c *columnShared) isGloballySearchable() bool { return c.searchable && c.globalSearch }

// isIndividuallySearchable: the column has a search field of its own.
func (c *columnShared) isIndividuallySearchable() bool { return c.searchable && c.individualSearch }

func (c *columnShared) sortColumnsOrOwn() []string {
	if len(c.sortColumns) > 0 {
		return c.sortColumns
	}
	return []string{c.name}
}

func (c *columnShared) searchColumnsOrOwn() []string {
	if len(c.searchColumns) > 0 {
		return c.searchColumns
	}
	return []string{c.name}
}

// relationships are the relationships the column reads (`author` for `author.name`).
func (c *columnShared) relationships() []string {
	var relations []string
	paths := append(append([]string{c.name}, c.sortColumns...), c.searchColumns...)
	for _, path := range paths {
		if i := strings.LastIndexByte(path, '.'); i > 0 {
			relations = append(relations, path[:i])
		}
	}
	return relations
}

// columnState is the raw state of a record's cell: GetStateUsing, the attribute, then the
// default when blank.
func columnState(column Column, r *Record, s *Scope, row RowLoop) any {
	shared := column.shared()
	var state any
	if shared.getState != nil {
		state = shared.getState(&Cell{Record: r, Scope: s, Row: row})
	} else {
		state = attributeState(r, shared.name)
	}
	if isBlank(state) && shared.defaultState != nil {
		return shared.defaultState
	}
	return state
}

// recordState is a record's value at a path: `title`, `author.name` (a loaded
// relationship) or `meta.color` (inside a JSON column, decoded when still text).
func attributeState(r *Record, path string) any {
	if r == nil {
		return nil
	}
	if value, ok := lookup(r.Attributes, path); ok {
		return value
	}
	parts := strings.Split(path, ".")
	current, ok := r.Attributes[parts[0]]
	if !ok {
		return nil
	}
	if text, isText := current.(string); isText {
		var decoded any
		if json.Unmarshal([]byte(text), &decoded) != nil {
			return nil
		}
		current = decoded
	}
	for _, part := range parts[1:] {
		switch node := current.(type) {
		case map[string]any:
			current = node[part]
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(node) {
				return nil
			}
			current = node[index]
		default:
			return nil
		}
	}
	return current
}

// columnSchema is the column in the header (`ColumnSchema`).
func columnSchema(column Column, c *columnContext) Map {
	shared := column.shared()
	m := Map{"type": column.ColumnType(), "name": shared.name, "label": column.LabelText()}
	putBool(m, "sortable", shared.sortable)
	putBool(m, "searchable", shared.isIndividuallySearchable())
	putBool(m, "toggleable", shared.toggleable)
	putBool(m, "toggledHiddenByDefault", shared.toggleable && shared.toggledHiddenByDefault)
	putString(m, "alignment", shared.alignment)
	putString(m, "verticalAlignment", shared.verticalAlignment)
	putString(m, "headerTooltip", shared.headerTooltip)
	putString(m, "width", shared.width)
	if shared.noGrow {
		m["grow"] = false
	}
	putBool(m, "wrapHeader", shared.wrapHeader)
	putString(m, "visibleFrom", breakpoint(shared.visibleFrom))
	putString(m, "hiddenFrom", breakpoint(shared.hiddenFrom))
	if len(shared.extraHeaderAttributes) > 0 {
		m["extraHeaderAttributes"] = shared.extraHeaderAttributes
	}
	for key, value := range column.schemaProps(c) {
		putValue(m, key, value)
	}
	return m
}

// columnCell is a record's cell (`{state, url?, tooltip?, …}`); a cell with nothing in it
// is `[]`, as PHP sends an empty array.
func columnCell(column Column, r *Record, s *Scope, row RowLoop, c *columnContext) any {
	shared := column.shared()
	cell := &Cell{Record: r, State: columnState(column, r, s, row), Scope: s, Row: row}
	disabledClick := shared.disabledClick != nil && shared.disabledClick(cell)
	m := Map{}
	putValue(m, "state", column.format(cell))
	if !disabledClick {
		if shared.url != nil {
			putString(m, "url", safeURL(shared.url(cell)))
		}
		putBool(m, "openUrlInNewTab", shared.openURLInNewTab)
		putString(m, "action", shared.action)
	}
	putBool(m, "disabledClick", disabledClick)
	if shared.tooltip != nil {
		putString(m, "tooltip", shared.tooltip(cell))
	}
	if attributes := mergedCellAttributes(shared.extraCellAttributes, cell); len(attributes) > 0 {
		m["extraAttributes"] = attributes
	}
	for key, value := range column.cellProps(cell, c) {
		putValue(m, key, value)
	}
	// An editable cell of a record the user may not update is disabled, as PHP's
	// isDisabledForRecord(): the endpoint refuses the edit, so the control does not look
	// editable.
	if _, editable := column.(editableColumn); editable && !c.canUpdate(r) {
		m["disabled"] = true
	}
	if len(m) == 0 {
		return []any{}
	}
	return m
}

func breakpoint(name string) string {
	switch name {
	case "sm", "md", "lg", "xl", "2xl":
		return name
	}
	return ""
}

// optionalString returns nil for "", so a putValue leaves the key out.
func optionalString(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// mergedCellAttributes are a cell's extra attributes, later ones over earlier ones with
// `class` joined.
func mergedCellAttributes(extras []func(c *Cell) Map, cell *Cell) Map {
	attributes := Map{}
	for _, extra := range extras {
		attributes = merged(attributes, extra(cell))
	}
	return attributes
}

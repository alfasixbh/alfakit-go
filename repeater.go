package alfakit

import (
	"encoding/json"
	"strconv"
	"strings"

	"go.laravel.com/validation/rule"
)

// Repeater (a list of items, each the same fields) and Builder (a list of typed blocks,
// `{type, data}`), stored as JSON.
//
// Item fields are defined once with paths relative to the item (`name`); each item renders
// them with absolute paths (`items.0.name`) and the template with `items.__INDEX__.name`.
// Inside an item the scope's state is the item's state, so code reads sibling values by
// their relative path (`s.Get("type")`), like PHP's `$get` in an item. Adding, deleting,
// moving and cloning items happens in the browser.

// templateIndex stands for the index in a list's item template.
const templateIndex = "__INDEX__"

// addToLabel is the default add button label ("Add to items"): key is `forms.repeater.add`
// or `forms.builder.add`.
func addToLabel(s *Scope, key, label string) string {
	t := translatorOf(s)
	return t.T(key, "label", forSentence(label, t.Locale()))
}

// prefixPaths makes the state paths (and the keys equal to them) of rendered components
// absolute.
func prefixItemPaths(value any, prefix string) {
	switch node := value.(type) {
	case Map:
		if path, ok := node["statePath"].(string); ok {
			absolute := prefix + "." + path
			if node["key"] == path {
				node["key"] = absolute
			}
			node["statePath"] = absolute
		}
		for _, child := range node {
			prefixItemPaths(child, prefix)
		}
	case []Map:
		for _, item := range node {
			prefixItemPaths(item, prefix)
		}
	case []any:
		for _, item := range node {
			prefixItemPaths(item, prefix)
		}
	}
}

// itemsOf reads a list state: a list, a map's values, or its JSON.
func itemsOf(value any) []any {
	switch v := value.(type) {
	case []any:
		return v
	case map[string]any:
		items := make([]any, 0, len(v))
		for _, item := range v {
			items = append(items, item)
		}
		return items
	case string, []byte:
		text, _ := textOf(v)
		var decoded any
		if json.Unmarshal([]byte(text), &decoded) == nil {
			switch decoded.(type) {
			case []any, map[string]any:
				return itemsOf(decoded)
			}
		}
	}
	return []any{}
}

func asState(value any) map[string]any {
	if m, ok := value.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func repeaterItemScope(s *Scope, item any) *Scope { return s.WithState(asState(item)) }

func renderItem(components []Component, s *Scope, prefix string) []Map {
	schemas := Schemas(components, s, "")
	prefixItemPaths(schemas, prefix)
	return schemas
}

func templateState(components []Component, s *Scope) map[string]any {
	empty := s.WithState(map[string]any{})
	state := map[string]any{}
	for _, field := range Fields(components, empty) {
		setPath(state, field.StatePath(), field.DefaultState(empty))
	}
	return state
}

func hydrateItem(components []Component, s *Scope, data any) map[string]any {
	record := NewRecord(nil, asState(data))
	scope := repeaterItemScope(s, data)
	state := map[string]any{}
	for _, field := range Fields(components, scope) {
		setPath(state, field.StatePath(), hydrateField(field, record, scope))
	}
	return state
}

func dehydrateItem(components []Component, s *Scope, data any) map[string]any {
	scope := repeaterItemScope(s, data)
	saved := map[string]any{}
	for _, field := range Fields(components, scope) {
		if value, keep := dehydrateField(field, asState(data), scope); keep {
			setPath(saved, field.StatePath(), value)
		}
	}
	return saved
}

func itemRules(components []Component, s *Scope, data any, prefix string, into *FieldRules) {
	scope := repeaterItemScope(s, data)
	for _, field := range Fields(components, scope) {
		if !isDisabled(field, scope) {
			into.Nest(prefix+"."+field.StatePath(), field.Rules(scope))
		}
	}
}

// findItemField is the item field at path (`items.0.name`) of a list at list, with the
// item's scope and the item's state path (`items.0`, or `content.0.data` with a data
// segment); nested lists are searched through their own itemField.
func findItemField(components []Component, state map[string]any, s *Scope, path, list, dataSegment string) (Field, *Scope, string) {
	rest, ok := strings.CutPrefix(path, list+".")
	if !ok {
		return nil, nil, ""
	}
	index, relative, ok := strings.Cut(rest, ".")
	if !ok {
		return nil, nil, ""
	}
	container := list + "." + index
	if dataSegment != "" {
		if relative, ok = strings.CutPrefix(relative, dataSegment+"."); !ok {
			return nil, nil, ""
		}
		container += "." + dataSegment
	}
	item, _ := lookup(state, container)
	scope := repeaterItemScope(s, item)
	var target Field
	for _, field := range Fields(components, scope) {
		if field.StatePath() == relative || (target == nil && strings.HasPrefix(relative, field.StatePath()+".")) {
			target = field
		}
	}
	return target, scope, container
}

// itemStateUpdated runs the afterStateUpdated callbacks of the item field at u.Path, with
// paths relative to the item.
func itemStateUpdated(components []Component, u *StateUpdate, list, dataSegment string) {
	target, scope, container := findItemField(components, u.state, u.Scope, u.Path, list, dataSegment)
	if base, ok := target.(fieldState); ok {
		previous, previousScope := u.container, u.Scope
		u.container, u.Scope = container, scope
		base.afterStateUpdated(u)
		u.container, u.Scope = previous, previousScope
	}
}

// itemFielder is a field holding item fields (Repeater, Builder): itemField finds the one
// at an absolute path, with its item's scope and the path relative to the item.
type itemFielder interface {
	itemField(path string, s *Scope) (Field, *Scope, string)
}

// ItemFieldAt is the field at path inside list items (`items.0.category_id`), with the
// item's scope and the path relative to the item; nil when there is none.
func ItemFieldAt(holder Field, path string, s *Scope) (Field, *Scope, string) {
	for {
		lists, ok := holder.(itemFielder)
		if !ok {
			return nil, nil, ""
		}
		field, scope, relative := lists.itemField(path, s)
		if field == nil || field.StatePath() == relative {
			return field, scope, relative
		}
		holder, path, s = field, relative, scope
	}
}

// listOptions are the item controls a Repeater and a Builder share.
type listOptions struct {
	minItems           *int
	maxItems           *int
	addable            bool
	deletable          bool
	reorderable        bool
	withButtons        bool
	withDragAndDrop    bool
	cloneable          bool
	collapsible        bool
	collapsed          bool
	addActionLabel     string
	addActionAlignment string
	itemNumbers        bool
	defaultItems       int
	virtualizeAt       int
	virtualizeSize     *int
}

func newListOptions(defaultItems int) listOptions {
	return listOptions{addable: true, deletable: true, reorderable: true, withButtons: true, withDragAndDrop: true, defaultItems: defaultItems, virtualizeAt: 50}
}

func (l *listOptions) controls(s *Scope, addKey, label string, m Map) {
	putInt(m, "minItems", l.minItems)
	putInt(m, "maxItems", l.maxItems)
	m["addable"] = l.addable
	m["deletable"] = l.deletable
	m["reorderable"] = l.reorderable
	if !l.withButtons {
		m["reorderableWithButtons"] = false
	}
	if !l.withDragAndDrop {
		m["reorderableWithDragAndDrop"] = false
	}
	putBool(m, "cloneable", l.cloneable)
	putBool(m, "collapsible", l.collapsible)
	putBool(m, "collapsed", l.collapsed)
	if l.addActionLabel != "" {
		m["addActionLabel"] = l.addActionLabel
	} else {
		m["addActionLabel"] = addToLabel(s, addKey, label)
	}
	putString(m, "addActionAlignment", l.addActionAlignment)
	putBool(m, "itemNumbers", l.itemNumbers)
}

func (l *listOptions) virtualize() Map {
	m := Map{"threshold": l.virtualizeAt}
	putInt(m, "estimateSize", l.virtualizeSize)
	return m
}

func (l *listOptions) listRules() []Rule {
	rules := []Rule{NewRule("array", isArray)}
	if l.minItems != nil {
		rules = append(rules, NewRule("min:"+strconv.Itoa(*l.minItems), rule.Min(*l.minItems)))
	}
	if l.maxItems != nil {
		rules = append(rules, NewRule("max:"+strconv.Itoa(*l.maxItems), rule.Max(*l.maxItems)))
	}
	return rules
}

// listMethods are the item control builders of a Repeater and a Builder.
type listMethods[T any] struct {
	listSelf T
	list     listOptions
}

// MinItems is the fewest items accepted.
func (l *listMethods[T]) MinItems(count int) T { l.list.minItems = &count; return l.listSelf }

// MaxItems is the most items accepted.
func (l *listMethods[T]) MaxItems(count int) T { l.list.maxItems = &count; return l.listSelf }

// Addable(false) hides the add button.
func (l *listMethods[T]) Addable(addable bool) T { l.list.addable = addable; return l.listSelf }

// Deletable(false) hides the delete buttons.
func (l *listMethods[T]) Deletable(deletable bool) T { l.list.deletable = deletable; return l.listSelf }

// Reorderable(false) stops the user reordering items.
func (l *listMethods[T]) Reorderable(reorderable bool) T {
	l.list.reorderable = reorderable
	return l.listSelf
}

// ReorderableWithButtons shows move up / move down buttons.
func (l *listMethods[T]) ReorderableWithButtons() T {
	l.list.withButtons, l.list.reorderable = true, true
	return l.listSelf
}

// ReorderableWithDragAndDrop(false) turns off dragging items.
func (l *listMethods[T]) ReorderableWithDragAndDrop(drag bool) T {
	l.list.withDragAndDrop = drag
	return l.listSelf
}

// Cloneable shows a clone button on items.
func (l *listMethods[T]) Cloneable() T { l.list.cloneable = true; return l.listSelf }

// Collapsible lets the user collapse items.
func (l *listMethods[T]) Collapsible() T { l.list.collapsible = true; return l.listSelf }

// Collapsed starts with the items collapsed.
func (l *listMethods[T]) Collapsed() T {
	l.list.collapsible, l.list.collapsed = true, true
	return l.listSelf
}

// AddActionLabel is the add button's label (default "Add to <label>").
func (l *listMethods[T]) AddActionLabel(label string) T {
	l.list.addActionLabel = label
	return l.listSelf
}

// AddActionAlignment is the add button's alignment (`start`, `center`, `end`).
func (l *listMethods[T]) AddActionAlignment(alignment string) T {
	l.list.addActionAlignment = alignment
	return l.listSelf
}

// ItemNumbers numbers the items.
func (l *listMethods[T]) ItemNumbers() T { l.list.itemNumbers = true; return l.listSelf }

// DefaultItems is how many empty items a new record's form starts with.
func (l *listMethods[T]) DefaultItems(count int) T { l.list.defaultItems = count; return l.listSelf }

// VirtualizeThreshold renders only the visible items from this many items on (default 50).
func (l *listMethods[T]) VirtualizeThreshold(count int) T {
	l.list.virtualizeAt = count
	return l.listSelf
}

// VirtualizeEstimateSize is an item's estimated height in pixels when virtualised.
func (l *listMethods[T]) VirtualizeEstimateSize(pixels int) T {
	l.list.virtualizeSize = &pixels
	return l.listSelf
}

// TableColumn is a column of a Repeater or a RepeatableEntry shown as a table (PHP
// Repeater\TableColumn; the infolist's TableColumn extends it).
type TableColumn struct {
	label       string
	hiddenLabel bool
	required    *bool
	width       string
	alignment   string
	wrapHeader  bool
}

// NewTableColumn returns a table column with a heading.
func NewTableColumn(label string) *TableColumn { return &TableColumn{label: label} }

// MarkAsRequired shows the column's asterisk.
func (c *TableColumn) MarkAsRequired() *TableColumn {
	required := true
	c.required = &required
	return c
}

// Width is the column's CSS width (`60%`).
func (c *TableColumn) Width(width string) *TableColumn { c.width = width; return c }

// Alignment is `start`, `center` or `end`.
func (c *TableColumn) Alignment(alignment string) *TableColumn { c.alignment = alignment; return c }

// HiddenHeaderLabel hides the heading.
func (c *TableColumn) HiddenHeaderLabel() *TableColumn { c.hiddenLabel = true; return c }

// WrapHeader lets the heading wrap.
func (c *TableColumn) WrapHeader() *TableColumn { c.wrapHeader = true; return c }

func (c *TableColumn) schema(name string, required bool) Map {
	m := Map{"label": c.label}
	putString(m, "name", name)
	putBool(m, "hiddenLabel", c.hiddenLabel)
	if c.required != nil {
		required = *c.required
	}
	putBool(m, "required", required)
	putString(m, "width", c.width)
	putString(m, "alignment", c.alignment)
	putBool(m, "wrapHeader", c.wrapHeader)
	return m
}

// Repeater is a list of items, each the same fields, stored as a JSON list.
// PHP: Forms\Components\Repeater.
type Repeater struct {
	fieldBase[*Repeater]
	listMethods[*Repeater]

	components []Component
	columns    any
	simple     bool
	grid       any
	table      []*TableColumn
	compact    bool
	itemLabel  func(state map[string]any, index int) string
}

// NewRepeater returns a repeater for a state path.
func NewRepeater(name string) *Repeater {
	f := &Repeater{}
	f.fieldBase = newChoiceBase(f, name)
	f.listSelf = f
	f.list = newListOptions(1)
	return f
}

// ComponentType is "Repeater".
func (f *Repeater) ComponentType() string { return "Repeater" }

// Schema are each item's fields, with paths relative to the item.
func (f *Repeater) Schema(components ...Component) *Repeater { f.components = components; return f }

// Simple is a list of single values edited with one field (the state is the list of values).
func (f *Repeater) Simple(field Field) *Repeater {
	f.components, f.simple = []Component{field}, true
	return f
}

// Columns is how many grid columns an item's fields share.
func (f *Repeater) Columns(columns any) *Repeater { f.columns = columns; return f }

// Grid lays the items out in a grid of columns (from `lg` up, or a map).
func (f *Repeater) Grid(columns any) *Repeater {
	if n, ok := columns.(int); ok {
		columns = Columns{"default": 1, "lg": n}
	}
	f.grid = columns
	return f
}

// Table shows the items as table rows, with a column per field.
func (f *Repeater) Table(columns ...*TableColumn) *Repeater { f.table = columns; return f }

// Compact tightens a table layout.
func (f *Repeater) Compact() *Repeater { f.compact = true; return f }

// ItemLabel names each item from its state ("" for none).
func (f *Repeater) ItemLabel(label func(state map[string]any, index int) string) *Repeater {
	f.itemLabel = label
	return f
}

func (f *Repeater) simpleName(s *Scope) string {
	if !f.simple {
		return ""
	}
	if fields := Fields(f.components, s); len(fields) > 0 {
		return fields[0].StatePath()
	}
	return ""
}

// wrap turns a simple repeater's value into an item.
func (f *Repeater) wrap(name string, item any) any {
	if name == "" {
		return item
	}
	if m, ok := item.(map[string]any); ok {
		if _, has := m[name]; has {
			return m
		}
	}
	return map[string]any{name: item}
}

func (f *Repeater) items(s *Scope) []any {
	name := f.simpleName(s)
	items := itemsOf(s.Get(f.StatePath()))
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = f.wrap(name, item)
	}
	return out
}

// ToSchema is the repeater in the schema contract: its items, the template of a new item
// and the controls.
func (f *Repeater) ToSchema(c *SchemaContext) Map {
	s := c.Scope
	path := f.StatePath()
	m := f.baseSchema("Repeater", s)
	items := []Map{}
	for i, item := range f.items(s) {
		var label any
		if f.itemLabel != nil {
			if text := f.itemLabel(asState(item), i); text != "" {
				label = text
			}
		}
		index := strconv.Itoa(i)
		items = append(items, Map{"key": index, "label": label, "schema": renderItem(f.components, repeaterItemScope(s, item), path+"."+index)})
	}
	empty := s.WithState(map[string]any{})
	m["columns"] = columnsOf(f.columns, Columns{"default": 1, "lg": 2})
	m["items"] = items
	m["template"] = renderItem(f.components, empty, path+"."+templateIndex)
	m["templateState"] = mapOrEmptyList(templateState(f.components, s))
	putBool(m, "simple", f.simple)
	f.list.controls(s, "forms.repeater.add", f.labelIn(s), m)
	putValue(m, "grid", f.grid)
	if !f.simple && len(f.table) > 0 {
		fields := Fields(f.components, empty)
		columns := []Map{}
		for i, column := range f.table {
			name, required := "", false
			if i < len(fields) {
				name, required = fields[i].StatePath(), fields[i].Rules(empty).Required
			}
			columns = append(columns, column.schema(name, required))
		}
		m["table"] = columns
		putBool(m, "compact", f.compact)
	}
	m["virtualize"] = f.list.virtualize()
	return m
}

// DefaultState is the default, or DefaultItems empty items (one by default).
func (f *Repeater) DefaultState(s *Scope) any {
	if f.hasDefault {
		return f.defaultValue
	}
	items := make([]any, f.list.defaultItems)
	for i := range items {
		items[i] = templateState(f.components, s)
	}
	return items
}

// Hydrate reads the stored list (or its JSON), each item through its fields.
func (f *Repeater) Hydrate(r *Record, s *Scope) any {
	name := f.simpleName(s)
	items := []any{}
	for _, item := range itemsOf(r.Get(f.StatePath())) {
		items = append(items, hydrateItem(f.components, s, f.wrap(name, item)))
	}
	return items
}

// Dehydrate saves each item through its fields (a simple repeater saves the values).
func (f *Repeater) Dehydrate(value any, s *Scope) (any, bool) {
	name := f.simpleName(s)
	items := []any{}
	for _, item := range itemsOf(value) {
		saved := dehydrateItem(f.components, s, f.wrap(name, item))
		if name != "" {
			items = append(items, saved[name])
		} else {
			items = append(items, saved)
		}
	}
	return items, f.keep(s)
}

// Rules are `array` with the item counts, and each item's fields' rules under its index.
func (f *Repeater) Rules(s *Scope) FieldRules {
	rules := f.baseRules(s, f.list.listRules()...)
	for i, item := range f.items(s) {
		itemRules(f.components, s, item, strconv.Itoa(i), &rules)
	}
	return rules
}

// normalize turns each item's typed numbers into numbers before validation.
func (f *Repeater) normalize(value any) any {
	items, ok := value.([]any)
	if !ok {
		return value
	}
	for _, item := range items {
		normalizeItem(f.components, item)
	}
	return value
}

func normalizeItem(components []Component, item any) {
	state, ok := item.(map[string]any)
	if !ok {
		return
	}
	for _, field := range Fields(components, (&Scope{}).WithState(state)) {
		if n, ok := field.(normalizer); ok {
			if value, present := lookup(state, field.StatePath()); present {
				setPath(state, field.StatePath(), n.normalize(value))
			}
		}
	}
}

func (f *Repeater) itemField(path string, s *Scope) (Field, *Scope, string) {
	field, scope, container := findItemField(f.components, s.State, s, path, f.StatePath(), "")
	return field, scope, strings.TrimPrefix(path, container+".")
}

func (f *Repeater) afterStateUpdated(u *StateUpdate) {
	if u.Path == f.StatePath() {
		f.fieldBase.afterStateUpdated(u)
		return
	}
	itemStateUpdated(f.components, u, f.StatePath(), "")
}

// Block is a kind of item of a Builder: its fields and how it is shown.
// PHP: Forms\Components\Builder\Block.
type Block struct {
	name             string
	label            string
	icon             string
	description      string
	group            string
	columns          any
	maxItems         *int
	previewComponent string
	components       []Component
	labelUsing       func(state map[string]any, index int) string
	translateLabel   bool
	summary          func(state map[string]any, index int) string
	preview          func(state map[string]any, index int) string
}

// NewBlock returns a block type by name.
func NewBlock(name string) *Block { return &Block{name: name} }

// Schema are the block's fields, with paths relative to its data.
func (b *Block) Schema(components ...Component) *Block { b.components = components; return b }

// Label names the block (default: made from the name).
func (b *Block) Label(label string) *Block { b.label = label; return b }

// LabelUsing names each item of this block from its data.
func (b *Block) LabelUsing(label func(state map[string]any, index int) string) *Block {
	b.labelUsing = label
	return b
}

// TranslateLabel looks the block's label (and LabelUsing's) up in the app's strings in the
// request's language, as PHP's `translateLabel()` on a block.
func (b *Block) TranslateLabel() *Block { b.translateLabel = true; return b }

// Icon is the block's icon in the picker and its items.
func (b *Block) Icon(icon string) *Block { b.icon = icon; return b }

// Description is shown in the block picker.
func (b *Block) Description(description string) *Block { b.description = description; return b }

// Group puts the block in a group of the picker.
func (b *Block) Group(group string) *Block { b.group = group; return b }

// Columns is how many grid columns the block's fields share.
func (b *Block) Columns(columns any) *Block { b.columns = columns; return b }

// MaxItems is the most items of this block a builder accepts.
func (b *Block) MaxItems(count int) *Block { b.maxItems = &count; return b }

// Summary is shown on collapsed items, from the item's data.
func (b *Block) Summary(summary func(state map[string]any, index int) string) *Block {
	b.summary = summary
	return b
}

// Preview is the HTML preview of an item (with the builder's BlockPreviews), from its data.
// The HTML is sent as it is: escape the data it contains.
func (b *Block) Preview(preview func(state map[string]any, index int) string) *Block {
	b.preview = preview
	return b
}

// PreviewComponent names a frontend component that previews the block's items.
func (b *Block) PreviewComponent(component string) *Block { b.previewComponent = component; return b }

func (b *Block) labelText() string {
	if b.label != "" {
		return b.label
	}
	return LabelFromName(b.name, false)
}

// itemLabel is the label of an item with its data (nil and -1 for the block itself), in the
// scope's language with TranslateLabel (PHP Block::getItemLabel).
func (b *Block) itemLabel(s *Scope, data map[string]any, index int) string {
	label := b.labelText()
	if b.labelUsing != nil {
		label = b.labelUsing(data, index)
	}
	return translateLabel(s, b.translateLabel, label)
}

func (b *Block) iconValue() any {
	if b.icon == "" {
		return nil
	}
	return ResolveIcon(b.icon)
}

func (b *Block) blockColumns() any {
	switch v := b.columns.(type) {
	case nil:
		return Columns{"default": 1}
	case int:
		return Columns{"default": 1, "lg": v}
	}
	return b.columns
}

// Builder is a list of typed blocks (`{type, data}`), stored as a JSON list.
// PHP: Forms\Components\Builder.
type Builder struct {
	fieldBase[*Builder]
	listMethods[*Builder]

	blocks              []*Block
	columns             any
	blockNumbers        bool
	blockIcons          bool
	blockLabels         bool
	blockActionsMenu    bool
	blockPickerColumns  any
	blockPickerWidth    string
	searchable          bool
	searchDebounce      *int
	searchPrompt        string
	noSearchResults     string
	blockPreviews       bool
	interactivePreviews bool
}

// NewBuilder returns a builder for a state path.
func NewBuilder(name string) *Builder {
	f := &Builder{blockNumbers: true, blockLabels: true}
	f.fieldBase = newChoiceBase(f, name)
	f.listSelf = f
	f.list = newListOptions(0)
	return f
}

// ComponentType is "Builder".
func (f *Builder) ComponentType() string { return "Builder" }

// Blocks are the kinds of item.
func (f *Builder) Blocks(blocks ...*Block) *Builder { f.blocks = blocks; return f }

// Columns is how many grid columns the builder's items share.
func (f *Builder) Columns(columns any) *Builder { f.columns = columns; return f }

// BlockNumbers(false) hides the items' numbers.
func (f *Builder) BlockNumbers(shown bool) *Builder { f.blockNumbers = shown; return f }

// BlockIcons shows the blocks' icons on their items.
func (f *Builder) BlockIcons() *Builder { f.blockIcons = true; return f }

// BlockLabels(false) hides the items' labels.
func (f *Builder) BlockLabels(shown bool) *Builder { f.blockLabels = shown; return f }

// BlockActionsMenu puts the item actions in a menu.
func (f *Builder) BlockActionsMenu() *Builder { f.blockActionsMenu = true; return f }

// BlockPickerColumns lays the block picker out in columns (from `sm` up, or a map).
func (f *Builder) BlockPickerColumns(columns any) *Builder {
	if n, ok := columns.(int); ok {
		columns = Columns{"default": 1, "sm": n}
	}
	f.blockPickerColumns = columns
	return f
}

// BlockPickerWidth is the picker's width (`sm`, `md`, `lg`…).
func (f *Builder) BlockPickerWidth(width string) *Builder { f.blockPickerWidth = width; return f }

// Searchable shows a search box in the block picker.
func (f *Builder) Searchable() *Builder { f.searchable = true; return f }

// BlockSearchDebounce is how long the picker waits after typing, in milliseconds.
func (f *Builder) BlockSearchDebounce(milliseconds int) *Builder {
	f.searchDebounce = &milliseconds
	return f
}

// SearchPrompt is the picker search box's placeholder.
func (f *Builder) SearchPrompt(prompt string) *Builder { f.searchPrompt = prompt; return f }

// NoSearchResultsMessage is shown when the picker search finds nothing.
func (f *Builder) NoSearchResultsMessage(message string) *Builder {
	f.noSearchResults = message
	return f
}

// BlockPreviews shows items as previews (Block.Preview or PreviewComponent); interactive
// previews open the item's form on click.
func (f *Builder) BlockPreviews(interactive bool) *Builder {
	f.blockPreviews, f.interactivePreviews = true, interactive
	return f
}

func (f *Builder) block(name any) *Block {
	for _, block := range f.blocks {
		if block.name == name {
			return block
		}
	}
	return nil
}

// ToSchema is the builder in the schema contract: its items, the blocks and the controls.
func (f *Builder) ToSchema(c *SchemaContext) Map {
	s := c.Scope
	path := f.StatePath()
	m := f.baseSchema("Builder", s)
	items := []Map{}
	for i, value := range itemsOf(s.Get(path)) {
		item := asState(value)
		block := f.block(item["type"])
		if block == nil {
			continue
		}
		data := asState(item["data"])
		label := block.itemLabel(s, data, i)
		index := strconv.Itoa(i)
		entry := Map{"key": index, "type": block.name, "label": label, "icon": block.iconValue(), "columns": block.blockColumns(),
			"schema": renderItem(block.components, repeaterItemScope(s, data), path+"."+index+".data")}
		if block.summary != nil {
			putString(entry, "summary", block.summary(data, i))
		}
		if f.blockPreviews {
			if block.preview != nil {
				putString(entry, "preview", block.preview(data, i))
			}
			putString(entry, "previewComponent", block.previewComponent)
		}
		items = append(items, entry)
	}
	empty := s.WithState(map[string]any{})
	blocks := []Map{}
	for _, block := range f.blocks {
		entry := Map{"name": block.name, "label": block.itemLabel(s, nil, -1), "icon": block.iconValue(), "columns": block.blockColumns(),
			"schema": renderItem(block.components, empty, path+"."+templateIndex+".data"),
			"state":  Map{"type": block.name, "data": mapOrEmptyList(templateState(block.components, s))}}
		putString(entry, "description", block.description)
		putString(entry, "group", block.group)
		putInt(entry, "maxItems", block.maxItems)
		if f.blockPreviews {
			putString(entry, "previewComponent", block.previewComponent)
		}
		putBool(entry, "summary", block.summary != nil)
		blocks = append(blocks, entry)
	}
	m["columns"] = columnsOf(f.columns, Columns{"default": 1, "lg": 2})
	m["items"] = items
	m["blocks"] = blocks
	putValue(m, "blockPickerColumns", f.blockPickerColumns)
	putString(m, "blockPickerWidth", f.blockPickerWidth)
	if f.searchable {
		m["blockSearch"] = true
		putInt(m, "blockSearchDebounce", f.searchDebounce)
		putString(m, "blockSearchPrompt", f.searchPrompt)
		putString(m, "blockNoSearchResultsMessage", f.noSearchResults)
	}
	m["blockNumbers"] = f.blockNumbers
	putBool(m, "blockIcons", f.blockIcons)
	m["blockLabels"] = f.blockLabels
	putBool(m, "blockActionsMenu", f.blockActionsMenu)
	putBool(m, "blockPreviews", f.blockPreviews)
	putBool(m, "interactivePreviews", f.blockPreviews && f.interactivePreviews)
	f.list.controls(s, "forms.builder.add", f.labelIn(s), m)
	m["virtualize"] = f.list.virtualize()
	return m
}

// DefaultState is the default, or no items.
func (f *Builder) DefaultState(*Scope) any { return f.baseDefault([]any{}) }

// Hydrate reads the stored items (or their JSON), each through its block's fields.
func (f *Builder) Hydrate(r *Record, s *Scope) any {
	items := []any{}
	for _, value := range itemsOf(r.Get(f.StatePath())) {
		item := asState(value)
		if block := f.block(item["type"]); block != nil {
			items = append(items, map[string]any{"type": block.name, "data": hydrateItem(block.components, s, item["data"])})
		}
	}
	return items
}

// Dehydrate saves each item through its block's fields; unknown blocks are dropped.
func (f *Builder) Dehydrate(value any, s *Scope) (any, bool) {
	items := []any{}
	for _, value := range itemsOf(value) {
		item := asState(value)
		if block := f.block(item["type"]); block != nil {
			items = append(items, map[string]any{"type": block.name, "data": dehydrateItem(block.components, s, item["data"])})
		}
	}
	return items, f.keep(s)
}

// Rules are `array` with the item counts and the blocks' limits, and for each item its
// type, its data and its block's fields' rules.
func (f *Builder) Rules(s *Scope) FieldRules {
	own := f.list.listRules()
	var names []string
	limits := map[string]int{}
	for _, block := range f.blocks {
		names = append(names, block.name)
		if block.maxItems != nil {
			limits[block.name] = *block.maxItems
		}
	}
	if len(limits) > 0 {
		own = append(own, Rule{Check: blockLimits(f.blocks, s)})
	}
	rules := f.baseRules(s, own...)
	for i, value := range itemsOf(s.Get(f.StatePath())) {
		item := asState(value)
		index := strconv.Itoa(i)
		if block := f.block(item["type"]); block != nil {
			itemRules(block.components, s, item["data"], index+".data", &rules)
		}
		whole := FieldRules{OmitPresence: true}
		whole.Add(NewRule("array", isArray))
		rules.Nest(index, whole)
		kind := FieldRules{Label: "type", Required: true}
		kind.Add(NewRule("string", rule.String), inRule(names))
		rules.Nest(index+".type", kind)
		data := FieldRules{}
		data.Add(NewRule("array", isArray))
		rules.Nest(index+".data", data)
	}
	return rules
}

// normalize turns each item's typed numbers into numbers before validation.
func (f *Builder) normalize(value any) any {
	items, ok := value.([]any)
	if !ok {
		return value
	}
	for _, value := range items {
		item := asState(value)
		if block := f.block(item["type"]); block != nil {
			normalizeItem(block.components, item["data"])
		}
	}
	return value
}

func (f *Builder) itemField(path string, s *Scope) (Field, *Scope, string) {
	rest, ok := strings.CutPrefix(path, f.StatePath()+".")
	if !ok {
		return nil, nil, ""
	}
	index, _, _ := strings.Cut(rest, ".")
	kind, _ := lookup(s.State, f.StatePath()+"."+index+".type")
	block := f.block(kind)
	if block == nil {
		return nil, nil, ""
	}
	field, scope, container := findItemField(block.components, s.State, s, path, f.StatePath(), "data")
	return field, scope, strings.TrimPrefix(path, container+".")
}

func (f *Builder) afterStateUpdated(u *StateUpdate) {
	if u.Path == f.StatePath() {
		f.fieldBase.afterStateUpdated(u)
		return
	}
	rest, ok := strings.CutPrefix(u.Path, f.StatePath()+".")
	if !ok {
		return
	}
	index, _, _ := strings.Cut(rest, ".")
	kind, _ := lookup(u.state, f.StatePath()+"."+index+".type")
	if block := f.block(kind); block != nil {
		itemStateUpdated(block.components, u, f.StatePath(), "data")
	}
}

package alfakit

import (
	"bytes"
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// EntryItem is what a per-item entry callback (colour, icon, URL, prefix,
// FormatStateUsing) is evaluated with: the state (one item of a list, or the whole state),
// the page's record, and for a relationship list (`tags.name`) the related record the item
// comes from.
type EntryItem struct {
	// State is the item's value.
	State any
	// Record is the page's record (nil without one).
	Record *Record
	// Related is the related record (a map) a relationship list's item comes from, or nil.
	Related map[string]any
	// Scope is the scope the entry is rendered for.
	Scope *Scope
}

// Text is the item's state as text ("" for null and non-scalars).
func (i EntryItem) Text() string {
	text, _ := scalarText(i.State)
	return text
}

// entryBase is what every infolist entry shares (PHP Infolists\Components\Entry on top of
// Schemas\Components\Component): the name its state is read from, label, key, visibility,
// spans, URL, tooltip, helper text, hint, placeholder, alignment, content slots and actions.
// Entry types embed entryBase[*TheirType]; its builder methods return the entry type.
type entryBase[T any] struct {
	self T

	name            string
	key             string
	id              string
	label           *string
	labelHidden     bool
	translateLabel  bool
	typeOverride    string
	disabled        Condition
	hidden          Condition
	visibleOn       []Operation
	hasVisibleOn    bool
	hiddenOn        []Operation
	columnSpan      any
	columnStart     any
	columnOrder     any
	extraAttributes Map
	meta            Map
	inlineLabel     *bool
	expose          bool
	exposeRecord    []string
	exposeData      any

	state       any
	hasState    bool
	stateUsing  func(s *Scope) any
	defaultVal  any
	hasDefault  bool
	url         string
	urlUsing    func(item EntryItem) string
	newTab      bool
	tooltip     string
	helperText  any
	hint        any
	hintIcon    string
	hintColor   string
	placeholder string
	wrapperAttr Map
	alignment   string
	slots       []entrySlot

	hintActions, prefixActions, suffixActions []*Action
}

// entrySlot is content around an entry's label or value.
type entrySlot struct {
	name      string
	alignment string
	items     []any
}

func newEntryBase[T any](self T, name string) entryBase[T] {
	return entryBase[T]{self: self, name: name}
}

// Name is the entry's name: the attribute (or dotted relationship path) it shows.
func (e *entryBase[T]) Name() string { return e.name }

// Label sets the label (default: made from the name, `customer.name` → "Customer").
func (e *entryBase[T]) Label(label string) T { e.label = &label; return e.self }

// TranslateLabel looks the label up in the app's strings (Panel.Translations) in the
// request's language, as PHP's `translateLabel()` passes it to `__()`: a set label can be a
// key (`posts.fields.title`) and a generated one a JSON string.
func (e *entryBase[T]) TranslateLabel() T { e.translateLabel = true; return e.self }

// HiddenLabel hides the label.
func (e *entryBase[T]) HiddenLabel() T { e.labelHidden = true; return e.self }

// Key sets a key of your own instead of the state path.
func (e *entryBase[T]) Key(key string) T { e.key = key; return e.self }

// ID is the HTML id.
func (e *entryBase[T]) ID(id string) T { e.id = id; return e.self }

// Meta adds values the renderer receives as `meta`.
func (e *entryBase[T]) Meta(meta Map) T {
	if e.meta == nil {
		e.meta = Map{}
	}
	for key, value := range meta {
		e.meta[key] = value
	}
	return e.self
}

// TypeName renders the entry with another component of the renderer's registry.
func (e *entryBase[T]) TypeName(kind string) T { e.typeOverride = kind; return e.self }

// Hidden leaves the entry out.
func (e *entryBase[T]) Hidden() T { e.hidden = fixed(true); return e.self }

// HiddenWhen hides the entry when the condition holds.
func (e *entryBase[T]) HiddenWhen(condition Condition) T { e.hidden = condition; return e.self }

// VisibleWhen shows the entry only when the condition holds.
func (e *entryBase[T]) VisibleWhen(condition Condition) T {
	e.hidden = func(s *Scope) bool { return !condition(s) }
	return e.self
}

// VisibleOn shows the entry only for these operations.
func (e *entryBase[T]) VisibleOn(operations ...Operation) T {
	e.visibleOn, e.hasVisibleOn = operations, true
	return e.self
}

// HiddenOn hides the entry for these operations.
func (e *entryBase[T]) HiddenOn(operations ...Operation) T { e.hiddenOn = operations; return e.self }

// Disabled marks the entry (and its actions) disabled.
func (e *entryBase[T]) Disabled() T { e.disabled = fixed(true); return e.self }

// DisabledWhen disables the entry when the condition holds.
func (e *entryBase[T]) DisabledWhen(condition Condition) T { e.disabled = condition; return e.self }

// ColumnSpan is how many grid columns the entry takes: 2 (from `lg` up), "full", or a map
// per breakpoint.
func (e *entryBase[T]) ColumnSpan(span any) T { e.columnSpan = span; return e.self }

// ColumnSpanFull makes the entry take a whole row.
func (e *entryBase[T]) ColumnSpanFull() T { e.columnSpan = "full"; return e.self }

// ColumnStart is the grid column the entry starts at (a number from `lg` up, or a map).
func (e *entryBase[T]) ColumnStart(start any) T { e.columnStart = start; return e.self }

// ColumnOrder is the entry's visual order in the grid (a number applies at every size).
func (e *entryBase[T]) ColumnOrder(order any) T { e.columnOrder = order; return e.self }

// ExtraAttributes are HTML attributes of the entry (`class` is merged with its own).
func (e *entryBase[T]) ExtraAttributes(attributes Map) T {
	e.extraAttributes = attributes
	return e.self
}

// InlineLabel shows the label beside the value.
func (e *entryBase[T]) InlineLabel(inline bool) T { e.inlineLabel = &inline; return e.self }

// ExposeContext sends the operation, the record's key, these record attributes (dotted
// paths) and data to the frontend (`context`), for custom renderer components.
func (e *entryBase[T]) ExposeContext(record []string, data any) T {
	e.expose, e.exposeRecord, e.exposeData = true, record, data
	return e.self
}

// State is a fixed state instead of the record's attribute.
func (e *entryBase[T]) State(state any) T { e.state, e.hasState = state, true; return e.self }

// StateUsing computes the state from the scope (record, operation).
func (e *entryBase[T]) StateUsing(state func(s *Scope) any) T { e.stateUsing = state; return e.self }

// Default is the state when the record's is empty (null, "", []).
func (e *entryBase[T]) Default(state any) T { e.defaultVal, e.hasDefault = state, true; return e.self }

// Placeholder is shown when the state is empty.
func (e *entryBase[T]) Placeholder(text string) T { e.placeholder = text; return e.self }

// URL links the value (unsafe schemes such as `javascript:` are dropped).
func (e *entryBase[T]) URL(url string) T { e.url, e.urlUsing = url, nil; return e.self }

// URLUsing computes the link per item (for a relationship list, per related record).
func (e *entryBase[T]) URLUsing(url func(item EntryItem) string) T { e.urlUsing = url; return e.self }

// OpenURLInNewTab opens the link in a new tab.
func (e *entryBase[T]) OpenURLInNewTab() T { e.newTab = true; return e.self }

// Tooltip is shown when hovering the value.
func (e *entryBase[T]) Tooltip(text string) T { e.tooltip = text; return e.self }

// HelperText is shown under the value: text is escaped, an [HTMLString] sent as markup.
func (e *entryBase[T]) HelperText(text any) T { e.helperText = text; return e.self }

// Hint is shown beside the label: text is escaped, an [HTMLString] sent as markup.
func (e *entryBase[T]) Hint(hint any) T { e.hint = hint; return e.self }

// HintIcon is an icon beside the hint.
func (e *entryBase[T]) HintIcon(icon string) T { e.hintIcon = icon; return e.self }

// HintColor is the hint's colour.
func (e *entryBase[T]) HintColor(color string) T { e.hintColor = color; return e.self }

// HintAction adds an action beside the hint.
func (e *entryBase[T]) HintAction(action *Action) T {
	e.hintActions = append(e.hintActions, action)
	return e.self
}

// PrefixAction adds an action before the value.
func (e *entryBase[T]) PrefixAction(action *Action) T {
	e.prefixActions = append(e.prefixActions, action)
	return e.self
}

// SuffixAction adds an action after the value.
func (e *entryBase[T]) SuffixAction(action *Action) T {
	e.suffixActions = append(e.suffixActions, action)
	return e.self
}

// ExtraEntryWrapperAttributes are HTML attributes of the entry's wrapper; merge adds them
// to the ones set before (`class` is joined).
func (e *entryBase[T]) ExtraEntryWrapperAttributes(attributes Map, merge bool) T {
	if !merge {
		e.wrapperAttr = nil
	}
	e.wrapperAttr = merged(e.wrapperAttr, attributes)
	return e.self
}

// Alignment aligns the value: "start", "center", "end", "justify" ("left" and "right"
// mean start and end).
func (e *entryBase[T]) Alignment(alignment string) T {
	switch alignment {
	case "left":
		alignment = "start"
	case "right":
		alignment = "end"
	}
	e.alignment = alignment
	return e.self
}

// AlignStart aligns the value to the start.
func (e *entryBase[T]) AlignStart() T { return e.Alignment("start") }

// AlignCenter centres the value.
func (e *entryBase[T]) AlignCenter() T { return e.Alignment("center") }

// AlignEnd aligns the value to the end.
func (e *entryBase[T]) AlignEnd() T { return e.Alignment("end") }

// AlignJustify justifies the value.
func (e *entryBase[T]) AlignJustify() T { return e.Alignment("justify") }

// Slot puts content around the label or the value. Slots: aboveLabel, beforeLabel,
// afterLabel, belowLabel, aboveContent, beforeContent, afterContent, belowContent;
// alignment "start", "end", "between" ("" for the slot's default). Items are text (a
// string), markup ([HTMLString]), components or *Action.
func (e *entryBase[T]) Slot(name, alignment string, items ...any) T {
	e.slots = slices.DeleteFunc(e.slots, func(slot entrySlot) bool { return slot.name == name })
	e.slots = append(e.slots, entrySlot{name: name, alignment: alignment, items: items})
	return e.self
}

// AboveLabel puts content above the label.
func (e *entryBase[T]) AboveLabel(items ...any) T { return e.Slot("aboveLabel", "", items...) }

// BeforeLabel puts content before the label.
func (e *entryBase[T]) BeforeLabel(items ...any) T { return e.Slot("beforeLabel", "", items...) }

// AfterLabel puts content after the label.
func (e *entryBase[T]) AfterLabel(items ...any) T { return e.Slot("afterLabel", "", items...) }

// BelowLabel puts content below the label.
func (e *entryBase[T]) BelowLabel(items ...any) T { return e.Slot("belowLabel", "", items...) }

// AboveContent puts content above the value.
func (e *entryBase[T]) AboveContent(items ...any) T { return e.Slot("aboveContent", "", items...) }

// BeforeContent puts content before the value.
func (e *entryBase[T]) BeforeContent(items ...any) T { return e.Slot("beforeContent", "", items...) }

// AfterContent puts content after the value.
func (e *entryBase[T]) AfterContent(items ...any) T { return e.Slot("afterContent", "", items...) }

// BelowContent puts content below the value.
func (e *entryBase[T]) BelowContent(items ...any) T { return e.Slot("belowContent", "", items...) }

// Children: an entry has none (RepeatableEntry renders its own per item).
func (e *entryBase[T]) Children() []Component { return nil }

// Visible reports whether the entry is shown for the scope.
func (e *entryBase[T]) Visible(s *Scope) bool {
	if e.hidden.eval(s) {
		return false
	}
	if e.hasVisibleOn && !slices.Contains(e.visibleOn, s.Operation) {
		return false
	}
	return !slices.Contains(e.hiddenOn, s.Operation)
}

// LabelText is the label, or one made from the name.
func (e *entryBase[T]) LabelText() string {
	if e.label != nil {
		return *e.label
	}
	return LabelFromName(e.name, true)
}

// labelIn is the label in the scope's language (translated with TranslateLabel).
func (e *entryBase[T]) labelIn(s *Scope) string {
	return translateLabel(s, e.translateLabel, e.LabelText())
}

func (e *entryBase[T]) isDisabled(ctx *SchemaContext) bool {
	return e.disabled.eval(ctx.Scope) || ctx.Disabled
}

// entryKey is the explicit key or the entry's state path.
func (e *entryBase[T]) entryKey(ctx *SchemaContext) string {
	if e.key != "" {
		return e.key
	}
	return ctx.AbsolutePath(e.name)
}

// usesState reports whether the state is given (State, StateUsing), not read from the record.
func (e *entryBase[T]) usesState() bool { return e.hasState || e.stateUsing != nil }

// rawState is PHP's getState(): the given state, the record's attribute (relationships
// through dots, lists of related records flattened), or without a record the form state;
// the default when that is empty.
func (e *entryBase[T]) rawState(ctx *SchemaContext) any {
	s := ctx.Scope
	var state any
	switch {
	case e.stateUsing != nil:
		state = plain(e.stateUsing(s))
	case e.hasState:
		state = plain(e.state)
	case s.Record != nil:
		state = recordState(s.Record.Attributes, e.name)
	default:
		state = dataGet(s.State, ctx.AbsolutePath(e.name))
	}
	if isBlank(state) && e.hasDefault {
		return plain(e.defaultVal)
	}
	return state
}

// jsonState decodes JSON text (a column a KeyValue or Repeater field saved, read without
// `CastJSON`) to a map or list, as the fields read it; other values are returned as they are.
func jsonState(state any) any {
	var text string
	switch v := state.(type) {
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return state
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return state
	}
	if decoded := decodeJSON([]byte(trimmed)); decoded != nil {
		return decoded
	}
	return state
}

// item is the whole state as a callback item.
func (e *entryBase[T]) item(state any, s *Scope) EntryItem {
	return EntryItem{State: state, Record: s.Record, Scope: s}
}

// urlFor is the entry's URL for an item, sanitised; nil when there is none.
func (e *entryBase[T]) urlFor(item EntryItem) any {
	url := e.url
	if e.urlUsing != nil {
		url = e.urlUsing(item)
	}
	if url == "" {
		return nil
	}
	if safe, ok := SanitizeURL(url); ok {
		return safe
	}
	return nil
}

// render is PHP's Component::toSchema() for the entry, then the type's props, then the
// entry's own keys. Nil values are left out.
func (e *entryBase[T]) render(kind string, ctx *SchemaContext, props Map, state, url any) Map {
	s := ctx.Scope
	key := e.entryKey(ctx)
	m := Map{"type": kind, "key": key}
	if e.typeOverride != "" {
		m["type"] = e.typeOverride
	}
	putString(m, "id", e.id)
	if !e.labelHidden {
		m["label"] = e.labelIn(s)
	}
	putBool(m, "disabled", e.isDisabled(ctx))
	putValue(m, "columnSpan", spanOf(e.columnSpan))
	putValue(m, "columnStart", spanOf(e.columnStart))
	switch order := e.columnOrder.(type) {
	case nil:
	case int:
		m["columnOrder"] = Map{"default": order}
	default:
		m["columnOrder"] = order
	}
	if len(e.extraAttributes) > 0 {
		m["extraAttributes"] = e.extraAttributes
	}
	if len(e.meta) > 0 {
		m["meta"] = e.meta
	}
	if e.expose {
		m["context"] = e.context(ctx)
	}
	for name, value := range props {
		if value == nil {
			delete(m, name)
			continue
		}
		m[name] = value
	}

	m["name"] = e.name
	putValue(m, "state", state)
	putValue(m, "url", url)
	putBool(m, "openUrlInNewTab", e.newTab)
	putString(m, "tooltip", e.tooltip)
	if text, ok := entryContent(e.helperText); ok {
		m["helperText"] = text
	}
	if text, ok := entryContent(e.hint); ok {
		m["hint"] = text
	}
	if e.hintIcon != "" {
		m["hintIcon"] = ResolveIcon(e.hintIcon)
	}
	putString(m, "hintColor", e.hintColor)
	inline := ctx.InlineLabel
	if e.inlineLabel != nil {
		inline = *e.inlineLabel
	}
	putBool(m, "inlineLabel", inline)
	if _, ok := m["placeholder"]; !ok {
		putString(m, "placeholder", e.placeholder)
	}
	if len(e.wrapperAttr) > 0 {
		m["extraEntryWrapperAttributes"] = e.wrapperAttr
	}
	putString(m, "alignment", e.alignment)
	if slots := e.slotsSchema(key, ctx); len(slots) > 0 {
		m["slots"] = slots
	}
	disabled := e.isDisabled(ctx)
	if actions := entryActions(e.prefixActions, s, disabled); actions != nil {
		m["prefixActions"] = actions
	}
	if actions := entryActions(e.suffixActions, s, disabled); actions != nil {
		m["suffixActions"] = actions
	}
	if actions := entryActions(e.hintActions, s, disabled); actions != nil {
		m["hintActions"] = actions
	}
	return m
}

// context is getFrontendContext() for ExposeContext.
func (e *entryBase[T]) context(ctx *SchemaContext) Map {
	s := ctx.Scope
	m := Map{"operation": nil, "recordKey": nil, "record": nil, "data": nil, "basePath": nil}
	if s.Operation != "" {
		m["operation"] = string(s.Operation)
	}
	if s.Record != nil {
		m["recordKey"] = s.Record.Key
		if len(e.exposeRecord) > 0 {
			values := map[string]any{}
			for _, attribute := range e.exposeRecord {
				assign(values, attribute, recordState(s.Record.Attributes, attribute))
			}
			m["record"] = values
		}
	}
	if !entryEmpty(e.exposeData) {
		m["data"] = e.exposeData
	}
	if ctx.StatePath != "" {
		m["basePath"] = ctx.StatePath
	}
	return m
}

// slotsSchema is getContentSlotsSchema(): each slot's visible items and alignment.
func (e *entryBase[T]) slotsSchema(key string, ctx *SchemaContext) Map {
	order := []string{"aboveLabel", "beforeLabel", "afterLabel", "belowLabel", "aboveContent", "beforeContent", "afterContent", "belowContent"}
	disabled := e.isDisabled(ctx)
	inline := ctx.InlineLabel
	if e.inlineLabel != nil {
		inline = *e.inlineLabel
	}
	inner := ctx.Child(key, "", disabled, inline)
	slots := Map{}
	for _, name := range order {
		index := slices.IndexFunc(e.slots, func(slot entrySlot) bool { return slot.name == name })
		if index < 0 {
			continue
		}
		slot := e.slots[index]
		items := serializeSlot(slot.items, name, key, inner, disabled)
		if len(items) == 0 {
			continue
		}
		alignment := slot.alignment
		if alignment != "start" && alignment != "end" && alignment != "between" {
			alignment = "start"
			if name == "afterLabel" {
				alignment = "end"
			}
		}
		slots[name] = Map{"items": items, "alignment": alignment}
	}
	return slots
}

// serializeSlot is serializeMixedContent(): visible components keyed
// `{owner}::{slot}.{index}`, visible actions (disabled with a disabled owner).
func serializeSlot(items []any, name, ownerKey string, container *SchemaContext, disabled bool) []Map {
	s := container.Scope
	out := []Map{}
	for index, item := range items {
		switch v := item.(type) {
		case ActionItem:
			if c := NewActionContext(s).WithRecord(s.Record); v.IsVisible(c) {
				schema := v.ToSchema(c)
				if disabled {
					schema["disabled"] = true
				}
				out = append(out, Map{"action": schema})
			}
			continue
		case string:
			item = NewText(v)
		case HTMLString:
			item = NewHtml(v)
		}
		component, ok := item.(Component)
		if !ok || component == nil || !component.Visible(s) {
			continue
		}
		at := *container
		at.Generated = ownerKey + "::" + name + "." + strconv.Itoa(index)
		at.Index = 0
		at.Key = at.Generated
		schema := component.ToSchema(&at)
		_, isField := component.(Field)
		at.adopt(schema, isField)
		out = append(out, Map{"component": schema})
	}
	return out
}

// entryActions serialises the visible actions of an entry, or nil without any.
func entryActions(actions []*Action, s *Scope, disabled bool) []Map {
	var out []Map
	for _, action := range actions {
		c := NewActionContext(s).WithRecord(s.Record)
		if !action.IsVisible(c) {
			continue
		}
		schema := action.ToSchema(c)
		if disabled {
			schema["disabled"] = true
		}
		out = append(out, schema)
	}
	return out
}

// entryContent is a text-or-markup option as PHP sends it through Html::from(): text
// escaped, markup kept; false when unset.
func entryContent(value any) (string, bool) {
	if value == nil {
		return "", false
	}
	text, isHTML := contentOf(value)
	if isHTML {
		return text, true
	}
	return EscapeHTML(text), true
}

// ---------------------------------------------------------------- state values

// jsonObject is a JSON object that keeps its key order (a JSON column handed over as
// json.RawMessage), so lists, code and key-value entries show keys as stored.
type jsonObject struct {
	keys   []string
	values map[string]any
}

// MarshalJSON writes the object in its key order.
func (o *jsonObject) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, key := range o.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, _ := json.Marshal(key)
		v, err := json.Marshal(o.values[key])
		if err != nil {
			return nil, err
		}
		buf.Write(k)
		buf.WriteByte(':')
		buf.Write(v)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// decodeJSON decodes JSON keeping object key order; integers stay int64.
func decodeJSON(raw []byte) any {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	value, err := decodeValue(decoder)
	if err != nil {
		return nil
	}
	return value
}

func decodeValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch t := token.(type) {
	case json.Delim:
		switch t {
		case '{':
			object := &jsonObject{values: map[string]any{}}
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				key, _ := keyToken.(string)
				value, err := decodeValue(decoder)
				if err != nil {
					return nil, err
				}
				if _, seen := object.values[key]; !seen {
					object.keys = append(object.keys, key)
				}
				object.values[key] = value
			}
			_, err := decoder.Token()
			return object, err
		case '[':
			items := []any{}
			for decoder.More() {
				value, err := decodeValue(decoder)
				if err != nil {
					return nil, err
				}
				items = append(items, value)
			}
			_, err := decoder.Token()
			return items, err
		}
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n, nil
		}
		f, err := t.Float64()
		return f, err
	}
	return token, nil
}

// plain normalises a state value: JSON handed as json.RawMessage is decoded (keeping key
// order), lists of maps become []any.
func plain(value any) any {
	switch v := value.(type) {
	case json.RawMessage:
		return decodeJSON(v)
	case []map[string]any:
		items := make([]any, len(v))
		for i, item := range v {
			items[i] = item
		}
		return items
	case []string:
		items := make([]any, len(v))
		for i, item := range v {
			items[i] = item
		}
		return items
	}
	return value
}

// objectValues lists an object's keys and values in order (a map's keys sorted).
func objectEntries(value any) ([]string, []any, bool) {
	switch v := value.(type) {
	case *jsonObject:
		values := make([]any, len(v.keys))
		for i, key := range v.keys {
			values[i] = v.values[key]
		}
		return v.keys, values, true
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		values := make([]any, len(keys))
		for i, key := range keys {
			values[i] = v[key]
		}
		return keys, values, true
	}
	return nil, nil, false
}

// asObject reads a map-like value as a plain map (nil when it is not one).
func asObject(value any) map[string]any {
	switch v := value.(type) {
	case map[string]any:
		return v
	case *jsonObject:
		return v.values
	}
	return nil
}

// isObject reports whether a value is a JSON object.
func isObject(value any) bool { return asObject(value) != nil || isEmptyObject(value) }

func isEmptyObject(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		return v != nil
	case *jsonObject:
		return v != nil
	}
	return false
}

// child is one step of data_get(): a key of an object or an index of a list.
func child(value any, segment string) (any, bool) {
	value = plain(value)
	if object := asObject(value); object != nil {
		v, ok := object[segment]
		return plain(v), ok
	}
	if items, ok := value.([]any); ok {
		index, err := strconv.Atoi(segment)
		if err != nil || index < 0 || index >= len(items) {
			return nil, false
		}
		return plain(items[index]), true
	}
	return nil, false
}

// dataGet is data_get() for a dotted path through objects and lists.
func dataGet(target any, path string) any {
	current := plain(target)
	for segment := range strings.SplitSeq(path, ".") {
		next, ok := child(current, segment)
		if !ok {
			return nil
		}
		current = next
	}
	return current
}

// isRecordList reports whether a value is a list of related records (objects).
func isRecordList(value any) bool {
	items, ok := value.([]any)
	return ok && len(items) > 0 && isObject(plain(items[0]))
}

// recordState is RecordState::get(): a dotted path through a record's attributes and loaded
// relationships; a to-many relationship maps the rest of the path over its records,
// flattened, without nulls (`tags.name` → ["php", "rust"]).
func recordState(attributes map[string]any, path string) any {
	return recordStateOf(attributes, path)
}

func recordStateOf(target any, path string) any {
	current := plain(target)
	if path == "" {
		return current
	}
	segments := strings.Split(path, ".")
	for index, segment := range segments {
		if current == nil {
			return nil
		}
		if isRecordList(current) {
			rest := strings.Join(segments[index:], ".")
			values := []any{}
			for _, item := range current.([]any) {
				for _, value := range flatten(recordStateOf(item, rest)) {
					if value != nil {
						values = append(values, value)
					}
				}
			}
			return values
		}
		current = dataGet(current, segment)
	}
	return current
}

// flatten lists the scalars of nested lists and objects.
func flatten(value any) []any {
	value = plain(value)
	if items, ok := value.([]any); ok {
		var out []any
		for _, item := range items {
			out = append(out, flatten(item)...)
		}
		return out
	}
	if _, values, ok := objectEntries(value); ok {
		var out []any
		for _, item := range values {
			out = append(out, flatten(item)...)
		}
		return out
	}
	return []any{value}
}

// relatedItem is an item of a relationship list and the related record it comes from.
type relatedItem struct {
	value   any
	related map[string]any
}

// relatedItems is EvaluatesPerRelatedRecord::getRelatedRecordItems(): the items of a
// relationship list and their related records, and false when the path does not go
// through a to-many relationship.
func relatedItems(record *Record, name string) ([]relatedItem, bool) {
	if record == nil || !strings.Contains(name, ".") {
		return nil, false
	}
	isList := false
	var collect func(current any, segments []string, owner map[string]any) []relatedItem
	collect = func(current any, segments []string, owner map[string]any) []relatedItem {
		current = plain(current)
		for index, segment := range segments {
			if current == nil {
				return nil
			}
			if isRecordList(current) {
				isList = true
				var items []relatedItem
				for _, item := range current.([]any) {
					item = plain(item)
					items = append(items, collect(item, segments[index:], asObject(item))...)
				}
				return items
			}
			if object := asObject(current); object != nil && index > 0 {
				owner = object
			}
			current = dataGet(current, segment)
		}
		switch v := current.(type) {
		case []any:
			var items []relatedItem
			for _, value := range flatten(v) {
				if !isBlank(value) {
					items = append(items, relatedItem{value: value, related: owner})
				}
			}
			return items
		case nil:
			return nil
		case string:
			if v == "" {
				return nil
			}
		}
		return []relatedItem{{value: current, related: owner}}
	}
	items := collect(record.Attributes, strings.Split(name, "."), nil)
	return items, isList
}

// isBlank is null, "" or an empty list.
func isBlank(value any) bool {
	switch v := plain(value).(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case *QueryMap:
		return v.Len() == 0
	}
	return false
}

// entryEmpty is PHP's empty(): null, false, 0, "", "0", empty lists and maps.
func entryEmpty(value any) bool {
	switch v := plain(value).(type) {
	case nil:
		return true
	case bool:
		return !v
	case string:
		return v == "" || v == "0"
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	case *jsonObject:
		return len(v.keys) == 0
	case int:
		return v == 0
	case int64:
		return v == 0
	case float64:
		return v == 0
	}
	return false
}

// numberOf is a Go number as a float64.
func numberOf(value any) (float64, bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	case float32:
		return float64(v), true
	case float64:
		return v, true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	}
	return 0, false
}

// numericValue is PHP's is_numeric() as a number.
func numericValue(value any) (float64, bool) {
	if number, ok := numberOf(value); ok {
		return number, true
	}
	text, ok := value.(string)
	if !ok {
		return 0, false
	}
	text = strings.TrimSpace(text)
	if text == "" || strings.Trim(text, "0123456789.-+eE") != "" {
		return 0, false
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}
	return number, true
}

// integerOf is PHP's (int) of a number or numeric text.
func integerOf(value any) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int64:
		return v
	case bool:
		if v {
			return 1
		}
		return 0
	}
	if number, ok := numericValue(value); ok {
		return int64(number)
	}
	return 0
}

// scalarText is a scalar as PHP prints it ((string)): true → "1", false → "", 1.0 → "1";
// false for null, lists and objects.
func scalarText(value any) (string, bool) {
	switch v := value.(type) {
	case nil, []any, map[string]any, *jsonObject:
		return "", false
	case bool:
		if v {
			return "1", true
		}
		return "", true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32), true
	}
	return textOf(value)
}

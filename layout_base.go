package alfakit

import (
	"slices"
	"strings"
)

// layoutBase is what every schema component shares (PHP Schemas\Components\Component): key,
// id, label, visibility, disabled, columns and spans, grow, extra attributes, meta,
// dense/gap, inline labels, `exposeContext()`, a state path and child components. Layout and
// prime components embed layoutBase[*TheirType]; its builder methods return the component
// type itself, so calls chain:
//
//	alfakit.NewGroup(alfakit.NewTextInput("a")).Columns(3).ColumnSpanFull()
type layoutBase[T any] struct {
	self T

	key              string
	id               string
	label            *string
	labelHidden      bool
	translateLabel   bool
	typeOverride     string
	disabled         Condition
	disabledOn       []Operation
	hidden           Condition
	visibleOn        []Operation
	hasVisibleOn     bool
	hiddenOn         []Operation
	columns          any
	columnSpan       any
	columnStart      any
	columnOrder      any
	grow             *bool
	extraAttributes  Map
	meta             Map
	dense            bool
	noGap            bool
	inlineLabel      *bool
	exposed          bool
	exposeRecord     []string
	exposeData       any
	components       []Component
	statePath        string
	relationship     bool
	deferLoading     bool
	rootHeadingLevel int
}

// layoutSpec is how a component class renders its base keys: the contract's `type`, the
// kebab-cased class name generated keys are made of, and `columns` when none are set.
type layoutSpec struct {
	kind           string
	kebab          string
	defaultColumns Columns
}

func newLayoutBase[T any](self T) layoutBase[T] {
	return layoutBase[T]{self: self}
}

// Key replaces the generated key (`section-0`) with one of your own.
func (b *layoutBase[T]) Key(key string) T { b.key = key; return b.self }

// ID is the HTML `id`.
func (b *layoutBase[T]) ID(id string) T { b.id = id; return b.self }

// Label sets the label.
func (b *layoutBase[T]) Label(label string) T { b.label = &label; return b.self }

// TranslateLabel looks the label up in the app's strings (Panel.Translations) in the
// request's language, as PHP's `translateLabel()` passes it to `__()`: a set label can be a
// key (`posts.fields.title`) or a JSON string.
func (b *layoutBase[T]) TranslateLabel() T { b.translateLabel = true; return b.self }

// HiddenLabel hides the label.
func (b *layoutBase[T]) HiddenLabel() T { b.labelHidden = true; return b.self }

// Type renders the component with another renderer type (a component registered in the
// frontend's registry). PHP: `type()`.
func (b *layoutBase[T]) Type(kind string) T { b.typeOverride = kind; return b.self }

// Disabled disables the component and every field inside.
func (b *layoutBase[T]) Disabled() T { b.disabled = fixed(true); return b.self }

// DisabledWhen disables the component when the condition holds.
func (b *layoutBase[T]) DisabledWhen(condition Condition) T { b.disabled = condition; return b.self }

// DisabledOn disables the component for these operations.
func (b *layoutBase[T]) DisabledOn(operations ...Operation) T {
	b.disabledOn = operations
	return b.self
}

// Hidden leaves the component (and its fields) out.
func (b *layoutBase[T]) Hidden() T { b.hidden = fixed(true); return b.self }

// HiddenWhen hides the component when the condition holds.
func (b *layoutBase[T]) HiddenWhen(condition Condition) T { b.hidden = condition; return b.self }

// VisibleWhen shows the component only when the condition holds.
func (b *layoutBase[T]) VisibleWhen(condition Condition) T {
	b.hidden = func(s *Scope) bool { return !condition(s) }
	return b.self
}

// VisibleOn shows the component only for these operations.
func (b *layoutBase[T]) VisibleOn(operations ...Operation) T {
	b.visibleOn, b.hasVisibleOn = operations, true
	return b.self
}

// HiddenOn hides the component for these operations.
func (b *layoutBase[T]) HiddenOn(operations ...Operation) T { b.hiddenOn = operations; return b.self }

// Columns is how many grid columns the children share: a number (from the `lg` breakpoint
// up) or a map per breakpoint (`alfakit.Columns{"default": 1, "md": 2}`).
func (b *layoutBase[T]) Columns(columns any) T { b.columns = columns; return b.self }

// ColumnSpan is how many columns of its parent the component takes: a number (from `lg`
// up), "full", or a map per breakpoint.
func (b *layoutBase[T]) ColumnSpan(span any) T { b.columnSpan = span; return b.self }

// ColumnSpanFull makes the component take a whole row.
func (b *layoutBase[T]) ColumnSpanFull() T { b.columnSpan = "full"; return b.self }

// ColumnStart is the column the component starts at (a number from `lg` up, or a map).
func (b *layoutBase[T]) ColumnStart(start any) T { b.columnStart = start; return b.self }

// ColumnOrder is the component's visual order in the grid (a number at every size, or a map).
func (b *layoutBase[T]) ColumnOrder(order any) T { b.columnOrder = order; return b.self }

// Grow sets whether the component grows in a [Flex] (default true).
func (b *layoutBase[T]) Grow(grow bool) T { b.grow = &grow; return b.self }

// ExtraAttributes are HTML attributes (`class` is merged with the component's own).
func (b *layoutBase[T]) ExtraAttributes(attributes Map) T {
	b.extraAttributes = attributes
	return b.self
}

// Meta adds values sent with the component for custom renderers.
func (b *layoutBase[T]) Meta(meta Map) T {
	if b.meta == nil {
		b.meta = Map{}
	}
	for key, value := range meta {
		b.meta[key] = value
	}
	return b.self
}

// Dense fills gaps left by wide children.
func (b *layoutBase[T]) Dense() T { b.dense = true; return b.self }

// Gap(false) removes the space between the children.
func (b *layoutBase[T]) Gap(gap bool) T { b.noGap = !gap; return b.self }

// InlineLabel shows the labels of the fields inside beside their inputs.
func (b *layoutBase[T]) InlineLabel() T { inline := true; b.inlineLabel = &inline; return b.self }

// RootHeadingLevel is the heading level of the sections directly inside (deeper ones count
// on from it).
func (b *layoutBase[T]) RootHeadingLevel(level int) T { b.rootHeadingLevel = level; return b.self }

// ExposeContext sends the operation, the record's key, these record attributes (dotted
// paths) and data (nil for none) with the component (`context`), for custom renderers.
func (b *layoutBase[T]) ExposeContext(record []string, data any) T {
	b.exposed, b.exposeRecord, b.exposeData = true, record, data
	return b.self
}

// DeferLoading is accepted for PHP compatibility: the PHP package sends the children in a
// follow-up request on the first render. Not ported: the children are always sent.
func (b *layoutBase[T]) DeferLoading() T { b.deferLoading = true; return b.self }

// Children are the component's child components.
func (b *layoutBase[T]) Children() []Component { return b.components }

// Visible reports whether the component is shown for the scope: not hidden, and allowed for
// the scope's operation (`visibleOn` / `hiddenOn`).
func (b *layoutBase[T]) Visible(s *Scope) bool {
	if b.hidden.eval(s) {
		return false
	}
	if b.hasVisibleOn && (s.Operation == "" || !slices.Contains(b.visibleOn, s.Operation)) {
		return false
	}
	return s.Operation == "" || !slices.Contains(b.hiddenOn, s.Operation)
}

// nestedStatePath is the path the children's state nests under, and whether it is a
// relationship (its fields are loaded from and saved to the related record).
func (b *layoutBase[T]) nestedStatePath() (string, bool) {
	return b.statePath, b.relationship
}

// setStatePath and setRelationship back the StatePath / Relationship builders of the
// components that nest their children's state.
func (b *layoutBase[T]) setStatePath(path string) T {
	b.statePath, b.relationship = path, false
	return b.self
}

func (b *layoutBase[T]) setRelationship(name string) T {
	b.statePath, b.relationship = name, true
	return b.self
}

// isDisabled reports whether the component (or its parent) is disabled.
func (b *layoutBase[T]) isDisabled(ctx *SchemaContext) bool {
	s := ctx.Scope
	return b.disabled.eval(s) || (s.Operation != "" && slices.Contains(b.disabledOn, s.Operation)) || ctx.Disabled
}

// ownStatePath is the absolute state path the children nest under, or "".
func (b *layoutBase[T]) ownStatePath(ctx *SchemaContext) string {
	if b.statePath == "" {
		return ""
	}
	return ctx.AbsolutePath(b.statePath)
}

// keyFor is PHP's getKey(): the explicit key, the component's own state path, or one
// generated from its place in the tree.
func (b *layoutBase[T]) keyFor(kebab string, ctx *SchemaContext) string {
	if b.key != "" {
		return b.key
	}
	if path := b.ownStatePath(ctx); path != "" {
		return path
	}
	return ctx.GeneratedKey(kebab)
}

// labelText is the label, or "".
func (b *layoutBase[T]) labelText() string {
	if b.label == nil {
		return ""
	}
	return *b.label
}

// labelIn is the label in the scope's language (translated with TranslateLabel), or "".
func (b *layoutBase[T]) labelIn(s *Scope) string {
	if b.label == nil {
		return ""
	}
	return translateLabel(s, b.translateLabel, *b.label)
}

// childContext is the context the children are rendered in.
func (b *layoutBase[T]) childContext(key string, ctx *SchemaContext) *SchemaContext {
	inline := ctx.InlineLabel
	if b.inlineLabel != nil {
		inline = *b.inlineLabel
	}
	child := ctx.Child(key, b.ownStatePath(ctx), b.isDisabled(ctx), inline)
	if b.rootHeadingLevel > 0 {
		child.SectionLevel = min(max(b.rootHeadingLevel, 1), 6)
	}
	return child
}

// render is PHP's Component::toSchema(): the base keys, the children, then the class's own
// props (a prop replaces a base key; nil values are left out, as Serializable::compact()
// does).
func (b *layoutBase[T]) render(spec layoutSpec, key string, ctx *SchemaContext, props Map) Map {
	hasChildren := len(b.components) > 0
	kind := spec.kind
	if b.typeOverride != "" {
		kind = b.typeOverride
	}
	m := Map{
		"type":        kind,
		"key":         key,
		"id":          nilIfEmpty(b.id),
		"columnSpan":  spanOf(b.columnSpan),
		"columnStart": spanOf(b.columnStart),
		"context":     b.context(ctx),
	}
	if !b.labelHidden && b.label != nil {
		m["label"] = b.labelIn(ctx.Scope)
	}
	if b.isDisabled(ctx) {
		m["disabled"] = true
	}
	if hasChildren {
		m["columns"] = columnsOf(b.columns, spec.defaultColumns)
		m["schema"] = SchemasIn(b.components, b.childContext(key, ctx))
		putBool(m, "dense", b.dense)
		if b.noGap {
			m["gap"] = false
		}
	}
	switch order := b.columnOrder.(type) {
	case nil:
	case int:
		m["columnOrder"] = Map{"default": order}
	default:
		m["columnOrder"] = order
	}
	if b.grow != nil && !*b.grow {
		m["grow"] = false
	}
	if len(b.extraAttributes) > 0 {
		m["extraAttributes"] = b.extraAttributes
	}
	if len(b.meta) > 0 {
		m["meta"] = b.meta
	}
	for name, value := range props {
		m[name] = value
	}
	for name, value := range m {
		if isNil(value) {
			delete(m, name)
		}
	}
	return m
}

// context is PHP's getFrontendContext() for `exposeContext()`.
func (b *layoutBase[T]) context(ctx *SchemaContext) any {
	if !b.exposed {
		return nil
	}
	s := ctx.Scope
	var recordKey, record any
	if s.Record != nil {
		recordKey = s.Record.Key
		if len(b.exposeRecord) > 0 {
			values := map[string]any{}
			for _, attribute := range b.exposeRecord {
				assign(values, attribute, s.Record.Get(attribute))
			}
			record = values
		}
	}
	var data any
	if !phpEmpty(b.exposeData) {
		data = b.exposeData
	}
	return Map{
		"operation": nilIfEmpty(string(s.Operation)),
		"recordKey": recordKey,
		"record":    record,
		"data":      data,
		"basePath":  nilIfEmpty(ctx.StatePath),
	}
}

// nilIfEmpty is text, or nil when empty (PHP's `?: null`).
func nilIfEmpty(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// flag is true, or nil for false (PHP's `$flag ?: null`).
func flag(value bool) any {
	if value {
		return true
	}
	return nil
}

// isNil reports a nil interface or a nil map, slice or pointer inside one.
func isNil(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case Map:
		return v == nil
	case []Map:
		return v == nil
	case []any:
		return v == nil
	case *string:
		return v == nil
	}
	return false
}

// phpEmpty is PHP's "empty" for `?:`: null, false, 0, "", "0", [] and {}.
func phpEmpty(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case bool:
		return !v
	case string:
		return v == "" || v == "0"
	case int:
		return v == 0
	case int64:
		return v == 0
	case float64:
		return v == 0
	case []any:
		return len(v) == 0
	case []string:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}
	return false
}

// alignment is PHP's Alignment: `left` and `right` are `start` and `end`.
func alignment(value string) string {
	switch value {
	case "left":
		return "start"
	case "right":
		return "end"
	}
	return value
}

// stateNester is a component whose children nest their state under a path
// (`statePath()`, `relationship()`).
type stateNester interface {
	nestedStatePath() (path string, relationship bool)
}

// nestedField is a field inside a component with a state path: its state path is absolute
// (`meta.seo`), it hydrates from the nested value, and inside a relationship it is not
// saved with the record (the related record is the data source's business, as in PHP where
// the relationship saves it).
type nestedField struct {
	Field
	path         string
	base         string
	relationship bool
}

// StatePath is the absolute state path.
func (f *nestedField) StatePath() string { return f.path }

// Hydrate reads the field from the nested value (`author` → `name`).
func (f *nestedField) Hydrate(r *Record, s *Scope) any {
	nested, _ := r.Get(f.base).(map[string]any)
	return f.Field.Hydrate(NewRecord(r.Key, nested), s)
}

// Dehydrate leaves relationship fields out of what is saved with the record.
func (f *nestedField) Dehydrate(value any, s *Scope) (any, bool) {
	saved, keep := f.Field.Dehydrate(value, s)
	return saved, keep && !f.relationship
}

// normalize passes the field's own normalisation through.
func (f *nestedField) normalize(value any) any {
	if n, ok := f.Field.(normalizer); ok {
		return n.normalize(value)
	}
	return value
}

// stateContainers are the absolute state paths of the visible components with their own
// state path (not relationships): a record's form starts with the whole stored value there
// (`meta` keeps keys no field edits), as PHP's fill does.
func stateContainers(components []Component, s *Scope) []string {
	var paths []string
	var walk func(Component, string)
	walk = func(component Component, prefix string) {
		if component == nil || !component.Visible(s) {
			return
		}
		if nester, ok := component.(stateNester); ok {
			if path, relationship := nester.nestedStatePath(); path != "" {
				prefix = joinPath(prefix, path)
				if !relationship {
					paths = append(paths, prefix)
				}
			}
		}
		for _, child := range component.Children() {
			walk(child, prefix)
		}
	}
	for _, component := range components {
		walk(component, "")
	}
	return paths
}

// joinPath joins two state paths.
func joinPath(base, path string) string {
	if base == "" {
		return path
	}
	return base + "." + strings.TrimPrefix(path, ".")
}

// cloneValue copies maps and lists deeply, so a form's state does not share them with the
// record.
func cloneValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = cloneValue(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = cloneValue(item)
		}
		return out
	}
	return value
}

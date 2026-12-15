package alfakit

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// fieldBase is what every field shares (PHP's Field and Component base classes): label,
// help and hint, required, disabled, read-only, visibility, grid placement, extra
// attributes, default, live, afterStateUpdated, state formatting and dehydration, extra
// rules, content slots and field actions. Field types embed fieldBase[*TheirType]; its
// builder methods return the field type itself, so calls chain:
//
//	alfakit.NewTextInput("title").Label("Post title").Required().MaxLength(120)
//
// T is the embedding type (a pointer); self is set by the type's constructor.
type fieldBase[T any] struct {
	self T

	name             string
	statePath        string
	id               string
	label            *string
	hiddenLabel      bool
	translateLabel   bool
	helperText       string
	hint             string
	hintIcon         string
	hintColor        string
	placeholder      string
	inlineLabel      bool
	required         Condition
	markedAsRequired *bool
	disabled         Condition
	hidden           Condition
	readOnly         Condition
	autofocus        bool
	columnSpan       any
	columnStart      any
	columnOrder      any
	grow             *bool
	extraAttributes  Map
	meta             Map
	inputAttributes  Map
	wrapperAttribute Map
	htmlMessages     bool
	defaultValue     any
	hasDefault       bool
	live             bool
	liveOnBlur       bool
	liveDebounce     *int
	// defaultDebounce is live()'s debounce: 150 ms for typing, 0 for choices.
	defaultDebounce  int
	afterUpdated     []func(u *StateUpdate)
	formatState      func(state any, s *Scope) any
	dehydrateState   func(state any, s *Scope) any
	notSaved         Condition
	dehydratedForced bool
	rules            []Rule
	unique           *uniqueRule
	slots            []fieldSlot
	prefixActions    []*Action
	suffixActions    []*Action
	hintActions      []*Action
}

// fieldSlot is a content slot of a field (`aboveLabel`, `belowContent`…).
type fieldSlot struct {
	name      string
	items     []any
	alignment string
}

// slotNames are the content slots of a field, in the order PHP lists them.
var slotNames = []string{"aboveLabel", "beforeLabel", "afterLabel", "belowLabel", "aboveContent", "beforeContent", "afterContent", "belowContent", "aboveErrorMessage", "belowErrorMessage"}

func newFieldBase[T any](self T, name string) fieldBase[T] {
	return fieldBase[T]{self: self, name: name, defaultDebounce: 150}
}

// newChoiceBase is the base of a field whose changes are choices (selects, toggles): live()
// refreshes at once.
func newChoiceBase[T any](self T, name string) fieldBase[T] {
	return fieldBase[T]{self: self, name: name}
}

func fixed(value bool) Condition {
	if !value {
		return nil
	}
	return func(*Scope) bool { return true }
}

func (c Condition) eval(s *Scope) bool {
	return c != nil && c(s)
}

func onOperations(operations []Operation) Condition {
	return func(s *Scope) bool {
		for _, operation := range operations {
			if s.Operation == operation {
				return true
			}
		}
		return false
	}
}

// Label sets the label (default: made from the name, `is_featured` → "Is featured").
func (f *fieldBase[T]) Label(label string) T { f.label = &label; return f.self }

// TranslateLabel looks the label up in the app's strings (Panel.Translations) in the
// request's language, as PHP's `translateLabel()` passes it to `__()`: a set label can be a
// key (`posts.fields.title`) and a generated one ("Published at") a JSON string. Validation
// messages name the field by the translated label.
func (f *fieldBase[T]) TranslateLabel() T { f.translateLabel = true; return f.self }

// HiddenLabel leaves the label out.
func (f *fieldBase[T]) HiddenLabel() T { f.hiddenLabel = true; return f.self }

// StatePathAs puts the value at another path of the form state than the name (PHP
// `statePath()`): `NewTextInput("title").StatePathAs("data.title")`.
func (f *fieldBase[T]) StatePathAs(path string) T { f.statePath = path; return f.self }

// ID is the input's HTML id.
func (f *fieldBase[T]) ID(id string) T { f.id = id; return f.self }

// HelperText is shown under the field.
func (f *fieldBase[T]) HelperText(text string) T { f.helperText = text; return f.self }

// Hint is shown beside the label.
func (f *fieldBase[T]) Hint(text string) T { f.hint = text; return f.self }

// HintIcon is shown beside the hint (a Lucide or `heroicon-o-*` name).
func (f *fieldBase[T]) HintIcon(icon string) T { f.hintIcon = icon; return f.self }

// HintColor is the hint's color (`primary`, `warning`…).
func (f *fieldBase[T]) HintColor(color string) T { f.hintColor = color; return f.self }

// Placeholder is shown in the empty input.
func (f *fieldBase[T]) Placeholder(text string) T { f.placeholder = text; return f.self }

// InlineLabel puts the label beside the input.
func (f *fieldBase[T]) InlineLabel() T { f.inlineLabel = true; return f.self }

// Required marks the field as required and validates it so.
func (f *fieldBase[T]) Required() T { f.required = fixed(true); return f.self }

// RequiredWhen makes the field required when the condition holds for the scope.
func (f *fieldBase[T]) RequiredWhen(condition Condition) T { f.required = condition; return f.self }

// MarkAsRequired(false) keeps the `required` rule but not the asterisk.
func (f *fieldBase[T]) MarkAsRequired(marked bool) T { f.markedAsRequired = &marked; return f.self }

// Disabled disables the input: its value is neither validated nor saved.
func (f *fieldBase[T]) Disabled() T { f.disabled = fixed(true); return f.self }

// DisabledWhen disables the input when the condition holds.
func (f *fieldBase[T]) DisabledWhen(condition Condition) T { f.disabled = condition; return f.self }

// DisabledOn disables the input for some operations.
func (f *fieldBase[T]) DisabledOn(operations ...Operation) T {
	f.disabled = onOperations(operations)
	return f.self
}

// Hidden leaves the field out of the form: its JSON, state and validation.
func (f *fieldBase[T]) Hidden() T { f.hidden = fixed(true); return f.self }

// HiddenWhen hides the field when the condition holds.
func (f *fieldBase[T]) HiddenWhen(condition Condition) T { f.hidden = condition; return f.self }

// HiddenOn hides the field for some operations.
func (f *fieldBase[T]) HiddenOn(operations ...Operation) T {
	f.hidden = onOperations(operations)
	return f.self
}

// VisibleWhen shows the field only when the condition holds.
func (f *fieldBase[T]) VisibleWhen(condition Condition) T {
	f.hidden = func(s *Scope) bool { return !condition(s) }
	return f.self
}

// VisibleOn shows the field only for some operations.
func (f *fieldBase[T]) VisibleOn(operations ...Operation) T {
	on := onOperations(operations)
	f.hidden = func(s *Scope) bool { return !on(s) }
	return f.self
}

// ReadOnly shows the value without letting the user change it; the server keeps its own.
func (f *fieldBase[T]) ReadOnly() T { f.readOnly = fixed(true); return f.self }

// ReadOnlyWhen makes the field read-only when the condition holds.
func (f *fieldBase[T]) ReadOnlyWhen(condition Condition) T { f.readOnly = condition; return f.self }

// Autofocus focuses the input when the form opens.
func (f *fieldBase[T]) Autofocus() T { f.autofocus = true; return f.self }

// ColumnSpan is how many grid columns the field takes: 2 (from the `lg` breakpoint up),
// "full", or a map per breakpoint (`alfakit.Columns{"default": 2, "md": 1}`).
func (f *fieldBase[T]) ColumnSpan(span any) T { f.columnSpan = span; return f.self }

// ColumnSpanFull makes the field take a whole row.
func (f *fieldBase[T]) ColumnSpanFull() T { f.columnSpan = "full"; return f.self }

// ColumnStart is the grid column the field starts at (a number from `lg` up, or a map).
func (f *fieldBase[T]) ColumnStart(start any) T { f.columnStart = start; return f.self }

// ColumnOrder is the field's order in the grid (a number from `lg` up, or a map).
func (f *fieldBase[T]) ColumnOrder(order any) T { f.columnOrder = order; return f.self }

// Grow(false) keeps the field at its own width in a Flex row.
func (f *fieldBase[T]) Grow(grow bool) T { f.grow = &grow; return f.self }

// ExtraAttributes are HTML attributes of the field's outer element (`class` is merged).
func (f *fieldBase[T]) ExtraAttributes(attributes Map) T {
	f.extraAttributes = merged(f.extraAttributes, attributes)
	return f.self
}

// Meta is data for custom renderers.
func (f *fieldBase[T]) Meta(meta Map) T { f.meta = merged(f.meta, meta); return f.self }

// ExtraInputAttributes are HTML attributes of the input element.
func (f *fieldBase[T]) ExtraInputAttributes(attributes Map) T {
	f.inputAttributes = merged(f.inputAttributes, attributes)
	return f.self
}

// ExtraFieldWrapperAttributes are HTML attributes of the field wrapper.
func (f *fieldBase[T]) ExtraFieldWrapperAttributes(attributes Map) T {
	f.wrapperAttribute = merged(f.wrapperAttribute, attributes)
	return f.self
}

// AllowHTMLValidationMessages renders validation messages as HTML.
func (f *fieldBase[T]) AllowHTMLValidationMessages() T { f.htmlMessages = true; return f.self }

// Default is the value of a new record's form.
func (f *fieldBase[T]) Default(value any) T {
	f.defaultValue, f.hasDefault = value, true
	return f.self
}

// hasOwnDefault reports whether Default was called.
func (f *fieldBase[T]) hasOwnDefault() bool { return f.hasDefault }

// Live makes changes refresh the form on the server (after a 150 ms debounce for text).
func (f *fieldBase[T]) Live() T { f.live = true; return f.self }

// LiveOnBlur refreshes the form when the input loses focus.
func (f *fieldBase[T]) LiveOnBlur() T { f.live, f.liveOnBlur = true, true; return f.self }

// LiveDebounce refreshes the form after the given milliseconds without typing.
func (f *fieldBase[T]) LiveDebounce(milliseconds int) T {
	f.live, f.liveDebounce = true, &milliseconds
	return f.self
}

// AfterStateUpdated runs on the server when the user changes the field (it makes the field
// live). The callback reads and sets other fields with u.Get and u.Set:
//
//	alfakit.NewTextInput("title").AfterStateUpdated(func(u *alfakit.StateUpdate) {
//		u.Set("slug", alfakit.Slug(u.Text()))
//	})
func (f *fieldBase[T]) AfterStateUpdated(callback func(u *StateUpdate)) T {
	f.afterUpdated = append(f.afterUpdated, callback)
	return f.self
}

// FormatStateUsing changes a record's value as it is loaded into the form.
func (f *fieldBase[T]) FormatStateUsing(format func(state any, s *Scope) any) T {
	f.formatState = format
	return f.self
}

// DehydrateStateUsing changes the value before it is saved.
func (f *fieldBase[T]) DehydrateStateUsing(dehydrate func(state any, s *Scope) any) T {
	f.dehydrateState = dehydrate
	return f.self
}

// Dehydrated(false) leaves the value out of what is saved; Dehydrated(true) saves it even
// when the field is disabled.
func (f *fieldBase[T]) Dehydrated(dehydrated bool) T {
	f.notSaved = fixed(!dehydrated)
	f.dehydratedForced = dehydrated
	return f.self
}

// DehydratedWhen saves the value only when the condition holds.
func (f *fieldBase[T]) DehydratedWhen(condition Condition) T {
	f.notSaved = func(s *Scope) bool { return !condition(s) }
	return f.self
}

// Rule adds validation rules beyond the field's own:
//
//	alfakit.NewTextInput("slug").Rule(alfakit.NewRule("alpha_dash", rule.AlphaDash))
func (f *fieldBase[T]) Rule(rules ...Rule) T { f.rules = append(f.rules, rules...); return f.self }

// Slot adds items to a content slot (`aboveLabel`, `beforeLabel`, `afterLabel`, `belowLabel`,
// `aboveContent`, `beforeContent`, `afterContent`, `belowContent`, `aboveErrorMessage`,
// `belowErrorMessage`): text, or schema components. Alignment is `start`, `end` or `between`;
// anything else is the default, `end` after the label and `start` elsewhere (PHP
// getSlotAlignment()).
func (f *fieldBase[T]) Slot(name, alignment string, items ...any) T {
	if alignment != "start" && alignment != "end" && alignment != "between" {
		alignment = "start"
		if name == "afterLabel" {
			alignment = "end"
		}
	}
	f.slots = append(f.slots, fieldSlot{name: name, items: items, alignment: alignment})
	return f.self
}

// AboveLabel puts text or components above the label.
func (f *fieldBase[T]) AboveLabel(items ...any) T { return f.Slot("aboveLabel", "", items...) }

// BelowLabel puts text or components below the label.
func (f *fieldBase[T]) BelowLabel(items ...any) T { return f.Slot("belowLabel", "", items...) }

// AboveContent puts text or components above the input.
func (f *fieldBase[T]) AboveContent(items ...any) T { return f.Slot("aboveContent", "", items...) }

// BelowContent puts text or components below the input.
func (f *fieldBase[T]) BelowContent(items ...any) T { return f.Slot("belowContent", "", items...) }

// PrefixAction adds actions before the input.
func (f *fieldBase[T]) PrefixAction(actions ...*Action) T {
	f.prefixActions = append(f.prefixActions, actions...)
	return f.self
}

// SuffixAction adds actions after the input.
func (f *fieldBase[T]) SuffixAction(actions ...*Action) T {
	f.suffixActions = append(f.suffixActions, actions...)
	return f.self
}

// HintAction adds actions beside the hint.
func (f *fieldBase[T]) HintAction(actions ...*Action) T {
	f.hintActions = append(f.hintActions, actions...)
	return f.self
}

// fieldActioned is a field with prefix, suffix or hint actions.
type fieldActioned interface {
	fieldActions() []ActionItem
}

// fieldActions are the field's prefix, suffix and hint actions.
func (f *fieldBase[T]) fieldActions() []ActionItem {
	var items []ActionItem
	for _, actions := range [][]*Action{f.prefixActions, f.suffixActions, f.hintActions} {
		for _, action := range actions {
			items = append(items, action)
		}
	}
	return items
}

// Name is the field's name.
func (f *fieldBase[T]) Name() string { return f.name }

// StatePath is the field's path in the form state.
func (f *fieldBase[T]) StatePath() string {
	if f.statePath != "" {
		return f.statePath
	}
	return f.name
}

// Children: a field has none.
func (f *fieldBase[T]) Children() []Component { return nil }

// Visible reports whether the field is shown for the scope.
func (f *fieldBase[T]) Visible(s *Scope) bool { return !f.hidden.eval(s) }

// IsDisabled reports whether the input is disabled for the scope.
func (f *fieldBase[T]) IsDisabled(s *Scope) bool { return f.disabled.eval(s) }

// IsReadOnly reports whether the field is read-only for the scope.
func (f *fieldBase[T]) IsReadOnly(s *Scope) bool { return f.readOnly.eval(s) }

// IsRequired reports whether the field is required for the scope.
func (f *fieldBase[T]) IsRequired(s *Scope) bool { return f.required.eval(s) }

// IsLive reports whether changes refresh the form on the server.
func (f *fieldBase[T]) IsLive() bool { return f.live || len(f.afterUpdated) > 0 }

// LabelText is the label, or one made from the name.
func (f *fieldBase[T]) LabelText() string {
	if f.label != nil {
		return *f.label
	}
	return LabelFromName(f.name, false)
}

// labelIn is the label in the scope's language (translated with TranslateLabel).
func (f *fieldBase[T]) labelIn(s *Scope) string {
	return translateLabel(s, f.translateLabel, f.LabelText())
}

// baseSchema is the keys every field has (PHP Component::toSchema then Field::toSchema);
// the type adds its own.
func (f *fieldBase[T]) baseSchema(kind string, s *Scope) Map {
	path := f.StatePath()
	disabled := f.IsDisabled(s)
	m := Map{
		"type":      kind,
		"key":       path,
		"name":      f.name,
		"statePath": path,
	}
	putString(m, "id", f.id)
	if !f.hiddenLabel {
		m["label"] = f.labelIn(s)
	}
	putBool(m, "disabled", disabled)
	putValue(m, "columnSpan", spanOf(f.columnSpan))
	putValue(m, "columnStart", spanOf(f.columnStart))
	putValue(m, "columnOrder", spanOf(f.columnOrder))
	if f.grow != nil && !*f.grow {
		m["grow"] = false
	}
	putMap(m, "extraAttributes", f.extraAttributes)
	putMap(m, "meta", f.meta)
	putBool(m, "required", f.required.eval(s) && (f.markedAsRequired == nil || *f.markedAsRequired))
	putBool(m, "readOnly", f.IsReadOnly(s))
	putBool(m, "autofocus", f.autofocus)
	putString(m, "placeholder", f.placeholder)
	putString(m, "helperText", f.helperText)
	putString(m, "hint", f.hint)
	if f.hintIcon != "" {
		m["hintIcon"] = ResolveIcon(f.hintIcon)
	}
	putString(m, "hintColor", f.hintColor)
	putBool(m, "inlineLabel", f.inlineLabel)
	if f.IsLive() {
		live := Map{"onBlur": f.liveOnBlur, "debounce": nil}
		switch {
		case f.liveDebounce != nil:
			live["debounce"] = *f.liveDebounce
		case !f.liveOnBlur:
			live["debounce"] = f.defaultDebounce
		}
		m["live"] = live
	}
	putMap(m, "extraInputAttributes", f.inputAttributes)
	putMap(m, "extraFieldWrapperAttributes", f.wrapperAttribute)
	putBool(m, "allowHtmlValidationMessages", f.htmlMessages)
	putValue(m, "slots", f.slotsSchema(path, s))
	for key, actions := range map[string][]*Action{"prefixActions": f.prefixActions, "suffixActions": f.suffixActions, "hintActions": f.hintActions} {
		if schemas := entryActions(actions, s, disabled); len(schemas) > 0 {
			m[key] = schemas
		}
	}
	return m
}

func (f *fieldBase[T]) slotsSchema(path string, s *Scope) any {
	slots := Map{}
	for _, name := range slotNames {
		for _, slot := range f.slots {
			if slot.name != name {
				continue
			}
			items := []Map{}
			for i, item := range slot.items {
				key := path + "::" + name + "." + strconv.Itoa(i)
				var component Map
				switch v := item.(type) {
				case string:
					component = Map{"type": "Text", "key": key, "content": v}
				case Component:
					if !v.Visible(s) {
						continue
					}
					component = v.ToSchema(&SchemaContext{Scope: s, Key: key})
					component["key"] = key
				default:
					continue
				}
				items = append(items, Map{"component": component})
			}
			if len(items) > 0 {
				slots[name] = Map{"items": items, "alignment": slot.alignment}
			}
		}
	}
	if len(slots) == 0 {
		return nil
	}
	return slots
}

// baseDefault is the default state, or fallback.
func (f *fieldBase[T]) baseDefault(fallback any) any {
	if f.hasDefault {
		return f.defaultValue
	}
	return fallback
}

// baseRules are `required`/`nullable`, the field type's own rules, then the extra rules
// (PHP: required, type rules, then `rules()`).
func (f *fieldBase[T]) baseRules(s *Scope, own ...Rule) FieldRules {
	rules := FieldRules{Label: f.labelIn(s), Required: f.required.eval(s)}
	rules.Add(own...)
	if f.unique != nil {
		rules.Add(f.unique.rule(f.name, s))
	}
	rules.Add(f.rules...)
	return rules
}

// keep reports whether the value is saved.
func (f *fieldBase[T]) keep(s *Scope) bool {
	return !f.notSaved.eval(s)
}

// fieldState is what the form asks of every field besides the Field interface; fieldBase
// implements it, so every field type has it.
type fieldState interface {
	IsDisabled(s *Scope) bool
	IsReadOnly(s *Scope) bool
	IsLive() bool
	dehydratedWhenDisabled() bool
	formatHydrated(value any, s *Scope) any
	beforeDehydrate(value any, s *Scope) any
	afterStateUpdated(u *StateUpdate)
}

func (f *fieldBase[T]) dehydratedWhenDisabled() bool { return f.dehydratedForced }

func (f *fieldBase[T]) formatHydrated(value any, s *Scope) any {
	if f.formatState != nil {
		return f.formatState(value, s)
	}
	return value
}

func (f *fieldBase[T]) beforeDehydrate(value any, s *Scope) any {
	if f.dehydrateState != nil {
		return f.dehydrateState(value, s)
	}
	return value
}

func (f *fieldBase[T]) afterStateUpdated(u *StateUpdate) {
	for _, callback := range f.afterUpdated {
		callback(u)
	}
}

// merged adds attributes to a map (nil-safe); `class` values are joined.
func merged(into, attributes Map) Map {
	if into == nil {
		into = Map{}
	}
	for key, value := range attributes {
		earlier, set := into[key]
		set = set && earlier != nil
		switch {
		case key == "class" && set:
			into[key] = joinClasses(earlier, value)
		case key == "class" && isClassList(value):
			into[key] = cssClasses(value)
		case key == "style" && set:
			first, ok1 := earlier.(string)
			second, ok2 := value.(string)
			if ok1 && ok2 {
				into[key] = joinStyles(first, second)
			} else {
				into[key] = value
			}
		default:
			into[key] = value
		}
	}
	return into
}

// isClassList reports whether a class value is a list or a map (Blade's @class).
func isClassList(value any) bool {
	switch value.(type) {
	case []any, []string, map[string]any, map[string]bool:
		return true
	}
	return false
}

// cssClasses is Laravel's Arr::toCssClasses: a list's names, a map's names whose value is
// truthy (PHP) (in name order: Go maps have none of their own), joined by spaces.
func cssClasses(value any) string {
	var classes []string
	addMap := func(m map[string]any) {
		for _, name := range slices.Sorted(maps.Keys(m)) {
			if !phpEmpty(m[name]) {
				classes = append(classes, name)
			}
		}
	}
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if text, ok := scalarText(item); ok {
				classes = append(classes, text)
			}
		}
	case []string:
		classes = append(classes, v...)
	case map[string]any:
		addMap(v)
	case map[string]bool:
		for _, name := range slices.Sorted(maps.Keys(v)) {
			if v[name] {
				classes = append(classes, name)
			}
		}
	default:
		text, _ := scalarText(value)
		return text
	}
	return strings.Join(classes, " ")
}

// joinClasses is PHP Attributes::joinClasses: both class values' names, without duplicates.
func joinClasses(first, second any) string {
	var classes []string
	for _, value := range []any{first, second} {
		for _, name := range strings.Fields(cssClasses(value)) {
			if !slices.Contains(classes, name) {
				classes = append(classes, name)
			}
		}
	}
	return strings.Join(classes, " ")
}

// joinStyles is PHP Attributes::joinStyles: the earlier style without its trailing `;`,
// then `; ` and the later one.
func joinStyles(first, second string) string {
	first = strings.TrimRight(strings.TrimSpace(first), ";")
	switch {
	case first == "":
		return strings.TrimSpace(second)
	case second == "":
		return first
	}
	return first + "; " + strings.TrimSpace(second)
}

// affixes are text or icons before and after an input (PHP HasAffixes), for text-like
// fields. The type's constructor sets affixSelf.
type affixes[T any] struct {
	affixSelf       T
	prefix          string
	suffix          string
	prefixIcon      string
	suffixIcon      string
	prefixIconColor string
	suffixIconColor string
}

// Prefix is text before the input.
func (a *affixes[T]) Prefix(text string) T { a.prefix = text; return a.affixSelf }

// Suffix is text after the input.
func (a *affixes[T]) Suffix(text string) T { a.suffix = text; return a.affixSelf }

// PrefixIcon is an icon before the input (a Lucide or `heroicon-o-*` name).
func (a *affixes[T]) PrefixIcon(icon string) T { a.prefixIcon = icon; return a.affixSelf }

// SuffixIcon is an icon after the input.
func (a *affixes[T]) SuffixIcon(icon string) T { a.suffixIcon = icon; return a.affixSelf }

// PrefixIconColor is the prefix icon's color.
func (a *affixes[T]) PrefixIconColor(color string) T { a.prefixIconColor = color; return a.affixSelf }

// SuffixIconColor is the suffix icon's color.
func (a *affixes[T]) SuffixIconColor(color string) T { a.suffixIconColor = color; return a.affixSelf }

func (a *affixes[T]) affixSchema(m Map) {
	putString(m, "prefix", a.prefix)
	putString(m, "suffix", a.suffix)
	if a.prefixIcon != "" {
		m["prefixIcon"] = ResolveIcon(a.prefixIcon)
	}
	if a.suffixIcon != "" {
		m["suffixIcon"] = ResolveIcon(a.suffixIcon)
	}
	putString(m, "prefixIconColor", a.prefixIconColor)
	putString(m, "suffixIconColor", a.suffixIconColor)
}

package alfakit

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/validation"
)

// Editable cells: ToggleColumn, CheckboxColumn, TextInputColumn and SelectColumn. The
// renderer posts a new value to the table's cell endpoint (`_alfakit/table/cell`), which
// checks it (disabled, options, rules) and saves it through the data source, or through
// UpdateStateUsing.

// stateCast is how a posted value becomes the saved one.
type stateCast int

const (
	castBoolean stateCast = iota
	castText
	castNumber
	castChoice
)

// editable is the inline editing of a column.
type editable struct {
	disabled    func(c *Cell) bool
	rules       []Rule
	before      []func(state any, r *Record)
	after       []func(state any, r *Record)
	updateUsing func(ctx context.Context, r *Record, state any) error
	cast        stateCast
}

// editableColumn is a column the cell endpoint can save.
type editableColumn interface {
	Column
	editing() *editable
}

// choiceColumn checks a new value against its options.
type choiceColumn interface {
	validateChoice(state any, c *columnContext) string
}

// relationColumn loads a relationship's options before rendering.
type relationColumn interface {
	relationsToPreload() []string
}

func (e *editable) isDisabled(c *Cell) bool { return e.disabled != nil && e.disabled(c) }

// castState is the posted value as it is saved.
func (e *editable) castState(state any) any {
	switch e.cast {
	case castBoolean:
		return phpTruthy(state)
	case castText, castNumber, castChoice:
		if state == "" {
			return nil
		}
	}
	if text, ok := state.(string); ok && e.cast == castNumber {
		if n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil {
			return f
		}
	}
	return state
}

// editableBase gives an editable column the editing builder methods.
type editableBase[T any] struct {
	owner T
	edit  editable
}

func (e *editableBase[T]) editing() *editable { return &e.edit }

// Disabled makes every cell read-only.
func (e *editableBase[T]) Disabled() T {
	e.edit.disabled = func(*Cell) bool { return true }
	return e.owner
}

// DisabledWhen makes the cells of the records the condition accepts read-only.
func (e *editableBase[T]) DisabledWhen(condition func(c *Cell) bool) T {
	e.edit.disabled = condition
	return e.owner
}

// Rules are validation rules of a new value (`alfakit.NewRule("max:10", rule.Max(10))`).
func (e *editableBase[T]) Rules(rules ...Rule) T {
	e.edit.rules = append(e.edit.rules, rules...)
	return e.owner
}

// BeforeStateUpdated runs before a new value is saved.
func (e *editableBase[T]) BeforeStateUpdated(hook func(state any, r *Record)) T {
	e.edit.before = append(e.edit.before, hook)
	return e.owner
}

// AfterStateUpdated runs after a new value is saved.
func (e *editableBase[T]) AfterStateUpdated(hook func(state any, r *Record)) T {
	e.edit.after = append(e.edit.after, hook)
	return e.owner
}

// UpdateStateUsing saves a new value itself instead of updating the column.
func (e *editableBase[T]) UpdateStateUsing(save func(ctx context.Context, r *Record, state any) error) T {
	e.edit.updateUsing = save
	return e.owner
}

func disabledProp(e *editable, cell *Cell) Map {
	m := Map{}
	putBool(m, "disabled", e.isDisabled(cell))
	return m
}

// ToggleColumn is a switch per record, saved as it is flipped. PHP:
// Tables\Columns\ToggleColumn.
type ToggleColumn struct {
	columnBase[*ToggleColumn]
	editableBase[*ToggleColumn]

	onColor, offColor, onIcon, offIcon string
}

// NewToggleColumn returns a toggle column for a boolean attribute.
func NewToggleColumn(name string) *ToggleColumn {
	c := &ToggleColumn{}
	c.columnBase = newColumnBase(c, name)
	c.editableBase = editableBase[*ToggleColumn]{owner: c, edit: editable{cast: castBoolean}}
	return c
}

// ColumnType is "ToggleColumn".
func (c *ToggleColumn) ColumnType() string { return "ToggleColumn" }

// OnColor is the switch's color when on.
func (c *ToggleColumn) OnColor(color string) *ToggleColumn { c.onColor = color; return c }

// OffColor is the switch's color when off.
func (c *ToggleColumn) OffColor(color string) *ToggleColumn { c.offColor = color; return c }

// OnIcon is the switch's icon when on.
func (c *ToggleColumn) OnIcon(icon string) *ToggleColumn { c.onIcon = icon; return c }

// OffIcon is the switch's icon when off.
func (c *ToggleColumn) OffIcon(icon string) *ToggleColumn { c.offIcon = icon; return c }

func (c *ToggleColumn) schemaProps(*columnContext) Map {
	m := Map{"editable": true}
	putString(m, "onColor", c.onColor)
	putString(m, "offColor", c.offColor)
	putString(m, "onIcon", c.onIcon)
	putString(m, "offIcon", c.offIcon)
	return m
}

func (c *ToggleColumn) format(cell *Cell) any { return phpTruthy(cell.State) }

func (c *ToggleColumn) cellProps(cell *Cell, _ *columnContext) Map {
	return disabledProp(&c.edit, cell)
}

// CheckboxColumn is a checkbox per record, saved as it is ticked. PHP:
// Tables\Columns\CheckboxColumn.
type CheckboxColumn struct {
	columnBase[*CheckboxColumn]
	editableBase[*CheckboxColumn]
}

// NewCheckboxColumn returns a checkbox column for a boolean attribute.
func NewCheckboxColumn(name string) *CheckboxColumn {
	c := &CheckboxColumn{}
	c.columnBase = newColumnBase(c, name)
	c.editableBase = editableBase[*CheckboxColumn]{owner: c, edit: editable{cast: castBoolean}}
	return c
}

// ColumnType is "CheckboxColumn".
func (c *CheckboxColumn) ColumnType() string { return "CheckboxColumn" }

func (c *CheckboxColumn) schemaProps(*columnContext) Map { return Map{"editable": true} }

func (c *CheckboxColumn) format(cell *Cell) any { return phpTruthy(cell.State) }

func (c *CheckboxColumn) cellProps(cell *Cell, _ *columnContext) Map {
	return disabledProp(&c.edit, cell)
}

// TextInputColumn is a text field per record, saved when it changes. PHP:
// Tables\Columns\TextInputColumn.
type TextInputColumn struct {
	columnBase[*TextInputColumn]
	editableBase[*TextInputColumn]

	inputType       string
	placeholder     string
	inputMode       string
	step            any
	prefixIcon      string
	prefixIconColor string
	suffixIcon      string
	suffixIconColor string
	prefix          func(c *Cell) string
	suffix          func(c *Cell) string
}

// NewTextInputColumn returns a text input column for an attribute.
func NewTextInputColumn(name string) *TextInputColumn {
	c := &TextInputColumn{inputType: "text"}
	c.columnBase = newColumnBase(c, name)
	c.editableBase = editableBase[*TextInputColumn]{owner: c, edit: editable{cast: castText}}
	return c
}

// ColumnType is "TextInputColumn".
func (c *TextInputColumn) ColumnType() string { return "TextInputColumn" }

// Type is the input's `type` (`text`, `number`, `email`, …); `number` saves numbers.
func (c *TextInputColumn) Type(inputType string) *TextInputColumn {
	c.inputType = inputType
	c.edit.cast = castText
	if inputType == "number" {
		c.edit.cast = castNumber
	}
	return c
}

// Placeholder is shown in an empty input.
func (c *TextInputColumn) Placeholder(text string) *TextInputColumn { c.placeholder = text; return c }

// InputMode is the input's `inputmode` (`decimal`, `numeric`, …).
func (c *TextInputColumn) InputMode(mode string) *TextInputColumn { c.inputMode = mode; return c }

// Step is a number input's step.
func (c *TextInputColumn) Step(step any) *TextInputColumn { c.step = step; return c }

// PrefixIcon is an icon before the input.
func (c *TextInputColumn) PrefixIcon(icon string) *TextInputColumn { c.prefixIcon = icon; return c }

// PrefixIconColor is the prefix icon's color.
func (c *TextInputColumn) PrefixIconColor(color string) *TextInputColumn {
	c.prefixIconColor = color
	return c
}

// SuffixIcon is an icon after the input.
func (c *TextInputColumn) SuffixIcon(icon string) *TextInputColumn { c.suffixIcon = icon; return c }

// SuffixIconColor is the suffix icon's color.
func (c *TextInputColumn) SuffixIconColor(color string) *TextInputColumn {
	c.suffixIconColor = color
	return c
}

// Prefix is text before the input.
func (c *TextInputColumn) Prefix(prefix string) *TextInputColumn {
	c.prefix = func(*Cell) string { return prefix }
	return c
}

// PrefixUsing is a prefix per record.
func (c *TextInputColumn) PrefixUsing(prefix func(c *Cell) string) *TextInputColumn {
	c.prefix = prefix
	return c
}

// Suffix is text after the input.
func (c *TextInputColumn) Suffix(suffix string) *TextInputColumn {
	c.suffix = func(*Cell) string { return suffix }
	return c
}

// SuffixUsing is a suffix per record.
func (c *TextInputColumn) SuffixUsing(suffix func(c *Cell) string) *TextInputColumn {
	c.suffix = suffix
	return c
}

func (c *TextInputColumn) schemaProps(*columnContext) Map {
	m := Map{"editable": true, "inputType": c.inputType}
	putString(m, "placeholder", c.placeholder)
	putString(m, "inputMode", c.inputMode)
	putValue(m, "step", c.step)
	putString(m, "prefixIcon", c.prefixIcon)
	putString(m, "prefixIconColor", c.prefixIconColor)
	putString(m, "suffixIcon", c.suffixIcon)
	putString(m, "suffixIconColor", c.suffixIconColor)
	return m
}

func (c *TextInputColumn) cellProps(cell *Cell, _ *columnContext) Map {
	m := disabledProp(&c.edit, cell)
	if c.prefix != nil {
		putString(m, "prefix", c.prefix(cell))
	}
	if c.suffix != nil {
		putString(m, "suffix", c.suffix(cell))
	}
	return m
}

// ColumnOption is an option of a SelectColumn.
type ColumnOption struct {
	Value       string
	Label       string
	Description string
	Icon        string
	Color       string
	Disabled    bool
}

// SelectColumn is a select per record, saved when another option is chosen. PHP:
// Tables\Columns\SelectColumn.
type SelectColumn struct {
	columnBase[*SelectColumn]
	editableBase[*SelectColumn]

	options               []ColumnOption
	relationship          string
	placeholder           string
	selectablePlaceholder bool
	native                bool
	searchableOptions     bool
	optionsLimit          int
	allowOptionsHTML      bool
	ignoreRecord          bool
	messages              map[string]string
	optionsSearchDebounce int
	noWrapOptionLabels    bool
}

// NewSelectColumn returns a select column for an attribute.
func NewSelectColumn(name string) *SelectColumn {
	c := &SelectColumn{selectablePlaceholder: true, native: true, optionsLimit: 50, messages: map[string]string{}}
	c.columnBase = newColumnBase(c, name)
	c.editableBase = editableBase[*SelectColumn]{owner: c, edit: editable{cast: castChoice}}
	return c
}

// ColumnType is "SelectColumn".
func (c *SelectColumn) ColumnType() string { return "SelectColumn" }

// Options are the choices: `Options(alfakit.Option{Value: "draft", Label: "Draft"}, …)`.
func (c *SelectColumn) Options(options ...Option) *SelectColumn {
	c.options = nil
	for _, option := range options {
		c.options = append(c.options, ColumnOption{Value: phpString(option.Value), Label: option.Label})
	}
	return c
}

// RichOptions are choices with descriptions, icons, colors or disabled ones.
func (c *SelectColumn) RichOptions(options ...ColumnOption) *SelectColumn {
	c.options = options
	return c
}

// OptionsRelationship takes the choices from a belongs-to relationship of the data source
// (`category`), loaded with the page.
func (c *SelectColumn) OptionsRelationship(relation string) *SelectColumn {
	c.relationship = relation
	return c
}

// Placeholder is the empty choice's label.
func (c *SelectColumn) Placeholder(text string) *SelectColumn { c.placeholder = text; return c }

// SelectablePlaceholder lets the user choose the empty choice (default true).
func (c *SelectColumn) SelectablePlaceholder(selectable bool) *SelectColumn {
	c.selectablePlaceholder = selectable
	return c
}

// Native uses the browser's select (default true) or AlfaKit's combobox (false).
func (c *SelectColumn) Native(native bool) *SelectColumn { c.native = native; return c }

// SearchableOptions lets the combobox search its options.
func (c *SelectColumn) SearchableOptions() *SelectColumn { c.searchableOptions = true; return c }

// OptionsLimit is how many options a search shows (default 50).
func (c *SelectColumn) OptionsLimit(limit int) *SelectColumn { c.optionsLimit = limit; return c }

// AllowOptionsHTML renders option labels as HTML in the combobox.
func (c *SelectColumn) AllowOptionsHTML() *SelectColumn { c.allowOptionsHTML = true; return c }

// IgnoreRecord keeps a record from choosing itself (self relationships).
func (c *SelectColumn) IgnoreRecord() *SelectColumn { c.ignoreRecord = true; return c }

// LoadingMessage is the combobox's loading text.
func (c *SelectColumn) LoadingMessage(text string) *SelectColumn {
	c.messages["loadingMessage"] = text
	return c
}

// NoOptionsMessage is the combobox's text without options.
func (c *SelectColumn) NoOptionsMessage(text string) *SelectColumn {
	c.messages["noOptionsMessage"] = text
	return c
}

// NoSearchResultsMessage is the combobox's text when a search finds nothing.
func (c *SelectColumn) NoSearchResultsMessage(text string) *SelectColumn {
	c.messages["noSearchResultsMessage"] = text
	return c
}

// SearchPrompt is the combobox's search prompt.
func (c *SelectColumn) SearchPrompt(text string) *SelectColumn {
	c.messages["searchPrompt"] = text
	return c
}

// SearchingMessage is the combobox's text while searching.
func (c *SelectColumn) SearchingMessage(text string) *SelectColumn {
	c.messages["searchingMessage"] = text
	return c
}

// OptionsSearchDebounce is how long a search waits after typing, in milliseconds.
func (c *SelectColumn) OptionsSearchDebounce(milliseconds int) *SelectColumn {
	c.optionsSearchDebounce = milliseconds
	return c
}

// WrapOptionLabels wraps long option labels (default true).
func (c *SelectColumn) WrapOptionLabels(wrap bool) *SelectColumn {
	c.noWrapOptionLabels = !wrap
	return c
}

func (c *SelectColumn) allOptions(ctx *columnContext) []ColumnOption {
	if c.relationship == "" {
		return c.options
	}
	var options []ColumnOption
	if ctx != nil {
		for _, option := range ctx.relationOptions[c.relationship] {
			options = append(options, ColumnOption{Value: phpString(option.Value), Label: option.Label})
		}
	}
	return options
}

func (c *SelectColumn) relationsToPreload() []string {
	if c.relationship == "" {
		return nil
	}
	return []string{c.relationship}
}

func (c *SelectColumn) schemaProps(ctx *columnContext) Map {
	options := []Map{}
	for _, option := range c.allOptions(ctx) {
		entry := Map{"value": option.Value, "label": option.Label}
		putString(entry, "description", option.Description)
		putString(entry, "icon", option.Icon)
		putString(entry, "color", option.Color)
		putBool(entry, "disabled", option.Disabled)
		options = append(options, entry)
	}
	m := Map{"editable": true, "options": options, "selectablePlaceholder": c.selectablePlaceholder}
	putString(m, "placeholder", c.placeholder)
	if !c.native {
		m["native"] = false
	}
	putBool(m, "searchableOptions", c.searchableOptions)
	if c.searchableOptions {
		m["optionsLimit"] = max(c.optionsLimit, 1)
	}
	putBool(m, "allowOptionsHtml", !c.native && c.allowOptionsHTML)
	putBool(m, "ignoreRecord", c.ignoreRecord)
	if !c.native {
		for key, text := range c.messages {
			putString(m, key, text)
		}
		if c.optionsSearchDebounce > 0 {
			m["optionsSearchDebounce"] = c.optionsSearchDebounce
		}
		if c.noWrapOptionLabels {
			m["wrapOptionLabels"] = false
		}
	}
	return m
}

func (c *SelectColumn) cellProps(cell *Cell, _ *columnContext) Map {
	return disabledProp(&c.edit, cell)
}

// validateChoice refuses a value that is not an enabled option ("" when it is valid).
func (c *SelectColumn) validateChoice(state any, ctx *columnContext) string {
	if isBlank(state) {
		return ""
	}
	text := phpString(state)
	for _, option := range c.allOptions(ctx) {
		if option.Value == text && !option.Disabled {
			return ""
		}
	}
	label := strings.ToLower(c.LabelText())
	if line, ok := translatorOf(ctx.scope).ValidationMessage("in", validation.Text); ok {
		return replacePlaceholders(line, []string{"attribute", label})
	}
	return "The selected " + label + " is invalid."
}

// TableError is a refused table request: Status is the HTTP status the endpoints answer
// (403 disabled cell, 404 unknown column or record, 422 invalid value or selection) and
// Message, when set, the validation message.
type TableError struct {
	Status  int
	Message string
}

func (e *TableError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return http.StatusText(e.Status)
}

// UpdateCell saves a new value of an editable column's cell: it refuses unknown, hidden
// and disabled columns and non-scalar values, checks a select column's options and the
// column's rules, casts the value, runs the hooks and saves it through UpdateStateUsing or
// the data source. It answers the saved value, or a *TableError.
func (t *Table) UpdateCell(ctx context.Context, source DataSource, s *Scope, name string, record *Record, state any) (any, error) {
	column, ok := t.Column(name).(editableColumn)
	if !ok || column.IsHidden(s) {
		return nil, &TableError{Status: http.StatusNotFound}
	}
	scope := s.WithRecord(record)
	edit := column.editing()
	if edit.isDisabled(&Cell{Record: record, State: columnState(column, record, scope, RowLoop{}), Scope: scope}) {
		return nil, &TableError{Status: http.StatusForbidden}
	}
	// A cell holds one value: lists and objects only come from tampered requests.
	if state != nil && !isScalar(state) {
		return nil, &TableError{Status: http.StatusUnprocessableEntity}
	}
	if choices, ok := column.(choiceColumn); ok {
		c, err := t.context(ctx, s, source)
		if err != nil {
			return nil, err
		}
		if message := choices.validateChoice(state, c); message != "" {
			return nil, &TableError{Status: http.StatusUnprocessableEntity, Message: message}
		}
	}
	state = edit.castState(state)
	if len(edit.rules) > 0 {
		invalid, err := ValidateIn(ctx, translatorOf(s), map[string]any{"state": state}, map[string]FieldRules{"state": {Label: strings.ToLower(column.LabelText()), Rules: edit.rules}})
		if err != nil {
			return nil, err
		}
		if messages := FirstMessages(invalid); messages["state"] != "" {
			return nil, &TableError{Status: http.StatusUnprocessableEntity, Message: messages["state"]}
		}
	}
	for _, hook := range edit.before {
		hook(state, record)
	}
	var err error
	if edit.updateUsing != nil {
		err = edit.updateUsing(ctx, record, state)
	} else {
		err = source.Update(ctx, record.Key, map[string]any{column.Name(): state})
	}
	if err != nil {
		return nil, err
	}
	for _, hook := range edit.after {
		hook(state, record)
	}
	return state, nil
}

// tableErrorOf is the *TableError in err, if any.
func tableErrorOf(err error) (*TableError, bool) {
	var refused *TableError
	return refused, errors.As(err, &refused)
}

package alfakit

import "go.laravel.com/validation/rule"

// textYes and textNo are the labels of a boolean choice.
const (
	textYes = phraseMark + "forms.select.boolean.true"
	textNo  = phraseMark + "forms.select.boolean.false"
)

// yesNo are a boolean choice's options.
func yesNo(yes, no string) []Option {
	return []Option{{Value: "1", Label: yes}, {Value: "0", Label: no}}
}

// Radio is a list of radio buttons. PHP: Forms\Components\Radio.
type Radio struct {
	fieldBase[*Radio]
	choiceOptions[*Radio]

	inline  bool
	boolean bool
}

// NewRadio returns radio buttons for a state path.
func NewRadio(name string) *Radio {
	f := &Radio{}
	f.fieldBase = newChoiceBase(f, name)
	f.optionSelf = f
	return f
}

// ComponentType is "Radio".
func (f *Radio) ComponentType() string { return "Radio" }

// Inline puts the buttons on one line.
func (f *Radio) Inline() *Radio { f.inline = true; return f }

// Boolean offers Yes (1) and No (0), saved as a boolean.
func (f *Radio) Boolean() *Radio { return f.BooleanLabels(textYes, textNo) }

// BooleanLabels offers a boolean choice with its own labels.
func (f *Radio) BooleanLabels(yes, no string) *Radio {
	f.boolean = true
	return f.Options(yesNo(yes, no)...)
}

// ToSchema is the radio buttons in the schema contract.
func (f *Radio) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("Radio", c.Scope)
	m["options"] = f.optionsSchema(f.optionEntries(c.Scope), allOptionDetails)
	putBool(m, "inline", f.inline)
	return m
}

// DefaultState is the default, or null.
func (f *Radio) DefaultState(*Scope) any { return f.baseDefault(nil) }

// Hydrate reads the record's value (a stored boolean as "1" or "0").
func (f *Radio) Hydrate(r *Record, _ *Scope) any {
	return hydrateSingle(r.Get(f.StatePath()), f.boolean)
}

// Dehydrate saves the choice (null when empty, a boolean for a boolean choice).
func (f *Radio) Dehydrate(value any, s *Scope) (any, bool) {
	return dehydrateSingle(value, f.boolean), f.keep(s)
}

// Rules accept only the enabled options (`in:`).
func (f *Radio) Rules(s *Scope) FieldRules {
	var own []Rule
	if entries := f.optionEntries(s); len(entries) > 0 {
		own = append(own, inRule(f.enabledValues(entries)))
	}
	return f.baseRules(s, own...)
}

// CheckboxList is a list of check boxes; the state is the list of checked values.
// PHP: Forms\Components\CheckboxList.
type CheckboxList struct {
	fieldBase[*CheckboxList]
	choiceOptions[*CheckboxList]

	searchable       bool
	noResults        string
	searchPrompt     string
	searchDebounce   *int
	bulkToggleable   bool
	inline           bool
	gridColumns      *int
	gridDirection    string
	allowHTML        bool
	selectAllLabel   string
	deselectAllLabel string
}

// NewCheckboxList returns a check box list for a state path.
func NewCheckboxList(name string) *CheckboxList {
	f := &CheckboxList{}
	f.fieldBase = newChoiceBase(f, name)
	f.optionSelf = f
	return f
}

// ComponentType is "CheckboxList".
func (f *CheckboxList) ComponentType() string { return "CheckboxList" }

// Searchable shows a search box that filters the options in the browser.
func (f *CheckboxList) Searchable() *CheckboxList { f.searchable = true; return f }

// NoSearchResultsMessage is shown when a search finds nothing.
func (f *CheckboxList) NoSearchResultsMessage(message string) *CheckboxList {
	f.noResults = message
	return f
}

// SearchPrompt is the search box's placeholder.
func (f *CheckboxList) SearchPrompt(message string) *CheckboxList { f.searchPrompt = message; return f }

// SearchDebounce is how long to wait after typing before filtering, in milliseconds.
func (f *CheckboxList) SearchDebounce(milliseconds int) *CheckboxList {
	f.searchDebounce = &milliseconds
	return f
}

// BulkToggleable shows "Select all" / "Deselect all".
func (f *CheckboxList) BulkToggleable() *CheckboxList { f.bulkToggleable = true; return f }

// SelectAllLabel renames "Select all".
func (f *CheckboxList) SelectAllLabel(label string) *CheckboxList { f.selectAllLabel = label; return f }

// DeselectAllLabel renames "Deselect all".
func (f *CheckboxList) DeselectAllLabel(label string) *CheckboxList {
	f.deselectAllLabel = label
	return f
}

// Inline puts the boxes on one line.
func (f *CheckboxList) Inline() *CheckboxList { f.inline = true; return f }

// Columns lays the boxes out in a grid of columns.
func (f *CheckboxList) Columns(columns int) *CheckboxList { f.gridColumns = &columns; return f }

// GridDirection fills the grid by `row` or `column`.
func (f *CheckboxList) GridDirection(direction string) *CheckboxList {
	f.gridDirection = direction
	return f
}

// AllowHTML renders the option labels as HTML.
func (f *CheckboxList) AllowHTML() *CheckboxList { f.allowHTML = true; return f }

// ToSchema is the check box list in the schema contract.
func (f *CheckboxList) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("CheckboxList", c.Scope)
	m["options"] = f.optionsSchema(f.optionEntries(c.Scope), optionDetails{descriptions: true})
	putBool(m, "searchable", f.searchable)
	putString(m, "noSearchResultsMessage", f.noResults)
	putString(m, "searchPrompt", f.searchPrompt)
	putInt(m, "searchDebounce", f.searchDebounce)
	putBool(m, "bulkToggleable", f.bulkToggleable)
	putBool(m, "inline", f.inline)
	putInt(m, "gridColumns", f.gridColumns)
	putString(m, "gridDirection", f.gridDirection)
	putBool(m, "allowHtml", f.allowHTML)
	if f.selectAllLabel != "" {
		m["selectAllAction"] = Map{"label": f.selectAllLabel}
	}
	if f.deselectAllLabel != "" {
		m["deselectAllAction"] = Map{"label": f.deselectAllLabel}
	}
	return m
}

// DefaultState is the default, or an empty list.
func (f *CheckboxList) DefaultState(*Scope) any { return f.baseDefault([]any{}) }

// Hydrate reads the record's list (or its JSON).
func (f *CheckboxList) Hydrate(r *Record, _ *Scope) any { return toList(r.Get(f.StatePath())) }

// Dehydrate saves the checked values as a list.
func (f *CheckboxList) Dehydrate(value any, s *Scope) (any, bool) { return toList(value), f.keep(s) }

// Rules are `array`, and each checked value must be an enabled option.
func (f *CheckboxList) Rules(s *Scope) FieldRules {
	own := []Rule{NewRule("array", isArray)}
	if entries := f.optionEntries(s); len(entries) > 0 {
		own = append(own, Rule{Check: oneOf(f.enabledValues(entries))})
	}
	return f.baseRules(s, own...)
}

// ToggleButtons is a row of buttons, one per option; one or several may be on.
// PHP: Forms\Components\ToggleButtons.
type ToggleButtons struct {
	fieldBase[*ToggleButtons]
	choiceOptions[*ToggleButtons]

	multiple      bool
	inline        bool
	grouped       bool
	boolean       bool
	iconsOnly     bool
	tooltips      map[string]string
	size          string
	fullWidth     bool
	gridColumns   *int
	gridDirection string
}

// NewToggleButtons returns toggle buttons for a state path.
func NewToggleButtons(name string) *ToggleButtons {
	f := &ToggleButtons{}
	f.fieldBase = newChoiceBase(f, name)
	f.optionSelf = f
	return f
}

// ComponentType is "ToggleButtons".
func (f *ToggleButtons) ComponentType() string { return "ToggleButtons" }

// Multiple lets several buttons be on; the state is a list.
func (f *ToggleButtons) Multiple() *ToggleButtons { f.multiple = true; return f }

// Inline puts the buttons on one line.
func (f *ToggleButtons) Inline() *ToggleButtons { f.inline = true; return f }

// Grouped joins the buttons into one control.
func (f *ToggleButtons) Grouped() *ToggleButtons { f.grouped = true; return f }

// Boolean offers Yes (1) and No (0), saved as a boolean.
func (f *ToggleButtons) Boolean() *ToggleButtons { return f.BooleanLabels(textYes, textNo) }

// BooleanLabels offers a boolean choice with its own labels.
func (f *ToggleButtons) BooleanLabels(yes, no string) *ToggleButtons {
	f.boolean = true
	return f.Options(yesNo(yes, no)...)
}

// HiddenButtonLabels shows the icons only.
func (f *ToggleButtons) HiddenButtonLabels() *ToggleButtons { f.iconsOnly = true; return f }

// Tooltips are shown over the buttons, by option value.
func (f *ToggleButtons) Tooltips(tooltips map[string]string) *ToggleButtons {
	f.tooltips = tooltips
	return f
}

// Size is the buttons' size (`xs`, `sm`, `md`, `lg`).
func (f *ToggleButtons) Size(size string) *ToggleButtons { f.size = size; return f }

// FullWidth stretches the buttons over the row.
func (f *ToggleButtons) FullWidth() *ToggleButtons { f.fullWidth = true; return f }

// Columns lays the buttons out in a grid of columns.
func (f *ToggleButtons) Columns(columns int) *ToggleButtons { f.gridColumns = &columns; return f }

// GridDirection fills the grid by `row` or `column`.
func (f *ToggleButtons) GridDirection(direction string) *ToggleButtons {
	f.gridDirection = direction
	return f
}

// ToSchema is the toggle buttons in the schema contract.
func (f *ToggleButtons) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("ToggleButtons", c.Scope)
	options := f.optionsSchema(f.optionEntries(c.Scope), optionDetails{icons: true, colors: true})
	if f.boolean {
		for _, option := range options {
			color, icon := "", ""
			switch option["value"] {
			case "1":
				color, icon = "success", "check"
			case "0":
				color, icon = "danger", "x"
			}
			if _, ok := option["color"]; !ok && color != "" {
				option["color"] = color
			}
			if _, ok := option["icon"]; !ok && icon != "" {
				option["icon"] = icon
			}
		}
	}
	m["options"] = options
	putBool(m, "multiple", f.multiple)
	putBool(m, "inline", f.grouped || f.inline)
	putBool(m, "grouped", f.grouped)
	putBool(m, "boolean", f.boolean)
	putBool(m, "iconsOnly", f.iconsOnly)
	if len(f.tooltips) > 0 {
		m["tooltips"] = f.tooltips
	}
	putString(m, "size", f.size)
	putBool(m, "fullWidth", f.fullWidth)
	putInt(m, "gridColumns", f.gridColumns)
	putString(m, "gridDirection", f.gridDirection)
	return m
}

// DefaultState is the default, or null ([] when multiple).
func (f *ToggleButtons) DefaultState(*Scope) any {
	if f.multiple {
		return f.baseDefault([]any{})
	}
	return f.baseDefault(nil)
}

// Hydrate reads the record's value (a list when multiple).
func (f *ToggleButtons) Hydrate(r *Record, _ *Scope) any {
	value := r.Get(f.StatePath())
	if f.multiple {
		return toList(value)
	}
	return hydrateSingle(value, f.boolean)
}

// Dehydrate saves the choice (a list when multiple, a boolean for a boolean choice).
func (f *ToggleButtons) Dehydrate(value any, s *Scope) (any, bool) {
	if f.multiple {
		return toList(value), f.keep(s)
	}
	return dehydrateSingle(value, f.boolean), f.keep(s)
}

// Rules accept only the enabled options.
func (f *ToggleButtons) Rules(s *Scope) FieldRules {
	var own []Rule
	entries := f.optionEntries(s)
	switch {
	case f.multiple:
		own = append(own, NewRule("array", isArray))
		if len(entries) > 0 {
			own = append(own, Rule{Check: oneOf(f.enabledValues(entries))})
		}
	case f.boolean:
		own = append(own, NewRule("boolean", rule.Boolean))
	case len(entries) > 0:
		own = append(own, inRule(f.enabledValues(entries)))
	}
	return f.baseRules(s, own...)
}

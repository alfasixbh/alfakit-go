package alfakit

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// Option is one choice of a select. Values are sent to the browser as text.
type Option struct {
	Value any
	Label string
}

// Select is a dropdown of options, from a list or a belongs-to relationship, searchable,
// single or multiple. PHP: Forms\Components\Select.
type Select struct {
	fieldBase[*Select]
	affixes[*Select]
	choiceOptions[*Select]

	relationship          string
	titleAttribute        string
	relationshipLabel     func(o Option) string
	preload               bool
	searchable            bool
	multiple              bool
	native                bool
	boolean               bool
	selectablePlaceholder bool
	searchDebounce        int
	noResults             string
	searchPrompt          string
	loadingMessage        string
	noOptionsMessage      string
	searchingMessage      string
	allowHTML             bool
	wrapOptionLabels      bool
	minItems              *int
	maxItems              *int
	reorderable           bool
	optionsLimit          int
	searchResults         func(search string, s *Scope) []Option
	optionLabel           func(value any, s *Scope) string
}

// NewSelect returns a select for a state path.
func NewSelect(name string) *Select {
	f := &Select{selectablePlaceholder: true, searchDebounce: 300, wrapOptionLabels: true, optionsLimit: 50}
	f.fieldBase = newChoiceBase(f, name)
	f.affixSelf = f
	f.optionSelf = f
	return f
}

// ComponentType is "Select".
func (f *Select) ComponentType() string { return "Select" }

// Boolean offers Yes (1) and No (0), saved as a boolean.
func (f *Select) Boolean() *Select {
	f.Options(yesNo(textYes, textNo)...)
	f.boolean = true
	if f.placeholder == "" {
		f.placeholder = "-"
	}
	return f
}

// Relationship offers the records of a belongs-to relationship of the resource's data
// source, named by titleAttribute (the source must implement [OptionsSource]).
func (f *Select) Relationship(name, titleAttribute string) *Select {
	f.relationship, f.titleAttribute = name, titleAttribute
	return f
}

// OptionLabelFromRecordUsing names a relationship's options: it gets each related record's
// key and title (PHP `getOptionLabelFromRecordUsing`).
func (f *Select) OptionLabelFromRecordUsing(label func(o Option) string) *Select {
	f.relationshipLabel = label
	return f
}

// Preload loads a searchable relationship's options with the form, rather than searching
// on the server as the user types.
func (f *Select) Preload() *Select { f.preload = true; return f }

// Searchable lets the user filter the options by typing.
func (f *Select) Searchable() *Select { f.searchable = true; return f }

// Multiple accepts several options; the state is a list.
func (f *Select) Multiple() *Select { f.multiple = true; return f }

// Native uses the browser's own select.
func (f *Select) Native() *Select { f.native = true; return f }

// SelectablePlaceholder(false) stops the user choosing the empty placeholder.
func (f *Select) SelectablePlaceholder(selectable bool) *Select {
	f.selectablePlaceholder = selectable
	return f
}

// SearchDebounce is how long to wait after typing before searching (default 300 ms).
func (f *Select) SearchDebounce(milliseconds int) *Select { f.searchDebounce = milliseconds; return f }

// NoSearchResultsMessage is shown when a search finds nothing.
func (f *Select) NoSearchResultsMessage(message string) *Select { f.noResults = message; return f }

// SearchPrompt is shown before the user types.
func (f *Select) SearchPrompt(message string) *Select { f.searchPrompt = message; return f }

// LoadingMessage is shown while options load.
func (f *Select) LoadingMessage(message string) *Select { f.loadingMessage = message; return f }

// NoOptionsMessage is shown when there are no options.
func (f *Select) NoOptionsMessage(message string) *Select { f.noOptionsMessage = message; return f }

// SearchingMessage is shown while searching.
func (f *Select) SearchingMessage(message string) *Select { f.searchingMessage = message; return f }

// AllowHTML renders the option labels as HTML.
func (f *Select) AllowHTML() *Select { f.allowHTML = true; return f }

// WrapOptionLabels(false) keeps long labels on one line.
func (f *Select) WrapOptionLabels(wrap bool) *Select { f.wrapOptionLabels = wrap; return f }

// MinItems is the fewest options a multiple select accepts.
func (f *Select) MinItems(count int) *Select { f.minItems = &count; return f }

// MaxItems is the most options a multiple select accepts.
func (f *Select) MaxItems(count int) *Select { f.maxItems = &count; return f }

// Reorderable lets the user reorder a multiple select's choices.
func (f *Select) Reorderable() *Select { f.reorderable = true; return f }

// OptionsLimit is the most options a server search returns (default 50).
func (f *Select) OptionsLimit(limit int) *Select { f.optionsLimit = limit; return f }

// SearchResultsUsing searches the options on the server as the user types (PHP
// `getSearchResultsUsing`); the select then sends no options with the form.
func (f *Select) SearchResultsUsing(search func(search string, s *Scope) []Option) *Select {
	f.searchResults = search
	return f
}

// OptionLabelUsing names a chosen value that is not among the loaded options (PHP
// `getOptionLabelUsing`); "" means the value is unknown and refused.
func (f *Select) OptionLabelUsing(label func(value any, s *Scope) string) *Select {
	f.optionLabel = label
	return f
}

// Languages offers languages by code, named in English and in their own language.
func (f *Select) Languages(codes ...string) *Select {
	options := make([]Option, 0, len(codes))
	for _, code := range codes {
		label := code
		if known, ok := languageNames[code]; ok {
			label = known[0]
			if known[1] != known[0] {
				label += " · " + known[1]
			}
		}
		options = append(options, Option{Value: code, Label: label})
	}
	return f.Options(options...)
}

// Currencies offers currencies by ISO code.
func (f *Select) Currencies(codes ...string) *Select {
	options := make([]Option, 0, len(codes))
	for _, code := range codes {
		name := code
		if known, ok := currencyNames[code]; ok {
			name = known
		}
		options = append(options, Option{Value: code, Label: name + " (" + code + ")"})
	}
	return f.Options(options...)
}

// isRemote reports whether the options are searched on the server rather than sent.
func (f *Select) isRemote() bool {
	return f.searchable && ((f.relationship != "" && !f.preload) || f.searchResults != nil)
}

// relationOptions are a relationship's options, named by OptionLabelFromRecordUsing.
func (f *Select) relationOptions(s *Scope, query OptionsQuery) []Option {
	query.Relation, query.TitleAttribute = f.relationship, f.titleAttribute
	options := s.loadOptions(query)
	if f.relationshipLabel != nil {
		named := make([]Option, len(options))
		for i, option := range options {
			named[i] = Option{Value: option.Value, Label: f.relationshipLabel(option)}
		}
		return named
	}
	return options
}

// OptionsFor are the choices for the scope.
func (f *Select) OptionsFor(s *Scope) []Option {
	return flatOptions(f.entriesFor(s))
}

func (f *Select) entriesFor(s *Scope) []optionEntry {
	if f.relationship != "" && f.optionsUsing == nil {
		var entries []optionEntry
		for _, option := range f.relationOptions(s, OptionsQuery{}) {
			entries = append(entries, optionEntry{option: option})
		}
		return entries
	}
	return f.optionEntries(s)
}

// selected are the chosen values in the scope's state.
func (f *Select) selected(s *Scope) []any {
	value := s.Get(f.StatePath())
	if f.multiple {
		return toList(value)
	}
	if value == nil {
		return nil
	}
	return []any{value}
}

// OptionLabels names chosen values: from the options, the relationship, or
// OptionLabelUsing.
func (f *Select) OptionLabels(values []any, s *Scope) map[string]string {
	labels := map[string]string{}
	if len(values) == 0 {
		return labels
	}
	var known []Option
	switch {
	case f.relationship != "" && f.isRemote():
		known = f.relationOptions(s, OptionsQuery{Keys: values})
	case f.searchResults == nil:
		known = f.OptionsFor(s)
	}
	for _, value := range values {
		key := keyString(value)
		found := false
		for _, option := range known {
			if keyString(option.Value) == key {
				labels[key], found = option.Label, true
				break
			}
		}
		if !found && f.optionLabel != nil {
			if label := f.optionLabel(value, s); label != "" {
				labels[key] = label
			}
		}
	}
	return labels
}

// SearchOptions are the options matching a search, for the options endpoint.
func (f *Select) SearchOptions(search string, s *Scope) []Option {
	switch {
	case f.searchResults != nil:
		return f.searchResults(search, s)
	case f.relationship != "":
		return f.relationOptions(s, OptionsQuery{Search: search, Limit: f.optionsLimit})
	}
	needle := strings.ToLower(search)
	var found []Option
	for _, option := range f.OptionsFor(s) {
		if strings.Contains(strings.ToLower(option.Label), needle) {
			found = append(found, option)
			if len(found) == f.optionsLimit {
				break
			}
		}
	}
	return found
}

// ToSchema is the select in the schema contract.
func (f *Select) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("Select", c.Scope)
	if f.isRemote() {
		m["options"] = []Map{}
	} else {
		m["options"] = f.optionsSchema(f.entriesFor(c.Scope), allOptionDetails)
	}
	if f.searchable {
		labels := f.OptionLabels(f.selected(c.Scope), c.Scope)
		if len(labels) == 0 {
			m["selectedLabels"] = []any{}
		} else {
			m["selectedLabels"] = labels
		}
		m["searchDebounce"] = f.searchDebounce
	}
	putBool(m, "multiple", f.multiple)
	putBool(m, "searchable", f.searchable)
	putBool(m, "native", f.native)
	m["selectablePlaceholder"] = f.selectablePlaceholder
	putString(m, "noSearchResultsMessage", f.noResults)
	putString(m, "searchPrompt", f.searchPrompt)
	putString(m, "loadingMessage", f.loadingMessage)
	putString(m, "noOptionsMessage", f.noOptionsMessage)
	putString(m, "searchingMessage", f.searchingMessage)
	putBool(m, "allowHtml", f.allowHTML)
	if !f.wrapOptionLabels {
		m["wrapOptionLabels"] = false
	}
	putInt(m, "minItems", f.minItems)
	putInt(m, "maxItems", f.maxItems)
	putBool(m, "reorderable", f.reorderable)
	f.affixSchema(m)
	return m
}

// DefaultState is the default, or null ([] for a multiple select).
func (f *Select) DefaultState(*Scope) any {
	if f.multiple {
		return f.baseDefault([]any{})
	}
	return f.baseDefault(nil)
}

// Hydrate reads the record's value (a list for a multiple select).
func (f *Select) Hydrate(r *Record, _ *Scope) any {
	value := r.Get(f.StatePath())
	if f.multiple {
		return toList(value)
	}
	return value
}

// Dehydrate saves the chosen value (a list for a multiple select, an empty choice as null).
func (f *Select) Dehydrate(value any, s *Scope) (any, bool) {
	if f.multiple {
		return toList(value), f.keep(s)
	}
	return dehydrateSingle(value, f.boolean), f.keep(s)
}

// Rules accept only the options (`in:`, or the relationship's records); a multiple select
// accepts a list of them.
func (f *Select) Rules(s *Scope) FieldRules {
	var own []Rule
	switch {
	case f.multiple:
		own = append(own, NewRule("array", isList))
		if f.minItems != nil {
			own = append(own, NewRule("min:"+strconv.Itoa(*f.minItems), rule.Min(*f.minItems)))
		}
		if f.maxItems != nil {
			own = append(own, NewRule("max:"+strconv.Itoa(*f.maxItems), rule.Max(*f.maxItems)))
		}
		// PHP checks each item under `path.*` with a closure; its rules list leaves it out.
		if check := f.knownCheck(s); check != nil {
			own = append(own, Rule{Check: check})
		}
	case f.boolean:
		// PHP's boolean select has no rule of its own; its options are fixed.
	case f.relationship != "" || f.optionLabel != nil || f.searchResults != nil:
		if check := f.knownCheck(s); check != nil {
			own = append(own, Rule{Check: check})
		}
	default:
		if entries := f.optionEntries(s); len(entries) > 0 {
			own = append(own, inRule(f.enabledValues(entries)))
		}
	}
	return f.baseRules(s, own...)
}

// knownCheck refuses values (or list items) that are not options: the static options, the
// relationship's records (PHP `exists`), or values OptionLabelUsing names.
func (f *Select) knownCheck(s *Scope) validation.Rule {
	if f.relationship == "" && f.optionLabel == nil && f.searchResults == nil {
		entries := f.optionEntries(s)
		if len(entries) == 0 {
			return nil
		}
		return oneOf(f.enabledValues(entries))
	}
	return rule.Func(func(_ context.Context, field validation.Field) error {
		values, isList := field.Value.([]any)
		if !isList {
			values = []any{field.Value}
		}
		labels := f.OptionLabels(values, s)
		for _, value := range values {
			key, ok := textOf(value)
			if _, known := labels[key]; !ok || !known || f.isOptionDisabled(key) {
				return &validation.Failure{Rule: "in"}
			}
		}
		return nil
	})
}

// languageNames are languages' English and own names, by code.
var languageNames = map[string][2]string{
	"ar": {"Arabic", "العربية"}, "de": {"German", "Deutsch"}, "en": {"English", "English"},
	"es": {"Spanish", "Español"}, "fa": {"Persian", "فارسی"}, "fr": {"French", "Français"},
	"he": {"Hebrew", "עברית"}, "hi": {"Hindi", "हिन्दी"}, "it": {"Italian", "Italiano"},
	"ja": {"Japanese", "日本語"}, "ko": {"Korean", "한국어"}, "nl": {"Dutch", "Nederlands"},
	"pl": {"Polish", "Polski"}, "pt": {"Portuguese", "Português"}, "ru": {"Russian", "Русский"},
	"tr": {"Turkish", "Türkçe"}, "uk": {"Ukrainian", "Українська"}, "ur": {"Urdu", "اردو"},
	"zh": {"Chinese", "中文"},
}

// currencyNames are currencies' English names, by ISO code.
var currencyNames = map[string]string{
	"AED": "United Arab Emirates Dirham", "AUD": "Australian Dollar", "BHD": "Bahraini Dinar",
	"CAD": "Canadian Dollar", "CHF": "Swiss Franc", "CNY": "Chinese Yuan", "EUR": "Euro",
	"GBP": "British Pound", "INR": "Indian Rupee", "JPY": "Japanese Yen", "KWD": "Kuwaiti Dinar",
	"OMR": "Omani Rial", "PKR": "Pakistani Rupee", "QAR": "Qatari Riyal", "SAR": "Saudi Riyal",
	"USD": "US Dollar",
}

package alfakit

import (
	"context"
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode"

	"go.laravel.com/validation/rule"
)

// The form-field fixtures (testdata/fixtures/forms), every case built with the Go API and
// compared as parsed JSON: the component's schema, the payload state, the validation rules
// (Laravel notation) and the dehydrated state. A case must be built in fieldCases or listed
// in fieldSkips with the reason.

// fieldFixtures are the fixture files this test covers.
var fieldFixtures = []string{"_Field", "TextInput", "Textarea", "Checkbox", "Toggle", "Hidden", "Radio", "CheckboxList", "ToggleButtons", "Select",
	"DatePicker", "DateTimePicker", "TimePicker", "ColorPicker", "OneTimeCodeInput", "CodeEditor", "MoneyInput",
	"TagsInput", "KeyValue", "Slider", "IconPicker",
	"Repeater", "Builder", "Block", "FileUpload", "RichEditor", "MarkdownEditor", "ModalTableSelect", "MorphToSelect"}

// fieldCase is how to build a case: its components for the scope (the first is compared;
// the others are its siblings), and adjustments.
type fieldCase struct {
	build func(s *Scope) []Component
	// state is laid over the hydrated or default state.
	state map[string]any
	// ignoreRules skips the rules comparison (rules PHP checks with closures only).
	ignoreRules bool
	// ignorePayload skips the payload state comparison.
	ignorePayload bool
	// record changes the fixture record's attributes (what PHP's `setup` changed).
	record map[string]any
	// options replaces the source's options of relationships (what PHP's `setup` created).
	options map[string][]Option
}

// oneField is a case of a single component.
func oneField(build func(s *Scope) Component) fieldCase {
	return fieldCase{build: func(s *Scope) []Component { return []Component{build(s)} }}
}

// many is a case of several components.
func many(build func(s *Scope) []Component) fieldCase { return fieldCase{build: build} }

// fixtureRecord is the fixtures' post (`id` 1) as a TableSource reads it from SQLite:
// booleans as 0/1, JSON columns as text.
func fixtureRecord() *Record {
	return NewRecord(int64(1), map[string]any{
		"id": int64(1), "author_id": int64(1), "category_id": int64(1),
		"title": "Hello world", "slug": "hello-world", "content": "# Title\n\nSome **bold** text.",
		"is_published": int64(1), "published_at": "2026-01-10 09:30:00", "rating": int64(4),
		"meta": `{"seo":"yes","lang":"en"}`, "images": `["posts/a.png","posts/b.png"]`,
		"tags_list": `["php","rust"]`, "status": "published",
		"created_at": "2026-01-15 10:00:00", "updated_at": "2026-01-15 10:00:00",
	})
}

var fieldSkips = map[string]string{
	"ModalTableSelect/single_record_title_attribute": "labels read through tableConfiguration's query: the picker table is not wired to the tables area yet",
	"MorphToSelect/bare":                             "MorphToSelect needs polymorphic sources (and its Fieldset or Group wrapper)",
	"MorphToSelect/all_options_with_record":          "MorphToSelect needs polymorphic sources (and its Fieldset or Group wrapper)",
	"MorphToSelect/not_contained_toggle_buttons":     "MorphToSelect needs polymorphic sources (and its Fieldset or Group wrapper)",
	"RichEditor/custom_blocks_mentions_plugins":      "custom blocks (with their actions), mentions and editor plugins are not ported",
	"FileUpload/with_stored_files":                   "file sizes and URLs are read from a disk in a request: covered by the playground's upload feature test",
	"FileUpload/stored_file_on_disk":                 "file sizes and URLs are read from a disk in a request: covered by the playground's upload feature test",
	"FileUpload/stored_file_with_name_map":           "the file's URL is read from a disk in a request (the name map is covered by TestFileUploadNameMap)",
	"CheckboxList/relationship":                      "form fields do not read BelongsToMany relationships yet (TableSource.BelongsToMany serves relation managers only)",
	"Select/relationship_multiple":                   "form fields do not read BelongsToMany relationships yet (TableSource.BelongsToMany serves relation managers only)",
	"Select/create_and_edit_option_forms":            "create/edit option modals (actions with forms opened from a field) are not ported",
	"KeyValue/custom_item_actions":                   "customising item actions (add, delete, reorder… as Actions) is not ported",
	"Repeater/custom_item_actions":                   "customising item actions (add, delete, reorder… as Actions) is not ported",
	"Repeater/customised_toggle_actions":             "customising item actions (add, delete, reorder… as Actions) is not ported",
	"Repeater/relationship":                          "form fields do not read or save HasMany relationships yet",
	"Repeater/defer_loading_placeholder":             "deferLoading() needs the deferred schema endpoint, which is not ported (layout accepts and ignores it)",
	"Builder/customised_item_actions":                "customising item actions (add, delete, reorder… as Actions) is not ported",
	"Builder/defer_loading_placeholder":              "deferLoading() needs the deferred schema endpoint, which is not ported (layout accepts and ignores it)",
}

var fieldCases = map[string]fieldCase{
	// ------------------------------------------------------------------ _Field
	"_Field/bare":                {build: single(NewTextInput("title"))},
	"_Field/nested_name":         {build: single(NewTextInput("author.name"))},
	"_Field/state_path_override": {build: single(NewTextInput("title").StatePathAs("data.title"))},
	"_Field/all_field_options": {build: single(NewTextInput("title").Label("Post title").Required().ReadOnly().Autofocus().
		Placeholder("Type a title").HelperText("Shown under the field").Hint("Hint text").
		HintIcon("heroicon-o-information-circle").HintColor("warning").InlineLabel().
		ExtraInputAttributes(Map{"data-input": "x"}).ExtraFieldWrapperAttributes(Map{"class": "wrapper"}).
		AllowHTMLValidationMessages())},
	"_Field/field_actions": {build: single(NewTextInput("url").
		PrefixAction(NewAction("open").Icon("heroicon-o-arrow-top-right-on-square")).
		SuffixAction(NewAction("copy").Icon("heroicon-o-clipboard").Label("Copy")).
		HintAction(NewAction("help").Label("Help").URL("https://example.com/help")))},
	"_Field/content_slots": {build: single(NewTextInput("title").
		AboveLabel("Above label").Slot("beforeLabel", "", NewText("Before")).Slot("afterLabel", "end", NewIcon("heroicon-o-star"), "text").
		BelowLabel(NewHtml("<em>below</em>")).AboveContent("Above content").Slot("beforeContent", "", "Before content").
		Slot("afterContent", "", "After content").Slot("belowContent", "center", "Below content").
		Slot("aboveErrorMessage", "", "Above error").Slot("belowErrorMessage", "", "Below error"))},
	"_Field/live_default":                   {build: single(NewTextInput("title").Live())},
	"_Field/live_on_blur":                   {build: single(NewTextInput("title").LiveOnBlur())},
	"_Field/live_debounce":                  {build: single(NewTextInput("title").LiveDebounce(750))},
	"_Field/after_state_updated_makes_live": {build: single(NewTextInput("title").AfterStateUpdated(func(*StateUpdate) {}))},
	"_Field/validation_rules_only_server_side": {build: single(NewTextInput("title").Rule(
		NewRule("alpha", rule.Alpha), NewRule("max:10", rule.Max(10)),
		NewRule("unique:title,title,NULL,id", nil), NewRule("regex:/x/", rule.Regex("x"))))},
	"_Field/required_closure": oneField(func(*Scope) Component {
		return NewTextInput("title").RequiredWhen(func(s *Scope) bool { return s.Operation == OperationCreate })
	}),
	"_Field/required_not_marked": {build: single(NewTextInput("title").Required().MarkAsRequired(false))},
	"_Field/closures_against_record_and_state": many(func(s *Scope) []Component {
		return []Component{
			NewTextInput("title").Label("Title of #" + s.Record.KeyString()).HelperText("Current: " + plainText(s.Get("title"))).
				Placeholder("Slug is " + plainText(s.Get("slug"))).DisabledWhen(func(s *Scope) bool { return truthy(s.Record.Get("is_published")) }).
				Hint(string(s.Operation)),
			NewTextInput("slug"),
		}
	}),
	"_Field/default_value_and_dehydration": {build: single(NewTextInput("title").Default("Untitled").Dehydrated(false).
		FormatStateUsing(func(state any, _ *Scope) any { return strings.ToUpper(plainText(state)) }))},

	// ------------------------------------------------------------------ TextInput
	"TextInput/bare": {build: single(NewTextInput("title"))},
	"TextInput/all_options": {build: single(NewTextInput("title").MinLength(3).MaxLength(120).Autocomplete("off").Autocapitalize("words").
		Prefix("https://").PrefixIcon("heroicon-o-globe-alt").PrefixIconColor("primary").
		Suffix(".com").SuffixIcon("heroicon-o-check").SuffixIconColor("success").
		Datalist("alpha", "beta").Mask("99-99").InputMode("text").CopyMessage("Copied!", 1500))},
	"TextInput/numeric":                        {build: single(NewTextInput("price").Numeric().MinValue(0).MaxValue(1000.5).Step(0.5))},
	"TextInput/integer":                        {build: single(NewTextInput("qty").Integer())},
	"TextInput/email":                          {build: single(NewTextInput("email").Email())},
	"TextInput/tel":                            {build: single(NewTextInput("phone").Tel().TelRegex("/^[0-9]+$/"))},
	"TextInput/url":                            {build: single(NewTextInput("website").URL())},
	"TextInput/password_revealable":            {build: single(NewTextInput("password").Password().Revealable().Autocomplete("new-password"))},
	"TextInput/length":                         {build: single(NewTextInput("code").Length(6))},
	"TextInput/autocomplete_false":             {build: single(NewTextInput("x").Autocomplete("off"))},
	"TextInput/masked_numeric":                 {build: single(NewTextInput("amount").Numeric().Mask("9,999.99"))},
	"TextInput/copyable_without_message":       {build: single(NewTextInput("token").Copyable())},
	"TextInput/translatable":                   {build: single(NewTextInput("title").Translatable("en", "ar").RequiredLocales("en"))},
	"TextInput/translatable_with_record_state": {build: single(NewTextInput("title").Translatable("en", "fr"))},
	"TextInput/closures": many(func(s *Scope) []Component {
		length := 100
		if s.Record != nil {
			length = 50
		}
		return []Component{NewTextInput("title").MaxLength(length).Prefix(plainText(s.Get("slug"))), NewTextInput("slug")}
	}),
	"TextInput/trim_and_strip_characters": {build: single(NewTextInput("amount").Trim().StripCharacters(","))},

	// ------------------------------------------------------------------ Textarea
	"Textarea/bare":         {build: single(NewTextarea("content"))},
	"Textarea/all_options":  {build: single(NewTextarea("content").Rows(6).Cols(40).MinLength(10).MaxLength(500).Autosize().DisableGrammarly().Placeholder("Write..."))},
	"Textarea/length":       {build: single(NewTextarea("content").Length(20))},
	"Textarea/translatable": {build: single(NewTextarea("content").Translatable("en", "ar"))},
	"Textarea/with_record": oneField(func(s *Scope) Component {
		rows := 3
		if s.Record != nil {
			rows = 10
		}
		return NewTextarea("content").Rows(rows)
	}),
}

var booleanCases = map[string]fieldCase{
	"Checkbox/bare":                 {build: single(NewCheckbox("is_published"))},
	"Checkbox/inline_accepted":      {build: single(NewCheckbox("terms").Inline(true).Accepted().Required())},
	"Checkbox/inline_false":         {build: single(NewCheckbox("terms").Inline(false))},
	"Checkbox/fix_indistinct_state": {build: single(NewCheckbox("is_published").FixIndistinctState())},
	"Checkbox/with_record": oneField(func(s *Scope) Component {
		label := "Draft"
		if truthy(s.Record.Get("is_published")) {
			label = "Published"
		}
		return NewCheckbox("is_published").Label(label)
	}),
	"Toggle/bare": {build: single(NewToggle("is_published"))},
	"Toggle/all_options": {build: single(NewToggle("is_published").Inline(false).OnIcon("heroicon-o-check").OffIcon("heroicon-o-x-mark").
		OnColor("success").OffColor("danger").Declined())},
	"Toggle/with_record": oneField(func(s *Scope) Component {
		color := "gray"
		if truthy(s.Record.Get("is_published")) {
			color = "success"
		}
		return NewToggle("is_published").OnColor(color)
	}),
	"Hidden/bare":    {build: single(NewHidden("token"))},
	"Hidden/default": {build: single(NewHidden("token").Default("abc"))},
}

var statusOptions = []Option{{"draft", "Draft"}, {"published", "Published"}, {"archived", "Archived"}}

var choiceCases = map[string]fieldCase{
	"Radio/bare": {build: single(NewRadio("status"))},
	"Radio/options_with_descriptions_icons_colors": {build: single(NewRadio("status").Options(statusOptions...).
		Descriptions(map[string]string{"draft": "Not visible"}).Icons(map[string]string{"draft": "heroicon-o-pencil"}).
		Colors(map[string]string{"published": "success"}).DisableOptionWhen(func(v string) bool { return v == "archived" }).Inline())},
	"Radio/boolean":        {build: single(NewRadio("is_published").Boolean())},
	"Radio/boolean_labels": {build: single(NewRadio("is_published").BooleanLabels("Yes please", "No thanks"))},
	"Radio/with_record":    {build: single(NewRadio("status").Options(statusOptions[:2]...))},

	"CheckboxList/bare":    {build: single(NewCheckboxList("tags"))},
	"CheckboxList/options": {build: single(NewCheckboxList("tags").Options(Option{"php", "PHP"}, Option{"rust", "Rust"}, Option{"go", "Go"}))},
	"CheckboxList/all_options": {build: single(NewCheckboxList("tags").Options(Option{"php", "PHP"}, Option{"rust", "Rust"}, Option{"go", "<b>Go</b>"}).
		Descriptions(map[string]string{"php": "Web", "rust": "Systems"}).DisableOptionWhen(func(v string) bool { return v == "go" }).
		Searchable().NoSearchResultsMessage("Nothing").SearchPrompt("Search...").SearchDebounce(300).
		BulkToggleable().Columns(2).GridDirection("row").AllowHTML())},
	"CheckboxList/inline":       {build: single(NewCheckboxList("tags").Options(Option{"a", "A"}, Option{"b", "B"}).Inline())},
	"CheckboxList/grid_columns": {build: single(NewCheckboxList("tags").Options(Option{"a", "A"}).Columns(3))},
	"CheckboxList/custom_bulk_actions": {build: single(NewCheckboxList("tags").Options(Option{"a", "A"}, Option{"b", "B"}).BulkToggleable().
		SelectAllLabel("Everything").DeselectAllLabel("Nothing"))},
	"CheckboxList/enum_like_options_closure": oneField(func(s *Scope) Component {
		return NewCheckboxList("tags").Options(Option{"x", "For " + s.Record.Text("title")})
	}),
	"CheckboxList/timezones_subset": {build: single(NewCheckboxList("tz").Timezones("Europe/London", "Asia/Bahrain"))},

	"ToggleButtons/bare": {build: single(NewToggleButtons("status"))},
	"ToggleButtons/all_options": {build: single(NewToggleButtons("status").Options(statusOptions...).
		Colors(map[string]string{"draft": "gray", "published": "success"}).
		Icons(map[string]string{"draft": "heroicon-o-pencil", "published": "heroicon-o-check"}).
		Tooltips(map[string]string{"draft": "Not visible"}).DisableOptions("archived").Size("sm").FullWidth().HiddenButtonLabels())},
	"ToggleButtons/grouped":             {build: single(NewToggleButtons("status").Options(Option{"a", "A"}, Option{"b", "B"}).Grouped())},
	"ToggleButtons/inline_multiple":     {build: single(NewToggleButtons("tags_list").Options(Option{"a", "A"}, Option{"b", "B"}).Inline().Multiple())},
	"ToggleButtons/boolean":             {build: single(NewToggleButtons("is_published").Boolean())},
	"ToggleButtons/boolean_labels_grid": {build: single(NewToggleButtons("is_published").BooleanLabels("On", "Off").Columns(2).GridDirection("column"))},

	"Select/bare":    {build: single(NewSelect("status"))},
	"Select/options": {build: single(NewSelect("status").Options(statusOptions[:2]...))},
	"Select/grouped_options": {build: single(NewSelect("status").OptionGroups(
		OptionGroup{"Open", []Option{{"draft", "Draft"}, {"review", "In review"}}}, OptionGroup{"Closed", []Option{{"published", "Published"}}}))},
	"Select/all_options": {build: single(NewSelect("status").Options(statusOptions...).Searchable().SelectablePlaceholder(false).Placeholder("Pick one").
		SearchDebounce(500).NoSearchResultsMessage("No match").SearchPrompt("Type to search").LoadingMessage("Loading...").
		NoOptionsMessage("Empty").SearchingMessage("Searching...").AllowHTML().WrapOptionLabels(false).Prefix("Status").
		SuffixIcon("heroicon-o-flag").DisableOptions("archived").Descriptions(map[string]string{"draft": "Hidden"}).
		Icons(map[string]string{"draft": "heroicon-o-pencil"}).Colors(map[string]string{"published": "success"}))},
	"Select/multiple": {build: single(NewSelect("tags_list").Multiple().Options(Option{"php", "PHP"}, Option{"rust", "Rust"}).MinItems(1).MaxItems(2).Reorderable())},
	"Select/native":   {build: single(NewSelect("status").Native().Options(Option{"a", "A"}))},
	"Select/boolean":  {build: single(NewSelect("is_published").Boolean())},
	"Select/relationship_preload": {
		build:   single(NewSelect("category_id").Relationship("category", "name").Preload()),
		record:  map[string]any{"category_id": int64(2)},
		options: map[string][]Option{"category": {{int64(2), "News"}, {int64(1), "Tech"}}},
	},
	"Select/relationship_searchable_remote": {build: single(NewSelect("author_id").Relationship("author", "name").Searchable())},
	"Select/relationship_searchable_preload": {build: single(NewSelect("category_id").Relationship("category", "name").Searchable().Preload().
		OptionLabelFromRecordUsing(func(o Option) string { return strings.ToUpper(o.Label) }))},
	"Select/multiple_searchable_labels": {build: single(NewSelect("tags_list").Multiple().Searchable().
		SearchResultsUsing(func(string, *Scope) []Option { return nil }).
		OptionLabelUsing(func(value any, _ *Scope) string { return strings.ToUpper(plainText(value)) }))},
	"Select/get_search_results_using": {build: single(NewSelect("author_id").Searchable().
		SearchResultsUsing(func(search string, _ *Scope) []Option { return []Option{{"1", "Result for " + search}} }).
		OptionLabelUsing(func(value any, _ *Scope) string { return "User #" + plainText(value) }))},
	"Select/options_closure_dependent_on_get": many(func(s *Scope) []Component {
		options := []Option{{"b1", "B one"}}
		if s.Get("kind") == "a" {
			options = []Option{{"a1", "A one"}}
		}
		return []Component{NewSelect("sub").Options(options...), NewTextInput("kind").Live()}
	}),
	"Select/languages":                      {build: single(NewSelect("locale").Languages("en", "ar", "fr"))},
	"Select/currencies":                     {build: single(NewSelect("currency").Currencies("USD", "EUR", "BHD"))},
	"Select/options_limit_and_html_sibling": {build: single(NewSelect("status").Options(Option{"a", "A"}, Option{"b", "B"}, Option{"c", "C"}).OptionsLimit(2).Searchable())},
	"Select/enum_options": {build: single(NewSelect("position").Options(Option{"start", "Start"}, Option{"center", "Center"}, Option{"end", "End"},
		Option{"between", "Between"}, Option{"justify", "Justify"}))},
}

var scalarCases = map[string]fieldCase{
	"DatePicker/bare": {build: single(NewDatePicker("published_at"))},
	"DatePicker/all_options": {build: single(NewDatePicker("published_at").Format("Y-m-d").DisplayFormat("d/m/Y").MinDate("2026-01-01").
		MaxDate(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)).DisabledDates("2026-01-05", "2026-01-06").Native(false).
		Timezone("Asia/Bahrain").FirstDayOfWeek(6).DefaultFocusedDate("2026-03-01").CloseOnDateSelection(true).Locale("ar").
		Datalist("2026-01-01").Prefix("On").SuffixIcon("heroicon-o-calendar"))},
	"DatePicker/week_starts_on_monday": {build: single(NewDatePicker("d").WeekStartsOnMonday())},
	"DatePicker/week_starts_on_sunday": {build: single(NewDatePicker("d").WeekStartsOnSunday())},
	"DatePicker/with_record": oneField(func(s *Scope) Component {
		published, _ := parseMoment(s.Record.Text("published_at"))
		return NewDatePicker("published_at").MinDate(published)
	}),
	"DateTimePicker/bare": {build: single(NewDateTimePicker("published_at"))},
	"DateTimePicker/seconds_and_steps": {build: single(NewDateTimePicker("published_at").Seconds(true).HoursStep(2).MinutesStep(15).
		SecondsStep(10).Native(false))},
	"DateTimePicker/without_seconds_with_timezone": {build: single(NewDateTimePicker("published_at").Seconds(false).
		Timezone("America/New_York").DisplayFormat("M j, Y H:i"))},
	"DateTimePicker/with_record": {build: single(NewDateTimePicker("published_at"))},
	"DateTimePicker/bounds_and_locale": {build: single(NewDateTimePicker("published_at").MinDate("2026-01-01 08:00").MaxDate("2026-12-31 18:00").
		DisabledDates("2026-01-05").DefaultFocusedDate("2026-02-01").Locale("fr").Datalist("2026-01-01 09:00"))},
	"TimePicker/bare":    {build: single(NewTimePicker("starts_at"))},
	"TimePicker/seconds": {build: single(NewTimePicker("starts_at").Seconds(true).MinutesStep(5))},
	"TimePicker/format":  {build: single(NewTimePicker("starts_at").Format("H:i").Seconds(false))},
	"TimePicker/bounds_and_steps": {build: single(NewTimePicker("starts_at").DisplayFormat("g:i A").MinDate("09:00").MaxDate("17:30").
		HoursStep(1).SecondsStep(15).Seconds(true).Locale("de").Datalist("09:00", "12:00").DefaultFocusedDate("10:00").
		DisabledDates("2026-01-05"))},

	"ColorPicker/bare":           {build: single(NewColorPicker("color"))},
	"ColorPicker/hsl":            {build: single(NewColorPicker("color").HSL())},
	"ColorPicker/rgb":            {build: single(NewColorPicker("color").RGB())},
	"ColorPicker/rgba":           {build: single(NewColorPicker("color").RGBA())},
	"ColorPicker/format_closure": {build: single(NewColorPicker("color").Format("rgb"))},

	"OneTimeCodeInput/bare":          {build: single(NewOneTimeCodeInput("code"))},
	"OneTimeCodeInput/length_submit": {build: single(NewOneTimeCodeInput("code").Length(4).SubmitOnCompletion())},

	"CodeEditor/bare": {build: single(NewCodeEditor("code"))},
	"CodeEditor/all_options": {build: single(NewCodeEditor("code").Language("javascript").LineNumbers(false).Wrap().TabSize(2).
		MinHeight(100).MaxHeight(400).MaxLength(5000))},
	"CodeEditor/language_string": {build: single(NewCodeEditor("code").Language("php"))},

	"MoneyInput/bare": {build: single(NewMoneyInput("price"))},
	"MoneyInput/all_options": {build: single(NewMoneyInput("price").Currency("BHD").MinValue(0).MaxValue(999.999).MinorUnits().
		PrefixIcon("heroicon-o-banknotes").Suffix("per unit"))},
	"MoneyInput/zero_decimal_currency": {build: single(NewMoneyInput("price").Currency("JPY"))},
	"MoneyInput/currency_closure": many(func(s *Scope) []Component {
		return []Component{NewMoneyInput("price").Currency(plainText(s.Get("currency"))), NewSelect("currency").Options(Option{"EUR", "EUR"})}
	}),
}

var collectionCases = map[string]fieldCase{
	"TagsInput/bare": {build: single(NewTagsInput("tags_list"))},
	"TagsInput/all_options": {build: single(NewTagsInput("tags_list").Suggestions("php", "rust", "go").SplitKeys("Tab", ",").Color("success").
		Reorderable().TagPrefix("#").TagSuffix("!").Separator(",").Trim().NestedRecursiveRules(NewRule("min:2", rule.Min(2))))},
	"TagsInput/with_record": oneField(func(s *Scope) Component {
		return NewTagsInput("tags_list").Suggestions(s.Record.Text("slug"))
	}),
	"KeyValue/bare": {build: single(NewKeyValue("meta"))},
	"KeyValue/all_options": {build: single(NewKeyValue("meta").KeyLabel("Name").ValueLabel("Content").KeyPlaceholder("key").
		ValuePlaceholder("value").AddActionLabel("Add row").Addable(false).Deletable(false).Reorderable().EditableKeys(false).EditableValues(false))},
	"KeyValue/with_record": {build: single(NewKeyValue("meta"))},

	"Slider/bare": {build: single(NewSlider("rating"))},
	"Slider/all_options": {build: single(NewSlider("rating").Range(0, 10).Step(0.5).DecimalPlaces(1).Tooltips().FillTrack().
		Pips(PipsSteps).PipsDensity(5).RangePadding(1, 1).RTL(true).Behavior("tap", "drag").Vertical(true))},
	"Slider/multiple_range": {build: single(NewSlider("price_range").Multiple().MinValue(0).MaxValue(100).MinDifference(10).MaxDifference(50).
		Tooltips(true, false).FillTrack(false, true, false))},
	"Slider/pips_values":        {build: single(NewSlider("r").Range(0, 100).Pips(PipsValues).PipsValues(0, 25, 50, 75, 100).PipsDensity(4))},
	"Slider/pips_count_stepped": {build: single(NewSlider("r").Range(0, 100).Step(10).Pips(PipsCount).PipsCount(5).SteppedPips())},
	"Slider/pips_positions_filter": {build: single(NewSlider("r").Range(0, 100).Pips(PipsPositions).PipsValues(0, 50, 100).
		PipsFilter(func(value float64, _ int) int {
			if value == 50 {
				return 2
			}
			return 1
		}))},
	"Slider/non_linear": {build: single(NewSlider("r").Range(0, 1000).NonLinearPoint(50, 100, 0).Behavior("snap").RTL(false))},

	"IconPicker/bare": {build: single(NewIconPicker("icon"))},
	"IconPicker/all_options": {build: single(NewIconPicker("icon").Sets("heroicons").Searchable(false).GridColumns(6).PreviewSize("lg").
		AllowCustomSVG().PerPage(48).AllowedIcons("heroicon-o-star", "heroicon-o-heart"))},
	"IconPicker/with_selected_state": {build: single(NewIconPicker("icon"))},
}

var listCases = map[string]fieldCase{
	"Repeater/bare_no_items": {build: single(NewRepeater("items").Schema(NewTextInput("name")))},
	"Repeater/default_items": {build: single(NewRepeater("items").Schema(NewTextInput("name").Required(), NewTextInput("qty").Numeric()).DefaultItems(2))},
	"Repeater/with_state": {build: single(NewRepeater("items").Schema(NewTextInput("name")).ItemLabel(func(state map[string]any, _ int) string {
		return plainText(state["name"])
	}))},
	"Repeater/all_options": {build: single(NewRepeater("items").Schema(NewTextInput("name")).Columns(2).AddActionLabel("Add line").
		Addable(false).Deletable(false).Reorderable(false).Cloneable().Collapsible().Collapsed().MinItems(1).MaxItems(5).Grid(3).
		ItemNumbers().AddActionAlignment("end").ReorderableWithButtons().ReorderableWithDragAndDrop(false))},
	"Repeater/table_layout": {build: single(NewRepeater("items").Schema(NewTextInput("name").Required(), NewTextInput("qty")).
		Table(NewTableColumn("Name").MarkAsRequired().Width("60%"), NewTableColumn("Qty").Alignment("end").HiddenHeaderLabel().WrapHeader()).Compact())},
	"Repeater/simple":        {build: single(NewRepeater("emails").Simple(NewTextInput("email").Email()))},
	"Repeater/virtualize":    {build: single(NewRepeater("items").Schema(NewTextInput("name")).VirtualizeThreshold(1).VirtualizeEstimateSize(80))},
	"Repeater/defer_loading": {build: single(NewRepeater("items").Schema(NewTextInput("name")))},

	"Builder/bare": {build: single(NewBuilder("content").Blocks(NewBlock("heading").Schema(NewTextInput("text"))))},
	"Builder/with_items": {build: single(NewBuilder("content").Blocks(
		NewBlock("heading").Label("Heading").Icon("heroicon-o-bars-3").Schema(NewTextInput("text").Required()),
		NewBlock("paragraph").Schema(NewTextarea("body")).Columns(2).MaxItems(3)))},
	"Builder/all_options": {build: single(NewBuilder("content").Blocks(NewBlock("heading").Schema(NewTextInput("text"))).
		BlockNumbers(false).BlockIcons().BlockLabels(false).BlockActionsMenu().BlockPickerColumns(3).BlockPickerWidth("lg").
		Searchable().BlockSearchDebounce(200).SearchPrompt("Find a block").NoSearchResultsMessage("None").
		AddActionLabel("Add block").Collapsible().Cloneable().MinItems(1).MaxItems(10))},
	"Builder/default_items_and_search": {build: single(NewBuilder("content").Blocks(NewBlock("heading").Schema(NewTextInput("text"))).
		DefaultItems(1).Searchable().BlockSearchDebounce(400))},
	"Builder/block_previews": {build: single(NewBuilder("content").Blocks(NewBlock("heading").Schema(NewTextInput("text")).
		PreviewComponent("HeadingPreview")).BlockPreviews(true))},

	"Block/bare": {build: single(NewBuilder("content").Blocks(NewBlock("heading")))},
	"Block/all_options": {build: single(NewBuilder("content").Blocks(NewBlock("heading").
		LabelUsing(func(state map[string]any, _ int) string {
			if state == nil {
				return "Heading"
			}
			return "Heading: " + plainText(state["text"])
		}).Icon("heroicon-o-h1").Description("A section title").Group("Text").MaxItems(2).
		Summary(func(state map[string]any, _ int) string { return plainText(state["text"]) }).Columns(2).
		Schema(NewTextInput("text"), NewSelect("level").Options(Option{"h2", "H2"}, Option{"h3", "H3"}).Default("h2"))))},
	"Block/preview_html": {build: single(NewBuilder("content").BlockPreviews(false).Blocks(NewBlock("heading").Schema(NewTextInput("text")).
		Preview(func(state map[string]any, _ int) string {
			return "<h2>" + html.EscapeString(plainText(state["text"])) + "</h2>"
		})))},
	"Block/preview_component": {build: single(NewBuilder("content").BlockPreviews(false).Blocks(NewBlock("quote").Schema(NewTextInput("text")).
		PreviewComponent("QuotePreview")))},
}

// single is a case of one component that does not depend on the scope.
func single(component Component) func(*Scope) []Component {
	return func(*Scope) []Component { return []Component{component} }
}

// fixtureFile is a field fixture file.
type fixtureFile struct {
	Cases []fixtureCase `json:"cases"`
}

func readFixture(t *testing.T, name string) fixtureFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "fixtures", "forms", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture fixtureFile
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

// fieldScope is the scope and state of a fixture case's context.
func fieldScope(c fixtureCase, fc fieldCase) (*Scope, *Form) {
	context, _ := c["context"].(map[string]any)
	scope := NewScope("admin", PanelUser{Key: int64(1)}).WithSource(fixtureSource{options: fc.options})
	operation, _ := context["operation"].(string)
	scope = scope.WithOperation(Operation(operation))
	if _, ok := context["record"]; ok {
		record := fixtureRecord()
		for key, value := range fc.record {
			record.Attributes[key] = value
		}
		scope = scope.WithRecord(record)
	}
	form := NewForm(fc.build(scope)...)
	current := form.ServerState(scope)

	// PHP fills the context state through the fields' hydration (`fill($state)`).
	if filled, ok := context["state"].(map[string]any); ok {
		attributes := map[string]any{}
		if scope.Record != nil {
			for key, value := range scope.Record.Attributes {
				attributes[key] = value
			}
		}
		for key, value := range filled {
			attributes[key] = value
		}
		current = form.StateOf(NewRecord(int64(1), attributes), scope)
	}
	for path, value := range fc.state {
		setPath(current, path, value)
	}
	scope = scope.WithState(current)
	return scope, NewForm(fc.build(scope)...)
}

// isClassName is a rule PHP's rules list shows by class (closures, rule objects).
func isClassName(rule string) bool {
	if rule == "" || !unicode.IsUpper(rune(rule[0])) {
		return false
	}
	if strings.Contains(rule, ".php:") {
		return true
	}
	for _, r := range rule {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func fixtureRules(rules any) map[string][]string {
	out := map[string][]string{}
	all, _ := rules.(map[string]any)
	for path, list := range all {
		items, _ := list.([]any)
		kept := []string{}
		for _, item := range items {
			if name, ok := item.(string); ok && !isClassName(name) {
				kept = append(kept, name)
			}
		}
		if len(kept) > 0 {
			out[path] = kept
		}
	}
	return out
}

// dropBoundRules removes PHP 0.2.13's `after_or_equal:…` / `before_or_equal:…` rules from a
// case's expected rules: since 0.2.15 the bounds are closure rules (not listed).
func dropBoundRules(c map[string]any) {
	rules := c["validationRules"].(map[string]any)
	for path, list := range rules {
		kept := []any{}
		for _, item := range list.([]any) {
			if name, _ := item.(string); !strings.HasPrefix(name, "after_or_equal:") && !strings.HasPrefix(name, "before_or_equal:") {
				kept = append(kept, item)
			}
		}
		rules[path] = kept
	}
}

// fieldFixedSince015 are cases whose PHP fixture (AlfaKit 0.2.13) encodes behaviour PHP 0.2.15
// fixed; the expectation is patched until the fixtures are regenerated (testdata/README.md).
var fieldFixedSince015 = map[string]func(c map[string]any){
	// Pickers compare their bounds with closure rules in their own format.
	"DatePicker/all_options":           dropBoundRules,
	"DatePicker/with_record":           dropBoundRules,
	"DateTimePicker/bounds_and_locale": dropBoundRules,
	// …and send string bounds in the field's format (H:i:s with seconds).
	"TimePicker/bounds_and_steps": func(c map[string]any) {
		dropBoundRules(c)
		json := c["json"].(map[string]any)
		json["minDate"], json["maxDate"] = "09:00:00", "17:30:00"
	},
}

func TestFieldFixtures(t *testing.T) {
	for _, file := range fieldFixtures {
		fixture := readFixture(t, file)
		for _, c := range fixture.Cases {
			name, _ := c["name"].(string)
			id := file + "/" + name
			t.Run(id, func(t *testing.T) {
				fc, ok := allFieldCases()[id]
				if !ok {
					if reason, skipped := fieldSkips[id]; skipped {
						t.Skip(reason)
					}
					t.Fatal("the case is neither built nor skipped")
				}
				if fix, ok := fieldFixedSince015[id]; ok {
					fix(c)
				}
				scope, form := fieldScope(c, fc)

				var schema any
				if first := form.Components[0]; first.Visible(scope) {
					schemas := Schemas(form.Components[:1], scope, "")
					m := schemas[0]
					if want, ok := c["json"].(map[string]any); ok {
						// Editors always seal their attachments' policy (in a request).
						if attachments, ok := want["fileAttachments"].(map[string]any); ok {
							if _, sealed := attachments["uploadPolicy"]; sealed {
								if got, ok := m["fileAttachments"].(Map); ok {
									got["uploadPolicy"] = "<encrypted>"
								}
							}
						}
						if _, sealed := want["uploadPolicy"]; sealed {
							// Sealing needs the application's key: outside a request, check the
							// field has a policy to seal (the playground's TestUploadPolicies uses real ones).
							upload, isUpload := first.(*FileUpload)
							if _, has := m["uploadPolicy"]; has {
								m["uploadPolicy"] = "<encrypted>"
							} else if _, ok := upload.policy(scope); isUpload && ok {
								m["uploadPolicy"] = "<encrypted>"
							}
						}
					}
					schema = m
				}
				assertJSON(t, "json", schema, c["json"])

				if want, ok := c["payloadState"]; ok && want != nil && !fc.ignorePayload {
					assertJSON(t, "payloadState", form.VisibleState(scope.State, scope), want)
				}

				if want, ok := c["validationRules"]; ok && !fc.ignoreRules {
					rules := map[string][]string{}
					for path, fieldRules := range form.Rules(scope) {
						if names := fieldRules.Names(); len(names) > 0 {
							rules[path] = names
						}
					}
					assertJSON(t, "validationRules", rules, fixtureRules(want))
				}

				want := c["dehydratedState"]
				if want == nil {
					want = map[string]any{}
				}
				assertJSON(t, "dehydratedState", form.Dehydrated(scope.State, scope), want)
			})
		}
	}
}

// TestFieldCasesExist checks that every built or skipped case is still in its fixture.
func TestFieldCasesExist(t *testing.T) {
	known := map[string]bool{}
	for _, file := range fieldFixtures {
		for _, c := range readFixture(t, file).Cases {
			name, _ := c["name"].(string)
			known[file+"/"+name] = true
		}
	}
	var stale []string
	for id := range allFieldCases() {
		if !known[id] {
			stale = append(stale, id)
		}
	}
	for id := range fieldSkips {
		if !known[id] {
			stale = append(stale, id)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("cases not in the fixtures: %v", stale)
	}
}

// fixtureSource offers the fixtures' relationships as options.
type fixtureSource struct {
	DataSource
	options map[string][]Option
}

func (f fixtureSource) Options(_ context.Context, q OptionsQuery) ([]Option, error) {
	all, ok := f.options[q.Relation]
	if !ok {
		all = map[string][]Option{"category": {{int64(1), "News"}}, "author": {{int64(1), "Ada Lovelace"}}}[q.Relation]
	}
	var options []Option
	for _, option := range all {
		if len(q.Keys) > 0 && !slices.ContainsFunc(q.Keys, func(key any) bool { return keyString(key) == keyString(option.Value) }) {
			continue
		}
		if q.Search != "" && !strings.Contains(strings.ToLower(option.Label), strings.ToLower(q.Search)) {
			continue
		}
		options = append(options, option)
	}
	return options, nil
}

// allFieldCases are the cases of every group.
func allFieldCases() map[string]fieldCase {
	all := map[string]fieldCase{}
	for _, group := range []map[string]fieldCase{fieldCases, booleanCases, choiceCases, scalarCases, collectionCases, listCases, uploadCases, editorCases, modalTableSelectCases} {
		for id, c := range group {
			all[id] = c
		}
	}
	return all
}

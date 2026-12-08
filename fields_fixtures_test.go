package alfakit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"unicode"

	"go.laravel.com/validation/rule"
)

// The form-field fixtures (testdata/fixtures/forms), every case built with the Go API and
// compared as parsed JSON: the component's schema, the payload state, the validation rules
// (Laravel notation) and the dehydrated state. A case must be built in fieldCases or listed
// in fieldSkips with the reason.

// fieldFixtures are the fixture files this test covers.
var fieldFixtures = []string{"_Field", "TextInput", "Textarea"}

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
}

// one is a case of a single component.
func one(build func(s *Scope) Component) fieldCase {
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
	"_Field/content_slots": "Icon and Html slot items are the layout area's components (text slots are covered by TestFieldSlots)",
	"_Field/field_actions": "action schemas (icon, iconPosition) belong to the actions area",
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
	"_Field/live_default":                   {build: single(NewTextInput("title").Live())},
	"_Field/live_on_blur":                   {build: single(NewTextInput("title").LiveOnBlur())},
	"_Field/live_debounce":                  {build: single(NewTextInput("title").LiveDebounce(750))},
	"_Field/after_state_updated_makes_live": {build: single(NewTextInput("title").AfterStateUpdated(func(*StateUpdate) {}))},
	"_Field/validation_rules_only_server_side": {build: single(NewTextInput("title").Rule(
		NewRule("alpha", rule.Alpha), NewRule("max:10", rule.Max(10)),
		NewRule("unique:title,title,NULL,id", nil), NewRule("regex:/x/", rule.Regex("x"))))},
	"_Field/required_closure": one(func(*Scope) Component {
		return NewTextInput("title").RequiredWhen(func(s *Scope) bool { return s.Operation == OperationCreate })
	}),
	"_Field/required_not_marked": {build: single(NewTextInput("title").Required().MarkAsRequired(false))},
	"_Field/closures_against_record_and_state": many(func(s *Scope) []Component {
		return []Component{
			NewTextInput("title").Label("Title of #" + s.Record.KeyString()).HelperText("Current: " + text(s.Get("title"))).
				Placeholder("Slug is " + text(s.Get("slug"))).DisabledWhen(func(s *Scope) bool { return truthy(s.Record.Get("is_published")) }).
				Hint(string(s.Operation)),
			NewTextInput("slug"),
		}
	}),
	"_Field/default_value_and_dehydration": {build: single(NewTextInput("title").Default("Untitled").Dehydrated(false).
		FormatStateUsing(func(state any, _ *Scope) any { return strings.ToUpper(text(state)) }))},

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
		return []Component{NewTextInput("title").MaxLength(length).Prefix(text(s.Get("slug"))), NewTextInput("slug")}
	}),
	"TextInput/trim_and_strip_characters": {build: single(NewTextInput("amount").Trim().StripCharacters(","))},

	// ------------------------------------------------------------------ Textarea
	"Textarea/bare":         {build: single(NewTextarea("content"))},
	"Textarea/all_options":  {build: single(NewTextarea("content").Rows(6).Cols(40).MinLength(10).MaxLength(500).Autosize().DisableGrammarly().Placeholder("Write..."))},
	"Textarea/length":       {build: single(NewTextarea("content").Length(20))},
	"Textarea/translatable": {build: single(NewTextarea("content").Translatable("en", "ar"))},
	"Textarea/with_record": one(func(s *Scope) Component {
		rows := 3
		if s.Record != nil {
			rows = 10
		}
		return NewTextarea("content").Rows(rows)
	}),
}

// single is a case of one component that does not depend on the scope.
func single(component Component) func(*Scope) []Component {
	return func(*Scope) []Component { return []Component{component} }
}

// text is a value as text ("" for null).
func text(value any) string {
	t, _ := textOf(value)
	return t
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
	scope := NewScope("admin", PanelUser{Key: int64(1)}).WithSource(fixtureSource{})
	operation, _ := context["operation"].(string)
	scope = scope.WithOperation(Operation(operation))
	if _, ok := context["record"]; ok {
		scope = scope.WithRecord(fixtureRecord())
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

func TestFieldFixtures(t *testing.T) {
	for _, file := range fieldFixtures {
		fixture := readFixture(t, file)
		for _, c := range fixture.Cases {
			name, _ := c["name"].(string)
			id := file + "/" + name
			t.Run(id, func(t *testing.T) {
				fc, ok := fieldCases[id]
				if !ok {
					if reason, skipped := fieldSkips[id]; skipped {
						t.Skip(reason)
					}
					t.Fatal("the case is neither built nor skipped")
				}
				scope, form := fieldScope(c, fc)

				var schema any
				if first := form.Components[0]; first.Visible(scope) {
					schemas := Schemas(form.Components[:1], scope, "")
					m := schemas[0]
					if want, ok := c["json"].(map[string]any); ok {
						if _, sealed := want["uploadPolicy"]; sealed {
							if _, has := m["uploadPolicy"]; has {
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
	for id := range fieldCases {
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
type fixtureSource struct{ DataSource }

func (fixtureSource) Options(_ context.Context, q OptionsQuery) ([]Option, error) {
	return nil, nil
}

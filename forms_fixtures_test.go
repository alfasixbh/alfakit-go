package alfakit

import (
	"context"
	"testing"
)

// fixturePost is the record of the form fixtures' edit cases (`Post::query()->create(…)`
// in testdata/fixtures/forms), as a database returns it.
func fixturePost() *Record {
	return NewRecord(int64(1), map[string]any{
		"id": int64(1), "author_id": int64(1), "category_id": int64(1),
		"title": "Hello world", "slug": "hello-world", "content": "# Title\n\nSome **bold** text.",
		"is_published": int64(1), "published_at": "2026-01-10 09:30:00", "rating": int64(4),
		"status": "published",
	})
}

// formCase builds a component the way a resource would for the case's scope; PHP closures
// become ordinary code on the scope.
type formCase struct {
	name  string
	build func(s *Scope) Component
}

// formSiblings are rendered with a case's component (`context.siblings`) but not compared.
var formSiblings = map[string][]Component{
	"options_closure_dependent_on_get": {NewTextInput("kind")},
}

// Cases of the PHP fixtures not ported yet, and why (kept visible for the area agents).
var skippedFormCases = map[string][]string{
	"TextInput.json": {"all_options: prefix/suffix, mask, datalist, copyable, autocapitalize not ported",
		"masked_numeric, copyable_without_message, autocomplete_false: not ported",
		"translatable, translatable_with_record_state: translations not ported",
		"closures: prefix not ported", "trim_and_strip_characters: stripCharacters not ported"},
	"Select.json":   {"grouped_options, all_options, relationship_*, multiple_searchable_labels, get_search_results_using, create_and_edit_option_forms, languages, currencies, options_limit_and_html_sibling, enum_options: not ported"},
	"Toggle.json":   {"all_options: declined() not ported"},
	"Textarea.json": {"all_options: disableGrammarly (extraInputAttributes) not ported", "translatable: not ported"},
	"Section.json":  {"all_options: afterHeader, header/footer actions, footer, iconPosition not ported", "relationship, state_path, defer_loading_placeholder, html_heading: not ported"},
	"Grid.json":     {"defer_loading_placeholder: deferLoading not ported"},
	"_Field.json": {"state_path_override: statePath() not ported", "all_field_options: hintIcon, hintColor, inlineLabel, extra attributes not ported",
		"after_state_updated_makes_live, validation_rules_only_server_side, required_not_marked, content_slots, field_actions, closures_against_record_and_state: not ported"},
}

var formCases = map[string][]formCase{
	"TextInput.json": {
		{"bare", func(*Scope) Component { return NewTextInput("title") }},
		{"numeric", func(*Scope) Component { return NewTextInput("price").Numeric().MinValue(0).MaxValue(1000.5).Step(0.5) }},
		{"integer", func(*Scope) Component { return NewTextInput("qty").Integer() }},
		{"email", func(*Scope) Component { return NewTextInput("email").Email() }},
		{"url", func(*Scope) Component { return NewTextInput("website").URL() }},
		{"tel", func(*Scope) Component { return NewTextInput("phone").Tel().TelRegex("/^[0-9]+$/") }},
		{"length", func(*Scope) Component { return NewTextInput("code").Length(6) }},
		{"password_revealable", func(*Scope) Component {
			return NewTextInput("password").Password().Revealable().Autocomplete("new-password")
		}},
	},
	"Textarea.json": {
		{"bare", func(*Scope) Component { return NewTextarea("content") }},
		{"length", func(*Scope) Component { return NewTextarea("content").Length(20) }},
		{"with_record", func(s *Scope) Component {
			rows := 3
			if s.Record != nil {
				rows = 10
			}
			return NewTextarea("content").Rows(rows)
		}},
	},
	"Select.json": {
		{"bare", func(*Scope) Component { return NewSelect("status") }},
		{"options", func(*Scope) Component {
			return NewSelect("status").Options(Option{"draft", "Draft"}, Option{"published", "Published"})
		}},
		{"multiple", func(*Scope) Component {
			return NewSelect("tags_list").Multiple().Options(Option{"php", "PHP"}, Option{"rust", "Rust"}).MinItems(1).MaxItems(2).Reorderable()
		}},
		{"native", func(*Scope) Component { return NewSelect("status").Native().Options(Option{"a", "A"}) }},
		{"boolean", func(*Scope) Component { return NewSelect("is_published").Boolean() }},
		{"options_closure_dependent_on_get", func(s *Scope) Component {
			options := []Option{{"b1", "B one"}}
			if s.Get("kind") == "a" {
				options = []Option{{"a1", "A one"}}
			}
			return NewSelect("sub").Options(options...)
		}},
	},
	"Toggle.json": {
		{"bare", func(*Scope) Component { return NewToggle("is_published") }},
		{"with_record", func(s *Scope) Component {
			color := "gray"
			if truthy(s.Record.Get("is_published")) {
				color = "success"
			}
			return NewToggle("is_published").OnColor(color)
		}},
	},
	"Section.json": {
		{"bare", func(*Scope) Component { return NewSection("Details", NewTextInput("title")) }},
		{"no_heading", func(*Scope) Component { return NewSection("", NewTextInput("title")) }},
		{"closures", func(s *Scope) Component {
			section := NewSection("Editing "+s.Record.Text("title"), NewTextInput("title")).Description(string(s.Operation))
			if truthy(s.Record.Get("is_published")) {
				section.Collapsed()
			}
			return section
		}},
	},
	"Grid.json": {
		{"bare", func(*Scope) Component { return NewGrid(nil, NewTextInput("a"), NewTextInput("b")) }},
		{"int_columns", func(*Scope) Component { return NewGrid(3, NewTextInput("a")) }},
		{"responsive_columns", func(*Scope) Component {
			return NewGrid(Columns{"default": 1, "sm": 2, "xl": 4}, NewTextInput("a").ColumnSpan(2))
		}},
		{"dense_no_gap", func(*Scope) Component { return NewGrid(2, NewTextInput("a")).Dense().Gap(false) }},
	},
	"_Field.json": {
		{"bare", func(*Scope) Component { return NewTextInput("title") }},
		{"nested_name", func(*Scope) Component { return NewTextInput("author.name") }},
		{"live_default", func(*Scope) Component { return NewTextInput("title").Live() }},
		{"live_on_blur", func(*Scope) Component { return NewTextInput("title").LiveOnBlur() }},
		{"live_debounce", func(*Scope) Component { return NewTextInput("title").LiveDebounce(750) }},
		{"required_closure", func(*Scope) Component {
			return NewTextInput("title").RequiredWhen(func(s *Scope) bool { return s.Operation == OperationCreate })
		}},
		{"default_value_and_dehydration", func(*Scope) Component {
			return NewTextInput("title").Default("Untitled").Dehydrated(false)
		}},
	},
}

// TestFormFixtures compares fields and layout components with the PHP package's JSON,
// validation rules, form state and dehydrated (saved) state.
func TestFormFixtures(t *testing.T) {
	for file, cases := range formCases {
		fixture := loadCases(t, "forms/"+file)
		for _, fc := range cases {
			t.Run(file+"/"+fc.name, func(t *testing.T) {
				c := caseOf(t, fixture, fc.name)
				context, _ := c["context"].(map[string]any)
				scope := NewScope("admin", PanelUser{Key: int64(1)})
				if operation, ok := context["operation"].(string); ok {
					scope = scope.WithOperation(Operation(operation))
				}
				if _, ok := context["record"]; ok {
					scope = scope.WithRecord(fixturePost())
				}
				if state, ok := context["state"].(map[string]any); ok {
					scope = scope.WithState(state)
				}

				form := NewForm(append([]Component{fc.build(scope)}, formSiblings[fc.name]...)...)
				schemas := Schemas(form.Components, scope, "")
				if c["json"] == nil {
					if len(schemas) != 0 {
						t.Errorf("hidden in PHP, shown here: %v", schemas)
					}
					return
				}
				assertJSON(t, "json", schemas[0], c["json"])

				rules := map[string][]string{}
				for path, fieldRules := range form.Rules(scope) {
					rules[path] = fieldRules.Names()
				}
				assertJSON(t, "validationRules", rules, c["validationRules"])

				state := form.DefaultState(scope)
				if scope.Record != nil {
					state = form.StateOf(scope.Record, scope)
				}
				if filled, ok := context["state"].(map[string]any); ok {
					for path, value := range filled {
						state[path] = value
					}
				}
				if payload, ok := c["payloadState"].(map[string]any); ok {
					assertJSON(t, "payloadState", state, payload)
				}

				saved := map[string]any{}
				for _, field := range form.Fields(scope) {
					value, _ := lookup(state, field.StatePath())
					if v, keep := field.Dehydrate(value, scope); keep {
						assign(saved, field.StatePath(), v)
					}
				}
				want := c["dehydratedState"]
				if want == nil {
					want = map[string]any{}
				}
				assertJSON(t, "dehydratedState", saved, want)
			})
		}
	}
}

// TestValidationMessages checks that forms validate with Laravel's own messages.
func TestValidationMessages(t *testing.T) {
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationCreate)
	form := NewForm(
		NewTextInput("title").Required().MaxLength(5),
		NewSelect("status").Required().Options(Option{"draft", "Draft"}),
		NewTextarea("body"),
		NewTextInput("price").Numeric().MaxValue(10),
		NewTextInput("email").Email(),
		NewSection("Author", NewTextInput("author.name").Label("Author name").Required()),
	)

	_, invalid, err := form.Validate(context.Background(), map[string]any{
		"title": "Too long", "status": "nope", "body": "  ", "price": "12", "email": "not-an-email",
	}, scope)
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "errors", FirstMessages(invalid), map[string]string{
		"title":       "The title field must not be greater than 5 characters.",
		"status":      "The selected status is invalid.",
		"price":       "The price field must not be greater than 10.",
		"email":       "The email field must be a valid email address.",
		"author.name": "The author name field is required.",
	})

	_, invalid, err = form.Validate(context.Background(), map[string]any{"title": "", "status": nil}, scope)
	if err != nil {
		t.Fatal(err)
	}
	if got := FirstMessages(invalid)["title"]; got != "The title field is required." {
		t.Errorf("empty title: %q", got)
	}

	values, invalid, err := form.Validate(context.Background(), map[string]any{
		"title": " Hi ", "status": "draft", "body": "", "price": "7.5", "author": map[string]any{"name": "Ada"},
	}, scope)
	if err != nil || len(invalid) > 0 {
		t.Fatalf("valid data refused: %v %v", invalid, err)
	}
	assertJSON(t, "saved values", values, map[string]any{
		"title": "Hi", "status": "draft", "body": nil, "price": 7.5, "email": nil, "author": map[string]any{"name": "Ada"},
	})
}

// TestHiddenFieldsAreLeftOut checks that a hidden field is neither shown, validated nor saved.
func TestHiddenFieldsAreLeftOut(t *testing.T) {
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationEdit)
	form := NewForm(
		NewTextInput("title"),
		NewTextInput("secret").Required().HiddenWhen(func(s *Scope) bool { return s.Operation == OperationEdit }),
	)
	if got := len(Schemas(form.Components, scope, "")); got != 1 {
		t.Fatalf("%d components shown", got)
	}
	values, invalid, err := form.Validate(context.Background(), map[string]any{"title": "x", "secret": "y"}, scope)
	if err != nil || len(invalid) > 0 {
		t.Fatal(invalid, err)
	}
	assertJSON(t, "saved", values, map[string]any{"title": "x"})
}

// TestNestedLayoutKeys checks generated keys: type, index among same-type siblings, parent.
func TestNestedLayoutKeys(t *testing.T) {
	scope := NewScope("admin", PanelUser{})
	schemas := Schemas([]Component{
		NewSection("A", NewGrid(2, NewTextInput("a")), NewGrid(2, NewTextInput("b"))),
		NewSection("B").Hidden(),
		NewSection("C"),
	}, scope, "")
	keys := []any{schemas[0]["key"], schemas[0]["schema"].([]Map)[1]["key"], schemas[1]["key"]}
	assertJSON(t, "keys", keys, []string{"section-0", "section-0.grid-1", "section-2"})
}

// TestMultipleSelectItems checks that each chosen item must be an option (PHP: `tags.*`).
func TestMultipleSelectItems(t *testing.T) {
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationCreate)
	form := NewForm(NewSelect("tags").Multiple().Options(Option{"php", "PHP"}, Option{"go", "Go"}))
	_, invalid, err := form.Validate(context.Background(), map[string]any{"tags": []any{"php", "cobol"}}, scope)
	if err != nil || FirstMessages(invalid)["tags"] != "The selected tags is invalid." {
		t.Fatalf("unknown item accepted: %v %v", invalid, err)
	}
	values, invalid, err := form.Validate(context.Background(), map[string]any{"tags": []any{"go"}}, scope)
	if err != nil || len(invalid) > 0 {
		t.Fatal(invalid, err)
	}
	assertJSON(t, "saved", values, map[string]any{"tags": []string{"go"}})
}

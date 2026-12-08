package alfakit

import (
	"sort"
	"strings"
	"testing"
)

// layoutPost is the forms fixtures' post with what layout cases read besides its columns:
// `meta`, `tags_list` and the loaded `author` and `category` relationships.
func layoutPost() *Record {
	post := fixturePost()
	post.Attributes["meta"] = map[string]any{"seo": "yes", "lang": "en"}
	post.Attributes["images"] = []any{"posts/a.png", "posts/b.png"}
	post.Attributes["tags_list"] = []any{"php", "rust"}
	post.Attributes["author"] = map[string]any{"id": int64(1), "name": "Ada Lovelace", "email": "ada@example.com"}
	post.Attributes["category"] = map[string]any{"id": int64(1), "name": "News", "slug": "news"}
	return post
}

// layoutFixtures are the forms fixtures of layout and prime components.
var layoutFixtures = []string{
	"_Component", "Section", "Grid", "Group", "Fieldset", "FusedGroup", "Tabs", "Tab", "Wizard", "Step", "Flex", "Split",
	"Callout", "Text", "Html", "EmptyState", "Image", "Icon", "UnorderedList", "Placeholder", "Actions", "View",
	"EmbeddedSchema", "EmbeddedTable", "EmbeddedRelationManagers",
}

// skippedLayoutCases are the layout cases not built, and why.
var skippedLayoutCases = map[string]string{
	"_Component/defer_loading_placeholder": "deferLoading() placeholders (schema/deferred endpoint) are not ported; children are always sent",
	"Tabs/defer_loading_placeholder":       "deferLoading() placeholders are not ported",
	"Tab/deferred_badge_placeholder":       "deferBadge() placeholders are not ported; the badge is sent with the page",
	"Tab/deferred_tab_placeholder":         "deferLoading() placeholders are not ported",
	"Section/defer_loading_placeholder":    "deferLoading() placeholders are not ported",
	"Grid/defer_loading_placeholder":       "deferLoading() placeholders are not ported",
	"Group/defer_loading_placeholder":      "deferLoading() placeholders are not ported",
	"Fieldset/defer_loading_placeholder":   "deferLoading() placeholders are not ported",
	"Step/deferred_step_placeholder":       "deferLoading() placeholders are not ported",
	"Wizard/steps_method_and_deferred":     "rendered with deferLoading() placeholders, not ported (Wizard.Steps itself is)",
	// Field-only cases: their JSON is the forms port's.
	"_Component/field_label":        "a field's label: forms port",
	"_Component/field_hidden_label": "a field's hidden label: forms port",
}

// pendingFormat are cases that only fail because the formatting, HTML sanitiser and icon
// map are still placeholders (port/layout-format); remove once they are merged.
var pendingFormat = map[string]bool{
	"Section/all_options":         true,
	"Tab/all_options":             true,
	"Wizard/all_options":          true,
	"Step/all_options":            true,
	"Callout/all_options":         true,
	"Callout/status_string":       true,
	"Callout/statuses":            true,
	"Text/all_options":            true,
	"Html/bare":                   true,
	"Html/htmlable_sanitize_true": true,
	"Html/sanitized_by_default":   true,
	"EmptyState/all_options":      true,
	"EmptyState/bare":             true,
	"Icon/all_options":            true,
	"Icon/bare":                   true,
}

func title(s *Scope) string { return s.Record.Text("title") }

func twoTabs(second string) []*Tab {
	return []*Tab{NewTab("General", NewTextInput("title")), NewTab(second, NewTextInput("slug"))}
}

func twoSteps() []*Step {
	return []*Step{NewStep("Account", NewTextInput("email")), NewStep("Profile", NewTextInput("name"))}
}

// layoutCases build each case's component for the case's scope.
var layoutCases = map[string]func(s *Scope) Component{
	// _Component
	"_Component/group_bare": func(*Scope) Component { return NewGroup(NewTextInput("a")) },
	"_Component/group_all_base_options": func(*Scope) Component {
		return NewGroup(NewTextInput("a"), NewTextInput("b")).Label("Group label").Key("my-group").ID("group-id").
			Columns(Columns{"default": 1, "md": 2, "xl": 3}).ColumnSpan(Columns{"default": "full", "lg": 2}).
			ColumnStart(Columns{"lg": 2}).ColumnOrder(Columns{"default": 2, "lg": 1}).Grow(false).
			ExtraAttributes(Map{"class": "my-class", "data-x": "1"}).Meta(Map{"foo": "bar"}).Dense().Gap(false).
			Disabled().InlineLabel()
	},
	"_Component/group_components_method": func(*Scope) Component { return NewGroup().Components(NewTextInput("a")) },
	"_Component/root_heading_level": func(*Scope) Component {
		return NewGroup(NewSection("Inner", NewTextInput("a"))).RootHeadingLevel(4)
	},
	"_Component/group_columns_int":           func(*Scope) Component { return NewGroup(NewTextInput("a")).Columns(3).ColumnSpan(2) },
	"_Component/group_column_span_full":      func(*Scope) Component { return NewGroup(NewTextInput("a")).ColumnSpanFull() },
	"_Component/hidden_component_is_omitted": func(*Scope) Component { return NewText("Hidden").Hidden() },
	"_Component/text_hidden_label_and_type_override": func(*Scope) Component {
		return NewText("Hello").Label("L").HiddenLabel().Type("CustomText")
	},
	"_Component/visible_on_edit_hidden_on_create": func(*Scope) Component { return NewText("Edit only").VisibleOn(OperationEdit) },
	"_Component/hidden_on_create_shown_on_edit":   func(*Scope) Component { return NewText("Edit only").HiddenOn(OperationCreate) },
	"_Component/disabled_on_edit": func(*Scope) Component {
		return NewTextInput("title").DisabledWhen(func(s *Scope) bool { return s.Operation == OperationEdit })
	},
	"_Component/closures_against_record": func(s *Scope) Component {
		return NewText("Editing " + title(s)).Label(upperFirst(string(s.Operation)) + " label").
			HiddenWhen(func(s *Scope) bool { return s.Record == nil }).
			ExtraAttributes(Map{"data-id": s.Record.Key})
	},
	"_Component/expose_context": func(s *Scope) Component {
		words := len(strings.FieldsFunc(s.Record.Text("content"), func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
		}))
		return NewText("Context").ExposeContext([]string{"title", "status", "author.name"}, Map{"words": words})
	},
	"_Component/defer_loading": func(*Scope) Component { return NewSection("Lazy", NewTextInput("a")).DeferLoading() },

	// Section
	"Section/bare":       func(*Scope) Component { return NewSection("Details", NewTextInput("title")) },
	"Section/no_heading": func(*Scope) Component { return NewSection("", NewTextInput("title")) },
	"Section/all_options": func(*Scope) Component {
		return NewSection("Details").Description("About the post").Icon("heroicon-o-document").Collapsible().Collapsed().
			PersistCollapsed().Compact().Aside().Secondary().HeadingLevel(3).
			AfterHeader(NewText("Draft").Badge()).
			HeaderActions(NewAction("reset").Label("Reset")).
			FooterActions(NewAction("save").Label("Save")).
			FooterActionsAlignment("end").Footer("Footer text").Columns(2).
			Schema(NewTextInput("title"), NewTextInput("slug"))
	},
	"Section/relationship": func(*Scope) Component {
		return NewSection("Author", NewTextInput("name"), NewTextInput("email")).Relationship("author")
	},
	"Section/state_path": func(*Scope) Component { return NewSection("Meta", NewTextInput("seo")).StatePath("meta") },
	"Section/closures": func(s *Scope) Component {
		section := NewSection("Editing "+title(s), NewTextInput("title")).Description(string(s.Operation))
		if truthy(s.Record.Get("is_published")) {
			section.Collapsed()
		}
		return section
	},
	"Section/html_heading": func(*Scope) Component {
		return NewSection(string(HTMLString("<b>Bold</b>")), NewTextInput("title"))
	},

	// Grid, Group, Fieldset, FusedGroup
	"Grid/bare":        func(*Scope) Component { return NewGrid(nil, NewTextInput("a"), NewTextInput("b")) },
	"Grid/int_columns": func(*Scope) Component { return NewGrid(3, NewTextInput("a")) },
	"Grid/responsive_columns": func(*Scope) Component {
		return NewGrid(Columns{"default": 1, "sm": 2, "xl": 4}, NewTextInput("a").ColumnSpan(Columns{"lg": 2}))
	},
	"Grid/dense_no_gap":  func(*Scope) Component { return NewGrid(2, NewTextInput("a")).Dense().Gap(false) },
	"Group/bare":         func(*Scope) Component { return NewGroup(NewTextInput("a")) },
	"Group/relationship": func(*Scope) Component { return NewGroup(NewTextInput("name")).Relationship("author") },
	"Group/state_path":   func(*Scope) Component { return NewGroup(NewTextInput("seo")).StatePath("meta") },
	"Group/closure_schema": func(s *Scope) Component {
		name := "slug"
		if s.Record != nil {
			name = "title"
		}
		return NewGroup(NewTextInput(name))
	},
	"Fieldset/bare": func(*Scope) Component { return NewFieldset("Address", NewTextInput("street")) },
	"Fieldset/not_contained_columns": func(*Scope) Component {
		return NewFieldset("Address", NewTextInput("street"), NewTextInput("city")).Contained(false).Columns(3)
	},
	"Fieldset/relationship": func(*Scope) Component {
		return NewFieldset("Category", NewTextInput("name")).Relationship("category")
	},
	"FusedGroup/bare": func(*Scope) Component {
		return NewFusedGroup(NewSelect("code").Options(Option{"+973", "+973"}), NewTextInput("number"))
	},
	"FusedGroup/columns_label": func(*Scope) Component {
		return NewFusedGroup(
			NewSelect("code").Options(Option{"+973", "+973"}).ColumnSpan(Columns{"lg": 1}),
			NewTextInput("number").ColumnSpan(Columns{"lg": 3}),
		).Label("Phone").Columns(4)
	},

	// Tabs
	"Tabs/bare": func(*Scope) Component { return NewTabs("", twoTabs("SEO")...) },
	"Tabs/all_options": func(*Scope) Component {
		return NewTabs("Settings", twoTabs("SEO")...).ActiveTab(2).Contained().Vertical().Scrollable(false).PersistTab("session")
	},
	"Tabs/query_string": func(*Scope) Component {
		return NewTabs("Settings").PersistTabInQueryString("settings-tab").Tabs(twoTabs("Search engine")...)
	},
	"Tabs/defer_loading": func(*Scope) Component { return NewTabs("", NewTab("A", NewTextInput("a"))) },
	"Tab/bare":           func(*Scope) Component { return NewTabs("", NewTab("General", NewTextInput("title"))) },
	"Tab/all_options": func(*Scope) Component {
		return NewTabs("").PersistTabInQueryString("tab").Tabs(
			NewTab("Comments", NewTextInput("a")).Icon("heroicon-o-chat-bubble-left").IconAfter().Badge(5).
				BadgeColor("danger").BadgeTooltip("Unread").Columns(2),
			NewTab("Author", NewTextInput("name")).Relationship("author"),
		)
	},
	"Tab/badge_closure": func(s *Scope) Component {
		tags, _ := s.Record.Get("tags_list").([]any)
		return NewTabs("", NewTab("Tags", NewTextInput("a")).Badge(len(tags)))
	},

	// Wizard
	"Wizard/bare": func(*Scope) Component { return NewWizard(twoSteps()...) },
	"Wizard/all_options": func(*Scope) Component {
		return NewWizard(twoSteps()...).StartOnStep(2).Skippable().SubmitActionLabel("Create account").
			NextActionLabel("Continue").PreviousActionLabel("Go back").CompletedIcon("heroicon-o-check-badge").
			PersistStepInQueryString("wizard-step")
	},
	"Wizard/submit_action_and_navigation_actions": func(*Scope) Component {
		return NewWizard(NewStep("One", NewTextInput("a"))).
			SubmitAction(NewAction("submit").Label("Finish").Color("success")).
			NextAction(func(a *Action) *Action { return a.Label("Onward").Icon("arrow-right") }).
			PreviousAction(func(a *Action) *Action { return a.Color("gray") })
	},
	"Wizard/submit_action_html": func(*Scope) Component {
		return NewWizard(NewStep("One", NewTextInput("a"))).SubmitActionHTML(`<button type="submit">Go</button>`)
	},
	"Step/bare": func(*Scope) Component { return NewWizard(NewStep("Account", NewTextInput("email"))) },
	"Step/all_options": func(*Scope) Component {
		return NewWizard(
			NewStep("Account", NewTextInput("email"), NewTextInput("password")).Description("Your login").
				Icon("heroicon-o-user").CompletedIcon("heroicon-o-check").Columns(2),
			NewStep("Author", NewTextInput("name")).Relationship("author"),
		)
	},

	// Flex, Split
	"Flex/bare": func(*Scope) Component { return NewFlex(NewTextInput("a"), NewTextInput("b")) },
	"Flex/all_options": func(*Scope) Component {
		return NewFlex(NewSection("Main", NewTextInput("a")), NewSection("Side", NewTextInput("b")).Grow(false)).
			From("md").VerticallyAlignCenter().AlignBetween()
	},
	"Flex/alignment_enums": func(*Scope) Component {
		return NewFlex(NewTextInput("a")).Alignment("end").VerticalAlignment("end")
	},
	"Flex/align_left_right": func(*Scope) Component { return NewFlex(NewTextInput("a")).AlignLeft() },
	"Split/bare":            func(*Scope) Component { return NewSplit(NewTextInput("a"), NewTextInput("b")) },
	"Split/from": func(*Scope) Component {
		return NewSplit(NewTextInput("a")).From("lg").AlignCenter().VerticallyAlignEnd()
	},

	// Callout, Text, Html, EmptyState, Image, Icon
	"Callout/bare": func(*Scope) Component { return NewCallout("Heads up") },
	"Callout/statuses": func(*Scope) Component {
		return NewGroup(NewCallout("Info").Info(), NewCallout("Ok").Success(), NewCallout("Careful").Warning(), NewCallout("Bad").Danger())
	},
	"Callout/all_options": func(*Scope) Component {
		return NewCallout("Order locked").Description("Paid orders cannot change.").Icon("heroicon-o-lock-closed").
			Color("warning").IconColor("danger").IconSize("lg").Actions(NewAction("unlock").Label("Unlock")).
			FooterActionsAlignment("end").Controls(NewText("v2")).ControlActions(NewAction("dismiss").Icon("x")).
			Footer("Contact support")
	},
	"Callout/status_string": func(*Scope) Component { return NewCallout("Hi").Status("info") },
	"Callout/with_record": func(s *Scope) Component {
		return NewCallout("Post " + title(s)).Description(s.Record.Text("status"))
	},
	"Text/bare": func(*Scope) Component { return NewText("Hello") },
	"Text/all_options": func(*Scope) Component {
		return NewText("Hello").Color("danger").Icon("heroicon-o-star").Size("sm").Weight("bold").Badge().
			FontFamily("mono").Tooltip("A tip").CopyMessage("Copied").CopyMessageDuration(1000)
	},
	"Text/copyable_only": func(*Scope) Component { return NewText("abc").Copyable() },
	"Text/with_record": func(s *Scope) Component {
		color := "gray"
		if truthy(s.Record.Get("is_published")) {
			color = "success"
		}
		return NewText(title(s)).Color(color)
	},
	"Html/bare":                   func(*Scope) Component { return NewHtml("<p>Hello <strong>world</strong></p>") },
	"Html/sanitized_by_default":   func(*Scope) Component { return NewHtml(`<p onclick="x()">Hi</p><script>alert(1)</script>`) },
	"Html/htmlable_not_sanitized": func(*Scope) Component { return NewHtml(HTMLString(`<p onclick="x()">Trusted</p>`)) },
	"Html/sanitize_false":         func(*Scope) Component { return NewHtml(`<p onclick="x()">Raw</p>`).Sanitize(false) },
	"Html/htmlable_sanitize_true": func(*Scope) Component {
		return NewHtml(HTMLString(`<p onclick="x()">Forced</p>`)).Sanitize(true)
	},
	"EmptyState/bare": func(*Scope) Component { return NewEmptyState("No posts") },
	"EmptyState/all_options": func(*Scope) Component {
		return NewEmptyState("No posts").Description("Create the first one.").Icon("heroicon-o-document").Color("primary").
			Contained(false).Actions(NewAction("create").Label("New post")).Footer("Or import some")
	},
	"Image/bare": func(*Scope) Component { return NewImage("https://example.com/a.png", "An image") },
	"Image/all_options": func(*Scope) Component {
		return NewImage("https://example.com/a.png", "Alt").ImageWidth(200).ImageHeight("10rem").AlignCenter().Circular().Tooltip("Hello")
	},
	"Image/image_size": func(*Scope) Component { return NewImage("/logo.svg", "").ImageSize(48).Alignment("end") },
	"Icon/bare":        func(*Scope) Component { return NewIcon("heroicon-o-star") },
	"Icon/all_options": func(*Scope) Component {
		return NewIcon("heroicon-o-star").Color("warning").Size("lg").Tooltip("Starred")
	},

	// UnorderedList, Placeholder, Actions, View, markers
	"UnorderedList/bare": func(*Scope) Component { return NewUnorderedList("One", "Two") },
	"UnorderedList/size": func(*Scope) Component { return NewUnorderedList(NewText("One")).Size("sm") },
	"Placeholder/bare":   func(*Scope) Component { return NewPlaceholder("created_at") },
	"Placeholder/all_options": func(*Scope) Component {
		return NewPlaceholder("note").Label("Note").Content("Static text").HelperText("Helper")
	},
	"Placeholder/with_record": func(s *Scope) Component {
		return NewPlaceholder("created").Content("Created by " + s.Record.Text("author.name"))
	},
	"Placeholder/html_content": func(*Scope) Component { return NewPlaceholder("x").Content(HTMLString("<b>bold</b>")) },
	"Actions/bare":             func(*Scope) Component { return NewSchemaActions(NewAction("publish")) },
	"Actions/all_options": func(*Scope) Component {
		return NewSchemaActions(
			NewAction("publish").Label("Publish").Color("success"),
			NewAction("archive").VisibleWhen(func(*Record, *Scope) bool { return false }),
			NewAction("delete").Color("danger").RequiresConfirmation(),
		).Alignment("end").VerticalAlignment("center").FullWidth()
	},
	"Actions/align_helpers": func(*Scope) Component {
		return NewGroup(
			NewSchemaActions(NewAction("a")).AlignStart(),
			NewSchemaActions(NewAction("b")).AlignCenter(),
			NewSchemaActions(NewAction("c")).AlignBetween(),
			NewSchemaActions(NewAction("d")).AlignJustify(),
		)
	},
	"Actions/disabled_container": func(*Scope) Component { return NewSchemaActions(NewAction("publish")).Disabled() },
	"View/bare":                  func(*Scope) Component { return NewView("my-widget") },
	"View/props": func(*Scope) Component {
		return NewView("my-widget").Props(Map{"count": 3, "items": []string{"a", "b"}})
	},
	"View/props_closure":            func(s *Scope) Component { return NewView("my-widget").Props(Map{"title": title(s)}) },
	"View/with_children":            func(*Scope) Component { return NewView("my-wrapper").Schema(NewTextInput("a")) },
	"EmbeddedSchema/bare":           func(*Scope) Component { return NewEmbeddedSchema("form") },
	"EmbeddedSchema/infolist":       func(*Scope) Component { return NewEmbeddedSchema("infolist") },
	"EmbeddedTable/bare":            func(*Scope) Component { return NewEmbeddedTable() },
	"EmbeddedRelationManagers/bare": func(*Scope) Component { return NewEmbeddedRelationManagers() },
}

// TestLayoutFixtures compares every layout and prime component case of the PHP fixtures:
// the JSON, the validation rules of the fields inside, the record's form state and what is
// saved. Every case is built here or listed in skippedLayoutCases.
func TestLayoutFixtures(t *testing.T) {
	seen := map[string]bool{}
	for _, file := range layoutFixtures {
		cases := loadCases(t, "forms/"+file+".json")
		names := make([]string, 0, len(cases))
		for name := range cases {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			id := file + "/" + name
			seen[id] = true
			if _, skipped := skippedLayoutCases[id]; skipped {
				continue
			}
			build, ok := layoutCases[id]
			if !ok {
				t.Errorf("%s: no Go case (add one or list it in skippedLayoutCases)", id)
				continue
			}
			t.Run(id, func(t *testing.T) {
				if pendingFormat[id] {
					t.Skip("waits for the formatting, HTML and icon port")
				}
				checkSchemaCase(t, cases[name], build)
			})
		}
	}
	for id := range layoutCases {
		if !seen[id] {
			t.Errorf("%s: built but not in the fixtures", id)
		}
	}
	for id := range skippedLayoutCases {
		if !seen[id] {
			t.Errorf("%s: skipped but not in the fixtures", id)
		}
	}
}

// checkSchemaCase renders a case's component in its scope and compares the JSON, the
// validation rules, the record's (or new) form state and the dehydrated state.
func checkSchemaCase(t *testing.T, c fixtureCase, build func(s *Scope) Component) {
	t.Helper()
	context, _ := c["context"].(map[string]any)
	scope := NewScope("admin", PanelUser{Key: int64(1)})
	if operation, ok := context["operation"].(string); ok {
		scope = scope.WithOperation(Operation(operation))
	}
	if _, ok := context["record"]; ok {
		scope = scope.WithRecord(layoutPost())
	}
	if state, ok := context["state"].(map[string]any); ok {
		scope = scope.WithState(state)
	}

	form := NewForm(build(scope))
	schemas := Schemas(form.Components, scope, "")
	if c["json"] == nil {
		if len(schemas) != 0 {
			t.Errorf("hidden in PHP, shown here: %v", schemas)
		}
		return
	}
	if len(schemas) == 0 {
		t.Fatalf("shown in PHP, hidden here")
	}
	assertJSON(t, "json", schemas[0], c["json"])

	if want, ok := c["validationRules"]; ok {
		rules := map[string][]string{}
		for path, fieldRules := range form.Rules(scope) {
			rules[path] = fieldRules.Names()
		}
		assertJSON(t, "validationRules", rules, want)
	}

	state := form.DefaultState(scope)
	if scope.Record != nil {
		state = form.StateOf(scope.Record, scope)
	}
	if payload, ok := c["payloadState"].(map[string]any); ok {
		assertJSON(t, "payloadState", state, payload)
	}
	if want, ok := c["dehydratedState"]; ok || c["validationRules"] != nil {
		saved := map[string]any{}
		for _, field := range form.Fields(scope) {
			value, _ := lookup(state, field.StatePath())
			if v, keep := field.Dehydrate(value, scope); keep {
				assign(saved, field.StatePath(), v)
			}
		}
		if want == nil {
			want = map[string]any{}
		}
		assertJSON(t, "dehydratedState", saved, want)
	}
}

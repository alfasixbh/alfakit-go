package alfakit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/web"
)

// TestRelationshipLayoutSendsOnlyChildFields checks that a layout saved to a relationship
// hydrates only its child fields' state paths: the related record's other columns (a
// password hash, a token) never reach the browser.
func TestRelationshipLayoutSendsOnlyChildFields(t *testing.T) {
	post := fixturePost()
	post.Attributes["author"] = map[string]any{
		"id": int64(1), "name": "Ada Lovelace", "password": "$2y$hash", "remember_token": "secret",
		"profile": map[string]any{"bio": "Mathematician"},
	}
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationEdit).WithRecord(post)
	form := NewForm(
		NewSection("Author",
			NewTextInput("name"),
			NewGroup(NewTextInput("bio")).StatePath("profile"),
		).Relationship("author"),
		NewGroup(NewTextInput("name")).Relationship("author"),
	)
	state := form.StateOf(scope.Record, scope)
	assertJSON(t, "state", state["author"], map[string]any{"name": "Ada Lovelace", "profile": map[string]any{"bio": "Mathematician"}})
}

// TestDatePickerDayFirstFormatRoundTrips checks that a picker storing `d/m/Y` reads and
// writes its own format, without swapping day and month (Carbon::parse reads 01/10 as
// January 10th).
func TestDatePickerDayFirstFormatRoundTrips(t *testing.T) {
	picker := NewDatePicker("published_on").Format("d/m/Y").DisplayFormat("d/m/Y")
	record := NewRecord(1, map[string]any{"published_on": "01/10/2026"})
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationEdit).WithRecord(record)
	if got := picker.Hydrate(record, scope); got != "01/10/2026" {
		t.Errorf("hydrated %v, want 01/10/2026", got)
	}
	if got, _ := picker.Dehydrate("01/10/2026", scope); got != "01/10/2026" {
		t.Errorf("dehydrated %v, want 01/10/2026", got)
	}
	if got, _ := picker.Dehydrate("25/12/2026", scope); got != "25/12/2026" {
		t.Errorf("dehydrated %v, want 25/12/2026", got)
	}
	// A stored ISO date is still read.
	if got := picker.Hydrate(NewRecord(1, map[string]any{"published_on": "2026-10-01"}), scope); got != "01/10/2026" {
		t.Errorf("hydrated ISO as %v, want 01/10/2026", got)
	}

	form := NewForm(NewDatePicker("published_on").Format("d/m/Y").MinDate("2026-01-01").MaxDate("31/12/2026"))
	values, invalid, err := form.Validate(context.Background(), map[string]any{"published_on": "25/12/2026"}, scope)
	if err != nil || len(invalid) > 0 {
		t.Fatalf("valid day-first date refused: %v %v", FirstMessages(invalid), err)
	}
	assertJSON(t, "saved", values, map[string]any{"published_on": "25/12/2026"})
	_, invalid, _ = form.Validate(context.Background(), map[string]any{"published_on": "31/13/2026"}, scope)
	if len(invalid) != 1 {
		t.Errorf("want an invalid date refused, got %v", FirstMessages(invalid))
	}

	dateTime := NewDateTimePicker("starts_at").Format("d/m/Y H:i").Timezone("Europe/Paris")
	if got, _ := dateTime.Dehydrate("01/10/2026 10:00", scope); got != "01/10/2026 08:00" {
		t.Errorf("date-time dehydrated %v, want 01/10/2026 08:00", got)
	}
}

// TestRepeatableEntryCallbacksGetTheItemRecord checks that every callback of an entry inside
// a RepeatableEntry receives the item's record, not the page's.
func TestRepeatableEntryCallbacksGetTheItemRecord(t *testing.T) {
	order := NewRecord(int64(1), map[string]any{"id": int64(1), "number": "ORD-1", "items": []any{
		map[string]any{"id": int64(10), "name": "Pen"},
		map[string]any{"id": int64(11), "name": "Ink"},
	}})
	scope := viewScope(order, "en")
	var seen []any
	entry := NewRepeatableEntry("items",
		NewTextEntry("name").
			FormatStateUsing(func(item EntryItem) any { return item.Record.Text("name") + "#" + item.Record.Text("id") }).
			ColorUsing(func(item EntryItem) string {
				seen = append(seen, item.Record.Key)
				return "primary"
			}).
			VisibleWhen(func(s *Scope) bool { return s.Record != nil && s.Record.Key != int64(1) }),
		NewTextEntry("line").StateUsing(func(s *Scope) any { return s.Record.Text("name") }),
	)
	schemas := Schemas([]Component{entry}, scope, "")
	items, _ := schemas[0]["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("want 2 items, got %#v", schemas[0]["items"])
	}
	for i, want := range []string{"Pen#10", "Ink#11"} {
		children := items[i].([]Map)
		if len(children) != 2 {
			t.Fatalf("item %d: want both entries visible, got %d", i, len(children))
		}
		if encoded, _ := json.Marshal(children[0]); !strings.Contains(string(encoded), want) {
			t.Errorf("item %d: want %s in %s", i, want, encoded)
		}
		if encoded, _ := json.Marshal(children[1]); !strings.Contains(string(encoded), []string{"Pen", "Ink"}[i]) {
			t.Errorf("item %d: StateUsing got the wrong record: %s", i, encoded)
		}
	}
	assertJSON(t, "color callback records", seen, []any{int64(10), int64(11)})
}

// TestMergedExtraAttributesJoinClasses checks that every extra-attributes helper that adds
// to earlier attributes joins `class` instead of replacing it.
func TestMergedExtraAttributesJoinClasses(t *testing.T) {
	first, second := Map{"class": "a", "data-x": "1"}, Map{"class": "b", "data-y": "2"}
	want := Map{"class": "a b", "data-x": "1", "data-y": "2"}

	entry := NewTextEntry("title").ExtraEntryWrapperAttributes(first, false).ExtraEntryWrapperAttributes(second, true)
	assertJSON(t, "entry wrapper", entry.wrapperAttr, want)
	replaced := NewTextEntry("title").ExtraEntryWrapperAttributes(first, false).ExtraEntryWrapperAttributes(second, false)
	assertJSON(t, "entry wrapper replaced", replaced.wrapperAttr, second)

	image := NewImageEntry("cover").ExtraImgAttributes(first, false).ExtraImgAttributes(second, true)
	assertJSON(t, "image entry img", image.imgAttributes, want)

	action := NewAction("go").ExtraAttributes(first).ExtraAttributes(second).
		ExtraModalWindowAttributes(first).ExtraModalWindowAttributes(second).
		ExtraModalOverlayAttributes(first).ExtraModalOverlayAttributes(second)
	assertJSON(t, "action", action.extraAttrs, want)
	assertJSON(t, "modal window", action.windowAttrs, want)
	assertJSON(t, "modal overlay", action.overlayAttrs, want)

	column := NewTextColumn("title").ExtraHeaderAttributes(first).ExtraHeaderAttributes(second).
		ExtraCellAttributes(first).ExtraCellAttributes(second)
	assertJSON(t, "column header", column.extraHeaderAttributes, want)
	cell := Map{}
	for _, extra := range column.extraCellAttributes {
		cell = merged(cell, extra(nil))
	}
	assertJSON(t, "column cells", cell, want)
	if got := mergedCellAttributes(column.extraCellAttributes, nil); !mapsEqualJSON(got, want) {
		t.Errorf("cell attributes = %v, want %v", got, want)
	}

	imageColumn := NewImageColumn("cover").ExtraImgAttributes(first).ExtraImgAttributes(second)
	assertJSON(t, "image column img", imageColumn.extraImgAttributes, want)
}

func mapsEqualJSON(a, b Map) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// TestSearchesTreatLikeWildcardsAsText checks that `%`, `_`, `\` and the escape character
// `!` in the table search, a column search and the relationship options search match only
// themselves (SQLite here; the `escape '!'` clause is the same on Postgres and MySQL).
func TestSearchesTreatLikeWildcardsAsText(t *testing.T) {
	f := newTableFixtures(t)
	table := posts().Columns(NewTextColumn("title").SearchableIndividually(true)).DefaultSort("id", "asc")
	titles := func(query string) []string {
		var found []string
		records, _ := f.render(table, query, fixturePostsSource(), false)["records"].([]Map)
		for _, record := range records {
			found = append(found, record["cells"].(Map)["title"].(Map)["state"].(string))
		}
		return found
	}
	for query, want := range map[string]string{
		"search=%25":                   "[Epsilon 50%_off]",
		"search=_":                     "[Epsilon 50%_off]",
		"search=50%25_":                "[Epsilon 50%_off]",
		"search=a_p":                   "[]",
		"search=%5C":                   "[]",
		"search=!":                     "[]",
		"columnSearch%5Btitle%5D=%25":  "[Epsilon 50%_off]",
		"columnSearch%5Btitle%5D=_":    "[Epsilon 50%_off]",
		"columnSearch%5Btitle%5D=l_ha": "[]",
		"columnSearch%5Btitle%5D=%5C":  "[]",
	} {
		if got := fmt.Sprint(titles(query)); got != want {
			t.Errorf("%s: %s, want %s", query, got, want)
		}
	}

	source := fixturePostsSource()
	for search, want := range map[string]int{"%": 0, "_": 0, "\\": 0, "!": 0, "Ada": 1} {
		options, err := source.Options(f.ctx, OptionsQuery{Relation: "author", TitleAttribute: "name", Search: search})
		if err != nil {
			t.Fatal(err)
		}
		if len(options) != want {
			t.Errorf("options for %q: %v, want %d", search, options, want)
		}
	}
}

// fxNested is fxResource nested under a parent's relationship.
type fxNested struct {
	fxResource
	parent ParentResource
}

func (r fxNested) Parent() ParentResource { return r.parent }

// TestPanelRefusesCollidingRoutes checks that resources and pages whose routes or slugs
// collide are refused when the panel is checked (and so when its routes are registered),
// instead of one silently shadowing the other.
func TestPanelRefusesCollidingRoutes(t *testing.T) {
	comments := fxResource{slug: "comments", label: "comment"}
	nested := func(slug string) fxNested {
		return fxNested{fxResource{slug: slug, label: slug}, ParentResource{Resource: "posts", Relationship: "comments"}}
	}
	for name, c := range map[string]struct {
		panel *Panel
		want  string
	}{
		"nested and top-level resource share a slug": {fxPanel().Resource(fxPosts(1), comments, nested("comments")), `share the slug "comments"`},
		"two resources share a slug":                 {fxPanel().Resource(fxPosts(1), fxPosts(2)), `share the slug "posts"`},
		"nested slug is the parent's edit page":      {fxPanel().Resource(fxPosts(1), nested("edit")), `admin/posts/{record}/edit`},
		"custom page on a resource's list":           {fxPanel().Resource(fxPosts(1)).Page(fxPage{slug: "posts", title: "Posts"}), `admin/posts`},
		"custom page on an internal endpoint":        {fxPanel().Page(fxPage{slug: "_alfakit/global-search", title: "x"}), `admin/_alfakit/global-search`},
		"custom page on the sign-in page":            {fxPanel().Page(fxPage{slug: "login", title: "x"}), `admin/login`},
		"nested resource under a missing parent":     {fxPanel().Resource(nested("notes")), `parent resource "posts"`},
	} {
		err := c.panel.Validate()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error with %s", name, err, c.want)
		}
	}
	if err := fxPanel().Resource(fxPosts(1), nested("comments"), fxCategories()).Page(fxPage{slug: "reports", title: "Reports"}).Validate(); err != nil {
		t.Errorf("valid panel refused: %v", err)
	}
}

// TestSafeRedirectRule checks PHP 0.2.15's redirect rule (`Url::safeRedirect`) on its test
// vectors, for a request to https://app.test/admin.
func TestSafeRedirectRule(t *testing.T) {
	r := web.NewRequest(httptest.NewRequest("GET", "https://app.test/admin", nil))
	for location, want := range map[string][2]bool{ // default, external
		"/admin/posts?x=1#y":                  {true, true},
		"/":                                   {true, true},
		"/files/my doc":                       {true, true},
		"https://app.test/admin":              {true, true},
		"http://APP.test:8080/admin":          {true, true},
		"https://evil.test/":                  {false, true},
		"https://checkout.stripe.com/c/pay/x": {false, true},
		"//evil.test":                         {false, false},
		`/\evil.test`:                         {false, false},
		"/\t/evil.test":                       {false, false},
		`https://app.test\@evil.test`:         {false, false},
		"https://user@app.test/":              {false, false},
		"https://app.test@evil.test/":         {false, false},
		"https:evil.test":                     {false, false},
		"https:///evil.test":                  {false, false},
		"javascript:alert(1)":                 {false, false},
		"mailto:a@b.c":                        {false, false},
		"ftp://app.test/x":                    {false, false},
		"posts/1":                             {false, false},
		"?page=2":                             {false, false},
		"#top":                                {false, false},
		"":                                    {false, false},
		"   ":                                 {false, false},
		"/admin\x7f":                          {false, false},
	} {
		for i, external := range []bool{false, true} {
			got := SafeRedirect(location, external, r)
			if (got != "") != want[i] {
				t.Errorf("SafeRedirect(%q, external %v) = %q, want allowed %v", location, external, got, want[i])
			}
		}
	}
	if got := SafeRedirect("  /admin  ", false, r); got != "/admin" {
		t.Errorf("trimmed: %q", got)
	}
	for location, want := range map[string]bool{
		"/admin": false, "https://app.test/x": false, "https://app.test:443/x": false,
		"http://app.test/x": true, "https://app.test:8443/x": true, "https://evil.test/": true,
	} {
		if got := IsExternalRedirect(location, r); got != want {
			t.Errorf("IsExternalRedirect(%q) = %v, want %v", location, got, want)
		}
	}
}

// TestSuccessRedirectURLFollowsTheRule checks that an action's success URL to another host is
// ignored (the browser goes back) unless the action opts in with external.
func TestSuccessRedirectURLFollowsTheRule(t *testing.T) {
	r := web.NewRequest(httptest.NewRequest("POST", "https://app.test/admin/_alfakit/actions", nil))
	run := func(action *Action) string {
		t.Helper()
		call := NewActionContext(fxScope())
		outcome, err := ExecuteAction([]*Action{action}, call, RunRequest{}, RunEnv{Request: r, Notifications: &Notifications{}})
		if err != nil {
			t.Fatal(err)
		}
		return outcome.Redirect
	}
	handler := func(*ActionCall) (ActionResult, error) { return ActionResult{}, nil }
	for _, c := range []struct {
		action *Action
		want   string
	}{
		{NewAction("go").Action(handler).SuccessRedirectURL("https://evil.example/x"), ""},
		{NewAction("go").Action(handler).SuccessRedirectURL("//evil.example/x", true), ""},
		{NewAction("go").Action(handler).SuccessRedirectURL("javascript:alert(1)", true), ""},
		{NewAction("go").Action(handler).SuccessRedirectURL("https://evil.example/x", true), "https://evil.example/x"},
		{NewAction("go").Action(handler).SuccessRedirectURL("https://app.test/admin/posts"), "https://app.test/admin/posts"},
		{NewAction("go").Action(handler).SuccessRedirectURL("/admin/posts"), "/admin/posts"},
		{NewAction("go").Action(handler).SuccessRedirectURLUsing(func(*ActionContext) string { return "https://evil.example/x" }), ""},
		{NewAction("go").Action(handler).SuccessRedirectURLUsing(func(*ActionContext) string { return "https://pay.example/x" }, true), "https://pay.example/x"},
	} {
		if got := run(c.action); got != c.want {
			t.Errorf("%q (external %v): redirect %q, want %q", c.action.successRedirect, c.action.successExternal, got, c.want)
		}
	}
}

// TestRepeatableEntryTableNamesColumnsWithoutRendering checks that a RepeatableEntry shown as
// a table names its columns without rendering the children for the page's record: their
// callbacks only ever see the items' records (PHP 0.2.15, serializesChildSchema).
func TestRepeatableEntryTableNamesColumnsWithoutRendering(t *testing.T) {
	order := NewRecord(int64(1), map[string]any{"id": int64(1), "number": "ORD-1", "items": []any{
		map[string]any{"id": int64(10), "name": "Pen"},
		map[string]any{"id": int64(11), "name": "Ink"},
	}})
	var seen []any
	entry := NewRepeatableEntry("items",
		NewTextEntry("line").StateUsing(func(s *Scope) any {
			seen = append(seen, s.Record.Key)
			return s.Record.Text("name")
		}),
		NewTextEntry("name"),
	).Table(NewTableColumn("Line"), NewTableColumn("Name"))
	schemas := Schemas([]Component{entry}, viewScope(order, "en"), "")
	assertJSON(t, "records seen", seen, []any{int64(10), int64(11)})
	table, _ := schemas[0]["table"].([]Map)
	if len(table) != 2 || table[0]["name"] != "line" || table[1]["name"] != "name" {
		t.Errorf("table columns: %v", schemas[0]["table"])
	}
}

// TestMergedMatchesPHPAttributesMerge checks merged() against PHP's Attributes::merge():
// classes joined without duplicates (an array or map read like @class), styles joined with
// "; ", other attributes replaced.
func TestMergedMatchesPHPAttributesMerge(t *testing.T) {
	for i, c := range []struct{ into, more, want Map }{
		{Map{"class": "a b", "style": "color: red", "id": "x"}, Map{"class": "b c", "style": "margin: 0;", "id": "y"}, Map{"class": "a b c", "style": "color: red; margin: 0;", "id": "y"}},
		{Map{"class": "a"}, Map{"class": map[string]any{"b": true, "c": false}}, Map{"class": "a b"}},
		{Map{"class": "a"}, Map{"class": []any{"b", "a"}}, Map{"class": "a b"}},
		{Map{}, Map{"class": "a"}, Map{"class": "a"}},
		{nil, Map{"class": []any{"a", "b"}}, Map{"class": "a b"}},
		{Map{"class": nil}, Map{"class": " a "}, Map{"class": " a "}},
		{Map{"class": "a"}, Map{"data-x": "1"}, Map{"class": "a", "data-x": "1"}},
		{Map{"style": "color: red;;"}, Map{"style": ""}, Map{"style": "color: red"}},
		{Map{"style": " ; "}, Map{"style": " margin: 0 "}, Map{"style": "margin: 0"}},
		{Map{"class": "  a\tb  "}, Map{"class": "b\nc"}, Map{"class": "a b c"}},
	} {
		assertJSON(t, fmt.Sprintf("case %d", i), merged(c.into, c.more), c.want)
	}
}

// TestDatePickerBoundsUseTheFieldFormat checks PHP 0.2.15's bounds: a string minDate/maxDate is
// sent in the field's format (the datalist is not reformatted), the error names the bound in
// that format, and values compare by day, time of day or moment depending on the picker.
func TestDatePickerBoundsUseTheFieldFormat(t *testing.T) {
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationCreate)
	picker := NewDatePicker("due_on").Format("d/m/Y").MinDate("2026-12-01").MaxDate("31/12/2026").Datalist("2026-12-24")
	schema := picker.ToSchema(&SchemaContext{Scope: scope})
	assertJSON(t, "bounds", Map{"minDate": schema["minDate"], "maxDate": schema["maxDate"], "datalist": schema["datalist"]},
		Map{"minDate": "01/12/2026", "maxDate": "31/12/2026", "datalist": []string{"2026-12-24"}})

	form := NewForm(picker)
	validate := func(f *Form, value string) map[string]string {
		_, invalid, err := f.Validate(context.Background(), map[string]any{f.Fields(scope)[0].StatePath(): value}, scope)
		if err != nil {
			t.Fatal(err)
		}
		return FirstMessages(invalid)
	}
	assertJSON(t, "before min", validate(form, "30/11/2026"), map[string]string{"due_on": "The due on field must be a date after or equal to 01/12/2026."})
	assertJSON(t, "in range", validate(form, "05/12/2026"), map[string]string{})
	assertJSON(t, "after max", validate(form, "01/01/2027"), map[string]string{"due_on": "The due on field must be a date before or equal to 31/12/2026."})

	// A time of day compares as a time: "08:59:00" is before "09:00" whatever the day.
	times := NewForm(NewTimePicker("starts_at").Seconds(true).MinDate("09:00").MaxDate("17:30"))
	assertJSON(t, "time schema", times.Components[0].ToSchema(&SchemaContext{Scope: scope})["minDate"], "09:00:00")
	assertJSON(t, "time before", validate(times, "08:59:00"), map[string]string{"starts_at": "The starts at field must be a date after or equal to 09:00:00."})
	assertJSON(t, "time in range", validate(times, "09:00:00"), map[string]string{})

	// A date compares as a day: the bound's time does not matter.
	days := NewForm(NewDatePicker("due_on").MaxDate("2026-12-05 10:00"))
	assertJSON(t, "same day", validate(days, "2026-12-05"), map[string]string{})
}

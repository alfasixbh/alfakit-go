package alfakit

import "testing"

// TestCreatePageFormBlock compares a create page's form block with the PHP package's (the
// FxPages CreatePost resource). The page's actions differ on purpose: PHP adds "Create &
// create another" and marks Create as opening a modal; neither is ported yet.
func TestCreatePageFormBlock(t *testing.T) {
	c := caseOf(t, loadCases(t, "pages/CreateRecord.json"), "create page")
	page := c["response"].(map[string]any)["body"].(map[string]any)["props"].(map[string]any)["page"].(map[string]any)
	want := page["content"].([]any)[0].(map[string]any)

	scope := NewScope("admin", PanelUser{Key: int64(1)}).WithOperation(OperationCreate)
	form := NewForm(
		NewSection("Content",
			NewTextInput("title").Required().MaxLength(100),
			NewTextInput("slug"),
			NewSelect("category_id").Options(Option{int64(1), "News"}, Option{int64(2), "Tech"}),
			NewToggle("is_published"),
			NewTextarea("body"),
		),
	)
	got := form.Block(scope, form.DefaultState(scope), nil)

	assertJSON(t, "form block", without(got, "actions"), without(want, "actions"))
	assertJSON(t, "submit action", formActions(scope, "create", "Create", "x")[0], without(want["actions"].([]any)[0].(map[string]any), "hasModal"))
}

// TestViewPageEditAction compares the view page's Edit header action with the PHP package's
// (URLs are relative in Go, see PORTING.md).
func TestViewPageEditAction(t *testing.T) {
	c := caseOf(t, loadCases(t, "pages/ViewRecord.json"), "view page: infolist, relation managers, sub-navigation")
	page := c["response"].(map[string]any)["body"].(map[string]any)["props"].(map[string]any)["page"].(map[string]any)
	want := page["headerActions"].([]any)[0]
	record := NewRecord(int64(1), map[string]any{"id": int64(1), "title": "Hello world"})
	owner := &ActionOwner{ModelLabel: "post", RecordTitleAttribute: "title", PageRecord: int64(1), URL: func(page string, r *Record) string {
		if page == "edit" && r != nil {
			return "http://localhost/admin/posts/" + r.KeyString() + "/edit"
		}
		return ""
	}}
	context := NewActionContext(NewScope("admin", PanelUser{})).WithOwner(owner).WithRecord(record)
	assertJSON(t, "edit header action", NewEditAction().ToSchema(context), want)
}

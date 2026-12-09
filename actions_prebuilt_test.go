package alfakit

import (
	"context"
	"fmt"
	"testing"
)

// The prebuilt actions against the PHP fixtures: Create, Edit, View, Delete, ForceDelete,
// Restore, Replicate (and the bulk ones), Associate, Dissociate, Attach, Detach.

func titleForm() []Component { return []Component{NewTextInput("title")} }

const (
	skipUndo         = "undo is not ported"
	skipBeforeRecord = "offeredBeforeRecord() is not ported"
	skipSelect       = "modal: the record Select's JSON (selectedLabels, searchDebounce, options loaded by search) is the forms area's Select"
	notPortedWhole   = "not ported in this area: Export, Import, History, Impersonate and LocaleSwitcher need their own subsystems (queued exports, uploads, record versions, impersonation, locales)"
)

func TestCreateActionFixtures(t *testing.T) {
	checkActionFixture(t, "CreateAction.json", map[string]actionBuilder{
		"list page header: link to create page": one(NewCreateAction()),
		"with form: modal":                      one(NewCreateAction().Form(NewTextInput("title").Required())),
		"run: creates":                          one(NewCreateAction().Form(NewTextInput("title").Required())),
		"run: create another argument":          one(NewCreateAction().Form(NewTextInput("title").Required())),
		"createAnother(false)":                  one(NewCreateAction().Form(titleForm()...).CreateAnother(false)),
		"createAnotherAction + preserveFormDataWhenCreatingAnother": one(NewCreateAction().Form(titleForm()...).
			CreateAnotherAction(func(button *Action) *Action { return button.Label("Save & next") }).
			PreserveFormDataWhenCreatingAnother([]string{"title"})),
		"run: mutateDataUsing + using": one(NewCreateAction().Form(titleForm()...).
			MutateFormDataUsing(func(data map[string]any) map[string]any { data["slug"] = "mutated"; return data }).
			Action(func(call *ActionCall) (ActionResult, error) {
				title, _ := call.Data["title"].(string)
				call.Data["title"] = title + "!"
				_, err := call.Source.Create(call.Context(), call.Data)
				return ActionResult{}, err
			})),
		"run: validation error":                         one(NewCreateAction().Form(NewTextInput("title").Required())),
		"relation manager header (comments)":            one(NewCreateAction()),
		"relation manager header (tags, BelongsToMany)": one(NewCreateAction()),
	}, map[string]string{
		"custom page: model()": "custom pages are the pages area's; on a page, an owner gives CreateAction its model",
	})
}

func TestEditViewActionFixtures(t *testing.T) {
	checkActionFixture(t, "EditAction.json", map[string]actionBuilder{
		"table row: link to edit page":                  one(NewEditAction()),
		"view page header":                              one(NewEditAction()),
		"table row with form: modal filled from record": one(NewEditAction().Form(titleForm()...)),
		"run: saves":                                    one(NewEditAction().Form(titleForm()...)),
		"run: mutateRecordDataUsing + mutateDataUsing + using": one(NewEditAction().Form(titleForm()...).
			MutateRecordDataUsing(func(data map[string]any) map[string]any {
				title, _ := data["title"].(string)
				data["title"] = "pre: " + title
				return data
			}).
			MutateFormDataUsing(func(data map[string]any) map[string]any { data["slug"] = "edited"; return data })),
		"relation manager row (comments)":                    one(NewEditAction()),
		"tags row edits pivot? ":                             one(NewEditAction()),
		"without offeredBeforeRecord: hidden without record": items(NewEditAction(), NewAction("other")),
	}, map[string]string{"offeredBeforeRecord": skipBeforeRecord})

	checkActionFixture(t, "ViewAction.json", map[string]actionBuilder{
		"table row: link to view page":               one(NewViewAction()),
		"edit page header":                           one(NewViewAction()),
		"row with infolist modal (relation manager)": one(NewViewAction()),
	}, map[string]string{"custom infolist in modal": "infolist entries are the infolists area's"})
}

func TestDeleteRestoreActionFixtures(t *testing.T) {
	checkActionFixture(t, "DeleteAction.json", map[string]actionBuilder{
		"edit page header": one(NewDeleteAction()),
		"run from edit page: soft deletes, redirects to index": one(NewDeleteAction()),
		"table row":          one(NewDeleteAction()),
		"run from table row": one(NewDeleteAction()),
		"hidden for trashed record (view page of trashed post)": items(NewDeleteAction(), NewRestoreAction(), NewForceDeleteAction()),
		"customised":                      one(NewDeleteAction().Label("Remove").ModalHeading("Remove post?").SuccessNotificationTitle("Gone")),
		"relation manager row (comments)": one(NewDeleteAction()),
	}, map[string]string{"undoable delete": skipUndo})
	checkActionFixture(t, "ForceDeleteAction.json", map[string]actionBuilder{
		"view page of trashed record": one(NewForceDeleteAction()),
		"run":                         one(NewForceDeleteAction()),
		"hidden on non-trashed":       items(NewForceDeleteAction(), NewAction("other")),
	}, nil)
	checkActionFixture(t, "RestoreAction.json", map[string]actionBuilder{
		"view page of trashed record": one(NewRestoreAction()),
		"run":                         one(NewRestoreAction()),
		"hidden on non-trashed":       items(NewRestoreAction(), NewAction("other")),
	}, nil)
	checkActionFixture(t, "ReplicateAction.json", map[string]actionBuilder{
		"table row":         one(NewReplicateAction()),
		"run: replicates":   one(NewReplicateAction("slug")),
		"with form + hooks": one(NewReplicateAction().Form(titleForm()...)),
	}, nil)
}

func TestBulkPrebuiltActionFixtures(t *testing.T) {
	checkActionFixture(t, "DeleteBulkAction.json", map[string]actionBuilder{
		"default": one(NewDeleteBulkAction()), "run": one(NewDeleteBulkAction()),
		"relation manager (comments)": one(NewDeleteBulkAction()),
	}, nil)
	checkActionFixture(t, "ForceDeleteBulkAction.json", map[string]actionBuilder{
		"default": one(NewForceDeleteBulkAction()), "run": one(NewForceDeleteBulkAction()),
	}, nil)
	checkActionFixture(t, "RestoreBulkAction.json", map[string]actionBuilder{
		"default": one(NewRestoreBulkAction()), "run": one(NewRestoreBulkAction()),
	}, nil)
}

func TestRelationActionFixtures(t *testing.T) {
	checkActionFixture(t, "AssociateAction.json", map[string]actionBuilder{
		"comments header": one(NewAssociateAction(false)),
		"options":         one(NewAssociateAction(true)),
		"run":             one(NewAssociateAction(false)),
	}, map[string]string{"comments header": skipSelect, "options": skipSelect, "run": skipSelect})
	checkActionFixture(t, "DissociateAction.json", map[string]actionBuilder{
		"comments row": one(NewDissociateAction()), "run": one(NewDissociateAction()),
	}, nil)
	checkActionFixture(t, "DissociateBulkAction.json", map[string]actionBuilder{
		"comments bulk": one(NewDissociateBulkAction()), "run": one(NewDissociateBulkAction()),
	}, nil)
	checkActionFixture(t, "AttachAction.json", map[string]actionBuilder{
		"tags header": one(NewAttachAction(false)),
		"options: preloadRecordSelect, multiple, recordSelectSearchColumns": one(NewAttachAction(true)),
		"run: attaches": one(NewAttachAction(false)),
	}, map[string]string{
		"tags header": skipSelect,
		"options: preloadRecordSelect, multiple, recordSelectSearchColumns": skipSelect,
		"run: attaches": skipSelect,
		"with pivot form + recordSelect customised": "recordSelect()/recordSelectOptionsQuery(): NewAttachAction(multiple, pivot...) builds the select",
		"tableSelect":     "ModalTableSelect is not ported",
		"allowDuplicates": "allowDuplicates() is not ported",
	})
	checkActionFixture(t, "DetachAction.json", map[string]actionBuilder{
		"tags row": one(NewDetachAction()), "run": one(NewDetachAction()),
	}, nil)
	checkActionFixture(t, "DetachBulkAction.json", map[string]actionBuilder{
		"tags bulk": one(NewDetachBulkAction()), "run": one(NewDetachBulkAction()),
	}, nil)
}

// TestRelationActionsLinkRecords: Associate and Attach only link records their select
// offered, and Detach and Dissociate unlink.
func TestRelationActionsLinkRecords(t *testing.T) {
	app := newFxApp(false)
	run := func(action *Action, slot string, data map[string]any) error {
		outcome, err := ExecuteAction([]*Action{action}, app.contextOf(slot), RunRequest{Data: data}, RunEnv{})
		if err == nil && outcome.Status != RunSuccess {
			return fmt.Errorf("%s: %v", outcome.Status, outcome.Errors)
		}
		return err
	}
	if err := run(NewAttachAction(false), "tags-header", map[string]any{"recordId": "1"}); err == nil {
		t.Fatal("attached a record the select did not offer")
	}
	if err := run(NewAttachAction(false), "tags-header", map[string]any{"recordId": "2"}); err != nil {
		t.Fatal(err)
	}
	if record, _ := app.pivot.Find(context.Background(), "2", nil); record == nil || keyString(record.Get("post_id")) != "1" {
		t.Fatalf("not attached: %v", record)
	}
	app.comments.rows = append(app.comments.rows, NewRecord(int64(2), map[string]any{"id": int64(2), "body": "Orphan"}))
	if err := run(NewAssociateAction(false), "comments-header", map[string]any{"recordId": "2"}); err != nil {
		t.Fatal(err)
	}
	if record, _ := app.comments.Find(context.Background(), 2, nil); keyString(record.Get("post_id")) != "1" {
		t.Fatalf("not associated: %v", record.Attributes)
	}
}

func TestOutOfScopeActionFixtures(t *testing.T) {
	for _, file := range []string{"ExportAction.json", "ExportBulkAction.json", "HistoryAction.json", "ImpersonateAction.json", "ImportAction.json", "LocaleSwitcher.json"} {
		skipped := map[string]string{}
		for name := range loadCases(t, "actions/"+file) {
			skipped[name] = notPortedWhole
		}
		checkActionFixture(t, file, nil, skipped)
	}
}

// TestPrebuiltTextsAreTranslated: prebuilt labels, headings and buttons follow the scope's
// language (English without a translation).
func TestPrebuiltTextsAreTranslated(t *testing.T) {
	ar := NewTranslator("ar")
	owner := &ActionOwner{ModelLabel: "post", PluralModelLabel: "posts", Can: func(Ability, *Scope) bool { return true },
		URL: func(string, *Record) string { return "/admin/posts/create" }}
	c := NewActionContext(NewScope("admin", PanelUser{}).WithTranslator(ar)).WithOwner(owner)
	if got, want := NewCreateAction().ToSchema(c)["label"], ar.T("actions.create.label", "label", "post"); got != want || got == "New post" {
		t.Errorf("create label in Arabic: %v, want %v", got, want)
	}
	record := NewRecord(int64(1), map[string]any{"id": int64(1)})
	modal, err := ActionModal([]*Action{NewDeleteAction()}, c.WithRecord(record), nil)
	if err != nil {
		t.Fatal(err)
	}
	if modal["submitLabel"] != ar.T("actions.delete.modal.submit") || modal["cancelLabel"] != ar.T("actions.modal.cancel") ||
		modal["description"] != ar.T("actions.modal.confirmation") {
		t.Errorf("delete modal in Arabic: %v", modal)
	}
	if got := NewBulkActionGroup().ToSchema(c)["label"]; got != ar.T("tables.selection.bulk_actions") {
		t.Errorf("bulk actions label in Arabic: %v", got)
	}
	if got := NewCreateAction().ToSchema(NewActionContext(NewScope("admin", PanelUser{})).WithOwner(owner))["label"]; got != "New post" {
		t.Errorf("create label in English: %v", got)
	}
}

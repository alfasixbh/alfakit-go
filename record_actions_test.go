package alfakit

import "testing"

// fxHeaderResource returns DeleteAction, EditAction and ViewAction from HeaderActions for
// every page but the list, as a fresh app following the docs does.
type fxHeaderResource struct{ fxResource }

func (fxHeaderResource) HeaderActions(page string, _ *Scope) []ActionItem {
	if page == "list" {
		return []ActionItem{NewCreateAction()}
	}
	return []ActionItem{NewViewAction(), NewEditAction(), NewDeleteAction(), NewRestoreAction(), NewForceDeleteAction(), NewReplicateAction()}
}

// TestRecordActionsNeedARecord checks that actions whose ability is about one record
// (delete, update, restore, forceDelete, replicate) are hidden where there is no record, a
// resource's create page, as PHP's Resource::can() denies them. On the edit page, with the
// record, they are shown.
func TestRecordActionsNeedARecord(t *testing.T) {
	p := NewPanel[fxUser]("admin")
	resource := fxHeaderResource{fxPosts(0)}
	scope := NewScope("admin", ada())
	names := func(actions []Map) map[string]bool {
		found := map[string]bool{}
		for _, action := range actions {
			found[action["name"].(string)] = true
		}
		return found
	}

	create := names(ActionSchemas(p.headerActionsFor(resource, "create", scope), NewActionContext(scope).WithOwner(p.resourceOwner(resource, nil))))
	for _, name := range []string{"view", "edit", "delete", "restore", "forceDelete", "replicate"} {
		if create[name] {
			t.Errorf("the create page shows %s, which needs a record", name)
		}
	}

	record := NewRecord(int64(1), map[string]any{"id": int64(1), "title": "Alpha"})
	edit := names(ActionSchemas(p.headerActionsFor(resource, "edit", scope), NewActionContext(scope).WithOwner(p.resourceOwner(resource, record.Key)).WithRecord(record)))
	for _, name := range []string{"view", "edit", "delete", "replicate"} {
		if !edit[name] {
			t.Errorf("the edit page hides %s: %v", name, edit)
		}
	}

	// Without a resource's Authorizer too: an owner that allows everything.
	owner := &ActionOwner{ModelLabel: "post", Can: func(Ability, *Scope) bool { return true }}
	c := NewActionContext(scope).WithOwner(owner)
	if NewDeleteAction().IsAuthorized(c) || !NewDeleteAction().IsAuthorized(c.WithRecord(record)) {
		t.Error("DeleteAction: unauthorised without a record, authorised with one")
	}
	if !NewDeleteBulkAction().IsAuthorized(c) {
		t.Error("DeleteBulkAction checks its records when it runs, not here")
	}
}

// TestEditableCellsAreDisabledWithoutUpdate: a toggle column's cell is disabled for a
// record the user may not update (the cell endpoint answers 403 for it), as PHP's
// isDisabledForRecord(), and stays enabled for the others.
func TestEditableCellsAreDisabledWithoutUpdate(t *testing.T) {
	ctx := fixtureDB(t)
	s := NewScope("admin", ada()).WithContext(ctx)
	owner := &ActionOwner{ModelLabel: "post", Can: func(ability Ability, s *Scope) bool {
		return ability != AbilityUpdate || s.Record == nil || s.Record.KeyString() != "1"
	}}
	table := posts().DefaultSort("id", "asc").Columns(NewToggleColumn("is_featured"), NewSelectColumn("status").Options(Option{Value: "draft", Label: "Draft"})).ActionOwner(owner)
	schema, err := table.Load(ctx, fixturePostsSource(), ParseTableState("", table.Identifier()), s)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range schema["records"].([]Map) {
		cells := row["cells"].(Map)
		for _, name := range []string{"is_featured", "status"} {
			cell, _ := cells[name].(Map)
			disabled := cell != nil && cell["disabled"] == true
			if want := row["key"] == "1" || row["key"] == int64(1); disabled != want {
				t.Errorf("record %v, %s: disabled %v, want %v", row["key"], name, disabled, want)
			}
		}
	}
}

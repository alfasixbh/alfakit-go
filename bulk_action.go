package alfakit

import (
	"context"

	"go.laravel.com/web"
)

// The UI strings of bulk actions.
const (
	bulkGroupLabel         = "Bulk actions"
	bulkDelete             = "Delete"
	bulkDeleteHeading      = "Delete selected records"
	bulkDeleted            = "Deleted"
	bulkRestore            = "Restore"
	bulkRestoreHeading     = "Restore selected records"
	bulkRestored           = "Restored"
	bulkForceDelete        = "Force delete"
	bulkForceDeleteHeading = "Force delete selected records"
)

// BulkCall is what a bulk action's handler receives.
type BulkCall struct {
	Scope *Scope
	// Records are the selected records (selectable ones only).
	Records []*Record
	// Data is the modal form's data, if any.
	Data map[string]any
	// Source is the resource's data source.
	Source DataSource
	// Request is the HTTP request.
	Request *web.Request
}

// Context is the request's context.
func (c *BulkCall) Context() context.Context { return c.Scope.Context() }

// BulkHandler runs a bulk action on the server.
type BulkHandler func(call *BulkCall) (ActionResult, error)

// BulkAction is an action over the selected records of a table (or every record matching
// its filters and search). The renderer posts it to the action endpoint with `records`
// (the selected keys) or `allRecords`. PHP: Actions\BulkAction.
type BulkAction struct {
	action       *Action
	handler      BulkHandler
	keepSelected bool
	hidden       bool
}

// NewBulkAction returns a bulk action by name.
func NewBulkAction(name string) *BulkAction { return &BulkAction{action: NewAction(name)} }

// Name is the action's name.
func (b *BulkAction) Name() string { return b.action.Name() }

// Label sets the label (default: made from the name).
func (b *BulkAction) Label(label string) *BulkAction { b.action.Label(label); return b }

// Icon is shown before the label.
func (b *BulkAction) Icon(icon string) *BulkAction { b.action.Icon(icon); return b }

// Color is `primary`, `danger`, `gray`, … .
func (b *BulkAction) Color(color string) *BulkAction { b.action.Color(color); return b }

// RequiresConfirmation asks before running.
func (b *BulkAction) RequiresConfirmation() *BulkAction { b.action.RequiresConfirmation(); return b }

// Modal asks before running, with these texts.
func (b *BulkAction) Modal(modal Modal) *BulkAction { b.action.Modal(modal); return b }

// HasModal reports whether the action asks before running.
func (b *BulkAction) HasModal() bool { return b.action.HasModal() }

// Handle sets the handler that runs with the selected records.
func (b *BulkAction) Handle(handler BulkHandler) *BulkAction {
	b.handler = handler
	// The schema says `hasAction`; the records handler is what runs.
	b.action.Action(func(*ActionCall) (ActionResult, error) { return ActionResult{}, nil })
	return b
}

// KeepSelection keeps the selection after the action (`deselectRecordsAfterCompletion(false)`).
func (b *BulkAction) KeepSelection() *BulkAction { b.keepSelected = true; return b }

// Hidden hides the bulk action (selection turns off when no other is visible).
func (b *BulkAction) Hidden() *BulkAction { b.hidden = true; return b }

// IsVisible reports whether the bulk action is shown.
func (b *BulkAction) IsVisible() bool { return !b.hidden }

// ToSchema is the action in the schema contract.
func (b *BulkAction) ToSchema(s *Scope) Map { return b.action.ToSchema(nil, s) }

// ModalSchema is the confirmation modal.
func (b *BulkAction) ModalSchema() Map { return b.action.ModalSchema(nil, "") }

// BulkEntry is an entry of a table's bulk actions: one action, or a group under one menu.
type BulkEntry struct {
	action  *BulkAction
	actions []*BulkAction
	label   string
	icon    string
}

// BulkActions are bulk actions shown each on its own.
func BulkActions(actions ...*BulkAction) []BulkEntry {
	entries := make([]BulkEntry, 0, len(actions))
	for _, action := range actions {
		entries = append(entries, BulkEntry{action: action})
	}
	return entries
}

// BulkActionGroup puts bulk actions under one menu ("Bulk actions").
func BulkActionGroup(actions ...*BulkAction) BulkEntry {
	return BulkEntry{actions: actions}
}

// Label sets a group's label.
func (e BulkEntry) Label(label string) BulkEntry { e.label = label; return e }

// Icon sets a group's icon.
func (e BulkEntry) Icon(icon string) BulkEntry { e.icon = icon; return e }

func (e BulkEntry) all() []*BulkAction {
	if e.action != nil {
		return []*BulkAction{e.action}
	}
	return e.actions
}

// schema is the entry in the schema contract, or nil when nothing in it is visible.
func (e BulkEntry) schema(s *Scope) Map {
	if e.action != nil {
		if !e.action.IsVisible() {
			return nil
		}
		return e.action.ToSchema(s)
	}
	actions := []Map{}
	for _, action := range e.actions {
		if action.IsVisible() {
			actions = append(actions, action.ToSchema(s))
		}
	}
	if len(actions) == 0 {
		return nil
	}
	return Map{"type": "ActionGroup", "label": orDefault(e.label, bulkGroupLabel), "icon": orDefault(e.icon, "ellipsis-vertical"), "variant": "outline", "actions": actions}
}

// NewDeleteBulkAction deletes the selected records after a confirmation. PHP:
// Actions\DeleteBulkAction.
func NewDeleteBulkAction() *BulkAction {
	return NewBulkAction("delete").Label(bulkDelete).Icon("trash-2").Color("danger").
		Modal(Modal{Heading: bulkDeleteHeading, SubmitLabel: bulkDelete}).Handle(func(call *BulkCall) (ActionResult, error) {
		for _, record := range call.Records {
			if err := call.Source.Delete(call.Context(), record.Key); err != nil {
				return ActionResult{}, err
			}
		}
		return Notify(bulkDeleted), nil
	})
}

// NewRestoreBulkAction restores the selected deleted records. PHP: Actions\RestoreBulkAction.
func NewRestoreBulkAction() *BulkAction {
	return NewBulkAction("restore").Label(bulkRestore).Icon("rotate-ccw").Color("gray").
		Modal(Modal{Heading: bulkRestoreHeading, SubmitLabel: bulkRestore}).Handle(func(call *BulkCall) (ActionResult, error) {
		source, ok := call.Source.(SoftDeletingSource)
		if !ok {
			return ActionResult{}, ErrNotSupported
		}
		for _, record := range call.Records {
			if err := source.Restore(call.Context(), record.Key); err != nil {
				return ActionResult{}, err
			}
		}
		return Notify(bulkRestored), nil
	})
}

// NewForceDeleteBulkAction deletes the selected records for good. PHP:
// Actions\ForceDeleteBulkAction.
func NewForceDeleteBulkAction() *BulkAction {
	return NewBulkAction("forceDelete").Label(bulkForceDelete).Icon("trash-2").Color("danger").
		Modal(Modal{Heading: bulkForceDeleteHeading, SubmitLabel: bulkDelete}).Handle(func(call *BulkCall) (ActionResult, error) {
		source, ok := call.Source.(SoftDeletingSource)
		if !ok {
			return ActionResult{}, ErrNotSupported
		}
		for _, record := range call.Records {
			if err := source.ForceDelete(call.Context(), record.Key); err != nil {
				return ActionResult{}, err
			}
		}
		return Notify(bulkDeleted), nil
	})
}

package alfakit

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"
)

// Prebuilt actions: create, edit, view, delete, force-delete, restore and replicate records
// (and the bulk versions), and associate, dissociate, attach and detach records of a
// relation manager. They read labels, URLs, the form, the data source and authorisation from
// the action's ActionOwner (the resource or relation manager they are shown on).

// The texts of prebuilt actions, translation keys (`:label` is the model label or the
// record's title).
const (
	textCreateLabel         = phraseMark + "actions.create.label"
	textCreateHeading       = phraseMark + "actions.create.modal.heading"
	textCreateSubmit        = phraseMark + "actions.create.modal.submit"
	textCreated             = phraseMark + "actions.create.notification"
	textEditLabel           = phraseMark + "actions.edit.label"
	textEditHeading         = phraseMark + "actions.edit.modal.heading"
	textEditSubmit          = phraseMark + "actions.edit.modal.submit"
	textSaved               = phraseMark + "actions.edit.notification"
	textViewLabel           = phraseMark + "actions.view.label"
	textViewHeading         = phraseMark + "actions.view.modal.heading"
	textDeleteLabel         = phraseMark + "actions.delete.label"
	textDeleteHeading       = phraseMark + "actions.delete.modal.heading"
	textDeleteBulkHeading   = phraseMark + "actions.delete.bulk.heading"
	textDeleteSubmit        = phraseMark + "actions.delete.modal.submit"
	textDeleted             = phraseMark + "actions.delete.notification"
	textForceDeleteLabel    = phraseMark + "actions.force_delete.label"
	textForceDeleteHeading  = phraseMark + "actions.force_delete.modal.heading"
	textForceDeleteBulk     = phraseMark + "actions.force_delete.bulk.heading"
	textForceDeleteDesc     = phraseMark + "actions.force_delete.modal.description"
	textForceDeleted        = phraseMark + "actions.force_delete.notification"
	textRestoreLabel        = phraseMark + "actions.restore.label"
	textRestoreHeading      = phraseMark + "actions.restore.modal.heading"
	textRestoreBulkHeading  = phraseMark + "actions.restore.bulk.heading"
	textRestored            = phraseMark + "actions.restore.notification"
	textReplicateLabel      = phraseMark + "actions.replicate.label"
	textReplicateHeading    = phraseMark + "actions.replicate.modal.heading"
	textReplicated          = phraseMark + "actions.replicate.notification"
	textAssociateLabel      = phraseMark + "actions.associate.label"
	textAssociateHeading    = phraseMark + "actions.associate.modal.heading"
	textAssociated          = phraseMark + "actions.associate.notification"
	textDissociateLabel     = phraseMark + "actions.dissociate.label"
	textDissociateHeading   = phraseMark + "actions.dissociate.modal.heading"
	textDissociateBulk      = phraseMark + "actions.dissociate_bulk.heading"
	textDissociated         = phraseMark + "actions.dissociate.notification"
	textAttachLabel         = phraseMark + "actions.attach.label"
	textAttachHeading       = phraseMark + "actions.attach.modal.heading"
	textAttached            = phraseMark + "actions.attach.notification"
	textDetachLabel         = phraseMark + "actions.detach.label"
	textDetachHeading       = phraseMark + "actions.detach.modal.heading"
	textDetachBulkHeading   = phraseMark + "actions.detach_bulk.heading"
	textDetached            = phraseMark + "actions.detach.notification"
	textRecordSelectLabelID = "recordId"
)

// Replicator is a data source that copies records itself (ReplicateAction). Other sources
// are copied with Find and Create.
type Replicator interface {
	Replicate(ctx context.Context, key any, excluded []string, overrides map[string]any) (any, error)
}

// RelationshipSource links and unlinks related records of a parent: through a has-many
// relationship (Associate, Dissociate: the related records' foreign key) or a
// belongs-to-many one (Attach, Detach: pivot rows, with pivot attributes).
type RelationshipSource interface {
	Associate(ctx context.Context, relation string, parent any, related []any) error
	Dissociate(ctx context.Context, relation string, parent any, related []any) error
	Attach(ctx context.Context, relation string, parent any, related []any, pivot map[string]any) error
	Detach(ctx context.Context, relation string, parent any, related []any) error
}

func notFound() error   { return &web.Error{Status: http.StatusNotFound} }
func badRequest() error { return &web.Error{Status: http.StatusBadRequest} }

// requireRecord is the record a record action runs on.
func requireRecord(call *ActionCall) (*Record, error) {
	if call.Record == nil || call.Source == nil {
		return nil, notFound()
	}
	return call.Record, nil
}

func softDeleting(call *ActionCall) (SoftDeletingSource, error) {
	source, ok := call.Source.(SoftDeletingSource)
	if !ok {
		return nil, ErrNotSupported
	}
	return source, nil
}

func titleHeading(text string) func(c *ActionContext) string {
	return func(c *ActionContext) string {
		return withLabel(translatePhrase(c.Scope, text, "label", c.RecordTitle()), c.RecordTitle())
	}
}

func modelHeading(text string) func(c *ActionContext) string {
	return func(c *ActionContext) string {
		return withLabel(translatePhrase(c.Scope, text, "label", c.ModelLabel()), c.ModelLabel())
	}
}

// leaveDeletedPage goes to the list after deleting the page's own record.
func leaveDeletedPage(c *ActionContext) string {
	if c.Owner == nil || c.Record == nil || c.Owner.PageRecord == nil || keyString(c.Owner.PageRecord) != c.Record.KeyString() {
		return ""
	}
	return c.Owner.PageURL("index", nil)
}

// NewCreateAction opens the owner's create page, or creates a record in a modal (the
// action's form, or the owner's when it has no create page). PHP: Actions\CreateAction.
func NewCreateAction() *Action {
	a := NewAction("create").
		LabelUsing(modelHeading(textCreateLabel)).
		Color("primary").
		Button().
		ModalHeadingUsing(modelHeading(textCreateHeading)).
		ModalSubmitActionLabel(textCreateSubmit).
		SuccessNotificationTitle(textCreated).
		AuthorizeAbility(AbilityCreate).
		Action(func(call *ActionCall) (ActionResult, error) {
			if call.Source == nil {
				return ActionResult{}, notFound()
			}
			key, err := call.Source.Create(call.Context(), call.Data)
			if err != nil {
				return ActionResult{}, err
			}
			if call.Owner != nil && call.Owner.Relationship != nil {
				relationship := call.Owner.Relationship
				err = linkRelated(call.Context(), relationship, []any{key}, nil)
			}
			return ActionResult{}, err
		})
	a.prebuilt = prebuiltCreate
	a.createAnother = &createAnother{enabled: true}
	return a
}

func linkRelated(ctx context.Context, relationship *Relationship, keys []any, pivot map[string]any) error {
	source, ok := relationship.ParentSource.(RelationshipSource)
	if !ok {
		return ErrNotSupported
	}
	if relationship.Kind == BelongsToMany {
		return source.Attach(ctx, relationship.Name, relationship.Parent, keys, pivot)
	}
	return source.Associate(ctx, relationship.Name, relationship.Parent, keys)
}

// NewEditAction opens the owner's edit page, or edits a record in a modal (the action's
// form, or the owner's when it has no edit page). PHP: Actions\EditAction.
func NewEditAction() *Action {
	a := NewAction("edit").
		Label(textEditLabel).
		Icon("alfakit::actions.edit").
		Color("primary").
		ModalHeadingUsing(titleHeading(textEditHeading)).
		ModalSubmitActionLabel(textEditSubmit).
		SuccessNotificationTitle(textSaved).
		AuthorizeAbility(AbilityUpdate).
		Action(func(call *ActionCall) (ActionResult, error) {
			record, err := requireRecord(call)
			if err != nil {
				return ActionResult{}, err
			}
			return ActionResult{}, call.Source.Update(call.Context(), record.Key, call.Data)
		})
	a.prebuilt = prebuiltEdit
	return a
}

// NewViewAction opens the owner's view page, or shows a record read-only in a modal.
// PHP: Actions\ViewAction.
func NewViewAction() *Action {
	a := NewAction("view").
		Label(textViewLabel).
		Icon("alfakit::actions.view").
		Color("gray").
		ModalHeadingUsing(titleHeading(textViewHeading)).
		ModalSubmitAction(false).
		ModalCancelActionLabel(textClose).
		AuthorizeAbility(AbilityView).
		DisabledForm()
	a.prebuilt = prebuiltView
	return a
}

// NewDeleteAction deletes a record after a confirmation; hidden for records in the trash.
// On the record's own page it goes to the list afterwards. PHP: Actions\DeleteAction.
func NewDeleteAction() *Action {
	a := NewAction("delete").
		Label(textDeleteLabel).
		Icon("alfakit::actions.delete").
		Color("danger").
		RequiresConfirmation().
		ModalHeadingUsing(titleHeading(textDeleteHeading)).
		ModalSubmitActionLabel(textDeleteSubmit).
		SuccessNotificationTitle(textDeleted).
		AuthorizeAbility(AbilityDelete).
		frameworkRedirect(leaveDeletedPage).
		Action(func(call *ActionCall) (ActionResult, error) {
			record, err := requireRecord(call)
			if err != nil {
				return ActionResult{}, err
			}
			return ActionResult{}, call.Source.Delete(call.Context(), record.Key)
		})
	a.prebuilt = prebuiltDelete
	return a
}

// NewForceDeleteAction deletes a record in the trash for good; shown only for trashed
// records. PHP: Actions\ForceDeleteAction.
func NewForceDeleteAction() *Action {
	a := NewAction("forceDelete").
		Label(textForceDeleteLabel).
		Icon("alfakit::actions.force-delete").
		Color("danger").
		RequiresConfirmation().
		ModalHeadingUsing(titleHeading(textForceDeleteHeading)).
		ModalDescription(textForceDeleteDesc).
		ModalSubmitActionLabel(textDeleteSubmit).
		SuccessNotificationTitle(textForceDeleted).
		AuthorizeAbility(AbilityForceDelete).
		frameworkRedirect(leaveDeletedPage).
		Action(func(call *ActionCall) (ActionResult, error) {
			record, err := requireRecord(call)
			if err != nil {
				return ActionResult{}, err
			}
			source, err := softDeleting(call)
			if err != nil {
				return ActionResult{}, err
			}
			return ActionResult{}, source.ForceDelete(call.Context(), record.Key)
		})
	a.prebuilt = prebuiltForceDelete
	return a
}

// NewRestoreAction restores a record from the trash; shown only for trashed records.
// PHP: Actions\RestoreAction.
func NewRestoreAction() *Action {
	a := NewAction("restore").
		Label(textRestoreLabel).
		Icon("alfakit::actions.restore").
		Color("gray").
		RequiresConfirmation().
		ModalHeadingUsing(titleHeading(textRestoreHeading)).
		ModalSubmitActionLabel(phraseMark + "actions.restore.modal.submit").
		SuccessNotificationTitle(textRestored).
		AuthorizeAbility(AbilityRestore).
		Action(func(call *ActionCall) (ActionResult, error) {
			record, err := requireRecord(call)
			if err != nil {
				return ActionResult{}, err
			}
			source, err := softDeleting(call)
			if err != nil {
				return ActionResult{}, err
			}
			return ActionResult{}, source.Restore(call.Context(), record.Key)
		})
	a.prebuilt = prebuiltRestore
	return a
}

// NewReplicateAction copies a record without its key, timestamps and the excluded
// attributes; a form's data overrides the copy's attributes. PHP: Actions\ReplicateAction.
func NewReplicateAction(excluded ...string) *Action {
	return NewAction("replicate").
		Label(textReplicateLabel).
		Icon("alfakit::actions.replicate").
		Color("gray").
		RequiresConfirmation().
		ModalHeadingUsing(titleHeading(textReplicateHeading)).
		ModalSubmitActionLabel(phraseMark + "actions.replicate.modal.submit").
		SuccessNotificationTitle(textReplicated).
		AuthorizeAbility(AbilityReplicate).
		Action(func(call *ActionCall) (ActionResult, error) {
			record, err := requireRecord(call)
			if err != nil {
				return ActionResult{}, err
			}
			_, err = Replicate(call.Context(), call.Source, record.Key, excluded, call.Data)
			return ActionResult{}, err
		})
}

// Replicate copies a record of a source: with the source's own Replicate, or by reading it
// and creating a copy without its key, timestamps, loaded relationships and the excluded
// attributes, with overrides applied. It returns the copy's key.
func Replicate(ctx context.Context, source DataSource, key any, excluded []string, overrides map[string]any) (any, error) {
	if replicator, ok := source.(Replicator); ok {
		return replicator.Replicate(ctx, key, excluded, overrides)
	}
	record, err := source.Find(ctx, key, nil)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, notFound()
	}
	attributes := maps.Clone(record.Attributes)
	for _, column := range append([]string{"id", "created_at", "updated_at", "deleted_at"}, excluded...) {
		delete(attributes, column)
	}
	for name, value := range attributes {
		if _, nested := value.(map[string]any); nested {
			delete(attributes, name)
		}
	}
	maps.Copy(attributes, overrides)
	return source.Create(ctx, attributes)
}

// bulkEach is a bulk action that runs an operation on every selected record.
func bulkEach(name string, operation func(call *ActionCall, key any) error) *Action {
	return NewBulkAction(name).Action(func(call *ActionCall) (ActionResult, error) {
		if call.Source == nil {
			return ActionResult{}, notFound()
		}
		for _, record := range call.Records {
			if err := operation(call, record.Key); err != nil {
				return ActionResult{}, err
			}
		}
		return ActionResult{}, nil
	})
}

// NewDeleteBulkAction deletes the selected records. PHP: Actions\DeleteBulkAction.
func NewDeleteBulkAction() *Action {
	return bulkEach("delete", func(call *ActionCall, key any) error { return call.Source.Delete(call.Context(), key) }).
		Label(textDeleteLabel).
		Icon("alfakit::actions.delete").
		Color("danger").
		RequiresConfirmation().
		ModalHeading(textDeleteBulkHeading).
		ModalSubmitActionLabel(textDeleteSubmit).
		SuccessNotificationTitle(textDeleted).
		AuthorizeAbility(AbilityDelete)
}

// NewForceDeleteBulkAction deletes the selected records for good.
// PHP: Actions\ForceDeleteBulkAction.
func NewForceDeleteBulkAction() *Action {
	return bulkEach("forceDelete", func(call *ActionCall, key any) error {
		source, err := softDeleting(call)
		if err != nil {
			return err
		}
		return source.ForceDelete(call.Context(), key)
	}).
		Label(textForceDeleteLabel).
		Icon("alfakit::actions.force-delete").
		Color("danger").
		RequiresConfirmation().
		ModalHeading(textForceDeleteBulk).
		ModalDescription(textForceDeleteDesc).
		ModalSubmitActionLabel(textDeleteSubmit).
		SuccessNotificationTitle(textForceDeleted).
		AuthorizeAbility(AbilityForceDelete)
}

// NewRestoreBulkAction restores the selected records from the trash.
// PHP: Actions\RestoreBulkAction.
func NewRestoreBulkAction() *Action {
	return bulkEach("restore", func(call *ActionCall, key any) error {
		source, err := softDeleting(call)
		if err != nil {
			return err
		}
		return source.Restore(call.Context(), key)
	}).
		Label(textRestoreLabel).
		Icon("alfakit::actions.restore").
		Color("gray").
		RequiresConfirmation().
		ModalHeading(textRestoreBulkHeading).
		ModalSubmitActionLabel(phraseMark + "actions.restore.modal.submit").
		SuccessNotificationTitle(textRestored).
		AuthorizeAbility(AbilityRestore)
}

// relationshipOf is the relation manager's relationship of a kind, or a 400.
func relationshipOf(call *ActionCall, kind RelationshipKind) (*Relationship, RelationshipSource, error) {
	if call.Owner == nil || call.Owner.Relationship == nil || call.Owner.Relationship.Kind != kind {
		return nil, nil, badRequest()
	}
	source, ok := call.Owner.Relationship.ParentSource.(RelationshipSource)
	if !ok {
		return nil, nil, ErrNotSupported
	}
	return call.Owner.Relationship, source, nil
}

// chosenKeys are the keys chosen in a record select (`recordId`: one, or several).
func chosenKeys(data map[string]any) []any {
	switch v := data[textRecordSelectLabelID].(type) {
	case []any:
		var keys []any
		for _, key := range v {
			if _, ok := textOf(key); ok {
				if _, nested := key.(map[string]any); !nested {
					keys = append(keys, key)
				}
			}
		}
		return keys
	case nil:
		return nil
	case map[string]any:
		return nil
	default:
		return []any{v}
	}
}

// recordSelect is the record select of Associate and Attach: the relationship's options.
func recordSelect(c *ActionContext, multiple bool) *Select {
	var options []Option
	if c.Owner != nil && c.Owner.Relationship != nil {
		options = c.Owner.Relationship.Options
	}
	field := NewSelect(textRecordSelectLabelID).Label(LabelFromName(c.ModelLabel(), true)).Options(options...).Searchable().Required()
	if multiple {
		field.Multiple()
	}
	return field
}

// checkOffered refuses keys the select did not offer (422).
func checkOffered(call *ActionCall, keys []any) error {
	var offered []string
	if call.Owner != nil && call.Owner.Relationship != nil {
		for _, option := range call.Owner.Relationship.Options {
			offered = append(offered, keyString(option.Value))
		}
	}
	if len(keys) == 0 {
		return &web.Error{Status: http.StatusUnprocessableEntity}
	}
	for _, key := range keys {
		if !slices.Contains(offered, keyString(key)) {
			return &web.Error{Status: http.StatusUnprocessableEntity}
		}
	}
	return nil
}

// NewAssociateAction links existing records to the relation manager's parent (has many);
// multiple lets several be chosen at once. PHP: Actions\AssociateAction.
func NewAssociateAction(multiple bool) *Action {
	return NewAction("associate").
		Label(textAssociateLabel).
		Color("gray").
		Icon("alfakit::actions.associate").
		Button().
		ModalHeadingUsing(modelHeading(textAssociateHeading)).
		ModalSubmitActionLabel(phraseMark + "actions.associate.modal.submit").
		SuccessNotificationTitle(textAssociated).
		FormUsing(func(c *ActionContext) *Form { return NewForm(recordSelect(c, multiple)) }).
		Action(func(call *ActionCall) (ActionResult, error) {
			relationship, source, err := relationshipOf(call, HasMany)
			if err != nil {
				return ActionResult{}, err
			}
			keys := chosenKeys(call.Data)
			if err := checkOffered(call, keys); err != nil {
				return ActionResult{}, err
			}
			return ActionResult{}, source.Associate(call.Context(), relationship.Name, relationship.Parent, keys)
		})
}

// NewDissociateAction unlinks a record from the relation manager's parent (has many).
// PHP: Actions\DissociateAction.
func NewDissociateAction() *Action {
	return NewAction("dissociate").
		Label(textDissociateLabel).
		Icon("alfakit::actions.dissociate").
		Color("danger").
		RequiresConfirmation().
		ModalHeadingUsing(titleHeading(textDissociateHeading)).
		ModalSubmitActionLabel(phraseMark + "actions.dissociate.modal.submit").
		SuccessNotificationTitle(textDissociated).
		Action(func(call *ActionCall) (ActionResult, error) {
			relationship, source, err := relationshipOf(call, HasMany)
			if err != nil {
				return ActionResult{}, err
			}
			if call.Record == nil {
				return ActionResult{}, notFound()
			}
			err = source.Dissociate(call.Context(), relationship.Name, relationship.Parent, []any{call.Record.Key})
			if isNotNullViolation(err) {
				// The foreign key is NOT NULL: the record cannot be unlinked. PHP's save()
				// throws (a 500); the user gets a failure toast, the modal closes (cancelled:
				// no success toast) and the error is reported.
				call.report(err)
				call.Notify(NewNotification().Danger().Title(textBulkFailed(call.Scope, 1, 1)))
				return ActionResult{}, ErrCancel
			}
			return ActionResult{}, err
		})
}

// NewDissociateBulkAction unlinks the selected records from the relation manager's parent.
// PHP: Actions\DissociateBulkAction.
func NewDissociateBulkAction() *Action {
	return NewBulkAction("dissociate").
		Label(textDissociateLabel).
		Icon("alfakit::actions.dissociate").
		Color("danger").
		RequiresConfirmation().
		ModalHeading(textDissociateBulk).
		ModalSubmitActionLabel(phraseMark + "actions.dissociate.modal.submit").
		SuccessNotificationTitle(textDissociated).
		Action(func(call *ActionCall) (ActionResult, error) {
			relationship, source, err := relationshipOf(call, HasMany)
			if err != nil {
				return ActionResult{}, err
			}
			// One record at a time: a NOT NULL foreign key fails each record (a failure
			// toast, as for records a bulk action could not process) instead of a 500.
			for _, key := range recordKeys(call.Records) {
				err := source.Dissociate(call.Context(), relationship.Name, relationship.Parent, []any{key})
				if isNotNullViolation(err) {
					call.report(err)
					call.ReportBulkProcessingFailure("")
					continue
				}
				if err != nil {
					return ActionResult{}, err
				}
			}
			return ActionResult{}, nil
		})
}

// isNotNullViolation reports whether err is a write of NULL to a NOT NULL column (Laravel Go
// does not classify it): PostgreSQL's SQLSTATE 23502, MySQL's error 1048, SQLite's extended
// code 1299 (SQLITE_CONSTRAINT_NOTNULL).
func isNotNullViolation(err error) bool {
	if err == nil {
		return false
	}
	if queryErr, ok := errors.AsType[*db.QueryError](err); ok && (queryErr.Code == "23502" || queryErr.Code == "1048") {
		return true
	}
	if coded, ok := errors.AsType[interface {
		error
		Code() int
	}](err); ok && coded.Code() == 1299 {
		return true
	}
	return strings.Contains(err.Error(), "NOT NULL constraint failed")
}

// isConstraintViolation reports whether err is a write the database refused for one of its
// constraints: NOT NULL (above, and MySQL's 1364 for a column left out), a unique index (db.IsUniqueViolation), a foreign key
// (PostgreSQL 23503, MySQL 1451/1452, SQLite 787 `FOREIGN KEY constraint failed`) or a check
// (PostgreSQL 23514, MySQL 3819, SQLite 275 `CHECK constraint failed`).
func isConstraintViolation(err error) bool {
	if err == nil {
		return false
	}
	if isNotNullViolation(err) || db.IsUniqueViolation(err) {
		return true
	}
	if queryErr, ok := errors.AsType[*db.QueryError](err); ok {
		switch queryErr.Code {
		// 1364: MySQL's NOT NULL column without a default left out of an insert (a
		// replica without an excluded column).
		case "23503", "23514", "1364", "1451", "1452", "3819":
			return true
		}
	}
	if coded, ok := errors.AsType[interface {
		error
		Code() int
	}](err); ok && (coded.Code() == 787 || coded.Code() == 275) {
		return true
	}
	message := err.Error()
	return strings.Contains(message, "FOREIGN KEY constraint failed") || strings.Contains(message, "CHECK constraint failed")
}

// constraintFailed is the danger toast of a save the database refused (isConstraintViolation):
// PHP's save() throws there (a 500). There is no dedicated PHP string, so the toast reuses
// the bulk wording ("The record could not be processed."), as the NOT NULL dissociate does.
func constraintFailed(s *Scope) *Notification {
	return NewNotification().Danger().Title(textBulkFailed(s, 1, 1))
}

func recordKeys(records []*Record) []any {
	keys := make([]any, len(records))
	for i, record := range records {
		keys[i] = record.Key
	}
	return keys
}

// NewAttachAction attaches existing records to the relation manager's parent (belongs to
// many); the pivot fields follow the record select and are saved on the pivot.
// PHP: Actions\AttachAction.
func NewAttachAction(multiple bool, pivot ...Component) *Action {
	return NewAction("attach").
		Label(textAttachLabel).
		Color("gray").
		Icon("alfakit::actions.attach").
		Button().
		ModalHeadingUsing(modelHeading(textAttachHeading)).
		ModalSubmitActionLabel(phraseMark + "actions.attach.modal.submit").
		SuccessNotificationTitle(textAttached).
		FormUsing(func(c *ActionContext) *Form {
			return NewForm(append([]Component{recordSelect(c, multiple)}, pivot...)...)
		}).
		Action(func(call *ActionCall) (ActionResult, error) {
			relationship, source, err := relationshipOf(call, BelongsToMany)
			if err != nil {
				return ActionResult{}, err
			}
			keys := chosenKeys(call.Data)
			if err := checkOffered(call, keys); err != nil {
				return ActionResult{}, err
			}
			attributes := maps.Clone(call.Data)
			delete(attributes, textRecordSelectLabelID)
			return ActionResult{}, source.Attach(call.Context(), relationship.Name, relationship.Parent, keys, attributes)
		})
}

// NewDetachAction detaches a record from the relation manager's parent (belongs to many).
// PHP: Actions\DetachAction.
func NewDetachAction() *Action {
	return NewAction("detach").
		Label(textDetachLabel).
		Icon("alfakit::actions.detach").
		Color("danger").
		RequiresConfirmation().
		ModalHeadingUsing(titleHeading(textDetachHeading)).
		ModalSubmitActionLabel(phraseMark + "actions.detach.modal.submit").
		SuccessNotificationTitle(textDetached).
		Action(func(call *ActionCall) (ActionResult, error) {
			relationship, source, err := relationshipOf(call, BelongsToMany)
			if err != nil {
				return ActionResult{}, err
			}
			if call.Record == nil {
				return ActionResult{}, notFound()
			}
			return ActionResult{}, source.Detach(call.Context(), relationship.Name, relationship.Parent, []any{call.Record.Key})
		})
}

// NewDetachBulkAction detaches the selected records from the relation manager's parent.
// PHP: Actions\DetachBulkAction.
func NewDetachBulkAction() *Action {
	return NewBulkAction("detach").
		Label(textDetachLabel).
		Icon("unlink").
		Color("danger").
		RequiresConfirmation().
		ModalHeading(textDetachBulkHeading).
		ModalSubmitActionLabel(phraseMark + "actions.detach.modal.submit").
		SuccessNotificationTitle(textDetached).
		Action(func(call *ActionCall) (ActionResult, error) {
			relationship, source, err := relationshipOf(call, BelongsToMany)
			if err != nil {
				return ActionResult{}, err
			}
			return ActionResult{}, source.Detach(call.Context(), relationship.Name, relationship.Parent, recordKeys(call.Records))
		})
}

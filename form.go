package alfakit

import (
	"context"
	"go.laravel.com/storage"
	"slices"
	"strings"
)

// Form is a resource's form: its components and how many grid columns they share.
type Form struct {
	Components []Component
	columns    any
}

// NewForm returns a form of components.
func NewForm(components ...Component) *Form {
	return &Form{Components: components}
}

// Columns is how many grid columns the components share (default 2 from `lg` up).
func (f *Form) Columns(columns any) *Form { f.columns = columns; return f }

// Fields are the form's visible fields.
func (f *Form) Fields(s *Scope) []Field { return Fields(f.Components, s) }

// DefaultState is the state of a new record: each field's default, nested by state path.
func (f *Form) DefaultState(s *Scope) map[string]any {
	state := map[string]any{}
	for _, field := range f.Fields(s) {
		setPath(state, field.StatePath(), field.DefaultState(s))
	}
	return state
}

// StateOf is the state of a record's form: each field's value read from the record
// (`FormatStateUsing` applied). A field with a `Default` whose attribute the record does not
// have (a row action's `quantity` on a product) starts at its default, as PHP's
// `Schema::fill()` hydrates fields missing from the record's attributes with their default.
func (f *Form) StateOf(record *Record, s *Scope) map[string]any {
	state := map[string]any{}
	for _, path := range stateContainers(f.Components, s) {
		assign(state, path, cloneValue(record.Get(path)))
	}
	for _, field := range f.Fields(s) {
		if missingWithDefault(field, record) {
			setPath(state, field.StatePath(), field.DefaultState(s))
			continue
		}
		setPath(state, field.StatePath(), hydrateField(field, record, s))
	}
	return state
}

// missingWithDefault reports whether a field has its own default and the record has no
// attribute at the top of the field's state path.
func missingWithDefault(field Field, record *Record) bool {
	defaulted, ok := field.(interface{ hasOwnDefault() bool })
	if !ok || !defaulted.hasOwnDefault() || record == nil {
		return false
	}
	top, _, _ := strings.Cut(field.StatePath(), ".")
	_, present := record.Attributes[top]
	return !present
}

// ServerState is the server's own state for the scope: the record's, or the defaults.
func (f *Form) ServerState(s *Scope) map[string]any {
	if s.Record != nil {
		return f.StateOf(s.Record, s)
	}
	return f.DefaultState(s)
}

// hydrateField reads a field's value from a record.
func hydrateField(field Field, record *Record, s *Scope) any {
	value := field.Hydrate(record, s)
	if base, ok := field.(fieldState); ok {
		value = base.formatHydrated(value, s)
	}
	return value
}

// ClientState is the state the browser sent, limited to the visible fields' paths, with
// read-only and disabled fields (and fields the browser did not have) at the server's value.
func (f *Form) ClientState(data map[string]any, s *Scope) map[string]any {
	var server map[string]any
	state := map[string]any{}
	for _, field := range f.Fields(s) {
		path := field.StatePath()
		value, present := lookup(data, path)
		if !present || isReadOnly(field, s) || isDisabled(field, s) {
			if server == nil {
				server = f.ServerState(s)
			}
			value, _ = lookup(server, path)
		}
		setPath(state, path, value)
	}
	return state
}

// VisibleState is the state without the values of hidden fields (they never reach the
// browser).
func (f *Form) VisibleState(state map[string]any, s *Scope) map[string]any {
	visible := map[string]any{}
	for _, field := range f.Fields(s) {
		value, _ := lookup(state, field.StatePath())
		setPath(visible, field.StatePath(), value)
	}
	return visible
}

// Block is the form block of a page (`FormBlock` in the contract).
func (f *Form) Block(s *Scope, state map[string]any, actions []Map) Map {
	return Map{
		"type":       "Form",
		"key":        "form",
		"component":  "form",
		"operation":  string(s.Operation),
		"components": Schemas(f.Components, s, ""),
		"state":      f.VisibleState(state, s),
		"columns":    columnsOf(f.columns, Columns{"default": 1, "lg": 2}),
		"actions":    list(actions),
	}
}

// Payload is the answer of a refresh (`FormPayload`): components and state for the scope.
func (f *Form) Payload(s *Scope) Map {
	return Map{
		"components": Schemas(f.Components, s, ""),
		"state":      f.VisibleState(s.State, s),
		"columns":    columnsOf(f.columns, Columns{"default": 1, "lg": 2}),
	}
}

// FieldAt is the field whose state path is path, or the one that holds it (a repeater for
// `items.0.name`), or nil.
func (f *Form) FieldAt(path string, s *Scope) Field {
	var holder Field
	for _, field := range f.Fields(s) {
		own := field.StatePath()
		if own == path {
			return field
		}
		if strings.HasPrefix(path, own+".") && (holder == nil || len(own) > len(holder.StatePath())) {
			holder = field
		}
	}
	return holder
}

// Rules are the rules of each visible, enabled field (and the paths under it), by state
// path.
func (f *Form) Rules(s *Scope) map[string]FieldRules {
	rules := map[string]FieldRules{}
	for _, field := range f.Fields(s) {
		if isDisabled(field, s) {
			continue
		}
		field.Rules(s).Flatten(field.StatePath(), rules)
	}
	return rules
}

// Dehydrated is what a save receives from a state: each enabled field's dehydrated value,
// nested by state path.
func (f *Form) Dehydrated(state map[string]any, s *Scope) map[string]any {
	values := map[string]any{}
	for _, field := range f.Fields(s) {
		if saved, keep := dehydrateField(field, state, s); keep {
			setPath(values, field.StatePath(), saved)
		}
	}
	return values
}

// dehydrateField is a field's value as it is saved, and false when it is not.
func dehydrateField(field Field, state map[string]any, s *Scope) (any, bool) {
	value, _ := lookup(state, field.StatePath())
	if base, ok := field.(fieldState); ok {
		if base.IsDisabled(s) && !base.dehydratedWhenDisabled() {
			return nil, false
		}
		value = base.beforeDehydrate(value, s)
	}
	return field.Dehydrate(value, s)
}

func isDisabled(field Field, s *Scope) bool {
	base, ok := field.(fieldState)
	return ok && base.IsDisabled(s)
}

func isReadOnly(field Field, s *Scope) bool {
	base, ok := field.(fieldState)
	return ok && base.IsReadOnly(s)
}

// normalizer is a field that turns its submitted value into what its rules check (a
// numeric input reads "12" as 12).
type normalizer interface {
	normalize(value any) any
}

// saver is a field that does more than return its value when the form is saved (uploaded
// files, an editor's attachments). It returns the value to save, and false to leave it out
// of the record's attributes; the files it moves or deletes go to files, which the caller
// commits once the record is written.
type saver interface {
	save(ctx context.Context, value any, s *Scope, files *FileChanges) (any, bool, error)
}

// attacher is a field whose content references temporary uploads (an editor's images):
// storeAttachments returns the content with their final URLs, queuing their moves on files.
type attacher interface {
	storeAttachments(ctx context.Context, content any, s *Scope, files *FileChanges) any
}

// FileChanges are what saving a form does to files: temporary uploads to move into place
// (FileUpload, RichEditor and MarkdownEditor attachments) and stored files the record no
// longer lists, to delete. A form's values already hold the files' final paths and URLs;
// nothing is moved or deleted until [FileChanges.Commit], which the caller runs once the
// record is written. When the write fails the caller does not commit: the uploads stay
// temporary (the form can be submitted again) and the record's old files are kept.
type FileChanges struct {
	moves   []fileMove
	deletes []fileDelete
}

type fileMove struct {
	from        *storage.Disk
	source      string
	to          *storage.Disk
	destination string
}

type fileDelete struct {
	disk *storage.Disk
	path string
}

// move queues a temporary upload (its name in the temporary directory) to move to
// destination on a disk.
func (c *FileChanges) move(from *storage.Disk, name string, to *storage.Disk, destination string) {
	for _, m := range c.moves {
		if m.source == temporaryDirectory+"/"+name {
			return
		}
	}
	c.moves = append(c.moves, fileMove{from: from, source: temporaryDirectory + "/" + name, to: to, destination: destination})
}

// delete queues a stored file to delete.
func (c *FileChanges) delete(disk *storage.Disk, path string) {
	c.deletes = append(c.deletes, fileDelete{disk: disk, path: path})
}

// Empty reports whether saving changes no files.
func (c *FileChanges) Empty() bool { return c == nil || len(c.moves)+len(c.deletes) == 0 }

// Commit moves the temporary uploads into place (and deletes their metadata), then deletes
// the files the saved record no longer lists. Run it after the record was written. When a
// move fails, the files moved so far go back to the temporary directory and nothing is
// deleted, and the error is returned.
func (c *FileChanges) Commit(ctx context.Context) error {
	if c.Empty() {
		return nil
	}
	for i, m := range c.moves {
		if err := m.from.MoveToDisk(ctx, m.source, m.to, m.destination); err != nil {
			for _, done := range c.moves[:i] {
				_ = done.to.MoveToDisk(ctx, done.destination, done.from, done.source)
			}
			return err
		}
	}
	for _, m := range c.moves {
		_ = m.from.Delete(ctx, m.source+".json")
	}
	for _, d := range c.deletes {
		_ = d.disk.Delete(ctx, d.path)
	}
	c.moves, c.deletes = nil, nil
	return nil
}

// Validate checks submitted data with every visible field's rules and returns what is
// saved: each field's dehydrated value, nested by state path. Like Laravel's TrimStrings and
// ConvertEmptyStringsToNull middleware, text is trimmed and empty text is null first;
// read-only and disabled fields keep the server's value.
//
// Validate moves uploaded files into place before it returns: use it for forms that write no
// record (filters, settings). A form that writes a record uses [Form.ValidateForSave] and
// commits the files once the record is written.
//
// The error is a rule that could not run (or a file that could not be moved); invalid data
// gives Errors.
func (f *Form) Validate(ctx context.Context, data map[string]any, s *Scope) (map[string]any, Errors, error) {
	values, failed, files, err := f.ValidateForSave(ctx, data, s)
	if err != nil || len(failed) > 0 {
		return values, failed, err
	}
	return values, nil, files.Commit(ctx)
}

// ValidateForSave is [Form.Validate] for a form that writes a record: the values hold the
// final paths and URLs of uploaded files, and files says what to move and delete. Write the
// record, then call files.Commit; when the write fails, don't (see [FileChanges]).
func (f *Form) ValidateForSave(ctx context.Context, data map[string]any, s *Scope) (map[string]any, Errors, *FileChanges, error) {
	input := f.ClientState(cleanInput(data).(map[string]any), s)
	s = s.WithState(input)
	fields := f.Fields(s)
	for _, field := range fields {
		if n, ok := field.(normalizer); ok {
			if value, present := lookup(input, field.StatePath()); present {
				setPath(input, field.StatePath(), n.normalize(value))
			}
		}
	}

	failed, err := ValidateIn(ctx, translatorOf(s), input, f.Rules(s))
	if err != nil || len(failed) > 0 {
		return nil, failed, nil, err
	}

	values := f.Dehydrated(input, s)
	files := &FileChanges{}
	for _, field := range fields {
		// An editor's attachments are stored from the submitted content, before it is
		// sanitised (which drops the `tmp:` sources), then the content is dehydrated again.
		if attaching, ok := field.(attacher); ok {
			if _, present := lookup(values, field.StatePath()); present {
				raw, _ := lookup(input, field.StatePath())
				stored := map[string]any{}
				setPath(stored, field.StatePath(), attaching.storeAttachments(ctx, raw, s, files))
				if saved, keep := dehydrateField(field, stored, s); keep {
					setPath(values, field.StatePath(), saved)
				}
			}
			continue
		}
		saving, ok := field.(saver)
		if !ok {
			continue
		}
		value, present := lookup(values, field.StatePath())
		if !present {
			continue
		}
		saved, keep, err := saving.save(ctx, value, s, files)
		if err != nil {
			return nil, nil, nil, err
		}
		if keep {
			setPath(values, field.StatePath(), saved)
		} else {
			forgetPath(values, field.StatePath())
		}
	}
	return values, nil, files, nil
}

// untrimmed are the keys Laravel's TrimStrings middleware leaves alone.
var untrimmed = []string{"current_password", "password", "password_confirmation"}

// cleanInput trims text and turns empty text into null, through maps and lists.
func cleanInput(value any) any {
	switch v := value.(type) {
	case nil:
		return map[string]any{}
	case string:
		v = strings.TrimSpace(v)
		if v == "" {
			return nil
		}
		return v
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			switch {
			case item == nil:
				out[key] = nil
			case slices.Contains(untrimmed, key) && item != "":
				// Laravel's TrimStrings leaves passwords as typed.
				out[key] = item
			default:
				out[key] = cleanInput(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			if item != nil {
				out[i] = cleanInput(item)
			}
		}
		return out
	}
	return value
}

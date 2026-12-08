package alfakit

import (
	"context"

	"go.laravel.com/web"
)

// ActionCall is what an action's handler receives.
type ActionCall struct {
	// Scope is the page's scope (with the record of a row action).
	Scope *Scope
	// Record is the row's record, or nil for a page action.
	Record *Record
	// Data is the submitted form data, if any.
	Data map[string]any
	// Source is the resource's data source.
	Source DataSource
	// Request is the HTTP request.
	Request *web.Request
}

// Context is the request's context.
func (c *ActionCall) Context() context.Context { return c.Scope.Context() }

// ActionResult is what happened: a toast to show and where to go next ("" for back).
type ActionResult struct {
	Notification string
	Redirect     string
}

// Notify returns a result that shows a success toast.
func Notify(title string) ActionResult { return ActionResult{Notification: title} }

// ActionHandler runs an action on the server.
type ActionHandler func(call *ActionCall) (ActionResult, error)

// Modal is the confirmation modal of an action.
type Modal struct {
	Heading     string
	Description string
	SubmitLabel string
	CancelLabel string
	Icon        string
	// IconColor is the icon's color (default: the action's color).
	IconColor string
}

// Action is a button on a page or a table row. It opens a URL, or runs a handler on the
// server after an optional confirmation modal. PHP: Actions\Action.
type Action struct {
	name         string
	label        *string
	icon         string
	color        string
	variant      string
	url          func(r *Record) string
	modal        *Modal
	headingUsing func(r *Record, title string) string
	handler      ActionHandler
	visible      func(r *Record, s *Scope) bool
	keyBindings  []string
}

// NewAction returns an action by name.
func NewAction(name string) *Action { return &Action{name: name} }

// Name is the action's name.
func (a *Action) Name() string { return a.name }

// Label sets the label (default: made from the name).
func (a *Action) Label(label string) *Action { a.label = &label; return a }

// Icon is a Lucide icon name shown before the label.
func (a *Action) Icon(icon string) *Action { a.icon = icon; return a }

// Color is `primary`, `danger`, `gray`, `success`, `warning`, `info` or a CSS color.
func (a *Action) Color(color string) *Action { a.color = color; return a }

// Button shows the action as a button rather than a link.
func (a *Action) Button() *Action { a.variant = "button"; return a }

// URL makes the action a link.
func (a *Action) URL(url string) *Action {
	a.url = func(*Record) string { return url }
	return a
}

// RecordURL makes a row action a link per record.
func (a *Action) RecordURL(url func(r *Record) string) *Action { a.url = url; return a }

// RequiresConfirmation asks before running, with the default heading and description.
func (a *Action) RequiresConfirmation() *Action {
	if a.modal == nil {
		a.modal = &Modal{}
	}
	return a
}

// Modal asks before running, with these texts (empty ones keep their defaults).
func (a *Action) Modal(modal Modal) *Action { a.modal = &modal; return a }

// ModalHeadingUsing computes the modal's heading for a record and its title.
func (a *Action) ModalHeadingUsing(heading func(r *Record, title string) string) *Action {
	a.headingUsing = heading
	if a.modal == nil {
		a.modal = &Modal{}
	}
	return a
}

// HasModal reports whether the action asks before running.
func (a *Action) HasModal() bool { return a.modal != nil }

// Action sets the handler that runs on the server.
func (a *Action) Action(handler ActionHandler) *Action { a.handler = handler; return a }

// Handler is the action's handler, or nil for a link.
func (a *Action) Handler() ActionHandler { return a.handler }

// VisibleWhen shows the action only for the records (and users) the condition accepts.
// A hidden action cannot be run either.
func (a *Action) VisibleWhen(condition func(r *Record, s *Scope) bool) *Action {
	a.visible = condition
	return a
}

// KeyBindings are keyboard shortcuts (`mod+s`).
func (a *Action) KeyBindings(bindings ...string) *Action { a.keyBindings = bindings; return a }

// IsVisible reports whether the action is shown for a record (nil for a page action).
func (a *Action) IsVisible(r *Record, s *Scope) bool {
	return a.visible == nil || a.visible(r, s)
}

// LabelText is the label, or one made from the name.
func (a *Action) LabelText() string {
	if a.label != nil {
		return *a.label
	}
	return LabelFromName(a.name, true)
}

// ToSchema is the action in the schema contract, for a record (row actions) or nil.
func (a *Action) ToSchema(r *Record, _ *Scope) Map {
	m := Map{"type": "Action", "name": a.name, "label": a.LabelText()}
	if a.icon != "" {
		m["icon"], m["iconPosition"] = a.icon, "before"
	}
	putString(m, "color", a.color)
	putString(m, "variant", a.variant)
	if a.url != nil {
		putString(m, "url", a.url(r))
	}
	putBool(m, "hasModal", a.modal != nil)
	putBool(m, "hasAction", a.handler != nil)
	if len(a.keyBindings) > 0 {
		m["keyBindings"] = a.keyBindings
	}
	if r != nil {
		m["record"] = r.Key
	}
	return m
}

// ModalSchema is the confirmation modal (`ActionModalSchema`) for a record and its title.
func (a *Action) ModalSchema(r *Record, title string) Map {
	modal := Modal{}
	if a.modal != nil {
		modal = *a.modal
	}
	heading := modal.Heading
	if heading == "" && a.headingUsing != nil {
		heading = a.headingUsing(r, title)
	}
	if heading == "" {
		heading = a.LabelText()
	}
	description := modal.Description
	if description == "" {
		description = "Are you sure you would like to do this?"
	}
	submit := modal.SubmitLabel
	if submit == "" {
		submit = "Confirm"
	}
	cancel := modal.CancelLabel
	if cancel == "" {
		cancel = "Cancel"
	}
	m := Map{
		"name":                 a.name,
		"heading":              heading,
		"description":          description,
		"width":                "sm",
		"autofocus":            true,
		"closeByClickingAway":  true,
		"closeByEscaping":      true,
		"closeButton":          true,
		"submitLabel":          submit,
		"cancelLabel":          cancel,
		"requiresConfirmation": true,
	}
	icon := modal.Icon
	if icon == "" {
		icon = a.icon
	}
	putString(m, "icon", icon)
	iconColor := modal.IconColor
	if iconColor == "" {
		iconColor = a.color
	}
	putString(m, "iconColor", iconColor)
	putString(m, "submitColor", a.color)
	if r != nil {
		m["record"] = r.Key
	}
	return m
}

// NewCreateAction opens a resource's create page. PHP: Actions\CreateAction on a list page.
func NewCreateAction(modelLabel, url string) *Action {
	return NewAction("create").Label("New " + modelLabel).Color("primary").Button().URL(url)
}

// NewEditAction opens a record's edit page. PHP: Actions\EditAction on a table row.
func NewEditAction(url func(r *Record) string) *Action {
	return NewAction("edit").Label("Edit").Icon("pencil").Color("primary").RecordURL(url)
}

// NewViewAction opens a record's view page. PHP: Actions\ViewAction.
func NewViewAction(url func(r *Record) string) *Action {
	return NewAction("view").Label("View").Icon("eye").Color("gray").RecordURL(url)
}

// NewDeleteAction deletes a record after a confirmation. PHP: Actions\DeleteAction.
func NewDeleteAction() *Action {
	return NewAction("delete").Label("Delete").Icon("trash-2").Color("danger").
		Modal(Modal{SubmitLabel: "Delete"}).
		ModalHeadingUsing(func(_ *Record, title string) string { return "Delete " + title }).
		Action(func(call *ActionCall) (ActionResult, error) {
			if call.Record == nil {
				return ActionResult{}, &web.Error{Status: 404}
			}
			if err := call.Source.Delete(call.Context(), call.Record.Key); err != nil {
				return ActionResult{}, err
			}
			return Notify("Deleted"), nil
		})
}

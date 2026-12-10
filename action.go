package alfakit

import (
	"maps"
	"slices"
	"strings"

	"go.laravel.com/web"
)

// PathSeparator separates the names of nested modal actions in a request: `parent>child`.
const PathSeparator = ">"

// PasswordConfirmationInput is the request input that carries the password of
// RequiresPasswordConfirmation.
const PasswordConfirmationInput = "confirmPassword"

// ActionCondition is a check on an action's context, PHP's `fn (?Model $record) => …`
// closures on actions.
type ActionCondition func(c *ActionContext) bool

// ActionHandler runs an action on the server. Return ErrHalt or ErrCancel (call.Halt(),
// call.Cancel()) to stop, or any other error to fail the request.
type ActionHandler func(call *ActionCall) (ActionResult, error)

// ActionHook runs before or after a handler, or around the form's validation (`Before`,
// `AfterFormValidated`…). It stops the action the way a handler does.
type ActionHook func(call *ActionCall) error

// ActionResult is what a handler returns: a success toast title, where to go next ("" for
// back), and the value a JSON request receives as `{result}`. The zero value is fine.
type ActionResult struct {
	Notification string
	Redirect     string
	Result       any
}

// Notify returns a result that shows a success toast.
func Notify(title string) ActionResult { return ActionResult{Notification: title} }

// Modal sets several modal options at once (empty ones keep their defaults); the Modal…
// methods cover these and more.
type Modal struct {
	Heading     string
	Description string
	SubmitLabel string
	CancelLabel string
	Icon        string
	// IconColor is the icon's color (default: the action's color).
	IconColor string
}

type prebuiltKind int

const (
	notPrebuilt prebuiltKind = iota
	prebuiltCreate
	prebuiltEdit
	prebuiltView
	prebuiltDelete
	prebuiltForceDelete
	prebuiltRestore
)

// footerButton is a modal's submit or cancel button: shown, removed, or changed.
type footerButton struct {
	hidden bool
	modify func(button *Action) *Action
}

func (b footerButton) apply(button *Action) *Action {
	switch {
	case b.hidden:
		return nil
	case b.modify != nil:
		return b.modify(button)
	}
	return button
}

// modalContent is shown above or below a modal's form: components, a frontend component
// with props, or trusted HTML.
type modalContent struct {
	components []Component
	view       string
	props      Map
	html       string
}

type createAnother struct {
	enabled  bool
	modify   func(button *Action) *Action
	preserve any
}

// Action is a button on a page, in a table row or toolbar, or in a modal. It opens a URL, or
// opens a modal (a confirmation, content, a form) and runs a handler on the server.
// PHP: Actions\Action.
//
//	alfakit.NewAction("publish").Icon("send").
//		Form(alfakit.NewTextInput("note").Required()).
//		Action(func(call *alfakit.ActionCall) (alfakit.ActionResult, error) {
//			call.Notify(alfakit.NewNotification().Title("Published").Success())
//			return alfakit.ActionResult{}, nil
//		})
type Action struct {
	name           string
	label          string
	labelSet       bool
	labelUsing     func(c *ActionContext) string
	hiddenLabel    bool
	labeledFrom    string
	icon           string
	iconAfter      bool
	color          string
	variant        string
	badgeTrigger   bool
	outlined       bool
	size           string
	badge          any
	badgeUsing     func(c *ActionContext) any
	badgeColor     string
	badgeColorFunc func(badge any) string
	tooltip        string
	tooltipUsing   func(c *ActionContext) string
	keyBindings    []string
	sort           int
	extraAttrs     Map
	submitsModal   bool
	opensBell      bool
	formID         string
	accessSelected bool

	hidden                 ActionCondition
	visible                ActionCondition
	disabled               ActionCondition
	authorize              ActionCondition
	ability                Ability
	authorizationTooltip   bool
	authorizationNotifying bool
	authorizationMessage   string

	url          string
	urlUsing     func(c *ActionContext) string
	urlNewTab    bool
	postToURL    bool
	downloadable bool

	confirmation       ActionCondition
	modalHeading       string
	modalHeadingUsing  func(c *ActionContext) string
	modalDescription   string
	modalDescUsing     func(c *ActionContext) string
	modalSubmitLabel   string
	modalCancelLabel   string
	modalIcon          string
	modalIconColor     string
	modalWidth         string
	slideOver          bool
	slideOverStart     bool
	modalAlignment     string
	footerAlignment    string
	stickyHeader       bool
	stickyFooter       bool
	clickThrough       bool
	windowAttrs        Map
	overlayAttrs       Map
	noAutofocus        bool
	noCloseClickAway   bool
	noCloseEscape      bool
	noCloseButton      bool
	submitButton       footerButton
	cancelButton       footerButton
	modalHidden        bool
	unsavedAlert       bool
	content            []modalContent
	contentFooter      []modalContent
	extraFooterActions []ActionItem
	registeredActions  []*Action
	cancelParents      any
	cancelParentsClose any
	overlayParents     bool
	hasParent          bool

	form           []Component
	formUsing      func(c *ActionContext) *Form
	fillForm       func(c *ActionContext) map[string]any
	mutateRecord   func(attributes map[string]any) map[string]any
	mutateFormData func(data map[string]any) map[string]any
	disabledForm   bool
	mountUsing     ActionHook

	handler             ActionHandler
	before              []ActionHook
	after               []ActionHook
	beforeFormValidated []ActionHook
	afterFormValidated  []ActionHook
	arguments           map[string]any
	successRedirect     string
	successRedirectFunc func(c *ActionContext) string
	successExternal     bool
	successFramework    bool // a prebuilt action's own URL (a resource page): not checked
	keepModalOpen       bool
	successNotification *Notification
	successTitle        string
	failureNotification *Notification
	failureTitle        string
	rateLimitMax        int
	rateLimitSeconds    int
	rateLimitedTitle    string
	passwordRequired    bool
	passwordMinutes     int

	bulk          bool
	keepSelection bool
	prebuilt      prebuiltKind
	createAnother *createAnother
	record        *Record
}

// NewAction returns an action by name; its label is made from the name (`forceDelete` →
// "Force delete").
func NewAction(name string) *Action { return &Action{name: name} }

// NewBulkAction returns an action that runs on the selected table rows (`call.Records`).
// PHP: Actions\BulkAction.
func NewBulkAction(name string) *Action { return NewAction(name).Bulk() }

// Name is the action's name.
func (a *Action) Name() string { return a.name }

// ------------------------------------------------------------------ appearance

// Label sets the label (default: made from the name).
func (a *Action) Label(label string) *Action { a.label, a.labelSet = label, true; return a }

// LabelUsing computes the label per context (a table row's record).
func (a *Action) LabelUsing(label func(c *ActionContext) string) *Action {
	a.labelUsing = label
	return a
}

// HiddenLabel shows only the icon; the label stays the tooltip and accessible name.
func (a *Action) HiddenLabel() *Action { a.hiddenLabel = true; return a }

// LabeledFrom shows only the icon below a breakpoint (`sm`, `md`, `lg`, `xl`, `2xl`) and the
// label from it up.
func (a *Action) LabeledFrom(breakpoint string) *Action {
	a.labeledFrom = ""
	if slices.Contains([]string{"sm", "md", "lg", "xl", "2xl"}, breakpoint) {
		a.labeledFrom = breakpoint
	}
	return a
}

// Icon is a Lucide icon name (or an alias: `heroicon-o-pencil`, `alfakit::actions.edit`).
func (a *Action) Icon(icon string) *Action { a.icon = icon; return a }

// IconPosition is "before" (default) or "after" the label.
func (a *Action) IconPosition(position string) *Action { a.iconAfter = position == "after"; return a }

// Color is `primary`, `danger`, `gray`, `success`, `warning`, `info` or a CSS color.
func (a *Action) Color(color string) *Action { a.color = color; return a }

// Variant is `button`, `link`, `ghost`, `outline` or `icon-button`.
func (a *Action) Variant(variant string) *Action {
	a.variant, a.badgeTrigger = variant, false
	return a
}

// Button shows the action as a button rather than a link.
func (a *Action) Button() *Action { return a.Variant("button") }

// Link shows the action as a link.
func (a *Action) Link() *Action { return a.Variant("link") }

// Ghost shows the action as a borderless button.
func (a *Action) Ghost() *Action { return a.Variant("ghost") }

// IconButton shows only the icon, as a button.
func (a *Action) IconButton() *Action { return a.Variant("icon-button") }

// Outlined makes the button outlined.
func (a *Action) Outlined() *Action { a.outlined = true; return a }

// Size is `xs`, `sm`, `md`, `lg` or `xl`.
func (a *Action) Size(size string) *Action { a.size = size; return a }

// Badge is a count or text on the button: `Badge(5)`.
func (a *Action) Badge(badge any) *Action { a.badge = badge; return a }

// BadgeUsing computes the badge per context; nil shows none.
func (a *Action) BadgeUsing(badge func(c *ActionContext) any) *Action { a.badgeUsing = badge; return a }

// BadgeTrigger shows the action as a badge (a tinted pill): PHP's `badge()` without a value.
func (a *Action) BadgeTrigger() *Action { a.badgeTrigger = true; return a }

// BadgeColor is the badge's color.
func (a *Action) BadgeColor(color string) *Action { a.badgeColor = color; return a }

// BadgeColorUsing chooses the badge's color from the badge.
func (a *Action) BadgeColorUsing(color func(badge any) string) *Action {
	a.badgeColorFunc = color
	return a
}

// Tooltip is shown on hover.
func (a *Action) Tooltip(tooltip string) *Action { a.tooltip = tooltip; return a }

// TooltipUsing computes the tooltip per context.
func (a *Action) TooltipUsing(tooltip func(c *ActionContext) string) *Action {
	a.tooltipUsing = tooltip
	return a
}

// KeyBindings are keyboard shortcuts (`mod+s`).
func (a *Action) KeyBindings(bindings ...string) *Action { a.keyBindings = bindings; return a }

// Sort orders the action in a user or tenant menu (lower first).
func (a *Action) Sort(sort int) *Action { a.sort = sort; return a }

// ExtraAttributes are HTML attributes for the button, merged with earlier ones (`class` is
// joined, and merged with the button's classes by the renderer).
func (a *Action) ExtraAttributes(attributes Map) *Action {
	a.extraAttrs = merged(a.extraAttrs, attributes)
	return a
}

// SubmitsModal makes the button submit the modal it sits in: the parent action runs with
// this button's arguments (see MakeModalSubmitAction).
func (a *Action) SubmitsModal() *Action { a.submitsModal = true; return a }

// OpenDatabaseNotifications makes the button open the bell's notifications.
func (a *Action) OpenDatabaseNotifications() *Action { a.opensBell = true; return a }

// FormID makes the button submit the page form with this id with its current state.
func (a *Action) FormID(id string) *Action { a.formID = id; return a }

// AccessSelectedRecords enables the button only while table rows are selected (table
// header actions); the handler reads them as `call.Records`.
func (a *Action) AccessSelectedRecords() *Action { a.accessSelected = true; return a }

// ------------------------------------------------------------------ visibility

// Hidden hides the action (and refuses to run it).
func (a *Action) Hidden() *Action { a.hidden = func(*ActionContext) bool { return true }; return a }

// HiddenWhen hides the action when the condition holds.
func (a *Action) HiddenWhen(condition ActionCondition) *Action { a.hidden = condition; return a }

// VisibleWhen shows the action only when the condition holds (per record and user). A
// hidden action cannot be run either.
func (a *Action) VisibleWhen(condition ActionCondition) *Action { a.visible = condition; return a }

// Disabled shows the action disabled (and refuses to run it).
func (a *Action) Disabled() *Action {
	a.disabled = func(*ActionContext) bool { return true }
	return a
}

// DisabledWhen disables the action when the condition holds.
func (a *Action) DisabledWhen(condition ActionCondition) *Action { a.disabled = condition; return a }

// Authorize says whether the user may use the action: false hides it and refuses to run it
// (unless AuthorizationTooltip or AuthorizationNotification show it).
func (a *Action) Authorize(allowed bool) *Action {
	a.authorize = func(*ActionContext) bool { return allowed }
	return a
}

// AuthorizeWhen authorises the action per context.
func (a *Action) AuthorizeWhen(condition ActionCondition) *Action { a.authorize = condition; return a }

// AuthorizeAbility is the owner's ability the action needs (checked with the resource's
// Authorizer, with the record).
func (a *Action) AuthorizeAbility(ability Ability) *Action { a.ability = ability; return a }

// AuthorizationTooltip shows an unauthorised action disabled, with the authorisation
// message as its tooltip.
func (a *Action) AuthorizationTooltip() *Action { a.authorizationTooltip = true; return a }

// AuthorizationNotification shows an unauthorised action; clicking it shows the
// authorisation message as a notification.
func (a *Action) AuthorizationNotification() *Action { a.authorizationNotifying = true; return a }

// AuthorizationMessage explains why the action is not authorised.
func (a *Action) AuthorizationMessage(message string) *Action {
	a.authorizationMessage = message
	return a
}

// ------------------------------------------------------------------ URLs

// URL makes the action a link.
func (a *Action) URL(url string) *Action { a.url, a.urlUsing = url, nil; return a }

// URLUsing computes the link per context; "" makes it no link.
func (a *Action) URLUsing(url func(c *ActionContext) string) *Action { a.urlUsing = url; return a }

// RecordURL makes a row action a link per record.
func (a *Action) RecordURL(url func(r *Record) string) *Action {
	return a.URLUsing(func(c *ActionContext) string {
		if c.Record == nil {
			return ""
		}
		return url(c.Record)
	})
}

// OpenURLInNewTab opens the link in a new tab.
func (a *Action) OpenURLInNewTab() *Action { a.urlNewTab = true; return a }

// PostToURL requests the URL with a POST (logout links).
func (a *Action) PostToURL() *Action { a.postToURL = true; return a }

// Download makes the URL a file: a plain link that saves it.
func (a *Action) Download() *Action { a.downloadable = true; return a }

// ------------------------------------------------------------------ modal

// RequiresConfirmation asks before running.
func (a *Action) RequiresConfirmation() *Action {
	a.confirmation = func(*ActionContext) bool { return true }
	return a
}

// RequiresConfirmationWhen asks before running when the condition holds.
func (a *Action) RequiresConfirmationWhen(condition ActionCondition) *Action {
	a.confirmation = condition
	return a
}

// Modal asks before running, with these texts (empty ones keep their defaults).
func (a *Action) Modal(modal Modal) *Action {
	a.RequiresConfirmation()
	if modal.Heading != "" {
		a.ModalHeading(modal.Heading)
	}
	if modal.Description != "" {
		a.ModalDescription(modal.Description)
	}
	if modal.SubmitLabel != "" {
		a.ModalSubmitActionLabel(modal.SubmitLabel)
	}
	if modal.CancelLabel != "" {
		a.ModalCancelActionLabel(modal.CancelLabel)
	}
	if modal.Icon != "" {
		a.ModalIcon(modal.Icon)
	}
	if modal.IconColor != "" {
		a.ModalIconColor(modal.IconColor)
	}
	return a
}

// ModalHeading is the modal's title (default: the label).
func (a *Action) ModalHeading(heading string) *Action {
	a.modalHeading, a.modalHeadingUsing = heading, nil
	return a
}

// ModalHeadingUsing computes the modal's title per context.
func (a *Action) ModalHeadingUsing(heading func(c *ActionContext) string) *Action {
	a.modalHeadingUsing = heading
	return a
}

// ModalDescription is plain text under the heading (escaped).
func (a *Action) ModalDescription(description string) *Action {
	a.modalDescription, a.modalDescUsing = description, nil
	return a
}

// ModalDescriptionUsing computes the description per context.
func (a *Action) ModalDescriptionUsing(description func(c *ActionContext) string) *Action {
	a.modalDescUsing = description
	return a
}

// ModalSubmitActionLabel is the submit button's label.
func (a *Action) ModalSubmitActionLabel(label string) *Action { a.modalSubmitLabel = label; return a }

// ModalCancelActionLabel is the cancel button's label.
func (a *Action) ModalCancelActionLabel(label string) *Action { a.modalCancelLabel = label; return a }

// ModalIcon is the icon beside the heading.
func (a *Action) ModalIcon(icon string) *Action { a.modalIcon = icon; return a }

// ModalIconColor is the modal icon's color (default: the action's).
func (a *Action) ModalIconColor(color string) *Action { a.modalIconColor = color; return a }

// ModalWidth is `xs` … `7xl`, `screen`, or a CSS width.
func (a *Action) ModalWidth(width string) *Action { a.modalWidth = width; return a }

// SlideOver shows the modal as a panel sliding in from the side.
func (a *Action) SlideOver() *Action { a.slideOver = true; return a }

// SlideOverPosition is "end" (default) or "start".
func (a *Action) SlideOverPosition(position string) *Action {
	a.slideOverStart = position == "start"
	return a
}

// ModalAlignment aligns the heading and footer: `start`, `center`, `end`.
func (a *Action) ModalAlignment(alignment string) *Action { a.modalAlignment = alignment; return a }

// ModalFooterActionsAlignment aligns the footer buttons: `start`, `center`, `end`, `between`.
func (a *Action) ModalFooterActionsAlignment(alignment string) *Action {
	a.footerAlignment = alignment
	return a
}

// StickyModalHeader keeps the heading in view while the modal scrolls.
func (a *Action) StickyModalHeader() *Action { a.stickyHeader = true; return a }

// StickyModalFooter keeps the footer in view while the modal scrolls.
func (a *Action) StickyModalFooter() *Action { a.stickyFooter = true; return a }

// ModalClickThrough shows no backdrop: the page stays usable.
func (a *Action) ModalClickThrough() *Action { a.clickThrough = true; return a }

// ExtraModalWindowAttributes are HTML attributes of the modal window (merged; `class` is
// joined).
func (a *Action) ExtraModalWindowAttributes(attributes Map) *Action {
	a.windowAttrs = merged(a.windowAttrs, attributes)
	return a
}

// ExtraModalOverlayAttributes are HTML attributes of the backdrop (merged; `class` is
// joined).
func (a *Action) ExtraModalOverlayAttributes(attributes Map) *Action {
	a.overlayAttrs = merged(a.overlayAttrs, attributes)
	return a
}

// ModalAutofocus focuses the modal's first field (default true).
func (a *Action) ModalAutofocus(autofocus bool) *Action { a.noAutofocus = !autofocus; return a }

// CloseModalByClickingAway closes the modal on a backdrop click (default true).
func (a *Action) CloseModalByClickingAway(close bool) *Action { a.noCloseClickAway = !close; return a }

// CloseModalByEscaping closes the modal with Escape (default true).
func (a *Action) CloseModalByEscaping(close bool) *Action { a.noCloseEscape = !close; return a }

// ModalCloseButton shows the modal's × button (default true).
func (a *Action) ModalCloseButton(shown bool) *Action { a.noCloseButton = !shown; return a }

// ModalSubmitAction false removes the submit button.
func (a *Action) ModalSubmitAction(shown bool) *Action {
	a.submitButton = footerButton{hidden: !shown}
	return a
}

// ModalSubmitActionUsing changes the submit button: `func(b *Action) *Action { return b.Label("Send") }`.
func (a *Action) ModalSubmitActionUsing(modify func(button *Action) *Action) *Action {
	a.submitButton = footerButton{modify: modify}
	return a
}

// ModalCancelAction false removes the cancel button.
func (a *Action) ModalCancelAction(shown bool) *Action {
	a.cancelButton = footerButton{hidden: !shown}
	return a
}

// ModalCancelActionUsing changes the cancel button.
func (a *Action) ModalCancelActionUsing(modify func(button *Action) *Action) *Action {
	a.cancelButton = footerButton{modify: modify}
	return a
}

// ModalHidden runs the action straight away, without its modal; a form runs with its filled
// state.
func (a *Action) ModalHidden() *Action { a.modalHidden = true; return a }

// UnsavedChangesAlert asks before closing the modal while its form has unsaved changes.
func (a *Action) UnsavedChangesAlert() *Action { a.unsavedAlert = true; return a }

// ModalContent shows read-only components above the form.
func (a *Action) ModalContent(components ...Component) *Action {
	a.content = append(a.content, modalContent{components: components})
	return a
}

// ModalContentView shows a frontend component (registered with `createAlfakit({ components })`)
// above the form, with props.
func (a *Action) ModalContentView(component string, props Map) *Action {
	a.content = append(a.content, modalContent{view: component, props: props})
	return a
}

// ModalContentHTML shows trusted HTML above the form, as is.
func (a *Action) ModalContentHTML(html string) *Action {
	a.content = append(a.content, modalContent{html: html})
	return a
}

// ModalContentFooter shows read-only components below the form.
func (a *Action) ModalContentFooter(components ...Component) *Action {
	a.contentFooter = append(a.contentFooter, modalContent{components: components})
	return a
}

// ModalContentFooterView shows a frontend component below the form.
func (a *Action) ModalContentFooterView(component string, props Map) *Action {
	a.contentFooter = append(a.contentFooter, modalContent{view: component, props: props})
	return a
}

// ModalContentFooterHTML shows trusted HTML below the form.
func (a *Action) ModalContentFooterHTML(html string) *Action {
	a.contentFooter = append(a.contentFooter, modalContent{html: html})
	return a
}

// ExtraModalFooterActions are more buttons in the modal's footer: links, nested actions
// (run as `parent>child`), modal submit buttons.
func (a *Action) ExtraModalFooterActions(actions ...ActionItem) *Action {
	a.extraFooterActions = actions
	return a
}

// RegisterModalActions are actions that run inside this action's modal (`parent>child`)
// without a footer button of their own (a form field's suffix action).
func (a *Action) RegisterModalActions(actions ...*Action) *Action {
	a.registeredActions = actions
	return a
}

// MakeModalSubmitAction is a footer button that submits this modal's form, running this
// action with arguments: `ExtraModalFooterActions(a.MakeModalSubmitAction("another", …))`.
func (a *Action) MakeModalSubmitAction(name string, arguments map[string]any) *Action {
	button := NewAction(name).Arguments(arguments).SubmitsModal()
	button.color = a.color
	return button
}

// CancelParentActions makes a nested action close its parents' modals when it ran.
func (a *Action) CancelParentActions() *Action { a.cancelParents = true; return a }

// CancelParentActionsUpTo closes the parents up to the one named.
func (a *Action) CancelParentActionsUpTo(name string) *Action { a.cancelParents = name; return a }

// CancelParentActionsOnClose makes closing a nested action's modal close its parents too.
func (a *Action) CancelParentActionsOnClose() *Action { a.cancelParentsClose = true; return a }

// OverlayParentActions opens a nested action's modal over its parents instead of hiding them.
func (a *Action) OverlayParentActions() *Action { a.overlayParents = true; return a }

// ------------------------------------------------------------------ form

// Form puts a form in the modal: its validated data reaches the handler as `call.Data`.
func (a *Action) Form(components ...Component) *Action {
	a.form, a.formUsing = components, nil
	return a
}

// Schema is the same as Form.
func (a *Action) Schema(components ...Component) *Action { return a.Form(components...) }

// FormUsing builds the modal's form per context (per record).
func (a *Action) FormUsing(form func(c *ActionContext) *Form) *Action { a.formUsing = form; return a }

// FillForm is the form's state when the modal opens.
func (a *Action) FillForm(data map[string]any) *Action {
	a.fillForm = func(*ActionContext) map[string]any { return maps.Clone(data) }
	return a
}

// FillFormUsing computes the form's state per context.
func (a *Action) FillFormUsing(fill func(c *ActionContext) map[string]any) *Action {
	a.fillForm = fill
	return a
}

// MutateRecordDataUsing changes the record's attributes before they fill the form.
func (a *Action) MutateRecordDataUsing(mutate func(attributes map[string]any) map[string]any) *Action {
	a.mutateRecord = mutate
	return a
}

// MutateFormDataUsing changes the validated data before the handler gets it.
func (a *Action) MutateFormDataUsing(mutate func(data map[string]any) map[string]any) *Action {
	a.mutateFormData = mutate
	return a
}

// DisabledForm makes the modal's form read-only.
func (a *Action) DisabledForm() *Action { a.disabledForm = true; return a }

// MountUsing runs when the modal opens: fill the form with `call.Fill(…)`, or stop it opening
// by returning call.Cancel().
func (a *Action) MountUsing(hook ActionHook) *Action { a.mountUsing = hook; return a }

// ------------------------------------------------------------------ behaviour

// Action sets the handler that runs on the server.
func (a *Action) Action(handler ActionHandler) *Action { a.handler = handler; return a }

// Handler is the action's handler, or nil.
func (a *Action) Handler() ActionHandler { return a.handler }

// Before runs before the handler.
func (a *Action) Before(hook ActionHook) *Action { a.before = append(a.before, hook); return a }

// After runs after the handler.
func (a *Action) After(hook ActionHook) *Action { a.after = append(a.after, hook); return a }

// BeforeFormValidated runs before the modal form is validated (`call.Data` is the raw state).
func (a *Action) BeforeFormValidated(hook ActionHook) *Action {
	a.beforeFormValidated = append(a.beforeFormValidated, hook)
	return a
}

// AfterFormValidated runs after the modal form is validated.
func (a *Action) AfterFormValidated(hook ActionHook) *Action {
	a.afterFormValidated = append(a.afterFormValidated, hook)
	return a
}

// Arguments are values the handler reads as `call.Arguments` (a footer button's, a
// replacement action's), merged under the request's.
func (a *Action) Arguments(arguments map[string]any) *Action {
	a.arguments = maps.Clone(arguments)
	return a
}

// SuccessRedirectURL is where the browser goes after the action ran: a path on this site or
// a URL on the request's host. Pass external true (PHP `external: true`) to allow another
// host, such as a payment page. A URL the rule refuses ([SafeRedirect]: another host without
// external, `//host`, `javascript:`, user info, a backslash or control character) is
// ignored, as if none were set: the browser goes back.
func (a *Action) SuccessRedirectURL(url string, external ...bool) *Action {
	a.successRedirect, a.successRedirectFunc = url, nil
	a.successExternal, a.successFramework = len(external) > 0 && external[0], false
	return a
}

// SuccessRedirectURLUsing computes where to go after the action ran; external and the rule
// are as for [Action.SuccessRedirectURL].
func (a *Action) SuccessRedirectURLUsing(url func(c *ActionContext) string, external ...bool) *Action {
	a.successRedirectFunc = url
	a.successExternal, a.successFramework = len(external) > 0 && external[0], false
	return a
}

// frameworkRedirect is a prebuilt action's own redirect (the resource's list after deleting
// the page's record): framework-built URLs are not checked, as in PHP.
func (a *Action) frameworkRedirect(url func(c *ActionContext) string) *Action {
	a.successRedirectFunc, a.successExternal, a.successFramework = url, false, true
	return a
}

// SuccessRedirectURLFor is where the browser goes after the action ran for the context and
// request, as the rule allows it ([SafeRedirect]); "" for none (PHP
// `getSuccessRedirectUrl()`).
func (a *Action) SuccessRedirectURLFor(c *ActionContext, r *web.Request) string {
	redirect := ""
	if a.successRedirectFunc != nil {
		redirect = a.successRedirectFunc(c)
	}
	if strings.TrimSpace(redirect) == "" {
		redirect = a.successRedirect
	}
	if a.successFramework {
		return redirect
	}
	return SafeRedirect(redirect, a.successExternal, r)
}

// CloseModal false keeps the modal open after the action ran.
func (a *Action) CloseModal(close bool) *Action { a.keepModalOpen = !close; return a }

// SuccessNotification is sent after the action ran, unless the handler sent one itself.
func (a *Action) SuccessNotification(notification *Notification) *Action {
	a.successNotification = notification
	return a
}

// SuccessNotificationTitle sends a success toast with the title after the action ran.
func (a *Action) SuccessNotificationTitle(title string) *Action { a.successTitle = title; return a }

// FailureNotification is sent by `call.SendFailureNotification()`.
func (a *Action) FailureNotification(notification *Notification) *Action {
	a.failureNotification = notification
	return a
}

// FailureNotificationTitle is the title of the toast `call.SendFailureNotification()` sends.
func (a *Action) FailureNotificationTitle(title string) *Action { a.failureTitle = title; return a }

// RateLimit allows at most maxAttempts runs per user every decaySeconds (0: 60). Over the
// limit the action halts with a "Too many attempts" toast.
func (a *Action) RateLimit(maxAttempts, decaySeconds int) *Action {
	if decaySeconds <= 0 {
		decaySeconds = 60
	}
	a.rateLimitMax, a.rateLimitSeconds = max(maxAttempts, 0), decaySeconds
	return a
}

// RateLimitedNotificationTitle is the rate-limited toast's title.
func (a *Action) RateLimitedNotificationTitle(title string) *Action {
	a.rateLimitedTitle = title
	return a
}

// RequiresPasswordConfirmation asks for the user's password in the modal; a correct one is
// remembered for rememberForMinutes (0: three hours, Laravel's `auth.password_timeout`).
func (a *Action) RequiresPasswordConfirmation(rememberForMinutes int) *Action {
	a.passwordRequired, a.passwordMinutes = true, rememberForMinutes
	return a
}

// Bulk makes the action run on the selected table rows (`call.Records`).
func (a *Action) Bulk() *Action { a.bulk = true; return a }

// IsBulk reports whether the action runs on selected rows.
func (a *Action) IsBulk() bool { return a.bulk }

// DeselectRecordsAfterCompletion false keeps the rows selected after the action ran.
func (a *Action) DeselectRecordsAfterCompletion(deselect bool) *Action {
	a.keepSelection = !deselect
	return a
}

// Record makes the action about this record, whatever the page's (a custom page's action).
func (a *Action) Record(record *Record) *Action { a.record = record; return a }

// ------------------------------------------------------------------ CreateAction options

// CreateAnother false removes the "Create & create another" button of a create modal.
func (a *Action) CreateAnother(enabled bool) *Action {
	if a.createAnother != nil {
		a.createAnother.enabled = enabled
	}
	return a
}

// CreateAnotherAction changes the "Create & create another" button.
func (a *Action) CreateAnotherAction(modify func(button *Action) *Action) *Action {
	if a.createAnother != nil {
		a.createAnother.modify = modify
	}
	return a
}

// PreserveFormDataWhenCreatingAnother keeps fields' values when creating another: true for
// all, or a list of field names.
func (a *Action) PreserveFormDataWhenCreatingAnother(fields any) *Action {
	if a.createAnother != nil {
		a.createAnother.preserve = fields
	}
	return a
}

// ------------------------------------------------------------------ resolution

// LabelFor is the label for a context.
func (a *Action) LabelFor(c *ActionContext) string {
	if a.labelUsing != nil {
		return a.labelUsing(c)
	}
	if a.labelSet && c != nil {
		return translatePhrase(c.Scope, a.label)
	}
	return a.LabelText()
}

// LabelText is the label when it does not depend on the context.
func (a *Action) LabelText() string {
	if a.labelSet {
		return translatePhrase(nil, a.label)
	}
	return LabelFromName(a.name, true)
}

// GetColor is the action's color.
func (a *Action) GetColor() string { return a.color }

// GetIcon is the action's icon as the renderers read it.
func (a *Action) GetIcon() string {
	if a.icon == "" {
		return ""
	}
	return ResolveIcon(a.icon)
}

// StaticURL is the URL when it does not depend on the context ("" otherwise).
func (a *Action) StaticURL() string {
	if a.urlUsing != nil {
		return ""
	}
	return safeURL(a.url)
}

// OpensURLInNewTab reports whether the link opens in a new tab.
func (a *Action) OpensURLInNewTab() bool { return a.urlNewTab }

func (a *Action) contextFor(c *ActionContext) *ActionContext {
	if a.record != nil {
		return c.WithRecord(a.record)
	}
	return c
}

// resolveForm is the modal's form for a context: the action's own, or the owner's for
// prebuilt Create, Edit and View actions whose owner has no page for them.
func (a *Action) resolveForm(c *ActionContext) *Form {
	var form *Form
	switch {
	case a.formUsing != nil:
		form = a.formUsing(c)
	case a.form != nil:
		form = NewForm(a.form...)
	default:
		form = a.ownerForm(c)
	}
	if form == nil || len(form.Components) == 0 {
		return nil
	}
	return form
}

func (a *Action) ownerForm(c *ActionContext) *Form {
	var page string
	switch a.prebuilt {
	case prebuiltCreate:
		page = "create"
	case prebuiltEdit:
		page = "edit"
	case prebuiltView:
		page = "view"
	default:
		return nil
	}
	if c.Owner == nil || c.Owner.Form == nil || (page != "create" && c.Record == nil) {
		return nil
	}
	if c.Owner.PageURL(page, c.Record) != "" {
		return nil
	}
	scope := c.Scope
	if c.Record != nil {
		scope = scope.WithRecord(c.Record)
	}
	return c.Owner.Form(scope)
}

func (a *Action) hasOwnForm() bool { return a.form != nil || a.formUsing != nil }

// HasForm reports whether the action's modal has a form.
func (a *Action) HasForm(c *ActionContext) bool { return a.resolveForm(c) != nil }

// URLFor is the link for a context, or "" (unsafe URLs are dropped).
func (a *Action) URLFor(c *ActionContext) string {
	var url string
	switch {
	case a.urlUsing != nil:
		url = a.urlUsing(c)
	case a.url != "":
		url = a.url
	case a.prebuilt == prebuiltCreate && !a.hasOwnForm():
		url = c.Owner.PageURL("create", nil)
	case a.prebuilt == prebuiltEdit && !a.hasOwnForm() && c.Record != nil:
		url = c.Owner.PageURL("edit", c.Record)
	case a.prebuilt == prebuiltView && !a.hasOwnForm() && len(a.content) == 0 && c.Record != nil:
		url = c.Owner.PageURL("view", c.Record)
	}
	return safeURL(url)
}

// IsLink reports whether the action navigates instead of running.
func (a *Action) IsLink(c *ActionContext) bool { return a.URLFor(a.contextFor(c)) != "" }

// RequiresConfirmationFor reports whether running needs a confirmation.
func (a *Action) RequiresConfirmationFor(c *ActionContext) bool {
	return a.confirmation != nil && a.confirmation(c)
}

// HasModal reports whether clicking opens a modal.
func (a *Action) HasModal(c *ActionContext) bool {
	if a.modalHidden {
		return a.passwordRequired
	}
	return a.RequiresConfirmationFor(c) || a.HasForm(c) || len(a.content) > 0 || len(a.contentFooter) > 0 || a.passwordRequired
}

// IsAuthorized reports whether the user may use the action.
func (a *Action) IsAuthorized(c *ActionContext) bool {
	if a.authorize != nil && !a.authorize(c) {
		return false
	}
	// A bulk action's ability is checked per selected record when it runs.
	if a.ability != "" && c.Owner != nil && !a.bulk {
		// A record ability without a record (DeleteAction among a create page's header
		// actions) denies, as PHP's Resource::can() does for a policy method that takes the
		// record: the action is hidden instead of failing when it runs. (PHP's ViewAction asks
		// viewAny instead for actions offered before their record, which Go does not port.)
		if c.Record == nil && a.ability.needsRecord() {
			return false
		}
		scope := c.Scope
		if c.Record != nil {
			scope = scope.WithRecord(c.Record)
		}
		return c.Owner.Allows(a.ability, scope)
	}
	return true
}

func (a *Action) authorizationMessageFor(c *ActionContext) string {
	if a.IsAuthorized(c) {
		return ""
	}
	return a.authorizationMessage
}

func (a *Action) isUnauthorizedButVisible(c *ActionContext) bool {
	return !a.IsAuthorized(c) && (a.authorizationTooltip || a.authorizationNotifying) && a.authorizationMessageFor(c) != ""
}

func (a *Action) sendsAuthorizationNotification(c *ActionContext) bool {
	return a.isUnauthorizedButVisible(c) && !a.authorizationTooltip && a.authorizationNotifying
}

func isTrashed(c *ActionContext) bool {
	return c.Record != nil && c.Record.Get("deleted_at") != nil
}

// IsHidden reports whether the action is hidden for a context (hidden actions cannot run).
func (a *Action) IsHidden(c *ActionContext) bool {
	if (a.hidden != nil && a.hidden(c)) || (a.visible != nil && !a.visible(c)) {
		return true
	}
	if !a.bulk {
		switch a.prebuilt {
		case prebuiltDelete:
			if isTrashed(c) {
				return true
			}
		case prebuiltRestore, prebuiltForceDelete:
			if !isTrashed(c) {
				return true
			}
		case prebuiltEdit:
			if !a.HasModal(c) && len(a.extraFooterActions) == 0 && a.URLFor(c) == "" {
				return true
			}
		}
	}
	return !a.IsAuthorized(c) && !a.isUnauthorizedButVisible(c)
}

// IsVisible reports whether the action is shown for a context.
func (a *Action) IsVisible(c *ActionContext) bool { return !a.IsHidden(a.contextFor(c)) }

// IsDisabled reports whether the action is disabled (or unauthorised).
func (a *Action) IsDisabled(c *ActionContext) bool {
	return (a.disabled != nil && a.disabled(c)) || !a.IsAuthorized(c)
}

// ------------------------------------------------------------------ serialisation

// ToSchema is the button in the schema contract (PHP `Action::toSchema()`).
func (a *Action) ToSchema(c *ActionContext) Map {
	c = a.contextFor(c)
	unauthorized := a.isUnauthorizedButVisible(c)
	sendsNotification := unauthorized && a.sendsAuthorizationNotification(c)
	url := ""
	if !unauthorized {
		url = a.URLFor(c)
	}
	isLink := url != ""
	postsToURL := isLink && a.postToURL
	clientSide := !unauthorized && (a.submitsModal || a.opensBell)
	label := a.LabelFor(c)

	m := Map{"type": "Action", "name": a.name}
	if !a.hiddenLabel {
		m["label"] = label
	}
	if icon := a.GetIcon(); icon != "" {
		m["icon"] = icon
		m["iconPosition"] = "before"
		if a.iconAfter {
			m["iconPosition"] = "after"
		}
	}
	putString(m, "color", a.color)
	if a.badgeTrigger {
		m["variant"] = "badge"
	} else {
		putString(m, "variant", a.variant)
	}
	putBool(m, "outlined", a.outlined)
	putString(m, "size", a.size)
	badge := a.badge
	if badge == nil && a.badgeUsing != nil {
		badge = a.badgeUsing(c)
	}
	putValue(m, "badge", badge)
	if a.badgeColorFunc != nil {
		putString(m, "badgeColor", a.badgeColorFunc(badge))
	} else {
		putString(m, "badgeColor", a.badgeColor)
	}

	tooltip := a.tooltip
	if a.tooltipUsing != nil {
		tooltip = a.tooltipUsing(c)
	}
	switch {
	case unauthorized && !sendsNotification:
		tooltip = a.authorizationMessageFor(c)
	case tooltip == "" && a.hiddenLabel:
		tooltip = label
	}
	putString(m, "tooltip", tooltip)

	disabled := a.IsDisabled(c)
	if sendsNotification {
		disabled = a.disabled != nil && a.disabled(c)
	}
	putBool(m, "disabled", disabled)
	putString(m, "url", url)
	if !unauthorized {
		putBool(m, "openUrlInNewTab", a.urlNewTab)
	}
	putBool(m, "postToUrl", postsToURL)
	putBool(m, "download", isLink && !postsToURL && a.downloadable)
	if !isLink && !sendsNotification && !clientSide {
		putBool(m, "hasModal", a.HasModal(c))
	}
	switch {
	case sendsNotification || postsToURL:
		m["hasAction"] = true
	case !isLink && !clientSide:
		putBool(m, "hasAction", a.handler != nil || a.HasForm(c))
	}
	if !a.hiddenLabel {
		putString(m, "labeledFrom", a.labeledFrom)
	}
	putBool(m, "submitsModal", a.submitsModal && !unauthorized)
	if a.submitsModal && len(a.arguments) > 0 {
		m["arguments"] = a.arguments
	}
	putBool(m, "opensDatabaseNotifications", clientSide && !a.submitsModal)
	if len(a.keyBindings) > 0 {
		m["keyBindings"] = a.keyBindings
	}
	if c.Record != nil {
		m["record"] = c.Record.Key
	}
	putString(m, "formId", a.formID)
	if len(a.extraAttrs) > 0 {
		m["extraAttributes"] = a.extraAttrs
	}
	putBool(m, "accessSelectedRecords", a.accessSelected)
	return m
}

// SchemaFor is the button for a record (row actions) or nil, in a scope.
func (a *Action) SchemaFor(record *Record, s *Scope) Map {
	return a.ToSchema(NewActionContext(s).WithRecord(record))
}

// ------------------------------------------------------------------ nested actions

// ModalActions are the actions that run inside this action's modal: its footer actions
// (groups flattened) and the registered ones.
func (a *Action) ModalActions() []*Action {
	var actions []*Action
	for _, item := range a.extraFooterActions {
		actions = append(actions, item.flatActions()...)
	}
	actions = append(actions, a.registeredActions...)
	nested := make([]*Action, len(actions))
	for i, action := range actions {
		copied := *action
		copied.hasParent = true
		nested[i] = &copied
	}
	return nested
}

// ModalAction is a modal action by name, or nil.
func (a *Action) ModalAction(name string) *Action {
	actions := a.ModalActions()
	for i := len(actions) - 1; i >= 0; i-- {
		if actions[i].name == name {
			return actions[i]
		}
	}
	return nil
}

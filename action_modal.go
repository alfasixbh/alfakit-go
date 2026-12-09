package alfakit

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"go.laravel.com/web"
)

// submitButtonOf is the modal's submit button (label, color, icon), or nil when removed.
func submitButtonOf(a *Action, c *ActionContext, hasForm bool) *Action {
	label := a.modalSubmitLabel
	if label == "" {
		label = textSubmit
		if a.RequiresConfirmationFor(c) && !hasForm {
			label = textConfirm
		}
	}
	button := NewAction("submit").Label(translatePhrase(c.Scope, label))
	button.color = a.color
	return a.submitButton.apply(button)
}

func cancelButtonOf(a *Action, c *ActionContext) *Action {
	label := a.modalCancelLabel
	if label == "" {
		label = textCancel
	}
	return a.cancelButton.apply(NewAction("cancel").Label(translatePhrase(c.Scope, label)))
}

// contentSchemas are a modal's content parts in the schema contract.
func contentSchemas(content []modalContent, s *Scope) []Map {
	if len(content) == 0 {
		return nil
	}
	items := []Map{}
	for i, part := range content {
		switch {
		case part.components != nil:
			items = append(items, Schemas(part.components, s, "")...)
		case part.view != "":
			view := Map{"type": "View", "key": "view-" + strconv.Itoa(i), "meta": Map{"component": part.view}, "component": part.view}
			if len(part.props) > 0 {
				view["props"] = part.props
			}
			items = append(items, view)
		default:
			items = append(items, Map{"type": "Html", "key": "html-" + strconv.Itoa(i), "columnSpan": Map{"default": "full"}, "content": part.html})
		}
	}
	return items
}

// disableComponents marks every component of a tree disabled (a read-only form).
func disableComponents(components []Map) {
	for _, component := range components {
		component["disabled"] = true
		for _, key := range []string{"schema", "components"} {
			if children, ok := component[key].([]Map); ok {
				disableComponents(children)
			}
		}
	}
}

// ActionModal is the modal of the last action of a chain (PHP `Action::toModalSchema()`),
// or `{cancelled: true, notifications}` when MountUsing stopped it opening. r is the
// request (for the password confirmation's session), or nil.
func ActionModal(chain []*Action, c *ActionContext, r *web.Request) (Map, error) {
	if len(chain) == 0 {
		return nil, &web.Error{Status: http.StatusNotFound}
	}
	a := chain[len(chain)-1]
	c = a.contextFor(c)
	notifications := &Notifications{}
	cancelled := func() (Map, error) {
		return Map{"cancelled": true, "notifications": notifications.Take()}, nil
	}

	form := a.resolveForm(c)
	hasForm := form != nil
	var formPayload Map
	if hasForm {
		state, err := mountedState(a, form, c, notifications, r)
		var input *web.InputError
		switch {
		case errors.Is(err, ErrHalt), errors.Is(err, ErrCancel):
			return cancelled()
		case errors.As(err, &input):
			state = map[string]any{}
		case err != nil:
			return nil, err
		}
		scope := c.Scope
		if c.Record != nil {
			scope = scope.WithRecord(c.Record)
		}
		scope = scope.WithState(state)
		components := Schemas(form.Components, scope, "")
		if err := scope.Err(); err != nil {
			return nil, err
		}
		if a.disabledForm {
			disableComponents(components)
		}
		formPayload = Map{"components": components, "state": state, "columns": columnsOf(form.columns, Columns{"default": 1, "lg": 2})}
	} else if a.mountUsing != nil {
		err := a.mountUsing(newActionCall(a, c, notifications, r))
		var input *web.InputError
		switch {
		case errors.Is(err, ErrHalt), errors.Is(err, ErrCancel):
			return cancelled()
		case err != nil && !errors.As(err, &input):
			return nil, err
		}
	}

	confirms := a.RequiresConfirmationFor(c)
	submit := submitButtonOf(a, c, hasForm)
	cancel := cancelButtonOf(a, c)
	heading := translatePhrase(c.Scope, a.modalHeading)
	if a.modalHeadingUsing != nil {
		heading = a.modalHeadingUsing(c)
	}
	if heading == "" {
		heading = a.LabelFor(c)
	}
	description := translatePhrase(c.Scope, a.modalDescription)
	if a.modalDescUsing != nil {
		description = a.modalDescUsing(c)
	}
	if description != "" {
		description = EscapeHTML(description)
	} else if confirms && !hasForm {
		description = translatePhrase(c.Scope, textConfirmation)
	}
	icon := ""
	switch {
	case a.modalIcon != "":
		icon = ResolveIcon(a.modalIcon)
	case confirms && !hasForm:
		icon = a.GetIcon()
	}
	width := a.modalWidth
	if width == "" {
		switch {
		case a.slideOver:
			width = "md"
		case hasForm:
			width = "2xl"
		default:
			width = "sm"
		}
	}

	m := Map{
		"name":                a.name,
		"heading":             heading,
		"width":               width,
		"autofocus":           !a.noAutofocus,
		"closeByClickingAway": !a.clickThrough && !a.noCloseClickAway,
		"closeByEscaping":     !a.noCloseEscape,
		"closeButton":         !a.noCloseButton,
	}
	putString(m, "description", description)
	putString(m, "icon", icon)
	if a.modalIconColor != "" {
		m["iconColor"] = a.modalIconColor
	} else {
		putString(m, "iconColor", a.color)
	}
	putBool(m, "slideOver", a.slideOver)
	if a.slideOver && a.slideOverStart {
		m["slideOverPosition"] = "start"
	}
	putString(m, "alignment", a.modalAlignment)
	putString(m, "footerActionsAlignment", a.footerAlignment)
	putBool(m, "stickyHeader", a.stickyHeader)
	putBool(m, "stickyFooter", a.stickyFooter)
	putBool(m, "clickThrough", a.clickThrough)
	if len(a.windowAttrs) > 0 {
		m["windowAttributes"] = a.windowAttrs
	}
	if len(a.overlayAttrs) > 0 {
		m["overlayAttributes"] = a.overlayAttrs
	}
	if submit != nil {
		m["submitLabel"] = submit.LabelText()
		if submit.color != "" {
			m["submitColor"] = submit.color
		}
		putString(m, "submitIcon", submit.GetIcon())
	}
	if _, ok := m["submitColor"]; !ok {
		putString(m, "submitColor", a.color)
	}
	if cancel != nil {
		m["cancelLabel"] = cancel.LabelText()
		putString(m, "cancelColor", cancel.color)
	}
	putBool(m, "unsavedChangesAlert", hasForm && !a.disabledForm && a.unsavedAlert)
	putBool(m, "requiresConfirmation", confirms)
	putBool(m, "passwordConfirmation", passwordConfirmationRequired(a, r))
	scope := c.Scope
	if c.Record != nil {
		scope = scope.WithRecord(c.Record)
	}
	if content := contentSchemas(a.content, scope); content != nil {
		m["content"] = content
	}
	if content := contentSchemas(a.contentFooter, scope); content != nil {
		m["contentFooter"] = content
	}
	if formPayload != nil {
		m["form"] = formPayload
	}
	if footer := ActionSchemas(a.extraFooterActions, c.WithRecord(nil)); len(footer) > 0 {
		m["extraFooterActions"] = footer
	}
	putValue(m, "cancelParentActionsOnClose", a.cancelParentsClose)
	putBool(m, "overlayParent", a.hasParent && a.overlayParents)
	if c.Record != nil {
		m["record"] = c.Record.Key
	}

	if a.prebuilt == prebuiltCreate && submit != nil && hasForm && a.createAnother != nil && a.createAnother.enabled {
		button := NewAction("createAnother").Label(translatePhrase(c.Scope, textCreateAnother)).Arguments(map[string]any{"another": true})
		if a.createAnother.modify != nil {
			button = a.createAnother.modify(button)
		}
		m["createAnotherLabel"] = button.LabelText()
		putString(m, "createAnotherColor", button.color)
		putString(m, "createAnotherIcon", button.GetIcon())
		switch fields := a.createAnother.preserve.(type) {
		case bool:
			if fields {
				m["preserveFormData"] = true
			}
		case []string:
			if len(fields) > 0 {
				m["preserveFormData"] = slices.Clone(fields)
			}
		}
	}
	return m, nil
}

package alfakit

import "strconv"

// Slot is mixed content in a component's slot (a section's `afterHeader` and `footer`, a
// callout's `controls`): each item is text (a string, shown as a [Text]), markup (an
// [HTMLString], shown as [Html]), an [*Action] or a [Component]. PHP: HasMixedContent.
type Slot []any

// slotItem is one item of a slot as a component or an action.
func slotItem(item any) (Component, *Action) {
	switch v := item.(type) {
	case *Action:
		return nil, v
	case Component:
		return v, nil
	case HTMLString:
		return NewHtml(v), nil
	case string:
		return NewText(v), nil
	}
	return nil, nil
}

// actions are the slot's actions.
func (s Slot) actions() []*Action {
	var actions []*Action
	for _, item := range s {
		if _, action := slotItem(item); action != nil {
			actions = append(actions, action)
		}
	}
	return actions
}

// serialize is PHP's serializeMixedContent(): visible components keyed
// `{owner}::{name}.{index}`, visible actions; disabled marks the actions of a disabled owner.
func (s Slot) serialize(name, ownerKey string, ctx *SchemaContext, disabled bool) []Map {
	items := []Map{}
	for index, item := range s {
		component, action := slotItem(item)
		switch {
		case component != nil:
			if component.Visible(ctx.Scope) {
				at := *ctx
				at.Index, at.Generated = 0, ownerKey+"::"+name+"."+strconv.Itoa(index)
				at.Key = at.Generated
				m := component.ToSchema(&at)
				_, isField := component.(Field)
				at.adopt(m, isField)
				items = append(items, Map{"component": m})
			}
		case action != nil:
			if action.IsVisible(NewActionContext(ctx.Scope).WithRecord(ctx.Scope.Record)) {
				m := action.ToSchema(NewActionContext(ctx.Scope).WithRecord(ctx.Scope.Record))
				if disabled {
					m["disabled"] = true
				}
				items = append(items, Map{"action": m})
			}
		}
	}
	return items
}

// value is the slot's items, or nil when none are visible.
func (s Slot) value(name, ownerKey string, ctx *SchemaContext) any {
	items := s.serialize(name, ownerKey, ctx, false)
	if len(items) == 0 {
		return nil
	}
	return items
}

// actionsSchema serialises a list of actions (PHP serializePreparedActions()): the visible
// ones, or nil when none are.
func actionsSchema(actions []*Action, s *Scope) any {
	schemas := []Map{}
	for _, action := range actions {
		if action.IsVisible(NewActionContext(s).WithRecord(s.Record)) {
			schemas = append(schemas, action.ToSchema(NewActionContext(s).WithRecord(s.Record)))
		}
	}
	if len(schemas) == 0 {
		return nil
	}
	return schemas
}

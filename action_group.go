package alfakit

import (
	"strconv"
	"strings"
)

// ActionItem is an action or a group of actions, in a list of actions (page header, table
// row, toolbar, modal footer). *Action and *ActionGroup are ActionItems.
type ActionItem interface {
	// IsVisible reports whether the item is shown for a context.
	IsVisible(c *ActionContext) bool
	// ToSchema is the item in the schema contract.
	ToSchema(c *ActionContext) Map
	flatActions() []*Action
	resolvableActions() []*Action
}

func (a *Action) flatActions() []*Action       { return []*Action{a} }
func (a *Action) resolvableActions() []*Action { return []*Action{a} }

// ActionGroup shows actions behind one button: a dropdown by default, or inline, or as a
// row of joined buttons. PHP: Actions\ActionGroup.
type ActionGroup struct {
	actions           []ActionItem
	label             string
	icon              string
	color             string
	variant           string
	size              string
	tooltip           string
	hidden            bool
	dropdownPlacement string
	inline            bool
	buttonGroup       bool
	dropdownWidth     string
	dropdownOffset    *int
	maxHeight         string
}

// NewActionGroup returns a dropdown of actions (an icon button with a vertical ellipsis).
func NewActionGroup(actions ...ActionItem) *ActionGroup {
	return &ActionGroup{actions: actions, icon: "alfakit::actions.group", variant: "icon-button"}
}

// NewBulkActionGroup returns bulk actions behind an outlined "Bulk actions" dropdown.
// PHP: Actions\BulkActionGroup.
func NewBulkActionGroup(actions ...ActionItem) *ActionGroup {
	return NewActionGroup(actions...).Label(textBulkActions).Variant("outline")
}

// Label is the group button's label.
func (g *ActionGroup) Label(label string) *ActionGroup { g.label = label; return g }

// Icon is the group button's icon.
func (g *ActionGroup) Icon(icon string) *ActionGroup { g.icon = icon; return g }

// Color is the group button's color.
func (g *ActionGroup) Color(color string) *ActionGroup { g.color = color; return g }

// Variant is `button`, `link`, `outline`, `icon-button`…
func (g *ActionGroup) Variant(variant string) *ActionGroup { g.variant = variant; return g }

// Button shows the group as a button.
func (g *ActionGroup) Button() *ActionGroup { return g.Variant("button") }

// IconButton shows the group as an icon button (default).
func (g *ActionGroup) IconButton() *ActionGroup { return g.Variant("icon-button") }

// Size is the button's size.
func (g *ActionGroup) Size(size string) *ActionGroup { g.size = size; return g }

// Tooltip is shown on hover.
func (g *ActionGroup) Tooltip(tooltip string) *ActionGroup { g.tooltip = tooltip; return g }

// Hidden hides the group and its actions (which cannot run either).
func (g *ActionGroup) Hidden() *ActionGroup { g.hidden = true; return g }

// DropdownPlacement is `bottom-end`, `top-start`…
func (g *ActionGroup) DropdownPlacement(placement string) *ActionGroup {
	g.dropdownPlacement = placement
	return g
}

// Dropdown false shows the actions inline instead of in a dropdown.
func (g *ActionGroup) Dropdown(dropdown bool) *ActionGroup { g.inline = !dropdown; return g }

// ButtonGroup shows the actions as a row of joined buttons.
func (g *ActionGroup) ButtonGroup() *ActionGroup { g.buttonGroup = true; return g }

// DropdownWidth is `xs` … `7xl`, or a CSS width.
func (g *ActionGroup) DropdownWidth(width string) *ActionGroup { g.dropdownWidth = width; return g }

// DropdownOffset is the dropdown's distance from the button, in pixels.
func (g *ActionGroup) DropdownOffset(offset int) *ActionGroup { g.dropdownOffset = &offset; return g }

// MaxHeight is a CSS length (`200px`, `20rem`); anything else is ignored.
func (g *ActionGroup) MaxHeight(height string) *ActionGroup {
	g.maxHeight = ""
	number := strings.TrimRightFunc(height, func(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '%' })
	unit := height[len(number):]
	if _, err := strconv.ParseFloat(number, 64); err == nil && number != "" {
		switch unit {
		case "px", "rem", "em", "vh", "%":
			g.maxHeight = height
		}
	}
	return g
}

// Record makes every action in the group about this record.
func (g *ActionGroup) Record(record *Record) *ActionGroup {
	for _, item := range g.actions {
		switch item := item.(type) {
		case *Action:
			item.Record(record)
		case *ActionGroup:
			item.Record(record)
		}
	}
	return g
}

// Actions are the group's items.
func (g *ActionGroup) Actions() []ActionItem { return g.actions }

func (g *ActionGroup) flatActions() []*Action {
	var actions []*Action
	for _, item := range g.actions {
		actions = append(actions, item.flatActions()...)
	}
	return actions
}

// resolvableActions are the actions a request may name: those of hidden groups are left out.
func (g *ActionGroup) resolvableActions() []*Action {
	if g.hidden {
		return nil
	}
	var actions []*Action
	for _, item := range g.actions {
		actions = append(actions, item.resolvableActions()...)
	}
	return actions
}

// IsVisible reports whether the group is shown: not hidden, and at least one action is.
func (g *ActionGroup) IsVisible(c *ActionContext) bool {
	if g.hidden {
		return false
	}
	for _, item := range g.actions {
		if item.IsVisible(c) {
			return true
		}
	}
	return false
}

// ToSchema is the group in the schema contract (PHP `ActionGroup::toSchema()`).
func (g *ActionGroup) ToSchema(c *ActionContext) Map {
	m := Map{"type": "ActionGroup"}
	putString(m, "label", translatePhrase(c.Scope, g.label))
	if g.icon != "" {
		m["icon"] = ResolveIcon(g.icon)
	}
	putString(m, "color", g.color)
	putString(m, "variant", g.variant)
	putString(m, "size", g.size)
	putString(m, "tooltip", g.tooltip)
	putString(m, "dropdownPlacement", g.dropdownPlacement)
	if g.inline {
		m["dropdown"] = false
	}
	putBool(m, "buttonGroup", g.buttonGroup)
	putString(m, "dropdownWidth", g.dropdownWidth)
	putInt(m, "dropdownOffset", g.dropdownOffset)
	putString(m, "maxHeight", g.maxHeight)
	m["actions"] = ActionSchemas(g.actions, c)
	return m
}

// actionItems are actions as action items.
func actionItems(actions []*Action) []ActionItem {
	items := make([]ActionItem, len(actions))
	for i, action := range actions {
		items[i] = action
	}
	return items
}

// ActionSchemas are the visible items of a list in the schema contract.
func ActionSchemas(items []ActionItem, c *ActionContext) []Map {
	schemas := []Map{}
	for _, item := range items {
		if item != nil && item.IsVisible(c) {
			schemas = append(schemas, item.ToSchema(c))
		}
	}
	return schemas
}

// FindAction finds an action in a list by path: its name (through groups), or
// `parent>child` for an action inside another action's modal. It returns every action from
// the root to it (the mounted actions), or nil.
func FindAction(items []ActionItem, path string) []*Action {
	names := strings.Split(path, PathSeparator)
	if names[0] == "" {
		return nil
	}
	var root *Action
	for _, item := range items {
		if item == nil {
			continue
		}
		for _, action := range item.resolvableActions() {
			if action.name == names[0] {
				root = action
				break
			}
		}
		if root != nil {
			break
		}
	}
	if root == nil {
		return nil
	}
	chain := []*Action{root}
	for _, name := range names[1:] {
		next := chain[len(chain)-1].ModalAction(name)
		if next == nil {
			return nil
		}
		chain = append(chain, next)
	}
	return chain
}

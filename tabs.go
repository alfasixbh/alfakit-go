package alfakit

import (
	"slices"
	"strconv"
	"strings"
)

// Tabs shows its tabs one at a time. PHP: Schemas\Components\Tabs.
type Tabs struct {
	layoutBase[*Tabs]
	tabs           []*Tab
	activeTab      int
	contained      bool
	vertical       bool
	queryStringKey string
	notScrollable  bool
	persistTab     string
}

// NewTabs returns tabs with a label ("" for none) and their tabs.
func NewTabs(label string, tabs ...*Tab) *Tabs {
	c := &Tabs{tabs: tabs, activeTab: 1}
	c.layoutBase = newLayoutBase(c)
	c.columnSpan = "full"
	if label != "" {
		c.label = &label
	}
	return c
}

// ComponentType is "Tabs".
func (c *Tabs) ComponentType() string { return "Tabs" }

// Tabs sets the tabs (PHP `tabs([...])`).
func (c *Tabs) Tabs(tabs ...*Tab) *Tabs { c.tabs = tabs; return c }

// ActiveTab is the tab shown first, from 1.
func (c *Tabs) ActiveTab(tab int) *Tabs { c.activeTab = tab; return c }

// Contained draws the tabs in a card.
func (c *Tabs) Contained() *Tabs { c.contained = true; return c }

// Vertical puts the tab list beside the content.
func (c *Tabs) Vertical() *Tabs { c.vertical = true; return c }

// PersistTabInQueryString keeps the active tab in the URL's query string under key.
func (c *Tabs) PersistTabInQueryString(key string) *Tabs { c.queryStringKey = key; return c }

// Scrollable(false) wraps the tab list instead of scrolling it.
func (c *Tabs) Scrollable(scrollable bool) *Tabs { c.notScrollable = !scrollable; return c }

// PersistTab remembers the active tab in the browser's "session" or "local" storage.
func (c *Tabs) PersistTab(storage string) *Tabs {
	if storage != "session" {
		storage = "local"
	}
	c.persistTab = storage
	return c
}

// Children are the tabs.
func (c *Tabs) Children() []Component {
	children := make([]Component, len(c.tabs))
	for i, tab := range c.tabs {
		children[i] = tab
	}
	return children
}

// ToSchema is the tabs in the schema contract.
func (c *Tabs) ToSchema(ctx *SchemaContext) Map {
	key := c.keyFor("tabs", ctx)
	inner := c.childContext(key, ctx)
	var taken []string
	schemas := []Map{}
	for index, tab := range c.tabs {
		at := *inner
		at.Index = index
		queryValue := ""
		if c.queryStringKey != "" {
			own := tab.ownQueryValue(&at)
			unique := own
			for suffix := 2; slices.Contains(taken, unique); suffix++ {
				unique = own + "-" + strconv.Itoa(suffix)
			}
			taken = append(taken, unique)
			queryValue = unique
		}
		if tab.Visible(ctx.Scope) {
			schemas = append(schemas, tab.render(&at, queryValue))
		}
	}
	props := Map{
		"activeTab":      c.activeTab,
		"contained":      flag(c.contained),
		"vertical":       flag(c.vertical),
		"queryStringKey": nilIfEmpty(c.queryStringKey),
	}
	if len(c.tabs) > 0 {
		props["schema"] = schemas
		props["columns"] = columnsOf(c.columns, Columns{"default": 1})
	}
	if c.notScrollable {
		props["scrollable"] = false
	}
	if c.persistTab != "" {
		id := c.id
		if id == "" {
			id = key
		}
		props["persistTab"] = Map{"key": "alfakit.tabs." + id, "storage": c.persistTab}
	}
	return c.render(layoutSpec{kind: "Tabs", kebab: "tabs", defaultColumns: Columns{"default": 1}}, key, ctx, props)
}

// Tab is one tab of [Tabs]. PHP: Schemas\Components\Tabs\Tab.
type Tab struct {
	layoutBase[*Tab]
	icon         string
	iconAfter    bool
	badge        any
	badgeColor   string
	badgeTooltip string
}

// NewTab returns a tab with a label and its components.
func NewTab(label string, components ...Component) *Tab {
	c := &Tab{}
	c.layoutBase = newLayoutBase(c)
	c.label, c.columns, c.components = &label, Columns{"default": 1, "lg": 2}, components
	return c
}

// ComponentType is "Tab".
func (c *Tab) ComponentType() string { return "Tab" }

// Schema sets the components (as `->schema([...])`).
func (c *Tab) Schema(components ...Component) *Tab { c.components = components; return c }

// Icon is shown beside the label.
func (c *Tab) Icon(icon string) *Tab { c.icon = icon; return c }

// IconAfter puts the icon after the label.
func (c *Tab) IconAfter() *Tab { c.iconAfter = true; return c }

// Badge is shown beside the label (a count or text).
func (c *Tab) Badge(badge any) *Tab { c.badge = badge; return c }

// BadgeColor is the badge's color.
func (c *Tab) BadgeColor(color string) *Tab { c.badgeColor = color; return c }

// BadgeTooltip is shown over the badge.
func (c *Tab) BadgeTooltip(tooltip string) *Tab { c.badgeTooltip = tooltip; return c }

// StatePath nests the children's state under a path.
func (c *Tab) StatePath(path string) *Tab { return c.setStatePath(path) }

// Relationship nests the children under a singular relationship of the record.
func (c *Tab) Relationship(name string) *Tab { return c.setRelationship(name) }

// ownQueryValue is the tab's value in the query string: its id or key, the slug of its
// label, or the last part of its generated key.
func (c *Tab) ownQueryValue(ctx *SchemaContext) string {
	if c.id != "" {
		return c.id
	}
	if c.key != "" {
		return c.key
	}
	if value := slug(c.labelText()); value != "" {
		return value
	}
	key := c.keyFor("tab", ctx)
	return key[strings.LastIndex(key, ".")+1:]
}

// ToSchema is the tab in the schema contract (inside Tabs, the tabs render it).
func (c *Tab) ToSchema(ctx *SchemaContext) Map { return c.render(ctx, "") }

func (c *Tab) render(ctx *SchemaContext, queryValue string) Map {
	var icon, position any
	if c.icon != "" {
		icon, position = ResolveIcon(c.icon), "before"
		if c.iconAfter {
			position = "after"
		}
	}
	return c.layoutBase.render(layoutSpec{kind: "Tab", kebab: "tab", defaultColumns: Columns{"default": 1}}, c.keyFor("tab", ctx), ctx, Map{
		"queryValue":   nilIfEmpty(queryValue),
		"icon":         icon,
		"iconPosition": position,
		"badge":        c.badge,
		"badgeColor":   nilIfEmpty(c.badgeColor),
		"badgeTooltip": nilIfEmpty(c.badgeTooltip),
	})
}

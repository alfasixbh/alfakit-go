package alfakit

import (
	"slices"
	"strconv"
	"strings"
)

// The panel's navigation: groups of items (resources, pages, links of your own), sorted and
// grouped as PHP's Panel::getNavigation() does, then split into the structure (the same on
// every page) and the request's state (active items and badges, `navigationState`), which
// the renderers merge back together. PHP: Navigation\NavigationItem, NavigationGroup,
// NavigationState, MenuItem.

// NavigationItem is a link in the navigation. Resources and pages make theirs; add others
// with Panel.NavigationItems.
type NavigationItem struct {
	label        string
	icon         string
	activeIcon   string
	url          string
	newTab       bool
	group        string
	parent       string
	sort         int
	badge        any
	badgeColor   string
	badgeTooltip string
	active       func(path string) bool
	activePrefix string
	children     []*NavigationItem
	hidden       bool
}

// NewNavigationItem returns a navigation item with a label.
func NewNavigationItem(label string) *NavigationItem { return &NavigationItem{label: label} }

// Icon is a Lucide icon name.
func (i *NavigationItem) Icon(icon string) *NavigationItem { i.icon = icon; return i }

// ActiveIcon is the icon while the item is active.
func (i *NavigationItem) ActiveIcon(icon string) *NavigationItem { i.activeIcon = icon; return i }

// URL is where the item links to.
func (i *NavigationItem) URL(url string) *NavigationItem { i.url = url; return i }

// OpenURLInNewTab opens the link in a new tab.
func (i *NavigationItem) OpenURLInNewTab() *NavigationItem { i.newTab = true; return i }

// Group puts the item in the group with this label (Panel.NavigationGroups orders groups).
func (i *NavigationItem) Group(group string) *NavigationItem { i.group = group; return i }

// ParentItem nests the item under the item with this label.
func (i *NavigationItem) ParentItem(label string) *NavigationItem { i.parent = label; return i }

// Sort orders the item within its group (lower first).
func (i *NavigationItem) Sort(sort int) *NavigationItem { i.sort = sort; return i }

// Badge shows a count or short text next to the label, in a colour ("" for the default).
func (i *NavigationItem) Badge(badge any, color string) *NavigationItem {
	i.badge, i.badgeColor = badge, color
	return i
}

// BadgeColor sets the badge's colour.
func (i *NavigationItem) BadgeColor(color string) *NavigationItem { i.badgeColor = color; return i }

// BadgeTooltip is a tooltip on the badge.
func (i *NavigationItem) BadgeTooltip(tooltip string) *NavigationItem {
	i.badgeTooltip = tooltip
	return i
}

// IsActiveWhen decides whether the item is active from the request path (default: the
// path is the item's URL).
func (i *NavigationItem) IsActiveWhen(active func(path string) bool) *NavigationItem {
	i.active = active
	return i
}

// ChildItems nests items under this one.
func (i *NavigationItem) ChildItems(items ...*NavigationItem) *NavigationItem {
	i.children = items
	return i
}

// Hidden leaves the item out of the navigation.
func (i *NavigationItem) Hidden() *NavigationItem { i.hidden = true; return i }

// activeUnder also marks the item active on paths below prefix (a resource's create and
// edit pages).
func (i *NavigationItem) activeUnder(prefix string) *NavigationItem {
	i.activePrefix = prefix
	return i
}

func (i *NavigationItem) matches(path string) bool {
	if i.active != nil {
		return i.active(path)
	}
	if i.url == "" {
		return false
	}
	if path == pathOf(i.url) {
		return true
	}
	if i.activePrefix == "" {
		return false
	}
	prefix := strings.TrimRight(pathOf(i.activePrefix), "/")
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// pathOf is a URL's path: `https://a.test/admin` → `/admin`.
func pathOf(url string) string {
	_, rest, absolute := strings.Cut(url, "://")
	if !absolute {
		return url
	}
	if slash := strings.Index(rest, "/"); slash >= 0 {
		return rest[slash:]
	}
	return "/"
}

// ToSchema is `NavigationItemSchema` with the item's state (`active`, badge) inline, as
// PHP's NavigationItem::toSchema() sends it; path is the request's path ("" for none).
func (i *NavigationItem) ToSchema(path string) Map {
	var children []Map
	activeChild := false
	visible := slices.DeleteFunc(slices.Clone(i.children), func(c *NavigationItem) bool { return c.hidden })
	slices.SortStableFunc(visible, func(a, b *NavigationItem) int { return a.sort - b.sort })
	for _, child := range visible {
		schema := child.ToSchema(path)
		if schema["active"] == true {
			activeChild = true
		}
		children = append(children, schema)
	}
	m := Map{"label": i.label}
	// Heroicon names and aliases become Lucide names, as PHP's Icons::resolve() does.
	icon, activeIcon := ResolveIcon(i.icon), ResolveIcon(i.activeIcon)
	putString(m, "icon", icon)
	if activeIcon != icon {
		putString(m, "activeIcon", activeIcon)
	}
	putString(m, "url", i.url)
	putBool(m, "openInNewTab", i.newTab)
	putBool(m, "active", (path != "" || i.active != nil) && i.matches(path) || activeChild)
	putValue(m, "badge", i.badge)
	putString(m, "badgeColor", i.badgeColor)
	putString(m, "badgeTooltip", i.badgeTooltip)
	if len(children) > 0 {
		m["children"] = children
	}
	return m
}

// NavigationGroup is a group of the navigation: its label orders it (Panel.NavigationGroups),
// and it may have an icon and start collapsed.
type NavigationGroup struct {
	label       string
	icon        string
	collapsible bool
	collapsed   bool
	sidebar     Map
	topbar      Map
	items       []*NavigationItem
}

// NewNavigationGroup returns a group with a label ("" for the ungrouped items).
func NewNavigationGroup(label string) *NavigationGroup {
	return &NavigationGroup{label: label, collapsible: true}
}

// Label renames the group.
func (g *NavigationGroup) Label(label string) *NavigationGroup { g.label = label; return g }

// Icon is a Lucide icon name.
func (g *NavigationGroup) Icon(icon string) *NavigationGroup { g.icon = icon; return g }

// Collapsible sets whether the group can collapse (default true).
func (g *NavigationGroup) Collapsible(collapsible bool) *NavigationGroup {
	g.collapsible = collapsible
	return g
}

// Collapsed starts the group collapsed.
func (g *NavigationGroup) Collapsed() *NavigationGroup { g.collapsed = true; return g }

// ExtraSidebarAttributes are HTML attributes of the group in the sidebar.
func (g *NavigationGroup) ExtraSidebarAttributes(attributes Map) *NavigationGroup {
	g.sidebar = attributes
	return g
}

// ExtraTopbarAttributes are HTML attributes of the group in the top navigation.
func (g *NavigationGroup) ExtraTopbarAttributes(attributes Map) *NavigationGroup {
	g.topbar = attributes
	return g
}

// Items sets the group's items (for NavigationGroup.ToSchema; the panel groups its items
// itself).
func (g *NavigationGroup) Items(items ...*NavigationItem) *NavigationGroup {
	g.items = items
	return g
}

// ToSchema is `NavigationGroupSchema`, its items sorted and with their state inline.
func (g *NavigationGroup) ToSchema(path string) Map { return g.schema(g.items, true, path) }

func (g *NavigationGroup) schema(items []*NavigationItem, collapsibleGroups bool, path string) Map {
	items = slices.Clone(items)
	slices.SortStableFunc(items, func(a, b *NavigationItem) int { return a.sort - b.sort })
	schemas := []Map{}
	for _, item := range items {
		schemas = append(schemas, item.ToSchema(path))
	}
	m := Map{}
	putString(m, "label", g.label)
	putString(m, "icon", ResolveIcon(g.icon))
	m["collapsible"] = g.collapsible && collapsibleGroups
	putBool(m, "collapsed", g.collapsed && collapsibleGroups)
	m["items"] = schemas
	if len(g.sidebar) > 0 {
		m["extraSidebarAttributes"] = g.sidebar
	}
	if len(g.topbar) > 0 {
		m["extraTopbarAttributes"] = g.topbar
	}
	return m
}

// buildNavigation groups the request's items: ungrouped items first, then the declared
// groups in order, then the others in order of appearance. Items naming a parent are nested
// under it.
func buildNavigation(items []*NavigationItem, groups []*NavigationGroup, collapsibleGroups bool, path string) []Map {
	var visible []*NavigationItem
	for _, item := range items {
		if !item.hidden {
			visible = append(visible, item)
		}
	}
	type bucket struct {
		label string
		items []*NavigationItem
	}
	var buckets []*bucket
	for _, item := range nestNavigation(visible) {
		index := slices.IndexFunc(buckets, func(b *bucket) bool { return b.label == item.group })
		if index < 0 {
			buckets = append(buckets, &bucket{label: item.group})
			index = len(buckets) - 1
		}
		buckets[index].items = append(buckets[index].items, item)
	}
	order := []string{""}
	for _, group := range groups {
		order = append(order, group.label)
	}
	for _, b := range buckets {
		if !slices.Contains(order, b.label) {
			order = append(order, b.label)
		}
	}
	out := []Map{}
	for _, label := range order {
		index := slices.IndexFunc(buckets, func(b *bucket) bool { return b.label == label })
		if index < 0 {
			continue
		}
		definition := NewNavigationGroup(label)
		if declared := slices.IndexFunc(groups, func(g *NavigationGroup) bool { return g.label == label }); declared >= 0 {
			definition = groups[declared]
		}
		out = append(out, definition.schema(buckets[index].items, collapsibleGroups, path))
		buckets = slices.Delete(buckets, index, index+1)
	}
	return out
}

// nestNavigation puts items that name a parent (by label) under it; unknown parents leave
// them at the top level. The panel's items are copies, so nesting changes no definition.
func nestNavigation(items []*NavigationItem) []*NavigationItem {
	var top []*NavigationItem
	for _, item := range items {
		if item.parent == "" || !slices.ContainsFunc(items, func(p *NavigationItem) bool { return p.parent == "" && p.label == item.parent }) {
			c := *item
			c.children = slices.Clone(item.children)
			top = append(top, &c)
		}
	}
	for _, item := range items {
		if item.parent == "" {
			continue
		}
		if index := slices.IndexFunc(top, func(p *NavigationItem) bool { return p.parent == "" && p.label == item.parent }); index >= 0 {
			top[index].children = append(top[index].children, item)
		}
	}
	return top
}

// splitNavigation moves the state out of built groups: the active items' ids and the badges,
// keyed by `group.item[.child…]` (PHP NavigationState::split).
func splitNavigation(groups []Map) ([]Map, Map) {
	active := []string{}
	badges := Map{}
	for index, group := range groups {
		if items, ok := group["items"].([]Map); ok {
			splitItems(items, strconv.Itoa(index), &active, badges)
		}
	}
	state := Map{}
	if len(active) > 0 {
		state["active"] = active
	}
	if len(badges) > 0 {
		state["badges"] = badges
	}
	return groups, state
}

func splitItems(items []Map, prefix string, active *[]string, badges Map) {
	for index, item := range items {
		id := prefix + "." + strconv.Itoa(index)
		if item["active"] == true {
			*active = append(*active, id)
		}
		delete(item, "active")
		if badge, ok := item["badge"]; ok {
			entry := Map{"badge": badge}
			if color, ok := item["badgeColor"]; ok {
				entry["badgeColor"] = color
			}
			if tooltip, ok := item["badgeTooltip"]; ok {
				entry["badgeTooltip"] = tooltip
			}
			badges[id] = entry
		}
		delete(item, "badge")
		delete(item, "badgeColor")
		delete(item, "badgeTooltip")
		if children, ok := item["children"].([]Map); ok {
			splitItems(children, id, active, badges)
		}
	}
}

// MenuItem is an entry of the user menu (Panel.UserMenuItems): a link, or a POST to a URL.
type MenuItem struct {
	label  string
	icon   string
	url    string
	newTab bool
	color  string
	post   bool
	sort   int
	hidden bool
}

// NewMenuItem returns a user menu entry with a label.
func NewMenuItem(label string) *MenuItem { return &MenuItem{label: label} }

// Label renames the entry.
func (m *MenuItem) Label(label string) *MenuItem { m.label = label; return m }

// Icon is a Lucide icon name.
func (m *MenuItem) Icon(icon string) *MenuItem { m.icon = icon; return m }

// URL is where the entry links to.
func (m *MenuItem) URL(url string) *MenuItem { m.url = url; return m }

// OpenURLInNewTab opens the link in a new tab.
func (m *MenuItem) OpenURLInNewTab() *MenuItem { m.newTab = true; return m }

// PostToURL sends a POST to url instead of opening it.
func (m *MenuItem) PostToURL(url string) *MenuItem { m.url, m.post = url, true; return m }

// Color is the entry's colour (`danger`…).
func (m *MenuItem) Color(color string) *MenuItem { m.color = color; return m }

// Sort orders the entry (lower first).
func (m *MenuItem) Sort(sort int) *MenuItem { m.sort = sort; return m }

// Hidden leaves the entry out.
func (m *MenuItem) Hidden() *MenuItem { m.hidden = true; return m }

// ToSchema is `MenuItemSchema`.
func (m *MenuItem) ToSchema() Map {
	out := Map{"label": m.label}
	putString(out, "icon", ResolveIcon(m.icon))
	putString(out, "url", m.url)
	putBool(out, "openInNewTab", m.newTab)
	putString(out, "color", m.color)
	if m.post {
		out["method"] = "post"
	}
	return out
}

// override is a built-in entry (profile, logout) with this entry's label and icon.
func (m *MenuItem) override(url string, post bool) Map {
	c := *m
	if c.url == "" {
		c.url = url
	}
	c.post = c.post || post
	return c.ToSchema()
}

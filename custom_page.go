package alfakit

// Page is a custom page of a panel at `/{panel}/{slug}`, rendered as `Alfakit/Page` with
// its title, header actions and content blocks. PHP: Pages\Page.
//
//	type Reports struct{}
//
//	func (Reports) Slug() string                  { return "reports" }
//	func (Reports) Title(s *alfakit.Scope) string { return "Reports" }
//	func (Reports) Content(s *alfakit.Scope) ([]alfakit.Map, error) {
//		return []alfakit.Map{alfakit.SchemaBlock(s, alfakit.NewSection("Summary"))}, nil
//	}
//
//	alfakit.NewPanel[models.User]("admin").Page(Reports{})
//
// A page may also implement the optional interfaces below (PageHeaded, PageSubheaded,
// PageLayouted, PageWidthed, PageAuthorizer, PageHeaderActioned) and the navigation ones
// resources share (NavigationLabeled, NavigationIconed, NavigationGrouped, NavigationSorted,
// NavigationBadged, NavigationParented, NavigationHidden).
type Page interface {
	// Slug is the URL path below the panel: `reports`, or `reports/sales`. It must not be a
	// resource's slug.
	Slug() string
	// Title is the browser tab's title, the heading and the navigation label by default.
	Title(s *Scope) string
	// Content is the page's content blocks (`ContentBlock[]`): a schema (SchemaBlock), a
	// table, widgets…
	Content(s *Scope) ([]Map, error)
}

// PageHeaded sets a heading other than the title.
type PageHeaded interface {
	Heading(s *Scope) string
}

// PageSubheaded adds a line under the heading.
type PageSubheaded interface {
	Subheading(s *Scope) string
}

// PageLayouted renders the page in another layout: `app` (default), `auth`, `blank` or
// `fullscreen`.
type PageLayouted interface {
	Layout() string
}

// PageWidthed sets the page's maximum content width (`7xl`, `full`…).
type PageWidthed interface {
	MaxContentWidth() string
}

// PageAuthorizer decides whether the signed-in user may open the page (403 otherwise).
type PageAuthorizer interface {
	CanAccess(s *Scope) bool
}

// PageHeaderActioned adds buttons to a custom page's header. Actions with a handler run
// through the panel's action endpoint.
type PageHeaderActioned interface {
	HeaderActions(s *Scope) []ActionItem
}

// NavigationLabeled sets the navigation label (default: a resource's plural label, a page's
// title).
type NavigationLabeled interface {
	NavigationLabel(s *Scope) string
}

// NavigationBadge is a badge next to a navigation item: a count or short text, with an
// optional colour and tooltip. A nil Value shows no badge.
type NavigationBadge struct {
	Value   any
	Color   string
	Tooltip string
}

// NavigationBadged shows a badge next to the navigation item.
type NavigationBadged interface {
	NavigationBadge(s *Scope) NavigationBadge
}

// NavigationParented nests the navigation item under the item with this label.
type NavigationParented interface {
	NavigationParentItem() string
}

// NavigationHidden keeps a page or resource out of the navigation when it returns false
// (it can still be opened by URL).
type NavigationHidden interface {
	ShouldRegisterNavigation() bool
}

// SchemaBlock is a `Schema` content block of layout and text components, for a custom page.
func SchemaBlock(s *Scope, components ...Component) Map {
	return Map{"type": "Schema", "key": "content", "components": Schemas(components, s, "")}
}

// pageTitle, pageNavigationLabel… read a page's optional interfaces.

func pageHeading(page Page, s *Scope, title string) string {
	if headed, ok := page.(PageHeaded); ok {
		if heading := headed.Heading(s); heading != "" {
			return heading
		}
	}
	return title
}

func pageLayout(page Page) string {
	if layouted, ok := page.(PageLayouted); ok && layouted.Layout() != "" {
		return layouted.Layout()
	}
	return "app"
}

func canAccessPage(page Page, s *Scope) bool {
	if authorizer, ok := page.(PageAuthorizer); ok {
		return authorizer.CanAccess(s)
	}
	return true
}

func pageHeaderActions(page Page, s *Scope) []ActionItem {
	if actioned, ok := page.(PageHeaderActioned); ok {
		return actioned.HeaderActions(s)
	}
	return nil
}

func registersNavigation(item any) bool {
	if hidden, ok := item.(NavigationHidden); ok {
		return hidden.ShouldRegisterNavigation()
	}
	return true
}

// navigationItemOf is the navigation item of a page or resource.
func navigationItemOf(item any, label, url string, s *Scope) *NavigationItem {
	if labeled, ok := item.(NavigationLabeled); ok {
		if text := labeled.NavigationLabel(s); text != "" {
			label = text
		}
	}
	nav := NewNavigationItem(label).URL(url).activeUnder(url)
	if iconed, ok := item.(NavigationIconed); ok {
		nav.Icon(iconed.NavigationIcon())
	}
	if grouped, ok := item.(NavigationGrouped); ok {
		nav.Group(grouped.NavigationGroup())
	}
	if sorted, ok := item.(NavigationSorted); ok {
		nav.Sort(sorted.NavigationSort())
	}
	if parented, ok := item.(NavigationParented); ok {
		nav.ParentItem(parented.NavigationParentItem())
	}
	if badged, ok := item.(NavigationBadged); ok {
		if badge := badged.NavigationBadge(s); badge.Value != nil {
			nav.Badge(badge.Value, badge.Color).BadgeTooltip(badge.Tooltip)
		}
	}
	return nav
}

package alfakit

import (
	"html"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/web"
)

// HasPanelUser is what a panel shows of a user: implement it on the application's user
// model (on the pointer).
type HasPanelUser interface {
	PanelUser() PanelUser
}

// ToastPosition is where toasts appear.
type ToastPosition string

// The toast positions.
const (
	ToastTopStart     ToastPosition = "top-start"
	ToastTopCenter    ToastPosition = "top-center"
	ToastTopEnd       ToastPosition = "top-end"
	ToastBottomStart  ToastPosition = "bottom-start"
	ToastBottomCenter ToastPosition = "bottom-center"
	ToastBottomEnd    ToastPosition = "bottom-end"
)

// uploadChunkSize is the size above which files upload in chunks (PHP's
// `alfakit.uploads.chunk_size` default).
const uploadChunkSize = 5 * 1024 * 1024

const creditLogo = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 608 453" aria-hidden="true" focusable="false"><g fill="currentColor" ><g id="simplified-emblem" transform="translate(64 64) scale(1)"><path d="M402 0 H460 L358 105 C429 101 478 145 478 208 C478 274 431 321 377 323 C357 325 343 322 335 314 C328 306 323 294 316 281 L259 174 C244 145 226 110 204 94 C185 80 162 75 140 78 C118 80 99 89 83 103 C59 122 46 148 44 176 C40 211 56 246 90 265 C126 286 171 283 205 257 C225 240 245 217 260 196 L284 239 C265 259 244 283 223 298 C180 329 113 331 65 305 C24 282 2 239 0 199 C-2 155 17 116 47 85 C87 43 132 25 174 34 C233 45 268 85 294 135 L371 277 C409 272 433 245 431 214 C430 177 405 149 369 150 C351 149 338 155 325 166 L294 111 L381 12 C387 4 392 0 402 0 Z"/></g></g></svg>`

// errorNotification is a registered error toast (RegisterErrorNotification and friends).
type errorNotification struct {
	status   string
	title    string
	body     *string
	hidden   bool
	disabled bool
}

// slot is HTML the renderers place at a named spot (`footer`, `topbar.end`…).
type slot struct {
	name  string
	html  string
	using func(s *Scope) string
}

// Panel is an admin panel: its path, brand, look, navigation, pages, resources,
// authentication and languages. An application may have several (`/admin`, `/team`); each
// registers its own routes with [Panel.Routes]. A panel is built once at boot; requests
// only read it.
type Panel struct {
	id         string
	path       string
	brand      string
	brandUsing func(s *Scope) string
	brandLogo  string
	darkLogo   string
	logoHeight string
	favicon    string
	homeURL    string
	rootView   string
	loginURL   string
	errorPage  string
	resources  []Resource
	pages      []Page
	dashboard  *Dashboard
	auth       authOptions
	users      userFuncs

	theme              themeOptions
	darkMode           bool
	darkModeForced     bool
	defaultThemeMode   string
	themeSwitcher      bool
	topbar             bool
	topNavigation      bool
	sidebarCollapsible bool
	sidebarFully       bool
	sidebarWidth       string
	collapsedWidth     string
	maxContentWidth    string
	simplePageWidth    string
	breadcrumbs        bool
	unsavedAlerts      bool
	requestTimeout     int
	spa                bool
	spaExceptions      []string
	toastPosition      ToastPosition
	errorNotifications bool
	errorEntries       []errorNotification
	credit             bool
	creditURL          string
	slots              []slot

	navigation           bool
	navigationGroups     []*NavigationGroup
	navigationItems      []*NavigationItem
	collapsibleGroups    bool
	userMenu             bool
	userMenuTopbar       bool
	userMenuItems        []*MenuItem
	userMenuProfile      *MenuItem
	userMenuLogout       *MenuItem
	globalSearch         bool
	globalSearchBindings []string
	globalSearchDebounce int
	globalSearchSuffix   string
	globalSearchHint     bool
	globalSearchSidebar  bool
	commandPalette       *bool
	recentRecords        int
	keyboardShortcuts    bool
	customShortcuts      bool
	onceProps            bool

	localization  localization
	resolveLocale func(r *web.Request, locales []string) string
	translations  *Translations

	// databaseNotifications turns the bell on; pollingInterval refreshes it ("" never).
	databaseNotifications bool
	pollingInterval       string
	notifiableType        string
}

// NewPanel returns a panel for the application's user model U, which implements Laravel Go's
// auth.Authenticatable (and auth.MustVerifyEmail for [Panel.EmailVerification]) and whose
// pointer *U implements [HasPanelUser]: `alfakit.NewPanel[models.User]("admin")`. The panel reads the signed-in
// user with `r.User[U]()`, so the web middleware must authenticate U (`auth.Session[U]`).
func NewPanel[U auth.Authenticatable, P interface {
	*U
	HasPanelUser
}](id string) *Panel {
	return &Panel{
		id:                   id,
		path:                 id,
		rootView:             "app",
		dashboard:            NewDashboard(),
		auth:                 newAuthOptions(),
		users:                userFuncsFor[U, P](),
		darkMode:             true,
		themeSwitcher:        true,
		topbar:               true,
		sidebarCollapsible:   true,
		breadcrumbs:          true,
		spa:                  true,
		toastPosition:        ToastTopEnd,
		errorNotifications:   true,
		credit:               true,
		creditURL:            "https://alfasixbh.com",
		navigation:           true,
		collapsibleGroups:    true,
		userMenu:             true,
		globalSearch:         true,
		globalSearchBindings: []string{"mod+k"},
		globalSearchHint:     true,
		recentRecords:        5,
		keyboardShortcuts:    true,
		customShortcuts:      true,
		onceProps:            true,
		localization:         newLocalization(),
		notifiableType:       notifiableTypeOf[U, P](),
	}
}

// ---------------------------------------------------------------- identity and brand

// Path sets the URL prefix (default: the id): "admin" serves /admin.
func (p *Panel) Path(path string) *Panel { p.path = strings.Trim(path, "/"); return p }

// Brand is the brand name (default: the application's name, APP_NAME). Same as BrandName.
func (p *Panel) Brand(brand string) *Panel { return p.BrandName(brand) }

// BrandName is the name in the sidebar and the browser tab.
func (p *Panel) BrandName(brand string) *Panel { p.brand = brand; return p }

// BrandNameUsing computes the brand name per request (PHP's closure `brandName()`).
func (p *Panel) BrandNameUsing(brand func(s *Scope) string) *Panel { p.brandUsing = brand; return p }

// BrandLogo is a logo URL shown instead of the brand name.
func (p *Panel) BrandLogo(url string) *Panel { p.brandLogo = url; return p }

// DarkModeBrandLogo is the logo in dark mode.
func (p *Panel) DarkModeBrandLogo(url string) *Panel { p.darkLogo = url; return p }

// BrandLogoHeight is the logo's CSS height (`2rem`).
func (p *Panel) BrandLogoHeight(height string) *Panel { p.logoHeight = height; return p }

// Favicon is the favicon's URL.
func (p *Panel) Favicon(url string) *Panel { p.favicon = url; return p }

// HomeURL is where the brand and "home" lead (default: the dashboard, else the first
// resource).
func (p *Panel) HomeURL(url string) *Panel { p.homeURL = url; return p }

// Credit turns the footer credit on (default) or off.
func (p *Panel) Credit(condition bool) *Panel { p.credit = condition; return p }

// CreditURL is where the footer credit links to.
func (p *Panel) CreditURL(url string) *Panel { p.creditURL = url; return p }

// Slot adds HTML at a named spot of the layout (`footer`, `topbar.end`, `page.header.after`…).
// The HTML is sent as given: never put user input in it.
func (p *Panel) Slot(name, html string) *Panel {
	p.slots = append(p.slots, slot{name: name, html: html})
	return p
}

// SlotUsing adds HTML built for each request at a named spot of the layout, like PHP's
// slot() with a closure: html receives the visit's scope (its user and translator, for
// translated text) and returns the markup, or "" to leave the spot empty on that request.
// Escape anything that is not your own markup.
func (p *Panel) SlotUsing(name string, html func(s *Scope) string) *Panel {
	p.slots = append(p.slots, slot{name: name, using: html})
	return p
}

// ---------------------------------------------------------------- content

// Resource adds resources (their list, create and edit pages and navigation items).
func (p *Panel) Resource(resources ...Resource) *Panel {
	p.resources = append(p.resources, resources...)
	return p
}

// Page adds custom pages.
func (p *Panel) Page(pages ...Page) *Panel {
	p.pages = append(p.pages, pages...)
	return p
}

// Dashboard replaces the dashboard at the panel's root.
func (p *Panel) Dashboard(dashboard *Dashboard) *Panel { p.dashboard = dashboard; return p }

// DatabaseNotifications shows the bell with the user's database notifications, refreshed
// every 30 seconds (create the table with CreateNotificationsTable; send with
// Notification.SendToDatabase).
func (p *Panel) DatabaseNotifications() *Panel {
	p.databaseNotifications, p.pollingInterval = true, "30s"
	return p
}

// DatabaseNotificationsPolling sets how often the bell refreshes (`30s`, `2m`; "" never).
func (p *Panel) DatabaseNotificationsPolling(interval string) *Panel {
	p.databaseNotifications, p.pollingInterval = true, interval
	return p
}

// notifiableTypeOf is the `notifiable_type` of the user model's database notifications.
func notifiableTypeOf[U any, P interface {
	*U
	HasPanelUser
}]() string {
	if typed, ok := any(P(new(U))).(NotifiableTyped); ok {
		return typed.NotifiableType()
	}
	return DefaultNotifiableType
}

// notificationsBell is the `databaseNotifications` prop: the unread count and the polling
// interval.
func (p *Panel) notificationsBell(r *web.Request, user PanelUser) (Map, error) {
	unread, err := UnreadNotificationsCount(r, Notifiable{Type: p.notifiableType, Key: user.Key})
	if err != nil {
		return nil, err
	}
	var interval any
	if p.pollingInterval != "" {
		interval = p.pollingInterval
	}
	return Map{"pollingInterval": interval, "unreadCount": unread}, nil
}

// WithoutDashboard removes the dashboard: the panel's root opens the first resource.
func (p *Panel) WithoutDashboard() *Panel { p.dashboard = nil; return p }

// Widgets sets the dashboard's widgets (bringing back a default dashboard after
// WithoutDashboard).
func (p *Panel) Widgets(widgets ...Widget) *Panel {
	if p.dashboard == nil {
		p.dashboard = NewDashboard()
	}
	p.dashboard.Widgets(widgets...)
	return p
}

// RootView is the template the panel's pages render in on a first visit (default "app"):
// it must load the frontend entry that calls `createAlfakit()`.
func (p *Panel) RootView(view string) *Panel { p.rootView = view; return p }

// ErrorPage is the Inertia component that renders the panel's error responses (403, 404),
// such as the application's "Error" page; "" uses the application's error handler.
func (p *Panel) ErrorPage(component string) *Panel { p.errorPage = component; return p }

// ---------------------------------------------------------------- look

// Theme picks a built-in theme: `neutral` (default), `alfakit`, `minimal`, `soft`,
// `corporate` or `filament`.
func (p *Panel) Theme(name string) *Panel { p.theme.theme, p.theme.custom = name, nil; return p }

// CustomTheme uses a theme of your own (NewTheme).
func (p *Panel) CustomTheme(theme *Theme) *Panel { p.theme.custom = theme; return p }

// Design sets one design dimension: `layout` (`sidebar`, `topbar`, `rail`), `nav`, `header`,
// `surfaces`, `inputs`, `buttons`, `tables` or `mobile`.
func (p *Panel) Design(dimension, value string) *Panel {
	if p.theme.design == nil {
		p.theme.design = map[string]string{}
	}
	p.theme.design[dimension] = value
	return p
}

// Layout is `sidebar`, `topbar` or `rail`.
func (p *Panel) Layout(layout string) *Panel { return p.Design("layout", layout) }

// Mobile uses the bottom bar navigation on phones (the `mobile` dimension `bottom`).
func (p *Panel) Mobile() *Panel { return p.Design("mobile", "bottom") }

// SidebarVariant is `inset`, `floating` or `flush`.
func (p *Panel) SidebarVariant(variant string) *Panel { p.theme.sidebar = variant; return p }

// Density is `comfortable` or `compact`.
func (p *Panel) Density(density string) *Panel { p.theme.density = density; return p }

// Radius is the base corner radius (`0.625rem`).
func (p *Panel) Radius(radius string) *Panel { p.theme.radius = radius; return p }

// Font sets the text font: from Bunny Fonts (FontBunny, or ""), Google Fonts, a stylesheet
// of your own (FontLocal with its URL) or none (FontNone, a system font).
func (p *Panel) Font(family string, provider FontProvider, stylesheetURL string) *Panel {
	p.theme.font = &font{family, cmpProvider(provider), stylesheetURL}
	return p
}

// HeadingFont sets the headings' font (default: the theme's, or the text font).
func (p *Panel) HeadingFont(family string, provider FontProvider, stylesheetURL string) *Panel {
	p.theme.headingFont = &font{family, cmpProvider(provider), stylesheetURL}
	return p
}

func cmpProvider(provider FontProvider) FontProvider {
	if provider == "" {
		return FontBunny
	}
	return provider
}

// Colors sets colours by name (`primary`, `danger`, or names of your own) as CSS colours,
// in pairs: `Colors("primary", "#4f46e5", "brand", "#ff6600")`.
func (p *Panel) Colors(pairs ...string) *Panel {
	for i := 0; i+1 < len(pairs); i += 2 {
		name := pairs[i]
		p.theme.colors = slices.DeleteFunc(p.theme.colors, func(c [2]string) bool { return c[0] == name })
		p.theme.colors = append(p.theme.colors, [2]string{name, pairs[i+1]})
	}
	return p
}

// DarkMode turns dark mode on (default) or off; forced always uses it.
func (p *Panel) DarkMode(enabled, forced bool) *Panel {
	p.darkMode, p.darkModeForced = enabled, forced
	return p
}

// DefaultThemeMode is `light`, `dark` or `system` (default).
func (p *Panel) DefaultThemeMode(mode string) *Panel {
	switch mode {
	case "light", "dark":
		p.defaultThemeMode = mode
	case "system":
		p.defaultThemeMode = ""
	}
	return p
}

// ThemeSwitcher shows the light/dark switcher (default); off, the default mode applies.
func (p *Panel) ThemeSwitcher(condition bool) *Panel { p.themeSwitcher = condition; return p }

// Topbar shows the top bar in sidebar layouts (default).
func (p *Panel) Topbar(condition bool) *Panel { p.topbar = condition; return p }

// TopNavigation puts the navigation across the top instead of a sidebar.
func (p *Panel) TopNavigation() *Panel { p.topNavigation = true; return p }

// SidebarCollapsibleOnDesktop lets the sidebar collapse to icons on desktop (default).
func (p *Panel) SidebarCollapsibleOnDesktop(condition bool) *Panel {
	p.sidebarCollapsible = condition
	return p
}

// SidebarFullyCollapsibleOnDesktop lets the sidebar hide completely on desktop.
func (p *Panel) SidebarFullyCollapsibleOnDesktop() *Panel { p.sidebarFully = true; return p }

// SidebarWidth is the open sidebar's CSS width (`16rem`); other values are ignored.
func (p *Panel) SidebarWidth(width string) *Panel { p.sidebarWidth = cssLength(width); return p }

// CollapsedSidebarWidth is the icon-only sidebar's CSS width.
func (p *Panel) CollapsedSidebarWidth(width string) *Panel {
	p.collapsedWidth = cssLength(width)
	return p
}

// MaxContentWidth is the pages' maximum width: `7xl`, `full`, `screen-2xl`…
func (p *Panel) MaxContentWidth(width string) *Panel { p.maxContentWidth = width; return p }

// SimplePageMaxContentWidth is the maximum width of the sign-in, registration and
// password pages (`lg`…).
func (p *Panel) SimplePageMaxContentWidth(width string) *Panel { p.simplePageWidth = width; return p }

// Breadcrumbs shows breadcrumbs above page headings (default).
func (p *Panel) Breadcrumbs(condition bool) *Panel { p.breadcrumbs = condition; return p }

// UnsavedChangesAlerts warns before leaving a form with unsaved changes.
func (p *Panel) UnsavedChangesAlerts() *Panel { p.unsavedAlerts = true; return p }

// RequestTimeout is how many seconds a background request may take before it is given up.
func (p *Panel) RequestTimeout(seconds int) *Panel { p.requestTimeout = seconds; return p }

// SPA makes links load as Inertia visits (default); off, every link loads a full page.
func (p *Panel) SPA(condition bool) *Panel { p.spa = condition; return p }

// SPAURLExceptions are URL patterns (`*` wildcard) that load with a full page request.
func (p *Panel) SPAURLExceptions(patterns ...string) *Panel { p.spaExceptions = patterns; return p }

// ToastPosition is where toasts appear (default top end).
func (p *Panel) ToastPosition(position ToastPosition) *Panel { p.toastPosition = position; return p }

// ErrorNotifications shows a toast for failed background requests instead of Inertia's
// error modal (default on; never with APP_DEBUG).
func (p *Panel) ErrorNotifications(condition bool) *Panel { p.errorNotifications = condition; return p }

// RegisterErrorNotification sets the toast of an HTTP status (0 for every status without
// its own). An empty body shows none.
func (p *Panel) RegisterErrorNotification(title, body string, status int) *Panel {
	entry := errorNotification{status: statusKey(status), title: title}
	if body != "" {
		entry.body = &body
	}
	return p.putErrorNotification(entry)
}

// HiddenErrorNotification shows no toast for a status (the request fails silently).
func (p *Panel) HiddenErrorNotification(status int) *Panel {
	return p.putErrorNotification(errorNotification{status: statusKey(status), hidden: true})
}

// DisabledErrorNotification leaves a status to Inertia's error handling.
func (p *Panel) DisabledErrorNotification(status int) *Panel {
	return p.putErrorNotification(errorNotification{status: statusKey(status), disabled: true})
}

func (p *Panel) putErrorNotification(entry errorNotification) *Panel {
	p.errorEntries = slices.DeleteFunc(p.errorEntries, func(e errorNotification) bool { return e.status == entry.status })
	p.errorEntries = append(p.errorEntries, entry)
	return p
}

func statusKey(status int) string {
	if status == 0 {
		return "default"
	}
	return strconv.Itoa(status)
}

// OnceProps sends the theme, navigation, endpoints, localization, command palette and
// translations once and reuses them on later visits until they change (default on).
func (p *Panel) OnceProps(condition bool) *Panel { p.onceProps = condition; return p }

// ---------------------------------------------------------------- navigation

// Navigation shows the navigation (default); off hides it.
func (p *Panel) Navigation(condition bool) *Panel { p.navigation = condition; return p }

// NavigationGroups orders the navigation groups (and sets their icons and collapsing):
// strings or *NavigationGroup values.
func (p *Panel) NavigationGroups(groups ...any) *Panel {
	p.navigationGroups = nil
	for _, group := range groups {
		switch g := group.(type) {
		case string:
			p.navigationGroups = append(p.navigationGroups, NewNavigationGroup(g))
		case *NavigationGroup:
			p.navigationGroups = append(p.navigationGroups, g)
		}
	}
	return p
}

// NavigationItems adds links of your own to the navigation.
func (p *Panel) NavigationItems(items ...*NavigationItem) *Panel {
	p.navigationItems = append(p.navigationItems, items...)
	return p
}

// CollapsibleNavigationGroups lets navigation groups collapse (default).
func (p *Panel) CollapsibleNavigationGroups(condition bool) *Panel {
	p.collapsibleGroups = condition
	return p
}

// UserMenu shows the user menu (default); inTopbar moves it from the sidebar footer to the
// top bar.
func (p *Panel) UserMenu(condition, inTopbar bool) *Panel {
	p.userMenu, p.userMenuTopbar = condition, inTopbar
	return p
}

// UserMenuItems adds entries of your own to the user menu.
func (p *Panel) UserMenuItems(items ...*MenuItem) *Panel {
	p.userMenuItems = append(p.userMenuItems, items...)
	return p
}

// UserMenuProfileItem changes the user menu's profile entry (its label, icon…).
func (p *Panel) UserMenuProfileItem(item *MenuItem) *Panel { p.userMenuProfile = item; return p }

// UserMenuLogoutItem changes the user menu's sign-out entry.
func (p *Panel) UserMenuLogoutItem(item *MenuItem) *Panel { p.userMenuLogout = item; return p }

// ---------------------------------------------------------------- search and shortcuts

// GlobalSearch searches the resources' globally searchable attributes (default on); the
// key bindings open it (default `mod+k`).
func (p *Panel) GlobalSearch(condition bool, keyBindings ...string) *Panel {
	p.globalSearch = condition
	if len(keyBindings) > 0 {
		p.globalSearchBindings = keyBindings
	}
	return p
}

// GlobalSearchKeyBindings are the keys that open global search.
func (p *Panel) GlobalSearchKeyBindings(bindings ...string) *Panel {
	p.globalSearchBindings = bindings
	return p
}

// GlobalSearchDebounce is how many milliseconds to wait after typing (renderers: 250).
func (p *Panel) GlobalSearchDebounce(milliseconds int) *Panel {
	p.globalSearchDebounce = milliseconds
	return p
}

// GlobalSearchFieldSuffix is text at the end of the search field instead of the key hint.
func (p *Panel) GlobalSearchFieldSuffix(suffix string) *Panel {
	p.globalSearchSuffix = suffix
	return p
}

// GlobalSearchFieldKeyBindingSuffix shows the first key binding in the search field
// (default).
func (p *Panel) GlobalSearchFieldKeyBindingSuffix(condition bool) *Panel {
	p.globalSearchHint = condition
	return p
}

// GlobalSearchInSidebar puts the search field in the sidebar header (sidebar layouts).
func (p *Panel) GlobalSearchInSidebar() *Panel { p.globalSearchSidebar = true; return p }

// CommandPalette turns the command palette on or off (default: on when global search is).
func (p *Panel) CommandPalette(condition bool) *Panel { p.commandPalette = &condition; return p }

// RecentRecords is how many recently opened records the command palette lists (0: none,
// at most 20).
func (p *Panel) RecentRecords(limit int) *Panel { p.recentRecords = min(max(limit, 0), 20); return p }

// KeyboardShortcuts turns keyboard shortcuts on (default), and lets users change them.
func (p *Panel) KeyboardShortcuts(condition, customizable bool) *Panel {
	p.keyboardShortcuts, p.customShortcuts = condition, customizable
	return p
}

// ---------------------------------------------------------------- localization

// Locales are the panel's languages: codes (`"en", "ar"`), or Locale values for custom
// labels. Labels, directions and first days of the week come from the language.
func (p *Panel) Locales(locales ...any) *Panel {
	p.localization.locales = nil
	for _, locale := range locales {
		switch l := locale.(type) {
		case string:
			p.localization.locales = append(p.localization.locales, NewLocale(l))
		case Locale:
			p.localization.locales = append(p.localization.locales, l)
		}
	}
	return p
}

// DefaultLocale is the language used until the user or the browser picks one.
func (p *Panel) DefaultLocale(code string) *Panel { p.localization.defaultLocale = code; return p }

// LocaleSwitcher shows the language switcher (default: with more than one language).
func (p *Panel) LocaleSwitcher(condition bool) *Panel { p.localization.switcher = &condition; return p }

// LanguageSwitcher sets where the language switcher shows (the user menu by default).
func (p *Panel) LanguageSwitcher(position SwitcherPosition) *Panel {
	p.localization.switcherPosition = position
	return p
}

// DetectBrowserLocale picks the language from Accept-Language until the user picks one
// (default on).
func (p *Panel) DetectBrowserLocale(condition bool) *Panel {
	p.localization.detectBrowserLocale = condition
	return p
}

// ResolveLocaleUsing picks the request's language first (a code of the panel's languages,
// or "" to go on with the usual order).
func (p *Panel) ResolveLocaleUsing(resolve func(r *web.Request, locales []string) string) *Panel {
	p.resolveLocale = resolve
	return p
}

// Currency is the ISO 4217 currency of money columns, entries and fields that set none
// (default USD).
func (p *Panel) Currency(currency string) *Panel {
	p.localization.currency = strings.ToUpper(currency)
	return p
}

// Timezone is the time zone dates are shown in by columns, entries and date-time pickers
// that set none (default UTC).
func (p *Panel) Timezone(timezone string) *Panel { p.localization.timezone = timezone; return p }

// Translations are the app's own strings (PHP's `lang` directory), which labels with
// TranslateLabel and Translator.Translate read in the request's language.
func (p *Panel) Translations(translations *Translations) *Panel {
	p.translations = translations
	return p
}

// ---------------------------------------------------------------- reading

// ID is the panel's id.
func (p *Panel) ID() string { return p.id }

// Resources are the panel's resources.
func (p *Panel) Resources() []Resource { return p.resources }

// Pages are the panel's custom pages.
func (p *Panel) Pages() []Page { return p.pages }

// FindResource is a resource by slug, or nil.
func (p *Panel) FindResource(slug string) Resource {
	for _, resource := range p.resources {
		if resource.Slug() == slug {
			return resource
		}
	}
	return nil
}

// FindPage is a custom page by slug, or nil.
func (p *Panel) FindPage(slug string) Page {
	for _, page := range p.pages {
		if page.Slug() == slug {
			return page
		}
	}
	return nil
}

// URL is a path in the panel: `URL("posts")` → "/admin/posts".
func (p *Panel) URL(path string) string {
	path = strings.TrimLeft(path, "/")
	if path == "" {
		return "/" + p.path
	}
	return "/" + p.path + "/" + path
}

// homeURLOf is the panel's home: HomeURL, the dashboard, else the first resource.
func (p *Panel) homeURLOf() string {
	switch {
	case p.homeURL != "":
		return p.homeURL
	case p.dashboard != nil || p.firstResource() == nil:
		return p.URL("")
	}
	return p.URL(p.firstResource().Slug())
}

// firstResource is the first resource with pages of its own (not nested), or nil.
func (p *Panel) firstResource() Resource {
	for _, resource := range p.resources {
		if !isNested(resource) {
			return resource
		}
	}
	return nil
}

func (p *Panel) hasGlobalSearch() bool {
	if !p.globalSearch {
		return false
	}
	return slices.ContainsFunc(p.resources, func(r Resource) bool { return !isNested(r) && len(globallySearchable(r)) > 0 })
}

func (p *Panel) hasCommandPalette() bool {
	if p.commandPalette != nil {
		return *p.commandPalette
	}
	return p.hasGlobalSearch()
}

// ---------------------------------------------------------------- the alfakit prop

// Visit is what the shared props are built for: the signed-in user (nil for a guest), the
// request's language and path, and what the application and the browser say. The routes
// fill it from the request; tests build it directly.
type Visit struct {
	// User is the signed-in user, or nil for a guest.
	User *PanelUser
	// Locale is the request's language.
	Locale Locale
	// Path is the request path (`/admin/posts`), for the active navigation item.
	Path string
	// CSRF is the session's CSRF token.
	CSRF string
	// AppName is the application's name, the default brand.
	AppName string
	// Debug is APP_DEBUG: error toasts are off while debugging.
	Debug bool
	// Translator translates the visit's strings (default: into Locale's language). PHP
	// renders a language it has no strings for in English: so do the fixtures' languages.
	Translator *Translator
	// Request is the HTTP request, or nil in tests.
	Request *web.Request
}

// Scope is the panel's scope for a visit.
func (p *Panel) Scope(v Visit) *Scope {
	user := PanelUser{}
	if v.User != nil {
		user = *v.User
	}
	locale := v.Locale.Code()
	if locale == "" {
		locale = FallbackLocale
	}
	translator := NewTranslator(locale)
	if v.Translator != nil {
		translator = *v.Translator
	}
	if translator.Translations() == nil {
		translator = translator.WithTranslations(p.translations)
	}
	scope := NewScope(p.id, user).WithTranslator(translator)
	scope.Request = v.Request
	scope.Formatting = p.formatting(locale)
	return scope
}

// formatting is how the panel shows values in a language: its currency and timezone
// (Currency, Timezone); dates without an offset are stored in UTC.
func (p *Panel) formatting(locale string) Formatting {
	f := DefaultFormatting()
	f.Locale = locale
	f.Currency = cmpOr(p.localization.currency, f.Currency)
	f.Timezone = cmpOr(p.localization.timezone, f.Timezone)
	return f
}

// navigationItemsFor are the request's navigation items before grouping: the panel's own,
// the dashboard, the pages, then the resources (PHP's order).
func (p *Panel) navigationItemsFor(s *Scope) []*NavigationItem {
	items := slices.Clone(p.navigationItems)
	if d := p.dashboard; d != nil {
		sort := -2
		if d.sort != nil {
			sort = *d.sort
		}
		items = append(items, NewNavigationItem(d.titleFor(s)).Icon(cmpOr(d.navigationIcon, "layout-dashboard")).URL(p.URL("")).Sort(sort))
	}
	for _, page := range p.pages {
		if registersNavigation(page) && canAccessPage(page, s) {
			items = append(items, navigationItemOf(page, page.Title(s), p.URL(page.Slug()), s))
		}
	}
	for _, resource := range p.resources {
		// Nested resources are reached through their parent's records.
		if isNested(resource) || !registersNavigation(resource) || !Can(resource, AbilityViewAny, s) {
			continue
		}
		item := navigationItemOf(resource, upperFirst(PluralModelLabelOf(resource)), p.URL(resource.Slug()), s)
		if _, iconed := resource.(NavigationIconed); !iconed {
			item.Icon(navigationIcon(resource))
		}
		items = append(items, item)
	}
	return items
}

// Shared is the `alfakit` prop for a visit: the panel as the renderers read it
// (`PanelSchema`), the same JSON as PHP's Panel::getSharedInertiaSchema() without the once
// prop wrapping (testdata/fixtures/panel).
func (p *Panel) Shared(v Visit) Map {
	s := p.Scope(v)
	t := s.Translator()
	user := v.User
	m := Map{
		"id":             p.id,
		"schemaContract": "1.0",
		"path":           p.path,
		"url":            p.homeURLOf(),
	}
	brand := cmpOr(p.brand, v.AppName, "Laravel")
	if p.brandUsing != nil {
		brand = p.brandUsing(s)
	}
	m["brandName"] = brand
	putString(m, "brandLogo", p.brandLogo)
	putString(m, "darkModeBrandLogo", p.darkLogo)
	putString(m, "brandLogoHeight", p.logoHeight)
	putString(m, "favicon", p.favicon)
	if colors := p.theme.colorsSchema(); colors != nil {
		m["colors"] = colors
	}
	putString(m, "colorCss", p.theme.colorCSS())
	m["theme"] = p.theme.schema(p.topNavigation)
	if slots := p.slotsSchema(s); len(slots) > 0 {
		m["slots"] = slots
	}

	darkMode := Map{"enabled": p.darkMode, "forced": p.darkModeForced}
	putString(darkMode, "default", p.defaultThemeMode)
	if !p.themeSwitcher {
		darkMode["switcher"] = false
	}
	m["darkMode"] = darkMode
	if !p.topbar {
		m["topbar"] = false
	}
	m["sidebarCollapsibleOnDesktop"] = p.sidebarCollapsible
	putBool(m, "sidebarFullyCollapsibleOnDesktop", p.sidebarFully)
	putBool(m, "topNavigation", p.topNavigation)
	putString(m, "maxContentWidth", p.maxContentWidth)
	m["breadcrumbs"] = p.breadcrumbs
	putBool(m, "unsavedChangesAlerts", p.unsavedAlerts)
	if p.requestTimeout > 0 {
		m["requestTimeout"] = p.requestTimeout
	}

	navigation, state := []Map{}, Map{}
	if user != nil && p.navigation {
		navigation, state = splitNavigation(buildNavigation(p.navigationItemsFor(s), p.navigationGroups, p.collapsibleGroups, v.Path))
	}
	m["navigation"] = navigation

	if user != nil {
		var avatar any
		if user.Avatar != "" {
			avatar = user.Avatar
		}
		m["user"] = Map{"id": user.Key, "name": user.Name, "email": user.Email, "avatar": avatar}
		if p.userMenu {
			m["userMenu"] = p.userMenuSchema()
		}
		if p.hasGlobalSearch() {
			search := Map{"keyBindings": p.globalSearchBindings, "placeholder": t.T("panel.global_search.placeholder")}
			if p.globalSearchDebounce > 0 {
				search["debounce"] = p.globalSearchDebounce
			}
			putString(search, "suffix", p.globalSearchSuffix)
			if !p.globalSearchHint {
				search["keyBindingSuffix"] = false
			}
			if p.globalSearchSidebar {
				search["position"] = "sidebar"
			}
			m["globalSearch"] = search
		}
	}

	m["endpoints"] = p.endpoints()
	m["uploadChunkSize"] = uploadChunkSize
	m["auth"] = Map{"login": nullable(p.login()), "register": nullable(p.registrationURL()), "passwordReset": nullable(p.passwordResetURL())}
	m["flashKey"] = "alfakitNotifications"
	if p.toastPosition != "" && p.toastPosition != ToastTopEnd {
		m["toastPosition"] = string(p.toastPosition)
	}

	if user != nil {
		if p.hasCommandPalette() {
			palette := Map{"commands": []Map{}, "placeholder": t.T("panel.command_palette.placeholder")}
			if p.recentRecords > 0 {
				palette["recentRecords"] = true
			}
			m["commandPalette"] = palette
		}
		switch {
		case !p.keyboardShortcuts:
			m["keyboardShortcuts"] = false
		case p.customShortcuts:
			m["keyboardShortcuts"] = Map{"customizable": true}
		default:
			m["keyboardShortcuts"] = []any{} // PHP's empty array
		}
	}

	if !p.collapsibleGroups {
		m["collapsibleNavigationGroups"] = false
	}
	putString(m, "sidebarWidth", p.sidebarWidth)
	putString(m, "collapsedSidebarWidth", p.collapsedWidth)
	putString(m, "simplePageMaxContentWidth", p.simplePageWidth)
	if !p.spa {
		m["spa"] = false
	} else if len(p.spaExceptions) > 0 {
		m["spaUrlExceptions"] = p.spaExceptions
	}
	if p.errorNotifications && !v.Debug {
		m["errorNotifications"] = p.errorNotificationsSchema(t)
	}

	m["localization"] = p.localization.schema(v.Locale, p.topbar || p.topNavigation)
	m["csrf"] = v.CSRF
	m["translations"] = t.Group("ui")
	if len(state) > 0 {
		m["navigationState"] = state
	}
	return m
}

// Appearance is the `alfakitAppearance` prop: the colour scheme from the stored choice (the
// `alfakit_appearance` cookie), within the panel's dark mode options (PHP
// Panel::resolveAppearance).
func (p *Panel) Appearance(stored string) string {
	switch {
	case p.darkModeForced:
		return "dark"
	case !p.darkMode:
		return "light"
	case p.themeSwitcher && (stored == "light" || stored == "dark" || stored == "system"):
		return stored
	}
	return cmpOr(p.defaultThemeMode, "system")
}

// SidebarOpen is the `alfakitSidebarOpen` prop: whether the user left the sidebar open
// (the `alfakit_sidebar_state` cookie: "true" or "false"), or nil.
func SidebarOpen(state string) any {
	switch state {
	case "true":
		return true
	case "false":
		return false
	}
	return nil
}

func (p *Panel) slotsSchema(s *Scope) Map {
	t := s.Translator()
	slots := Map{}
	add := func(name, html string) {
		list, _ := slots[name].([]Map)
		slots[name] = append(list, Map{"type": "html", "html": html})
	}
	for _, item := range p.slots {
		if item.using == nil {
			add(item.name, item.html)
		} else if html := item.using(s); html != "" {
			add(item.name, html)
		}
	}
	if p.credit {
		label := t.T("ui.developed_by", "company", "<strong>Alfa Six</strong>")
		add("footer", `<footer data-slot="credit"><a href="`+html.EscapeString(p.creditURL)+`" target="_blank" rel="noopener noreferrer">`+creditLogo+`<span>`+label+`</span></a></footer>`)
	}
	return slots
}

func (p *Panel) userMenuSchema() Map {
	items := []Map{}
	visible := slices.DeleteFunc(slices.Clone(p.userMenuItems), func(m *MenuItem) bool { return m.hidden })
	slices.SortStableFunc(visible, func(a, b *MenuItem) int { return a.sort - b.sort })
	for _, item := range visible {
		items = append(items, item.ToSchema())
	}
	menu := Map{"items": items}
	profileURL := ""
	if p.auth.profile != nil {
		profileURL = p.URL("profile")
	}
	putString(menu, "profileUrl", profileURL)
	menu["logoutUrl"] = p.URL("logout")
	if p.userMenuProfile != nil && profileURL != "" {
		menu["profile"] = p.userMenuProfile.override(profileURL, false)
	}
	if p.userMenuLogout != nil {
		menu["logout"] = p.userMenuLogout.override(p.URL("logout"), true)
	}
	if p.userMenuTopbar {
		menu["position"] = "topbar"
	}
	return menu
}

func (p *Panel) errorNotificationsSchema(t Translator) Map {
	entry := func(status string) Map {
		return Map{"title": t.T("panel.errors." + status + ".title"), "body": t.T("panel.errors." + status + ".body"), "icon": "circle-x"}
	}
	out := Map{"default": entry("default"), "403": entry("403"), "404": entry("404")}
	for _, e := range p.errorEntries {
		switch {
		case e.hidden:
			out[e.status] = Map{"hidden": true}
		case e.disabled:
			out[e.status] = Map{"disabled": true}
		default:
			var body any
			if e.body != nil {
				body = *e.body
			}
			out[e.status] = Map{"title": e.title, "body": body, "icon": "circle-x"}
		}
	}
	return out
}

// endpoints are the internal endpoints the renderers call (`PanelEndpoints`): only those a
// route serves. The optional ones of features not ported (deferred schemas and totals, saved
// views, the spreadsheet, page calls, undo, customizable dashboards, edit conflicts, chunked
// uploads, keyboard shortcuts) are left out, as PHP leaves out a feature that is off, so a
// renderer never calls an endpoint that answers 404.
func (p *Panel) endpoints() Map {
	endpoint := func(path string) string { return p.URL("_alfakit/" + path) }
	return Map{
		"action":                  endpoint("actions"),
		"modal":                   endpoint("actions/modal"),
		"schemaRefresh":           endpoint("schema/refresh"),
		"schemaOptions":           endpoint("schema/options"),
		"schemaValidate":          endpoint("schema/validate"),
		"tableCell":               endpoint("table/cell"),
		"tableReorder":            endpoint("table/reorder"),
		"tableColumns":            endpoint("table/columns"),
		"locale":                  endpoint("locale"),
		"upload":                  endpoint("uploads"),
		"uploadDestroy":           endpoint("uploads"),
		"globalSearch":            endpoint("global-search"),
		"commandPalette":          endpoint("command-palette"),
		"notifications":           endpoint("notifications"),
		"notificationsReadAll":    endpoint("notifications/read-all"),
		"notificationsDestroyAll": endpoint("notifications"),
		"logout":                  p.URL("logout"),
	}
}

// nullable is text, or nil when empty (JSON null).
func nullable(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// cssLength is a CSS length the renderers may put in a custom property (`18rem`), or "".
func cssLength(value string) string {
	value = strings.TrimSpace(value)
	end := strings.IndexFunc(value, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
	if end <= 0 {
		return ""
	}
	if _, err := strconv.ParseFloat(value[:end], 64); err != nil {
		return ""
	}
	if !slices.Contains([]string{"px", "rem", "em", "ch", "vw", "%"}, value[end:]) {
		return ""
	}
	return value
}

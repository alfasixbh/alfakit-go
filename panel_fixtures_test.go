package alfakit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"go.laravel.com/web"
)

// The `alfakit` prop against PHP's Panel::getSharedInertiaSchema()
// (testdata/fixtures/panel/Panel.json). PHP sends absolute URLs (`http://localhost/admin`)
// and this module paths (`/admin`), which the renderers treat the same, so the comparison
// strips the origin.

// fxUser is the fixtures' user model (Ada Admin, id 1).
type fxUser struct{ ID int64 }

func (*fxUser) PanelUser() PanelUser { return ada() }

func (u fxUser) AuthIdentifier() string  { return fmt.Sprint(u.ID) }
func (fxUser) AuthPassword() string      { return "" }
func (fxUser) AuthRememberToken() string { return "" }

func ada() PanelUser { return PanelUser{Key: int64(1), Name: "Ada Admin", Email: "ada@example.com"} }

// fxResource is a resource of the fixtures (FxPanel's PostResource and CategoryResource).
type fxResource struct {
	slug, label, icon, group, title string
	navLabel                        string
	sort                            int
	badge                           *NavigationBadge
	searchable                      []string
}

func (r fxResource) Slug() string                           { return r.slug }
func (r fxResource) ModelLabel() string                     { return r.label }
func (r fxResource) Source() DataSource                     { return nil }
func (r fxResource) Form(*Scope) *Form                      { return NewForm() }
func (r fxResource) Table(*Scope) *Table                    { return NewTable() }
func (r fxResource) NavigationIcon() string                 { return r.icon }
func (r fxResource) NavigationLabel(*Scope) string          { return r.navLabel }
func (r fxResource) NavigationGroup() string                { return r.group }
func (r fxResource) NavigationSort() int                    { return r.sort }
func (r fxResource) RecordTitleAttribute() string           { return r.title }
func (r fxResource) GloballySearchableAttributes() []string { return r.searchable }
func (r fxResource) NavigationBadge(*Scope) NavigationBadge {
	if r.badge == nil {
		return NavigationBadge{}
	}
	return *r.badge
}

func fxPosts(count int) fxResource {
	return fxResource{slug: "posts", label: "post", icon: "file-text", group: "Content", sort: 1, title: "title",
		badge: &NavigationBadge{Value: count, Color: "warning", Tooltip: "Posts in total"}, searchable: []string{"title"}}
}

func fxCategories() fxResource {
	return fxResource{slug: "categories", label: "category", icon: "folder", group: "Content", sort: 2}
}

// fxPage is a custom page of the fixtures (ReportsPage, SalesReportPage, HiddenPage).
type fxPage struct {
	slug, title, icon, group, parent string
	sort                             int
	badge                            any
	hidden                           bool
	subheading                       string
	actions                          []*Action
	content                          []Map
	canAccess                        *bool
}

func (p fxPage) Slug() string                           { return p.slug }
func (p fxPage) Title(*Scope) string                    { return p.title }
func (p fxPage) Content(*Scope) ([]Map, error)          { return p.content, nil }
func (p fxPage) NavigationIcon() string                 { return p.icon }
func (p fxPage) NavigationGroup() string                { return p.group }
func (p fxPage) NavigationSort() int                    { return p.sort }
func (p fxPage) NavigationParentItem() string           { return p.parent }
func (p fxPage) ShouldRegisterNavigation() bool         { return !p.hidden }
func (p fxPage) Subheading(*Scope) string               { return p.subheading }
func (p fxPage) HeaderActions(*Scope) []*Action         { return p.actions }
func (p fxPage) NavigationBadge(*Scope) NavigationBadge { return NavigationBadge{Value: p.badge} }
func (p fxPage) CanAccess(*Scope) bool                  { return p.canAccess == nil || *p.canAccess }

func fxRegister(context.Context, Registration) (HasPanelUser, error) { return &fxUser{ID: 2}, nil }

func fxProfile(context.Context, PanelUser, ProfileUpdate) error { return nil }

// fxPanel is `fx_panel('admin', fn ($panel) => $panel->login()->pages([Dashboard::class]))`.
func fxPanel() *Panel { return NewPanel[fxUser]("admin").Login() }

// withFxNavigation adds the resources and pages of the navigation cases.
func withFxNavigation(p *Panel, posts int) *Panel {
	return p.Resource(fxPosts(posts), fxCategories()).Page(
		fxPage{slug: "reports", title: "Reports", icon: "chart-bar", group: "Insights", sort: 1, badge: "new"},
		fxPage{slug: "reports/sales", title: "Sales", group: "Insights", parent: "Reports"},
		fxPage{slug: "hidden", title: "Hidden", hidden: true},
	)
}

// panelCase is how a fixture case is rebuilt: the panel and the request.
type panelCase struct {
	panel      *Panel
	guest      bool
	path       string
	candidates localeCandidates
	debug      bool
	appearance string
	sidebar    string
}

// panelCases are the Panel.json cases this module reproduces.
func panelCases() map[string]panelCase {
	nav := func(p *Panel) *Panel { return withFxNavigation(p, 0) }
	theme := func(name string) panelCase { return panelCase{panel: fxPanel().Theme(name)} }
	same := panelCase{panel: fxPanel()}
	guest := func(p *Panel) panelCase { return panelCase{panel: p, guest: true, path: "/admin/login"} }
	locales := func(p *Panel) *Panel { return p.Locales("en", "ar").LocaleSwitcher(true) }
	link := func(string) string { return "" }
	_ = link
	return map[string]panelCase{
		"default":                  same,
		"guest-login-page":         guest(fxPanel()),
		"brand":                    {panel: fxPanel().BrandName("Acme").BrandLogo("/logo.svg").DarkModeBrandLogo("/logo-dark.svg").BrandLogoHeight("2rem").Favicon("/favicon.ico")},
		"brand-closure":            {panel: fxPanel().BrandNameUsing(func(s *Scope) string { return "Hello " + s.User.Name })},
		"home-url":                 {panel: fxPanel().HomeURL("/admin/reports")},
		"credit-off":               {panel: fxPanel().Credit(false)},
		"credit-url":               {panel: fxPanel().CreditURL("https://example.com")},
		"colors-hex":               {panel: fxPanel().Colors("primary", "#2563eb", "danger", "#dc2626", "gray", "#71717a", "brand", "#ff6600")},
		"colors-css-functions":     {panel: fxPanel().Colors("primary", "rgb(37, 99, 235)", "info", "oklch(0.6 0.2 250)", "warning", "hsl(38 92% 50%)")},
		"colors-closure":           {panel: fxPanel().Colors("primary", "#111827")},
		"theme-neutral":            theme("neutral"),
		"theme-alfakit":            theme("alfakit"),
		"theme-minimal":            theme("minimal"),
		"theme-soft":               theme("soft"),
		"theme-corporate":          theme("corporate"),
		"theme-filament":           theme("filament"),
		"theme-custom":             {panel: fxPanel().CustomTheme(NewTheme("acme").Extends("alfakit").Font("Sora").Sidebar("flush").Density("compact").Radius("0.25rem"))},
		"density-compact":          {panel: fxPanel().Density("compact")},
		"radius":                   {panel: fxPanel().Radius("0.25rem")},
		"sidebar-variant-floating": {panel: fxPanel().SidebarVariant("floating")},
		"sidebar-variant-flush":    {panel: fxPanel().SidebarVariant("flush")},
		"layout-topbar":            {panel: nav(fxPanel().Layout("topbar"))},
		"layout-rail":              {panel: nav(fxPanel().Layout("rail"))},
		"design-all": {panel: fxPanel().Design("layout", "topbar").Design("nav", "pill").Design("header", "banner").Design("surfaces", "elevated").
			Design("inputs", "filled").Design("buttons", "pill").Design("tables", "striped").Design("mobile", "bottom")},
		"design-enums": {panel: fxPanel().Design("nav", "underline").Design("header", "band").Design("surfaces", "flat").Design("inputs", "underline").
			Design("buttons", "square").Design("tables", "minimal")},
		"design-other-values":                {panel: fxPanel().Design("nav", "bar").Design("header", "compact").Design("surfaces", "ring")},
		"mobile-bottom":                      {panel: fxPanel().Mobile()},
		"font-bunny":                         {panel: fxPanel().Font("Inter", FontBunny, "")},
		"font-google":                        {panel: fxPanel().Font("Roboto", FontGoogle, "")},
		"font-local":                         {panel: fxPanel().Font("Brand Sans", FontLocal, "/fonts/brand.css")},
		"font-none":                          {panel: fxPanel().Font("system-ui", FontNone, "")},
		"heading-font":                       {panel: fxPanel().Font("Inter", FontBunny, "").HeadingFont("Playfair Display", FontGoogle, "")},
		"vite-theme":                         same,
		"dark-mode-off":                      {panel: fxPanel().DarkMode(false, false)},
		"dark-mode-forced":                   {panel: fxPanel().DarkMode(true, true)},
		"default-theme-mode-dark":            {panel: fxPanel().DefaultThemeMode("dark")},
		"default-theme-mode-light":           {panel: fxPanel().DefaultThemeMode("light")},
		"theme-switcher-off":                 {panel: fxPanel().ThemeSwitcher(false)},
		"appearance-cookie-dark":             {panel: fxPanel(), appearance: "dark", sidebar: "false"},
		"appearance-cookie-with-forced-dark": {panel: fxPanel().DarkMode(true, true), appearance: "light", sidebar: "true"},
		"topbar-off":                         {panel: fxPanel().Topbar(false)},
		"sidebar-not-collapsible":            {panel: fxPanel().SidebarCollapsibleOnDesktop(false)},
		"sidebar-fully-collapsible":          {panel: fxPanel().SidebarFullyCollapsibleOnDesktop()},
		"sidebar-widths":                     {panel: fxPanel().SidebarWidth("18rem").CollapsedSidebarWidth("4.5rem")},
		"sidebar-width-invalid":              {panel: fxPanel().SidebarWidth("wide")},
		"top-navigation":                     {panel: nav(fxPanel().TopNavigation())},
		"max-content-width-enum":             {panel: fxPanel().MaxContentWidth("full")},
		"max-content-width-string":           {panel: fxPanel().MaxContentWidth("7xl")},
		"simple-page-max-content-width":      guest(fxPanel().SimplePageMaxContentWidth("lg")),
		"breadcrumbs-off":                    {panel: fxPanel().Breadcrumbs(false)},
		"navigation-hierarchy-breadcrumbs":   {panel: nav(fxPanel()), path: "/admin/reports/sales"},
		"unsaved-changes-alerts":             {panel: fxPanel().UnsavedChangesAlerts()},
		"request-timeout":                    {panel: fxPanel().RequestTimeout(30)},
		"toast-position":                     {panel: fxPanel().ToastPosition(ToastBottomCenter)},
		"spa-off":                            {panel: fxPanel().SPA(false)},
		"spa-url-exceptions":                 {panel: fxPanel().SPAURLExceptions("*/exports/*", "https://example.com/*")},
		"sub-navigation-position":            same,
		"slots":                              {panel: fxPanel().Slot("footer", "<p>Footer text</p>").Slot("topbar.end", "<span>v1</span>").Slot("page.header.after", "<em>closure</em>")},
		"once-props-off":                     {panel: fxPanel().OnceProps(false)},
		"navigation-resources-pages":         {panel: nav(fxPanel())},
		"navigation-active-resource":         {panel: withFxNavigation(fxPanel(), 2), path: "/admin/posts"},
		"navigation-groups-strings":          {panel: nav(fxPanel().NavigationGroups("Insights", "Content"))},
		"navigation-groups-objects": {panel: nav(fxPanel().NavigationGroups(
			NewNavigationGroup("Content").Icon("folder").Collapsed(),
			NewNavigationGroup("Insights").Collapsible(false).ExtraSidebarAttributes(Map{"class": "insights"}).ExtraTopbarAttributes(Map{"data-test": "x"}),
		))},
		"collapsible-navigation-groups-off": {panel: nav(fxPanel().CollapsibleNavigationGroups(false))},
		"navigation-items": {panel: fxPanel().NavigationItems(
			NewNavigationItem("Docs").URL("https://alfakit.dev").OpenURLInNewTab().Icon("book").Group("Help").Sort(3).Badge(5, "success").BadgeTooltip("Five"),
			NewNavigationItem("Status").URL("/admin/status").Group("Help").Sort(1).IsActiveWhen(func(string) bool { return true }),
			NewNavigationItem("Hidden").URL("/x").Hidden(),
		)},
		"navigation-child-items": {panel: fxPanel().NavigationItems(
			NewNavigationItem("Parent").URL("/admin/p").ChildItems(NewNavigationItem("Child A").URL("/admin/p/a"), NewNavigationItem("Child B").URL("/admin/p/b")),
		)},
		"navigation-off": {panel: nav(fxPanel().Navigation(false))},
		"user-menu-items": {panel: fxPanel().UserMenuItems(
			NewMenuItem("Docs").URL("https://alfakit.dev").OpenURLInNewTab().Icon("book").Sort(2),
			NewMenuItem("Sign out everywhere").PostToURL("/admin/sessions/clear").Color("danger").Sort(1),
			NewMenuItem("Hidden").URL("/x").Hidden(),
		)},
		"user-menu-overrides":                      {panel: fxPanel().Profile(fxProfile).UserMenuProfileItem(NewMenuItem("My account").Icon("user-cog")).UserMenuLogoutItem(NewMenuItem("Leave"))},
		"user-menu-off":                            {panel: fxPanel().UserMenu(false, false)},
		"user-menu-topbar":                         {panel: fxPanel().UserMenu(true, true)},
		"user-menu-position":                       {panel: fxPanel().UserMenu(true, true)},
		"auth-urls":                                guest(fxPanel().Registration(fxRegister).PasswordReset().Profile(fxProfile).EmailVerification()),
		"revealable-passwords-off":                 guest(fxPanel().RevealablePasswords(false)),
		"profile-page":                             {panel: fxPanel().Profile(fxProfile), path: "/admin/profile"},
		"global-search-default-with-resource":      {panel: nav(fxPanel())},
		"global-search-off":                        {panel: nav(fxPanel().GlobalSearch(false))},
		"global-search-options":                    {panel: nav(fxPanel().GlobalSearch(true, "mod+shift+f").GlobalSearchInSidebar().GlobalSearchDebounce(250).GlobalSearchFieldSuffix("⌘K"))},
		"global-search-key-binding-suffix":         {panel: nav(fxPanel().GlobalSearchKeyBindings("mod+k", "/").GlobalSearchFieldKeyBindingSuffix(true))},
		"command-palette-off":                      {panel: nav(fxPanel().CommandPalette(false))},
		"recent-records-off":                       {panel: nav(fxPanel().RecentRecords(0))},
		"keyboard-shortcuts-off":                   {panel: fxPanel().KeyboardShortcuts(false, false)},
		"keyboard-shortcuts-not-customizable":      {panel: fxPanel().KeyboardShortcuts(true, false)},
		"locales-switcher":                         {panel: fxPanel().Locales("en", "ar", "fr").LocaleSwitcher(true)},
		"default-locale-rtl":                       {panel: fxPanel().Locales("en", "ar").DefaultLocale("ar"), candidates: localeCandidates{AcceptLanguage: "de-DE,de;q=0.9"}},
		"default-locale-rtl-browser-detection-off": {panel: fxPanel().Locales("en", "ar").DefaultLocale("ar").DetectBrowserLocale(false)},
		"resolve-locale-using":                     {panel: fxPanel().Locales("en", "ar", "fr").ResolveLocaleUsing(func(*web.Request, []string) string { return "fr" })},
		"locale-cookie":                            {panel: locales(fxPanel()), candidates: localeCandidates{Cookie: "ar"}},
		"locale-session-pick":                      {panel: locales(fxPanel()), candidates: localeCandidates{Picked: "ar"}},
		"language-switcher-topbar":                 {panel: locales(fxPanel()).LanguageSwitcher(SwitcherTopbar)},
		"language-switcher-topbar-without-topbar":  {panel: locales(fxPanel()).LanguageSwitcher(SwitcherTopbar).Topbar(false)},
		"detect-browser-locale":                    {panel: fxPanel().Locales("en", "fr").DetectBrowserLocale(true), candidates: localeCandidates{AcceptLanguage: "fr-FR,fr;q=0.9"}},
		"user-locale-preference":                   {panel: fxPanel().Locales("en", "fr").LocaleSwitcher(true), candidates: localeCandidates{UserPreference: "fr"}},
		"currency-timezone":                        {panel: fxPanel().Currency("EUR").Timezone("Asia/Bahrain")},
		"error-notifications-production":           same,
		"error-notifications-custom": {panel: fxPanel().RegisterErrorNotification("Server down", "Try later", 503).RegisterErrorNotification("Something failed", "", 0).
			HiddenErrorNotification(404).DisabledErrorNotification(419)},
		"error-notifications-off":       {panel: fxPanel().ErrorNotifications(false)},
		"debug-panel":                   same,
		"dev-tools":                     same,
		"error-notifications-app-debug": {panel: fxPanel(), debug: true},
		"widgets":                       same,
		"routes-and-assets":             same,
		"behaviour-only-options":        same,
		"email-verification-slugs":      {panel: fxPanel().EmailVerification()},
	}
}

// skippedPanelCases are the Panel.json cases this module does not reproduce, with why.
var skippedPanelCases = map[string]string{
	"domain":                     "panel domains: URLs are paths, not absolute",
	"domains":                    "panel domains: URLs are paths, not absolute",
	"colors-palette":             "colour palettes (Color::Amber) are not ported; pass CSS colours",
	"default-avatar-provider":    "avatars come from HasPanelUser.PanelUser().Avatar",
	"user-name-closure":          "the user's name comes from HasPanelUser.PanelUser()",
	"plugin":                     "plugins are not ported",
	"plugins":                    "plugins are not ported",
	"slot-scoped":                "page-scoped slots are not ported",
	"navigation-builder":         "the navigation builder is not ported",
	"navigation-badges-deferred": "deferred navigation badges are not ported",
	"navigation-badges-deferred-partial-reload": "deferred navigation badges are not ported",
	"user-menu-action-item":                     "actions in the user menu are not ported",
	"auth-route-slugs":                          "only the login slug is configurable",
	"invitation-only-registration":              "invitation-only registration is not ported",
	"database-notifications":                    "database notifications are not ported",
	"database-notifications-options":            "database notifications are not ported",
	"database-notifications-no-polling":         "database notifications are not ported",
	"global-search-resource-opt-in":             "resources opt in by implementing GloballySearchable",
	"frontend-translations":                     "extra Laravel language groups are not ported",
	"pwa":                                       "PWA is not ported",
	"pwa-push":                                  "PWA is not ported",
	"realtime":                                  "realtime is not ported",
	"realtime-notifications":                    "realtime is not ported",
	"realtime-options":                          "realtime is not ported",
	"debug-panel-app-debug":                     "the debug panel is not ported",
	"dev-tools-app-debug":                       "dev tools are not ported",
	"guest-access":                              "guest-accessible pages are not ported",
	"starter-kit":                               "starter-kit panels are not ported",
	"embedded":                                  "starter-kit panels are not ported",
	"portal":                                    "portal panels are not ported",
	"multi-factor-authentication":               "multi-factor authentication: Laravel Go has no one-time codes",
	"impersonating":                             "impersonation is not ported",
	"combined":                                  "uses PWA, realtime and database notifications",
	"direct-toSchema":                           "Panel::toSchema() alone is PHP's internal API",
	"command-palette-commands":                  "commands of your own in the command palette are not ported",
	"tenancy":                                   "tenancy is not ported",
	"tenancy-route-prefix":                      "tenancy is not ported",
	"tenancy-menu-items":                        "tenancy is not ported",
	"tenancy-switcher-off":                      "tenancy is not ported",
	"tenancy-searchable-menu":                   "tenancy is not ported",
	"tenancy-menu-off":                          "tenancy is not ported",
	"tenancy-registration-and-profile":          "tenancy is not ported",
	"tenancy-no-tenant-yet":                     "tenancy is not ported",
	"tenancy-domain":                            "tenancy is not ported",
	"tenancy-tenantless-profile-page":           "tenancy is not ported",
}

// stripOrigin turns PHP's absolute URLs into the paths this module sends.
func stripOrigin(value any) any {
	switch v := value.(type) {
	case string:
		return strings.ReplaceAll(v, "http://localhost", "")
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = stripOrigin(item)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			out[key] = stripOrigin(item)
		}
		return out
	}
	return value
}

func caseProps(t *testing.T, c fixtureCase) map[string]any {
	t.Helper()
	body := c["response"].(map[string]any)["body"].(map[string]any)
	props := stripOrigin(body["props"]).(map[string]any)
	withoutUnservedEndpoints(props["alfakit"])
	return props
}

// sharedFor builds the alfakit prop as the routes would for the case's request.
func (c panelCase) shared(t *testing.T) (Map, *Panel) {
	t.Helper()
	p := c.panel
	path := c.path
	if path == "" {
		path = "/admin"
	}
	var user *PanelUser
	if !c.guest {
		u := ada()
		u.PreferredLocale = c.candidates.UserPreference
		user = &u
	}
	candidates := c.candidates
	if candidates.AcceptLanguage == "" {
		candidates.AcceptLanguage = "en-us,en;q=0.5" // the PHP test client's default
	}
	locale := p.localization.resolve(candidates)
	if p.resolveLocale != nil {
		if picked, ok := p.localization.match(p.resolveLocale(nil, nil)); ok {
			locale = picked
		}
	}
	// The fixtures were generated without AlfaKit's translation packs: every language's
	// strings are English there.
	english := NewTranslator("en")
	shared := p.Shared(Visit{User: user, Locale: locale, Path: path, CSRF: "<csrf>", AppName: "Laravel", Debug: c.debug, Translator: &english})
	assertJSON(t, "translations", shared["translations"], english.Group("ui"))
	shared["translations"] = "<translations>"
	return shared, p
}

// unservedEndpoints are the PHP endpoints of features not ported: the module leaves them
// out of the panel prop (as PHP does for a feature that is off) rather than advertise a URL
// no route serves.
var unservedEndpoints = []string{"schemaDeferred", "tableTotals", "tableViews", "tableCells", "pageCall", "undo", "dashboardLayout", "conflicts", "uploadChunks", "shortcuts"}

// withoutUnservedEndpoints drops unservedEndpoints from a fixture's `alfakit` prop.
func withoutUnservedEndpoints(alfakit any) {
	prop, _ := alfakit.(map[string]any)
	endpoints, _ := prop["endpoints"].(map[string]any)
	for _, key := range unservedEndpoints {
		delete(endpoints, key)
	}
}

func TestPanelSharedPropsMatchPHP(t *testing.T) {
	cases := loadCases(t, "panel/Panel.json")
	for name, pc := range panelCases() {
		t.Run(name, func(t *testing.T) {
			props := caseProps(t, caseOf(t, cases, name))
			shared, p := pc.shared(t)
			assertJSONDiff(t, "alfakit", shared, props["alfakit"])
			assertJSON(t, "alfakitAppearance", p.Appearance(pc.appearance), props["alfakitAppearance"])
			assertJSON(t, "alfakitSidebarOpen", SidebarOpen(pc.sidebar), props["alfakitSidebarOpen"])
		})
	}
}

// TestEveryPanelCaseIsRunOrSkipped keeps the list of skipped cases honest: a case of the
// fixture is either reproduced or skipped with a reason.
func TestEveryPanelCaseIsRunOrSkipped(t *testing.T) {
	run := panelCases()
	var missing []string
	for name := range loadCases(t, "panel/Panel.json") {
		_, ran := run[name]
		_, skipped := skippedPanelCases[name]
		switch {
		case ran && skipped:
			t.Errorf("case %q is both run and skipped", name)
		case !ran && !skipped:
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("cases neither run nor skipped: %v", missing)
	}
	t.Logf("Panel.json: %d cases run, %d skipped", len(run), len(skippedPanelCases))
}

// assertJSONDiff compares maps key by key, naming the keys that differ.
func assertJSONDiff(t *testing.T, what string, got, want any) {
	t.Helper()
	g, w := normal(t, got), normal(t, want)
	gm, gok := g.(map[string]any)
	wm, wok := w.(map[string]any)
	if !gok || !wok {
		assertJSON(t, what, got, want)
		return
	}
	keys := map[string]bool{}
	for key := range gm {
		keys[key] = true
	}
	for key := range wm {
		keys[key] = true
	}
	for key := range keys {
		gv, gHas := gm[key]
		wv, wHas := wm[key]
		switch {
		case gHas != wHas:
			gotJSON, _ := json.Marshal(gv)
			wantJSON, _ := json.Marshal(wv)
			t.Errorf("%s.%s: present %v, PHP %v\n got: %s\nwant: %s", what, key, gHas, wHas, gotJSON, wantJSON)
		default:
			assertJSON(t, what+"."+key, gv, wv)
		}
	}
}

func TestNavigationPrimitivesMatchPHP(t *testing.T) {
	items := map[string]*NavigationItem{
		"label-only":          NewNavigationItem("Docs"),
		"url-icon":            NewNavigationItem("Docs").URL("https://alfakit.dev").Icon("book"),
		"url-new-tab":         NewNavigationItem("Docs").URL("https://alfakit.dev").OpenURLInNewTab(),
		"open-url-in-new-tab": NewNavigationItem("Docs").URL("https://alfakit.dev").OpenURLInNewTab(),
		"badge":               NewNavigationItem("Inbox").URL("/inbox").Badge(3, ""),
		"badge-color-tooltip": NewNavigationItem("Inbox").URL("/inbox").Badge("new", "danger").BadgeTooltip("Unread"),
		"badge-color-setter":  NewNavigationItem("Inbox").URL("/inbox").Badge(9, "").BadgeColor("success"),
		"badge-closure":       NewNavigationItem("Inbox").URL("/inbox").Badge(42, ""),
		"active-when":         NewNavigationItem("Home").URL("/admin").IsActiveWhen(func(string) bool { return true }),
		"group-sort":          NewNavigationItem("Docs").URL("/docs").Group("Help").Sort(5),
		"parent-item":         NewNavigationItem("Child").URL("/c").ParentItem("Parent"),
		"child-items":         NewNavigationItem("Parent").URL("/p").ChildItems(NewNavigationItem("A").URL("/p/a"), NewNavigationItem("B").URL("/p/b").Badge(1, "")),
		"hidden":              NewNavigationItem("Hidden").URL("/h").Hidden(),
		"visible-false":       NewNavigationItem("Invisible").URL("/h").Hidden(),
		"label-closure":       NewNavigationItem("Closure label").URL("/c"),
	}
	cases := loadCases(t, "panel/NavigationItem.json")
	for name, item := range items {
		assertJSON(t, "NavigationItem "+name, item.ToSchema(""), caseOf(t, cases, name)["json"])
	}
	if len(items) != len(cases) {
		t.Errorf("NavigationItem.json has %d cases, %d run", len(cases), len(items))
	}

	posts := func() *NavigationItem { return NewNavigationItem("Posts").URL("/admin/posts") }
	groups := map[string]*NavigationGroup{
		"items":            NewNavigationGroup("Content").Items(posts()),
		"unlabelled":       NewNavigationGroup("").Items(NewNavigationItem("Home").URL("/admin")),
		"icon-collapsed":   NewNavigationGroup("Content").Icon("folder").Collapsed().Items(posts()),
		"not-collapsible":  NewNavigationGroup("Content").Collapsible(false).Items(posts()),
		"extra-attributes": NewNavigationGroup("Content").ExtraSidebarAttributes(Map{"class": "x"}).ExtraTopbarAttributes(Map{"data-test": "y"}).Items(posts()),
		"label-setter":     NewNavigationGroup("").Label("Renamed").Items(posts()),
	}
	cases = loadCases(t, "panel/NavigationGroup.json")
	for name, group := range groups {
		assertJSON(t, "NavigationGroup "+name, group.ToSchema(""), caseOf(t, cases, name)["json"])
	}

	menu := map[string]*MenuItem{
		"label-url-icon": NewMenuItem("Docs").URL("https://alfakit.dev").Icon("book"),
		"new-tab":        NewMenuItem("Docs").URL("https://alfakit.dev").OpenURLInNewTab(),
		"post-to-url":    NewMenuItem("Sign out").PostToURL("/admin/logout").Color("danger"),
		"sort":           NewMenuItem("Second").URL("/2").Sort(2),
		"closure-label":  NewMenuItem("Closure").URL("/c"),
	}
	cases = loadCases(t, "panel/MenuItem.json")
	for name, item := range menu {
		assertJSON(t, "MenuItem "+name, item.ToSchema(), caseOf(t, cases, name)["json"])
	}
}

func TestCustomThemesMatchPHP(t *testing.T) {
	cases := loadCases(t, "panel/Theme.json")
	themes := map[string]*Theme{
		"extends-alfakit": NewTheme("acme1").Extends("alfakit"),
		"all-options": NewTheme("acme2").Extends("soft").Font("Sora").HeadingFont("Playfair Display").Sidebar("floating").Density("compact").Radius("1rem").
			Design("layout", "topbar").Design("nav", "pill").Design("header", "banner").Design("surfaces", "elevated").
			Design("inputs", "filled").Design("buttons", "pill").Design("tables", "striped").Design("mobile", "bottom"),
	}
	for name, theme := range themes {
		options := themeOptions{custom: theme}
		assertJSON(t, "Theme "+name, options.schema(false), caseOf(t, cases, name)["json"])
	}
}

// TestTranslationBundlesMatchPHP compares alfakit.translations with PHP's
// getFrontendTranslations() for English and Arabic.
func TestTranslationBundlesMatchPHP(t *testing.T) {
	cases := loadCases(t, "panel/translations.json")
	assertJSON(t, "en bundle", NewTranslator("en").Group("ui"), caseOf(t, cases, "bundle-en")["json"])
	// The fixtures were generated without the translation packs, so PHP's Arabic bundle is
	// English there: compare the keys, and check the lines are Arabic.
	want := caseOf(t, cases, "bundle-ar")["json"].(map[string]any)
	arabic := NewTranslator("ar").Group("ui")
	for key := range want {
		if _, ok := arabic[key]; !ok {
			t.Errorf("the Arabic bundle has no %q", key)
		}
	}
	if len(arabic) != len(want) || arabic["search"] == want["search"] {
		t.Errorf("the Arabic bundle has %d lines (PHP %d), search %q", len(arabic), len(want), arabic["search"])
	}
}

// TestEveryLanguageHasTheEnglishKeys checks the shipped bundles: every language has every
// group English has (lines may fall back to English one by one).
func TestEveryLanguageHasTheEnglishKeys(t *testing.T) {
	english := bundleOf("en")
	for _, code := range ShippedLocales() {
		for group := range english {
			if _, ok := bundleOf(code)[group]; !ok {
				t.Errorf("%s has no %q group", code, group)
			}
		}
	}
	if len(ShippedLocales()) != 13 {
		entries, _ := os.ReadDir(filepath.Join("lang"))
		t.Errorf("expected 13 languages, found %v", entries)
	}
}

func TestTranslator(t *testing.T) {
	en, ar := NewTranslator("en"), NewTranslator("ar")
	checks := map[string][2]string{
		"auth.login.title": {en.T("auth.login.title"), "Sign in"},
		"create title":     {en.T("panel.resources.create.title", "label", "post"), "Create post"},
		"missing":          {en.T("nope.missing"), "nope.missing"},
		"arabic falls back line by line to English": {NewTranslator("xx").T("auth.login.title"), "Sign in"},
		"choice one":  {en.Choice("panel.dashboard.customize.span", 1), "1 column"},
		"choice many": {en.Choice("panel.dashboard.customize.span", 2), "2 columns"},
	}
	for name, check := range checks {
		if check[0] != check[1] {
			t.Errorf("%s: %q, want %q", name, check[0], check[1])
		}
	}
	if ar.T("auth.login.title") == "Sign in" {
		t.Error("Arabic is not translated")
	}
	if NewLocale("ar").Direction() != "rtl" || NewLocale("ar").LabelText() != "العربية" || NormalizeLocale("pt-br") != "pt_BR" {
		t.Error("locale data")
	}
	l := localization{locales: []Locale{NewLocale("en"), NewLocale("ar")}, detectBrowserLocale: true}
	if l.resolve(localeCandidates{AcceptLanguage: "ar-BH,ar;q=0.9,en;q=0.8"}).Code() != "ar" {
		t.Error("Accept-Language")
	}
	if l.resolve(localeCandidates{Picked: "xx", AcceptLanguage: "fr"}).Code() != "en" {
		t.Error("fallback")
	}
}

// fxPagesPanel is the FxPages panel's authentication options, as far as its pages show them.
func fxPagesPanel() *Panel {
	return NewPanel[fxUser]("admin").BrandName("Fixture").Login().Registration(fxRegister).PasswordReset().EmailVerification().Profile(fxProfile)
}

// pageProp is a pages fixture case's `page` prop without its token.
func pageProp(t *testing.T, file, name string) map[string]any {
	t.Helper()
	props := caseProps(t, caseOf(t, loadCases(t, "pages/"+file), name))
	return without(props["page"].(map[string]any), "token")
}

func TestAuthPagesMatchPHP(t *testing.T) {
	en := NewTranslator("en")
	p := fxPagesPanel()
	checks := []struct {
		file, name string
		got        Map
	}{
		{"Login.json", "guest login page", p.LoginPage(en)},
		{"Login.json", "login after an intended URL was stored", p.LoginPage(en)},
		{"Login.json", "login with revealable passwords off and custom slug", fxPagesPanel().RevealablePasswords(false).LoginRouteSlug("sign-in").LoginPage(en)},
		{"Register.json", "guest registration page", p.RegisterPage(en)},
		{"RequestPasswordReset.json", "guest request password reset page", p.RequestPasswordResetPage(en)},
		{"ResetPassword.json", "guest reset password page with token and email", p.ResetPasswordPage(en, "abc123", "ada@example.com")},
		{"ResetPassword.json", "guest reset password page without query", p.ResetPasswordPage(en, "", "")},
		{"EditProfile.json", "profile page", p.ProfilePage(en, ada())},
		{"EmailVerificationPrompt.json", "unverified user: prompt", p.EmailVerificationPage(en, ada())},
	}
	for _, check := range checks {
		assertJSONDiff(t, check.file+" "+check.name, check.got, pageProp(t, check.file, check.name))
	}
}

// TestAuthPageSharedPropsMatchPHP compares the alfakit prop of a guest on the sign-in page
// and of a user on the profile page (groups, sort, a page badge, the user menu with the
// profile link, global search and the command palette) with the FxPages panel's.
func TestAuthPageSharedPropsMatchPHP(t *testing.T) {
	english := NewTranslator("en")
	visit := func(user *PanelUser, path string) Visit {
		return Visit{User: user, Locale: NewLocale("en"), Path: path, CSRF: "<csrf>", AppName: "Laravel", Translator: &english}
	}
	strip := func(m Map) Map { m["translations"] = "<translations>"; return m }

	login := caseProps(t, caseOf(t, loadCases(t, "pages/Login.json"), "guest login page"))
	assertJSONDiff(t, "guest alfakit", strip(fxPagesPanel().Shared(visit(nil, "/admin/login"))), login["alfakit"])

	user := ada()
	// The Settings cluster is a navigation item here: clusters are not ported.
	panel := fxPagesPanel().NavigationGroups("Content", "Settings").
		NavigationItems(NewNavigationItem("Settings").Icon("settings").URL("/admin/settings").Sort(9)).Page(
		fxPage{slug: "reports", title: "Reports", icon: "chart-bar", group: "Content", sort: 3, badge: 4},
	).Resource(
		fxResource{slug: "posts", label: "post", icon: "file-text", group: "Content", title: "title", searchable: []string{"title"}},
		fxResource{slug: "categories", label: "category", icon: "folder", group: "Content", title: "name"},
		fxResource{slug: "tag-settings", label: "tag", navLabel: "Tag settings", group: "Settings"},
	)
	profile := caseProps(t, caseOf(t, loadCases(t, "pages/EditProfile.json"), "profile page"))
	assertJSONDiff(t, "profile alfakit", strip(panel.Shared(visit(&user, "/admin/profile"))), profile["alfakit"])
}

func TestDashboardAndCustomPageMatchPHP(t *testing.T) {
	want := pageProp(t, "Dashboard.json", "default dashboard without widgets")
	s := NewScope("admin", ada())
	d := NewDashboard()
	assertJSON(t, "dashboard", Map{"class": pageDashboard, "layout": "app", "title": d.titleFor(s), "heading": d.titleFor(s), "content": []Map{}}, want)
}

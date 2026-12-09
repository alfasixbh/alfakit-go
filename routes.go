package alfakit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// pageComponent is the Inertia component every panel page renders (@alfakit/react's
// `createAlfakit()` registers it).
const pageComponent = "Alfakit/Page"

// intendedKey is the session key auth.RedirectIntended reads: the page a guest wanted.
const intendedKey = "url.intended"

// Routes registers the panel's pages and internal endpoints with the panel's own Inertia
// middleware in place of the application's: the panel's root view, and only the shared
// props the renderers read.
//
//	func Web(route *routing.Router, cfg *config.Config) {
//		admin.Panel.Routes(route)
//	}
//
// Guests reach the authentication pages, the action endpoint (it authorises from the
// page's context token: guests may only run the authentication pages' actions), the
// language switch and logout. Everything else sends guests to the panel's sign-in page.
//
// Routes panics with [Panel.Validate]'s error when the panel's resources and pages collide
// (two resources with one slug, a custom page on a resource's URL, a nested resource on its
// parent's edit page), rather than letting one silently shadow the other.
func (p *Panel) Routes(route *routing.Router) {
	if err := p.Validate(); err != nil {
		panic(err)
	}
	p.registerRoutes(route)
}

// Validate checks that the panel's resources and pages can all be reached: resource slugs
// are unique (pages, tokens and nested resources find a resource by its slug), a nested
// resource's parent is a resource of the panel, and no two routes answer the same URL.
func (p *Panel) Validate() error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("alfakit: panel [%s]: "+format, append([]any{p.id}, args...)...)
	}
	owners := map[string]Resource{}
	for _, resource := range p.resources {
		slug := resource.Slug()
		if other, taken := owners[slug]; taken {
			return fail("resources %s and %s share the slug %q; give one of them another Slug()", describeResource(other), describeResource(resource), slug)
		}
		owners[slug] = resource
	}
	for _, resource := range p.resources {
		if nesting, ok := resource.(NestedResource); ok {
			parent := nesting.Parent().Resource
			if owner, ok := owners[parent]; !ok || isNested(owner) {
				return fail("the nested resource %s needs the parent resource %q, which the panel does not have (or which is nested itself)", describeResource(resource), parent)
			}
		}
	}
	scratch := routing.New()
	p.registerRoutes(scratch)
	if _, err := scratch.Handler(); err != nil {
		return fail("its routes collide (a custom page, a nested resource or a resource on another's URL): %w", err)
	}
	return nil
}

// describeResource names a resource in an error: its type and slug.
func describeResource(resource Resource) string {
	return fmt.Sprintf("%T (%s)", resource, resource.Slug())
}

// registerRoutes registers the panel's routes on route.
func (p *Panel) registerRoutes(route *routing.Router) {
	panel := route.Without(inertia.Middleware{}).Middleware(panelInertia{panel: p})

	panel.Group(func(route *routing.Router) {
		route.Post(p.URL("logout"), p.logout)
		route.Post(p.URL("_alfakit/actions"), p.action)
		route.Post(p.URL("_alfakit/locale"), p.switchLocale)
		p.authRoutes(route)
	})

	panel.Middleware(panelAuth{panel: p}).Group(func(route *routing.Router) {
		route.Get(p.URL(""), p.dashboardPage)
		route.Get(p.URL("_alfakit/actions/modal"), p.modal)
		route.Post(p.URL("_alfakit/actions/modal"), p.modal)
		route.Get(p.URL("_alfakit/actions/download/{download}"), p.download)
		route.Get(p.URL("_alfakit/notifications"), p.notificationsIndex)
		route.Post(p.URL("_alfakit/notifications/read-all"), p.notificationsReadAll)
		route.Post(p.URL("_alfakit/notifications/{notification}/read"), p.notificationRead)
		route.Delete(p.URL("_alfakit/notifications"), p.notificationsDestroyAll)
		route.Get(p.URL("_alfakit/global-search"), p.globalSearchEndpoint)
		route.Get(p.URL("_alfakit/command-palette"), p.commandPaletteEndpoint)
		route.Post(p.URL("_alfakit/schema/validate"), p.validateStep)
		route.Post(p.URL("_alfakit/table/cell"), p.tableCell)
		route.Post(p.URL("_alfakit/table/reorder"), p.tableReorder)
		route.Post(p.URL("_alfakit/table/columns"), p.tableColumns)
		route.Post(p.URL("_alfakit/schema/refresh"), p.refresh)
		route.Get(p.URL("_alfakit/schema/options"), p.schemaOptions)
		route.Post(p.URL("_alfakit/uploads"), p.storeUpload)
		route.Delete(p.URL("_alfakit/uploads"), p.destroyUpload)
		for _, page := range p.pages {
			route.Get(p.URL(page.Slug()), func(r *web.Request) *web.Response { return p.customPage(r, page) })
		}
		// Each resource's routes start with its slug, so they never clash with the panel's
		// own pages (`password-reset/reset/{token}`).
		for _, resource := range p.resources {
			slug := resource.Slug()
			if nesting, ok := resource.(NestedResource); ok {
				// Nested resources live under their parent's records: `/posts/{record}/comments`,
				// `…/create`, `…/{childRecord}/edit`.
				parent := nesting.Parent().Resource
				bind := func(handler web.Handler) web.Handler {
					return func(r *web.Request) *web.Response {
						r.SetPathValue("resource", parent)
						r.SetPathValue("child", slug)
						return handler(r)
					}
				}
				base := parent + "/{record}/" + slug
				route.Get(p.URL(base), bind(p.nestedList))
				route.Get(p.URL(base+"/create"), bind(p.nestedCreate))
				route.Get(p.URL(base+"/{childRecord}/edit"), bind(p.nestedEdit))
				continue
			}
			bind := func(handler web.Handler) web.Handler {
				return func(r *web.Request) *web.Response {
					r.SetPathValue("resource", slug)
					return handler(r)
				}
			}
			route.Get(p.URL(slug), bind(p.list))
			route.Get(p.URL(slug+"/create"), bind(p.create))
			route.Get(p.URL(slug+"/{record}"), bind(p.view))
			route.Get(p.URL(slug+"/{record}/edit"), bind(p.edit))
		}
	})
}

// panelInertia is the panel's Inertia middleware. It is its own type so `Without` can drop
// the application's inertia.Middleware (matched by type) and keep this one.
type panelInertia struct {
	panel *Panel
}

// Handle runs Inertia with the panel's root view, error page and shared props, and names
// the request's language in Content-Language. The root view gets the language as `.Data.lang`
// and its direction as `.Data.dir`: `<html lang="{{or .Data.lang "en"}}" dir="{{or .Data.dir "ltr"}}">`.
func (m panelInertia) Handle(r *web.Request, next web.Next) *web.Response {
	locale := m.panel.localeOf(r, m.panel.users.current(r))
	res := inertia.Middleware{
		RootView:  m.panel.rootView,
		ErrorPage: m.panel.errorPage,
		Share:     m.panel.share,
	}.Handle(r, func(r *web.Request) *web.Response {
		inertia.ViewData(r, "lang", locale.Tag())
		inertia.ViewData(r, "dir", locale.Direction())
		return next(r)
	})
	return res.WithHeader("Content-Language", locale.Tag())
}

// visit is what the shared props of a request are built for.
func (p *Panel) visit(r *web.Request) Visit {
	user := p.users.current(r)
	v := Visit{User: user, Locale: p.localeOf(r, user), Path: r.URL.Path, Request: r}
	if cfg := config.From(r); cfg != nil {
		v.AppName, v.Debug = cfg.App.Name, cfg.App.Debug
	}
	if r.HasSession() {
		v.CSRF = r.Session().Token()
	}
	return v
}

// localeOf picks the request's language (PHP LocaleResolver): ResolveLocaleUsing, the
// switcher's pick, the user's preference, the cookie, then Accept-Language.
func (p *Panel) localeOf(r *web.Request, user *PanelUser) Locale {
	if p.resolveLocale != nil {
		var codes []string
		for _, locale := range p.localization.all() {
			codes = append(codes, locale.Code())
		}
		if locale, ok := p.localization.match(p.resolveLocale(r, codes)); ok {
			return locale
		}
	}
	candidates := localeCandidates{Cookie: r.CookieValue(LocaleCookie), AcceptLanguage: r.Header.Get("Accept-Language")}
	if r.HasSession() {
		candidates.Picked, _ = r.Session().Get(LocaleSessionKey).(string)
	}
	if user != nil {
		candidates.UserPreference = user.PreferredLocale
	}
	return p.localization.resolve(candidates)
}

// share is what every panel page carries besides its own `page` prop (PHP shares the same
// three, and Inertia adds `errors`).
func (p *Panel) share(r *web.Request) (inertia.Props, error) {
	shared := p.Shared(p.visit(r))
	if p.onceProps {
		for _, key := range []string{"translations", "navigation", "endpoints", "localization", "commandPalette", "theme"} {
			if value, ok := shared[key]; ok {
				shared[key] = inertia.Once(value).As("alfakit." + key + ":" + hashOf(value))
			}
		}
	}
	if v := p.visit(r); p.databaseNotifications && v.User != nil {
		bell, err := p.notificationsBell(r, *v.User)
		if err != nil {
			return nil, err
		}
		shared["databaseNotifications"] = bell
	}
	return inertia.Props{
		"alfakit":            shared,
		"alfakitAppearance":  p.Appearance(r.CookieValue("alfakit_appearance")),
		"alfakitSidebarOpen": SidebarOpen(r.CookieValue("alfakit_sidebar_state")),
	}, nil
}

// hashOf keys a once prop by its content, so it is sent again as soon as it changes (another
// language, other permissions). PHP uses xxh3 of the JSON; the key is opaque to clients.
func hashOf(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return "0"
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// panelAuth lets only signed-in users in: a guest is sent to the panel's sign-in page (a
// GET is remembered for after signing in), a JSON request gets a 401 and a panel without a
// sign-in page a 403. With email verification on, unverified users are sent to the prompt.
type panelAuth struct {
	panel *Panel
}

// Handle refuses guests.
func (m panelAuth) Handle(r *web.Request, next web.Next) *web.Response {
	p := m.panel
	if !auth.Check(r) {
		if r.Header.Get("X-Inertia") == "" && r.ExpectsJSON() {
			return web.Abort(http.StatusUnauthorized)
		}
		login := p.login()
		if login == "" {
			return web.Abort(http.StatusForbidden)
		}
		if r.Method == http.MethodGet && r.HasSession() {
			r.Session().Put(intendedKey, r.FullURL())
		}
		return web.Redirect(login)
	}
	if p.auth.emailVerification != nil && !p.users.emailVerified(r) && !strings.HasPrefix(r.URL.Path, p.URL("email-verification")) {
		if r.ExpectsJSON() && r.Header.Get("X-Inertia") == "" {
			return web.Abort(http.StatusForbidden)
		}
		if r.Method == http.MethodGet && r.HasSession() {
			r.Session().Put(intendedKey, r.FullURL())
		}
		return web.Redirect(p.URL("email-verification/prompt"))
	}
	return next(r)
}

// userKey is the signed-in user's key as the context token stores it, or "" for a guest.
func userKey(v Visit) string {
	if v.User == nil {
		return ""
	}
	return v.User.KeyString()
}

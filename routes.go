package alfakit

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// pageComponent is the Inertia component every panel page renders (@alfakit/react's
// `createAlfakit()` registers it).
const pageComponent = "Alfakit/Page"

// Routes registers the panel's pages and internal endpoints, for signed-in users, with the
// panel's own Inertia middleware in place of the application's: the panel's root view, and
// only the shared props the renderers read.
//
//	func Web(route *routing.Router, cfg *config.Config) {
//		admin.Panel.Routes(route)
//	}
func (p *Panel) Routes(route *routing.Router) {
	panel := route.
		Without(inertia.Middleware{}).
		Middleware(panelInertia{panel: p}, panelAuth{panel: p})

	panel.Group(func(route *routing.Router) {
		route.Get(p.URL(""), p.dashboard)
		route.Post(p.URL("logout"), p.logout)
		route.Post(p.URL("_alfakit/actions"), p.action)
		route.Get(p.URL("_alfakit/actions/modal"), p.modal)
		route.Post(p.URL("_alfakit/actions/modal"), p.modal)
		route.Get(p.URL("_alfakit/actions/download/{download}"), p.download)
		route.Get(p.URL("_alfakit/notifications"), p.notificationsIndex)
		route.Post(p.URL("_alfakit/notifications/read-all"), p.notificationsReadAll)
		route.Post(p.URL("_alfakit/notifications/{notification}/read"), p.notificationRead)
		route.Delete(p.URL("_alfakit/notifications"), p.notificationsDestroyAll)
		route.Get(p.URL("{resource}"), p.list)
		route.Get(p.URL("{resource}/create"), p.create)
		route.Get(p.URL("{resource}/{record}/edit"), p.edit)
	})
}

// panelInertia is the panel's Inertia middleware. It is its own type so `Without` can drop
// the application's inertia.Middleware (matched by type) and keep this one.
type panelInertia struct {
	panel *Panel
}

// Handle runs Inertia with the panel's root view, error page and shared props.
func (m panelInertia) Handle(r *web.Request, next web.Next) *web.Response {
	return inertia.Middleware{
		RootView:  m.panel.rootView,
		ErrorPage: m.panel.errorPage,
		Share:     m.panel.share,
	}.Handle(r, next)
}

// share is what every panel page carries besides its own `page` prop (PHP shares the same
// three, and Inertia adds `errors`).
func (p *Panel) share(r *web.Request) (inertia.Props, error) {
	user, ok := p.user(r)
	if !ok {
		return inertia.Props{}, nil
	}
	shared, err := p.shared(r, user)
	if err != nil {
		return nil, err
	}
	return inertia.Props{
		"alfakit":            shared,
		"alfakitAppearance":  "system",
		"alfakitSidebarOpen": nil,
	}, nil
}

// panelAuth lets only signed-in users in: guests go to the panel's sign-in page (JSON
// requests get a 401).
type panelAuth struct {
	panel *Panel
}

// Handle refuses guests.
func (m panelAuth) Handle(r *web.Request, next web.Next) *web.Response {
	if auth.Check(r) {
		return next(r)
	}
	if r.ExpectsJSON() {
		return web.Abort(http.StatusUnauthorized)
	}
	return web.Redirect(m.panel.login())
}

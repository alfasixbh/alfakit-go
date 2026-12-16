package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/admin"
	"app/demo"
	"app/handlers/welcome"
)

func Web(route *routing.Router, cfg *config.Config) {
	if demo.Enabled() {
		admin.UseDemoMode()
		route.Get("/", func(*web.Request) *web.Response { return web.Redirect("/admin") })
	} else {
		route.Get("/", welcome.Show)
	}

	admin.Panel.Routes(route)
	admin.Team.Routes(route)
	admin.ReportsPanel.Routes(route)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

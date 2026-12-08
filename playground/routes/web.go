package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/admin"
	"app/handlers/sessions"
	"app/handlers/welcome"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show)

	route.Get("/admin/login", sessions.Create).Name("login")
	route.Post("/admin/login", sessions.Store)

	admin.Panel.Routes(route)
	admin.Team.Routes(route)
	admin.Reports.Routes(route)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

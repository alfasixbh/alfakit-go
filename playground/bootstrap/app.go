package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/demo"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Configure: configure,
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// TRUSTED_PROXIES lists the reverse proxies (Nginx on the same host: 127.0.0.1)
			// whose X-Forwarded-For and X-Forwarded-Proto the app believes.
			if len(proxies) > 0 {
				m.Proxies = proxies
			}
			// The public demo's maintenance page (during demo:reset), body caps and write
			// throttle; they do nothing unless ALFAKIT_DEMO=true.
			m.Global.Prepend(demo.Maintenance{}, demo.Limits{})

			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				RootView:  resources.RootView,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		// DATABASE_URL picks one: sqlite:, mysql://, mariadb:// or postgres://.
		Drivers:    []db.Driver{sqlite.Driver, mysql.Driver, postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}, nil
}

// proxies are TRUSTED_PROXIES, read in configure, which runs before the middleware is built.
var proxies []string

func configure(cfg *config.Config, env *config.Env) {
	demo.Configure(cfg, env)
	proxies = env.List("TRUSTED_PROXIES")
}

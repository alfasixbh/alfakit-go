package feature_test

import (
	"net/url"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/tests"
)

// TestTwoInertiaLayersKeepErrors records how Laravel Go behaves when a route group adds a
// second inertia.Middleware inside the application's (what Laravel Rust's panel routes do,
// where the outer layer takes the error bags first). In Laravel Go the inner layer's state
// replaces the outer one's in the request context and both read the errors from the
// session without consuming them, so the errors reach the next page. AlfaKit still drops
// the application's layer with Without (one layer, the panel's), and
// TestFormErrorsReachTheNextPage covers that path.
func TestTwoInertiaLayersKeepErrors(t *testing.T) {
	client := tests.New(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		app := options.Routes.Web
		options.Routes.Web = func(route *routing.Router, cfg *config.Config) {
			route.Middleware(inertia.Middleware{RootView: "app", Share: func(*web.Request) (inertia.Props, error) {
				return inertia.Props{"layer": "inner"}, nil
			}}).Group(func(route *routing.Router) {
				route.Post("/layers/form", func(*web.Request) *web.Response {
					var invalid validation.Errors
					invalid.Add("title", "The title field is required.")
					return web.InvalidErrors(invalid)
				})
				route.Get("/layers/form", func(*web.Request) *web.Response {
					return inertia.Render("Welcome", inertia.Props{"laravelVersion": "test"})
				})
			})
			app(route, cfg)
		}
	}))

	client.From("/layers/form").WithoutRedirects().Post("/layers/form", url.Values{}).AssertRedirect("/layers/form")
	client.Get("/layers/form").AssertOK().
		AssertProp("errors.title", "The title field is required.").
		AssertProp("layer", "inner").
		AssertPropMissing("name") // the application's shared props are the outer layer's
}

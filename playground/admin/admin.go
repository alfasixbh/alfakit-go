// Package admin holds the application's panels, built with AlfaKit for Laravel Go.
package admin

import (
	alfakit "github.com/alfasixbh/alfakit-go"

	"app/models"
)

// Panel is the /admin panel.
var Panel = alfakit.NewPanel[models.User]("admin").
	Brand("AlfaKit Go").
	LoginURL("/admin/login").
	ErrorPage("Error").
	Dashboard(Dashboard()).
	Resource(Posts{}, Comments{})

// Team is a second panel at /team: the same posts, read-only, to show that panels keep
// their own routes, tokens and navigation.
var Team = alfakit.NewPanel[models.User]("team").
	Brand("Team").
	LoginURL("/admin/login").
	ErrorPage("Error").
	Resource(ReadOnlyPosts{})

// Reports is a third panel at /reports: a dashboard whose filters open in a slide-over and
// are kept in the URL (`?filters[status]=draft`), so a filtered view can be shared.
var Reports = alfakit.NewPanel[models.User]("reports").
	Brand("Reports").
	LoginURL("/admin/login").
	ErrorPage("Error").
	Dashboard(alfakit.NewDashboard().Title("Reports").
		Widgets(postStats().Lazy(false)).
		FiltersAction(statusFilter).
		PersistsFiltersInSession(false)).
	Resource(ReadOnlyPosts{})

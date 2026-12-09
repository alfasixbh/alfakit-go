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
	DatabaseNotifications().
	Resource(Posts{})

// Team is a second panel at /team: the same posts, read-only, to show that panels keep
// their own routes, tokens and navigation.
var Team = alfakit.NewPanel[models.User]("team").
	Brand("Team").
	LoginURL("/admin/login").
	ErrorPage("Error").
	Resource(ReadOnlyPosts{})

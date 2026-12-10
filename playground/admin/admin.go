// Package admin holds the application's panels, built with AlfaKit for Laravel Go: /admin
// (posts, English and Arabic, every authentication page, a custom page) and /team (a second
// panel with its own theme, navigation, tokens and sign-in page).
package admin

import (
	"context"

	alfakit "github.com/alfasixbh/alfakit-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
	"app/resources"
)

// Panel is the /admin panel.
var Panel = alfakit.NewPanel[models.User]("admin").
	Brand("AlfaKit Go").
	RootView(resources.RootView).
	ErrorPage("Error").
	Login().
	Registration(register).
	PasswordReset().
	EmailVerification().
	Profile(updateProfile).
	Locales("en", "ar").
	Translations(alfakit.MustLoadTranslations(resources.Lang, "lang")).
	NavigationGroups("Content").
	UserMenuItems(alfakit.NewMenuItem("Team panel").Icon("users").URL("/team")).
	Page(Reports{}).
	Dashboard(Dashboard()).
	DatabaseNotifications().
	Resource(Posts{}, Drafts{}, Comments{}, Articles{}, Showcase{})

// Team is a second panel at /team: the same posts, read-only, with its own theme and
// sign-in page, to show that panels keep their own routes, tokens and navigation.
var Team = alfakit.NewPanel[models.User]("team").
	Brand("Team").
	RootView(resources.RootView).
	Theme("alfakit").
	Colors("primary", "#0f766e").
	ErrorPage("Error").
	Login().
	Resource(ReadOnlyPosts{})

// register stores a new account from the registration page.
func register(ctx context.Context, data alfakit.Registration) (alfakit.HasPanelUser, error) {
	hashed, err := hash.Make(ctx, data.Password)
	if err != nil {
		return nil, err
	}
	user := models.User{Name: data.Name, Email: data.Email, Password: hashed}
	if err := model.Create(ctx, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

// updateProfile saves a new name and email from the profile page.
func updateProfile(ctx context.Context, user alfakit.PanelUser, data alfakit.ProfileUpdate) error {
	_, err := db.Table("users").Where("id", "=", user.Key).Update(ctx, db.Values{"name": data.Name, "email": data.Email, "updated_at": date.Now(ctx)})
	return err
}

// ReportsPanel is a third panel at /reports: a dashboard whose filters open in a slide-over and
// are kept in the URL (`?filters[status]=draft`), so a filtered view can be shared.
var ReportsPanel = alfakit.NewPanel[models.User]("reports").
	Brand("Reports").
	RootView(resources.RootView).
	Login().
	ErrorPage("Error").
	Dashboard(alfakit.NewDashboard().Title("Reports").
		Widgets(postStats().Lazy(false)).
		FiltersAction(statusFilter).
		PersistsFiltersInSession(false)).
	Resource(ReadOnlyPosts{})

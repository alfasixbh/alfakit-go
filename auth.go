package alfakit

import (
	"context"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// Authentication pages as AlfaKit pages (`Alfakit/Page` with the `auth` layout), so an
// application needs no sign-in page of its own: login, registration, password reset, email
// verification and the profile page, as in PHP's `Auth\Pages`. Their forms post to the
// panel's action endpoint with a guest context token, like every other AlfaKit form.
//
//	alfakit.NewPanel[models.User]("admin").
//		Login().
//		Registration(func(ctx context.Context, data alfakit.Registration) (alfakit.HasPanelUser, error) { … }).
//		PasswordReset().
//		EmailVerification().
//		Profile(func(ctx context.Context, user alfakit.PanelUser, data alfakit.ProfileUpdate) error { … })
//
// Multi-factor authentication is not ported: Laravel Go has no one-time code support yet.

// Registration is a new account's data from the registration form, validated.
type Registration struct {
	Name  string
	Email string
	// Password is the plain password: hash it (hash.Make) before storing the user.
	Password string
}

// ProfileUpdate is a user's new name and email from the profile form, validated. A new
// password is saved by the panel (auth.UpdatePassword).
type ProfileUpdate struct {
	Name  string
	Email string
}

// SendLink sends a password reset or email verification link to a user.
type SendLink func(ctx context.Context, user PanelUser, link string) error

// authOptions are the panel's authentication pages.
type authOptions struct {
	login               bool
	loginSlug           string
	registration        func(ctx context.Context, data Registration) (HasPanelUser, error)
	passwordReset       SendLink
	passwordResetRoute  string
	emailVerification   SendLink
	verificationRoute   string
	profile             func(ctx context.Context, user PanelUser, data ProfileUpdate) error
	revealablePasswords bool
}

func newAuthOptions() authOptions {
	return authOptions{loginSlug: "login", revealablePasswords: true, passwordResetRoute: "password.reset", verificationRoute: "verification.verify"}
}

// userFuncs are Laravel Go's typed authentication calls for the panel's user model,
// captured by NewPanel (Go methods cannot take type parameters, so the panel keeps them).
type userFuncs struct {
	current       func(r *web.Request) *PanelUser
	validate      func(r *web.Request, email, password string) (HasPanelUser, error)
	login         func(r *web.Request, user HasPanelUser, remember bool) error
	resetPassword func(r *web.Request, email, token, password string) error
	sendReset     func(r *web.Request, email string, send SendLink) error
	sendVerify    func(r *web.Request, route string, send SendLink) error
	verifyEmail   func(r *web.Request) error
	emailVerified func(r *web.Request) bool
	reverify      func(r *web.Request, route string, send SendLink) error
	uniqueEmail   func(r *web.Request, ignoreCurrent bool) validation.Rule
}

func userFuncsFor[U auth.Authenticatable, P interface {
	*U
	HasPanelUser
}]() userFuncs {
	panelUser := func(user *U) PanelUser { return P(user).PanelUser() }
	return userFuncs{
		current: func(r *web.Request) *PanelUser {
			user := r.User[U]()
			if user == nil {
				return nil
			}
			found := panelUser(user)
			return &found
		},
		validate: func(r *web.Request, email, password string) (HasPanelUser, error) {
			user, err := auth.Validate[U](r, email, password)
			if err != nil || user == nil {
				return nil, err
			}
			return P(user), nil
		},
		login: func(r *web.Request, user HasPanelUser, remember bool) error {
			typed, ok := user.(P)
			if !ok {
				return fmt.Errorf("alfakit: the panel's users are %T, not %T", P(nil), user)
			}
			return auth.Login[U](r, (*U)(typed), remember)
		},
		resetPassword: func(r *web.Request, email, token, password string) error {
			_, err := auth.ResetPassword[U](r, email, token, password)
			return err
		},
		sendReset: func(r *web.Request, email string, send SendLink) error {
			return auth.SendResetLinkWith(r, email, func(ctx context.Context, user *U, link string) error {
				return send(ctx, panelUser(user), link)
			})
		},
		sendVerify: func(r *web.Request, route string, send SendLink) error {
			user := r.User[U]()
			if user == nil {
				return auth.ErrUnauthenticated
			}
			return sendVerification(r, user, panelUser(user), route, send)
		},
		verifyEmail: func(r *web.Request) error {
			user := r.User[U]()
			if user == nil {
				return auth.ErrUnauthenticated
			}
			verifiable, err := mustVerifyEmail(user)
			if err != nil {
				return err
			}
			if err := checkVerificationLink(r, verifiable.AuthIdentifier(), verifiable.EmailForVerification()); err != nil {
				return err
			}
			if verifiable.HasVerifiedEmail() {
				return nil
			}
			return model.Update(r.Context(), user, db.Values{"email_verified_at": date.Now(r.Context())})
		},
		// reverify reloads the signed-in user after the application's profile update wrote
		// it (r.User is a copy loaded before the update, with the old email), clears
		// email_verified_at and sends the link to the new address, as PHP's EditProfile does
		// for a MustVerifyEmail user whose email changed. A user type without
		// auth.MustVerifyEmail is left alone, as PHP's. A failed send is reported: the user
		// is unverified by then, and the prompt resends.
		reverify: func(r *web.Request, route string, send SendLink) error {
			user := r.User[U]()
			if user == nil {
				return auth.ErrUnauthenticated
			}
			if err := model.Refresh(r.Context(), user); err != nil {
				return err
			}
			if _, err := mustVerifyEmail(user); err != nil {
				return nil
			}
			if err := model.Update(r.Context(), user, db.Values{"email_verified_at": nil}); err != nil {
				return err
			}
			if err := sendVerification(r, user, panelUser(user), route, send); err != nil {
				r.Report(err)
			}
			return nil
		},
		emailVerified: func(r *web.Request) bool {
			user := r.User[U]()
			if user == nil {
				return true
			}
			verifiable, err := mustVerifyEmail(user)
			return err != nil || verifiable.HasVerifiedEmail()
		},
		uniqueEmail: func(r *web.Request, ignoreCurrent bool) validation.Rule {
			unique := model.Unique[U]("email")
			if user := r.User[U](); ignoreCurrent && user != nil {
				return unique.Ignore(user)
			}
			return unique
		},
	}
}

// mustVerifyEmail is the user as Laravel Go's email verification reads it: the user type must
// implement auth.MustVerifyEmail (HasVerifiedEmail and EmailForVerification, value receivers)
// for a panel with EmailVerification.
func mustVerifyEmail[U any](user *U) (auth.MustVerifyEmail, error) {
	verifiable, ok := any(*user).(auth.MustVerifyEmail)
	if !ok {
		return nil, fmt.Errorf("alfakit: email verification needs %T to implement auth.MustVerifyEmail (HasVerifiedEmail and EmailForVerification)", *user)
	}
	return verifiable, nil
}

// sendVerification sends a user who has not verified their email the verification link.
func sendVerification[U any](r *web.Request, user *U, to PanelUser, route string, send SendLink) error {
	verifiable, err := mustVerifyEmail(user)
	if err != nil || verifiable.HasVerifiedEmail() {
		return err
	}
	link, err := urls.TemporarySignedRoute(r, route, verificationLifetime, "id", verifiable.AuthIdentifier(), "hash", emailHash(verifiable.EmailForVerification()))
	if err != nil {
		return err
	}
	return send(r.Context(), to, link)
}

// verificationLifetime is how long a verification link works, as Laravel Go's own links.
const verificationLifetime = time.Hour

// emailHash is the {hash} of a verification link: the SHA-1 of the email address, as
// Laravel Go's links have it.
func emailHash(email string) string {
	sum := sha1.Sum([]byte(email))
	return hex.EncodeToString(sum[:])
}

// checkVerificationLink checks a verification link's signature and that its {id} and {hash}
// are the signed-in user's, as Laravel Go's auth.VerifyEmail does.
func checkVerificationLink(r *web.Request, id, email string) error {
	switch err := urls.Verify(r, r.URL); {
	case errors.Is(err, urls.ErrExpired):
		return &web.Error{Status: http.StatusForbidden, Message: "This link has expired.", Err: err}
	case errors.Is(err, urls.ErrInvalidSignature):
		return &web.Error{Status: http.StatusForbidden, Message: "Invalid signature.", Err: err}
	case err != nil:
		return err
	}
	matches := func(name, expected string) int {
		return subtle.ConstantTimeCompare([]byte(r.PathValue(name)), []byte(expected))
	}
	if matches("id", id)&matches("hash", emailHash(email)) != 1 {
		return auth.ErrInvalidVerificationLink
	}
	return nil
}

// Login serves the panel's own sign-in page at `/{panel}/login` (an AlfaKit page).
func (p *Panel) Login() *Panel {
	p.auth.login = true
	p.loginURL = ""
	return p
}

// LoginRouteSlug is the sign-in page's URL segment (`sign-in`).
func (p *Panel) LoginRouteSlug(slug string) *Panel {
	p.auth.loginSlug = strings.Trim(slug, "/")
	return p
}

// LoginURL is where guests sign in, for an application with a sign-in page of its own.
func (p *Panel) LoginURL(url string) *Panel {
	p.loginURL = url
	p.auth.login = false
	return p
}

// Registration serves a registration page at `/{panel}/register`: create stores the new
// user (hash the password) and returns it, and the panel signs them in. The email must be
// unique among the users.
func (p *Panel) Registration(create func(ctx context.Context, data Registration) (HasPanelUser, error)) *Panel {
	p.auth.registration = create
	return p
}

// PasswordReset serves "Forgot your password?" pages at `/{panel}/password-reset/request`
// and `/reset`, with Laravel Go's password broker; the link email (auth.ResetPasswordEmail)
// is queued to the user.
//
// Laravel Go builds reset links from the route named `password.reset`, which the panel
// registers (`/{panel}/password-reset/reset/{token}`). Route names are global: a second
// panel with password reset names its route otherwise with PasswordResetRouteName.
func (p *Panel) PasswordReset() *Panel {
	return p.PasswordResetUsing(func(ctx context.Context, user PanelUser, link string) error {
		return mail.To(mail.Address{Name: user.Name, Email: user.Email}).Queue(ctx, auth.ResetPasswordEmail{URL: link})
	})
}

// PasswordResetUsing serves the password reset pages with a sender of your own (a mailable
// of your own, another channel).
func (p *Panel) PasswordResetUsing(send SendLink) *Panel {
	p.auth.passwordReset = send
	return p
}

// PasswordResetRouteName names the reset link's route (default `password.reset`). Only the
// route of that name gets Laravel Go's links; a second panel sends links to its own page by
// rewriting them, so any name other than `password.reset` works there.
func (p *Panel) PasswordResetRouteName(name string) *Panel {
	p.auth.passwordResetRoute = name
	return p
}

// EmailVerification asks signed-in users to verify their email before they use the panel:
// a prompt page at `/{panel}/email-verification/prompt` that resends the link, and the link's
// route `/{panel}/email-verification/verify/{id}/{hash}`, named `verification.verify` as
// Laravel Go's links need (see EmailVerificationRouteName for a second panel).
func (p *Panel) EmailVerification() *Panel {
	return p.EmailVerificationUsing(func(ctx context.Context, user PanelUser, link string) error {
		return mail.To(mail.Address{Name: user.Name, Email: user.Email}).Queue(ctx, auth.VerificationEmail{URL: link})
	})
}

// EmailVerificationUsing asks for verified emails with a sender of your own.
func (p *Panel) EmailVerificationUsing(send SendLink) *Panel {
	p.auth.emailVerification = send
	return p
}

// EmailVerificationRouteName names the verification link's route (default
// `verification.verify`).
func (p *Panel) EmailVerificationRouteName(name string) *Panel {
	p.auth.verificationRoute = name
	return p
}

// Profile serves a profile page at `/{panel}/profile` (name, email, password): update stores
// the new name and email; a new password is saved with auth.UpdatePassword. With
// EmailVerification, a new email must be verified again: after update, the panel clears the
// user's `email_verified_at` and sends the verification link to the new address.
func (p *Panel) Profile(update func(ctx context.Context, user PanelUser, data ProfileUpdate) error) *Panel {
	p.auth.profile = update
	return p
}

// RevealablePasswords gives password fields a show/hide button (default).
func (p *Panel) RevealablePasswords(condition bool) *Panel {
	p.auth.revealablePasswords = condition
	return p
}

// login is where guests sign in: the panel's own page, the application's, or "".
func (p *Panel) login() string {
	switch {
	case p.loginURL != "":
		return p.loginURL
	case p.auth.login:
		return p.URL(p.auth.loginSlug)
	}
	return ""
}

func (p *Panel) registrationURL() string {
	if p.auth.registration == nil {
		return ""
	}
	return p.URL("register")
}

func (p *Panel) passwordResetURL() string {
	if p.auth.passwordReset == nil {
		return ""
	}
	return p.URL("password-reset/request")
}

// The context token's `page` of each auth page (PHP's page classes, which the pages send
// as their `class`).
const (
	pageLogin                = `AlfaSix\Alfakit\Auth\Pages\Login`
	pageRegister             = `AlfaSix\Alfakit\Auth\Pages\Register`
	pageRequestPasswordReset = `AlfaSix\Alfakit\Auth\Pages\RequestPasswordReset`
	pageResetPassword        = `AlfaSix\Alfakit\Auth\Pages\ResetPassword`
	pageEmailVerification    = `AlfaSix\Alfakit\Auth\Pages\EmailVerificationPrompt`
	pageProfile              = `AlfaSix\Alfakit\Auth\Pages\EditProfile`
	pageDashboard            = `AlfaSix\Alfakit\Pages\Dashboard`
)

// isGuestPage reports whether a token's page is a guest auth page: its actions are the only
// ones a guest may run.
func isGuestPage(page string) bool {
	switch page {
	case pageLogin, pageRegister, pageRequestPasswordReset, pageResetPassword:
		return true
	}
	return false
}

func authInput(key, label, inputType string) Map {
	return Map{"type": "TextInput", "key": key, "label": label, "inputType": inputType, "name": key, "statePath": key}
}

func (p *Panel) authPassword(key, label string) Map {
	m := authInput(key, label, "password")
	putBool(m, "revealable", p.auth.revealablePasswords)
	return m
}

func with(m Map, pairs ...any) Map {
	for i := 0; i+1 < len(pairs); i += 2 {
		m[pairs[i].(string)] = pairs[i+1]
	}
	return m
}

func authSubmit(name, label string) Map {
	return Map{"type": "Action", "name": name, "label": label, "color": "primary", "variant": "button", "hasModal": true, "hasAction": true, "extraAttributes": Map{"class": "w-full"}}
}

func authForm(components []Map, state Map, actions []Map, operation string) Map {
	return Map{"type": "Form", "key": "form", "component": "form", "components": components, "state": state, "columns": Map{"default": 1, "lg": 1}, "actions": actions, "operation": operation}
}

func authLinks(pairs ...string) Map {
	links := []Map{}
	for i := 0; i+1 < len(pairs); i += 2 {
		links = append(links, Map{"label": pairs[i], "url": pairs[i+1]})
	}
	return Map{"type": "Links", "key": "links", "links": links}
}

func authPage(class, title, heading, subheading string, content ...Map) Map {
	m := Map{"class": class, "layout": "auth", "title": title, "heading": heading, "content": content}
	putString(m, "subheading", subheading)
	return m
}

// LoginPage is the sign-in page's `page` prop (without its context token).
func (p *Panel) LoginPage(t Translator) Map {
	email := with(authInput("email", t.T("auth.login.email"), "email"),
		"autocomplete", "email", "required", true, "autofocus", true, "extraInputAttributes", Map{"tabindex": 1})
	password := p.authPassword("password", t.T("auth.login.password"))
	with(password, "autocomplete", "current-password", "required", true, "extraInputAttributes", Map{"tabindex": 2})
	if url := p.passwordResetURL(); url != "" {
		with(password, "meta", Map{"hintUrl": url}, "hint", t.T("auth.login.forgot_password"))
	}
	remember := Map{"type": "Checkbox", "key": "remember", "label": t.T("auth.login.remember"), "inline": true, "name": "remember", "statePath": "remember"}
	content := []Map{authForm(
		[]Map{email, password, remember},
		Map{"email": nil, "password": nil, "remember": false},
		[]Map{authSubmit("authenticate", t.T("auth.login.submit"))},
		"create",
	)}
	if url := p.registrationURL(); url != "" {
		content = append(content, authLinks(t.T("auth.login.register"), url))
	}
	return authPage(pageLogin, t.T("auth.login.title"), t.T("auth.login.heading"), "", content...)
}

// RegisterPage is the registration page's `page` prop (without its context token).
func (p *Panel) RegisterPage(t Translator) Map {
	components := []Map{
		with(authInput("name", t.T("auth.register.name"), "text"), "maxLength", 255, "required", true, "autofocus", true),
		with(authInput("email", t.T("auth.register.email"), "email"), "maxLength", 255, "required", true),
		with(p.authPassword("password", t.T("auth.register.password")), "required", true),
		with(p.authPassword("password_confirmation", t.T("auth.register.password_confirmation")), "required", true),
	}
	return authPage(pageRegister, t.T("auth.register.title"), t.T("auth.register.heading"), "",
		authForm(components, Map{"name": nil, "email": nil, "password": nil, "password_confirmation": nil}, []Map{authSubmit("register", t.T("auth.register.submit"))}, "create"),
		authLinks(t.T("auth.register.login"), cmpOr(p.login(), p.URL("login"))),
	)
}

// RequestPasswordResetPage is the "Forgot your password?" page's `page` prop.
func (p *Panel) RequestPasswordResetPage(t Translator) Map {
	email := with(authInput("email", t.T("auth.password_reset.request.email"), "email"), "autocomplete", "email", "required", true, "autofocus", true)
	return authPage(pageRequestPasswordReset, t.T("auth.password_reset.request.title"), t.T("auth.password_reset.request.heading"), t.T("auth.password_reset.request.description"),
		authForm([]Map{email}, Map{"email": nil}, []Map{authSubmit("request", t.T("auth.password_reset.request.submit"))}, "create"),
		authLinks(t.T("auth.password_reset.request.back"), cmpOr(p.login(), p.URL("login"))),
	)
}

// ResetPasswordPage is the new password page's `page` prop for a reset link's token and
// email ("" when the link had none).
func (p *Panel) ResetPasswordPage(t Translator, token, email string) Map {
	emailInput := with(authInput("email", t.T("auth.password_reset.reset.email"), "email"), "required", true)
	if email != "" {
		emailInput["readOnly"] = true
	}
	components := []Map{
		{"type": "Hidden", "key": "token", "name": "token", "statePath": "token"},
		emailInput,
		with(p.authPassword("password", t.T("auth.password_reset.reset.password")), "required", true, "autofocus", true),
		with(p.authPassword("password_confirmation", t.T("auth.password_reset.reset.password_confirmation")), "required", true),
	}
	state := Map{"token": nullable(token), "email": nullable(email), "password": nil, "password_confirmation": nil}
	return authPage(pageResetPassword, t.T("auth.password_reset.reset.title"), t.T("auth.password_reset.reset.heading"), "",
		authForm(components, state, []Map{authSubmit("reset", t.T("auth.password_reset.reset.submit"))}, "create"))
}

// EmailVerificationPage is the "verify your email" prompt's `page` prop for a user.
func (p *Panel) EmailVerificationPage(t Translator, user PanelUser) Map {
	form := Map{"type": "Form", "key": "form", "component": "form", "components": []Map{}, "state": []any{}, "actions": []Map{
		{"type": "Action", "name": "resend", "label": t.T("auth.email_verification.resend"), "color": "primary", "variant": "button", "hasAction": true},
	}}
	return authPage(pageEmailVerification, t.T("auth.email_verification.title"), t.T("auth.email_verification.heading"),
		t.T("auth.email_verification.description", "email", user.Email), form)
}

// ProfilePage is the profile page's `page` prop for the signed-in user.
func (p *Panel) ProfilePage(t Translator, user PanelUser) Map {
	components := []Map{
		with(authInput("name", t.T("auth.profile.name"), "text"), "maxLength", 255, "required", true),
		with(authInput("email", t.T("auth.profile.email"), "email"), "maxLength", 255, "required", true),
		with(p.authPassword("password", t.T("auth.profile.password")), "helperText", t.T("auth.profile.password_hint")),
		p.authPassword("password_confirmation", t.T("auth.profile.password_confirmation")),
		with(p.authPassword("current_password", t.T("auth.profile.current_password")), "helperText", t.T("auth.profile.current_password_hint")),
	}
	actions := []Map{
		{"type": "Action", "name": "save", "label": t.T("auth.profile.save"), "color": "primary", "variant": "button", "hasModal": true, "hasAction": true, "keyBindings": []string{"mod+s"}, "record": user.Key},
		{"type": "Action", "name": "back", "label": t.T("auth.profile.back"), "color": "gray", "variant": "button", "url": p.URL(""), "record": user.Key},
	}
	title := t.T("auth.profile.title")
	page := authPage(pageProfile, title, title, "", authForm(components, Map{"name": user.Name, "email": user.Email, "current_password": nil}, actions, "edit"))
	page["record"] = user.Key
	return page
}

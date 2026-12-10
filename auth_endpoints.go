package alfakit

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/rate"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

// The authentication pages' routes and form actions: login, registration, password reset,
// email verification and profile.

// authRoutes registers the authentication pages the panel has.
func (p *Panel) authRoutes(route *routing.Router) {
	if p.auth.login {
		route.Get(p.URL(p.auth.loginSlug), func(r *web.Request) *web.Response {
			return p.guestPage(r, pageLogin, func(t Translator) Map { return p.LoginPage(t) })
		})
	}
	if p.auth.registration != nil {
		route.Get(p.URL("register"), func(r *web.Request) *web.Response {
			return p.guestPage(r, pageRegister, func(t Translator) Map { return p.RegisterPage(t) })
		})
	}
	if p.auth.passwordReset != nil {
		route.Get(p.URL("password-reset/request"), func(r *web.Request) *web.Response {
			return p.guestPage(r, pageRequestPasswordReset, func(t Translator) Map { return p.RequestPasswordResetPage(t) })
		})
		reset := func(r *web.Request) *web.Response {
			query := r.URL.Query()
			token := cmpOr(r.PathValue("token"), query.Get("token"))
			return p.guestPage(r, pageResetPassword, func(t Translator) Map { return p.ResetPasswordPage(t, token, query.Get("email")) })
		}
		route.Get(p.URL("password-reset/reset"), reset)
		named := route.Get(p.URL("password-reset/reset/{token}"), reset)
		if p.auth.passwordResetRoute != "" {
			named.Name(p.auth.passwordResetRoute)
		}
	}

	signedIn := route.Middleware(panelAuth{panel: p})
	if p.auth.profile != nil {
		signedIn.Get(p.URL("profile"), p.profilePage)
	}
	if p.auth.emailVerification != nil {
		signedIn.Get(p.URL("email-verification/prompt"), p.emailVerificationPrompt)
		verify := signedIn.Get(p.URL("email-verification/verify/{id}/{hash}"), p.verifyEmail)
		if p.auth.verificationRoute != "" {
			verify.Name(p.auth.verificationRoute)
		}
	}
}

// guestPage renders an authentication page for guests; signed-in users go to the panel.
func (p *Panel) guestPage(r *web.Request, class string, build func(t Translator) Map) *web.Response {
	v := p.visit(r)
	if v.User != nil {
		return web.Redirect(p.URL(""))
	}
	s := p.Scope(v)
	page := build(s.Translator())
	token, err := PageContext{Panel: p.id, Page: class}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	page["token"] = token
	return p.render(s, page)
}

// profilePage is `GET /{panel}/profile`.
func (p *Panel) profilePage(r *web.Request) *web.Response {
	v := p.visit(r)
	if v.User == nil {
		return web.Abort(http.StatusUnauthorized)
	}
	s := p.Scope(v)
	page := p.ProfilePage(s.Translator(), *v.User)
	token, err := PageContext{Panel: p.id, Page: pageProfile, Record: v.User.Key, User: userKey(v)}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	page["token"] = token
	return p.render(s, page)
}

// emailVerificationPrompt is `GET /{panel}/email-verification/prompt`.
func (p *Panel) emailVerificationPrompt(r *web.Request) *web.Response {
	v := p.visit(r)
	if v.User == nil {
		return web.Abort(http.StatusUnauthorized)
	}
	if p.users.emailVerified(r) {
		return web.Redirect(p.URL(""))
	}
	s := p.Scope(v)
	page := p.EmailVerificationPage(s.Translator(), *v.User)
	token, err := PageContext{Panel: p.id, Page: pageEmailVerification, User: userKey(v)}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	page["token"] = token
	return p.render(s, page)
}

// verifyEmail is the verification link's route: it marks the email verified (Laravel Go
// checks the signature, the user and the email's hash) and opens the panel.
func (p *Panel) verifyEmail(r *web.Request) *web.Response {
	if err := p.users.verifyEmail(r); err != nil {
		return web.Fail(err)
	}
	notify(r, "verify", p.Scope(p.visit(r)).T("auth.email_verification.verified"))
	return redirectIntended(r, p.URL(""))
}

// redirectIntended goes to the page a guest wanted before signing in, or to fallback.
func redirectIntended(r *web.Request, fallback string) *web.Response {
	if r.HasSession() {
		if intended, ok := r.Session().Pull[string](intendedKey); ok && intended != "" {
			return web.Redirect(intended)
		}
	}
	return web.Redirect(fallback)
}

// text is a submitted value as trimmed text ("" for anything else).
func text(data map[string]any, key string) string {
	value, _ := data[key].(string)
	return strings.TrimSpace(value)
}

// authField is a field of an authentication form: its rules' messages in the request's
// language, and the field named by its label, as PHP's pages label them.
func authField(t Translator, ptr *string, labelKey string, rules ...validation.Rule) rule.FieldRules {
	return rule.Field(ptr, TranslateRules(t, rules...)...).Label(forSentence(t.T(labelKey), t.Locale()))
}

// secret is a submitted password as typed (passwords are not trimmed).
func secret(data map[string]any, key string) string {
	value, _ := data[key].(string)
	return value
}

// authAction runs an authentication page's form action. The context token says which page;
// guest pages need no user, the profile and email verification pages need the token's user.
func (p *Panel) authAction(r *web.Request, page, name string, data map[string]any) *web.Response {
	t := p.Scope(p.visit(r)).Translator()
	invalid := func(errs validation.Errors, err error) *web.Response {
		if err != nil {
			return web.Fail(err)
		}
		return web.InvalidErrors(errs)
	}

	switch {
	case page == pageLogin && name == "authenticate" && p.auth.login:
		form := struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}{text(data, "email"), secret(data, "password")}
		if errs, err := validation.Validate(r, &form, authField(t, &form.Email, "auth.login.email", rule.Required, rule.Email), authField(t, &form.Password, "auth.login.password", rule.Required)); err != nil || len(errs) > 0 {
			return invalid(errs, err)
		}
		// Five failed attempts a minute per panel, email and address, as in PHP.
		limit := rate.PerMinute(5)
		key := "alfakit:" + p.id + ":login:" + strings.ToLower(form.Email) + "|" + r.IP()
		if _, err := rate.Check(r, key, limit); err != nil {
			if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
				return web.Fail(tooMany.On("email", t.T("auth.login.throttled")))
			}
			return web.Fail(err)
		}
		user, err := p.users.validate(r, form.Email, form.Password)
		if err != nil {
			return web.Fail(err)
		}
		if user == nil {
			if err := rate.Hit(r, key, limit); err != nil {
				return web.Fail(err)
			}
			return web.Invalid("email", t.T("auth.login.failed"))
		}
		if err := rate.Clear(r, key); err != nil {
			r.Report(err)
		}
		remember, _ := data["remember"].(bool)
		if err := p.users.login(r, user, remember); err != nil {
			return web.Fail(err)
		}
		notify(r, name, "")
		return redirectIntended(r, p.URL(""))

	case page == pageRegister && name == "register" && p.auth.registration != nil:
		form := struct {
			Name                 string `json:"name"`
			Email                string `json:"email"`
			Password             string `json:"password"`
			PasswordConfirmation string `json:"password_confirmation"`
		}{text(data, "name"), text(data, "email"), secret(data, "password"), secret(data, "password_confirmation")}
		errs, err := validation.Validate(r, &form,
			authField(t, &form.Name, "auth.register.name", rule.Required, rule.Max(255)),
			authField(t, &form.Email, "auth.register.email", rule.Required, rule.Email, rule.Max(255), p.users.uniqueEmail(r, false)),
			authField(t, &form.Password, "auth.register.password", rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
		)
		if err != nil || len(errs) > 0 {
			return invalid(errs, err)
		}
		user, err := p.auth.registration(r, Registration{Name: form.Name, Email: form.Email, Password: form.Password})
		if err != nil {
			return web.Fail(err)
		}
		if err := p.users.login(r, user, false); err != nil {
			return web.Fail(err)
		}
		// PHP fires Registered, whose listener sends the verification link: the new user
		// gets it as the prompt's resend does (queued). The account exists by now, so a
		// failure is reported and the prompt's resend is left to the user.
		if p.auth.emailVerification != nil {
			if err := p.users.sendVerify(r, p.auth.verificationRoute, p.auth.emailVerification); err != nil {
				r.Report(err)
			}
		}
		notify(r, name, "")
		return web.Redirect(p.URL(""))

	case page == pageRequestPasswordReset && name == "request" && p.auth.passwordReset != nil:
		form := struct {
			Email string `json:"email"`
		}{text(data, "email")}
		if errs, err := validation.Validate(r, &form, authField(t, &form.Email, "auth.password_reset.request.email", rule.Required, rule.Email)); err != nil || len(errs) > 0 {
			return invalid(errs, err)
		}
		send := p.auth.passwordReset
		err := p.users.sendReset(r, form.Email, func(ctx context.Context, user PanelUser, link string) error {
			return send(ctx, user, p.resetLink(link, form.Email))
		})
		if err != nil {
			return web.Fail(err)
		}
		notify(r, name, t.T("auth.password_reset.request.sent"))
		return back(r, p.URL(""))

	case page == pageResetPassword && name == "reset" && p.auth.passwordReset != nil:
		form := struct {
			Token                string `json:"token"`
			Email                string `json:"email"`
			Password             string `json:"password"`
			PasswordConfirmation string `json:"password_confirmation"`
		}{text(data, "token"), text(data, "email"), secret(data, "password"), secret(data, "password_confirmation")}
		errs, err := validation.Validate(r, &form,
			rule.Field(&form.Token, TranslateRules(t, rule.Required)...),
			authField(t, &form.Email, "auth.password_reset.reset.email", rule.Required, rule.Email),
			authField(t, &form.Password, "auth.password_reset.reset.password", rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
		)
		if err != nil || len(errs) > 0 {
			return invalid(errs, err)
		}
		// A wrong or used link is an error on the email field (Laravel Go's message).
		if err := p.users.resetPassword(r, form.Email, form.Token, form.Password); err != nil {
			return web.Fail(err)
		}
		notify(r, name, t.T("auth.password_reset.reset.done"))
		return web.Redirect(cmpOr(p.login(), p.URL("")))

	case page == pageProfile && name == "save" && p.auth.profile != nil:
		current := p.users.current(r)
		if current == nil {
			return web.Abort(http.StatusUnauthorized)
		}
		form := struct {
			Name                 string `json:"name"`
			Email                string `json:"email"`
			Password             string `json:"password"`
			PasswordConfirmation string `json:"password_confirmation"`
		}{text(data, "name"), text(data, "email"), secret(data, "password"), secret(data, "password_confirmation")}
		fields := []validation.FieldRules{
			authField(t, &form.Name, "auth.profile.name", rule.Required, rule.Max(255)),
			authField(t, &form.Email, "auth.profile.email", rule.Required, rule.Email, rule.Max(255), p.users.uniqueEmail(r, true)),
		}
		if form.Password != "" {
			fields = append(fields, authField(t, &form.Password, "auth.profile.password", rule.Min(8), hash.Password, rule.Confirmed))
		}
		if errs, err := validation.Validate(r, &form, fields...); err != nil || len(errs) > 0 {
			return invalid(errs, err)
		}
		// Changing the email or the password needs the current password.
		if (form.Password != "" || form.Email != current.Email) && !auth.CheckPassword(r, secret(data, "current_password")) {
			return web.Invalid("current_password", t.T("actions.password_confirmation.incorrect"))
		}
		emailChanged := form.Email != current.Email
		if err := p.auth.profile(r, *current, ProfileUpdate{Name: form.Name, Email: form.Email}); err != nil {
			return web.Fail(err)
		}
		// A new email address must be verified again (PHP's EditProfile): the user is marked
		// unverified and sent the link (queued), so the panel asks for it on the next page.
		if emailChanged && p.auth.emailVerification != nil {
			if err := p.users.reverify(r, p.auth.verificationRoute, p.auth.emailVerification); err != nil {
				return web.Fail(err)
			}
		}
		if form.Password != "" {
			if err := auth.UpdatePassword(r, form.Password); err != nil {
				return web.Fail(err)
			}
		}
		notify(r, name, t.T("auth.profile.saved"))
		return web.Redirect(p.URL("profile"))

	case page == pageEmailVerification && name == "resend" && p.auth.emailVerification != nil:
		if err := p.users.sendVerify(r, p.auth.verificationRoute, p.auth.emailVerification); err != nil {
			return web.Fail(err)
		}
		notify(r, name, t.T("auth.email_verification.sent"))
		return back(r, p.URL(""))
	}
	return web.Abort(http.StatusNotFound)
}

// resetLink is Laravel Go's reset link (to the route named `password.reset`, maybe another
// panel's) as a link to this panel's reset page, keeping the token.
func (p *Panel) resetLink(link, email string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return link
	}
	_, token, found := strings.Cut(parsed.Path, "/password-reset/reset/")
	if !found || token == "" {
		return link
	}
	parsed.Path = p.URL("password-reset/reset/" + token)
	parsed.RawPath = ""
	parsed.RawQuery = url.Values{"email": {email}}.Encode()
	return parsed.String()
}

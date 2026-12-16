// Package demo turns the playground into a public demo (ALFAKIT_DEMO=true): one shared
// login shown on the sign-in page, sample data rebuilt every hour by `demo:reset`, and the
// safeguards a login anyone can use needs. See DEMO.md.
package demo

import (
	"html"
	"strconv"
	"sync/atomic"
	"time"

	alfakit "github.com/alfasixbh/alfakit-go"
	"go.laravel.com/config"
)

// The shared demo account, shown on the sign-in page.
const (
	Email    = "demo@alfakit.dev"
	Password = "password"
)

var enabled atomic.Bool

// Configure reads ALFAKIT_DEMO (from the process or .env) while the application is built,
// before its routes and middleware, which read Enabled.
func Configure(_ *config.Config, env *config.Env) {
	enabled.Store(env.Bool("ALFAKIT_DEMO", false))
}

// Enabled reports whether the application runs as the public demo.
func Enabled() bool { return enabled.Load() }

// MinutesUntilReset is how long until the next hourly reset, which runs on the hour (UTC,
// as the scheduler counts).
func MinutesUntilReset(now time.Time) int { return 60 - now.Minute() }

// LoginNotice is the sign-in page's note with the demo account (translated).
func LoginNotice(s *alfakit.Scope) string {
	t := s.Translator()
	return `<div data-slot="demo-login" class="mb-4 rounded-lg border border-primary/30 bg-primary/5 px-4 py-3 text-sm">` +
		`<p class="font-medium">` + html.EscapeString(t.Translate("demo.login.heading")) + `</p>` +
		`<p class="text-muted-foreground">` + html.EscapeString(t.Translate("demo.login.credentials", "email", Email, "password", Password)) + `</p>` +
		`</div>`
}

// ResetNote is the sidebar's note on the hourly reset (translated, with the minutes left).
func ResetNote(s *alfakit.Scope) string {
	minutes := MinutesUntilReset(time.Now().UTC())
	t := s.Translator()
	return `<div data-slot="demo-reset" class="px-3 py-2 text-xs text-muted-foreground">` +
		html.EscapeString(t.Translate("demo.reset.note", "minutes", strconv.Itoa(minutes))) + `</div>`
}

package demo

import (
	"net/http"
	"os"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/web"
)

// FlagPath is the file `demo:reset` holds while it rebuilds the database; while it exists
// the server answers every request with the maintenance page. A flag older than StaleFlag
// (a reset that crashed) is ignored.
func FlagPath(cfg *config.Config) string { return cfg.App.StoragePath("framework", "demo-resetting") }

// StaleFlag is how long a reset may hold the maintenance flag.
const StaleFlag = 5 * time.Minute

// Resetting reports whether a reset holds the maintenance flag.
func Resetting(cfg *config.Config) bool {
	info, err := os.Stat(FlagPath(cfg))
	return err == nil && time.Since(info.ModTime()) < StaleFlag
}

// Maintenance answers 503 with a short "back shortly" page while `demo:reset` runs, so no
// request meets a half-built database. The health route keeps answering.
type Maintenance struct{}

func (Maintenance) Handle(r *web.Request, next web.Next) *web.Response {
	if !Enabled() || r.URL.Path == "/up" || !Resetting(config.From(r)) {
		return next(r)
	}
	return web.HTML(maintenancePage).WithStatus(http.StatusServiceUnavailable).
		WithHeader("Retry-After", "10").WithHeader("Cache-Control", "no-store")
}

// maintenancePage is plain HTML in both of the demo's languages: it is served before the
// session and the locale are known.
const maintenancePage = `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="refresh" content="10"><title>Back shortly</title>
<style>body{font-family:system-ui,sans-serif;display:grid;place-items:center;min-height:100vh;margin:0;background:#f8fafc;color:#0f172a}main{text-align:center;padding:2rem}p{color:#475569}</style>
</head><body><main>
<h1>Back shortly</h1><p>The demo is restoring its sample data. Try again in a few seconds.</p>
<h1 dir="rtl" lang="ar">نعود بعد لحظات</h1><p dir="rtl" lang="ar">يستعيد العرض التجريبي بياناته. حاول مجددًا بعد ثوانٍ.</p>
</main></body></html>`

// Upload and body limits of the demo: a request body of at most 1 MB, uploads of at most
// 5 MB and 3 files per request.
const (
	MaxBody        = 1 << 20
	MaxUploadBytes = 5 << 20
	MaxFiles       = 3
)

// Limits caps request bodies and rate-limits writes per visitor's IP address (everyone
// signs in as the same user, so the usual per-user count would be one bucket for the whole
// internet): 120 writes a minute and 1,500 an hour, uploads 20 a minute and 100 an hour.
type Limits struct{}

func (Limits) Handle(r *web.Request, next web.Next) *web.Response {
	if !Enabled() {
		return next(r)
	}
	limits := r.Limits()
	limits.Body = capped(limits.Body, MaxBody)
	limits.Uploads = capped(limits.Uploads, MaxUploadBytes)
	limits.Files = capped(limits.Files, MaxFiles)
	r.SetLimits(limits)

	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return next(r)
	}
	key := "ip:" + r.IP()
	throttle := middleware.ThrottlePerMinute(120).WithLimits(rate.PerHour(1500)).WithBucket("demo-writes").WithKey(key)
	if strings.HasSuffix(r.URL.Path, "/_alfakit/uploads") {
		uploads := middleware.ThrottlePerMinute(20).WithLimits(rate.PerHour(100)).WithBucket("demo-uploads").WithKey(key)
		return uploads.Handle(r, func(r *web.Request) *web.Response { return throttle.Handle(r, next) })
	}
	return throttle.Handle(r, next)
}

// capped is limit lowered to most; a zero limit (none) becomes most.
func capped[T int | int64](limit, most T) T {
	if limit <= 0 || limit > most {
		return most
	}
	return limit
}

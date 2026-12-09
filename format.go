package alfakit

import (
	"context"
	"time"

	"go.laravel.com/date"
)

// Formatting is the locale, currency and timezones values are shown in (PHP: the panel's
// locale, `defaultCurrency()`, `displayTimezone()` and `app.timezone`). A [Scope] carries one.
type Formatting struct {
	// Locale is the application locale: "en", "de", "fr", "hi_IN".
	Locale string
	// Currency is the default currency code: "USD".
	Currency string
	// Timezone is the display timezone: "Asia/Dubai".
	Timezone string
	// AppTimezone is the timezone dates without an offset are stored in (usually UTC).
	AppTimezone string
	// Now is "now" for relative dates; the zero time uses date.Now (tests travel with it).
	Now time.Time
}

// DefaultFormatting is English, US dollars and UTC.
func DefaultFormatting() Formatting {
	return Formatting{Locale: "en", Currency: "USD", Timezone: "UTC", AppTimezone: "UTC"}
}

// NowIn is PHP's `now()`: f.Now, or the request's clock.
func (f Formatting) NowIn(ctx context.Context) time.Time {
	if !f.Now.IsZero() {
		return f.Now
	}
	return date.Now(ctx)
}

// Location is the display timezone (UTC when the name is unknown).
func (f Formatting) Location() *time.Location { return location(f.Timezone) }

// StorageLocation is the timezone dates without an offset are read in.
func (f Formatting) StorageLocation() *time.Location { return location(f.AppTimezone) }

// location is a timezone by IANA name; UTC when unknown.
func location(name string) *time.Location {
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

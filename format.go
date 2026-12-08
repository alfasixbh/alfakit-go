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

// The functions below are the formatting API the infolist entries and layout components
// use. port/layout-format implements them to match formatting.json; until then they are
// placeholders with the right signatures.

// FormatNumber is PHP's `Number::format()` (ICU NumberFormatter) for a locale: precision
// fixes the fraction digits, maxPrecision caps them; -1 leaves either unset.
func FormatNumber(number float64, precision, maxPrecision int, locale string) string {
	return NumberFormat(number, max(precision, 0), ".", ",")
}

// FormatCurrency is PHP's `Number::currency()` for a locale (precision -1: the currency's
// own decimals).
func FormatCurrency(number float64, currency string, precision int, locale string) string {
	return currency + " " + NumberFormat(number, 2, ".", ",")
}

// NumberFormat is PHP's `number_format()`.
func NumberFormat(number float64, places int, decimal, thousands string) string {
	return ""
}

// CurrencyDecimals is how many minor-unit digits a currency has (USD 2, JPY 0, BHD 3).
func CurrencyDecimals(currency string) int { return 2 }

// NormalizeCurrency is an ISO 4217 code upper-cased, and false when it is not one.
func NormalizeCurrency(code string) (string, bool) { return code, true }

// FromMinorUnits is an amount in minor units as a decimal string: (123456, "USD") → "1234.56".
func FromMinorUnits(amount int64, currency string) string { return "" }

// ParseDate is Carbon's parse of a stored value (a time.Time, text, or a Unix timestamp)
// in the storage timezone, and false when it is not a date.
func ParseDate(value any, storage *time.Location, now time.Time) (time.Time, bool) {
	return time.Time{}, false
}

// PHPDate is PHP's `date()` format (`M j, Y H:i`) in English.
func PHPDate(t time.Time, format string) string { return "" }

// ISOFormat is Carbon's `isoFormat()` (`LLL`, `L`, `LT`) for a locale.
func ISOFormat(t time.Time, format, locale string) string { return "" }

// DiffForHumans is Carbon's `diffForHumans()` relative to now ("2 hours ago").
func DiffForHumans(t, now time.Time) string { return "" }

// LimitText is `Str::limit()`: text wider than limit (display width) is cut and end added.
func LimitText(text string, limit int, end string) string { return text }

// LimitWords is `Str::words()`: the first words and end when there were more.
func LimitWords(text string, words int, end string) string { return text }

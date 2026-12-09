package alfakit

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Numbers and money the way the PHP package formats them with ICU (`NumberFormat`,
// `Currency`): half-even rounding of the number's shortest decimal form, the locale's
// separators and grouping, the currency's symbol and decimals.

// decimalDigits is a number as decimal digits.
type decimalDigits struct {
	negative bool
	integer  string
	fraction string
}

// digitsOf is the shortest decimal form of a number (what ICU formats from a double).
func digitsOf(number float64) decimalDigits {
	text := strconv.FormatFloat(math.Abs(number), 'f', -1, 64)
	integer, fraction, _ := strings.Cut(text, ".")
	return decimalDigits{negative: math.Signbit(number) && number != 0, integer: integer, fraction: fraction}
}

// round rounds to places fraction digits, half to even.
func (d decimalDigits) round(places int) decimalDigits {
	if len(d.fraction) <= places {
		return d
	}
	rest := d.fraction[places:]
	d.fraction = d.fraction[:places]
	first := rest[0]
	beyond := strings.Trim(rest[1:], "0") != ""
	last := byte('0')
	if d.fraction != "" {
		last = d.fraction[len(d.fraction)-1]
	} else if d.integer != "" {
		last = d.integer[len(d.integer)-1]
	}
	up := first >= '6' || first == '5' && (beyond || (last-'0')%2 == 1)
	if !up {
		return d
	}
	digits := []byte(d.integer + d.fraction)
	i := len(digits)
	for {
		if i == 0 {
			digits = append([]byte{'1'}, digits...)
			break
		}
		i--
		if digits[i] == '9' {
			digits[i] = '0'
		} else {
			digits[i]++
			break
		}
	}
	split := len(digits) - len(d.fraction)
	d.integer, d.fraction = string(digits[:split]), string(digits[split:])
	return d
}

func (d decimalDigits) isZero() bool {
	return strings.Trim(d.integer+d.fraction, "0") == ""
}

// groupDigits groups an integer's digits: thousands, or the Indian 3-then-2 grouping.
func groupDigits(integer, separator string, indian bool) string {
	var groups []string
	end, size := len(integer), 3
	for end > size {
		groups = append(groups, integer[end-size:end])
		end -= size
		if indian {
			size = 2
		}
	}
	groups = append(groups, integer[:end])
	for i, j := 0, len(groups)-1; i < j; i, j = i+1, j-1 {
		groups[i], groups[j] = groups[j], groups[i]
	}
	return strings.Join(groups, separator)
}

// localeDigits are a number's digits with between min and max fraction digits in a locale's
// separators, and whether it is negative (negative zero is zero).
func localeDigits(number float64, minimum, maximum int, locale *LocaleData) (bool, string) {
	d := digitsOf(number).round(maximum)
	for len(d.fraction) > minimum && strings.HasSuffix(d.fraction, "0") {
		d.fraction = d.fraction[:len(d.fraction)-1]
	}
	for len(d.fraction) < minimum {
		d.fraction += "0"
	}
	negative := d.negative && !d.isZero()
	integer := d.integer
	if integer == "" {
		integer = "0"
	}
	text := groupDigits(integer, locale.Group, locale.IndianGrouping)
	if d.fraction != "" {
		text += locale.Decimal + d.fraction
	}
	return negative, text
}

// FormatNumber is PHP's `Number::format()` (ICU NumberFormatter) for a locale: up to 3
// fraction digits by default; precision fixes them, maxPrecision caps them; -1 leaves either
// unset.
func FormatNumber(number float64, precision, maxPrecision int, locale string) string {
	minimum, maximum := 0, 3
	switch {
	case maxPrecision >= 0:
		maximum = maxPrecision
	case precision >= 0:
		minimum, maximum = precision, precision
	}
	data := LocaleDataOf(locale)
	negative, text := localeDigits(number, minimum, maximum, data)
	if negative {
		return data.Minus + text
	}
	return text
}

// FormatCurrency is PHP's `Number::currency()` / `Currency::format()` for a locale: the
// amount with the currency's symbol and decimals (precision -1), or precision decimals.
func FormatCurrency(number float64, currency string, precision int, locale string) string {
	places := precision
	if places < 0 {
		places = CurrencyDecimals(currency)
	}
	data := LocaleDataOf(locale)
	negative, text := localeDigits(number, places, places, data)
	symbol := data.CurrencySymbol(currency)
	minus := ""
	if negative {
		minus = data.Minus
	}
	if data.CurrencySuffix {
		return minus + text + " " + symbol
	}
	space := ""
	runes := []rune(symbol)
	if data.CurrencySpace || len(runes) > 0 && unicode.IsLetter(runes[len(runes)-1]) {
		space = " "
	}
	return minus + symbol + space + text
}

// NumberFormat is PHP's `number_format()` (rounds half away from zero).
func NumberFormat(number float64, places int, decimal, thousands string) string {
	places = max(places, 0)
	factor := math.Pow(10, float64(places))
	rounded := math.Round(number*factor) / factor
	text := strconv.FormatFloat(math.Abs(rounded), 'f', places, 64)
	integer, fraction, _ := strings.Cut(text, ".")
	out := ""
	if rounded < 0 {
		out = "-"
	}
	out += groupDigits(integer, thousands, false)
	if places > 0 {
		out += decimal + fraction
	}
	return out
}

// CurrencyDecimals is how many minor-unit digits ICU (CLDR `currencyData`) uses for a
// currency: 2 unless listed (USD 2, JPY 0, BHD 3).
func CurrencyDecimals(currency string) int {
	switch currency {
	case "ADP", "AFN", "ALL", "BIF", "BYR", "CLP", "DJF", "ESP", "GNF", "IQD", "IRR", "ISK", "ITL", "JPY", "KMF", "KPW", "KRW", "LAK", "LBP", "LUF", "MGA", "MGF",
		"MMK", "MRO", "PYG", "RSD", "RWF", "SLL", "SOS", "STD", "SYP", "TMM", "TRL", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF", "YER", "ZMK", "ZWD":
		return 0
	case "BHD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	case "CLF", "UYW":
		return 4
	}
	return 2
}

// NormalizeCurrency is `Currency::normalize()`: the upper-cased three-letter code, and false
// when it is not one.
func NormalizeCurrency(code string) (string, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 3 {
		return "", false
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return "", false
		}
	}
	return code, true
}

// FromMinorUnits is `Currency::fromMinorUnits()`: (123456, "USD") → "1234.56".
func FromMinorUnits(amount int64, currency string) string {
	decimals := CurrencyDecimals(currency)
	if decimals == 0 {
		return strconv.FormatInt(amount, 10)
	}
	sign := ""
	absolute := amount
	if amount < 0 {
		sign, absolute = "-", -amount
	}
	text := strconv.FormatUint(uint64(absolute), 10)
	for len(text) < decimals+1 {
		text = "0" + text
	}
	split := len(text) - decimals
	return sign + text[:split] + "." + text[split:]
}

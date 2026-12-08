package alfakit

import "strings"

// LocaleData is what a locale changes in formatted numbers, money and lists. `en` is
// complete; `de`, `fr`, `nl` and `hi_IN` have their number and money conventions (dates
// fall back to English). Another locale is a new entry in [LocaleDataOf].
type LocaleData struct {
	// Name is the locale code.
	Name string
	// Decimal is the decimal separator.
	Decimal string
	// Group is the thousands separator.
	Group string
	// Minus is the minus sign.
	Minus string
	// IndianGrouping groups by 2 after the first 3 (`12,34,567`).
	IndianGrouping bool
	// CurrencySuffix puts the currency after the number (`1.234,50 €`).
	CurrencySuffix bool
	// CurrencySpace puts a no-break space between a leading symbol and the number.
	CurrencySpace bool
	// Symbols are the currency symbols that differ from the code.
	Symbols map[string]string
	// More is "and :count more" for limited lists.
	More string
	// KeyLabel is a key-value list's key column heading.
	KeyLabel string
	// ValueLabel is a key-value list's value column heading.
	ValueLabel string
}

var (
	localeEN = &LocaleData{
		Name: "en", Decimal: ".", Group: ",", Minus: "-",
		Symbols: map[string]string{
			"USD": "$", "EUR": "€", "GBP": "£", "JPY": "¥", "INR": "₹", "CNY": "CN¥", "CAD": "CA$", "AUD": "A$", "ILS": "₪", "KRW": "₩",
			"MXN": "MX$", "NZD": "NZ$", "BRL": "R$", "HKD": "HK$", "TWD": "NT$", "VND": "₫", "XAF": "FCFA", "XOF": "F CFA", "PHP": "₱",
		},
		More: "and :count more", KeyLabel: "Key", ValueLabel: "Value",
	}
	localeDE = &LocaleData{
		Name: "de", Decimal: ",", Group: ".", Minus: "-", CurrencySuffix: true, CurrencySpace: true,
		Symbols: map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "JPY": "¥", "INR": "₹"},
		More:    "und :count weitere", KeyLabel: "Schlüssel", ValueLabel: "Wert",
	}
	localeFR = &LocaleData{
		Name: "fr", Decimal: ",", Group: " ", Minus: "-", CurrencySuffix: true, CurrencySpace: true,
		Symbols: map[string]string{"USD": "$US", "EUR": "€", "GBP": "£GB", "INR": "₹"},
		More:    "and :count more", KeyLabel: "Key", ValueLabel: "Value",
	}
	localeNL = &LocaleData{
		Name: "nl", Decimal: ",", Group: ".", Minus: "-", CurrencySpace: true,
		Symbols: map[string]string{"USD": "US$", "EUR": "€", "GBP": "£", "JPY": "JP¥", "INR": "₹"},
		More:    "and :count more", KeyLabel: "Key", ValueLabel: "Value",
	}
	localeHI = &LocaleData{
		Name: "hi_IN", Decimal: ".", Group: ",", Minus: "-", IndianGrouping: true,
		Symbols: map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "JPY": "JP¥", "INR": "₹"},
		More:    "and :count more", KeyLabel: "Key", ValueLabel: "Value",
	}
)

// LocaleDataOf is a locale's data (`de`, `de_DE`, `de-AT` → `de`); English when unknown.
func LocaleDataOf(locale string) *LocaleData {
	normalized := strings.ReplaceAll(locale, "-", "_")
	language, _, _ := strings.Cut(normalized, "_")
	language = strings.ToLower(language)
	switch {
	case normalized == "hi_IN" || language == "hi":
		return localeHI
	case language == "de":
		return localeDE
	case language == "fr":
		return localeFR
	case language == "nl":
		return localeNL
	}
	return localeEN
}

// CurrencySymbol is the currency's symbol in this locale, or its code.
func (l *LocaleData) CurrencySymbol(currency string) string {
	if symbol, ok := l.Symbols[currency]; ok {
		return symbol
	}
	return currency
}

package alfakit

import (
	"math"
	"strconv"
	"strings"

	"go.laravel.com/validation/rule"
)

// Single-value fields with their own format: ColorPicker, OneTimeCodeInput, CodeEditor and
// MoneyInput.

func emptyToNull(value any) any {
	if value == "" {
		return nil
	}
	return value
}

const (
	colorChannel = `(25[0-5]|2[0-4]\d|1?\d?\d)`
	colorPercent = `(100|[1-9]?\d)%`
	colorHue     = `(360|3[0-5]\d|[12]?\d?\d)`
)

// ColorPicker picks a color, as hex (default), rgb, rgba or hsl text.
// PHP: Forms\Components\ColorPicker.
type ColorPicker struct {
	fieldBase[*ColorPicker]
	format string
}

// NewColorPicker returns a color picker for a state path.
func NewColorPicker(name string) *ColorPicker {
	f := &ColorPicker{format: "hex"}
	f.fieldBase = newFieldBase(f, name)
	return f
}

// ComponentType is "ColorPicker".
func (f *ColorPicker) ComponentType() string { return "ColorPicker" }

// Format is `hex`, `rgb`, `rgba` or `hsl`.
func (f *ColorPicker) Format(format string) *ColorPicker { f.format = format; return f }

// Hex picks `#rrggbb`.
func (f *ColorPicker) Hex() *ColorPicker { return f.Format("hex") }

// RGB picks `rgb(r, g, b)`.
func (f *ColorPicker) RGB() *ColorPicker { return f.Format("rgb") }

// RGBA picks `rgba(r, g, b, a)`.
func (f *ColorPicker) RGBA() *ColorPicker { return f.Format("rgba") }

// HSL picks `hsl(h, s%, l%)`.
func (f *ColorPicker) HSL() *ColorPicker { return f.Format("hsl") }

func (f *ColorPicker) pattern() string {
	switch f.format {
	case "rgb":
		return `/^rgb\(\s*` + colorChannel + `\s*,\s*` + colorChannel + `\s*,\s*` + colorChannel + `\s*\)$/i`
	case "rgba":
		return `/^rgba\(\s*` + colorChannel + `\s*,\s*` + colorChannel + `\s*,\s*` + colorChannel + `\s*,\s*(0|1|0?\.\d+|1\.0+)\s*\)$/i`
	case "hsl":
		return `/^hsl\(\s*` + colorHue + `\s*,\s*` + colorPercent + `\s*,\s*` + colorPercent + `\s*\)$/i`
	}
	return ""
}

// ToSchema is the color picker in the schema contract.
func (f *ColorPicker) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("ColorPicker", c.Scope)
	m["format"] = f.format
	return m
}

// DefaultState is the default, or null.
func (f *ColorPicker) DefaultState(*Scope) any { return f.baseDefault(nil) }

// Hydrate reads the record's value.
func (f *ColorPicker) Hydrate(r *Record, _ *Scope) any { return r.Get(f.StatePath()) }

// Dehydrate saves an empty color as null.
func (f *ColorPicker) Dehydrate(value any, s *Scope) (any, bool) {
	return emptyToNull(value), f.keep(s)
}

// Rules are `hex_color`, or the format's pattern.
func (f *ColorPicker) Rules(s *Scope) FieldRules {
	if pattern := f.pattern(); pattern != "" {
		return f.baseRules(s, NewRule("regex:"+pattern, rule.Regex(goRegex(pattern))))
	}
	return f.baseRules(s, NewRule("hex_color", rule.HexColor))
}

// OneTimeCodeInput is one box per digit of a code. PHP: Forms\Components\OneTimeCodeInput.
type OneTimeCodeInput struct {
	fieldBase[*OneTimeCodeInput]
	length             int
	submitOnCompletion bool
}

// NewOneTimeCodeInput returns a code input of 6 digits for a state path.
func NewOneTimeCodeInput(name string) *OneTimeCodeInput {
	f := &OneTimeCodeInput{length: 6}
	f.fieldBase = newFieldBase(f, name)
	return f
}

// ComponentType is "OneTimeCodeInput".
func (f *OneTimeCodeInput) ComponentType() string { return "OneTimeCodeInput" }

// Length is the number of digits.
func (f *OneTimeCodeInput) Length(length int) *OneTimeCodeInput { f.length = length; return f }

// SubmitOnCompletion submits the form when the last digit is typed.
func (f *OneTimeCodeInput) SubmitOnCompletion() *OneTimeCodeInput {
	f.submitOnCompletion = true
	return f
}

// ToSchema is the code input in the schema contract.
func (f *OneTimeCodeInput) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("OneTimeCodeInput", c.Scope)
	m["length"] = f.length
	putBool(m, "submitOnCompletion", f.submitOnCompletion)
	return m
}

// DefaultState is the default, or null.
func (f *OneTimeCodeInput) DefaultState(*Scope) any { return f.baseDefault(nil) }

// Hydrate reads the record's value.
func (f *OneTimeCodeInput) Hydrate(r *Record, _ *Scope) any { return r.Get(f.StatePath()) }

// Dehydrate saves the digits without spaces, or null.
func (f *OneTimeCodeInput) Dehydrate(value any, s *Scope) (any, bool) {
	code := ""
	switch v := value.(type) {
	case string:
		code = strings.Join(strings.Fields(v), "")
	case nil:
	default:
		code, _ = textOf(v)
	}
	if code == "" {
		return nil, f.keep(s)
	}
	return code, f.keep(s)
}

// Rules are `digits:<length>`.
func (f *OneTimeCodeInput) Rules(s *Scope) FieldRules {
	return f.baseRules(s, NewRule("digits:"+strconv.Itoa(f.length), rule.Digits(f.length)))
}

// CodeEditor edits source code with highlighting. PHP: Forms\Components\CodeEditor.
type CodeEditor struct {
	fieldBase[*CodeEditor]
	language    string
	lineNumbers bool
	wrap        bool
	tabSize     int
	minHeight   *int
	maxHeight   *int
	maxLength   *int
}

// NewCodeEditor returns a code editor for a state path.
func NewCodeEditor(name string) *CodeEditor {
	f := &CodeEditor{lineNumbers: true, tabSize: 4}
	f.fieldBase = newFieldBase(f, name)
	return f
}

// ComponentType is "CodeEditor".
func (f *CodeEditor) ComponentType() string { return "CodeEditor" }

// Language is the highlighted language (`php`, `javascript`, `json`, `html`, `css`…).
func (f *CodeEditor) Language(language string) *CodeEditor { f.language = language; return f }

// LineNumbers shows or hides the line numbers (shown by default).
func (f *CodeEditor) LineNumbers(shown bool) *CodeEditor { f.lineNumbers = shown; return f }

// Wrap wraps long lines.
func (f *CodeEditor) Wrap() *CodeEditor { f.wrap = true; return f }

// TabSize is the tab width (default 4).
func (f *CodeEditor) TabSize(size int) *CodeEditor { f.tabSize = size; return f }

// MinHeight is the editor's least height in pixels.
func (f *CodeEditor) MinHeight(height int) *CodeEditor { f.minHeight = &height; return f }

// MaxHeight is the editor's greatest height in pixels.
func (f *CodeEditor) MaxHeight(height int) *CodeEditor { f.maxHeight = &height; return f }

// MaxLength is the most characters accepted.
func (f *CodeEditor) MaxLength(length int) *CodeEditor { f.maxLength = &length; return f }

// ToSchema is the code editor in the schema contract.
func (f *CodeEditor) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("CodeEditor", c.Scope)
	putString(m, "language", f.language)
	m["lineNumbers"] = f.lineNumbers
	putBool(m, "wrap", f.wrap)
	m["tabSize"] = f.tabSize
	putInt(m, "minHeight", f.minHeight)
	putInt(m, "maxHeight", f.maxHeight)
	putInt(m, "maxLength", f.maxLength)
	return m
}

// DefaultState is the default, or null.
func (f *CodeEditor) DefaultState(*Scope) any { return f.baseDefault(nil) }

// Hydrate reads the record's value.
func (f *CodeEditor) Hydrate(r *Record, _ *Scope) any { return r.Get(f.StatePath()) }

// Dehydrate saves empty code as null.
func (f *CodeEditor) Dehydrate(value any, s *Scope) (any, bool) { return emptyToNull(value), f.keep(s) }

// Rules are `string` and the length.
func (f *CodeEditor) Rules(s *Scope) FieldRules {
	own := []Rule{NewRule("string", rule.String)}
	if f.maxLength != nil {
		own = append(own, NewRule("max:"+strconv.Itoa(*f.maxLength), rule.Max(*f.maxLength)))
	}
	return f.baseRules(s, own...)
}

// MoneyInput is an amount of money in a currency, shown with the currency's decimals and
// stored as a decimal string (`"12.50"`) or, with MinorUnits, as an integer of minor units
// (`1250`). PHP: Forms\Components\MoneyInput.
type MoneyInput struct {
	fieldBase[*MoneyInput]
	affixes[*MoneyInput]
	currency   string
	minorUnits bool
	minValue   *float64
	maxValue   *float64
}

// NewMoneyInput returns a money input in the panel's currency for a state path.
func NewMoneyInput(name string) *MoneyInput {
	f := &MoneyInput{}
	f.fieldBase = newFieldBase(f, name)
	f.affixSelf = f
	return f
}

// ComponentType is "MoneyInput".
func (f *MoneyInput) ComponentType() string { return "MoneyInput" }

// Currency is the ISO currency code (default: the panel's, Panel.Currency).
func (f *MoneyInput) Currency(code string) *MoneyInput { f.currency = strings.ToUpper(code); return f }

// MinorUnits stores the amount as an integer of minor units (cents).
func (f *MoneyInput) MinorUnits() *MoneyInput { f.minorUnits = true; return f }

// MinValue is the smallest amount accepted.
func (f *MoneyInput) MinValue(value float64) *MoneyInput { f.minValue = &value; return f }

// MaxValue is the largest amount accepted.
func (f *MoneyInput) MaxValue(value float64) *MoneyInput { f.maxValue = &value; return f }

// currencyIn is the input's currency, else the scope's (the panel's), as PHP's
// getCurrency falls back to `alfakit()->getCurrency()`.
func (f *MoneyInput) currencyIn(s *Scope) string {
	if f.currency != "" {
		return f.currency
	}
	if s != nil && s.Formatting.Currency != "" {
		return strings.ToUpper(s.Formatting.Currency)
	}
	return DefaultFormatting().Currency
}

func (f *MoneyInput) decimals(s *Scope) int { return currencyDecimals(f.currencyIn(s)) }

func (f *MoneyInput) fixed(amount float64, s *Scope) string {
	return strconv.FormatFloat(roundHalfUp(amount, f.decimals(s)), 'f', f.decimals(s), 64)
}

// ToSchema is the money input in the schema contract.
func (f *MoneyInput) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("MoneyInput", c.Scope)
	m["currency"] = f.currencyIn(c.Scope)
	m["decimals"] = f.decimals(c.Scope)
	putValue(m, "min", number(f.minValue))
	putValue(m, "max", number(f.maxValue))
	f.affixSchema(m)
	return m
}

// DefaultState is the default, or null.
func (f *MoneyInput) DefaultState(*Scope) any { return f.baseDefault(nil) }

// Hydrate reads the stored amount with the currency's decimals.
func (f *MoneyInput) Hydrate(r *Record, s *Scope) any {
	value := r.Get(f.StatePath())
	amount, ok := toFloat(value)
	if !ok {
		return value
	}
	if f.minorUnits {
		return f.fixed(amount/math.Pow10(f.decimals(s)), s)
	}
	return f.fixed(amount, s)
}

// Dehydrate saves a decimal string, or minor units; other text is kept for the rules.
func (f *MoneyInput) Dehydrate(value any, s *Scope) (any, bool) {
	amount, ok := toFloat(value)
	if !ok {
		return emptyToNull(value), f.keep(s)
	}
	if f.minorUnits {
		return int64(roundHalfUp(amount*math.Pow10(f.decimals(s)), 0)), f.keep(s)
	}
	return f.fixed(amount, s), f.keep(s)
}

// normalize reads typed text as a number, so the bounds compare amounts.
func (f *MoneyInput) normalize(value any) any { return numberInput(value, false) }

// Rules are `numeric`, the currency's decimal places and the bounds.
func (f *MoneyInput) Rules(s *Scope) FieldRules {
	decimals := f.decimals(s)
	own := []Rule{
		NewRule("numeric", rule.Numeric),
		NewRule("decimal:0,"+strconv.Itoa(decimals), rule.DecimalBetween(0, decimals)),
	}
	if f.minValue != nil {
		own = append(own, NewRule("min:"+phpFloat(*f.minValue), rule.Min(*f.minValue)))
	}
	if f.maxValue != nil {
		own = append(own, NewRule("max:"+phpFloat(*f.maxValue), rule.Max(*f.maxValue)))
	}
	return f.baseRules(s, own...)
}

// currencyDecimals is a currency's minor unit digits (ISO 4217; unknown codes have 2).
func currencyDecimals(code string) int {
	switch strings.ToUpper(code) {
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "CLF", "UYW":
		return 4
	}
	return 2
}

// roundHalfUp rounds to places decimals, halves away from zero (PHP's round()).
func roundHalfUp(value float64, places int) float64 {
	scale := math.Pow10(places)
	text := strconv.FormatFloat(value*scale, 'f', 6, 64)
	scaled, _ := strconv.ParseFloat(text, 64)
	return math.Round(scaled) / scale
}

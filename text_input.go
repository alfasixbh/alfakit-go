package alfakit

import (
	"strconv"
	"strings"

	"go.laravel.com/validation/rule"
)

// defaultTelRegex is the pattern a phone number input checks without TelRegex (PHP's).
const defaultTelRegex = `/^[+]*[(]{0,1}[0-9]{1,4}[)]{0,1}[-\s\.\/0-9]*$/`

// TextInput is a one-line input: text, email, password, number, URL or phone number.
// PHP: Forms\Components\TextInput.
type TextInput struct {
	fieldBase[*TextInput]
	affixes[*TextInput]
	translatable

	inputType       string
	email           bool
	password        bool
	numeric         bool
	integer         bool
	tel             bool
	url             bool
	revealable      bool
	telRegex        string
	minLength       *int
	maxLength       *int
	minValue        *float64
	maxValue        *float64
	step            any
	mask            string
	autocomplete    string
	autocapitalize  string
	copyable        bool
	copyMessage     string
	copyDuration    *int
	inputMode       string
	datalist        []string
	trim            bool
	stripCharacters []string
}

// NewTextInput returns a text input for a state path.
func NewTextInput(name string) *TextInput {
	f := &TextInput{inputType: "text"}
	f.fieldBase = newFieldBase(f, name)
	f.affixSelf = f
	return f
}

// ComponentType is "TextInput".
func (f *TextInput) ComponentType() string { return "TextInput" }

// Email validates an email address.
func (f *TextInput) Email() *TextInput { f.email = true; return f }

// Password hides what is typed.
func (f *TextInput) Password() *TextInput { f.password = true; return f }

// Revealable lets the user show a password.
func (f *TextInput) Revealable() *TextInput { f.revealable = true; return f }

// Autocomplete is the browser's autocomplete hint (`new-password`, `off`).
func (f *TextInput) Autocomplete(value string) *TextInput { f.autocomplete = value; return f }

// Autocapitalize is the mobile keyboard's capitalisation (`words`, `sentences`, `off`).
func (f *TextInput) Autocapitalize(value string) *TextInput { f.autocapitalize = value; return f }

// URL validates an http(s) URL.
func (f *TextInput) URL() *TextInput { f.url = true; return f }

// Tel is a phone number input, validated with PHP's phone pattern or TelRegex.
func (f *TextInput) Tel() *TextInput { f.tel = true; return f }

// TelRegex validates a phone number with a regular expression (PHP delimiters allowed).
func (f *TextInput) TelRegex(pattern string) *TextInput { f.telRegex = pattern; return f }

// Numeric accepts a number and saves it as one.
func (f *TextInput) Numeric() *TextInput { f.numeric = true; return f }

// Integer accepts a whole number and saves it as one.
func (f *TextInput) Integer() *TextInput { f.integer = true; return f }

// Type is the HTML input type when no other option sets it (`search`, `color`…).
func (f *TextInput) Type(inputType string) *TextInput { f.inputType = inputType; return f }

// MinLength is the fewest characters accepted.
func (f *TextInput) MinLength(length int) *TextInput { f.minLength = &length; return f }

// MaxLength is the most characters accepted.
func (f *TextInput) MaxLength(length int) *TextInput { f.maxLength = &length; return f }

// Length is the exact number of characters.
func (f *TextInput) Length(length int) *TextInput {
	f.minLength, f.maxLength = &length, &length
	return f
}

// MinValue is the smallest number accepted (numeric inputs).
func (f *TextInput) MinValue(value float64) *TextInput { f.minValue = &value; return f }

// MaxValue is the largest number accepted (numeric inputs).
func (f *TextInput) MaxValue(value float64) *TextInput { f.maxValue = &value; return f }

// Step is the number input's step (a number, or "any").
func (f *TextInput) Step(value any) *TextInput {
	if n, ok := toFloat(value); ok {
		value = jsonNumber(n)
	}
	f.step = value
	return f
}

// Mask formats what is typed (`99-99`, `9,999.99`); a masked number is typed as text.
func (f *TextInput) Mask(mask string) *TextInput { f.mask = mask; return f }

// Copyable shows a button that copies the value.
func (f *TextInput) Copyable() *TextInput { f.copyable = true; return f }

// CopyMessage is the toast shown after copying, for durationMs milliseconds (0: default).
func (f *TextInput) CopyMessage(message string, durationMs int) *TextInput {
	f.copyable, f.copyMessage = true, message
	if durationMs > 0 {
		f.copyDuration = &durationMs
	}
	return f
}

// InputMode is the mobile keyboard to show (`numeric`, `decimal`, `email`…).
func (f *TextInput) InputMode(mode string) *TextInput { f.inputMode = mode; return f }

// Datalist suggests values while typing.
func (f *TextInput) Datalist(options ...string) *TextInput { f.datalist = options; return f }

// Trim removes surrounding spaces before saving.
func (f *TextInput) Trim() *TextInput { f.trim = true; return f }

// StripCharacters removes characters before saving (`,` from `1,000`).
func (f *TextInput) StripCharacters(characters ...string) *TextInput {
	f.stripCharacters = characters
	return f
}

// Translatable edits the text once per locale; the state is a map of locale to text.
func (f *TextInput) Translatable(locales ...string) *TextInput { f.setLocales(locales); return f }

// RequiredLocales are the locales a required translatable field needs (default: the first).
func (f *TextInput) RequiredLocales(locales ...string) *TextInput {
	f.requiredLocales = locales
	return f
}

func (f *TextInput) isNumber() bool { return f.numeric || f.integer }

// InputType is the HTML input type the options give.
func (f *TextInput) InputType() string {
	switch {
	case f.email:
		return "email"
	case f.password:
		return "password"
	case f.isNumber() && f.mask != "":
		return "text"
	case f.isNumber():
		return "number"
	case f.tel:
		return "tel"
	case f.url:
		return "url"
	}
	return f.inputType
}

func (f *TextInput) resolvedInputMode() string {
	if f.inputMode != "" || f.mask == "" {
		return f.inputMode
	}
	switch {
	case f.integer:
		return "numeric"
	case f.numeric:
		return "decimal"
	}
	return ""
}

// ToSchema is the input in the schema contract.
func (f *TextInput) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("TextInput", c.Scope)
	m["inputType"] = f.InputType()
	putBool(m, "revealable", f.revealable)
	putInt(m, "minLength", f.minLength)
	putInt(m, "maxLength", f.maxLength)
	putValue(m, "min", number(f.minValue))
	putValue(m, "max", number(f.maxValue))
	putValue(m, "step", f.step)
	putString(m, "mask", f.mask)
	putString(m, "autocomplete", f.autocomplete)
	if f.copyable {
		m["copyable"] = true
		putString(m, "copyMessage", f.copyMessage)
		putInt(m, "copyMessageDuration", f.copyDuration)
	}
	putString(m, "inputMode", f.resolvedInputMode())
	if len(f.datalist) > 0 {
		m["datalist"] = f.datalist
	}
	putString(m, "autocapitalize", f.autocapitalize)
	f.affixSchema(m)
	f.translatableSchema(m, f.IsRequired(c.Scope))
	return m
}

// DefaultState is the default, or null (a map of locales for a translatable input).
func (f *TextInput) DefaultState(*Scope) any {
	if f.isTranslatable() {
		return f.hydrateLocales(f.baseDefault(nil))
	}
	return f.baseDefault(nil)
}

// Hydrate reads the record's value.
func (f *TextInput) Hydrate(r *Record, _ *Scope) any {
	if f.isTranslatable() {
		return f.hydrateLocales(r.Get(f.StatePath()))
	}
	return r.Get(f.StatePath())
}

// Dehydrate saves numbers as numbers and an empty input as null.
func (f *TextInput) Dehydrate(value any, s *Scope) (any, bool) {
	if f.isTranslatable() {
		return f.dehydrateLocales(value, f.dehydrateOne), f.keep(s)
	}
	return f.dehydrateOne(value), f.keep(s)
}

func (f *TextInput) dehydrateOne(value any) any {
	text, ok := value.(string)
	if !ok {
		return value
	}
	for _, characters := range f.stripCharacters {
		text = strings.ReplaceAll(text, characters, "")
	}
	if f.trim {
		text = strings.TrimSpace(text)
	}
	if text == "" {
		return nil
	}
	if f.isNumber() {
		return numberInput(text, f.integer)
	}
	return text
}

// normalize turns a numeric input's text into a number before validation, so size rules
// compare values rather than characters.
func (f *TextInput) normalize(value any) any {
	if f.isNumber() && !f.isTranslatable() {
		if text, ok := value.(string); ok {
			for _, characters := range f.stripCharacters {
				text = strings.ReplaceAll(text, characters, "")
			}
			value = text
		}
		return numberInput(value, f.integer)
	}
	return value
}

// Rules are the input type's rules, its lengths and bounds, then the extra rules.
func (f *TextInput) Rules(s *Scope) FieldRules {
	var own []Rule
	if f.email {
		own = append(own, NewRule("email", rule.Email))
	}
	switch {
	case f.integer:
		own = append(own, NewRule("integer", rule.Integer))
	case f.numeric:
		own = append(own, NewRule("numeric", rule.Numeric))
	default:
		own = append(own, NewRule("string", rule.String))
	}
	if f.tel {
		pattern := f.telRegex
		if pattern == "" {
			pattern = defaultTelRegex
		}
		own = append(own, NewRule("regex:"+pattern, rule.Regex(goRegex(pattern))))
	}
	if f.url {
		own = append(own, NewRule("url", rule.URL))
	}
	if !f.isNumber() && f.InputType() != "number" {
		if f.minLength != nil {
			own = append(own, NewRule("min:"+strconv.Itoa(*f.minLength), rule.Min(*f.minLength)))
		}
		if f.maxLength != nil {
			own = append(own, NewRule("max:"+strconv.Itoa(*f.maxLength), rule.Max(*f.maxLength)))
		}
	}
	if f.minValue != nil {
		own = append(own, NewRule("min:"+formatNumber(*f.minValue), rule.Min(*f.minValue)))
	}
	if f.maxValue != nil {
		own = append(own, NewRule("max:"+formatNumber(*f.maxValue), rule.Max(*f.maxValue)))
	}
	return f.translatableRules(f.baseRules(s, own...))
}

// number is a bound as JSON: whole numbers without a fraction, as PHP writes them.
func number(value *float64) any {
	if value == nil {
		return nil
	}
	return jsonNumber(*value)
}

// jsonNumber is a number as PHP's json_encode writes it: 1.0 as 1.
func jsonNumber(value float64) any {
	if value == float64(int64(value)) && value < 9e15 && value > -9e15 {
		return int64(value)
	}
	return value
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// toFloat reads a number of any Go numeric type, or numeric text.
func toFloat(value any) (float64, bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case int32:
		return float64(v), true
	case uint64:
		return float64(v), true
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n, err == nil
	case []byte:
		n, err := strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
		return n, err == nil
	}
	return 0, false
}

// numberInput reads a number typed as text; other text stays as it is for the rules to
// refuse.
func numberInput(value any, integer bool) any {
	text, ok := value.(string)
	if !ok {
		return value
	}
	text = strings.TrimSpace(text)
	if integer {
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return n
		}
		return value
	}
	if n, err := strconv.ParseInt(text, 10, 64); err == nil {
		return n
	}
	if n, err := strconv.ParseFloat(text, 64); err == nil {
		return n
	}
	return value
}

// goRegex turns a PHP pattern (`/^[0-9]+$/`) into Go's syntax.
func goRegex(pattern string) string {
	if len(pattern) >= 2 && pattern[0] == '/' {
		if end := strings.LastIndexByte(pattern, '/'); end > 0 {
			flags := pattern[end+1:]
			body := pattern[1:end]
			if strings.Contains(flags, "i") {
				return "(?i)" + body
			}
			return body
		}
	}
	return pattern
}

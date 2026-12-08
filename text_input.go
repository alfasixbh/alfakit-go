package alfakit

import (
	"strconv"
	"strings"

	"go.laravel.com/validation/rule"
)

// TextInput is a one-line input: text, email, password, number, URL or phone number.
// PHP: Forms\Components\TextInput.
type TextInput struct {
	fieldBase[*TextInput]

	inputType    string
	integer      bool
	minLength    *int
	maxLength    *int
	minValue     *float64
	maxValue     *float64
	step         *float64
	revealable   bool
	autocomplete string
	telRegex     string
	trim         bool
}

// NewTextInput returns a text input for a state path.
func NewTextInput(name string) *TextInput {
	f := &TextInput{inputType: "text"}
	f.fieldBase = newFieldBase(f, name)
	return f
}

// ComponentType is "TextInput".
func (f *TextInput) ComponentType() string { return "TextInput" }

// Email validates an email address.
func (f *TextInput) Email() *TextInput { f.inputType = "email"; return f }

// Password hides what is typed.
func (f *TextInput) Password() *TextInput { f.inputType = "password"; return f }

// Revealable lets the user show a password.
func (f *TextInput) Revealable() *TextInput { f.revealable = true; return f }

// Autocomplete is the browser's autocomplete hint (`new-password`, `off`).
func (f *TextInput) Autocomplete(value string) *TextInput { f.autocomplete = value; return f }

// URL validates an http(s) URL.
func (f *TextInput) URL() *TextInput { f.inputType = "url"; return f }

// Tel is a phone number input.
func (f *TextInput) Tel() *TextInput { f.inputType = "tel"; return f }

// TelRegex validates a phone number with a regular expression (PHP delimiters allowed).
func (f *TextInput) TelRegex(pattern string) *TextInput { f.telRegex = pattern; return f }

// Numeric accepts a number and saves it as one.
func (f *TextInput) Numeric() *TextInput { f.inputType = "number"; return f }

// Integer accepts a whole number and saves it as one.
func (f *TextInput) Integer() *TextInput { f.inputType, f.integer = "number", true; return f }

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

// Step is the number input's step.
func (f *TextInput) Step(value float64) *TextInput { f.step = &value; return f }

// Trim removes surrounding spaces before saving.
func (f *TextInput) Trim() *TextInput { f.trim = true; return f }

// ToSchema is the input in the schema contract.
func (f *TextInput) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("TextInput", c.Scope)
	m["inputType"] = f.inputType
	putInt(m, "minLength", f.minLength)
	putInt(m, "maxLength", f.maxLength)
	if f.inputType == "number" {
		putValue(m, "min", number(f.minValue))
		putValue(m, "max", number(f.maxValue))
		putValue(m, "step", number(f.step))
	}
	putBool(m, "revealable", f.revealable)
	putString(m, "autocomplete", f.autocomplete)
	return m
}

// DefaultState is the default, or null.
func (f *TextInput) DefaultState(*Scope) any { return f.baseDefault(nil) }

// Hydrate reads the record's value.
func (f *TextInput) Hydrate(r *Record, _ *Scope) any { return r.Get(f.name) }

// Dehydrate saves numbers as numbers and an empty input as null.
func (f *TextInput) Dehydrate(value any, s *Scope) (any, bool) {
	if text, ok := value.(string); ok {
		if f.trim {
			text = strings.TrimSpace(text)
		}
		if text == "" {
			return nil, f.keep(s)
		}
		value = text
	}
	if f.inputType == "number" {
		value = numberInput(value, f.integer)
	}
	return value, f.keep(s)
}

// normalize turns a numeric input's text into a number before validation, so size rules
// compare values rather than characters.
func (f *TextInput) normalize(value any) any {
	if f.inputType == "number" {
		return numberInput(value, f.integer)
	}
	return value
}

// Rules are the input type's rules, its lengths and bounds, then the extra rules.
func (f *TextInput) Rules(s *Scope) FieldRules {
	var own []Rule
	switch {
	case f.integer:
		own = append(own, NewRule("integer", rule.Integer))
	case f.inputType == "number":
		own = append(own, NewRule("numeric", rule.Numeric))
	case f.inputType == "email":
		own = append(own, NewRule("email", rule.Email), NewRule("string", rule.String))
	case f.inputType == "url":
		own = append(own, NewRule("string", rule.String), NewRule("url", rule.URL))
	case f.inputType == "tel" && f.telRegex != "":
		own = append(own, NewRule("string", rule.String), NewRule("regex:"+f.telRegex, rule.Regex(goRegex(f.telRegex))))
	default:
		own = append(own, NewRule("string", rule.String))
	}
	if f.inputType == "number" {
		if f.minValue != nil {
			own = append(own, NewRule("min:"+formatNumber(*f.minValue), rule.Min(*f.minValue)))
		}
		if f.maxValue != nil {
			own = append(own, NewRule("max:"+formatNumber(*f.maxValue), rule.Max(*f.maxValue)))
		}
	}
	if f.minLength != nil {
		own = append(own, NewRule("min:"+strconv.Itoa(*f.minLength), rule.Min(*f.minLength)))
	}
	if f.maxLength != nil {
		own = append(own, NewRule("max:"+strconv.Itoa(*f.maxLength), rule.Max(*f.maxLength)))
	}
	return f.baseRules(s, own...)
}

// number is a bound as JSON: whole numbers without a fraction, as PHP writes them.
func number(value *float64) any {
	if value == nil {
		return nil
	}
	if *value == float64(int64(*value)) {
		return int64(*value)
	}
	return *value
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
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

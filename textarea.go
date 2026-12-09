package alfakit

import (
	"strconv"
	"strings"

	"go.laravel.com/validation/rule"
)

// Textarea is a multi-line text input. PHP: Forms\Components\Textarea.
type Textarea struct {
	fieldBase[*Textarea]
	translatable

	trim      bool
	rows      *int
	cols      *int
	minLength *int
	maxLength *int
	autosize  bool
}

// NewTextarea returns a textarea for a state path.
func NewTextarea(name string) *Textarea {
	f := &Textarea{}
	f.fieldBase = newFieldBase(f, name)
	return f
}

// ComponentType is "Textarea".
func (f *Textarea) ComponentType() string { return "Textarea" }

// Rows is the visible height in lines.
func (f *Textarea) Rows(rows int) *Textarea { f.rows = &rows; return f }

// Cols is the visible width in characters.
func (f *Textarea) Cols(cols int) *Textarea { f.cols = &cols; return f }

// MinLength is the fewest characters accepted.
func (f *Textarea) MinLength(length int) *Textarea { f.minLength = &length; return f }

// MaxLength is the most characters accepted.
func (f *Textarea) MaxLength(length int) *Textarea { f.maxLength = &length; return f }

// Length is the exact number of characters.
func (f *Textarea) Length(length int) *Textarea {
	f.minLength, f.maxLength = &length, &length
	return f
}

// Trim removes surrounding spaces before saving.
func (f *Textarea) Trim() *Textarea { f.trim = true; return f }

// DisableGrammarly turns off the Grammarly browser extension in the textarea.
func (f *Textarea) DisableGrammarly() *Textarea {
	return f.ExtraInputAttributes(Map{"data-gramm": "false", "data-gramm_editor": "false", "data-enable-grammarly": "false"})
}

// Translatable edits the text once per locale; the state is a map of locale to text.
func (f *Textarea) Translatable(locales ...string) *Textarea { f.setLocales(locales); return f }

// RequiredLocales are the locales a required translatable field needs (default: the first).
func (f *Textarea) RequiredLocales(locales ...string) *Textarea {
	f.requiredLocales = locales
	return f
}

// Autosize grows the textarea with its content.
func (f *Textarea) Autosize() *Textarea { f.autosize = true; return f }

// ToSchema is the textarea in the schema contract.
func (f *Textarea) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("Textarea", c.Scope)
	putInt(m, "rows", f.rows)
	putInt(m, "cols", f.cols)
	putInt(m, "minLength", f.minLength)
	putInt(m, "maxLength", f.maxLength)
	putBool(m, "autosize", f.autosize)
	f.translatableSchema(m, f.IsRequired(c.Scope))
	return m
}

// DefaultState is the default, or null (a map of locales for a translatable textarea).
func (f *Textarea) DefaultState(*Scope) any {
	if f.isTranslatable() {
		return f.hydrateLocales(f.baseDefault(nil))
	}
	return f.baseDefault(nil)
}

// Hydrate reads the record's value.
func (f *Textarea) Hydrate(r *Record, _ *Scope) any {
	if f.isTranslatable() {
		return f.hydrateLocales(r.Get(f.StatePath()))
	}
	return r.Get(f.StatePath())
}

// Dehydrate saves an empty textarea as null.
func (f *Textarea) Dehydrate(value any, s *Scope) (any, bool) {
	if f.isTranslatable() {
		return f.dehydrateLocales(value, f.dehydrateOne), f.keep(s)
	}
	return f.dehydrateOne(value), f.keep(s)
}

func (f *Textarea) dehydrateOne(value any) any {
	if text, ok := value.(string); ok {
		if f.trim {
			text = strings.TrimSpace(text)
		}
		if text == "" {
			return nil
		}
		return text
	}
	return value
}

// Rules are `string`, the lengths, then the extra rules.
func (f *Textarea) Rules(s *Scope) FieldRules {
	own := []Rule{NewRule("string", rule.String)}
	if f.minLength != nil {
		own = append(own, NewRule("min:"+strconv.Itoa(*f.minLength), rule.Min(*f.minLength)))
	}
	if f.maxLength != nil {
		own = append(own, NewRule("max:"+strconv.Itoa(*f.maxLength), rule.Max(*f.maxLength)))
	}
	return f.translatableRules(f.baseRules(s, own...))
}

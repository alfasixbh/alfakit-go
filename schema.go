package alfakit

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Kind is the kind of value a field or column holds in the database.
type Kind int

const (
	Text Kind = iota
	Bool
)

// Option is one choice of a Select.
type Option struct{ Value, Label string }

type widget int

const (
	textInput widget = iota
	textarea
	selectInput
	toggle
)

// Field is one form field. Build it with TextInput, Textarea, Select or Toggle.
type Field struct {
	Name      string
	Label     string
	Required  bool
	MaxLength int
	Options   []Option
	widget    widget
}

func TextInput(name, label string) Field { return Field{Name: name, Label: label, widget: textInput} }
func Textarea(name, label string) Field  { return Field{Name: name, Label: label, widget: textarea} }
func Toggle(name, label string) Field    { return Field{Name: name, Label: label, widget: toggle} }

func Select(name, label string, options ...Option) Field {
	return Field{Name: name, Label: label, Options: options, widget: selectInput}
}

func (f Field) MarkRequired() Field  { f.Required = true; return f }
func (f Field) Max(length int) Field { f.MaxLength = length; return f }

func (f Field) kind() Kind {
	if f.widget == toggle {
		return Bool
	}
	return Text
}

// schema is the field in AlfaKit's schema contract.
func (f Field) schema() map[string]any {
	s := map[string]any{"key": f.Name, "name": f.Name, "statePath": f.Name, "label": f.Label}

	switch f.widget {
	case textInput:
		s["type"], s["inputType"] = "TextInput", "text"
		if f.MaxLength > 0 {
			s["maxLength"] = f.MaxLength
		}
	case textarea:
		s["type"] = "Textarea"
	case selectInput:
		options := make([]map[string]string, 0, len(f.Options))
		for _, o := range f.Options {
			options = append(options, map[string]string{"value": o.Value, "label": o.Label})
		}
		s["type"], s["options"], s["selectablePlaceholder"] = "Select", options, true
	case toggle:
		s["type"], s["inline"] = "Toggle", true
	}

	if f.Required {
		s["required"] = true
	}

	return s
}

func (f Field) defaultState() any {
	if f.kind() == Bool {
		return false
	}
	return nil
}

// validate reads the submitted value, checks it and returns it as it is stored, or the first
// rule that fails, worded as Laravel words it.
func (f Field) validate(input any) (any, string) {
	attribute := strings.ToLower(f.Label)

	if f.kind() == Bool {
		flag, _ := input.(bool)
		return flag, ""
	}

	var text string
	switch value := input.(type) {
	case nil:
	case string:
		text = strings.TrimSpace(value)
	case float64:
		text = fmt.Sprint(value)
	default:
		return nil, fmt.Sprintf("The %s field must be a string.", attribute)
	}

	if text == "" {
		if f.Required {
			return nil, fmt.Sprintf("The %s field is required.", attribute)
		}
		return nil, ""
	}

	if f.MaxLength > 0 && utf8.RuneCountInString(text) > f.MaxLength {
		return nil, fmt.Sprintf("The %s field must not be greater than %d characters.", attribute, f.MaxLength)
	}

	if f.widget == selectInput && !slices.ContainsFunc(f.Options, func(o Option) bool { return o.Value == text }) {
		return nil, fmt.Sprintf("The selected %s is invalid.", attribute)
	}

	return text, ""
}

// Column is one table column.
type Column struct {
	Name       string
	Label      string
	Sortable   bool
	Searchable bool
}

func TextColumn(name, label string) Column { return Column{Name: name, Label: label} }

func (c Column) MarkSortable() Column   { c.Sortable = true; return c }
func (c Column) MarkSearchable() Column { c.Searchable = true; return c }

func (c Column) schema() map[string]any {
	s := map[string]any{"type": "TextColumn", "name": c.Name, "label": c.Label}
	if c.Sortable {
		s["sortable"] = true
	}
	return s
}

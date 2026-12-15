package alfakit

import (
	"context"
	"encoding/json"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// UI text of the collection fields: translation keys, resolved with the scope's translator.
const (
	keyValueKeyLabel   = phraseMark + "forms.key_value.key"
	keyValueValueLabel = phraseMark + "forms.key_value.value"
	keyValueAddRow     = phraseMark + "forms.key_value.add"
	keyValueLocked     = phraseMark + "forms.key_value.locked"
)

// TagsInput is a list of short texts typed one by one, stored as a JSON list (or, with
// Separator, as text). PHP: Forms\Components\TagsInput.
type TagsInput struct {
	fieldBase[*TagsInput]

	suggestions []string
	splitKeys   []string
	color       string
	reorderable bool
	tagPrefix   string
	tagSuffix   string
	separator   string
	trim        bool
	nestedRules []Rule
}

// NewTagsInput returns a tags input for a state path.
func NewTagsInput(name string) *TagsInput {
	f := &TagsInput{splitKeys: []string{"Enter", ","}}
	f.fieldBase = newFieldBase(f, name)
	return f
}

// ComponentType is "TagsInput".
func (f *TagsInput) ComponentType() string { return "TagsInput" }

// Suggestions are offered while typing.
func (f *TagsInput) Suggestions(suggestions ...string) *TagsInput {
	f.suggestions = suggestions
	return f
}

// SplitKeys end a tag (default Enter and `,`).
func (f *TagsInput) SplitKeys(keys ...string) *TagsInput { f.splitKeys = keys; return f }

// Color is the tags' color.
func (f *TagsInput) Color(color string) *TagsInput { f.color = color; return f }

// Reorderable lets the user drag tags.
func (f *TagsInput) Reorderable() *TagsInput { f.reorderable = true; return f }

// TagPrefix is shown before each tag.
func (f *TagsInput) TagPrefix(prefix string) *TagsInput { f.tagPrefix = prefix; return f }

// TagSuffix is shown after each tag.
func (f *TagsInput) TagSuffix(suffix string) *TagsInput { f.tagSuffix = suffix; return f }

// Separator stores the tags as text joined by it (`php,go`) rather than a JSON list.
func (f *TagsInput) Separator(separator string) *TagsInput { f.separator = separator; return f }

// Trim removes surrounding spaces from each tag.
func (f *TagsInput) Trim() *TagsInput { f.trim = true; return f }

// NestedRecursiveRules check each tag (`min:2`).
func (f *TagsInput) NestedRecursiveRules(rules ...Rule) *TagsInput {
	f.nestedRules = append(f.nestedRules, rules...)
	return f
}

// ToSchema is the tags input in the schema contract.
func (f *TagsInput) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("TagsInput", c.Scope)
	if len(f.suggestions) > 0 {
		m["suggestions"] = f.suggestions
	}
	m["splitKeys"] = list(f.splitKeys)
	putString(m, "color", f.color)
	putBool(m, "reorderable", f.reorderable)
	putString(m, "tagPrefix", f.tagPrefix)
	putString(m, "tagSuffix", f.tagSuffix)
	return m
}

func (f *TagsInput) tags(value any) []any {
	tags := []any{}
	for _, item := range toList(value) {
		var tag string
		switch v := item.(type) {
		case string:
			tag = v
		case nil, map[string]any, []any, bool:
			continue
		default:
			tag, _ = textOf(v)
		}
		if f.trim {
			tag = strings.TrimSpace(tag)
		}
		if strings.TrimSpace(tag) != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

// DefaultState is the default, or an empty list.
func (f *TagsInput) DefaultState(*Scope) any { return f.baseDefault([]any{}) }

// Hydrate reads the stored list (its JSON, or text split by the separator).
func (f *TagsInput) Hydrate(r *Record, _ *Scope) any {
	value := r.Get(f.StatePath())
	if text, ok := value.(string); ok && f.separator != "" && !strings.HasPrefix(strings.TrimSpace(text), "[") {
		if text == "" {
			return []any{}
		}
		tags := []any{}
		for _, tag := range strings.Split(text, f.separator) {
			tags = append(tags, tag)
		}
		return tags
	}
	return toList(value)
}

// Dehydrate saves the tags without blanks, as a list or joined text.
func (f *TagsInput) Dehydrate(value any, s *Scope) (any, bool) {
	tags := f.tags(value)
	if f.separator != "" {
		parts := make([]string, len(tags))
		for i, tag := range tags {
			parts[i] = tag.(string)
		}
		return strings.Join(parts, f.separator), f.keep(s)
	}
	return tags, f.keep(s)
}

// Rules are `array`, and the nested rules on each tag.
func (f *TagsInput) Rules(s *Scope) FieldRules {
	own := []Rule{NewRule("array", isArray)}
	if len(f.nestedRules) > 0 {
		own = append(own, Rule{Check: eachItem(s, f.labelIn(s), f.nestedRules)})
	}
	return f.baseRules(s, own...)
}

// eachItem checks every item of a list with rules; the message names the field.
func eachItem(s *Scope, label string, rules []Rule) validation.Rule {
	return rule.Func(func(ctx context.Context, field validation.Field) error {
		items, _ := field.Value.([]any)
		for _, item := range items {
			failed, err := ValidateIn(ctx, translatorOf(s), map[string]any{"item": item}, map[string]FieldRules{"item": {Label: label, Rules: rules}})
			if err != nil {
				return err
			}
			if messages := FirstMessages(failed); messages["item"] != "" {
				return &validation.Failure{Rule: "each", Message: messages["item"]}
			}
		}
		return nil
	})
}

// KeyValue edits a map of text keys to text values as rows, stored as a JSON object.
// PHP: Forms\Components\KeyValue.
type KeyValue struct {
	fieldBase[*KeyValue]

	keyLabel         string
	valueLabel       string
	keyPlaceholder   string
	valuePlaceholder string
	addActionLabel   string
	addable          bool
	deletable        bool
	reorderable      bool
	editableKeys     bool
	editableValues   bool
}

// NewKeyValue returns a key-value editor for a state path.
func NewKeyValue(name string) *KeyValue {
	f := &KeyValue{keyLabel: keyValueKeyLabel, valueLabel: keyValueValueLabel, addActionLabel: keyValueAddRow,
		addable: true, deletable: true, editableKeys: true, editableValues: true}
	f.fieldBase = newFieldBase(f, name)
	return f
}

// ComponentType is "KeyValue".
func (f *KeyValue) ComponentType() string { return "KeyValue" }

// KeyLabel is the key column's heading (default "Key").
func (f *KeyValue) KeyLabel(label string) *KeyValue { f.keyLabel = label; return f }

// ValueLabel is the value column's heading (default "Value").
func (f *KeyValue) ValueLabel(label string) *KeyValue { f.valueLabel = label; return f }

// KeyPlaceholder is shown in empty key inputs.
func (f *KeyValue) KeyPlaceholder(text string) *KeyValue { f.keyPlaceholder = text; return f }

// ValuePlaceholder is shown in empty value inputs.
func (f *KeyValue) ValuePlaceholder(text string) *KeyValue { f.valuePlaceholder = text; return f }

// AddActionLabel is the add button's label (default "Add row").
func (f *KeyValue) AddActionLabel(label string) *KeyValue { f.addActionLabel = label; return f }

// Addable(false) stops the user adding rows (checked on the server too).
func (f *KeyValue) Addable(addable bool) *KeyValue { f.addable = addable; return f }

// Deletable(false) stops the user deleting rows (checked on the server too).
func (f *KeyValue) Deletable(deletable bool) *KeyValue { f.deletable = deletable; return f }

// Reorderable lets the user drag rows.
func (f *KeyValue) Reorderable() *KeyValue { f.reorderable = true; return f }

// EditableKeys(false) locks the keys (checked on the server too).
func (f *KeyValue) EditableKeys(editable bool) *KeyValue { f.editableKeys = editable; return f }

// EditableValues(false) locks the values (checked on the server too).
func (f *KeyValue) EditableValues(editable bool) *KeyValue { f.editableValues = editable; return f }

// ToSchema is the key-value editor in the schema contract.
func (f *KeyValue) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("KeyValue", c.Scope)
	m["keyLabel"] = translatePhrase(c.Scope, f.keyLabel)
	m["valueLabel"] = translatePhrase(c.Scope, f.valueLabel)
	putString(m, "keyPlaceholder", f.keyPlaceholder)
	putString(m, "valuePlaceholder", f.valuePlaceholder)
	m["addActionLabel"] = translatePhrase(c.Scope, f.addActionLabel)
	m["addable"] = f.addable
	m["deletable"] = f.deletable
	m["reorderable"] = f.reorderable
	m["editableKeys"] = f.editableKeys
	m["editableValues"] = f.editableValues
	return m
}

// toMap reads a key-value state: a map, rows `[{key, value}]` (blank keys dropped, the last
// duplicate wins), or its JSON.
func toMap(value any) map[string]any {
	out := map[string]any{}
	switch v := value.(type) {
	case map[string]any:
		for key, item := range v {
			if strings.TrimSpace(key) != "" {
				out[key] = item
			}
		}
	case []any:
		for _, row := range v {
			fields, ok := row.(map[string]any)
			if !ok {
				continue
			}
			var key string
			switch k := fields["key"].(type) {
			case string:
				key = k
			case nil, bool, map[string]any, []any:
				continue
			default:
				key, _ = textOf(k)
			}
			if strings.TrimSpace(key) != "" {
				out[key] = fields["value"]
			}
		}
	case string:
		var decoded any
		if json.Unmarshal([]byte(v), &decoded) == nil {
			return toMap(decoded)
		}
	case []byte:
		return toMap(string(v))
	}
	return out
}

// mapOrEmptyList is a map, or [] when empty (as PHP encodes an empty array).
func mapOrEmptyList(m map[string]any) any {
	if len(m) == 0 {
		return []any{}
	}
	return m
}

// DefaultState is the default, or [].
func (f *KeyValue) DefaultState(*Scope) any { return f.baseDefault([]any{}) }

// Hydrate reads the stored map (or its JSON).
func (f *KeyValue) Hydrate(r *Record, _ *Scope) any {
	return mapOrEmptyList(toMap(r.Get(f.StatePath())))
}

// Dehydrate saves the map (rows become keys; blank keys are dropped). An empty map is
// EmptyKeyValue: `[]` in JSON as PHP sends it, stored as `{}` by a TableSource.
func (f *KeyValue) Dehydrate(value any, s *Scope) (any, bool) {
	m := toMap(value)
	if len(m) == 0 {
		return EmptyKeyValue{}, f.keep(s)
	}
	return m, f.keep(s)
}

// EmptyKeyValue is an empty KeyValue's saved value, what an action's `call.Data` and a
// DataSource's Create/Update get for it. It encodes as `[]` (PHP's empty array, what the
// browser and PHP's fixtures carry), and a TableSource stores it as `{}`, so a JSON column
// of objects keeps holding an object (PHP's array cast stores `[]`). A non-empty KeyValue
// saves a `map[string]any`.
type EmptyKeyValue struct{}

// MarshalJSON is `[]`.
func (EmptyKeyValue) MarshalJSON() ([]byte, error) { return []byte("[]"), nil }

func (f *KeyValue) locked() bool {
	return !f.addable || !f.deletable || !f.editableKeys || !f.editableValues
}

// Rules are `array`, and the locks (no added, deleted or changed rows) against the record.
func (f *KeyValue) Rules(s *Scope) FieldRules {
	own := []Rule{NewRule("array", isArray)}
	if f.locked() && s.Record != nil {
		server := toMap(s.Record.Get(f.StatePath()))
		own = append(own, Rule{Check: rule.Func(func(_ context.Context, field validation.Field) error {
			client := toMap(field.Value)
			ok := true
			if !f.editableKeys {
				for key := range client {
					if _, known := server[key]; !known && !f.addable {
						ok = false
					}
				}
				for key := range server {
					if _, kept := client[key]; !kept && !f.deletable {
						ok = false
					}
				}
			} else if (!f.addable && len(client) > len(server)) || (!f.deletable && len(client) < len(server)) {
				ok = false
			}
			if !f.editableValues {
				for key, value := range client {
					if stored, known := server[key]; known && plainText(stored) != plainText(value) {
						ok = false
					}
				}
			}
			if !ok {
				return &validation.Failure{Rule: "key_value", Message: translatePhrase(s, keyValueLocked)}
			}
			return nil
		})})
	}
	return f.baseRules(s, own...)
}

func plainText(value any) string {
	t, _ := textOf(value)
	return t
}

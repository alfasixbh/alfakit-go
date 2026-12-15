package alfakit

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// OptionGroup is a labelled group of options (`<optgroup>`).
type OptionGroup struct {
	Label   string
	Options []Option
}

// optionEntry is an option or a group of them, in order.
type optionEntry struct {
	option Option
	group  *OptionGroup
}

// choiceOptions are the options of a choice field (Select, Radio, CheckboxList,
// ToggleButtons): values with labels, optionally in groups, with descriptions, icons,
// colors and disabled values (PHP HasOptions). Values are sent as text, as PHP sends them.
type choiceOptions[T any] struct {
	optionSelf   T
	entries      []optionEntry
	optionsUsing func(s *Scope) []Option
	descriptions map[string]string
	icons        map[string]string
	colors       map[string]string
	disabledKeys []string
	disableWhen  func(value string) bool
}

// Options are the choices, in order.
func (o *choiceOptions[T]) Options(options ...Option) T {
	o.entries = nil
	for _, option := range options {
		o.entries = append(o.entries, optionEntry{option: option})
	}
	return o.optionSelf
}

// OptionsUsing computes the choices per scope (`->options(fn (Get $get) => …)`).
func (o *choiceOptions[T]) OptionsUsing(options func(s *Scope) []Option) T {
	o.optionsUsing = options
	return o.optionSelf
}

// OptionGroups are the choices in labelled groups.
func (o *choiceOptions[T]) OptionGroups(groups ...OptionGroup) T {
	o.entries = nil
	for i := range groups {
		o.entries = append(o.entries, optionEntry{group: &groups[i]})
	}
	return o.optionSelf
}

// Descriptions are shown under the options' labels, by option value.
func (o *choiceOptions[T]) Descriptions(descriptions map[string]string) T {
	o.descriptions = descriptions
	return o.optionSelf
}

// Icons are shown beside the options, by option value.
func (o *choiceOptions[T]) Icons(icons map[string]string) T { o.icons = icons; return o.optionSelf }

// Colors are the options' colors, by option value.
func (o *choiceOptions[T]) Colors(colors map[string]string) T { o.colors = colors; return o.optionSelf }

// DisableOptions disables some options: shown, but refused.
func (o *choiceOptions[T]) DisableOptions(values ...any) T {
	for _, value := range values {
		o.disabledKeys = append(o.disabledKeys, keyString(value))
	}
	return o.optionSelf
}

// DisableOptionWhen disables the options a check accepts.
func (o *choiceOptions[T]) DisableOptionWhen(disabled func(value string) bool) T {
	o.disableWhen = disabled
	return o.optionSelf
}

// optionEntries are the options for the scope.
func (o *choiceOptions[T]) optionEntries(s *Scope) []optionEntry {
	if o.optionsUsing != nil {
		var entries []optionEntry
		for _, option := range o.optionsUsing(s) {
			entries = append(entries, optionEntry{option: option})
		}
		return entries
	}
	return translatedEntries(o.entries, s)
}

// translatedEntries resolves default labels that are translation keys (`Boolean()`'s Yes and
// No) with the scope's translator.
func translatedEntries(entries []optionEntry, s *Scope) []optionEntry {
	var out []optionEntry
	for i, entry := range entries {
		if entry.group != nil || !strings.HasPrefix(entry.option.Label, phraseMark) {
			continue
		}
		if out == nil {
			out = slices.Clone(entries)
		}
		out[i].option.Label = translatePhrase(s, entry.option.Label)
	}
	if out == nil {
		return entries
	}
	return out
}

func flatOptions(entries []optionEntry) []Option {
	var flat []Option
	for _, entry := range entries {
		if entry.group != nil {
			flat = append(flat, entry.group.Options...)
		} else {
			flat = append(flat, entry.option)
		}
	}
	return flat
}

func (o *choiceOptions[T]) isOptionDisabled(value string) bool {
	return contains(o.disabledKeys, value) || (o.disableWhen != nil && o.disableWhen(value))
}

// enabledValues are the values that may be chosen.
func (o *choiceOptions[T]) enabledValues(entries []optionEntry) []string {
	values := []string{}
	for _, option := range flatOptions(entries) {
		if value := keyString(option.Value); !o.isOptionDisabled(value) {
			values = append(values, value)
		}
	}
	return values
}

// optionDetails says which per-option details a field sends.
type optionDetails struct {
	descriptions, icons, colors bool
}

var allOptionDetails = optionDetails{true, true, true}

func (o *choiceOptions[T]) optionSchema(option Option, details optionDetails) Map {
	value := keyString(option.Value)
	m := Map{"value": value, "label": option.Label}
	if text, ok := o.descriptions[value]; ok && details.descriptions {
		m["description"] = text
	}
	if icon, ok := o.icons[value]; ok && details.icons && icon != "" {
		m["icon"] = ResolveIcon(icon)
	}
	if color, ok := o.colors[value]; ok && details.colors {
		m["color"] = color
	}
	if o.isOptionDisabled(value) {
		m["disabled"] = true
	}
	return m
}

// optionsSchema is the options in the contract: `{value, label, …}`, groups as
// `{label, options}`.
func (o *choiceOptions[T]) optionsSchema(entries []optionEntry, details optionDetails) []Map {
	out := []Map{}
	for _, entry := range entries {
		if entry.group != nil {
			items := []Map{}
			for _, option := range entry.group.Options {
				items = append(items, o.optionSchema(option, details))
			}
			out = append(out, Map{"label": entry.group.Label, "options": items})
			continue
		}
		out = append(out, o.optionSchema(entry.option, details))
	}
	return out
}

// inRule is PHP's `in:` rule over the enabled options.
func inRule(values []string) Rule {
	return NewRule("in:"+quoted(values), oneOf(values))
}

// toList reads a list state: a list, its JSON, or one value.
func toList(value any) []any {
	switch v := value.(type) {
	case nil:
		return []any{}
	case []any:
		return v
	case []string:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = item
		}
		return out
	case []byte:
		return toList(string(v))
	case string:
		if strings.HasPrefix(strings.TrimSpace(v), "[") {
			var items []any
			if err := json.Unmarshal([]byte(v), &items); err == nil {
				return items
			}
			return []any{}
		}
		if v == "" {
			return []any{}
		}
		return []any{v}
	}
	return []any{value}
}

// hydrateSingle reads a single choice; a stored boolean shows as its option's value.
func hydrateSingle(value any, boolean bool) any {
	if value == nil {
		return nil
	}
	if boolean {
		if truthy(value) {
			return "1"
		}
		return "0"
	}
	return value
}

// dehydrateSingle saves a single choice: empty is null, a boolean choice a boolean.
func dehydrateSingle(value any, boolean bool) any {
	if value == nil || value == "" {
		return nil
	}
	if boolean {
		return truthy(value)
	}
	return value
}

// quoted is a list as PHP's `in:` rule writes it: "draft","published".
func quoted(values []string) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
	}
	return strings.Join(parts, ",")
}

// oneOf accepts a value (or each value of a list) whose text is among allowed, as PHP's
// `in:` compares: the option 2 matches "2".
func oneOf(allowed []string) validation.Rule {
	return rule.Func(func(_ context.Context, field validation.Field) error {
		values, isList := field.Value.([]any)
		if !isList {
			values = []any{field.Value}
		}
		for _, value := range values {
			text, ok := textOf(value)
			if !ok || !contains(allowed, text) {
				return &validation.Failure{Rule: "in"}
			}
		}
		return nil
	})
}

// isList is PHP's `array` rule for a list.
var isList = rule.Func(func(_ context.Context, field validation.Field) error {
	if _, ok := field.Value.([]any); !ok {
		return &validation.Failure{Rule: "array"}
	}
	return nil
})

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// Timezones offers time zones by IANA name, labelled with their current UTC offset
// (`Asia/Bahrain (UTC+03:00)`). Without zones it offers every IANA zone PHP's
// `DateTimeZone::listIdentifiers()` lists (as PHP's `timezones()`), ordered by offset, then
// name; zones the system's time zone database lacks are left out.
func (o *choiceOptions[T]) Timezones(zones ...string) T {
	all := len(zones) == 0
	return o.OptionsUsing(func(s *Scope) []Option {
		now := s.Now()
		list := zones
		if all {
			list = optionLists().Timezones
		}
		type zoneOffset struct {
			name   string
			offset int
		}
		found := make([]zoneOffset, 0, len(list))
		for _, zone := range list {
			location, ok := cachedLocation(zone)
			if !ok {
				continue
			}
			_, offset := now.In(location).Zone()
			found = append(found, zoneOffset{zone, offset})
		}
		if all {
			slices.SortStableFunc(found, func(a, b zoneOffset) int {
				return cmp.Or(cmp.Compare(a.offset, b.offset), strings.Compare(a.name, b.name))
			})
		}
		options := make([]Option, 0, len(found))
		for _, zone := range found {
			offset, sign := zone.offset, "+"
			if offset < 0 {
				sign, offset = "-", -offset
			}
			label := fmt.Sprintf("%s (UTC%s%02d:%02d)", strings.ReplaceAll(zone.name, "_", " "), sign, offset/3600, offset%3600/60)
			options = append(options, Option{Value: zone.name, Label: label})
		}
		return options
	})
}

// locations are the time zones Timezones has loaded, by name (nil for unknown ones), so the
// full list is read from the system's zone database once per process.
var locations sync.Map

// cachedLocation is time.LoadLocation, remembered.
func cachedLocation(name string) (*time.Location, bool) {
	if cached, ok := locations.Load(name); ok {
		location, _ := cached.(*time.Location)
		return location, location != nil
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		location = nil
	}
	locations.Store(name, location)
	return location, location != nil
}

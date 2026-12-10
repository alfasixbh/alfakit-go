package alfakit

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"go.laravel.com/validation"
)

// Laravel's validation messages in the languages AlfaKit ships, from Laravel Lang
// (laravel-lang/lang, MIT: lang/validation/LICENSE), converted by lang/generate.php. PHP
// AlfaKit's messages come from the app's `lang/<locale>/validation.php`, which Laravel Lang
// publishes; these are the same lines, keyed as Laravel's file is (`required`,
// `max.string`). English is Laravel Go's own messages.
//
//go:embed lang/validation/*.json
var validationFiles embed.FS

var validationBundles = sync.OnceValue(func() map[string]map[string]string {
	out := map[string]map[string]string{}
	entries, err := validationFiles.ReadDir("lang/validation")
	if err != nil {
		return out
	}
	for _, entry := range entries {
		raw, err := validationFiles.ReadFile("lang/validation/" + entry.Name())
		if err != nil {
			continue
		}
		var lines map[string]string
		if json.Unmarshal(raw, &lines) == nil {
			out[strings.TrimSuffix(entry.Name(), ".json")] = lines
		}
	}
	return out
})

// ValidationMessage is Laravel's message template for a failed rule in the translator's
// language (`حقل :attribute مطلوب.` for `required` in Arabic), the line for the value's
// kind first (`max.string`), as Laravel looks it up. ok is false when the language has no
// line: Laravel Go's English message stands.
func (t Translator) ValidationMessage(failedRule string, kind validation.Kind) (string, bool) {
	all := validationBundles()
	lines, found := all[t.Locale()]
	if !found {
		language, _, _ := strings.Cut(t.Locale(), "_")
		lines = all[language]
	}
	if lines == nil || failedRule == "" {
		return "", false
	}
	if line, ok := lines[failedRule+"."+kindKey(kind)]; ok {
		return line, true
	}
	line, ok := lines[failedRule]
	return line, ok
}

// kindKey is the suffix of Laravel's size messages for a kind (`max.numeric`).
func kindKey(kind validation.Kind) string {
	switch kind {
	case validation.Number:
		return "numeric"
	case validation.List:
		return "array"
	case validation.Upload:
		return "file"
	}
	return "string"
}

// translatedRule reports an inner rule's failures with the translator's message template;
// Laravel Go still fills in `:attribute` (the field's label) and the rule's placeholders.
// A failure that has a message of its own (AlfaKit's texts, rule.Message) is kept.
//
// The validator recognises rules by the methods they have (Implicit, Bail, ResolveField,
// and EachSpec or UnwrapRules for rules that hold rules), so the wrapper has each one the
// inner rule has.
type translatedRule struct {
	inner      validation.Rule
	translator Translator
}

// translateRules wraps rules so their messages are in the translator's language. English
// keeps the rules as they are.
func translateRules(t Translator, rules []validation.Rule) []validation.Rule {
	if _, ok := validationBundles()[t.Locale()]; !ok {
		language, _, _ := strings.Cut(t.Locale(), "_")
		if _, ok := validationBundles()[language]; !ok {
			return rules
		}
	}
	out := make([]validation.Rule, 0, len(rules))
	for _, inner := range rules {
		if inner != nil {
			out = append(out, translateRule(t, inner))
		}
	}
	return out
}

func translateRule(t Translator, inner validation.Rule) validation.Rule {
	switch r := inner.(type) {
	case interface {
		EachSpec() ([]validation.Rule, string, string)
	}:
		rules, label, invalid := r.EachSpec()
		return translatedEach{rules: translateRules(t, rules), label: label, invalid: invalid}
	case interface{ UnwrapRules() []validation.Rule }:
		return translatedGroup{rules: translateRules(t, r.UnwrapRules())}
	}
	return translatedRule{inner: inner, translator: t}
}

func (r translatedRule) Validate(ctx context.Context, field validation.Field) error {
	err := r.inner.Validate(ctx, field)
	if err == nil {
		return nil
	}
	if multi, ok := err.(interface{ Unwrap() []error }); ok {
		list := multi.Unwrap()
		out := make([]error, len(list))
		for i, item := range list {
			out[i] = r.translate(item, field)
		}
		return errors.Join(out...)
	}
	return r.translate(err, field)
}

func (r translatedRule) translate(err error, field validation.Field) error {
	var failure *validation.Failure
	if !errors.As(err, &failure) || failure.Message != "" {
		return err
	}
	line, ok := r.translator.ValidationMessage(failure.Rule, field.Kind())
	if !ok {
		return err
	}
	translated := *failure
	translated.Message = line
	translated.Replace = caseVariants(line, failure.Replace)
	return &translated
}

// caseVariants adds `:Other` and `:OTHER` for each placeholder a line writes that way, as
// Laravel replaces them (Laravel Go does so for `:attribute` only).
func caseVariants(line string, replace map[string]string) map[string]string {
	out := make(map[string]string, len(replace))
	for name, value := range replace {
		out[name] = value
		if capital := upperFirst(name); capital != name && strings.Contains(line, ":"+capital) {
			out[capital] = upperFirst(value)
		}
		if upper := strings.ToUpper(name); upper != name && strings.Contains(line, ":"+upper) {
			out[upper] = strings.ToUpper(value)
		}
	}
	return out
}

func (r translatedRule) Implicit() bool {
	implicit, ok := r.inner.(interface{ Implicit() bool })
	return ok && implicit.Implicit()
}

func (r translatedRule) Bail() bool {
	bail, ok := r.inner.(interface{ Bail() bool })
	return ok && bail.Bail()
}

func (r translatedRule) ResolveField(resolve func(ptr any) string) validation.Rule {
	if resolver, ok := r.inner.(interface {
		ResolveField(func(any) string) validation.Rule
	}); ok {
		r.inner = resolver.ResolveField(resolve)
	}
	return r
}

// translatedEach is rule.Each with translated item rules.
type translatedEach struct {
	rules          []validation.Rule
	label, invalid string
}

func (translatedEach) Validate(context.Context, validation.Field) error {
	panic("alfakit: an Each rule must be used directly in a field's rules")
}

func (e translatedEach) EachSpec() ([]validation.Rule, string, string) {
	return e.rules, e.label, e.invalid
}

// translatedGroup is rule.When with translated rules.
type translatedGroup struct {
	rules []validation.Rule
}

func (translatedGroup) Validate(context.Context, validation.Field) error {
	panic("alfakit: a rule group must be used directly in a field's rules")
}

func (g translatedGroup) UnwrapRules() []validation.Rule { return g.rules }

// TranslateRules are Laravel Go rules whose messages are in the translator's language, for
// validating with Laravel Go directly (`rule.Field(&form.Email,
// alfakit.TranslateRules(t, rule.Required, rule.Email)...)`). [ValidateIn] does this for
// AlfaKit's forms.
func TranslateRules(t Translator, rules ...validation.Rule) []validation.Rule {
	return translateRules(t, rules)
}

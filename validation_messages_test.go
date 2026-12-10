package alfakit

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// laravelLang is a language's lines from lang/validation (Laravel Lang's), for expected
// messages.
func laravelLang(t *testing.T, locale string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("lang/validation/" + locale + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var lines map[string]string
	if err := json.Unmarshal(raw, &lines); err != nil {
		t.Fatal(err)
	}
	return lines
}

func fill(line string, pairs ...string) string {
	return replacePlaceholders(line, pairs)
}

// TestValidationMessagesInArabic checks that a form validated in Arabic answers Laravel
// Lang's Arabic lines, with the fields' labels and the rules' values filled in.
func TestValidationMessagesInArabic(t *testing.T) {
	ar := laravelLang(t, "ar")
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationCreate).WithTranslator(NewTranslator("ar"))
	form := NewForm(
		NewTextInput("title").Label("العنوان").Required(),
		NewTextInput("summary").Label("الملخص").MaxLength(5),
		NewTextInput("email").Label("البريد الإلكتروني").Email(),
		NewTextInput("code").Label("الرمز").MinLength(3),
		NewTextInput("qty").Label("الكمية").Integer().MaxValue(10),
		NewTagsInput("tags").Label("الوسوم").NestedRecursiveRules(NewRule("max:3", rule.Max(3))),
	)

	_, invalid, err := form.Validate(context.Background(), map[string]any{
		"title": "", "summary": "abcdefgh", "email": "not-an-email", "code": "ab", "qty": "20",
		"tags": []any{"ok", "too long"},
	}, scope)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"title":   fill(ar["required"], "attribute", "العنوان"),
		"summary": fill(ar["max.string"], "attribute", "الملخص", "max", "5"),
		"email":   fill(ar["email"], "attribute", "البريد الإلكتروني"),
		"code":    fill(ar["min.string"], "attribute", "الرمز", "min", "3"),
		"qty":     fill(ar["max.numeric"], "attribute", "الكمية", "max", "10"),
		"tags":    fill(ar["max.string"], "attribute", "الوسوم", "max", "3"),
	}
	got := FirstMessages(invalid)
	assertJSON(t, "errors", got, want)
	for path, message := range got {
		if strings.Contains(message, ":") {
			t.Errorf("%s: placeholder left in %q", path, message)
		}
		if strings.Contains(message, "The ") {
			t.Errorf("%s: English message %q", path, message)
		}
	}
}

// TestValidationMessagesFallBack checks the English fallbacks: English itself, a language
// AlfaKit doesn't ship, a rule Laravel Lang has no line for, and a message the rule sets.
func TestValidationMessagesFallBack(t *testing.T) {
	reserved := rule.Func(func(context.Context, validation.Field) error {
		return &validation.Failure{Rule: "reserved_word"}
	})
	own := rule.Func(func(context.Context, validation.Field) error {
		return &validation.Failure{Rule: "required", Message: "Pick another :attribute."}
	})
	rules := map[string]FieldRules{
		"name":  {Label: "Name", Required: true},
		"slug":  {Label: "Slug", Rules: []Rule{{Check: reserved}}},
		"title": {Label: "Title", Rules: []Rule{{Check: own}}},
	}
	data := map[string]any{"slug": "admin", "title": "x"}

	english := map[string]string{
		"name":  "The name field is required.",
		"slug":  "The slug field is invalid.",
		"title": "Pick another title.",
	}
	for _, locale := range []string{"", "en", "sw"} {
		invalid, err := ValidateIn(context.Background(), NewTranslator(locale), data, rules)
		if err != nil {
			t.Fatal(err)
		}
		assertJSON(t, "errors in "+locale, FirstMessages(invalid), english)
	}

	invalid, err := ValidateIn(context.Background(), NewTranslator("ar"), data, rules)
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "errors in ar", FirstMessages(invalid), map[string]string{
		"name":  fill(laravelLang(t, "ar")["required"], "attribute", "name"),
		"slug":  "The slug field is invalid.",
		"title": "Pick another title.",
	})
}

// TestValidationMessageLookup checks the lookup: the kind's line first, a region's own
// language (`pt_BR`), and a region falling back to its language (`ar_SA`).
func TestValidationMessageLookup(t *testing.T) {
	ar, ptBR := laravelLang(t, "ar"), laravelLang(t, "pt_BR")
	cases := []struct {
		locale, rule string
		kind         validation.Kind
		want         string
	}{
		{"ar", "max", validation.Text, ar["max.string"]},
		{"ar", "max", validation.Number, ar["max.numeric"]},
		{"ar", "max", validation.List, ar["max.array"]},
		{"ar", "max", validation.Upload, ar["max.file"]},
		{"ar", "required", validation.Number, ar["required"]},
		{"ar_SA", "email", validation.Text, ar["email"]},
		{"pt_BR", "required", validation.Text, ptBR["required"]},
	}
	for _, c := range cases {
		got, ok := NewTranslator(c.locale).ValidationMessage(c.rule, c.kind)
		if !ok || got != c.want || got == "" {
			t.Errorf("%s %s: got %q, %v; want %q", c.locale, c.rule, got, ok, c.want)
		}
	}
	if _, ok := NewTranslator("en").ValidationMessage("required", validation.Text); ok {
		t.Error("English has lines of its own; want Laravel Go's")
	}
	if _, ok := NewTranslator("ar").ValidationMessage("no_such_rule", validation.Text); ok {
		t.Error("a rule without a line was found")
	}
	for _, locale := range ShippedLocales() {
		if locale == FallbackLocale {
			continue
		}
		if _, ok := NewTranslator(locale).ValidationMessage("required", validation.Text); !ok {
			t.Errorf("%s has no validation messages", locale)
		}
	}
}

// TestTranslatedRulesKeepTheirKind checks that wrapped rules are still implicit, bail and
// grouped as the validator expects: a required field stops at `required`, and rule.Each
// and rule.When still apply to items and conditions.
func TestTranslatedRulesKeepTheirKind(t *testing.T) {
	ar := laravelLang(t, "ar")
	tr := NewTranslator("ar")
	form := struct {
		Name  string   `json:"name"`
		Tags  []string `json:"tags"`
		Email string   `json:"email"`
	}{Tags: []string{"ok", "too long"}, Email: "nope"}
	invalid, err := validation.Validate(context.Background(), &form,
		rule.Field(&form.Name, TranslateRules(tr, rule.Required, rule.Min(3))...).Label("الاسم"),
		rule.Field(&form.Tags, TranslateRules(tr, rule.Each(rule.Max(3)))...).Label("الوسوم"),
		rule.Field(&form.Email, TranslateRules(tr, rule.When(true, rule.Email))...).Label("البريد"),
	)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, failed := range invalid {
		got[failed.Field] = failed.Messages
	}
	assertJSON(t, "errors", got, map[string][]string{
		"name": {fill(ar["required"], "attribute", "الاسم")},
		// Laravel Go names an item by its path, in every language.
		"tags.1": {fill(ar["max.string"], "attribute", "tags.1", "max", "3")},
		"email":  {fill(ar["email"], "attribute", "البريد")},
	})
}

// TestValidationMessagesCapitalisePlaceholders checks `:Other` in a line (Turkish
// `missing_if`): Laravel capitalises the value, as it does `:Attribute`.
func TestValidationMessagesCapitalisePlaceholders(t *testing.T) {
	missing := rule.Func(func(context.Context, validation.Field) error {
		return &validation.Failure{Rule: "missing_if", Replace: map[string]string{"other": "durum", "value": "taslak"}}
	})
	invalid, err := ValidateIn(context.Background(), NewTranslator("tr"), map[string]any{"slug": "x"},
		map[string]FieldRules{"slug": {Label: "Kısa ad", Rules: []Rule{{Check: missing}}}})
	if err != nil {
		t.Fatal(err)
	}
	want := fill(laravelLang(t, "tr")["missing_if"], "attribute", "kısa ad", "other", "durum", "value", "taslak")
	if got := FirstMessages(invalid)["slug"]; got != want || strings.Contains(got, ":") {
		t.Errorf("got %q, want %q", got, want)
	}
}

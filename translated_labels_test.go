package alfakit

import (
	"context"
	"testing"
	"testing/fstest"

	"go.laravel.com/validation/rule"
)

// appTranslations are an app's strings as LoadTranslations reads them from a `lang`
// directory: Arabic and French JSON strings, and a `posts` group in English and Arabic.
func appTranslations(t *testing.T) *Translations {
	t.Helper()
	fsys := fstest.MapFS{
		"lang/ar.json":       {Data: []byte(`{"Published at": "تاريخ النشر", "No. of items": "عدد العناصر", "Details": "التفاصيل", "Paragraph": "فقرة"}`)},
		"lang/fr.json":       {Data: []byte(`{"Published at": "Publié le"}`)},
		"lang/en/posts.json": {Data: []byte(`{"fields": {"title": "Title", "slug": "Slug", "tags": "Tags"}, "nested": {"group": {"a": "A"}}}`)},
		"lang/ar/posts.json": {Data: []byte(`{"fields": {"title": "العنوان", "tags": "الوسوم"}, "nested": {"group": {"a": "أ"}}}`)},
		"lang/README.md":     {Data: []byte("not a language file")},
	}
	translations, err := LoadTranslations(fsys, "lang")
	if err != nil {
		t.Fatal(err)
	}
	return translations
}

// TestTranslateFollowsLaravel checks Translator.Translate against Laravel's
// Translator::get: the JSON string first (a key with dots too), then the keyed line in the
// language and in English, a whole group or a missing key returned as written, and
// `alfakit::` keys read from AlfaKit's strings.
func TestTranslateFollowsLaravel(t *testing.T) {
	app := appTranslations(t)
	ar := NewTranslator("ar").WithTranslations(app)
	cases := map[string]string{
		"Published at":                "تاريخ النشر",
		"No. of items":                "عدد العناصر",
		"posts.fields.title":          "العنوان",
		"posts.fields.slug":           "Slug", // the English line, as Laravel's fallback locale
		"posts.fields.none":           "posts.fields.none",
		"posts.nested":                "posts.nested", // a group, not a line
		"posts.nested.group":          "posts.nested.group",
		"Unknown text":                "Unknown text",
		"alfakit::forms.repeater.add": NewTranslator("ar").T("forms.repeater.add"),
	}
	for key, want := range cases {
		if got := ar.Translate(key); got != want {
			t.Errorf("Translate(%q) = %q, want %q", key, got, want)
		}
	}
	if got := NewTranslator("fr").WithTranslations(app).Translate("Published at"); got != "Publié le" {
		t.Error(got)
	}
	// JSON strings are not looked up in English: Laravel reads them in the language only.
	if got := NewTranslator("de").WithTranslations(app).Translate("Published at"); got != "Published at" {
		t.Error(got)
	}
	if got := (Translator{}).Translate("posts.fields.title"); got != "posts.fields.title" {
		t.Error("without the app's strings:", got)
	}
	if got := ar.Translate("Hello :name", "name", "Ada"); got != "Hello Ada" {
		t.Error(got)
	}
}

func TestLoadTranslationsReportsBadJSON(t *testing.T) {
	_, err := LoadTranslations(fstest.MapFS{"lang/ar.json": {Data: []byte(`{`)}}, "lang")
	if err == nil {
		t.Fatal("no error for broken JSON")
	}
}

func arabicScope(t *testing.T) *Scope {
	t.Helper()
	return NewScope("admin", PanelUser{}).WithOperation(OperationCreate).
		WithTranslator(NewTranslator("ar").WithTranslations(appTranslations(t)))
}

// labelsOf are the labels of rendered components by key, children included.
func labelsOf(components []Map) map[string]any {
	labels := map[string]any{}
	var walk func([]Map)
	walk = func(components []Map) {
		for _, c := range components {
			key, _ := c["key"].(string)
			labels[key] = c["label"]
			if children, ok := c["schema"].([]Map); ok {
				walk(children)
			}
		}
	}
	walk(components)
	return labels
}

// TestTranslateLabelOnFieldsEntriesAndLayout renders fields, entries and layout components
// in Arabic: with TranslateLabel a set key and a generated label are translated, a missing
// key stays as written, and without it a key-like label is left alone.
func TestTranslateLabelOnFieldsEntriesAndLayout(t *testing.T) {
	s := arabicScope(t)
	form := NewForm(
		NewFieldset("Details",
			NewTextInput("title").Label("posts.fields.title").TranslateLabel(),
			NewDateTimePicker("published_at").TranslateLabel(),
			NewTextInput("summary").Label("posts.fields.summary").TranslateLabel(),
			NewTextInput("slug").Label("posts.fields.title"),
		).TranslateLabel(),
	)
	got := labelsOf(Schemas(form.Components, s, ""))
	want := map[string]any{"title": "العنوان", "published_at": "تاريخ النشر", "summary": "posts.fields.summary", "slug": "posts.fields.title"}
	for key, label := range want {
		if got[key] != label {
			t.Errorf("field %s: label %v, want %q", key, got[key], label)
		}
	}
	var fieldset any
	for key, label := range got {
		if label == "التفاصيل" {
			fieldset = key
		}
	}
	if fieldset == nil {
		t.Errorf("fieldset label not translated: %v", got)
	}

	section := NewSection("Details", NewTextInput("a")).TranslateLabel()
	rendered := Schemas([]Component{section}, s, "")[0]
	if rendered["heading"] != "التفاصيل" {
		t.Errorf("section heading %v", rendered["heading"])
	}

	infolist := NewInfolist(
		NewTextEntry("title").Label("posts.fields.title").TranslateLabel(),
		NewTextEntry("published_at").TranslateLabel(),
		NewTextEntry("author.name").Label("posts.fields.title"),
	)
	entries := labelsOf(Schemas(infolist.Components, s.WithRecord(NewRecord(1, map[string]any{"title": "x"})), ""))
	for key, label := range map[string]any{"title": "العنوان", "published_at": "تاريخ النشر", "author.name": "posts.fields.title"} {
		if entries[key] != label {
			t.Errorf("entry %s: label %v, want %q", key, entries[key], label)
		}
	}

	// English has no JSON strings: the generated label stays English.
	en := NewScope("admin", PanelUser{}).WithTranslator(NewTranslator("en").WithTranslations(appTranslations(t)))
	if got := labelsOf(Schemas([]Component{NewDateTimePicker("published_at").TranslateLabel()}, en, ""))["published_at"]; got != "Published at" {
		t.Error(got)
	}
}

// TestTranslatedLabelsNameFieldsInMessages validates in Arabic: the messages name each field
// by its translated label, nested paths (tags items, a translatable field's languages, a
// repeater's fields) included.
func TestTranslatedLabelsNameFieldsInMessages(t *testing.T) {
	arLines := laravelLang(t, "ar")
	s := arabicScope(t)
	form := NewForm(
		NewTextInput("title").Label("posts.fields.title").TranslateLabel().Required(),
		NewDateTimePicker("published_at").TranslateLabel().Required(),
		NewTagsInput("tags").Label("posts.fields.tags").TranslateLabel().NestedRecursiveRules(NewRule("max:3", rule.Max(3))),
		NewTextInput("summary").Label("posts.fields.title").TranslateLabel().Translatable("en", "ar").Required(),
		NewRepeater("items").Schema(NewTextInput("name").Label("posts.fields.title").TranslateLabel().Required()),
	)
	_, invalid, err := form.Validate(context.Background(), map[string]any{
		"title": "", "published_at": nil, "tags": []any{"too long"},
		"summary": map[string]any{"en": "", "ar": ""},
		"items":   []any{map[string]any{"name": ""}},
	}, s)
	if err != nil {
		t.Fatal(err)
	}
	got := FirstMessages(invalid)
	want := map[string]string{
		"title":        fill(arLines["required"], "attribute", "العنوان"),
		"published_at": fill(arLines["required"], "attribute", "تاريخ النشر"),
		"tags":         fill(arLines["max.string"], "attribute", "الوسوم", "max", "3"),
		"summary.en":   fill(arLines["required"], "attribute", "العنوان"),
		"items.0.name": fill(arLines["required"], "attribute", "العنوان"),
	}
	for path, message := range want {
		if got[path] != message {
			t.Errorf("%s: %q, want %q", path, got[path], message)
		}
	}
}

// TestTranslateLabelOnBuilderBlocks translates a block's label in the picker and on its
// items, as PHP's Block::getItemLabel does.
func TestTranslateLabelOnBuilderBlocks(t *testing.T) {
	s := arabicScope(t).WithState(map[string]any{"content": []any{map[string]any{"type": "paragraph", "data": map[string]any{}}}})
	builder := NewBuilder("content").Blocks(
		NewBlock("paragraph").Schema(NewTextarea("text")).TranslateLabel(),
		NewBlock("quote").Label("posts.fields.title").Schema(NewTextarea("text")),
	)
	m := Schemas([]Component{builder}, s, "")[0]
	blocks := m["blocks"].([]Map)
	if blocks[0]["label"] != "فقرة" || blocks[1]["label"] != "posts.fields.title" {
		t.Errorf("block labels %v, %v", blocks[0]["label"], blocks[1]["label"])
	}
	items := m["items"].([]Map)
	if len(items) != 1 || items[0]["label"] != "فقرة" {
		t.Errorf("items %v", items)
	}
}

// TestPanelScopeReadsTheAppTranslations checks that a panel's Translations reach the scope
// of a visit in the visit's language.
func TestPanelScopeReadsTheAppTranslations(t *testing.T) {
	panel := NewPanel[fxUser]("admin").Locales("en", "ar").Translations(appTranslations(t))
	s := panel.Scope(Visit{Locale: NewLocale("ar")})
	if got := s.Translator().Translate("posts.fields.title"); got != "العنوان" {
		t.Error(got)
	}
}

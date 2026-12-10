package alfakit

import "testing"

func TestLabelFromName(t *testing.T) {
	for name, want := range map[string]string{
		"author_id":       "Author",
		"tags.name":       "Tags",
		"author.email":    "Author email",
		"cover_image_url": "Cover image URL",
		"isFeatured":      "Is featured",
		"seo_title":       "SEO title",
		"id":              "ID",
	} {
		if got := LabelFromName(name, true); got != want {
			t.Errorf("LabelFromName(%q) = %q, want %q", name, got, want)
		}
	}
	if got := LabelFromName("meta.og_title", false); got != "Og title" {
		t.Errorf("form label: %q", got)
	}
}

func TestPluralize(t *testing.T) {
	for label, want := range map[string]string{"post": "posts", "category": "categories", "person": "people", "box": "boxes", "day": "days", "FAQ": "FAQ", "blog post": "blog posts"} {
		if got := Pluralize(label); got != want {
			t.Errorf("Pluralize(%q) = %q, want %q", label, got, want)
		}
	}
}

func TestForSentence(t *testing.T) {
	if got := forSentence("Author name", "en"); got != "author name" {
		t.Error(got)
	}
	if got := forSentence("SEO title", "en"); got != "SEO title" {
		t.Error(got)
	}
	// German and Luxembourgish capitalise nouns, so labels keep their case.
	for _, locale := range []string{"de", "de_AT", "lb"} {
		if got := forSentence("Veröffentlicht am", locale); got != "Veröffentlicht am" {
			t.Error(locale, got)
		}
	}
}

package alfakit

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Words written in capitals inside generated labels (PHP Support\Labels::ACRONYMS).
var acronyms = []string{
	"api", "cc", "css", "csv", "ean", "faq", "gps", "html", "iban", "id", "ip", "isbn", "json",
	"otp", "pdf", "pin", "seo", "sku", "sms", "ssn", "swift", "uri", "url", "utc", "uuid", "ulid",
	"upc", "vat", "vin", "xml",
}

// Attributes that just name a related record: `author.name` reads as "Author".
var titleAttributes = []string{"name", "title", "label"}

var keySuffix = regexp.MustCompile(`(_id|Id|_uuid|_ulid)$`)

// LabelFromName is a label for a field, column, filter, entry or action name, as PHP's
// Labels::fromName makes it: `author_id` → "Author", `cover_image_url` → "Cover image URL".
//
// Dots walk relationships when relationship is true (`author.email` → "Author email",
// `tags.name` → "Tags"); in forms they nest state, so only the last part is used
// (`meta.og_title` → "Og title").
func LabelFromName(name string, relationship bool) string {
	var segments []string
	for part := range strings.SplitSeq(name, ".") {
		if part != "" {
			segments = append(segments, part)
		}
	}
	if !relationship && len(segments) > 0 {
		segments = segments[len(segments)-1:]
	}
	if len(segments) > 1 && slices.Contains(titleAttributes, strings.ToLower(segments[len(segments)-1])) {
		segments = segments[:len(segments)-1]
	}

	var words []string
	for _, segment := range segments {
		segment = keySuffix.ReplaceAllString(segment, "")
		if segment == "" {
			segment = "id"
		}
		for word := range strings.FieldsSeq(strings.NewReplacer("-", " ", "_", " ").Replace(snake(segment))) {
			word = strings.ToLower(word)
			if slices.Contains(acronyms, word) {
				word = strings.ToUpper(word)
			}
			words = append(words, word)
		}
	}

	return upperFirst(strings.Join(words, " "))
}

// snake is Laravel's Str::snake: `isFeatured` → `is_featured`.
func snake(text string) string {
	if strings.IndexFunc(text, unicode.IsUpper) < 0 {
		return text
	}
	var b strings.Builder
	for i, r := range text {
		if i > 0 && unicode.IsUpper(r) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// translateLabel is a label looked up in the app's strings in the scope's language when
// translate is set (PHP `__($label)`), else the label.
func translateLabel(s *Scope, translate bool, label string) string {
	if !translate {
		return label
	}
	return translatorOf(s).Translate(label)
}

// forSentence is a label as it reads inside a sentence ("The :attribute field is
// required."): first letter lower-cased, except acronyms ("SEO title") and in languages
// that capitalise nouns (German, Luxembourgish), as PHP's Labels::forSentence.
func forSentence(label, locale string) string {
	language, _, _ := strings.Cut(strings.ReplaceAll(locale, "-", "_"), "_")
	if language = strings.ToLower(language); language == "de" || language == "lb" {
		return label
	}
	first, _, _ := strings.Cut(label, " ")
	if utf8.RuneCountInString(first) > 1 && first == strings.ToUpper(first) {
		return label
	}
	return lowerFirst(label)
}

// Pluralize is the English plural of a label's last word: `post` → `posts`,
// `category` → `categories`. Acronyms and words with digits are left alone.
func Pluralize(label string) string {
	if strings.TrimSpace(label) == "" {
		return label
	}
	words := strings.Split(label, " ")
	last := words[len(words)-1]
	if (len(last) > 1 && last == strings.ToUpper(last)) || strings.ContainsAny(last, "0123456789") {
		return label
	}
	lower := strings.ToLower(last)
	plural := last
	switch {
	case irregular[lower] != "":
		plural = irregular[lower]
		if unicode.IsUpper([]rune(last)[0]) {
			plural = upperFirst(plural)
		}
	case strings.HasSuffix(lower, "y") && len(lower) > 1 && !strings.ContainsRune("aeiou", rune(lower[len(lower)-2])):
		plural = last[:len(last)-1] + "ies"
	case strings.HasSuffix(lower, "s"), strings.HasSuffix(lower, "x"), strings.HasSuffix(lower, "z"),
		strings.HasSuffix(lower, "ch"), strings.HasSuffix(lower, "sh"):
		plural = last + "es"
	default:
		plural = last + "s"
	}
	words[len(words)-1] = plural
	return strings.Join(words, " ")
}

var irregular = map[string]string{
	"person": "people", "man": "men", "woman": "women", "child": "children", "mouse": "mice",
	"news": "news", "series": "series", "status": "statuses", "data": "data",
}

func upperFirst(text string) string {
	r, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return text
	}
	return string(unicode.ToUpper(r)) + text[size:]
}

func lowerFirst(text string) string {
	r, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return text
	}
	return string(unicode.ToLower(r)) + text[size:]
}

// slug is text as a URL or storage key part: "Post details" → "post-details".
func slug(text string) string {
	var parts []string
	for part := range strings.FieldsFuncSeq(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		parts = append(parts, part)
	}
	return strings.Join(parts, "-")
}

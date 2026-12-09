package alfakit

import (
	"html"
	"strconv"
	"strings"
	"unicode"
)

// Text helpers actions and notifications share with the PHP package: safe URLs
// (`Url::sanitize`), icon aliases (`Icons::resolve`), HTML escaping (`e()`) and headlines
// (`Str::headline`).

// headline capitalises every word, as Laravel's Str::headline: `view_post` → "View Post".
func headline(name string) string {
	words := strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(snake(name)))
	for i, word := range words {
		words[i] = upperFirst(word)
	}
	return strings.Join(words, " ")
}

// SanitizeURL is the URL, or "" when it could run script (`javascript:`, `data:`…): only
// relative URLs and http, https, mailto and tel are kept, as PHP's `Url::sanitize`.
func SanitizeURL(url string) string {
	url = strings.TrimSpace(url)
	if url == "" {
		return ""
	}
	probe := decodeEntities(url)
	probe = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.IsSpace(r) || r == 0xFEFF || (r >= 0x200B && r <= 0x200F) || (r >= 0x2028 && r <= 0x202F) || (r >= 0x205F && r <= 0x206F) || r == 0xA0 {
			return -1
		}
		return r
	}, probe)
	for _, prefix := range []string{"//", `\\`, `/\`, `\/`} {
		if strings.HasPrefix(probe, prefix) {
			return url
		}
	}
	beforePath := probe
	if i := strings.IndexAny(probe, "/?#"); i >= 0 {
		beforePath = probe[:i]
	}
	scheme, _, found := strings.Cut(beforePath, ":")
	if !found {
		return url
	}
	scheme = strings.ToLower(scheme)
	if scheme == "" || scheme[0] < 'a' || scheme[0] > 'z' {
		return ""
	}
	for _, r := range scheme {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("+.-", r)) {
			return ""
		}
	}
	switch scheme {
	case "http", "https", "mailto", "tel":
		return url
	}
	return ""
}

// decodeEntities decodes HTML entities up to three times, as browsers do before parsing a
// URL (`javascript&colon;`, `java&#115;cript:`, numeric entities without `;`).
func decodeEntities(text string) string {
	for range 3 {
		next := decodeNumeric(html.UnescapeString(strings.NewReplacer("&colon;", ":", "&Tab;", "", "&NewLine;", "").Replace(text)))
		if next == text {
			break
		}
		text = next
	}
	return text
}

// decodeNumeric decodes numeric entities written without their `;` (`&#0000058`).
func decodeNumeric(text string) string {
	var out strings.Builder
	for {
		start := strings.Index(text, "&#")
		if start < 0 {
			out.WriteString(text)
			return out.String()
		}
		out.WriteString(text[:start])
		rest := text[start+2:]
		hex := strings.HasPrefix(rest, "x") || strings.HasPrefix(rest, "X")
		digitsStart := 0
		if hex {
			digitsStart = 1
		}
		end := digitsStart
		for end < len(rest) && (rest[end] >= '0' && rest[end] <= '9' || hex && strings.ContainsRune("abcdefABCDEF", rune(rest[end]))) {
			end++
		}
		base := 10
		if hex {
			base = 16
		}
		code, err := strconv.ParseUint(rest[digitsStart:end], base, 32)
		if end == digitsStart || err != nil {
			out.WriteString("&#")
			text = rest
			continue
		}
		out.WriteRune(rune(code))
		text = strings.TrimPrefix(rest[end:], ";")
	}
}

// escapeHTML is PHP's `e()`: text made safe to show as HTML.
func escapeHTML(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#039;").Replace(text)
}

// iconAliases are AlfaKit's icon aliases and their Lucide icons (PHP `Icons::DEFAULTS`, the
// ones actions and notifications use).
var iconAliases = map[string]string{
	"alfakit::actions.associate":          "link",
	"alfakit::actions.attach":             "link",
	"alfakit::actions.create":             "plus",
	"alfakit::actions.delete":             "trash-2",
	"alfakit::actions.detach":             "unlink",
	"alfakit::actions.dissociate":         "unlink",
	"alfakit::actions.edit":               "pencil",
	"alfakit::actions.export":             "download",
	"alfakit::actions.force-delete":       "trash-2",
	"alfakit::actions.group":              "ellipsis-vertical",
	"alfakit::actions.import":             "upload",
	"alfakit::actions.modal.confirmation": "triangle-alert",
	"alfakit::actions.replicate":          "copy",
	"alfakit::actions.restore":            "rotate-ccw",
	"alfakit::actions.view":               "eye",
	"alfakit::notifications.close-button": "x",
	"alfakit::notifications.danger":       "circle-x",
	"alfakit::notifications.info":         "info",
	"alfakit::notifications.success":      "circle-check",
	"alfakit::notifications.warning":      "triangle-alert",
}

// heroicons are the Heroicons whose Lucide name differs (PHP `HeroiconMap`, the common ones).
var heroicons = map[string]string{
	"trash": "trash-2", "pencil-square": "square-pen", "magnifying-glass": "search", "x-mark": "x",
	"check-circle": "circle-check", "x-circle": "circle-x", "exclamation-triangle": "triangle-alert",
	"information-circle": "info", "arrow-path": "refresh-cw", "cog-6-tooth": "settings",
	"document-text": "file-text", "document-duplicate": "copy", "arrow-down-tray": "download",
	"arrow-up-tray": "upload", "user-circle": "circle-user",
}

// resolveIcon is an icon name as the renderers read it: aliases resolved, `lucide-` and
// `heroicon-o-` prefixes mapped to Lucide names.
func resolveIcon(icon string) string {
	icon = strings.TrimSpace(icon)
	if lucide, ok := iconAliases[icon]; ok {
		return lucide
	}
	if name, ok := strings.CutPrefix(icon, "lucide-"); ok && name != "" {
		return name
	}
	for _, prefix := range []string{"heroicon-o-", "heroicon-s-", "heroicon-m-", "heroicon-c-"} {
		if name, ok := strings.CutPrefix(icon, prefix); ok {
			if lucide, mapped := heroicons[name]; mapped {
				return lucide
			}
			return name
		}
	}
	return icon
}

// The English text actions send (PHP `lang/en/actions.php`), in one place so it can be
// translated later.
const (
	textConfirmation      = "Are you sure you would like to do this?"
	textConfirm           = "Confirm"
	textSubmit            = "Submit"
	textCancel            = "Cancel"
	textClose             = "Close"
	textCreateAnother     = "Create & create another"
	textBulkActions       = "Bulk actions"
	textRateLimited       = "Too many attempts"
	textPasswordIncorrect = "The password is incorrect."
)

func textRateLimitedBody(seconds int64) string {
	if seconds == 1 {
		return "Please wait 1 second before trying again."
	}
	return "Please wait " + strconv.FormatInt(seconds, 10) + " seconds before trying again."
}

func textPasswordThrottled(seconds int64) string {
	return "Too many attempts. Try again in " + strconv.FormatInt(seconds, 10) + " seconds."
}

func textUnauthorizedRecords(count int) string {
	if count == 1 {
		return "1 selected record was skipped because you are not allowed to change it."
	}
	return strconv.Itoa(count) + " selected records were skipped because you are not allowed to change them."
}

func textBulkFailed(failed, total int) string {
	switch {
	case failed == total && total == 1:
		return "The record could not be processed."
	case failed == total:
		return "None of the " + strconv.Itoa(total) + " records could be processed."
	}
	return strconv.Itoa(failed) + " of " + strconv.Itoa(total) + " records could not be processed."
}

// withLabel fills `:label` in a prebuilt action's text.
func withLabel(text, label string) string { return strings.ReplaceAll(text, ":label", label) }

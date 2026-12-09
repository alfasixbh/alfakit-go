package alfakit

import (
	"strconv"
	"strings"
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

// Texts of actions that are translation keys (phrase), resolved with the scope's translator
// when the action is serialised or run, like PHP's __('alfakit::actions.…').
const (
	textConfirmation  = phraseMark + "actions.modal.confirmation"
	textConfirm       = phraseMark + "actions.modal.confirm"
	textSubmit        = phraseMark + "actions.modal.submit"
	textCancel        = phraseMark + "actions.modal.cancel"
	textClose         = phraseMark + "actions.modal.close"
	textCreateAnother = phraseMark + "actions.create.create_another"
	textBulkActions   = phraseMark + "tables.selection.bulk_actions"
	textRateLimited   = phraseMark + "actions.rate_limited.title"
)

// phraseMark starts a text that is a translation key. Texts set through the public API never
// start with it (a NUL byte), so they are shown as given.
const phraseMark = "\x00"

// translatePhrase is the text in the scope's language when it is a phrase (English without
// a scope), else the text itself.
func translatePhrase(s *Scope, text string, replace ...string) string {
	key, ok := strings.CutPrefix(text, phraseMark)
	if !ok {
		return text
	}
	if s == nil {
		return T(key, replace...)
	}
	return s.T(key, replace...)
}

// translator is the scope's translator, or English.
func translatorOf(s *Scope) Translator {
	if s == nil {
		return Translator{}
	}
	return s.Translator()
}

func textRateLimitedBody(s *Scope, seconds int64) string {
	n := strconv.FormatInt(seconds, 10)
	return translatorOf(s).Choice("actions.rate_limited.body", int(seconds), "seconds", n)
}

func textPasswordIncorrect(s *Scope) string {
	return translatorOf(s).T("actions.password_confirmation.incorrect")
}

func textPasswordThrottled(s *Scope, seconds int64) string {
	return translatorOf(s).T("actions.password_confirmation.throttled", "seconds", strconv.FormatInt(seconds, 10))
}

func textUnauthorizedRecords(s *Scope, count int) string {
	return translatorOf(s).Choice("actions.bulk.unauthorized_records", count, "count", strconv.Itoa(count))
}

func textBulkFailed(s *Scope, failed, total int) string {
	t := translatorOf(s)
	if failed == total {
		return t.Choice("actions.bulk.all_failed", total, "count", strconv.Itoa(total))
	}
	return t.Choice("actions.bulk.some_failed", total, "failure", strconv.Itoa(failed), "total", strconv.Itoa(total))
}

// withLabel fills `:label` in a prebuilt action's text.
func withLabel(text, label string) string { return strings.ReplaceAll(text, ":label", label) }

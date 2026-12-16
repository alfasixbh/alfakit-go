package alfakit

import "testing"

// TestPanelSlotUsing: a slot built per request gets the visit's scope (its translator, for
// translated text), sits beside static slots in the order they were added, and leaves the
// spot out when it returns "".
func TestPanelSlotUsing(t *testing.T) {
	panel := fxPanel().
		Slot("sidebar.footer", "<p>static</p>").
		SlotUsing("sidebar.footer", func(s *Scope) string { return "<p>" + s.Translator().Locale() + "</p>" }).
		SlotUsing("auth.login.form.before", func(*Scope) string { return "" })

	for _, locale := range []string{"en", "ar"} {
		shared := panel.Shared(Visit{Locale: NewLocale(locale)})
		slots, _ := shared["slots"].(Map)
		got, _ := slots["sidebar.footer"].([]Map)
		if len(got) != 2 || got[0]["html"] != "<p>static</p>" || got[1]["html"] != "<p>"+locale+"</p>" {
			t.Errorf("%s: sidebar.footer = %v", locale, got)
		}
		if _, ok := slots["auth.login.form.before"]; ok {
			t.Errorf("%s: an empty slot is left out, got %v", locale, slots["auth.login.form.before"])
		}
	}
}

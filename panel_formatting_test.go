package alfakit

import (
	"testing"
	"time"
)

// TestPanelCurrencyAndTimezoneAreTheDefaults checks that a panel's Currency and Timezone
// reach what its pages show, through Panel.Scope (the scope every page and endpoint is built
// from), as PHP's `alfakit()->getCurrency()` / `getTimezone()` defaults: money and date
// columns, entries and fields that set none use the panel's (BHD, Asia/Bahrain, UTC+3), and
// those that set their own keep them. Expected strings are PHP's formats (fixtures
// text-entry/money_bhd_three_decimals: "BHD\u00a01,234.500", with a no-break space).
func TestPanelCurrencyAndTimezoneAreTheDefaults(t *testing.T) {
	ctx := fixtureDB(t)
	panel := NewPanel[fxUser]("admin").Currency("bhd").Timezone("Asia/Bahrain")
	s := panel.Scope(Visit{Locale: NewLocale("en")}).WithContext(ctx)
	s.Formatting.Now, _ = time.Parse(time.DateTime, fixtureNow)

	// The renderer gets them too (`alfakit.localization`), for what it formats itself.
	localization := panel.localization.schema(NewLocale("en"), true)
	if localization["currency"] != "BHD" || localization["timezone"] != "Asia/Bahrain" {
		t.Errorf("localization prop: %v %v", localization["currency"], localization["timezone"])
	}

	// A table: rating 5 is money, published_at a UTC time shown three hours later.
	table := posts().DefaultSort("id", "asc").Columns(
		NewTextColumn("rating").Money(),
		NewTextColumn("published_at").DateTime(),
		NewTextColumn("id").Money("USD"),
		NewTextColumn("created_at").DateTime().Timezone("UTC"),
	)
	schema, err := table.Load(ctx, fixturePostsSource(), ParseTableState("", table.Identifier()), s)
	if err != nil {
		t.Fatal(err)
	}
	alpha := schema["records"].([]Map)[0]["cells"].(Map)
	for name, want := range map[string]string{
		"rating":       "BHD\u00a05.000",
		"published_at": "Jan 5, 2026 13:00",
		"id":           "$1.00",
		"created_at":   "Jan 15, 2026 12:00",
	} {
		if got := cellText(alpha[name]); got != want {
			t.Errorf("column %s: %q, want %q", name, got, want)
		}
	}

	// An infolist: 22:30 UTC is the next day in Bahrain.
	record := NewRecord(1, map[string]any{"amount": 1234.5, "shipped_at": "2026-03-02 22:30:00"})
	infolist := NewInfolist(
		NewTextEntry("amount").Money(),
		NewTextEntry("shipped_at").DateTime(),
		NewTextEntry("amount").Key("amount_eur").Money("EUR"),
		NewTextEntry("shipped_at").Key("shipped_tokyo").DateTime().Timezone("Asia/Tokyo"),
	)
	entries := map[string]any{}
	for _, entry := range Schemas(infolist.Components, s.WithRecord(record), "") {
		entries[entry["key"].(string)] = entry["state"]
	}
	for key, want := range map[string]string{
		"amount":        "BHD\u00a01,234.500",
		"shipped_at":    "Mar 3, 2026 01:30",
		"amount_eur":    "€1,234.50",
		"shipped_tokyo": "Mar 3, 2026 07:30",
	} {
		if entries[key] != want {
			t.Errorf("entry %s: %v, want %q", key, entries[key], want)
		}
	}

	// Fields: a money input in the panel's currency (three decimals), a date-time picker in
	// its timezone; their own settings win.
	form := NewForm(
		NewMoneyInput("price"),
		NewMoneyInput("fee").Currency("JPY"),
		NewDateTimePicker("starts_at"),
		NewDateTimePicker("ends_at").Timezone("UTC"),
	)
	fields := map[string]Map{}
	for _, field := range Schemas(form.Components, s, "") {
		fields[field["key"].(string)] = field
	}
	if fields["price"]["currency"] != "BHD" || fields["price"]["decimals"] != 3 {
		t.Errorf("price: %v %v", fields["price"]["currency"], fields["price"]["decimals"])
	}
	if fields["fee"]["currency"] != "JPY" || fields["fee"]["decimals"] != 0 {
		t.Errorf("fee: %v %v", fields["fee"]["currency"], fields["fee"]["decimals"])
	}
	if fields["starts_at"]["timezone"] != "Asia/Bahrain" || fields["ends_at"]["timezone"] != "UTC" {
		t.Errorf("pickers: %v %v", fields["starts_at"]["timezone"], fields["ends_at"]["timezone"])
	}
	stored := NewRecord(1, map[string]any{"price": "2.5", "starts_at": "2026-03-02 22:30:00"})
	if got := NewMoneyInput("price").Hydrate(stored, s); got != "2.500" {
		t.Errorf("price hydrated as %v", got)
	}
	if got := NewDateTimePicker("starts_at").Hydrate(stored, s); got != "2026-03-03 01:30" {
		t.Errorf("starts_at hydrated as %v", got)
	}
	if got, _ := NewDateTimePicker("starts_at").Dehydrate("2026-03-03 01:30", s); got != "2026-03-02 22:30" {
		t.Errorf("starts_at dehydrated as %v", got)
	}
}

// cellText is a cell's formatted text: a cell map's `state`, or the value itself.
func cellText(cell any) string {
	if m, ok := cell.(Map); ok {
		cell = m["state"]
	}
	if m, ok := cell.(map[string]any); ok {
		cell = m["state"]
	}
	text, _ := cell.(string)
	return text
}

// TestTextColumnMoneyCurrencyIsOptional checks that TextColumn.Money takes its currency as
// an optional argument, as TextEntry.Money does: none (or "") leaves it to the panel's
// currency, and a code is kept.
func TestTextColumnMoneyCurrencyIsOptional(t *testing.T) {
	for _, tc := range []struct {
		column *TextColumn
		want   string
	}{
		{NewTextColumn("price").Money(), ""},
		{NewTextColumn("price").Money(""), ""},
		{NewTextColumn("price").Money("EUR"), "EUR"},
	} {
		if tc.column.money == nil || tc.column.money.currency != tc.want {
			t.Errorf("money: %+v, want currency %q", tc.column.money, tc.want)
		}
	}
}

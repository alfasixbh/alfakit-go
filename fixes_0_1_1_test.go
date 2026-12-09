package alfakit

import (
	"context"
	"testing"
)

// TestRelationshipLayoutSendsOnlyChildFields checks that a layout saved to a relationship
// hydrates only its child fields' state paths: the related record's other columns (a
// password hash, a token) never reach the browser.
func TestRelationshipLayoutSendsOnlyChildFields(t *testing.T) {
	post := fixturePost()
	post.Attributes["author"] = map[string]any{
		"id": int64(1), "name": "Ada Lovelace", "password": "$2y$hash", "remember_token": "secret",
		"profile": map[string]any{"bio": "Mathematician"},
	}
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationEdit).WithRecord(post)
	form := NewForm(
		NewSection("Author",
			NewTextInput("name"),
			NewGroup(NewTextInput("bio")).StatePath("profile"),
		).Relationship("author"),
		NewGroup(NewTextInput("name")).Relationship("author"),
	)
	state := form.StateOf(scope.Record, scope)
	assertJSON(t, "state", state["author"], map[string]any{"name": "Ada Lovelace", "profile": map[string]any{"bio": "Mathematician"}})
}

// TestDatePickerDayFirstFormatRoundTrips checks that a picker storing `d/m/Y` reads and
// writes its own format, without swapping day and month (Carbon::parse reads 01/10 as
// January 10th).
func TestDatePickerDayFirstFormatRoundTrips(t *testing.T) {
	picker := NewDatePicker("published_on").Format("d/m/Y").DisplayFormat("d/m/Y")
	record := NewRecord(1, map[string]any{"published_on": "01/10/2026"})
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationEdit).WithRecord(record)
	if got := picker.Hydrate(record, scope); got != "01/10/2026" {
		t.Errorf("hydrated %v, want 01/10/2026", got)
	}
	if got, _ := picker.Dehydrate("01/10/2026", scope); got != "01/10/2026" {
		t.Errorf("dehydrated %v, want 01/10/2026", got)
	}
	if got, _ := picker.Dehydrate("25/12/2026", scope); got != "25/12/2026" {
		t.Errorf("dehydrated %v, want 25/12/2026", got)
	}
	// A stored ISO date is still read.
	if got := picker.Hydrate(NewRecord(1, map[string]any{"published_on": "2026-10-01"}), scope); got != "01/10/2026" {
		t.Errorf("hydrated ISO as %v, want 01/10/2026", got)
	}

	form := NewForm(NewDatePicker("published_on").Format("d/m/Y").MinDate("2026-01-01").MaxDate("31/12/2026"))
	values, invalid, err := form.Validate(context.Background(), map[string]any{"published_on": "25/12/2026"}, scope)
	if err != nil || len(invalid) > 0 {
		t.Fatalf("valid day-first date refused: %v %v", FirstMessages(invalid), err)
	}
	assertJSON(t, "saved", values, map[string]any{"published_on": "25/12/2026"})
	_, invalid, _ = form.Validate(context.Background(), map[string]any{"published_on": "31/13/2026"}, scope)
	if len(invalid) != 1 {
		t.Errorf("want an invalid date refused, got %v", FirstMessages(invalid))
	}

	dateTime := NewDateTimePicker("starts_at").Format("d/m/Y H:i").Timezone("Europe/Paris")
	if got, _ := dateTime.Dehydrate("01/10/2026 10:00", scope); got != "01/10/2026 08:00" {
		t.Errorf("date-time dehydrated %v, want 01/10/2026 08:00", got)
	}
}

package admin

import (
	alfakit "github.com/alfasixbh/alfakit-go"
)

// Reports is a custom page at /admin/reports: a heading, a header action and content.
type Reports struct{}

func (Reports) Slug() string                     { return "reports" }
func (Reports) Title(s *alfakit.Scope) string    { return "Reports" }
func (Reports) Subheading(*alfakit.Scope) string { return "Monthly figures" }
func (Reports) NavigationIcon() string           { return "chart-bar" }
func (Reports) NavigationGroup() string          { return "Content" }
func (Reports) NavigationSort() int              { return 5 }

func (Reports) NavigationBadge(*alfakit.Scope) alfakit.NavigationBadge {
	return alfakit.NavigationBadge{Value: 3}
}

func (Reports) HeaderActions(*alfakit.Scope) []alfakit.ActionItem {
	return []alfakit.ActionItem{
		alfakit.NewAction("refresh").Label("Refresh").Icon("refresh-cw").Action(func(*alfakit.ActionCall) (alfakit.ActionResult, error) {
			return alfakit.Notify("Refreshed"), nil
		}),
	}
}

// Content is a section with text (the same JSON as PHP's Section and Text).
func (Reports) Content(*alfakit.Scope) ([]alfakit.Map, error) {
	return []alfakit.Map{{
		"type": "Schema", "key": "content",
		"components": []alfakit.Map{{
			"type": "Section", "key": "section-0", "label": "Summary", "heading": "Summary", "headingLevel": 2,
			"description": "This month", "columns": alfakit.Map{"default": 1, "lg": 2}, "columnSpan": alfakit.Map{"default": "full"},
			"schema": []alfakit.Map{{"type": "Text", "key": "section-0.text-0", "content": "Revenue is up 12%."}},
		}},
	}}, nil
}

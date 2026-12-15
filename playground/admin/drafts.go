package admin

import (
	alfakit "github.com/alfasixbh/alfakit-go"
)

// Drafts are the posts again at /admin/drafts, with a wizard to create one and tabs to edit
// it: the layout components in a real form.
type Drafts struct{}

func (Drafts) Slug() string                 { return "drafts" }
func (Drafts) ModelLabel() string           { return "draft" }
func (Drafts) NavigationIcon() string       { return "notebook-pen" }
func (Drafts) NavigationSort() int          { return 1 }
func (Drafts) RecordTitleAttribute() string { return "title" }
func (Drafts) Source() alfakit.DataSource   { return posts }

func draftContent() []alfakit.Component {
	return []alfakit.Component{
		alfakit.NewTextInput("title").Required().MaxLength(120),
		alfakit.NewTextarea("body").Rows(4).ColumnSpanFull(),
	}
}

func draftPublishing() []alfakit.Component {
	return []alfakit.Component{
		alfakit.NewSelect("status").Required().Options(
			alfakit.Option{Value: "draft", Label: "Draft"},
			alfakit.Option{Value: "review", Label: "Review"},
			alfakit.Option{Value: "published", Label: "Published"},
		),
		alfakit.NewToggle("is_featured"),
	}
}

// HasWizardForm: the create form is a wizard, so Create and Cancel wait for its last step.
func (Drafts) HasWizardForm(s *alfakit.Scope) bool { return s.Operation == alfakit.OperationCreate }

func (Drafts) Form(s *alfakit.Scope) *alfakit.Form {
	if s.Operation == alfakit.OperationCreate {
		return alfakit.NewForm(
			alfakit.NewWizard(
				alfakit.NewStep("Content", draftContent()...).Description("Title and text").Icon("heroicon-o-pencil-square"),
				alfakit.NewStep("Publishing", draftPublishing()...).Description("Status"),
			),
		)
	}
	return alfakit.NewForm(
		alfakit.NewCallout("Drafts share the posts table").Description("Changes here show up under Posts too.").Info(),
		alfakit.NewTabs("Draft",
			alfakit.NewTab("Content", alfakit.NewSection("Text", draftContent()...)),
			alfakit.NewTab("Publishing",
				alfakit.NewFieldset("Visibility", draftPublishing()...),
			).Badge("2"),
		),
	)
}

func (Drafts) Table(s *alfakit.Scope) *alfakit.Table {
	return alfakit.NewTable(
		alfakit.NewTextColumn("title").Sortable().Searchable(),
		alfakit.NewTextColumn("status").Badge(),
	)
}

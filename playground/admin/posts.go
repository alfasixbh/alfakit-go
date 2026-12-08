package admin

import (
	alfakit "github.com/alfasixbh/alfakit-go"
)

// posts is the posts table; `author` is the user who wrote a post.
var posts = alfakit.NewTableSource("posts").BelongsTo("author", "users", "author_id", "name")

// Posts is the posts table, managed at /admin/posts.
type Posts struct{}

func (Posts) Slug() string                           { return "posts" }
func (Posts) ModelLabel() string                     { return "post" }
func (Posts) NavigationIcon() string                 { return "file-text" }
func (Posts) NavigationGroup() string                { return "Content" }
func (Posts) GloballySearchableAttributes() []string { return []string{"title"} }
func (Posts) RecordTitleAttribute() string           { return "title" }
func (Posts) Source() alfakit.DataSource             { return posts }

func (Posts) Form(s *alfakit.Scope) *alfakit.Form {
	return alfakit.NewForm(
		alfakit.NewSection("Content",
			alfakit.NewTextInput("title").Required().MaxLength(120),
			alfakit.NewSelect("status").Required().Options(
				alfakit.Option{Value: "draft", Label: "Draft"},
				alfakit.Option{Value: "review", Label: "Review"},
				alfakit.Option{Value: "published", Label: "Published"},
			),
			alfakit.NewTextarea("body").Rows(6).ColumnSpanFull(),
		),
		alfakit.NewSection("Settings",
			alfakit.NewSelect("author_id").Relationship("author", "name").Searchable(),
			alfakit.NewToggle("is_featured"),
		).Columns(2),
	)
}

func (Posts) Table(s *alfakit.Scope) *alfakit.Table {
	return alfakit.NewTable(
		alfakit.NewTextColumn("title").Sortable().Searchable(),
		alfakit.NewTextColumn("author.name").Sortable().Searchable(),
		alfakit.NewTextColumn("status").Badge().Sortable(),
		alfakit.NewTextColumn("updated_at").Sortable(),
	)
}

// ReadOnlyPosts lists the same posts without create, edit or delete.
type ReadOnlyPosts struct{ Posts }

func (ReadOnlyPosts) Can(ability alfakit.Ability, _ *alfakit.Scope) bool {
	return ability == alfakit.AbilityViewAny || ability == alfakit.AbilityView
}

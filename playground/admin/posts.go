package admin

import (
	alfakit "github.com/alfasixbh/alfakit-go"
)

// posts is the posts table; `author` is the user who wrote a post, `comments` its comments
// and `tags` its tags (linked through post_tag, with a note).
var posts = alfakit.NewTableSource("posts").
	BelongsTo("author", "users", "author_id", "name").
	HasMany("comments", alfakit.NewTableSource("comments"), "post_id").
	BelongsToMany("tags", alfakit.NewTableSource("tags"), "post_tag", "post_id", "tag_id", "name", "note")

// Posts is the posts table, managed at /admin/posts.
type Posts struct{}

func (Posts) Slug() string                 { return "posts" }
func (Posts) ModelLabel() string           { return "post" }
func (Posts) NavigationIcon() string       { return "file-text" }
func (Posts) RecordTitleAttribute() string { return "title" }
func (Posts) Source() alfakit.DataSource   { return posts }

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

// Relations are the comments and tags under a post's edit page.
func (Posts) Relations() []*alfakit.RelationManager {
	return []*alfakit.RelationManager{
		alfakit.NewRelationManager("comments").ModelLabels("comment", "comments").RecordTitleAttribute("body").
			Form(func(*alfakit.Scope) *alfakit.Form {
				return alfakit.NewForm(alfakit.NewTextarea("body").Required().MaxLength(500))
			}).
			Table(func(*alfakit.Scope) *alfakit.Table {
				return alfakit.NewTable(alfakit.NewTextColumn("body").Searchable(), alfakit.NewTextColumn("created_at").Sortable()).
					HeaderActions(alfakit.NewRelationCreateAction("comment")).
					RecordActions(alfakit.NewRelationEditAction(), alfakit.NewRelationDeleteAction()).
					Paginated(5, 10)
			}),
		alfakit.NewRelationManager("tags").ModelLabels("tag", "tags").RecordTitleAttribute("name").
			Form(func(*alfakit.Scope) *alfakit.Form {
				return alfakit.NewForm(alfakit.NewTextInput("name").Required().MaxLength(40))
			}).
			Table(func(*alfakit.Scope) *alfakit.Table {
				return alfakit.NewTable(alfakit.NewTextColumn("name"), alfakit.NewTextColumn("note")).
					HeaderActions(alfakit.NewAttachAction(), alfakit.NewRelationCreateAction("tag")).
					RecordActions(alfakit.NewDetachAction())
			}),
	}
}

// FooterWidgets count the posts per status under the list.
func (Posts) FooterWidgets() []alfakit.Widget {
	return []alfakit.Widget{postsPerStatus()}
}

// ReadOnlyPosts lists the same posts without create, edit or delete.
type ReadOnlyPosts struct{ Posts }

func (ReadOnlyPosts) Can(ability alfakit.Ability, _ *alfakit.Scope) bool {
	return ability == alfakit.AbilityViewAny || ability == alfakit.AbilityView
}

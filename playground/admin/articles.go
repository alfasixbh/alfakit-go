package admin

import (
	alfakit "github.com/alfasixbh/alfakit-go"
	"go.laravel.com/validation/rule"
)

// articles is the articles table: soft deletes, and `author` is the user who wrote one.
var articles = alfakit.NewTableSource("articles").SoftDeletes().
	BelongsTo("author", "users", "author_id", "name").
	Cast("is_featured", alfakit.CastBoolean)

var articleStatuses = []alfakit.Option{
	{Value: "draft", Label: "Draft"},
	{Value: "review", Label: "Review"},
	{Value: "published", Label: "Published"},
}

// Articles shows off the tables area at /admin/articles: a relationship column, editable
// select, toggle and text input cells, filters, bulk actions, groups, summaries,
// reordering and the column manager.
type Articles struct{}

func (Articles) Slug() string                 { return "articles" }
func (Articles) ModelLabel() string           { return "article" }
func (Articles) NavigationIcon() string       { return "newspaper" }
func (Articles) RecordTitleAttribute() string { return "title" }
func (Articles) Source() alfakit.DataSource   { return articles }

func (Articles) Form(s *alfakit.Scope) *alfakit.Form {
	return alfakit.NewForm(
		alfakit.NewTextInput("title").Required().MaxLength(120),
		alfakit.NewSelect("status").Required().Options(articleStatuses...),
		alfakit.NewSelect("author_id").Relationship("author", "name"),
		alfakit.NewToggle("is_featured"),
	)
}

func (Articles) Table(s *alfakit.Scope) *alfakit.Table {
	return alfakit.NewTable(
		alfakit.NewTextColumn("title").Sortable().Searchable(),
		alfakit.NewTextColumn("author.name").Label("Author").Sortable().Searchable().Placeholder("No author"),
		alfakit.NewSelectColumn("status").Options(articleStatuses...).SelectablePlaceholder(false),
		alfakit.NewToggleColumn("is_featured").Label("Featured"),
		alfakit.NewTextInputColumn("rating").Type("number").
			Rules(alfakit.NewRule("integer", rule.Integer), alfakit.NewRule("max:10", rule.Max(10))).
			Summarize(alfakit.NewSum(), alfakit.NewAverage()),
		alfakit.NewTextColumn("published_at").Label("Published").Date().Sortable().Toggleable(),
		alfakit.NewTextColumn("updated_at").Since().ToggledHiddenByDefault(),
	).
		Filters(
			alfakit.NewSelectFilter("status").Options(articleStatuses...).Multiple(),
			alfakit.NewSelectFilter("author").Relationship("author").HasEmptyOption().EmptyRelationshipOptionLabel("No author"),
			alfakit.NewTernaryFilter("is_featured").Label("Featured"),
			alfakit.NewTrashedFilter(),
		).
		BulkActions(alfakit.BulkActions(alfakit.NewDeleteBulkAction(), alfakit.NewRestoreBulkAction(), alfakit.NewForceDeleteBulkAction())...).
		Groups(alfakit.NewTableGroup("status").Collapsible(), alfakit.NewTableGroup("author.name").Label("Author")).
		Reorderable("sort", "asc").
		ReorderableColumns().
		PaginationPageOptions(5, 10, 25, "all").DefaultPerPage(10).
		Striped()
}

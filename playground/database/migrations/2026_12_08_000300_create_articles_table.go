package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createArticlesTable is the table the Articles resource shows off the tables area with:
// an author, editable columns, a reorder position and soft deletes.
func createArticlesTable(ctx context.Context) error {
	return schema.Create(ctx, "articles", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("author_id").Nullable()
		table.String("title")
		table.String("status")
		table.Boolean("is_featured").Default(false)
		table.Integer("rating").Nullable()
		table.Integer("sort").Default(0)
		table.DateTime("published_at").Nullable()
		table.Timestamps()
		table.SoftDeletes()
	})
}

package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPostsTable(ctx context.Context) error {
	return schema.Create(ctx, "posts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("author_id").Nullable()
		table.String("title")
		table.Text("body").Nullable()
		table.String("status")
		table.Boolean("is_featured").Default(false)
		table.Timestamps()
	})
}

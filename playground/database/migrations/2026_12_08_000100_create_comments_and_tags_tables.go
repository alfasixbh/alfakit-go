package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createCommentsAndTagsTables adds the posts' comments (has-many) and tags (belongs-to-many,
// with a note on the link).
func createCommentsAndTagsTables(ctx context.Context) error {
	err := schema.Create(ctx, "comments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("post_id").Index()
		table.Text("body")
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "tags", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "post_tag", func(table *schema.Blueprint) {
		table.ForeignID("post_id")
		table.ForeignID("tag_id")
		table.String("note").Nullable()
		table.Primary("post_id", "tag_id")
	})
}

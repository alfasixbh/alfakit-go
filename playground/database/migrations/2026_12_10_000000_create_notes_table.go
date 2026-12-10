package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createNotesTable adds the posts' notes: a has-many whose post_id is nullable, so a note can
// be dissociated from its post and associated with another (comments' post_id is NOT NULL).
func createNotesTable(ctx context.Context) error {
	return schema.Create(ctx, "notes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("post_id").Nullable().Index()
		table.Text("body")
		table.Timestamps()
	})
}

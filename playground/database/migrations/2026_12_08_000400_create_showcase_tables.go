package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createShowcaseTables adds categories (for a relationship select) and showcase items: one
// column per form field; lists and maps are JSON text.
func createShowcaseTables(ctx context.Context) error {
	if err := schema.Create(ctx, "categories", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Timestamps()
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "showcase_items", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		for _, column := range []string{"slug", "email", "status", "kind", "priority", "color", "code", "amount", "icon", "token", "cover"} {
			table.String(column).Nullable()
		}
		for _, column := range []string{"summary", "tags", "snippet", "keywords", "meta", "translations", "items", "blocks", "attachments", "body_html", "body_markdown"} {
			table.Text(column).Nullable()
		}
		table.Double("quantity").Nullable()
		table.Integer("category_id").Nullable()
		table.Boolean("is_active").Default(false)
		table.Boolean("accepted").Default(false)
		table.Date("published_on").Nullable()
		table.DateTime("published_at").Nullable()
		table.Time("starts_at").Nullable()
		table.Integer("amount_cents").Nullable()
		table.Double("rating").Nullable()
		table.Timestamps()
	})
}

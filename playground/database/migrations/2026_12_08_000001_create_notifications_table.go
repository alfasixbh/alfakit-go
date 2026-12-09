package migrations

import (
	"context"

	alfakit "github.com/alfasixbh/alfakit-go"
)

// createNotificationsTable is Laravel's notifications table, for the panel's bell.
func createNotificationsTable(ctx context.Context) error {
	return alfakit.CreateNotificationsTable(ctx)
}

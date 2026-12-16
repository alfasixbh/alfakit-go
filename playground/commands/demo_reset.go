package commands

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/storage"

	"app/demo"
	"app/services"
)

// DemoReset rebuilds the public demo: it puts up the maintenance page, empties the uploads,
// drops every table and migrates and seeds the demo data again (which also signs everyone
// out: the sessions live in the database), then takes the page down. The database file is
// kept, so the running server needs no restart. Scheduled hourly (commands.Schedule).
type DemoReset struct{}

func (*DemoReset) Name() string { return "demo:reset" }
func (*DemoReset) Description() string {
	return "Rebuild the public demo's database and uploads (ALFAKIT_DEMO=true only)"
}

// demoUploadDirectories are emptied on every reset: the temporary uploads on the default
// disk and the showcase's files on the public disk.
var demoUploadDirectories = []struct{ disk, directory string }{
	{"", "alfakit-tmp"},
	{"public", "covers"},
	{"public", "attachments"},
}

func (*DemoReset) Run(ctx context.Context, c *console.Console) error {
	if !demo.Enabled() {
		return errors.New("demo:reset rebuilds the whole database, so it only runs with ALFAKIT_DEMO=true")
	}
	flag := demo.FlagPath(config.From(ctx))
	if err := os.MkdirAll(filepath.Dir(flag), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(flag, nil, 0o644); err != nil {
		return err
	}
	defer os.Remove(flag)

	for _, place := range demoUploadDirectories {
		disk := storage.From(ctx)
		if place.disk != "" {
			disk = disk.Disk(place.disk)
		}
		if err := disk.DeleteDirectory(ctx, place.directory); err != nil {
			return err
		}
	}
	if err := services.From(ctx).App.Call(ctx, c, "migrate:fresh", "--force", "--seeder", "demo"); err != nil {
		return err
	}
	c.Success("Demo reset. Sign in with " + demo.Email + " / " + demo.Password + ".")
	return nil
}

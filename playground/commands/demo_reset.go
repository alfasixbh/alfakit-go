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

// emptyUploads deletes what visitors uploaded: the temporary uploads on the default disk and
// everything on the public disk (showcase covers and attachments, and editor images, which
// land at its root). The demo seeds no files, so nothing there needs keeping.
func emptyUploads(ctx context.Context) error {
	if err := storage.From(ctx).DeleteDirectory(ctx, "alfakit-tmp"); err != nil {
		return err
	}
	public := storage.From(ctx).Disk("public")
	var directories, files []string
	for directory, err := range public.Directories(ctx, "") {
		if err != nil {
			return err
		}
		directories = append(directories, directory)
	}
	for file, err := range public.Files(ctx, "") {
		if err != nil {
			return err
		}
		files = append(files, file)
	}
	for _, directory := range directories {
		if err := public.DeleteDirectory(ctx, directory); err != nil {
			return err
		}
	}
	for _, file := range files {
		if err := public.Delete(ctx, file); err != nil {
			return err
		}
	}
	return nil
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

	if err := emptyUploads(ctx); err != nil {
		return err
	}
	if err := services.From(ctx).App.Call(ctx, c, "migrate:fresh", "--force", "--seeder", "demo"); err != nil {
		return err
	}
	c.Success("Demo reset. Sign in with " + demo.Email + " / " + demo.Password + ".")
	return nil
}

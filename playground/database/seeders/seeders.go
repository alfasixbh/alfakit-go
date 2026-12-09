package seeders

import (
	"context"
	"fmt"
	"time"

	alfakit "github.com/alfasixbh/alfakit-go"
	"go.laravel.com/db"

	laravel "go.laravel.com"

	"app/database/factories"
	"app/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database},
}

func database(ctx context.Context) error {
	// _, err := factories.User.CreateMany(ctx, 10)

	// The panel's sign-in for local testing: admin@example.com / password.
	admin, err := factories.User.Create(ctx, func(user *models.User) {
		user.Name = "Ada Admin"
		user.Email = "admin@example.com"
	})
	if err != nil {
		return err
	}

	welcome := alfakit.NewNotification().Title("Welcome to the panel").
		Body("Notifications sent with SendToDatabase() show up here.").Info().
		Actions(alfakit.NewNotificationAction("posts").Label("Open posts").URL("/admin/posts").MarkAsRead())
	if err := welcome.SendToDatabase(ctx, alfakit.UserNotifiable(admin.ID)); err != nil {
		return err
	}

	statuses := []string{"draft", "review", "published"}
	for n := 1; n <= 12; n++ {
		now := time.Now().UTC()
		err := db.Table("posts").Insert(ctx, db.Values{
			"title": fmt.Sprintf("Post %d", n), "body": fmt.Sprintf("Body of post %d.", n),
			"status": statuses[n%3], "is_featured": n%4 == 0, "author_id": admin.ID, "created_at": now, "updated_at": now,
		})
		if err != nil {
			return err
		}
	}

	return nil
}

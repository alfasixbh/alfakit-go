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
	{Name: "articles", Run: SeedArticles},
	// The public demo's data: only with ALFAKIT_DEMO=true, run alone by demo:reset.
	{Name: "demo", Run: SeedDemo},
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

	for _, name := range []string{"News", "Guides", "Releases"} {
		now := time.Now().UTC()
		if err := db.Table("categories").Insert(ctx, db.Values{"name": name, "created_at": now, "updated_at": now}); err != nil {
			return err
		}
	}
	return seedCommentsAndTags(ctx)
}

// seedCommentsAndTags adds comments (has-many) and tags (belongs-to-many) for the posts'
// relation managers and the nested comments pages.
func seedCommentsAndTags(ctx context.Context) error {
	now := time.Now().UTC()
	comments := []struct {
		post int
		body string
	}{{1, "First!"}, {1, "Thanks for writing this."}, {2, "Looking forward to the review."}}
	for _, comment := range comments {
		err := db.Table("comments").Insert(ctx, db.Values{"post_id": comment.post, "body": comment.body, "created_at": now, "updated_at": now})
		if err != nil {
			return err
		}
	}
	for _, name := range []string{"php", "go", "laravel"} {
		if err := db.Table("tags").Insert(ctx, db.Values{"name": name, "created_at": now, "updated_at": now}); err != nil {
			return err
		}
	}
	if err := db.Table("post_tag").Insert(ctx, db.Values{"post_id": 1, "tag_id": 2, "note": "main"}); err != nil {
		return err
	}
	// Notes (has-many with a nullable post_id): one on post 1, one on post 2 and one on no
	// post, which is the one Associate offers.
	notes := []struct {
		post any
		body string
	}{{1, "Check the intro."}, {2, "Second post note."}, {nil, "Loose note."}}
	for _, note := range notes {
		if err := db.Table("notes").Insert(ctx, db.Values{"post_id": note.post, "body": note.body, "created_at": now, "updated_at": now}); err != nil {
			return err
		}
	}
	return nil
}

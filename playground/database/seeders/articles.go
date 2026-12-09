package seeders

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
)

// SeedArticles adds articles 1…12 for the Articles resource: odd ones by the first user,
// even ones by Bob Writer (created here), every fifth one without an author; statuses
// rotate draft/review/published, every fourth is featured, ratings run 1…5 (none on
// multiples of 6) and the reorder position is the number.
func SeedArticles(ctx context.Context) error {
	var first struct {
		ID int64 `db:"id"`
	}
	if err := db.Table("users").OrderBy("id").Select("id").FirstInto(ctx, &first); err != nil {
		return err
	}
	bob, err := factories.User.Create(ctx, func(user *models.User) { user.Name = "Bob Writer" })
	if err != nil {
		return err
	}
	statuses := []string{"draft", "review", "published"}
	start := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	for n := 1; n <= 12; n++ {
		var author any = first.ID
		switch {
		case n%5 == 0:
			author = nil
		case n%2 == 0:
			author = bob.ID
		}
		var rating, published any
		if n%6 != 0 {
			rating = n%5 + 1
		}
		if statuses[n%3] == "published" {
			published = start.AddDate(0, 0, n)
		}
		now := time.Now().UTC()
		err := db.Table("articles").Insert(ctx, db.Values{
			"title": fmt.Sprintf("Article %d", n), "status": statuses[n%3], "is_featured": n%4 == 0,
			"rating": rating, "sort": n, "published_at": published, "author_id": author, "created_at": now, "updated_at": now,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

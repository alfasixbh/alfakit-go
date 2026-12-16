package seeders

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	alfakit "github.com/alfasixbh/alfakit-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"

	"app/demo"
)

// The public demo's sample data (ALFAKIT_DEMO=true; `demo:reset` runs it alone after
// migrate:fresh): the shared demo account, a team of writers, and enough posts, comments,
// tags, notes, articles and showcase items over the last year for the tables' filters,
// pagination and grouping and the dashboard's widgets to look lived-in. The numbers come
// from a fixed seed, so every reset gives the same data, dated relative to now.
const (
	demoPosts    = 140
	demoArticles = 64
)

// SeedDemo seeds the demo. Outside demo mode it does nothing, so `db:seed` keeps seeding the
// playground's usual data.
func SeedDemo(ctx context.Context) error {
	if !demo.Enabled() {
		return nil
	}
	return seedDemoData(ctx)
}

func seedDemoData(ctx context.Context) error {
	random := rand.New(rand.NewPCG(2026, 12))
	now := date.Now(ctx).UTC().Truncate(time.Second)

	users, err := seedDemoUsers(ctx, now)
	if err != nil {
		return err
	}
	categories, err := insertNames(ctx, "categories", now, "Announcements", "Engineering", "Design", "Guides", "Releases", "Community")
	if err != nil {
		return err
	}
	tags, err := insertNames(ctx, "tags", now, "go", "php", "laravel", "react", "vue", "svelte", "tailwind", "sqlite", "performance", "security", "accessibility", "i18n")
	if err != nil {
		return err
	}
	posts, err := seedDemoPosts(ctx, random, now, users)
	if err != nil {
		return err
	}
	if err := seedDemoRelations(ctx, random, now, posts, tags); err != nil {
		return err
	}
	if err := seedDemoArticles(ctx, random, now, users); err != nil {
		return err
	}
	if err := seedDemoShowcase(ctx, random, now, categories); err != nil {
		return err
	}
	return seedDemoNotifications(ctx, users[0])
}

// seedDemoUsers adds the demo account first, then the writers. Only the demo account's
// password is known; the writers get one nobody knows. The password is hashed once (bcrypt
// is slow by design).
func seedDemoUsers(ctx context.Context, now time.Time) ([]int64, error) {
	known, err := hash.Make(ctx, demo.Password)
	if err != nil {
		return nil, err
	}
	unknown, err := hash.Make(ctx, fmt.Sprintf("writers-%d", now.UnixNano()))
	if err != nil {
		return nil, err
	}
	people := []struct{ name, email, password string }{
		{"Demo Admin", demo.Email, known},
		{"Amira Haddad", "amira@example.com", unknown},
		{"Lucas Martin", "lucas@example.com", unknown},
		{"Priya Raman", "priya@example.com", unknown},
		{"Kenji Watanabe", "kenji@example.com", unknown},
		{"Sofia Rossi", "sofia@example.com", unknown},
		{"Omar Farouk", "omar@example.com", unknown},
		{"Elena Petrova", "elena@example.com", unknown},
	}
	ids := make([]int64, 0, len(people))
	for i, person := range people {
		joined := now.AddDate(0, -12+i, 0)
		id, err := db.Table("users").InsertGetID(ctx, db.Values{
			"name": person.name, "email": person.email, "password": person.password,
			"email_verified_at": joined, "created_at": joined, "updated_at": joined,
		})
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func insertNames(ctx context.Context, table string, now time.Time, names ...string) ([]int64, error) {
	ids := make([]int64, 0, len(names))
	for _, name := range names {
		id, err := db.Table(table).InsertGetID(ctx, db.Values{"name": name, "created_at": now, "updated_at": now})
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

var (
	demoSubjects = []string{
		"panels", "resource tables", "form validation", "relation managers", "dashboards", "chart widgets",
		"table filters", "bulk actions", "notifications", "global search", "dark mode", "right-to-left layouts",
		"file uploads", "wizards", "infolists", "custom pages", "themes", "SQLite in production",
		"Inertia responses", "background jobs", "localization", "keyboard shortcuts", "soft deletes", "exports",
	}
	demoAngles = []string{
		"A first look at %s", "%s in ten minutes", "What's new in %s", "Shipping %s faster",
		"%s: lessons from production", "Testing %s end to end", "Designing better %s", "%s without the boilerplate",
		"A practical guide to %s", "Rethinking %s", "%s, step by step", "Five tips for %s",
	}
	demoParagraphs = []string{
		"We rebuilt this part of the panel from the ground up, keeping the same fluent API while making every piece easier to test.",
		"The server describes the page as a schema, and the renderer draws it with the same components in React, Vue and Svelte.",
		"Validation, authorization and queries stay on the server; the browser only posts the state and shows what comes back.",
		"Tables page, sort, search and filter in SQL, so a list of a hundred rows behaves exactly like a list of a million.",
		"Every string goes through the translator, and every layout works right to left, so Arabic is a first-class language.",
		"We measured the change on a small VPS with SQLite in WAL mode: page loads stayed well under fifty milliseconds.",
		"If you are upgrading, the changelog lists everything that moved; most applications need no changes at all.",
		"Thanks to everyone who reported issues and tried the betas. Keep the feedback coming.",
	}
	demoComments = []string{
		"Great write-up, thanks!", "This is exactly what I needed today.", "Does this work with PostgreSQL too?",
		"Tried it on our staging panel and it just works.", "Could you share the full example?", "Love the RTL support.",
		"The dark mode looks fantastic.", "We switched last week, no regrets.", "Small typo in the second paragraph.",
		"Any plans for a Svelte 5 version?", "How does this compare to the PHP version?", "Bookmarked.",
		"The filters are so much faster now.", "Can the chart widget stack datasets?", "Clear and to the point.",
	}
)

// seedDemoPosts adds posts spread over the last year, newest most often: most published, some
// in review or draft, a few featured, each by one of the team.
func seedDemoPosts(ctx context.Context, random *rand.Rand, now time.Time, users []int64) ([]int64, error) {
	ids := make([]int64, 0, demoPosts)
	for n := range demoPosts {
		subject := demoSubjects[n%len(demoSubjects)]
		title := capitalized(fmt.Sprintf(demoAngles[(n/len(demoSubjects)+n)%len(demoAngles)], subject))
		status := "published"
		switch r := random.IntN(10); {
		case r < 2:
			status = "draft"
		case r < 3:
			status = "review"
		}
		// Ages skew recent: the square of a uniform number, over 360 days.
		age := time.Duration(random.Float64()*random.Float64()*360*24) * time.Hour
		created := now.Add(-age - time.Duration(random.IntN(3600))*time.Second)
		updated := created.Add(time.Duration(random.IntN(72)) * time.Hour)
		if updated.After(now) {
			updated = now
		}
		body := demoBody(random)
		id, err := db.Table("posts").InsertGetID(ctx, db.Values{
			"title": title, "body": body, "status": status, "is_featured": random.IntN(6) == 0,
			"author_id": users[random.IntN(len(users))], "created_at": created, "updated_at": updated,
		})
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func capitalized(text string) string { return strings.ToUpper(text[:1]) + text[1:] }

func demoBody(random *rand.Rand) string {
	count := 2 + random.IntN(3)
	paragraphs := make([]string, 0, count)
	for _, i := range random.Perm(len(demoParagraphs))[:count] {
		paragraphs = append(paragraphs, demoParagraphs[i])
	}
	return strings.Join(paragraphs, "\n\n")
}

// seedDemoRelations adds the posts' comments, tags (with a note on some links) and notes.
func seedDemoRelations(ctx context.Context, random *rand.Rand, now time.Time, posts, tags []int64) error {
	for _, post := range posts {
		for range random.IntN(6) {
			at := now.Add(-time.Duration(random.IntN(90*24)) * time.Hour)
			err := db.Table("comments").Insert(ctx, db.Values{
				"post_id": post, "body": demoComments[random.IntN(len(demoComments))], "created_at": at, "updated_at": at,
			})
			if err != nil {
				return err
			}
		}
		for i, tag := range random.Perm(len(tags))[:1+random.IntN(3)] {
			var note any
			if i == 0 && random.IntN(3) == 0 {
				note = "main"
			}
			if err := db.Table("post_tag").Insert(ctx, db.Values{"post_id": post, "tag_id": tags[tag], "note": note}); err != nil {
				return err
			}
		}
	}
	notes := []string{"Check the intro.", "Add a screenshot.", "Link to the docs.", "Needs a second review.", "Update for the next release.", "Shorten the title."}
	for n := range 36 {
		var post any = posts[random.IntN(len(posts))]
		if n%6 == 5 {
			post = nil // a loose note, for the Associate action
		}
		err := db.Table("notes").Insert(ctx, db.Values{"post_id": post, "body": notes[n%len(notes)], "created_at": now, "updated_at": now})
		if err != nil {
			return err
		}
	}
	return nil
}

// seedDemoArticles adds articles for the tables showcase: statuses, ratings, a reorder
// position, publication dates, a few without an author and a few in the trash.
func seedDemoArticles(ctx context.Context, random *rand.Rand, now time.Time, users []int64) error {
	statuses := []string{"draft", "review", "published", "published"}
	for n := 1; n <= demoArticles; n++ {
		status := statuses[random.IntN(len(statuses))]
		var author, rating, published, deleted any = users[random.IntN(len(users))], nil, nil, nil
		if random.IntN(8) == 0 {
			author = nil
		}
		if random.IntN(5) != 0 {
			rating = 1 + random.IntN(10)
		}
		created := now.Add(-time.Duration(random.IntN(300*24)) * time.Hour)
		if status == "published" {
			published = created.Add(time.Duration(random.IntN(48)) * time.Hour)
		}
		if random.IntN(12) == 0 {
			deleted = now.Add(-time.Duration(random.IntN(72)) * time.Hour)
		}
		subject := demoSubjects[random.IntN(len(demoSubjects))]
		err := db.Table("articles").Insert(ctx, db.Values{
			"title": capitalized(fmt.Sprintf("%s, part %d", subject, 1+n%4)), "status": status, "is_featured": random.IntN(5) == 0,
			"rating": rating, "sort": n, "published_at": published, "author_id": author,
			"created_at": created, "updated_at": created, "deleted_at": deleted,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// seedDemoShowcase adds showcase items with most of their fields filled, so the edit page
// shows every field with a value.
func seedDemoShowcase(ctx context.Context, random *rand.Rand, now time.Time, categories []int64) error {
	items := []struct{ title, kind, color, icon string }{
		{"Launch checklist", "article", "#2563eb", "rocket"},
		{"Quarterly roadmap", "article", "#16a34a", "map"},
		{"Onboarding video", "video", "#f97316", "video"},
		{"Release notes 0.2", "article", "#9333ea", "file-text"},
		{"Design tokens", "article", "#0ea5e9", "palette"},
		{"Conference talk", "video", "#e11d48", "mic"},
		{"Accessibility audit", "article", "#14b8a6", "accessibility"},
		{"Pricing page", "article", "#eab308", "credit-card"},
		{"Support playbook", "article", "#64748b", "life-buoy"},
		{"Product tour", "video", "#8b5cf6", "compass"},
		{"Migration guide", "article", "#059669", "git-branch"},
		{"Community meetup", "video", "#db2777", "users"},
	}
	statuses := []string{"draft", "review", "published"}
	for n, item := range items {
		status := statuses[n%3]
		var published any
		if status == "published" {
			published = now.AddDate(0, 0, -random.IntN(60))
		}
		slug := strings.ReplaceAll(strings.ToLower(item.title), " ", "-")
		slug = strings.ReplaceAll(slug, ".", "-")
		err := db.Table("showcase_items").Insert(ctx, db.Values{
			"title": item.title, "slug": slug, "email": "team@example.com", "status": status, "kind": item.kind,
			"priority": []string{"low", "high"}[n%2], "color": item.color, "icon": item.icon, "token": "showcase",
			"summary":       "A sample item that fills in every field of the showcase form.",
			"tags":          []string{`["go"]`, `["php","go"]`, `["rust","go"]`, `["php"]`}[n%4],
			"keywords":      `["alpha","beta"]`,
			"meta":          `{"audience":"developers","region":"global"}`,
			"translations":  fmt.Sprintf(`{"en":%q,"ar":"عنصر تجريبي"}`, item.title),
			"items":         `[{"name":"Pen","qty":2},{"name":"Notebook","qty":1}]`,
			"blocks":        `[{"type":"heading","data":{"text":"Overview"}},{"type":"paragraph","data":{"body":"Written for the demo."}}]`,
			"snippet":       `{"enabled": true, "retries": 3}`,
			"body_html":     "<p>This item was written for the <strong>public demo</strong>. Edit it freely: the data resets every hour.</p>",
			"body_markdown": "## Notes\n\n- Edit anything\n- The demo resets every hour",
			"quantity":      float64(10 + random.IntN(90)),
			"category_id":   categories[n%len(categories)], "is_active": n%3 != 0, "accepted": true,
			"published_on": now.AddDate(0, 0, -n*7).Format(time.DateOnly), "published_at": published,
			"starts_at": fmt.Sprintf("%02d:%02d:00", 8+n%10, (n*15)%60), "amount": fmt.Sprintf("%d.%02d", 10+random.IntN(500), random.IntN(100)),
			"amount_cents": 500 + random.IntN(20000), "rating": float64(10 * random.IntN(11)),
			"created_at": now.AddDate(0, 0, -n), "updated_at": now.AddDate(0, 0, -n),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// seedDemoNotifications puts a few notifications in the demo account's bell.
func seedDemoNotifications(ctx context.Context, user int64) error {
	notifications := []*alfakit.Notification{
		alfakit.NewNotification().Title("Welcome to the AlfaKit Go demo").
			Body("Everything here is sample data: edit, delete and create freely. It all resets every hour.").Info().
			Actions(alfakit.NewNotificationAction("posts").Label("Open posts").URL("/admin/posts").MarkAsRead()),
		alfakit.NewNotification().Title("Some posts are waiting for review").Warning().
			Actions(alfakit.NewNotificationAction("review").Label("Open posts").URL("/admin/posts").MarkAsRead()),
		alfakit.NewNotification().Title("Weekly report is ready").Body("Open Reports in the sidebar.").Success(),
	}
	for _, notification := range notifications {
		if err := notification.SendToDatabase(ctx, alfakit.UserNotifiable(user)); err != nil {
			return err
		}
	}
	return nil
}

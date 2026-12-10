package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_08_000000_create_posts_table", Run: createPostsTable},
	{Name: "2026_12_08_000001_create_notifications_table", Run: createNotificationsTable},
	{Name: "2026_12_08_000100_create_comments_and_tags_tables", Run: createCommentsAndTagsTables},
	{Name: "2026_12_08_000300_create_articles_table", Run: createArticlesTable},
	{Name: "2026_12_08_000400_create_showcase_tables", Run: createShowcaseTables},
	{Name: "2026_12_10_000000_create_notes_table", Run: createNotesTable},
}

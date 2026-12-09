package admin

import (
	"context"

	"go.laravel.com/db"

	alfakit "github.com/alfasixbh/alfakit-go"
)

var statuses = []alfakit.Option{{Value: "draft", Label: "Draft"}, {Value: "review", Label: "Review"}, {Value: "published", Label: "Published"}}

// filteredPosts are the posts of the dashboard's status filter (all without one).
func filteredPosts(ctx *alfakit.WidgetContext) *db.Query {
	query := db.Table("posts")
	if status := ctx.PageFilter("status"); status != "" {
		query = query.WhereEq("status", status)
	}
	return query
}

// Dashboard is the panel's dashboard: post stats, a chart of posts per status with a filter,
// and the latest posts, filtered by status from a form above the widgets.
func Dashboard() *alfakit.Dashboard {
	return alfakit.NewDashboard().Columns(2).Widgets(postStats(), postsByStatus(), latestPosts()).FiltersForm(statusFilter)
}

// statusFilter is the dashboards' filters form: a post status.
func statusFilter(*alfakit.Scope) *alfakit.Form {
	return alfakit.NewForm(alfakit.NewSelect("status").Options(statuses...))
}

// postStats counts the posts (of the dashboard's status filter), featured posts and comments.
func postStats() *alfakit.StatsOverviewWidget {
	return alfakit.NewStatsOverviewWidget("post-stats").Heading("Posts").PollingInterval("30s").Columns(3).
		Stats(func(ctx *alfakit.WidgetContext) ([]*alfakit.Stat, error) {
			total, err := filteredPosts(ctx).Count(ctx.Context())
			if err != nil {
				return nil, err
			}
			featured, err := filteredPosts(ctx).WhereEq("is_featured", true).Count(ctx.Context())
			if err != nil {
				return nil, err
			}
			comments, err := db.Table("comments").Count(ctx.Context())
			if err != nil {
				return nil, err
			}
			return []*alfakit.Stat{
				alfakit.NewStat("Posts", total).Description("All time").DescriptionIcon("file-text").Color("primary").Chart(3, 5, 2, 8, 6),
				alfakit.NewStat("Featured", featured).Description("On the front page").Color("success").Icon("star"),
				alfakit.NewStat("Comments", comments).Description("Across all posts").Icon("message-square"),
			}, nil
		})
}

// postsByStatus is a chart of the posts per status, all or featured only.
func postsByStatus() *alfakit.ChartWidget {
	return alfakit.NewChartWidget("posts-by-status", "bar").Heading("Posts per status").Description("Of the selected period").
		Filters(alfakit.Option{Value: "all", Label: "All time"}, alfakit.Option{Value: "featured", Label: "Featured only"}).
		Data(func(ctx *alfakit.WidgetContext) (any, error) {
			counts, labels := []int{}, []string{}
			for _, status := range statuses {
				query := db.Table("posts").WhereEq("status", status.Value)
				if ctx.Filter == "featured" {
					query = query.WhereEq("is_featured", true)
				}
				count, err := query.Count(ctx.Context())
				if err != nil {
					return nil, err
				}
				counts, labels = append(counts, count), append(labels, status.Label)
			}
			return alfakit.Map{"datasets": []alfakit.Map{{"label": "Posts", "data": counts}}, "labels": labels}, nil
		})
}

// latestPosts is a table of the newest posts, five per page.
func latestPosts() *alfakit.TableWidget {
	return alfakit.NewTableWidget("latest-posts").Heading("Latest posts").ModelLabels("post", "posts").ColumnSpan(1).
		Source(alfakit.NewTableSource("posts")).
		Table(func(*alfakit.Scope) *alfakit.Table {
			return alfakit.NewTable(alfakit.NewTextColumn("title").Searchable().Sortable(), alfakit.NewTextColumn("status").Badge()).
				DefaultSort("id", "desc").Paginated(5)
		})
}

// postsPerStatus counts the posts per status (under the posts list).
func postsPerStatus() alfakit.Widget {
	return alfakit.NewStatsOverviewWidget("posts-per-status").Columns(3).
		Stats(func(ctx *alfakit.WidgetContext) ([]*alfakit.Stat, error) {
			var stats []*alfakit.Stat
			for _, status := range []struct{ value, label, color string }{{"draft", "Drafts", "gray"}, {"review", "In review", "warning"}, {"published", "Published", "success"}} {
				count, err := countWhere(ctx.Context(), "status", status.value)
				if err != nil {
					return nil, err
				}
				stats = append(stats, alfakit.NewStat(status.label, count).Color(status.color))
			}
			return stats, nil
		})
}

func countWhere(ctx context.Context, column string, value any) (int, error) {
	return db.Table("posts").WhereEq(column, value).Count(ctx)
}

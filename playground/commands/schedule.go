package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/demo"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("inspire").Hourly()

	// The public demo rebuilds itself on the hour (DEMO.md). No WithoutOverlapping: its lock
	// would live in the cache table that the reset drops.
	s.Command("demo:reset").Hourly().When(demoEnabled)
}

func demoEnabled(context.Context) (bool, error) { return demo.Enabled(), nil }

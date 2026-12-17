package task

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/scheduler"
)

// FileSweeper sweeps files whose deletion grace period has expired.
type FileSweeper interface {
	Sweep(context.Context, time.Time) error
}

// OrphanCleaner tombstones files whose owner binding no longer points at a
// consumer and whose retention window has passed.
type OrphanCleaner interface {
	CleanupOrphans(context.Context, time.Time) error
}

// Files is the file work the scheduler drives.
type Files interface {
	FileSweeper
	OrphanCleaner
}

func filesSweep(fileSvc FileSweeper) scheduler.Task {
	return scheduler.Task{
		Name:       "files.sweep",
		Schedule:   scheduler.Every(5 * time.Minute),
		RunOnStart: true,
		Timeout:    5 * time.Minute,
		Run: func(ctx context.Context) error {
			return fileSvc.Sweep(ctx, time.Now())
		},
	}
}

// filesPrune runs once a day at 01:00 server-local time.
// It only marks rows; filesSweep destroys the bytes after the purge grace.
func filesPrune(fileSvc OrphanCleaner) scheduler.Task {
	return scheduler.Task{
		Name:     "files.prune",
		Schedule: scheduler.Cron("0 1 * * *"),
		Timeout:  10 * time.Minute,
		Run: func(ctx context.Context) error {
			return fileSvc.CleanupOrphans(ctx, time.Now())
		},
	}
}

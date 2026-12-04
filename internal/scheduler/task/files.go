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

package app

import (
	"time"

	"github.com/lin-snow/ech0/internal/app/lifecycle"
	"github.com/lin-snow/ech0/internal/scheduler"
	"github.com/lin-snow/ech0/internal/scheduler/task"
)

var _ lifecycle.Component = (*scheduler.Runner)(nil)

func buildScheduler(files task.Files, state task.State, notifications task.Notifications, orphanRetention time.Duration) (*scheduler.Runner, error) {
	return scheduler.NewRunner(scheduler.Options{
		Location: time.Local,
		Tasks:    task.Tasks(files, state, notifications, orphanRetention),
	})
}

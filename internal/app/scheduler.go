package app

import (
	"time"

	"github.com/lin-snow/ech0/internal/app/lifecycle"
	"github.com/lin-snow/ech0/internal/scheduler"
	"github.com/lin-snow/ech0/internal/scheduler/task"
)

var _ lifecycle.Component = (*scheduler.Runner)(nil)

func buildScheduler(fileSvc task.FileSweeper, creds task.CredentialCleaner) (*scheduler.Runner, error) {
	return scheduler.NewRunner(scheduler.Options{
		Location: time.UTC,
		Tasks:    task.Tasks(fileSvc, creds),
	})
}

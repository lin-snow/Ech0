// Package task contains the global tasks scheduled by internal/scheduler. It
// binds scheduler entries to service operations; scheduling mechanics stay in
// the parent package.
//
// Ports are named for the single operation they expose (FileSweeper,
// NotificationPruner, CredentialStore); the composite ports name the role the
// scheduler drives (Files, State, Notifications).
package task

import (
	"time"

	"github.com/lin-snow/ech0/internal/scheduler"
)

// Tasks returns the scheduled task catalog. Add new tasks here, not in the
// composition root. A non-positive orphanRetention leaves the orphan pass out.
func Tasks(files Files, state State, notifications Notifications, orphanRetention time.Duration) []scheduler.Task {
	tasks := []scheduler.Task{
		filesSweep(files),
		stateSweep(state),
		notificationsDeliver(notifications),
		notificationsPrune(notifications),
	}
	if orphanRetention > 0 {
		tasks = append(tasks, filesPrune(files))
	}
	return tasks
}

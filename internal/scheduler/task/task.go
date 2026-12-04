// Package task contains the global tasks scheduled by internal/scheduler. It
// binds scheduler entries to service operations; scheduling mechanics stay in
// the parent package.
package task

import "github.com/lin-snow/ech0/internal/scheduler"

// Tasks returns the scheduled task catalog. Add new tasks here, not in the
// composition root.
func Tasks(fileSvc FileSweeper, creds CredentialCleaner) []scheduler.Task {
	return []scheduler.Task{
		filesSweep(fileSvc),
		credentialsSweep(creds),
	}
}

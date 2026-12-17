// Package reconciler drains the settings reconcile queue. The service owns the
// state machine and business rules; this type owns the queue's lifetime.
package reconciler

import "context"

// Service is the slice of service.SettingService the reconciler needs.
type Service interface {
	Next(ctx context.Context) (string, bool)
	Reconcile(ctx context.Context, key string) error
}

// Reconciler applies queued setting revisions until the process stops.
type Reconciler struct {
	svc Service
}

func New(svc Service) *Reconciler {
	return &Reconciler{svc: svc}
}

// Run drains one key at a time until the process context ends. Apply failures
// are persisted per group and surfaced through the group's status; they do not
// stop the process, and the next update retries.
func (r *Reconciler) Run(ctx context.Context) error {
	for {
		key, ok := r.svc.Next(ctx)
		if !ok {
			return nil
		}
		_ = r.svc.Reconcile(ctx, key)
	}
}

// Stop is a no-op: Run owns nothing beyond the context it blocks on.
func (r *Reconciler) Stop(context.Context) error { return nil }

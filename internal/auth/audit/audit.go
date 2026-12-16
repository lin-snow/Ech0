// Package audit records authorization refusals. It is the evidence half of
// authz: authz decides, audit remembers. Only refusals are recorded — an
// allow-list log would have the volume of an access log and none of the point.
package audit

import (
	"context"
	"log/slog"
	"time"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

// Record is one refusal. It deliberately carries no resource id: what kind of
// record was refused is diagnostic, which one is a data-protection liability.
type Record struct {
	At        time.Time
	RequestID string
	Action    string
	Resource  authz.ResourceType
	Reason    authz.Reason
	ActorID   entity.UserID
	Kind      entity.CredentialKind
}

// Sink receives refusals. Emit runs after the response status is decided, so
// it must not block on I/O the process does not own.
type Sink interface {
	Emit(context.Context, Record)
}

type recorder struct {
	sink      Sink
	requestID string
	denied    bool
}

type recorderKey struct{}

// With attaches a recorder to the request context. A nil sink leaves the
// context untouched: audit is wired per process, never implicitly global.
func With(ctx context.Context, sink Sink, requestID string) context.Context {
	if sink == nil {
		return ctx
	}
	return context.WithValue(ctx, recorderKey{}, &recorder{sink: sink, requestID: requestID})
}

// Denied records the first refusal of a request. Later refusals are dropped:
// one request has one outcome, and a scanner must not amplify the log.
func Denied(ctx context.Context, d *authz.DenialError) {
	rec, ok := ctx.Value(recorderKey{}).(*recorder)
	if !ok || rec.denied {
		return
	}
	rec.denied = true
	actor := authz.ActorFrom(ctx)
	rec.sink.Emit(ctx, Record{
		At:        time.Now(),
		RequestID: rec.requestID,
		Action:    d.Action,
		Resource:  d.Resource,
		Reason:    d.Reason,
		ActorID:   actor.UserID(),
		Kind:      actor.Kind(),
	})
}

// LogSink writes one structured line per refusal. A deployable trail starts as
// a log; a table is added only when a query needs it.
type LogSink struct{}

func (LogSink) Emit(_ context.Context, r Record) {
	slog.Warn("authz refused",
		"request_id", r.RequestID,
		"action", r.Action,
		"resource", string(r.Resource),
		"reason", string(r.Reason),
		"actor_id", r.ActorID.String(),
		"credential", string(r.Kind),
	)
}

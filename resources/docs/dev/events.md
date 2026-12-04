# Events

Status: implemented in `internal/event` (contract) and `internal/event/bus`
(adapter); the bus itself is vendored in `pkg/busen`; wired in
`internal/app/event.go`.

Scope: in-process, typed, best-effort facts between services and their
consumers. Out of scope: durable delivery, cross-process fan-out,
request/response, and state transfer. Webhooks are a subscriber, not a bus
feature; see [Webhook](webhook.md).

## Decision

- `pkg/busen` is vendored verbatim from the sibling checkout. Do not edit it
  here; fix findings upstream and copy the tree again. `pkg/leakcheck` comes
  with it because busen's test `TestMain` uses it.
- Only `internal/event/bus` and `internal/app/event.go` import busen. Services
  and subscribers see `*bus.Bus`, `bus.Registration`, and `bus.Subscriber`.
- The composition root constructs and owns the bus; it never publishes. A
  service receives `*bus.Bus` in its constructor and calls `Notify` (or
  `Emit`) exactly where the fact becomes true.
- Events are plain Go values in `internal/event`, one file per aggregate. They
  implement `Named` (stable log name) and, when ordering matters, `Keyed`
  (ordering key). The bus routes on the Go type, so **the type is the
  subscription key**.
- `internal/event` may import `internal/entity`. It must not import
  `internal/service`, `internal/db`, or any transport package.
- busen is generic: `Publish[T]` and `Subscribe[T]` match on
  `reflect.TypeFor[T]()`. Subscribe with the same static type that is
  published; `any` or an interface type creates a separate namespace.

## Why not `event.proto`

`proto/event/event.proto` is the external webhook envelope, not the in-process
event type. Keeping the two separate matters:

1. The event type is the routing key. Deriving it from codegen means a
   subscription depends on a generated symbol, and every schema change becomes
   a routing change.
2. Layering: proto is a transport concern. Domain events must not depend on a
   transport schema; the mapping belongs at the edge that speaks proto.
3. Proto messages are pointer-shaped and mutable. Go event structs are
   copied into the subscriber, which is what makes "immutable after publish"
   enforceable.
4. `just gen-check` must stay clean; an internal schema change would force a
   proto regeneration for no external consumer.

When an external consumer appears, define its message in `event.proto` and map
from the Go event at the boundary. Do not reuse the internal struct as the
wire type.

## Contracts

```go
// internal/event
type Named interface{ EventName() string }
type Keyed interface{ OrderingKey() string }

type EchoCreated struct{ Echo entity.Echo } // echo.created
type EchoUpdated struct{ Echo entity.Echo } // echo.updated
type EchoDeleted struct{ Echo entity.Echo } // echo.deleted

type CommentCreated struct{ Comment entity.Comment }       // comment.created
type CommentStatusUpdated struct{ Comment entity.Comment } // comment.status.updated
type CommentDeleted struct{ Comment entity.Comment }       // comment.deleted

type UserCreated struct{ User entity.User } // user.created
type UserUpdated struct{ User entity.User } // user.updated

// internal/event/bus
type Options struct {
    DefaultBuffer   int
    DefaultOverflow busen.OverflowPolicy
    Logger          *slog.Logger
}

func New(opts Options) *Bus
func (b *Bus) Emit[T any](ctx context.Context, evt T) error
func (b *Bus) Notify[T any](ctx context.Context, evt T)
func (b *Bus) Core() *busen.Bus
func (b *Bus) Close(ctx context.Context) error

type Registration func(*busen.Bus) (func(), error)
type Subscriber interface{ Registrations() []Registration }

func On[T any](handler func(context.Context, T) error, opts ...busen.SubscribeOption) Registration

func NewEventRegistry(bus *Bus, subscribers []Subscriber) *EventRegistrar
```

`Emit` attaches `WithKey` automatically when the value implements
`event.Keyed` and returns a non-empty key.

## Emit or Notify

| | `Emit` | `Notify` |
| --- | --- | --- |
| Returns | joined handler error | nothing |
| Sync subscriber | runs inline | runs inline, failure logged |
| Async subscriber | enqueued | enqueued |
| Use for | a side effect the caller owns (cache invalidation, required write) | best effort (webhook, index refresh) |

Never use `Notify` when request correctness depends on the consumer having
run. Never invalidate a cache from `Notify`.

## Delivery semantics

| Concern | Rule |
| --- | --- |
| Sync subscriber | Runs before `Emit` returns; its error is joined into the return value. |
| Async subscriber | Needs `busen.Async()`; runs on busen's worker goroutines after the publish returns. |
| Buffer | `busen.WithBuffer(n)`, else `ECH0_EVENT_DEFAULT_BUFFER` (512), else busen's default. |
| Overflow | `block` (default) blocks the publisher; `fail_fast` returns `ErrBufferFull`; `drop_newest`/`drop_oldest` drop and call the drop hook. |
| Ordering | Only per key, and only with a keyed async subscriber; without a key, async order is unspecified. |
| Handler error | Sync: returned to the publisher. Async: logged through `OnHandlerError`. |
| Panic | Recovered, logged through `OnHandlerPanic`; the bus stays alive. |
| Closed bus | `Publish` returns `busen.ErrClosed`; `Notify` logs it. |
| Subject | Events are values; subscribers must treat slices/maps as read-only. |

There is no retry, no persistence, and no cross-process delivery. A consumer
that must not lose work persists it itself.

## Wiring and shutdown

`app.New` calls `buildEvents(cfg, subscribers...)`: it builds the bus, installs
every registration, and aborts before any component starts if a pattern or
handler is invalid. The runtime is one `lifecycle.Component` declared after the
database closer and before the publishers:

```
start:  db → bus → http server → settings reconciler → scheduler
stop:   scheduler → reconciler → server → bus → storage closers → db
```

The bus stops after the server so no request publishes into a closed bus, and
before the database so drained handlers still see live rows.

`Register` is idempotent and rolls back already-installed subscriptions in
reverse order on failure. `Stop` closes the bus first: new publishes fail with
`ErrClosed`, and work already accepted by async subscribers is drained within
the budget. Then it calls `Stop`/`Wait` on subscribers implementing
`bus.Draining`, which own queues the bus cannot see. Closing before
unsubscribing matters: an unsubscribed handler disappears from the bus
registry, so the drain would no longer wait for its queue. A handler that
outlives the budget fails the stop with `busen.ErrCloseIncomplete` instead of
hanging the process.

## Adding an event

1. Add the struct to `internal/event/<aggregate>.go` and implement `Named`,
   plus `Keyed` when ordering matters. No pointers to mutable state, no
   contexts, no database handles.
2. Put the consumer's registrations in `internal/<package>/<name>_sub.go` as a
   `bus.Subscriber`; return `bus.On(handler, busen.Async(), busen.WithBuffer(n))`
   for side effects.
3. Append the subscriber to `buildEvents(cfg, ...)` in `app.New`.
4. Publish from the service with the injected `*bus.Bus`.
5. Test with `go test ./internal/event/... ./internal/app/`.

Rules: events are past-tense facts; publish only after the state change is
durable; do not subscribe in constructors; do not add a second bus; do not
edit `pkg/busen` locally.

## Config

| Env | Default | Meaning |
| --- | --- | --- |
| `ECH0_EVENT_DEFAULT_BUFFER` | `512` | Async queue length when a subscription sets none. Must be positive. |
| `ECH0_EVENT_DEFAULT_OVERFLOW` | `block` | `block`, `fail_fast`, `drop_newest`, or `drop_oldest`. |

An unknown value fails `config.Load`, so a typo cannot silently change delivery
semantics.

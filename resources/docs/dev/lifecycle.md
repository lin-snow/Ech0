# Process Lifecycle

How ech0 starts, runs, and stops. One direction of control:

```
main → app.New → lifecycle.New → App.Run
                                   ├─ Component.Run (server, settings reconciler, event runtime)
                                   └─ Component.Stop in reverse (scheduler, reconciler, server,
                                      event runtime, storage, db)
```

Read the code in this order: `cmd/ech0/main.go`, `internal/app/app.go`,
`internal/app/database.go`, `internal/app/settings.go`,
`internal/app/storage.go`, `internal/app/event.go`, `internal/app/server.go`,
`internal/app/lifecycle/lifecycle.go`, `internal/server/server.go`.

## The context tree

| Context  | Created by                                   | Ends when                                            | Used for               |
| -------- | -------------------------------------------- | ---------------------------------------------------- | ---------------------- |
| process  | `main`, from SIGINT/SIGTERM                  | a signal arrives                                     | the only cancel source |
| app      | `errgroup.WithContext` in `App.Run`          | first component fails, or the process context is done | broadcast to `Run`     |
| request  | `net/http`, per connection                   | client disconnects or the response completes         | handlers               |
| shutdown | `WithoutCancel` + `ECH0_SHUTDOWN_TIMEOUT` in `App.Run` | every `Stop` returns or the budget expires   | `Stop` only            |

Rules:

1. Contexts are created once and only derived downward. Nothing below `main`
   creates a fresh process context; nothing cancels upward except the
   errgroup's first-error cancel.
2. Constructors take no context, do not block, start no goroutine. `New`
   builds; `Run` runs.
3. Every component owns both halves of its lifetime: `Run` serves until the
   process context ends, `Stop` releases what `Run` left behind. `Stop` never
   sees the cancelled run context; the kernel hands it a fresh budgeted one.
4. Start order is declaration order in `app.New`; stop order is the reverse, so
   a user stops before what it uses. `app` hands `lifecycle` one flat list;
   `lifecycle` knows nothing about the objects.
5. One error exit. `Run` and `Stop` errors are joined; `main` logs once and
   exits once. A component returning nil from `Run` before any cancellation is a
   failure, not a success.

## Shutdown choreography

1. SIGINT/SIGTERM cancels the process context; `stop()` restores default
   signal handling, so a second signal kills a stuck drain instead of being
   swallowed.
2. The errgroup cancels every `Run`; each returns once it has stopped doing
   work, without draining.
3. `App.Run` waits for every `Run` to return, then builds the shutdown context
   and calls `Stop` in reverse declaration order.
4. `Server.Stop` drains in-flight requests within `ECH0_SHUTDOWN_TIMEOUT`
   (default 10s), then aborts the remaining connections.
5. The event runtime stops accepting publishes, drains accepted async events
   within the same budget, then storage closes and the database closes last.
6. `main` reports the joined error and exits with status 1 on failure.

## Adding a component

- **Long-running** (listener, queue drain, SSE hub): implement
  `lifecycle.Component`. `Run` blocks until the context ends; `Stop` releases
  what is left (`return nil` when there is nothing to release). Declare it in
  `app.New` after what it depends on.
- **Resource holder** (database, file store): pass it to
  `lifecycle.Closer(...)`; it idles in `Run` and closes in `Stop`. Write an
  explicit component when the close needs the budget or can fail.
- **Event subscriber**: implement `bus.Subscriber` returning `bus.On`
  registrations and append it in `buildEvents`; do not subscribe in a
  constructor. See `events.md`.
- **Route owner**: implement `server.Module`, register in `server.NewRouter`.
- **Shutdown order that is not reverse-declaration**: add explicit phases when
  a second such component exists; do not pre-build that machinery for one.

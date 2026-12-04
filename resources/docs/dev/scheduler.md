# Scheduler

Status: implemented in `internal/scheduler`; wired in `internal/app/scheduler.go`.

Scope: periodic in-process tasks. Out of scope: durable jobs, task CRUD,
admin APIs, metrics, and distributed leadership.

## Decision

- `internal/scheduler` is a flat mechanism package.
- `scheduler.Task` is the unit of work. Concrete global tasks live in
  `internal/scheduler/task`; `task.Tasks` assembles the catalog. Each task
  factory takes only the dependencies it needs. `internal/app/scheduler.go`
  constructs the Runner and is the only scheduler-specific part of the
  composition root.
- Do not add a top-level `internal/task` package. The task subpackage belongs
  under the scheduler it serves.
- One `scheduler.Runner` is one `lifecycle.Component`; tasks are not lifecycle
  components.
- `internal/job` is reserved for durable submitted operations. Do not create it
  until a real payload/status/progress/cancel/history requirement exists.
- Never use `internal/jobs`.

The scheduler triggers work. It does not persist state, retry, deduplicate, or
provide exactly-once execution. Correctness belongs to idempotent operations
and database leases.

## Contracts

```go
var ErrAlreadyStarted = errors.New("scheduler: already started")

type Task struct {
    Name       string
    Schedule   Schedule
    RunOnStart bool
    Timeout    time.Duration
    Run        func(context.Context) error
}

type Options struct {
    Location *time.Location
    Tasks    []Task
}

func NewRunner(opts Options) (*Runner, error)
func (r *Runner) Run(ctx context.Context) error
func (r *Runner) Stop(ctx context.Context) error

func Every(d time.Duration) Schedule
func Cron(expr string) Schedule
```

`NewRunner` validates non-empty unique names, non-nil `Run`, positive
`Timeout`, positive `Every` intervals, and cron expressions. Validation
failure prevents `app.New` from starting any component.

`Run` is single-use. A second call returns `ErrAlreadyStarted`. `Stop` is a
no-op: `Run` owns the task goroutines and waits for them before returning.

## Semantics

| Concern | Rule |
| --- | --- |
| Concurrency | One run per task at a time; different tasks may run concurrently. |
| Task order | Unspecified. Tasks must be independent. |
| `Every(d)` | Wait at least `d` after the previous run ends. Not fixed rate. |
| `Cron(expr)` | Standard five-field cron, no seconds. Next future occurrence after the previous run ends. |
| Timezone | `Options.Location`; default UTC. Expressions must not embed `TZ=` or `CRON_TZ=`. DST follows the parser. |
| Missed runs | Not replayed. |
| `RunOnStart` | Run once synchronously before the first wait. The next occurrence is computed after it returns. Not catch-up. |
| Timeout | Every run gets `context.WithTimeout`; timeout cancels that run. |
| Errors | Log and continue with the next occurrence. No retry loop. |
| Panic | Recover per run, log the stack, and keep the runner alive. |
| Shutdown | Stop scheduling, cancel in-flight runs, wait for all task goroutines. |
| Multi-instance | Every process schedules; no leader election. Use DB leases or idempotent effects. |

A task must return when its context is canceled and must not spawn untracked
goroutines. Shutdown is contract-based: a task that ignores ctx can block
`Run` indefinitely. Go cannot safely force-kill it; the supervisor is the
backstop. Do not add a scheduler deadline that closes the database under a
running task.

## Wiring

`app.New` is the composition root. It constructs `fileSvc` once and shares it:

```text
app.New
  fileSvc := service.NewFileService(...)
  buildHTTP(cfg, settingSvc, fileSvc)
  buildScheduler(fileSvc)
    task.Tasks(fileSvc)
  lifecycle.New(cfg.ShutdownTimeout, closers..., srv, settingsWorker, scheduler)
```

The scheduler is appended last, so it stops first, before the settings worker,
HTTP server, and resource closers.

`internal/scheduler/task` owns the task list, names, schedules, timeouts, and
the binding to narrow service interfaces. `app.New` only supplies `fileSvc`;
`internal/app/scheduler.go` passes it through. The subpackage keeps the
top-level `internal/` namespace clean, keeps task functions out of `app`, and
does not duplicate the execution manager: `internal/scheduler` still owns
execution.

`settingsWorker` remains queue-driven and separate. The scheduler only owns
time-driven work.

## Job boundary

Use `job` when work is submitted by a user or system, persisted, and needs
status, progress, cancellation, or history. Use `scheduler.Task` when work is
only time-triggered.

A scheduled task that needs a job calls a narrow `Submitter`; the scheduler
core does not import `job`. Treat `ErrAlreadyRunning` as a skipped occurrence.
The scheduler itself has no status endpoint and no `RunNow`.

## First task

| Name | Schedule | Run on start | Timeout | Run |
| --- | --- | --- | --- | --- |
| `files.sweep` | `Every(5m)` | yes | 5m | `task.Tasks` -> `filesSweep` -> `FileService.Sweep` |

`FileService.Sweep` leases due tombstones, deletes bytes first, then deletes
rows. Repeating it is safe.

## Operational notes

- Pending-file expiry is unresolved. `Prepare` claims pending rows have a purge
  deadline (`internal/service/files.go:47-48`), but insertion does not set
  `purge_at` (`internal/service/files.go:58-69`). `ListPurgeCandidates` selects
  by `purge_at` (`internal/db/queries/files.sql:45-51`), while `LeaseFile`
  requires `deleting_at IS NOT NULL` (`internal/db/queries/files.sql:53-55`).
  Current sweep only reaps tombstones. Either correct the comment or add a
  separate pending-expiry state and query first.
- `Timeout < lease` is necessary, not sufficient. Correctness relies on the
  exact lease check in `DeleteFile` and idempotent object deletion. The
  `ClaimPurge` comment must not claim that two sweeps can never select the same
  row.

## Tests

`go test ./internal/scheduler` covers validation, `RunOnStart`, no overlap,
timeout, panic recovery, shutdown waiting, single use, and cron timezone
handling. Scheduler tests use a fake clock; they do not sleep to advance time.

## Principles

1. Separate mechanism, entry points, and policy: scheduler knows time,
   `internal/scheduler/task` knows schedule bindings, services know business
   rules, and `internal/app` composes them.
2. One lifecycle component per subsystem, not per task.
3. Fail fast at construction; fail soft at runtime.
4. Shutdown is contract-based; do not hide an unbounded task behind a second
   deadline.
5. Add abstractions only for observed requirements.

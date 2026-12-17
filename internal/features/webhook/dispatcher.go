package webhook

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
)

const (
	ingressSize       = 256
	endpointQueueSize = 128
	maxAttempts       = 4
	idleTimeout       = 10 * time.Minute
	maxRetryAfter     = 30 * time.Second
)

// StatusWriter records the terminal result of one event delivery. The
// repository implementation must not touch the row's version.
type StatusWriter interface {
	SetDeliveryStatus(ctx context.Context, id entity.WebhookID, statusCode int32, lastError string, at time.Time) error
}

// Dispatcher is one bus subscriber and one delivery pipeline. It owns the
// ingress, the endpoint registry snapshot, and every endpoint worker.
type Dispatcher struct {
	ingress  chan any
	registry *Registry
	sender   *Sender
	status   StatusWriter
	selector func(Endpoint, string) bool

	mu      sync.Mutex
	cancel  context.CancelFunc
	started bool
	stopped bool
	run     *dispatchRun
	workers map[entity.WebhookID]*worker
}

type dispatchRun struct {
	done chan struct{}
	wg   sync.WaitGroup
}

// NewDispatcher builds the pipeline but starts no goroutine. The first
// accepted bus event starts it, so a process that never receives an event
// pays nothing. status may be nil in tests.
func NewDispatcher(registry *Registry, sender *Sender, status StatusWriter) *Dispatcher {
	return &Dispatcher{
		ingress:  make(chan any, ingressSize),
		registry: registry,
		sender:   sender,
		status:   status,
		workers:  make(map[entity.WebhookID]*worker),
	}
}

// Registrations wires the dispatcher as one bus subscriber.
//
//nolint:contextcheck // the dispatcher owns a process-lifetime context, not the publisher ctx.
func (d *Dispatcher) Registrations() []eventbus.Registration {
	return []eventbus.Registration{
		eventbus.On[event.EchoCreated](func(ctx context.Context, e event.EchoCreated) error {
			return d.accept(e)
		}),
		eventbus.On[event.EchoPublished](func(ctx context.Context, e event.EchoPublished) error {
			return d.accept(e)
		}),
		eventbus.On[event.EchoUpdated](func(ctx context.Context, e event.EchoUpdated) error {
			return d.accept(e)
		}),
		eventbus.On[event.EchoDeleted](func(ctx context.Context, e event.EchoDeleted) error {
			return d.accept(e)
		}),
		eventbus.On[event.CommentCreated](func(ctx context.Context, e event.CommentCreated) error {
			// Webhooks mirror the public site, so a comment still awaiting
			// moderation never reaches an external endpoint. The predicate is
			// owned here rather than by the publisher: only approved comments
			// are public, and that is a subscriber decision.
			if !e.Comment.Public() {
				return nil
			}
			return d.accept(e)
		}),
		eventbus.On[event.CommentStatusUpdated](func(ctx context.Context, e event.CommentStatusUpdated) error {
			return d.accept(e)
		}),
		eventbus.On[event.CommentDeleted](func(ctx context.Context, e event.CommentDeleted) error {
			return d.accept(e)
		}),
	}
}

// Start begins the dispatcher loop. It is idempotent.
func (d *Dispatcher) Start() {
	d.mu.Lock()
	if d.started || d.stopped {
		d.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.started = true
	run := &dispatchRun{done: make(chan struct{})}
	d.run = run
	d.mu.Unlock()
	go d.loop(ctx, run)
}

// Stop cancels queued and in-flight work. Wait then drains only the dispatch
// goroutines; pending deliveries are deliberately dropped on shutdown.
func (d *Dispatcher) Stop() {
	d.mu.Lock()
	d.stopped = true
	cancel := d.cancel
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Wait blocks until the loop and every worker have returned. The bus calls it
// after Stop; a missing Start makes it a no-op.
func (d *Dispatcher) Wait() {
	d.mu.Lock()
	run := d.run
	d.mu.Unlock()
	if run != nil {
		<-run.done
	}
}

func (d *Dispatcher) accept(evt any) error {
	d.mu.Lock()
	stopped := d.stopped
	d.mu.Unlock()
	if stopped {
		return nil
	}
	select {
	case d.ingress <- evt:
		d.ensureStarted()
		return nil
	default:
		slog.Debug("webhook ingress full; dropping event", "event_type", eventName(evt))
		return nil
	}
}

func (d *Dispatcher) ensureStarted() {
	d.mu.Lock()
	started, stopped := d.started, d.stopped
	d.mu.Unlock()
	if stopped {
		return
	}
	if !started {
		d.Start()
	}
}

func (d *Dispatcher) loop(ctx context.Context, run *dispatchRun) {
	defer func() {
		run.wg.Wait()
		close(run.done)
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case evt := <-d.ingress:
			d.dispatch(ctx, run, evt)
		}
	}
}

func (d *Dispatcher) dispatch(ctx context.Context, run *dispatchRun, evt any) {
	envelope, err := Project(evt, NewEventID(), time.Now())
	if err != nil {
		slog.Warn("webhook: projecting event", "event_type", eventName(evt), "error", err)
		return
	}
	body, err := protojson.Marshal(envelope)
	if err != nil {
		slog.Warn("webhook: marshal envelope", "event_id", envelope.Id, "error", err)
		return
	}
	for _, endpoint := range d.registry.Enabled() {
		if d.selector != nil && !d.selector(endpoint, envelope.Type) {
			continue
		}
		w := d.worker(ctx, run, endpoint.ID)
		w.enqueue(ctx, job{
			endpointID: endpoint.ID,
			eventID:    envelope.Id,
			eventType:  envelope.Type,
			body:       body,
		})
	}
}

func (d *Dispatcher) worker(ctx context.Context, run *dispatchRun, id entity.WebhookID) *worker {
	d.mu.Lock()
	defer d.mu.Unlock()
	if w, ok := d.workers[id]; ok {
		return w
	}
	w := &worker{
		dispatcher: d,
		id:         id,
		queue:      make(chan job, endpointQueueSize),
		done:       make(chan struct{}),
	}
	d.workers[id] = w
	run.wg.Add(1)
	go w.loop(ctx, run)
	return w
}

func (d *Dispatcher) removeWorker(w *worker) {
	d.mu.Lock()
	if d.workers[w.id] == w {
		delete(d.workers, w.id)
	}
	d.mu.Unlock()
}

func (d *Dispatcher) deliver(ctx context.Context, job job) {
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		endpoint, ok := d.registry.Get(job.endpointID)
		if !ok || !endpoint.Enabled || !contains(endpoint.Events, job.eventType) {
			return
		}
		result := d.sender.Send(ctx, endpoint, job.eventID, job.eventType, job.body)
		if result.OK() {
			d.writeStatus(ctx, job.endpointID, int32(result.StatusCode), "", time.Now())
			return
		}
		if attempt == maxAttempts || !result.Retryable() {
			d.writeStatus(ctx, job.endpointID, int32(result.StatusCode), result.ErrorString(), time.Now())
			return
		}
		if !sleep(ctx, retryDelay(attempt, result.RetryAfter)) {
			return
		}
	}
}

func (d *Dispatcher) writeStatus(ctx context.Context, id entity.WebhookID, statusCode int32, lastError string, at time.Time) {
	if d.status == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := d.status.SetDeliveryStatus(ctx, id, statusCode, lastError, at); err != nil {
		slog.Warn("webhook: recording status", "webhook_id", id.String(), "error", err)
	}
}

// Job is one event for one endpoint. The body is shared by reference across
// endpoints and attempts; no attempt mutates it.
type job struct {
	endpointID entity.WebhookID
	eventID    string
	eventType  string
	body       []byte
}

type worker struct {
	dispatcher *Dispatcher
	id         entity.WebhookID
	queue      chan job
	done       chan struct{}

	mu     sync.Mutex
	busy   bool
	closed bool
}

func (w *worker) enqueue(ctx context.Context, j job) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()
	select {
	case w.queue <- j:
	case <-ctx.Done():
	default:
		slog.Debug("webhook endpoint queue full; dropping event", "webhook_id", w.id.String(), "event_id", j.eventID)
	}
}

func (w *worker) loop(ctx context.Context, run *dispatchRun) {
	defer run.wg.Done()
	defer close(w.done)
	idle := time.NewTimer(idleTimeout)
	defer idle.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-w.queue:
			w.setBusy(true)
			w.dispatcher.deliver(ctx, j)
			w.setBusy(false)
			resetTimer(idle, idleTimeout)
		case <-idle.C:
			if w.idle() {
				return
			}
			resetTimer(idle, idleTimeout)
		}
	}
}

func (w *worker) setBusy(v bool) { w.mu.Lock(); w.busy = v; w.mu.Unlock() }

func (w *worker) idle() bool {
	w.mu.Lock()
	if w.busy || len(w.queue) > 0 {
		w.mu.Unlock()
		return false
	}
	w.closed = true
	w.mu.Unlock()
	w.dispatcher.removeWorker(w)
	return true
}

func resetTimer(timer *time.Timer, d time.Duration) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(d)
}

func contains(events []string, eventType string) bool {
	return slices.Contains(events, eventType)
}

func retryDelay(attempt int, retryAfter time.Duration) time.Duration {
	base := min(time.Second*time.Duration(1<<(attempt-1)), 10*time.Second)
	delay := rand.N(base + 1)
	if retryAfter > 0 {
		if retryAfter > maxRetryAfter {
			retryAfter = maxRetryAfter
		}
		if retryAfter > delay {
			delay = retryAfter
		}
	}
	return delay
}

func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func eventName(evt any) string {
	if named, ok := evt.(event.Named); ok {
		return named.EventName()
	}
	return ""
}

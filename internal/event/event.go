// Package event defines the in-process event contract: the Go types the bus
// routes on and the optional behaviour they carry. Producers and subscribers
// import this package; neither imports the bus adapter, so adding a consumer
// never touches the emitter.
//
// An event is a value, not a pointer: it is copied to every subscriber, and
// anything reachable through a slice or map is shared. A subscriber must treat
// the value as read-only and copy before mutating.
package event

// Named is implemented by an event that has a stable name. The bus uses it in
// logs; a webhook payload uses it as the event name.
type Named interface {
	EventName() string
}

// Keyed is implemented by an event whose instances must stay ordered per
// entity. Bus.Emit attaches OrderingKey as the bus ordering key, so a parallel
// async subscriber preserves the order of events sharing that key.
type Keyed interface {
	OrderingKey() string
}

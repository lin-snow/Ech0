package storage

import (
	"context"
	"fmt"
)

// Reader serves bytes, optionally one byte interval.
type Reader interface {
	Get(ctx context.Context, key string, rng *Range) (*Object, error)
}

// Writer stores one object and returns the segment it assigned. Put must read
// Body to EOF: the manager hashes the stream it forwards.
type Writer interface {
	Put(ctx context.Context, p Put) (ObjectInfo, error)
}

// Deleter removes one object. Deleting a missing object succeeds: the sweep
// retries, and a retry must not fail on work already done.
type Deleter interface {
	Delete(ctx context.Context, key string) error
}

// Statter reports one object's metadata without opening its bytes.
type Statter interface {
	Stat(ctx context.Context, key string) (ObjectInfo, error)
}

// capabilityChecks maps every bit to the interface it stands for. New asserts
// the advertised set equals the implemented set exactly.
var capabilityChecks = []struct {
	bit  Capability
	name string
	ok   func(FS) bool
}{
	{CapRead, "read", func(f FS) bool { _, ok := f.(Reader); return ok }},
	{CapWrite, "write", func(f FS) bool { _, ok := f.(Writer); return ok }},
	{CapDelete, "delete", func(f FS) bool { _, ok := f.(Deleter); return ok }},
	{CapStat, "stat", func(f FS) bool { _, ok := f.(Statter); return ok }},
}

func assertCaps(f FS, d Descriptor) error {
	known := Capability(0)
	for _, c := range capabilityChecks {
		known |= c.bit
		implemented := c.ok(f)
		switch {
		case implemented && d.Caps&c.bit == 0:
			return fmt.Errorf("storage %q: implements %s but does not advertise it", d.ID, c.name)
		case !implemented && d.Caps&c.bit != 0:
			return fmt.Errorf("storage %q: advertises %s but does not implement it", d.ID, c.name)
		}
	}
	if unknown := d.Caps &^ known; unknown != 0 {
		return fmt.Errorf("storage %q: unknown capability bits %#b", d.ID, unknown)
	}
	return nil
}

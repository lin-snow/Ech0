package storage

import "io"

// Kind is the backend family. It describes the wire protocol or the storage
// medium, never a vendor.
type Kind string

const (
	KindLocal Kind = "local"
	KindS3    Kind = "s3"
	KindBlob  Kind = "blob"
	KindMem   Kind = "mem"
)

// Capability is a bitset of the interfaces a filesystem implements.
type Capability uint16

const (
	CapRead   Capability = 1 << iota // Reader
	CapWrite                         // Writer
	CapDelete                        // Deleter
	CapStat                          // Statter
)

// Descriptor is the only thing a filesystem advertises upward: no
// credentials, no endpoints.
type Descriptor struct {
	ID            string // unique, stable, no "/"; names this mount in rows
	Kind          Kind
	Label         string
	Caps          Capability
	MaxObjectSize int64
}

// FS is a registry entry. Byte operations live on the capability interfaces,
// not here.
type FS interface {
	Describe() Descriptor
	// Ready reports whether the provider can serve right now. It must be
	// cheap and must not perform network I/O; callers may poll it for lists.
	Ready() bool
	io.Closer // config swap = Close old + New new
}

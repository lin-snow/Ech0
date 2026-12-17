package entity

import (
	"time"
)

// ConnectPeer is one instance this installation subscribes to. It stores the
// peer's profile snapshot and probe state; peer Echoes are never stored.
type ConnectPeer struct {
	Mutable[ConnectPeerID]

	InstanceID  string
	URL         string
	Name        string
	Description string
	LogoURL     string
	Version     string
	Locale      string

	Status      ConnectPeerStatus
	LastError   string
	Enabled     bool
	LastProbeAt *time.Time
}

// ConnectPeerStatus is the outcome of the most recent profile read.
type ConnectPeerStatus string

const (
	ConnectPeerUnknown         ConnectPeerStatus = "unknown"
	ConnectPeerOK              ConnectPeerStatus = "ok"
	ConnectPeerStale           ConnectPeerStatus = "stale"
	ConnectPeerError           ConnectPeerStatus = "error"
	ConnectPeerIdentityChanged ConnectPeerStatus = "identity_changed"
)

// Valid reports whether the status is part of the fixed vocabulary.
func (s ConnectPeerStatus) Valid() bool {
	switch s {
	case ConnectPeerUnknown, ConnectPeerOK, ConnectPeerStale, ConnectPeerError, ConnectPeerIdentityChanged:
		return true
	default:
		return false
	}
}

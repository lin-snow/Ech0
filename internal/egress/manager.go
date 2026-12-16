package egress

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
)

// ErrClosed is returned by a manager that has been shut down.
var ErrClosed = errors.New("egress: manager is closed")

// Manager owns the current proxy generation. Clients built by Client are
// long-lived and load the current generation on every request, so replacing
// the stack changes proxy behavior without recreating consumers.
type Manager struct {
	current      atomic.Pointer[Stack]
	guardOptions Options
}

// NewManager builds the initial generation.
func NewManager(config ProxyConfig, guardOptions Options) (*Manager, error) {
	stack, err := NewStack(config, guardOptions)
	if err != nil {
		return nil, err
	}
	manager := &Manager{guardOptions: guardOptions}
	manager.current.Store(stack)
	return manager, nil
}

// Client returns a client whose transport resolves the manager's current
// stack per request. Profile controls proxy opt-in, guard behavior, redirects,
// timeouts, and connection reuse.
func (m *Manager) Client(profile Profile) *http.Client {
	return &http.Client{
		Transport: &managerTransport{manager: m, profile: profile},
		Timeout:   profile.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			stack := m.current.Load()
			if stack == nil {
				return ErrClosed
			}
			return stack.redirectPolicy(profile)(req, via)
		},
	}
}

// Replace builds a new generation and swaps it in. The previous generation is
// closed for idle connections; in-flight requests keep using it until they
// finish.
func (m *Manager) Replace(config ProxyConfig) error {
	if m.current.Load() == nil {
		return ErrClosed
	}
	stack, err := NewStack(config, m.guardOptions)
	if err != nil {
		return err
	}
	old := m.current.Swap(stack)
	if old != nil {
		old.CloseIdleConnections()
	}
	return nil
}

// Config returns the active proxy policy.
func (m *Manager) Config() ProxyConfig {
	stack := m.current.Load()
	if stack == nil {
		return DirectProxyConfig()
	}
	return stack.config
}

// ValidateURL applies the active guard to an untrusted URL.
func (m *Manager) ValidateURL(ctx context.Context, raw string) error {
	stack := m.current.Load()
	if stack == nil {
		return ErrClosed
	}
	return stack.guard.ValidateURL(ctx, raw)
}

// Close drops the active generation. Subsequent requests fail with ErrClosed.
func (m *Manager) Close() error {
	stack := m.current.Swap(nil)
	if stack != nil {
		stack.CloseIdleConnections()
	}
	return nil
}

type managerTransport struct {
	manager *Manager
	profile Profile
}

func (t *managerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	stack := t.manager.current.Load()
	if stack == nil {
		return nil, ErrClosed
	}
	return stack.transport(t.profile).RoundTrip(req)
}

package connect

import (
	"sync"

	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// feedPeerState is one peer's cursor and undelivered Echoes inside a session.
type feedPeerState struct {
	peer      entity.ConnectPeer
	buffer    []*apipb.Echo
	token     string
	exhausted bool
	failed    bool
}

// feedSession is a short-lived merge state. It holds peer cursors and buffered
// items only; it never touches the database.
type feedSession struct {
	mu     sync.Mutex
	peers  []*feedPeerState
	seen   map[string]struct{}
	errors []*apipb.ConnectPeerError
}

func newFeedSession(peers []entity.ConnectPeer) *feedSession {
	states := make([]*feedPeerState, 0, len(peers))
	for _, peer := range peers {
		states = append(states, &feedPeerState{peer: peer})
	}
	return &feedSession{
		peers: states,
		seen:  make(map[string]struct{}),
	}
}

func (s *feedSession) addError(peer entity.ConnectPeer, message string) {
	s.errors = append(s.errors, &apipb.ConnectPeerError{
		PeerId:  peer.ID.Format(),
		Url:     peer.URL,
		Message: shortError(message),
	})
}

func (s *feedSession) done() bool {
	for _, state := range s.peers {
		if len(state.buffer) > 0 {
			return false
		}
		if !state.exhausted && !state.failed {
			return false
		}
	}
	return true
}

func (s *feedSession) errorSlice() []*apipb.ConnectPeerError {
	out := make([]*apipb.ConnectPeerError, len(s.errors))
	copy(out, s.errors)
	return out
}

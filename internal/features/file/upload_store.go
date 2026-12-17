package file

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

var (
	errUploadNotFound = errors.New("service: upload not found")
	errUploadExpired  = errors.New("service: upload expired")
	errUploadOffset   = errors.New("service: upload offset mismatch")
	errUploadComplete = errors.New("service: upload already completed")
	errUploadTooLarge = errors.New("service: upload exceeds declared size")
	errUploadEmpty    = errors.New("service: upload chunk is empty")
	errUploadQuota    = errors.New("service: upload quota exceeded")
)

// uploadStore keeps resumable uploads in memory and their bytes in a temp
// file. Nothing is persisted: a process restart abandons sessions, and the
// next startup evicts their .part files.
type uploadStore struct {
	dir string

	once    sync.Once
	initErr error

	mu             sync.Mutex
	sessions       map[string]*uploadSession
	openByUser     map[entity.UserID]int
	reservedByUser map[entity.UserID]int64
	reservedTotal  int64
	now            func() time.Time

	sessionTTL         time.Duration
	maxSessionsPerUser int
	maxBytesPerUser    int64
	maxBytesTotal      int64
}

type uploadSession struct {
	id          string
	path        string
	userID      entity.UserID
	storageID   string
	name        string
	contentType string
	size        int64
	offset      int64
	ttl         time.Duration
	expires     time.Time
	file        *os.File
	fileID      entity.FileID
	completed   bool
	done        bool
	reserved    bool
	meta        *entity.FileMeta
	mu          sync.Mutex
}

func newUploadStore(dir string, limits UploadLimits) *uploadStore {
	if dir == "" {
		panic("service: upload directory is required")
	}
	return &uploadStore{
		dir:                dir,
		sessions:           make(map[string]*uploadSession),
		openByUser:         make(map[entity.UserID]int),
		reservedByUser:     make(map[entity.UserID]int64),
		now:                time.Now,
		sessionTTL:         limits.SessionTTL,
		maxSessionsPerUser: limits.SessionsPerUser,
		maxBytesPerUser:    limits.ReservedBytesPerUser,
		maxBytesTotal:      limits.ReservedBytesTotal,
	}
}

// ensure creates the directory once and removes .part files left by a
// previous process. It never touches metadata, because there is none.
func (s *uploadStore) ensure() error {
	s.once.Do(func() {
		if err := os.MkdirAll(s.dir, 0o700); err != nil {
			s.initErr = err
			return
		}
		entries, err := os.ReadDir(s.dir)
		if err != nil {
			s.initErr = err
			return
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".part") {
				continue
			}
			if err := os.Remove(filepath.Join(s.dir, entry.Name())); err != nil && !os.IsNotExist(err) {
				s.initErr = err
				return
			}
		}
	})
	return s.initErr
}

func (s *uploadStore) begin(userID entity.UserID, storageID, name string, size int64, contentType string, meta *entity.FileMeta) (*uploadSession, error) {
	if err := s.ensure(); err != nil {
		return nil, err
	}
	now := s.now()
	s.mu.Lock()
	s.sweepLocked(now)
	if s.openByUser[userID] >= s.maxSessionsPerUser ||
		s.reservedByUser[userID]+size > s.maxBytesPerUser ||
		s.reservedTotal+size > s.maxBytesTotal {
		s.mu.Unlock()
		return nil, errUploadQuota
	}
	s.openByUser[userID]++
	s.reservedByUser[userID] += size
	s.reservedTotal += size
	s.mu.Unlock()

	id := uuid.NewV7().String()
	path := filepath.Join(s.dir, id+".part")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		s.unreserve(userID, size)
		return nil, err
	}
	session := &uploadSession{
		id:          id,
		path:        path,
		userID:      userID,
		storageID:   storageID,
		name:        name,
		contentType: contentType,
		size:        size,
		ttl:         s.sessionTTL,
		expires:     now.Add(s.sessionTTL),
		file:        file,
		reserved:    true,
		meta:        meta,
	}
	s.mu.Lock()
	s.sessions[id] = session
	s.mu.Unlock()
	return session, nil
}

func (s *uploadStore) unreserve(userID entity.UserID, size int64) {
	s.mu.Lock()
	if n := s.openByUser[userID]; n <= 1 {
		delete(s.openByUser, userID)
	} else {
		s.openByUser[userID] = n - 1
	}
	s.releaseBytesLocked(userID, size)
	s.mu.Unlock()
}

func (s *uploadStore) release(session *uploadSession) {
	s.mu.Lock()
	s.releaseLocked(session)
	s.mu.Unlock()
}

func (s *uploadStore) releaseLocked(session *uploadSession) {
	if !session.reserved {
		return
	}
	session.reserved = false
	if n := s.openByUser[session.userID]; n <= 1 {
		delete(s.openByUser, session.userID)
	} else {
		s.openByUser[session.userID] = n - 1
	}
	s.releaseBytesLocked(session.userID, session.size)
}

func (s *uploadStore) releaseBytesLocked(userID entity.UserID, size int64) {
	s.reservedTotal -= size
	if s.reservedTotal < 0 {
		s.reservedTotal = 0
	}
	if n := s.reservedByUser[userID] - size; n <= 0 {
		delete(s.reservedByUser, userID)
	} else {
		s.reservedByUser[userID] = n
	}
}

func (s *uploadStore) lookup(id string) (*uploadSession, error) {
	s.mu.Lock()
	session := s.sessions[id]
	s.mu.Unlock()
	if session == nil {
		return nil, errUploadNotFound
	}
	return session, nil
}

// abort transitions a session under both locks before releasing its file and
// quota. Holding the map lock while waiting for the session lock is safe: the
// only session->map path (release after complete) runs after the session lock
// is dropped.
func (s *uploadStore) abort(id string, userID entity.UserID, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.sessions[id]
	if session == nil {
		return errUploadNotFound
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if session.done || session.userID != userID {
		return errUploadNotFound
	}
	if session.completed {
		return errUploadComplete
	}
	if !now.Before(session.expires) {
		return errUploadExpired
	}
	session.done = true
	session.closeLocked()
	delete(s.sessions, id)
	s.releaseLocked(session)
	return nil
}

// sweepLocked drops expired sessions. The caller holds s.mu; each session is
// locked after the map removal, so in-flight appends either finish first or
// see done.
func (s *uploadStore) sweepLocked(now time.Time) {
	for id, session := range s.sessions {
		if now.Before(session.expires) {
			continue
		}
		delete(s.sessions, id)
		session.mu.Lock()
		session.done = true
		session.closeLocked()
		s.releaseLocked(session)
		session.mu.Unlock()
	}
}

func (s *uploadSession) closeLocked() {
	if s.file != nil {
		_ = s.file.Close()
		s.file = nil
	}
	if s.path != "" {
		_ = os.Remove(s.path)
		s.path = ""
	}
}

// append writes one chunk at the committed offset. A failed or oversized
// write is rolled back to the previous offset. The offset is committed in this
// process only; the temp file is not fsynced.
func (s *uploadSession) append(body io.Reader, now time.Time) (int64, error) {
	if s.completed {
		return 0, errUploadComplete
	}
	if s.done || s.file == nil {
		return 0, errUploadNotFound
	}
	remaining := s.size - s.offset
	if remaining <= 0 {
		return 0, errUploadOffset
	}
	start := s.offset
	if _, err := s.file.Seek(start, io.SeekStart); err != nil {
		return 0, err
	}
	written, err := io.Copy(s.file, io.LimitReader(body, remaining+1))
	if written > remaining {
		_ = s.file.Truncate(start)
		_, _ = s.file.Seek(start, io.SeekStart)
		return 0, errUploadTooLarge
	}
	if err != nil {
		_ = s.file.Truncate(start)
		_, _ = s.file.Seek(start, io.SeekStart)
		return 0, err
	}
	if written == 0 {
		return 0, errUploadEmpty
	}
	s.offset += written
	s.expires = now.Add(s.ttl)
	return written, nil
}

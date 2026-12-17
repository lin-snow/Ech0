package authn

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory  = 64 * 1024
	argonTime    = 3
	argonThreads = 2
	argonKeyLen  = 32
	argonSaltLen = 16
)

var ErrPasswordMismatch = errors.New("password does not match")

// hashGate bounds concurrent argon2 allocations. A 64 MiB hash is cheap to
// request and expensive to serve; unbounded unauthenticated logins are a
// memory DoS. Four is enough to keep CPUs busy without multiplying the
// working set past a small server's budget.
var hashGate = make(chan struct{}, min(max(runtime.GOMAXPROCS(0), 2), 4))

func acquireHash() func() {
	hashGate <- struct{}{}
	return func() { <-hashGate }
}

// HashPassword returns a self-describing argon2id string. Parameters travel
// with the hash so they can be raised without invalidating old rows.
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", errors.New("password is empty")
	}
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	release := acquireHash()
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	release()
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

func VerifyPassword(encoded, password string) error {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return ErrPasswordMismatch
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return ErrPasswordMismatch
	}
	var memory uint32
	var timeCost uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &threads); err != nil {
		return ErrPasswordMismatch
	}
	if memory == 0 || timeCost == 0 || threads == 0 || memory > 256<<10 || timeCost > 16 || threads > 16 {
		return ErrPasswordMismatch
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return ErrPasswordMismatch
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return ErrPasswordMismatch
	}
	release := acquireHash()
	got := argon2.IDKey([]byte(password), salt, timeCost, memory, threads, uint32(len(want)))
	release()
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return ErrPasswordMismatch
	}
	return nil
}

// DummyVerify burns the same work as a real verification so an unknown
// username does not answer faster.
func DummyVerify(password string) {
	_, _ = HashPassword(password)
	_ = strconv.IntSize
}

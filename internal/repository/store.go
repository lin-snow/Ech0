package repository

import (
	"context"
	"database/sql"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
)

// kernel is the handle pair every repository reads through. Repositories embed
// it; only Store constructs it, so no repository opens a second connection or
// a second query set.
type kernel struct {
	db *sql.DB
	q  *sqlcgen.Queries
}

// withTx runs fn in one transaction. Commit is the last step; any returned
// error leaves the deferred rollback in charge. fn sees only transaction-bound
// queries: a repository never needs the raw handle.
func (k kernel) withTx(ctx context.Context, fn func(*sqlcgen.Queries) error) error {
	tx, err := k.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(k.q.WithTx(tx)); err != nil {
		return err
	}
	return wrap(tx.Commit())
}

// withTxValue is withTx for a transaction that yields one value.
func withTxValue[T any](ctx context.Context, k kernel, fn func(*sqlcgen.Queries) (T, error)) (T, error) {
	var zero, out T
	err := k.withTx(ctx, func(q *sqlcgen.Queries) error {
		value, err := fn(q)
		if err != nil {
			return err
		}
		out = value
		return nil
	})
	if err != nil {
		return zero, err
	}
	return out, nil
}

// Store is the persistence composition root: one database handle, one query
// set, one instance of every repository. Construct it once per process and
// hand the fields to services.
type Store struct {
	kernel

	Files              *Files
	Echoes             *Echoes
	Users              *Users
	Passwords          *Passwords
	Credentials        *Credentials
	WebAuthn           *WebAuthn
	DeviceCodes        *DeviceCodes
	AuthIdentities     *AuthIdentities
	OAuthStates        *OAuthStates
	OAuthCodes         *OAuthCodes
	OAuthRefreshTokens *OAuthRefreshTokens
	Tags               *Tags
	Reactions          *Reactions
	Likes              *Likes
	Comments           *Comments
	Notifications      *Notifications
	Settings           *Settings
	Webhooks           *Webhooks
	ConnectPeers       *ConnectPeers
	KV                 *KV
	Setup              *Setup
}

func NewStore(db *sql.DB) *Store {
	k := kernel{db: db, q: sqlcgen.New(db)}
	return &Store{
		kernel:             k,
		Files:              &Files{kernel: k},
		Echoes:             &Echoes{kernel: k},
		Users:              &Users{kernel: k},
		Passwords:          &Passwords{kernel: k},
		Credentials:        &Credentials{kernel: k},
		WebAuthn:           &WebAuthn{kernel: k},
		DeviceCodes:        &DeviceCodes{kernel: k},
		AuthIdentities:     &AuthIdentities{kernel: k},
		OAuthStates:        &OAuthStates{kernel: k},
		OAuthCodes:         &OAuthCodes{kernel: k},
		OAuthRefreshTokens: &OAuthRefreshTokens{kernel: k},
		Tags:               &Tags{kernel: k},
		Reactions:          &Reactions{kernel: k},
		Likes:              &Likes{kernel: k},
		Comments:           &Comments{kernel: k},
		Notifications:      &Notifications{kernel: k},
		Settings:           &Settings{kernel: k},
		Webhooks:           &Webhooks{kernel: k},
		ConnectPeers:       &ConnectPeers{kernel: k},
		KV:                 &KV{kernel: k},
		Setup:              &Setup{kernel: k},
	}
}

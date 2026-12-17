package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
)

const passkeyCeremonyTTL = 5 * time.Minute

type PasskeyService struct {
	settings Settings
	users    UserStore
	store    PasskeyStore
	auth     *AuthService
	now      func() time.Time
}

func NewPasskeyService(
	settings Settings,
	users UserStore,
	store PasskeyStore,
	auth *AuthService,
) *PasskeyService {
	return &PasskeyService{settings: settings, users: users, store: store, auth: auth, now: time.Now}
}

func (s *PasskeyService) RegisterBegin(ctx context.Context, userID entity.UserID) (json.RawMessage, string, error) {
	rp, err := s.relyingParty()
	if err != nil {
		return nil, "", err
	}
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	passkeys, err := s.store.ListPasskeys(ctx, user.ID)
	if err != nil {
		return nil, "", err
	}
	authenticator := passkeyUser{user: user, passkeys: passkeys}
	// A passkey is a discoverable credential: it can sign in without a
	// username and appears in the browser's conditional-UI list. Exclusions
	// keep one authenticator from registering twice under the same account.
	creation, session, err := rp.BeginRegistration(
		authenticator,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			UserVerification: protocol.VerificationRequired,
		}),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithExclusions(passkeyExclusions(passkeys)),
	)
	if err != nil {
		return nil, "", apierror.Internal(err)
	}
	options, err := json.Marshal(creation)
	if err != nil {
		return nil, "", apierror.Internal(err)
	}
	ceremonyID, err := s.saveCeremony(ctx, "registration", &user.ID, session)
	if err != nil {
		return nil, "", err
	}
	return options, ceremonyID, nil
}

// passkeyExclusions blocks duplicate registration on a healthy authenticator.
// A flagged credential is skipped so the same authenticator can register its
// replacement before the old row is removed.
func passkeyExclusions(passkeys []entity.Passkey) []protocol.CredentialDescriptor {
	descriptors := make([]protocol.CredentialDescriptor, 0, len(passkeys))
	for _, passkey := range passkeys {
		if passkey.CompromisedAt != nil {
			continue
		}
		descriptors = append(descriptors, protocol.CredentialDescriptor{
			Type:         protocol.PublicKeyCredentialType,
			CredentialID: passkey.CredentialID,
			Transport:    transports(passkey.Transports),
		})
	}
	return descriptors
}

func (s *PasskeyService) RegisterFinish(
	ctx context.Context,
	userID entity.UserID,
	ceremonyID string,
	name string,
	r *http.Request,
) (entity.Passkey, error) {
	rp, err := s.relyingParty()
	if err != nil {
		return entity.Passkey{}, err
	}
	ceremony, err := s.consumeCeremony(ctx, ceremonyID, "registration")
	if err != nil {
		return entity.Passkey{}, err
	}
	if ceremony.UserID == nil || *ceremony.UserID != userID {
		return entity.Passkey{}, apierror.Unauthenticated("ceremony does not belong to this user")
	}
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return entity.Passkey{}, err
	}
	passkeys, err := s.store.ListPasskeys(ctx, userID)
	if err != nil {
		return entity.Passkey{}, err
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(ceremony.Data, &session); err != nil {
		return entity.Passkey{}, apierror.Internal(err)
	}
	credential, err := rp.FinishRegistration(passkeyUser{user: user, passkeys: passkeys}, session, r)
	if err != nil {
		return entity.Passkey{}, apierror.Unauthenticated("passkey registration failed")
	}
	now := s.now().UTC()
	label := strings.TrimSpace(name)
	if label == "" {
		label = "Passkey"
	}
	if utf8.RuneCountInString(label) > maxCredentialName {
		label = string([]rune(label)[:maxCredentialName])
	}
	passkey := entity.Passkey{
		Base:           entity.Base[entity.PasskeyID]{ID: entity.PasskeyID(uuid.New()), CreatedAt: now},
		UserID:         userID,
		CredentialID:   credential.ID,
		PublicKey:      credential.PublicKey,
		SignCount:      credential.Authenticator.SignCount,
		Name:           label,
		AAGUID:         credential.Authenticator.AAGUID,
		Transports:     transportStrings(credential.Transport),
		BackupEligible: credential.Flags.BackupEligible,
		BackupState:    credential.Flags.BackupState,
	}
	if err := s.store.CreatePasskey(ctx, passkey); err != nil {
		return entity.Passkey{}, err
	}
	return passkey, nil
}

func (s *PasskeyService) LoginBegin(ctx context.Context, username string) (json.RawMessage, string, error) {
	rp, err := s.relyingParty()
	if err != nil {
		return nil, "", err
	}
	var (
		assertion *protocol.CredentialAssertion
		session   *webauthn.SessionData
		userID    *entity.UserID
	)
	if strings.TrimSpace(username) == "" {
		assertion, session, err = rp.BeginDiscoverableLogin(
			webauthn.WithUserVerification(protocol.VerificationRequired),
		)
	} else {
		user, found, lookupErr := s.users.LookupByUsername(ctx, strings.ToLower(strings.TrimSpace(username)))
		if lookupErr != nil || !found {
			return nil, "", apierror.Unauthenticated("passkey login failed")
		}
		passkeys, lookupErr := s.store.ListPasskeys(ctx, user.ID)
		if lookupErr != nil {
			return nil, "", lookupErr
		}
		// A username that exists but has no passkey gets the same generic
		// failure as an unknown username; it never creates a ceremony.
		if len(passkeys) == 0 {
			return nil, "", apierror.Unauthenticated("passkey login failed")
		}
		assertion, session, err = rp.BeginLogin(
			passkeyUser{user: user, passkeys: passkeys},
			webauthn.WithUserVerification(protocol.VerificationRequired),
		)
		userID = &user.ID
	}
	if err != nil {
		return nil, "", apierror.Internal(err)
	}
	options, err := json.Marshal(assertion)
	if err != nil {
		return nil, "", apierror.Internal(err)
	}
	ceremonyID, err := s.saveCeremony(ctx, "login", userID, session)
	if err != nil {
		return nil, "", err
	}
	return options, ceremonyID, nil
}

func (s *PasskeyService) LoginFinish(ctx context.Context, ceremonyID string, r *http.Request) (AuthResult, error) {
	rp, err := s.relyingParty()
	if err != nil {
		return AuthResult{}, err
	}
	ceremony, err := s.consumeCeremony(ctx, ceremonyID, "login")
	if err != nil {
		return AuthResult{}, err
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(ceremony.Data, &session); err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	var (
		user       entity.User
		credential *webauthn.Credential
	)
	if ceremony.UserID != nil {
		user, err = s.users.Get(ctx, *ceremony.UserID)
		if err != nil {
			return AuthResult{}, err
		}
		passkeys, lookupErr := s.store.ListPasskeys(ctx, user.ID)
		if lookupErr != nil {
			return AuthResult{}, lookupErr
		}
		credential, err = rp.FinishLogin(
			passkeyUser{user: user, passkeys: passkeys},
			session,
			r,
		)
	} else {
		handler := func(_ []byte, userHandle []byte) (webauthn.User, error) {
			id, ok := entity.ParseUserID(string(userHandle))
			if !ok {
				return nil, apierror.Unauthenticated("unknown passkey user")
			}
			found, lookupErr := s.users.Get(ctx, id)
			if lookupErr != nil {
				return nil, lookupErr
			}
			passkeys, lookupErr := s.store.ListPasskeys(ctx, found.ID)
			if lookupErr != nil {
				return nil, lookupErr
			}
			user = found
			return passkeyUser{user: found, passkeys: passkeys}, nil
		}
		var found webauthn.User
		found, credential, err = rp.FinishPasskeyLogin(handler, session, r)
		if err == nil {
			pu, ok := found.(passkeyUser)
			if !ok {
				err = apierror.Unauthenticated("unknown passkey user")
			} else {
				user = pu.user
			}
		}
	}
	if err != nil {
		slog.Warn("passkey: login assertion failed", "ceremony", ceremonyID, "error", err)
		return AuthResult{}, apierror.Unauthenticated("passkey login failed")
	}
	if err := s.verifyAssertion(ctx, user, credential); err != nil {
		slog.Warn("passkey: login credential rejected", "user_id", user.ID.String(), "error", err)
		return AuthResult{}, err
	}
	return s.auth.IssueSession(ctx, user.ID)
}

// verifyAssertion validates one WebAuthn assertion against the stored passkey
// and moves its usage counters. A regressed counter is recorded as a risk
// signal instead of disabling the credential: synced passkeys can report a
// lower count legitimately, and a hard refusal would lock the account out. It
// never issues a session: login and step-up share it and choose their outcome.
func (s *PasskeyService) verifyAssertion(
	ctx context.Context,
	user entity.User,
	credential *webauthn.Credential,
) error {
	if user.Status != entity.UserStatusActive {
		return apierror.Unauthenticated("account is disabled")
	}
	passkeys, err := s.store.ListPasskeys(ctx, user.ID)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	matched := -1
	for i := range passkeys {
		if string(passkeys[i].CredentialID) == string(credential.ID) {
			matched = i
			break
		}
	}
	if matched < 0 {
		return apierror.Unauthenticated("passkey login failed")
	}
	// A regressed signature counter means two authenticator copies may exist.
	// Keep the credential usable, record the observation, and let the account
	// page surface it; the row keeps its timestamp for audit.
	if credential.Authenticator.CloneWarning {
		if err := s.store.MarkPasskeyCompromised(ctx, passkeys[matched].ID, now); err != nil {
			return err
		}
		slog.Warn("passkey: signature counter regressed",
			"passkey_id", passkeys[matched].ID.String(),
			"user_id", passkeys[matched].UserID.String(),
		)
	}
	passkeys[matched].SignCount = credential.Authenticator.SignCount
	passkeys[matched].BackupState = credential.Flags.BackupState
	passkeys[matched].LastUsedAt = &now
	return s.store.UpdatePasskey(ctx, passkeys[matched])
}

// ReauthBegin starts a passkey step-up bound to the acting credential. It
// never accepts a discoverable login: the ceremony carries the user id so one
// account cannot finish another account's challenge, and its kind carries the
// credential id so one session cannot redeem another session's ceremony.
func (s *PasskeyService) ReauthBegin(
	ctx context.Context,
	actor authz.Actor,
) (json.RawMessage, string, error) {
	if err := authz.Authorize(actor, authz.SessionReauth, authz.Resource{}); err != nil {
		return nil, "", err
	}
	rp, err := s.relyingParty()
	if err != nil {
		return nil, "", err
	}
	user, err := s.users.Get(ctx, actor.UserID())
	if err != nil {
		return nil, "", err
	}
	passkeys, err := s.store.ListPasskeys(ctx, user.ID)
	if err != nil {
		return nil, "", err
	}
	if len(passkeys) == 0 {
		return nil, "", apierror.FailedPrecondition(
			apierror.ReasonPreconditionFailed, "no passkey is registered for this account",
		)
	}
	assertion, session, err := rp.BeginLogin(
		passkeyUser{user: user, passkeys: passkeys},
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		return nil, "", apierror.Internal(err)
	}
	options, err := json.Marshal(assertion)
	if err != nil {
		return nil, "", apierror.Internal(err)
	}
	kind := reauthCeremonyKind(actor)
	ceremonyID, err := s.saveCeremony(ctx, kind, &user.ID, session)
	if err != nil {
		return nil, "", err
	}
	return options, ceremonyID, nil
}

// ReauthFinish verifies a step-up assertion and moves auth_at without issuing
// a session. The ceremony is single-use and bound to the acting credential.
func (s *PasskeyService) ReauthFinish(
	ctx context.Context,
	actor authz.Actor,
	ceremonyID string,
	r *http.Request,
) (Session, error) {
	if err := authz.Authorize(actor, authz.SessionReauth, authz.Resource{}); err != nil {
		return Session{}, err
	}
	rp, err := s.relyingParty()
	if err != nil {
		return Session{}, err
	}
	ceremony, err := s.consumeCeremony(ctx, ceremonyID, reauthCeremonyKind(actor))
	if err != nil {
		return Session{}, err
	}
	if ceremony.UserID == nil || *ceremony.UserID != actor.UserID() {
		return Session{}, apierror.Unauthenticated("ceremony does not belong to this user")
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(ceremony.Data, &session); err != nil {
		return Session{}, apierror.Internal(err)
	}
	user, err := s.users.Get(ctx, actor.UserID())
	if err != nil {
		return Session{}, err
	}
	passkeys, err := s.store.ListPasskeys(ctx, user.ID)
	if err != nil {
		return Session{}, err
	}
	credential, err := rp.FinishLogin(
		passkeyUser{user: user, passkeys: passkeys},
		session,
		r,
	)
	if err != nil {
		return Session{}, apierror.Unauthenticated("passkey step-up failed")
	}
	if err := s.verifyAssertion(ctx, user, credential); err != nil {
		return Session{}, err
	}
	return s.auth.RefreshFreshness(ctx, actor)
}

func reauthCeremonyKind(actor authz.Actor) string {
	return "reauth:" + actor.CredentialID().String()
}

// HasPasskey reports whether the account has at least one passkey. It backs
// the authenticated half of the auth-methods response.
func (s *PasskeyService) HasPasskey(ctx context.Context, userID entity.UserID) (bool, error) {
	passkeys, err := s.store.ListPasskeys(ctx, userID)
	if err != nil {
		return false, err
	}
	return len(passkeys) > 0, nil
}

// List returns every passkey for the actor, including ones flagged by a
// signature-counter anomaly so the account page can explain the risk.
func (s *PasskeyService) List(ctx context.Context, actor authz.Actor) ([]entity.Passkey, error) {
	if err := authz.Authorize(actor, authz.CredentialList, authz.Resource{}); err != nil {
		return nil, err
	}
	return s.store.ListPasskeys(ctx, actor.UserID())
}

// Rename changes the label the account page shows. Ownership is enforced by
// the store predicate, not by a read-then-write check.
func (s *PasskeyService) Rename(ctx context.Context, actor authz.Actor, id entity.PasskeyID, name string) error {
	if err := authz.Authorize(actor, authz.CredentialUpdate, authz.Resource{}); err != nil {
		return err
	}
	label := strings.TrimSpace(name)
	if label == "" || utf8.RuneCountInString(label) > maxCredentialName {
		return apierror.InvalidField("name", "must be between 1 and 64 characters")
	}
	if err := s.store.RenamePasskey(ctx, id, actor.UserID(), label); err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return apierror.NotFound("passkey", id.Format())
		}
		return err
	}
	return nil
}

// Delete removes a passkey unless it is the account's last sign-in method.
func (s *PasskeyService) Delete(ctx context.Context, actor authz.Actor, id entity.PasskeyID) error {
	if err := authz.Authorize(actor, authz.PasskeyRevoke, authz.Resource{}); err != nil {
		return err
	}
	passkeys, err := s.store.ListPasskeys(ctx, actor.UserID())
	if err != nil {
		return err
	}
	found := false
	for _, passkey := range passkeys {
		if passkey.ID == id {
			found = true
			break
		}
	}
	if !found {
		return apierror.NotFound("passkey", id.Format())
	}
	if len(passkeys) <= 1 {
		hasPassword, err := s.auth.HasPassword(ctx, actor.UserID())
		if err != nil {
			return err
		}
		hasIdentity, err := s.users.HasIdentity(ctx, actor.UserID())
		if err != nil {
			return err
		}
		if !hasAnotherSignInMethod(hasPassword, hasIdentity) {
			return apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "cannot remove the last sign-in method")
		}
	}
	if err := s.store.DeletePasskey(ctx, id, actor.UserID()); err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return apierror.NotFound("passkey", id.Format())
		}
		return err
	}
	return nil
}

// hasAnotherSignInMethod reports whether the account keeps a way in after the
// passkey is removed. A passkey-only account must register a second passkey or
// set a password first; an OAuth-only account keeps its provider.
func hasAnotherSignInMethod(hasPassword, hasIdentity bool) bool {
	return hasPassword || hasIdentity
}

func (s *PasskeyService) saveCeremony(ctx context.Context, kind string, userID *entity.UserID, session *webauthn.SessionData) (string, error) {
	data, err := json.Marshal(session)
	if err != nil {
		return "", apierror.Internal(err)
	}
	id, err := randomID()
	if err != nil {
		return "", apierror.Internal(err)
	}
	now := s.now().UTC()
	if err := s.store.CreateCeremony(ctx, entity.WebAuthnCeremony{
		ID: id, Kind: kind, UserID: userID, Data: data,
		ExpiresAt: now.Add(passkeyCeremonyTTL), CreatedAt: now,
	}); err != nil {
		return "", err
	}
	return id, nil
}

// consumeCeremony deletes the row as it reads it. A ceremony is single-use even
// when verification fails, so a replayed finish can never verify twice.
func (s *PasskeyService) consumeCeremony(ctx context.Context, id, kind string) (entity.WebAuthnCeremony, error) {
	ceremony, err := s.store.ConsumeCeremony(ctx, id, s.now())
	if err != nil {
		return entity.WebAuthnCeremony{}, apierror.Unauthenticated("passkey ceremony expired")
	}
	if ceremony.Kind != kind {
		return entity.WebAuthnCeremony{}, apierror.Unauthenticated("invalid passkey ceremony")
	}
	return ceremony, nil
}

func (s *PasskeyService) relyingParty() (*webauthn.WebAuthn, error) {
	if s.settings == nil {
		return nil, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "passkey is not configured")
	}
	cfg, ok := setting.Value[setting.Passkey](s.settings.Snapshot(), setting.KeyPasskey)
	if !ok || !cfg.Enabled {
		return nil, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "passkey is disabled")
	}
	rpID := strings.TrimSpace(cfg.RPID)
	origins := splitList(cfg.RPOrigins)
	if rpID == "" || len(origins) == 0 {
		if system, ok := setting.Value[setting.System](s.settings.Snapshot(), setting.KeySystem); ok {
			if parsed, err := url.Parse(system.ServerURL); err == nil {
				if rpID == "" {
					rpID = parsed.Hostname()
				}
				if len(origins) == 0 && parsed.Scheme != "" && parsed.Host != "" {
					origins = []string{parsed.Scheme + "://" + parsed.Host}
				}
			}
		}
	}
	if rpID == "" || len(origins) == 0 {
		return nil, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "passkey RP ID or origins are not configured")
	}
	display := strings.TrimSpace(cfg.RPDisplayName)
	if display == "" {
		display = "Ech0"
	}
	rp, err := webauthn.New(&webauthn.Config{RPID: rpID, RPDisplayName: display, RPOrigins: origins})
	if err != nil {
		return nil, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "passkey relying party is invalid")
	}
	return rp, nil
}

type passkeyUser struct {
	user     entity.User
	passkeys []entity.Passkey
}

func (u passkeyUser) WebAuthnID() []byte {
	return []byte(u.user.ID.String())
}

func (u passkeyUser) WebAuthnName() string { return u.user.Username }

func (u passkeyUser) WebAuthnDisplayName() string { return u.user.Username }

func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential {
	out := make([]webauthn.Credential, 0, len(u.passkeys))
	for _, passkey := range u.passkeys {
		out = append(out, webauthn.Credential{
			ID:        passkey.CredentialID,
			PublicKey: passkey.PublicKey,
			Transport: transports(passkey.Transports),
			Flags: webauthn.CredentialFlags{
				BackupEligible: passkey.BackupEligible,
				BackupState:    passkey.BackupState,
			},
			Authenticator: webauthn.Authenticator{SignCount: passkey.SignCount},
		})
	}
	return out
}

func transports(values []string) []protocol.AuthenticatorTransport {
	out := make([]protocol.AuthenticatorTransport, 0, len(values))
	for _, value := range values {
		out = append(out, protocol.AuthenticatorTransport(value))
	}
	return out
}

func transportStrings(values []protocol.AuthenticatorTransport) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, string(value))
	}
	return out
}

func splitList(value string) []string {
	var out []string
	for item := range strings.SplitSeq(value, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func randomID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

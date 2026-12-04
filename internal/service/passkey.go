package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
	"uuid"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/setting"
)

const passkeyCeremonyTTL = 5 * time.Minute

type PasskeyService struct {
	settings *SettingService
	users    *repository.Users
	store    *repository.WebAuthn
	auth     *AuthService
	now      func() time.Time
}

func NewPasskeyService(
	settings *SettingService,
	users *repository.Users,
	store *repository.WebAuthn,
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
	creation, session, err := rp.BeginRegistration(passkeyUser{user: user, passkeys: passkeys})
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

func (s *PasskeyService) RegisterFinish(
	ctx context.Context,
	userID entity.UserID,
	ceremonyID string,
	r *http.Request,
) (entity.Passkey, error) {
	rp, err := s.relyingParty()
	if err != nil {
		return entity.Passkey{}, err
	}
	ceremony, err := s.loadCeremony(ctx, ceremonyID, "registration")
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
	passkey := entity.Passkey{
		Base:           entity.Base[entity.PasskeyID]{ID: entity.PasskeyID(uuid.New()), CreatedAt: now},
		UserID:         userID,
		CredentialID:   credential.ID,
		PublicKey:      credential.PublicKey,
		SignCount:      credential.Authenticator.SignCount,
		Transports:     transportStrings(credential.Transport),
		BackupEligible: credential.Flags.BackupEligible,
		BackupState:    credential.Flags.BackupState,
	}
	if err := s.store.CreatePasskey(ctx, passkey); err != nil {
		return entity.Passkey{}, err
	}
	_ = s.store.DeleteCeremony(ctx, ceremonyID)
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
		assertion, session, err = rp.BeginDiscoverableLogin()
	} else {
		user, lookupErr := s.users.GetByUsername(ctx, strings.ToLower(strings.TrimSpace(username)))
		if lookupErr != nil {
			return nil, "", apierror.Unauthenticated("passkey login failed")
		}
		passkeys, lookupErr := s.store.ListPasskeys(ctx, user.ID)
		if lookupErr != nil {
			return nil, "", lookupErr
		}
		assertion, session, err = rp.BeginLogin(passkeyUser{user: user, passkeys: passkeys})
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
	ceremony, err := s.loadCeremony(ctx, ceremonyID, "login")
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
		credential, err = rp.FinishLogin(passkeyUser{user: user, passkeys: passkeys}, session, r)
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
		return AuthResult{}, apierror.Unauthenticated("passkey login failed")
	}
	if user.Status != entity.UserStatusActive {
		return AuthResult{}, apierror.Unauthenticated("account is disabled")
	}
	passkeys, err := s.store.ListPasskeys(ctx, user.ID)
	if err != nil {
		return AuthResult{}, err
	}
	now := s.now().UTC()
	for i := range passkeys {
		if string(passkeys[i].CredentialID) != string(credential.ID) {
			continue
		}
		passkeys[i].SignCount = credential.Authenticator.SignCount
		passkeys[i].BackupState = credential.Flags.BackupState
		passkeys[i].LastUsedAt = &now
		if err := s.store.UpdatePasskey(ctx, passkeys[i]); err != nil {
			return AuthResult{}, err
		}
		break
	}
	result, err := s.auth.IssueSession(ctx, user.ID)
	if err != nil {
		return AuthResult{}, err
	}
	_ = s.store.DeleteCeremony(ctx, ceremonyID)
	return result, nil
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

func (s *PasskeyService) loadCeremony(ctx context.Context, id, kind string) (entity.WebAuthnCeremony, error) {
	ceremony, err := s.store.Ceremony(ctx, id)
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
		return nil, apierror.Internal(err)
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

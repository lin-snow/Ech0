package repository

import (
	"github.com/lin-snow/ech0/internal/features/auth"
	"github.com/lin-snow/ech0/internal/features/comment"
	"github.com/lin-snow/ech0/internal/features/connect"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/internal/features/file"
	"github.com/lin-snow/ech0/internal/features/notification"
	"github.com/lin-snow/ech0/internal/features/settings"
	"github.com/lin-snow/ech0/internal/features/user"
	"github.com/lin-snow/ech0/internal/features/webhook"
)

// Compile-time proof that every consumer-owned store contract is satisfied by
// its SQL implementation. Living beside the implementations keeps the
// assertion in the layer that owns the method set, while the external test
// package keeps the production dependency one-way: repository -> features.
var (
	_ echo.EchoStore         = (*Echoes)(nil)
	_ echo.TagStore          = (*Tags)(nil)
	_ echo.ReactionStore     = (*Reactions)(nil)
	_ comment.CommentStore   = (*Comments)(nil)
	_ notification.Store     = (*Notifications)(nil)
	_ file.FileStore         = (*Files)(nil)
	_ settings.SettingsStore = (*Settings)(nil)
	_ webhook.WebhookStore   = (*Webhooks)(nil)
	_ connect.PeerStore      = (*ConnectPeers)(nil)
	_ user.UserStore         = (*Users)(nil)
	_ user.CredentialStore   = (*Credentials)(nil)
	_ auth.UserStore         = (*Users)(nil)
	_ auth.PasswordStore     = (*Passwords)(nil)
	_ auth.CredentialStore   = (*Credentials)(nil)
	_ auth.SetupStore        = (*Setup)(nil)
	_ auth.IdentityStore     = (*AuthIdentities)(nil)
	_ auth.OAuthStateStore   = (*OAuthStates)(nil)
	_ auth.DeviceCodeStore   = (*DeviceCodes)(nil)
	_ auth.PasskeyStore      = (*WebAuthn)(nil)
	_ auth.OAuthCodeStore    = (*OAuthCodes)(nil)
	_ auth.OAuthRefreshStore = (*OAuthRefreshTokens)(nil)
)

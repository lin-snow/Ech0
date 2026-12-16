package setting

import (
	"errors"
	"net"
	"net/mail"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/lin-snow/ech0/internal/egress"
)

// Setting group keys. These are stable API and database keys.
const (
	KeySystem       = "setting.system"
	KeyStorage      = "setting.storage"
	KeyS3           = "setting.s3"
	KeyOAuth2       = "setting.auth.oauth2"
	KeyPasskey      = "setting.auth.passkey"
	KeyCaptcha      = "setting.auth.captcha"
	KeyComment      = "setting.comment"
	KeyNotification = "setting.notification"
	KeyMail         = "setting.mail"
	KeyEgress       = "setting.egress"
	KeyBackup       = "setting.backup"
)

// System is the public site configuration.
type System struct {
	SiteTitle         string `json:"siteTitle"`
	ServerName        string `json:"serverName"`
	ServerURL         string `json:"serverUrl"`
	LogoFile          string `json:"logoFileId"`
	AllowRegister     bool   `json:"allowRegister"`
	Locale            string `json:"locale"`
	ICP               string `json:"icp"`
	Footer            string `json:"footer"`
	MetingAPI         string `json:"metingApi"`
	CustomCSS         string `json:"customCss"`
	CustomJS          string `json:"customJs"`
	PrivacyPolicy     string `json:"privacyPolicy"`
	ShowPrivacyFooter bool   `json:"showPrivacyFooter"`
}

// Storage selects the mount new Echo attachments land on.
type Storage struct {
	Default string `json:"default"`
}

// S3 is the S3-compatible storage configuration.
type S3 struct {
	Enabled        bool   `json:"enabled"`
	Endpoint       string `json:"endpoint"`
	Region         string `json:"region"`
	Bucket         string `json:"bucket"`
	AccessKey      string `json:"accessKey"`
	SecretKey      string `json:"secretKey"`
	UseSSL         bool   `json:"useSsl"`
	ForcePathStyle bool   `json:"forcePathStyle"`
}

// Egress is the outbound proxy policy. Mode inherit follows the standard
// HTTP(S)_PROXY environment; direct ignores proxies; proxy uses URL with the
// separate credentials.
type Egress struct {
	Mode          string `json:"mode"`
	URL           string `json:"url"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	NoProxy       string `json:"noProxy"`
	BypassPrivate bool   `json:"bypassPrivate"`
}

// OAuth2 is the external identity provider configuration.
type OAuth2 struct {
	Enabled       bool   `json:"enabled"`
	AutoProvision bool   `json:"autoProvision"`
	Provider      string `json:"provider"`
	ClientID      string `json:"clientId"`
	ClientSecret  string `json:"clientSecret"`
	AuthURL       string `json:"authUrl"`
	TokenURL      string `json:"tokenUrl"`
	UserInfoURL   string `json:"userinfoUrl"`
	RedirectURL   string `json:"redirectUrl"`
	Scopes        string `json:"scopes"`
	IsOIDC        bool   `json:"isOidc"`
	Issuer        string `json:"issuer"`
	JWKSURL       string `json:"jwksUrl"`
}

// Passkey is the WebAuthn relying-party configuration.
type Passkey struct {
	Enabled       bool   `json:"enabled"`
	RPDisplayName string `json:"rpDisplayName"`
	RPID          string `json:"rpId"`
	RPOrigins     string `json:"rpOrigins"`
}

// Captcha is the proof-of-work challenge configuration. ProtectLogin and
// ProtectRegister name the entry points that require a solved challenge; they
// are inert until Enabled is set.
type Captcha struct {
	Enabled         bool `json:"enabled"`
	ProtectLogin    bool `json:"protectLogin"`
	ProtectRegister bool `json:"protectRegister"`
	ProtectComment  bool `json:"protectComment"`
	Difficulty      int  `json:"difficulty"`
}

// Comment is the comment configuration. Mail transport lives in setting.mail
// and notification policy in setting.notification.
type Comment struct {
	Enabled         bool `json:"enabled"`
	RequireApproval bool `json:"requireApproval"`
}

// Mail is the SMTP transport configuration. It is independent of any feature
// that sends mail.
type Mail struct {
	Enabled    bool   `json:"enabled"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	From       string `json:"from"`
	FromName   string `json:"fromName"`
	TLS        string `json:"tls"`
	TimeoutSec int    `json:"timeoutSeconds"`
}

const (
	MailTLSMandatory     = "mandatory"
	MailTLSOpportunistic = "opportunistic"
)

// Notification is the instance-level notification policy. Per-user overrides
// live in the notification_preferences table.
type Notification struct {
	InAppEnabled bool `json:"inAppEnabled"`
	EmailEnabled bool `json:"emailEnabled"`
	EmailComment bool `json:"emailComment"`
}

// Backup is the backup schedule configuration. Target is a local path below
// the configured data directory; absolute paths are rejected.
type Backup struct {
	Enabled   bool   `json:"enabled"`
	Cron      string `json:"cron"`
	Retention int    `json:"retention"`
	Target    string `json:"target"`
}

const (
	defaultBackupCron      = "0 3 * * *"
	defaultBackupRetention = 3
	defaultBackupTarget    = "backups"
)

func defaultBackup() Backup {
	return Backup{Cron: defaultBackupCron, Retention: defaultBackupRetention, Target: defaultBackupTarget}
}

// DefaultRegistry returns the v1 catalogue. The registry order is sorted by
// key, so callers must not depend on this argument order.
func DefaultRegistry() (*Registry, error) {
	return NewRegistry(
		Spec[System]{
			Key: KeySystem,
			Default: func() System {
				return System{SiteTitle: "Ech0", ServerName: "Ech0", Locale: "zh-CN", AllowRegister: true, ShowPrivacyFooter: true}
			},
			Normalize: func(s *System) {
				s.SiteTitle = trim(s.SiteTitle)
				s.ServerName = trim(s.ServerName)
				s.ServerURL = strings.TrimSpace(s.ServerURL)
				if normalized, err := NormalizeServerURL(s.ServerURL); err == nil {
					s.ServerURL = normalized
				}
				s.LogoFile = trim(s.LogoFile)
				s.Locale = trim(s.Locale)
				s.ICP = trim(s.ICP)
				s.MetingAPI = trimURL(s.MetingAPI)
			},
			Validate: func(s System) error {
				if s.SiteTitle == "" {
					return invalid("siteTitle", "must not be empty")
				}
				if s.Locale == "" {
					return invalid("locale", "must not be empty")
				}
				if s.ServerURL != "" {
					if err := checkHTTPURL("serverUrl", s.ServerURL); err != nil {
						return err
					}
				}
				return nil
			},
		}.Group(),
		Spec[Storage]{
			Key:     KeyStorage,
			Default: func() Storage { return Storage{Default: "local"} },
			Normalize: func(s *Storage) {
				s.Default = strings.ToLower(trim(s.Default))
				if s.Default == "" {
					s.Default = "local"
				}
			},
			Validate: func(s Storage) error {
				if s.Default != "local" && s.Default != "s3" {
					return invalid("default", "must be local or s3")
				}
				return nil
			},
		}.Group(),
		Spec[S3]{
			Key:     KeyS3,
			Default: func() S3 { return S3{Region: "us-east-1", UseSSL: true} },
			Normalize: func(s *S3) {
				s.Endpoint = trimURL(s.Endpoint)
				s.Region = trim(s.Region)
				if s.Region == "" {
					s.Region = "us-east-1"
				}
				s.Bucket = trim(s.Bucket)
				s.AccessKey = trim(s.AccessKey)
				s.SecretKey = strings.TrimSpace(s.SecretKey)
			},
			Validate: func(s S3) error {
				if !s.Enabled {
					return nil
				}
				if s.Endpoint == "" {
					return invalid("endpoint", "is required when storage is enabled")
				}
				if err := checkHTTPURL("endpoint", s.Endpoint); err != nil {
					return err
				}
				if s.Bucket == "" {
					return invalid("bucket", "is required when storage is enabled")
				}
				if s.AccessKey == "" {
					return invalid("accessKey", "is required when storage is enabled")
				}
				if s.SecretKey == "" {
					return invalid("secretKey", "is required when storage is enabled")
				}
				return nil
			},
			Encrypted:    true,
			Hot:          true,
			SecretFields: []string{"secretKey"},
			Redact:       func(s S3) any { s.SecretKey = ""; return s },
		}.Group(),
		Spec[OAuth2]{
			Key:     KeyOAuth2,
			Default: func() OAuth2 { return OAuth2{} },
			Normalize: func(s *OAuth2) {
				s.Provider = trim(s.Provider)
				s.ClientID = trim(s.ClientID)
				s.ClientSecret = strings.TrimSpace(s.ClientSecret)
				s.AuthURL = trimURL(s.AuthURL)
				s.TokenURL = trimURL(s.TokenURL)
				s.UserInfoURL = trimURL(s.UserInfoURL)
				s.RedirectURL = trimURL(s.RedirectURL)
				s.Scopes = trim(s.Scopes)
				s.Issuer = trimURL(s.Issuer)
				s.JWKSURL = trimURL(s.JWKSURL)
			},
			Validate: func(s OAuth2) error {
				if !s.Enabled {
					return nil
				}
				if s.ClientID == "" {
					return invalid("clientId", "is required when OAuth2 is enabled")
				}
				if s.ClientSecret == "" {
					return invalid("clientSecret", "is required when OAuth2 is enabled")
				}
				for name, value := range map[string]string{"authUrl": s.AuthURL, "tokenUrl": s.TokenURL, "redirectUrl": s.RedirectURL} {
					if value == "" {
						return invalid(name, "is required when OAuth2 is enabled")
					}
					if err := checkHTTPURL(name, value); err != nil {
						return err
					}
				}
				if s.UserInfoURL != "" {
					if err := checkHTTPURL("userinfoUrl", s.UserInfoURL); err != nil {
						return err
					}
				}
				if s.IsOIDC {
					if s.Issuer == "" {
						return invalid("issuer", "is required when OIDC is enabled")
					}
					if err := checkHTTPURL("issuer", s.Issuer); err != nil {
						return err
					}
					if s.JWKSURL != "" {
						if err := checkHTTPURL("jwksUrl", s.JWKSURL); err != nil {
							return err
						}
					}
				}
				return nil
			},
			Encrypted:    true,
			SecretFields: []string{"clientSecret"},
			Redact:       func(s OAuth2) any { s.ClientSecret = ""; return s },
		}.Group(),
		Spec[Passkey]{
			Key:     KeyPasskey,
			Default: func() Passkey { return Passkey{RPDisplayName: "Ech0"} },
			Normalize: func(s *Passkey) {
				s.RPDisplayName = trim(s.RPDisplayName)
				s.RPID = trim(s.RPID)
				s.RPOrigins = trim(s.RPOrigins)
				if s.RPDisplayName == "" {
					s.RPDisplayName = "Ech0"
				}
			},
			Validate: func(s Passkey) error {
				if !s.Enabled {
					return nil
				}
				if s.RPID == "" {
					return invalid("rpId", "is required when passkeys are enabled")
				}
				if s.RPOrigins == "" {
					return invalid("rpOrigins", "is required when passkeys are enabled")
				}
				if err := validatePasskeyRPID(s.RPID); err != nil {
					return err
				}
				origins := splitSettingList(s.RPOrigins)
				if len(origins) == 0 {
					return invalid("rpOrigins", "must contain at least one origin")
				}
				for _, origin := range origins {
					if err := validatePasskeyOrigin(origin, s.RPID); err != nil {
						return err
					}
				}
				return nil
			},
		}.Group(),
		Spec[Captcha]{
			Key:     KeyCaptcha,
			Default: DefaultCaptcha,
			Normalize: func(c *Captcha) {
				if c.Difficulty < 2 || c.Difficulty > 6 {
					c.Difficulty = 4
				}
			},
			Validate: func(c Captcha) error {
				if c.Difficulty < 2 || c.Difficulty > 6 {
					return invalid("difficulty", "must be between 2 and 6")
				}
				return nil
			},
			Hot: true,
		}.Group(),
		Spec[Comment]{
			Key:     KeyComment,
			Default: func() Comment { return Comment{Enabled: true} },
		}.Group(),
		Spec[Notification]{
			Key: KeyNotification,
			Default: func() Notification {
				return Notification{InAppEnabled: true, EmailEnabled: false, EmailComment: true}
			},
		}.Group(),
		Spec[Mail]{
			Key: KeyMail,
			Default: func() Mail {
				return Mail{Port: 587, TLS: MailTLSMandatory, TimeoutSec: 15}
			},
			Normalize: func(s *Mail) {
				s.Host = trim(s.Host)
				s.Username = trim(s.Username)
				s.Password = strings.TrimSpace(s.Password)
				s.From = trim(s.From)
				s.FromName = trim(s.FromName)
				s.TLS = strings.ToLower(trim(s.TLS))
				if s.Port == 0 {
					s.Port = 587
				}
				if s.TLS == "" {
					s.TLS = MailTLSMandatory
				}
				if s.TimeoutSec <= 0 {
					s.TimeoutSec = 15
				}
			},
			Validate: func(s Mail) error {
				if s.Port < 1 || s.Port > 65535 {
					return invalid("port", "must be between 1 and 65535")
				}
				if s.TLS != MailTLSMandatory && s.TLS != MailTLSOpportunistic {
					return invalid("tls", "must be mandatory or opportunistic")
				}
				if s.TimeoutSec < 1 || s.TimeoutSec > 300 {
					return invalid("timeoutSeconds", "must be between 1 and 300")
				}
				if s.Enabled {
					if s.Host == "" {
						return invalid("host", "is required when mail is enabled")
					}
					if s.From == "" {
						return invalid("from", "is required when mail is enabled")
					}
					if _, err := mail.ParseAddress(s.From); err != nil {
						return invalid("from", "must be a valid email address")
					}
				}
				return nil
			},
			Encrypted:    true,
			SecretFields: []string{"password"},
			Redact:       func(s Mail) any { s.Password = ""; return s },
		}.Group(),
		Spec[Egress]{
			Key: KeyEgress,
			Default: func() Egress {
				return Egress{Mode: "inherit", BypassPrivate: true}
			},
			Normalize: func(s *Egress) {
				s.Mode = strings.ToLower(trim(s.Mode))
				if s.Mode == "" {
					s.Mode = "inherit"
				}
				s.URL = trim(s.URL)
				s.Username = strings.TrimSpace(s.Username)
				s.NoProxy = trim(s.NoProxy)
			},
			Validate: func(s Egress) error {
				switch s.Mode {
				case "inherit", "direct":
					return nil
				case "proxy":
				default:
					return invalid("mode", "must be inherit, direct, or proxy")
				}
				if s.URL == "" {
					return invalid("url", "is required in proxy mode")
				}
				if err := egress.ValidateProxyURL(s.URL); err != nil {
					return invalid("url", err.Error())
				}
				if s.Password != "" && s.Username == "" {
					return invalid("username", "is required when a password is set")
				}
				return nil
			},
			Encrypted:    true,
			Hot:          true,
			SecretFields: []string{"password"},
			Redact:       func(s Egress) any { s.Password = ""; return s },
		}.Group(),
		Spec[Backup]{
			Key:     KeyBackup,
			Default: defaultBackup,
			Normalize: func(s *Backup) {
				s.Cron = trim(s.Cron)
				s.Target = trim(s.Target)
				if s.Target == "" {
					s.Target = defaultBackupTarget
				}
				if s.Retention == 0 {
					s.Retention = defaultBackupRetention
				}
			},
			Validate: func(s Backup) error {
				if !filepath.IsLocal(s.Target) {
					return invalid("target", "must be a relative path below the data directory")
				}
				if s.Retention < 1 || s.Retention > 3650 {
					return invalid("retention", "must be between 1 and 3650 days")
				}
				if s.Enabled {
					if s.Cron == "" {
						return invalid("cron", "is required when snapshots are enabled")
					}
					if len(strings.Fields(s.Cron)) < 5 {
						return invalid("cron", "must have at least five fields")
					}
				}
				return nil
			},
		}.Group(),
	)
}

// DefaultSnapshot returns defaults for every registered group at revision 0.
func DefaultSnapshot(registry *Registry) *Snapshot {
	store := NewStore()
	for _, group := range registry.Groups() {
		store.Publish(Entry{Key: group.Key(), Revision: 0, Value: group.Default()})
	}
	return store.Snapshot()
}

// Default returns the default value for an unregistered zero revision.
func Default[T any](registry *Registry, key string) (T, bool) {
	var zero T
	entry, ok := DefaultSnapshot(registry).Get(key)
	if !ok {
		return zero, false
	}
	value, ok := entry.Value.(T)
	return value, ok
}

func trim(value string) string { return strings.TrimSpace(value) }

func trimURL(value string) string {
	value = strings.TrimSpace(value)
	return strings.TrimRight(value, "/")
}

// NormalizeServerURL turns the operator-facing instance address into the
// canonical absolute origin stored as server_url. A bare host such as
// "ech0.example.com" is read as https; an explicit http(s) scheme is kept.
func NormalizeServerURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("must not be empty")
	}
	if !strings.Contains(value, "://") {
		value = "https://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", errors.New("must be an absolute http(s) URL")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("must use http or https")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("must not contain credentials, a query, or a fragment")
	}
	parsed.Scheme = scheme
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""
	return parsed.String(), nil
}

// validatePasskeyRPID requires a bare hostname. A scheme, port, path, or
// wildcard makes WebAuthn reject every ceremony, so it fails at save time.
func validatePasskeyRPID(value string) error {
	parsed, err := url.Parse("https://" + value)
	if err != nil || parsed.Host != value || parsed.Hostname() != value {
		return invalid("rpId", "must be a hostname such as example.com, without a scheme or port")
	}
	if parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return invalid("rpId", "must be a hostname such as example.com, without a path")
	}
	if strings.HasPrefix(value, ".") || strings.HasSuffix(value, ".") {
		return invalid("rpId", "must not start or end with a dot")
	}
	for label := range strings.SplitSeq(value, ".") {
		if label == "" {
			return invalid("rpId", "must be a valid hostname")
		}
	}
	return nil
}

// validatePasskeyOrigin accepts an origin on the RP ID's domain. WebAuthn
// ignores an origin that is not an exact match, and HTTPS is required outside
// local development.
func validatePasskeyOrigin(origin, rpID string) error {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return invalid("rpOrigins", "must contain absolute http(s) origins")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return invalid("rpOrigins", "must use http or https")
	}
	if parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		return invalid("rpOrigins", "must be an origin without a path, credentials, query, or fragment")
	}
	host := strings.ToLower(parsed.Hostname())
	rpID = strings.ToLower(rpID)
	if host != rpID && !strings.HasSuffix(host, "."+rpID) {
		return invalid("rpOrigins", "every origin must be on the RP ID's domain")
	}
	if parsed.Scheme == "http" && !isLocalHost(host) {
		return invalid("rpOrigins", "must use https except on localhost")
	}
	return nil
}

func isLocalHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func splitSettingList(value string) []string {
	var out []string
	for item := range strings.SplitSeq(value, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func checkHTTPURL(field, value string) error {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return invalid(field, "must be an absolute http(s) URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return invalid(field, "must use http or https")
	}
	return nil
}

// DefaultSystem is a convenience for callers that need the default site
// configuration without building a registry.
func DefaultSystem() System {
	return System{SiteTitle: "Ech0", ServerName: "Ech0", Locale: "zh-CN", AllowRegister: true, ShowPrivacyFooter: true}
}

// DefaultS3 is a convenience for callers that need the default S3
// configuration without building a registry.
func DefaultS3() S3 {
	return S3{Region: "us-east-1", UseSSL: true}
}

// DefaultCaptcha is a convenience for callers that need the default challenge
// configuration without building a registry.
func DefaultCaptcha() Captcha {
	return Captcha{ProtectLogin: true, ProtectRegister: true, ProtectComment: true, Difficulty: 4}
}

// DefaultComment is a convenience for callers that need the default comment
// configuration without building a registry.
func DefaultComment() Comment {
	return Comment{Enabled: true, RequireApproval: true}
}

// DefaultMail is a convenience for callers that need the default transport
// configuration without building a registry.
func DefaultMail() Mail {
	return Mail{Port: 587, TLS: MailTLSMandatory, TimeoutSec: 15}
}

// DefaultNotification is a convenience for callers that need the default
// notification policy without building a registry.
func DefaultNotification() Notification {
	return Notification{InAppEnabled: true, EmailEnabled: false, EmailComment: true}
}

// DefaultBackupConfig is a convenience for callers that need the default
// backup schedule configuration without building a registry.
func DefaultBackupConfig() Backup {
	return defaultBackup()
}

package setting

import (
	"net/mail"
	"net/url"
	"strings"
)

// Setting group keys. These are stable API and database keys.
const (
	KeySystem    = "setting.system"
	KeyStorage   = "setting.storage"
	KeyOAuth2    = "setting.auth.oauth2"
	KeyPasskey   = "setting.auth.passkey"
	KeyCaptcha   = "setting.auth.captcha"
	KeyComment   = "setting.comment"
	KeyAgent     = "setting.agent"
	KeyEmbedding = "setting.embedding"
	KeySnapshot  = "setting.snapshot"
)

// System is the public site configuration.
type System struct {
	SiteTitle            string `json:"site_title"`
	ServerName           string `json:"server_name"`
	ServerURL            string `json:"server_url"`
	LogoFileID           string `json:"logo_file_id"`
	AllowRegister        bool   `json:"allow_register"`
	Locale               string `json:"locale"`
	ICP                  string `json:"icp"`
	Footer               string `json:"footer"`
	MetingAPI            string `json:"meting_api"`
	CustomCSS            string `json:"custom_css"`
	CustomJS             string `json:"custom_js"`
	PrivacyPolicy        string `json:"privacy_policy"`
	ShowPrivacyFooter    bool   `json:"show_privacy_footer"`
	EnableAgentDiscovery bool   `json:"enable_agent_discovery"`
}

// Storage is the S3-compatible storage configuration.
type Storage struct {
	Enabled        bool   `json:"enabled"`
	Endpoint       string `json:"endpoint"`
	Region         string `json:"region"`
	Bucket         string `json:"bucket"`
	AccessKey      string `json:"access_key"`
	SecretKey      string `json:"secret_key"`
	UseSSL         bool   `json:"use_ssl"`
	ForcePathStyle bool   `json:"force_path_style"`
}

// OAuth2 is the external identity provider configuration.
type OAuth2 struct {
	Enabled      bool   `json:"enabled"`
	Provider     string `json:"provider"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	AuthURL      string `json:"auth_url"`
	TokenURL     string `json:"token_url"`
	UserInfoURL  string `json:"userinfo_url"`
	RedirectURL  string `json:"redirect_url"`
	Scopes       string `json:"scopes"`
	IsOIDC       bool   `json:"is_oidc"`
	Issuer       string `json:"issuer"`
	JWKSURL      string `json:"jwks_url"`
}

// Passkey is the WebAuthn relying-party configuration.
type Passkey struct {
	Enabled       bool   `json:"enabled"`
	RPDisplayName string `json:"rp_display_name"`
	RPID          string `json:"rp_id"`
	RPOrigins     string `json:"rp_origins"`
}

// Captcha is the proof-of-work challenge configuration. ProtectLogin and
// ProtectRegister name the entry points that require a solved challenge; they
// are inert until Enabled is set.
type Captcha struct {
	Enabled         bool `json:"enabled"`
	ProtectLogin    bool `json:"protect_login"`
	ProtectRegister bool `json:"protect_register"`
	ProtectComment  bool `json:"protect_comment"`
	Difficulty      int  `json:"difficulty"`
}

// Comment is the comment and email-notification configuration.
type Comment struct {
	Enabled            bool   `json:"enabled"`
	RequireApproval    bool   `json:"require_approval"`
	EmailNotifyEnabled bool   `json:"email_notify_enabled"`
	SMTPHost           string `json:"smtp_host"`
	SMTPPort           int    `json:"smtp_port"`
	SMTPUsername       string `json:"smtp_username"`
	SMTPPassword       string `json:"smtp_password"`
	SMTPFrom           string `json:"smtp_from"`
	SMTPTLS            bool   `json:"smtp_tls"`
}

// Agent is the agent/MCP integration configuration.
type Agent struct {
	Enabled      bool   `json:"enabled"`
	Provider     string `json:"provider"`
	BaseURL      string `json:"base_url"`
	APIKey       string `json:"api_key"`
	Model        string `json:"model"`
	SystemPrompt string `json:"system_prompt"`
}

// Embedding is the embedding-provider configuration.
type Embedding struct {
	Enabled    bool   `json:"enabled"`
	Provider   string `json:"provider"`
	BaseURL    string `json:"base_url"`
	APIKey     string `json:"api_key"`
	Model      string `json:"model"`
	Dimensions int    `json:"dimensions"`
}

// SnapshotSchedule is the backup schedule configuration.
type SnapshotSchedule struct {
	Enabled   bool   `json:"enabled"`
	Cron      string `json:"cron"`
	Retention int    `json:"retention"`
	Target    string `json:"target"`
}

// DefaultRegistry returns the v1 catalogue. The registry order is sorted by
// key, so callers must not depend on this argument order.
func DefaultRegistry() (*Registry, error) {
	return NewRegistry(
		Spec[System]{
			Key: KeySystem,
			Default: func() System {
				return System{SiteTitle: "Ech0", ServerName: "Ech0", Locale: "zh-CN", AllowRegister: true, ShowPrivacyFooter: true, EnableAgentDiscovery: true}
			},
			Normalize: func(s *System) {
				s.SiteTitle = trim(s.SiteTitle)
				s.ServerName = trim(s.ServerName)
				s.ServerURL = trimURL(s.ServerURL)
				s.LogoFileID = trim(s.LogoFileID)
				s.Locale = trim(s.Locale)
				s.ICP = trim(s.ICP)
				s.MetingAPI = trimURL(s.MetingAPI)
			},
			Validate: func(s System) error {
				if s.SiteTitle == "" {
					return invalid("site_title", "must not be empty")
				}
				if s.Locale == "" {
					return invalid("locale", "must not be empty")
				}
				if s.ServerURL != "" {
					if err := checkHTTPURL("server_url", s.ServerURL); err != nil {
						return err
					}
				}
				return nil
			},
		}.Group(),
		Spec[Storage]{
			Key:     KeyStorage,
			Default: func() Storage { return Storage{Region: "us-east-1", UseSSL: true} },
			Normalize: func(s *Storage) {
				s.Endpoint = trimURL(s.Endpoint)
				s.Region = trim(s.Region)
				if s.Region == "" {
					s.Region = "us-east-1"
				}
				s.Bucket = trim(s.Bucket)
				s.AccessKey = trim(s.AccessKey)
				s.SecretKey = strings.TrimSpace(s.SecretKey)
			},
			Validate: func(s Storage) error {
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
					return invalid("access_key", "is required when storage is enabled")
				}
				if s.SecretKey == "" {
					return invalid("secret_key", "is required when storage is enabled")
				}
				return nil
			},
			Encrypted:    true,
			Hot:          true,
			SecretFields: []string{"secret_key"},
			Redact:       func(s Storage) any { s.SecretKey = ""; return s },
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
					return invalid("client_id", "is required when OAuth2 is enabled")
				}
				if s.ClientSecret == "" {
					return invalid("client_secret", "is required when OAuth2 is enabled")
				}
				for name, value := range map[string]string{"auth_url": s.AuthURL, "token_url": s.TokenURL, "redirect_url": s.RedirectURL} {
					if value == "" {
						return invalid(name, "is required when OAuth2 is enabled")
					}
					if err := checkHTTPURL(name, value); err != nil {
						return err
					}
				}
				if s.UserInfoURL != "" {
					if err := checkHTTPURL("userinfo_url", s.UserInfoURL); err != nil {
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
						if err := checkHTTPURL("jwks_url", s.JWKSURL); err != nil {
							return err
						}
					}
				}
				return nil
			},
			Encrypted:    true,
			SecretFields: []string{"client_secret"},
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
					return invalid("rp_id", "is required when passkeys are enabled")
				}
				if s.RPOrigins == "" {
					return invalid("rp_origins", "is required when passkeys are enabled")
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
			Default: func() Comment { return Comment{Enabled: true, SMTPPort: 587, SMTPTLS: true} },
			Normalize: func(s *Comment) {
				s.SMTPHost = trim(s.SMTPHost)
				s.SMTPUsername = trim(s.SMTPUsername)
				s.SMTPPassword = strings.TrimSpace(s.SMTPPassword)
				s.SMTPFrom = trim(s.SMTPFrom)
				if s.SMTPPort == 0 {
					s.SMTPPort = 587
				}
			},
			Validate: func(s Comment) error {
				if s.SMTPPort < 1 || s.SMTPPort > 65535 {
					return invalid("smtp_port", "must be between 1 and 65535")
				}
				if s.EmailNotifyEnabled {
					if s.SMTPHost == "" {
						return invalid("smtp_host", "is required when email notifications are enabled")
					}
					if s.SMTPFrom == "" {
						return invalid("smtp_from", "is required when email notifications are enabled")
					}
					if _, err := mail.ParseAddress(s.SMTPFrom); err != nil {
						return invalid("smtp_from", "must be a valid email address")
					}
				}
				return nil
			},
			Encrypted:    true,
			SecretFields: []string{"smtp_password"},
			Redact:       func(s Comment) any { s.SMTPPassword = ""; return s },
		}.Group(),
		Spec[Agent]{
			Key:     KeyAgent,
			Default: func() Agent { return Agent{Provider: "openai"} },
			Normalize: func(s *Agent) {
				s.Provider = trim(s.Provider)
				s.BaseURL = trimURL(s.BaseURL)
				s.APIKey = strings.TrimSpace(s.APIKey)
				s.Model = trim(s.Model)
			},
			Validate: func(s Agent) error {
				if !s.Enabled {
					return nil
				}
				if s.BaseURL == "" {
					return invalid("base_url", "is required when the agent is enabled")
				}
				if err := checkHTTPURL("base_url", s.BaseURL); err != nil {
					return err
				}
				if s.APIKey == "" {
					return invalid("api_key", "is required when the agent is enabled")
				}
				if s.Model == "" {
					return invalid("model", "is required when the agent is enabled")
				}
				return nil
			},
			Encrypted:    true,
			SecretFields: []string{"api_key"},
			Redact:       func(s Agent) any { s.APIKey = ""; return s },
		}.Group(),
		Spec[Embedding]{
			Key:     KeyEmbedding,
			Default: func() Embedding { return Embedding{Provider: "openai"} },
			Normalize: func(s *Embedding) {
				s.Provider = trim(s.Provider)
				s.BaseURL = trimURL(s.BaseURL)
				s.APIKey = strings.TrimSpace(s.APIKey)
				s.Model = trim(s.Model)
			},
			Validate: func(s Embedding) error {
				if s.Dimensions < 0 {
					return invalid("dimensions", "must not be negative")
				}
				if !s.Enabled {
					return nil
				}
				if s.BaseURL == "" {
					return invalid("base_url", "is required when embeddings are enabled")
				}
				if err := checkHTTPURL("base_url", s.BaseURL); err != nil {
					return err
				}
				if s.APIKey == "" {
					return invalid("api_key", "is required when embeddings are enabled")
				}
				if s.Model == "" {
					return invalid("model", "is required when embeddings are enabled")
				}
				return nil
			},
			Encrypted: true,

			SecretFields: []string{"api_key"},
			Redact:       func(s Embedding) any { s.APIKey = ""; return s },
		}.Group(),
		Spec[SnapshotSchedule]{
			Key:     KeySnapshot,
			Default: func() SnapshotSchedule { return SnapshotSchedule{Cron: "0 3 * * *", Retention: 7} },
			Normalize: func(s *SnapshotSchedule) {
				s.Cron = trim(s.Cron)
				s.Target = trim(s.Target)
				if s.Retention == 0 {
					s.Retention = 7
				}
			},
			Validate: func(s SnapshotSchedule) error {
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
	return System{SiteTitle: "Ech0", ServerName: "Ech0", Locale: "zh-CN", AllowRegister: true, ShowPrivacyFooter: true, EnableAgentDiscovery: true}
}

// DefaultStorage is a convenience for callers that need the default storage
// configuration without building a registry.
func DefaultStorage() Storage {
	return Storage{Region: "us-east-1", UseSSL: true}
}

// DefaultCaptcha is a convenience for callers that need the default challenge
// configuration without building a registry.
func DefaultCaptcha() Captcha {
	return Captcha{ProtectLogin: true, ProtectRegister: true, ProtectComment: true, Difficulty: 4}
}

// DefaultComment is a convenience for callers that need the default comment
// configuration without building a registry.
func DefaultComment() Comment {
	return Comment{Enabled: true, RequireApproval: true, SMTPPort: 587, SMTPTLS: true}
}

// DefaultSnapshotConfig is a convenience for callers that need the default
// schedule configuration without building a registry.
func DefaultSnapshotConfig() SnapshotSchedule {
	return SnapshotSchedule{Cron: "0 3 * * *", Retention: 7}
}

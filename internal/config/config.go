// Package config loads the process configuration from defaults and
// environment overrides.
package config

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"

	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/egress"
)

// Config is the process configuration. Fields carry their environment key
// suffix and default; validation of enumerated values happens in Load.
type Config struct {
	Log       LogConfig       `envPrefix:"ECH0_LOG_"`
	Event     EventConfig     `envPrefix:"ECH0_EVENT_"`
	Server    ServerConfig    `envPrefix:"ECH0_SERVER_"`
	Auth      AuthConfig      `envPrefix:"ECH0_AUTH_"`
	Data      DataConfig      `envPrefix:"ECH0_DATA_"`
	Database  DatabaseConfig  `envPrefix:"ECH0_DATABASE_"`
	Secret    SecretConfig    `envPrefix:"ECH0_SECRET_"`
	Egress    EgressConfig    `envPrefix:"ECH0_EGRESS_"`
	Upload    UploadConfig    `envPrefix:"ECH0_UPLOAD_"`
	RateLimit RateLimitConfig `envPrefix:"ECH0_RATELIMIT_"`
	App       AppConfig       `envPrefix:"ECH0_APP_"`
}

// AppConfig bounds process lifecycle behavior.
type AppConfig struct {
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
}

// UploadConfig bounds the two upload paths and the temp-file session pool.
// Multipart and resumable objects are separate ceilings; a small multipart
// body may exceed the resumable object limit and vice versa.
type UploadConfig struct {
	MaxMultipartBytes    int64         `env:"MAX_MULTIPART_BYTES" envDefault:"67108864"`
	MultipartMemoryBytes int64         `env:"MULTIPART_MEMORY_BYTES" envDefault:"4194304"`
	MaxChunkBytes        int64         `env:"MAX_CHUNK_BYTES" envDefault:"8388608"`
	MaxObjectBytes       int64         `env:"MAX_OBJECT_BYTES" envDefault:"1073741824"`
	SessionTTL           time.Duration `env:"SESSION_TTL" envDefault:"30m"`
	SessionsPerUser      int           `env:"SESSIONS_PER_USER" envDefault:"4"`
	ReservedBytesPerUser int64         `env:"RESERVED_BYTES_PER_USER" envDefault:"4294967296"`
	ReservedBytesTotal   int64         `env:"RESERVED_BYTES_TOTAL" envDefault:"17179869184"`
	OrphanRetention      time.Duration `env:"ORPHAN_RETENTION" envDefault:"24h"`

	// TempDir is the resumable-upload scratch directory. It must be a local
	// path below Data.Path; absolute paths and parent traversal fail Load.
	TempDir string `env:"TEMP_DIR" envDefault:"uploads"`
}

// RateLimitConfig bounds the in-process request budgets.
type RateLimitConfig struct {
	Enabled      bool `env:"ENABLED" envDefault:"true"`
	Capacity     int  `env:"CAPACITY" envDefault:"100000"`
	IPv6Prefix   int  `env:"IPV6_PREFIX" envDefault:"64"`
	MaxKeyBytes  int  `env:"MAX_KEY_BYTES" envDefault:"128"`
	PreAuth      bool `env:"PREAUTH" envDefault:"false"`
	PreAuthLimit int  `env:"PREAUTH_LIMIT" envDefault:"1200"`
}

type LogConfig struct {
	Level  string `env:"LEVEL" envDefault:"info"`
	Format string `env:"FORMAT" envDefault:"text"`
}

// EventConfig bounds the in-process bus. Per-subscriber buffers are chosen at
// the subscription site; these are the defaults an option falls back to.
type EventConfig struct {
	DefaultBuffer   int    `env:"DEFAULT_BUFFER" envDefault:"512"`
	DefaultOverflow string `env:"DEFAULT_OVERFLOW" envDefault:"block"`
}

type ServerConfig struct {
	HTTP HTTPConfig `envPrefix:"HTTP_"`
}

// HTTPConfig describes the process HTTP listener. gRPC is served in-process
// through the gateway today, so it has no listener of its own.
type HTTPConfig struct {
	Host           string   `env:"HOST" envDefault:"0.0.0.0"`
	Port           string   `env:"PORT" envDefault:"6277"`
	TrustedProxies []string `env:"TRUSTED_PROXIES" envSeparator:"," envDefault:"private"`
}

// Addr is the listen address for net.Listen.
func (c HTTPConfig) Addr() string {
	return net.JoinHostPort(c.Host, c.Port)
}

// AuthConfig bounds public account creation. MaxUsers 0 means unlimited.
type AuthConfig struct {
	MaxUsers int `env:"MAX_USERS" envDefault:"0"`
}

// DataConfig is the instance data root: every writable path is resolved
// below it.
type DataConfig struct {
	Path string `env:"PATH" envDefault:"data"`
}

// DatabaseConfig locates the business database inside the data root.
type DatabaseConfig struct {
	SQLite string `env:"SQLITE" envDefault:"ech0.db"` // relative to Data.Path
}

// SecretConfig resolves the settings encryption key. Key wins over KeyFile;
// when both are empty the app generates Data.Path/secret.key.
type SecretConfig struct {
	Key     string `env:"KEY"`
	KeyFile string `env:"KEY_FILE"`
}

// EgressConfig guards outbound HTTP. AllowPrivate is a development escape
// hatch, never a per-integration flag. Proxy is bootstrap-only; a persisted
// setting.egress row takes over at runtime.
type EgressConfig struct {
	AllowPrivate   bool   `env:"ALLOW_PRIVATE" envDefault:"false"`
	Proxy          string `env:"PROXY"`
	NoProxy        string `env:"NO_PROXY"`
	ProxyUntrusted bool   `env:"PROXY_UNTRUSTED" envDefault:"false"`
}

// Load builds the process configuration once. Environment variables override
// the defaults; values that cannot be used are returned as errors instead of
// being silently replaced.
func Load() (*Config, error) {
	cfg := new(Config)
	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) validate() error {
	c.Log.Level = strings.ToLower(strings.TrimSpace(c.Log.Level))
	c.Log.Format = strings.ToLower(strings.TrimSpace(c.Log.Format))

	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("config: ECH0_LOG_LEVEL: unsupported value %q", c.Log.Level)
	}

	switch c.Log.Format {
	case "text", "json":
	default:
		return fmt.Errorf("config: ECH0_LOG_FORMAT: unsupported value %q", c.Log.Format)
	}

	if filepath.IsAbs(c.Database.SQLite) {
		return fmt.Errorf("config: ECH0_DATABASE_SQLITE: must be relative to ECH0_DATA_PATH, got %q", c.Database.SQLite)
	}

	c.Event.DefaultOverflow = strings.ToLower(strings.TrimSpace(c.Event.DefaultOverflow))
	switch c.Event.DefaultOverflow {
	case "block", "fail_fast", "drop_newest", "drop_oldest":
	default:
		return fmt.Errorf("config: ECH0_EVENT_DEFAULT_OVERFLOW: unsupported value %q", c.Event.DefaultOverflow)
	}

	if c.Event.DefaultBuffer <= 0 {
		return errors.New("config: ECH0_EVENT_DEFAULT_BUFFER must be positive")
	}

	if c.Auth.MaxUsers < 0 {
		return errors.New("config: ECH0_AUTH_MAX_USERS must not be negative")
	}

	if c.RateLimit.Capacity <= 0 {
		return errors.New("config: ECH0_RATELIMIT_CAPACITY must be positive")
	}
	if c.RateLimit.IPv6Prefix < 1 || c.RateLimit.IPv6Prefix > 128 {
		return errors.New("config: ECH0_RATELIMIT_IPV6_PREFIX must be between 1 and 128")
	}
	if c.RateLimit.MaxKeyBytes < 16 {
		return errors.New("config: ECH0_RATELIMIT_MAX_KEY_BYTES must be at least 16")
	}
	if c.RateLimit.PreAuthLimit <= 0 {
		return errors.New("config: ECH0_RATELIMIT_PREAUTH_LIMIT must be positive")
	}

	if err := c.Upload.validate(); err != nil {
		return err
	}
	if _, err := clientip.ParseTrustedProxies(c.Server.HTTP.TrustedProxies); err != nil {
		return fmt.Errorf("config: ECH0_SERVER_HTTP_TRUSTED_PROXIES: %w", err)
	}

	c.Upload.TempDir = strings.TrimSpace(c.Upload.TempDir)

	c.Secret.Key = strings.TrimSpace(c.Secret.Key)
	c.Secret.KeyFile = strings.TrimSpace(c.Secret.KeyFile)

	c.Egress.Proxy = strings.TrimSpace(c.Egress.Proxy)
	c.Egress.NoProxy = strings.TrimSpace(c.Egress.NoProxy)
	if c.Egress.Proxy != "" && !strings.EqualFold(c.Egress.Proxy, "off") {
		if err := egress.ValidateProxyURL(c.Egress.Proxy); err != nil {
			return fmt.Errorf("config: ECH0_EGRESS_PROXY: %w", err)
		}
	}

	if c.App.ShutdownTimeout <= 0 {
		return errors.New("config: ECH0_APP_SHUTDOWN_TIMEOUT must be positive")
	}

	return nil
}

func (c UploadConfig) validate() error {
	switch {
	case !filepath.IsLocal(c.TempDir):
		return fmt.Errorf("config: ECH0_UPLOAD_TEMP_DIR: must be a relative path below ECH0_DATA_PATH, got %q", c.TempDir)
	case c.MaxMultipartBytes <= 0:
		return errors.New("config: ECH0_UPLOAD_MAX_MULTIPART_BYTES must be positive")
	case c.MultipartMemoryBytes <= 0:
		return errors.New("config: ECH0_UPLOAD_MULTIPART_MEMORY_BYTES must be positive")
	case c.MultipartMemoryBytes > c.MaxMultipartBytes:
		return errors.New("config: ECH0_UPLOAD_MULTIPART_MEMORY_BYTES must not exceed ECH0_UPLOAD_MAX_MULTIPART_BYTES")
	case c.MaxChunkBytes <= 0:
		return errors.New("config: ECH0_UPLOAD_MAX_CHUNK_BYTES must be positive")
	case c.MaxChunkBytes > c.MaxObjectBytes:
		return errors.New("config: ECH0_UPLOAD_MAX_CHUNK_BYTES must not exceed ECH0_UPLOAD_MAX_OBJECT_BYTES")
	case c.MaxObjectBytes <= 0:
		return errors.New("config: ECH0_UPLOAD_MAX_OBJECT_BYTES must be positive")
	case c.SessionTTL <= 0:
		return errors.New("config: ECH0_UPLOAD_SESSION_TTL must be positive")
	case c.SessionsPerUser <= 0:
		return errors.New("config: ECH0_UPLOAD_SESSIONS_PER_USER must be positive")
	case c.ReservedBytesPerUser <= 0:
		return errors.New("config: ECH0_UPLOAD_RESERVED_BYTES_PER_USER must be positive")
	case c.ReservedBytesTotal <= 0:
		return errors.New("config: ECH0_UPLOAD_RESERVED_BYTES_TOTAL must be positive")
	case c.ReservedBytesPerUser > c.ReservedBytesTotal:
		return errors.New("config: ECH0_UPLOAD_RESERVED_BYTES_PER_USER must not exceed ECH0_UPLOAD_RESERVED_BYTES_TOTAL")
	case c.OrphanRetention < 0:
		return errors.New("config: ECH0_UPLOAD_ORPHAN_RETENTION must not be negative")
	}
	return nil
}

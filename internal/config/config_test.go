package config

import (
	"testing"
	"time"
)

func TestLoadLogDefaults(t *testing.T) {
	t.Setenv("ECH0_LOG_LEVEL", "")
	t.Setenv("ECH0_LOG_FORMAT", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Log.Level != "info" {
		t.Fatalf("Level = %q, want info", cfg.Log.Level)
	}
	if cfg.Log.Format != "text" {
		t.Fatalf("Format = %q, want text", cfg.Log.Format)
	}
}

func TestLoadNormalizesLogEnv(t *testing.T) {
	t.Setenv("ECH0_LOG_LEVEL", "DEBUG")
	t.Setenv("ECH0_LOG_FORMAT", "JSON")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Log.Level != "debug" || cfg.Log.Format != "json" {
		t.Fatalf("Log = %+v", cfg.Log)
	}
}

func TestLoadRejectsInvalidLogLevelAndFormat(t *testing.T) {
	t.Setenv("ECH0_LOG_LEVEL", "verbose")
	if _, err := Load(); err == nil {
		t.Fatal("invalid log level was accepted")
	}

	t.Setenv("ECH0_LOG_LEVEL", "info")
	t.Setenv("ECH0_LOG_FORMAT", "xml")
	if _, err := Load(); err == nil {
		t.Fatal("invalid log format was accepted")
	}
}

func TestLoadEventDefaults(t *testing.T) {
	t.Setenv("ECH0_EVENT_DEFAULT_BUFFER", "")
	t.Setenv("ECH0_EVENT_DEFAULT_OVERFLOW", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Event.DefaultBuffer != 512 {
		t.Fatalf("DefaultBuffer = %d, want 512", cfg.Event.DefaultBuffer)
	}
	if cfg.Event.DefaultOverflow != "block" {
		t.Fatalf("DefaultOverflow = %q, want block", cfg.Event.DefaultOverflow)
	}
}

func TestLoadNormalizesEventOverflow(t *testing.T) {
	t.Setenv("ECH0_EVENT_DEFAULT_OVERFLOW", " DROP_NEWEST ")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Event.DefaultOverflow != "drop_newest" {
		t.Fatalf("DefaultOverflow = %q, want drop_newest", cfg.Event.DefaultOverflow)
	}
}

func TestLoadUploadDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	got := cfg.Upload
	if got.MaxMultipartBytes != 64<<20 ||
		got.MultipartMemoryBytes != 4<<20 ||
		got.MaxChunkBytes != 8<<20 ||
		got.MaxObjectBytes != 1<<30 ||
		got.SessionTTL != 30*time.Minute ||
		got.SessionsPerUser != 4 ||
		got.ReservedBytesPerUser != 4<<30 ||
		got.ReservedBytesTotal != 16<<30 ||
		got.TempDir != "uploads" {
		t.Fatalf("Upload = %+v", got)
	}
}

func TestLoadAcceptsNestedUploadTempDir(t *testing.T) {
	t.Setenv("ECH0_UPLOAD_TEMP_DIR", "scratch/uploads")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Upload.TempDir != "scratch/uploads" {
		t.Fatalf("TempDir = %q", cfg.Upload.TempDir)
	}
}

func TestLoadRejectsUploadTempDirOutsideDataRoot(t *testing.T) {
	for _, value := range []string{"/var/tmp/uploads", "../uploads", ".."} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("ECH0_UPLOAD_TEMP_DIR", value)
			if _, err := Load(); err == nil {
				t.Fatalf("accepted %q", value)
			}
		})
	}
}

func TestLoadRejectsInvalidUploadConfig(t *testing.T) {
	t.Setenv("ECH0_UPLOAD_MULTIPART_MEMORY_BYTES", "1024")
	t.Setenv("ECH0_UPLOAD_MAX_MULTIPART_BYTES", "512")
	if _, err := Load(); err == nil {
		t.Fatal("multipart memory above body was accepted")
	}

	t.Setenv("ECH0_UPLOAD_MULTIPART_MEMORY_BYTES", "256")
	t.Setenv("ECH0_UPLOAD_MAX_CHUNK_BYTES", "2048")
	t.Setenv("ECH0_UPLOAD_MAX_OBJECT_BYTES", "1024")
	if _, err := Load(); err == nil {
		t.Fatal("chunk above object was accepted")
	}

	t.Setenv("ECH0_UPLOAD_MAX_CHUNK_BYTES", "512")
	t.Setenv("ECH0_UPLOAD_RESERVED_BYTES_PER_USER", "4096")
	t.Setenv("ECH0_UPLOAD_RESERVED_BYTES_TOTAL", "1024")
	if _, err := Load(); err == nil {
		t.Fatal("per-user reservation above total was accepted")
	}
}

func TestLoadAppDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.ShutdownTimeout != 10*time.Second {
		t.Fatalf("ShutdownTimeout = %v, want 10s", cfg.App.ShutdownTimeout)
	}
}

func TestLoadRejectsInvalidShutdownTimeout(t *testing.T) {
	t.Setenv("ECH0_APP_SHUTDOWN_TIMEOUT", "0s")
	if _, err := Load(); err == nil {
		t.Fatal("non-positive shutdown timeout was accepted")
	}
}

func TestLoadRejectsInvalidEventConfig(t *testing.T) {
	t.Setenv("ECH0_EVENT_DEFAULT_OVERFLOW", "shed")
	if _, err := Load(); err == nil {
		t.Fatal("invalid overflow policy was accepted")
	}

	t.Setenv("ECH0_EVENT_DEFAULT_OVERFLOW", "block")
	t.Setenv("ECH0_EVENT_DEFAULT_BUFFER", "0")
	if _, err := Load(); err == nil {
		t.Fatal("non-positive buffer was accepted")
	}
}

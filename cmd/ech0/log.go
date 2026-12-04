package main

import (
	"log/slog"
	"os"

	"github.com/lin-snow/ech0/internal/config"
)

// newLogger maps the validated log config onto the standard library handlers.
// Logs go to stderr: the process supervisor collects them, so there is no
// rotation, buffering, or file handle to own.
func newLogger(cfg config.LogConfig) *slog.Logger {
	opts := &slog.HandlerOptions{Level: logLevel(cfg.Level)}
	if cfg.Format == "json" {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}

// logLevel maps a config level to slog's; config.Load rejects anything else.
func logLevel(value string) slog.Level {
	switch value {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

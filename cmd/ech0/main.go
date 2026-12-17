package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata"

	"github.com/lin-snow/ech0/internal/app"
	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/version"
)

func main() {
	if err := run(); err != nil {
		slog.Error("exited", "error", err)
		os.Exit(1)
	}
}

// run owns the process context. Everything below derives from it, and nothing
// below may cancel it; a signal is the only way it ends.
func run() error {
	showVersion := flag.Bool("version", false, "print version information and exit")
	flag.Parse()
	info := version.Get()
	if *showVersion {
		fmt.Printf("ech0 %s (commit %s, built %s, %s, %s)\n",
			info.Version, info.Commit, info.BuildDate, info.GoVersion, info.OS+"/"+info.Arch)
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Restore the default signal handling once shutdown has begun, so a second
	// Ctrl-C terminates a stuck drain instead of being swallowed.
	go func() {
		<-ctx.Done()
		stop()
	}()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	slog.SetDefault(newLogger(cfg.Log))

	a, err := app.New(cfg)
	if err != nil {
		return err
	}

	slog.Info("starting",
		"version", info.Version,
		"commit", info.Commit,
		"os", info.OS, "arch", info.Arch,
		"go", info.GoVersion,
		"addr", cfg.Server.HTTP.Addr(),
	)
	return a.Run(ctx)
}

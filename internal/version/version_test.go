package version

import (
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func TestResolveInjectedValuesWin(t *testing.T) {
	build := &debug.BuildInfo{
		Main: debug.Module{Version: "v9.9.9"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: strings.Repeat("a", 40)},
			{Key: "vcs.time", Value: "2026-01-01T00:00:00Z"},
		},
	}

	info := resolve(build, "7.0.0", "1a2b3c4", "2026-12-05T10:00:00Z")

	if info.Version != "7.0.0" {
		t.Errorf("Version = %q, want 7.0.0", info.Version)
	}
	if info.Commit != "1a2b3c4" {
		t.Errorf("Commit = %q, want 1a2b3c4", info.Commit)
	}
	if info.BuildDate != "2026-12-05T10:00:00Z" {
		t.Errorf("BuildDate = %q, want injected date", info.BuildDate)
	}
}

func TestResolveFallsBackToVCS(t *testing.T) {
	build := &debug.BuildInfo{
		Main: debug.Module{Version: "(devel)"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: strings.Repeat("b", 40)},
			{Key: "vcs.time", Value: "2026-12-05T09:00:00Z"},
		},
	}

	info := resolve(build, "dev", "unknown", "unknown")

	if info.Version != "dev" {
		t.Errorf("Version = %q, want dev", info.Version)
	}
	if info.Commit != strings.Repeat("b", 7) {
		t.Errorf("Commit = %q, want first 7 characters", info.Commit)
	}
	if info.BuildDate != "2026-12-05T09:00:00Z" {
		t.Errorf("BuildDate = %q, want vcs.time", info.BuildDate)
	}
}

func TestResolveModuleVersion(t *testing.T) {
	build := &debug.BuildInfo{Main: debug.Module{Version: "v7.1.2"}}

	info := resolve(build, "dev", "unknown", "unknown")

	if info.Version != "7.1.2" {
		t.Errorf("Version = %q, want 7.1.2", info.Version)
	}
	if info.Commit != "unknown" {
		t.Errorf("Commit = %q, want unknown", info.Commit)
	}
	if info.BuildDate != "unknown" {
		t.Errorf("BuildDate = %q, want unknown", info.BuildDate)
	}
}

func TestResolveRejectsNonReleaseModuleVersion(t *testing.T) {
	build := &debug.BuildInfo{Main: debug.Module{Version: "v7.0"}}

	if info := resolve(build, "dev", "unknown", "unknown"); info.Version != "dev" {
		t.Errorf("Version = %q, want dev", info.Version)
	}
}

func TestResolveWithoutBuildInfo(t *testing.T) {
	info := resolve(nil, "dev", "unknown", "unknown")

	if info.Version != "dev" || info.Commit != "unknown" || info.BuildDate != "unknown" {
		t.Errorf("Info = %+v, want dev/unknown/unknown", info)
	}
}

func TestResolveShortRevision(t *testing.T) {
	build := &debug.BuildInfo{
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}},
	}

	if info := resolve(build, "dev", "unknown", "unknown"); info.Commit != "abc" {
		t.Errorf("Commit = %q, want abc", info.Commit)
	}
}

func TestResolveRuntimeFields(t *testing.T) {
	info := resolve(nil, "dev", "unknown", "unknown")

	if info.GoVersion != runtime.Version() {
		t.Errorf("GoVersion = %q, want %q", info.GoVersion, runtime.Version())
	}
	want := runtime.GOOS + "/" + runtime.GOARCH
	if info.OS+"/"+info.Arch != want {
		t.Errorf("OS/Arch = %q, want %q", info.OS+"/"+info.Arch, want)
	}
}

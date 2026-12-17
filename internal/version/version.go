// Package version reports the running binary's build identity. Version,
// commit and build date are link-time values injected by release builds;
// everything else is read from the runtime so it always describes the binary
// that is actually running.
package version

import (
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
)

// Set by release builds with -ldflags -X. Local builds keep the defaults and
// fall back to the VCS stamp.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

// Info is the build identity. The fields are stable; see
// resources/docs/dev/version.md.
type Info struct {
	Version   string
	Commit    string
	BuildDate string
	GoVersion string
	OS        string
	Arch      string
}

// semverTag matches a v-prefixed release tag. Build metadata is rejected:
// the commit is reported separately.
var semverTag = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?$`)

var get = sync.OnceValue(func() Info {
	build, _ := debug.ReadBuildInfo()
	return resolve(build, Version, Commit, BuildDate)
})

// Get returns the build identity. It is resolved once per process and never
// changes afterwards.
func Get() Info { return get() }

func resolve(build *debug.BuildInfo, version, commit, buildDate string) Info {
	if version == "dev" {
		if module := moduleVersion(build); module != "" {
			version = module
		}
	}
	if commit == "unknown" {
		commit = shortRevision(setting(build, "vcs.revision"))
	}
	if buildDate == "unknown" {
		buildDate = setting(build, "vcs.time")
	}
	return Info{
		Version:   version,
		Commit:    orUnknown(commit),
		BuildDate: orUnknown(buildDate),
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}

// moduleVersion covers `go install module@version`, where the tag lands in
// Main.Version. Plain builds report "(devel)" or an empty string.
func moduleVersion(build *debug.BuildInfo) string {
	if build == nil || !semverTag.MatchString(build.Main.Version) {
		return ""
	}
	return strings.TrimPrefix(build.Main.Version, "v")
}

func setting(build *debug.BuildInfo, key string) string {
	if build == nil {
		return ""
	}
	for _, s := range build.Settings {
		if s.Key == key {
			return s.Value
		}
	}
	return ""
}

func shortRevision(revision string) string {
	if len(revision) > 7 {
		return revision[:7]
	}
	return revision
}

func orUnknown(value string) string {
	if value == "" {
		return "unknown"
	}
	return value
}

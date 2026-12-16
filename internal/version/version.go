// Package version says which build of Armada this is.
package version

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// Unknown is the version of a build that carries none, such as a test.
const Unknown = "unknown"

// String returns the build's version as Go stamped it: the tag, for a
// build from a tagged commit, and otherwise the commit's time and hash,
// with +dirty when the checkout had changes that were not committed.
func String() string {
	return of(debug.ReadBuildInfo())
}

// Short returns the version for a narrow place: a tag as it is, and for a
// build between tags the commit's short hash. A + after either stands for
// String's +dirty. It is "" for a build that carries no version.
func Short() string {
	return short(String())
}

func of(info *debug.BuildInfo, ok bool) string {
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return Unknown
	}
	return info.Main.Version
}

// between matches the end of a version Go makes up for a commit without a
// tag: the commit's time and its hash.
var between = regexp.MustCompile(`[-.]\d{14}-([0-9a-f]{12})$`)

func short(version string) string {
	if version == Unknown {
		return ""
	}
	version, dirty := strings.CutSuffix(strings.TrimSpace(version), "+dirty")
	if m := between.FindStringSubmatch(version); m != nil {
		version = m[1][:7]
	}
	if dirty {
		version += "+"
	}
	return version
}

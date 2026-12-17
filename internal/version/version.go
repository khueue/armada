// Package version says which build of Armada this is, from git's tags.
package version

import (
	"runtime/debug"
	"strings"

	"golang.org/x/mod/module"
)

// Unknown is the version of a build that carries none, such as a test.
const Unknown = "unknown"

// dirtyMark is what Go puts after the version when the checkout had changes
// that were not committed.
const dirtyMark = "+dirty"

// String returns the build's version in full: the tag, for a build from a
// tagged commit, and for one from a later commit the highest version tag
// behind it, a + and the commit's short hash. A build with no tag behind it
// has the commit's time and hash, as Go stamped it. +dirty follows when the
// checkout had changes that were not committed.
func String() string {
	return read(debug.ReadBuildInfo()).full()
}

// Short returns the version for a narrow place: the tag, or the commit's
// short hash when no tag is behind it. A + follows when the build has more
// than that: later commits, or changes that were not committed. It is ""
// for a build that carries no version.
func Short() string {
	return read(debug.ReadBuildInfo()).short()
}

// build is what Go's stamp says about a build.
type build struct {
	// stamp is the version as Go stamped it, without its +dirty, and ""
	// for a build that carries none.
	stamp string
	// tag is the commit's own version tag, or else the highest one behind
	// it, and "" when there is none.
	tag string
	// commit is the commit's short hash, and "" for a tagged commit.
	commit string
	dirty  bool
}

func read(info *debug.BuildInfo, ok bool) build {
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return build{}
	}
	stamp, dirty := strings.CutSuffix(info.Main.Version, dirtyMark)
	b := build{stamp: stamp, tag: stamp, dirty: dirty}
	// For a commit without a tag Go makes a version up from the highest
	// version tag behind it: v1.0.1-0.<time>-<hash> after v1.0.0,
	// v1.0.0-rc.1.0.<time>-<hash> after v1.0.0-rc.1, and
	// v0.0.0-<time>-<hash> after none.
	if !module.IsPseudoVersion(stamp) {
		return b
	}
	base, baseErr := module.PseudoVersionBase(stamp)
	hash, hashErr := module.PseudoVersionRev(stamp)
	if baseErr == nil && hashErr == nil {
		b.tag, b.commit = base, hash[:min(len(hash), 7)]
	}
	return b
}

func (b build) full() string {
	if b.stamp == "" {
		return Unknown
	}
	s := b.stamp
	if b.tag != "" && b.commit != "" {
		s = b.tag + "+" + b.commit
	}
	if b.dirty {
		s += dirtyMark
	}
	return s
}

func (b build) short() string {
	s, more := b.tag, b.dirty || b.commit != ""
	if s == "" {
		s, more = b.commit, b.dirty
	}
	if more {
		s += "+"
	}
	return s
}

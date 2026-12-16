package version

import (
	"runtime/debug"
	"testing"
)

func TestVersion(t *testing.T) {
	stamped := func(v string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: v}}
	}
	for _, c := range []struct {
		info  *debug.BuildInfo
		ok    bool
		want  string
		short string
	}{
		// A build from a tag says the tag.
		{stamped("v1.2.3"), true, "v1.2.3", "v1.2.3"},
		{stamped("v1.2.3+dirty"), true, "v1.2.3+dirty", "v1.2.3+"},
		// A build between tags says the commit, and whether the checkout
		// had changes.
		{stamped("v0.0.0-20261215191119-f9ef11945644"), true, "v0.0.0-20261215191119-f9ef11945644", "f9ef119"},
		{stamped("v0.0.0-20261215191119-f9ef11945644+dirty"), true, "v0.0.0-20261215191119-f9ef11945644+dirty", "f9ef119+"},
		{stamped("v1.2.4-0.20261215191119-f9ef11945644"), true, "v1.2.4-0.20261215191119-f9ef11945644", "f9ef119"},
		// A build without a version, such as a test's, says so, and shows
		// nothing where room is short.
		{stamped("(devel)"), true, Unknown, ""},
		{stamped(""), true, Unknown, ""},
		{nil, false, Unknown, ""},
	} {
		got := of(c.info, c.ok)
		if got != c.want || short(got) != c.short {
			t.Errorf("%+v: %q, short %q, want %q and %q", c.info, got, short(got), c.want, c.short)
		}
	}
	// The build that runs this test has some answer, and its short form
	// follows from it.
	if String() == "" || Short() != short(String()) {
		t.Errorf("this build: %q, short %q", String(), Short())
	}
}

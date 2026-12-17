package version

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/testkit"
)

func stamped(v string) *debug.BuildInfo {
	return &debug.BuildInfo{Main: debug.Module{Version: v}}
}

func TestVersion(t *testing.T) {
	for _, c := range []struct {
		info  *debug.BuildInfo
		ok    bool
		want  string
		short string
	}{
		// A build from a tag says the tag.
		{stamped("v1.2.3"), true, "v1.2.3", "v1.2.3"},
		{stamped("v1.2.3+dirty"), true, "v1.2.3+dirty", "v1.2.3+"},
		{stamped("v1.2.0-rc.1"), true, "v1.2.0-rc.1", "v1.2.0-rc.1"},
		// A build after a tag says the tag and the commit. Go counts the
		// tag's last number up.
		{stamped("v1.0.1-0.20261215191119-f9ef11945644"), true, "v1.0.0+f9ef119", "v1.0.0+"},
		{stamped("v1.0.1-0.20261215191119-f9ef11945644+dirty"), true, "v1.0.0+f9ef119+dirty", "v1.0.0+"},
		{stamped("v1.0.10-0.20261215191119-f9ef11945644"), true, "v1.0.9+f9ef119", "v1.0.9+"},
		{stamped("v0.1.1-0.20261215191119-f9ef11945644"), true, "v0.1.0+f9ef119", "v0.1.0+"},
		// After a pre-release it keeps the tag as it is.
		{stamped("v1.2.0-rc.1.0.20261215191119-f9ef11945644"), true, "v1.2.0-rc.1+f9ef119", "v1.2.0-rc.1+"},
		{stamped("v1.2.0-rc.1.0.20261215191119-f9ef11945644+dirty"), true, "v1.2.0-rc.1+f9ef119+dirty", "v1.2.0-rc.1+"},
		// A build with no tag behind it says the commit.
		{stamped("v0.0.0-20261215191119-f9ef11945644"), true, "v0.0.0-20261215191119-f9ef11945644", "f9ef119"},
		{stamped("v0.0.0-20261215191119-f9ef11945644+dirty"), true, "v0.0.0-20261215191119-f9ef11945644+dirty", "f9ef119+"},
		// One that looks made up and has no tag before it stays as it is.
		{stamped("v1.0.0-0.20261215191119-f9ef11945644"), true, "v1.0.0-0.20261215191119-f9ef11945644", "v1.0.0-0.20261215191119-f9ef11945644"},
		// A build without a version, such as a test's, says so, and shows
		// nothing where room is short.
		{stamped("(devel)"), true, Unknown, ""},
		{stamped(""), true, Unknown, ""},
		{nil, false, Unknown, ""},
	} {
		b := read(c.info, c.ok)
		if b.full() != c.want || b.short() != c.short {
			t.Errorf("%+v: %q, short %q, want %q and %q", c.info, b.full(), b.short(), c.want, c.short)
		}
	}
	// The build that runs this test has some answer.
	if String() == "" || Short() == Unknown {
		t.Errorf("this build: %q, short %q", String(), Short())
	}
}

// TestStamp builds a program from a repo with tags, to see that Go stamps
// what the package reads.
func TestStamp(t *testing.T) {
	dir := testkit.Repo(t)
	program := "package main\n\nimport \"runtime/debug\"\n\nfunc main() {\n\tinfo, _ := debug.ReadBuildInfo()\n\tprint(info.Main.Version)\n}\n"
	testkit.Write(t, filepath.Join(dir, "go.mod"), "module example.com/stamp\n\ngo 1.27\n")
	testkit.Write(t, filepath.Join(dir, "main.go"), program)
	commit := func() string {
		testkit.Git(t, dir, "add", "-A")
		testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "more")
		return testkit.Git(t, dir, "rev-parse", "HEAD")[:7]
	}
	check := func(want, short string) {
		t.Helper()
		bin := filepath.Join(t.TempDir(), "stamp")
		cmd := exec.Command("go", "build", "-buildvcs=true", "-o", bin)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build: %v: %s", err, out)
		}
		out, err := exec.Command(bin).CombinedOutput()
		if err != nil {
			t.Fatal(err)
		}
		b := read(stamped(string(out)), true)
		if got := b.full(); b.short() != short || got != want && (want != "" || !strings.HasPrefix(got, "v0.0.0-")) {
			t.Errorf("Go stamped %s: %q, short %q, want %q and %q", out, got, b.short(), want, short)
		}
	}

	hash := commit()
	check("", hash)
	testkit.Git(t, dir, "tag", "v1.0.0-rc.1")
	check("v1.0.0-rc.1", "v1.0.0-rc.1")
	hash = commit()
	check("v1.0.0-rc.1+"+hash, "v1.0.0-rc.1+")
	testkit.Git(t, dir, "tag", "v1.0.0")
	check("v1.0.0", "v1.0.0")
	testkit.Write(t, filepath.Join(dir, "main.go"), program+"\n")
	check("v1.0.0+dirty", "v1.0.0+")
	hash = commit()
	check("v1.0.0+"+hash, "v1.0.0+")
	testkit.Write(t, filepath.Join(dir, "main.go"), program)
	check("v1.0.0+"+hash+"+dirty", "v1.0.0+")
}

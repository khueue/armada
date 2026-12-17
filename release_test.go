package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/testkit"
)

// TestRelease runs "make release" in a repo of its own, whose origin is a
// folder, with a stand-in for go test.
func TestRelease(t *testing.T) {
	makefile, err := filepath.Abs("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	// "make test" hands its own flags down to a make that a test runs.
	for _, name := range []string{"MAKEFLAGS", "MFLAGS", "MAKELEVEL", "v"} {
		t.Setenv(name, "")
	}
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")

	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	origin := testkit.Git(t, dir, "remote", "get-url", "origin")
	tests := "true"
	release := func(args ...string) (string, error) {
		cmd := exec.Command("make", append([]string{"-f", makefile, "release", "GOTEST=" + tests}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	refuses := func(why string, args ...string) {
		t.Helper()
		before := testkit.Git(t, dir, "tag") + "/" + testkit.Git(t, origin, "tag")
		if out, err := release(args...); err == nil || !strings.Contains(out, "No release: "+why) {
			t.Errorf("release %v: %v, %s, want %q", args, err, out, why)
		}
		if after := testkit.Git(t, dir, "tag") + "/" + testkit.Git(t, origin, "tag"); after != before {
			t.Errorf("release %v: the tags went from %q to %q", args, before, after)
		}
	}

	// Only vX.Y.Z is a version.
	refuses("give the version")
	for _, v := range []string{"1.0.0", "v1.0", "v1.0.0-rc.1", "v01.0.0", "v1.0.0 v1.0.1", "v1.0.0;true"} {
		refuses("give the version", "v="+v)
	}
	// From v2 on, Go takes a tag only when the module's path says so.
	gomod := filepath.Join(dir, "go.mod")
	testkit.Write(t, gomod, "module example.com/a\n\ngo 1.27\n")
	refuses("the module's path in go.mod must end in /v2 first", "v=v2.0.0")
	refuses("the module's path in go.mod must end in /v10 first", "v=v10.0.0")
	testkit.Write(t, gomod, "module example.com/a/v2\n\ngo 1.27\n")
	refuses("the module's path in go.mod must end in /v3 first", "v=v3.0.0")
	refuses("the checkout has changes", "v=v2.0.0")
	if err := os.Remove(gomod); err != nil {
		t.Fatal(err)
	}
	// Only a clean main that origin has too is released.
	testkit.Git(t, dir, "switch", "-q", "-c", "other")
	refuses("the checkout is not on main", "v=v1.0.0")
	testkit.Git(t, dir, "switch", "-q", "main")
	testkit.Write(t, filepath.Join(dir, "new.txt"), "new")
	refuses("the checkout has changes", "v=v1.0.0")
	testkit.Git(t, dir, "add", "-A")
	testkit.Git(t, dir, "commit", "-q", "-m", "second")
	refuses("main is not the same", "v=v1.0.0")
	testkit.Git(t, dir, "push", "-q", "origin", "main")
	// Failing tests stop it.
	tests = "false"
	refuses("the tests failed", "v=v1.0.0")
	tests = "true"
	// A push that origin turns down leaves no tag behind.
	hook := filepath.Join(origin, "hooks", "pre-receive")
	testkit.Write(t, hook, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	refuses("could not push the tag", "v=v1.0.0")
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	// A dry run tags nothing.
	if out, err := release("-n", "v=v1.0.0"); err != nil || testkit.Git(t, dir, "tag") != "" {
		t.Errorf("a dry run: %v, %s", err, out)
	}

	if out, err := release("v=v1.0.0"); err != nil || !strings.Contains(out, "Released v1.0.0") {
		t.Fatalf("release: %v, %s", err, out)
	}
	head := testkit.Git(t, dir, "rev-parse", "HEAD")
	for _, repo := range []string{dir, origin} {
		if got := testkit.Git(t, repo, "rev-parse", "v1.0.0^{commit}"); got != head {
			t.Errorf("v1.0.0 in %s is %s, want %s", repo, got, head)
		}
	}
	// A tag is made once, also when only origin has it.
	refuses("the tag v1.0.0 exists\n", "v=v1.0.0")
	testkit.Git(t, dir, "tag", "-d", "v1.0.0")
	refuses("the tag v1.0.0 exists on origin", "v=v1.0.0")
	// Versions only go up from the highest one, be it on origin alone, as
	// here, or in the checkout alone. They are compared as numbers, and a tag
	// that is no version does not count.
	refuses("v0.9.0 is lower than v1.0.0,", "v=v0.9.0")
	for _, tag := range []string{"v1.9.0", "v1.10.0-rc.1", "v9", "other-v9.0.0"} {
		testkit.Git(t, dir, "tag", tag)
	}
	refuses("v1.9.1 is lower than v1.10.0-rc.1,", "v=v1.9.1")
	// A pre-release comes before its version.
	if out, err := release("v=v1.10.0"); err != nil || !strings.Contains(out, "Released v1.10.0") {
		t.Errorf("release after a pre-release: %v, %s", err, out)
	}
}

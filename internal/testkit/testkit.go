// Package testkit holds what the tests of several packages need: git repos
// to work in, and files written and read in one call.
package testkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Git runs git in dir and returns what it printed.
func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

// Repo makes a git repo with one commit on main and returns its folder.
func Repo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	Git(t, dir, "init", "-q", "-b", "main")
	Git(t, dir, "commit", "-q", "--allow-empty", "-m", "first")
	return dir
}

// Remote gives the repo an empty remote, origin, and pushes the branches to
// it.
func Remote(t *testing.T, dir string, branches ...string) {
	t.Helper()
	remote := t.TempDir()
	Git(t, remote, "init", "-q", "--bare")
	Git(t, dir, "remote", "add", "origin", remote)
	for _, branch := range branches {
		Git(t, dir, "push", "-q", "origin", branch)
	}
}

// Write writes a file, and the folders it is in.
func Write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Read returns what a file holds.
func Read(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Exists says whether there is a file or a folder by the name.
func Exists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

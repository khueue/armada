// Package fake keeps tests away from the real tools Armada calls.
package fake

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Shadow puts the stand-ins of the named tools first on PATH for the whole
// test binary, so that a test that installs nothing never reaches a real
// one. Until a test installs a stand-in it fails every call. Call it in
// TestMain, after each stand-in's RunIfInvoked, and what it returns when
// the tests are done.
func Shadow(tools ...string) (remove func()) {
	dir, err := os.MkdirTemp("", "armada-fake")
	if err == nil {
		var self string
		self, err = os.Executable()
		for _, tool := range tools {
			if err == nil {
				err = os.Symlink(self, filepath.Join(dir, tool))
			}
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake tools:", err)
		os.Exit(99)
	}
	os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	// Under the race detector a Go program sleeps a second before it exits,
	// and the stand-in is the test binary: every call would take it.
	os.Setenv("GORACE", "atexit_sleep_ms=0")
	return func() { os.RemoveAll(dir) }
}

// Put puts the stand-in of the tool first on PATH for the test, and returns
// the folder it is in.
func Put(t *testing.T, tool string) string {
	t.Helper()
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(dir, tool)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	// Under the race detector a Go program sleeps a second before it exits,
	// and the stand-in is the test binary: every call would take it.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	return dir
}

// Log appends a call's line to the file. A stand-in calls it.
func Log(file, line string) error {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintln(f, line)
	return err
}

// Calls returns what gives back the lines in the file, and forgets them.
func Calls(t *testing.T, file string) func() string {
	return func() string {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		os.Remove(file)
		return string(data)
	}
}

// Answer makes what a stand-in prints: it writes the text to a file and
// names the file in the environment variable. An empty text makes the
// stand-in fail, as the file is not there.
func Answer(t *testing.T, env, text string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "answer")
	if text != "" {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(env, file)
}

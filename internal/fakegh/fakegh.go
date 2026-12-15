// Package fakegh lets tests run Armada against a stand-in for the gh CLI.
// The stand-in is the test binary itself, put on PATH under the name "gh".
package fakegh

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const answerEnv = "FAKE_GH_ANSWER"

// RunIfInvoked turns the process into the fake gh when it was started under
// that name. Call it first thing in TestMain.
func RunIfInvoked() {
	if filepath.Base(os.Args[0]) != "gh" {
		return
	}
	answer := os.Getenv(answerEnv)
	if answer == "" {
		fmt.Fprintln(os.Stderr, "fake gh: not logged in")
		os.Exit(1)
	}
	fmt.Println(answer)
	os.Exit(0)
}

// Install puts the fake on PATH for the test, answering every call with the
// given JSON. An empty answer makes it fail.
func Install(t *testing.T, answerJSON string) {
	t.Helper()
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(dir, "gh")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	// Under the race detector a Go program sleeps a second before it exits,
	// and the fake is the test binary: every call would take that second.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	t.Setenv(answerEnv, answerJSON)
}

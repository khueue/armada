// Package fake keeps tests away from the real tools Armada calls.
package fake

import (
	"fmt"
	"os"
	"path/filepath"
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

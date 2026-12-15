// Package fakerex lets tests run Armada against a stand-in for the rex CLI.
// The stand-in is the test binary itself, put on PATH under the name "rex".
package fakerex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LostEnv, when set, makes the fake not know which session it is in, as in
// a Claude Code background session.
const LostEnv = "FAKE_REX_LOST"

const (
	logEnv     = "FAKE_REX_LOG"     // file that calls are appended to
	windowsEnv = "FAKE_REX_WINDOWS" // file printed by "window ls"
)

// RunIfInvoked turns the process into the fake rex when it was started under
// that name. Call it first thing in TestMain.
func RunIfInvoked() {
	if filepath.Base(os.Args[0]) != "rex" {
		return
	}
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	// Armada never starts a Rex server: every call carries the flag.
	if len(args) < 2 || args[0] != "--autostart=false" {
		fmt.Fprintln(os.Stderr, "fake rex: want --autostart=false and a command, got", args)
		return 98
	}
	args = args[1:]
	line := strings.Join(args, " ")
	f, err := os.OpenFile(os.Getenv(logEnv), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake rex:", err)
		return 99
	}
	fmt.Fprintln(f, line)
	f.Close()

	switch {
	case line == "window ls --json" && os.Getenv(LostEnv) != "":
		fmt.Fprintln(os.Stderr, "Error: rex window ls --json requires one session. Pass -s SESSION")
		return 1
	case line == "ls --json":
		fmt.Println(`{"sessions":[{"session_id":"session:s1"}]}`)
	case strings.HasPrefix(line, "window ls"):
		data, err := os.ReadFile(os.Getenv(windowsEnv))
		if err != nil {
			fmt.Fprintln(os.Stderr, "fake rex: boom")
			return 3
		}
		os.Stdout.Write(data)
	case args[0] == "split":
		fmt.Println(`{"block_ids":["block:` + label(args) + `"]}`)
	}
	return 0
}

// label returns the value of --label: the fake names a new pane after it.
func label(args []string) string {
	for i, a := range args {
		if a == "--label" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// Shadow puts the fake first on PATH for the whole test binary, so that a
// test that installs nothing never reaches a real rex: Armada looks for one
// on PATH by itself. Until a test calls Install the fake fails every call.
// Call it in TestMain, and what it returns when the tests are done.
func Shadow() (remove func()) {
	dir, err := os.MkdirTemp("", "fakerex")
	if err == nil {
		var self string
		if self, err = os.Executable(); err == nil {
			err = os.Symlink(self, filepath.Join(dir, "rex"))
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake rex:", err)
		os.Exit(99)
	}
	os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	os.Setenv("GORACE", "atexit_sleep_ms=0") // see Install
	return func() { os.RemoveAll(dir) }
}

// Install puts the fake on PATH for the test and makes Armada believe it
// runs in Rex. It returns the file that calls are logged to.
func Install(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(dir, "rex")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	// Under the race detector a Go program sleeps a second before it exits,
	// and the fake is the test binary: every call would take that second.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	t.Setenv("REX_BLOCK", "block:test")
	log := filepath.Join(dir, "log")
	t.Setenv(logEnv, log)
	SetWindows(t, `{"windows":[]}`)
	return log
}

// SetWindows sets what "rex window ls --json" prints. Empty makes it fail.
func SetWindows(t *testing.T, windowsJSON string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "windows.json")
	if windowsJSON != "" {
		if err := os.WriteFile(file, []byte(windowsJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(windowsEnv, file)
}

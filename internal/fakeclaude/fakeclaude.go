// Package fakeclaude lets tests run Armada against a stand-in for the claude
// CLI. The stand-in is the test binary itself, put on PATH under the name
// "claude": it answers "agents" with the content of a file.
package fakeclaude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AgentsEnv names the file printed by "claude agents". Unset, the fake
// fails every call.
const AgentsEnv = "FAKE_CLAUDE_AGENTS"

// IDEnv is the short id "claude --bg" answers with. Unset, "--bg" fails.
const IDEnv = "FAKE_CLAUDE_ID"

// LogEnv names a file that calls are appended to, one per line.
const LogEnv = "FAKE_CLAUDE_LOG"

// FailEnv names a subcommand that fails, such as "stop" or "rm".
const FailEnv = "FAKE_CLAUDE_FAIL"

// EditEnv names a file that every call appends a line to, as a session
// that edits a role does.
const EditEnv = "FAKE_CLAUDE_EDIT"

// RunIfInvoked turns the process into the fake claude when it was started
// under that name. Call it first thing in TestMain.
func RunIfInvoked() {
	if filepath.Base(os.Args[0]) != "claude" {
		return
	}
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if os.Getenv(AgentsEnv) == "" {
		fmt.Fprintln(os.Stderr, "fake claude: not installed by the test")
		return 99
	}
	if path := os.Getenv(LogEnv); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			fmt.Fprintln(os.Stderr, "fake claude:", err)
			return 99
		}
		fmt.Fprintln(f, strings.Join(args, " "))
		f.Close()
	}
	if path := os.Getenv(EditEnv); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			fmt.Fprintln(os.Stderr, "fake claude:", err)
			return 99
		}
		fmt.Fprintln(f, "One more line.")
		f.Close()
	}
	if len(args) == 0 {
		return 0
	}
	if args[0] == os.Getenv(FailEnv) {
		fmt.Fprintln(os.Stderr, "fake claude:", args[0], "failed")
		return 1
	}
	switch args[0] {
	case "agents":
		data, err := os.ReadFile(os.Getenv(AgentsEnv))
		if err != nil {
			fmt.Fprintln(os.Stderr, "fake claude:", err)
			return 3
		}
		os.Stdout.Write(data)
	case "--bg":
		id := os.Getenv(IDEnv)
		if id == "" {
			fmt.Fprintln(os.Stderr, "Workspace not trusted.")
			return 1
		}
		fmt.Printf("backgrounded · %s · a name\n", id)
	}
	return 0
}

// Install puts the fake on PATH for the test, answering "agents" with the
// given JSON. An empty answer makes "agents" fail.
func Install(t *testing.T, agentsJSON string) {
	t.Helper()
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(dir, "claude")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	// Under the race detector a Go program sleeps a second before it exits,
	// and the fake is the test binary: every call would take that second.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	// Claude Code's records of its sessions are looked for here, and not
	// in the folder of whoever runs the tests.
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	if agentsJSON == "" {
		t.Setenv(AgentsEnv, filepath.Join(dir, "missing"))
		return
	}
	file := filepath.Join(dir, "agents.json")
	if err := os.WriteFile(file, []byte(agentsJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(AgentsEnv, file)
}

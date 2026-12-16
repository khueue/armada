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

	"github.com/khueue/armada/internal/fake"
)

const (
	// agentsEnv names the file printed by "claude agents". Unset, the fake
	// fails every call.
	agentsEnv = "FAKE_CLAUDE_AGENTS"
	logEnv    = "FAKE_CLAUDE_LOG" // file that calls are appended to
)

// IDEnv is the short id "claude --bg" answers with. Unset, "--bg" fails.
const IDEnv = "FAKE_CLAUDE_ID"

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
	if os.Getenv(agentsEnv) == "" {
		fmt.Fprintln(os.Stderr, "fake claude: not installed by the test")
		return 99
	}
	if err := fake.Log(os.Getenv(logEnv), strings.Join(args, " ")); err != nil {
		fmt.Fprintln(os.Stderr, "fake claude:", err)
		return 99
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
		data, err := os.ReadFile(os.Getenv(agentsEnv))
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

// Install puts the fake on PATH for the test, with no sessions, and returns
// what gives back the calls it got since the last time, one per line.
func Install(t *testing.T) (calls func() string) {
	t.Helper()
	dir := fake.Put(t, "claude")
	// Claude Code's records of its sessions are looked for here, and not
	// in the folder of whoever runs the tests.
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	log := filepath.Join(dir, "log")
	t.Setenv(logEnv, log)
	SetSessions(t)
	return fake.Calls(t, log)
}

// What a session can look like, for SetSessions.
const (
	Done    = `"status":"idle","state":"done"`
	Busy    = `"status":"busy","state":"working"`
	Asking  = `"status":"idle","state":"blocked"`
	Waiting = `"status":"waiting","waitingFor":"permission prompt","state":"blocked"`
	Stopped = `"status":null,"state":"stopped"`
)

// SetSessions sets the sessions "claude agents" lists, each written as its
// short id, a space and what it looks like. The whole id of a session is
// the short one with "-full" after it.
func SetSessions(t *testing.T, sessions ...string) {
	t.Helper()
	entries := []string{}
	for _, s := range sessions {
		id, rest, _ := strings.Cut(s, " ")
		entries = append(entries, `{"id":"`+id+`","sessionId":"`+id+`-full",`+rest+`}`)
	}
	SetAgents(t, "["+strings.Join(entries, ",")+"]")
}

// SetAgents sets what "claude agents" prints. Empty makes it fail.
func SetAgents(t *testing.T, agentsJSON string) {
	t.Helper()
	fake.Answer(t, agentsEnv, agentsJSON)
}

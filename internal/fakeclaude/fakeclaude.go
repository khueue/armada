// Package fakeclaude lets tests run Armada against a stand-in for the claude
// CLI. The stand-in is the test binary itself, put on PATH under the name
// "claude": it answers "agents" with the content of a file.
package fakeclaude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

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

// KnockEnv says how a prompt handed to a session that runs goes. Unset, it
// is sent, and the fake then shows the session until its terminal hangs
// up. "refused" ends the fake without sending it, and "silent" shows the
// session and never says that it was sent. "other build" ends the fake as
// Claude Code does for a session that runs another build of it, until "claude
// respawn" has been called for the session, and "other build still" also
// after that.
const KnockEnv = "FAKE_CLAUDE_KNOCK"

// AwayEnv is how many times "claude agents" lists a session without a process
// after "claude respawn" was called for it, before it lists it as it was. Unset,
// it is back at once.
const AwayEnv = "FAKE_CLAUDE_AWAY"

// EditEnv names a file that every call appends a line to, as a session
// that edits a role does.
const EditEnv = "FAKE_CLAUDE_EDIT"

// holdEnv names a subcommand whose first call waits, see Hold.
const holdEnv = "FAKE_CLAUDE_HOLD"

// Hold has the first call of the subcommand, such as "rm", wait in the middle
// of what the command that calls it does. held returns when it has come to
// that, and release lets it go on.
func Hold(t *testing.T, subcommand string) (held, release func()) {
	t.Helper()
	t.Setenv(holdEnv, subcommand)
	at := os.Getenv(logEnv) + ".held"
	return func() {
			t.Helper()
			for range 1000 {
				if _, err := os.Stat(at); err == nil {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			t.Fatalf("claude %s was not called", subcommand)
		}, func() {
			t.Helper()
			if err := os.WriteFile(at+".go", nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
}

// hold waits until release, in the first call only.
func hold() {
	at := os.Getenv(logEnv) + ".held"
	file, err := os.OpenFile(at, os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return
	}
	file.Close()
	for range 1000 {
		if _, err := os.Stat(at + ".go"); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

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
	if args[0] == os.Getenv(holdEnv) {
		hold()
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
		if away, _ := strconv.Atoi(os.Getenv(AwayEnv)); away > 0 {
			if data, err = without(data, away); err != nil {
				fmt.Fprintln(os.Stderr, "fake claude:", err)
				return 3
			}
		}
		os.Stdout.Write(data)
	case "--bg":
		id := os.Getenv(IDEnv)
		if id == "" {
			fmt.Fprintln(os.Stderr, "Workspace not trusted.")
			return 1
		}
		fmt.Printf("backgrounded · %s · a name\n", id)
	case "--resume":
		return knock(args[1])
	case "respawn":
		if err := os.WriteFile(respawned(args[1]), nil, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "fake claude:", err)
			return 99
		}
	}
	return 0
}

// respawned is the file that says that the session has been respawned, by its
// short id.
func respawned(id string) string {
	return os.Getenv(logEnv) + ".respawned-" + id
}

// without is the list with no process for the sessions that were respawned and
// have been listed fewer than away times since. The file that says that one was
// respawned has a line for each time.
func without(agents []byte, away int) ([]byte, error) {
	var list []map[string]any
	if err := json.Unmarshal(agents, &list); err != nil {
		return nil, err
	}
	for _, session := range list {
		file := respawned(fmt.Sprint(session["id"]))
		listed, err := os.ReadFile(file)
		if err != nil || strings.Count(string(listed), "\n") >= away {
			continue
		}
		if err := fake.Log(file, "listed"); err != nil {
			return nil, err
		}
		delete(session, "status")
	}
	return json.Marshal(list)
}

// knock is "claude --resume <session id> <prompt>" for a session that runs.
func knock(sessionID string) int {
	// Without a terminal Claude Code refuses.
	if info, err := os.Stdout.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		fmt.Fprintln(os.Stderr, "That session is running in the background")
		return 1
	}
	id, _, _ := strings.Cut(sessionID, "-")
	how := os.Getenv(KnockEnv)
	if _, err := os.Stat(respawned(id)); err == nil && how == "other build" {
		how = ""
	}
	switch how {
	case "other build", "other build still":
		fmt.Printf("Your prompt was not sent to it: it runs a\x1b[1Cdifferent Claude\r\nCode build. Run `claude attach %s` to open it, or `claude stop %s` first to resume it here.\r\n", id, id)
		return 1
	case "refused":
		fmt.Println("No conversation found")
		return 1
	case "silent":
		fmt.Println("Attached")
	default:
		// A screen moves the cursor where a line has spaces, and has colours.
		fmt.Print("\x1b[1mSent your\x1b[1Cprompt\x1b[0m to the background session\r\n")
	}
	time.Sleep(time.Minute) // until the terminal hangs up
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
	// Ended is a session without a process that Claude Code still lists.
	Ended = `"state":"done"`
)

// SetSessions sets the sessions "claude agents" lists, each written as its
// short id, a space and what it looks like. The whole id of a session is
// the short one with "-full" after it.
func SetSessions(t *testing.T, sessions ...string) {
	t.Helper()
	SetAgents(t, list(sessions))
}

// ChangeSessions is SetSessions while a command runs: the next time it asks
// it sees these.
func ChangeSessions(t *testing.T, sessions ...string) {
	file := os.Getenv(agentsEnv)
	err := os.WriteFile(file+".new", []byte(list(sessions)), 0o644)
	if err == nil {
		err = os.Rename(file+".new", file)
	}
	if err != nil {
		t.Error(err)
	}
}

// list is what "claude agents" prints for the sessions.
func list(sessions []string) string {
	entries := []string{}
	for _, s := range sessions {
		id, rest, _ := strings.Cut(s, " ")
		entries = append(entries, `{"id":"`+id+`","sessionId":"`+id+`-full",`+rest+`}`)
	}
	return "[" + strings.Join(entries, ",") + "]"
}

// SetAgents sets what "claude agents" prints. Empty makes it fail.
func SetAgents(t *testing.T, agentsJSON string) {
	t.Helper()
	fake.Answer(t, agentsEnv, agentsJSON)
}

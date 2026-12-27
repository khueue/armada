// Package fakerex lets tests run Armada against a stand-in for the rex CLI.
// The stand-in is the test binary itself, put on PATH under the name "rex".
package fakerex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fake"
)

// HangEnv, when set, makes the fake never answer "window ls", as a Rex that
// hangs.
const HangEnv = "FAKE_REX_HANG"

const (
	logEnv     = "FAKE_REX_LOG"     // file that calls are appended to
	splitEnv   = "FAKE_REX_SPLIT"   // file with the panes that were added
	windowsEnv = "FAKE_REX_WINDOWS" // file printed by "window ls" for the first session
	otherEnv   = "FAKE_REX_OTHER"   // the same for the second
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
	if err := fake.Log(os.Getenv(logEnv), line); err != nil {
		fmt.Fprintln(os.Stderr, "fake rex:", err)
		return 99
	}

	if strings.HasPrefix(line, "window ls") && os.Getenv(HangEnv) != "" {
		time.Sleep(time.Minute)
	}
	if line == "ls --json" {
		fmt.Println(`{"sessions":[{"session_id":"session:s1","label":"one"},{"session_id":"session:s2","label":"two"}]}`)
		return 0
	}
	var sessions []session
	for _, s := range []session{{id: "session:s1", label: "one", env: windowsEnv}, {id: "session:s2", label: "two", env: otherEnv}} {
		data, err := os.ReadFile(os.Getenv(s.env))
		if err != nil {
			fmt.Fprintln(os.Stderr, "fake rex: boom")
			return 1
		}
		s.windows = string(data)
		sessions = append(sessions, s)
	}
	target := flag(args, "-s")
	in := find(sessions, target)
	switch {
	case target != "" && in == nil:
		fmt.Fprintf(os.Stderr, "Error: session target %q not found\n", target)
		return 3
	case target == "":
		// The session is that of the pane rex is run in, if that is alive.
		in = find(sessions, os.Getenv("REX_BLOCK"))
	}

	switch {
	case strings.HasPrefix(line, "window ls"):
		if in == nil {
			fmt.Fprintf(os.Stderr, "Error: rex %s requires one session. Pass -s SESSION\n", line)
			return 2
		}
		fmt.Print(in.windows)
		return 0
	case args[0] == "split":
		return act(in, sessions, flag(args, "-b"), func(s *session) error {
			block := "block:" + flag(args, "--label")
			fmt.Println(`{"block_ids":["` + block + `"]}`)
			return fake.Log(os.Getenv(splitEnv), s.id+" "+block)
		})
	case args[0] == "focus":
		return act(in, sessions, args[len(args)-1], nil)
	case strings.HasPrefix(line, "block rename"):
		return act(in, sessions, args[len(args)-2], nil)
	case strings.HasPrefix(line, "block close"):
		return act(in, sessions, args[len(args)-1], nil)
	}
	fmt.Fprintln(os.Stderr, "fake rex: no such command:", line)
	return 98
}

// session is one of the two Rex sessions the fake has.
type session struct {
	id, label, env string
	windows        string // what "window ls --json" prints for it
}

// holds says whether the pane is in the session: in its tabs, or added by a
// split, which the tabs do not show.
func (s session) holds(pane string) bool {
	added, _ := os.ReadFile(os.Getenv(splitEnv))
	return strings.Contains(s.windows, `"block_id":"`+pane+`"`) ||
		strings.Contains("\n"+string(added), "\n"+s.id+" "+pane+"\n")
}

// find returns the session with the id or the label, or with the pane of
// that id, or nil.
func find(sessions []session, target string) *session {
	for i, s := range sessions {
		if target == s.id || target == s.label || target != "" && s.holds(target) {
			return &sessions[i]
		}
	}
	return nil
}

// act does something to a pane, which has to be in the session. Without a
// session any will do.
func act(in *session, sessions []session, pane string, do func(*session) error) int {
	if in == nil {
		in = find(sessions, pane)
	}
	if in == nil || !in.holds(pane) {
		fmt.Fprintln(os.Stderr, "Error: block target not found")
		return 3
	}
	if do != nil {
		if err := do(in); err != nil {
			fmt.Fprintln(os.Stderr, "fake rex:", err)
			return 99
		}
	}
	return 0
}

// flag returns the value of a flag of rex's own, or "".
func flag(args []string, name string) string {
	for i, a := range args {
		if a == "--" {
			break
		}
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// Install puts the fake on PATH for the test, with two sessions without
// tabs, and makes Armada believe it runs in Rex, in the pane "block:test". It
// returns what gives back the calls it got since the last time, one per line.
func Install(t *testing.T) (calls func() string) {
	t.Helper()
	dir := fake.Put(t, "rex")
	log := filepath.Join(dir, "log")
	t.Setenv("REX_BLOCK", "block:test")
	t.Setenv(logEnv, log)
	t.Setenv(splitEnv, filepath.Join(dir, "split"))
	SetTabs(t)
	SetOtherTabs(t)
	return fake.Calls(t, log)
}

// Tab is a tab for SetTabs, with the given panes, each written as id=label.
func Tab(id string, panes ...string) string {
	blocks := []string{}
	for _, p := range panes {
		id, label, _ := strings.Cut(p, "=")
		blocks = append(blocks, `{"block_id":"block:`+id+`","label":"`+label+`"}`)
	}
	return `{"window_id":"window:` + id + `","layers":[{"blocks":[` + strings.Join(blocks, ",") + `]}]}`
}

// SetTabs sets the tabs of the first session.
func SetTabs(t *testing.T, tabs ...string) {
	t.Helper()
	SetWindows(t, windows(tabs))
}

// SetOtherTabs sets the tabs of the second session.
func SetOtherTabs(t *testing.T, tabs ...string) {
	t.Helper()
	fake.Answer(t, otherEnv, windows(tabs))
}

func windows(tabs []string) string {
	return `{"windows":[` + strings.Join(tabs, ",") + `]}`
}

// SetWindows sets what "rex window ls --json" prints for the first session.
// Empty makes all of Rex but "rex ls" fail.
func SetWindows(t *testing.T, windowsJSON string) {
	t.Helper()
	fake.Answer(t, windowsEnv, windowsJSON)
}

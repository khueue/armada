// Package fakerex lets tests run Armada against a stand-in for the rex CLI.
// The stand-in is the test binary itself, put on PATH under the name "rex".
package fakerex

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fake"
)

// LostEnv, when set, makes the fake not know which session it is in, as in
// a Claude Code background session.
const LostEnv = "FAKE_REX_LOST"

// HangEnv, when set, makes the fake never answer "window ls", as a Rex that
// hangs.
const HangEnv = "FAKE_REX_HANG"

// StuckEnv, when set, makes the fake move no pane.
const StuckEnv = "FAKE_REX_STUCK"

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
	if err := fake.Log(os.Getenv(logEnv), line); err != nil {
		fmt.Fprintln(os.Stderr, "fake rex:", err)
		return 99
	}

	switch {
	case strings.HasPrefix(line, "window ls") && os.Getenv(HangEnv) != "":
		time.Sleep(time.Minute)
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
	case strings.Contains(line, " session.new_split "):
		var asked struct {
			Layout struct {
				Block struct{ Label string }
			}
		}
		if err := json.Unmarshal([]byte(args[len(args)-1]), &asked); err != nil {
			fmt.Fprintln(os.Stderr, "fake rex:", err)
			return 1
		}
		fmt.Println(`{"block_ids":["block:` + asked.Layout.Block.Label + `"]}`)
	case strings.Contains(line, " session.move_block ") && os.Getenv(StuckEnv) != "":
		fmt.Fprintln(os.Stderr, "Error: stuck")
		return 1
	case strings.Contains(line, " session.float_block "):
		fmt.Println(`{"layer_id":"layer:floated"}`)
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

// Install puts the fake on PATH for the test, with no tabs, and makes Armada
// believe it runs in Rex, in the pane "block:test". It returns what gives
// back the calls it got since the last time, one per line.
func Install(t *testing.T) (calls func() string) {
	t.Helper()
	log := filepath.Join(fake.Put(t, "rex"), "log")
	t.Setenv("REX_BLOCK", "block:test")
	t.Setenv(logEnv, log)
	SetTabs(t)
	return fake.Calls(t, log)
}

// Tab is a tab for SetTabs, with the given panes, each written as id=label,
// or as ~id=label for one that is hidden. Each pane has all that follow on its
// right, and the split around them is named after it: split:b holds b and what
// comes after it.
func Tab(id string, panes ...string) string {
	tiled, ids, layers := []string{}, []string{}, ""
	for _, p := range panes {
		p, hidden := strings.CutPrefix(p, "~")
		id, label, _ := strings.Cut(p, "=")
		block := `{"block_id":"block:` + id + `","label":"` + label + `"}`
		if hidden {
			layers += `,{"kind":"floating","state":"minimized","blocks":[` + block + `]}`
			continue
		}
		tiled = append(tiled, block)
		ids = append(ids, id)
	}
	layout := "{}"
	for i, id := range slices.Backward(ids) {
		pane := `{"block_id":"block:` + id + `"}`
		if i == len(ids)-1 {
			layout = pane
			continue
		}
		layout = `{"split":{"split_id":"split:` + id + `","direction":"horizontal","ratio":0.5,"before":` + pane + `,"after":` + layout + `}}`
	}
	return `{"window_id":"window:` + id + `","layers":[{"kind":"tiled","layout":` + layout + `,"blocks":[` + strings.Join(tiled, ",") + `]}` + layers + `]}`
}

// SetTabs sets the tabs "rex window ls --json" prints.
func SetTabs(t *testing.T, tabs ...string) {
	t.Helper()
	SetWindows(t, `{"session_id":"session:s1","windows":[`+strings.Join(tabs, ",")+`]}`)
}

// SetWindows sets what "rex window ls --json" prints. Empty makes it fail.
func SetWindows(t *testing.T, windowsJSON string) {
	t.Helper()
	fake.Answer(t, windowsEnv, windowsJSON)
}

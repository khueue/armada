package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/khueue/armada/internal/voyage"
)

// folders is a fleet with a line of each kind that c meets: the
// governor's, an open and a paused voyage's, and those of a quick and of an
// archived one, which have no worktree.
func folders() (Fleet, error) {
	agents := []voyage.AgentView{{Role: "admiral", State: voyage.Idle, SessionID: "a"}}
	return Fleet{
		Governor: &voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"},
		Voyages: []voyage.View{
			{ID: "o", Name: "o", State: voyage.Open, Active: time.Now(), Agents: agents, Worktree: "/repo/o"},
			{ID: "p", Name: "p", State: voyage.Paused, Active: time.Now(), Worktree: "/repo/p"},
			{ID: "q", Name: "q", State: voyage.Open, Active: time.Now(), Quick: true},
			{ID: "x", Name: "x", State: voyage.Archived},
		},
	}, nil
}

// goToGovernor selects the governor's line.
func goToGovernor(m *Model) {
	press(m, "h")
	for range 10 {
		press(m, "k")
	}
}

// refusals is what c says on a voyage without a worktree.
var refusals = map[string]string{
	"q": "✗ Error: voyage q has no worktree: its branch is in the main checkout, and the governor's line acts there",
	"x": "✗ Error: voyage x is archived, and its worktree is removed: Enter brings it back",
}

// c copies the path of the selected line's folder through the terminal, in
// Rex or not, and also while an action runs.
func TestCopyKey(t *testing.T) {
	m := NewModel("repo", folders, Actions{Pause: func(name string) (string, error) { return "paused", nil }})
	m.Root = "/repo"
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 60})
	// The clipboard's message has no name outside Bubble Tea: it is the
	// text itself.
	copies := func(where, want string) {
		t.Helper()
		cmd := press(m, "c")
		if cmd == nil {
			t.Fatalf("c on %s copies nothing: %s", where, shown(m))
		}
		if got := fmt.Sprint(cmd()); got != want {
			t.Errorf("c on %s copies %q, want %q", where, got, want)
		}
		if got := shown(m); !strings.Contains(got, "✓ Copied "+want) {
			t.Errorf("c on %s: %s", where, got)
		}
	}
	goTo(t, m, "o", "")
	copies("a voyage", "/repo/o")
	goTo(t, m, "o", "admiral")
	copies("an agent", "/repo/o")
	goTo(t, m, "p", "")
	copies("a paused voyage", "/repo/p")
	goToGovernor(m)
	copies("the governor", "/repo")
	for name, want := range refusals {
		goTo(t, m, name, "")
		if press(m, "c") != nil || !strings.Contains(shown(m), want) {
			t.Errorf("c on %s: %s", name, shown(m))
		}
	}
	goTo(t, m, "o", "")
	press(m, "p")
	press(m, "y")
	copies("a voyage being paused", "/repo/o")
	if got := shown(m); !strings.Contains(got, "\n Pausing o…\n ✓ Copied") {
		t.Errorf("c beside an action: %s", got)
	}
}

// On the heading of the archived voyages there is no path to copy. The list
// of keys says whose path it is.
func TestCopyKeyElsewhere(t *testing.T) {
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"}
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Governor: &governor, Voyages: closedViews(10)}, nil }, Actions{})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 300, Height: 60})
	press(m, "?")
	for range 10 {
		press(m, "j")
	}
	if !m.on(foldRow) || press(m, "c") != nil || m.said != "" {
		t.Errorf("c on the heading: %s", shown(m))
	}
	if got := shown(m); !strings.Contains(got, "c      copy the absolute path of the voyage's worktree") {
		t.Errorf("the keys: %s", got)
	}
	goToGovernor(m)
	if got := shown(m); !strings.Contains(got, "c      copy the absolute path of the main checkout") {
		t.Errorf("the governor's keys: %s", got)
	}
}

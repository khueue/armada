package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/khueue/armada/internal/voyage"
)

// folders is a fleet with a line of each kind that s and c meet: the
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

// refusals is what s and c say on a voyage without a worktree.
var refusals = map[string]string{
	"q": "✗ Error: voyage q has no worktree: its branch is in the main checkout, and the governor's line acts there",
	"x": "✗ Error: voyage x is archived, and its worktree is removed: Enter brings it back",
}

// s shows the shell of the selected line's folder: of the voyage, also from
// an agent's line and when it is paused, and of the main checkout on the
// governor's.
func TestShellKey(t *testing.T) {
	var shells []string
	var fail error
	m := NewModel("repo", folders, Actions{
		Shell: func(name string) error { shells = append(shells, fmt.Sprintf("%q", name)); return fail },
		Pause: func(name string) (string, error) { return "paused", nil },
	})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 60})
	goTo(t, m, "o", "")
	cmd := press(m, "s")
	if got := shown(m); !strings.Contains(got, "\n Opening a shell in o…") || press(m, "s") != nil {
		t.Errorf("s says nothing, or runs twice: %s", got)
	}
	m.Update(cmd())
	goTo(t, m, "o", "admiral")
	m.Update(press(m, "s")())
	goTo(t, m, "p", "")
	m.Update(press(m, "s")())
	goToGovernor(m)
	cmd = press(m, "s")
	if got := shown(m); !strings.Contains(got, "\n Opening a shell in the main checkout…") {
		t.Errorf("s on the governor: %s", got)
	}
	m.Update(cmd())
	if got := strings.Join(shells, " "); got != `"o" "o" "p" ""` {
		t.Errorf("shells: %s", got)
	}
	for name, want := range refusals {
		goTo(t, m, name, "")
		if press(m, "s") != nil || !strings.Contains(shown(m), want) {
			t.Errorf("s on %s: %s", name, shown(m))
		}
	}

	// It runs beside an action, and one that fails is said at once.
	goTo(t, m, "o", "")
	press(m, "p")
	pausing := press(m, "y")
	fail = errors.New("gone")
	m.Update(press(m, "s")())
	if got := shown(m); !strings.Contains(got, "\n Pausing o…\n ✗ Error: gone") {
		t.Errorf("a shell that fails beside an action: %s", got)
	}
	m.Update(pausing())
	if got := shown(m); !strings.Contains(got, "✓ paused") || strings.Contains(got, "gone") {
		t.Errorf("after the action: %s", got)
	}

	// Outside Rex it opens nothing.
	m = NewModel("repo", folders, Actions{})
	m.Update(m.refresh())
	if press(m, "s") != nil || !strings.Contains(shown(m), "✗ Error: a shell pane needs Rex") {
		t.Errorf("s outside Rex: %s", shown(m))
	}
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

// On the heading of the archived voyages there is no folder to go to. In
// verbose mode the keys say which folder they go to.
func TestFolderKeysElsewhere(t *testing.T) {
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"}
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Governor: &governor, Voyages: closedViews(10)}, nil },
		Actions{Shell: func(string) error { return nil }})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 300, Height: 60})
	press(m, "v")
	for range 10 {
		press(m, "j")
	}
	if !m.on(foldRow) || press(m, "s") != nil || press(m, "c") != nil || m.said != "" {
		t.Errorf("s or c on the heading: %s", shown(m))
	}
	if got := shown(m); !strings.Contains(got, "s      open a shell in the voyage's worktree") || !strings.Contains(got, "c      copy the absolute path of the voyage's worktree") {
		t.Errorf("the keys: %s", got)
	}
	goToGovernor(m)
	if got := shown(m); !strings.Contains(got, "s      open a shell in the main checkout") || !strings.Contains(got, "c      copy the absolute path of the main checkout") {
		t.Errorf("the governor's keys: %s", got)
	}
	m.act.Shell = nil
	if got := shown(m); !strings.Contains(got, "s      open a shell, in a pane: that needs Rex") {
		t.Errorf("the keys outside Rex: %s", got)
	}
}

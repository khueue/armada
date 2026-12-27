package ui

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/khueue/armada/internal/fleet"
)

// s opens the session on the settings, with news and without, and takes in what
// it left: what there is to say, the news that waits still, and the switches.
func TestSettings(t *testing.T) {
	var opened int
	var openErr, endedWith, leftErr error
	var left fleet.Settled
	m := NewModel("repo", func() (fleet.Fleet, error) { return fleet.Fleet{Voyages: sample()}, nil }, fleet.Actions{
		Settings: func() (fleet.Session, error) {
			opened++
			return fleet.Session{Run: exec.Command("true"), After: func(ended error) (fleet.Settled, error) {
				endedWith = ended
				return left, leftErr
			}}, openErr
		},
	})
	m.Update(m.Init()())
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 60})
	if got := shown(m); !strings.Contains(got, " · s settings · ? keys · ") {
		t.Errorf("the keys: %s", got)
	}

	// session presses s and ends the session with the error.
	session := func(ended error) {
		t.Helper()
		open := press(m, "s")
		if open == nil || !strings.Contains(shown(m), "Opening the settings…") {
			t.Fatalf("s: %s", shown(m))
		}
		// It is an action: another waits until it is over.
		if press(m, "s") != nil || press(m, "n") != nil {
			t.Error("an action starts while the settings open")
		}
		msg, ok := open().(sessionMsg)
		if !ok {
			t.Fatal("no session")
		}
		if _, run := m.Update(msg); run == nil {
			t.Error("the session does not take the terminal")
		}
		_, after := m.Update(endedMsg{msg.session, ended})
		if _, reload := m.Update(after()); reload == nil || m.busy != "" {
			t.Errorf("after the session: busy %q", m.busy)
		}
	}

	left = fleet.Settled{Said: "planner has no description.", News: "admiral.md waits.", Switches: fleet.Switches{Keys: true}}
	session(nil)
	if got := shown(m); endedWith != nil || !strings.Contains(got, "\n admiral.md waits.\n s goes through it with Claude") || !strings.Contains(got, "\n ✓ planner has no description.\n") ||
		!strings.Contains(got, "\n s      change the roles and settings with Claude, in this terminal") {
		t.Errorf("what the session left: %v, %s", endedWith, got)
	}
	// With nothing to say, nothing is said.
	left = fleet.Settled{}
	session(nil)
	if got := shown(m); m.said != "" || m.news != "" || !strings.Contains(got, "s settings") {
		t.Errorf("a session with nothing to say of it: %s", got)
	}
	// What went wrong stands over what there is to say.
	ended := errors.New("exit status 1")
	left, leftErr = fleet.Settled{Said: "Agents keep it.", News: "still"}, errors.New("claude: exit status 1")
	session(ended)
	if got := shown(m); endedWith != ended || !strings.Contains(got, "\n ✗ Error: claude: exit status 1\n   Agents keep it.\n") || !strings.Contains(got, "\n still\n") {
		t.Errorf("a session that failed: %v, %s", endedWith, got)
	}

	// One that cannot open is said, and the next can.
	openErr = errors.New("rex failed")
	m.Update(press(m, "s")())
	if got := shown(m); !strings.Contains(got, "Error: rex failed") || m.busy != "" || m.news != "still" {
		t.Errorf("a session that cannot open: %s", got)
	}

	// In Rex it waits for panes that are opening, as it closes them.
	m.act.Open = func(string, string) error { return nil }
	opened, m.aside = 0, "Opening one…"
	if press(m, "s") != nil || opened != 0 {
		t.Error("s while a pane opens")
	}
	m.aside = ""
	// Nor does a pane open while the settings do: not a voyage's or an
	// agent's, by Enter, nor the governor's or a new voyage's. Beside another
	// action Enter shows a voyage as before.
	openErr = nil
	open := press(m, "s")
	for _, key := range []string{"enter", "right", "enter", "left", "g", "n"} {
		if press(m, key) != nil || m.aside != "" {
			t.Errorf("%s while the settings open: %q", key, m.aside)
		}
	}
	msg := open().(sessionMsg)
	_, after := m.Update(endedMsg{msg.session, nil})
	m.Update(after())
	m.busy = "Pausing one…"
	if press(m, "enter") == nil || m.aside == "" {
		t.Error("enter beside another action, after the settings")
	}
	m.busy, m.aside = "", ""
	press(m, "?")
	if got := shown(m); !strings.Contains(got, "The panes beside the tree close first") {
		t.Errorf("s in Rex: %s", got)
	}
}

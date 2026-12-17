package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/khueue/armada/internal/voyage"
)

var now = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

func sample() []voyage.View {
	return []voyage.View{
		{ID: "solo", Name: "solo", Active: now, Stage: "plan", Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Waiting, SessionID: "s1"},
			{Role: "challenger", State: voyage.NotStarted},
		}},
		{ID: "group/one", Name: "group/one", PR: 12, Active: now.Add(-time.Hour), Stage: "review", Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Idle, SessionID: "s2"},
			{Role: "reviewer", State: voyage.Working, SessionID: "s3", Since: now.Add(-12 * time.Minute)},
		}},
		{ID: "group/two", Name: "group/two", Active: now.Add(-48 * time.Hour), Stage: "implement", Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Stopped, SessionID: "s4"},
		}},
	}
}

// closedViews returns n closed voyages, the first closed last, and an open
// one.
func closedViews(n int) []voyage.View {
	views := []voyage.View{{ID: "open", Name: "open", Active: now, Stage: "plan", Agents: []voyage.AgentView{
		{Role: "admiral", State: voyage.Idle, SessionID: "s"},
	}}}
	for i := range n {
		views = append(views, voyage.View{ID: fmt.Sprintf("c%02d", i), Name: fmt.Sprintf("c%02d", i), Stage: voyage.StageDone, Closed: true, Active: now.Add(-time.Duration(i) * time.Hour)})
	}
	return views
}

// drawn is the tree of the voyages, as the screen folds them.
func drawn(views []voyage.View, fold folding) string {
	var text strings.Builder
	for _, r := range layout(nil, views, now, fold) {
		text.WriteString(r.text + "\n")
	}
	return text.String()
}

func TestPlain(t *testing.T) {
	want := strings.Join([]string{
		"TODAY",
		"solo               plan  !",
		"└─ admiral       ! waiting for you",
		"",
		"group/one  PR #12  review",
		"├─ admiral       ○ idle",
		"└─ reviewer      ● working  12m",
		"",
		"OLDER",
		"group/two          implement",
		"└─ admiral       ■ stopped",
		"",
	}, "\n")
	if got := ansi.Strip(Plain(Fleet{Voyages: sample()}, now)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := Plain(Fleet{}, now); got != "No voyages.\n" {
		t.Errorf("got %q", got)
	}
}

func TestAge(t *testing.T) {
	for d, want := range map[time.Duration]string{
		5 * time.Second: "5s", 12 * time.Minute: "12m", 125 * time.Minute: "2h05m",
	} {
		if got := age(d); got != want {
			t.Errorf("%v: got %s, want %s", d, got, want)
		}
	}
}

// A voyage whose roles name no stage has none on its line.
func TestNoStage(t *testing.T) {
	views := []voyage.View{{ID: "bare", Name: "bare", Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Waiting, SessionID: "s"}}}}
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != "OLDER\nbare  !\n└─ admiral       ! waiting for you\n" {
		t.Errorf("got %q", got)
	}
}

func TestClosedVoyage(t *testing.T) {
	views := []voyage.View{{ID: "old", Name: "old", PR: 5, Stage: voyage.StageDone, Closed: true, Agents: []voyage.AgentView{
		{Role: "admiral", State: voyage.Stopped, SessionID: "s"},
	}}}
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != "CLOSED\nold  PR #5  done\n" {
		t.Errorf("got %q", got)
	}
	// Closed voyages come last, under their own heading, a line each with
	// nothing between them, the one closed last first. Whether they
	// changed today does not matter there.
	views[0].Active = now.Add(-72 * time.Hour)
	views = append(views,
		voyage.View{ID: "older", Name: "older", Stage: voyage.StageDone, Closed: true, Active: now},
		voyage.View{ID: "open", Name: "open", Stage: "review", Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Idle, SessionID: "a", Unread: 1},
			{Role: "implementor", State: voyage.NotStarted, Unread: 2},
			{Role: "challenger", State: voyage.NotStarted},
			{Role: "reviewer", State: voyage.Working, SessionID: "b", Since: now.Add(-time.Minute), Unread: 12},
		}})
	want := "OLDER\nopen          review\n├─ admiral       ○ idle  ✉ 1\n├─ implementor   ○ not started  ✉ 2\n└─ reviewer      ● working  1m  ✉ 12\n\nCLOSED\nolder         done\nold    PR #5  done\n"
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSections(t *testing.T) {
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{})
	m.Update(m.refresh())
	if name, _ := selection(m); name != "solo" {
		t.Fatalf("the first voyage is selected, not the heading: %s", name)
	}
	for range 5 {
		press(m, "j")
	}
	// Past the empty line and the "OLDER" heading.
	if name, role := selection(m); name != "group/two" || role != "" {
		t.Errorf("after five steps: %s %s", name, role)
	}
	press(m, "k")
	if name, role := selection(m); name != "group/one" || role != "reviewer" {
		t.Errorf("back up: %s %s", name, role)
	}
}

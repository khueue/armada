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
		{ID: "solo", Name: "solo", Active: now, Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Waiting, SessionID: "s1"},
			{Role: "mutineer", State: voyage.NotStarted},
		}},
		{ID: "group/one", Name: "group/one", PR: 12, Active: now.Add(-time.Hour), Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Idle, SessionID: "s2"},
			{Role: "surveyor", State: voyage.Working, SessionID: "s3", Since: now.Add(-12 * time.Minute)},
		}},
		{ID: "group/two", Name: "group/two", Active: now.Add(-48 * time.Hour), Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Stopped, SessionID: "s4"},
		}},
	}
}

// closedViews returns n closed voyages, the first closed last, and an open
// one.
func closedViews(n int) []voyage.View {
	views := []voyage.View{{ID: "open", Name: "open", Active: now, Agents: []voyage.AgentView{
		{Role: "admiral", State: voyage.Idle, SessionID: "s"},
	}}}
	for i := range n {
		views = append(views, voyage.View{ID: fmt.Sprintf("c%02d", i), Name: fmt.Sprintf("c%02d", i), State: voyage.Archived, Active: now.Add(-time.Duration(i) * time.Hour)})
	}
	return views
}

// drawn is the tree of the voyages, as the screen folds them.
func drawn(views []voyage.View, fold folding) string {
	var text strings.Builder
	for _, r := range layout(nil, views, nil, now, fold) {
		text.WriteString(r.text + "\n")
	}
	return text.String()
}

func TestPlain(t *testing.T) {
	want := strings.Join([]string{
		"TODAY",
		"solo",
		"└─ admiral       ◆ awaiting you",
		"",
		"group/one  PR #12",
		"├─ admiral       ○ idle",
		"└─ surveyor      ● working  12m",
		"",
		"OLDER",
		"group/two",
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

// Without a pull request in the tree there is no column for one. A voyage
// whose admiral waits has no mark on its own line: the admiral's says it.
func TestNoPullRequest(t *testing.T) {
	views := []voyage.View{{ID: "bare", Name: "bare", Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Waiting, SessionID: "s"}}}}
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != "OLDER\nbare\n└─ admiral       ◆ awaiting you\n" {
		t.Errorf("got %q", got)
	}
}

func TestArchivedVoyage(t *testing.T) {
	views := []voyage.View{{ID: "old", Name: "old", PR: 5, State: voyage.Archived, Agents: []voyage.AgentView{
		{Role: "admiral", State: voyage.Stopped, SessionID: "s"},
	}}}
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != "ARCHIVED\nold  PR #5\n" {
		t.Errorf("got %q", got)
	}
	// Archived voyages come last, under their own heading, a line each
	// with nothing between them, the one archived last first. Whether they
	// changed today does not matter there.
	views[0].Active = now.Add(-72 * time.Hour)
	views = append(views,
		voyage.View{ID: "older", Name: "older", State: voyage.Archived, Active: now},
		voyage.View{ID: "open", Name: "open", Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Idle, SessionID: "a", Unread: 1},
			{Role: "shipwright", State: voyage.NotStarted, Unread: 2},
			{Role: "mutineer", State: voyage.NotStarted},
			{Role: "surveyor", State: voyage.Working, SessionID: "b", Since: now.Add(-time.Minute), Unread: 12},
		}})
	want := "OLDER\nopen\n├─ admiral       ○ idle  ✉ 1\n├─ shipwright    ○ not started  ✉ 2\n└─ surveyor      ● working  1m  ✉ 12\n\nARCHIVED\nolder\nold    PR #5\n"
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A paused voyage stays among the open ones, in its place: one line with
// its name and "paused" in the column of the pull requests, and nothing
// else, neither its agents nor its PR.
func TestPausedVoyage(t *testing.T) {
	views := []voyage.View{
		{ID: "a", Name: "a", PR: 3, Active: now, Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Idle, SessionID: "a"}}},
		{ID: "b", Name: "b-paused", PR: 5, State: voyage.Paused, Active: now, Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Stopped, SessionID: "s"}}},
		{ID: "c", Name: "c", State: voyage.Open, Active: now},
	}
	want := "TODAY\na         PR #3\n└─ admiral       ○ idle\n\nb-paused  paused\n\nc\n"
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A quick voyage's line says so, and while it waits on its branch says that
// too. The PRs stand in the column after the longest name, or after a
// longer line. It has no
// agent lines: the governor is its agent.
func TestQuickVoyage(t *testing.T) {
	views := []voyage.View{
		{ID: "a", Name: "a", PR: 3, Active: now, Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Idle, SessionID: "a"}}},
		{ID: "b", Name: "b", PR: 4, Active: now, Quick: true, OnBranch: true, Agents: []voyage.AgentView{{Role: "shipwright", State: voyage.Idle}}},
		{ID: "c", Name: "c", Active: now, Quick: true},
		{ID: "d", Name: "d", State: voyage.Archived, Quick: true},
	}
	want := "TODAY\n" +
		"a  PR #3\n└─ admiral       ○ idle\n\n" +
		"b · quick · on its branch  PR #4\n\n" +
		"c · quick\n\n" +
		"ARCHIVED\nd · quick\n"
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
	if name, role := selection(m); name != "group/one" || role != "surveyor" {
		t.Errorf("back up: %s %s", name, role)
	}
}

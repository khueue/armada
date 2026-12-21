package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/khueue/armada/internal/voyage"
)

// selection names the selected voyage and, on an agent's line, its role.
func selection(m *Model) (name, role string) {
	r := m.current()
	return r.voyage.Name, r.role
}

// More than nine closed voyages fold into their heading in the screen,
// and Enter on it shows them. The printed tree shows them all.
func TestFold(t *testing.T) {
	// Nine do not fold.
	if got := ansi.Strip(drawn(closedViews(9), foldShut)); !strings.Contains(got, "\nARCHIVED\nc00\n") || !strings.HasSuffix(got, "c08\n") {
		t.Errorf("nine closed: %s", got)
	}
	// Ten do, where they may, and say how many they are.
	if got := ansi.Strip(drawn(closedViews(10), foldShut)); !strings.HasSuffix(got, "\n\nARCHIVED (10)\n") || strings.Contains(got, "c00") {
		t.Errorf("ten folded: %s", got)
	}
	if got := ansi.Strip(drawn(closedViews(10), foldOpen)); !strings.Contains(got, "\nARCHIVED (10)\nc00\n") {
		t.Errorf("ten unfolded: %s", got)
	}
	if got := ansi.Strip(Plain(Fleet{Voyages: closedViews(10)}, now)); !strings.Contains(got, "\nARCHIVED\nc00\n") || !strings.HasSuffix(got, "c09\n") {
		t.Errorf("ten printed: %s", got)
	}

	views := closedViews(12)
	var closed []string
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{
		Open:  func(name, role string) error { return nil },
		Pause: func(name string) (string, error) { closed = append(closed, name); return "closed", nil },
	})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})

	// The tree opens on the open voyage, with the closed ones folded. The
	// heading can be selected, and Enter shows them.
	if got := shown(m); !strings.HasSuffix(strings.Split(got, "\n\n nav:")[0], "\n\n ARCHIVED (12)") || strings.Contains(got, "c00") {
		t.Errorf("folded: %s", got)
	}
	if name, _ := selection(m); name != "open" {
		t.Errorf("selected %q", name)
	}
	press(m, "j")
	press(m, "j")
	if !m.on(foldRow) || !strings.Contains(shown(m), "enter show ·") {
		t.Errorf("on the heading: %s", shown(m))
	}
	if press(m, "p") != nil || press(m, "r") != nil || press(m, "d") != nil || press(m, "f") != nil || m.mode != modeTree {
		t.Error("a voyage's key does something on the heading")
	}
	if press(m, "enter") != nil {
		t.Error("Enter on the heading does more than show")
	}
	if got := shown(m); !strings.Contains(got, "ARCHIVED (12)\n   c00\n   c01\n") || !strings.Contains(got, "c11") || !m.on(foldRow) || !strings.Contains(got, "enter fold ·") {
		t.Errorf("unfolded: %s", got)
	}
	// They stay shown through a refresh, and Enter folds them again.
	m.Update(m.reload())
	if !m.on(foldRow) || !strings.Contains(shown(m), "c00") {
		t.Errorf("after a refresh: %s", shown(m))
	}
	press(m, "j")
	if name, _ := selection(m); name != "c00" {
		t.Errorf("under the heading: %q", name)
	}
	press(m, "k")
	press(m, "enter")
	if got := shown(m); strings.Contains(got, "c00") || !m.on(foldRow) {
		t.Errorf("folded again: %s", got)
	}

	// A filter shows the closed voyages it lets through.
	press(m, "/")
	for _, r := range "c0" {
		press(m, string(r))
	}
	if got := shown(m); !strings.Contains(got, "\n ARCHIVED\n   c00\n") || strings.Contains(got, "ARCHIVED (") {
		t.Errorf("filtered: %s", got)
	}
	press(m, "esc")

	// A voyage closed while they are folded leaves the selection on their
	// heading.
	for range 3 {
		press(m, "k")
	}
	if name, _ := selection(m); name != "open" {
		t.Fatalf("selected %q", name)
	}
	press(m, "p")
	cmd := press(m, "y")
	m.Update(cmd())
	views[0].State, views[0].Active = voyage.Archived, now.Add(time.Hour)
	m.Update(m.reload())
	if len(closed) != 1 || !m.on(foldRow) || !strings.Contains(shown(m), "ARCHIVED (13)") {
		t.Errorf("after closing: %v, %s", closed, shown(m))
	}
}

// f forgets a voyage, without a question: nothing of it is lost.
func TestForget(t *testing.T) {
	var forgot []string
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: closedViews(2)}, nil }, Actions{
		Forget: func(name string) (string, error) {
			forgot = append(forgot, name)
			return "Voyage " + name + " forgotten", nil
		},
	})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	press(m, "j") // past the open voyage's admiral
	// f asks first, and only y forgets.
	if press(m, "f") != nil || m.mode != modeConfirm || !strings.Contains(shown(m), "Forget c00? It leaves the tree, and nothing is deleted") {
		t.Fatalf("f: %s", shown(m))
	}
	if press(m, "x") != nil || len(forgot) != 0 {
		t.Error("any other key is a no")
	}
	press(m, "f")
	cmd := press(m, "y")
	if cmd == nil || !strings.Contains(shown(m), "Forgetting c00…") {
		t.Fatalf("y: %s", shown(m))
	}
	m.Update(cmd())
	if len(forgot) != 1 || forgot[0] != "c00" || !strings.Contains(shown(m), "Voyage c00 forgotten") {
		t.Errorf("forgot %v: %s", forgot, shown(m))
	}

	// A voyage that is gone leaves the selection on the line that takes
	// its place, so that the next can be forgotten too; the last leaves it
	// on the one above.
	views := closedViews(3)
	m = NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{})
	m.Update(m.refresh())
	for range 2 {
		press(m, "j")
	}
	if name, _ := selection(m); name != "c01" {
		t.Fatalf("selected %q", name)
	}
	views = slices.Delete(views, 2, 3)
	m.Update(m.reload())
	if name, _ := selection(m); name != "c02" {
		t.Errorf("after c01 went: %q", name)
	}
	views = views[:2]
	m.Update(m.reload())
	if name, _ := selection(m); name != "c00" {
		t.Errorf("after the last went: %q", name)
	}
	// The last closed voyage gone, it goes to the open one's line, over
	// its agents': a reload steps into no voyage.
	views = views[:1]
	m.Update(m.reload())
	if name, role := selection(m); name != "open" || role != "" {
		t.Errorf("after every closed one went: %q %q", name, role)
	}
}

func TestFilter(t *testing.T) {
	views := sample()
	next := "" // what the next voyage started goes by
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{
		New:   func() (string, string, error) { return next, "started", nil },
		Pause: func(name string) (string, error) { return "closed", nil },
	})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40}) // the keys on a line each
	shown := func() string { return ansi.Strip(m.View().Content) }
	typeIn := func(text string) {
		for _, r := range text {
			if press(m, string(r)) != nil {
				t.Errorf("%q does something in the filter", r)
			}
		}
	}

	// The bar stands between the repo and the tree, and "/" starts it.
	if got := shown(); !strings.Contains(got, " repo\n\n / filter\n\n") || !strings.Contains(got, "v verbose · q/esc quit\n voyage:    n new") {
		t.Errorf("before a filter: %s", got)
	}
	press(m, "/")
	if got := shown(); !strings.Contains(got, " / █\n") || !strings.Contains(got, "↑↓ move · enter keep · esc clear") {
		t.Errorf("an empty filter: %s", got)
	}

	// The tree follows every key, in either case.
	typeIn("ONE")
	if got := shown(); !strings.Contains(got, " / ONE█  1 of 3\n") || !strings.Contains(got, "group/one") ||
		strings.Contains(got, "solo") || strings.Contains(got, "group/two") {
		t.Errorf("filtered: %s", got)
	}
	if name, role := selection(m); name != "group/one" || role != "" {
		t.Errorf("the selection goes to the first voyage left: %s %s", name, role)
	}

	// The tree's letters are text here, and the arrows still move.
	typeIn("q")
	if got := shown(); !strings.Contains(got, "No voyages match.") || !strings.Contains(got, "0 of 3") {
		t.Errorf("nothing left: %s", got)
	}
	press(m, "backspace")
	typeIn("n")
	press(m, "backspace")
	// Down passes over the voyage's agents, and with no voyage under it
	// the selection stays.
	press(m, "down")
	if name, role := selection(m); name != "group/one" || role != "" {
		t.Errorf("down: %s %s", name, role)
	}
	press(m, "up")
	if name, role := selection(m); name != "group/one" || role != "" {
		t.Errorf("up: %s %s", name, role)
	}

	// Enter keeps the filter and gives the keys back to the tree.
	if press(m, "enter") != nil {
		t.Error("enter in the filter attaches")
	}
	if got := shown(); !strings.Contains(got, " / ONE  1 of 3\n") || !strings.Contains(got, "/ filter · esc clear · v verbose · q quit\n voyage:    n new") {
		t.Errorf("a kept filter: %s", got)
	}
	press(m, "l")
	if name, role := selection(m); name != "group/one" || role != "admiral" {
		t.Errorf("l under a kept filter: %s %s", name, role)
	}
	press(m, "p")
	if got := shown(); !strings.Contains(got, "Pause group/one?") {
		t.Errorf("c under a kept filter: %s", got)
	}
	press(m, "x")

	// A refresh keeps the filter and the selection.
	views = append(views, voyage.View{ID: "zone", Name: "zone", State: voyage.Archived})
	m.Update(m.refresh())
	if got := shown(); !strings.Contains(got, "2 of 4") || !strings.Contains(got, "zone") || strings.Contains(got, "solo") {
		t.Errorf("after a refresh: %s", got)
	}
	if name, role := selection(m); name != "group/one" || role != "admiral" {
		t.Errorf("after a refresh: %s %s", name, role)
	}

	// Esc takes the filter away before it quits.
	if press(m, "esc") != nil {
		t.Error("esc quits with a filter set")
	}
	if got := shown(); !strings.Contains(got, " / filter\n") || !strings.Contains(got, "solo") {
		t.Errorf("after esc: %s", got)
	}
	if name, role := selection(m); name != "group/one" || role != "admiral" {
		t.Errorf("after esc: %s %s", name, role)
	}
	if press(m, "esc") == nil {
		t.Error("esc without a filter quits")
	}

	// A name is found by its letters in their order, though not side by
	// side. The pull request is found by a piece of it as it stands. Every
	// word must be found. Esc in the bar clears it.
	for filter, want := range map[string]string{
		"gpn": "group/one", "SL": "solo", "gt": "group/two",
		"#12": "group/one", "group tw": "group/two", "pr 12": "group/one", "gp 12": "group/one",
	} {
		press(m, "/")
		typeIn(filter)
		if name, _ := selection(m); m.shown != 1 || name != want {
			t.Errorf("%q leaves %d voyages, the first %s", filter, m.shown, name)
		}
		press(m, "esc")
		if got := shown(); !strings.Contains(got, " / filter\n") || m.shown != 4 {
			t.Errorf("after esc in the bar: %s", got)
		}
	}

	// Letters out of their order find no name, and a pull request is
	// not found by scattered letters, nor where there is none.
	for _, filter := range []string{"eno", "p1", "gpn 13", "#0"} {
		press(m, "/")
		typeIn(filter)
		if m.shown != 0 {
			t.Errorf("%q leaves %d voyages", filter, m.shown)
		}
		press(m, "esc")
	}

	// With nothing left there is nothing to act on.
	press(m, "/")
	typeIn("zzz")
	press(m, "enter")
	if press(m, "enter") != nil || press(m, "p") != nil || strings.Contains(shown(), "Close") {
		t.Errorf("keys with nothing left: %s", shown())
	}
	press(m, "esc")

	// A voyage the filter would hide is shown when it starts: the filter
	// goes. One that passes it leaves the filter alone.
	start := func(name string) {
		t.Helper()
		next = name
		views = append(views, voyage.View{ID: name, Name: name, Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Working}}})
		_, reload := m.Update(press(m, "n")())
		m.Update(reload())
	}
	press(m, "/")
	typeIn("group")
	press(m, "enter")
	start("docs")
	if name, _ := selection(m); name != "docs" || !strings.Contains(shown(), " / filter\n") {
		t.Errorf("a new voyage outside the filter: %s", shown())
	}
	press(m, "/")
	typeIn("group")
	press(m, "enter")
	start("group/three")
	if name, _ := selection(m); name != "group/three" || !strings.Contains(shown(), " / group  3 of 6\n") {
		t.Errorf("a new voyage inside the filter: %s", shown())
	}
}

// A voyage keeps the selection when it gets another name, and with it
// another place in the tree.
func TestRenameKeepsTheSelection(t *testing.T) {
	views := sample()
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{})
	m.Update(m.refresh())
	m.Update(doneMsg{want: "group/one"})
	m.Update(m.reload())
	renamed := views[1]
	renamed.Name = "zone"
	views = []voyage.View{views[0], views[2], renamed}
	m.Update(m.reload())
	if name, _ := selection(m); name != "zone" {
		t.Errorf("selected %q", name)
	}
}

// A voyage started from the heading of the closed ones is selected.
func TestNewFromTheFold(t *testing.T) {
	views := closedViews(12)
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{
		New: func() (string, string, error) { return "new", "started", nil },
	})
	m.Update(m.refresh())
	press(m, "j")
	press(m, "j")
	if !m.on(foldRow) {
		t.Fatal("not on the heading")
	}
	cmd := press(m, "n")
	views = append(views, voyage.View{ID: "new", Name: "new", Active: now, Agents: views[0].Agents})
	m.Update(cmd())
	m.Update(m.reload())
	if name, _ := selection(m); name != "new" {
		t.Errorf("selected %q", name)
	}
}

func TestSelectionBar(t *testing.T) {
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 40})
	press(m, "l")
	var bar []string
	for text := range strings.SplitSeq(m.View().Content, "\n") {
		// Every line starts one column in from the pane's edge.
		if plain := ansi.Strip(text); plain != "" && !strings.HasPrefix(plain, " ") {
			t.Errorf("a line without a margin: %q", plain)
		}
		if strings.Contains(text, "48;5;238") {
			bar = append(bar, text)
		}
	}
	// The selected line is a bar from one edge of the pane to the other,
	// its background in every piece, with the state's colour kept.
	if len(bar) != 1 {
		t.Fatalf("lines with the bar's background: %q", bar)
	}
	if plain := ansi.Strip(bar[0]); !strings.HasPrefix(plain, "   └─ admiral       ◆ awaiting you") || lipgloss.Width(bar[0]) != 40 {
		t.Errorf("the bar: %q, %d wide", plain, lipgloss.Width(bar[0]))
	}
	if strings.Count(bar[0], "48;5;238") != strings.Count(bar[0], "\x1b[m") || !strings.Contains(bar[0], "38;5;215") {
		t.Errorf("the bar's pieces: %q", bar[0])
	}
}

// What is shown beside the tree has a mark before its name, in the name's own
// look, and the other lines have room for it. The headings have none.
func TestBeside(t *testing.T) {
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"}
	fleet := Fleet{Governor: &governor, Voyages: append(sample(), voyage.View{ID: "old", Name: "old", State: voyage.Archived, Active: now})}
	m := NewModel("repo", func() (Fleet, error) { return fleet, nil }, Actions{})
	// tree is the drawn tree, from the governor's line down, without its
	// margin.
	tree := func() string {
		t.Helper()
		m.Update(m.reload())
		_, text, _ := strings.Cut(ansi.Strip(m.View().Content), "repo: repo\n")
		text, _, _ = strings.Cut(text, "\n\n ↑↓")
		return strings.ReplaceAll("\n"+text, "\n ", "\n")
	}
	none := "\n\n  governor         ○ idle\n\n/ filter\n\nOLDER\n  solo\n  └─ admiral       ◆ awaiting you\n\n" +
		"  group/one  PR #12\n  ├─ admiral       ○ idle\n  └─ surveyor      ● working"
	if got := tree(); !strings.HasPrefix(got, none) || !strings.Contains(got, "\n\nARCHIVED\n  old") || strings.Contains(got, "▸") {
		t.Errorf("nothing shown:%s", got)
	}
	for _, c := range []struct {
		beside Beside
		want   string
	}{
		{Beside{Voyages: []string{"group/one"}}, "\n▸ group/one  PR #12\n  ├─ admiral "},
		{Beside{Governor: true}, "\n▸ governor         ○ idle\n"},
		{Beside{Voyages: []string{"old"}}, "\nARCHIVED\n▸ old"},
	} {
		fleet.Beside = c.beside
		if got := tree(); !strings.Contains(got, c.want) || strings.Count(got, "▸") != 1 {
			t.Errorf("%+v:%s", c.beside, got)
		}
	}
	// "armada status" draws the same fleet without the mark and its room.
	if got := ansi.Strip(Plain(fleet, now)); strings.Contains(got, "▸") || !strings.Contains(got, "\nsolo\n└─ admiral ") {
		t.Errorf("plain: %s", got)
	}

	// The mark has a colour of its own, also on the selection's bar and
	// before a closed voyage.
	fleet.Beside = Beside{Voyages: []string{"solo", "old"}}
	m.Update(m.reload())
	got := m.View().Content
	for _, want := range []string{barLook.shown.Render("▸ ") + barLook.voyage.Render("solo"), treeLook.shown.Render("▸ ") + treeLook.dim.Render("old")} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
}

// Up and down stop on the governor, the voyages and the fold. Right steps
// into a voyage, onto its agents, where up and down move among them and walk
// out at their ends, and left steps out again.
func TestSteppingIn(t *testing.T) {
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"}
	views := append(sample(), voyage.View{ID: "c", Name: "c", State: voyage.Archived, Active: now.Add(-72 * time.Hour)})
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Governor: &governor, Voyages: views}, nil }, Actions{})
	m.Update(m.refresh())
	at := func(name, role, why string) {
		t.Helper()
		if got, gotRole := selection(m); got != name || gotRole != role {
			t.Errorf("%s: %q %q, want %q %q", why, got, gotRole, name, role)
		}
	}

	// Up and down pass over the agents' lines.
	press(m, "k")
	if !m.on(governorRow) {
		t.Fatalf("up from the first voyage: %+v", m.current().spot)
	}
	for _, want := range []string{"solo", "group/one", "group/two", "c", "c"} {
		press(m, "j")
		at(want, "", "down")
	}
	for _, want := range []string{"group/two", "group/one", "solo"} {
		press(m, "k")
		at(want, "", "up")
	}

	// Right and left do nothing where there is no agent to step to, or no
	// voyage to step out to.
	press(m, "k")
	for _, key := range []string{"l", "right", "h", "left"} {
		if press(m, key); !m.on(governorRow) {
			t.Errorf("%s on the governor: %+v", key, m.current().spot)
		}
	}
	goTo(t, m, "c", "")
	press(m, "l")
	at("c", "", "right on an archived voyage")
	press(m, "h")
	at("c", "", "left on a voyage")

	// Right steps onto the first agent, down and up move among the agents,
	// and up from the first walks out onto the voyage's line.
	goTo(t, m, "group/one", "")
	press(m, "right")
	at("group/one", "admiral", "right on a voyage")
	press(m, "down")
	at("group/one", "surveyor", "down among the agents")
	press(m, "up")
	at("group/one", "admiral", "up among the agents")
	press(m, "up")
	at("group/one", "", "up from the first agent")

	// Down from the last agent walks out onto the line that down would
	// reach from the voyage's: past the heading, onto the next voyage.
	press(m, "l")
	press(m, "j")
	press(m, "j")
	at("group/two", "", "down from the last agent")
	// Left steps out from any agent.
	press(m, "l")
	press(m, "left")
	at("group/two", "", "left on an agent")
	press(m, "l")
	press(m, "h")
	at("group/two", "", "h on an agent")

	// On an agent's line the voyage's keys act on its voyage.
	goTo(t, m, "solo", "admiral")
	press(m, "p")
	if !strings.Contains(shown(m), "Pause solo? Its agents stop.") {
		t.Errorf("p on an agent: %s", shown(m))
	}
	press(m, "x")

	// The selection on an agent's line is kept as the tree reloads.
	m.Update(m.refresh())
	at("solo", "admiral", "after a reload")

	// With no line below, down from the last agent stays. The fold and an
	// archived voyage have no agents to step into.
	m = NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: closedViews(10)}, nil }, Actions{})
	m.Update(m.refresh())
	press(m, "j")
	if !m.on(foldRow) {
		t.Fatalf("down to the fold: %+v", m.current().spot)
	}
	press(m, "l")
	if !m.on(foldRow) {
		t.Errorf("right on the fold: %+v", m.current().spot)
	}
	m = NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()[1:2]}, nil }, Actions{})
	m.Update(m.refresh())
	press(m, "l")
	press(m, "j")
	press(m, "j")
	at("group/one", "surveyor", "down from the last agent with nothing below")
}

// Nothing but right puts the selection on an agent's line: a new voyage is
// selected on its own line, and a voyage whose agent's line goes leaves it
// on the voyage's.
func TestOnlyRightStepsIn(t *testing.T) {
	views := sample()
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{})
	m.Update(m.refresh())
	m.want = "group/two"
	m.show()
	if name, role := selection(m); name != "group/two" || role != "" {
		t.Errorf("a new voyage: %q %q", name, role)
	}
	goTo(t, m, "group/two", "admiral")
	views[2].Agents = nil
	m.Update(m.refresh())
	if name, role := selection(m); name != "group/two" || role != "" {
		t.Errorf("after the agent went: %q %q", name, role)
	}
}

// A voyage that goes while an agent of it is selected leaves the selection
// on the line that takes the voyage's place, as from the voyage's own line.
func TestGoneFromAnAgent(t *testing.T) {
	agents := func(roles ...string) []voyage.AgentView {
		var out []voyage.AgentView
		for _, role := range roles {
			out = append(out, voyage.AgentView{Role: role, State: voyage.Idle, SessionID: role})
		}
		return out
	}
	views := []voyage.View{
		{ID: "a", Name: "a", Active: now, Agents: agents("admiral", "surveyor", "shipwright", "mutineer")},
		{ID: "b", Name: "b", Active: now.Add(-time.Minute), Agents: agents("admiral")},
		{ID: "c", Name: "c", Active: now.Add(-2 * time.Minute), Agents: agents("admiral", "surveyor")},
	}
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{})
	m.Update(m.refresh())
	goTo(t, m, "a", "mutineer")
	views = views[1:]
	m.Update(m.reload())
	if name, role := selection(m); name != "b" || role != "" {
		t.Errorf("after a went: %q %q", name, role)
	}
}

// In Rex, verbose mode says that Enter on an agent's line focuses its pane.
func TestEnterOnAnAgentInRex(t *testing.T) {
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{Open: func(string, string) error { return nil }})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 80})
	press(m, "v")
	if got := shown(m); !strings.Contains(got, "enter  show the voyage's agents beside the tree. A paused") {
		t.Errorf("on a voyage's line: %s", got)
	}
	press(m, "l")
	if got := shown(m); !strings.Contains(got, "enter  show the voyage's agents beside the tree, with this agent's pane focused.") {
		t.Errorf("on an agent's line: %s", got)
	}
}

// A quick voyage's line is a voyage's line with no agents under it: up and
// down stop on it, right and left do nothing there, and the walk out of the
// voyage above lands on it.
func TestQuickVoyageCursor(t *testing.T) {
	idle := func(role string) voyage.AgentView {
		return voyage.AgentView{Role: role, State: voyage.Idle, SessionID: role}
	}
	views := []voyage.View{
		{ID: "a", Name: "a", Active: now, Agents: []voyage.AgentView{idle("admiral"), idle("surveyor")}},
		{ID: "q", Name: "q", Active: now.Add(-time.Minute), Quick: true},
		{ID: "c", Name: "c", Active: now.Add(-2 * time.Minute), Agents: []voyage.AgentView{idle("admiral")}},
	}
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{})
	m.Update(m.refresh())
	at := func(name, role, why string) {
		t.Helper()
		if got, gotRole := selection(m); got != name || gotRole != role {
			t.Errorf("%s: %q %q, want %q %q", why, got, gotRole, name, role)
		}
	}
	press(m, "j")
	at("q", "", "down past a's agents")
	for _, key := range []string{"l", "h"} {
		press(m, key)
		at("q", "", key+" on a quick voyage")
	}
	press(m, "j")
	at("c", "", "down from the quick voyage")
	press(m, "k")
	at("q", "", "up to the quick voyage")
	goTo(t, m, "a", "surveyor")
	press(m, "j")
	at("q", "", "down from a's last agent")
	m.Update(m.refresh())
	at("q", "", "after a reload")
}

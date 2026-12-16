package ui

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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

// press sends a key: one of the named ones, or a character.
func press(m *Model, key string) tea.Cmd {
	msg := tea.KeyPressMsg{Code: rune(key[0]), Text: key}
	if code, named := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "backspace": tea.KeyBackspace, "up": tea.KeyUp, "down": tea.KeyDown,
	}[key]; named {
		msg = tea.KeyPressMsg{Code: code}
	}
	_, cmd := m.Update(msg)
	return cmd
}

func TestModel(t *testing.T) {
	views := sample()
	// Every load returns fresh views, as the real loader does.
	m := NewModel("repo", func() (Fleet, error) {
		fresh := make([]voyage.View, len(views))
		for i, v := range views {
			fresh[i] = v
			fresh[i].Agents = append([]voyage.AgentView(nil), v.Agents...)
		}
		return Fleet{Voyages: fresh}, nil
	}, Actions{})
	if got := m.View().Content; !strings.Contains(got, "Loading") {
		t.Errorf("before the first load: %q", got)
	}
	m.Update(m.Init()())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})

	if name, role := selection(m); name != "solo" || role != "" {
		t.Fatalf("first selection: %s %s", name, role)
	}
	press(m, "k") // already at the top
	press(m, "j")
	press(m, "j")
	if name, role := selection(m); name != "group/one" || role != "" {
		t.Fatalf("after two steps: %s %s", name, role)
	}
	press(m, "j")
	press(m, "j")
	if name, role := selection(m); name != "group/one" || role != "reviewer" {
		t.Fatalf("after four steps: %s %s", name, role)
	}
	if press(m, "enter") == nil {
		t.Error("enter on a working agent attaches")
	}

	// A refresh keeps the selection, also when lines are added above it.
	views[0].Agents[1].State = voyage.Idle
	m.Update(m.refresh())
	if name, role := selection(m); name != "group/one" || role != "reviewer" {
		t.Fatalf("after a refresh: %s %s", name, role)
	}
	// The logo's lines go from light to deep blue.
	if top := strings.SplitN(m.View().Content, "\n", 4); !strings.Contains(top[0], "38;5;81") ||
		!strings.Contains(top[1], "38;5;75") || !strings.Contains(top[2], "38;5;69") {
		t.Errorf("the logo's colours: %q", top[:3])
	}
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, "reviewer      ● working") ||
		!strings.HasPrefix(got, "           ┓\n ┏┓┏┓┏┳┓┏┓┏┫┏┓\n ┗┻┛ ┛┗┗┗┻┗┻┗┻\n repo\n\n") {
		t.Errorf("view: %s", got)
	}

	// When the agent's line goes, the selection falls back to its voyage.
	views[1].Agents = views[1].Agents[:1]
	m.Update(m.refresh())
	if name, role := selection(m); name != "group/one" || role != "" {
		t.Fatalf("after the agent went: %s %s", name, role)
	}

	for range 10 {
		press(m, "j")
	}
	if name, role := selection(m); name != "group/two" || role != "admiral" {
		t.Fatalf("at the bottom: %s %s", name, role)
	}
	if press(m, "enter") != nil {
		t.Error("enter on a stopped agent does nothing")
	}

	// A small window scrolls to the selection, and one too small for the
	// tree still shows the selected line.
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 12})
	if got := ansi.Strip(m.View().Content); strings.Contains(got, "solo") || !strings.Contains(got, "two") {
		t.Errorf("small window: %s", got)
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 4})
	if got := ansi.Strip(m.View().Content); strings.Contains(got, "two") || !strings.Contains(got, "└─ admiral       ■ stopped") {
		t.Errorf("tiny window: %s", got)
	}

	if press(m, "q") == nil {
		t.Error("q quits")
	}
}

func TestModelErrorAndEmpty(t *testing.T) {
	m := NewModel("repo", func() (Fleet, error) { return Fleet{}, errors.New("boom") }, Actions{})
	m.Update(m.refresh())
	if got := m.View().Content; !strings.Contains(got, "boom") {
		t.Errorf("error: %q", got)
	}
	if press(m, "enter") != nil {
		t.Error("enter with nothing selected does nothing")
	}

	m = NewModel("repo", func() (Fleet, error) { return Fleet{}, nil }, Actions{})
	m.Update(m.refresh())
	if got := m.View().Content; !strings.Contains(got, "No voyages.") {
		t.Errorf("empty: %q", got)
	}
}

func TestModelInRex(t *testing.T) {
	var opened []string
	fail := false
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{Open: func(name, role string) error {
		opened = append(opened, name+" "+role)
		if fail {
			return errors.New("no rex")
		}
		return nil
	}})
	m.Update(m.refresh())
	m.Update(press(m, "enter")())
	press(m, "j")
	m.Update(press(m, "enter")())
	if got := strings.Join(opened, ", "); got != "solo admiral, solo admiral" {
		t.Errorf("opened: %s", got)
	}
	if got := m.View().Content; !strings.Contains(got, "enter open") || strings.Contains(got, "Error") {
		t.Errorf("view: %s", got)
	}
	fail = true
	m.Update(press(m, "enter")())
	if got := m.View().Content; !strings.Contains(got, "no rex") {
		t.Errorf("view: %s", got)
	}
}

func TestModelActions(t *testing.T) {
	views := sample()
	var calls []string
	var fail, askFail error
	act := func(what string) func(string) (string, error) {
		return func(name string) (string, error) {
			calls = append(calls, what+" "+name)
			return what + " done", fail
		}
	}
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil },
		Actions{
			New: func() (string, string, error) {
				said, err := act("new")("")
				return "261215-104230", said, err
			},
			Close: act("close"), Resume: act("resume"), Remove: act("remove"),
			Ask: func(name string) (string, error) { return "Delete " + name + " for good? Lost: plan.md.", askFail },
		})
	m.Update(m.refresh())
	// do runs an action's command and the reload that follows it.
	do := func(cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatal("no command")
		}
		_, next := m.Update(cmd())
		m.Update(next())
	}

	// New: n starts a voyage at once, without asking for a name. It goes
	// by its id, and the selection lands on it.
	views = append([]voyage.View{{ID: "261215-104230", Name: "261215-104230", Stage: "plan", Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Working}}}}, views...)
	cmd := press(m, "n")
	if got := m.View().Content; !strings.Contains(got, "Starting a voyage…") {
		t.Errorf("busy: %s", got)
	}
	if press(m, "r") != nil || press(m, "n") != nil {
		t.Error("one action at a time")
	}
	do(cmd)
	if name, _ := selection(m); name != "261215-104230" {
		t.Errorf("selected after new: %s", name)
	}
	if got := m.View().Content; !strings.Contains(got, "new done") {
		t.Errorf("after new: %s", got)
	}

	// Close asks first.
	press(m, "c")
	if got := m.View().Content; !strings.Contains(got, "Close 261215-104230?") {
		t.Errorf("confirm: %s", got)
	}
	if press(m, "n") != nil {
		t.Error("any other key is a no")
	}
	press(m, "c")
	do(press(m, "y"))

	// Remove asks what the action says, and only y removes.
	m.Update(press(m, "d")())
	if got := m.View().Content; !strings.Contains(got, "Delete 261215-104230 for good? Lost: plan.md.") {
		t.Errorf("remove question: %s", got)
	}
	if press(m, "x") != nil {
		t.Error("any other key is a no")
	}
	m.Update(press(m, "d")())
	do(press(m, "y"))
	askFail = errors.New("not closed")
	do(press(m, "d"))
	if got := m.View().Content; !strings.Contains(got, "Error: not closed") {
		t.Errorf("remove that cannot be asked: %s", got)
	}

	// Resume, and an action that fails.
	fail = errors.New("boom")
	do(press(m, "r"))
	if got := m.View().Content; !strings.Contains(got, "Error: boom") {
		t.Errorf("after a failure: %s", got)
	}
	if got := strings.Join(calls, ", "); got != "new , close 261215-104230, remove 261215-104230, resume 261215-104230" {
		t.Errorf("calls: %s", got)
	}
}

func TestNarrowPane(t *testing.T) {
	items := []string{"aa", "bb", "cc"}
	if got := wrap(items, 0); got != "aa · bb · cc" {
		t.Errorf("no width: %q", got)
	}
	if got := wrap(items, 8); got != "aa · bb\ncc" {
		t.Errorf("narrow: %q", got)
	}

	// A narrow screen wraps the keys. The margin takes one column of it.
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 31, Height: 40})
	got := ansi.Strip(m.View().Content)
	if !strings.Contains(got, " ├─ admiral       ○ idle\n") || !strings.Contains(got, "└─ admiral       ! waiting fo…") {
		t.Errorf("lines that fit stay, longer ones are cut: %s", got)
	}
	m.Update(tea.WindowSizeMsg{Width: 21, Height: 40})
	m.Update(doneMsg{said: "Voyage solo closed, worktree kept"})
	if narrow := ansi.Strip(m.View().Content); !strings.Contains(narrow, "└─ admiral       ! …") || !strings.Contains(narrow, " Voyage solo closed, \n") {
		t.Errorf("a narrow pane cuts lines and wraps the message: %s", narrow)
	}
	if !strings.Contains(got, "/ filter · n new · c close") || !strings.Contains(got, "r resume · d delete · f forget\n") || strings.Contains(got, "enter attach · / filter") {
		t.Errorf("narrow screen: %s", got)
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
			{Role: "admiral", State: voyage.Asking, SessionID: "a"},
			{Role: "reviewer", State: voyage.Reported, SessionID: "b"},
		}})
	want := "OLDER\nopen          review\n├─ admiral       ? asking\n└─ reviewer      ✓ reported\n\nCLOSED\nolder         done\nold    PR #5  done\n"
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// selection names the selected voyage and, on an agent's line, its role.
func selection(m *Model) (name, role string) {
	r := m.current()
	return r.voyage.Name, r.role
}

// drawn is the tree of the voyages, as the screen folds them.
func drawn(views []voyage.View, fold folding) string {
	var text strings.Builder
	for _, r := range layout(nil, views, now, fold) {
		text.WriteString(r.text + "\n")
	}
	return text.String()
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

// More than nine closed voyages fold into their heading in the screen,
// and Enter on it shows them. The printed tree shows them all.
func TestFold(t *testing.T) {
	// Nine do not fold.
	if got := ansi.Strip(drawn(closedViews(9), foldShut)); !strings.Contains(got, "\nCLOSED\nc00   done\n") || !strings.HasSuffix(got, "c08   done\n") {
		t.Errorf("nine closed: %s", got)
	}
	// Ten do, where they may, and say how many they are.
	if got := ansi.Strip(drawn(closedViews(10), foldShut)); !strings.HasSuffix(got, "\n\nCLOSED (10)\n") || strings.Contains(got, "c00") {
		t.Errorf("ten folded: %s", got)
	}
	if got := ansi.Strip(drawn(closedViews(10), foldOpen)); !strings.Contains(got, "\nCLOSED (10)\nc00   done\n") {
		t.Errorf("ten unfolded: %s", got)
	}
	if got := ansi.Strip(Plain(Fleet{Voyages: closedViews(10)}, now)); !strings.Contains(got, "\nCLOSED\nc00   done\n") || !strings.HasSuffix(got, "c09   done\n") {
		t.Errorf("ten printed: %s", got)
	}

	views := closedViews(12)
	var closed []string
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{
		Open:  func(name, role string) error { return nil },
		Close: func(name string) (string, error) { closed = append(closed, name); return "closed", nil },
	})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})

	// The tree opens on the open voyage, with the closed ones folded. The
	// heading can be selected, and Enter shows them.
	if got := shown(m); !strings.HasSuffix(strings.Split(got, "\n\n ↑↓")[0], "\n\n CLOSED (12)") || strings.Contains(got, "c00") {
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
	if press(m, "c") != nil || press(m, "r") != nil || press(m, "d") != nil || press(m, "f") != nil || m.mode != modeTree {
		t.Error("a voyage's key does something on the heading")
	}
	if press(m, "enter") != nil {
		t.Error("Enter on the heading does more than show")
	}
	if got := shown(m); !strings.Contains(got, "CLOSED (12)\n c00   done\n c01   done\n") || !strings.Contains(got, "c11   done") || !m.on(foldRow) || !strings.Contains(got, "enter fold ·") {
		t.Errorf("unfolded: %s", got)
	}
	// They stay shown through a refresh, and Enter folds them again.
	m.Update(m.reload())
	if !m.on(foldRow) || !strings.Contains(shown(m), "c00   done") {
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
	if got := shown(m); !strings.Contains(got, "\n CLOSED\n c00  done\n") || strings.Contains(got, "CLOSED (") {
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
	press(m, "c")
	cmd := press(m, "y")
	m.Update(cmd())
	views[0].Closed, views[0].Active = true, now.Add(time.Hour)
	m.Update(m.reload())
	if len(closed) != 1 || !m.on(foldRow) || !strings.Contains(shown(m), "CLOSED (13)") {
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
	press(m, "j")
	press(m, "j")
	cmd := press(m, "f")
	if cmd == nil || m.mode != modeTree || !strings.Contains(shown(m), "Forgetting c00…") {
		t.Fatalf("f: %s", shown(m))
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
	for range 3 {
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
	// The last closed voyage gone, it goes to the open one's last line.
	views = views[:1]
	m.Update(m.reload())
	if name, role := selection(m); name != "open" || role != "admiral" {
		t.Errorf("after every closed one went: %q %q", name, role)
	}
}

func TestSelectionBar(t *testing.T) {
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 40})
	press(m, "j")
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
	if plain := ansi.Strip(bar[0]); !strings.HasPrefix(plain, " └─ admiral       ! waiting for you") || lipgloss.Width(bar[0]) != 40 {
		t.Errorf("the bar: %q, %d wide", plain, lipgloss.Width(bar[0]))
	}
	if strings.Count(bar[0], "48;5;238") != strings.Count(bar[0], "\x1b[m") || !strings.Contains(bar[0], "38;5;215") {
		t.Errorf("the bar's pieces: %q", bar[0])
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

func TestRefreshKeepsGoing(t *testing.T) {
	loads := 0
	m := NewModel("repo", func() (Fleet, error) {
		loads++
		return Fleet{Voyages: sample()}, nil
	}, Actions{})

	// The first load asks for a tick, and the tick loads again, and so on.
	_, tick := m.Update(m.Init()())
	if tick == nil {
		t.Fatal("the first load schedules no refresh")
	}
	_, load := m.Update(tickMsg{})
	if load == nil {
		t.Fatal("a tick loads nothing")
	}
	msg, ok := load().(loadedMsg)
	if !ok || !msg.again || loads != 2 {
		t.Fatalf("after a tick: %+v, %d loads", msg, loads)
	}
	if _, tick = m.Update(msg); tick == nil {
		t.Error("the second load schedules no refresh")
	}

	// A load between refreshes, as after an action, schedules none of its
	// own, or every action would add a refresh every three seconds.
	if _, cmd := m.Update(m.reload()); cmd != nil {
		t.Error("a load between refreshes schedules one of its own")
	}
}

func TestFilter(t *testing.T) {
	views := sample()
	next := "" // what the next voyage started goes by
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{
		New:   func() (string, string, error) { return next, "started", nil },
		Close: func(name string) (string, error) { return "closed", nil },
	})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	shown := func() string { return ansi.Strip(m.View().Content) }
	typeIn := func(text string) {
		for _, r := range text {
			if press(m, string(r)) != nil {
				t.Errorf("%q does something in the filter", r)
			}
		}
	}

	// The bar stands between the repo and the tree, and "/" starts it.
	if got := shown(); !strings.Contains(got, " repo\n\n / filter\n\n") || !strings.Contains(got, "/ filter · n new") {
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
	press(m, "down")
	if name, role := selection(m); name != "group/one" || role != "admiral" {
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
	if got := shown(); !strings.Contains(got, " / ONE  1 of 3\n") || !strings.Contains(got, "/ filter · esc clear · n new") {
		t.Errorf("a kept filter: %s", got)
	}
	press(m, "j")
	if name, role := selection(m); name != "group/one" || role != "admiral" {
		t.Errorf("j under a kept filter: %s %s", name, role)
	}
	press(m, "c")
	if got := shown(); !strings.Contains(got, "Close group/one?") {
		t.Errorf("c under a kept filter: %s", got)
	}
	press(m, "x")

	// A refresh keeps the filter and the selection.
	views = append(views, voyage.View{ID: "zone", Name: "zone", Stage: voyage.StageDone, Closed: true})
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
	// side. The pull request and the stage are found by a piece of them as
	// it stands. Every word must be found. Esc in the bar clears it.
	for filter, want := range map[string]string{
		"gpn": "group/one", "SL": "solo", "gt": "group/two",
		"#12": "group/one", "plan": "solo", "group impl": "group/two", "pr 12": "group/one", "gp 12": "group/one",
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

	// Letters out of their order find no name, and a stage or a pull
	// request is not found by scattered letters.
	for _, filter := range []string{"eno", "pa", "p1", "gpn plan"} {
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
	if press(m, "enter") != nil || press(m, "c") != nil || strings.Contains(shown(), "Close") {
		t.Errorf("keys with nothing left: %s", shown())
	}
	press(m, "esc")

	// A voyage the filter would hide is shown when it starts: the filter
	// goes. One that passes it leaves the filter alone.
	start := func(name string) {
		t.Helper()
		next = name
		views = append(views, voyage.View{ID: name, Name: name, Stage: "plan", Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Working}}})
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

// The governor has a line of its own over the voyages. It is opened like
// an agent, from its line or with g from anywhere, and c ends its session.
func TestGovernor(t *testing.T) {
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g-full"}
	fleet := Fleet{Governor: &governor, Voyages: sample()}

	// Its state stands in the agents' column.
	if got := ansi.Strip(Plain(fleet, now)); !strings.HasPrefix(got, "Governor         ○ idle\n\nTODAY\nsolo               plan  !\n└─ admiral       ! waiting for you\n") {
		t.Errorf("plain: %s", got)
	}
	if got := ansi.Strip(Plain(Fleet{Governor: &governor}, now)); got != "Governor         ○ idle\n\nNo voyages.\n" {
		t.Errorf("plain without voyages: %q", got)
	}
	// One whose guide has changed since it read it says so on its line.
	old := governor
	old.OldGuide = true
	if got := ansi.Strip(Plain(Fleet{Governor: &old}, now)); got != "Governor         ○ idle  old guide\n\nNo voyages.\n" {
		t.Errorf("plain with an old guide: %q", got)
	}

	var calls []string
	var fail error
	inRex := Actions{
		Open: func(name, role string) error { return nil },
		Governor: func() (string, error) {
			calls = append(calls, "open")
			return "g-full", fail
		},
		EndGovernor: func() (string, error) {
			calls = append(calls, "end")
			return "The governor's session is ended.", nil
		},
	}
	m := NewModel("repo", func() (Fleet, error) { return fleet, nil }, inRex)
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	// do runs an action's command and the reload that follows it.
	do := func(cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatal("no command")
		}
		_, next := m.Update(cmd())
		m.Update(next())
	}

	// The tree opens on the first voyage, with the governor one step up.
	if name, _ := selection(m); name != "solo" || m.on(governorRow) {
		t.Fatalf("first selection: %q, on the governor: %v", name, m.on(governorRow))
	}
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, " / filter\n\n Governor         ○ idle\n\n OLDER\n solo") || !strings.Contains(got, "/ filter · g governor · n new") {
		t.Errorf("view: %s", got)
	}
	press(m, "k")
	press(m, "k") // already at the top
	if name, role := selection(m); !m.on(governorRow) || name != "" || role != "" {
		t.Fatalf("after going up: on the governor %v, %q %q", m.on(governorRow), name, role)
	}
	// The keys that are a voyage's do nothing there.
	if press(m, "r") != nil || press(m, "d") != nil {
		t.Error("r and d act on the governor")
	}

	// Enter opens it, and a refresh keeps the selection on it.
	cmd := press(m, "enter")
	if got := m.View().Content; !strings.Contains(got, "Opening the governor…") {
		t.Errorf("busy: %s", got)
	}
	if press(m, "enter") != nil || press(m, "g") != nil {
		t.Error("one action at a time")
	}
	do(cmd)
	m.Update(m.refresh())
	if !m.on(governorRow) || strings.Join(calls, " ") != "open" {
		t.Errorf("after enter: on the governor %v, calls %v", m.on(governorRow), calls)
	}
	// A failure is said.
	fail = errors.New("no rex")
	do(press(m, "enter"))
	if got := m.View().Content; !strings.Contains(got, "Error: no rex") {
		t.Errorf("after a failure: %s", got)
	}
	fail = nil

	// c asks first, and only y ends the session.
	press(m, "c")
	if got := m.View().Content; !strings.Contains(got, "End the governor's session? The next one starts anew.") {
		t.Errorf("confirm: %s", got)
	}
	if press(m, "x") != nil {
		t.Error("any other key is a no")
	}
	press(m, "c")
	do(press(m, "y"))
	if got := m.View().Content; !strings.Contains(got, "The governor's session is ended.") || strings.Join(calls, " ") != "open open end" {
		t.Errorf("after c: %v, %s", calls, got)
	}

	// g opens it from anywhere, and takes the selection there.
	press(m, "j")
	press(m, "j")
	if name, role := selection(m); name != "solo" || role != "admiral" {
		t.Fatalf("back in the tree: %q %q", name, role)
	}
	do(press(m, "g"))
	if !m.on(governorRow) || strings.Join(calls, " ") != "open open end open" {
		t.Errorf("after g: on the governor %v, calls %v", m.on(governorRow), calls)
	}

	// The filter leaves the governor where it is, also when no voyage is
	// left; a new voyage takes the selection from it.
	press(m, "/")
	for _, r := range "zzz" {
		press(m, string(r))
	}
	press(m, "enter")
	if got := ansi.Strip(m.View().Content); !m.on(governorRow) || !strings.Contains(got, "0 of 3\n\n Governor         ○ idle") || !strings.Contains(got, "\n\n No voyages match.\n") {
		t.Errorf("filtered: on the governor %v, %s", m.on(governorRow), got)
	}
	press(m, "esc")
	m.Update(doneMsg{want: "group/one"})
	m.Update(m.reload())
	if name, _ := selection(m); name != "group/one" {
		t.Errorf("after a new voyage: %q", name)
	}

	// A governor that never started has nothing to end, and shows that
	// Enter would start it. Without voyages the selection is its line.
	governor = voyage.AgentView{Role: "governor", State: voyage.NotStarted}
	fleet = Fleet{Governor: &governor}
	m = NewModel("repo", func() (Fleet, error) { return fleet, nil }, inRex)
	m.Update(m.refresh())
	if got := ansi.Strip(m.View().Content); !m.on(governorRow) || !strings.Contains(got, " / filter\n\n Governor         ○ not started\n\n No voyages.\n") {
		t.Errorf("not started: on the governor %v, %s", m.on(governorRow), got)
	}
	press(m, "c")
	if m.mode != modeTree {
		t.Error("c asks about a governor that never started")
	}

	// Outside Rex the terminal attaches to the governor's session.
	m = NewModel("repo", func() (Fleet, error) { return fleet, nil }, Actions{Governor: inRex.Governor})
	m.Update(m.refresh())
	if _, attach := m.Update(press(m, "enter")()); attach == nil {
		t.Error("outside Rex, Enter attaches nothing")
	}

	// Without a governor the tree has no line and no key for one.
	m = NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{})
	m.Update(m.refresh())
	if got := m.View().Content; strings.Contains(got, "governor") || press(m, "g") != nil {
		t.Errorf("without a governor: %s", got)
	}
}

// shown is what the screen shows, without colours and without the spaces
// that fill a wrapped line out to the pane's width.
func shown(m *Model) string {
	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

func TestWelcome(t *testing.T) {
	// A repo without a fleet shows what setting one up writes, and Enter
	// does it. Nothing is asked beyond that: the tree comes next.
	set := false
	var fail error
	governor := voyage.AgentView{Role: "governor", State: voyage.NotStarted}
	m := NewModel("repo", func() (Fleet, error) {
		if !set {
			return Fleet{Fresh: true, Welcome: "This repo has no fleet yet. Enter sets one up:\n\n- Makes the folder.\n- Writes a file for each role, yours to edit: admiral, challenger and reviewer.\n\nNothing else changes."}, nil
		}
		return Fleet{Governor: &governor}, nil
	}, Actions{SetUp: func() (string, error) {
		set = fail == nil
		return "The fleet is ready.", fail
	}})
	m.Version = "f9ef119+dirty"
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
	// The build's version stands beside the logo, over the repo's name,
	// and a repo without a fleet has no filter. What setting up does is a
	// list, and an item's second line stands under its first word.
	if got := shown(m); !strings.Contains(got, " ┗┻┛ ┛┗┗┗┻┗┻┗┻  f9ef119+dirty\n repo\n\n This repo has no fleet yet. Enter sets one up:\n\n"+
		" - Makes the folder.\n"+
		" - Writes a file for each role, yours to edit: admiral,\n"+
		"   challenger and reviewer.\n\n"+
		" Nothing else changes.\n\n enter set up · q quit") ||
		strings.Contains(got, "/ filter") {
		t.Errorf("welcome: %s", got)
	}
	// The tree's keys have nothing to act on yet.
	for _, key := range []string{"n", "g", "/", "c", "d", "r", "j"} {
		if press(m, key) != nil || m.mode != modeTree {
			t.Errorf("%s at the welcome did something", key)
		}
	}
	for _, key := range []string{"q", "esc"} {
		if cmd := press(m, key); cmd == nil {
			t.Errorf("%s at the welcome does not quit", key)
		} else if _, quit := cmd().(tea.QuitMsg); !quit {
			t.Errorf("%s at the welcome does not quit", key)
		}
	}
	// A set-up that fails says so, and the welcome stays.
	do := func(cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatal("no command")
		}
		_, next := m.Update(cmd())
		if next != nil {
			m.Update(next())
		}
	}
	fail = errors.New("no room")
	cmd := press(m, "enter")
	if got := m.View().Content; !strings.Contains(got, "Setting up…") {
		t.Errorf("while setting up: %s", got)
	}
	do(cmd)
	if got := shown(m); !strings.Contains(got, "Error: no room\n enter set up") {
		t.Errorf("a set-up that failed: %s", got)
	}
	// One that works goes straight to the tree, with a line on what to do.
	fail = nil
	do(press(m, "enter"))
	if got := shown(m); m.fresh || !strings.Contains(got, " / filter\n\n Governor         ○ not started\n\n No voyages.\n\n The fleet is ready.\n") ||
		!strings.Contains(got, "g governor · n new") {
		t.Errorf("after the set-up: %s", got)
	}
}

func TestStaleBuild(t *testing.T) {
	// When a new build is installed over the one that draws the screen,
	// the screen says so, over whatever else it has to say.
	stale := false
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample(), Stale: stale}, nil }, Actions{})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	if got := m.View().Content; strings.Contains(got, "A new build") {
		t.Errorf("a build that is the installed one: %s", got)
	}
	// Without a version the logo stands alone.
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, " ┗┻┛ ┛┗┗┗┻┗┻┗┻\n repo\n\n") {
		t.Errorf("without a version: %s", got)
	}
	stale = true
	m.said = "Voyage one closed, worktree kept"
	m.Update(m.refresh())
	if got := shown(m); !strings.Contains(got, "\n A new build of Armada is installed. Quit with q and start it again.\n Voyage one closed, worktree kept\n ↑↓ move") {
		t.Errorf("a build that was replaced: %s", got)
	}
}

func TestNews(t *testing.T) {
	// What a new build did to the role files stands over the keys, with a
	// session on offer, until the user has gone through it or put it away.
	line, talk := "This build of Armada replaced admiral.md with its new default.", true
	var newsErr, discussErr, readErr error
	var calls []string
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{
		News: func() (string, bool, error) {
			calls = append(calls, "news")
			return line, talk, newsErr
		},
		Discuss: func() (*exec.Cmd, error) {
			calls = append(calls, "discuss")
			return exec.Command("true"), discussErr
		},
		Read: func() error {
			calls = append(calls, "read")
			return readErr
		},
	})
	// The news is had before the first load, which reads the files it may
	// have changed, and the refreshes start as before.
	_, tick := m.Update(m.Init()())
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	if tick == nil || !m.loaded || !slices.Equal(calls, []string{"news"}) {
		t.Fatalf("the start: loaded %v, calls %v", m.loaded, calls)
	}
	want := "\n This build of Armada replaced admiral.md with its new default.\n u goes through it with Claude · esc hides this\n\n ↑↓ move"
	if got := shown(m); !strings.Contains(got, want) {
		t.Errorf("the news: %s", got)
	}

	// u opens the session in this terminal. When it ends the news is
	// read, and asked for again: what still waits for the user stays.
	msg := press(m, "u")()
	session, ok := msg.(sessionMsg)
	if !ok || session.session.Path == "" {
		t.Fatalf("u: %T", msg)
	}
	if _, run := m.Update(msg); run == nil {
		t.Error("the session does not take the terminal")
	}
	line = "admiral.md has a new default that does not merge with your changes."
	_, after := m.Update(talkedMsg{})
	_, reload := m.Update(after())
	if reload == nil || !slices.Equal(calls, []string{"news", "discuss", "read", "news"}) || !strings.Contains(shown(m), "\n admiral.md has a new default that does not merge with your changes.\n u goes") {
		t.Errorf("after the session: calls %v\n%s", calls, shown(m))
	}
	// A session that ended badly is said, and so is a read that failed.
	readErr = errors.New("disk full")
	_, after = m.Update(talkedMsg{err: errors.New("exit status 1")})
	if !strings.Contains(shown(m), "Error: exit status 1") {
		t.Errorf("a session that failed: %s", shown(m))
	}
	m.Update(after())
	if got := shown(m); !strings.Contains(got, "Error: disk full") || strings.Contains(got, "u goes through") {
		t.Errorf("a read that failed: %s", got)
	}
	readErr = nil

	// A session that cannot start is said too.
	m.setNews(newsMsg{line: line, talk: true})
	discussErr = errors.New("nothing to go through")
	m.Update(press(m, "u")())
	if !strings.Contains(shown(m), "Error: nothing to go through") {
		t.Errorf("a session that cannot start: %s", shown(m))
	}

	// Esc takes a filter away first, then the news, and then quits.
	m.filter = "solo"
	press(m, "esc")
	if m.filter != "" || m.news == "" {
		t.Errorf("esc with a filter: filter %q, news %q", m.filter, m.news)
	}
	calls = nil
	hide := press(m, "esc")
	if m.news != "" || hide == nil || hide() != nil || !slices.Equal(calls, []string{"read"}) || strings.Contains(shown(m), "esc hides this") {
		t.Errorf("esc with news: %q, calls %v", m.news, calls)
	}
	if quit := press(m, "esc"); quit == nil {
		t.Error("esc with nothing to take away does not quit")
	} else if _, ok := quit().(tea.QuitMsg); !ok {
		t.Error("esc with nothing to take away does not quit")
	}
	// A read that fails when the news is put away is said.
	m.setNews(newsMsg{line: line, talk: true})
	readErr = errors.New("disk full")
	m.Update(press(m, "esc")())
	if !strings.Contains(shown(m), "Error: disk full") {
		t.Errorf("hiding with a read that failed: %s", shown(m))
	}

	// News with nothing to go through offers no session, and u does
	// nothing. News that cannot be had is an error, and the tree goes on.
	m.said = ""
	m.setNews(newsMsg{line: "This build of Armada marked admiral.md as a default.", talk: false})
	if got := shown(m); !strings.Contains(got, "as a default.\n esc hides this\n\n ↑↓ move") || press(m, "u") != nil {
		t.Errorf("news without a session: %s", got)
	}
	newsErr = errors.New("no record")
	m.Update(m.first())
	if got := shown(m); !strings.Contains(got, "Error: no record") || strings.Contains(got, "esc hides this") || !strings.Contains(got, "solo") {
		t.Errorf("news that cannot be had: %s", got)
	}
	// Without news nothing is shown, and u does nothing.
	quiet := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{})
	quiet.Update(quiet.Init()())
	if strings.Contains(shown(quiet), "esc hides") || press(quiet, "u") != nil {
		t.Error("a screen without news shows some")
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

// Showing a pane while an action runs leaves the action running, so no
// second one starts.
func TestPaneDuringAnAction(t *testing.T) {
	var fail error
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{
		Open:  func(name, role string) error { return fail },
		Close: func(name string) (string, error) { return "closed", nil },
	})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	press(m, "c")
	closing := press(m, "y")
	m.Update(press(m, "enter")())
	if m.busy == "" || press(m, "n") != nil {
		t.Errorf("the action is forgotten: %s", shown(m))
	}
	m.Update(closing())
	if m.busy != "" || !strings.Contains(shown(m), "closed") {
		t.Errorf("after the action: %s", shown(m))
	}
	// A pane that does not open is said, until one does.
	fail = exec.ErrNotFound
	m.Update(press(m, "enter")())
	if !strings.Contains(shown(m), "Error: ") {
		t.Errorf("a pane that fails: %s", shown(m))
	}
	fail = nil
	m.Update(press(m, "enter")())
	if strings.Contains(shown(m), "Error: ") {
		t.Errorf("a pane that opens: %s", shown(m))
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

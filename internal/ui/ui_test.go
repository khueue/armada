package ui

import (
	"errors"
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
		{Name: "solo", Active: now, Stage: voyage.StageBrief, Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Waiting, SessionID: "s1"},
			{Role: "challenger", State: voyage.NotStarted},
		}},
		{Name: "group/one", PR: 12, Active: now.Add(-time.Hour), Stage: voyage.StageReview, Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Idle, SessionID: "s2"},
			{Role: "reviewer", State: voyage.Working, SessionID: "s3", Since: now.Add(-12 * time.Minute)},
		}},
		{Name: "group/two", Active: now.Add(-48 * time.Hour), Stage: voyage.StageImplement, Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Stopped, SessionID: "s4"},
		}},
	}
}

func TestPlain(t *testing.T) {
	want := strings.Join([]string{
		"TODAY",
		"solo               brief  !",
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
	if got := ansi.Strip(Plain(sample(), now)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := Plain(nil, now); got != "No voyages.\n" {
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

func press(m *Model, key string) tea.Cmd {
	var msg tea.KeyPressMsg
	switch key {
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	default:
		msg = tea.KeyPressMsg{Code: rune(key[0]), Text: key}
	}
	_, cmd := m.Update(msg)
	return cmd
}

func TestModel(t *testing.T) {
	views := sample()
	// Every load returns fresh views, as the real loader does.
	m := NewModel("repo", func() ([]voyage.View, error) {
		fresh := make([]voyage.View, len(views))
		for i, v := range views {
			fresh[i] = v
			fresh[i].Agents = append([]voyage.AgentView(nil), v.Agents...)
		}
		return fresh, nil
	}, Actions{})
	if got := m.View().Content; !strings.Contains(got, "Loading") {
		t.Errorf("before the first load: %q", got)
	}
	m.Update(m.Init()())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})

	if name, role := m.selection(); name != "solo" || role != "" {
		t.Fatalf("first selection: %s %s", name, role)
	}
	press(m, "k") // already at the top
	press(m, "j")
	press(m, "j")
	if name, role := m.selection(); name != "group/one" || role != "" {
		t.Fatalf("after two steps: %s %s", name, role)
	}
	press(m, "j")
	press(m, "j")
	if name, role := m.selection(); name != "group/one" || role != "reviewer" {
		t.Fatalf("after four steps: %s %s", name, role)
	}
	if press(m, "enter") == nil {
		t.Error("enter on a working agent attaches")
	}

	// A refresh keeps the selection, also when lines are added above it.
	views[0].Agents[1].State = voyage.Idle
	m.Update(m.refresh())
	if name, role := m.selection(); name != "group/one" || role != "reviewer" {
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
	if name, role := m.selection(); name != "group/one" || role != "" {
		t.Fatalf("after the agent went: %s %s", name, role)
	}

	for range 10 {
		press(m, "j")
	}
	if name, role := m.selection(); name != "group/two" || role != "admiral" {
		t.Fatalf("at the bottom: %s %s", name, role)
	}
	if press(m, "enter") != nil {
		t.Error("enter on a stopped agent does nothing")
	}

	// A small window scrolls to the selection.
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	if got := ansi.Strip(m.View().Content); strings.Contains(got, "solo") || !strings.Contains(got, "two") {
		t.Errorf("small window: %s", got)
	}

	if press(m, "q") == nil {
		t.Error("q quits")
	}
}

func TestModelErrorAndEmpty(t *testing.T) {
	m := NewModel("repo", func() ([]voyage.View, error) { return nil, errors.New("boom") }, Actions{})
	m.Update(m.refresh())
	if got := m.View().Content; !strings.Contains(got, "boom") {
		t.Errorf("error: %q", got)
	}
	if press(m, "enter") != nil {
		t.Error("enter with nothing selected does nothing")
	}

	m = NewModel("repo", func() ([]voyage.View, error) { return nil, nil }, Actions{})
	m.Update(m.refresh())
	if got := m.View().Content; !strings.Contains(got, "No voyages.") {
		t.Errorf("empty: %q", got)
	}
}

func TestModelInRex(t *testing.T) {
	var opened []string
	fail := false
	m := NewModel("repo", func() ([]voyage.View, error) { return sample(), nil }, Actions{Open: func(name, role string) error {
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
	m := NewModel("repo", func() ([]voyage.View, error) { return views, nil },
		Actions{
			New: func(name string) (string, string, error) {
				said, err := act("new")(name)
				if name == "" {
					name = "261215-104230"
				}
				return name, said, err
			},
			Close: act("close"), Resume: act("resume"), Remove: act("remove"),
			Ask: func(name string) (string, error) { return "Remove " + name + " for good? Lost: the brief.", askFail },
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

	// New: type a name, fix a typo, start, and land on the new voyage.
	press(m, "n")
	for _, key := range []string{"a", "x"} {
		press(m, key)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	press(m, "b")
	if got := m.View().Content; !strings.Contains(got, "New voyage: ab") {
		t.Errorf("typing: %s", got)
	}
	views = append([]voyage.View{{Name: "ab", Stage: voyage.StageBrief, Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Working}}}}, views...)
	cmd := press(m, "enter")
	if got := m.View().Content; !strings.Contains(got, "Starting ab…") {
		t.Errorf("busy: %s", got)
	}
	if press(m, "r") != nil {
		t.Error("one action at a time")
	}
	do(cmd)
	if name, _ := m.selection(); name != "ab" {
		t.Errorf("selected after new: %s", name)
	}
	if got := m.View().Content; !strings.Contains(got, "new done") {
		t.Errorf("after new: %s", got)
	}

	// Without a name the voyage starts under its id. Esc starts nothing.
	views = append([]voyage.View{{Name: "261215-104230", Stage: voyage.StageBrief, Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Working}}}}, views...)
	press(m, "n")
	do(press(m, "enter"))
	if name, _ := m.selection(); name != "261215-104230" {
		t.Errorf("selected after new without a name: %s", name)
	}
	press(m, "j")
	press(m, "j")
	press(m, "n")
	press(m, "z")
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := m.View().Content; strings.Contains(got, "New voyage") {
		t.Errorf("after esc: %s", got)
	}

	// Close asks first.
	press(m, "c")
	if got := m.View().Content; !strings.Contains(got, "Close ab?") {
		t.Errorf("confirm: %s", got)
	}
	if press(m, "n") != nil {
		t.Error("any other key is a no")
	}
	press(m, "c")
	do(press(m, "y"))

	// Remove asks what the action says, and only y removes.
	m.Update(press(m, "d")())
	if got := m.View().Content; !strings.Contains(got, "Remove ab for good? Lost: the brief.") {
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
	if got := strings.Join(calls, ", "); got != "new ab, new , close ab, remove ab, resume ab" {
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
	m := NewModel("repo", func() ([]voyage.View, error) { return sample(), nil }, Actions{})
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
	if !strings.Contains(got, "↑↓ move · enter attach · n new") || !strings.Contains(got, "c close · r resume · d remove") || strings.Contains(got, "n new · c close") {
		t.Errorf("narrow screen: %s", got)
	}
}

func TestClosedVoyage(t *testing.T) {
	views := []voyage.View{{Name: "old", PR: 5, Stage: voyage.StageDone, Closed: true, Agents: []voyage.AgentView{
		{Role: "admiral", State: voyage.Stopped, SessionID: "s"},
	}}}
	if got := ansi.Strip(Plain(views, now)); got != "OLDER\nold  PR #5  done\n" {
		t.Errorf("got %q", got)
	}
	// Closed voyages are a line each, with nothing between them; an empty
	// line parts an open voyage from them.
	views = append(views,
		voyage.View{Name: "older", Stage: voyage.StageDone, Closed: true},
		voyage.View{Name: "open", Stage: voyage.StageReview, Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Asking, SessionID: "a"},
			{Role: "reviewer", State: voyage.Reported, SessionID: "b"},
		}})
	want := "OLDER\nold    PR #5  done\nolder         done\n\nopen          review\n├─ admiral       ? asking\n└─ reviewer      ✓ reported\n"
	if got := ansi.Strip(Plain(views, now)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSelectionBar(t *testing.T) {
	m := NewModel("repo", func() ([]voyage.View, error) { return sample(), nil }, Actions{})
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
	m := NewModel("repo", func() ([]voyage.View, error) { return sample(), nil }, Actions{})
	m.Update(m.refresh())
	if name, _ := m.selection(); name != "solo" {
		t.Fatalf("the first voyage is selected, not the heading: %s", name)
	}
	for range 5 {
		press(m, "j")
	}
	// Past the empty line and the "OLDER" heading.
	if name, role := m.selection(); name != "group/two" || role != "" {
		t.Errorf("after five steps: %s %s", name, role)
	}
	press(m, "k")
	if name, role := m.selection(); name != "group/one" || role != "reviewer" {
		t.Errorf("back up: %s %s", name, role)
	}
}

func TestRefreshKeepsGoing(t *testing.T) {
	loads := 0
	m := NewModel("repo", func() ([]voyage.View, error) {
		loads++
		return sample(), nil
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

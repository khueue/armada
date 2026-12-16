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
		{Name: "solo", Active: now, Stage: "plan", Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Waiting, SessionID: "s1"},
			{Role: "challenger", State: voyage.NotStarted},
		}},
		{Name: "group/one", PR: 12, Active: now.Add(-time.Hour), Stage: "review", Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Idle, SessionID: "s2"},
			{Role: "reviewer", State: voyage.Working, SessionID: "s3", Since: now.Add(-12 * time.Minute)},
		}},
		{Name: "group/two", Active: now.Add(-48 * time.Hour), Stage: "implement", Agents: []voyage.AgentView{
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
	views = append([]voyage.View{{Name: "261215-104230", Stage: "plan", Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Working}}}}, views...)
	cmd := press(m, "n")
	if got := m.View().Content; !strings.Contains(got, "Starting a voyage…") {
		t.Errorf("busy: %s", got)
	}
	if press(m, "r") != nil || press(m, "n") != nil {
		t.Error("one action at a time")
	}
	do(cmd)
	if name, _ := m.selection(); name != "261215-104230" {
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
	if !strings.Contains(got, "/ filter · n new · c close") || !strings.Contains(got, "r resume · d delete · q quit") || strings.Contains(got, "enter attach · / filter") {
		t.Errorf("narrow screen: %s", got)
	}
}

// A voyage whose roles name no stage has none on its line.
func TestNoStage(t *testing.T) {
	views := []voyage.View{{Name: "bare", Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Waiting, SessionID: "s"}}}}
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != "OLDER\nbare  !\n└─ admiral       ! waiting for you\n" {
		t.Errorf("got %q", got)
	}
}

func TestClosedVoyage(t *testing.T) {
	views := []voyage.View{{Name: "old", PR: 5, Stage: voyage.StageDone, Closed: true, Agents: []voyage.AgentView{
		{Role: "admiral", State: voyage.Stopped, SessionID: "s"},
	}}}
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != "OLDER\nold  PR #5  done\n" {
		t.Errorf("got %q", got)
	}
	// Closed voyages are a line each, with nothing between them; an empty
	// line parts an open voyage from them.
	views = append(views,
		voyage.View{Name: "older", Stage: voyage.StageDone, Closed: true},
		voyage.View{Name: "open", Stage: "review", Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Asking, SessionID: "a"},
			{Role: "reviewer", State: voyage.Reported, SessionID: "b"},
		}})
	want := "OLDER\nold    PR #5  done\nolder         done\n\nopen          review\n├─ admiral       ? asking\n└─ reviewer      ✓ reported\n"
	if got := ansi.Strip(Plain(Fleet{Voyages: views}, now)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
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
	if name, role := m.selection(); name != "group/one" || role != "" {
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
	if name, role := m.selection(); name != "group/one" || role != "admiral" {
		t.Errorf("down: %s %s", name, role)
	}
	press(m, "up")
	if name, role := m.selection(); name != "group/one" || role != "" {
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
	if name, role := m.selection(); name != "group/one" || role != "admiral" {
		t.Errorf("j under a kept filter: %s %s", name, role)
	}
	press(m, "c")
	if got := shown(); !strings.Contains(got, "Close group/one?") {
		t.Errorf("c under a kept filter: %s", got)
	}
	press(m, "x")

	// A refresh keeps the filter and the selection.
	views = append(views, voyage.View{Name: "zone", Stage: voyage.StageDone, Closed: true})
	m.Update(m.refresh())
	if got := shown(); !strings.Contains(got, "2 of 4") || !strings.Contains(got, "zone") || strings.Contains(got, "solo") {
		t.Errorf("after a refresh: %s", got)
	}
	if name, role := m.selection(); name != "group/one" || role != "admiral" {
		t.Errorf("after a refresh: %s %s", name, role)
	}

	// Esc takes the filter away before it quits.
	if press(m, "esc") != nil {
		t.Error("esc quits with a filter set")
	}
	if got := shown(); !strings.Contains(got, " / filter\n") || !strings.Contains(got, "solo") {
		t.Errorf("after esc: %s", got)
	}
	if name, role := m.selection(); name != "group/one" || role != "admiral" {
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
		if name, _ := m.selection(); len(m.views) != 1 || name != want {
			t.Errorf("%q leaves %d voyages, the first %s", filter, len(m.views), name)
		}
		press(m, "esc")
		if got := shown(); !strings.Contains(got, " / filter\n") || len(m.views) != 4 {
			t.Errorf("after esc in the bar: %s", got)
		}
	}

	// Letters out of their order find no name, and a stage or a pull
	// request is not found by scattered letters.
	for _, filter := range []string{"eno", "pa", "p1", "gpn plan"} {
		press(m, "/")
		typeIn(filter)
		if len(m.views) != 0 {
			t.Errorf("%q leaves %d voyages", filter, len(m.views))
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
		views = append(views, voyage.View{Name: name, Stage: "plan", Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Working}}})
		_, reload := m.Update(press(m, "n")())
		m.Update(reload())
	}
	press(m, "/")
	typeIn("group")
	press(m, "enter")
	start("docs")
	if name, _ := m.selection(); name != "docs" || !strings.Contains(shown(), " / filter\n") {
		t.Errorf("a new voyage outside the filter: %s", shown())
	}
	press(m, "/")
	typeIn("group")
	press(m, "enter")
	start("group/three")
	if name, _ := m.selection(); name != "group/three" || !strings.Contains(shown(), " / group  3 of 6\n") {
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
	if name, _ := m.selection(); name != "solo" || m.onGovernor() {
		t.Fatalf("first selection: %q, on the governor: %v", name, m.onGovernor())
	}
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, " / filter\n\n Governor         ○ idle\n\n OLDER\n solo") || !strings.Contains(got, "/ filter · g governor · n new") {
		t.Errorf("view: %s", got)
	}
	press(m, "k")
	press(m, "k") // already at the top
	if name, role := m.selection(); !m.onGovernor() || name != "" || role != "" {
		t.Fatalf("after going up: on the governor %v, %q %q", m.onGovernor(), name, role)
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
	if !m.onGovernor() || strings.Join(calls, " ") != "open" {
		t.Errorf("after enter: on the governor %v, calls %v", m.onGovernor(), calls)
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
	if name, role := m.selection(); name != "solo" || role != "admiral" {
		t.Fatalf("back in the tree: %q %q", name, role)
	}
	do(press(m, "g"))
	if !m.onGovernor() || strings.Join(calls, " ") != "open open end open" {
		t.Errorf("after g: on the governor %v, calls %v", m.onGovernor(), calls)
	}

	// The filter leaves the governor where it is, also when no voyage is
	// left; a new voyage takes the selection from it.
	press(m, "/")
	for _, r := range "zzz" {
		press(m, string(r))
	}
	press(m, "enter")
	if got := ansi.Strip(m.View().Content); !m.onGovernor() || !strings.Contains(got, "0 of 3\n\n Governor         ○ idle") || !strings.Contains(got, "\n\n No voyages match.\n") {
		t.Errorf("filtered: on the governor %v, %s", m.onGovernor(), got)
	}
	press(m, "esc")
	m.Update(doneMsg{want: "group/one"})
	m.Update(m.reload())
	if name, _ := m.selection(); name != "group/one" {
		t.Errorf("after a new voyage: %q", name)
	}

	// A governor that never started has nothing to end, and shows that
	// Enter would start it. Without voyages the selection is its line.
	governor = voyage.AgentView{Role: "governor", State: voyage.NotStarted}
	fleet = Fleet{Governor: &governor}
	m = NewModel("repo", func() (Fleet, error) { return fleet, nil }, inRex)
	m.Update(m.refresh())
	if got := ansi.Strip(m.View().Content); !m.onGovernor() || !strings.Contains(got, " / filter\n\n Governor         ○ not started\n\n No voyages.\n") {
		t.Errorf("not started: on the governor %v, %s", m.onGovernor(), got)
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

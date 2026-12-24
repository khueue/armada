package ui

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/khueue/armada/internal/voyage"
)

// goTo moves the selection with the keys to the voyage's line, from the top
// down, and with right on to the agent's when a role is given.
func goTo(t *testing.T, m *Model, name, role string) {
	t.Helper()
	press(m, "h") // out of a voyage's agents, where up and down stay
	for range 50 {
		press(m, "k")
	}
	for range 50 {
		if r := m.current(); r.kind == voyageRow && r.voyage.Name == name {
			break
		}
		press(m, "j")
	}
	if role != "" {
		press(m, "l")
		for range 50 {
			if m.current().role == role {
				break
			}
			press(m, "j")
		}
	}
	if got, gotRole := selection(m); got != name || gotRole != role {
		t.Fatalf("went to %s %s, not %s %s", got, gotRole, name, role)
	}
}

// press sends a key: one of the named ones, or a character.
func press(m *Model, key string) tea.Cmd {
	msg := tea.KeyPressMsg{Code: rune(key[0]), Text: key}
	if code, named := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "backspace": tea.KeyBackspace, "up": tea.KeyUp, "down": tea.KeyDown,
		"left": tea.KeyLeft, "right": tea.KeyRight,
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
	press(m, "j") // past solo's agents
	if name, role := selection(m); name != "group/one" || role != "" {
		t.Fatalf("after a step: %s %s", name, role)
	}
	press(m, "l")
	press(m, "j")
	if name, role := selection(m); name != "group/one" || role != "surveyor" {
		t.Fatalf("in the voyage and a step down: %s %s", name, role)
	}
	if press(m, "enter") == nil {
		t.Error("enter on a working agent attaches")
	}

	// A refresh keeps the selection, also when lines are added above it.
	views[0].Agents[1].State = voyage.Idle
	m.Update(m.refresh())
	if name, role := selection(m); name != "group/one" || role != "surveyor" {
		t.Fatalf("after a refresh: %s %s", name, role)
	}
	// The logo's lines go from light to deep blue.
	if top := strings.SplitN(m.View().Content, "\n", 4); !strings.Contains(top[0], "38;5;81") ||
		!strings.Contains(top[1], "38;5;75") || !strings.Contains(top[2], "38;5;69") {
		t.Errorf("the logo's colours: %q", top[:3])
	}
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, "surveyor      ● working") ||
		!strings.HasPrefix(got, "           ┓\n ┏┓┏┓┏┳┓┏┓┏┫┏┓\n ┗┻┛ ┛┗┗┗┻┗┻┗┻\n repo: repo\n\n") {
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
	if name, role := selection(m); name != "group/two" || role != "" {
		t.Fatalf("at the bottom: %s %s", name, role)
	}
	press(m, "l")
	if name, role := selection(m); name != "group/two" || role != "admiral" {
		t.Fatalf("in the last voyage: %s %s", name, role)
	}
	// Enter on a voyage whose admiral does not run resumes it first.
	if press(m, "enter") == nil || m.busy != "Resuming group/two…" {
		t.Errorf("enter on a stopped admiral: %q", m.busy)
	}
	m.busy = ""

	// A small window scrolls to the selection, and one too small for the
	// tree still shows the selected line.
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 14})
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
	press(m, "l")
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
			Pause: act("pause"), Resume: act("resume"), Delete: act("delete"),
			AskDelete: func(name string) (string, error) {
				return "Delete " + name + " for good? This goes:\n  - plan.md\nStays: PR #3.", askFail
			},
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
	views = append([]voyage.View{{ID: "261215-104230", Name: "261215-104230", Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Working}}}}, views...)
	cmd := press(m, "n")
	if got := m.View().Content; !strings.Contains(got, "Starting a voyage…") {
		t.Errorf("busy: %s", got)
	}
	if press(m, "p") != nil || press(m, "n") != nil {
		t.Error("one action at a time")
	}
	do(cmd)
	if name, _ := selection(m); name != "261215-104230" {
		t.Errorf("selected after new: %s", name)
	}
	if got := m.View().Content; !strings.Contains(got, "new done") {
		t.Errorf("after new: %s", got)
	}

	// Pause asks first.
	press(m, "p")
	if got := m.View().Content; !strings.Contains(got, "Pause 261215-104230?") {
		t.Errorf("confirm: %s", got)
	}
	if press(m, "n") != nil {
		t.Error("any other key is a no")
	}
	press(m, "p")
	do(press(m, "y"))

	// Delete asks what the action says, a line each, and only y deletes.
	m.Update(press(m, "d")())
	if got := trimmed(m); !strings.Contains(got, " Delete 261215-104230 for good? This goes:\n   - plan.md\n Stays: PR #3.\n y yes") {
		t.Errorf("delete question: %s", got)
	}
	if press(m, "x") != nil {
		t.Error("any other key is a no")
	}
	m.Update(press(m, "d")())
	do(press(m, "y"))
	askFail = errors.New("not there")
	do(press(m, "d"))
	if got := m.View().Content; !strings.Contains(got, "Error: not there") {
		t.Errorf("delete that cannot be asked: %s", got)
	}

	// Enter on a paused voyage resumes it, and an action that fails.
	views[0].State, views[0].NeedsResume = voyage.Paused, true
	m.Update(m.refresh())
	fail = errors.New("boom")
	do(press(m, "enter"))
	if got := m.View().Content; !strings.Contains(got, "Error: boom") {
		t.Errorf("after a failure: %s", got)
	}
	if got := strings.Join(calls, ", "); got != "new , pause 261215-104230, delete 261215-104230, resume 261215-104230" {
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
	m.Update(tea.WindowSizeMsg{Width: 33, Height: 40})
	got := ansi.Strip(m.View().Content)
	if !strings.Contains(got, "   ├─ admiral       ○ idle\n") || !strings.Contains(got, "└─ admiral       ◆ awaiting y…") {
		t.Errorf("lines that fit stay, longer ones are cut: %s", got)
	}
	m.Update(tea.WindowSizeMsg{Width: 21, Height: 40})
	m.Update(doneMsg{said: "Voyage solo paused, nothing lost"})
	if narrow := ansi.Strip(m.View().Content); !strings.Contains(narrow, "└─ admiral       …") || !strings.Contains(narrow, " ✓ Voyage solo") || !strings.Contains(narrow, "\n   paused, nothing") {
		t.Errorf("a narrow pane cuts lines and wraps the message: %s", narrow)
	}
	if !strings.Contains(got, "\n nav:       ↑↓←→ move\n            enter attach\n") || !strings.Contains(got, "\n voyage:    n new · s shell\n            c path · p pause\n            a archive · f forget\n            d delete") {
		t.Errorf("narrow screen: %s", got)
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

// The governor has a line of its own over the voyages. It is opened like
// an agent, from its line or with g from anywhere; p pauses it, and d
// ends a paused one's session.
func TestGovernor(t *testing.T) {
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g-full"}
	fleet := Fleet{Governor: &governor, Voyages: sample()}

	// Its state stands in the agents' column.
	if got := ansi.Strip(Plain(fleet, now)); !strings.HasPrefix(got, "governor         ○ idle\n\nTODAY\nsolo\n└─ admiral       ◆ awaiting you\n") {
		t.Errorf("plain: %s", got)
	}
	if got := ansi.Strip(Plain(Fleet{Governor: &governor}, now)); got != "governor         ○ idle\n\nNo voyages.\n" {
		t.Errorf("plain without voyages: %q", got)
	}
	// One whose guide has changed since it read it says so on its line.
	old := governor
	old.OldGuide = true
	if got := ansi.Strip(Plain(Fleet{Governor: &old}, now)); got != "governor         ○ idle  old guide\n\nNo voyages.\n" {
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
		PauseGovernor: func() (string, error) {
			calls = append(calls, "pause")
			return "The governor is paused.", nil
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
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, "\n   governor         ○ idle\n\n / filter\n\n OLDER\n   solo") || !strings.Contains(got, "\n nav:       ↑↓←→ move · enter open · / filter · ? keys · v verbose · q/esc quit\n governor:  g open · s shell · c path · p pause · d end\n voyage:    n new · s shell · c path · p pause") {
		t.Errorf("view: %s", got)
	}
	press(m, "k")
	press(m, "k") // already at the top
	if name, role := selection(m); !m.on(governorRow) || name != "" || role != "" {
		t.Fatalf("after going up: on the governor %v, %q %q", m.on(governorRow), name, role)
	}
	// The keys that are a voyage's alone do nothing there, and d says that
	// a governor that runs is paused first.
	if press(m, "a") != nil || press(m, "f") != nil || press(m, "d") != nil || m.mode != modeTree {
		t.Error("a, f or d act on the governor")
	}
	if got := shown(m); !strings.Contains(got, "Error: the governor runs: pause it first") {
		t.Errorf("d on a governor that runs: %s", got)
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

	// p asks first, and only y pauses it.
	press(m, "p")
	if got := shown(m); !strings.Contains(got, "Pause the governor? Its session stops, and Enter brings it back with its conversation.") {
		t.Errorf("confirm the pause: %s", got)
	}
	if press(m, "x") != nil {
		t.Error("any other key is a no")
	}
	press(m, "p")
	do(press(m, "y"))
	if got := shown(m); !strings.Contains(got, "The governor is paused.") || strings.Join(calls, " ") != "open open pause" {
		t.Errorf("after p: %v, %s", calls, got)
	}

	// A paused one is not paused again, and d asks first, and only y ends
	// its session.
	governor.State = voyage.Stopped
	m.Update(m.refresh())
	if press(m, "p"); m.mode != modeTree || !strings.Contains(shown(m), "Error: the governor is paused already: Enter brings it back") {
		t.Errorf("p on a paused governor: %s", shown(m))
	}
	press(m, "d")
	if got := shown(m); !strings.Contains(got, "End the governor's session? The next one starts anew.") {
		t.Errorf("confirm the end: %s", got)
	}
	do(press(m, "y"))
	if got := shown(m); !strings.Contains(got, "The governor's session is ended.") || strings.Join(calls, " ") != "open open pause end" {
		t.Errorf("after d: %v, %s", calls, got)
	}
	governor.State = voyage.Idle
	m.Update(m.refresh())

	// g opens it from anywhere, and takes the selection there.
	press(m, "j")
	press(m, "l")
	if name, role := selection(m); name != "solo" || role != "admiral" {
		t.Fatalf("back in the tree: %q %q", name, role)
	}
	do(press(m, "g"))
	if !m.on(governorRow) || strings.Join(calls, " ") != "open open pause end open" {
		t.Errorf("after g: on the governor %v, calls %v", m.on(governorRow), calls)
	}

	// The filter leaves the governor where it is, also when no voyage is
	// left; a new voyage takes the selection from it.
	press(m, "/")
	for _, r := range "zzz" {
		press(m, string(r))
	}
	press(m, "enter")
	if got := ansi.Strip(m.View().Content); !m.on(governorRow) || !strings.Contains(got, "\n   governor         ○ idle") || !strings.Contains(got, "\n\n / zzz  0 of 3\n\n No voyages match.\n") {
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
	if got := ansi.Strip(m.View().Content); !m.on(governorRow) || !strings.Contains(got, "\n   governor         ○ not started\n\n / filter\n\n No voyages.\n") {
		t.Errorf("not started: on the governor %v, %s", m.on(governorRow), got)
	}
	press(m, "p")
	press(m, "d")
	if m.mode != modeTree || strings.Contains(shown(m), "Error") {
		t.Errorf("p or d asks about a governor that never started: %s", shown(m))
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
			return Fleet{Fresh: true, Welcome: "This repo has no fleet yet. Enter sets one up:\n\n- Makes the folder.\n- Writes a file for each role, yours to edit: admiral, mutineer and surveyor.\n\nNothing else changes."}, nil
		}
		return Fleet{Governor: &governor}, nil
	}, Actions{SetUp: func() (string, error) {
		set = fail == nil
		return "The fleet is ready.", fail
	}})
	m.Version = "f9ef119+"
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 30})
	// The build's version stands in the logo's top left, before the stem of
	// the d, and a repo without a fleet has no filter. What setting up does is a
	// list, and an item's second line stands under its first word.
	if got := shown(m); !strings.Contains(got, " f9ef119+  ┓\n ┏┓┏┓┏┳┓┏┓┏┫┏┓\n ┗┻┛ ┛┗┗┗┻┗┻┗┻\n repo: repo\n\n This repo has no fleet yet. Enter sets one up:\n\n"+
		" - Makes the folder.\n"+
		" - Writes a file for each role, yours to edit: admiral,\n"+
		"   mutineer and surveyor.\n\n"+
		" Nothing else changes.\n\n enter set up · q/esc quit") ||
		strings.Contains(got, "/ filter") {
		t.Errorf("welcome: %s", got)
	}
	// A version too long for the room before the stem is cut.
	m.Version = "v1.10.0-rc.1"
	if got := shown(m); !strings.Contains(got, " v1.10.0-… ┓\n ┏┓") {
		t.Errorf("a long version: %s", got)
	}
	// The tree's keys have nothing to act on yet.
	for _, key := range []string{"n", "g", "/", "s", "c", "d", "r", "j"} {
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
	if got := shown(m); !strings.Contains(got, " ✗ Error: no room\n\n enter set up") {
		t.Errorf("a set-up that failed: %s", got)
	}
	// One that works goes straight to the tree, with a line on what to do.
	fail = nil
	do(press(m, "enter"))
	if got := shown(m); m.fresh || !strings.Contains(got, "\n   governor         ○ not started\n\n / filter\n\n No voyages.\n\n ✓ The fleet is ready.\n\n") ||
		!strings.Contains(got, "governor:  g open · s shell · c path · p pause · d end") {
		t.Errorf("after the set-up: %s", got)
	}
}

// Showing a pane while an action runs leaves the action running, so no
// second one starts.
func TestPaneDuringAnAction(t *testing.T) {
	var fail error
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{
		Open:  func(name, role string) error { return fail },
		Pause: func(name string) (string, error) { return "closed", nil },
	})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	// Enter says what it does while it does it, and one voyage is shown at
	// a time.
	opening := press(m, "enter")
	if got := shown(m); !strings.Contains(got, "\n Opening solo…") || press(m, "enter") != nil {
		t.Errorf("enter says nothing, or runs twice: %s", got)
	}
	m.Update(opening())
	if got := shown(m); strings.Contains(got, "Opening") || !strings.Contains(got, "nav:") {
		t.Errorf("after the opening: %s", got)
	}
	// Beside an action, both are said.
	press(m, "p")
	closing := press(m, "y")
	opening = press(m, "enter")
	if got := shown(m); !strings.Contains(got, "\n Pausing solo…\n Opening solo…") {
		t.Errorf("an opening beside an action: %s", got)
	}
	m.Update(opening())
	if m.busy == "" || press(m, "n") != nil || strings.Contains(shown(m), "Opening") {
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

// ? lists the keys with what each does, and ? folds them again.
func TestExplainedKeys(t *testing.T) {
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"}
	load := func() (Fleet, error) { return Fleet{Governor: &governor, Voyages: closedViews(10)}, nil }
	m := NewModel("infra", load, Actions{Open: func(string, string) error { return nil }})
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 60})
	m.Update(m.refresh())
	if got := shown(m); !strings.Contains(got, "? keys") || !strings.Contains(got, "q/esc quit") || strings.Contains(got, "for good") {
		t.Errorf("the short keys: %s", got)
	}
	press(m, "?")
	got := shown(m)
	for _, want := range []string{"\n d      delete an archived voyage for good: ", "\n enter  show the voyage's agents", "\n p      pause the voyage: ", "\n ?      show or hide this list of the keys.", "\n v      show or hide the details of the voyages and the"} {
		if !strings.Contains(got, want) {
			t.Errorf("the explained keys lack %q: %s", want, got)
		}
	}
	for line := range strings.SplitSeq(got, "\n") {
		if ansi.StringWidth(line) > 60 {
			t.Errorf("wider than the pane: %q", line)
		}
	}
	// Enter, p and d do other things on other lines.
	press(m, "up")
	if got := shown(m); !m.on(governorRow) || !strings.Contains(got, "enter  show the governor") || !strings.Contains(got, "p      pause the governor") || !strings.Contains(got, "d      end a paused governor's session") {
		t.Errorf("on the governor: %s", got)
	}
	for range 5 {
		press(m, "down")
	}
	if got := shown(m); !m.on(foldRow) || !strings.Contains(got, "enter  show the archived voyages") {
		t.Errorf("on the fold: %s", got)
	}
	press(m, "enter")
	if got := shown(m); !strings.Contains(got, "enter  fold the archived voyages") {
		t.Errorf("on the open fold: %s", got)
	}

	// The tree takes the room first, as with the short keys, and the list
	// gets what is left, cut with a line that says so.
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 50})
	if got := shown(m); strings.Count(got, "\n") >= 50 || !strings.Contains(got, "\n   open\n") || !strings.Contains(got, "c09") ||
		!strings.Contains(got, "\n ↑↓     move") || !strings.HasSuffix(strings.TrimRight(got, "\n"), "…") {
		t.Errorf("in a pane too low for the list: %s", got)
	}
	// With no room left for the list, the short keys stand in its place,
	// and the tree keeps its selected line.
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 17})
	if got := shown(m); strings.Count(got, "\n") >= 17 || !strings.Contains(got, "ARCHIVED (10)") || !strings.Contains(got, "? keys") || strings.Contains(got, "…") {
		t.Errorf("in a low pane: %s", got)
	}

	// Esc leaves the list open: with nothing to clear or hide it quits, and
	// only ? folds the keys.
	if cmd := press(m, "esc"); cmd == nil || !m.switches.Keys {
		t.Errorf("esc with the keys listed: %v, %v", cmd, m.switches)
	}
	press(m, "?")
	if m.switches.Keys || strings.Contains(shown(m), "for good") || !strings.Contains(shown(m), "? keys") {
		t.Errorf("after ?: %s", shown(m))
	}

	// Outside Rex Enter attaches, and a filter is cleared with Esc.
	m = NewModel("infra", load, Actions{})
	m.Update(m.refresh())
	m.filter = "open"
	m.show()
	if got := shown(m); !strings.Contains(got, "esc clear") || strings.Contains(got, "q/esc") {
		t.Errorf("under a filter: %s", got)
	}
	press(m, "?")
	if got := shown(m); !strings.Contains(got, "enter  attach this terminal to the agent") || !strings.Contains(got, "esc    step back: clear how the last action went, clear") {
		t.Errorf("outside Rex: %s", got)
	}
	press(m, "up")
	if got := shown(m); !strings.Contains(got, "enter  attach this terminal to the governor") {
		t.Errorf("the governor outside Rex: %s", got)
	}
}

// Outside Rex there is nothing to attach to for an agent whose session is
// gone.
func TestAttachToAGoneSession(t *testing.T) {
	agent := voyage.AgentView{Role: "surveyor", State: voyage.Stopped, SessionID: "r"}
	load := func() (Fleet, error) {
		return Fleet{Voyages: []voyage.View{{ID: "one", Name: "one", Active: time.Now(), Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Idle, SessionID: "a"}, agent,
		}}}}, nil
	}
	m := NewModel("infra", load, Actions{})
	m.Update(m.refresh())
	press(m, "right")
	press(m, "down")
	if m.current().role != "surveyor" {
		t.Fatalf("selected: %+v", m.current().spot)
	}
	if cmd := press(m, "enter"); cmd != nil {
		t.Error("attached to a session that is gone")
	}
	agent.State = voyage.Idle
	m.Update(m.refresh())
	if cmd := press(m, "enter"); cmd == nil {
		t.Error("did not attach to a session that runs")
	}
}

// Outside Rex a resume that leaves an agent behind attaches all the same: to
// the selected agent when it runs, and to the admiral when the selected one
// is left behind. What went wrong is still said after the session.
func TestAttachWithoutAnAgent(t *testing.T) {
	left := voyage.NotBack{Roles: []string{"surveyor"}, Err: errors.New("surveyor: off")}
	v := voyage.View{ID: "one", Name: "one", Active: time.Now(), NeedsResume: true, Agents: []voyage.AgentView{
		{Role: "admiral", State: voyage.Idle, SessionID: "a"},
		{Role: "surveyor", State: voyage.Stopped, SessionID: "r"},
		{Role: "shipwright", State: voyage.Working, SessionID: "s"},
		{Role: "scribe", State: voyage.Stopped, SessionID: "c"},
	}}
	for _, c := range []struct {
		role string
		err  error
		want string
	}{
		{"", left, "a"},
		{"surveyor", left, "a"},
		{"shipwright", left, "s"},
		{"scribe", left, ""},
		{"", errors.New("no branch"), ""},
		{"", nil, ""},
	} {
		m := NewModel("infra", func() (Fleet, error) { return Fleet{Voyages: []voyage.View{v}}, nil }, Actions{
			Resume: func(string) (string, error) { return "resumed", c.err },
		})
		m.Update(m.refresh())
		goTo(t, m, "one", c.role)
		done := press(m, "enter")().(doneMsg)
		if done.attach != c.want {
			t.Errorf("on %q after %v: attaches to %q, want %q", c.role, c.err, done.attach, c.want)
		}
		m.Update(done)
		m.Update(done.back(nil))
		if got := shown(m); c.err != nil && !strings.Contains(got, "✗ Error: "+c.err.Error()) {
			t.Errorf("after the session: %s", got)
		}
	}

	// An admiral that did not run before the resume is not attached to yet.
	v.Agents[0].State = voyage.Stopped
	if got := without(v, v.Agents[0], left); got != "" {
		t.Errorf("attaches to an admiral that did not run: %q", got)
	}
}

// A governor that did not open is not attached to, though it has a session.
func TestNoAttachToAGovernorThatFailed(t *testing.T) {
	fail := errors.New("not saved")
	m := NewModel("infra", func() (Fleet, error) {
		return Fleet{Governor: &voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"}}, nil
	}, Actions{
		Governor: func() (string, error) { return "g", fail },
	})
	m.Update(m.refresh())
	if done := press(m, "g")().(doneMsg); done.attach != "" || !errors.Is(done.err, fail) {
		t.Errorf("after a failure: %+v", done)
	}
	fail = nil
	m.busy = ""
	if done := press(m, "g")().(doneMsg); done.attach != "g" || done.err != nil {
		t.Errorf("opened: %+v", done)
	}
}

// p asks before it pauses, also a voyage that is paused already. On an
// archived voyage it asks nothing, and the line under the tree says why.
func TestPauseKey(t *testing.T) {
	views := []voyage.View{
		{ID: "p", Name: "p", State: voyage.Paused, Active: time.Now()},
		{ID: "a", Name: "a", State: voyage.Archived},
	}
	var paused []string
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{
		Pause: func(name string) (string, error) { paused = append(paused, name); return "paused", nil },
	})
	m.Update(m.refresh())
	press(m, "p")
	if got := shown(m); !strings.Contains(got, "Pause p? Its agents stop.") {
		t.Errorf("p on a paused voyage: %s", got)
	}
	_, next := m.Update(press(m, "y")())
	m.Update(next())
	press(m, "j")
	if press(m, "p") != nil || m.mode != modeTree || len(paused) != 1 {
		t.Errorf("p on an archived voyage: %v", paused)
	}
	if got := shown(m); !strings.Contains(got, "✗ Error: voyage a is archived, and has nothing to pause") {
		t.Errorf("p on an archived voyage: %s", got)
	}
}

// a asks the question the action puts, and only y archives. On an open
// voyage it asks nothing, and says that pausing comes first.
func TestArchiveKey(t *testing.T) {
	views := []voyage.View{
		{ID: "o", Name: "o", State: voyage.Open, Active: time.Now()},
		{ID: "p", Name: "p", State: voyage.Paused, Active: time.Now()},
	}
	var archived []string
	var askFail error
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{
		AskArchive: func(name string) (string, error) {
			return "Archive " + name + "? This goes:\n  - changes that are not committed", askFail
		},
		Archive: func(name string) (string, error) { archived = append(archived, name); return "archived", nil },
	})
	m.Update(m.refresh())
	if press(m, "a") != nil || m.mode != modeTree || !strings.Contains(shown(m), "✗ Error: voyage o is open: pause it first") {
		t.Errorf("a on an open voyage: %s", shown(m))
	}
	press(m, "j")
	m.Update(press(m, "a")())
	if got := trimmed(m); !strings.Contains(got, "Archive p? This goes:\n   - changes that are not committed\n y yes") {
		t.Errorf("the question: %s", got)
	}
	_, next := m.Update(press(m, "y")())
	m.Update(next())
	if strings.Join(archived, " ") != "p" {
		t.Errorf("archived: %v", archived)
	}
	if press(m, "d") != nil || !strings.Contains(shown(m), "✗ Error: voyage p is paused: archive it first") {
		t.Errorf("d on a paused voyage: %s", shown(m))
	}
	askFail = errors.New("no such voyage")
	m.Update(press(m, "a")())
	if got := shown(m); !strings.Contains(got, "Error: no such voyage") || m.mode != modeTree {
		t.Errorf("a question that cannot be asked: %s", got)
	}
}

// trimmed is the screen without colours, and without the spaces at the
// ends of its lines.
func trimmed(m *Model) string {
	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// Enter resumes a voyage before it shows it when the voyage's view says that
// it needs it: see NeedsResume in internal/voyage.
// In Rex, Open does both, and shows the selected agent; elsewhere Enter
// resumes, and Enter again attaches. r is no key any more.
func TestEnterResumes(t *testing.T) {
	running := []voyage.AgentView{{Role: "admiral", State: voyage.Idle, SessionID: "a"}}
	views := []voyage.View{
		{ID: "o", Name: "o", State: voyage.Open, Active: time.Now(), Agents: running},
		{ID: "w", Name: "w", State: voyage.Open, NeedsResume: true, Active: time.Now(), Agents: append(running, voyage.AgentView{Role: "surveyor", State: voyage.Stopped, SessionID: "r"})},
		{ID: "p", Name: "p", State: voyage.Paused, NeedsResume: true, Active: time.Now(), Agents: running},
	}
	var calls []string
	act := Actions{
		Open:   func(name, role string) error { calls = append(calls, "open "+name+" "+role); return nil },
		Resume: func(name string) (string, error) { calls = append(calls, "resume "+name); return "resumed", nil },
	}
	enter := func(act Actions) string {
		t.Helper()
		calls = nil
		m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, act)
		m.Update(m.refresh())
		if press(m, "r") != nil {
			t.Error("r does something")
		}
		for _, at := range [][2]string{{"o", "admiral"}, {"w", "surveyor"}, {"p", ""}} {
			goTo(t, m, at[0], at[1])
			if cmd := press(m, "enter"); cmd != nil {
				m.Update(cmd())
			}
		}
		return strings.Join(calls, ", ")
	}
	if got := enter(act); got != "open o admiral, open w surveyor, open p admiral" {
		t.Errorf("in Rex: %s", got)
	}
	act.Open = nil
	if got := enter(act); got != "resume w, resume p" {
		t.Errorf("outside Rex: %s", got)
	}
}

// A quick voyage has no admiral: Enter on it shows the governor, its agent,
// and resumes nothing, also when the voyage is paused. In Rex Open does
// that; elsewhere Enter attaches to the governor.
func TestEnterOnAQuickVoyage(t *testing.T) {
	views := []voyage.View{
		{ID: "o", Name: "o", State: voyage.Open, Active: time.Now(), Quick: true},
		{ID: "p", Name: "p", State: voyage.Paused, Active: time.Now(), Quick: true},
	}
	var calls []string
	act := Actions{
		Open:     func(name, role string) error { calls = append(calls, "open "+name+" "+role); return nil },
		Resume:   func(name string) (string, error) { calls = append(calls, "resume "+name); return "resumed", nil },
		Governor: func() (string, error) { calls = append(calls, "governor"); return "", nil },
	}
	enter := func(act Actions) string {
		t.Helper()
		calls = nil
		m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, act)
		m.Update(m.refresh())
		press(m, "?")
		if got := strings.Join(strings.Fields(shown(m)), " "); !strings.Contains(got, "the governor beside the tree: it lands the quick voyage or opens its PR") && !strings.Contains(got, "attach this terminal to the governor: it lands") {
			t.Errorf("the keys: %s", got)
		}
		for range 2 {
			if cmd := press(m, "enter"); cmd != nil {
				m.Update(cmd())
			}
			press(m, "j")
		}
		return strings.Join(calls, ", ")
	}
	if got := enter(act); got != "open o , open p " {
		t.Errorf("in Rex: %s", got)
	}
	act.Open = nil
	if got := enter(act); got != "governor, governor" {
		t.Errorf("outside Rex: %s", got)
	}
}

// A quick voyage's line keeps its marks below the governor and the filter,
// when the voyages scroll to it and when the filter picks it.
func TestQuickVoyageUnderTheGovernor(t *testing.T) {
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"}
	views := append(sample(), voyage.View{ID: "q", Name: "typo", Active: now, Quick: true, OnBranch: true})
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Governor: &governor, Voyages: views}, nil }, Actions{})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 18})
	for range 30 {
		press(m, "j")
	}
	got := shown(m)
	if name, _ := selection(m); name != "typo" || !strings.Contains(got, "\n   governor         ○ idle\n\n / filter\n\n") || !strings.Contains(got, "typo · quick · on its branch") {
		t.Errorf("scrolled to the quick voyage, %q: %s", name, got)
	}
	m.filter = "typo"
	m.show()
	if got := shown(m); !strings.Contains(got, "typo · quick · on its branch") || strings.Contains(got, "solo") || !strings.Contains(got, "governor         ○ idle") {
		t.Errorf("filtered to the quick voyage: %s", got)
	}
}

// The governor's line and the filter under it stay where they are while the
// voyages scroll. A pane too low for that lets the governor scroll too.
func TestGovernorStaysOnTop(t *testing.T) {
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"}
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Governor: &governor, Voyages: sample()}, nil }, Actions{})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 18})
	for range 20 {
		press(m, "j")
	}
	got := shown(m)
	if name, _ := selection(m); name != "group/two" || strings.Count(got, "\n") >= 18 {
		t.Fatalf("at the bottom: %q, %s", name, got)
	}
	if !strings.Contains(got, "\n   governor         ○ idle\n\n / filter\n\n") || strings.Contains(got, "   solo\n") || !strings.Contains(got, "group/two") {
		t.Errorf("the governor and the filter stay, and the voyages scroll: %s", got)
	}
	// Back at its line, the voyages are at their top again.
	for range 20 {
		press(m, "k")
	}
	if got := shown(m); !m.on(governorRow) || !strings.Contains(got, "   solo") {
		t.Errorf("back at the top: %s", got)
	}
	for range 20 {
		press(m, "j")
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 13})
	if got := shown(m); strings.Count(got, "\n") >= 13 || !strings.Contains(got, "\n / filter\n\n") || strings.Contains(got, "governor         ○ idle") || !strings.Contains(got, "group/two") {
		t.Errorf("in a pane too low to pin the governor: %s", got)
	}
}

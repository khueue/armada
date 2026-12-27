package ui

import (
	"fmt"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/voyage"
)

type loadedMsg struct {
	fleet fleet.Fleet
	err   error
	again bool // schedule the next refresh
}

type tickMsg struct{}

// firstMsg is the screen's start: the news, and then the first load, which
// reads the role files the news may have changed.
type firstMsg struct {
	news   newsMsg
	loaded loadedMsg
}

// doneMsg ends an action.
type doneMsg struct {
	said   string
	err    error
	want   string // the id of the voyage to select
	attach string // the session to attach this terminal to, outside Rex
}

// back ends the session that the action attached to. What went wrong with
// the action is still there to read.
func (d doneMsg) back(error) tea.Msg { return asideMsg{d.err} }

// asideMsg ends something done beside the actions, such as showing a pane.
// An action under way goes on.
type asideMsg struct{ err error }

// openedMsg ends the showing of a voyage beside the tree.
type openedMsg struct{ err error }

// askMsg puts a question that only "y" answers with yes.
type askMsg struct {
	question string
	busy     string
	yes      func() (string, error)
}

const (
	modeTree    = iota
	modeConfirm // asked a question about the selected voyage
	modeFilter  // typing the filter
)

// Model is the screen.
type Model struct {
	// Version is the build's version, shown in the logo's top left. Empty
	// shows none.
	Version string
	// Root is the main checkout, whose path c copies on the governor's line.
	Root string

	load     fleet.Loader
	act      fleet.Actions
	repo     string
	fresh    bool              // the repo has no fleet yet
	welcome  string            // what setting one up writes
	stale    bool              // a new build is installed over the one running
	news     string            // what a new build did to the folder, until read
	governor *voyage.AgentView // the governor, when the loader has one
	all      []voyage.View     // every voyage
	beside   fleet.Beside      // what is shown beside the tree
	shown    int               // how many of them the filter lets through
	rows     []row
	selected int  // index into rows
	unfolded bool // the archived voyages are shown, also when they fold
	switches fleet.Switches
	err      error
	loaded   bool
	height   int
	width    int

	// What verbose mode has learnt: see verbose.go. marks is kept also
	// while it is off, as noting the agents' states costs nothing.
	work  map[string]git.Work
	prs   map[string]prSeen
	marks map[string]stateMark
	asked map[string]bool // what is being asked for now

	mode   int
	ask    askMsg // the question asked
	filter string // what the shown voyages must hold
	want   string // the id of the voyage to select after the next load
	busy   string // the action under way
	aside  string // what Enter is showing beside the tree, while it does
	said   string // how the last action went
	failed bool
}

// NewModel returns the screen for the repo with the given name.
func NewModel(repo string, load fleet.Loader, act fleet.Actions) *Model {
	return &Model{load: load, act: act, repo: repo}
}

// Run shows the screen for the repo with the given main checkout until the
// user quits. version is the build's, and stands in the logo's top left.
// switches are as the last screen left them.
func Run(root, version string, switches fleet.Switches, load fleet.Loader, act fleet.Actions) error {
	m := NewModel(filepath.Base(root), load, act)
	m.Version, m.Root, m.switches = version, root, switches
	_, err := tea.NewProgram(m).Run()
	return err
}

func (m *Model) Init() tea.Cmd {
	return m.first
}

// first has the news of this build's update, and then loads the fleet
// and starts the refreshes.
func (m *Model) first() tea.Msg {
	return firstMsg{news: m.readNews(), loaded: m.refresh().(loadedMsg)}
}

// take takes a load in, and schedules the next one when it was a refresh.
func (m *Model) take(msg loadedMsg) tea.Cmd {
	if msg.err == nil {
		m.track(msg.fleet, time.Now())
	}
	m.setFleet(msg.fleet, msg.err)
	var next tea.Cmd
	if msg.again {
		next = tea.Tick(fleet.RefreshEvery, func(time.Time) tea.Msg { return tickMsg{} })
	}
	return tea.Batch(next, m.fetch())
}

// refresh loads the fleet and keeps the refreshes going.
func (m *Model) refresh() tea.Msg {
	msg := m.reload().(loadedMsg)
	msg.again = true
	return msg
}

// reload loads the fleet once, between refreshes.
func (m *Model) reload() tea.Msg {
	fleet, err := m.load()
	return loadedMsg{fleet: fleet, err: err}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height, m.width = msg.Height, msg.Width
	case firstMsg:
		m.setNews(msg.news)
		return m, m.take(msg.loaded)
	case loadedMsg:
		return m, m.take(msg)
	case endedMsg:
		return m, msg.after
	case settledMsg:
		m.settled(msg)
		return m, m.reload
	case tickMsg:
		return m, m.refresh
	case doneMsg:
		m.busy, m.said, m.failed = "", msg.said, false
		if msg.want != "" {
			m.want = msg.want
		}
		if msg.err != nil {
			m.fail(msg.err)
		}
		if msg.attach != "" {
			return m, tea.ExecProcess(claude.Attach(msg.attach), msg.back)
		}
		return m, m.reload
	case openedMsg:
		m.aside = ""
		return m.Update(asideMsg(msg))
	case asideMsg:
		switch {
		case msg.err != nil:
			m.fail(msg.err)
		case m.failed:
			m.said, m.failed = "", false
		}
		return m, m.reload
	case sessionMsg:
		return m, tea.ExecProcess(msg.session.Run, func(err error) tea.Msg { return endedMsg{msg.session, err} })
	case workMsg, prMsg, turnMsg:
		m.took(msg)
	case askMsg:
		m.mode, m.ask = modeConfirm, msg
	case tea.KeyPressMsg:
		if m.fresh {
			return m, m.welcomeKey(msg.String())
		}
		switch m.mode {
		case modeFilter:
			m.typeFilter(msg)
			return m, nil
		case modeConfirm:
			m.mode = modeTree
			if msg.String() == "y" {
				return m, m.run(m.ask.busy, m.ask.yes)
			}
			return m, nil
		}
		return m, m.key(msg.String())
	}
	return m, nil
}

// fail says under the tree what went wrong.
func (m *Model) fail(err error) {
	m.said, m.failed = fmt.Sprintf("Error: %v", err), true
}

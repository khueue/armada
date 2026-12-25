package ui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/gh"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/voyage"
)

const refreshEvery = 3 * time.Second

// Loader returns the fleet as the screen shows it.
type Loader func() (Fleet, error)

// Actions is what the screen can do to voyages and to the governor. Each of
// New, Pause, Archive, Resume, Delete, Forget, PauseGovernor and
// EndGovernor returns a line saying what happened.
type Actions struct {
	// Open shows a voyage's panes and focuses the role's. It is nil
	// outside Rex, where Enter attaches this terminal instead.
	Open func(name, role string) error
	// New starts a voyage and returns what it goes by: its id, until its
	// admiral names it.
	New   func() (created, said string, err error)
	Pause func(name string) (string, error)
	// AskArchive returns the question to put before Archive, which removes
	// a paused voyage's worktree, naming what is lost.
	AskArchive func(name string) (string, error)
	Archive    func(name string) (string, error)
	Resume     func(name string) (string, error)
	// AskDelete returns the question to put before Delete, which deletes an
	// archived voyage, naming what is lost.
	AskDelete func(name string) (string, error)
	Delete    func(name string) (string, error)
	// Forget takes a paused or archived voyage off the tree, and keeps
	// everything of it.
	Forget func(name string) (string, error)
	// Governor makes sure the governor's session runs and returns its id.
	// In Rex it shows the governor's pane too; elsewhere the screen
	// attaches this terminal to the session.
	Governor func() (sessionID string, err error)
	// PauseGovernor stops the governor's session, and keeps it: opening
	// the governor brings it back, with its conversation.
	PauseGovernor func() (string, error)
	// EndGovernor ends a paused governor's session, so that the next one
	// starts anew.
	EndGovernor func() (string, error)
	// SetUp gives a repo without a fleet its fleet, and returns a line
	// saying what to do next.
	SetUp func() (string, error)
	// News updates the repo's folder to this build's and returns, in a line,
	// what it did and what waits there for the user, until they have gone
	// through it. It is "" for nothing, and comes also beside an error.
	News func() (string, error)
	// Settings returns the Claude Code session in which the user changes the
	// roles and settings, and goes through the news when there is any. In
	// Rex it first closes the panes beside the tree, as the session runs in
	// the tree's own.
	Settings func() (Session, error)
	// Read notes that the user has gone through the news, or put it away.
	Read func() error
	// Keep notes the switches as they are now, for the next start. Nil
	// keeps them nowhere.
	Keep func(Switches) error

	// What verbose mode shows, each read off the screen's thread. Work
	// reads the work in a voyage's worktree, PR the state and checks of a
	// pull request, TurnEnd when a session's last turn ended, and
	// TurnStart when its turn started. Each that is nil leaves
	// its part out.
	Work      func(worktree string) (git.Work, error)
	PR        func(number int) (gh.Status, error)
	TurnEnd   func(sessionID string) (time.Time, bool)
	TurnStart func(sessionID string) (time.Time, bool)
}

// Switches is what the user turns on and off in the screen, each by its own
// key. The screen starts as it was left.
type Switches struct {
	// Keys lists the keys with what each does, by "?".
	Keys bool `json:"keys"`
	// Details is verbose mode, by "v": more about the voyages and agents.
	Details bool `json:"details"`
}

// Session is a Claude Code session on the settings.
type Session struct {
	Run *exec.Cmd // takes the terminal
	// After is called when the session has ended, with the error it ended
	// with, if any. What it found comes also beside an error.
	After func(ended error) (Settled, error)
}

// Settled is how things stand after a session on the settings.
type Settled struct {
	Said     string // what the user should know of what changed, if anything
	News     string // the news there still is
	Switches Switches
}

type loadedMsg struct {
	fleet Fleet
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

	load     Loader
	act      Actions
	repo     string
	fresh    bool              // the repo has no fleet yet
	welcome  string            // what setting one up writes
	stale    bool              // a new build is installed over the one running
	news     string            // what a new build did to the folder, until read
	governor *voyage.AgentView // the governor, when the loader has one
	all      []voyage.View     // every voyage
	beside   Beside            // what is shown beside the tree
	shown    int               // how many of them the filter lets through
	rows     []row
	selected int  // index into rows
	unfolded bool // the archived voyages are shown, also when they fold
	switches Switches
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
func NewModel(repo string, load Loader, act Actions) *Model {
	return &Model{load: load, act: act, repo: repo}
}

// Run shows the screen for the repo with the given main checkout until the
// user quits. version is the build's, and stands in the logo's top left.
// switches are as the last screen left them.
func Run(root, version string, switches Switches, load Loader, act Actions) error {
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
		next = tea.Tick(refreshEvery, func(time.Time) tea.Msg { return tickMsg{} })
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

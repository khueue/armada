// Package fleet is what a front end shows of a repo's fleet, and what it can do
// to it, without how it is drawn: the screen and the web page share it.
package fleet

import (
	"os/exec"
	"time"

	"github.com/khueue/armada/internal/gh"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/voyage"
)

// Fleet is what the tree shows: the repo's governor, when there is one to
// show, over the voyages.
type Fleet struct {
	// Fresh is set for a repo that has no fleet yet. The screen then shows
	// Welcome, which says what setting one up writes, and asks before it
	// does.
	Fresh   bool
	Welcome string
	// Stale is set when the build that draws the screen is no longer the
	// one installed: a new one was put in its place.
	Stale bool

	Governor *voyage.AgentView
	Voyages  []voyage.View

	Beside Beside
}

// Beside is what has panes beside the tree.
type Beside struct {
	Governor bool
	Voyages  []string // by id
}

// RefreshEvery is how often a front end that is looked at loads the fleet.
const RefreshEvery = 3 * time.Second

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

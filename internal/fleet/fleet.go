// Package fleet is what a front end shows of a repo's fleet, and what it can do
// to it, without how it is drawn: the screen and the web page share it.
package fleet

import (
	"time"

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

// Loader returns the fleet as it is now.
type Loader func() (Fleet, error)

// Actions is what every front end can do to voyages. Each returns a line saying
// what happened.
type Actions struct {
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
}

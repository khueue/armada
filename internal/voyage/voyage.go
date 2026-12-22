// Package voyage holds voyages, their agents and letters, and voyage.json.
package voyage

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/khueue/armada/internal/role"
)

// Agent states.
const (
	NotStarted = "not started"
	Working    = "working"
	Idle       = "idle"
	Waiting    = "awaiting you"
	Stopped    = "stopped"
)

// A voyage's states, each a step from the one before: pausing stops its
// agents, archiving removes its worktree. Deleting it leaves no state.
const (
	Open     = "open"
	Paused   = "paused"
	Archived = "archived"
)

// The steps of a voyage's life, each of which needs the one before.
const (
	Pause   = "pause"
	Archive = "archive"
	Delete  = "delete"
	Forget  = "forget"
)

// CheckStep says why a voyage in the given state cannot take the step, and
// which step comes first, or nil when it can. Forgetting takes a paused or
// an archived voyage. A quick voyage is not told to resume: it never is.
func CheckStep(name, state, step string, quick bool) error {
	switch {
	case step == Pause && state == Archived && quick:
		return fmt.Errorf("voyage %s is archived, and has nothing to pause", name)
	case step == Pause && state == Archived:
		return fmt.Errorf("voyage %s is archived, and has nothing to pause: `armada resume %s` opens it again", name, name)
	case step == Archive && state == Archived:
		return fmt.Errorf("voyage %s is archived already", name)
	case step == Delete && state == Paused:
		return fmt.Errorf("voyage %s is paused: archive it first", name)
	case step == Delete && state == Open:
		return fmt.Errorf("voyage %s is open: pause it and archive it first", name)
	case step != Pause && state == Open:
		return fmt.Errorf("voyage %s is open: pause it first", name)
	}
	return nil
}

// CheckWorktree says why a voyage in the given state has no worktree to go
// to, or nil when it has one.
func CheckWorktree(name, state string, quick bool) error {
	switch {
	case quick:
		return fmt.Errorf("voyage %s has no worktree: its branch is in the main checkout, and the governor's line acts there", name)
	case state == Archived:
		return fmt.Errorf("voyage %s is archived, and its worktree is removed: Enter brings it back", name)
	}
	return nil
}

// Voyage is the content of voyage.json.
type Voyage struct {
	Name   string `json:"name"`
	Branch string `json:"branch"`
	Base   string `json:"base"`
	// Worktree is where the voyage's worktree is, relative to the main
	// checkout, and "" for a voyage without one, as a quick one.
	Worktree string `json:"worktree,omitempty"`
	PR       int    `json:"pr,omitzero"`
	// Quick is set on a voyage that the governor records after its change,
	// made on a branch in the main checkout: it has no admiral, no other
	// agent and no worktree.
	Quick bool `json:"quick,omitzero"`
	// State is Open, Paused or Archived.
	State string `json:"state,omitempty"`
	// Closed is read from a voyage.json written before State, and never
	// written: see read. A stopgap, to go when the upgrader comes.
	Closed bool `json:"closed,omitzero"`
	// fromClosed says that State was read from Closed, and so from whether
	// the worktree is there.
	fromClosed bool
	// Forgotten is set on a paused or archived voyage that the user has
	// taken off the tree. Nothing of it is gone.
	Forgotten bool `json:"forgotten,omitzero"`
	// Count is the number of the voyage's newest letter.
	Count int `json:"letters,omitzero"`
	// Agents holds the voyage's agents by role, and what the governor has
	// read and been told of, without its session.
	Agents map[string]Agent `json:"agents"`

	// Letters is the voyage's letters, the oldest first: the files in its
	// inboxes.
	Letters []Letter `json:"-"`

	// ID is the voyage's identity: the name of its folder under .armada,
	// and part of its worktree's. It never changes; the name can.
	ID string `json:"-"`
	// Folder is the voyage's folder under .armada.
	Folder string `json:"-"`
	// Active is when the voyage last changed: when voyage.json was last
	// written, which every letter and every step of its life does.
	Active time.Time `json:"-"`
}

// Agent is one role in one voyage.
type Agent struct {
	SessionID string `json:"sessionId,omitempty"`
	// Read is the number of the newest letter it has read.
	Read int `json:"read,omitzero"`
	// CountAtRead is the number of the voyage's newest letter when it read
	// that one: what it has sent since has a higher one.
	CountAtRead int `json:"countAtRead,omitzero"`
	// Told is the number of the newest letter it has been told of.
	Told int `json:"told,omitzero"`
	// ToldAt is when it was last told of a letter.
	ToldAt time.Time `json:"toldAt,omitzero"`
}

// Roles lists the voyage's roles in the order the screen shows them: the
// admiral, then the others as they got their first letter, then any agent
// without one. The governor is no part of a voyage, and a quick voyage has
// no admiral.
func (v Voyage) Roles() []string {
	roles := []string{role.Admiral}
	if v.Quick {
		roles = nil
	}
	add := func(name string) {
		if name != role.Governor && !slices.Contains(roles, name) {
			roles = append(roles, name)
		}
	}
	for _, l := range v.Letters {
		add(l.To)
	}
	for _, name := range slices.Sorted(maps.Keys(v.Agents)) {
		add(name)
	}
	return roles
}

// Others lists the voyage's roles but the admiral.
func (v Voyage) Others() []string {
	return slices.DeleteFunc(v.Roles(), func(name string) bool { return name == role.Admiral })
}

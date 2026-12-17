// Package voyage holds voyages, their agents and letters, and voyage.json.
package voyage

import (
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
	Waiting    = "waiting for you"
	Stopped    = "stopped"
)

// StageDone is the stage of a closed voyage. The other stages are the
// roles': each role's file may name one.
const StageDone = "done"

// Voyage is the content of voyage.json.
type Voyage struct {
	Name     string `json:"name"`
	Branch   string `json:"branch"`
	Base     string `json:"base"`
	Worktree string `json:"worktree"`
	PR       int    `json:"pr,omitzero"`
	Closed   bool   `json:"closed,omitzero"`
	// Forgotten is set on a closed voyage that the user has taken off the
	// tree. Nothing of it is gone.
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
	// written, which every letter and every close does.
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
// without one. The governor is no part of a voyage.
func (m Voyage) Roles() []string {
	roles := []string{role.Admiral}
	add := func(name string) {
		if name != role.Governor && !slices.Contains(roles, name) {
			roles = append(roles, name)
		}
	}
	for _, l := range m.Letters {
		add(l.To)
	}
	for _, name := range slices.Sorted(maps.Keys(m.Agents)) {
		add(name)
	}
	return roles
}

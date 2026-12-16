// Package voyage holds voyages, their agents and tasks, and voyage.json.
package voyage

import (
	"maps"
	"slices"
	"time"

	"github.com/khueue/armada/internal/role"
)

// Task statuses.
const (
	TaskOpen     = "open"
	TaskWorking  = "working"
	TaskReported = "reported"
	TaskFailed   = "failed"
)

// Agent states.
const (
	NotStarted = "not started"
	Working    = "working"
	Reported   = "reported"
	Idle       = "idle"
	Waiting    = "waiting for you"
	Asking     = "asking"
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
	PR       int    `json:"pr,omitempty"`
	Closed   bool   `json:"closed,omitempty"`
	// Forgotten is set on a closed voyage that the user has taken off the
	// tree. Nothing of it is gone.
	Forgotten bool             `json:"forgotten,omitempty"`
	Agents    map[string]Agent `json:"agents"`
	Tasks     []Task           `json:"tasks"`

	// ID is the voyage's identity: the name of its folder under .armada,
	// and part of its worktree's. It never changes; the name can.
	ID string `json:"-"`
	// Folder is the voyage's folder under .armada.
	Folder string `json:"-"`
	// Active is when the voyage last changed: when voyage.json was last
	// written, which every task and every close does.
	Active time.Time `json:"-"`
}

// Agent is one role in one voyage.
type Agent struct {
	SessionID string `json:"sessionId"`
}

// Task is one piece of work the admiral hands an agent.
type Task struct {
	ID        string    `json:"id"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	BlockedBy []string  `json:"blockedBy,omitempty"`
	StartedAt time.Time `json:"startedAt"`
}

// Roles lists the voyage's roles in the order the screen shows them: the
// admiral, then the others as they got their first task, then any agent
// without a task.
func (m Voyage) Roles() []string {
	roles := []string{role.Admiral}
	for _, t := range m.Tasks {
		if !slices.Contains(roles, t.Role) {
			roles = append(roles, t.Role)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.Agents)) {
		if !slices.Contains(roles, name) {
			roles = append(roles, name)
		}
	}
	return roles
}

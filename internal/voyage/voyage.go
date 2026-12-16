// Package voyage holds voyages, their agents and tasks, and voyage.json.
package voyage

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/khueue/armada/internal/claude"
)

// Dir is Armada's folder in a repo's main checkout.
const Dir = ".armada"

// Roles lists the voyage's roles in the order the screen shows them: the
// admiral, then the others as they got their first task, then any agent
// without a task.
func (m Voyage) Roles() []string {
	roles := []string{"admiral"}
	for _, t := range m.Tasks {
		if !slices.Contains(roles, t.Role) {
			roles = append(roles, t.Role)
		}
	}
	for _, role := range slices.Sorted(maps.Keys(m.Agents)) {
		if !slices.Contains(roles, role) {
			roles = append(roles, role)
		}
	}
	return roles
}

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

// AgentView is an agent as the screen shows it.
type AgentView struct {
	Role      string `json:"role"`
	State     string `json:"state"`
	SessionID string `json:"sessionId,omitempty"`
	// Since is when the agent's current task started, set while it works.
	Since time.Time `json:"since,omitzero"`
	// OldGuide is set for a governor whose guide has changed since its
	// session read it. A voyage's agents keep the guides they started
	// with, and nothing is said of them.
	OldGuide bool `json:"oldGuide,omitempty"`
}

// View is a voyage as the screen shows it.
type View struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	PR     int         `json:"pr,omitempty"`
	Stage  string      `json:"stage"`
	Closed bool        `json:"closed,omitempty"`
	Active time.Time   `json:"active,omitzero"`
	Agents []AgentView `json:"agents"`
}

// NeedsUser says whether an agent of the voyage waits for the user.
func (v View) NeedsUser() bool {
	for _, a := range v.Agents {
		if a.State == Waiting {
			return true
		}
	}
	return false
}

// Load reads every voyage under root's .armada folder, sorted by name.
func Load(root string) ([]Voyage, error) {
	base := filepath.Join(root, Dir)
	if _, err := os.Stat(base); err != nil {
		return nil, fmt.Errorf("no %s folder in %s: run \"armada init\" first", Dir, root)
	}
	voyages := []Voyage{}
	files, err := filepath.Glob(filepath.Join(base, "voyages", "*", "voyage.json"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var v Voyage
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		v.Folder = filepath.Dir(file)
		v.ID = filepath.Base(v.Folder)
		if v.Name == "" {
			v.Name = v.ID
		}
		if info, err := os.Stat(file); err == nil {
			v.Active = info.ModTime()
		}
		voyages = append(voyages, v)
	}
	slices.SortFunc(voyages, func(a, b Voyage) int { return strings.Compare(a.Name, b.Name) })
	return voyages, nil
}

// View combines the voyage with Claude Code's sessions and the stages the
// roles' files name.
func (m Voyage) View(sessions map[string]claude.Session, stages map[string]string) View {
	v := View{ID: m.ID, Name: m.Name, PR: m.PR, Stage: m.Stage(stages), Closed: m.Closed, Active: m.Active}
	for _, role := range m.Roles() {
		v.Agents = append(v.Agents, m.agentView(role, sessions))
	}
	return v
}

// Stage says where the voyage is: the stage of the role that got the newest
// task, among the roles that name one, and before any such task the
// admiral's. A voyage none of whose roles names a stage has none, and a
// closed one is done.
func (m Voyage) Stage(stages map[string]string) string {
	if m.Closed {
		return StageDone
	}
	for _, v := range slices.Backward(m.Tasks) {
		if stage := stages[v.Role]; stage != "" {
			return stage
		}
	}
	return stages["admiral"]
}

// Standing is the view of an agent that has no tasks and talks to the user:
// a voyage's admiral, or the repo's governor. It works only while it takes
// a turn. Between turns it waits: for the user when its turn ended with a
// question, which Claude Code sums up as blocked, and otherwise for its
// agents, or for nothing. A session busy between turns has a background
// command running, as the admiral's wait for its agents is.
func Standing(role, sessionID string, sessions map[string]claude.Session) AgentView {
	a := AgentView{Role: role, SessionID: sessionID, State: Idle}
	session, listed := sessions[sessionID]
	switch {
	case sessionID == "":
		a.State = NotStarted
	case !listed:
		a.State = Stopped
	case session.Status == "waiting":
		a.State = Waiting
	case session.InTurn():
		a.State = Working
	case session.State == "blocked":
		a.State = Waiting
	}
	return a
}

func (m Voyage) agentView(role string, sessions map[string]claude.Session) AgentView {
	if role == "admiral" {
		return Standing(role, m.Agents[role].SessionID, sessions)
	}
	a := AgentView{Role: role, SessionID: m.Agents[role].SessionID}
	if a.SessionID == "" {
		a.State = NotStarted
		return a
	}
	session, listed := sessions[a.SessionID]
	last, hasTask := m.LastTask(role)
	switch {
	case !listed:
		a.State = Stopped
	case session.Status == "waiting":
		a.State = Waiting
	// An agent with a task works while its session is busy, also when
	// that is a background command it waits for. The state is Claude
	// Code's summary of the last turn, and can say working after a turn
	// that ended with a question: for an agent with a task that is the
	// safer way to be wrong.
	case session.Status == "busy" || session.State == "working":
		a.State = Working
		if hasTask {
			a.Since = last.StartedAt
		}
	case hasTask && (last.Status == TaskReported || m.hasReport(last)):
		a.State = Reported
	case session.State == "blocked":
		a.State = Asking
	default:
		a.State = Idle
	}
	return a
}

// hasReport says whether the task's report is written. The tree shows that
// without waiting for "armada wait" to record it.
func (m Voyage) hasReport(t Task) bool {
	if m.Folder == "" {
		return false
	}
	_, err := os.Stat(m.ReportFile(t.ID))
	return err == nil
}

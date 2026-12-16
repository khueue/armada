package voyage

import (
	"os"
	"slices"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/role"
)

// AgentView is an agent as the screen shows it.
type AgentView struct {
	Role      string `json:"role"`
	State     string `json:"state"`
	SessionID string `json:"sessionId,omitempty"`
	// Since is when the agent's current task started, set while it works.
	Since time.Time `json:"since,omitzero"`
	// Gone is set for an agent that has reported and whose session no
	// longer runs: there is nothing to attach to.
	Gone bool `json:"gone,omitzero"`
	// OldGuide is set for a governor whose guide has changed since its
	// session read it. A voyage's agents keep the guides they started
	// with, and nothing is said of them.
	OldGuide bool `json:"oldGuide,omitzero"`
}

// View is a voyage as the screen shows it.
type View struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	PR     int         `json:"pr,omitzero"`
	Stage  string      `json:"stage"`
	Closed bool        `json:"closed,omitzero"`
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

// View combines the voyage with Claude Code's sessions and the stages the
// roles' files name.
func (m Voyage) View(sessions map[string]claude.Session, stages map[string]string) View {
	v := View{ID: m.ID, Name: m.Name, PR: m.PR, Stage: m.Stage(stages), Closed: m.Closed, Active: m.Active}
	for _, name := range m.Roles() {
		v.Agents = append(v.Agents, m.agentView(name, sessions))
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
	return stages[role.Admiral]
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

func (m Voyage) agentView(name string, sessions map[string]claude.Session) AgentView {
	if name == role.Admiral {
		return Standing(name, m.Agents[name].SessionID, sessions)
	}
	a := AgentView{Role: name, SessionID: m.Agents[name].SessionID}
	if a.SessionID == "" {
		a.State = NotStarted
		return a
	}
	session, listed := sessions[a.SessionID]
	last, hasTask := m.LastTask(name)
	reported := hasTask && (last.Status == TaskReported || m.hasReport(last))
	switch {
	// What it was asked is done, and its next task brings it back: a
	// session that is gone is nothing to see to.
	case !listed && reported:
		a.State, a.Gone = Reported, true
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
	case reported:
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

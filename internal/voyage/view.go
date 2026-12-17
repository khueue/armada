package voyage

import (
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
	// Since is when the agent was last told of a letter, set while it
	// works.
	Since time.Time `json:"since,omitzero"`
	// Unread is how many letters it has not read.
	Unread int `json:"unread,omitzero"`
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
// letter, among the roles that name one, and before any such letter the
// admiral's. Letters to the admiral and the governor leave it as it is. A voyage none of whose roles names a stage has none, and a
// closed one is done.
func (m Voyage) Stage(stages map[string]string) string {
	if m.Closed {
		return StageDone
	}
	for _, l := range slices.Backward(m.Letters) {
		if stage := stages[l.To]; stage != "" && Directs(l.To) {
			return stage
		}
	}
	return stages[role.Admiral]
}

// Standing is the view of an agent that talks to the user:
// a voyage's admiral, or the repo's governor. It works only while it takes
// a turn. Between turns it waits: for the user when its turn ended with a
// question, which Claude Code sums up as blocked, and otherwise for its
// agents, or for nothing. A session busy between turns has a background
// command running, as the admiral's "armada wait" is.
func Standing(role, sessionID string, sessions map[string]claude.Session) AgentView {
	a := AgentView{Role: role, SessionID: sessionID, State: Idle}
	session := sessions[sessionID]
	switch {
	case sessionID == "":
		a.State = NotStarted
	case !session.Runs():
		a.State = Stopped
	case session.OnPrompt():
		a.State = Waiting
	case session.InTurn():
		a.State = Working
	case session.State == "blocked":
		a.State = Waiting
	}
	return a
}

func (m Voyage) agentView(name string, sessions map[string]claude.Session) AgentView {
	agent := m.Agents[name]
	a := AgentView{Role: name, SessionID: agent.SessionID, State: Idle}
	session := sessions[agent.SessionID]
	switch {
	case name == role.Admiral:
		a = Standing(name, agent.SessionID, sessions)
	case agent.SessionID == "":
		a.State = NotStarted
	case !session.Runs():
		a.State = Stopped
	case session.OnPrompt():
		a.State = Waiting
	// A role works while its session is busy, also when that is a
	// background command it waits for. Where its last turn ended with a
	// question it is idle: what it asks its admiral, it asks in a letter.
	case session.Busy():
		a.State, a.Since = Working, agent.ToldAt
	}
	a.Unread = len(m.Unread(name))
	return a
}

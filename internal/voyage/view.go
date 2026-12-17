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
	// OnPrompt is set for an agent that waits for the user in the middle of
	// a turn, on a permission prompt or a question. An admiral that waits
	// between turns is not on one, and closing its voyage cuts nothing off.
	OnPrompt bool `json:"onPrompt,omitzero"`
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

// Grace is how long after an agent was told of a letter its session may look
// idle, or gone, without it counting: Claude Code takes a moment to list it as
// working.
var Grace = 15 * time.Second

// Fresh says whether the agent was told of a letter so recently that its
// session may not show it yet.
func (a Agent) Fresh(now time.Time) bool {
	return now.Sub(a.ToldAt) < Grace
}

// AtWork says whether the named agent works, or was told of a letter so
// recently that it is about to.
func (m Voyage) AtWork(name string, sessions map[string]claude.Session) bool {
	agent := m.Agents[name]
	return sessions[agent.SessionID].Busy() || agent.Fresh(time.Now())
}

// View combines the voyage with Claude Code's sessions.
func (m Voyage) View(sessions map[string]claude.Session) View {
	v := View{ID: m.ID, Name: m.Name, PR: m.PR, Closed: m.Closed, Active: m.Active}
	for _, name := range m.Roles() {
		v.Agents = append(v.Agents, m.agentView(name, sessions))
	}
	// An admiral between turns waits for its agents while one of them is at
	// work, is about to take a turn when it has unread letters, and waits
	// otherwise for the user. An agent on a prompt waits for the user itself,
	// however lately it was told of a letter. Claude Code's summary of its last turn does
	// not say which: a turn that ended with a question has been summed up as
	// blocked, as working and as done.
	atWork := func(a AgentView) bool {
		return a.Role != role.Admiral && !a.OnPrompt && m.AtWork(a.Role, sessions)
	}
	for i, a := range v.Agents {
		if a.Role == role.Admiral && a.State == Idle && a.Unread == 0 && !slices.ContainsFunc(v.Agents, atWork) {
			v.Agents[i].State = Waiting
		}
	}
	return v
}

// Standing is the view of an agent that talks to the user:
// a voyage's admiral, or the repo's governor. It works only while it takes
// a turn. Between turns it waits for the user when Claude Code sums up its
// last turn as blocked, and is otherwise idle: View says when an idle admiral
// waits for the user too. A session busy between turns has a background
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
		a.State, a.OnPrompt = Waiting, true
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
		a.State, a.OnPrompt = Waiting, true
	// A role works while its session is busy, also when that is a
	// background command it waits for. Where its last turn ended with a
	// question it is idle: what it asks its admiral, it asks in a letter.
	case session.Busy():
		a.State, a.Since = Working, agent.ToldAt
	}
	a.Unread = len(m.Unread(name))
	return a
}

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
	// OnPrompt is set for an agent that waits for the user in the middle of
	// a turn, on a permission prompt or a question. An admiral that waits
	// between turns is not on one, and closing its voyage cuts nothing off.
	OnPrompt bool `json:"onPrompt,omitzero"`
	// Starting is set for an agent of a voyage that got a letter so lately
	// that its turn on it may be about to start, and does not show yet.
	Starting bool `json:"starting,omitzero"`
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

// letterCame says whether the named agent has an unread letter that it was
// told of so recently, or that was filed so recently when it was not told of
// it, that a turn on it may be about to start. After that nothing may be
// coming: a knock can fail, and is not tried again.
func (m Voyage) letterCame(name string, now time.Time) bool {
	unread := m.Unread(name)
	if len(unread) == 0 {
		return false
	}
	if m.Agents[name].Fresh(now) {
		return true
	}
	if !m.Untold(name) {
		return false
	}
	file, err := os.Stat(unread[len(unread)-1].Path)
	return err == nil && now.Sub(file.ModTime()) < Grace
}

// starting says whether a turn of the agent may be about to start. A letter
// also brings back a role that does not run, but not an admiral.
func (m Voyage) starting(a AgentView) bool {
	switch {
	case a.State == Working || a.OnPrompt:
		return false
	case a.Role == role.Admiral && (a.State == NotStarted || a.State == Stopped):
		return false
	case a.Role != role.Admiral && m.Agents[a.Role].Fresh(time.Now()):
		return true
	}
	return m.letterCame(a.Role, time.Now())
}

// View combines the voyage with Claude Code's sessions.
func (m Voyage) View(sessions map[string]claude.Session) View {
	v := View{ID: m.ID, Name: m.Name, PR: m.PR, Closed: m.Closed, Active: m.Active}
	for _, name := range m.Roles() {
		v.Agents = append(v.Agents, m.agentView(name, sessions))
	}
	// An admiral between turns waits for its agents while one of them is at
	// work, is about to take a turn when a letter has just come, and waits
	// otherwise for the user. It waits for the user in the first two cases
	// too when its last message asks something. Claude Code's summary of its
	// last turn does not say: a turn that ended with a question has been
	// summed up as blocked, as working and as done. An agent on a prompt
	// waits for the user itself, however lately it was told of a letter.
	atWork := func(a AgentView) bool {
		return a.Role != role.Admiral && !a.OnPrompt && m.AtWork(a.Role, sessions)
	}
	for i, a := range v.Agents {
		if a.Role != role.Admiral || a.State != Idle {
			continue
		}
		busy := m.letterCame(a.Role, time.Now()) || slices.ContainsFunc(v.Agents, atWork)
		if !busy || claude.Asks(a.SessionID) {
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
	a.Starting = m.starting(a)
	return a
}

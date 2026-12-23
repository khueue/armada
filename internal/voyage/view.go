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
	// between turns is not on one: pausing its voyage cuts off no turn,
	// though it ends a command that the admiral runs in the background.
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
	State  string      `json:"state"`
	Active time.Time   `json:"active,omitzero"`
	Agents []AgentView `json:"agents"`
	// Quick is set on a voyage whose change the governor made itself. It has
	// no admiral and no worktree, and the governor is its agent.
	Quick bool `json:"quick,omitzero"`
	// OnBranch is set on a quick voyage whose branch has commits that its
	// base lacks: it has not landed. The loader asks git, at each refresh.
	OnBranch bool `json:"onBranch,omitzero"`

	// NeedsResume says that the voyage is to be resumed before it is shown:
	// see Voyage.NeedsResume.
	NeedsResume bool `json:"-"`
	// Created is when the voyage was started, read from its id. Zero when
	// the id does not say.
	Created time.Time `json:"-"`
	// Worktree is the path of the voyage's worktree, while it has one: not
	// when it is archived. Empty when the loader does not say.
	Worktree string `json:"-"`
}

// CreatedAt reads when a voyage was started from its id, which is the date
// and time it was started, here, to the second.
func CreatedAt(id string) (time.Time, bool) {
	const layout = "060102-150405"
	if len(id) < len(layout) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(layout, id[:len(layout)], time.Local)
	return t, err == nil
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
// recently that it is about to. A role is about to as well when its letter was
// filed as recently and it was not told of it: the send may be at that now.
func (v Voyage) AtWork(name string, sessions map[string]claude.Session) bool {
	agent, now := v.Agents[name], time.Now()
	return sessions[agent.SessionID].Busy() || agent.Fresh(now) || Directs(name) && v.letterCame(name, now)
}

// letterCame says whether the named agent has an unread letter that it was
// told of so recently, or that was filed so recently when it was not told of
// it, that a turn on it may be about to start. After that nothing may be
// coming: a knock can fail, and is not tried again.
func (v Voyage) letterCame(name string, now time.Time) bool {
	unread := v.Unread(name)
	if len(unread) == 0 {
		return false
	}
	if v.Agents[name].Fresh(now) {
		return true
	}
	if !v.Untold(name) {
		return false
	}
	file, err := os.Stat(unread[len(unread)-1].Path)
	return err == nil && now.Sub(file.ModTime()) < Grace
}

// starting says whether a turn of the agent, which has none under way, may be
// about to start. A letter also brings back a role that does not run, but not
// an admiral.
func (v Voyage) starting(a AgentView) bool {
	switch {
	case a.Role == role.Admiral && (a.State == NotStarted || a.State == Stopped):
		return false
	case a.Role != role.Admiral && v.Agents[a.Role].Fresh(time.Now()):
		return true
	}
	return v.letterCame(a.Role, time.Now())
}

// InTurn says which of the voyage's agents have a turn under way or about to
// start, each in a few words: to pause the voyage now would cut it off. An
// admiral between turns is not one of them, though it may have a command
// running in the background.
func (v Voyage) InTurn(sessions map[string]claude.Session) []string {
	var at []string
	for _, a := range v.View(sessions).Agents {
		switch {
		case a.OnPrompt:
			at = append(at, "the "+a.Role+" waits for the user in the middle of a turn")
		case a.State == Working:
			at = append(at, "the "+a.Role+" works")
		case v.starting(a):
			at = append(at, "the "+a.Role+" is about to start on a letter")
		}
	}
	return at
}

// NeedsResume says whether the voyage is to be resumed before it is shown:
// it is not open, or its admiral, or an agent that owes a letter, does not
// run. A quick voyage never is: it has nothing to resume.
func (v Voyage) NeedsResume(sessions map[string]claude.Session) bool {
	if v.Quick {
		return false
	}
	if v.State != Open {
		return true
	}
	return slices.ContainsFunc(v.Roles(), func(name string) bool {
		agent := v.Agents[name]
		return (name == role.Admiral || agent.SessionID != "" && v.Owes(name)) && !sessions[agent.SessionID].Runs()
	})
}

// NotBack says that a voyage was resumed, but that some of its agents could
// not be brought back, as one whose role is turned off or gone cannot. The
// voyage can be shown all the same.
type NotBack struct {
	Roles []string // the agents that are not back
	Err   error    // why, for each
}

func (n NotBack) Error() string { return n.Err.Error() }

func (n NotBack) Unwrap() error { return n.Err }

// View combines the voyage with Claude Code's sessions.
func (v Voyage) View(sessions map[string]claude.Session) View {
	view := View{ID: v.ID, Name: v.Name, PR: v.PR, State: v.State, Active: v.Active, Quick: v.Quick, NeedsResume: v.NeedsResume(sessions)}
	view.Created, _ = CreatedAt(v.ID)
	for _, name := range v.Roles() {
		view.Agents = append(view.Agents, v.agentView(name, sessions))
	}
	// An admiral between turns is idle while a role is at work, or when a
	// letter has just come and its turn is about to start. Otherwise no
	// agent of the voyage is in a turn or at work, and it is the user's move.
	// A role on a prompt is not at work, however lately it was told of a
	// letter.
	atWork := func(a AgentView) bool {
		return a.Role != role.Admiral && !a.OnPrompt && v.AtWork(a.Role, sessions)
	}
	for i, a := range view.Agents {
		if a.Role == role.Admiral && a.State == Idle && !v.letterCame(a.Role, time.Now()) && !slices.ContainsFunc(view.Agents, atWork) {
			view.Agents[i].State = Waiting
		}
	}
	return view
}

// Standing is the view of an agent that talks to the user: a voyage's
// admiral, or the repo's governor. It works only while it takes a turn.
// Between turns it is idle here: when it then waits for the user is for View
// to say, and for the governor's own. A session busy between turns has a
// background command running, as the admiral's "armada wait" is.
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
	}
	return a
}

func (v Voyage) agentView(name string, sessions map[string]claude.Session) AgentView {
	agent := v.Agents[name]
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
	a.Unread = len(v.Unread(name))
	return a
}

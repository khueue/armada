package cmd

import (
	"errors"
	"fmt"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
)

var (
	// waitEvery is how often Armada looks at the sessions when it waits for
	// something.
	waitEvery = 3 * time.Second
	// waitGrace is how long after an agent was told of a letter its session
	// may look idle, or gone, without it counting: Claude Code takes a
	// moment to list it as working.
	waitGrace = 15 * time.Second
)

// knockPrompt is what a session is told when it has a letter.
const knockPrompt = "Armada: you have a letter. Run `armada inbox`."

// fresh says whether the agent was told of a letter so recently that its
// session may not show it yet.
func fresh(a voyage.Agent, now time.Time) bool {
	return now.Sub(a.ToldAt) < waitGrace
}

// idle says whether the agent's session runs and does nothing, and would
// have started by now on what it was last told.
func idle(a voyage.Agent, session claude.Session, now time.Time) bool {
	return session.Runs() && !session.Busy() && !session.OnPrompt() && !fresh(a, now)
}

// outcome is what reach did.
type outcome struct {
	said string // what became of the one the letter is to, after its name
	anew bool   // its session was started or continued, and has no pane
}

// reach makes sure that the one a letter was filed for hears of it. One that runs is knocked on, and goes on with what
// it does. A role that does not run is started, or brought back from its
// transcript. The admiral and the governor are the user's sessions, and are
// knocked on when they run and otherwise left alone, as anyone is who waits
// for the user. Nobody is told twice of the same letter.
//
// With interrupt a role is stopped in the middle of its work and told now.
//
// In a voyage that has been closed meanwhile nobody is told but the
// governor, who is no part of it.
func reach(root string, m *voyage.Voyage, to string, interrupt bool) (outcome, error) {
	// Held to the end: two commands that start or continue one session at
	// the same time give a copy of it, or end each other's turn.
	unlock, err := m.LockAgent(to)
	if err != nil {
		return outcome{}, err
	}
	defer unlock()
	if m.Closed && to != role.Governor {
		return outcome{said: "is not told, as the voyage is closed: the letter waits"}, nil
	}
	if !interrupt && !m.Untold(to) {
		return outcome{said: "knows of it already"}, nil
	}
	agent := m.Agents[to]
	if interrupt {
		agent.ToldAt = time.Time{} // whatever it was told just now, it is told again
	}
	dir := m.WorktreePath(root)
	if to == role.Governor {
		g, err := governor.Load(root)
		if err != nil {
			return outcome{}, err
		}
		agent.SessionID, dir = g.SessionID, root
	}
	session, err := settled(agent)
	if err != nil {
		return outcome{}, err
	}

	directs := voyage.Directs(to)
	switch {
	case directs && agent.SessionID == "":
		return outcome{"is started", true}, start(root, m, to)
	case directs && interrupt:
		return outcome{"is interrupted and told", true}, continueAgent(root, m, to)
	case directs && !session.Runs():
		return outcome{"is brought back and told", true}, continueAgent(root, m, to)
	case !session.Runs():
		return outcome{said: "does not run: the letter waits"}, nil
	case session.OnPrompt():
		return outcome{said: "waits for the user: the letter waits too"}, nil
	}

	missed := claude.Knock(dir, agent.SessionID, knockPrompt)
	if missed == nil {
		return outcome{said: "is told"}, told(m, to, nil)
	}
	// It may have ended its turn meanwhile, or have got the prompt though
	// Claude Code did not say so in the words Armada knows.
	sessions, err := claude.Sessions()
	if err != nil {
		return outcome{}, err
	}
	if err := m.Reload(); err != nil {
		return outcome{}, err
	}
	if len(m.Unread(to)) == 0 {
		return outcome{said: "has read it"}, nil
	}
	if directs && idle(agent, sessions[agent.SessionID], time.Now()) {
		return outcome{"is stopped, continued and told", true}, continueAgent(root, m, to)
	}
	return outcome{said: fmt.Sprintf("could not be told, and the letter waits until it looks in its inbox (%v)", missed)}, nil
}

// settled returns the agent's session as Claude Code lists it. One that was
// just told of a letter, and so may be coming back, is given the time to.
func settled(agent voyage.Agent) (claude.Session, error) {
	for {
		sessions, err := claude.Sessions()
		session := sessions[agent.SessionID]
		if err != nil || session.Runs() || agent.SessionID == "" || !fresh(agent, time.Now()) {
			return session, err
		}
		time.Sleep(waitEvery)
	}
}

// start starts the role's agent, with the role's model and tools.
func start(root string, m *voyage.Voyage, name string) error {
	r, err := role.Find(root, name)
	if err != nil {
		return err
	}
	prompt := fmt.Sprintf("You are the %s of the Armada voyage %q. Run `armada guide %s` and follow it. You have a letter: run `armada inbox`.", name, m.Name, name)
	sessionID, err := claude.Start(m.WorktreePath(root), m.Name+" "+name, options(r), prompt)
	if err != nil {
		return fmt.Errorf("the %s did not start: %w", name, err)
	}
	return told(m, name, func(a *voyage.Agent) { a.SessionID = sessionID })
}

// continueAgent tells the role's agent of its letter in a new turn of the
// same conversation, after stopping it when it runs.
func continueAgent(root string, m *voyage.Voyage, name string) error {
	r, err := role.Find(root, name)
	if err == nil {
		err = claude.Continue(m.WorktreePath(root), m.Agents[name].SessionID, options(r), knockPrompt)
	}
	if err != nil {
		return fmt.Errorf("the %s could not be told: %w", name, err)
	}
	return told(m, name, nil)
}

// told records that the agent has been told of the letters it had when it
// was reached for, and what else changed with it.
func told(m *voyage.Voyage, name string, change func(*voyage.Agent)) error {
	newest := m.Newest(name)
	return m.Change(func(m *voyage.Voyage) {
		m.MarkTold(name, newest, time.Now())
		if change != nil {
			a := m.Agents[name]
			change(&a)
			m.Agents[name] = a
		}
	})
}

// showPanes opens the panes that the voyage's agents lack, in the tab that
// shows the voyage if one does: a new agent gets one, and one that was
// continued gets its pane again, as that closes the one it had. Whoever runs
// this may not know that it is in Rex, so it is tried whenever there is a
// rex to ask.
func showPanes(root string, m voyage.Voyage) error {
	err := withRex(func() error {
		sessions, err := claude.Sessions()
		if err == nil {
			_, err = panes(root, m, sessions, "")
		}
		return err
	})
	if err != nil {
		return errors.Join(errors.New("the agent runs, but its pane did not open"), err)
	}
	return nil
}

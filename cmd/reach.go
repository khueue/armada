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

// waitEvery is how often Armada looks again when it waits for something: at
// the sessions, or for new letters.
var waitEvery = 3 * time.Second

// knockPrompt is what a session is told when it has a letter.
const knockPrompt = "Armada: you have a letter. Run `armada inbox`."

// idle says whether the agent's session runs and does nothing, and would
// have started by now on what it was last told.
func idle(a voyage.Agent, session claude.Session, now time.Time) bool {
	return session.Runs() && !session.Busy() && !session.OnPrompt() && !a.Fresh(now)
}

// outcome is what reach did.
type outcome struct {
	said string // what became of the one the letter is to, after its name
	anew bool   // its session was started or continued, and has no pane
}

// reach makes sure that the one a letter was filed for hears of it. One that
// runs is knocked on, and goes on with what it does. A role that does not
// run is started, or brought back from its transcript. The admiral and the
// governor are the user's sessions, and are knocked on when they run and
// otherwise left alone, as anyone is who waits for the user. The one exception
// is a session left up over an update of Claude Code: see restart. Nobody is
// told twice of the same letter.
//
// In a voyage that has been paused meanwhile, or archived, nobody is told but the
// governor, who is no part of it.
func reach(root string, v *voyage.Voyage, to string) (outcome, error) {
	// Held to the end: two commands that start or continue one session at
	// the same time give a copy of it, or end each other's turn.
	unlock, err := v.LockAgent(to)
	if err != nil {
		return outcome{}, err
	}
	defer unlock()
	if v.State != voyage.Open && to != role.Governor {
		return outcome{said: "is not told, as the voyage is " + v.State + ": the letter waits"}, nil
	}
	if !v.Untold(to) {
		return outcome{said: "knows of it already"}, nil
	}
	agent := v.Agents[to]
	dir := v.WorktreePath(root)
	if to == role.Governor {
		// Every voyage has the same governor, so the lock above does not do:
		// a restart would cut off the turn that a letter in another voyage
		// had just started.
		unlock, err := governor.Lock(root)
		if err != nil {
			return outcome{}, err
		}
		defer unlock()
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
		return outcome{"is started", true}, start(root, v, to)
	case directs && !session.Runs():
		return outcome{"is brought back and told", true}, continueAgent(root, v, to)
	case !session.Runs():
		return outcome{said: "does not run: the letter waits"}, nil
	case session.OnPrompt():
		return outcome{said: "waits for the user: the letter waits too"}, nil
	}

	missed := claude.Knock(dir, agent.SessionID, knockPrompt)
	if missed == nil {
		return outcome{said: "is told"}, told(v, to, nil)
	}
	// It may have ended its turn meanwhile, or have got the prompt though
	// Claude Code did not say so in the words Armada knows.
	sessions, err := claude.Sessions()
	if err != nil {
		return outcome{}, err
	}
	if err := v.Reload(); err != nil {
		return outcome{}, err
	}
	if len(v.Unread(to)) == 0 {
		return outcome{said: "has read it"}, nil
	}
	free := idle(agent, sessions[agent.SessionID], time.Now())
	older := !directs && errors.Is(missed, claude.ErrOtherBuild)
	switch {
	case directs && free:
		return outcome{"is stopped, continued and told", true}, continueAgent(root, v, to)
	case older && free:
		return restart(v, to, dir, agent)
	case older:
		return outcome{said: "runs an older Claude Code and could not be told: the letter waits until it looks in its inbox or is restarted"}, nil
	}
	return outcome{said: fmt.Sprintf("could not be told, and the letter waits until it looks in its inbox (%v)", missed)}, nil
}

// restart gets the admiral or the governor, idle and left up over an update
// of Claude Code, onto the build that is installed, and knocks once more. Its
// pane stays open and its conversation is kept, so it is not brought back as a
// role is.
func restart(v *voyage.Voyage, to, dir string, agent voyage.Agent) (outcome, error) {
	if err := claude.Respawn(claude.ShortID(agent.SessionID)); err != nil {
		return outcome{said: fmt.Sprintf("runs an older Claude Code and could not be restarted: the letter waits until it looks in its inbox or is restarted (%v)", err)}, nil
	}
	// Without a process there is nobody to knock on, so it is given the time to
	// come back that one gets that was just told of a letter.
	agent.ToldAt = time.Now()
	session, err := settled(agent)
	if err != nil {
		return outcome{}, err
	}
	missed := errors.New("its session does not run")
	if session.Runs() {
		missed = claude.Knock(dir, agent.SessionID, knockPrompt)
	}
	if missed != nil {
		return outcome{said: fmt.Sprintf("ran an older Claude Code and was restarted, but could not be told, and the letter waits until it looks in its inbox (%v)", missed)}, nil
	}
	return outcome{said: "ran an older Claude Code, and is restarted and told"}, told(v, to, nil)
}

// settled returns the agent's session as Claude Code lists it. One that was
// just told of a letter, and so may be coming back, is given the time to.
func settled(agent voyage.Agent) (claude.Session, error) {
	for {
		sessions, err := claude.Sessions()
		session := sessions[agent.SessionID]
		if err != nil || session.Runs() || agent.SessionID == "" || !agent.Fresh(time.Now()) {
			return session, err
		}
		time.Sleep(waitEvery)
	}
}

// start starts the role's agent, with the role's model and tools.
func start(root string, v *voyage.Voyage, name string) error {
	r, err := role.FindEnabled(root, name)
	if err != nil {
		return err
	}
	prompt := fmt.Sprintf("You are the %s of the Armada voyage %q. Run `armada guide %s` and follow it. You have a letter: run `armada inbox`.", name, v.Name, name)
	sessionID, err := claude.Start(v.WorktreePath(root), v.Name+" "+name, options(r), prompt)
	if err != nil {
		return fmt.Errorf("the %s did not start: %w", name, err)
	}
	return told(v, name, func(a *voyage.Agent) { a.SessionID = sessionID })
}

// continueAgent tells the role's agent of its letter in a new turn of the
// same conversation, after stopping it when it runs.
func continueAgent(root string, v *voyage.Voyage, name string) error {
	r, err := role.FindEnabled(root, name)
	if err == nil {
		err = claude.Continue(v.WorktreePath(root), v.Agents[name].SessionID, options(r), knockPrompt)
	}
	if err != nil {
		return fmt.Errorf("the %s could not be told: %w", name, err)
	}
	return told(v, name, nil)
}

// told records that the agent has been told of the letters it had when it
// was reached for, and what else changed with it.
func told(v *voyage.Voyage, name string, change func(*voyage.Agent)) error {
	newest := v.Newest(name)
	return v.Change(func(v *voyage.Voyage) {
		v.MarkTold(name, newest, time.Now())
		if change != nil {
			a := v.Agents[name]
			change(&a)
			v.Agents[name] = a
		}
	})
}

// showPanes opens the panes that the voyage's agents lack, in the tab that
// shows the voyage if one does: a new agent gets one, and one that was
// continued gets its pane again, as that closes the one it had. Whoever runs
// this may not know that it is in Rex, so it is tried whenever there is a
// rex to ask.
func showPanes(root string, v voyage.Voyage) error {
	err := withRex(func() error {
		sessions, err := claude.Sessions()
		if err == nil {
			_, err = panes(root, v, sessions, "")
		}
		return err
	})
	if err != nil {
		return errors.Join(errors.New("the agent runs, but its pane did not open"), err)
	}
	return nil
}

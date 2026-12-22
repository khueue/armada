package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

// pauseIdle leaves a voyage as it is where a turn would be cut off. A pause
// by a rule, as the governor's, is run with it.
var pauseIdle bool

var pauseCmd = &cobra.Command{
	Use:   "pause <name>",
	Short: "Pause a voyage: stop its agents and close their panes, losing nothing",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		said, err := pauseVoyage(root, args[0], pauseIdle)
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), said)
		return nil
	},
}

// pauseVoyage pauses a voyage: it stops and removes the sessions of its
// agents, closes their panes and hides its shell. The worktree, the branch
// and the folder stay. A voyage whose agents cannot be stopped stays open,
// but for the admiral, which goes last. With idle so does one with an agent
// whose turn is under way or about to start, and the error says who. A
// paused voyage is paused again: whatever sessions and panes it has left go.
// It returns what it did, in a sentence.
func pauseVoyage(root, name string, idle bool) (string, error) {
	v, err := voyage.Find(root, name)
	if err != nil {
		return "", err
	}
	if err := voyage.CheckStep(v.Name, v.State, voyage.Pause, v.Quick); err != nil {
		return "", err
	}
	// Nothing is done when Claude Code cannot say what runs.
	sessions, err := claude.Sessions()
	if err != nil {
		return "", err
	}
	// It is paused from here on, so that no letter starts an agent that has
	// been stopped. One that is being started now is waited for.
	wasOpen := v.State == voyage.Open
	err = v.TryChange(func(v *voyage.Voyage) error {
		if err := voyage.CheckStep(v.Name, v.State, voyage.Pause, v.Quick); err != nil {
			return err
		}
		if at := v.InTurn(sessions); idle && len(at) > 0 {
			stays := "stays open"
			if v.State == voyage.Paused {
				stays = "is paused already, and is left as it is"
			}
			return fmt.Errorf("voyage %s %s: %s", name, stays, strings.Join(at, ", "))
		}
		v.State = voyage.Paused
		return nil
	})
	if err != nil {
		return "", err
	}
	// The admiral goes last, after everything is recorded: when the admiral runs
	// this itself, removing its session ends this command too. So the voyage
	// stays paused when its session cannot be removed.
	for _, agent := range v.Others() {
		if err = removeAgent(&v, agent); err != nil {
			break
		}
	}
	if err == nil {
		err = withRex(func() error { return putAway(voyagePanes(root, name)) })
	}
	if err == nil && !v.Quick {
		err = removeAgent(&v, role.Admiral)
		wasOpen = false
	}
	if err != nil {
		if wasOpen {
			err = errors.Join(err, v.Change(func(v *voyage.Voyage) { v.State = voyage.Open }))
		}
		return "", err
	}
	return "Voyage " + name + " paused: its agents are stopped, and nothing is lost", nil
}

// removeAgent stops the agent and takes its session off Claude Code's list.
// It waits for a command that is starting or continuing the agent.
func removeAgent(v *voyage.Voyage, name string) error {
	unlock, err := v.LockAgent(name)
	if err != nil {
		return err
	}
	defer unlock()
	sessions, err := claude.Sessions()
	if err != nil {
		return err
	}
	return removeSession(sessions, v.Agents[name].SessionID)
}

// removeSession takes a session off Claude Code's list, given the sessions
// that run. One that was stopped is still on that list, though not among
// those that run, and one that is gone is not: there is no telling them
// apart, and nothing runs in either, so for them a failure is none.
func removeSession(sessions map[string]claude.Session, sessionID string) error {
	if session, listed := sessions[sessionID]; listed {
		return claude.Remove(session.ID)
	}
	if sessionID != "" {
		_ = claude.Remove(claude.ShortID(sessionID))
	}
	return nil
}

func init() {
	pauseCmd.Flags().BoolVar(&pauseIdle, "idle", false, "leave the voyage as it is, and say who, when an agent has a turn under way or about to start")
	rootCmd.AddCommand(pauseCmd)
}

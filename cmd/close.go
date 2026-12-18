package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/gh"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

// closeIdle leaves a voyage open where a turn would be cut off. A close by a
// rule, as the governor's, is run with it.
var closeIdle bool

var closeCmd = &cobra.Command{
	Use:   "close <name>",
	Short: "End a voyage: stop its agents, and remove its worktree when safe",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		said, err := closeVoyage(root, args[0], closeIdle)
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), said)
		return nil
	},
}

// closeVoyage ends a voyage: it stops and removes the sessions of its
// agents, closes its panes, and removes the worktree when nothing in it can
// be lost. It returns what it did, in a sentence. A voyage whose agents
// cannot be stopped stays open, but for the admiral, which goes last. With
// idle so does one with an agent whose turn is under way or about to start,
// and the error says who.
func closeVoyage(root, name string, idle bool) (string, error) {
	v, err := voyage.Find(root, name)
	if err != nil {
		return "", err
	}
	// Nothing is done when Claude Code cannot say what runs.
	sessions, err := claude.Sessions()
	if err != nil {
		return "", err
	}
	// It is closed from here on, so that no letter starts an agent that has
	// been stopped. One that is being started now is waited for.
	wasOpen := v.State == voyage.Open
	err = v.TryChange(func(v *voyage.Voyage) error {
		if at := v.InTurn(sessions); idle && len(at) > 0 {
			stays := "stays open"
			if v.State != voyage.Open {
				stays = "is closed already, and is left as it is"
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
	// stays closed when its session cannot be removed.
	for _, agent := range v.Roles()[1:] {
		if err = removeAgent(&v, agent); err != nil {
			break
		}
	}
	if err == nil {
		err = withRex(func() error { return closeVoyagePanes(name) })
	}
	if err != nil {
		if wasOpen {
			err = errors.Join(err, v.Change(func(v *voyage.Voyage) { v.State = voyage.Open }))
		}
		return "", err
	}

	said, state := ", worktree removed", voyage.Archived
	if _, err := os.Stat(v.WorktreePath(root)); err != nil {
		said = ": its worktree was gone already"
	} else if reason := keepWorktree(root, &v); reason != "" {
		said, state = ", worktree kept: "+reason, voyage.Paused
	} else if err := git.RemoveWorktree(root, v.WorktreePath(root)); err != nil {
		said, state = ", worktree kept: "+err.Error(), voyage.Paused
	}
	pr := v.PR // as keepWorktree found it
	if err := v.Change(func(v *voyage.Voyage) { v.PR, v.State = pr, state }); err != nil {
		return "", err
	}
	if err := removeAgent(&v, role.Admiral); err != nil {
		return "", err
	}
	return "Voyage " + name + " closed" + said, nil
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

// keepWorktree says why the voyage's worktree must stay, or "" when it can
// go: its PR is merged or closed, it is clean, and nothing is unpushed. It
// records the PR's number in the voyage.
func keepWorktree(root string, v *voyage.Voyage) string {
	pr, has, err := gh.ForBranch(root, v.Branch)
	switch {
	case err != nil:
		return "could not look up the PR (" + err.Error() + ")"
	case !has:
		return "the branch has no PR"
	}
	v.PR = pr.Number
	if pr.State == "OPEN" {
		return fmt.Sprintf("PR #%d is open", pr.Number)
	}
	if dirty, err := git.Dirty(v.WorktreePath(root)); err != nil || dirty {
		return "it has changes that are not committed"
	}
	if n, err := git.Unpushed(root, v.Branch); err != nil || n > 0 {
		return "the branch has commits that are not pushed"
	}
	return ""
}

func init() {
	closeCmd.Flags().BoolVar(&closeIdle, "idle", false, "leave the voyage open, and say who, when an agent has a turn under way or about to start")
	rootCmd.AddCommand(closeCmd)
}

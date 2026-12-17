package cmd

import (
	"fmt"
	"os"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/gh"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var closeCmd = &cobra.Command{
	Use:   "close <name>",
	Short: "End a voyage: stop its agents, and remove its worktree when safe",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		said, err := closeVoyage(root, args[0])
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), said)
		return nil
	},
}

// closeVoyage ends a voyage: it stops and removes the sessions of its
// agents, closes its panes, and removes the worktree when nothing in it can be
// lost. It returns what it did, in a sentence.
func closeVoyage(root, name string) (string, error) {
	m, err := voyage.Find(root, name)
	if err != nil {
		return "", err
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return "", err
	}
	// The admiral goes last, after everything is recorded: when the admiral runs
	// this itself, removing its session ends this command too.
	for _, agent := range m.Roles()[1:] {
		if err := removeSession(sessions, m.Agents[agent].SessionID); err != nil {
			return "", err
		}
	}
	if err := withRex(func() error { return closeVoyagePanes(name) }); err != nil {
		return "", err
	}

	said := "worktree removed"
	if reason := keepWorktree(root, &m); reason != "" {
		said = "worktree kept: " + reason
	} else if err := git.RemoveWorktree(root, m.WorktreePath(root)); err != nil {
		said = "worktree kept: " + err.Error()
	}
	pr := m.PR // as keepWorktree found it
	err = m.Change(func(m *voyage.Voyage) {
		m.Closed = true
		if pr != 0 {
			m.PR = pr
		}
	})
	if err != nil {
		return "", err
	}
	if err := removeSession(sessions, m.Agents[role.Admiral].SessionID); err != nil {
		return "", err
	}
	return "Voyage " + name + " closed, " + said, nil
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
func keepWorktree(root string, m *voyage.Voyage) string {
	worktree := m.WorktreePath(root)
	if _, err := os.Stat(worktree); err != nil {
		return "it is gone already"
	}
	pr, has, err := gh.ForBranch(root, m.Branch)
	switch {
	case err != nil:
		return "could not look up the PR (" + err.Error() + ")"
	case !has:
		return "the branch has no PR"
	}
	m.PR = pr.Number
	if pr.State == "OPEN" {
		return fmt.Sprintf("PR #%d is open", pr.Number)
	}
	if dirty, err := git.Dirty(worktree); err != nil || dirty {
		return "it has changes that are not committed"
	}
	if n, err := git.Unpushed(root, m.Branch); err != nil || n > 0 {
		return "the branch has commits that are not pushed"
	}
	return ""
}

func init() {
	rootCmd.AddCommand(closeCmd)
}

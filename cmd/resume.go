package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

// resumeNoOpen leaves the panes as they are. The governor resumes a voyage
// this way: its pane is beside the tree, where the voyage would be shown.
var resumeNoOpen bool

var resumeCmd = &cobra.Command{
	Use:   "resume <name>",
	Short: "Bring a voyage back after a restart, or open a closed one again",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		said, err := resumeVoyage(root, args[0])
		if said != "" {
			fmt.Fprintln(cmd.OutOrStdout(), said)
		}
		if err != nil {
			return err
		}
		if rex.Self() != "" && !resumeNoOpen {
			return openVoyage(root, args[0], role.Admiral)
		}
		return nil
	},
}

// resumeVoyage brings a voyage back: the admiral, and every agent that owes
// a word, are restarted from their transcripts when they no longer run.
// They are told nothing: each comes back idle, with its conversation, and
// waits for the user or the admiral. The others come back with their next
// letter. It returns what it did, in a sentence: when some came
// back and others did not, with an error.
func resumeVoyage(root, name string) (string, error) {
	m, err := voyage.Find(root, name)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(m.WorktreePath(root)); err != nil {
		return "", fmt.Errorf("voyage %s has no worktree any more", name)
	}
	// Nothing is done when Claude Code cannot say what runs.
	if _, err := claude.Sessions(); err != nil {
		return "", err
	}
	var restarted []string
	var errs []error
	for _, agent := range m.Roles() {
		did, err := resumeAgent(root, &m, agent)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", agent, err))
		} else if did {
			restarted = append(restarted, agent)
		}
	}
	// An open voyage is in the tree, whether it was forgotten or not.
	if m.Closed || m.Forgotten {
		errs = append(errs, m.Change(func(m *voyage.Voyage) { m.Closed, m.Forgotten = false, false }))
	}
	err = errors.Join(errs...)
	switch {
	case len(restarted) > 0:
		return "Voyage " + name + ": restarted " + strings.Join(restarted, ", "), err
	case err != nil:
		return "", err
	}
	return "Voyage " + name + ": nothing to restart", nil
}

// resumeAgent restarts the agent when resumeVoyage brings it back, and says
// whether it did. It looks at the session while no other command starts or
// stops the agent: a letter may have brought it back a moment ago, and to
// restart it then would cut it off.
func resumeAgent(root string, m *voyage.Voyage, name string) (bool, error) {
	unlock, err := m.LockAgent(name)
	if err != nil {
		return false, err
	}
	defer unlock()
	agent := m.Agents[name]
	if agent.SessionID == "" || name != role.Admiral && !m.Owes(name) {
		return false, nil
	}
	session, err := settled(agent)
	if err != nil || session.Runs() {
		return false, err
	}
	r, err := role.Find(root, name)
	if err != nil {
		return false, err
	}
	return true, claude.Resume(m.WorktreePath(root), agent.SessionID, options(r), "")
}

func init() {
	resumeCmd.Flags().BoolVar(&resumeNoOpen, "no-open", false, "do not show the voyage in Rex: the panes stay as they are")
	rootCmd.AddCommand(resumeCmd)
}

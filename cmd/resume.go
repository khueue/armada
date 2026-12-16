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

// resumeVoyage brings a voyage back: the admiral, and every agent whose task
// has no report, are restarted from their transcripts when Claude Code no
// longer lists them. They are told nothing: each comes back idle, with its
// conversation, and waits for the user or the admiral. The others come back
// with their next task. It returns what it did, in a sentence: when some came
// back and others did not, with an error.
func resumeVoyage(root, name string) (string, error) {
	m, err := voyage.Find(root, name)
	if err != nil {
		return "", err
	}
	worktree := m.WorktreePath(root)
	if _, err := os.Stat(worktree); err != nil {
		return "", fmt.Errorf("voyage %s has no worktree any more", name)
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return "", err
	}
	var restarted []string
	var errs []error
	for _, agent := range m.Roles() {
		sessionID := m.Agents[agent].SessionID
		if _, listed := sessions[sessionID]; listed || sessionID == "" {
			continue
		}
		if task, has := m.LastTask(agent); agent != role.Admiral && (!has || task.Status != voyage.TaskWorking) {
			continue
		}
		r, err := role.Find(root, agent)
		if err == nil {
			err = claude.Resume(worktree, sessionID, options(r), "")
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", agent, err))
			continue
		}
		restarted = append(restarted, agent)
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

func init() {
	resumeCmd.Flags().BoolVar(&resumeNoOpen, "no-open", false, "do not show the voyage in Rex: the panes stay as they are")
	rootCmd.AddCommand(resumeCmd)
}

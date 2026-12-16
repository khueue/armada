package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/rex"
	roles "github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var startTask string

var startCmd = &cobra.Command{
	Use:   "start <role> --task <file>",
	Short: "Hand a role a task, starting or continuing its agent",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		role := args[0]
		switch role {
		case roles.Admiral:
			return fmt.Errorf("the admiral is not a role to start")
		case roles.Governor:
			return fmt.Errorf("the governor is not a role to start: it is no part of a voyage")
		}
		text, err := os.ReadFile(startTask)
		if err != nil {
			return fmt.Errorf("the task file: %w", err)
		}
		root, m, err := currentVoyage()
		if err != nil {
			return err
		}
		settings, err := roles.Find(root, role)
		if err != nil {
			return err
		}

		task := m.AddTask(role, time.Now())
		if err := m.Save(); err != nil {
			return err
		}
		if err := os.WriteFile(m.TaskFile(task.ID), text, 0o644); err != nil {
			return err
		}
		// A task written in the voyage's tasks folder is moved, not copied.
		if given, err := filepath.Abs(startTask); err == nil && filepath.Dir(given) == filepath.Dir(m.TaskFile(task.ID)) && given != m.TaskFile(task.ID) {
			os.Remove(given)
		}

		prompt := fmt.Sprintf("Your task: %s\nWrite your report to: %s\nRun `armada guide %s` for your rules, unless you have them from an earlier task.",
			m.TaskFile(task.ID), m.ReportFile(task.ID), role)
		worktree := filepath.Join(root, m.Worktree)
		if agent := m.Agents[role]; agent.SessionID != "" {
			err = claude.Continue(worktree, agent.SessionID, options(settings), prompt)
		} else {
			var sessionID string
			sessionID, err = claude.Start(worktree, m.Name+" "+role, options(settings), prompt)
			if err == nil {
				m.Agents[role] = voyage.Agent{SessionID: sessionID}
			}
		}
		if err != nil {
			m.SetStatus(task.ID, voyage.TaskFailed)
			return errors.Join(err, m.Save())
		}
		if err := m.Save(); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "%s: task %s\n", role, task.ID)
		// A tab that shows the voyage gets the agent's pane: a new one, or
		// again, as continuing a session closes the pane it had. The admiral's
		// session may not know it is in Rex, so this is tried whenever there
		// is a rex to ask.
		if _, err := exec.LookPath("rex"); err == nil {
			sessions, err := claude.Sessions()
			if err == nil {
				_, err = panes(root, m, sessions, "")
			}
			if err != nil && rex.Self() != "" {
				fmt.Fprintf(cmd.ErrOrStderr(), "The agent runs, but its pane did not open: %v\n", err)
			}
		}
		return nil
	},
}

// currentVoyage returns the main checkout and the voyage whose worktree
// Armada is started in.
func currentVoyage() (string, voyage.Voyage, error) {
	root, err := repoRoot()
	if err != nil {
		return "", voyage.Voyage{}, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", voyage.Voyage{}, err
	}
	worktree, err := git.Toplevel(dir)
	if err != nil {
		return "", voyage.Voyage{}, err
	}
	m, err := voyage.ForWorktree(root, worktree)
	if m.Agents == nil {
		m.Agents = map[string]voyage.Agent{}
	}
	return root, m, err
}

func init() {
	startCmd.Flags().StringVar(&startTask, "task", "", "the file with the task")
	_ = startCmd.MarkFlagRequired("task")
	rootCmd.AddCommand(startCmd)
}

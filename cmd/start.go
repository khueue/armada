package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var startTask string

var startCmd = &cobra.Command{
	Use:   "start <role> --task <file>",
	Short: "Hand a role a task, starting or continuing its agent",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		switch name {
		case role.Admiral:
			return fmt.Errorf("the admiral is not a role to start")
		case role.Governor:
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
		r, err := role.Find(root, name)
		if err != nil {
			return err
		}
		task, err := handTask(root, &m, r, text)
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "%s: task %s\n", name, task.ID)
		// A tab that shows the voyage gets the agent's pane: a new one, or
		// again, as continuing a session closes the pane it had. The admiral's
		// session may not know it is in Rex, so this is tried whenever there
		// is a rex to ask.
		err = withRex(func() error {
			sessions, err := claude.Sessions()
			if err == nil {
				_, err = panes(root, m, sessions, "")
			}
			return err
		})
		if err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "The agent runs, but its pane did not open: %v\n", err)
		}
		return nil
	},
}

// handTask records a task for the role and starts its agent on it, or
// continues the agent it has. A task whose agent does not start has failed.
func handTask(root string, m *voyage.Voyage, r role.Role, text []byte) (voyage.Task, error) {
	var task voyage.Task
	if err := m.Change(func(m *voyage.Voyage) { task = m.AddTask(r.Name, time.Now()) }); err != nil {
		return task, err
	}
	if err := os.WriteFile(m.TaskFile(task.ID), text, 0o644); err != nil {
		return task, err
	}
	// A task written in the voyage's tasks folder is moved, not copied.
	if given, err := filepath.Abs(startTask); err == nil && filepath.Dir(given) == filepath.Dir(m.TaskFile(task.ID)) && given != m.TaskFile(task.ID) {
		os.Remove(given)
	}
	prompt := fmt.Sprintf("Your task: %s\nWrite your report to: %s\nRun `armada guide %s` for your rules, unless you have them from an earlier task.",
		m.TaskFile(task.ID), m.ReportFile(task.ID), r.Name)
	worktree := m.WorktreePath(root)
	if agent := m.Agents[r.Name]; agent.SessionID != "" {
		err := claude.Continue(worktree, agent.SessionID, options(r), prompt)
		if err == nil {
			return task, nil
		}
		return task, errors.Join(err, m.Change(func(m *voyage.Voyage) { m.SetStatus(task.ID, voyage.TaskFailed) }))
	}
	sessionID, err := claude.Start(worktree, m.Name+" "+r.Name, options(r), prompt)
	return task, errors.Join(err, m.Change(func(m *voyage.Voyage) {
		if err != nil {
			m.SetStatus(task.ID, voyage.TaskFailed)
			return
		}
		m.Agents[r.Name] = voyage.Agent{SessionID: sessionID}
	}))
}

func init() {
	startCmd.Flags().StringVar(&startTask, "task", "", "the file with the task")
	_ = startCmd.MarkFlagRequired("task")
	rootCmd.AddCommand(startCmd)
}

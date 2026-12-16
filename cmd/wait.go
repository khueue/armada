package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

// Exit codes of "armada wait".
const (
	exitPrompt = 3 // an agent waits on a permission prompt
	exitEnded  = 4 // an agent's session ended without a report
	exitAsking = 5 // an agent ended its turn with a question
)

var (
	// waitEvery is how often "armada wait" looks.
	waitEvery = 3 * time.Second
	// waitGrace is how long after a task's start a session may look finished
	// without it counting: Claude Code takes a moment to list it as working.
	waitGrace = 15 * time.Second
)

var waitCmd = &cobra.Command{
	Use:   "wait <role>...",
	Short: "Return when each role has reported, or one needs attention",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, m, err := currentVoyage()
		if err != nil {
			return err
		}
		worktree := m.WorktreePath(root)
		for {
			m, err := voyage.ForWorktree(root, worktree)
			if err != nil {
				return err
			}
			sessions, err := claude.Sessions()
			if err != nil {
				return err
			}
			before := fmt.Sprint(m.Tasks)
			pending, exit := look(&m, args, sessions, time.Now())
			// Saving only what changed keeps a task that "armada start"
			// records meanwhile.
			if fmt.Sprint(m.Tasks) != before {
				if err := m.Save(); err != nil {
					return err
				}
			}
			if exit != nil {
				return exit
			}
			if !pending {
				for _, role := range args {
					task, _ := m.LastTask(role)
					fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", role, m.ReportFile(task.ID))
				}
				return nil
			}
			time.Sleep(waitEvery)
		}
	},
}

// look checks each role's newest task once. It says whether a role is still
// working, or returns the exit that ends the wait.
func look(m *voyage.Voyage, roles []string, sessions map[string]claude.Session, now time.Time) (pending bool, exit error) {
	for _, role := range roles {
		task, ok := m.LastTask(role)
		if !ok {
			return false, fmt.Errorf("%s has no task", role)
		}
		if _, err := os.Stat(m.ReportFile(task.ID)); err == nil {
			m.SetStatus(task.ID, voyage.TaskReported)
			continue
		}
		session, listed := sessions[m.Agents[role].SessionID]
		switch {
		case !listed:
			m.SetStatus(task.ID, voyage.TaskFailed)
			return false, &ExitError{exitEnded, role + ": its session is gone, and there is no report"}
		case session.Status == "waiting":
			return false, &ExitError{exitPrompt, role + ": waits on a " + session.WaitingFor}
		case session.Status == "busy" || session.State == "working" || now.Sub(task.StartedAt) < waitGrace:
			pending = true
		case session.State == "blocked":
			return false, &ExitError{exitAsking, role + ": asked something instead of reporting"}
		default:
			m.SetStatus(task.ID, voyage.TaskFailed)
			return false, &ExitError{exitEnded, role + ": ended its turn without a report"}
		}
	}
	return pending, nil
}

func init() {
	rootCmd.AddCommand(waitCmd)
}

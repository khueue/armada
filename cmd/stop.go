package cmd

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/khueue/armada/internal/role"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var stopCmd = &cobra.Command{
	Use:   "stop <role>...",
	Short: "Stop agents in the middle of their work",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if slices.Contains(args, role.Admiral) {
			return fmt.Errorf("the admiral is not a role to stop")
		}
		_, m, err := currentVoyage()
		if err != nil {
			return err
		}
		sessions, err := claude.Sessions()
		if err != nil {
			return err
		}
		var errs []error
		var failed []string // the tasks cut off
		for _, agent := range args {
			session, listed := sessions[m.Agents[agent].SessionID]
			if !listed {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: not running\n", agent)
				continue
			}
			if err := claude.Stop(session.ID); err != nil {
				errs = append(errs, err)
				continue
			}
			// A task without a report failed; one with a report stands.
			if task, has := m.LastTask(agent); has {
				if _, err := os.Stat(m.ReportFile(task.ID)); err != nil {
					failed = append(failed, task.ID)
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: stopped\n", agent)
		}
		// Stopping takes a while, and the record may have changed meanwhile:
		// it is read again, and written only when there is something to note.
		if len(failed) > 0 {
			_, m, err := currentVoyage()
			if err == nil {
				for _, id := range failed {
					m.SetStatus(id, voyage.TaskFailed)
				}
				err = m.Save()
			}
			errs = append(errs, err)
		}
		return errors.Join(errs...)
	},
}

func init() {
	rootCmd.AddCommand(stopCmd)
}

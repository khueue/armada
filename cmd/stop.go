package cmd

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var stopCmd = &cobra.Command{
	Use:   "stop <role>...",
	Short: "Stop agents in the middle of their work",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if slices.Contains(args, "admiral") {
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
		for _, role := range args {
			session, listed := sessions[m.Agents[role].SessionID]
			if !listed {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: not running\n", role)
				continue
			}
			if err := claude.Stop(session.ID); err != nil {
				errs = append(errs, err)
				continue
			}
			// A task without a report failed; one with a report stands.
			if task, has := m.LastTask(role); has {
				if _, err := os.Stat(m.ReportFile(task.ID)); err != nil {
					m.SetStatus(task.ID, voyage.TaskFailed)
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: stopped\n", role)
		}
		return errors.Join(append(errs, m.Save())...)
	},
}

func init() {
	rootCmd.AddCommand(stopCmd)
}

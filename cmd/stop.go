package cmd

import (
	"errors"
	"fmt"
	"slices"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/role"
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
		var errs []error
		for _, agent := range args {
			ran, err := stopAgent(&m, agent)
			switch {
			case err != nil:
				errs = append(errs, err)
			case ran:
				fmt.Fprintf(cmd.OutOrStdout(), "%s: stopped\n", agent)
			default:
				fmt.Fprintf(cmd.OutOrStdout(), "%s: not running\n", agent)
			}
		}
		return errors.Join(errs...)
	},
}

// stopAgent stops the agent when its session runs, and says whether it did.
// It waits for a command that is starting or continuing the agent.
func stopAgent(m *voyage.Voyage, name string) (ran bool, err error) {
	unlock, err := m.LockAgent(name)
	if err != nil {
		return false, err
	}
	defer unlock()
	session, err := settled(m.Agents[name])
	if err != nil || !session.Runs() {
		return false, err
	}
	return true, claude.Stop(session.ID)
}

func init() {
	rootCmd.AddCommand(stopCmd)
}

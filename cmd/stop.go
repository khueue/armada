package cmd

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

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
		_, m, err := currentVoyage()
		if err != nil {
			return err
		}
		for _, name := range args {
			if err := stoppable(m, name); err != nil {
				return err
			}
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

// stoppable says why the named one cannot be stopped, if so. An agent of the
// voyage can, also when its role's file is gone.
func stoppable(m voyage.Voyage, name string) error {
	others := m.Roles()[1:] // the admiral is the first
	switch {
	case name == role.Admiral:
		return fmt.Errorf("the admiral is the user's session, and is not stopped: `armada close` ends the voyage")
	case name == role.Governor:
		return fmt.Errorf("the governor is no agent of a voyage: `armada governor --end` ends its session")
	case slices.Contains(others, name):
		return nil
	case len(others) == 0:
		return cmp.Or(role.CheckName(name), fmt.Errorf("voyage %s has no agent %q: it has only its admiral", m.Name, name))
	}
	return cmp.Or(role.CheckName(name), fmt.Errorf("voyage %s has no agent %q: it has %s", m.Name, name, strings.Join(others, ", ")))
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

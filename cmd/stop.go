package cmd

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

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
		_, v, err := currentVoyage()
		if err != nil {
			return err
		}
		for _, name := range args {
			if err := stoppable(v, name); err != nil {
				return err
			}
		}
		var errs []error
		for _, agent := range args {
			ran, err := stopAgent(&v, agent)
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
func stoppable(v voyage.Voyage, name string) error {
	others := v.Others()
	switch {
	case name == role.Admiral:
		return fmt.Errorf("the admiral is the user's session, and is not stopped: `armada pause` stops the voyage's agents")
	case name == role.Governor:
		return fmt.Errorf("the governor is no agent of a voyage: `armada governor --pause` stops its session")
	case slices.Contains(others, name):
		return nil
	case len(others) == 0 && v.Quick:
		return cmp.Or(role.CheckName(name), fmt.Errorf("voyage %s has no agent %q: it is a quick voyage, and has none", v.Name, name))
	case len(others) == 0:
		return cmp.Or(role.CheckName(name), fmt.Errorf("voyage %s has no agent %q: it has only its admiral", v.Name, name))
	}
	return cmp.Or(role.CheckName(name), fmt.Errorf("voyage %s has no agent %q: it has %s", v.Name, name, strings.Join(others, ", ")))
}

// stopAgent stops the agent when its session runs, and says whether it did.
// It waits for a command that is starting or continuing the agent. One that
// was told of a letter a moment ago is not about to start on it any more, so
// when that was is forgotten: the next letter brings it back at once.
func stopAgent(v *voyage.Voyage, name string) (ran bool, err error) {
	unlock, err := v.LockAgent(name)
	if err != nil {
		return false, err
	}
	defer unlock()
	session, err := settled(v.Agents[name])
	if err != nil || !session.Runs() {
		return false, err
	}
	if err := claude.Stop(session.ID); err != nil {
		return true, err
	}
	if !v.Agents[name].Fresh(time.Now()) {
		return true, nil
	}
	return true, v.Change(func(v *voyage.Voyage) {
		a := v.Agents[name]
		a.ToldAt = time.Time{}
		v.Agents[name] = a
	})
}

func init() {
	rootCmd.AddCommand(stopCmd)
}

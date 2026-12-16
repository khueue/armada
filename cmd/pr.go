package cmd

import (
	"fmt"
	"strconv"

	"github.com/khueue/armada/internal/gh"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var prCmd = &cobra.Command{
	Use:   "pr [number]",
	Short: "Record the voyage's pull request, looking it up when no number is given",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, m, err := currentVoyage()
		if err != nil {
			return err
		}
		var number int
		if len(args) == 1 {
			number, err = strconv.Atoi(args[0])
			if err != nil || number <= 0 {
				return fmt.Errorf("%q is not a pull request number", args[0])
			}
		} else {
			pr, has, err := gh.ForBranch(root, m.Branch)
			if err != nil {
				return err
			}
			if !has {
				return fmt.Errorf("branch %s has no pull request", m.Branch)
			}
			number = pr.Number
		}
		if err := m.Change(func(m *voyage.Voyage) { m.PR = number }); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s: PR #%d\n", m.Name, m.PR)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(prCmd)
}

package cmd

import (
	"fmt"
	"strconv"

	"github.com/khueue/armada/internal/gh"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

// prVoyage names the voyage, for one recorded from the main checkout, as a
// quick voyage is: it has no worktree to run this in.
var prVoyage string

var prCmd = &cobra.Command{
	Use:   "pr [number] [--voyage <name>]",
	Short: "Record the voyage's pull request, looking it up when no number is given",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, v, err := currentVoyage()
		if prVoyage != "" {
			root, err = repoRoot()
			if err == nil {
				v, err = voyage.Find(root, prVoyage)
			}
		}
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
			pr, has, err := gh.ForBranch(root, v.Branch)
			if err != nil {
				return err
			}
			if !has {
				return fmt.Errorf("branch %s has no pull request", v.Branch)
			}
			number = pr.Number
		}
		if err := v.Change(func(v *voyage.Voyage) { v.PR = number }); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s: PR #%d\n", v.Name, v.PR)
		return nil
	},
}

func init() {
	prCmd.Flags().StringVar(&prVoyage, "voyage", "", "the voyage, when this is not run in its worktree")
	rootCmd.AddCommand(prCmd)
}

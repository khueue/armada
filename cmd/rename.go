package cmd

import (
	"fmt"

	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var renameCmd = &cobra.Command{
	Use:   "rename <name>",
	Short: "Give the voyage a name, and its branch too, before anything is pushed",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, m, err := currentVoyage()
		if err != nil {
			return err
		}
		old, name := m.Name, args[0]
		if err := nameFree(root, name); err != nil {
			return err
		}
		// The branch follows the name unless the user chose it with --branch.
		branch := m.Branch
		if m.Branch == old || m.Branch == voyage.PlaceholderBranch(m.ID) {
			switch {
			case m.PR != 0 || git.Pushed(root, m.Branch):
				return fmt.Errorf("the branch %s is pushed: the voyage keeps its name", m.Branch)
			case git.HasBranch(root, name):
				return fmt.Errorf("a branch %s exists already", name)
			}
			if err := git.RenameBranch(root, m.Branch, name); err != nil {
				return err
			}
			branch = name
		}
		if err := m.Change(func(m *voyage.Voyage) { m.Name, m.Branch = name, branch }); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s: branch %s\n", m.Name, m.Branch)
		// The panes are found by their labels, so those follow the name.
		if err := withRex(func() error { return relabelPanes(old, name) }); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "The voyage is renamed, but its panes are not: %v\n", err)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(renameCmd)
}

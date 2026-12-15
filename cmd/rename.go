package cmd

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/rex"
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
		m.Name, m.Branch = name, branch
		if err := m.Save(); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s: branch %s\n", m.Name, m.Branch)
		// The panes are found by their labels, so those follow the name.
		if _, err := exec.LookPath("rex"); err == nil {
			if err := relabelPanes(old, name); err != nil && rex.Self() != "" {
				fmt.Fprintf(cmd.ErrOrStderr(), "The voyage is renamed, but its panes are not: %v\n", err)
			}
		}
		return nil
	},
}

// relabelPanes gives the panes of a voyage that changed its name their new
// labels, in whatever tab they are.
func relabelPanes(old, name string) error {
	tabs, err := rex.Tabs()
	if err != nil {
		return err
	}
	for _, tab := range tabs {
		for _, p := range tab.Panes {
			if n, role, ok := strings.Cut(p.Label, " "); ok && n == old && role != "" {
				if err := rex.Relabel(p.ID, paneLabel(name, role)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func init() {
	rootCmd.AddCommand(renameCmd)
}

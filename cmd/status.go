package cmd

import (
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/jsonfmt"
	"github.com/khueue/armada/internal/ui"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var statusJSON bool

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Print the tree of voyages and agents",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		fleet, err := loadFleet(root)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if statusJSON {
			data, err := jsonfmt.Marshal(fleet.Voyages)
			if err != nil {
				return err
			}
			_, err = out.Write(data)
			return err
		}
		// A governor that never started is the screen's to offer, and is
		// named here only when letters wait for it.
		if fleet.Governor.State == voyage.NotStarted && fleet.Governor.Unread == 0 {
			fleet.Governor = nil
		}
		if _, err = lipgloss.Fprint(out, ui.Plain(fleet, time.Now())); err != nil {
			return err
		}
		left, err := orphans(root)
		for _, worktree := range left {
			fmt.Fprintf(out, "Worktree without a voyage: %s\n", worktree)
		}
		return err
	},
}

// orphans lists Armada's worktrees that no voyage has, relative to the
// main checkout, sorted.
func orphans(root string) ([]string, error) {
	voyages, err := voyage.Load(root)
	if err != nil {
		return nil, err
	}
	paths, err := git.Worktrees(root)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, path := range paths {
		rel, err := filepath.Rel(root, path)
		if err != nil || !voyage.IsWorktree(rel) {
			continue
		}
		if !slices.ContainsFunc(voyages, func(v voyage.Voyage) bool { return filepath.Clean(v.Worktree) == rel }) {
			found = append(found, rel)
		}
	}
	slices.Sort(found)
	return found, nil
}

func init() {
	statusCmd.Flags().BoolVar(&statusJSON, "json", false, "print JSON")
	rootCmd.AddCommand(statusCmd)
}

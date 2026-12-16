package cmd

import (
	"encoding/json"
	"fmt"
	"time"

	"charm.land/lipgloss/v2"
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
		fleet, err := fleet(root)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if statusJSON {
			enc := json.NewEncoder(out)
			enc.SetIndent("", "  ")
			return enc.Encode(fleet.Voyages)
		}
		// A governor that never started is the screen's to offer, not
		// something to report.
		if fleet.Governor.State == voyage.NotStarted {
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

func init() {
	statusCmd.Flags().BoolVar(&statusJSON, "json", false, "print JSON")
	rootCmd.AddCommand(statusCmd)
}

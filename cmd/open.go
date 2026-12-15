package cmd

import (
	"github.com/spf13/cobra"
)

var openCmd = &cobra.Command{
	Use:   "open <name>",
	Short: "Show the voyage's agents in panes to the right of this one",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		return openVoyage(root, args[0], "admiral")
	},
}

func init() {
	rootCmd.AddCommand(openCmd)
}

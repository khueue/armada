package cmd

import (
	"fmt"
	"strings"

	"github.com/khueue/armada/internal/rex"
	"github.com/spf13/cobra"
)

var closeCmd = &cobra.Command{
	Use:   "close <name>",
	Short: "End a voyage: stop its agents, and remove its worktree when safe",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		said, err := closeVoyage(root, args[0])
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s closed, %s\n", args[0], said)
		return nil
	},
}

// resumeNoOpen leaves the panes as they are. The governor resumes a voyage
// this way: its pane is beside the tree, where the voyage would be shown.
var resumeNoOpen bool

var resumeCmd = &cobra.Command{
	Use:   "resume <name>",
	Short: "Bring a voyage back after a restart",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		restarted, err := resumeVoyage(root, args[0])
		// When some came back and others did not, both are said.
		if err == nil || len(restarted) > 0 {
			fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s: %s\n", args[0], resumed(restarted))
		}
		if err != nil {
			return err
		}
		if rex.Self() != "" && !resumeNoOpen {
			return openVoyage(root, args[0], "admiral")
		}
		return nil
	},
}

func resumed(restarted []string) string {
	if len(restarted) == 0 {
		return "nothing to restart"
	}
	return "restarted " + strings.Join(restarted, ", ")
}

func init() {
	resumeCmd.Flags().BoolVar(&resumeNoOpen, "no-open", false, "do not show the voyage in Rex: the panes stay as they are")
	rootCmd.AddCommand(closeCmd, resumeCmd)
}

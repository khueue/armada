package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

var (
	newBase   string
	newBranch string
)

var newCmd = &cobra.Command{
	Use:   "new [name] [-- <first message to the admiral>]",
	Short: "Create a voyage: its worktree, its folder and its admiral",
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		// What follows "--" is the message; one word before it is the name.
		given, message := "", args
		if dash := cmd.ArgsLenAtDash(); len(args) > 0 && dash != 0 {
			given, message = args[0], args[1:]
		}
		m, err := createVoyage(root, given, newBase, newBranch, strings.Join(message, " "))
		if err != nil {
			return err
		}
		name := m.Name
		fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s: branch %s, worktree %s\n", name, m.Branch, m.Worktree)
		return nil
	},
}

func init() {
	newFlags()
	rootCmd.AddCommand(newCmd)
}

// newFlags gives the command its flags. Tests call it again for a clean
// start: cobra remembers where "--" was from one run to the next.
func newFlags() {
	newCmd.ResetFlags()
	newCmd.Flags().StringVar(&newBase, "base", "", "what the voyage's branch starts from (default: the remote's default branch)")
	newCmd.Flags().StringVar(&newBranch, "branch", "", "the voyage's branch (default: the voyage's name, or armada/<id> without one)")
}

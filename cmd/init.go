package cmd

import (
	"fmt"
	"strings"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/update"
	"github.com/khueue/armada/internal/version"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create .armada/ in the repo with the default roles, or bring it up to this build",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := mainCheckout()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		report, err := update.Run(root, version.String(), true)
		if err != nil {
			// What came before it is done all the same, and no later run says so.
			if line := report.Line(); line != "" {
				fmt.Fprintln(out, line)
			}
			return err
		}
		fmt.Fprintf(out, "%s is ready in %s\n", folder.Name, root)
		// A first set-up says which roles it wrote. An update says what it
		// did to the files that were there, and where they are kept.
		if report.SetUp {
			if len(report.Moves) > 0 {
				fmt.Fprintln(out, strings.Join(report.Moves, " "))
			}
			var written []string
			for _, e := range report.Entries {
				written = append(written, e.Role)
			}
			fmt.Fprintf(out, "Roles written to %s: %s\n", role.Folder, strings.Join(written, ", "))
			fmt.Fprintln(out, "Next: `armada` opens the tree, where n starts a voyage and g opens the governor, who starts them on your word. `armada settings` changes the roles and settings with Claude.")
			return nil
		}
		line := report.Line()
		if line != "" {
			fmt.Fprintln(out, line)
		}
		if report.ID != "" {
			fmt.Fprintf(out, "The files as they were are in %s.\n", folder.Rel(root, update.Before(root, report.ID)))
		}
		if line != "" {
			fmt.Fprintln(out, "`armada settings`, or s in the tree, goes through it with Claude.")
		}
		return nil
	},
}

// hasFleet says whether the repo has been set up.
func hasFleet(root string) bool {
	return voyage.NeedFleet(root) == nil
}

// welcome says what setting up does in the repo, as a list, for the screen
// to show before it does: the first thing a new user reads.
func welcome() string {
	roles := update.List(role.Defaults())
	return "This repo has no fleet yet. Enter sets one up:\n\n" +
		"- Makes the folder " + folder.Name + "/ here.\n" +
		"- Writes a file for each role to " + folder.Name + "/roles/, yours to edit: " + roles + ".\n\n" +
		"Git ignores the folder, by a .gitignore inside it. Nothing else in the repo changes."
}

func init() {
	rootCmd.AddCommand(initCmd)
}

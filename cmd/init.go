package cmd

import (
	"fmt"
	"os"
	"path/filepath"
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
		root, moved, err := migratedRoot()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if moved {
			fmt.Fprintf(out, "Moved %s to the new layout.\n", folder.Name)
		}
		report, err := setUp(root)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s is ready in %s\n", folder.Name, root)
		// A first set-up says which roles it wrote. An update says what it
		// did to the files that were there, and where they are kept.
		if report.SetUp {
			var written []string
			for _, e := range report.Entries {
				written = append(written, e.Role)
			}
			fmt.Fprintf(out, "Roles written to %s: %s\n", role.Folder, strings.Join(written, ", "))
			return nil
		}
		if line := update.Line(report.Entries); line != "" {
			fmt.Fprintln(out, line)
			if report.ID != "" {
				fmt.Fprintf(out, "The files as they were are in %s.\n", folder.Rel(root, update.Before(root, report.ID)))
			}
			fmt.Fprintln(out, "In the screen, u goes through it with Claude.")
		}
		return nil
	},
}

// setUp gives the repo its fleet: .armada/ with the role files Armada
// comes with. In a repo that has one it brings the role files up to this
// build's, and writes again a default the user deleted: they asked. Git
// ignores the folder, by a .gitignore inside it. It returns what it did to
// the role files.
func setUp(root string) (update.Report, error) {
	if err := os.MkdirAll(filepath.Join(root, folder.Name, "voyages"), 0o755); err != nil {
		return update.Report{}, err
	}
	if err := update.Ignore(root); err != nil {
		return update.Report{}, err
	}
	return update.Run(root, version.String(), true)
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

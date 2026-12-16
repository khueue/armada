package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/update"
	"github.com/khueue/armada/internal/version"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var initNoIgnore bool

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create .armada/ in the repo with the default roles, or bring it up to this build, and add it to .gitignore",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		report, err := setUp(root, !initNoIgnore)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "%s is ready in %s\n", voyage.Dir, root)
		// A first set-up says which roles it wrote. An update says what it
		// did to the files that were there, and where that is kept.
		if report.SetUp {
			var written []string
			for _, e := range report.Entries {
				written = append(written, e.Role)
			}
			fmt.Fprintf(out, "Roles written to %s: %s\n", filepath.Join(voyage.Dir, "roles"), strings.Join(written, ", "))
			return nil
		}
		if line := update.Line(report.Entries); line != "" {
			fmt.Fprintln(out, line)
		}
		if report.ID != "" {
			rel, _ := filepath.Rel(root, update.Folder(root, report.ID))
			fmt.Fprintf(out, "The report and the files as they were are in %s. In the screen, u goes through it with Claude.\n", rel)
		}
		return nil
	},
}

// setUp gives the repo its fleet: .armada/ with the role files Armada
// comes with. In a repo that has one it brings the role files up to this
// build's, and writes again a default the user deleted: they asked. With
// ignoreIt it has git ignore the folder, by .gitignore. It returns what it
// did to the role files.
func setUp(root string, ignoreIt bool) (update.Report, error) {
	if err := os.MkdirAll(filepath.Join(root, voyage.Dir, "voyages"), 0o755); err != nil {
		return update.Report{}, err
	}
	// A repo that ignores the folder some other way is left as it is.
	if ignoreIt && !git.Ignored(root, voyage.Dir) {
		if err := ignore(filepath.Join(root, ".gitignore"), voyage.Dir+"/"); err != nil {
			return update.Report{}, err
		}
	}
	return update.Run(root, version.String(), true)
}

// hasFleet says whether the repo has been set up.
func hasFleet(root string) bool {
	_, err := os.Stat(filepath.Join(root, voyage.Dir))
	return err == nil
}

// welcome says what setting up does in the repo, as a list, for the screen
// to show before it does: the first thing a new user reads.
func welcome(root string) string {
	names := role.Defaults()
	roles := strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	ignore := "- Adds " + voyage.Dir + "/ to .gitignore."
	// The folder is not there yet, and git matches a pattern for folders
	// only against a path that it can tell is one: by the slash.
	if git.Ignored(root, voyage.Dir+"/") {
		ignore = "- Leaves .gitignore as it is: git ignores the folder already."
	}
	return "This repo has no fleet yet. Enter sets one up:\n\n" +
		"- Makes the folder " + voyage.Dir + "/ here.\n" +
		"- Writes a file for each role to " + voyage.Dir + "/roles/, yours to edit: " + roles + ".\n" +
		ignore + "\n\n" +
		"Nothing else in the repo changes."
}

// ignore adds the entry to the gitignore file unless it is there already.
func ignore(file, entry string) error {
	data, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	lines := strings.Split(string(data), "\n")
	if slices.Contains(lines, entry) || slices.Contains(lines, strings.TrimSuffix(entry, "/")) {
		return nil
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return os.WriteFile(file, []byte(text+entry+"\n"), 0o644)
}

func init() {
	initCmd.Flags().BoolVar(&initNoIgnore, "no-ignore", false, "leave .gitignore as it is")
	rootCmd.AddCommand(initCmd)
}

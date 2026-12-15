package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var initNoIgnore bool

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create .armada/ in the repo with the default roles, and add it to .gitignore",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(root, voyage.Dir, "voyages"), 0o755); err != nil {
			return err
		}
		// A repo that ignores the folder some other way is left as it is.
		if !initNoIgnore && !git.Ignored(root, voyage.Dir) {
			if err := ignore(filepath.Join(root, ".gitignore"), voyage.Dir+"/"); err != nil {
				return err
			}
		}
		written, err := role.WriteDefaults(root)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "%s is ready in %s\n", voyage.Dir, root)
		if len(written) > 0 {
			fmt.Fprintf(out, "Roles written to %s: %s\n", filepath.Join(voyage.Dir, "roles"), strings.Join(written, ", "))
		}
		return nil
	},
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

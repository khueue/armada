package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/khueue/armada/internal/role"
	"github.com/spf13/cobra"
)

var roleCmd = &cobra.Command{
	Use:   "role",
	Short: "The repo's roles, which `armada settings` changes",
}

var roleLsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List the roles with their model, tools and description",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		roles, err := role.Load(root)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if len(roles) == 0 {
			fmt.Fprintln(out, "No roles: `armada init` writes the ones Armada comes with.")
		}
		for _, r := range roles {
			model, tools := r.Model, strings.Join(r.Tools, ", ")
			if model == "" {
				model = "default"
			}
			if tools == "" {
				tools = "all"
			}
			name := r.Name
			if r.Off {
				name += " (turned off)"
			}
			fmt.Fprintf(out, "%s\n  model: %s\n  tools: %s\n", name, model, tools)
			// A file that follows a default says whether it is still as
			// Armada wrote it: an update replaces such a file, and merges
			// into one that has changes.
			if r.Default != "" {
				state := "changed"
				if data, err := os.ReadFile(role.File(root, r.Name)); err == nil {
					if role.Unchanged(string(data)) {
						state = "unchanged"
					}
				}
				fmt.Fprintf(out, "  default: %s\n", state)
			}
			fmt.Fprintf(out, "  %s\n", r.Description)
		}
		return nil
	},
}

func init() {
	roleCmd.AddCommand(roleLsCmd)
	rootCmd.AddCommand(roleCmd)
}

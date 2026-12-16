package cmd

import (
	"fmt"
	"strings"

	"github.com/khueue/armada/internal/role"
	"github.com/spf13/cobra"
)

var guideCmd = &cobra.Command{
	Use:   "guide [role]",
	Short: "Print a role's guide; the admiral's by default, with the roles it can hand tasks to",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		name := role.Admiral
		if len(args) == 1 {
			name = args[0]
		}
		r, err := role.Find(root, name)
		if err != nil {
			return err
		}
		var text strings.Builder
		text.WriteString(strings.TrimRight(r.Guide, "\n"))
		text.WriteString("\n")
		if name == role.Admiral {
			roles, err := role.Load(root)
			if err != nil {
				return err
			}
			text.WriteString("\n## Roles\n\nThe roles you can hand tasks to, from `.armada/roles/` in the main checkout:\n\n")
			for _, r := range roles {
				// The admiral is the one who reads this, and the governor
				// is no part of a voyage.
				if r.Name != role.Admiral && r.Name != role.Governor {
					fmt.Fprintf(&text, "- `%s`: %s\n", r.Name, r.Description)
				}
			}
		}
		fmt.Fprint(cmd.OutOrStdout(), text.String())
		return nil
	},
}

func init() {
	rootCmd.AddCommand(guideCmd)
}

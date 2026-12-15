package cmd

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var roleCmd = &cobra.Command{
	Use:   "role",
	Short: "List the repo's roles, or work on them with Claude",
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
			fmt.Fprintf(out, "%s\n  model: %s\n  tools: %s\n  %s\n", r.Name, model, tools, r.Description)
		}
		return nil
	},
}

var roleEditCmd = &cobra.Command{
	Use:   "edit",
	Short: "Work on the roles with Claude: change them, or create new ones",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		if _, err := voyage.Load(root); err != nil {
			return err
		}
		rel := filepath.Join(voyage.Dir, "roles")
		prompt := fmt.Sprintf(`Help me work on the Armada roles of this repo.

Armada runs a small fleet of Claude Code agents per change to a repo. An admiral talks to the user and hands the other roles tasks. A role is one file in %s: optional settings on top between two lines of "---" (description, model, tools), and below them the guide the role's agent reads before its first task.

- "description" is one line the admiral reads to decide when to use the role.
- "model" is a Claude Code model name or alias; without it the agent runs on my default.
- "tools" lists Claude Code's built-in tools the role gets; without it, all of them.
- A role's name is its file's: lower-case letters, digits and "-".

First read the files in %s, admiral.md included, to learn the format and what every role's guide shares: the task file, the report file written last, the "## Handoff" section, the limits.

Then ask me which role to change or create, and what I want from it. For a new role, ask what it is for, what it may and may not change, which tools it needs and which model it runs on.

Ask one question at a time, with your recommendation first. For a new role, or one whose purpose changes, say whether the admiral's procedure in admiral.md should mention it, and make that edit if I agree. When you are done, run "armada role ls" to check that every file reads well.

Write nothing outside %s.`, rel, rel, rel)
		claude := exec.Command("claude", prompt)
		claude.Dir = root
		claude.Stdin, claude.Stdout, claude.Stderr = cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr()
		if err := claude.Run(); err != nil {
			return fmt.Errorf("claude: %w", err)
		}
		// A file that does not read well is said now, not at the next start.
		roles, err := role.Load(root)
		if err != nil {
			return err
		}
		names := make([]string, len(roles))
		for i, r := range roles {
			names[i] = r.Name
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Roles: %s\n", strings.Join(names, ", "))
		return nil
	},
}

func init() {
	roleCmd.AddCommand(roleLsCmd, roleEditCmd)
	rootCmd.AddCommand(roleCmd)
}

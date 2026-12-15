package cmd

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	Short: "Work on the roles with Claude: change, create, rename or remove them",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		voyages, err := voyage.Load(root)
		if err != nil {
			return err
		}
		rel := filepath.Join(voyage.Dir, "roles")
		prompt := fmt.Sprintf(`Help me work on the Armada roles of this repo.

Armada runs a small fleet of Claude Code agents per change to a repo. An admiral talks to the user and hands the other roles tasks. A role is one file in %s: optional settings on top between two lines of "---" (description, model, tools), and below them the guide the role's agent reads before its first task.

- "description" is one line the admiral reads to decide when to use the role.
- "model" is a Claude Code model name or alias; without it the agent runs on my default.
- "tools" lists Claude Code's built-in tools the role gets; without it, all of them.
- A role's name is its file's: lower-case letters, digits and "-".

The roles are one procedure, and admiral.md holds it: which role gets a task at which step, what the task says and leaves out, and what the admiral does with the report. Armada adds a list to the end of the admiral's guide, every other role with its description, so the admiral knows of a role that admiral.md does not name. The description is all it knows of such a role.

First read the files in %s, admiral.md included, to learn the format, the procedure, and what every role's guide shares: the task file, the report file written last, the "## Handoff" section, the limits.

Then ask me which role to change, create, rename or remove, and what I want from it. For a new role, ask what it is for, what it may and may not change, which tools it needs and which model it runs on. Give every role a description.

Ask one question at a time, with your recommendation first.

Before you finish, read admiral.md and the other guides again, and for every role that is new, renamed, removed or has another purpose, settle with me how the rest follows:

- Where the admiral uses it: at which step of its procedure, and beside or instead of which role. A role the admiral is to pick by its description alone needs no step: say that this is what we chose, and make the description say when to use it.
- What its task holds, and what the admiral keeps from it: a role that judges a change is not given its author's account of it.
- What the admiral does with its report: what goes to me, what becomes a task for another role, and what waits for my go.
- Names: a role that admiral.md or another guide mentions has a file under that name. A role renamed or removed is mentioned nowhere under its old name.
- Overlap: where two roles would do the same work, the guides and descriptions say which does what.

Show me each change to admiral.md, or to a guide other than the role's own, before you make it. When you are done, run "armada role ls" to check that every file reads well, and "armada guide" to read the admiral's guide as the admiral gets it, with the list of roles.

Write nothing outside %s.`, rel, rel, rel)
		before := roleFiles(root)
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
		out := cmd.OutOrStdout()
		names := make([]string, len(roles))
		for i, r := range roles {
			names[i] = r.Name
		}
		fmt.Fprintf(out, "Roles: %s\n", strings.Join(names, ", "))
		// The description is the role's line in the list the admiral gets.
		for _, r := range roles {
			if r.Name != role.Admiral && r.Description == "" {
				fmt.Fprintf(out, "%s has no description: the admiral has nothing to choose it by.\n", r.Name)
			}
		}
		open := slices.ContainsFunc(voyages, func(v voyage.Voyage) bool { return !v.Closed })
		if open && !maps.Equal(before, roleFiles(root)) {
			fmt.Fprintln(out, "Agents in open voyages keep the guide they have read: for the change to count there, tell the admiral to run `armada guide` again.")
		}
		return nil
	},
}

// roleFiles returns the text of every role file, by its path.
func roleFiles(root string) map[string]string {
	texts := map[string]string{}
	files, _ := filepath.Glob(filepath.Join(role.Dir(root), "*.md"))
	for _, file := range files {
		if data, err := os.ReadFile(file); err == nil {
			texts[file] = string(data)
		}
	}
	return texts
}

func init() {
	roleCmd.AddCommand(roleLsCmd, roleEditCmd)
	rootCmd.AddCommand(roleCmd)
}

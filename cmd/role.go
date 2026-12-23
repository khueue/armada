package cmd

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/claude"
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
		before := roleFiles(root)
		session := claude.Interactive(root, roleBrief())
		session.Stdin, session.Stdout, session.Stderr = cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr()
		if err := session.Run(); err != nil {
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
			if r.Name != role.Admiral && r.Name != role.Governor && r.Description == "" {
				fmt.Fprintf(out, "%s has no description: the admiral has nothing to choose it by.\n", r.Name)
			}
		}
		open := slices.ContainsFunc(voyages, func(v voyage.Voyage) bool { return v.State == voyage.Open })
		if open && !maps.Equal(before, roleFiles(root)) {
			fmt.Fprintln(out, "Agents in open voyages keep the guide they have read: the change counts for agents started after it.")
		}
		fmt.Fprint(out, oldGuideNote(root))
		return nil
	},
}

// roleBrief is what the session on the roles is told.
func roleBrief() string {
	return fmt.Sprintf(`Help me work on the Armada roles of this repo.

Armada runs a few Claude Code agents per change to a repo. An admiral talks to the user and hands the work to the other roles, in letters. A role is one file in %[1]s: optional settings on top between two lines of "---" (description, model, tools, enabled), and below them the guide the role's agent reads before its first letter. A section "%[2]s" in it is not the agent's: Armada takes it out of the guide and gives it to the admiral, under the role's line in its list.

- "description" is one line saying what the role is for. The admiral and I choose a role by it.
- "model" is a Claude Code model name or alias; without it the agent runs on my default.
- "tools" lists Claude Code's built-in tools the role gets; without it, all of them.
- "enabled: false" turns a role off: Armada then treats it as if its file were missing, and the admiral's list leaves it out. Without the line, or with "enabled: true", it is on. admiral.md and governor.md cannot be turned off, and take no such line.
- A role's name is its file's: lower-case letters, digits and "-".
- "%[2]s" is what the admiral is told of working with the role: when to send it, what a letter to it holds, and what to do with its result. It is written to the admiral, and names no other role.
- "default" is Armada's own line, in a file that started as one of Armada's defaults: the mark of that default, by which a new build updates the file. Leave it as it is, and give a file you write none.

No course is fixed: for each change I say which roles it gets and in what order, or I say yes to it with the admiral's plan. admiral.md says how the admiral works on any course: the kinds of work a change goes through, in order, and the rules that hold between roles. It names no role. Armada adds a list to the end of the admiral's guide, every other role with its description: that list is what the admiral and I pick from, and for each kind of work the admiral looks there for a role that does it. The description, with the role's "%[2]s" section under it, is all the admiral knows of a role. How the admiral works with a role belongs in that section, not in admiral.md.

governor.md is a file of another kind: the guide of the governor, the one agent outside the voyages. It is my Claude session in the main checkout, beside the tree. It starts voyages on my word, each with a name and a first letter to its admiral, and pauses, archives, resumes and forgets voyages when I ask. A change I ask it for it makes itself, on a branch in the main checkout, and records it afterwards as a quick voyage: a voyage without an admiral or a worktree. It is no role of a voyage: it gets no work from an admiral and is not on the admiral's list. What it should know of this repo, such as how voyages are named or where the tickets are, goes there.

First read the files in %[1]s, admiral.md included, to learn the format and the shape the guides share: who the agent is, what it does and what it does not unless told otherwise, and what its last letter holds. How an agent reads and writes letters is in no file but admiral.md and governor.md: Armada adds it to the end of every other guide, so leave it out. Keep to that shape, and keep a guide short: what matters to me and what Claude cannot know by itself. The rest is the agent's judgment.

Then ask me which role to change, create, rename or remove, and what I want from it. For a new role, ask what it is for, what it may and may not change, which tools it needs and which model it runs on. Give every role a description.

Ask one question at a time, with your recommendation first.

Before you finish, read admiral.md and the other guides again, and for every role that is new, renamed, removed or has another purpose, settle with me how the rest follows:

- Where it comes in: its "%[2]s" section says where it fits in the work, such as "before there is a plan" or "once a change is built", and not after which role. A role that changes the worktree says so there in the words the others use: "It changes the worktree and commits."
- What a letter to it holds, and what the admiral keeps from it: a role that judges a change is not given its author's account of it.
- What the admiral does with its result: what goes to me, what goes on to another role, and what waits for my yes. This goes in the role's "%[2]s" section.
- Names: no guide names another role, and admiral.md names none. Where a guide says what its role does not do, it says so without saying whose that is.
- Overlap: where two roles would do the same work, the guides and descriptions say which does what.

Show me each change to admiral.md, or to a guide other than the role's own, before you make it. When you are done, run "armada role ls" to check that every file reads well, and "armada guide <role>" to read a guide as its agent gets it.

Write nothing outside %[1]s.`, role.Folder, role.NoteHeading)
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

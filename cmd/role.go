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
	Short: "List the roles with their model, tools, stage and description",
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
			fmt.Fprintf(out, "%s\n  model: %s\n  tools: %s\n", r.Name, model, tools)
			if r.Stage != "" {
				fmt.Fprintf(out, "  stage: %s\n", r.Stage)
			}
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
		open := slices.ContainsFunc(voyages, func(v voyage.Voyage) bool { return !v.Closed })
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

Armada runs a small fleet of Claude Code agents per change to a repo. An admiral talks to the user and hands the work to the other roles, in letters. A role is one file in %s: optional settings on top between two lines of "---" (description, model, tools, stage), and below them the guide the role's agent reads before its first letter.

- "description" is one line saying what the role is for. The admiral and I choose a role by it.
- "model" is a Claude Code model name or alias; without it the agent runs on my default.
- "tools" lists Claude Code's built-in tools the role gets; without it, all of them.
- "stage" is the word Armada's tree shows on a voyage whose newest letter is to the role, such as "review"; without it letters to the role leave the stage as it is. The admiral's is the stage of a voyage with no such letter yet.
- A role's name is its file's: lower-case letters, digits and "-".
- "default" is Armada's own line, in a file that started as one of Armada's defaults: the mark of that default, by which a new build updates the file. Leave it as it is, and give a file you write none.

No course is fixed: for each change I say which roles it gets and in what order, or the admiral proposes that and I agree. admiral.md says how the admiral works on any course, what it suggests for a small and a large change, and how work is handed out. Armada adds a list to the end of the admiral's guide, every other role with its description: that list is what the admiral and I pick from, and the description is all the admiral knows of a role that admiral.md does not name.

governor.md is a file of another kind: the guide of the governor, the one agent outside the voyages. It is my Claude session in the main checkout, beside the tree, and does what I ask there as any session would. It also starts voyages on my word, each with a name and a first letter to its admiral, and closes, resumes and forgets voyages when I ask. It is no role of a voyage: it gets no work from an admiral, has no stage and is not on the admiral's list. What it should know of this repo, such as how voyages are named or where the tickets are, goes there.

First read the files in %s, admiral.md included, to learn the format and the shape the guides share: who the agent is, what it does and what it does not unless told otherwise, and how it writes letters: along the way when something changes what the admiral would do, and one with the whole result last. Keep to that shape, and keep a guide short: what matters to me and what Claude cannot know by itself. The rest is the agent's judgment.

Then ask me which role to change, create, rename or remove, and what I want from it. For a new role, ask what it is for, what it may and may not change, which tools it needs and which model it runs on. Give every role a description.

Ask one question at a time, with your recommendation first.

Before you finish, read admiral.md and the other guides again, and for every role that is new, renamed, removed or has another purpose, settle with me how the rest follows:

- Where it comes in: whether what admiral.md suggests for a change names it, and beside or instead of which role. A role that is picked by its description alone needs no mention: say that this is what we chose, and make the description say when to use it.
- Its stage: whether the tree should say something of its own while the role works, and what.
- What a letter to it holds, and what the admiral keeps from it: a role that judges a change is not given its author's account of it.
- What the admiral does with its result: what goes to me, what goes on to another role, and what waits for my go.
- Names: a role that admiral.md or another guide mentions has a file under that name. A role renamed or removed is mentioned nowhere under its old name.
- Overlap: where two roles would do the same work, the guides and descriptions say which does what.

Show me each change to admiral.md, or to a guide other than the role's own, before you make it. When you are done, run "armada role ls" to check that every file reads well, and "armada guide" to read the admiral's guide as the admiral gets it, with the list of roles.

Write nothing outside %s.`, role.Folder, role.Folder, role.Folder)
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

package cmd

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/update"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var settingsCmd = &cobra.Command{
	Use:   "settings",
	Short: "Change the roles and settings with Claude, and go through what a new build changed",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := mainCheckout()
		if err != nil {
			return err
		}
		if err := voyage.NeedFleet(root); err != nil {
			return err
		}
		session, err := settingsSession(root)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		session.Run.Stdin, session.Run.Stdout, session.Run.Stderr = cmd.InOrStdin(), out, cmd.ErrOrStderr()
		left, err := session.After(session.Run.Run())
		// What the tree shows by itself is said here: the roles, and a
		// governor on an old guide.
		if roles, broken := role.Load(root); broken == nil {
			names := make([]string, len(roles))
			for i, r := range roles {
				names[i] = r.Name
			}
			fmt.Fprintf(out, "Roles: %s\n", strings.Join(names, ", "))
		}
		for _, line := range []string{left.Said, left.News} {
			if line != "" {
				fmt.Fprintln(out, line)
			}
		}
		fmt.Fprint(out, oldGuideNote(root))
		return err
	},
}

// settingsSession returns the Claude Code session in which the user changes
// whatever Armada lets them choose, in the main checkout. It updates the folder
// first, so that the session finds the files that wait. An update that failed,
// or a role file that does not read, is something for the session to know, and
// keeps it from starting only in a folder that this build cannot use.
func settingsSession(root string) (fleet.Session, error) {
	unread, waiting, failed := pending(root)
	if update.Check(root) != nil {
		return fleet.Session{}, failed // which says why, and is there whenever Check fails
	}
	_, broken := role.Load(root)
	broken = unsaid(broken, failed)
	before := roleFiles(root)
	return fleet.Session{
		Run:   claude.Interactive(root, settingsBrief(root, unread, waiting, failed, broken)),
		After: func(ended error) (fleet.Settled, error) { return afterSettings(root, before, ended) },
	}, nil
}

// afterSettings finds how a session on the settings left things, for the
// screen and the command alike. before is the role files as they were, and
// ended the error that the session ended with, if any: the news then stays
// unread.
func afterSettings(root string, before map[string]string, ended error) (fleet.Settled, error) {
	var errs []error
	if ended != nil {
		errs = append(errs, fmt.Errorf("claude: %w", ended))
	}
	changed := !maps.Equal(before, roleFiles(root))
	var said []string
	// A file that does not read well is said now, not at the next start.
	roles, broken := role.Load(root)
	// The description is the role's line in the list the admiral gets.
	for _, r := range roles {
		if r.Name != role.Admiral && r.Name != role.Governor && r.Description == "" {
			said = append(said, r.Name+" has no description: the admiral has nothing to choose it by.")
		}
	}
	voyages, err := voyage.Load(root)
	errs = append(errs, err)
	if changed && slices.ContainsFunc(voyages, func(v voyage.Voyage) bool { return v.State == voyage.Open }) {
		said = append(said, "Agents in open voyages keep the guide they have read: the change counts for agents started after it.")
	}
	if ended == nil {
		errs = append(errs, update.Read(root))
	}
	still, err := news(root)
	errs = append(errs, unsaid(broken, err), err)
	return fleet.Settled{Said: strings.Join(said, "\n"), News: still, Switches: switches(root)}, errors.Join(errs...)
}

// unsaid returns the error, or nil when the other one tells of it already: a role
// file that cannot be opened stops the update and the reading of the roles alike.
func unsaid(err, said error) error {
	if err != nil && said != nil && strings.Contains(said.Error(), err.Error()) {
		return nil
	}
	return err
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

// settingsBrief is what the session on the settings is told: all that can be
// changed and how, what this build did and what waits, and what to begin with.
// failed is what went wrong in the update before it, and broken what is wrong
// with a role file, if anything.
func settingsBrief(root string, unread update.Report, waiting []update.Entry, failed, broken error) string {
	rel := func(path string) string { return folder.Rel(root, path) }
	var b strings.Builder
	fmt.Fprintf(&b, `Help me with the settings of Armada in this repo. You are my one place for them: change for me whatever I can choose, so that I need not edit a file myself.

Armada runs a few Claude Code agents per change to a repo, a voyage. An admiral talks to me and hands the work to the other roles, in letters. The governor is the one agent outside the voyages: my Claude session in the main checkout, beside the tree, which is Armada's screen. Everything I can choose is in %[1]s/ here in the main checkout, and this is all of it.

# The roles

A role is one file in %[2]s: optional settings on top between two lines of "---", and below them the guide the role's agent reads before its first letter. The files are the roles: Armada has no others. The settings, each a line "name: value":

`, folder.Name, role.Folder)
	for _, s := range role.Settings {
		fmt.Fprintf(&b, "- \"%s\": %s.\n", s.Name, s.Explains)
	}
	fmt.Fprintf(&b, `
A line that starts with "#" there is a comment. A role's name is its file's: lower-case letters, digits and "-". A change counts from the next time Armada starts or continues the role's agent, and an agent that has read its guide keeps it.

- A section "%[1]s" in the guide is not the agent's: Armada takes it out and gives it to the admiral, under the role's line in its list. It is what the admiral is told of working with the role: when to send it, what a letter to it holds, and what to do with its result. It is written to the admiral, and names no other role.
- A new role is a new file, without a "default:" line.
- To rename a role, rename its file, and take out its "default:" line if it has one: updates go by the name.
- To remove a role, delete its file. Turning it off keeps the file, and is easier to undo. Without admiral.md no voyage starts, and without governor.md no governor.
- To take a file out of the updates, remove its "default:" line. New builds then leave it alone for good: say so, and do it only with my yes.
- To put a changed role back to its default, or to bring back a default that I deleted, write the default of this build to the role's file, and add the line "default: <mark>" as the last of its settings. The defaults of this build, each named by its mark:
`, role.NoteHeading)
	for _, name := range role.Defaults() {
		text, _ := role.Default(name)
		fmt.Fprintf(&b, "  - %s: %s\n", name, rel(update.Original(root, role.Hash(text))))
	}
	fmt.Fprintf(&b, `  When one of those files is missing, "armada init" writes it. It also writes every default role that I deleted: delete again those I did not ask for.

governor.md is a file of another kind: the governor's guide. The governor starts voyages on my word, each with a name and a first letter to its admiral, and pauses, archives, resumes and forgets voyages when I ask. A small change I ask it for it makes itself, in the main checkout, and for a larger one it offers a voyage. It is no role of a voyage: it gets no work from an admiral and is not on the admiral's list. What it should know of this repo, such as how voyages are named or where the tickets are, goes there. A governor that runs follows a changed guide once I tell it to run "armada guide governor" again, or once I pause it with p in the tree, end its session with d and open a new one with g. "armada status" says "old guide" on its line until then.

No course is fixed: for each change I say which roles it gets and in what order, or I say yes to it with the admiral's plan. admiral.md says how the admiral works on any course: the kinds of work a change goes through, in order, and the rules that hold between roles. It names no role. Armada adds a list to the end of the admiral's guide, every other role with its description: that list is what the admiral and I pick from, and for each kind of work the admiral looks there for a role that does it. The description, with the role's "%[1]s" section under it, is all the admiral knows of a role. How the admiral works with a role belongs in that section, not in admiral.md.

## When you work on a role

Changing a setting needs no more than the line. For a guide, or a role that is new, first read the files in %[2]s, admiral.md included, to learn the format and the shape the guides share: who the agent is, what it does and what it does not unless told otherwise, and what its last letter holds. How an agent reads and writes letters is in no file but admiral.md and governor.md: Armada adds it to the end of every other guide, so leave it out, and propose to take it out of a file that has it. Keep to that shape, and keep a guide short: what matters to me and what Claude cannot know by itself. The rest is the agent's judgment.

For a new role, ask what it is for, what it may and may not change, which tools it needs and which model it runs on. Give every role a description.

For every role that is new, renamed, removed or has another purpose, read admiral.md and the other guides again before you finish, and settle with me how the rest follows:

- Where it comes in: its "%[1]s" section says where it fits in the work, such as "before there is a plan" or "once a change is built", and not after which role. A role that changes the worktree says so there in the words the others use: "It changes the worktree and commits."
- What a letter to it holds, and what the admiral keeps from it: a role that judges a change is not given its author's account of it.
- What the admiral does with its result: what goes to me, what goes on to another role, and what waits for my yes. This goes in the role's "%[1]s" section.
- Names: no guide names another role, and admiral.md names none. Where a guide says what its role does not do, it says so without saying whose that is.
- Overlap: where two roles would do the same work, the guides and descriptions say which does what.

Show me each change to admiral.md, or to a guide other than the role's own, before you make it. After any change to a role file run "armada role ls", which checks that every file reads well. "armada guide <role>" prints a guide as its agent gets it.

# Whether the roles are shared

%[3]s/.gitignore says what git ignores in the folder. With the one line "*" it ignores all of it, and the roles are mine alone. The roles are shared when they are checked in.

To share them:

1. If the repo's own .gitignore has a line for %[3]s/, take that line out: git does not look inside a folder that is ignored there.
2. Have %[3]s/.gitignore hold these two lines in place of the "*": "/voyages/" and "/internal/".
3. Check with "git check-ignore -v %[2]s/admiral.md", which prints nothing when git sees the file, and otherwise the rule that hides it. The same for "%[3]s/internal/armada.json" and "%[3]s/voyages/x" must print a rule.
4. What is left is to add %[3]s/ and commit, these files alone, by name.

To stop sharing them:

1. Have %[3]s/.gitignore hold the one line "*" again.
2. Run "git rm -r --cached --quiet %[3]s", which takes the files out of git and leaves them here for now.
3. Check with "git check-ignore -v %[2]s/admiral.md", which now prints the rule, and "git ls-files %[3]s", which prints nothing.
4. Tell me, before there is a commit, that every checkout that goes from a commit with the files to one without them loses them, mine too. Whoever pulls the commit loses theirs. If it is made on a branch, and I switch back to one where the files are still tracked and merge, the switch replaces a role file I have edited without a word, and the merge deletes %[2]s/ and %[3]s/.gitignore. So tell me to copy those two to a place outside the repo first, and to put them back after the merge.
5. What is left is to commit, without naming any path: "git commit" with paths takes the files from the folder, where they still are, and adds them back. So first see with "git diff --cached --name-only" that nothing outside %[3]s/ is staged. After the commit "git ls-files %[3]s" must still print nothing.

I commit, unless I ask you to. When I do it, tell me how, as it stands here.

# The tree's switches

%[4]s holds what I turned on in the tree, as {"keys": false, "details": false}:

- "keys": the tree lists its keys with what each does. The key "?" turns it on and off.
- "details": verbose mode, with more about each voyage and agent. The key "v" turns it on and off.

A file that is missing means both are off. The tree reads it when it starts, and after this session when it was opened with s in the tree. A tree that is open elsewhere keeps its own, and writes them over the file at its next "?" or "v".

# What is not Armada's to set

These are Claude Code's own. When I ask for one, say so, and say where it is set. Do not set it yourself.

- The model of a role without a "model" line: "/model" in Claude Code, or "model" in its settings.
- How hard the agents think: "/effort" in Claude Code, which keeps the level per model.
- What the agents may do without asking: the permission mode and rules, under "permissions" in its settings.
- MCP tools and connectors: "claude mcp", .mcp.json in the repo, or claude.ai. An agent has mine, whatever its "tools" line says.

Its settings are ~/.claude/settings.json for me everywhere, .claude/settings.json for this repo, and .claude/settings.local.json for me alone in this repo.

`, role.NoteHeading, role.Folder, folder.Name, rel(switchesFile(root)))
	b.WriteString("# Now\n\n")
	something := tellNews(&b, root, unread, waiting)
	if failed != nil {
		fmt.Fprintf(&b, "Armada could not finish bringing %s/ up to this build, so there may be more that waits than you are told of here:\n\n%v\n\n", folder.Name, failed)
	}
	if broken != nil {
		fmt.Fprintf(&b, "A role file does not read, and there may be more of them:\n\n%v\n\n", broken)
	}
	if failed != nil || broken != nil {
		b.WriteString("Begin with what went wrong: tell me what it is, and put it right with me when it is in a file you may write.\n\n")
	}
	if something {
		b.WriteString(`Go through what the build did and what waits with me, in this order, and leave out what does not apply:

1. Tell me what is new, role by role, in a few lines each: what an agent of that role now does differently. Compare each new default with the one before it. Do not paste diffs at me.
2. For a file that was merged, read the result as a whole. Say where something of mine now contradicts or repeats what is new, and propose the fix.
3. For a file that waits, bring the new default's changes into my file with me. Keep what I changed, and ask me where the two clash, also when that is over a setting. When we are done with a file, set its "default:" line to the new default's mark.
4. Say whether the governor follows an old guide. The agents of the voyages under way finish on the guides they started with: leave them be.

Then ask`)
	} else {
		b.WriteString("Ask")
	}
	fmt.Fprintf(&b, ` me what I want to change. Ask one question at a time, with your recommendation first.

Change a role file only with my yes. Write nothing but the files in %s, %s/.gitignore, %s and the line for %s/ in the repo's own .gitignore, and nothing in the folders of the defaults and of the updates. Leave a "default:" line as it is, except where this says otherwise.`,
		role.Folder, folder.Name, rel(switchesFile(root)), folder.Name)
	return b.String()
}

// tellNews writes what the build did and which files wait to the brief, and says
// whether there was anything to write.
func tellNews(b *strings.Builder, root string, unread update.Report, waiting []update.Entry) bool {
	rel := func(path string) string { return folder.Rel(root, path) }
	line := unread.Line()
	if line != "" {
		fmt.Fprintf(b, "A new build of Armada has something for me. A file that nobody changed is replaced by its new default, and one that I changed has the new default's changes merged into it. The defaults that the files here follow are kept in %s, as <mark>.md.\n\nWhat the build did: %s", rel(update.DefaultsDir(root)), line)
		if unread.ID != "" {
			fmt.Fprintf(b, " The files as they were are in %s.", rel(update.Before(root, unread.ID)))
		}
		b.WriteString("\n\n")
		for _, e := range unread.Entries {
			fmt.Fprintf(b, "- %s: its default is now %s.", rel(role.File(root, e.Role)), rel(update.Original(root, e.To)))
			if e.From != "" {
				fmt.Fprintf(b, " The one before it is %s.", rel(update.Original(root, e.From)))
			}
			b.WriteString("\n")
		}
		if len(unread.Entries) > 0 {
			b.WriteString("\n")
		}
	}
	if len(waiting) > 0 {
		b.WriteString("These files wait for us, as the build left them alone:\n\n")
		for _, e := range waiting {
			file := rel(role.File(root, e.Role))
			switch e.Action {
			case update.Conflict:
				fmt.Fprintf(b, "- %s has changes of mine where its default changed too. The default it started from is %s, and the new default is %s, with the mark %s.\n",
					file, rel(update.Original(root, e.From)), rel(update.Original(root, e.To)), e.To)
			default:
				fmt.Fprintf(b, "- %s is marked with a default this repo has no copy of, as a file from another repo is. The build's default is %s, with the mark %s.\n",
					file, rel(update.Original(root, e.To)), e.To)
			}
		}
		b.WriteString("\n")
	}
	return line != "" || len(waiting) > 0
}

func init() {
	rootCmd.AddCommand(settingsCmd)
}

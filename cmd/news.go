package cmd

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/update"
	"github.com/khueue/armada/internal/version"
)

// pending brings the repo's role files up to this build's, and returns
// what the user has not gone through yet: the last update that changed
// files, and the files that wait for them, which every run finds again. In
// a repo without a fleet there is nothing to update.
func pending(root string) (unread *update.Report, waiting []update.Entry, err error) {
	if !hasFleet(root) {
		return nil, nil, nil
	}
	report, err := update.Run(root, version.String(), false)
	if err != nil || report.SetUp {
		return nil, nil, err
	}
	rec, _, err := update.Load(root)
	if err != nil {
		return nil, nil, err
	}
	return rec.Unread, report.Waiting(), nil
}

// news is the screen's line on what this build did to the role files and
// what waits there for the user, or "" for nothing.
func news(root string) (string, error) {
	unread, waiting, err := pending(root)
	if err != nil {
		return "", err
	}
	if unread != nil {
		waiting = append(unread.Entries, waiting...)
	}
	return update.Line(waiting), nil
}

// updateSession returns the Claude Code session that goes through an
// update with the user, in the main checkout: what is new in the defaults,
// whether a merged file still reads well, and the files that wait.
func updateSession(root string) (*exec.Cmd, error) {
	unread, waiting, err := pending(root)
	if err != nil {
		return nil, err
	}
	if unread == nil && len(waiting) == 0 {
		return nil, fmt.Errorf("the role files have nothing to go through")
	}
	return claude.Interactive(root, updateBrief(root, unread, waiting)), nil
}

// updateBrief is what the session is told.
func updateBrief(root string, unread *update.Report, waiting []update.Entry) string {
	rel := func(path string) string { return folder.Rel(root, path) }
	roles := role.Folder
	var b strings.Builder
	fmt.Fprintf(&b, `A new build of Armada has something for the role files of this repo, and I want to go through it with you.

Armada runs a few Claude Code agents per change to a repo. A role is one file in %s: settings on top between two lines of "---", and below them the role's guide, which its agent reads when it starts. Armada comes with a default for some roles. A file that started as a default carries the line "default: <mark>" among its settings: the mark of the default it started from. Every default this repo has had is kept in %s, as <mark>.md. With a new build, a file that nobody changed is replaced by its new default, and one that I changed has the new default's changes merged into it.
`, roles, rel(update.DefaultsDir(root)))
	if unread != nil {
		fmt.Fprintf(&b, "\nWhat the build did: %s", update.Line(unread.Entries))
		if unread.ID != "" {
			fmt.Fprintf(&b, " The files as they were are in %s.", rel(update.Before(root, unread.ID)))
		}
		b.WriteString("\n\n")
		for _, e := range unread.Entries {
			// A file renamed that waits keeps its old mark: the build did
			// nothing to it but the rename, and it is listed below.
			if !e.Changes() {
				fmt.Fprintf(&b, "- %s: the build renamed it from %s.md, and left it as it was.\n", rel(role.File(root, e.Role)), e.Was)
				continue
			}
			fmt.Fprintf(&b, "- %s: its default is now %s.", rel(role.File(root, e.Role)), rel(update.Original(root, e.To)))
			if e.From != "" {
				fmt.Fprintf(&b, " The one before it is %s.", rel(update.Original(root, e.From)))
			}
			if e.Was != "" {
				fmt.Fprintf(&b, " It was %s.md, and the build renamed it.", e.Was)
			}
			b.WriteString("\n")
		}
	}
	if len(waiting) > 0 {
		b.WriteString("\nThese files wait for us, as the build left them alone:\n\n")
		for _, e := range waiting {
			file := rel(role.File(root, e.Role))
			switch e.Action {
			case update.Conflict:
				fmt.Fprintf(&b, "- %s has changes of mine where its default changed too. The default it started from is %s, and the new default is %s, with the mark %s.\n",
					file, rel(update.Original(root, e.From)), rel(update.Original(root, e.To)), e.To)
			default:
				fmt.Fprintf(&b, "- %s is marked with a default this repo has no copy of, as a file from another repo is. The build's default is %s, with the mark %s.\n",
					file, rel(update.Original(root, e.To)), e.To)
			}
		}
	}
	fmt.Fprintf(&b, `
Do this, in order, and leave out what does not apply:

1. Tell me what is new, role by role, in a few lines each: what an agent of that role now does differently. Compare each new default with the one before it. Do not paste diffs at me.
2. For a file that was merged, read the result as a whole. Say where something of mine now contradicts or repeats what is new, and propose the fix.
3. For a file that waits, bring the new default's changes into my file with me. Keep what I changed, and ask me where the two clash. When we are done with a file, set its "default:" line to the new default's mark.
4. Armada adds a section on reading and writing letters to the end of every guide but the admiral's and the governor's, so a role file that has such a section of its own gives its agent two: name those files, also the ones the build left alone, and propose to take the section out.
5. Say whether the governor follows an old guide: "armada status" says "old guide" on its line when it does. It follows the new one once I tell it to run "armada guide governor" again, or once I pause it with p in the screen, end its session with d and open a new one with g. The agents of the voyages under way finish on the guides they started with: leave them be.

Change a role file only with my yes. Write nothing outside %s, and nothing in the folders of the defaults and of the updates. Leave a "default:" line as it is, except where 3 says otherwise.`, roles)
	return b.String()
}

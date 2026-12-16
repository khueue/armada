package cmd

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/update"
	"github.com/khueue/armada/internal/version"
	"github.com/khueue/armada/internal/voyage"
)

// pending brings the repo's role files up to this build's, and returns
// what the user has not gone through yet: the last update that changed
// files, and the files that wait for them, which every run finds again. In
// a repo without a fleet there is nothing to update.
func pending(root string) (unread *update.Report, waiting, marked []update.Entry, err error) {
	if !hasFleet(root) {
		return nil, nil, nil, nil
	}
	report, err := update.Run(root, version.String(), false)
	if err != nil || report.SetUp {
		return nil, nil, nil, err
	}
	rec, _, err := update.Load(root)
	if err != nil {
		return nil, nil, nil, err
	}
	if rec.Unread == nil {
		// Marks on files that are otherwise as they were are said once,
		// and are nothing to go through.
		for _, e := range report.Entries {
			if e.Action == update.Marked {
				marked = append(marked, e)
			}
		}
	}
	return rec.Unread, report.Waiting(), marked, nil
}

// news is the screen's line on what this build did to the role files, and
// whether there is something in it to go through with Claude.
func news(root string) (line string, talk bool, err error) {
	unread, waiting, marked, err := pending(root)
	if err != nil {
		return "", false, err
	}
	entries := append(marked, waiting...)
	if unread != nil {
		entries = append(unread.Entries, waiting...)
	}
	return update.Line(entries), unread != nil || len(waiting) > 0, nil
}

// updateSession returns the Claude Code session that goes through an
// update with the user, in the main checkout: what is new in the defaults,
// whether a merged file still reads well, and the files that wait.
func updateSession(root string) (*exec.Cmd, error) {
	unread, waiting, _, err := pending(root)
	if err != nil {
		return nil, err
	}
	if unread == nil && len(waiting) == 0 {
		return nil, fmt.Errorf("the role files have nothing to go through")
	}
	session := exec.Command("claude", updateBrief(root, unread, waiting))
	session.Dir = root
	return session, nil
}

// updateBrief is what the session is told.
func updateBrief(root string, unread *update.Report, waiting []update.Entry) string {
	rel := func(path string) string {
		if p, err := filepath.Rel(root, path); err == nil {
			return p
		}
		return path
	}
	roles := filepath.Join(voyage.Dir, "roles")
	var b strings.Builder
	fmt.Fprintf(&b, `A new build of Armada has something for the role files of this repo, and I want to go through it with you.

Armada runs a small fleet of Claude Code agents per change to a repo. A role is one file in %s: settings on top between two lines of "---", and below them the role's guide, which its agent reads when it starts. Armada comes with a default for some roles. A file that started as a default carries the line "default: <mark>" among its settings: the mark of the default it started from. Every default this repo has had is kept in %s, as <mark>.md. With a new build, a file that nobody changed is replaced by its new default, and one that I changed has the new default's changes merged into it.
`, roles, rel(filepath.Dir(update.Original(root, "x"))))
	if unread != nil {
		dir := update.Folder(root, unread.ID)
		fmt.Fprintf(&b, "\nWhat the build did: %s The report is %s: read it first. It names every file, and the files as they were are in %s.\n",
			update.Line(unread.Entries), rel(filepath.Join(dir, "report.md")), rel(filepath.Join(dir, "before")))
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
4. For a file without a mark that is not the default, show me how it differs from the build's default, and ask whether it should follow the defaults from now on. If so, bring it to what we agree on and give it the line "default: <the mark of the build's default>" as the last of its settings.
5. Say whether the governor follows an old guide: "armada status" says "old guide" on its line when it does. It follows the new one once I tell it to run "armada guide governor" again, or once I end its session with c in the screen and open a new one with g. The agents of the voyages under way finish on the guides they started with: leave them be.

Change a role file only with my yes. Write nothing outside %s, and nothing in the folders of the defaults and of the updates. Leave a "default:" line as it is, except where 3 and 4 say otherwise.`, roles)
	return b.String()
}

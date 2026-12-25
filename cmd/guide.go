package cmd

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/course"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var guideCmd = &cobra.Command{
	Use:   "guide [role]",
	Short: "Print a role's guide, with how it writes letters; the admiral's by default, with the roles it can write to",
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
		text, err := guideText(root, name)
		if err != nil {
			return err
		}
		fmt.Fprint(cmd.OutOrStdout(), text)
		if name != role.Governor {
			onCourse, err := courseText()
			if err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "This is the guide, but Armada could not tell whether this voyage is on a course: %v\n", err)
			}
			fmt.Fprint(cmd.OutOrStdout(), onCourse)
			return nil
		}
		if err := noteGuide(root, text); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "This is the guide, but Armada could not note that the governor read it: %v\n", err)
		}
		return nil
	},
}

// guideText is what "armada guide <name>" prints: the role's guide, and
// after it the roles that the admiral can write to, or for a role that it
// directs how letters are read and written.
func guideText(root, name string) (string, error) {
	r, err := role.Find(root, name)
	if err != nil {
		return "", err
	}
	var text strings.Builder
	text.WriteString(strings.TrimRight(r.Guide, "\n"))
	text.WriteString("\n")
	if voyage.Directs(name) {
		text.WriteString("\n" + role.Letters)
	}
	if name == role.Admiral {
		roles, err := role.Load(root)
		if err != nil {
			return "", err
		}
		var on strings.Builder
		var off []string
		for _, r := range roles {
			// The admiral is the one who reads this, and the governor is
			// no part of a voyage. A role turned off is as one not there,
			// but named, so that the admiral need not look for it.
			switch {
			case !voyage.Directs(r.Name):
			case r.Off:
				off = append(off, "`"+r.Name+"`")
			default:
				fmt.Fprintf(&on, "- `%s`: %s\n", r.Name, r.Description)
				if r.Note != "" {
					on.WriteString("\n" + indent(r.Note) + "\n")
				}
			}
		}
		text.WriteString("\n## Roles\n\n")
		if on.Len() == 0 {
			text.WriteString("No role is on in `.armada/roles/` in the main checkout: there is none you can write to.\n")
		} else {
			text.WriteString("The roles you can write to, from `.armada/roles/` in the main checkout, each with what it is for. Under a role is what its file tells you of working with it.\n\n")
			text.WriteString(on.String())
		}
		// A note on the last role leaves a blank line that ends nothing.
		list := strings.TrimRight(text.String(), "\n") + "\n"
		if len(off) > 0 {
			slices.Sort(off)
			list += "\nTurned off in their files, and not yours to write to: " + strings.Join(off, ", ") + ".\n"
		}
		return list, nil
	}
	return text.String(), nil
}

// courseText is what ends the guide of an agent whose voyage is on a course:
// the course, under a heading. It is "" elsewhere. A course that cannot be
// read is said in its place, as an agent is better off with its guide alone
// than with nothing. It is no part of guideText, by which Armada knows whether
// the governor has read its guide as it is now.
func courseText() (string, error) {
	root, v, err := currentVoyage()
	if errors.Is(err, voyage.ErrNoVoyage) {
		return "", nil
	}
	if err != nil || v.Course == "" {
		return "", err
	}
	head := "\n## This voyage's course: " + v.Course + "\n\n"
	text, err := course.Find(root, v.Course)
	if err != nil {
		return head + "Armada could not read it: " + err.Error() + ". Say so to the admiral, or if that is you to the user, and go by the guide above.\n", nil
	}
	return head + "This goes before the guide above where the two differ. What the user says goes before both.\n\n" + text, nil
}

// indent puts a note under its role's line in the list: every line that
// is not blank two spaces in, so that it reads as part of the item, and a
// blank line after it, so that the next item stands apart.
func indent(note string) string {
	lines := strings.Split(note, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			lines[i] = "  " + line
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// governorGuide is the mark of the governor's guide as its file has it
// now, or "" when the file gives none.
func governorGuide(root string) string {
	text, err := guideText(root, role.Governor)
	if err != nil {
		return ""
	}
	return role.Hash(text)
}

// noteGuide records which guide the governor has read, when it is the
// governor's own session that asks for it: Claude Code names the session
// to the commands it runs. Anyone else who reads the guide, the user in a
// shell among them, leaves the record as it is.
func noteGuide(root, text string) error {
	if !isGovernor(root) {
		return nil
	}
	unlock, err := governor.Lock(root)
	if err != nil {
		return err
	}
	defer unlock()
	g, err := governor.Load(root)
	// Its session may have been ended meanwhile, and the record is gone then.
	if err != nil || g.SessionID == "" || g.Guide == role.Hash(text) {
		return err
	}
	g.Guide = role.Hash(text)
	return g.Save(root)
}

// isGovernor says whether the governor's own session runs this command.
func isGovernor(root string) bool {
	session := os.Getenv(claude.SessionEnv)
	g, err := governor.Load(root)
	return err == nil && session != "" && g.SessionID == session
}

func init() {
	rootCmd.AddCommand(guideCmd)
}

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/course"
	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

// A voyage on a course has the course's text at the end of the guide of
// each of its agents, and of nobody else.
func TestNewOnACourse(t *testing.T) {
	dir, plain := started(t, "plain")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")

	// A course there is not leaves nothing behind.
	refused(t, `no course "duel"`, dir, "new", "two", "--course", "duel", "--base", "main")
	if voyages, err := voyage.Load(dir); err != nil || len(voyages) != 1 || testkit.Git(t, dir, "branch", "--list", "two") != "" {
		t.Errorf("after a refusal: %+v, %v", voyages, err)
	}

	mine := filepath.Join(dir, course.Folder, "duel.md")
	testkit.Write(t, mine, "Two roles build it.\n")
	if out := must(t, dir, "new", "two", "--course", "duel", "--base", "main", "--", "Go."); !strings.HasPrefix(out, "Voyage two: branch two, worktree ") || !strings.HasSuffix(out, ", course duel\n") {
		t.Errorf("new on a course: %q", out)
	}
	worktree := worktreeOf(t, dir, "two")
	const head = "\n## This voyage's course: duel\n\nThis goes before the guide above where the two differ. What the user says goes before both.\n\n"
	for _, name := range []string{"admiral", "surveyor"} {
		says(t, must(t, plain, "guide", name)+head+"Two roles build it.\n", worktree, "guide", name)
	}
	// The governor is no part of a voyage, and the main checkout and a
	// voyage without a course have none.
	for _, c := range [][2]string{{worktree, "governor"}, {dir, "admiral"}, {plain, "admiral"}} {
		if out := must(t, c[0], "guide", c[1]); strings.Contains(out, "course: ") {
			t.Errorf("guide %s in %s has a course: %q", c[1], c[0], out)
		}
	}

	// Without the course's file the guide still prints, and says so.
	if err := os.Remove(mine); err != nil {
		t.Fatal(err)
	}
	if out := must(t, worktree, "guide", "surveyor"); !strings.HasPrefix(out, must(t, plain, "guide", "surveyor")) ||
		!strings.Contains(out, "\n## This voyage's course: duel\n\nArmada could not read it: no course \"duel\"") || !strings.HasSuffix(out, "Say so to the admiral, or if that is you to the user, and go by the guide above.\n") {
		t.Errorf("guide without its course: %q", out)
	}

	// So does one where Armada cannot tell which voyage it is.
	stderr := errOutput(t)
	testkit.Write(t, filepath.Join(find(t, dir, "plain").Folder, "voyage.json"), "{")
	if out := must(t, worktree, "guide", "surveyor"); strings.Contains(out, "course: ") || !strings.Contains(stderr.String(), "could not tell whether this voyage is on a course") {
		t.Errorf("guide with a broken voyage: %q, %q", out, stderr)
	}
}

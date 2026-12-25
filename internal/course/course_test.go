package course

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/testkit"
)

func TestFind(t *testing.T) {
	root := t.TempDir()
	fails := func(want, name string) {
		t.Helper()
		if text, err := Find(root, name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %q, %v, want an error with %q", name, text, err, want)
		}
	}
	comesWith, err := Find(root, "melee")
	if err != nil || comesWith == "" {
		t.Fatalf("the course Armada comes with: %q, %v", comesWith, err)
	}
	fails(`no course "duel": .armada/courses/duel.md does not exist, and the courses are melee`, "duel")
	fails("invalid course name", "../melee")
	fails("invalid course name", "")

	// The user's files add courses, and go before Armada's.
	testkit.Write(t, file(root, "duel"), "\nTwo roles build it.\n\n")
	testkit.Write(t, file(root, "melee"), "Mine.\n")
	for name, want := range map[string]string{"duel": "Two roles build it.\n", "melee": "Mine.\n"} {
		if got, err := Find(root, name); err != nil || got != want {
			t.Errorf("%s: %q, %v, want %q", name, got, err, want)
		}
	}
	testkit.Write(t, file(root, "My Course"), "Not named as a course.\n")
	fails("the courses are duel, melee", "solo")

	// One that is there and no good does not turn into Armada's.
	testkit.Write(t, file(root, "melee"), " \n")
	fails(".armada/courses/melee.md is empty", "melee")
	if err := os.Remove(file(root, "melee")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file(root, "melee"), 0o755); err != nil {
		t.Fatal(err)
	}
	fails(filepath.Join(Folder, "melee.md"), "melee")
}

// The guide prints a course under a heading of its own, so its own headings
// are of a lower level.
func TestDefaults(t *testing.T) {
	for _, name := range names(t.TempDir()) {
		text, err := Find(t.TempDir(), name)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(text) {
			if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "---") {
				t.Errorf("%s: the line %q", name, line)
			}
		}
	}
}

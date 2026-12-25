package update

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/testkit"
)

// keepDefault puts a default of the test's own in the folder's copies, and
// returns a role file that follows it, with a change of the user's, and its mark.
func keepDefault(t *testing.T, root, name string) (file, mark string) {
	t.Helper()
	text := "---\ndescription: " + name + "\n---\n\nThe default.\n"
	testkit.Write(t, Original(root, role.Hash(text)), text)
	return role.Mark(text) + "Mine.\n", role.Hash(text)
}

// cluttered is a folder of this build's with 13 updates, the oldest first, each
// with a file in it that follows a default of its own.
type cluttered struct {
	root    string
	updates []string
	marks   []string // the marks of the defaults that the updates' files follow
	unused  string   // the mark of a default that nothing follows
}

func clutter(t *testing.T) cluttered {
	t.Helper()
	c := cluttered{root: t.TempDir()}
	if _, err := Run(c.root, "v2", true); err != nil {
		t.Fatal(err)
	}
	for i := range 13 {
		id := fmt.Sprintf("2601%02d-120000", i+1)
		file, mark := keepDefault(t, c.root, id)
		testkit.Write(t, filepath.Join(Before(c.root, id), "admiral.md"), file)
		c.updates, c.marks = append(c.updates, id), append(c.marks, mark)
	}
	_, c.unused = keepDefault(t, c.root, "unused")
	return c
}

// has says which of the names are there, in the order given.
func has(names []string, file func(name string) string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !testkit.Exists(file(name)) })
}

func (c cluttered) keptUpdates() []string {
	return has(c.updates, func(id string) string { return Before(c.root, id) })
}

func (c cluttered) keptMarks(marks ...string) []string {
	return has(marks, func(mark string) string { return Original(c.root, mark) })
}

// note changes the folder's record.
func note(t *testing.T, root string, change func(rec *Record)) {
	t.Helper()
	rec, _, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	change(&rec)
	if err := rec.save(root); err != nil {
		t.Fatal(err)
	}
}

func TestCleanUp(t *testing.T) {
	c := clutter(t)
	// The oldest update is the one that the user has not read, and names two
	// defaults of its own. A role file of the user's follows another, and so does
	// one that waits for them, as its default changed where they changed it.
	_, from := keepDefault(t, c.root, "from")
	_, to := keepDefault(t, c.root, "to")
	mine, followed := keepDefault(t, c.root, "followed")
	testkit.Write(t, role.File(c.root, "mine"), mine)
	old := older(t, "surveyor")
	testkit.Write(t, Original(c.root, role.Hash(old)), old)
	testkit.Write(t, role.File(c.root, "surveyor"), strings.Replace(role.Mark(old), "description: An earlier wording. ", "description: Mine. ", 1))
	note(t, c.root, func(rec *Record) {
		rec.Defaults["surveyor"] = append([]string{role.Hash(old)}, rec.Defaults["surveyor"]...)
		rec.Defaults["admiral"] = append([]string{c.unused}, rec.Defaults["admiral"]...)
		rec.Unread = &Report{ID: c.updates[0], Entries: []Entry{{Role: "x", Action: Replaced, From: from, To: to}}}
	})
	// What Armada did not name stays, and does not count towards the ten.
	others := []string{
		filepath.Join(updatesDir(c.root), "notes", "x.md"),
		filepath.Join(updatesDir(c.root), "270101-120000 copy", "x.md"),
		filepath.Join(updatesDir(c.root), "270102-120000"),
		filepath.Join(DefaultsDir(c.root), "mine.md"),
		filepath.Join(DefaultsDir(c.root), c.unused+".txt"),
		filepath.Join(DefaultsDir(c.root), "0123456789ab.md", "x.md"),
	}
	for _, file := range others {
		testkit.Write(t, file, "the user's")
	}
	record, roles := testkit.Read(t, recordFile(c.root)), tree(t, role.Dir(c.root))

	report, err := Run(c.root, "v2", false)
	if err != nil || !slices.Equal(actions(report), []string{"surveyor conflict"}) {
		t.Fatalf("the pass: %v, %v", actions(report), err)
	}
	// The newest ten stay, and the unread one as an eleventh.
	if got, want := c.keptUpdates(), append([]string{c.updates[0]}, c.updates[3:]...); !slices.Equal(got, want) {
		t.Errorf("updates: %v, want %v", got, want)
	}
	if got, want := c.keptMarks(c.marks...), append([]string{c.marks[0]}, c.marks[3:]...); !slices.Equal(got, want) {
		t.Errorf("the defaults of the updates' files: %v, want %v", got, want)
	}
	needed := []string{from, to, followed, role.Hash(old)}
	for _, name := range role.Defaults() {
		text, _ := role.Default(name)
		needed = append(needed, role.Hash(text))
	}
	if got := c.keptMarks(needed...); !slices.Equal(got, needed) {
		t.Errorf("the defaults in use: %v, want %v", got, needed)
	}
	if testkit.Exists(Original(c.root, c.unused)) {
		t.Error("a default that nothing follows stayed")
	}
	for _, file := range others {
		if !testkit.Exists(file) {
			t.Errorf("%s is gone", folder.Rel(c.root, file))
		}
	}
	// It is silent, and the lists of what the repo has been offered are whole.
	if testkit.Read(t, recordFile(c.root)) != record || !maps.Equal(tree(t, role.Dir(c.root)), roles) {
		t.Error("the cleanup changed the record or a role file")
	}

	// Read, the oldest goes too, with the defaults that only it needed.
	if err := Read(c.root); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(c.root, "v2", false); err != nil {
		t.Fatal(err)
	}
	if got := c.keptUpdates(); !slices.Equal(got, c.updates[3:]) {
		t.Errorf("updates once read: %v", got)
	}
	if got := c.keptMarks(append(needed, c.marks[0])...); !slices.Equal(got, needed[2:]) {
		t.Errorf("defaults once read: %v, want %v", got, needed[2:])
	}
	// A pass with nothing to remove removes nothing.
	was := tree(t, folder.Internal(c.root))
	if _, err := Run(c.root, "v2", true); err != nil || !maps.Equal(tree(t, folder.Internal(c.root)), was) {
		t.Errorf("a second pass changed something: %v", err)
	}
}

// When a part of what is needed cannot be read, or something before the cleanup
// failed, nothing is removed. The next pass that can does it.
func TestCleanUpInDoubt(t *testing.T) {
	closed := func(t *testing.T, path string) (open func()) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		open = func() { os.Chmod(path, info.Mode()) }
		t.Cleanup(open)
		return open
	}
	for name, block := range map[string]func(t *testing.T, c cluttered) (open func()){
		"a role file that cannot be read": func(t *testing.T, c cluttered) func() {
			mine, _ := keepDefault(t, c.root, "followed")
			testkit.Write(t, role.File(c.root, "mine"), mine)
			return closed(t, role.File(c.root, "mine"))
		},
		"a file in before/ that cannot be read": func(t *testing.T, c cluttered) func() {
			return closed(t, filepath.Join(Before(c.root, c.updates[12]), "admiral.md"))
		},
		"a before/ that cannot be listed": func(t *testing.T, c cluttered) func() {
			return closed(t, Before(c.root, c.updates[12]))
		},
		"defaults that cannot be listed": func(t *testing.T, c cluttered) func() {
			// The role update writes there first, and must get past it.
			if err := os.Chmod(DefaultsDir(c.root), 0o300); err != nil {
				t.Fatal(err)
			}
			open := func() { os.Chmod(DefaultsDir(c.root), 0o755) }
			t.Cleanup(open)
			return open
		},
		"updates that cannot be listed": func(t *testing.T, c cluttered) func() {
			return closed(t, updatesDir(c.root))
		},
		"a record that does not read": func(t *testing.T, c cluttered) func() {
			was := testkit.Read(t, recordFile(c.root))
			testkit.Write(t, recordFile(c.root), `{"layout": 2, "unread": 7}`)
			return func() { testkit.Write(t, recordFile(c.root), was) }
		},
		"a role update that failed": func(t *testing.T, c cluttered) func() {
			return closed(t, role.File(c.root, "governor"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := clutter(t)
			open := block(t, c)
			if _, err := Run(c.root, "v2", false); err == nil {
				t.Error("no error")
			}
			open()
			if got := c.keptUpdates(); !slices.Equal(got, c.updates) {
				t.Errorf("updates: %v", got)
			}
			all := append(slices.Clone(c.marks), c.unused)
			if got := c.keptMarks(all...); !slices.Equal(got, all) {
				t.Errorf("defaults: %v", got)
			}
			if _, err := Run(c.root, "v2", false); err != nil {
				t.Fatal(err)
			}
			if len(c.keptUpdates()) != keptUpdates || testkit.Exists(Original(c.root, c.unused)) {
				t.Errorf("the next pass left %v", c.keptUpdates())
			}
		})
	}
}

// A layout step that failed ends the pass before the cleanup.
func TestNoCleanUpAfterAFailedMove(t *testing.T) {
	c := clutter(t)
	top := filepath.Join(c.root, folder.Name)
	// The record at the top makes it the first layout, and a folder is in the way
	// of the governor's.
	if err := os.Rename(recordFile(c.root), filepath.Join(top, "armada.json")); err != nil {
		t.Fatal(err)
	}
	testkit.Write(t, filepath.Join(top, "governor.json"), "{}")
	testkit.Write(t, filepath.Join(top, "internal", "governor.json", "x"), "")
	if _, err := Run(c.root, "v2", false); err == nil {
		t.Error("no error")
	}
	if got := c.keptUpdates(); !slices.Equal(got, c.updates) || !testkit.Exists(Original(c.root, c.unused)) {
		t.Errorf("updates: %v", got)
	}
}

// What cannot be removed is an error of the pass, and goes with a later one. What
// the pass did before it is in its report.
func TestCleanUpThatCannotRemove(t *testing.T) {
	c := clutter(t)
	testkit.Write(t, role.File(c.root, "governor"), role.Mark(older(t, "governor")))
	stuck := Before(c.root, c.updates[1])
	if err := os.Chmod(stuck, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(stuck, 0o755) })
	report, err := Run(c.root, "v2", false)
	if err == nil || !strings.Contains(err.Error(), "clearing out old updates and defaults: ") || !slices.Equal(actions(report), []string{"governor replaced"}) {
		t.Errorf("the pass: %v, %v", actions(report), err)
	}
	if !testkit.Exists(stuck) || !testkit.Exists(Original(c.root, c.unused)) {
		t.Error("something was removed after what could not be")
	}
	if err := os.Chmod(stuck, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(c.root, "v2", false); err != nil || testkit.Exists(stuck) || testkit.Exists(Original(c.root, c.unused)) {
		t.Errorf("the next pass: %v", err)
	}
}

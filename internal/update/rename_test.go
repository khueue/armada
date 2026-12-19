package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/testkit"
)

// oldDefault returns the default a role had under its old name: the
// build's, with the old name in it.
func oldDefault(t *testing.T, name string) string {
	t.Helper()
	fresh, ok := role.Default(name)
	if !ok {
		t.Fatalf("no default %s", name)
	}
	return strings.ReplaceAll(fresh, name, renames[name])
}

// hadOld sets a repo up as a build from before the renames left it: the
// mutineer's file under its old name with the text file gives it, or
// none for "", and the other renamed roles as their old defaults.
func hadOld(t *testing.T, file func(old string) string) string {
	t.Helper()
	root := t.TempDir()
	rec := Record{Layout: Layout, Version: "v1", Defaults: map[string][]string{}}
	for _, name := range role.Defaults() {
		text, at := older(t, name), name
		if old, ok := renames[name]; ok {
			text, at = oldDefault(t, name), old
		}
		testkit.Write(t, Original(root, role.Hash(text)), text)
		rec.Defaults[at] = []string{role.Hash(text)}
		if name == "mutineer" {
			if written := file(role.Mark(text)); written != "" {
				testkit.Write(t, role.File(root, at), written)
			}
			continue
		}
		testkit.Write(t, role.File(root, at), role.Mark(text))
	}
	if err := rec.save(root); err != nil {
		t.Fatal(err)
	}
	return root
}

// entry returns the report's entry for the role.
func entry(r Report, name string) Entry {
	for _, e := range r.Entries {
		if e.Role == name {
			return e
		}
	}
	return Entry{}
}

func TestRename(t *testing.T) {
	// A file nobody changed moves to its new name, is kept as it was under
	// its old one, and becomes the new default. The marks move with it,
	// and the news says what was renamed.
	root := hadOld(t, func(marked string) string { return marked })
	old := testkit.Read(t, role.File(root, "challenger"))
	report, err := Run(root, "v2", false)
	if err != nil || report.ID == "" {
		t.Fatalf("run: %+v, %v", report, err)
	}
	for name, was := range renames {
		fresh, _ := role.Default(name)
		if e := entry(report, name); e.Action != Replaced || e.Was != was || e.From != role.Hash(oldDefault(t, name)) {
			t.Errorf("%s: %+v", name, e)
		}
		if testkit.Exists(role.File(root, was)) || testkit.Read(t, role.File(root, name)) != role.Mark(fresh) {
			t.Errorf("%s is not where it should be", name)
		}
		if testkit.Exists(filepath.Join(Before(root, report.ID), name+".md")) {
			t.Errorf("%s is kept twice", name)
		}
	}
	if testkit.Read(t, filepath.Join(Before(root, report.ID), "challenger.md")) != old {
		t.Error("the old file is not kept")
	}
	rec, _, err := Load(root)
	fresh, _ := role.Default("mutineer")
	if err != nil || len(rec.Defaults["challenger"]) != 0 ||
		!slices.Equal(rec.Defaults["mutineer"], []string{role.Hash(oldDefault(t, "mutineer")), role.Hash(fresh)}) ||
		rec.Unread == nil || entry(*rec.Unread, "mutineer").Was != "challenger" {
		t.Errorf("record: %+v, %v", rec, err)
	}
	if line := Line(report.Entries); !strings.HasPrefix(line, "This build of Armada renamed challenger.md to mutineer.md, implementor.md to shipwright.md and reviewer.md to surveyor.md and replaced ") {
		t.Errorf("line: %q", line)
	}

	// The second run has nothing to do.
	if again, err := Run(root, "v2", false); err != nil || len(again.Entries) != 0 {
		t.Errorf("again: %v, %v", actions(again), err)
	}
}

func TestRenameChanged(t *testing.T) {
	// A file the user changed moves too, and gets the new default merged
	// in.
	root := hadOld(t, func(marked string) string { return marked + "\nMy own line.\n" })
	report, err := Run(root, "v2", false)
	got := testkit.Read(t, role.File(root, "mutineer"))
	if e := entry(report, "mutineer"); err != nil || e.Action != Merged || e.Was != "challenger" ||
		!strings.Contains(got, "My own line.") || !strings.Contains(got, "# Armada: the mutineer") {
		t.Errorf("merged: %+v, %v\n%s", e, err, got)
	}
}

func TestRenameConflict(t *testing.T) {
	// A change where the default changed too leaves the file as it is,
	// under its new name. That it was renamed is news, and the line says
	// it once.
	root := hadOld(t, func(marked string) string {
		return strings.Replace(marked, "# Armada: the challenger", "# Armada: the doubter", 1)
	})
	report, err := Run(root, "v2", false)
	e := entry(report, "mutineer")
	if err != nil || e.Action != Conflict || e.Was != "challenger" || !strings.Contains(testkit.Read(t, role.File(root, "mutineer")), "the doubter") {
		t.Fatalf("conflict: %+v, %v", e, err)
	}
	rec, _, _ := Load(root)
	if rec.Unread == nil || entry(*rec.Unread, "mutineer").Action != Conflict {
		t.Errorf("unread: %+v", rec.Unread)
	}
	again, _ := Run(root, "v2", false)
	line := Line(append(rec.Unread.Entries, again.Waiting()...))
	if strings.Count(line, "challenger.md") != 1 || strings.Count(line, "mutineer.md") != 2 ||
		!strings.HasSuffix(line, "mutineer.md has a new default that does not merge with your changes.") {
		t.Errorf("line: %q", line)
	}
}

func TestRenameUnknown(t *testing.T) {
	// A changed file marked with a default the repo has no copy of moves,
	// and waits.
	root := hadOld(t, func(marked string) string { return marked + "\nMine.\n" })
	os.Remove(Original(root, role.Hash(oldDefault(t, "mutineer"))))
	report, err := Run(root, "v2", false)
	if e := entry(report, "mutineer"); err != nil || e.Action != Unknown || e.Was != "challenger" || !testkit.Exists(role.File(root, "mutineer")) {
		t.Errorf("unknown: %+v, %v", e, err)
	}
}

func TestRenameNoMark(t *testing.T) {
	// A file without a mark is the user's and stays where it is. The new
	// default is written beside it, as a role new to the repo.
	const mine = "---\ndescription: Mine.\n---\n\nDoubt.\n"
	root := hadOld(t, func(string) string { return mine })
	report, err := Run(root, "v2", false)
	fresh, _ := role.Default("mutineer")
	if e := entry(report, "mutineer"); err != nil || e.Action != Written || e.Was != "" ||
		testkit.Read(t, role.File(root, "challenger")) != mine || testkit.Read(t, role.File(root, "mutineer")) != role.Mark(fresh) {
		t.Errorf("no mark: %+v, %v", e, err)
	}
	if testkit.Exists(filepath.Join(Before(root, report.ID), "challenger.md")) {
		t.Error("a file that stayed is kept")
	}
}

func TestRenameDeleted(t *testing.T) {
	// A file the user deleted stays deleted: the marks move, so the new
	// name counts as offered.
	root := hadOld(t, func(string) string { return "" })
	report, err := Run(root, "v2", false)
	rec, _, _ := Load(root)
	if err != nil || entry(report, "mutineer").Action != "" || testkit.Exists(role.File(root, "mutineer")) ||
		len(rec.Defaults["challenger"]) != 0 || len(rec.Defaults["mutineer"]) != 2 {
		t.Errorf("deleted: %v, %v, %+v", actions(report), err, rec.Defaults)
	}
	// init asks for it, and gets it.
	if report, err := Run(root, "v2", true); err != nil || entry(report, "mutineer").Action != Written {
		t.Errorf("restore: %v, %v", actions(report), err)
	}
}

func TestRenameNewThere(t *testing.T) {
	// When the new name has a file already, nothing moves.
	root := hadOld(t, func(marked string) string { return marked })
	const mine = "---\ndescription: Mine.\n---\n\nMutiny.\n"
	testkit.Write(t, role.File(root, "mutineer"), mine)
	old := testkit.Read(t, role.File(root, "challenger"))
	report, err := Run(root, "v2", false)
	rec, _, _ := Load(root)
	if err != nil || entry(report, "mutineer").Action != "" || testkit.Read(t, role.File(root, "mutineer")) != mine ||
		testkit.Read(t, role.File(root, "challenger")) != old || len(rec.Defaults["challenger"]) != 1 {
		t.Errorf("new there: %v, %v, %+v", actions(report), err, rec.Defaults)
	}
	if e := entry(report, "shipwright"); e.Was != "implementor" {
		t.Errorf("the others move: %+v", e)
	}
}

package update

import (
	"encoding/json/v2"
	"errors"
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

// older returns a default as an earlier build could have had it: the
// build's, with another description.
func older(t *testing.T, name string) string {
	t.Helper()
	fresh, ok := role.Default(name)
	before, after, ok0 := strings.Cut(fresh, "description: ")
	if !ok || !ok0 {
		t.Fatalf("the default of %s has no description", name)
	}
	return before + "description: An earlier wording. " + after
}

// newRoles are the roles this build comes with and the one before did not.
var newRoles = []string{"lookout", "scribe", "swabbie", "watch"}

// actions returns what the report says of each role, as "role action".
func actions(r Report) []string {
	var said []string
	for _, e := range r.Entries {
		said = append(said, e.Role+" "+e.Action)
	}
	return said
}

// had sets a repo up as an earlier build left it: every role file as that
// build's default, marked, with the defaults kept and on record.
func had(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	rec := Record{Layout: Layout, Version: "v1", Defaults: map[string][]string{}}
	for _, name := range role.Defaults() {
		old := older(t, name)
		testkit.Write(t, role.File(root, name), role.Mark(old))
		testkit.Write(t, Original(root, role.Hash(old)), old)
		rec.Defaults[name] = []string{role.Hash(old)}
	}
	if err := rec.save(root); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestSetUp(t *testing.T) {
	// A folder without role files gets them all, marked, with a copy of
	// each default and a record. That is no update: nothing is kept of it,
	// and nothing waits to be read.
	root := t.TempDir()
	// An update that nobody asked for leaves a repo without a folder as it is.
	if report, err := Run(root, "v2", false); err != nil || len(report.Entries) != 0 || testkit.Exists(filepath.Join(root, folder.Name)) {
		t.Fatalf("not asked for: %+v, %v", report, err)
	}
	report, err := Run(root, "v2", true)
	names := role.Defaults()
	if err != nil || !report.SetUp || report.ID != "" || len(report.Entries) != len(names) {
		t.Fatalf("set-up: %+v, %v", report, err)
	}
	for _, name := range names {
		fresh, _ := role.Default(name)
		text := testkit.Read(t, role.File(root, name))
		rest, mark := role.Unmark(text)
		if rest != fresh || mark != role.Hash(fresh) || testkit.Read(t, Original(root, mark)) != fresh {
			t.Errorf("%s: mark %q", name, mark)
		}
		if r, err := role.Parse(text); err != nil || r.Default != mark {
			t.Errorf("%s does not read: %v", name, err)
		}
	}
	rec, has, err := Load(root)
	if err != nil || !has || rec.Layout != Layout || rec.Version != "v2" || rec.Unread != nil || len(rec.Defaults) != len(names) {
		t.Errorf("record: %+v, %v", rec, err)
	}
	if _, err := os.Stat(filepath.Join(folder.Internal(root), "updates")); err == nil {
		t.Error("a set-up kept an update")
	}
	// Run again, it finds nothing to do.
	again, err := Run(root, "v2", false)
	if err != nil || len(again.Entries) != 0 || again.ID != "" || again.SetUp {
		t.Errorf("again: %+v, %v", again, err)
	}
}

func TestUpdate(t *testing.T) {
	root := had(t)
	fresh := func(name string) string {
		text, _ := role.Default(name)
		return text
	}
	// The admiral's file is as the earlier build wrote it. The surveyor's
	// has a line of the user's at its end, away from what the default
	// changed. The shipwright's has the user's own description, which
	// the default changed too. The mutineer's the user deleted.
	surveyor := role.Mark(older(t, "surveyor"))
	testkit.Write(t, role.File(root, "surveyor"), surveyor+"\nAlso read the changelog.\n")
	shipwright := strings.Replace(role.Mark(older(t, "shipwright")), "description: An earlier wording. ", "description: Mine. ", 1)
	testkit.Write(t, role.File(root, "shipwright"), shipwright)
	if err := os.Remove(role.File(root, "mutineer")); err != nil {
		t.Fatal(err)
	}
	// The governor's came from another repo: it is marked with a default
	// this repo has no copy of, and has changes.
	testkit.Write(t, role.File(root, "governor"), strings.Replace(role.Mark(fresh("governor")+"\nA line.\n"), "\nA line.\n", "\nAnother line.\n", 1))
	// The earlier build had none of the new roles.
	rec, _, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range newRoles {
		delete(rec.Defaults, name)
		if err := os.Remove(role.File(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := rec.save(root); err != nil {
		t.Fatal(err)
	}

	report, err := Run(root, "v2", false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"admiral replaced", "governor unknown", "lookout written", "scribe written", "shipwright conflict", "surveyor merged", "swabbie written", "watch written"}
	if got := actions(report); !slices.Equal(got, want) || report.ID == "" || report.SetUp {
		t.Fatalf("report: %v, id %q", got, report.ID)
	}
	// A file nobody changed is the new default, marked as such.
	if got := testkit.Read(t, role.File(root, "admiral")); got != role.Mark(fresh("admiral")) {
		t.Errorf("the replaced file: %s", got[:200])
	}
	// A changed file keeps the user's line, has the new default's
	// description, and follows the new default from now on.
	merged := testkit.Read(t, role.File(root, "surveyor"))
	rest, mark := role.Unmark(merged)
	if rest != fresh("surveyor")+"\nAlso read the changelog.\n" || mark != role.Hash(fresh("surveyor")) {
		t.Errorf("the merged file: mark %q\n%s", mark, merged[:300])
	}
	// A file that does not merge, one from elsewhere and one the user
	// deleted are as they were.
	if testkit.Read(t, role.File(root, "shipwright")) != shipwright {
		t.Error("the file in conflict changed")
	}
	if _, err := os.Stat(role.File(root, "mutineer")); err == nil {
		t.Error("a deleted role came back")
	}
	// The files as they were are kept, and nothing else with them.
	dir := Before(root, report.ID)
	if testkit.Read(t, filepath.Join(dir, "admiral.md")) != role.Mark(older(t, "admiral")) ||
		testkit.Read(t, filepath.Join(dir, "surveyor.md")) != surveyor+"\nAlso read the changelog.\n" {
		t.Error("the files as they were")
	}
	if _, err := os.Stat(filepath.Join(dir, "shipwright.md")); err == nil {
		t.Error("a file that did not change was kept as it was")
	}
	// What was done waits to be read. What waits for the user does not:
	// it is found again at every run.
	rec, _, err = Load(root)
	if err != nil || rec.Unread == nil || rec.Unread.ID != report.ID || rec.Version != "v2" ||
		!slices.Equal(actions(*rec.Unread), []string{"admiral replaced", "lookout written", "scribe written", "surveyor merged", "swabbie written", "watch written"}) {
		t.Errorf("record: %+v, %v", rec, err)
	}
	if got := actions(Report{Entries: report.Waiting()}); !slices.Equal(got, []string{"governor unknown", "shipwright conflict"}) {
		t.Errorf("waiting: %v", got)
	}
	again, err := Run(root, "v2", false)
	if err != nil || again.ID != "" || !slices.Equal(actions(again), []string{"governor unknown", "shipwright conflict"}) {
		t.Errorf("again: %+v, %v", again, err)
	}
	if rec, _, _ := Load(root); rec.Unread == nil || rec.Unread.ID != report.ID {
		t.Error("a run with nothing new took the unread update away")
	}
	// Read, it is gone from the record, and the files stay.
	if err := Read(root); err != nil {
		t.Fatal(err)
	}
	if rec, _, _ := Load(root); rec.Unread != nil {
		t.Error("the update is still unread")
	}
	if err := Read(root); err != nil || !testkit.Exists(filepath.Join(dir, "admiral.md")) {
		t.Errorf("read twice: %v", err)
	}

	// The user asks for the deleted role, with armada init, and gets it.
	back, err := Run(root, "v2", true)
	if err != nil || !slices.Contains(actions(back), "mutineer written") || testkit.Read(t, role.File(root, "mutineer")) != role.Mark(fresh("mutineer")) {
		t.Errorf("restore: %v, %v", actions(back), err)
	}
	// A file marked with a default from elsewhere that nobody changed is
	// replaced, as its mark is its own hash.
	foreign := older(t, "governor") + "\nFrom another repo.\n"
	testkit.Write(t, role.File(root, "governor"), role.Mark(foreign))
	if r, err := Run(root, "v2", false); err != nil || !slices.Contains(actions(r), "governor replaced") {
		t.Errorf("an unchanged file from elsewhere: %v, %v", actions(r), err)
	}
	// A file without a mark is the user's, whatever it holds.
	testkit.Write(t, role.File(root, "admiral"), "Mine.\n")
	if r, err := Run(root, "v2", false); err != nil || slices.ContainsFunc(r.Entries, func(e Entry) bool { return e.Role == "admiral" }) ||
		testkit.Read(t, role.File(root, "admiral")) != "Mine.\n" {
		t.Errorf("a file without a mark: %v, %v", actions(r), err)
	}
}

func TestANewRoleAndAnOlderBuild(t *testing.T) {
	// A build that comes with a role the repo was never offered writes
	// it, and says so.
	root := had(t)
	rec, _, _ := Load(root)
	delete(rec.Defaults, "governor")
	if err := rec.save(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(role.File(root, "governor")); err != nil {
		t.Fatal(err)
	}
	report, err := Run(root, "v2", false)
	if err != nil || !slices.Contains(actions(report), "governor written") {
		t.Fatalf("a new role: %v, %v", actions(report), err)
	}
	rec, _, _ = Load(root)
	if rec.Unread == nil || !strings.Contains(rec.Unread.Line(), "wrote governor.md") {
		t.Errorf("unread: %+v", rec.Unread)
	}

	// A build whose default the repo has had and left behind is an older
	// build: it leaves the file of the newer one alone.
	fresh, _ := role.Default("admiral")
	newer := fresh + "\nFrom a newer build.\n"
	rec.Defaults["admiral"] = append(rec.Defaults["admiral"], role.Hash(newer))
	if err := rec.save(root); err != nil {
		t.Fatal(err)
	}
	testkit.Write(t, role.File(root, "admiral"), role.Mark(newer))
	if r, err := Run(root, "v1", false); err != nil || len(r.Entries) != 0 || testkit.Read(t, role.File(root, "admiral")) != role.Mark(newer) {
		t.Errorf("an older build: %v, %v", actions(r), err)
	}
}

// A repo with role files and no record gets what it lacks, and a file
// without a mark is the user's, also when it reads as the default does.
func TestNoRecord(t *testing.T) {
	root := t.TempDir()
	fresh, _ := role.Default("admiral")
	const mine = "---\ndescription: Mine.\n---\n\nReview.\n"
	testkit.Write(t, role.File(root, "admiral"), fresh)
	testkit.Write(t, role.File(root, "surveyor"), mine)
	report, err := Run(root, "v2", false)
	want := []string{"governor written", "lookout written", "mutineer written", "scribe written", "shipwright written", "swabbie written", "watch written"}
	if err != nil || !slices.Equal(actions(report), want) || report.SetUp {
		t.Fatalf("report: %v, %v", actions(report), err)
	}
	if testkit.Read(t, role.File(root, "admiral")) != fresh || testkit.Read(t, role.File(root, "surveyor")) != mine {
		t.Error("a file without a mark changed")
	}
	if again, err := Run(root, "v2", false); err != nil || len(again.Entries) != 0 {
		t.Errorf("again: %v, %v", actions(again), err)
	}
}

func TestLayoutAndErrors(t *testing.T) {
	// A folder with a layout from a newer build is not for this one.
	root := t.TempDir()
	if err := Check(root); err != nil {
		t.Errorf("a repo without a folder: %v", err)
	}
	data, _ := json.Marshal(Record{Layout: Layout + 1, Version: "v9"})
	testkit.Write(t, recordFile(root), string(data))
	if err := Check(root); err == nil || !strings.Contains(err.Error(), "newer Armada (v9, layout 3)") {
		t.Errorf("a newer layout: %v", err)
	}
	if _, err := Run(root, "v2", false); err == nil || !strings.Contains(err.Error(), "newer Armada") {
		t.Errorf("an update of a newer layout: %v", err)
	}
	// A record that does not read is said, by every one of them.
	testkit.Write(t, recordFile(root), "{")
	if err := Check(root); err == nil || !strings.Contains(err.Error(), "armada.json") {
		t.Errorf("a broken record: %v", err)
	}
	if _, err := Run(root, "v2", false); err == nil {
		t.Error("an update with a broken record: no error")
	}
	if err := Read(root); err == nil {
		t.Error("reading with a broken record: no error")
	}
	// A record without the defaults' list reads as one with none.
	testkit.Write(t, recordFile(root), `{"layout":2}`)
	if rec, has, err := Load(root); err != nil || !has || rec.Defaults == nil {
		t.Errorf("a short record: %+v, %v", rec, err)
	}
	// Where the folder cannot be made, that is the error.
	blocked := t.TempDir()
	testkit.Write(t, filepath.Join(blocked, ".armada"), "")
	if _, err := Run(blocked, "v2", false); err == nil {
		t.Error("a folder that is a file: no error")
	}
}

func TestLine(t *testing.T) {
	for _, c := range []struct {
		entries []Entry
		want    string
	}{
		{nil, ""},
		{[]Entry{{Role: "admiral", Action: Replaced}}, "This build of Armada replaced admiral.md with its new default."},
		{
			[]Entry{{Role: "admiral", Action: Replaced}, {Role: "governor", Action: Written}, {Role: "surveyor", Action: Replaced}, {Role: "x", Action: Merged}, {Role: "y", Action: Merged}},
			"This build of Armada wrote governor.md, replaced admiral.md and surveyor.md with their new defaults and merged new defaults into x.md and y.md.",
		},
		{
			[]Entry{{Role: "a", Action: Conflict}, {Role: "b", Action: Conflict}, {Role: "c", Action: Unknown}},
			"a.md and b.md have new defaults that do not merge with your changes. c.md is marked with a default this repo has no copy of.",
		},
		{
			[]Entry{{Role: "b", Action: Unknown}, {Role: "c", Action: Unknown}},
			"b.md and c.md are marked with defaults this repo has no copy of.",
		},
	} {
		if got := (Report{Entries: c.entries}).Line(); got != c.want {
			t.Errorf("%+v:\n got %s\nwant %s", c.entries, got, c.want)
		}
		// The moves open the line, whatever comes after them.
		moved := Report{Moves: []string{"One moved.", "Two moved."}, Entries: c.entries}
		if got, want := moved.Line(), strings.TrimSpace("One moved. Two moved. "+c.want); got != want {
			t.Errorf("with moves:\n got %s\nwant %s", got, want)
		}
	}
}

func TestRecordFormat(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(folder.Internal(root), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		rec  Record
		want string
	}{
		{Record{}, "{\n  \"layout\": 0\n}\n"},
		{Record{Defaults: map[string][]string{}, Unread: &Report{}}, "{\n  \"layout\": 0,\n  \"unread\": {}\n}\n"},
		{
			Record{
				Layout: 2, Version: "v<2>", Defaults: map[string][]string{"c": nil, "b": {"2", "3"}, "a": {"1"}},
				Unread: &Report{ID: "x", Moves: []string{"Moved."}, Entries: []Entry{{Role: "a", Action: Written}}, SetUp: true},
			},
			`{
  "layout": 2,
  "version": "v<2>",
  "defaults": {
    "a": [
      "1"
    ],
    "b": [
      "2",
      "3"
    ],
    "c": []
  },
  "unread": {
    "id": "x",
    "moves": [
      "Moved."
    ],
    "entries": [
      {
        "role": "a",
        "action": "written"
      }
    ]
  }
}
`,
		},
	} {
		if err := c.rec.save(root); err != nil {
			t.Fatal(err)
		}
		if got := testkit.Read(t, recordFile(root)); got != c.want {
			t.Errorf("armada.json: %s, want %s", got, c.want)
		}
	}

	// A record from a build before encoding/json/v2, with its nulls
	// and escapes.
	testkit.Write(t, recordFile(root), `{"layout": 2, "version": "v\u003c1\u003e\u0026", "defaults": {"a": null}, "unread": {"id": "x", "entries": null}}`)
	rec, has, err := Load(root)
	if err != nil || !has || rec.Version != "v<1>&" || len(rec.Defaults["a"]) != 0 || rec.Unread == nil || rec.Unread.ID != "x" {
		t.Errorf("an older record: %+v, %v, %v", rec, has, err)
	}
	testkit.Write(t, recordFile(root), `{"layout": 2, "defaults": null, "unread": null}`)
	if rec, _, err := Load(root); err != nil || rec.Defaults == nil || rec.Unread != nil {
		t.Errorf("a record of nulls: %+v, %v", rec, err)
	}
}

// The build that brought the "enabled" line to the roles of a voyage reaches
// a repo set up by the build before, by the usual update.
func TestEnabledLine(t *testing.T) {
	root := t.TempDir()
	rec := Record{Layout: Layout, Version: "v1", Defaults: map[string][]string{}}
	before := map[string]string{}
	for _, name := range role.Defaults() {
		fresh, _ := role.Default(name)
		old := strings.Replace(strings.Replace(fresh, "enabled: true\n", "", 1), "enabled: false\n", "", 1)
		before[name] = old
		testkit.Write(t, role.File(root, name), role.Mark(old))
		testkit.Write(t, Original(root, role.Hash(old)), old)
		rec.Defaults[name] = []string{role.Hash(old)}
	}
	if err := rec.save(root); err != nil {
		t.Fatal(err)
	}
	// The user has their own model for the shipwright, on the line two above
	// the new one, and their own tools for the surveyor, on the line beside
	// it.
	shipwright := strings.Replace(role.Mark(before["shipwright"]), "# model: opus", "model: haiku", 1)
	testkit.Write(t, role.File(root, "shipwright"), shipwright)
	surveyor := strings.Replace(role.Mark(before["surveyor"]), "tools: Read, Bash, Grep, Glob", "tools: Read, Grep", 1)
	testkit.Write(t, role.File(root, "surveyor"), surveyor)

	report, err := Run(root, "v2", false)
	if err != nil {
		t.Fatal(err)
	}
	got := actions(report)
	for _, want := range []string{"lookout replaced", "mutineer replaced", "scribe replaced", "swabbie replaced", "watch replaced", "shipwright merged", "surveyor conflict"} {
		if !slices.Contains(got, want) {
			t.Errorf("want %q in %v", want, got)
		}
	}
	// Each file that was replaced or merged says it is on, and keeps what
	// the user changed. The one in conflict is left as it is, and is on as
	// a file without the line is.
	for _, name := range []string{"lookout", "shipwright"} {
		r, err := role.Find(root, name)
		if err != nil || r.Off || !strings.Contains(testkit.Read(t, role.File(root, name)), "\nenabled: true\n") {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
	if r, _ := role.Find(root, "shipwright"); r.Model != "haiku" {
		t.Errorf("the shipwright lost its model: %q", r.Model)
	}
	if text := testkit.Read(t, role.File(root, "surveyor")); text != surveyor {
		t.Errorf("the surveyor in conflict was written: %q", text)
	}
	if r, err := role.FindEnabled(root, "surveyor"); err != nil || r.Off {
		t.Errorf("the surveyor in conflict: %+v, %v", r, err)
	}
}

// A folder of the first layout with an old role file is moved and updated in one
// pass, with one report. The move stays in the news when a later update
// replaces what was said of the role files, until the user has read it.
func TestOneReport(t *testing.T) {
	root := first(t)
	old := older(t, "governor")
	testkit.Write(t, role.File(root, "governor"), role.Mark(old))
	report, err := Run(root, "v2", false)
	if err != nil || !slices.Equal(report.Moves, []string{intoInternalSaid}) || !slices.Contains(actions(report), "governor replaced") {
		t.Fatalf("the pass: %+v, %v", report, err)
	}
	rec, _, err := Load(root)
	if err != nil || rec.Version != "v2" || rec.Unread == nil || rec.Unread.ID != report.ID || !slices.Equal(rec.Unread.Moves, report.Moves) || !slices.Contains(actions(*rec.Unread), "governor replaced") {
		t.Fatalf("the record: %+v, %v", rec, err)
	}

	// The next update names its own files and folder, and the same move.
	testkit.Write(t, role.File(root, "governor"), role.Mark(old+"\nAnother.\n"))
	testkit.Write(t, role.File(root, "watch"), "Mine.\n")
	later, err := Run(root, "v3", false)
	if err != nil || len(later.Moves) > 0 || !slices.Equal(actions(later), []string{"governor replaced"}) || later.ID == report.ID {
		t.Fatalf("a later update: %+v, %v", later, err)
	}
	rec, _, _ = Load(root)
	if rec.Unread == nil || rec.Unread.ID != later.ID || !slices.Equal(actions(*rec.Unread), actions(later)) ||
		rec.Unread.Line() != intoInternalSaid+" This build of Armada replaced governor.md with its new default." {
		t.Errorf("its news: %+v", rec.Unread)
	}
	if err := Read(root); err != nil {
		t.Fatal(err)
	}
	if rec, _, _ := Load(root); rec.Unread != nil {
		t.Errorf("read, there is still news: %+v", rec.Unread)
	}
}

// An update that fails at one role saves what it did before that, for the news,
// and leaves the rest to the next.
func TestAnUpdateThatFailsPartway(t *testing.T) {
	// The admiral's file is replaced. The governor's cannot be written, in a way
	// of the test's. The lookout's and those after it have a new default too.
	partway := func(t *testing.T, root string, blocked string) Record {
		t.Helper()
		// More than ten updates and a default that nothing follows, which stay.
		for i := range 12 {
			testkit.Write(t, filepath.Join(Before(root, fmt.Sprintf("2601%02d-120000", i+1)), "x.md"), "")
		}
		testkit.Write(t, Original(root, "0123456789ab"), "unused")
		report, err := Run(root, "v2", false)
		if err == nil || !strings.Contains(err.Error(), blocked) || !slices.Equal(actions(report), []string{"admiral replaced"}) {
			t.Fatalf("the update: %v, %v", actions(report), err)
		}
		rec, _, err := Load(root)
		if err != nil || rec.Version != "v2" || rec.Unread == nil || rec.Unread.ID == "" || rec.Unread.ID != report.ID || !slices.Equal(actions(*rec.Unread), actions(report)) {
			t.Fatalf("the record: %+v, %v", rec, err)
		}
		if got := testkit.Read(t, filepath.Join(Before(root, report.ID), "admiral.md")); got != role.Mark(older(t, "admiral")) {
			t.Errorf("the admiral's file as it was: %.80s", got)
		}
		if ids, _ := os.ReadDir(updatesDir(root)); len(ids) != 13 || !testkit.Exists(Original(root, "0123456789ab")) {
			t.Errorf("the cleanup ran: %d updates", len(ids))
		}
		// Only what was done is on record as offered.
		fresh := func(name string) string { text, _ := role.Default(name); return role.Hash(text) }
		if !slices.Contains(rec.Defaults["admiral"], fresh("admiral")) || slices.Contains(rec.Defaults["governor"], fresh("governor")) || slices.Contains(rec.Defaults["lookout"], fresh("lookout")) {
			t.Errorf("offered: %v", rec.Defaults)
		}
		return rec
	}

	t.Run("at a file that cannot be read", func(t *testing.T) {
		root := had(t)
		file := role.File(root, "governor")
		if err := os.Chmod(file, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(file, 0o644) })
		rec := partway(t, root, file)
		// While the cause stays, the news does.
		if report, err := Run(root, "v2", false); err == nil || len(report.Entries) > 0 {
			t.Errorf("again: %v, %v", actions(report), err)
		}
		if again, _, err := Load(root); err != nil || again.Unread == nil || again.Unread.ID != rec.Unread.ID {
			t.Errorf("the news after it: %+v, %v", again.Unread, err)
		}
		// Without it the next does the rest.
		if err := os.Chmod(file, 0o644); err != nil {
			t.Fatal(err)
		}
		report, err := Run(root, "v2", false)
		if got := actions(report); err != nil || slices.Contains(got, "admiral replaced") || !slices.Contains(got, "governor replaced") || !slices.Contains(got, "watch replaced") {
			t.Errorf("the next: %v, %v", got, err)
		}
	})

	// A role new to the repo that could not be written is not taken for one that
	// the user deleted.
	t.Run("at a new role", func(t *testing.T) {
		root := had(t)
		rec, _, err := Load(root)
		if err != nil {
			t.Fatal(err)
		}
		delete(rec.Defaults, "governor")
		if err := rec.save(root); err != nil {
			t.Fatal(err)
		}
		// A link to nowhere reads as no file, and cannot be written through.
		file := role.File(root, "governor")
		if err := errors.Join(os.Remove(file), os.Symlink(filepath.Join(root, "none", "x"), file)); err != nil {
			t.Fatal(err)
		}
		partway(t, root, file)
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if report, err := Run(root, "v2", false); err != nil || !slices.Contains(actions(report), "governor written") {
			t.Errorf("the next: %v, %v", actions(report), err)
		}
	})

	// One that fails before it did anything leaves no record.
	t.Run("at the first", func(t *testing.T) {
		root := t.TempDir()
		testkit.Write(t, filepath.Join(role.File(root, "admiral"), "x"), "in the way")
		if _, err := Run(root, "v2", false); err == nil || testkit.Exists(recordFile(root)) {
			t.Errorf("a record of nothing: %v", err)
		}
	})
}

// An update that fails again and again to write a role file leaves no copies of
// it, which would take the places of the real updates in the cleanup.
func TestFailedWritesLeaveNoUpdates(t *testing.T) {
	root := had(t)
	var ids []string
	for i := range keptUpdates {
		ids = append(ids, fmt.Sprintf("2601%02d-120000", i+1))
		testkit.Write(t, filepath.Join(Before(root, ids[i]), "x.md"), "")
	}
	there := func() []string {
		t.Helper()
		entries, err := os.ReadDir(updatesDir(root))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names
	}
	// The files can be read, and nothing can be written beside them.
	if err := os.Chmod(role.Dir(root), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(role.Dir(root), 0o755) })
	roles := tree(t, role.Dir(root))
	for range keptUpdates + 1 {
		if report, err := Run(root, "v2", false); err == nil || len(report.Entries) > 0 || report.ID != "" {
			t.Fatalf("the update: %+v, %v", report, err)
		}
	}
	if got := there(); !slices.Equal(got, ids) || !maps.Equal(tree(t, role.Dir(root)), roles) {
		t.Errorf("after the failures: %v", got)
	}
	// The one that works is the newest of ten, and the nine before it stay.
	if err := os.Chmod(role.Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	report, err := Run(root, "v2", false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := there(), append(slices.Clone(ids[1:]), report.ID); !slices.Equal(got, want) {
		t.Errorf("after one that works: %v, want %v", got, want)
	}
}

// A copy that was made before the failure, of another role, stays.
func TestAFailedWriteKeepsTheOtherCopies(t *testing.T) {
	root := had(t)
	// A folder in the way of the new file fails the governor's write alone.
	testkit.Write(t, filepath.Join(role.File(root, "governor")+".tmp", "x"), "")
	report, err := Run(root, "v2", false)
	if err == nil || !slices.Equal(actions(report), []string{"admiral replaced"}) {
		t.Fatalf("the update: %v, %v", actions(report), err)
	}
	if files, err := os.ReadDir(Before(root, report.ID)); err != nil || len(files) != 1 || files[0].Name() != "admiral.md" {
		t.Errorf("before/: %v, %v", files, err)
	}
	if got := testkit.Read(t, role.File(root, "governor")); got != role.Mark(older(t, "governor")) {
		t.Errorf("the governor's file changed: %.80s", got)
	}
}

// A role file keeps the mode it had, also one that is read-only, which is updated
// as any other: what keeps an update off a file is taking its mark out.
func TestAnUpdateKeepsTheMode(t *testing.T) {
	root := had(t)
	modes := map[string]os.FileMode{"admiral": 0o444, "governor": 0o600}
	for name, mode := range modes {
		if err := os.Chmod(role.File(root, name), mode); err != nil {
			t.Fatal(err)
		}
	}
	report, err := Run(root, "v2", false)
	if err != nil {
		t.Fatal(err)
	}
	for name, mode := range modes {
		info, err := os.Stat(role.File(root, name))
		if err != nil || info.Mode().Perm() != mode || !slices.Contains(actions(report), name+" replaced") {
			t.Errorf("%s: mode %v, %v, %v", name, info.Mode(), err, actions(report))
		}
	}
}

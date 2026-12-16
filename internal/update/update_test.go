package update

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
	report, err := Run(root, "v2", false)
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
	if _, err := os.Stat(filepath.Join(filepath.Join(root, folder.Name), "updates")); err == nil {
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
	// The admiral's file is as the earlier build wrote it. The reviewer's
	// has a line of the user's at its end, away from what the default
	// changed. The implementor's has the user's own description, which
	// the default changed too. The challenger's the user deleted.
	reviewer := role.Mark(older(t, "reviewer"))
	testkit.Write(t, role.File(root, "reviewer"), reviewer+"\nAlso read the changelog.\n")
	implementor := strings.Replace(role.Mark(older(t, "implementor")), "description: An earlier wording. ", "description: Mine. ", 1)
	testkit.Write(t, role.File(root, "implementor"), implementor)
	if err := os.Remove(role.File(root, "challenger")); err != nil {
		t.Fatal(err)
	}
	// The governor's came from another repo: it is marked with a default
	// this repo has no copy of, and has changes.
	testkit.Write(t, role.File(root, "governor"), strings.Replace(role.Mark(fresh("governor")+"\nA line.\n"), "\nA line.\n", "\nAnother line.\n", 1))

	report, err := Run(root, "v2", false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"admiral replaced", "governor unknown", "implementor conflict", "reviewer merged"}
	if got := actions(report); !slices.Equal(got, want) || report.ID == "" || report.SetUp {
		t.Fatalf("report: %v, id %q", got, report.ID)
	}
	// A file nobody changed is the new default, marked as such.
	if got := testkit.Read(t, role.File(root, "admiral")); got != role.Mark(fresh("admiral")) {
		t.Errorf("the replaced file: %s", got[:200])
	}
	// A changed file keeps the user's line, has the new default's
	// description, and follows the new default from now on.
	merged := testkit.Read(t, role.File(root, "reviewer"))
	rest, mark := role.Unmark(merged)
	if rest != fresh("reviewer")+"\nAlso read the changelog.\n" || mark != role.Hash(fresh("reviewer")) {
		t.Errorf("the merged file: mark %q\n%s", mark, merged[:300])
	}
	// A file that does not merge, one from elsewhere and one the user
	// deleted are as they were.
	if testkit.Read(t, role.File(root, "implementor")) != implementor {
		t.Error("the file in conflict changed")
	}
	if _, err := os.Stat(role.File(root, "challenger")); err == nil {
		t.Error("a deleted role came back")
	}
	// The files as they were are kept with the report, and the report
	// says where everything is.
	dir := Folder(root, report.ID)
	if testkit.Read(t, filepath.Join(dir, "before", "admiral.md")) != role.Mark(older(t, "admiral")) ||
		testkit.Read(t, filepath.Join(dir, "before", "reviewer.md")) != reviewer+"\nAlso read the changelog.\n" {
		t.Error("the files as they were")
	}
	if _, err := os.Stat(filepath.Join(dir, "before", "implementor.md")); err == nil {
		t.Error("a file that did not change was kept as it was")
	}
	text := testkit.Read(t, filepath.Join(dir, "report.md"))
	for _, part := range []string{
		"# Armada update " + report.ID + "\n\nBuild: v2\n\nThis build of Armada replaced admiral.md with its new default and merged a new default into reviewer.md.",
		"## admiral.md: replaced\n",
		"- The file: .armada/roles/admiral.md\n- As it was: .armada/updates/" + report.ID + "/before/admiral.md\n- The default it started from: .armada/defaults/" + role.Hash(older(t, "admiral")) + ".md\n- The build's default: .armada/defaults/" + role.Hash(fresh("admiral")) + ".md\n",
		"## implementor.md: conflict\n",
		"## governor.md: unknown\n",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("the report lacks %q:\n%s", part, text)
		}
	}
	// What was done waits to be read. What waits for the user does not:
	// it is found again at every run.
	rec, _, err := Load(root)
	if err != nil || rec.Unread == nil || rec.Unread.ID != report.ID || rec.Version != "v2" ||
		!slices.Equal(actions(*rec.Unread), []string{"admiral replaced", "reviewer merged"}) {
		t.Errorf("record: %+v, %v", rec, err)
	}
	if got := actions(Report{Entries: report.Waiting()}); !slices.Equal(got, []string{"governor unknown", "implementor conflict"}) {
		t.Errorf("waiting: %v", got)
	}
	again, err := Run(root, "v2", false)
	if err != nil || again.ID != "" || !slices.Equal(actions(again), []string{"governor unknown", "implementor conflict"}) {
		t.Errorf("again: %+v, %v", again, err)
	}
	if rec, _, _ := Load(root); rec.Unread == nil || rec.Unread.ID != report.ID {
		t.Error("a run with nothing new took the unread update away")
	}
	// Read, it is gone from the record, and the report stays on disk.
	if err := Read(root); err != nil {
		t.Fatal(err)
	}
	if rec, _, _ := Load(root); rec.Unread != nil {
		t.Error("the update is still unread")
	}
	if err := Read(root); err != nil || testkit.Read(t, filepath.Join(dir, "report.md")) != text {
		t.Errorf("read twice: %v", err)
	}

	// The user asks for the deleted role, with armada init, and gets it.
	back, err := Run(root, "v2", true)
	if err != nil || !slices.Contains(actions(back), "challenger written") || testkit.Read(t, role.File(root, "challenger")) != role.Mark(fresh("challenger")) {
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
	if rec.Unread == nil || !strings.Contains(Line(rec.Unread.Entries), "wrote governor.md") {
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

func TestAdoption(t *testing.T) {
	// A repo from before the marks has no record. A file that is the
	// default gets its mark, one that is missing is written, and one that
	// differs is left alone and said once: nobody can tell an older
	// default from the user's changes.
	root := t.TempDir()
	for _, name := range []string{"admiral", "challenger", "implementor"} {
		fresh, _ := role.Default(name)
		testkit.Write(t, role.File(root, name), fresh)
	}
	testkit.Write(t, role.File(root, "reviewer"), "---\ndescription: Mine.\n---\n\nReview.\n")
	report, err := Run(root, "v2", false)
	want := []string{"admiral marked", "challenger marked", "governor written", "implementor marked", "reviewer unmarked"}
	if err != nil || !slices.Equal(actions(report), want) || report.SetUp {
		t.Fatalf("adoption: %v, %v", actions(report), err)
	}
	fresh, _ := role.Default("admiral")
	if testkit.Read(t, role.File(root, "admiral")) != role.Mark(fresh) || testkit.Read(t, role.File(root, "reviewer")) != "---\ndescription: Mine.\n---\n\nReview.\n" {
		t.Error("the files after adoption")
	}
	rec, _, _ := Load(root)
	if rec.Unread == nil || !strings.HasSuffix(Line(rec.Unread.Entries), "reviewer.md is not the default and has no mark, so updates leave it alone.") {
		t.Errorf("unread: %+v", rec.Unread)
	}
	// From then on the file without a mark is the user's, and no news.
	if again, err := Run(root, "v2", false); err != nil || len(again.Entries) != 0 {
		t.Errorf("again: %v, %v", actions(again), err)
	}

	// A repo whose files are all the defaults is marked, and that alone
	// is nothing to go through with anyone.
	plain := t.TempDir()
	for _, name := range role.Defaults() {
		fresh, _ := role.Default(name)
		testkit.Write(t, role.File(plain, name), fresh)
	}
	report, err = Run(plain, "v2", false)
	if err != nil || len(report.Entries) != len(role.Defaults()) || report.Talk() || report.ID == "" {
		t.Fatalf("marks only: %v, %v", actions(report), err)
	}
	if rec, _, _ := Load(plain); rec.Unread != nil {
		t.Error("marks alone wait to be read")
	}
	if got := Line(report.Entries); got != "This build of Armada marked admiral.md, challenger.md, governor.md, implementor.md and reviewer.md as defaults." {
		t.Errorf("line: %s", got)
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
	if err := Check(root); err == nil || !strings.Contains(err.Error(), "newer Armada (v9, layout 2)") {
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
	testkit.Write(t, recordFile(root), `{"layout":1}`)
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
			[]Entry{{Role: "admiral", Action: Replaced}, {Role: "governor", Action: Written}, {Role: "reviewer", Action: Replaced}, {Role: "x", Action: Merged}, {Role: "y", Action: Merged}},
			"This build of Armada wrote governor.md, replaced admiral.md and reviewer.md with their new defaults and merged new defaults into x.md and y.md.",
		},
		{
			[]Entry{{Role: "a", Action: Conflict}, {Role: "b", Action: Conflict}, {Role: "c", Action: Unknown}},
			"a.md and b.md have new defaults that do not merge with your changes. c.md is marked with a default this repo has no copy of.",
		},
		{
			[]Entry{{Role: "a", Action: Marked}, {Role: "b", Action: Unknown}, {Role: "c", Action: Unknown}, {Role: "d", Action: Unmarked}, {Role: "e", Action: Unmarked}},
			"This build of Armada marked a.md as a default. b.md and c.md are marked with defaults this repo has no copy of. d.md and e.md are not the defaults and have no mark, so updates leave them alone.",
		},
	} {
		if got := Line(c.entries); got != c.want {
			t.Errorf("%+v:\n got %s\nwant %s", c.entries, got, c.want)
		}
	}
}

// Two updates in the same second have a folder each.
func TestNewID(t *testing.T) {
	root, now := t.TempDir(), time.Now()
	first := newID(root, now)
	if err := os.MkdirAll(Folder(root, first), 0o755); err != nil {
		t.Fatal(err)
	}
	if second := newID(root, now); second != first+"a" {
		t.Errorf("got %q after %q", second, first)
	}
}

func TestRecordFormat(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, folder.Name), 0o755); err != nil {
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
				Layout: 1, Version: "v<2>", Defaults: map[string][]string{"c": nil, "b": {"2", "3"}, "a": {"1"}},
				Unread: &Report{ID: "x", Entries: []Entry{{Role: "a", Action: Written}}, SetUp: true},
			},
			`{
  "layout": 1,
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
	testkit.Write(t, recordFile(root), `{"layout": 1, "version": "v\u003c1\u003e\u0026", "defaults": {"a": null}, "unread": {"id": "x", "entries": null}}`)
	rec, has, err := Load(root)
	if err != nil || !has || rec.Version != "v<1>&" || len(rec.Defaults["a"]) != 0 || rec.Unread == nil || rec.Unread.ID != "x" {
		t.Errorf("an older record: %+v, %v, %v", rec, has, err)
	}
	testkit.Write(t, recordFile(root), `{"layout": 1, "defaults": null, "unread": null}`)
	if rec, _, err := Load(root); err != nil || rec.Defaults == nil || rec.Unread != nil {
		t.Errorf("a record of nulls: %+v, %v", rec, err)
	}
}

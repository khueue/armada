package update

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/testkit"
)

// intoInternalSaid is what the step from layout 1 to 2 says in the news.
const intoInternalSaid = "This build of Armada moved its own files into .armada/internal/."

// first makes a folder of the first layout, with one thing that Armada did
// not make, and returns the repo's root.
func first(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for file, text := range map[string]string{
		"armada.json":                 `{"layout": 1, "version": "v1", "defaults": {"admiral": ["aaa"]}, "unread": {"id": "x"}}`,
		"governor.json":               `{"sessionId": "g"}`,
		"locks/governor":              "",
		"defaults/aaa.md":             "a default",
		"updates/x/before/admiral.md": "as it was",
		"roles/admiral.md":            "a role",
		"voyages/one/voyage.json":     "{}",
		"promenade/notes.md":          "the user's",
	} {
		testkit.Write(t, filepath.Join(root, folder.Name, file), text)
	}
	return root
}

// inInternal fails unless the folder is as first's is in layout 2.
func inInternal(t *testing.T, root string) {
	t.Helper()
	top := filepath.Join(root, folder.Name)
	for file, want := range map[string]string{
		".gitignore":                           "*\n",
		"internal/governor.json":               `{"sessionId": "g"}`,
		"internal/defaults/roles/aaa.md":       "a default",
		"internal/updates/x/before/admiral.md": "as it was",
		"roles/admiral.md":                     "a role",
		"voyages/one/voyage.json":              "{}",
		"promenade/notes.md":                   "the user's",
	} {
		if got := testkit.Read(t, filepath.Join(top, file)); got != want {
			t.Errorf("%s: %q", file, got)
		}
	}
	for _, gone := range []string{"armada.json", "governor.json", "locks", "defaults", "updates"} {
		if testkit.Exists(filepath.Join(top, gone)) {
			t.Errorf("%s is still at the top", gone)
		}
	}
	rec, has, err := Load(root)
	if err != nil || !has || rec.Layout != Layout || rec.Version != "v1" || len(rec.Defaults["admiral"]) != 1 || rec.Unread == nil || rec.Unread.ID != "x" || !slices.Equal(rec.Unread.Moves, []string{intoInternalSaid}) {
		t.Errorf("the record: %+v, %v, %v", rec, has, err)
	}
	if err := Check(root); err != nil {
		t.Error(err)
	}
}

func TestIntoInternal(t *testing.T) {
	root := first(t)
	// Until it is moved, the folder is refused.
	if err := Check(root); err == nil || !strings.Contains(err.Error(), "older layout") {
		t.Errorf("the first layout: %v", err)
	}
	if _, _, err := Load(root); err == nil || !strings.Contains(err.Error(), "older layout") {
		t.Errorf("the first layout's record: %v", err)
	}
	if moves, err := climb(root, steps); err != nil || !slices.Equal(moves, []string{intoInternalSaid}) {
		t.Fatalf("climb: %v, %v", moves, err)
	}
	inInternal(t, root)
	if moves, err := climb(root, steps); err != nil || len(moves) > 0 {
		t.Errorf("again: %v, %v", moves, err)
	}
	// The step itself can be done twice too.
	if err := intoInternal(filepath.Join(root, folder.Name), intoInternalSaid); err != nil {
		t.Errorf("the step again: %v", err)
	}
	inInternal(t, root)

	// A record that does not read is said, and nothing of it is written over.
	broken := first(t)
	record := filepath.Join(broken, folder.Name, "armada.json")
	testkit.Write(t, record, "{")
	if _, err := climb(broken, steps); err == nil || !strings.Contains(err.Error(), record) {
		t.Errorf("a broken record: %v", err)
	}
	if err := raise(record, 2, "x"); err == nil || testkit.Read(t, record) != "{" {
		t.Errorf("raising a broken record: %v", err)
	}
}

// What the step does not know in the record stays in it, whatever its type.
func TestAStepLeavesTheRestOfTheRecord(t *testing.T) {
	root := first(t)
	testkit.Write(t, filepath.Join(root, folder.Name, "armada.json"), `{"layout": 1, "version": "v1", "defaults": "none", "later": {"b": [1.50, null], "a": "<"}, "unread": {"id": "x", "entries": 7}}`)
	if moves, err := climb(root, steps); err != nil || len(moves) == 0 {
		t.Fatalf("climb: %v, %v", moves, err)
	}
	var got map[string]jsontext.Value
	if err := json.Unmarshal([]byte(testkit.Read(t, recordFile(root))), &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"layout": "2", "version": `"v1"`, "defaults": `"none"`, "later": `{"b":[1.50,null],"a":"<"}`, "unread": `{"entries":7,"id":"x","moves":["` + intoInternalSaid + `"]}`} {
		value := got[key]
		if err := value.Compact(); err != nil || string(value) != want {
			t.Errorf("%s: %s, %v, want %s", key, value, err, want)
		}
	}
	// The number is enough to know that the folder is this build's. That the
	// rest does not read is said by whoever needs it.
	if err := Check(root); err != nil {
		t.Error(err)
	}
	if _, _, err := Load(root); err == nil {
		t.Error("a record with a field of another type: no error")
	}
}

// A step that was cut short, wherever it was, is finished by the next run.
func TestIntoInternalCutShort(t *testing.T) {
	inside := func(root, file string) string { return filepath.Join(folder.Internal(root), file) }
	top := func(root, file string) string { return filepath.Join(root, folder.Name, file) }
	moves := func(t *testing.T, from, to string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	for name, cut := range map[string]func(t *testing.T, root string){
		"with an empty internal": func(t *testing.T, root string) {
			if err := os.Mkdir(folder.Internal(root), 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"after the defaults": func(t *testing.T, root string) {
			moves(t, top(root, "defaults"), DefaultsDir(root))
		},
		"in the defaults, which an older build then made again": func(t *testing.T, root string) {
			testkit.Write(t, Original(root, "aaa"), "a default")
		},
		"after the locks": func(t *testing.T, root string) {
			moves(t, top(root, "defaults"), DefaultsDir(root))
			moves(t, top(root, "updates"), inside(root, "updates"))
			moves(t, top(root, "governor.json"), inside(root, "governor.json"))
			if err := os.RemoveAll(top(root, "locks")); err != nil {
				t.Fatal(err)
			}
		},
		"before the record moved": func(t *testing.T, root string) {
			if err := raise(top(root, "armada.json"), 2, intoInternalSaid); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := first(t)
			cut(t, root)
			if err := Check(root); err == nil {
				t.Error("a folder that is moved in part is not refused")
			}
			if moves, err := climb(root, steps); err != nil || len(moves) == 0 {
				t.Fatalf("climb: %v, %v", moves, err)
			}
			inInternal(t, root)
		})
	}

	// One that cannot go on says why, and leaves the folder to the next.
	root := first(t)
	testkit.Write(t, folder.Internal(root), "in the way")
	if _, err := climb(root, steps); err == nil {
		t.Error("a file where internal/ goes: no error")
	}
	os.Remove(folder.Internal(root))
	if moves, err := climb(root, steps); err != nil || len(moves) == 0 {
		t.Errorf("once it can: %v, %v", moves, err)
	}
	inInternal(t, root)
}

// The user's own .gitignore stays.
func TestIntoInternalKeepsTheIgnoreFile(t *testing.T) {
	root := first(t)
	file := filepath.Join(root, folder.Name, ".gitignore")
	testkit.Write(t, file, "/voyages/\n")
	if _, err := climb(root, steps); err != nil {
		t.Fatal(err)
	}
	if got := testkit.Read(t, file); got != "/voyages/\n" {
		t.Errorf(".gitignore: %q", got)
	}
}

// The table is the layout: a step for each layout but the newest, in order.
func TestSteps(t *testing.T) {
	for i, s := range steps {
		if s.from != i+1 {
			t.Errorf("step %d starts from layout %d", i, s.from)
		}
	}
	if Layout != 2 {
		t.Errorf("the layout is %d: say so in SPEC.md, and here", Layout)
	}
}

// tree returns what is under a folder: what each file holds, by its path.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[path] = testkit.Read(t, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// No step touches what the agents of a voyage under way hold, or the lock that
// the update holds as it takes them.
func TestStepsLeaveRunningSessionsAlone(t *testing.T) {
	root := first(t)
	top := filepath.Join(root, folder.Name)
	for _, file := range []string{
		"voyages/one/plan.md", "voyages/one/letters/admiral/001-lookout.md", "voyages/one/locks/voyage",
		"voyages/one/locks/agent-admiral", "voyages/one/worktree/.git", "voyages/one/worktree/armada.json", "roles/mine.md",
	} {
		testkit.Write(t, filepath.Join(top, file), "held: "+file)
	}
	unlock, err := takeLock(root)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	lock := filepath.Join(top, "internal", "locks", "update")
	stat := func(file string) os.FileInfo {
		t.Helper()
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		return info
	}
	held := []string{lock, filepath.Join(top, "voyages", "one", "worktree"), filepath.Join(top, "voyages", "one", "locks", "voyage")}
	var was []os.FileInfo
	for _, file := range held {
		was = append(was, stat(file))
	}
	voyages, roles := tree(t, filepath.Join(top, "voyages")), tree(t, filepath.Join(top, "roles"))

	if moves, err := climb(root, steps); err != nil || len(moves) == 0 {
		t.Fatalf("climb: %v, %v", moves, err)
	}
	if !maps.Equal(tree(t, filepath.Join(top, "voyages")), voyages) || !maps.Equal(tree(t, filepath.Join(top, "roles")), roles) {
		t.Error("a step changed voyages/ or roles/")
	}
	for i, file := range held {
		if !os.SameFile(was[i], stat(file)) {
			t.Errorf("%s is another file than before", file)
		}
	}
}

// The frame, with steps of the test's own.
func TestClimb(t *testing.T) {
	var taken []int
	var fails error // what the step from layout 2 ends on
	raises := func(from int) step {
		return step{from: from, said: fmt.Sprintf("Left %d.", from), take: func(top, said string) error {
			taken = append(taken, from)
			if from == 2 && fails != nil {
				return fails
			}
			return raise(filepath.Join(top, "internal", "armada.json"), from+1, said)
		}}
	}
	table := []step{raises(1), raises(2), raises(3)}
	// at makes a folder with the layout, and with a record that this build's
	// type does not read.
	at := func(layout int) string {
		root := t.TempDir()
		testkit.Write(t, recordFile(root), fmt.Sprintf(`{"layout": %d, "version": "v1", "defaults": 7}`, layout))
		taken = nil
		return root
	}
	ends := func(root string, layout int, steps ...int) {
		t.Helper()
		if h, err := headOf(root); err != nil || h.Layout != layout || !slices.Equal(taken, steps) {
			t.Errorf("layout %d after the steps %v, %v, want %d after %v", h.Layout, taken, err, layout, steps)
		}
	}

	// In order from the first, from the middle, and not at all from the end.
	for from, want := range map[int][]int{1: {1, 2, 3}, 3: {3}, 4: nil} {
		root := at(from)
		moves, err := climb(root, table)
		if err != nil || len(moves) != len(want) {
			t.Errorf("from %d: %v, %v", from, moves, err)
		}
		ends(root, 4, want...)
		// What each said is in the news, in order.
		var rec struct {
			Unread struct{ Moves []string }
		}
		if err := json.Unmarshal([]byte(testkit.Read(t, recordFile(root))), &rec, json.MatchCaseInsensitiveNames(true)); err != nil || !slices.Equal(rec.Unread.Moves, moves) {
			t.Errorf("the news from %d: %v, %v, want %v", from, rec.Unread.Moves, err, moves)
		}
	}

	// Cut short between two steps, it goes on from the last that finished.
	root := at(1)
	fails = errors.New("disk full")
	if moves, err := climb(root, table); len(moves) == 0 || !errors.Is(err, fails) || !strings.Contains(err.Error(), "from layout 2") {
		t.Errorf("a step that fails: %v, %v", moves, err)
	}
	ends(root, 2, 1, 2)
	fails, taken = nil, nil
	if moves, err := climb(root, table); err != nil || len(moves) == 0 {
		t.Errorf("after it: %v, %v", moves, err)
	}
	ends(root, 4, 2, 3)

	// A step that does not raise the number, or raises it by more than one, is
	// an error, and so is a number that no step starts from.
	for name, take := range map[string]func(top, said string) error{
		"stays": func(string, string) error { return nil },
		"skips": func(top, said string) error { return raise(filepath.Join(top, "internal", "armada.json"), 3, said) },
		"breaks": func(top, _ string) error {
			return os.WriteFile(filepath.Join(top, "internal", "armada.json"), []byte("{"), 0o644)
		},
	} {
		if moves, err := climb(at(1), []step{{from: 1, take: take}, raises(2)}); err == nil || len(moves) > 0 || len(taken) > 0 {
			t.Errorf("a step that %s: %v, %v, then %v", name, moves, err, taken)
		}
	}
	if _, err := climb(at(0), table); err == nil || !strings.Contains(err.Error(), "layout 0") {
		t.Errorf("layout 0: %v", err)
	}
}

// A record whose news a step cannot add to is said, and left as it is.
func TestRaiseWithNewsThatDoesNotRead(t *testing.T) {
	record := filepath.Join(t.TempDir(), "armada.json")
	for _, text := range []string{`{"layout": 1, "unread": 7}`, `{"layout": 1, "unread": {"moves": 7}}`} {
		testkit.Write(t, record, text)
		if err := raise(record, 2, "x"); err == nil || testkit.Read(t, record) != text {
			t.Errorf("%s: %v", text, err)
		}
	}
	testkit.Write(t, record, `{"layout": 1, "unread": null}`)
	if err := raise(record, 2, "x"); err != nil || !strings.Contains(testkit.Read(t, record), `"x"`) {
		t.Errorf("no news: %v", err)
	}
}

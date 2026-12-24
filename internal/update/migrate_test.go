package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/testkit"
)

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

// migrated fails unless the folder is as first's is in this build's layout.
func migrated(t *testing.T, root string) {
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
	if err != nil || !has || rec.Layout != Layout || rec.Version != "v1" || len(rec.Defaults["admiral"]) != 1 || rec.Unread == nil || rec.Unread.ID != "x" {
		t.Errorf("the record: %+v, %v, %v", rec, has, err)
	}
	if err := Check(root); err != nil {
		t.Error(err)
	}
}

func TestMigrate(t *testing.T) {
	root := first(t)
	// Until it is moved, the folder is refused, and an update leaves it be.
	if err := Check(root); err == nil || !strings.Contains(err.Error(), "older layout") {
		t.Errorf("the first layout: %v", err)
	}
	if _, err := Run(root, "v2", false); err == nil || testkit.Exists(recordFile(root)) || testkit.Exists(DefaultsDir(root)) {
		t.Errorf("an update of the first layout: %v", err)
	}
	if moved, err := Migrate(root); err != nil || !moved {
		t.Fatalf("migrate: %v, %v", moved, err)
	}
	migrated(t, root)
	if moved, err := Migrate(root); err != nil || moved {
		t.Errorf("again: %v, %v", moved, err)
	}
	migrated(t, root)

	// A repo without a folder gets none.
	empty := t.TempDir()
	if moved, err := Migrate(empty); err != nil || moved || testkit.Exists(filepath.Join(empty, folder.Name)) {
		t.Errorf("without a folder: %v, %v", moved, err)
	}
	// A newer folder is refused, and a record that does not read is said.
	testkit.Write(t, recordFile(root), `{"layout": 9}`)
	if _, err := Migrate(root); err == nil || !strings.Contains(err.Error(), "newer Armada") {
		t.Errorf("a newer layout: %v", err)
	}
	broken := first(t)
	testkit.Write(t, firstRecordFile(broken), "{")
	if _, err := Migrate(broken); err == nil || !strings.Contains(err.Error(), firstRecordFile(broken)) {
		t.Errorf("a broken record: %v", err)
	}
}

// A migration that was cut short, wherever it was, is finished by the next.
func TestMigrateCutShort(t *testing.T) {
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
			testkit.Write(t, top(root, "armada.json"), strings.Replace(testkit.Read(t, top(root, "armada.json")), `"layout": 1`, `"layout": 2`, 1))
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := first(t)
			cut(t, root)
			if err := Check(root); err == nil {
				t.Error("a folder that is moved in part is not refused")
			}
			if moved, err := Migrate(root); err != nil || !moved {
				t.Fatalf("migrate: %v, %v", moved, err)
			}
			migrated(t, root)
		})
	}

	// One that cannot go on says why, and leaves the folder to the next.
	root := first(t)
	testkit.Write(t, folder.Internal(root), "in the way")
	if _, err := Migrate(root); err == nil {
		t.Error("a file where internal/ goes: no error")
	}
	os.Remove(folder.Internal(root))
	if moved, err := Migrate(root); err != nil || !moved {
		t.Errorf("once it can: %v, %v", moved, err)
	}
	migrated(t, root)
}

// The user's own .gitignore stays.
func TestMigrateKeepsTheIgnoreFile(t *testing.T) {
	root := first(t)
	file := filepath.Join(root, folder.Name, ".gitignore")
	testkit.Write(t, file, "/voyages/\n")
	if _, err := Migrate(root); err != nil {
		t.Fatal(err)
	}
	if got := testkit.Read(t, file); got != "/voyages/\n" {
		t.Errorf(".gitignore: %q", got)
	}
}

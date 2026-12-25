package cmd

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/update"
)

// earlier makes a role's file and the repo's record as an earlier build
// left them: the file is that build's default, marked, with the user's
// change applied if any, and the default is kept and on record.
func earlier(t *testing.T, dir, name string, change func(string) string) {
	t.Helper()
	fresh, _ := role.Default(name)
	old := strings.Replace(fresh, "description: ", "description: An earlier wording. ", 1)
	text := role.Mark(old)
	if change != nil {
		text = change(text)
	}
	for file, content := range map[string]string{role.File(dir, name): text, update.Original(dir, role.Hash(old)): old} {
		testkit.Write(t, file, content)
	}
	rec, _, err := update.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	rec.Defaults[name] = []string{role.Hash(old)}
	data, _ := json.Marshal(rec)
	testkit.Write(t, filepath.Join(folder.Internal(dir), "armada.json"), string(data))
}

func mustDefault(t *testing.T, name string) string {
	t.Helper()
	text, ok := role.Default(name)
	if !ok {
		t.Fatalf("no default for %s", name)
	}
	return text
}

func TestUpdate(t *testing.T) {
	// A repo without a fleet has no news, and a fresh set-up is none.
	dir := testkit.Repo(t)
	act := screenActions(dir, false)
	if got, err := act.News(); err != nil || got != "" || hasFleet(dir) {
		t.Errorf("news without a fleet: %+v, %v", got, err)
	}
	if out, err := armada(t, dir, "init"); err != nil || !strings.HasSuffix(out, "Roles written to .armada/roles: admiral, governor, lookout, mutineer, scribe, shipwright, surveyor, swabbie, watch\nNext: `armada` opens the tree, where n starts a voyage and g opens the governor, who starts them on your word. `armada settings` changes the roles and settings with Claude.\n") {
		t.Fatalf("init: %q, %v", out, err)
	}
	if got, err := act.News(); err != nil || got != "" {
		t.Errorf("news after a set-up: %+v, %v", got, err)
	}
	if session, err := act.Settings(); err != nil || !strings.Contains(session.Run.Args[1], "\n# Now\n\nAsk me what I want to change.") {
		t.Errorf("a session without news: %v", err)
	}
	// The roles say that they follow their defaults, unchanged.
	if out, err := armada(t, dir, "role", "ls"); err != nil || strings.Count(out, "\n  default: unchanged\n") != len(role.Defaults()) {
		t.Errorf("role ls: %q, %v", out, err)
	}

	// The build's defaults are newer than the admiral's and the
	// surveyor's files. Nobody changed the admiral's, and the user gave
	// the surveyor's a description of their own, where the default
	// changed too.
	earlier(t, dir, "admiral", nil)
	earlier(t, dir, "surveyor", func(text string) string {
		return strings.Replace(text, "description: An earlier wording. ", "description: Mine. ", 1)
	})
	if out, err := armada(t, dir, "role", "ls"); err != nil || !strings.Contains(out, "surveyor\n  model: default\n  tools: Read, Bash, Grep, Glob\n  default: changed\n") {
		t.Errorf("role ls with a changed file: %q, %v", out, err)
	}
	// The screen updates the files when it starts, and says what it did
	// and what waits, with a session on offer.
	got, err := act.News()
	want := "This build of Armada replaced admiral.md with its new default. surveyor.md has a new default that does not merge with your changes."
	if err != nil || got != want {
		t.Fatalf("news: %+v, %v", got, err)
	}
	fresh, _ := role.Default("admiral")
	if data := testkit.Read(t, role.File(dir, "admiral")); data != role.Mark(fresh) {
		t.Error("the admiral's file is not the new default")
	}
	rec, _, _ := update.Load(dir)
	if rec.Unread == nil {
		t.Fatal("nothing waits to be read")
	}
	// The session is Claude Code in the main checkout, told what was done
	// and where it is kept, and which file waits with what.
	session, err := act.Settings()
	if err != nil || session.Run.Dir != dir || len(session.Run.Args) != 2 || session.Run.Args[0] != "claude" {
		t.Fatalf("the session: %+v, %v", session, err)
	}
	old := role.Hash(strings.Replace(mustDefault(t, "surveyor"), "description: ", "description: An earlier wording. ", 1))
	for _, part := range []string{
		"What the build did: This build of Armada replaced admiral.md with its new default. The files as they were are in .armada/internal/updates/" + rec.Unread.ID + "/before.\n\n" +
			"- .armada/roles/admiral.md: its default is now .armada/internal/defaults/roles/" + role.Hash(fresh) + ".md. The one before it is .armada/internal/defaults/roles/" + rec.Unread.Entries[0].From + ".md.\n",
		"- .armada/roles/surveyor.md has changes of mine where its default changed too. The default it started from is .armada/internal/defaults/roles/" + old + ".md, and the new default is .armada/internal/defaults/roles/" + role.Hash(mustDefault(t, "surveyor")) + ".md, with the mark " + role.Hash(mustDefault(t, "surveyor")) + ".",
		"\nThen ask me what I want to change.",
	} {
		if !strings.Contains(session.Run.Args[1], part) {
			t.Errorf("the session's brief lacks %q:\n%s", part, session.Run.Args[1])
		}
	}
	// Read, the update is no news any more. The file that waits still is.
	if err := act.Read(); err != nil {
		t.Fatal(err)
	}
	got, err = act.News()
	if err != nil || got != "surveyor.md has a new default that does not merge with your changes." {
		t.Errorf("news after reading: %+v, %v", got, err)
	}
	if session, err := act.Settings(); err != nil || strings.Contains(session.Run.Args[1], "What the build did") || !strings.Contains(session.Run.Args[1], "These files wait for us") {
		t.Errorf("a session on what waits: %v", err)
	}
	// A file from another repo, marked with a default this one has no
	// copy of, waits too.
	testkit.Write(t, role.File(dir, "governor"), "---\ndescription: Theirs.\ndefault: 0123456789ab\n---\n\nGovern.\n")
	if session, err := act.Settings(); err != nil || !strings.Contains(session.Run.Args[1], "- .armada/roles/governor.md is marked with a default this repo has no copy of, as a file from another repo is.") {
		t.Errorf("a session on a file from elsewhere: %v", err)
	}

	// armada init updates too, and says what it did and where that is.
	earlier(t, dir, "shipwright", nil)
	out, err := armada(t, dir, "init")
	rec, _, _ = update.Load(dir)
	if err != nil || rec.Unread == nil || !strings.HasSuffix(out, "This build of Armada replaced shipwright.md with its new default. surveyor.md has a new default that does not merge with your changes. governor.md is marked with a default this repo has no copy of.\n"+
		"The files as they were are in .armada/internal/updates/"+rec.Unread.ID+"/before.\n`armada settings`, or s in the tree, goes through it with Claude.\n") {
		t.Errorf("init as an update: %q, %v", out, err)
	}
	// It writes again a default the user deleted, which the screen's own
	// update leaves deleted.
	os.Remove(role.File(dir, "mutineer"))
	if _, err := act.News(); err != nil {
		t.Fatal(err)
	}
	if testkit.Exists(role.File(dir, "mutineer")) {
		t.Error("the screen brought a deleted role back")
	}
	must(t, dir, "init")
	if !testkit.Exists(role.File(dir, "mutineer")) {
		t.Error("init did not bring the deleted role back")
	}

	// A folder that a newer build has changed is not for this one: every
	// command says so, and the screen has no news of it but the error.
	rec, _, _ = update.Load(dir)
	rec.Layout, rec.Version = update.Layout+1, "v9"
	data, _ := json.Marshal(rec)
	testkit.Write(t, filepath.Join(folder.Internal(dir), "armada.json"), string(data))
	for _, args := range [][]string{{"status"}, {"init"}, {"new", "x"}, {"role", "ls"}} {
		refused(t, "written by a newer Armada (v9, layout 3)", dir, args...)
	}
	if _, err := act.News(); err == nil {
		t.Error("news of a newer folder: no error")
	}
	if _, err := act.Settings(); err == nil {
		t.Error("a session in a newer folder: no error")
	}
	// A record that does not read is an error to the news, too.
	testkit.Write(t, filepath.Join(folder.Internal(dir), "armada.json"), "{")
	if _, err := act.News(); err == nil {
		t.Error("news with a broken record: no error")
	}
}

// An update that fails is an error beside the news, and hides none of what the
// record holds. The session is told of both.
func TestNewsWhenTheUpdateFails(t *testing.T) {
	const (
		replaced = "This build of Armada replaced lookout.md with its new default."
		waits    = " has a new default that does not merge with your changes."
	)
	// setUp is a repo with an update of the lookout that is not read, and with
	// an admiral's and a surveyor's file that wait.
	setUp := func(t *testing.T) string {
		dir := testkit.Repo(t)
		must(t, dir, "init")
		earlier(t, dir, "lookout", nil)
		if got, err := news(dir); err != nil || got != replaced {
			t.Fatalf("news: %+v, %v", got, err)
		}
		for _, name := range []string{"admiral", "surveyor"} {
			earlier(t, dir, name, func(text string) string {
				return strings.Replace(text, "description: An earlier wording. ", "description: Mine. ", 1)
			})
		}
		return dir
	}
	closed := func(t *testing.T, path string, mode os.FileMode) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(path, info.Mode()) })
	}
	for name, c := range map[string]struct {
		breaks func(t *testing.T, dir string)
		want   string
	}{
		// The clearing out comes after the role files: all that waits is known.
		"in the clearing out": {func(t *testing.T, dir string) {
			testkit.Write(t, role.File(dir, "mine"), "Mine.\n")
			closed(t, role.File(dir, "mine"), 0)
		}, replaced + " admiral.md and surveyor.md have new defaults that do not merge with your changes."},
		// The role files go by name, up to the one that cannot be read.
		"at a role file": {func(t *testing.T, dir string) {
			closed(t, role.File(dir, "governor"), 0)
		}, replaced + " admiral.md" + waits},
		// Before the role files there is the record alone.
		"at the lock": {func(t *testing.T, dir string) {
			locks := filepath.Join(folder.Internal(dir), "locks")
			if err := os.RemoveAll(locks); err != nil {
				t.Fatal(err)
			}
			closed(t, folder.Internal(dir), 0o555)
		}, replaced},
	} {
		t.Run(name, func(t *testing.T) {
			dir := setUp(t)
			c.breaks(t, dir)
			// The start of the screen has both, and so has each time after it.
			t.Chdir(dir)
			_, first, err := updatedRoot()
			if err != nil {
				t.Fatal(err)
			}
			act := screenActions(dir, false)
			for _, ask := range []func() (string, error){first, act.News} {
				if got, err := ask(); err == nil || got != c.want {
					t.Errorf("news: %+v, %v, want %s", got, err, c.want)
				}
			}
			session, err := act.Settings()
			if err != nil || !strings.Contains(session.Run.Args[1], "\nWhat the build did: "+replaced) ||
				strings.Contains(session.Run.Args[1], "- .armada/roles/admiral.md has changes of mine") != strings.Contains(c.want, "admiral.md") {
				t.Errorf("the session: %v", err)
			}
		})
	}

	// Without news of role files, the session is still told what went wrong.
	dir := testkit.Repo(t)
	must(t, dir, "init")
	firstLayout(t, dir)
	testkit.Write(t, role.File(dir, "mine"), "Mine.\n")
	closed(t, role.File(dir, "mine"), 0)
	act := screenActions(dir, false)
	if got, err := act.News(); err == nil || got != moved {
		t.Errorf("a move and an error: %+v, %v", got, err)
	}
	if session, err := act.Settings(); err != nil || !strings.Contains(session.Run.Args[1], "Armada could not finish bringing .armada/ up to this build") || !strings.Contains(session.Run.Args[1], "mine.md: permission denied") {
		t.Errorf("a session on a move and an error: %v", err)
	}
}

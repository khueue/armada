package cmd

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	testkit.Write(t, filepath.Join(dir, ".armada", "armada.json"), string(data))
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
	if line, err := act.News(); err != nil || line != "" || hasFleet(dir) {
		t.Errorf("news without a fleet: %q, %v", line, err)
	}
	if out, err := armada(t, dir, "init"); err != nil || !strings.HasSuffix(out, "Roles written to .armada/roles: admiral, governor, lookout, mutineer, scribe, shipwright, surveyor, swabbie, watch\n") {
		t.Fatalf("init: %q, %v", out, err)
	}
	if line, err := act.News(); err != nil || line != "" {
		t.Errorf("news after a set-up: %q, %v", line, err)
	}
	if _, err := act.Discuss(); err == nil || !strings.Contains(err.Error(), "nothing to go through") {
		t.Errorf("a session with nothing to go through: %v", err)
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
	line, err := act.News()
	want := "This build of Armada replaced admiral.md with its new default. surveyor.md has a new default that does not merge with your changes."
	if err != nil || line != want {
		t.Fatalf("news: %q, %v", line, err)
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
	session, err := act.Discuss()
	if err != nil || session.Dir != dir || len(session.Args) != 2 || session.Args[0] != "claude" {
		t.Fatalf("the session: %+v, %v", session, err)
	}
	old := role.Hash(strings.Replace(mustDefault(t, "surveyor"), "description: ", "description: An earlier wording. ", 1))
	for _, part := range []string{
		"What the build did: This build of Armada replaced admiral.md with its new default. The files as they were are in .armada/updates/" + rec.Unread.ID + "/before.\n\n" +
			"- .armada/roles/admiral.md: its default is now .armada/defaults/" + role.Hash(fresh) + ".md. The one before it is .armada/defaults/" + rec.Unread.Entries[0].From + ".md.\n",
		"- .armada/roles/surveyor.md has changes of mine where its default changed too. The default it started from is .armada/defaults/" + old + ".md, and the new default is .armada/defaults/" + role.Hash(mustDefault(t, "surveyor")) + ".md, with the mark " + role.Hash(mustDefault(t, "surveyor")) + ".",
		"a role file that has such a section of its own gives its agent two",
		"Change a role file only with my yes. Write nothing outside .armada/roles,",
	} {
		if !strings.Contains(session.Args[1], part) {
			t.Errorf("the session's brief lacks %q:\n%s", part, session.Args[1])
		}
	}
	// Read, the update is no news any more. The file that waits still is.
	if err := act.Read(); err != nil {
		t.Fatal(err)
	}
	line, err = act.News()
	if err != nil || line != "surveyor.md has a new default that does not merge with your changes." {
		t.Errorf("news after reading: %q, %v", line, err)
	}
	if session, err := act.Discuss(); err != nil || strings.Contains(session.Args[1], "What the build did") || !strings.Contains(session.Args[1], "These files wait for us") {
		t.Errorf("a session on what waits: %v", err)
	}
	// A file from another repo, marked with a default this one has no
	// copy of, waits too.
	testkit.Write(t, role.File(dir, "governor"), "---\ndescription: Theirs.\ndefault: 0123456789ab\n---\n\nGovern.\n")
	if session, err := act.Discuss(); err != nil || !strings.Contains(session.Args[1], "- .armada/roles/governor.md is marked with a default this repo has no copy of, as a file from another repo is.") {
		t.Errorf("a session on a file from elsewhere: %v", err)
	}

	// armada init updates too, and says what it did and where that is.
	earlier(t, dir, "shipwright", nil)
	out, err := armada(t, dir, "init")
	rec, _, _ = update.Load(dir)
	if err != nil || rec.Unread == nil || !strings.HasSuffix(out, "This build of Armada replaced shipwright.md with its new default. surveyor.md has a new default that does not merge with your changes. governor.md is marked with a default this repo has no copy of.\n"+
		"The files as they were are in .armada/updates/"+rec.Unread.ID+"/before.\nIn the screen, u goes through it with Claude.\n") {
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
	testkit.Write(t, filepath.Join(dir, ".armada", "armada.json"), string(data))
	for _, args := range [][]string{{"status"}, {"init"}, {"new", "x"}, {"role", "ls"}} {
		refused(t, "written by a newer Armada (v9, layout 2)", dir, args...)
	}
	if _, err := act.News(); err == nil {
		t.Error("news of a newer folder: no error")
	}
	if _, err := act.Discuss(); err == nil {
		t.Error("a session in a newer folder: no error")
	}
	// A record that does not read is an error to the news, too.
	testkit.Write(t, filepath.Join(dir, ".armada", "armada.json"), "{")
	if _, err := act.News(); err == nil {
		t.Error("news with a broken record: no error")
	}
}

// A role Armada renamed: the screen's update moves the file to its new
// name, the news and the session say so, and the old name is no role.
// beforeRename sets a repo up as a build from before the rename left it:
// the mutineer's file under its old name, with the old name in it, and
// changed by change when it is not nil. It returns the old default.
func beforeRename(t *testing.T, change func(string) string) (dir, old string) {
	t.Helper()
	dir = testkit.Repo(t)
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	old = strings.ReplaceAll(mustDefault(t, "mutineer"), "mutineer", "challenger")
	os.Remove(role.File(dir, "mutineer"))
	text := role.Mark(old)
	if change != nil {
		text = change(text)
	}
	testkit.Write(t, role.File(dir, "challenger"), text)
	testkit.Write(t, update.Original(dir, role.Hash(old)), old)
	rec, _, err := update.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	delete(rec.Defaults, "mutineer")
	rec.Defaults["challenger"] = []string{role.Hash(old)}
	data, _ := json.Marshal(rec)
	testkit.Write(t, filepath.Join(dir, ".armada", "armada.json"), string(data))

	return dir, old
}

func TestUpdateRenames(t *testing.T) {
	dir, old := beforeRename(t, nil)
	act := screenActions(dir, false)
	line, err := act.News()
	if err != nil || line != "This build of Armada renamed challenger.md to mutineer.md and replaced mutineer.md with its new default." {
		t.Fatalf("news: %q, %v", line, err)
	}
	session, err := act.Discuss()
	if err != nil || !strings.Contains(session.Args[1], "- .armada/roles/mutineer.md: its default is now .armada/defaults/"+role.Hash(mustDefault(t, "mutineer"))+".md. The one before it is .armada/defaults/"+role.Hash(old)+".md. It was challenger.md, and the build renamed it.\n") {
		t.Errorf("the session: %v\n%s", err, session.Args[1])
	}
	refused(t, `no role "challenger": .armada/roles/challenger.md does not exist: the roles are admiral, governor, lookout, mutineer, scribe, shipwright, surveyor, swabbie, watch`, dir, "guide", "challenger")
}

// A renamed file that does not merge waits under its new name. The brief
// says that the build renamed it, and not that its default changed: it
// keeps its old mark.
func TestUpdateRenamesConflict(t *testing.T) {
	dir, old := beforeRename(t, func(text string) string {
		return strings.Replace(text, "# Armada: the challenger", "# Armada: the doubter", 1)
	})
	act := screenActions(dir, false)
	line, err := act.News()
	if err != nil || line != "This build of Armada renamed challenger.md to mutineer.md. mutineer.md has a new default that does not merge with your changes." {
		t.Fatalf("news: %q, %v", line, err)
	}
	session, err := act.Discuss()
	if err != nil {
		t.Fatal(err)
	}
	brief := session.Args[1]
	fresh := role.Hash(mustDefault(t, "mutineer"))
	if !strings.Contains(brief, "- .armada/roles/mutineer.md: the build renamed it from challenger.md, and left it as it was.\n") ||
		strings.Contains(brief, "mutineer.md: its default is now") ||
		!strings.Contains(brief, "- .armada/roles/mutineer.md has changes of mine where its default changed too. The default it started from is .armada/defaults/"+role.Hash(old)+".md, and the new default is .armada/defaults/"+fresh+".md") {
		t.Errorf("the brief:\n%s", brief)
	}
}

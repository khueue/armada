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
	if line, talk, err := act.News(); err != nil || line != "" || talk || hasFleet(dir) {
		t.Errorf("news without a fleet: %q, %v, %v", line, talk, err)
	}
	if out, err := armada(t, dir, "init"); err != nil || !strings.HasSuffix(out, "Roles written to .armada/roles: admiral, challenger, governor, implementor, reviewer\n") {
		t.Fatalf("init: %q, %v", out, err)
	}
	if line, talk, err := act.News(); err != nil || line != "" || talk {
		t.Errorf("news after a set-up: %q, %v, %v", line, talk, err)
	}
	if _, err := act.Discuss(); err == nil || !strings.Contains(err.Error(), "nothing to go through") {
		t.Errorf("a session with nothing to go through: %v", err)
	}
	// The roles say that they follow their defaults, unchanged.
	if out, err := armada(t, dir, "role", "ls"); err != nil || strings.Count(out, "\n  default: unchanged\n") != 5 {
		t.Errorf("role ls: %q, %v", out, err)
	}

	// The build's defaults are newer than the admiral's and the
	// reviewer's files. Nobody changed the admiral's, and the user gave
	// the reviewer's a description of their own, where the default
	// changed too.
	earlier(t, dir, "admiral", nil)
	earlier(t, dir, "reviewer", func(text string) string {
		return strings.Replace(text, "description: An earlier wording. ", "description: Mine. ", 1)
	})
	if out, err := armada(t, dir, "role", "ls"); err != nil || !strings.Contains(out, "reviewer\n  model: default\n  tools: Read, Bash, Grep, Glob\n  stage: review\n  default: changed\n") {
		t.Errorf("role ls with a changed file: %q, %v", out, err)
	}
	// The screen updates the files when it starts, and says what it did
	// and what waits, with a session on offer.
	line, talk, err := act.News()
	want := "This build of Armada replaced admiral.md with its new default. reviewer.md has a new default that does not merge with your changes."
	if err != nil || line != want || !talk {
		t.Fatalf("news: %q, %v, %v", line, talk, err)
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
	old := role.Hash(strings.Replace(mustDefault(t, "reviewer"), "description: ", "description: An earlier wording. ", 1))
	for _, part := range []string{
		"What the build did: This build of Armada replaced admiral.md with its new default. The report is .armada/updates/" + rec.Unread.ID + "/report.md: read it first.",
		"the files as they were are in .armada/updates/" + rec.Unread.ID + "/before.",
		"- .armada/roles/reviewer.md has changes of mine where its default changed too. The default it started from is .armada/defaults/" + old + ".md, and the new default is .armada/defaults/" + role.Hash(mustDefault(t, "reviewer")) + ".md, with the mark " + role.Hash(mustDefault(t, "reviewer")) + ".",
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
	line, talk, err = act.News()
	if err != nil || line != "reviewer.md has a new default that does not merge with your changes." || !talk {
		t.Errorf("news after reading: %q, %v, %v", line, talk, err)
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
	earlier(t, dir, "implementor", nil)
	out, err := armada(t, dir, "init")
	rec, _, _ = update.Load(dir)
	if err != nil || rec.Unread == nil || !strings.HasSuffix(out, "This build of Armada replaced implementor.md with its new default. reviewer.md has a new default that does not merge with your changes. governor.md is marked with a default this repo has no copy of.\n"+
		"The report and the files as they were are in .armada/updates/"+rec.Unread.ID+". In the screen, u goes through it with Claude.\n") {
		t.Errorf("init as an update: %q, %v", out, err)
	}
	// It writes again a default the user deleted, which the screen's own
	// update leaves deleted.
	os.Remove(role.File(dir, "challenger"))
	if _, _, err := act.News(); err != nil {
		t.Fatal(err)
	}
	if testkit.Exists(role.File(dir, "challenger")) {
		t.Error("the screen brought a deleted role back")
	}
	must(t, dir, "init")
	if !testkit.Exists(role.File(dir, "challenger")) {
		t.Error("init did not bring the deleted role back")
	}

	// A repo from before the marks, with every file a default, has them
	// marked. That is said once, with nothing to go through.
	plain := testkit.Repo(t)
	if err := os.MkdirAll(role.Dir(plain), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range role.Defaults() {
		testkit.Write(t, role.File(plain, name), mustDefault(t, name))
	}
	act = screenActions(plain, false)
	line, talk, err = act.News()
	if err != nil || talk || line != "This build of Armada marked admiral.md, challenger.md, governor.md, implementor.md and reviewer.md as defaults." {
		t.Errorf("news of marks: %q, %v, %v", line, talk, err)
	}
	if line, _, err := act.News(); err != nil || line != "" {
		t.Errorf("news of marks, again: %q, %v", line, err)
	}

	// A folder that a newer build has changed is not for this one: every
	// command says so, and the screen has no news of it but the error.
	rec, _, _ = update.Load(plain)
	rec.Layout, rec.Version = update.Layout+1, "v9"
	data, _ := json.Marshal(rec)
	testkit.Write(t, filepath.Join(plain, ".armada", "armada.json"), string(data))
	for _, args := range [][]string{{"status"}, {"init"}, {"new", "x"}, {"role", "ls"}} {
		refused(t, "written by a newer Armada (v9, layout 2)", plain, args...)
	}
	if _, _, err := act.News(); err == nil {
		t.Error("news of a newer folder: no error")
	}
	if _, err := act.Discuss(); err == nil {
		t.Error("a session in a newer folder: no error")
	}
	// A record that does not read is an error to the news, too.
	testkit.Write(t, filepath.Join(dir, ".armada", "armada.json"), "{")
	if _, _, err := act.News(); err == nil {
		t.Error("news with a broken record: no error")
	}
}

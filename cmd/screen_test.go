package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakegh"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

func TestScreenActions(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	must(t, dir, "init")
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	fakegh.Install(t, "[]")

	// Outside Rex the screen has no panes to open: it attaches the terminal.
	act := screenActions(dir, false)
	if act.Open != nil {
		t.Error("the screen opens panes outside Rex")
	}

	// n: the voyage starts without a name and goes by its id, until its
	// admiral names it.
	created, said, err := act.New()
	if err != nil || created == "" || said != "Voyage "+created+" started on branch armada/"+created {
		t.Errorf("new: %q, %q, %v", created, said, err)
	}
	// The other keys are tried on a voyage with a name.
	must(t, dir, "new", "one")

	// d: an open voyage is refused, by the question and by the deletion.
	if _, err := act.AskDelete("one"); err == nil || !strings.Contains(err.Error(), "voyage one is open: pause it and archive it first") {
		t.Errorf("ask about an open voyage: %v", err)
	}
	if _, err := act.Delete("one"); err == nil || !strings.Contains(err.Error(), "voyage one is open: pause it and archive it first") {
		t.Errorf("delete an open voyage: %v", err)
	}

	// p: the line says that nothing is lost.
	if said, err := act.Pause("one"); err != nil || said != "Voyage one paused: its agents are stopped, and nothing is lost" {
		t.Errorf("pause: %q, %v", said, err)
	}

	// a: the question names what is lost, and the worktree goes.
	if _, err := act.AskDelete("one"); err == nil || !strings.Contains(err.Error(), "voyage one is paused: archive it first") {
		t.Errorf("ask about deleting a paused voyage: %v", err)
	}
	if question, err := act.AskArchive("one"); err != nil || question != "Archive one? Nothing is lost: the branch and the folder stay." {
		t.Errorf("ask about archiving: %q, %v", question, err)
	}
	if said, err := act.Archive("one"); err != nil || said != "Voyage one archived: its worktree is removed, and its branch and folder stay" {
		t.Errorf("archive: %q, %v", said, err)
	}

	// d: the question names what is lost, and nothing when nothing is.
	if question, err := act.AskDelete("one"); err != nil || question != "Delete one for good? Nothing is lost." {
		t.Errorf("ask with nothing to lose: %q, %v", question, err)
	}
	v := find(t, dir, "one")
	// What the admiral wrote in the folder is named file by file, whatever
	// it is called; a hidden file is not.
	for _, file := range []string{"plan.md", "notes.md", ".DS_Store", "letters/surveyor/001-admiral.md", "letters/admiral/002-surveyor.md"} {
		testkit.Write(t, filepath.Join(v.Folder, file), "x")
	}
	if question, err := act.AskDelete("one"); err != nil || question != "Delete one for good? This goes:\n  - notes.md, plan.md\n  - 2 letters" {
		t.Errorf("ask: %q, %v", question, err)
	}

	// r: the voyage opens again, with its worktree, and its admiral restarts.
	fakeclaude.SetSessions(t)
	if said, err := act.Resume("one"); err != nil || said != "Voyage one: made its worktree again, restarted admiral" {
		t.Errorf("resume: %q, %v", said, err)
	}
	if v = find(t, dir, "one"); v.State != voyage.Open {
		t.Error("the resumed voyage is still paused")
	}

	// In Rex, Enter shows the voyage in panes and focuses the agent's, or
	// the admiral's when the agent has none.
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside())
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	act = screenActions(dir, true)
	if act.Open == nil {
		t.Fatal("the screen opens no panes in Rex")
	}
	if err := act.Open("one", "surveyor"); err != nil {
		t.Errorf("open: %v", err)
	}
	if got := calls(); !strings.Contains(got, " --label admiral · one ") || !strings.HasSuffix(got, focused("block:admiral · one")) {
		t.Errorf("open: %s", got)
	}
	// A resumed voyage is shown at once.
	if said, err := act.Resume("one"); err != nil || said != "Voyage one: nothing to restart" {
		t.Errorf("resume in Rex: %q, %v", said, err)
	}
	if got := calls(); !strings.HasSuffix(got, focused("block:admiral · one")) {
		t.Errorf("resume in Rex: %s", got)
	}
	// So is a new one: its admiral's pane opens and gets the focus.
	created, said, err = act.New()
	if err != nil || created == "" || said != "Voyage "+created+" started on branch armada/"+created {
		t.Errorf("new in Rex: %q, %q, %v", created, said, err)
	}
	if got := calls(); !strings.Contains(got, " --label admiral · "+created+" ") || !strings.HasSuffix(got, focused("block:admiral · "+created)) {
		t.Errorf("new in Rex: %s", got)
	}
	// When it cannot be shown, the line still says what was restarted.
	fakerex.SetWindows(t, "")
	if said, err := act.Resume("one"); err == nil || said != "Voyage one: nothing to restart" {
		t.Errorf("resume with Rex failing: %q, %v", said, err)
	}

	// d, after p and a: the voyage is gone.
	fakerex.SetTabs(t, beside())
	for _, step := range []func(string) (string, error){act.Pause, act.Archive} {
		if _, err := step("one"); err != nil {
			t.Fatal(err)
		}
	}
	if said, err := act.Delete("one"); err != nil || said != "Voyage one deleted" {
		t.Errorf("delete: %q, %v", said, err)
	}
	if _, err := voyage.Find(dir, "one"); err == nil {
		t.Error("the deleted voyage is still there")
	}
}

func TestFirstRun(t *testing.T) {
	// The screen in a repo without a fleet shows what setting one up
	// writes, and loads no fleet.
	dir := testkit.Repo(t)
	load := screenLoader(dir, false, func() bool { return true })
	fresh, err := load()
	want := "This repo has no fleet yet. Enter sets one up:\n\n" +
		"- Makes the folder .armada/ here.\n" +
		"- Writes a file for each role to .armada/roles/, yours to edit: admiral, governor, lookout, mutineer, scribe, shipwright, surveyor, swabbie and watch.\n\n" +
		"Git ignores the folder, by a .gitignore inside it. Nothing else in the repo changes."
	if err != nil || !fresh.Fresh || fresh.Stale || fresh.Welcome != want || hasFleet(dir) {
		t.Errorf("a repo without a fleet: %+v, %v", fresh, err)
	}
	// Until the user says yes, starting the screen writes nothing.
	t.Chdir(dir)
	if root, _, err := updatedRoot(); err != nil || root != dir || hasFleet(dir) {
		t.Errorf("the start without a fleet: %q, %v", root, err)
	}
	// Enter sets the fleet up as armada init does, and says what to do
	// next. The screen then shows the fleet, with the governor not started.
	fakeclaude.Install(t)
	said, err := screenActions(dir, false).SetUp()
	if err != nil || said != "The fleet is ready in .armada/. n starts a voyage, g opens the governor, who starts them on your word, and s changes the roles and settings with Claude." {
		t.Errorf("set up: %q, %v", said, err)
	}
	if got := testkit.Git(t, dir, "status", "--porcelain"); got != "" || !hasFleet(dir) {
		t.Errorf("git status after the set-up: %q", got)
	}
	if !testkit.Exists(filepath.Join(dir, ".armada", "roles", "governor.md")) {
		t.Error("the set-up wrote no role files")
	}
	fleet, err := load()
	if err != nil || fleet.Fresh || !fleet.Stale || fleet.Governor == nil || fleet.Governor.State != voyage.NotStarted {
		t.Errorf("after the set-up: %+v, %v", fleet, err)
	}
	// A set-up that cannot write says so.
	blocked := testkit.Repo(t)
	testkit.Write(t, filepath.Join(blocked, ".armada"), "")
	if _, err := screenActions(blocked, false).SetUp(); err == nil {
		t.Error("a set-up over a file: no error")
	}
}

// A folder of this build's layout that cannot be written is still shown: the
// screen starts, and says under the tree why the role files were not updated.
func TestScreenInAReadOnlyFolder(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	fakeclaude.Install(t)
	internal := folder.Internal(dir)
	if err := os.RemoveAll(filepath.Join(internal, "locks")); err != nil {
		t.Fatal(err)
	}
	for _, closed := range []string{filepath.Join(dir, folder.Name), internal} {
		if err := os.Chmod(closed, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(closed, 0o755) })
	}
	t.Chdir(dir)
	root, first, err := updatedRoot()
	if err != nil || root != dir {
		t.Fatalf("the screen's way in: %q, %v", root, err)
	}
	if _, err := first(); err == nil {
		t.Error("an update that cannot be written: no error")
	}
	if fleet, err := screenLoader(dir, false, func() bool { return false })(); err != nil || fleet.Fresh || fleet.Governor == nil {
		t.Errorf("the tree: %+v, %v", fleet, err)
	}
}

// The screen's switches are in internal/screen.json, and are off when that
// does not say.
func TestSwitchesAreKept(t *testing.T) {
	dir := testkit.Repo(t)
	if got := switches(dir); got != (fleet.Switches{}) || hasFleet(dir) {
		t.Errorf("without a fleet: %+v", got)
	}
	must(t, dir, "init")
	if got := switches(dir); got != (fleet.Switches{}) {
		t.Errorf("never pressed: %+v", got)
	}
	act := screenActions(dir, false)
	for _, want := range []fleet.Switches{{Keys: true}, {Keys: true, Details: true}, {Details: true}, {}} {
		if err := act.Keep(want); err != nil {
			t.Fatal(err)
		}
		if got := switches(dir); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
	file := filepath.Join(folder.Internal(dir), "screen.json")
	if got := testkit.Read(t, file); got != "{\n  \"keys\": false,\n  \"details\": false\n}\n" {
		t.Errorf("screen.json: %q", got)
	}
	// One that does not read counts for nothing, also what it does say.
	for _, broken := range []string{"", "{", `{"keys": true, "details": 1}`} {
		testkit.Write(t, file, broken)
		if got := switches(dir); got != (fleet.Switches{}) {
			t.Errorf("%q: %+v", broken, got)
		}
	}
	// A place that cannot be written is an error, for the screen to say.
	if err := os.RemoveAll(folder.Internal(dir)); err != nil {
		t.Fatal(err)
	}
	if err := act.Keep(fleet.Switches{Keys: true}); err == nil {
		t.Error("kept without internal/")
	}
}

func TestReplacedBuild(t *testing.T) {
	// The screen notices when the file it runs from changes: a new build
	// was installed over it.
	file := filepath.Join(t.TempDir(), "armada")
	testkit.Write(t, file, "one")
	stale := changed(file)
	if stale() {
		t.Error("a file that has not changed")
	}
	// A file that is gone for a moment, as in the middle of an install,
	// has not changed yet.
	os.Remove(file)
	if stale() {
		t.Error("a file that is gone")
	}
	testkit.Write(t, file, "another")
	if !stale() {
		t.Error("a file that was replaced")
	}
	// The same size at another time is a change too.
	again := changed(file)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(file, later, later); err != nil {
		t.Fatal(err)
	}
	if !again() {
		t.Error("a file written again")
	}
	// A file that cannot be read from the start never counts as changed,
	// and the build that runs this test is the one it was started from.
	if changed(filepath.Join(t.TempDir(), "missing"))() || replaced()() {
		t.Error("a missing file, or this build, counts as replaced")
	}
}

// What verbose mode shows comes from the voyage's worktree, gh and Claude
// Code's folder. An archived voyage has no worktree.
func TestVerboseActions(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	must(t, dir, "init")
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	must(t, dir, "new", "one")
	must(t, dir, "new", "two")
	must(t, dir, "pause", "two")
	if _, err := archiveVoyage(dir, "two"); err != nil {
		t.Fatal(err)
	}

	fleet, err := screenLoader(dir, false, func() bool { return false })()
	if err != nil {
		t.Fatal(err)
	}
	worktrees := map[string]string{}
	for _, v := range fleet.Voyages {
		worktrees[v.Name] = v.Worktree
		if v.Created.IsZero() {
			t.Errorf("%s has no time it was started", v.Name)
		}
	}
	if one := find(t, dir, "one"); worktrees["one"] != one.WorktreePath(dir) || worktrees["two"] != "" {
		t.Errorf("worktrees: %v", worktrees)
	}

	act := screenActions(dir, false)
	testkit.Write(t, filepath.Join(worktrees["one"], "new.txt"), "x")
	if w, err := act.Work(worktrees["one"]); err != nil || w.Uncommitted != 1 || !w.Pushed || w.Unpushed != 0 {
		t.Errorf("work: %+v, %v", w, err)
	}
	fakegh.Install(t, `{"state":"OPEN","isDraft":true}`)
	if s, err := act.PR(3); err != nil || s.State != "draft" {
		t.Errorf("pull request: %+v, %v", s, err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	if _, ok := act.TurnEnd("none"); ok {
		t.Error("a session without a transcript")
	}
}

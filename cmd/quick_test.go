package cmd

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

// A quick voyage is recorded after its change, from the branch the main
// checkout is on: a folder and voyage.json, and no worktree and no agent.
// Its base is the local default branch, which it lands on, and the tree
// says while it waits on its branch.
func TestRecord(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	testkit.Git(t, dir, "remote", "set-head", "origin", "main")
	must(t, dir, "init")
	calls := fakeclaude.Install(t)

	// Not from the default branch, nor from none.
	refused(t, "the main checkout is on main, the default branch, which is no change's", dir, "record")
	testkit.Git(t, dir, "checkout", "-q", "--detach")
	refused(t, "is on no branch", dir, "record")
	// Not from a branch whose name a voyage cannot have.
	testkit.Git(t, dir, "switch", "-q", "-c", "fix+typo", "main")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "Fix")
	refused(t, "invalid voyage name", dir, "record")

	testkit.Git(t, dir, "switch", "-q", "-c", "typo", "main")
	// Not before the change is committed: it would read as landed.
	refused(t, "the branch typo has nothing that its base main lacks: commit the change first", dir, "record")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "Fix the typo")
	out := must(t, dir, "record")
	v := find(t, dir, "typo")
	if out != "Voyage typo: quick, on branch typo, from main, in .armada/voyages/"+v.ID+"\n" {
		t.Errorf("record: %q", out)
	}
	if !v.Quick || v.Base != "main" || v.Branch != "typo" || v.Worktree != "" || v.State != voyage.Open || len(v.Roles()) != 0 || len(v.Agents) != 0 {
		t.Errorf("the quick voyage: %+v", v)
	}
	if raw, err := os.ReadFile(filepath.Join(v.Folder, "voyage.json")); err != nil || !strings.Contains(string(raw), `"quick": true`) || strings.Contains(string(raw), "worktree") {
		t.Errorf("voyage.json: %s, %v", raw, err)
	}
	if got := calls(); strings.Contains(got, "--bg") {
		t.Errorf("a quick voyage started a session: %s", got)
	}
	if got := testkit.Git(t, dir, "branch", "--show-current"); got != "typo" {
		t.Errorf("the checkout is on %s", got)
	}
	// A branch is one voyage's.
	refused(t, "voyage typo has the branch typo already", dir, "record")

	says(t, "TODAY\ntypo · quick · on its branch\n", dir, "status")
	out = must(t, dir, "status", "--json")
	var views []voyage.View
	if err := json.Unmarshal([]byte(out), &views); err != nil || len(views) != 1 || !views[0].Quick || !views[0].OnBranch || len(views[0].Agents) != 0 || views[0].Worktree != "" {
		t.Errorf("status --json: %s, %v", out, err)
	}

	// The main checkout is no voyage's worktree: what is run in it without
	// --voyage acts on no voyage, and rename on none.
	stdin = "hello\n"
	refused(t, "is not a voyage's worktree", dir, "send", "admiral", "-")
	refused(t, "is not a voyage's worktree", dir, "pr", "7")
	refused(t, "is not a voyage's worktree", dir, "rename", "other")
	refused(t, "is not a voyage's worktree", dir, "stop", "shipwright")
	// Its PR is recorded by name.
	says(t, "Voyage typo: PR #7\n", dir, "pr", "7", "--voyage", "typo")
	refused(t, `no voyage "missing"`, dir, "pr", "7", "--voyage", "missing")
	// Nobody writes to its admiral or its roles. A refused letter is filed
	// nowhere.
	for _, to := range []string{"admiral", "shipwright"} {
		stdin = "hello\n"
		refused(t, "has no agents of its own: it is the governor's", dir, "send", "--voyage", "typo", to, "-")
	}
	if got := find(t, dir, "typo"); got.Count != 0 || len(got.Agents) != 0 {
		t.Errorf("after the refused letters: %+v", got)
	}

	// Landed: the default branch has its commits.
	testkit.Git(t, dir, "switch", "-q", "main")
	testkit.Git(t, dir, "merge", "-q", "--ff-only", "typo")
	says(t, "TODAY\ntypo · quick  PR #7\n", dir, "status")
	// When git cannot say, there is no mark.
	testkit.Git(t, dir, "switch", "-q", "typo")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "More")
	if err := v.Change(func(v *voyage.Voyage) { v.Base = "gone" }); err != nil {
		t.Fatal(err)
	}
	says(t, "TODAY\ntypo · quick  PR #7\n", dir, "status")
}

// A quick voyage's base is a local branch, the one it lands on: without a
// local copy of the remote's default branch, or with a base that is none, it
// is refused, and says how to make one.
func TestRecordBase(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	testkit.Git(t, dir, "push", "-q", "origin", "main:stable")
	testkit.Git(t, dir, "remote", "set-head", "origin", "stable")
	must(t, dir, "init")
	testkit.Git(t, dir, "switch", "-q", "-c", "one")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "One")
	refused(t, "origin/stable is none: make one, such as `git branch stable origin/stable`", dir, "record")
	// Of a base that names no remote's branch, it says only to name another.
	for _, base := range []string{"missing", "feature/x"} {
		out, err := armada(t, dir, "record", "--base", base)
		if err == nil || !strings.HasSuffix(err.Error(), base+" is none: name one with --base") {
			t.Errorf("base %s: %q, %v", base, out, err)
		}
	}
	if voyages, err := voyage.Load(dir); err != nil || len(voyages) != 0 {
		t.Errorf("voyages: %+v, %v", voyages, err)
	}
	testkit.Git(t, dir, "branch", "stable", "origin/stable")
	if out := must(t, dir, "record"); !strings.HasPrefix(out, "Voyage one: quick, on branch one, from stable, in ") {
		t.Errorf("record: %q", out)
	}
	testkit.Git(t, dir, "switch", "-q", "-c", "two")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "Two")
	if out := must(t, dir, "record", "--base", "main"); !strings.HasPrefix(out, "Voyage two: quick, on branch two, from main, in ") {
		t.Errorf("record --base: %q", out)
	}
	// The base is no change's either.
	testkit.Git(t, dir, "switch", "-q", "main")
	refused(t, "the main checkout is on main, the default branch", dir, "record", "--base", "main")
}

// A quick voyage goes through the states of any voyage, and nothing makes a
// worktree or an agent for it: the main checkout is not its worktree, and is
// neither looked at nor removed. Its branch is not deleted while the main
// checkout is on it.
func TestQuickVoyageLife(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	calls := fakeclaude.Install(t)
	testkit.Git(t, dir, "switch", "-q", "-c", "typo")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "Fix the typo")
	// Without a remote the default branch is not known, and is named.
	refused(t, "the default branch is not known here", dir, "record")
	must(t, dir, "record", "--base", "main")
	// The user's work in the main checkout, which is no voyage's.
	testkit.Write(t, filepath.Join(dir, "notes.txt"), "mine")

	// It has nothing to resume, open, paused or archived.
	const notResumed = "voyage typo is quick, and has nothing to resume: its change is on the branch typo"
	refused(t, notResumed, dir, "resume", "typo")
	must(t, dir, "pause", "typo")
	refused(t, notResumed, dir, "resume", "typo")
	says(t, "TODAY\ntypo · quick · on its branch  paused\n", dir, "status")
	stdin = "n\n"
	if out := must(t, dir, "archive", "typo"); !strings.Contains(out, "Archive typo? Nothing is lost: the branch and the folder stay.") {
		t.Errorf("archive's question: %q", out)
	}
	says(t, "Voyage typo archived: it has no worktree, and its branch and folder stay\n", dir, "archive", "typo", "--yes")
	if testkit.Read(t, filepath.Join(dir, "notes.txt")) != "mine" {
		t.Error("archiving touched the main checkout")
	}
	refused(t, "voyage typo's branch typo is checked out in "+dir+": switch to another branch there first", dir, "delete", "typo", "--yes")
	refused(t, notResumed, dir, "resume", "typo")
	if got := find(t, dir, "typo"); got.State != voyage.Archived || got.Worktree != "" {
		t.Errorf("after a resume that was refused: %+v", got)
	}
	if got := calls(); strings.Contains(got, "--bg") {
		t.Errorf("a quick voyage started a session: %s", got)
	}

	// Archived, it is not told to resume.
	refused(t, "voyage typo is archived, and has nothing to pause", dir, "pause", "typo")
	testkit.Git(t, dir, "switch", "-q", "main")
	must(t, dir, "delete", "typo", "--yes")
	if testkit.Git(t, dir, "branch", "--list", "typo") != "" {
		t.Error("the branch is still there")
	}
	if voyages, err := voyage.Load(dir); err != nil || len(voyages) != 0 {
		t.Errorf("voyages: %+v, %v", voyages, err)
	}
}

// Opening a quick voyage shows the governor, its agent, beside the tree,
// and leaves a paused one paused.
func TestOpenQuickVoyage(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	claudeCalls := fakeclaude.Install(t)
	testkit.Git(t, dir, "switch", "-q", "-c", "typo")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "Fix the typo")
	must(t, dir, "record", "--base", "main")
	must(t, dir, "pause", "typo")
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside())
	fakeclaude.SetSessions(t, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	says(t, "", dir, "open", "typo")
	if got := claudeCalls(); !strings.Contains(got, " governor ") || strings.Contains(got, " typo ") {
		t.Errorf("claude: %s", got)
	}
	if got := calls(); !strings.Contains(got, "--label governor · "+filepath.Base(dir)) || !strings.HasSuffix(got, "focus block:governor · "+filepath.Base(dir)+"\n") {
		t.Errorf("rex: %s", got)
	}
	if got := find(t, dir, "typo").State; got != voyage.Paused {
		t.Errorf("state: %s", got)
	}
}

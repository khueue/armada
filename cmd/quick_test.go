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

// A quick voyage is a worktree, a branch and a folder, and no admiral: the
// governor makes its change. It starts from the local default branch, which
// is the one it lands on, and the tree says while it waits on its branch.
func TestQuickVoyage(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	testkit.Git(t, dir, "remote", "set-head", "origin", "main")
	must(t, dir, "init")
	calls := fakeclaude.Install(t)

	refused(t, "no admiral to write to", dir, "new", "--quick", "typo", "--", "fix it")
	out := must(t, dir, "new", "--quick", "typo")
	v := find(t, dir, "typo")
	if out != "Voyage typo: branch typo, worktree "+v.Worktree+"\n" {
		t.Errorf("new: %q", out)
	}
	if got := calls(); strings.Contains(got, "--bg") {
		t.Errorf("a quick voyage started a session: %s", got)
	}
	if !v.Quick || v.Base != "main" || len(v.Roles()) != 0 || len(v.Agents) != 0 {
		t.Errorf("the quick voyage: %+v", v)
	}
	if raw, err := os.ReadFile(filepath.Join(v.Folder, "voyage.json")); err != nil || !strings.Contains(string(raw), `"quick": true`) {
		t.Errorf("voyage.json: %s, %v", raw, err)
	}

	// Without commits of its own it has landed, or has nothing to land.
	says(t, "TODAY\ntypo · quick\n", dir, "status")
	worktree := v.WorktreePath(dir)
	testkit.Git(t, worktree, "commit", "-q", "--allow-empty", "-m", "Fix the typo")
	says(t, "TODAY\ntypo · quick · on its branch\n", dir, "status")
	out = must(t, dir, "status", "--json")
	var views []voyage.View
	if err := json.Unmarshal([]byte(out), &views); err != nil || len(views) != 1 || !views[0].Quick || !views[0].OnBranch || len(views[0].Agents) != 0 {
		t.Errorf("status --json: %s, %v", out, err)
	}
	// Landed: the default branch has its commits.
	testkit.Git(t, dir, "merge", "-q", "--ff-only", "typo")
	says(t, "TODAY\ntypo · quick\n", dir, "status")
	// When git cannot say, there is no mark.
	testkit.Git(t, worktree, "commit", "-q", "--allow-empty", "-m", "More")
	if err := v.Change(func(v *voyage.Voyage) { v.Base = "gone" }); err != nil {
		t.Fatal(err)
	}
	says(t, "TODAY\ntypo · quick\n", dir, "status")
	if err := v.Change(func(v *voyage.Voyage) { v.Base = "main" }); err != nil {
		t.Fatal(err)
	}

	// Nobody writes to its admiral or its roles, and it has no agents to
	// stop. A refused letter is filed nowhere.
	for _, to := range []string{"admiral", "shipwright"} {
		stdin = "hello\n"
		refused(t, "has no agents of its own: it is the governor's", dir, "send", "--voyage", "typo", to, "-")
	}
	if got := find(t, dir, "typo"); got.Count != 0 || len(got.Agents) != 0 {
		t.Errorf("after the refused letters: %+v", got)
	}
	refused(t, "it is a quick voyage, and has none", worktree, "stop", "shipwright")

	// Pause, archive and resume start and stop no admiral.
	calls()
	says(t, "Voyage typo: nothing to restart\n", dir, "resume", "typo")
	must(t, dir, "pause", "typo")
	says(t, "TODAY\ntypo · quick · on its branch  paused\n", dir, "status")
	must(t, dir, "archive", "typo", "--yes")
	says(t, "Voyage typo: made its worktree again\n", dir, "resume", "typo")
	if got := calls(); strings.Contains(got, "--bg") {
		t.Errorf("a quick voyage started a session: %s", got)
	}
}

// A quick voyage starts from a local branch, the one it lands on: without a
// local copy of the remote's default branch, or with a base that is none, it
// is refused, and says how to make one.
func TestQuickVoyageBase(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	testkit.Git(t, dir, "push", "-q", "origin", "main:stable")
	testkit.Git(t, dir, "remote", "set-head", "origin", "stable")
	must(t, dir, "init")
	fakeclaude.Install(t)
	refused(t, "origin/stable is none: make one, such as `git branch stable origin/stable`", dir, "new", "--quick", "one")
	// Of a base that names no remote's branch, it says only to name another.
	for _, base := range []string{"missing", "feature/x"} {
		out, err := armada(t, dir, "new", "--quick", "one", "--base", base)
		if err == nil || !strings.HasSuffix(err.Error(), base+" is none: name one with --base") {
			t.Errorf("base %s: %q, %v", base, out, err)
		}
	}
	if voyages, err := voyage.Load(dir); err != nil || len(voyages) != 0 {
		t.Errorf("voyages: %+v, %v", voyages, err)
	}
	testkit.Git(t, dir, "branch", "stable", "origin/stable")
	must(t, dir, "new", "--quick", "one")
	if got := find(t, dir, "one").Base; got != "stable" {
		t.Errorf("base: %s", got)
	}
	must(t, dir, "new", "--quick", "two", "--base", "main")
	if got := find(t, dir, "two").Base; got != "main" {
		t.Errorf("base: %s", got)
	}
}

// Opening a quick voyage shows the governor, its agent, beside the tree.
func TestOpenQuickVoyage(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	claudeCalls := fakeclaude.Install(t)
	must(t, dir, "new", "--quick", "typo")
	must(t, dir, "pause", "typo")
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside())
	fakeclaude.SetSessions(t, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	says(t, "Voyage typo: nothing to restart\n", dir, "open", "typo")
	if got := claudeCalls(); !strings.Contains(got, " governor ") || strings.Contains(got, " typo ") {
		t.Errorf("claude: %s", got)
	}
	if got := calls(); !strings.Contains(got, "--label governor · "+filepath.Base(dir)) || !strings.HasSuffix(got, "focus block:governor · "+filepath.Base(dir)+"\n") {
		t.Errorf("rex: %s", got)
	}
	if got := find(t, dir, "typo").State; got != voyage.Open {
		t.Errorf("state: %s", got)
	}
}

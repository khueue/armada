package cmd

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

func TestUnnamedAndRename(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir)
	calls := fakeclaude.Install(t)
	must(t, dir, "init")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")

	// Without a name a voyage goes by its id, on a placeholder branch, and
	// what follows "--" is still the letter.
	must(t, dir, "new", "--base", "main", "--", "the", "ticket")
	voyages, _ := voyage.Load(dir)
	if len(voyages) != 1 {
		t.Fatalf("voyages: %+v", voyages)
	}
	v := voyages[0]
	if !v.Unnamed() || v.Branch != "armada/"+v.ID || v.Worktree != filepath.Join(".armada", "voyages", v.ID, "worktree") ||
		v.Folder != filepath.Join(dir, ".armada", "voyages", v.ID) {
		t.Errorf("unnamed voyage: %+v", v)
	}
	if got := calls(); !strings.Contains(got, "voyage that has no name yet. Its folder is "+v.Folder) {
		t.Errorf("calls: %s", got)
	}
	if got := testkit.Read(t, filepath.Join(v.Inbox("admiral"), "001-user.md")); got != "the ticket\n" {
		t.Errorf("the first letter: %q", got)
	}
	// A second one at the same moment gets another id.
	must(t, dir, "new", "--base", "main")
	if voyages, _ = voyage.Load(dir); len(voyages) != 2 || voyages[0].ID == voyages[1].ID {
		t.Fatalf("two unnamed voyages: %+v", voyages)
	}
	other := voyages[0]
	if other.ID == v.ID {
		other = voyages[1]
	}

	// Rename: the name and the branch change, the folder and the worktree
	// do not, and the voyage's panes get their new labels.
	worktree := filepath.Join(dir, v.Worktree)
	rexCalls := fakerex.Install(t)
	fakerex.SetTabs(t, fakerex.Tab("w", "a=admiral · "+v.ID, "o=admiral · "+other.ID))
	for name, want := range map[string]string{"Bad Name": "invalid voyage name", other.ID: "exists already"} {
		refused(t, want, worktree, "rename", name)
	}
	rexCalls()
	says(t, "Voyage cloud/tidy: branch cloud/tidy\n", worktree, "rename", "cloud/tidy")
	if got := rexCalls(); !strings.Contains(got, "block rename -s block:a block:a admiral · cloud/tidy\n") || strings.Contains(got, "block:o") {
		t.Errorf("rex calls: %s", got)
	}
	named, err := voyage.Find(dir, "cloud/tidy")
	if err != nil || named.ID != v.ID || named.Folder != v.Folder || named.Worktree != v.Worktree || named.Unnamed() {
		t.Errorf("renamed voyage: %+v, %v", named, err)
	}
	if out := testkit.Git(t, worktree, "branch", "--show-current"); out != "cloud/tidy" {
		t.Errorf("the worktree's branch: %s", out)
	}
	refused(t, "exists already", dir, "new", "cloud/tidy", "--base", "main")

	// Once the branch is pushed the voyage keeps its name.
	testkit.Git(t, worktree, "push", "-q", "origin", "cloud/tidy")
	refused(t, "is pushed", worktree, "rename", "late")

	// A branch the user chose stays, and so the name can change any time.
	must(t, dir, "new", "mine", "--base", "main", "--branch", "me/own")
	mine := worktreeOf(t, dir, "mine")
	testkit.Git(t, mine, "push", "-q", "origin", "me/own")
	says(t, "Voyage yours: branch me/own\n", mine, "rename", "yours")
	// A name whose branch exists is refused.
	testkit.Git(t, dir, "branch", "taken")
	refused(t, "a branch taken exists", filepath.Join(dir, other.Worktree), "rename", "taken")
}

// One word before "--" is the name, and more are a mistake. So is a first
// letter that says nothing. Neither makes a voyage.
func TestNewRefuses(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	for _, args := range []string{"fix the login", "two extra -- real text"} {
		refused(t, "one name", dir, append([]string{"new", "--base", "main"}, strings.Fields(args)...)...)
	}
	for _, args := range [][]string{{"three", "--"}, {"three", "--", ""}, {"--", " ", "\n"}} {
		refused(t, "the first letter is empty", dir, append([]string{"new", "--base", "main"}, args...)...)
	}
	if voyages, err := voyage.Load(dir); err != nil || len(voyages) != 0 {
		t.Errorf("voyages: %+v, %v", voyages, err)
	}
}

func TestDefaultBase(t *testing.T) {
	// Without a remote a voyage starts from the branch the main checkout
	// is on, whatever it is called.
	dir := testkit.Repo(t)
	testkit.Git(t, dir, "branch", "-m", "trunk")
	must(t, dir, "init")
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	base := func(name string) string {
		t.Helper()
		must(t, dir, "new", name)
		v := find(t, dir, name)
		return v.Base
	}
	if got := base("a"); got != "trunk" {
		t.Errorf("without a remote: %s", got)
	}
	// With the branch on the remote, from the remote's copy.
	testkit.Remote(t, dir, "trunk")
	if got := base("b"); got != "origin/trunk" {
		t.Errorf("with the branch pushed: %s", got)
	}
	// With a default branch known for the remote, from that.
	testkit.Git(t, dir, "push", "-q", "origin", "trunk:stable")
	testkit.Git(t, dir, "remote", "set-head", "origin", "stable")
	if got := base("c"); got != "origin/stable" {
		t.Errorf("with the remote's default branch: %s", got)
	}
}

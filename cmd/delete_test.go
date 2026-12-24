package cmd

import (
	"path/filepath"
	"testing"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

func TestDelete(t *testing.T) {
	dir := testkit.Repo(t)
	fakeclaude.Install(t)
	must(t, dir, "init")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	for _, name := range []string{"group/one", "two"} {
		must(t, dir, "new", name, "--base", "main")
	}
	worktree := worktreeOf(t, dir, "group/one")
	one := find(t, dir, "group/one")
	folder := one.Folder

	// Only an archived voyage can go, and the refusal says which step
	// comes first.
	refused(t, "voyage group/one is open: pause it and archive it first", dir, "delete", "group/one", "--yes")
	must(t, dir, "pause", "group/one")
	refused(t, "voyage group/one is paused: archive it first", dir, "delete", "group/one", "--yes")
	refused(t, `no voyage "missing"`, dir, "delete", "missing")

	// The repo has no remote: only the commits that main does not have
	// count, not the whole history.
	testkit.Git(t, worktree, "commit", "-q", "--allow-empty", "-m", "work")
	testkit.Git(t, worktree, "commit", "-q", "--allow-empty", "-m", "more")
	must(t, dir, "archive", "group/one", "--yes")

	// It says what is lost, a line each, and anything but y deletes
	// nothing. Armada's own files are not named.
	for file, text := range map[string]string{
		filepath.Join(folder, "plan.md"):                               "plan",
		filepath.Join(folder, "shots", "a.txt"):                        "a picture",
		filepath.Join(folder, "locks", "voyage"):                       "",
		filepath.Join(folder, "letters", "admiral", "001-surveyor.md"): "fine",
	} {
		testkit.Write(t, file, text)
	}
	want := "Delete group/one for good? This goes:\n  - 2 commits that no other branch or tag has\n  - plan.md, shots/\n  - 1 letter [y/N] Nothing deleted.\n"
	says(t, want, dir, "delete", "group/one")
	if !testkit.Exists(folder) {
		t.Error("the folder went without a yes")
	}

	// What stays is named when there is any: the remote branch and the PR.
	testkit.Remote(t, dir, "group/one")
	if err := one.Change(func(v *voyage.Voyage) { v.PR = 8 }); err != nil {
		t.Fatal(err)
	}
	stdin = "n\n"
	want = "Delete group/one for good? This goes:\n  - plan.md, shots/\n  - 1 letter\nStays: the remote branch and PR #8. [y/N] Nothing deleted.\n"
	says(t, want, dir, "delete", "group/one")

	// With a yes: the branch and the folder go, and its group.
	stdin = "y\n"
	says(t, want[:len(want)-len("Nothing deleted.\n")]+"Voyage group/one deleted\n", dir, "delete", "group/one")
	for _, gone := range []string{worktree, folder} {
		if testkit.Exists(gone) {
			t.Errorf("%s is still there", gone)
		}
	}
	if out := testkit.Git(t, dir, "branch", "--list", "group/one"); out != "" {
		t.Errorf("the branch is still there: %s", out)
	}
	if out := testkit.Git(t, dir, "branch", "-r", "--list", "origin/group/one"); out == "" {
		t.Error("the remote branch went")
	}
	if _, err := voyage.Find(dir, "two"); err != nil {
		t.Errorf("the other voyage went: %v", err)
	}

	// Nothing to lose: one line, which says so, and what stays.
	testkit.Git(t, worktreeOf(t, dir, "two"), "commit", "-q", "--allow-empty", "-m", "more work")
	must(t, dir, "pause", "two")
	must(t, dir, "archive", "two", "-y")
	two := find(t, dir, "two")
	if q, err := deleteQuestion(dir, "two"); err != nil || q != "Delete two for good? This goes:\n  - 1 commit that no other branch or tag has" {
		t.Errorf("one commit: %q, %v", q, err)
	}
	testkit.Git(t, dir, "push", "-q", "origin", "two")
	if q, err := deleteQuestion(dir, "two"); err != nil || q != "Delete two for good? Nothing is lost. Stays: the remote branch." {
		t.Errorf("nothing lost: %q, %v", q, err)
	}
	// A worktree made again by hand in the folder keeps the folder: deleting
	// it would take the worktree too.
	testkit.Git(t, dir, "worktree", "add", "-q", two.WorktreePath(dir), "two")
	refused(t, "voyage two still has its worktree, in its folder", dir, "delete", "two", "-y")
	testkit.Git(t, dir, "worktree", "remove", two.WorktreePath(dir))
	// Git deletes no branch that a checkout is on, so the voyage stays.
	testkit.Git(t, dir, "switch", "-q", "two")
	refused(t, "voyage two's branch two is checked out in "+dir+": switch to another branch there first", dir, "delete", "two", "-y")
	testkit.Git(t, dir, "switch", "-q", "main")
	testkit.Git(t, dir, "branch", "-q", "-D", "two")
	testkit.Git(t, dir, "branch", "-q", "-r", "-D", "origin/two")
	if q, err := deleteQuestion(dir, "two"); err != nil || q != "Delete two for good? Nothing is lost." {
		t.Errorf("nothing at all: %q, %v", q, err)
	}
	says(t, "Voyage two deleted\n", dir, "delete", "two", "-y")
	if testkit.Exists(two.Folder) {
		t.Error("the folder is still there")
	}

	// status names Armada's worktrees that have no voyage, and only those:
	// in a voyage's folder and nowhere else.
	testkit.Git(t, dir, "worktree", "add", "-q", "-b", "x", filepath.Join(dir, ".armada", "worktrees", "lost"))
	testkit.Git(t, dir, "worktree", "add", "-q", "-b", "y", filepath.Join(dir, ".claude", "worktrees", "other"))
	testkit.Git(t, dir, "worktree", "add", "-q", "-b", "z", filepath.Join(dir, ".armada", "voyages", "gone", "worktree"))
	testkit.Git(t, dir, "worktree", "add", "-q", "-b", "w", filepath.Join(dir, ".armada", "voyages", "gone", "other"))
	want = "No voyages.\nWorktree without a voyage: " + filepath.Join(".armada", "voyages", "gone", "worktree") + "\n"
	says(t, want, dir, "status")
}

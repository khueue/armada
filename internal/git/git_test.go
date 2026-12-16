package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

// repo makes a git repo with one commit on main and returns its folder.
func repo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "first")
	return dir
}

// pushed gives the repo a remote, origin, that has its main.
func pushed(t *testing.T, dir string) {
	t.Helper()
	remote := t.TempDir()
	gitRun(t, remote, "init", "-q", "--bare")
	gitRun(t, dir, "remote", "add", "origin", remote)
	gitRun(t, dir, "push", "-q", "origin", "main")
}

func write(t *testing.T, file string) {
	t.Helper()
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckouts(t *testing.T) {
	dir := repo(t)
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(dir, ".armada", "worktrees", "w")
	if err := AddWorktree(dir, worktree, "work", "main"); err != nil {
		t.Fatal(err)
	}
	if got := gitRun(t, worktree, "branch", "--show-current"); got != "work" {
		t.Errorf("the worktree's branch: %s", got)
	}
	if err := AddWorktree(dir, filepath.Join(dir, "other"), "work", "main"); err == nil {
		t.Error("want an error for a branch that exists")
	}

	// The main checkout is the same from a folder and from a worktree; the
	// top level is the worktree's own.
	for _, from := range []string{dir, sub, worktree} {
		if got, err := MainCheckout(from); err != nil || got != dir {
			t.Errorf("main checkout from %s: %s, %v", from, got, err)
		}
	}
	for from, want := range map[string]string{dir: dir, sub: dir, worktree: worktree} {
		if got, err := Toplevel(from); err != nil || got != want {
			t.Errorf("top level from %s: %s, %v", from, got, err)
		}
	}
	if got, err := Worktrees(dir); err != nil || !slices.Equal(got, []string{dir, worktree}) {
		t.Errorf("worktrees: %v, %v", got, err)
	}

	outside := t.TempDir()
	if _, err := MainCheckout(outside); err == nil || err.Error() != "not in a git repository" {
		t.Errorf("main checkout outside a repo: %v", err)
	}
	if _, err := Toplevel(outside); err == nil || err.Error() != "not in a git repository" {
		t.Errorf("top level outside a repo: %v", err)
	}
	if _, err := Worktrees(outside); err == nil {
		t.Error("want an error for the worktrees outside a repo")
	}
}

func TestFetch(t *testing.T) {
	dir := repo(t)
	pushed(t, dir)
	head := func(ref string) string { return gitRun(t, dir, "rev-parse", ref) }

	// The remote gets a commit this repo no longer knows it has.
	first := head("main")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "second")
	gitRun(t, dir, "push", "-q", "origin", "main")
	second := head("main")
	gitRun(t, dir, "update-ref", "refs/remotes/origin/main", first)

	// A base that is no remote's branch is left as it is, a local branch
	// with a "/" in its name too.
	gitRun(t, dir, "branch", "group/local")
	for _, base := range []string{"main", "HEAD", "group/local"} {
		if err := Fetch(dir, base); err != nil {
			t.Errorf("fetch %s: %v", base, err)
		}
	}
	if got := head("origin/main"); got != first {
		t.Fatalf("a base that is no remote's was fetched: origin/main is %s", got)
	}

	// A remote's branch is brought up to date.
	if err := Fetch(dir, "origin/main"); err != nil {
		t.Fatal(err)
	}
	if got := head("origin/main"); got != second {
		t.Errorf("after the fetch origin/main is %s, want %s", got, second)
	}
	if err := Fetch(dir, "origin/missing"); err == nil {
		t.Error("want an error for a branch the remote does not have")
	}
	if err := Fetch(t.TempDir(), "origin/main"); err == nil {
		t.Error("want an error outside a repo")
	}
}

func TestBeforeRemoval(t *testing.T) {
	dir := repo(t)
	pushed(t, dir)
	worktree := filepath.Join(dir, ".armada", "worktrees", "w")
	if err := AddWorktree(dir, worktree, "work", "main"); err != nil {
		t.Fatal(err)
	}
	dirty := func() bool {
		t.Helper()
		is, err := Dirty(worktree)
		if err != nil {
			t.Fatal(err)
		}
		return is
	}
	unpushed := func() int {
		t.Helper()
		n, err := Unpushed(dir, "work")
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	// A new branch off what the remote has: clean, nothing to push, and
	// not on the remote itself.
	if dirty() || unpushed() != 0 || Pushed(dir, "work") {
		t.Errorf("a new worktree: dirty %v, unpushed %d, pushed %v", dirty(), unpushed(), Pushed(dir, "work"))
	}

	// A file git does not know makes it dirty, and git keeps the worktree.
	write(t, filepath.Join(worktree, "new.txt"))
	if !dirty() {
		t.Error("a new file does not make the worktree dirty")
	}
	if err := RemoveWorktree(dir, worktree); err == nil {
		t.Fatal("a dirty worktree was removed")
	}

	// Committed: clean, with commits no remote has. Pushed: none.
	gitRun(t, worktree, "add", ".")
	gitRun(t, worktree, "commit", "-q", "-m", "work")
	gitRun(t, worktree, "commit", "-q", "--allow-empty", "-m", "more")
	if dirty() || unpushed() != 2 {
		t.Errorf("committed: dirty %v, unpushed %d", dirty(), unpushed())
	}
	gitRun(t, worktree, "push", "-q", "origin", "work")
	if unpushed() != 0 || !Pushed(dir, "work") {
		t.Errorf("pushed: unpushed %d, pushed %v", unpushed(), Pushed(dir, "work"))
	}
	if _, err := Unpushed(dir, "missing"); err == nil {
		t.Error("want an error for a branch that does not exist")
	}
	if _, err := Dirty(filepath.Join(dir, "missing")); err == nil {
		t.Error("want an error for a worktree that does not exist")
	}

	if err := RemoveWorktree(dir, worktree); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(worktree); err == nil {
		t.Error("the worktree is still there")
	}
	if !HasBranch(dir, "work") {
		t.Error("the branch went with its worktree")
	}
}

func TestDiscardWorktree(t *testing.T) {
	dir := repo(t)
	// With whatever is in it.
	full := filepath.Join(dir, "full")
	if err := AddWorktree(dir, full, "full", "main"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(full, "new.txt"))
	if err := DiscardWorktree(dir, full); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(full); err == nil {
		t.Error("the worktree is still there")
	}

	// One whose folder went already is no error, and git forgets it.
	gone := filepath.Join(dir, "gone")
	if err := AddWorktree(dir, gone, "gone", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	if err := DiscardWorktree(dir, gone); err != nil {
		t.Errorf("a worktree that is gone already: %v", err)
	}
	if got, _ := Worktrees(dir); !slices.Equal(got, []string{dir}) {
		t.Errorf("worktrees: %v", got)
	}

	// A folder that is there and is no worktree stays, with an error.
	plain := filepath.Join(dir, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := DiscardWorktree(dir, plain); err == nil {
		t.Error("want an error for a folder that is no worktree")
	}
	if _, err := os.Stat(plain); err != nil {
		t.Error("a folder that is no worktree was removed")
	}
}

func TestBranches(t *testing.T) {
	dir := repo(t)
	gitRun(t, dir, "branch", "old")
	if !HasBranch(dir, "old") || HasBranch(dir, "new") {
		t.Fatal("has branch")
	}
	if err := RenameBranch(dir, "old", "group/new"); err != nil {
		t.Fatal(err)
	}
	if HasBranch(dir, "old") || !HasBranch(dir, "group/new") {
		t.Error("the branch was not renamed")
	}
	if err := RenameBranch(dir, "old", "other"); err == nil {
		t.Error("want an error for a branch that does not exist")
	}

	// A branch goes whether it is merged or not.
	gitRun(t, dir, "checkout", "-q", "group/new")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "not merged")
	gitRun(t, dir, "checkout", "-q", "main")
	if err := DeleteBranch(dir, "group/new"); err != nil {
		t.Fatal(err)
	}
	if HasBranch(dir, "group/new") {
		t.Error("the branch is still there")
	}
	if err := DeleteBranch(dir, "group/new"); err == nil {
		t.Error("want an error for a branch that does not exist")
	}
}

func TestIgnored(t *testing.T) {
	dir := repo(t)
	if err := os.Mkdir(filepath.Join(dir, ".armada"), 0o755); err != nil {
		t.Fatal(err)
	}
	if Ignored(dir, ".armada") {
		t.Error("ignored before anything says so")
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".armada/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !Ignored(dir, ".armada") {
		t.Error("not ignored with the folder in .gitignore")
	}
}

func TestDefaultBaseWithoutABranch(t *testing.T) {
	// A main checkout that is on no branch starts voyages where it is.
	dir := repo(t)
	gitRun(t, dir, "checkout", "-q", "--detach")
	if got := DefaultBase(dir); got != "HEAD" {
		t.Errorf("on no branch: %s", got)
	}
}

func TestMergeFile(t *testing.T) {
	original := "one\ntwo\nthree\nfour\nfive\n"
	// Changes in different places merge.
	merged, clean, err := MergeFile("one\ntwo\nthree\nfour\nfive\nsix\n", original, "ONE\ntwo\nthree\nfour\nfive\n")
	if err != nil || !clean || merged != "ONE\ntwo\nthree\nfour\nfive\nsix\n" {
		t.Errorf("a clean merge: %q, %v, %v", merged, clean, err)
	}
	// Changes to the same line do not, and no text with markers comes back.
	merged, clean, err = MergeFile("one\ntwo\nmine\nfour\nfive\n", original, "one\ntwo\ntheirs\nfour\nfive\n")
	if err != nil || clean || merged != "" {
		t.Errorf("a conflict: %q, %v, %v", merged, clean, err)
	}
	// The same change on both sides is no conflict.
	merged, clean, err = MergeFile("one\ntwo\nboth\nfour\nfive\n", original, "one\ntwo\nboth\nfour\nfive\n")
	if err != nil || !clean || merged != "one\ntwo\nboth\nfour\nfive\n" {
		t.Errorf("the same change twice: %q, %v, %v", merged, clean, err)
	}
	// Text that git will not merge is an error.
	if _, _, err := MergeFile("a\x00b", "c\x00d", "e\x00f"); err == nil {
		t.Error("binary texts: no error")
	}
}

// A tag with the branch's name makes git warn and take the bare name for
// the tag. The count is the branch's all the same.
func TestUnpushedWithATagOfTheSameName(t *testing.T) {
	dir := repo(t)
	pushed(t, dir)
	gitRun(t, dir, "checkout", "-q", "-b", "one")
	gitRun(t, dir, "tag", "one")
	if n, err := Unpushed(dir, "one"); err != nil || n != 0 {
		t.Errorf("nothing unpushed: %d, %v", n, err)
	}
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "more")
	if n, err := Unpushed(dir, "one"); err != nil || n != 1 {
		t.Errorf("one unpushed: %d, %v", n, err)
	}
}

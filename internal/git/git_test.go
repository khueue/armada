package git

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/khueue/armada/internal/testkit"
)

func TestCheckouts(t *testing.T) {
	dir := testkit.Repo(t)
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(dir, ".armada", "worktrees", "w")
	if err := AddWorktree(dir, worktree, "work", "main"); err != nil {
		t.Fatal(err)
	}
	if got := testkit.Git(t, worktree, "branch", "--show-current"); got != "work" {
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
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	head := func(ref string) string { return testkit.Git(t, dir, "rev-parse", ref) }

	// The remote gets a commit this repo no longer knows it has.
	first := head("main")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "second")
	testkit.Git(t, dir, "push", "-q", "origin", "main")
	second := head("main")
	testkit.Git(t, dir, "update-ref", "refs/remotes/origin/main", first)

	// A base that is no remote's branch is left as it is, a local branch
	// with a "/" in its name too.
	testkit.Git(t, dir, "branch", "group/local")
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
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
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
		n, err := OnlyOn(dir, "work")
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
	testkit.Write(t, filepath.Join(worktree, "new.txt"), "x")
	if !dirty() {
		t.Error("a new file does not make the worktree dirty")
	}
	if err := RemoveWorktree(dir, worktree); err == nil {
		t.Fatal("a dirty worktree was removed")
	}

	// Committed: clean, with commits no remote has. Pushed: none.
	testkit.Git(t, worktree, "add", ".")
	testkit.Git(t, worktree, "commit", "-q", "-m", "work")
	testkit.Git(t, worktree, "commit", "-q", "--allow-empty", "-m", "more")
	if dirty() || unpushed() != 2 {
		t.Errorf("committed: dirty %v, unpushed %d", dirty(), unpushed())
	}
	testkit.Git(t, worktree, "push", "-q", "origin", "work")
	if unpushed() != 0 || !Pushed(dir, "work") {
		t.Errorf("pushed: unpushed %d, pushed %v", unpushed(), Pushed(dir, "work"))
	}
	if _, err := OnlyOn(dir, "missing"); err == nil {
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
	dir := testkit.Repo(t)
	// With whatever is in it.
	full := filepath.Join(dir, "full")
	if err := AddWorktree(dir, full, "full", "main"); err != nil {
		t.Fatal(err)
	}
	testkit.Write(t, filepath.Join(full, "new.txt"), "x")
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
	dir := testkit.Repo(t)
	testkit.Git(t, dir, "branch", "old")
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
	testkit.Git(t, dir, "checkout", "-q", "group/new")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "not merged")
	testkit.Git(t, dir, "checkout", "-q", "main")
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
	dir := testkit.Repo(t)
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
	dir := testkit.Repo(t)
	testkit.Git(t, dir, "checkout", "-q", "--detach")
	if got := DefaultBase(dir); got != "HEAD" {
		t.Errorf("on no branch: %s", got)
	}
}

// The local default branch is the local copy of the remote's default one,
// where there is one, and otherwise what DefaultBase says.
func TestLocalDefault(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Git(t, dir, "checkout", "-q", "-b", "feature/x")
	if got := LocalDefault(dir); got != "feature/x" {
		t.Errorf("without a remote: %s", got)
	}
	testkit.Remote(t, dir, "main")
	if KnowsDefault(dir) {
		t.Error("the default branch known without origin/HEAD")
	}
	testkit.Git(t, dir, "remote", "set-head", "origin", "main")
	if !KnowsDefault(dir) {
		t.Error("the default branch not known with origin/HEAD")
	}
	if got := LocalDefault(dir); got != "main" {
		t.Errorf("with a local copy: %s", got)
	}
	testkit.Git(t, dir, "push", "-q", "origin", "main:stable")
	testkit.Git(t, dir, "remote", "set-head", "origin", "stable")
	if got := LocalDefault(dir); got != "origin/stable" {
		t.Errorf("without a local copy: %s", got)
	}
	// A branch whose name has a slash in it is no remote's.
	testkit.Git(t, dir, "remote", "set-head", "origin", "--delete")
	testkit.Git(t, dir, "remote", "remove", "origin")
	testkit.Git(t, dir, "branch", "x")
	if got := LocalDefault(dir); got != "feature/x" {
		t.Errorf("a branch with a slash: %s", got)
	}
}

// CurrentBranch names the branch a checkout is on, and none when HEAD is
// detached.
func TestCurrentBranch(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Git(t, dir, "checkout", "-q", "-b", "fix/typo")
	if got := CurrentBranch(dir); got != "fix/typo" {
		t.Errorf("on a branch: %q", got)
	}
	testkit.Git(t, dir, "checkout", "-q", "--detach")
	if got := CurrentBranch(dir); got != "" {
		t.Errorf("detached: %q", got)
	}
}

// Ahead counts what the branch has and its base lacks, also with a tag of
// the branch's name.
func TestAhead(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Git(t, dir, "branch", "one")
	testkit.Git(t, dir, "tag", "one")
	if n, err := Ahead(dir, "main", "one"); err != nil || n != 0 {
		t.Errorf("nothing of its own: %d, %v", n, err)
	}
	testkit.Git(t, dir, "checkout", "-q", "one")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "more")
	if n, err := Ahead(dir, "main", "one"); err != nil || n != 1 {
		t.Errorf("one of its own: %d, %v", n, err)
	}
	if _, err := Ahead(dir, "missing", "one"); err == nil {
		t.Error("a base that is not there: no error")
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
func TestOnlyOnWithATagOfTheSameName(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	testkit.Git(t, dir, "checkout", "-q", "-b", "one")
	testkit.Git(t, dir, "tag", "one")
	if n, err := OnlyOn(dir, "one"); err != nil || n != 0 {
		t.Errorf("nothing of its own: %d, %v", n, err)
	}
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "more")
	if n, err := OnlyOn(dir, "one"); err != nil || n != 1 {
		t.Errorf("one of its own: %d, %v", n, err)
	}
}

// Without a remote, what counts is the commits that no other branch or tag
// has, not the whole history.
func TestOnlyOnWithoutARemote(t *testing.T) {
	dir := testkit.Repo(t)
	count := func(branch string) int {
		t.Helper()
		n, err := OnlyOn(dir, branch)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	commit := func(branch, message string) {
		t.Helper()
		testkit.Git(t, dir, "checkout", "-q", branch)
		testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", message)
	}

	// A new branch at main's tip has nothing of its own.
	testkit.Git(t, dir, "branch", "work")
	if n := count("work"); n != 0 {
		t.Errorf("at main's tip: %d", n)
	}

	// Two commits past main count, not main's.
	commit("work", "one")
	commit("work", "two")
	if n := count("work"); n != 2 {
		t.Errorf("2 commits past main: %d", n)
	}

	// Merged into main by fast-forward: nothing of its own.
	testkit.Git(t, dir, "checkout", "-q", "main")
	testkit.Git(t, dir, "merge", "-q", "--ff-only", "work")
	if n := count("work"); n != 0 {
		t.Errorf("fast-forwarded into main: %d", n)
	}

	// Merged into main by a merge commit: nothing of its own.
	commit("main", "on main")
	commit("work", "three")
	testkit.Git(t, dir, "checkout", "-q", "main")
	testkit.Git(t, dir, "merge", "-q", "--no-ff", "-m", "merge", "work")
	if n := count("work"); n != 0 {
		t.Errorf("merged into main: %d", n)
	}

	// A branch whose name is a prefix of another's counts only its own.
	testkit.Git(t, dir, "branch", "fe")
	testkit.Git(t, dir, "branch", "feat")
	commit("feat", "feat")
	commit("fe", "fe")
	if fe, feat := count("fe"), count("feat"); fe != 1 || feat != 1 {
		t.Errorf("fe and feat: %d and %d", fe, feat)
	}

	// A commit that only a tag keeps is not counted: a tag on the tip keeps
	// all of the branch's commits.
	commit("fe", "tagged")
	if n := count("fe"); n != 2 {
		t.Errorf("before the tag: %d", n)
	}
	testkit.Git(t, dir, "tag", "kept")
	if n := count("fe"); n != 0 {
		t.Errorf("tagged: %d", n)
	}
}

func TestWorkIn(t *testing.T) {
	dir := testkit.Repo(t)
	work := func(want Work) {
		t.Helper()
		if got, err := WorkIn(dir); err != nil || got != want {
			t.Errorf("got %+v, %v, want %+v", got, err, want)
		}
	}
	// Without a remote the commits are left out: each would count.
	testkit.Write(t, filepath.Join(dir, "a.txt"), "a")
	testkit.Git(t, dir, "add", "a.txt")
	testkit.Git(t, dir, "commit", "-q", "-m", "more")
	work(Work{})

	// The status leaves the index alone, though its record of a file is
	// out of date: it takes no lock that an agent's git add would meet.
	index := filepath.Join(dir, ".git", "index")
	before, _ := os.Stat(index)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "a.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	work(Work{})
	if after, _ := os.Stat(index); !after.ModTime().Equal(before.ModTime()) {
		t.Error("the status wrote the index")
	}

	// A branch without an upstream counts what no remote has, and one with
	// it what is ahead of it. Changed and new files count alike.
	testkit.Remote(t, dir, "main")
	work(Work{Pushed: true})
	testkit.Write(t, filepath.Join(dir, "new.txt"), "new")
	testkit.Write(t, filepath.Join(dir, "a.txt"), "changed")
	testkit.Git(t, dir, "branch", "-q", "--set-upstream-to", "origin/main")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "ahead")
	work(Work{Uncommitted: 2, Unpushed: 1, Pushed: true})

	// A detached head leaves the commits out.
	testkit.Git(t, dir, "checkout", "-q", "--detach")
	work(Work{Uncommitted: 2})

	if _, err := WorkIn(filepath.Join(dir, "missing")); err == nil {
		t.Error("a folder that is not there")
	}
	// git that takes too long is given up.
	workLimit = time.Nanosecond
	t.Cleanup(func() { workLimit = 10 * time.Second })
	if _, err := WorkIn(dir); err == nil {
		t.Error("no time limit")
	}
}

// A branch without an upstream counts the commits no remote has, also those
// another local branch has: they are not pushed, though deleting the branch
// would not lose them.
func TestWorkInCountsWhatNoRemoteHas(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	testkit.Git(t, dir, "checkout", "-q", "-b", "work")
	testkit.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "mine")
	testkit.Git(t, dir, "branch", "copy")
	if got, err := WorkIn(dir); err != nil || got != (Work{Unpushed: 1, Pushed: true}) {
		t.Errorf("work: %+v, %v", got, err)
	}
	if n, err := OnlyOn(dir, "work"); err != nil || n != 0 {
		t.Errorf("only on the branch: %d, %v", n, err)
	}
}

// A branch that was never committed on has nothing that is not pushed, and
// nothing that is: it is told apart from one whose commits are pushed.
func TestWorkInTellsNoCommitsFromAllPushed(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	work := func(what string, want Work) {
		t.Helper()
		if got, err := WorkIn(dir); err != nil || got != want {
			t.Errorf("%s: got %+v, %v, want %+v", what, got, err, want)
		}
	}
	// A new branch stands on its base, with or without it as its upstream.
	testkit.Git(t, dir, "checkout", "-q", "-b", "api/work")
	work("a new branch", Work{Pushed: true, NoCommits: true})
	testkit.Git(t, dir, "branch", "-q", "--set-upstream-to", "origin/main")
	testkit.Write(t, filepath.Join(dir, "new.txt"), "new")
	work("a new branch that follows its base", Work{Uncommitted: 1, Pushed: true, NoCommits: true})

	// A commit is not pushed, and then it is.
	testkit.Git(t, dir, "add", "new.txt")
	testkit.Git(t, dir, "commit", "-q", "-m", "mine")
	work("a commit", Work{Unpushed: 1, Pushed: true})
	testkit.Git(t, dir, "push", "-q", "-u", "origin", "api/work")
	work("a commit that is pushed", Work{Pushed: true})
}

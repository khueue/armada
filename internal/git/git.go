// Package git holds the git commands Armada calls.
package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MainCheckout returns the root of the repo's main checkout, whatever folder
// or worktree of the repo dir is in.
func MainCheckout(dir string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("not in a git repository")
	}
	return filepath.Dir(strings.TrimSpace(string(out))), nil
}

// Toplevel returns the root of the checkout or worktree dir is in.
func Toplevel(dir string) (string, error) {
	out, err := run(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("not in a git repository")
	}
	return out, nil
}

// Fetch updates base when it names a branch of a remote, such as
// "origin/main". Any other base is left as it is.
func Fetch(root, base string) error {
	remote, branch, ok := strings.Cut(base, "/")
	if !ok {
		return nil
	}
	remotes, err := run(root, "remote")
	if err != nil {
		return err
	}
	if !slices.Contains(strings.Fields(remotes), remote) {
		return nil
	}
	_, err = run(root, "fetch", remote, branch)
	return err
}

// AddWorktree creates a worktree at path, on a new branch from base.
func AddWorktree(root, path, branch, base string) error {
	_, err := run(root, "worktree", "add", "-b", branch, path, base)
	return err
}

// AddWorktreeOn creates a worktree at path, on a branch that exists. A
// worktree that git still lists there, though its folder is gone, is
// forgotten first.
func AddWorktreeOn(root, path, branch string) error {
	if _, err := run(root, "worktree", "prune"); err != nil {
		return err
	}
	_, err := run(root, "worktree", "add", path, branch)
	return err
}

// CheckedOut returns the worktree, the main checkout among them, that has
// the branch checked out, or "" when none has.
func CheckedOut(root, branch string) (string, error) {
	if _, err := run(root, "worktree", "prune"); err != nil {
		return "", err
	}
	out, err := run(root, "worktree", "list", "--porcelain")
	if err != nil {
		return "", err
	}
	path := ""
	for line := range strings.SplitSeq(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			path = p
		}
		if line == "branch refs/heads/"+branch {
			return path, nil
		}
	}
	return "", nil
}

// IgnoredFiles lists what git ignores in the worktree, as git status does:
// a folder that is ignored whole is one entry, with a "/" at its end.
func IgnoredFiles(worktree string) ([]string, error) {
	out, err := run(worktree, "status", "--porcelain", "--ignored")
	if err != nil {
		return nil, err
	}
	var files []string
	for line := range strings.SplitSeq(out, "\n") {
		if file, ok := strings.CutPrefix(line, "!! "); ok {
			files = append(files, file)
		}
	}
	return files, nil
}

// run returns what git writes to standard output. Its warnings go to
// standard error, and are no part of an answer.
func run(dir string, args ...string) (string, error) {
	return runIn(context.Background(), dir, args...)
}

// runIn is run, given up when the context ends.
func runIn(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		said := strings.TrimSpace(stderr.String())
		if said == "" {
			said = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), said)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// Dirty says whether the worktree has changes that are not committed.
func Dirty(worktree string) (bool, error) {
	out, err := run(worktree, "status", "--porcelain")
	return out != "", err
}

// OnlyOn counts the commits that the branch has and no other branch, remote
// branch or tag has: what deleting the branch would lose. The branch is
// named in full, as git takes a bare name for a tag when there is one. The
// exclude takes the short name, as --branches matches it against that.
func OnlyOn(root, branch string) (int, error) {
	out, err := run(root, "rev-list", "--count", "refs/heads/"+branch,
		"--not", "--exclude="+branch, "--branches", "--remotes", "--tags")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

// RemoveWorktree removes a worktree. Git refuses when it has changes.
func RemoveWorktree(root, path string) error {
	_, err := run(root, "worktree", "remove", path)
	return err
}

// DiscardWorktree removes a worktree with whatever is in it. A worktree
// that is gone already is no error.
func DiscardWorktree(root, path string) error {
	if _, err := run(root, "worktree", "remove", "--force", path); err != nil {
		if _, gone := os.Stat(path); gone == nil {
			return err
		}
	}
	_, err := run(root, "worktree", "prune")
	return err
}

// HasBranch says whether the repo has a local branch with this name.
func HasBranch(root, branch string) bool {
	_, err := run(root, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	return err == nil
}

// DeleteBranch deletes a local branch, merged or not.
func DeleteBranch(root, branch string) error {
	_, err := run(root, "branch", "-D", branch)
	return err
}

// Worktrees lists the folders of the repo's worktrees.
func Worktrees(root string) ([]string, error) {
	out, err := run(root, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var paths []string
	for line := range strings.SplitSeq(out, "\n") {
		if path, ok := strings.CutPrefix(line, "worktree "); ok {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// Ignored says whether git ignores the path in the repo.
func Ignored(root, path string) bool {
	_, err := run(root, "check-ignore", "-q", path)
	return err == nil
}

// RenameBranch renames a local branch.
func RenameBranch(root, from, to string) error {
	_, err := run(root, "branch", "-m", from, to)
	return err
}

// Pushed says whether a remote has a branch with this name, as far as the
// repo knows without asking the remote.
func Pushed(root, branch string) bool {
	out, err := run(root, "for-each-ref", "--format=%(refname)", "refs/remotes/*/"+branch)
	return err == nil && out != ""
}

// DefaultBase says what a new branch starts from when the user names
// nothing: the default branch of the remote "origin"; without that, the
// remote's copy of the branch the main checkout is on; without a remote,
// that branch itself.
func DefaultBase(root string) string {
	if head, err := run(root, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil && head != "" {
		return head
	}
	current, err := run(root, "branch", "--show-current")
	if err != nil || current == "" {
		return "HEAD"
	}
	if _, err := run(root, "show-ref", "--verify", "--quiet", "refs/remotes/origin/"+current); err == nil {
		return "origin/" + current
	}
	return current
}

// KnowsDefault says whether the repo knows the remote's default branch,
// from origin/HEAD. Without it DefaultBase is a guess: the branch the main
// checkout is on.
func KnowsDefault(root string) bool {
	_, err := run(root, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD")
	return err == nil
}

// LocalDefault says what the default branch is here: the local branch that
// DefaultBase is the remote's copy of, when there is one, and otherwise
// DefaultBase itself, which may be no local branch. It is a quick voyage's
// base unless another is given, and what it lands on.
func LocalDefault(root string) string {
	base := DefaultBase(root)
	remote, branch, ok := strings.Cut(base, "/")
	if !ok || !HasBranch(root, branch) {
		return base
	}
	if !HasRemote(root, remote) {
		return base
	}
	return branch
}

// HasRemote says whether the repo has a remote with this name.
func HasRemote(root, name string) bool {
	remotes, err := run(root, "remote")
	return err == nil && slices.Contains(strings.Fields(remotes), name)
}

// CurrentBranch says which branch the checkout in dir is on, or "" when it
// is on none, as when HEAD is detached.
func CurrentBranch(dir string) string {
	out, err := run(dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return ""
	}
	return out
}

// Ahead counts the commits that the branch has and base lacks. The branch is
// named in full, as git takes a bare name for a tag when there is one.
func Ahead(root, base, branch string) (int, error) {
	out, err := run(root, "--no-optional-locks", "rev-list", "--count", "refs/heads/"+branch, "--not", base, "--")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

// MergeFile brings the changes between original and theirs into ours, as a
// three-way merge of text does, and says whether that went without a
// conflict. The merged text is "" when it did not.
func MergeFile(ours, original, theirs string) (merged string, clean bool, err error) {
	dir, err := os.MkdirTemp("", "armada-merge-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(dir)
	files := make([]string, 3)
	for i, text := range []string{ours, original, theirs} {
		files[i] = filepath.Join(dir, []string{"ours", "original", "theirs"}[i])
		if err := os.WriteFile(files[i], []byte(text), 0o644); err != nil {
			return "", false, err
		}
	}
	// It exits with the number of conflicts, and with more than 127 when
	// it could not merge at all.
	out, err := exec.Command("git", "merge-file", "-p", files[0], files[1], files[2]).Output()
	if exit, failed := errors.AsType[*exec.ExitError](err); failed {
		if exit.ExitCode() > 0 && exit.ExitCode() <= 127 {
			return "", false, nil
		}
		return "", false, fmt.Errorf("git merge-file: %s", strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return "", false, err
	}
	return string(out), true, nil
}

// Work is the state of a worktree's work: how many files have changes that
// are not committed, and how many of its branch's commits are not pushed.
// Pushed says whether the second is known. NoCommits says that the branch
// has no commit of its own: none that only it and its own remote branch
// have. Nothing of such a branch is pushed, though none of its commits is
// missing from a remote.
type Work struct {
	Uncommitted int
	Unpushed    int
	Pushed      bool
	NoCommits   bool
}

// workLimit is how long WorkIn waits for git.
var workLimit = 10 * time.Second

// WorkIn reads a worktree's work with one status command, and one more for
// a branch with nothing to push, see own. A branch with an
// upstream counts its commits ahead of it. A branch without one counts its
// commits that no remote has, with a second command, which the status says
// nothing of; in a repo without a remote that would be its whole history,
// so the commits are left out, as they are for a branch on no commit or a
// detached head. Neither command takes git's optional locks, so an agent's
// git add or commit at the same time does not fail on the index's lock.
// Each gives up after a while.
func WorkIn(worktree string) (Work, error) {
	ctx, cancel := context.WithTimeout(context.Background(), workLimit)
	defer cancel()
	out, err := runIn(ctx, worktree, "--no-optional-locks", "status", "--porcelain=v2", "--branch")
	if err != nil {
		return Work{}, err
	}
	var w Work
	head, upstream := "", false
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case line == "":
		case strings.HasPrefix(line, "# branch.head "):
			head = strings.TrimPrefix(line, "# branch.head ")
		case strings.HasPrefix(line, "# branch.upstream "):
			upstream = true
		case strings.HasPrefix(line, "# branch.ab "):
			var ahead, behind int
			if _, err := fmt.Sscanf(line, "# branch.ab +%d -%d", &ahead, &behind); err == nil {
				w.Unpushed, w.Pushed = ahead, true
			}
		case strings.HasPrefix(line, "#"):
		default:
			w.Uncommitted++
		}
	}
	if head == "" || head == "(detached)" {
		return w, nil
	}
	if !upstream {
		if remotes, err := runIn(ctx, worktree, "remote"); err != nil || remotes == "" {
			return w, nil
		}
		if n, err := onNoRemote(ctx, worktree, head); err == nil {
			w.Unpushed, w.Pushed = n, true
		}
	}
	// Nothing not pushed is said of a branch that was never committed on
	// too: a third command tells the two apart.
	if w.Pushed && w.Unpushed == 0 {
		if n, err := own(ctx, worktree, head); err == nil {
			w.NoCommits = n == 0
		}
	}
	return w, nil
}

// own counts the branch's commits that no remote has but in the branch's own
// remote branch: none for a branch that was never committed on, which still
// stands on its base. It takes none of git's optional locks.
func own(ctx context.Context, worktree, branch string) (int, error) {
	out, err := runIn(ctx, worktree, "--no-optional-locks", "rev-list", "--count", "refs/heads/"+branch,
		"--not", "--exclude=*/"+branch, "--remotes")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

// onNoRemote counts the branch's commits that no remote has, whatever other
// local branches or tags have them: what is not pushed. OnlyOn counts what
// deleting the branch loses, which is another thing. It takes none of git's
// optional locks.
func onNoRemote(ctx context.Context, worktree, branch string) (int, error) {
	out, err := runIn(ctx, worktree, "--no-optional-locks", "rev-list", "--count", "refs/heads/"+branch, "--not", "--remotes")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

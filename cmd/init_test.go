package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/update"
	"github.com/khueue/armada/internal/version"
)

func TestOutsideARepoAndWithoutInit(t *testing.T) {
	commands := [][]string{
		{},
		{"status"},
		{"new", "x"},
		{"open", "x"},
		{"pause", "x"},
		{"resume", "x"},
		{"archive", "x"},
		{"delete", "x"},
		{"send", "surveyor", "-"},
		{"inbox"},
		{"stop", "surveyor"},
		{"wait"},
		{"rename", "x"},
		{"pr", "1"},
		{"role", "edit"},
	}
	fakeclaude.Install(t)
	fakerex.Install(t) // "open" asks for Rex before anything else

	// Outside a git repository nothing runs, init and guide included.
	outside := t.TempDir()
	for _, args := range slices.Concat(commands, [][]string{{"init"}, {"guide"}, {"role", "ls"}}) {
		refused(t, "not in a git repository", outside, args...)
	}

	// In a repo without .armada every command says to run init, but for
	// the screen, which offers to set one up: see TestFirstRun.
	dir := testkit.Repo(t)
	for _, args := range append(commands[1:], []string{"guide"}) {
		refused(t, "armada init", dir, args...)
	}
	if out, err := armada(t, dir, "role", "ls"); err != nil || !strings.HasPrefix(out, "No roles: `armada init`") {
		t.Errorf("role ls without init: %q, %v", out, err)
	}
	if testkit.Exists(filepath.Join(dir, folder.Name)) {
		t.Error("a command other than init made .armada")
	}
}

func TestInit(t *testing.T) {
	// Git ignores the folder by a file inside it, that file included, and the
	// repo's own .gitignore is left as it is.
	dir := testkit.Repo(t)
	testkit.Write(t, filepath.Join(dir, ".gitignore"), "bin/")
	testkit.Git(t, dir, "add", ".gitignore")
	testkit.Git(t, dir, "commit", "-q", "-m", "ignore")
	for range 2 {
		must(t, dir, "init")
	}
	ignore := filepath.Join(dir, folder.Name, ".gitignore")
	if got := testkit.Read(t, ignore); got != "*\n" {
		t.Errorf(".armada/.gitignore: %q", got)
	}
	if got := testkit.Git(t, dir, "status", "--porcelain"); got != "" {
		t.Errorf("git status after init: %q", got)
	}
	fakeclaude.Install(t)
	says(t, "No voyages.\n", dir, "status")

	// One that the user has changed, to check in the roles, stays, and git
	// then sees the roles and that file alone.
	testkit.Write(t, ignore, "/voyages/\n/internal/\n")
	must(t, dir, "init")
	if got := testkit.Read(t, ignore); got != "/voyages/\n/internal/\n" {
		t.Errorf("a changed .armada/.gitignore: %q", got)
	}
	if got := testkit.Git(t, dir, "status", "--porcelain"); got != "?? .armada/" {
		t.Errorf("git status with the roles shared: %q", got)
	}
	testkit.Git(t, dir, "add", ".")
	for file := range strings.SplitSeq(testkit.Git(t, dir, "diff", "--cached", "--name-only"), "\n") {
		if file != ".armada/.gitignore" && !strings.HasPrefix(file, ".armada/roles/") {
			t.Errorf("git would check in %s", file)
		}
	}
}

// firstLayout turns the repo's folder into one of the first layout, as a
// build from before internal/ left it.
func firstLayout(t *testing.T, dir string) {
	t.Helper()
	top := filepath.Join(dir, folder.Name)
	internal := folder.Internal(dir)
	testkit.Write(t, filepath.Join(top, "armada.json"), strings.Replace(testkit.Read(t, filepath.Join(internal, "armada.json")), `"layout": 2`, `"layout": 1`, 1))
	if err := os.Rename(update.DefaultsDir(dir), filepath.Join(top, "defaults")); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{internal, filepath.Join(top, ".gitignore")} {
		if err := os.RemoveAll(gone); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOlderLayout(t *testing.T) {
	dir, worktree := started(t, "one")
	firstLayout(t, dir)
	// Every command but init stops, wherever it is run, and changes nothing.
	for _, args := range [][]string{{"status"}, {"new", "x"}, {"guide"}, {"role", "ls"}, {"governor"}, {"pause", "one"}, {"inbox"}, {"wait"}} {
		for _, from := range []string{dir, worktree} {
			refused(t, "`.armada/` has an older layout. The user must start `armada`, or run `armada init`", from, args...)
		}
	}
	if testkit.Exists(folder.Internal(dir)) {
		t.Error("a command other than init moved the folder")
	}
	// init moves it, says so once, and the voyage is as it was.
	says(t, "Moved .armada to the new layout.\n.armada is ready in "+dir+"\n", dir, "init")
	says(t, ".armada is ready in "+dir+"\n", dir, "init")
	if !strings.Contains(must(t, dir, "status"), "one") {
		t.Error("the voyage is gone")
	}
	// The screen takes the same path, also from a voyage's worktree.
	firstLayout(t, dir)
	t.Chdir(worktree)
	root, first, err := updatedRoot()
	if err != nil || root != dir {
		t.Fatalf("the screen's way in: %q, %v", root, err)
	}
	if _, err := repoRoot(); err != nil {
		t.Errorf("after it: %v", err)
	}
	// Its first news is of that update, and the next are asked for anew.
	asked := 0
	told := after(first, func() (string, error) { asked++; return "anew", nil })
	if line, err := told(); err != nil || line != "" || asked != 0 {
		t.Errorf("the first news: %q, %v, asked for %d times", line, err, asked)
	}
	for want := 1; want < 3; want++ {
		if line, err := told(); err != nil || line != "anew" || asked != want {
			t.Errorf("the next news: %q, %v, asked for %d times", line, err, asked)
		}
	}

	// A move that fails leaves nothing to show: the screen stops with what
	// went wrong, and not with what an agent would be told.
	firstLayout(t, dir)
	inTheWay := filepath.Join(dir, folder.Name, "internal", "governor.json", "x")
	testkit.Write(t, filepath.Join(dir, folder.Name, "governor.json"), "{}")
	testkit.Write(t, inTheWay, "")
	if _, _, err := updatedRoot(); err == nil || !strings.Contains(err.Error(), "moving .armada from layout 1") {
		t.Errorf("a move that fails: %v", err)
	}
	if err := os.RemoveAll(filepath.Dir(inTheWay)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := updatedRoot(); err != nil {
		t.Errorf("once it can: %v", err)
	}
}

func TestVersion(t *testing.T) {
	// The command and the flag say the same: the build's version, which a
	// test's build does not carry.
	for _, args := range [][]string{{"version"}, {"--version"}} {
		if out, err := armada(t, t.TempDir(), args...); err != nil || out != version.String()+"\n" || out == "\n" {
			t.Errorf("%v: %q, %v", args, out, err)
		}
	}
}

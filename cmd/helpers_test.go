package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fake"
	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakegh"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestMain(m *testing.M) {
	fakeclaude.RunIfInvoked()
	fakerex.RunIfInvoked()
	fakegh.RunIfInvoked()
	os.Unsetenv("REX_BLOCK") // tests are outside Rex unless they install the fake
	// The tests may be run by an agent, whose session is none of theirs.
	os.Unsetenv(claude.SessionEnv)
	waitEvery, voyage.Grace, askerWait = time.Millisecond, 0, 0
	besideWithin = time.Minute // a slow machine is no Rex that hangs
	// A test that needs a second process runs itself as armada.
	if filepath.Base(os.Args[0]) == "armada" {
		if err := Execute(); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		return
	}
	remove := fake.Shadow("claude", "rex", "gh")
	code := m.Run()
	remove()
	os.Exit(code)
}

// stdin is what the next command reads.
var stdin string

// armada runs a command in dir and returns what it printed.
func armada(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	t.Chdir(dir)
	resetFlags(rootCmd)
	rootCmd.SetIn(strings.NewReader(stdin))
	stdin = ""
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetArgs(args)
	err := Execute()
	return out.String(), err
}

// resetFlags gives the flags of the command, and of those under it, their
// defaults again: the commands are the same from one run to the next.
func resetFlags(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.Init(cmd.Name(), pflag.ContinueOnError) // forgets where "--" was
	flags.VisitAll(func(f *pflag.Flag) {
		_ = f.Value.Set(f.DefValue)
		f.Changed = false
	})
	for _, sub := range cmd.Commands() {
		resetFlags(sub)
	}
}

// must runs a command that has to work, and returns what it printed.
func must(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := armada(t, dir, args...)
	if err != nil {
		t.Fatalf("armada %v: %v", args, err)
	}
	return out
}

// says runs a command that has to work and print just this.
func says(t *testing.T, want, dir string, args ...string) {
	t.Helper()
	if out, err := armada(t, dir, args...); err != nil || out != want {
		t.Errorf("armada %v: %q, %v, want %q", args, out, err, want)
	}
}

// refused runs a command that has to fail with an error that holds this.
func refused(t *testing.T, want, dir string, args ...string) {
	t.Helper()
	if _, err := armada(t, dir, args...); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("armada %v: %v, want an error with %q", args, err, want)
	}
}

// find returns the named voyage.
func find(t *testing.T, dir, name string) voyage.Voyage {
	t.Helper()
	v, err := voyage.Find(dir, name)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// worktreeOf returns the folder of the named voyage's worktree.
func worktreeOf(t *testing.T, dir, name string) string {
	t.Helper()
	return find(t, dir, name).WorktreePath(dir)
}

// What a session looks like, for fakeclaude.SetSessions.
const (
	done    = fakeclaude.Done
	busy    = fakeclaude.Busy
	asking  = fakeclaude.Asking
	waiting = fakeclaude.Waiting
	stopped = fakeclaude.Stopped
	ended   = fakeclaude.Ended
)

// errOutput collects what the test's commands write to standard error.
func errOutput(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	rootCmd.SetErr(&buf)
	t.Cleanup(func() { rootCmd.SetErr(nil) })
	return &buf
}

// started makes a repo with one voyage, its admiral's session listed, and
// returns the repo's folder and the voyage's worktree.
func started(t *testing.T, name string) (dir, worktree string) {
	t.Helper()
	dir = testkit.Repo(t)
	must(t, dir, "init")
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	must(t, dir, "new", name, "--base", "main")
	return dir, worktreeOf(t, dir, name)
}

// write has the admiral send a role of the worktree's voyage a letter, and
// returns what Armada did with the one it is to.
func write(t *testing.T, worktree, to string) string {
	t.Helper()
	root, err := git.MainCheckout(worktree)
	if err != nil {
		t.Fatal(err)
	}
	v, err := voyage.ForWorktree(root, worktree)
	if err != nil {
		t.Fatal(err)
	}
	was := os.Getenv(claude.SessionEnv)
	os.Setenv(claude.SessionEnv, v.Agents["admiral"].SessionID)
	defer os.Setenv(claude.SessionEnv, was)
	stdin = "do it\n"
	out := must(t, worktree, "send", to, "-")
	_, did, _ := strings.Cut(out, "\n")
	return did
}

// by makes the next commands run by the session with the given short id, or
// by nobody's for "".
func by(t *testing.T, id string) {
	t.Helper()
	if id != "" {
		id += "-full"
	}
	t.Setenv(claude.SessionEnv, id)
}

// beside is the tab that holds the pane Armada runs in and the given panes,
// each written as id=label.
func beside(panes ...string) string {
	return fakerex.Tab("w", append([]string{"test=shell"}, panes...)...)
}

// What Armada asks Rex to find panes by their labels, and to find the tab it
// runs in.
const (
	everySession = "ls --json\nwindow ls -s session:s1 --json\nwindow ls -s session:s2 --json\n"
	ownTab       = "window ls -s block:test --json\n"
)

// closed is what Armada asks Rex to close the panes.
func closed(panes ...string) string {
	asked := ""
	for _, pane := range panes {
		asked += "block close -s " + pane + " " + pane + "\n"
	}
	return asked
}

// focused is what Armada asks Rex to focus the pane.
func focused(pane string) string {
	return "focus -s " + pane + " " + pane + "\n"
}

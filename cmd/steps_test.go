package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

// process runs a command as a process of its own, as from another terminal,
// and returns what it printed.
func process(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	armada := filepath.Join(t.TempDir(), "armada")
	if err := os.Symlink(self, armada); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(armada, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Two steps of one voyage are never taken at once, also not by two processes:
// whichever comes second is refused, and says why. Each first step is held in
// the middle, by the call of claude it makes there.
func TestOneStepAtATime(t *testing.T) {
	all := []string{"pause", "resume", "archive", "forget", "delete"}
	for _, c := range []struct {
		name   string
		before [][]string // what brings the voyage to where the step starts
		step   []string
		at     string // the call of claude that the step is held in
		fails  bool   // the call then fails
		state  string // the voyage's after it
	}{
		{"archive", [][]string{{"pause", "one"}}, []string{"archive", "one", "--yes"}, "rm", false, voyage.Archived},
		{"resume", [][]string{{"pause", "one"}}, []string{"resume", "one"}, "--bg", false, voyage.Open},
		{"resume of an archived one", [][]string{{"pause", "one"}, {"archive", "one", "--yes"}}, []string{"resume", "one"}, "--bg", false, voyage.Open},
		// A pause that fails opens the voyage again.
		{"failed pause", nil, []string{"pause", "one"}, "rm", true, voyage.Open},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, worktree := started(t, "one")
			t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
			fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
			write(t, worktree, "scribe")
			for _, args := range c.before {
				must(t, dir, args...)
				fakeclaude.SetSessions(t)
			}
			if c.fails {
				t.Setenv(fakeclaude.FailEnv, c.at)
			}
			held, release := fakeclaude.Hold(t, c.at)
			t.Chdir(dir)
			first := make(chan error, 1)
			go func() {
				_, err := process(t, dir, c.step...)
				first <- err
			}()
			held()
			for _, step := range all {
				args := []string{step, "one"}
				if step == "archive" || step == "delete" {
					args = append(args, "--yes")
				}
				out, err := process(t, dir, args...)
				// An archive and a delete put their question first, which the
				// state may refuse already.
				byState := (step == "archive" || step == "delete") && (strings.Contains(out, "first") || strings.Contains(out, "already"))
				if err == nil || !strings.Contains(out, "another command is starting") && !byState {
					t.Errorf("%s meanwhile: %v, %s", step, err, out)
				}
			}
			release()
			if err := <-first; (err != nil) != c.fails {
				t.Errorf("the first: %v", err)
			}
			v := find(t, dir, "one")
			if v.State != c.state || v.Forgotten {
				t.Errorf("the voyage is %s, forgotten %v", v.State, v.Forgotten)
			}
			if there := testkit.Exists(worktree); there != (v.State != voyage.Archived) {
				t.Errorf("the voyage is %s, and its worktree there: %v", v.State, there)
			}
			// The lock is let go of.
			if _, release, err := voyage.Hold(dir, "one"); err != nil {
				t.Errorf("after both: %v", err)
			} else {
				release()
			}
		})
	}
}

// A voyage that is being started takes no step before its admiral runs: a
// resume then would start a second admiral.
func TestResumeWhileStarting(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	held, release := fakeclaude.Hold(t, "--bg")
	first := make(chan error, 1)
	go func() {
		_, err := process(t, dir, "new", "one", "--base", "main")
		first <- err
	}()
	held()
	out, err := process(t, dir, "resume", "one")
	if err == nil || !strings.Contains(out, "another command is starting") {
		t.Errorf("a resume meanwhile: %v, %s", err, out)
	}
	release()
	if err := <-first; err != nil {
		t.Errorf("the start: %v", err)
	}
	if got := calls(); strings.Count(got, "--bg") != 1 {
		t.Errorf("admirals started: %s", got)
	}
	must(t, dir, "pause", "one")
}

// A voyage that is deleted while another command looks for it is gone, and the
// command says that.
func TestHoldOfADeletedVoyage(t *testing.T) {
	dir, _ := started(t, "one")
	v := find(t, dir, "one")
	if _, _, err := voyage.Hold(dir, "two"); err == nil || err.Error() != `no voyage "two"` {
		t.Errorf("no such voyage: %v", err)
	}
	if err := os.RemoveAll(v.Folder); err != nil {
		t.Fatal(err)
	}
	if _, _, err := voyage.Hold(dir, "one"); err == nil || err.Error() != `no voyage "one"` {
		t.Errorf("deleted: %v", err)
	}
}

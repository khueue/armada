package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fake"
	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakegh"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/testkit"
)

func TestMain(m *testing.M) {
	fakeclaude.RunIfInvoked()
	fakerex.RunIfInvoked()
	fakegh.RunIfInvoked()
	os.Unsetenv("REX_BLOCK")
	remove := fake.Shadow("claude", "rex", "gh")
	code := m.Run()
	remove()
	os.Exit(code)
}

// armada runs the program in dir as a shell does, and returns its exit code
// and what it wrote to standard output and standard error.
func armada(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	t.Chdir(dir)
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldArgs, oldOut, oldErr := os.Args, os.Stdout, os.Stderr
	os.Args, os.Stdout, os.Stderr = append([]string{"armada"}, args...), outW, errW
	code = run()
	os.Args, os.Stdout, os.Stderr = oldArgs, oldOut, oldErr
	outW.Close()
	errW.Close()
	out, _ := io.ReadAll(outR)
	errOut, _ := io.ReadAll(errR)
	return code, string(out), string(errOut)
}

func TestExitCodes(t *testing.T) {
	dir := testkit.Repo(t)

	// What works exits 0 and writes nothing to standard error.
	if code, out, said := armada(t, dir, "init"); code != 0 || said != "" || !strings.Contains(out, ".armada is ready") {
		t.Errorf("init: %d, %q, %q", code, out, said)
	}
	// What fails exits 1 and says why on standard error.
	if code, out, said := armada(t, dir, "close", "missing"); code != 1 || said != "Error: no voyage \"missing\"\n" || out != "" {
		t.Errorf("close missing: %d, %q, %q", code, out, said)
	}
	if code, _, said := armada(t, dir, "sail"); code != 1 || !strings.HasPrefix(said, "Error: unknown command \"sail\"") {
		t.Errorf("an unknown command: %d, %q", code, said)
	}

	// "armada wait" tells the admiral what happened by its exit code, with
	// a line on standard error and no "Error:" before it.
	const admiral = "aaaaaaaa " + fakeclaude.Done
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, admiral)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	if code, _, said := armada(t, dir, "new", "one", "--base", "main"); code != 0 {
		t.Fatalf("new: %d, %q", code, said)
	}
	folders, _ := filepath.Glob(filepath.Join(dir, ".armada", "voyages", "*"))
	if len(folders) != 1 {
		t.Fatalf("voyages: %v", folders)
	}
	worktree := filepath.Join(dir, ".armada", "worktrees", filepath.Base(folders[0]))
	letter := filepath.Join(t.TempDir(), "letter.md")
	testkit.Write(t, letter, "do it")
	t.Setenv(claude.SessionEnv, "aaaaaaaa-full")
	fakeclaude.SetSessions(t, admiral, "bbbbbbbb "+fakeclaude.Waiting)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	inbox := filepath.Join(folders[0], "letters")
	if code, out, said := armada(t, worktree, "send", "reviewer", letter); code != 0 || out != "Letter 1: "+filepath.Join(inbox, "reviewer", "001-admiral.md")+"\nThe reviewer is started.\n" {
		t.Fatalf("send: %d, %q, %q", code, out, said)
	}
	if code, out, said := armada(t, worktree, "wait"); code != 3 || said != "reviewer: waits on a permission prompt\n" || out != "" {
		t.Errorf("wait on a prompt: %d, %q, %q", code, out, said)
	}
	// An agent that was just told of a letter has a moment to show that it
	// works, so the one here was told of it a while ago.
	record := filepath.Join(folders[0], "voyage.json")
	text := testkit.Read(t, record)
	testkit.Write(t, record, regexp.MustCompile(`"toldAt": "[^"]*"`).ReplaceAllString(text, `"toldAt": "2026-12-14T09:00:00Z"`))
	fakeclaude.SetSessions(t, admiral)
	if code, out, said := armada(t, worktree, "wait"); code != 4 || said != "nobody is at work, and these owe a letter: reviewer\n" || out != "" {
		t.Errorf("wait with the session gone: %d, %q, %q", code, out, said)
	}
	answer := filepath.Join(inbox, "admiral", "002-reviewer.md")
	testkit.Write(t, answer, "pass")
	if code, out, said := armada(t, worktree, "wait"); code != 0 || out != "reviewer (not at work): "+answer+"\nThey are unread: `armada inbox` marks them read.\n" || said != "" {
		t.Errorf("wait with a letter: %d, %q, %q", code, out, said)
	}
}

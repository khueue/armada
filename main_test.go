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
	if code, out, said := armada(t, dir, "pause", "missing"); code != 1 || said != "Error: no voyage \"missing\"\n" || out != "" {
		t.Errorf("pause missing: %d, %q, %q", code, out, said)
	}
	if code, _, said := armada(t, dir, "sail"); code != 1 || !strings.HasPrefix(said, "Error: unknown command \"sail\"") {
		t.Errorf("an unknown command: %d, %q", code, said)
	}
	// close and rm are gone, with no alias.
	for _, gone := range []string{"close", "rm"} {
		if code, _, said := armada(t, dir, gone, "x"); code != 1 || !strings.HasPrefix(said, "Error: unknown command \""+gone+"\"") {
			t.Errorf("%s: %d, %q", gone, code, said)
		}
	}

	// "armada wait" says on standard output why it returned, and exits 0
	// whatever it was. Where it cannot wait it fails as any command does.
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
	worktree := filepath.Join(folders[0], "worktree")
	letter := filepath.Join(t.TempDir(), "letter.md")
	testkit.Write(t, letter, "do it")
	t.Setenv(claude.SessionEnv, "aaaaaaaa-full")
	fakeclaude.SetSessions(t, admiral, "bbbbbbbb "+fakeclaude.Waiting)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	inbox := filepath.Join(folders[0], "letters")
	if code, out, said := armada(t, worktree, "send", "surveyor", letter); code != 0 || out != "Letter 1: "+filepath.Join(inbox, "surveyor", "001-admiral.md")+"\nThe surveyor is started.\n" {
		t.Fatalf("send: %d, %q, %q", code, out, said)
	}
	if code, out, said := armada(t, worktree, "wait"); code != 0 || out != "An agent waits for the user in the middle of a turn: tell the user which.\nsurveyor: waits on a permission prompt\nThen wait again, past that prompt: `armada wait --past surveyor`\n" || said != "" {
		t.Errorf("wait on a prompt: %d, %q, %q", code, out, said)
	}
	// An agent that was just told of a letter has a moment to show that it
	// works, so the one here was told of it a while ago.
	record := filepath.Join(folders[0], "voyage.json")
	text := testkit.Read(t, record)
	testkit.Write(t, record, regexp.MustCompile(`"toldAt": "[^"]*"`).ReplaceAllString(text, `"toldAt": "2026-12-14T09:00:00Z"`))
	fakeclaude.SetSessions(t, admiral)
	if code, out, said := armada(t, worktree, "wait"); code != 0 || out != "Nobody is at work: write to those that owe a letter, or go on.\nThese owe a letter: surveyor\n" || said != "" {
		t.Errorf("wait with the session gone: %d, %q, %q", code, out, said)
	}
	answer := filepath.Join(inbox, "admiral", "002-surveyor.md")
	testkit.Write(t, answer, "pass")
	if code, out, said := armada(t, worktree, "wait"); code != 0 || out != "You have unread letters: `armada inbox` prints them and marks them read.\nsurveyor (not at work): "+answer+"\n" || said != "" {
		t.Errorf("wait with a letter: %d, %q, %q", code, out, said)
	}
	if code, out, said := armada(t, worktree, "wait", "long"); code != 1 || !strings.HasPrefix(said, "Error: ") || out != "" {
		t.Errorf("wait with an argument: %d, %q, %q", code, out, said)
	}
	t.Setenv(claude.SessionEnv, "")
	if code, out, said := armada(t, dir, "wait"); code != 1 || !strings.HasPrefix(said, "Error: ") || out != "" {
		t.Errorf("wait by nobody in a voyage: %d, %q, %q", code, out, said)
	}
}

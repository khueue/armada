package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/ui"
	"github.com/khueue/armada/internal/voyage"
)

// Archiving takes a paused voyage's worktree, after a question that names
// what goes, and resuming makes it again from the branch, at the same path.
func TestArchiveAndResume(t *testing.T) {
	dir, worktree := started(t, "one")
	state := func() string { return find(t, dir, "one").State }

	// Only a paused voyage.
	refused(t, "voyage one is open: pause it first", dir, "archive", "one")
	refused(t, `no voyage "nine"`, dir, "archive", "nine")
	must(t, dir, "pause", "one")

	// Nothing to lose: one line, which says so.
	says(t, "Archive one? Nothing is lost: the branch and the folder stay. [y/N] Nothing archived.\n", dir, "archive", "one")

	// Changes and ignored files are named, and anything but y archives
	// nothing.
	testkit.Write(t, filepath.Join(worktree, ".gitignore"), "*.env\nbin/\n")
	testkit.Git(t, worktree, "add", ".gitignore")
	testkit.Git(t, worktree, "commit", "-q", "-m", "ignore")
	for _, file := range []string{"a.env", "b.env", "bin/x", "c.env", "new.txt"} {
		testkit.Write(t, filepath.Join(worktree, file), "x")
	}
	stdin = "n\n"
	want := "Archive one? This goes:\n" +
		"  - changes that are not committed\n" +
		"  - 4 ignored files, such as a.env, b.env, bin/\n" +
		"Stays: the branch, and the voyage's folder with its letters. Resuming makes the worktree again from the branch, with what is committed. [y/N] Nothing archived.\n"
	says(t, want, dir, "archive", "one")
	if !testkit.Exists(worktree) || state() != voyage.Paused {
		t.Error("archived without a yes")
	}
	os.Remove(filepath.Join(worktree, "new.txt"))
	os.RemoveAll(filepath.Join(worktree, "bin"))
	os.Remove(filepath.Join(worktree, "b.env"))
	os.Remove(filepath.Join(worktree, "c.env"))
	if q, err := archiveQuestion(dir, "one"); err != nil || !strings.Contains(q, "\n  - 1 ignored file: a.env\n") || strings.Contains(q, "not committed") {
		t.Errorf("one ignored file: %q, %v", q, err)
	}

	// With a yes the worktree goes, and the branch and the folder stay.
	stdin = "y\n"
	if out := must(t, dir, "archive", "one"); !strings.HasSuffix(out, "Voyage one archived: its worktree is removed, and its branch and folder stay\n") {
		t.Errorf("archive: %q", out)
	}
	if testkit.Exists(worktree) || state() != voyage.Archived || testkit.Git(t, dir, "branch", "--list", "one") == "" {
		t.Errorf("archived: the worktree %v, %s", testkit.Exists(worktree), state())
	}
	refused(t, "voyage one is archived already", dir, "archive", "one")
	refused(t, "voyage one is archived, and has nothing to pause", dir, "pause", "one")
	out, err := armada(t, dir, "status")
	if err != nil || out != "ARCHIVED\none\n" {
		t.Errorf("status: %q, %v", out, err)
	}

	// Resuming makes the worktree again, at the path voyage.json records,
	// with what is committed, and the voyage is open again.
	fakeclaude.SetSessions(t)
	says(t, "Voyage one: made its worktree again, restarted admiral\n", dir, "resume", "one")
	if !testkit.Exists(filepath.Join(worktree, ".gitignore")) || testkit.Exists(filepath.Join(worktree, "a.env")) || state() != voyage.Open {
		t.Errorf("resumed: %s", state())
	}
	if got := testkit.Git(t, worktree, "branch", "--show-current"); got != "one" {
		t.Errorf("the worktree is on %q", got)
	}

	// A paused voyage whose worktree is gone is only marked archived.
	must(t, dir, "pause", "one")
	testkit.Git(t, dir, "worktree", "remove", "--force", worktree)
	says(t, "Voyage one archived: its worktree was gone already\n", dir, "archive", "one", "--yes")

	// The branch checked out elsewhere, or gone, leaves nothing to make
	// the worktree from: the voyage stays archived.
	elsewhere, _ := filepath.EvalSymlinks(t.TempDir())
	elsewhere = filepath.Join(elsewhere, "elsewhere")
	testkit.Git(t, dir, "worktree", "add", "-q", elsewhere, "one")
	refused(t, "voyage one has no worktree, and its branch one is checked out in "+elsewhere+": check out another branch there first", dir, "resume", "one")
	testkit.Git(t, dir, "worktree", "remove", elsewhere)
	testkit.Git(t, dir, "branch", "-q", "-D", "one")
	refused(t, "voyage one has no worktree, and its branch one is gone", dir, "resume", "one")
	if state() != voyage.Archived {
		t.Errorf("after a failed resume: %s", state())
	}
}

// A forgotten voyage is archived by its name, and comes back where its
// state puts it.
func TestArchiveForgotten(t *testing.T) {
	dir, _ := started(t, "one")
	must(t, dir, "pause", "one")
	must(t, dir, "forget", "one")
	must(t, dir, "archive", "one", "-y")
	says(t, "Voyage one is back in the tree, archived\n", dir, "forget", "--undo", "one")
}

// open, and Enter in the screen in Rex, resume a voyage first that is paused
// or archived, or whose admiral does not run, and ask nothing. One whose
// agents run is only shown.
func TestOpenResumes(t *testing.T) {
	dir, worktree := started(t, "one")
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside())
	act := screenActions(dir, true)

	// Running: shown, and nothing restarted.
	says(t, "", dir, "open", "one")
	if got := calls(); strings.Contains(got, "resume") || !strings.HasSuffix(got, "focus block:admiral · one\n") {
		t.Errorf("open: %s", got)
	}

	// Archived: the worktree is made again, the admiral restarted, and the
	// voyage shown.
	must(t, dir, "pause", "one")
	must(t, dir, "archive", "one", "--yes")
	// A session that Claude Code lists without a process does not run.
	claudeCalls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+ended)
	says(t, "Voyage one: made its worktree again, restarted admiral\n", dir, "open", "one")
	if !testkit.Exists(worktree) || find(t, dir, "one").State != voyage.Open || !strings.Contains(claudeCalls(), "--resume aaaaaaaa-full") {
		t.Error("open did not resume the archived voyage")
	}

	// Paused, from the screen.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	must(t, dir, "pause", "one")
	fakeclaude.SetSessions(t, "aaaaaaaa "+ended)
	if err := act.Open("one", "admiral"); err != nil || find(t, dir, "one").State != voyage.Open {
		t.Errorf("enter on a paused voyage: %v", err)
	}
	// An admiral that does not run is restarted too.
	claudeCalls()
	if err := act.Open("one", "admiral"); err != nil || !strings.Contains(claudeCalls(), "--resume aaaaaaaa-full") {
		t.Errorf("enter with the admiral stopped: %v", err)
	}

	// Outside Rex nothing is resumed: there are no panes to show it in.
	t.Setenv("REX_BLOCK", "")
	must(t, dir, "pause", "one")
	refused(t, "panes need Rex", dir, "open", "one")
	if find(t, dir, "one").State != voyage.Paused {
		t.Error("resumed outside Rex")
	}
}

// Archive takes the sessions and panes a paused voyage still has, as one
// whose admiral could not be stopped at pause, before the worktree goes.
// When a session cannot be removed, nothing is.
func TestArchiveTakesWhatIsLeft(t *testing.T) {
	dir, worktree := started(t, "one")
	t.Setenv(fakeclaude.FailEnv, "rm")
	refused(t, "claude rm aaaaaaaa", dir, "pause", "one")
	if find(t, dir, "one").State != voyage.Paused {
		t.Fatal("the voyage is not paused")
	}
	refused(t, "voyage one stays paused, with its worktree: the admiral's session could not be removed", dir, "archive", "one", "--yes")
	if !testkit.Exists(worktree) || find(t, dir, "one").State != voyage.Paused {
		t.Error("archived with a session left")
	}
	t.Setenv(fakeclaude.FailEnv, "")
	calls := fakeclaude.Install(t)
	rexCalls := fakerex.Install(t)
	fakerex.SetTabs(t, beside("l=admiral · one", "n=my notes"))
	must(t, dir, "archive", "one", "--yes")
	if got := calls(); !strings.Contains(got, "rm aaaaaaaa\n") {
		t.Errorf("claude calls: %s", got)
	}
	if got := rexCalls(); !strings.Contains(got, "block close block:l\n") {
		t.Errorf("rex calls: %s", got)
	}
	if testkit.Exists(worktree) || find(t, dir, "one").State != voyage.Archived {
		t.Error("not archived")
	}

	// A Rex that fails in Rex stops the archive too.
	must(t, dir, "resume", "one")
	must(t, dir, "pause", "one")
	fakerex.SetWindows(t, "")
	refused(t, "its panes could not be closed", dir, "archive", "one", "--yes")
	if !testkit.Exists(worktree) {
		t.Error("the worktree went")
	}
}

// Enter on an agent's line, in Rex, resumes a paused voyage and shows that
// agent, not the admiral.
func TestOpenResumesOnTheAgent(t *testing.T) {
	dir, worktree := started(t, "one")
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside())
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	// The surveyor's letter stays unread, so the surveyor comes back.
	write(t, worktree, "surveyor")
	must(t, dir, "pause", "one")
	fakeclaude.SetSessions(t, "aaaaaaaa "+ended, "bbbbbbbb "+ended)
	calls()
	if err := screenActions(dir, true).Open("one", "surveyor"); err != nil {
		t.Fatal(err)
	}
	if got := calls(); !strings.HasSuffix(got, "focus block:surveyor · one\n") {
		t.Errorf("rex calls: %s", got)
	}
	if find(t, dir, "one").State != voyage.Open {
		t.Error("not resumed")
	}
}

// Enter in the screen resumes by the rule of "armada open": an agent that
// has read its letter, not answered and no longer runs owes a letter, and is
// brought back. One that has answered is not. In Rex the line under the tree
// says which it does, and outside Rex Enter itself resumes.
func TestEnterResumesForALetterOwed(t *testing.T) {
	dir, worktree := started(t, "one")
	fakerex.Install(t)
	fakerex.SetTabs(t, beside())
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	write(t, worktree, "surveyor")
	by(t, "bbbbbbbb")
	must(t, worktree, "inbox")
	by(t, "")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+ended)

	// enter presses Enter on the voyage's line, and returns the screen as it
	// is then and what Enter does next.
	enter := func(inRex bool) (string, tea.Cmd) {
		t.Helper()
		m := ui.NewModel("repo", screenLoader(dir, inRex, func() bool { return false }), screenActions(dir, inRex))
		m.Update(m.Init()())
		_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		return m.View().Content, cmd
	}
	if got, _ := enter(true); !strings.Contains(got, "Resuming one…") {
		t.Errorf("in Rex, with a letter owed: %s", got)
	}
	got, cmd := enter(false)
	if !strings.Contains(got, "Resuming one…") {
		t.Fatalf("outside Rex, with a letter owed: %s", got)
	}
	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+ended)
	if cmd(); !strings.Contains(calls(), "--resume bbbbbbbb-full") {
		t.Error("outside Rex the surveyor is not brought back")
	}

	// Once it has answered, it owes nothing.
	by(t, "bbbbbbbb")
	stdin = "Done."
	must(t, worktree, "send", "admiral", "-")
	by(t, "")
	if got, _ := enter(true); !strings.Contains(got, "Opening one…") {
		t.Errorf("in Rex, with nothing owed: %s", got)
	}
	if got, _ := enter(false); strings.Contains(got, "Resuming") {
		t.Errorf("outside Rex, with nothing owed: %s", got)
	}
}

// An agent that owes a letter and cannot be brought back, as its role is
// turned off or has no file, does not keep its voyage from being shown: the
// others are, and why it did not come back is said. A resume that fails
// altogether still shows nothing.
func TestShownWithoutAnAgent(t *testing.T) {
	for _, c := range []struct{ when, want string }{
		{"off", `surveyor: role "surveyor" is turned off`},
		{"gone", `surveyor: no role "surveyor"`},
	} {
		t.Run(c.when, func(t *testing.T) {
			dir, worktree := started(t, "one")
			calls := fakerex.Install(t)
			fakerex.SetTabs(t, beside())
			fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
			t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
			write(t, worktree, "surveyor")
			fakeclaude.SetSessions(t, "aaaaaaaa "+done)
			file := filepath.Join(dir, ".armada", "roles", "surveyor.md")
			if c.when == "gone" {
				os.Remove(file)
			} else {
				testkit.Write(t, file, strings.Replace(testkit.Read(t, file), "enabled: true", "enabled: false", 1))
			}

			// In Rex: "armada open", and Enter, also on the agent's own line.
			calls()
			if _, err := armada(t, dir, "open", "one"); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("open: %v", err)
			}
			if got := calls(); !strings.HasSuffix(got, "focus block:admiral · one\n") {
				t.Errorf("open shows: %s", got)
			}
			for _, role := range []string{"admiral", "surveyor"} {
				if err := screenActions(dir, true).Open("one", role); err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("enter on the %s: %v", role, err)
				}
				if got := calls(); !strings.HasSuffix(got, "focus block:admiral · one\n") {
					t.Errorf("enter on the %s shows: %s", role, got)
				}
			}

			// Outside Rex Enter attaches to the admiral, and says it too.
			m := ui.NewModel("repo", screenLoader(dir, false, func() bool { return false }), screenActions(dir, false))
			m.Update(m.Init()())
			_, resume := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			_, next := m.Update(resume())
			if got := fmt.Sprintf("%T", next()); got != "tea.execMsg" {
				t.Errorf("enter outside Rex does not attach: %s", got)
			}
			if got := m.View().Content; !strings.Contains(got, c.want) {
				t.Errorf("enter outside Rex: %s", got)
			}

			// Without its worktree and its branch nothing is resumed or shown.
			must(t, dir, "pause", "one")
			must(t, dir, "archive", "one", "--yes")
			testkit.Git(t, dir, "branch", "-D", find(t, dir, "one").Branch)
			calls()
			refused(t, "there is nothing to make it again from", dir, "open", "one")
			if got := calls(); strings.Contains(got, "focus") {
				t.Errorf("shown without a worktree: %s", got)
			}
		})
	}
}

// A voyage none of whose agents came back has nothing to show: it takes no
// other voyage's place, and only why they did not is said.
func TestNothingToShowLeavesTheOther(t *testing.T) {
	dir, _ := started(t, "one")
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside("l=admiral · two", "s="+shellLabel(dir, "two")))
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	must(t, dir, "new", "two", "--base", "main")
	fakeclaude.SetSessions(t, "bbbbbbbb "+done)
	os.Remove(filepath.Join(dir, ".armada", "roles", "admiral.md"))
	calls()
	err := screenActions(dir, true).Open("one", "admiral")
	if err == nil || !strings.Contains(err.Error(), `admiral: no role "admiral"`) || strings.Contains(err.Error(), "no running session") {
		t.Errorf("enter: %v", err)
	}
	refused(t, `admiral: no role "admiral"`, dir, "open", "one")
	if got := calls(); got != "" {
		t.Errorf("rex calls: %s", got)
	}
}

// An admiral that cannot come back does not keep the others from being
// shown: one agent with a session is enough.
func TestShownWithoutTheAdmiral(t *testing.T) {
	dir, worktree := started(t, "one")
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside())
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	write(t, worktree, "surveyor")
	fakeclaude.SetSessions(t, "bbbbbbbb "+done)
	os.Remove(filepath.Join(dir, ".armada", "roles", "admiral.md"))
	for what, show := range map[string]func() error{
		"enter": func() error { return screenActions(dir, true).Open("one", "admiral") },
		"open":  func() error { _, err := armada(t, dir, "open", "one"); return err },
	} {
		calls()
		if err := show(); err == nil || !strings.Contains(err.Error(), `admiral: no role "admiral"`) {
			t.Errorf("%s: %v", what, err)
		}
		if got := calls(); !strings.HasSuffix(got, "focus block:surveyor · one\n") {
			t.Errorf("%s shows: %s", what, got)
		}
	}
}

// A voyage's worktree is where its record says, also outside its folder:
// each step of its life finds it there, and a resume makes it there again.
func TestWorktreeElsewhere(t *testing.T) {
	dir, worktree := started(t, "one")
	v := find(t, dir, "one")
	rel := filepath.Join(".armada", "worktrees", v.ID)
	elsewhere := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(elsewhere), 0o755); err != nil {
		t.Fatal(err)
	}
	testkit.Git(t, dir, "worktree", "move", worktree, elsewhere)
	if err := v.Change(func(v *voyage.Voyage) { v.Worktree = rel }); err != nil {
		t.Fatal(err)
	}
	at := func(step, state string, there bool) {
		t.Helper()
		if v := find(t, dir, "one"); v.State != state || v.Worktree != rel || testkit.Exists(elsewhere) != there || testkit.Exists(worktree) {
			t.Errorf("after %s: %s at %s, there: %v", step, v.State, v.Worktree, testkit.Exists(elsewhere))
		}
	}

	// An agent in it is the voyage's, and status takes it for no stray.
	must(t, elsewhere, "pr", "12")
	if out := must(t, dir, "status"); !strings.Contains(out, "one") || strings.Contains(out, "Worktree without a voyage") {
		t.Errorf("status: %s", out)
	}
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside())
	must(t, dir, "open", "one")
	if got := calls(); !strings.Contains(got, "admiral · one") {
		t.Errorf("open shows: %s", got)
	}

	must(t, dir, "pause", "one")
	at("pause", voyage.Paused, true)
	must(t, dir, "resume", "one")
	at("resume", voyage.Open, true)
	must(t, dir, "pause", "one")
	must(t, dir, "archive", "one", "--yes")
	at("archive", voyage.Archived, false)
	must(t, dir, "resume", "one")
	at("resume from the archive", voyage.Open, true)
	must(t, dir, "pause", "one")
	must(t, dir, "archive", "one", "--yes")
	must(t, dir, "delete", "one", "--yes")
	if testkit.Exists(v.Folder) || testkit.Exists(elsewhere) {
		t.Error("delete left something")
	}
}

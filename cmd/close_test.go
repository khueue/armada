package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakegh"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

func TestCloseAndResume(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Remote(t, dir, "main")
	calls := fakeclaude.Install(t)
	must(t, dir, "init")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	must(t, dir, "new", "one")
	worktree := worktreeOf(t, dir, "one")
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	for _, role := range []string{"implementor", "challenger"} {
		write(t, worktree, role)
	}
	v := find(t, dir, "one")
	if err := v.Change(func(v *voyage.Voyage) { v.Agents["challenger"] = voyage.Agent{SessionID: "cccccccc-full"} }); err != nil {
		t.Fatal(err)
	}
	// The challenger reads its letter and answers.
	by(t, "cccccccc")
	must(t, worktree, "inbox")
	stdin = "Go."
	must(t, worktree, "send", "admiral", "-")
	by(t, "")
	calls()

	// Resume: sessions that run are left alone.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy, "cccccccc "+done)
	says(t, "Voyage one: nothing to restart\n", dir, "resume", "one")
	// With none running, the admiral and the agent that owes a letter restart;
	// the one that has answered waits for its next letter. One that is listed
	// without a process does not run.
	fakeclaude.SetSessions(t, "bbbbbbbb "+ended)
	calls()
	says(t, "Voyage one: restarted admiral, implementor\n", dir, "resume", "one")
	// They are told nothing: no prompt follows. The role's settings are
	// given again, as a resumed session does not keep its limit on tools.
	if got := calls(); !strings.Contains(got, "--bg --resume aaaaaaaa-full\n") ||
		!strings.Contains(got, "--bg --resume bbbbbbbb-full --tools Read,Edit,Write,Bash,Grep,Glob\n") || strings.Contains(got, "cccccccc") {
		t.Errorf("resume calls: %s", got)
	}
	t.Setenv(fakeclaude.IDEnv, "")
	refused(t, "admiral:", dir, "resume", "one")
	if _, err := armada(t, dir, "resume", "missing"); err == nil {
		t.Error("want an error for a voyage that does not exist")
	}

	// Close: sessions go, and the worktree stays for each reason in turn.
	closing := func(want string) {
		t.Helper()
		out, err := armada(t, dir, "close", "one")
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("close: %q, %v, want %q", out, err, want)
		}
	}
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	fakegh.Install(t, "")
	closing("could not look up the PR")
	// The admiral's session goes last: the admiral may be the one closing.
	if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n") || !strings.HasSuffix(got, "rm aaaaaaaa\n") {
		t.Errorf("close calls: %s", got)
	}
	if v = find(t, dir, "one"); v.State == voyage.Open {
		t.Errorf("voyage: %+v", v)
	}
	fakeclaude.SetSessions(t)
	fakegh.Install(t, "[]")
	closing("the branch has no PR")
	fakegh.Install(t, `[{"number":7,"state":"OPEN"}]`)
	closing("PR #7 is open")
	fakegh.Install(t, `[{"number":7,"state":"MERGED"}]`)
	testkit.Write(t, filepath.Join(worktree, "new.txt"), "x")
	closing("changes that are not committed")
	testkit.Git(t, worktree, "add", ".")
	testkit.Git(t, worktree, "commit", "-q", "-m", "work")
	closing("commits that are not pushed")
	if v = find(t, dir, "one"); v.PR != 7 {
		t.Errorf("PR: %+v", v)
	}

	// Resuming a closed voyage opens it again.
	if _, err := armada(t, dir, "resume", "one"); err == nil {
		t.Error("the admiral cannot restart here")
	}
	if v = find(t, dir, "one"); v.State != voyage.Open {
		t.Error("the voyage is still closed")
	}

	// Pushed, clean and merged, but git will not let it go: it stays, with
	// git's reason.
	testkit.Git(t, worktree, "push", "-q", "origin", "one")
	testkit.Git(t, dir, "worktree", "lock", worktree)
	closing("worktree kept: git worktree remove")
	testkit.Git(t, dir, "worktree", "unlock", worktree)

	// Now the worktree goes, and the folder stays.
	closing("worktree removed")
	if testkit.Exists(worktree) {
		t.Error("the worktree is still there")
	}
	if _, err := voyage.Find(dir, "one"); err != nil {
		t.Errorf("the voyage's folder went: %v", err)
	}
	says(t, "Voyage one closed: its worktree was gone already\n", dir, "close", "one")
	refused(t, "no worktree", dir, "resume", "one")
	if _, err := armada(t, dir, "close", "missing"); err == nil {
		t.Error("want an error for a voyage that does not exist")
	}
}

func TestPRAndClosed(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	for _, name := range []string{"a", "b"} {
		must(t, dir, "new", name, "--base", "main")
	}
	worktree := worktreeOf(t, dir, "a")

	// A number, or the branch's PR looked up.
	says(t, "Voyage a: PR #12\n", worktree, "pr", "12")
	if _, err := armada(t, worktree, "pr", "x"); err == nil {
		t.Error("want an error for a number that is none")
	}
	fakegh.Install(t, `[{"number":34,"state":"OPEN"}]`)
	says(t, "Voyage a: PR #34\n", worktree, "pr")
	fakegh.Install(t, "[]")
	refused(t, "no pull request", worktree, "pr")
	fakegh.Install(t, "")
	if _, err := armada(t, worktree, "pr"); err == nil {
		t.Error("want an error when gh fails")
	}
	if _, err := armada(t, dir, "pr", "1"); err == nil {
		t.Error("want an error outside a voyage's worktree")
	}

	// A closed voyage is one line, under the open ones.
	must(t, dir, "close", "a")
	out, err := armada(t, dir, "status")
	if err != nil || out != "TODAY\na  paused\n\nb\n└─ admiral       ◆ awaiting you\n" {
		t.Errorf("status: %q, %v", out, err)
	}
}

// With --idle a voyage stays open, untouched, while one of its agents has a
// turn under way or about to start, and the agents are named.
func TestCloseIdle(t *testing.T) {
	dir, worktree := started(t, "one")
	fakegh.Install(t, "[]")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	write(t, worktree, "reviewer")
	calls := fakeclaude.Install(t)
	file := filepath.Join(find(t, dir, "one").Folder, "voyage.json")
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	open := func(want string) {
		t.Helper()
		refused(t, "voyage one stays open: "+want, dir, "close", "--idle", "one")
		if v := find(t, dir, "one"); v.State != voyage.Open || time.Since(v.Active) < 47*time.Hour || strings.Contains(calls(), "rm ") {
			t.Errorf("%s: it was touched: %+v", want, v)
		}
	}
	fakeclaude.SetSessions(t, "aaaaaaaa "+waiting, "bbbbbbbb "+busy)
	open("the admiral waits for the user in the middle of a turn, the reviewer works")
	voyage.Grace = time.Hour
	t.Cleanup(func() { voyage.Grace = 0 })
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	open("the reviewer is about to start on a letter")
	voyage.Grace = 0
	if out := must(t, dir, "close", "--idle", "one"); !strings.HasPrefix(out, "Voyage one closed") || find(t, dir, "one").State == voyage.Open {
		t.Errorf("close: %q", out)
	}
	// A session that still works in a closed voyage is left alone too.
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy)
	refused(t, "voyage one is closed already, and is left as it is: the admiral works", dir, "close", "--idle", "one")
	refused(t, `no voyage "nine"`, dir, "close", "--idle", "nine")
}

// An agent stopped before its voyage is closed or deleted is still on
// Claude Code's list, and is taken off it too.
func TestStoppedAgentsAreRemoved(t *testing.T) {
	dir, worktree := started(t, "one")
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	write(t, worktree, "reviewer")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+stopped)
	calls := fakeclaude.Install(t)
	for _, args := range [][]string{{"close", "one"}, {"rm", "one", "--yes"}} {
		calls()
		must(t, dir, args...)
		if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n") {
			t.Errorf("%v leaves the stopped agent: %s", args, got)
		}
	}
}

// A voyage whose admiral did not start gets it from a resume, with the
// prompt it would have had.
func TestResumeStartsTheAdmiral(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	calls := fakeclaude.Install(t)
	start := func() string {
		_, line, _ := strings.Cut(calls(), "--bg ")
		line, _, _ = strings.Cut(line, "\n")
		return line
	}
	for _, c := range []struct{ args, want string }{
		{"one -- the ticket", "run `armada inbox`."},
		{"two", "Run `armada guide` and follow it."},
		{"-- the ticket", "has no name yet"},
	} {
		// Without an id to answer with, the fake refuses the folder.
		t.Setenv(fakeclaude.IDEnv, "")
		fakeclaude.SetSessions(t)
		_, err := armada(t, dir, append([]string{"new", "--base", "main"}, strings.Fields(c.args)...)...)
		name, _, _ := strings.Cut(c.args, " ")
		if name == "--" {
			voyages, _ := voyage.Load(dir)
			for _, v := range voyages {
				if v.Unnamed() {
					name = v.Name
				}
			}
		}
		if err == nil || !strings.Contains(err.Error(), "its admiral did not start: `armada resume "+name+"` starts it once the cause is gone: ") || !strings.Contains(err.Error(), "not trusted") {
			t.Errorf("new %s: %v", c.args, err)
		}
		first := start()
		// While the cause is there a resume fails for it too.
		refused(t, "admiral: ", dir, "resume", name)
		start()

		t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
		fakeclaude.SetSessions(t, "aaaaaaaa "+done)
		says(t, "Voyage "+name+": started admiral\n", dir, "resume", name)
		if got := start(); got != first || !strings.Contains(got, c.want) {
			t.Errorf("resume %s starts it with %q, want %q", name, got, first)
		}
		v := find(t, dir, name)
		if a := v.Agents["admiral"]; a.SessionID != "aaaaaaaa-full" || a.Told != len(v.Letters) {
			t.Errorf("the admiral: %+v", a)
		}
		says(t, "Voyage "+name+": nothing to restart\n", dir, "resume", name)
	}

	// A role that the user wrote to meanwhile, and is gone, comes back too.
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	fakeclaude.SetSessions(t, "bbbbbbbb "+busy)
	stdin = "Do it."
	must(t, worktreeOf(t, dir, "one"), "send", "implementor", "-")
	v := find(t, dir, "one")
	if err := v.Change(func(v *voyage.Voyage) { delete(v.Agents, "admiral") }); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	says(t, "Voyage one: started admiral, restarted implementor\n", dir, "resume", "one")
}

// Resuming an open voyage is a change to it: it is under TODAY again, also
// when nothing had to be restarted.
func TestResumeIsAChange(t *testing.T) {
	dir, _ := started(t, "one")
	file := filepath.Join(find(t, dir, "one").Folder, "voyage.json")
	for _, sessions := range [][]string{{"aaaaaaaa " + done}, nil} {
		old := time.Now().Add(-48 * time.Hour)
		if err := os.Chtimes(file, old, old); err != nil {
			t.Fatal(err)
		}
		fakeclaude.SetSessions(t, sessions...)
		must(t, dir, "resume", "one")
		if v := find(t, dir, "one"); time.Since(v.Active) > time.Hour {
			t.Errorf("with the sessions %q it last changed at %v", sessions, v.Active)
		}
	}
}

// Resuming a voyage that is not there says so, and nothing else.
func TestResumeNoVoyage(t *testing.T) {
	dir, _ := started(t, "one")
	if out, err := armada(t, dir, "resume", "nine"); err == nil || out != "" {
		t.Errorf("resume: %q, %v", out, err)
	}
}

// A closed voyage can be taken off the tree with nothing of it lost, and
// brought back.
func TestForget(t *testing.T) {
	dir, _ := started(t, "one")
	must(t, dir, "new", "two", "--base", "main")
	folder := func() string { return find(t, dir, "one").Folder }()

	// Only a closed voyage, and there is none to bring back yet.
	refused(t, "voyage one is open: close it first", dir, "forget", "one")
	refused(t, `no voyage "nine"`, dir, "forget", "nine")
	says(t, "No voyage is forgotten.\n", dir, "forget")
	refused(t, "--undo takes the name", dir, "forget", "--undo")
	refused(t, "voyage two is not forgotten", dir, "forget", "--undo", "two")

	// Forgotten, it is in neither the tree nor its JSON, and everything
	// of it stays.
	must(t, dir, "close", "one")
	says(t, "Voyage one forgotten: `armada forget --undo one` brings it back\n", dir, "forget", "one")
	if out, err := armada(t, dir, "status"); err != nil || strings.Contains(out, "one") || strings.Contains(out, "paused") {
		t.Errorf("status after forgetting: %q, %v", out, err)
	}
	if out, err := armada(t, dir, "status", "--json"); err != nil || strings.Contains(out, `"one"`) || !strings.Contains(out, `"two"`) {
		t.Errorf("status --json after forgetting: %q, %v", out, err)
	}
	if !testkit.Exists(filepath.Join(folder, "voyage.json")) {
		t.Error("the folder is gone")
	}
	if testkit.Git(t, dir, "branch", "--list", "one") == "" {
		t.Error("the branch is gone")
	}
	refused(t, "voyage one is forgotten already", dir, "forget", "one")

	// The list names it, and its name stays taken.
	says(t, "one\n`armada forget --undo <name>` brings one back to the tree.\n", dir, "forget")
	if _, err := armada(t, dir, "new", "one", "--base", "main"); err == nil ||
		!strings.Contains(err.Error(), `voyage "one" exists already, forgotten: `+"`armada forget --undo one` brings it back, and `armada rm one` deletes it") {
		t.Errorf("a new voyage by a forgotten one's name: %v", err)
	}

	// Brought back, it is among the closed voyages again.
	says(t, "Voyage one is back among the closed voyages\n", dir, "forget", "--undo", "one")
	if out, err := armada(t, dir, "status"); err != nil || !strings.Contains(out, "\none  paused\n") {
		t.Errorf("status after undo: %q, %v", out, err)
	}

	// Resuming a forgotten voyage brings it back open.
	must(t, dir, "forget", "one")
	must(t, dir, "resume", "one")
	if v, err := voyage.Find(dir, "one"); err != nil || v.State != voyage.Open || v.Forgotten {
		t.Errorf("resumed: %+v, %v", v, err)
	}

	// A forgotten voyage can be deleted by its name.
	must(t, dir, "close", "one")
	must(t, dir, "forget", "one")
	must(t, dir, "rm", "one", "--yes")
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Errorf("the folder after rm: %v", err)
	}

	// A record that cannot be written is said.
	must(t, dir, "close", "two")
	two := find(t, dir, "two")
	if err := os.Chmod(two.Folder, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(two.Folder, 0o755) })
	if _, err := armada(t, dir, "forget", "two"); err == nil {
		t.Error("forgot in a folder that cannot be written")
	}
	if err := os.Chmod(two.Folder, 0o755); err != nil {
		t.Fatal(err)
	}
	must(t, dir, "forget", "two")
	if err := os.Chmod(two.Folder, 0o555); err != nil {
		t.Fatal(err)
	}
	if _, err := armada(t, dir, "forget", "--undo", "two"); err == nil {
		t.Error("brought back in a folder that cannot be written")
	}
	if _, err := armada(t, dir, "forget", "--undo", "nine"); err == nil {
		t.Error("brought back a voyage that is not there")
	}
	os.Chmod(two.Folder, 0o755)

	// Outside a fleet there is nothing to forget or list.
	other := testkit.Repo(t)
	for _, args := range [][]string{{"forget"}, {"forget", "one"}} {
		if _, err := armada(t, other, args...); err == nil {
			t.Errorf("%v without a fleet", args)
		}
	}
}

func TestRemove(t *testing.T) {
	dir := testkit.Repo(t)
	calls := fakeclaude.Install(t)
	must(t, dir, "init")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	fakegh.Install(t, "[]")
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	for _, name := range []string{"group/one", "two"} {
		must(t, dir, "new", name, "--base", "main")
	}
	worktree := worktreeOf(t, dir, "group/one")
	one := find(t, dir, "group/one")
	folder := one.Folder

	// Only a closed voyage can go.
	refused(t, "close it first", dir, "rm", "group/one", "--yes")
	if _, err := armada(t, dir, "rm", "missing"); err == nil {
		t.Error("want an error for a voyage that does not exist")
	}
	must(t, dir, "close", "group/one")

	// It says what is lost, and anything but y removes nothing.
	for file, text := range map[string]string{
		filepath.Join(folder, "plan.md"):                               "plan",
		filepath.Join(folder, "shots", "a.txt"):                        "a picture",
		filepath.Join(folder, "locks", "voyage"):                       "",
		filepath.Join(folder, "letters", "admiral", "001-reviewer.md"): "fine",
		filepath.Join(worktree, "new.txt"):                             "x",
	} {
		testkit.Write(t, file, text)
	}
	// The repo has no remote, so the first commit counts as not pushed too.
	testkit.Git(t, worktree, "commit", "-q", "--allow-empty", "-m", "work")
	out, err := armada(t, dir, "rm", "group/one")
	want := "Delete group/one for good? Lost: changes that are not committed, 2 commits that are not pushed, plan.md, shots/, 1 letter. [y/N] Nothing deleted.\n"
	if err != nil || out != want {
		t.Errorf("rm without a yes: %q, %v", out, err)
	}
	if !testkit.Exists(worktree) {
		t.Error("the worktree went without a yes")
	}

	// With a yes: the session, worktree, branch, folder and its group go.
	calls()
	stdin = "y\n"
	if out, err := armada(t, dir, "rm", "group/one"); err != nil || !strings.HasSuffix(out, "Voyage group/one deleted\n") {
		t.Errorf("rm: %q, %v", out, err)
	}
	if got := calls(); !strings.Contains(got, "rm aaaaaaaa\n") {
		t.Errorf("rm calls: %s", got)
	}
	for _, gone := range []string{worktree, folder} {
		if testkit.Exists(gone) {
			t.Errorf("%s is still there", gone)
		}
	}
	if out := testkit.Git(t, dir, "branch", "--list", "group/one"); out != "" {
		t.Errorf("the branch is still there: %s", out)
	}
	if _, err := voyage.Find(dir, "two"); err != nil {
		t.Errorf("the other voyage went: %v", err)
	}

	// A voyage whose worktree went at close is removed with --yes too.
	fakeclaude.SetSessions(t)
	must(t, dir, "close", "two")
	testkit.Git(t, dir, "worktree", "remove", worktreeOf(t, dir, "two"))
	says(t, "Voyage two deleted\n", dir, "rm", "two", "-y")

	// status names Armada's worktrees that have no voyage, and only those.
	testkit.Git(t, dir, "worktree", "add", "-q", "-b", "x", filepath.Join(dir, ".armada", "worktrees", "lost"))
	testkit.Git(t, dir, "worktree", "add", "-q", "-b", "y", filepath.Join(dir, ".claude", "worktrees", "other"))
	want = "No voyages.\nWorktree without a voyage: " + filepath.Join(".armada", "worktrees", "lost") + "\n"
	says(t, want, dir, "status")
}

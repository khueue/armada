package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/testkit"
)

// The governor is one session per repo, in the main checkout: started the
// first time it is opened, brought back when Claude Code no longer runs
// it, shown beside the tree in place of a voyage, and ended on the user's
// word.
func TestGovernor(t *testing.T) {
	dir, _ := started(t, "one")
	pane := "governor · " + filepath.Base(dir)
	claudeCalls := fakeclaude.Install(t)
	record := func() string {
		t.Helper()
		g, err := governor.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return g.SessionID
	}

	// A governor that never started is not in the status, and the governor
	// is no role of a voyage.
	if out, err := armada(t, dir, "status"); err != nil || strings.Contains(out, "governor") {
		t.Errorf("status before the governor: %q, %v", out, err)
	}
	if _, _, ok := paneParts(dir, pane); ok {
		t.Error("the governor's pane is taken for a voyage's")
	}

	// The first time it is started, in the main checkout, and told to read
	// its guide.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	says(t, "The governor is started: claude attach bbbbbbbb\n", dir, "governor")
	if got := claudeCalls(); !strings.Contains(got, "--bg -n "+filepath.Base(dir)+" governor "+inPlace+" -- You are the governor of the Armada fleet of the repo in "+dir+". Run `armada guide governor` and follow it.\n") {
		t.Errorf("starting the governor: %s", got)
	}
	if got := record(); got != "bbbbbbbb-full" {
		t.Errorf("recorded: %q", got)
	}
	// After that it runs, and nothing is started.
	says(t, "The governor runs: claude attach bbbbbbbb\n", dir, "governor")
	if got := claudeCalls(); strings.Contains(got, "--bg") {
		t.Errorf("a second governor is started: %s", got)
	}
	// The status has its line over the voyages; the JSON is the voyages'.
	if out, err := armada(t, dir, "status"); err != nil || !strings.HasPrefix(ansi.Strip(out), "governor         ○ idle\n\nTODAY\none") {
		t.Errorf("status: %q, %v", out, err)
	}
	if out, err := armada(t, dir, "status", "--json"); err != nil || !strings.HasPrefix(out, "[\n") || strings.Contains(out, "governor") {
		t.Errorf("status --json: %q, %v", out, err)
	}

	// One that Claude Code no longer lists shows as stopped, and comes back
	// from its transcript.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	if out, err := armada(t, dir, "status"); err != nil || !strings.HasPrefix(ansi.Strip(out), "governor         ■ stopped\n") {
		t.Errorf("status with the governor gone: %q, %v", out, err)
	}
	claudeCalls()
	says(t, "The governor is back: claude attach bbbbbbbb\n", dir, "governor")
	if got := claudeCalls(); !strings.Contains(got, "rm bbbbbbbb\n--bg --resume bbbbbbbb-full "+inPlace+"\n") {
		t.Errorf("bringing the governor back: %s", got)
	}
	t.Setenv(fakeclaude.FailEnv, "--bg")
	refused(t, "the governor did not come back", dir, "governor")
	t.Setenv(fakeclaude.FailEnv, "")

	// In Rex it is shown to the right of the tree, in place of the voyage
	// there, and the user's own panes are left alone.
	rexCalls := fakerex.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	fakerex.SetTabs(t, beside("a=admiral · one", "u=notes"))
	must(t, dir, "governor")
	if got := rexCalls(); !strings.Contains(got, "block close block:a\n") || strings.Contains(got, "block:u") ||
		!strings.Contains(got, "split -b block:test --split=right --ratio 80 --label "+pane+" --focus=false -c "+dir+" --json -- claude attach bbbbbbbb\n") ||
		!strings.HasSuffix(got, "focus block:"+pane+"\n") {
		t.Errorf("governor in Rex: %s", got)
	}
	// One that is shown already is focused, not opened twice. The screen's
	// Enter does the same.
	fakerex.SetTabs(t, beside("g="+pane))
	must(t, dir, "governor")
	if got := rexCalls(); strings.Contains(got, "split") || !strings.HasSuffix(got, "focus block:g\n") {
		t.Errorf("governor shown already: %s", got)
	}
	act := screenActions(dir, true)
	if id, err := act.Governor(); err != nil || id != "bbbbbbbb-full" {
		t.Errorf("the screen's governor: %q, %v", id, err)
	}
	if got := rexCalls(); !strings.HasSuffix(got, "focus block:g\n") {
		t.Errorf("the screen's governor: %s", got)
	}
	// A voyage opened there takes its place, and quitting the tree closes
	// its pane with the others.
	must(t, dir, "open", "one")
	if got := rexCalls(); !strings.Contains(got, "block close block:g\n") {
		t.Errorf("a voyage opened beside the governor: %s", got)
	}
	if err := closePanes(dir); err != nil {
		t.Errorf("closing the panes: %v", err)
	}
	if got := rexCalls(); !strings.Contains(got, "block close block:g\n") {
		t.Errorf("quitting the tree: %s", got)
	}
	// Where Rex has no tab with Armada's pane, or does not answer, that is
	// said.
	fakerex.SetTabs(t)
	refused(t, "no tab holds the pane", dir, "governor")
	fakerex.SetWindows(t, "")
	if _, err := armada(t, dir, "governor"); err == nil {
		t.Error("governor with Rex failing: no error")
	}
	if _, err := armada(t, dir, "governor", "--pause"); err == nil || record() == "" {
		t.Errorf("pausing with Rex failing: %v, record %q", err, record())
	}

	// One that runs is not ended: it is paused first.
	fakerex.SetTabs(t, beside("g="+pane, "a=admiral · one"))
	refused(t, "the governor runs: pause it first", dir, "governor", "--end")
	refused(t, "if any flags in the group [pause end] are set none of the others can be", dir, "governor", "--pause", "--end")

	// Pausing it removes the session and closes its pane, and keeps the
	// record: opening it brings the same session back.
	rexCalls()
	claudeCalls()
	says(t, "The governor is paused: opening it brings it back, with its conversation.\n", dir, "governor", "--pause")
	if got := claudeCalls(); !strings.Contains(got, "rm bbbbbbbb\n") {
		t.Errorf("pausing the governor: %s", got)
	}
	if got := rexCalls(); !strings.Contains(got, "block close block:g\n") || strings.Contains(got, "block:a") {
		t.Errorf("pausing the governor: %s", got)
	}
	if got := record(); got == "" {
		t.Error("the record is gone after a pause")
	}
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+ended)
	says(t, "The governor is paused already.\n", dir, "governor", "--pause")

	// Ending a paused one removes the session and closes its pane, and the
	// record goes: the next governor is a new one.
	fakerex.SetTabs(t, beside("g="+pane, "a=admiral · one"))
	rexCalls()
	claudeCalls()
	t.Setenv(fakeclaude.FailEnv, "rm")
	if _, err := armada(t, dir, "governor", "--end"); err == nil || record() == "" {
		t.Errorf("ending when the session cannot be removed: %v, record %q", err, record())
	}
	t.Setenv(fakeclaude.FailEnv, "")
	claudeCalls()
	rexCalls()
	says(t, "The governor's session is ended: the next one starts anew.\n", dir, "governor", "--end")
	if got := claudeCalls(); !strings.Contains(got, "rm bbbbbbbb\n") {
		t.Errorf("ending the governor: %s", got)
	}
	if got := rexCalls(); !strings.Contains(got, "block close block:g\n") || strings.Contains(got, "block:a") {
		t.Errorf("ending the governor: %s", got)
	}
	if got := record(); got != "" {
		t.Errorf("the record after the end: %q", got)
	}
	says(t, "The governor has no session to pause.\n", dir, "governor", "--pause")
	says(t, "The governor has no session to end.\n", dir, "governor", "--end")

	// The screen's p pauses one, and its d ends one that no longer runs.
	fakerex.SetTabs(t, beside())
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "cccccccc "+done)
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	if id, err := act.Governor(); err != nil || id != "cccccccc-full" {
		t.Errorf("a new governor: %q, %v", id, err)
	}
	if said, err := act.PauseGovernor(); err != nil || said != "The governor is paused: opening it brings it back, with its conversation." || record() == "" {
		t.Errorf("the screen pausing the governor: %q, %v", said, err)
	}
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	claudeCalls()
	if said, err := act.EndGovernor(); err != nil || said != "The governor's session is ended: the next one starts anew." || record() != "" {
		t.Errorf("the screen ending the governor: %q, %v", said, err)
	}
	if got := claudeCalls(); !strings.Contains(got, "rm cccccccc\n") {
		t.Errorf("ending a governor that does not run: %s", got)
	}
}

// inPlace is what lets a session edit files in the main checkout.
const inPlace = `--settings {"worktree":{"bgIsolation":"none"}}`

// Only the governor edits in place. A voyage's agents have a worktree, and
// get no such setting: not when they start, continue or come back.
func TestOnlyTheGovernorEditsInPlace(t *testing.T) {
	dir, worktree := started(t, "one")
	calls := fakeclaude.Install(t)
	none := func(what string, starts int) {
		t.Helper()
		if got := calls(); strings.Count(got, "--bg") != starts || strings.Contains(got, "--settings") {
			t.Errorf("%s: %s", what, got)
		}
	}
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	must(t, dir, "new", "two", "--base", "main")
	none("an admiral that starts", 1)
	write(t, worktree, "shipwright")
	none("a role that starts", 1)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+stopped)
	write(t, worktree, "shipwright")
	none("a role that continues", 1)
	fakeclaude.SetSessions(t)
	must(t, dir, "resume", "one")
	none("a voyage that comes back", 2)
}

// Armada notes which guide the governor's session has read, and says when
// the role's file has another one since.
func TestGovernorGuide(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	file := filepath.Join(dir, ".armada", "roles", "governor.md")
	noted := func() string {
		t.Helper()
		g, err := governor.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return g.Guide
	}
	change := func(line string) {
		t.Helper()
		testkit.Write(t, file, testkit.Read(t, file)+line+"\n")
	}
	mark := func() string {
		t.Helper()
		out, err := armada(t, dir, "guide", "governor")
		if err != nil {
			t.Fatal(err)
		}
		return role.Hash(out)
	}
	status := func() string {
		t.Helper()
		out, err := armada(t, dir, "status")
		if err != nil {
			t.Fatal(err)
		}
		return ansi.Strip(out)
	}

	// Nobody has read a guide before the governor starts.
	t.Setenv(claude.SessionEnv, "")
	first := mark()
	if got := noted(); got != "" {
		t.Errorf("noted without a governor: %q", got)
	}

	// The governor reads its guide as it starts: that one is noted.
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	says(t, "The governor is started: claude attach bbbbbbbb\n", dir, "governor")
	if got := noted(); got != first || got == "" {
		t.Errorf("noted at the start: %q, want %q", got, first)
	}
	if got := status(); got != "governor         ○ idle\n\nNo voyages.\n" {
		t.Errorf("status: %q", got)
	}

	// The file changes: the governor follows an old guide, and the status
	// and the command say so.
	change("Answer in one line.")
	if got := status(); got != "governor         ○ idle  old guide\n\nNo voyages.\n" {
		t.Errorf("status with an old guide: %q", got)
	}
	const note = "The governor's guide has changed since it read it: tell it to run `armada guide governor` again.\n"
	says(t, "The governor runs: claude attach bbbbbbbb\n"+note, dir, "governor")

	// Somebody else reading the guide changes nothing: the user in a
	// shell, or another session.
	second := mark()
	t.Setenv(claude.SessionEnv, "aaaaaaaa-full")
	mark()
	if got := noted(); got != first || second == first {
		t.Errorf("noted for a reader who is not the governor: %q, with %q and then %q", got, first, second)
	}

	// The governor reading it again is noted, and nothing is old.
	t.Setenv(claude.SessionEnv, "bbbbbbbb-full")
	if out, err := armada(t, dir, "guide", "governor"); err != nil || !strings.HasSuffix(out, "Answer in one line.\n") {
		t.Errorf("the guide: %q, %v", out, err)
	}
	if got := noted(); got != second {
		t.Errorf("noted after reading again: %q, want %q", got, second)
	}
	if got := status(); got != "governor         ○ idle\n\nNo voyages.\n" {
		t.Errorf("status after reading again: %q", got)
	}
	says(t, "The governor runs: claude attach bbbbbbbb\n", dir, "governor")

	// A session on the roles says it when it is the governor's file that
	// it changed, and not when it is another's.
	t.Setenv(fakeclaude.EditEnv, filepath.Join(dir, ".armada", "roles", "surveyor.md"))
	if out, err := armada(t, dir, "role", "edit"); err != nil || strings.Contains(out, note) {
		t.Errorf("role edit of another role: %q, %v", out, err)
	}
	t.Setenv(fakeclaude.EditEnv, file)
	if out, err := armada(t, dir, "role", "edit"); err != nil || !strings.HasSuffix(out, note) {
		t.Errorf("role edit of the governor's role: %q, %v", out, err)
	}
	t.Setenv(fakeclaude.EditEnv, "")
	t.Setenv(claude.SessionEnv, "bbbbbbbb-full")
	second = mark()
	if got := status(); got != "governor         ○ idle\n\nNo voyages.\n" {
		t.Errorf("status after the edit was read: %q", got)
	}

	// A guide of another role is nobody's to note, and without the role's
	// file nothing is said of the governor.
	if _, err := armada(t, dir, "guide", "surveyor"); err != nil || noted() != second {
		t.Errorf("after the surveyor's guide: %q, %v", noted(), err)
	}
	whole := testkit.Read(t, file)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if got := status(); got != "governor         ○ idle\n\nNo voyages.\n" {
		t.Errorf("status without the role file: %q", got)
	}
	testkit.Write(t, file, whole)

	// A record that cannot be written is said, and the guide is printed
	// all the same.
	change("Answer in two lines.")
	folder := filepath.Dir(governor.File(dir))
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(folder, 0o755) })
	said := errOutput(t)
	out, err := armada(t, dir, "guide", "governor")
	if err != nil || !strings.HasSuffix(out, "Answer in two lines.\n") || !strings.Contains(said.String(), "could not note that the governor read it") {
		t.Errorf("a record that cannot be written: %q, %q, %v", out, said.String(), err)
	}
	if got := noted(); got != second {
		t.Errorf("noted in a record that cannot be written: %q", got)
	}
}

// Two commands that open the governor at once start one session, or bring it
// back once: the second waits, and finds the one that the first started.
func TestOneGovernorAtATime(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	calls := fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "bbbbbbbb "+done)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	said := make(chan string)
	for range 2 {
		go func() {
			_, did, err := ensureGovernor(dir)
			if err != nil {
				t.Error(err)
			}
			said <- did
		}()
	}
	if did := []string{<-said, <-said}; !slices.Contains(did, "is started") || !slices.Contains(did, "runs") {
		t.Errorf("two at once: %q", did)
	}
	if got := calls(); strings.Count(got, "--bg") != 1 {
		t.Errorf("calls: %s", got)
	}

	// Ending it waits too, and ends the session that was being started.
	unlock, err := governor.Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		defer unlock()
		time.Sleep(50 * time.Millisecond)
		if err := (governor.Governor{SessionID: "cccccccc-full"}).Save(dir); err != nil {
			t.Error(err)
		}
	}()
	must(t, dir, "governor", "--end")
	if got := calls(); !strings.Contains(got, "rm cccccccc\n") {
		t.Errorf("calls: %s", got)
	}
}

// What can go wrong around the governor is said, and nothing half-done is
// recorded.
func TestGovernorErrors(t *testing.T) {
	dir := testkit.Repo(t)
	// Without Armada's folder there is no governor.
	refused(t, "armada init", dir, "governor")
	must(t, dir, "init")
	fakeclaude.Install(t)

	// A session that does not start leaves no record.
	refused(t, "the governor did not start", dir, "governor")
	if g, err := governor.Load(dir); err != nil || g.SessionID != "" {
		t.Errorf("recorded all the same: %+v, %v", g, err)
	}

	// Claude Code not answering stops the governor, its end and the tree.
	if err := (governor.Governor{SessionID: "bbbbbbbb-full"}).Save(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeclaude.FailEnv, "agents")
	for _, args := range [][]string{{"governor"}, {"governor", "--end"}, {"status"}} {
		refused(t, "claude agents", dir, args...)
	}
	t.Setenv(fakeclaude.FailEnv, "")

	// A record that does not read is said by each of them.
	testkit.Write(t, governor.File(dir), "not json")
	for _, args := range [][]string{{"governor"}, {"governor", "--end"}, {"status"}} {
		refused(t, "governor.json", dir, args...)
	}
	os.Remove(governor.File(dir))

	// The governor's guide is a role file: without it, Armada says how to
	// get it back.
	os.Remove(filepath.Join(dir, ".armada", "roles", "governor.md"))
	refused(t, "`armada init` writes the roles", dir, "governor")
}

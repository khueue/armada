package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakegh"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

func TestVoyageLife(t *testing.T) {
	dir := testkit.Repo(t)
	calls := fakeclaude.Install(t)
	must(t, dir, "init")

	// New: a worktree, a folder and an admiral.
	fakeclaude.SetSessions(t, "aaaaaaaa "+busy)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	if _, err := armada(t, dir, "new", "bad name"); err == nil {
		t.Error("want an error for a bad name")
	}
	must(t, dir, "new", "group/one", "--base", "main", "--", "the", "ticket")
	if _, err := armada(t, dir, "new", "group/one", "--base", "main"); err == nil {
		t.Error("want an error for a voyage that exists")
	}
	worktree := worktreeOf(t, dir, "group/one")
	m := find(t, dir, "group/one")
	if m.Branch != "group/one" || m.Base != "main" || m.Agents["admiral"].SessionID != "aaaaaaaa-full" {
		t.Errorf("voyage: %+v", m)
	}
	if got := calls(); !strings.Contains(got, "--bg -n group/one -- You are the admiral") || !strings.Contains(got, "Its folder is "+m.Folder) || !strings.Contains(got, "the ticket") {
		t.Errorf("calls: %s", got)
	}

	// Start: only from the voyage's worktree, and only the other roles.
	task := taskFile(t)
	if _, err := armada(t, dir, "start", "reviewer", "--task", task); err == nil {
		t.Error("want an error outside the voyage's worktree")
	}
	if _, err := armada(t, worktree, "start", "admiral", "--task", task); err == nil {
		t.Error("want an error for the admiral")
	}
	if _, err := armada(t, worktree, "start", "reviewer", "--task", "missing"); err == nil {
		t.Error("want an error for a missing task file")
	}
	if _, err := armada(t, worktree, "wait", "reviewer"); err == nil {
		t.Error("want an error for a role without a task")
	}
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	// A model in the role's file is given on every start and resume.
	roleFile := filepath.Join(dir, ".armada", "roles", "reviewer.md")
	text := testkit.Read(t, roleFile)
	testkit.Write(t, roleFile, strings.Replace(text, "---\n", "---\nmodel: haiku\n", 1))
	says(t, "reviewer: task reviewer-1\n", worktree, "start", "reviewer", "--task", task)
	m = find(t, dir, "group/one")
	if got := testkit.Read(t, m.TaskFile("reviewer-1")); got != "do it" {
		t.Errorf("task file: %q", got)
	}
	if !testkit.Exists(task) {
		t.Error("a task file outside the voyage's folder stays")
	}
	if got := calls(); !strings.Contains(got, "--bg -n group/one reviewer --model haiku --tools Read,Bash,Grep,Glob -- Your task: "+m.TaskFile("reviewer-1")) {
		t.Errorf("calls: %s", got)
	}
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "reviewer      ● working") || !strings.Contains(out, "review") {
		t.Errorf("status: %s", out)
	}

	// Wait: each way a session can look without a report.
	for state, want := range map[string]int{waiting: exitPrompt, asking: exitAsking, done: exitEnded} {
		fakeclaude.SetSessions(t, "bbbbbbbb "+state)
		if _, err := armada(t, worktree, "wait", "reviewer"); exitCode(err) != want {
			t.Errorf("wait with %s: %v", state, err)
		}
	}
	fakeclaude.SetSessions(t)
	if _, err := armada(t, worktree, "wait", "reviewer"); exitCode(err) != exitEnded {
		t.Errorf("wait with no session: %v", err)
	}
	if m = find(t, dir, "group/one"); m.Tasks[0].Status != voyage.TaskFailed {
		t.Errorf("task: %+v", m.Tasks[0])
	}

	// Wait: a report ends it, whatever the session looks like.
	fakeclaude.SetSessions(t, "bbbbbbbb "+busy)
	go func() {
		time.Sleep(50 * time.Millisecond)
		os.WriteFile(m.ReportFile("reviewer-1"), []byte("pass"), 0o644)
	}()
	says(t, "reviewer: "+m.ReportFile("reviewer-1")+"\n", worktree, "wait", "reviewer")
	if m = find(t, dir, "group/one"); m.Tasks[0].Status != voyage.TaskReported {
		t.Errorf("task: %+v", m.Tasks[0])
	}

	// A second task continues the same session, after removing it. A task
	// written in the voyage's tasks folder is moved there, not copied.
	fakeclaude.SetSessions(t, "bbbbbbbb "+done)
	inside := filepath.Join(m.Folder, "tasks", "my-task.md")
	testkit.Write(t, inside, "again")
	says(t, "reviewer: task reviewer-2\n", worktree, "start", "reviewer", "--task", inside)
	if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n--bg --resume bbbbbbbb-full --model haiku --tools Read,Bash,Grep,Glob -- Your task: "+m.TaskFile("reviewer-2")) {
		t.Errorf("calls: %s", got)
	}

	if testkit.Exists(inside) {
		t.Error("the task file written in the tasks folder is still there")
	}
	if got := testkit.Read(t, m.TaskFile("reviewer-2")); got != "again" {
		t.Errorf("second task file: %q", got)
	}

	// Stop: a working agent stops and its task fails; one that is not
	// running, or was stopped before, is left alone.
	fakeclaude.SetSessions(t, "bbbbbbbb "+busy, "dddddddd "+stopped)
	m = find(t, dir, "group/one")
	m.Agents["implementor"] = voyage.Agent{SessionID: "dddddddd-full"}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if out, err := armada(t, worktree, "stop", "reviewer", "implementor", "challenger"); err != nil ||
		out != "reviewer: stopped\nimplementor: not running\nchallenger: not running\n" {
		t.Errorf("stop: %q, %v", out, err)
	}
	if got := calls(); !strings.HasSuffix(got, "stop bbbbbbbb\n") {
		t.Errorf("calls: %s", got)
	}
	if m = find(t, dir, "group/one"); m.Tasks[1].Status != voyage.TaskFailed || m.Tasks[0].Status != voyage.TaskReported {
		t.Errorf("tasks: %+v", m.Tasks)
	}
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "implementor   ■ stopped") {
		t.Errorf("status: %s", out)
	}
	if _, err := armada(t, worktree, "stop", "admiral"); err == nil {
		t.Error("want an error for the admiral")
	}
	fakeclaude.SetSessions(t, "bbbbbbbb "+done)

	// A session that does not start leaves a failed task.
	t.Setenv(fakeclaude.IDEnv, "")
	refused(t, "not trusted", worktree, "start", "challenger", "--task", task)
	if m = find(t, dir, "group/one"); m.Tasks[2].Status != voyage.TaskFailed || m.Agents["challenger"].SessionID != "" {
		t.Errorf("voyage: %+v", m)
	}
	refused(t, "its admiral did not start", dir, "new", "two", "--base", "main")
}

func TestStartAndRenameWhenRexFails(t *testing.T) {
	dir, worktree := started(t, "one")
	task := taskFile(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy, "cccccccc "+busy)
	fakerex.Install(t)
	fakerex.SetWindows(t, "")
	stderr := errOutput(t)

	// In Rex the agent starts all the same, and Armada says its pane did
	// not open.
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	says(t, "reviewer: task reviewer-1\n", worktree, "start", "reviewer", "--task", task)
	if got := stderr.String(); !strings.HasPrefix(got, "The agent runs, but its pane did not open: ") {
		t.Errorf("start said: %q", got)
	}
	if m := find(t, dir, "one"); len(m.Tasks) != 1 || m.Tasks[0].Status != voyage.TaskWorking || m.Agents["reviewer"].SessionID != "bbbbbbbb-full" {
		t.Errorf("voyage: %+v", m)
	}
	// The same for a rename and the panes' labels.
	stderr.Reset()
	says(t, "Voyage two: branch two\n", worktree, "rename", "two")
	if got := stderr.String(); !strings.HasPrefix(got, "The voyage is renamed, but its panes are not: ") {
		t.Errorf("rename said: %q", got)
	}

	// Outside Rex nothing is said.
	t.Setenv("REX_BLOCK", "")
	stderr.Reset()
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	must(t, worktree, "start", "challenger", "--task", task)
	must(t, worktree, "rename", "three")
	if got := stderr.String(); got != "" {
		t.Errorf("said outside Rex: %q", got)
	}
}

// Stopping an agent that does not run leaves the record alone: another
// command may be writing it.
func TestStopWritesNothingForNothing(t *testing.T) {
	dir, worktree := started(t, "one")
	m := find(t, dir, "one")
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(m.Folder, "voyage.json"), old, old); err != nil {
		t.Fatal(err)
	}
	says(t, "reviewer: not running\n", worktree, "stop", "reviewer")
	if m, err := voyage.Find(dir, "one"); err != nil || time.Since(m.Active) < 47*time.Hour {
		t.Errorf("the record was written: %v, %v", m.Active, err)
	}
}

func TestWhenClaudeFails(t *testing.T) {
	dir, worktree := started(t, "one")
	task := taskFile(t)
	fakegh.Install(t, "[]")
	fakerex.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	must(t, worktree, "start", "reviewer", "--task", task)
	one := func() voyage.Voyage { return find(t, dir, "one") }

	// A stop that fails is an error and leaves the task as it was; the
	// other roles are still seen to.
	t.Setenv(fakeclaude.FailEnv, "stop")
	out, err := armada(t, worktree, "stop", "reviewer", "implementor")
	if err == nil || !strings.Contains(err.Error(), "claude stop bbbbbbbb: fake claude: stop failed") || out != "implementor: not running\n" {
		t.Errorf("stop: %q, %v", out, err)
	}
	if m := one(); m.Tasks[0].Status != voyage.TaskWorking {
		t.Errorf("task after a stop that failed: %+v", m.Tasks[0])
	}

	// Sessions that cannot be listed stop every command that needs them,
	// before it changes anything.
	t.Setenv(fakeclaude.FailEnv, "agents")
	for _, c := range []struct {
		dir  string
		args []string
	}{
		{dir, []string{"status"}},
		{dir, []string{"open", "one"}},
		{dir, []string{"close", "one"}},
		{dir, []string{"resume", "one"}},
		{worktree, []string{"stop", "reviewer"}},
		{worktree, []string{"wait", "reviewer"}},
	} {
		refused(t, "claude agents", c.dir, c.args...)
	}
	if m := one(); m.Closed || len(m.Tasks) != 1 || m.Tasks[0].Status != voyage.TaskWorking {
		t.Errorf("voyage: %+v", m)
	}

	// A session that cannot be removed cannot be continued: the new task
	// fails.
	t.Setenv(fakeclaude.FailEnv, "rm")
	refused(t, "claude rm bbbbbbbb", worktree, "start", "reviewer", "--task", task)
	if m := one(); len(m.Tasks) != 2 || m.Tasks[1].Status != voyage.TaskFailed {
		t.Errorf("tasks: %+v", m.Tasks)
	}

	// Close: an agent's session that cannot be removed stops it, and the
	// voyage stays open.
	if _, err := armada(t, dir, "close", "one"); err == nil || one().Closed {
		t.Errorf("close: %v, closed %v", err, one().Closed)
	}
	// The admiral's goes last, after the close is recorded.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	if _, err := armada(t, dir, "close", "one"); err == nil || !one().Closed {
		t.Errorf("close with only the admiral left: %v, closed %v", err, one().Closed)
	}

	// Remove: nothing goes while a session cannot be removed.
	refused(t, "claude rm aaaaaaaa", dir, "rm", "one", "--yes")
	if !testkit.Exists(worktree) {
		t.Error("the worktree went")
	}
	t.Setenv(fakeclaude.FailEnv, "")
	says(t, "Voyage one deleted\n", dir, "rm", "one", "--yes")
}

// What another command records while an agent starts stays: here the report
// that "armada wait" noted, and the pull request.
func TestStartKeepsWhatOthersWrite(t *testing.T) {
	dir, _ := started(t, "one")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	stale := find(t, dir, "one")
	other := stale
	if err := other.Change(func(v *voyage.Voyage) {
		v.PR = 7
		v.AddTask("implementor", time.Now())
		v.SetStatus("implementor-1", voyage.TaskReported)
	}); err != nil {
		t.Fatal(err)
	}
	r, err := role.Find(dir, "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handTask(dir, &stale, r, []byte("do it")); err != nil {
		t.Fatal(err)
	}
	if v := find(t, dir, "one"); v.PR != 7 || len(v.Tasks) != 2 || v.Tasks[0].Status != voyage.TaskReported || v.Agents["reviewer"].SessionID != "bbbbbbbb-full" {
		t.Errorf("voyage: %+v", v)
	}
}

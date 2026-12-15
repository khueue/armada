package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakegh"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/voyage"
)

func TestMain(m *testing.M) {
	fakeclaude.RunIfInvoked()
	fakerex.RunIfInvoked()
	fakegh.RunIfInvoked()
	os.Unsetenv("REX_BLOCK") // tests are outside Rex unless they install the fake
	os.Exit(m.Run())
}

// stdin is what the next command reads.
var stdin string

// Armada runs a command in dir and returns what it printed.
func armada(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	t.Chdir(dir)
	newBase, newBranch, startTask, statusJSON, rmYes = "", "", "", false, false
	newFlags()
	rootCmd.SetIn(strings.NewReader(stdin))
	stdin = ""
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetArgs(args)
	err := Execute()
	return out.String(), err
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
}

// repo makes a git repo with one commit and returns its folder.
func repo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "first")
	return dir
}

// worktreeOf returns the folder of the named voyage's worktree.
func worktreeOf(t *testing.T, dir, name string) string {
	t.Helper()
	v, err := voyage.Find(dir, name)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, v.Worktree)
}

func agents(sessions ...string) string {
	entries := []string{}
	for _, s := range sessions {
		id, rest, _ := strings.Cut(s, " ")
		entries = append(entries, `{"id":"`+id+`","sessionId":"`+id+`-full",`+rest+`}`)
	}
	return "[" + strings.Join(entries, ",") + "]"
}

const (
	done    = `"status":"idle","state":"done"`
	busy    = `"status":"busy","state":"working"`
	asking  = `"status":"idle","state":"blocked"`
	waiting = `"status":"waiting","waitingFor":"permission prompt","state":"blocked"`
)

func exitCode(err error) int {
	if exit, ok := errors.AsType[*ExitError](err); ok {
		return exit.Code
	}
	return -1
}

func TestOutsideARepoAndWithoutInit(t *testing.T) {
	if _, err := armada(t, t.TempDir(), "status"); err == nil || !strings.Contains(err.Error(), "not in a git repository") {
		t.Errorf("outside a repo: %v", err)
	}
	dir := repo(t)
	for _, args := range [][]string{{"status"}, {"new", "x"}, {}} {
		if _, err := armada(t, dir, args...); err == nil || !strings.Contains(err.Error(), "armada init") {
			t.Errorf("%v without init: %v", args, err)
		}
	}
}

func TestInit(t *testing.T) {
	dir := repo(t)
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("bin/"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := armada(t, dir, "init"); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if string(data) != "bin/\n.armada/\n" {
		t.Errorf(".gitignore: %q", data)
	}
	fakeclaude.Install(t, "[]")
	if out, err := armada(t, dir, "status"); err != nil || out != "No voyages.\n" {
		t.Errorf("status: %q, %v", out, err)
	}

	// A repo that ignores the folder elsewhere keeps its .gitignore.
	other := repo(t)
	if err := os.WriteFile(filepath.Join(other, ".git", "info", "exclude"), []byte(".armada/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := armada(t, other, "init"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(other, ".gitignore")); err == nil {
		t.Error("init wrote a .gitignore the repo did not need")
	}
}

func TestGuideAndRoles(t *testing.T) {
	dir := repo(t)
	if _, err := armada(t, dir, "guide"); err == nil || !strings.Contains(err.Error(), "armada init") {
		t.Errorf("guide without roles: %v", err)
	}
	if out, err := armada(t, dir, "init"); err != nil || !strings.Contains(out, "Roles written to .armada/roles: admiral, challenger, implementor, reviewer\n") {
		t.Errorf("init: %q, %v", out, err)
	}
	file := func(role string) string { return filepath.Join(dir, ".armada", "roles", role+".md") }

	// A role is its file: what is edited there is what Armada uses, and
	// init leaves it alone.
	text := "---\ndescription: Reads plans.\n# a note\nmodel: haiku\ntools: Read, Grep\n---\n\nYou read plans.\n"
	for _, role := range []string{"planner", "reviewer"} {
		if err := os.WriteFile(file(role), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := armada(t, dir, "init"); err != nil || strings.Contains(out, "Roles written") {
		t.Errorf("second init: %q, %v", out, err)
	}
	if out, err := armada(t, dir, "guide", "reviewer"); err != nil || out != "You read plans.\n" {
		t.Errorf("guide reviewer: %q, %v", out, err)
	}
	// The admiral's guide ends with the roles it can use.
	out, err := armada(t, dir, "guide")
	if err != nil || !strings.Contains(out, "# Armada: the admiral") || strings.Contains(out, "description:") ||
		!strings.HasSuffix(out, "- `planner`: Reads plans.\n- `reviewer`: Reads plans.\n") || strings.Contains(out, "- `admiral`") {
		t.Errorf("guide: %q, %v", out, err)
	}
	out, err = armada(t, dir, "role", "ls")
	if err != nil || !strings.HasPrefix(out, "admiral\n  model: default\n  tools: all\n") ||
		!strings.Contains(out, "planner\n  model: haiku\n  tools: Read, Grep\n  Reads plans.\n") {
		t.Errorf("role ls: %q, %v", out, err)
	}

	// A file without settings is all guide; a broken one names its line.
	if err := os.WriteFile(file("planner"), []byte("Just a guide.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := armada(t, dir, "guide", "planner"); err != nil || out != "Just a guide.\n" {
		t.Errorf("guide without settings: %q, %v", out, err)
	}
	for text, want := range map[string]string{
		"---\nmodel: x\ncolour: red\n---\n": "planner.md:3: unknown setting \"colour\"",
		"---\nmodel\n---\n":                 "planner.md:2: want \"name: value\"",
		"---\nmodel: x\n":                   "planner.md:1: the settings start",
	} {
		if err := os.WriteFile(file("planner"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := armada(t, dir, "role", "ls"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %s", text, err, want)
		}
	}
	os.Remove(file("planner"))
	for _, name := range []string{"captain", "No/Such"} {
		if _, err := armada(t, dir, "guide", name); err == nil {
			t.Errorf("want an error for the role %s", name)
		}
	}

	// role edit hands Claude the job, in the main checkout.
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv(fakeclaude.LogEnv, log)
	fakeclaude.Install(t, "[]")
	if out, err := armada(t, dir, "role", "edit"); err != nil || out != "Roles: admiral, challenger, implementor, reviewer\n" {
		t.Errorf("role edit: %q, %v", out, err)
	}
	if calls, _ := os.ReadFile(log); !strings.HasPrefix(string(calls), "Help me work on the Armada roles") ||
		!strings.Contains(string(calls), "ask me which role to change or create") {
		t.Errorf("role edit calls: %s", calls)
	}
	if _, err := armada(t, dir, "role", "edit", "reviewer"); err == nil {
		t.Error("role edit takes no name")
	}
	// A file that came out broken is said at once.
	if err := os.WriteFile(file("planner"), []byte("---\nmodel\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := armada(t, dir, "role", "edit"); err == nil || !strings.Contains(err.Error(), "planner.md:2") {
		t.Errorf("role edit leaving a broken file: %v", err)
	}
	os.Remove(file("planner"))
	// Without the admiral's file no voyage starts.
	os.Remove(file("admiral"))
	if _, err := armada(t, dir, "new", "x", "--base", "main"); err == nil || !strings.Contains(err.Error(), "no role \"admiral\"") {
		t.Errorf("new without an admiral: %v", err)
	}
}

func TestVoyageLife(t *testing.T) {
	dir := repo(t)
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv(fakeclaude.LogEnv, log)
	waitEvery, waitGrace = time.Millisecond, 0
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}

	// New: a worktree, a folder and an admiral.
	fakeclaude.Install(t, agents("aaaaaaaa "+busy))
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	if _, err := armada(t, dir, "new", "bad name"); err == nil {
		t.Error("want an error for a bad name")
	}
	if _, err := armada(t, dir, "new", "group/one", "--base", "main", "--", "the", "ticket"); err != nil {
		t.Fatal(err)
	}
	if _, err := armada(t, dir, "new", "group/one", "--base", "main"); err == nil {
		t.Error("want an error for a voyage that exists")
	}
	worktree := worktreeOf(t, dir, "group/one")
	m, err := voyage.Find(dir, "group/one")
	if err != nil {
		t.Fatal(err)
	}
	if m.Branch != "group/one" || m.Base != "main" || m.Agents["admiral"].SessionID != "aaaaaaaa-full" {
		t.Errorf("voyage: %+v", m)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "--bg -n group/one -- You are the admiral") || !strings.Contains(string(calls), "Its folder is "+m.Folder) || !strings.Contains(string(calls), "the ticket") {
		t.Errorf("calls: %s", calls)
	}

	// Start: only from the voyage's worktree, and only the other roles.
	task := filepath.Join(t.TempDir(), "task.md")
	if err := os.WriteFile(task, []byte("do it"), 0o644); err != nil {
		t.Fatal(err)
	}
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
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+busy))
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	// A model in the role's file is given on every start and resume.
	roleFile := filepath.Join(dir, ".armada", "roles", "reviewer.md")
	text, _ := os.ReadFile(roleFile)
	if err := os.WriteFile(roleFile, []byte(strings.Replace(string(text), "---\n", "---\nmodel: haiku\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := armada(t, worktree, "start", "reviewer", "--task", task); err != nil || out != "reviewer: task reviewer-1\n" {
		t.Fatalf("start: %q, %v", out, err)
	}
	m, _ = voyage.Find(dir, "group/one")
	if got, _ := os.ReadFile(m.TaskFile("reviewer-1")); string(got) != "do it" {
		t.Errorf("task file: %q", got)
	}
	if _, err := os.Stat(task); err != nil {
		t.Error("a task file outside the voyage's folder stays")
	}
	calls, _ = os.ReadFile(log)
	if !strings.Contains(string(calls), "--bg -n group/one reviewer --model haiku --tools Read,Bash,Grep,Glob -- Your task: "+m.TaskFile("reviewer-1")) {
		t.Errorf("calls: %s", calls)
	}
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "reviewer      working") || !strings.Contains(out, "review") {
		t.Errorf("status: %s", out)
	}

	// Wait: each way a session can look without a report.
	for state, want := range map[string]int{waiting: exitPrompt, asking: exitAsking, done: exitEnded} {
		fakeclaude.Install(t, agents("bbbbbbbb "+state))
		if _, err := armada(t, worktree, "wait", "reviewer"); exitCode(err) != want {
			t.Errorf("wait with %s: %v", state, err)
		}
	}
	fakeclaude.Install(t, "[]")
	if _, err := armada(t, worktree, "wait", "reviewer"); exitCode(err) != exitEnded {
		t.Errorf("wait with no session: %v", err)
	}
	if m, _ = voyage.Find(dir, "group/one"); m.Tasks[0].Status != voyage.TaskFailed {
		t.Errorf("task: %+v", m.Tasks[0])
	}

	// Wait: a report ends it, whatever the session looks like.
	fakeclaude.Install(t, agents("bbbbbbbb "+busy))
	go func() {
		time.Sleep(50 * time.Millisecond)
		os.WriteFile(m.ReportFile("reviewer-1"), []byte("pass"), 0o644)
	}()
	if out, err := armada(t, worktree, "wait", "reviewer"); err != nil || out != "reviewer: "+m.ReportFile("reviewer-1")+"\n" {
		t.Fatalf("wait: %q, %v", out, err)
	}
	if m, _ = voyage.Find(dir, "group/one"); m.Tasks[0].Status != voyage.TaskReported {
		t.Errorf("task: %+v", m.Tasks[0])
	}

	// A second task continues the same session, after removing it. A task
	// written in the voyage's tasks folder is moved there, not copied.
	fakeclaude.Install(t, agents("bbbbbbbb "+done))
	inside := filepath.Join(m.Folder, "tasks", "my-task.md")
	if err := os.WriteFile(inside, []byte("again"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := armada(t, worktree, "start", "reviewer", "--task", inside); err != nil || out != "reviewer: task reviewer-2\n" {
		t.Fatalf("second start: %q, %v", out, err)
	}
	calls, _ = os.ReadFile(log)
	if !strings.Contains(string(calls), "rm bbbbbbbb\n--bg --resume bbbbbbbb-full --model haiku --tools Read,Bash,Grep,Glob -- Your task: "+m.TaskFile("reviewer-2")) {
		t.Errorf("calls: %s", calls)
	}

	if _, err := os.Stat(inside); err == nil {
		t.Error("the task file written in the tasks folder is still there")
	}
	if got, _ := os.ReadFile(m.TaskFile("reviewer-2")); string(got) != "again" {
		t.Errorf("second task file: %q", got)
	}

	// Stop: a working agent stops and its task fails; one that is not
	// running, or was stopped before, is left alone.
	fakeclaude.Install(t, agents("bbbbbbbb "+busy, "dddddddd "+`"status":null,"state":"stopped"`))
	m, _ = voyage.Find(dir, "group/one")
	m.Agents["implementor"] = voyage.Agent{SessionID: "dddddddd-full"}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if out, err := armada(t, worktree, "stop", "reviewer", "implementor", "challenger"); err != nil ||
		out != "reviewer: stopped\nimplementor: not running\nchallenger: not running\n" {
		t.Errorf("stop: %q, %v", out, err)
	}
	calls, _ = os.ReadFile(log)
	if !strings.HasSuffix(string(calls), "stop bbbbbbbb\n") {
		t.Errorf("calls: %s", calls)
	}
	if m, _ = voyage.Find(dir, "group/one"); m.Tasks[1].Status != voyage.TaskFailed || m.Tasks[0].Status != voyage.TaskReported {
		t.Errorf("tasks: %+v", m.Tasks)
	}
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "implementor   stopped") {
		t.Errorf("status: %s", out)
	}
	if _, err := armada(t, worktree, "stop", "admiral"); err == nil {
		t.Error("want an error for the admiral")
	}
	fakeclaude.Install(t, agents("bbbbbbbb "+done))

	// A session that does not start leaves a failed task.
	t.Setenv(fakeclaude.IDEnv, "")
	if _, err := armada(t, worktree, "start", "challenger", "--task", task); err == nil || !strings.Contains(err.Error(), "not trusted") {
		t.Errorf("start without trust: %v", err)
	}
	if m, _ = voyage.Find(dir, "group/one"); m.Tasks[2].Status != voyage.TaskFailed || m.Agents["challenger"].SessionID != "" {
		t.Errorf("voyage: %+v", m)
	}
	if _, err := armada(t, dir, "new", "two", "--base", "main"); err == nil || !strings.Contains(err.Error(), "its admiral did not start") {
		t.Errorf("new without trust: %v", err)
	}
}

func TestPanes(t *testing.T) {
	dir := repo(t)
	waitEvery, waitGrace = time.Millisecond, 0
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	if _, err := armada(t, dir, "new", "one", "--base", "main"); err != nil {
		t.Fatal(err)
	}
	worktree := worktreeOf(t, dir, "one")
	task := filepath.Join(t.TempDir(), "task.md")
	if err := os.WriteFile(task, []byte("do it"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := armada(t, dir, "open", "one"); err == nil || !strings.Contains(err.Error(), "need Rex") {
		t.Errorf("open outside Rex: %v", err)
	}

	log := fakerex.Install(t)
	calls := func() string {
		data, _ := os.ReadFile(log)
		os.Remove(log)
		return string(data)
	}
	split := func(anchor, direction string, ratio int, role, id string) string {
		return fmt.Sprintf("split -b %s --split=%s --ratio %d --label one %s --focus=false -c %s --json -- claude attach %s\n",
			anchor, direction, ratio, role, worktree, id)
	}
	tab := func(panes ...string) string {
		blocks := []string{`{"block_id":"block:test","label":"shell"}`}
		for _, p := range panes {
			id, label, _ := strings.Cut(p, "=")
			blocks = append(blocks, `{"block_id":"block:`+id+`","label":"`+label+`"}`)
		}
		return `{"windows":[{"window_id":"window:other","layers":[{"blocks":[{"block_id":"block:x","label":"two admiral"}]}]},` +
			`{"window_id":"window:w","layers":[{"blocks":[` + strings.Join(blocks, ",") + `]}]}]}`
	}

	// The voyage is shown nowhere: a start opens no pane.
	fakerex.SetWindows(t, tab())
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+busy, "cccccccc "+busy))
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	if _, err := armada(t, worktree, "start", "implementor", "--task", task); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "window ls --json\n" {
		t.Errorf("start with the voyage not shown: %s", got)
	}
	if _, err := armada(t, dir, "open", "missing"); err == nil {
		t.Error("want an error for a voyage that does not exist")
	}
	calls()

	// Open: the admiral to the right of this pane, the others to its right.
	if _, err := armada(t, dir, "open", "one"); err != nil {
		t.Fatal(err)
	}
	want := "window ls --json\n" +
		split("block:test", "right", 80, "admiral", "aaaaaaaa") +
		split("block:one admiral", "right", 50, "implementor", "bbbbbbbb") +
		"focus block:one admiral\n"
	if got := calls(); got != want {
		t.Errorf("open:\n%s\nwant:\n%s", got, want)
	}

	// With the voyage shown, a start adds the agent's pane below the last.
	fakerex.SetWindows(t, tab("l=one admiral", "i=one implementor"))
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	if _, err := armada(t, worktree, "start", "reviewer", "--task", task); err != nil {
		t.Fatal(err)
	}
	want = "window ls --json\n" + split("block:i", "below", 50, "reviewer", "cccccccc")
	if got := calls(); got != want {
		t.Errorf("start with the voyage shown:\n%s\nwant:\n%s", got, want)
	}

	// Opening swaps: another voyage's panes in this tab close first. A
	// pane counts as a voyage's when its label starts with the name of one.
	two := voyage.Voyage{Name: "two", Folder: voyage.FolderOf(dir, "two")}
	if err := two.Save(); err != nil {
		t.Fatal(err)
	}
	// lost admiral comes back on the left, and the asked-for pane is focused.
	fakerex.SetWindows(t, tab("i=one implementor", "r=one reviewer", "o1=two admiral", "o2=two reviewer", "u=my notes"))
	if err := openVoyage(dir, "one", "reviewer"); err != nil {
		t.Fatal(err)
	}
	want = "window ls --json\nblock close block:o1 block:o2\n" + split("block:i", "left", 50, "admiral", "aaaaaaaa") + "focus block:r\n"
	if got := calls(); got != want {
		t.Errorf("open again:\n%s\nwant:\n%s", got, want)
	}

	// A pane that went comes back above the one that was below it.
	fakerex.SetWindows(t, tab("l=one admiral", "r=one reviewer"))
	if err := openVoyage(dir, "one", "implementor"); err != nil {
		t.Fatal(err)
	}
	want = "window ls --json\n" + split("block:r", "above", 50, "implementor", "bbbbbbbb") + "focus block:one implementor\n"
	if got := calls(); got != want {
		t.Errorf("open with a pane gone:\n%s\nwant:\n%s", got, want)
	}

	// A session that Rex cannot place, as the admiral's is, looks in every
	// Rex session for the tab that shows the voyage.
	t.Setenv(fakerex.LostEnv, "1")
	fakerex.SetWindows(t, tab("l=one admiral", "i=one implementor"))
	if _, err := armada(t, worktree, "start", "reviewer", "--task", task); err != nil {
		t.Fatal(err)
	}
	want = "window ls --json\nls --json\nwindow ls -s session:s1 --json\n" + split("block:i", "below", 50, "reviewer", "cccccccc")
	if got := calls(); got != want {
		t.Errorf("start from a lost session:\n%s\nwant:\n%s", got, want)
	}
	t.Setenv(fakerex.LostEnv, "")

	// Leaving the screen closes the agents' panes in its tab, of any
	// voyage, and nothing else.
	fakerex.SetWindows(t, tab("l=one admiral", "o=two reviewer", "u=my notes"))
	if err := closePanes(dir); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "window ls --json\nblock close block:l block:o\n" {
		t.Errorf("close panes: %s", got)
	}
	fakerex.SetWindows(t, tab())
	if err := closePanes(dir); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "window ls --json\n" {
		t.Errorf("close no panes: %s", got)
	}

	// This pane is in no tab.
	fakerex.SetWindows(t, `{"windows":[]}`)
	if _, err := armada(t, dir, "open", "one"); err == nil || !strings.Contains(err.Error(), "no tab holds") {
		t.Errorf("open from an unknown pane: %v", err)
	}

	// Nothing to show, and Rex failing.
	fakerex.SetWindows(t, tab())
	fakeclaude.Install(t, "[]")
	if _, err := armada(t, dir, "open", "one"); err == nil || !strings.Contains(err.Error(), "no running session") {
		t.Errorf("open with no sessions: %v", err)
	}
	fakerex.SetWindows(t, "")
	if _, err := armada(t, dir, "open", "one"); err == nil {
		t.Error("want an error when rex fails")
	}
	if err := closePanes(dir); err == nil {
		t.Error("want an error when rex fails")
	}
}

func TestCloseAndResume(t *testing.T) {
	dir := repo(t)
	remote := t.TempDir()
	gitRun(t, remote, "init", "-q", "--bare")
	gitRun(t, dir, "remote", "add", "origin", remote)
	gitRun(t, dir, "push", "-q", "origin", "main")
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv(fakeclaude.LogEnv, log)
	calls := func() string {
		data, _ := os.ReadFile(log)
		os.Remove(log)
		return string(data)
	}
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+busy))
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	if _, err := armada(t, dir, "new", "one"); err != nil {
		t.Fatal(err)
	}
	worktree := worktreeOf(t, dir, "one")
	task := filepath.Join(t.TempDir(), "task.md")
	if err := os.WriteFile(task, []byte("do it"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	for _, role := range []string{"implementor", "challenger"} {
		if _, err := armada(t, worktree, "start", role, "--task", task); err != nil {
			t.Fatal(err)
		}
	}
	m, _ := voyage.Find(dir, "one")
	m.Agents["challenger"] = voyage.Agent{SessionID: "cccccccc-full"}
	m.SetStatus("challenger-1", voyage.TaskReported)
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	calls()

	// Resume: sessions that are listed are left alone.
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+busy, "cccccccc "+done))
	if out, err := armada(t, dir, "resume", "one"); err != nil || out != "Voyage one: nothing to restart\n" {
		t.Errorf("resume with everything listed: %q, %v", out, err)
	}
	// With none listed, the admiral and the agent with an open task restart;
	// the one that reported waits for its next task.
	fakeclaude.Install(t, "[]")
	calls()
	if out, err := armada(t, dir, "resume", "one"); err != nil || out != "Voyage one: restarted admiral, implementor\n" {
		t.Errorf("resume: %q, %v", out, err)
	}
	// They are told nothing: no prompt follows. The role's settings are
	// given again, as a resumed session does not keep its limit on tools.
	if got := calls(); !strings.Contains(got, "--bg --resume aaaaaaaa-full\n") ||
		!strings.Contains(got, "--bg --resume bbbbbbbb-full --tools Read,Edit,Write,Bash,Grep,Glob\n") || strings.Contains(got, "cccccccc") {
		t.Errorf("resume calls: %s", got)
	}
	t.Setenv(fakeclaude.IDEnv, "")
	if _, err := armada(t, dir, "resume", "one"); err == nil || !strings.Contains(err.Error(), "admiral:") {
		t.Errorf("resume that fails: %v", err)
	}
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
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+busy))
	fakegh.Install(t, "")
	closing("could not look up the PR")
	// The admiral's session goes last: the admiral may be the one closing.
	if got := calls(); !strings.Contains(got, "rm bbbbbbbb\n") || !strings.HasSuffix(got, "rm aaaaaaaa\n") {
		t.Errorf("close calls: %s", got)
	}
	if m, _ = voyage.Find(dir, "one"); !m.Closed || m.Stage() != voyage.StageDone {
		t.Errorf("voyage: %+v", m)
	}
	fakeclaude.Install(t, "[]")
	fakegh.Install(t, "[]")
	closing("the branch has no PR")
	fakegh.Install(t, `[{"number":7,"state":"OPEN"}]`)
	closing("PR #7 is open")
	fakegh.Install(t, `[{"number":7,"state":"MERGED"}]`)
	if err := os.WriteFile(filepath.Join(worktree, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	closing("changes that are not committed")
	gitRun(t, worktree, "add", ".")
	gitRun(t, worktree, "commit", "-q", "-m", "work")
	closing("commits that are not pushed")
	if m, _ = voyage.Find(dir, "one"); m.PR != 7 {
		t.Errorf("PR: %+v", m)
	}

	// Resuming a closed voyage opens it again.
	if _, err := armada(t, dir, "resume", "one"); err == nil {
		t.Error("the admiral cannot restart here")
	}
	if m, _ = voyage.Find(dir, "one"); m.Closed {
		t.Error("the voyage is still closed")
	}

	// Pushed, clean and merged: the worktree goes, and the folder stays.
	gitRun(t, worktree, "push", "-q", "origin", "one")
	closing("worktree removed")
	if _, err := os.Stat(worktree); err == nil {
		t.Error("the worktree is still there")
	}
	if _, err := voyage.Find(dir, "one"); err != nil {
		t.Errorf("the voyage's folder went: %v", err)
	}
	closing("it is gone already")
	if _, err := armada(t, dir, "resume", "one"); err == nil || !strings.Contains(err.Error(), "no worktree") {
		t.Errorf("resume without a worktree: %v", err)
	}
	if _, err := armada(t, dir, "close", "missing"); err == nil {
		t.Error("want an error for a voyage that does not exist")
	}
}

func TestPRAndClosed(t *testing.T) {
	dir := repo(t)
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	for _, name := range []string{"a", "b"} {
		if _, err := armada(t, dir, "new", name, "--base", "main"); err != nil {
			t.Fatal(err)
		}
	}
	worktree := worktreeOf(t, dir, "a")

	// A number, or the branch's PR looked up.
	if out, err := armada(t, worktree, "pr", "12"); err != nil || out != "Voyage a: PR #12\n" {
		t.Errorf("pr 12: %q, %v", out, err)
	}
	if _, err := armada(t, worktree, "pr", "x"); err == nil {
		t.Error("want an error for a number that is none")
	}
	fakegh.Install(t, `[{"number":34,"state":"OPEN"}]`)
	if out, err := armada(t, worktree, "pr"); err != nil || out != "Voyage a: PR #34\n" {
		t.Errorf("pr: %q, %v", out, err)
	}
	fakegh.Install(t, "[]")
	if _, err := armada(t, worktree, "pr"); err == nil || !strings.Contains(err.Error(), "no pull request") {
		t.Errorf("pr without one: %v", err)
	}
	fakegh.Install(t, "")
	if _, err := armada(t, worktree, "pr"); err == nil {
		t.Error("want an error when gh fails")
	}
	if _, err := armada(t, dir, "pr", "1"); err == nil {
		t.Error("want an error outside a voyage's worktree")
	}

	// A closed voyage is one line. Both changed today.
	if _, err := armada(t, dir, "close", "a"); err != nil {
		t.Fatal(err)
	}
	out, err := armada(t, dir, "status")
	if err != nil || out != "today\na  PR #34  done\nb          brief\n    admiral       idle\n" {
		t.Errorf("status: %q, %v", out, err)
	}
}

func TestRemove(t *testing.T) {
	dir := repo(t)
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv(fakeclaude.LogEnv, log)
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	fakegh.Install(t, "[]")
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	for _, name := range []string{"group/one", "two"} {
		if _, err := armada(t, dir, "new", name, "--base", "main"); err != nil {
			t.Fatal(err)
		}
	}
	worktree := worktreeOf(t, dir, "group/one")
	one, _ := voyage.Find(dir, "group/one")
	folder := one.Folder

	// Only a closed voyage can go.
	if _, err := armada(t, dir, "rm", "group/one", "--yes"); err == nil || !strings.Contains(err.Error(), "close it first") {
		t.Errorf("rm of an open voyage: %v", err)
	}
	if _, err := armada(t, dir, "rm", "missing"); err == nil {
		t.Error("want an error for a voyage that does not exist")
	}
	if _, err := armada(t, dir, "close", "group/one"); err != nil {
		t.Fatal(err)
	}

	// It says what is lost, and anything but y removes nothing.
	for file, text := range map[string]string{
		filepath.Join(folder, "brief.md"):                      "brief",
		filepath.Join(folder, "tasks", "reviewer-1.report.md"): "fine",
		filepath.Join(worktree, "new.txt"):                     "x",
	} {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The repo has no remote, so the first commit counts as not pushed too.
	gitRun(t, worktree, "commit", "-q", "--allow-empty", "-m", "work")
	out, err := armada(t, dir, "rm", "group/one")
	want := "Remove group/one for good? Lost: changes that are not committed, 2 commits that are not pushed, the brief, 1 report. [y/N] Nothing removed.\n"
	if err != nil || out != want {
		t.Errorf("rm without a yes: %q, %v", out, err)
	}
	if _, err := os.Stat(worktree); err != nil {
		t.Error("the worktree went without a yes")
	}

	// With a yes: the session, worktree, branch, folder and its group go.
	os.Remove(log)
	stdin = "y\n"
	if out, err := armada(t, dir, "rm", "group/one"); err != nil || !strings.HasSuffix(out, "Voyage group/one removed\n") {
		t.Errorf("rm: %q, %v", out, err)
	}
	if data, _ := os.ReadFile(log); !strings.Contains(string(data), "rm aaaaaaaa\n") {
		t.Errorf("rm calls: %s", data)
	}
	for _, gone := range []string{worktree, folder} {
		if _, err := os.Stat(gone); err == nil {
			t.Errorf("%s is still there", gone)
		}
	}
	if out, _ := exec.Command("git", "-C", dir, "branch", "--list", "group/one").Output(); len(out) > 0 {
		t.Errorf("the branch is still there: %s", out)
	}
	if _, err := voyage.Find(dir, "two"); err != nil {
		t.Errorf("the other voyage went: %v", err)
	}

	// A voyage whose worktree went at close is removed with --yes too.
	fakeclaude.Install(t, "[]")
	if _, err := armada(t, dir, "close", "two"); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "worktree", "remove", worktreeOf(t, dir, "two"))
	if out, err := armada(t, dir, "rm", "two", "-y"); err != nil || out != "Voyage two removed\n" {
		t.Errorf("rm --yes: %q, %v", out, err)
	}

	// status names Armada's worktrees that have no voyage, and only those.
	gitRun(t, dir, "worktree", "add", "-q", "-b", "x", filepath.Join(dir, ".claude", "worktrees", "armada-lost"))
	gitRun(t, dir, "worktree", "add", "-q", "-b", "y", filepath.Join(dir, ".claude", "worktrees", "other"))
	want = "No voyages.\nWorktree without a voyage: " + filepath.Join(".claude", "worktrees", "armada-lost") + "\n"
	if out, err := armada(t, dir, "status"); err != nil || out != want {
		t.Errorf("status with an orphan: %q, %v", out, err)
	}
}

func TestUnnamedAndRename(t *testing.T) {
	dir := repo(t)
	remote := t.TempDir()
	gitRun(t, remote, "init", "-q", "--bare")
	gitRun(t, dir, "remote", "add", "origin", remote)
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv(fakeclaude.LogEnv, log)
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")

	// Without a name a voyage goes by its id, on a placeholder branch, and
	// what follows "--" is still the message.
	if _, err := armada(t, dir, "new", "--base", "main", "--", "the", "ticket"); err != nil {
		t.Fatal(err)
	}
	voyages, _ := voyage.Load(dir)
	if len(voyages) != 1 {
		t.Fatalf("voyages: %+v", voyages)
	}
	v := voyages[0]
	if !v.Unnamed() || v.Branch != "armada/"+v.ID || v.Worktree != filepath.Join(".claude", "worktrees", "armada-"+v.ID) ||
		v.Folder != filepath.Join(dir, ".armada", "voyages", v.ID) {
		t.Errorf("unnamed voyage: %+v", v)
	}
	if calls, _ := os.ReadFile(log); !strings.Contains(string(calls), "a voyage that has no name yet. Its folder is "+v.Folder) ||
		!strings.Contains(string(calls), "the ticket") {
		t.Errorf("calls: %s", calls)
	}
	// A second one in the same minute gets another id.
	if _, err := armada(t, dir, "new", "--base", "main"); err != nil {
		t.Fatal(err)
	}
	if voyages, _ = voyage.Load(dir); len(voyages) != 2 || voyages[0].ID == voyages[1].ID {
		t.Fatalf("two unnamed voyages: %+v", voyages)
	}
	other := voyages[0]
	if other.ID == v.ID {
		other = voyages[1]
	}

	// Rename: the name and the branch change, the folder and the worktree
	// do not, and the voyage's panes get their new labels.
	worktree := filepath.Join(dir, v.Worktree)
	rexLog := fakerex.Install(t)
	fakerex.SetWindows(t, `{"windows":[{"window_id":"window:w","layers":[{"blocks":[`+
		`{"block_id":"block:a","label":"`+v.ID+` admiral"},{"block_id":"block:o","label":"`+other.ID+` admiral"}]}]}]}`)
	for name, want := range map[string]string{"Bad Name": "invalid voyage name", other.ID: "exists already"} {
		if _, err := armada(t, worktree, "rename", name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("rename to %q: %v", name, err)
		}
	}
	os.Remove(rexLog)
	if out, err := armada(t, worktree, "rename", "cloud/tidy"); err != nil || out != "Voyage cloud/tidy: branch cloud/tidy\n" {
		t.Fatalf("rename: %q, %v", out, err)
	}
	if calls, _ := os.ReadFile(rexLog); !strings.Contains(string(calls), "block rename block:a cloud/tidy admiral\n") || strings.Contains(string(calls), "block:o") {
		t.Errorf("rex calls: %s", calls)
	}
	named, err := voyage.Find(dir, "cloud/tidy")
	if err != nil || named.ID != v.ID || named.Folder != v.Folder || named.Worktree != v.Worktree || named.Unnamed() {
		t.Errorf("renamed voyage: %+v, %v", named, err)
	}
	if out, _ := exec.Command("git", "-C", worktree, "branch", "--show-current").Output(); strings.TrimSpace(string(out)) != "cloud/tidy" {
		t.Errorf("the worktree's branch: %s", out)
	}
	if _, err := armada(t, dir, "new", "cloud/tidy", "--base", "main"); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Errorf("a second voyage with the name: %v", err)
	}

	// Once the branch is pushed the voyage keeps its name.
	gitRun(t, worktree, "push", "-q", "origin", "cloud/tidy")
	if _, err := armada(t, worktree, "rename", "late"); err == nil || !strings.Contains(err.Error(), "is pushed") {
		t.Errorf("rename after a push: %v", err)
	}

	// A branch the user chose stays, and so the name can change any time.
	if _, err := armada(t, dir, "new", "mine", "--base", "main", "--branch", "me/own"); err != nil {
		t.Fatal(err)
	}
	mine := worktreeOf(t, dir, "mine")
	gitRun(t, mine, "push", "-q", "origin", "me/own")
	if out, err := armada(t, mine, "rename", "yours"); err != nil || out != "Voyage yours: branch me/own\n" {
		t.Errorf("rename with a chosen branch: %q, %v", out, err)
	}
	// A name whose branch exists is refused.
	gitRun(t, dir, "branch", "taken")
	if _, err := armada(t, filepath.Join(dir, other.Worktree), "rename", "taken"); err == nil || !strings.Contains(err.Error(), "a branch taken exists") {
		t.Errorf("rename to a branch that exists: %v", err)
	}
}

func TestDefaultBase(t *testing.T) {
	// Without a remote a voyage starts from the branch the main checkout
	// is on, whatever it is called.
	dir := repo(t)
	gitRun(t, dir, "branch", "-m", "trunk")
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	base := func(name string) string {
		t.Helper()
		if _, err := armada(t, dir, "new", name); err != nil {
			t.Fatal(err)
		}
		v, _ := voyage.Find(dir, name)
		return v.Base
	}
	if got := base("a"); got != "trunk" {
		t.Errorf("without a remote: %s", got)
	}
	// With the branch on the remote, from the remote's copy.
	remote := t.TempDir()
	gitRun(t, remote, "init", "-q", "--bare")
	gitRun(t, dir, "remote", "add", "origin", remote)
	gitRun(t, dir, "push", "-q", "origin", "trunk")
	if got := base("b"); got != "origin/trunk" {
		t.Errorf("with the branch pushed: %s", got)
	}
	// With a default branch known for the remote, from that.
	gitRun(t, dir, "push", "-q", "origin", "trunk:stable")
	gitRun(t, dir, "remote", "set-head", "origin", "stable")
	if got := base("c"); got != "origin/stable" {
		t.Errorf("with the remote's default branch: %s", got)
	}
}

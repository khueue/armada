package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/folder"

	"github.com/charmbracelet/x/ansi"
	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fake"
	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakegh"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/update"
	"github.com/khueue/armada/internal/version"
	"github.com/khueue/armada/internal/voyage"
)

func TestMain(m *testing.M) {
	fakeclaude.RunIfInvoked()
	fakerex.RunIfInvoked()
	fakegh.RunIfInvoked()
	os.Unsetenv("REX_BLOCK") // tests are outside Rex unless they install the fake
	remove := fake.Shadow("claude", "rex", "gh")
	code := m.Run()
	remove()
	os.Exit(code)
}

// stdin is what the next command reads.
var stdin string

// Armada runs a command in dir and returns what it printed.
func armada(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	t.Chdir(dir)
	newBase, newBranch, startTask, statusJSON, rmYes, initNoIgnore, governorEnd, resumeNoOpen, forgetUndo = "", "", "", false, false, false, false, false, false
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
	dir = repo(t)
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	if _, err := armada(t, dir, "new", name, "--base", "main"); err != nil {
		t.Fatal(err)
	}
	return dir, worktreeOf(t, dir, name)
}

// taskFile writes a task outside any voyage's folder.
func taskFile(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "task.md")
	if err := os.WriteFile(file, []byte("do it"), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// windows is what "rex window ls" prints for one tab that holds the pane
// Armada runs in and the given panes, each written as id=label.
func windows(panes ...string) string {
	blocks := []string{`{"block_id":"block:test","label":"shell"}`}
	for _, p := range panes {
		id, label, _ := strings.Cut(p, "=")
		blocks = append(blocks, `{"block_id":"block:`+id+`","label":"`+label+`"}`)
	}
	return `{"windows":[{"window_id":"window:w","layers":[{"blocks":[` + strings.Join(blocks, ",") + `]}]}]}`
}

func TestOutsideARepoAndWithoutInit(t *testing.T) {
	commands := [][]string{
		{},
		{"status"},
		{"new", "x"},
		{"open", "x"},
		{"close", "x"},
		{"resume", "x"},
		{"rm", "x"},
		{"start", "reviewer", "--task", taskFile(t)},
		{"stop", "reviewer"},
		{"wait", "reviewer"},
		{"rename", "x"},
		{"pr", "1"},
		{"role", "edit"},
	}
	fakeclaude.Install(t, "[]")
	fakerex.Install(t) // "open" asks for Rex before anything else

	// Outside a git repository nothing runs, init and guide included.
	outside := t.TempDir()
	for _, args := range slices.Concat(commands, [][]string{{"init"}, {"guide"}, {"role", "ls"}}) {
		if _, err := armada(t, outside, args...); err == nil || !strings.Contains(err.Error(), "not in a git repository") {
			t.Errorf("%v outside a repo: %v", args, err)
		}
	}

	// In a repo without .armada every command says to run init, but for
	// the screen, which offers to set one up: see TestFirstRun.
	dir := repo(t)
	for _, args := range append(commands[1:], []string{"guide"}) {
		if _, err := armada(t, dir, args...); err == nil || !strings.Contains(err.Error(), "armada init") {
			t.Errorf("%v without init: %v", args, err)
		}
	}
	if out, err := armada(t, dir, "role", "ls"); err != nil || !strings.HasPrefix(out, "No roles: `armada init`") {
		t.Errorf("role ls without init: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(dir, folder.Name)); err == nil {
		t.Error("a command other than init made .armada")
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

	// --no-ignore leaves .gitignore to the user, and init without it adds
	// the folder as before.
	third := repo(t)
	if out, err := armada(t, third, "init", "--no-ignore"); err != nil || !strings.Contains(out, "Roles written to") {
		t.Errorf("init --no-ignore: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(third, ".gitignore")); err == nil {
		t.Error("init --no-ignore wrote a .gitignore")
	}
	if _, err := armada(t, third, "init"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(third, ".gitignore")); string(data) != ".armada/\n" {
		t.Errorf(".gitignore after a plain init: %q", data)
	}
}

func TestGuideAndRoles(t *testing.T) {
	dir := repo(t)
	if _, err := armada(t, dir, "guide"); err == nil || !strings.Contains(err.Error(), "armada init") {
		t.Errorf("guide without roles: %v", err)
	}
	if out, err := armada(t, dir, "init"); err != nil || !strings.Contains(out, "Roles written to .armada/roles: admiral, challenger, governor, implementor, reviewer\n") {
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
	// The admiral's guide ends with the roles it can hand tasks to. The
	// governor is not one: it is no part of a voyage.
	out, err := armada(t, dir, "guide")
	if err != nil || !strings.Contains(out, "# Armada: the admiral") || strings.Contains(out, "description:") ||
		!strings.HasSuffix(out, "- `planner`: Reads plans.\n- `reviewer`: Reads plans.\n") ||
		strings.Contains(out, "- `admiral`") || strings.Contains(out, "- `governor`") {
		t.Errorf("guide: %q, %v", out, err)
	}
	// The governor's guide is its own, with no list of roles.
	if out, err := armada(t, dir, "guide", "governor"); err != nil || !strings.HasPrefix(out, "# Armada: the governor\n") || strings.Contains(out, "## Roles") {
		t.Errorf("guide governor: %q, %v", out, err)
	}
	out, err = armada(t, dir, "role", "ls")
	if err != nil || !strings.HasPrefix(out, "admiral\n  model: default\n  tools: all\n  stage: plan\n") ||
		!strings.Contains(out, "implementor\n  model: default\n  tools: Read, Edit, Write, Bash, Grep, Glob\n  stage: implement\n") ||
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
	if out, err := armada(t, dir, "role", "edit"); err != nil || out != "Roles: admiral, challenger, governor, implementor, reviewer\n" {
		t.Errorf("role edit: %q, %v", out, err)
	}
	if calls, _ := os.ReadFile(log); !strings.HasPrefix(string(calls), "Help me work on the Armada roles") ||
		!strings.Contains(string(calls), "ask me which role to change, create, rename or remove") ||
		!strings.Contains(string(calls), "settle with me how the rest follows") ||
		!strings.Contains(string(calls), "No course is fixed") || !strings.Contains(string(calls), `"stage" is the word Armada's tree shows`) ||
		!strings.Contains(string(calls), "governor.md is a file of another kind") {
		t.Errorf("role edit calls: %s", calls)
	}
	if _, err := armada(t, dir, "role", "edit", "reviewer"); err == nil {
		t.Error("role edit takes no name")
	}
	// A role without a description is named: the admiral's list has
	// nothing to say of it.
	if err := os.WriteFile(file("planner"), []byte("Just a guide.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := armada(t, dir, "role", "edit"); err != nil ||
		out != "Roles: admiral, challenger, governor, implementor, planner, reviewer\nplanner has no description: the admiral has nothing to choose it by.\n" {
		t.Errorf("role edit with a role without a description: %q, %v", out, err)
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

func TestRoleEditWithAVoyageOpen(t *testing.T) {
	dir, _ := started(t, "one")
	const note = "Agents in open voyages keep the guide they have read"

	// A session that changes no role file has nothing to say of the voyage.
	if out, err := armada(t, dir, "role", "edit"); err != nil || strings.Contains(out, note) {
		t.Errorf("role edit that changed nothing: %q, %v", out, err)
	}
	// One that changes a file says that the agents under way have the old guide.
	t.Setenv(fakeclaude.EditEnv, filepath.Join(dir, ".armada", "roles", "reviewer.md"))
	if out, err := armada(t, dir, "role", "edit"); err != nil || !strings.HasPrefix(out, "Roles: ") || !strings.Contains(out, note) {
		t.Errorf("role edit that changed a role: %q, %v", out, err)
	}
	// A closed voyage has no agent to tell.
	t.Setenv(fakeclaude.EditEnv, "")
	if _, err := armada(t, dir, "close", "one"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeclaude.EditEnv, filepath.Join(dir, ".armada", "roles", "reviewer.md"))
	if out, err := armada(t, dir, "role", "edit"); err != nil || strings.Contains(out, note) {
		t.Errorf("role edit with every voyage closed: %q, %v", out, err)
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
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "reviewer      ● working") || !strings.Contains(out, "review") {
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
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "implementor   ■ stopped") {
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
		return fmt.Sprintf("split -b %s --split=%s --ratio %d --label %s · one --focus=false -c %s --json -- claude attach %s\n",
			anchor, direction, ratio, role, worktree, id)
	}
	tab := func(panes ...string) string {
		blocks := []string{`{"block_id":"block:test","label":"shell"}`}
		for _, p := range panes {
			id, label, _ := strings.Cut(p, "=")
			blocks = append(blocks, `{"block_id":"block:`+id+`","label":"`+label+`"}`)
		}
		return `{"windows":[{"window_id":"window:other","layers":[{"blocks":[{"block_id":"block:x","label":"admiral · two"}]}]},` +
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
		split("block:admiral · one", "right", 50, "implementor", "bbbbbbbb") +
		"focus block:admiral · one\n"
	if got := calls(); got != want {
		t.Errorf("open:\n%s\nwant:\n%s", got, want)
	}

	// With the voyage shown, a start adds the agent's pane below the last.
	fakerex.SetWindows(t, tab("l=admiral · one", "i=implementor · one"))
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	if _, err := armada(t, worktree, "start", "reviewer", "--task", task); err != nil {
		t.Fatal(err)
	}
	want = "window ls --json\n" + split("block:i", "below", 50, "reviewer", "cccccccc")
	if got := calls(); got != want {
		t.Errorf("start with the voyage shown:\n%s\nwant:\n%s", got, want)
	}

	// Opening swaps: another voyage's panes in this tab close first. A
	// pane counts as a voyage's when its label names one.
	two := voyage.Voyage{Name: "two", Folder: voyage.FolderOf(dir, "two")}
	if err := two.Save(); err != nil {
		t.Fatal(err)
	}
	// lost admiral comes back on the left, and the asked-for pane is focused.
	fakerex.SetWindows(t, tab("i=implementor · one", "r=reviewer · one", "o1=admiral · two", "o2=reviewer · two", "u=my notes"))
	if err := openVoyage(dir, "one", "reviewer"); err != nil {
		t.Fatal(err)
	}
	want = "window ls --json\nblock close block:o1 block:o2\n" + split("block:i", "left", 50, "admiral", "aaaaaaaa") + "focus block:r\n"
	if got := calls(); got != want {
		t.Errorf("open again:\n%s\nwant:\n%s", got, want)
	}

	// A pane that went comes back above the one that was below it.
	fakerex.SetWindows(t, tab("l=admiral · one", "r=reviewer · one"))
	if err := openVoyage(dir, "one", "implementor"); err != nil {
		t.Fatal(err)
	}
	want = "window ls --json\n" + split("block:r", "above", 50, "implementor", "bbbbbbbb") + "focus block:implementor · one\n"
	if got := calls(); got != want {
		t.Errorf("open with a pane gone:\n%s\nwant:\n%s", got, want)
	}

	// A session that Rex cannot place, as the admiral's is, looks in every
	// Rex session for the tab that shows the voyage.
	t.Setenv(fakerex.LostEnv, "1")
	fakerex.SetWindows(t, tab("l=admiral · one", "i=implementor · one"))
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
	fakerex.SetWindows(t, tab("l=admiral · one", "o=reviewer · two", "u=my notes"))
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
	if m, _ = voyage.Find(dir, "one"); !m.Closed || m.Stage(nil) != voyage.StageDone {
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

	// Pushed, clean and merged, but git will not let it go: it stays, with
	// git's reason.
	gitRun(t, worktree, "push", "-q", "origin", "one")
	gitRun(t, dir, "worktree", "lock", worktree)
	closing("worktree kept: git worktree remove")
	gitRun(t, dir, "worktree", "unlock", worktree)

	// Now the worktree goes, and the folder stays.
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

	// A closed voyage is one line, under the open ones.
	if _, err := armada(t, dir, "close", "a"); err != nil {
		t.Fatal(err)
	}
	out, err := armada(t, dir, "status")
	if err != nil || out != "TODAY\nb          plan\n└─ admiral       ○ idle\n\nCLOSED\na  PR #34  done\n" {
		t.Errorf("status: %q, %v", out, err)
	}
}

// A closed voyage can be taken off the tree with nothing of it lost, and
// brought back.
func TestForget(t *testing.T) {
	dir, _ := started(t, "one")
	if _, err := armada(t, dir, "new", "two", "--base", "main"); err != nil {
		t.Fatal(err)
	}
	folder := func() string {
		t.Helper()
		m, err := voyage.Find(dir, "one")
		if err != nil {
			t.Fatal(err)
		}
		return m.Folder
	}()

	// Only a closed voyage, and there is none to bring back yet.
	if _, err := armada(t, dir, "forget", "one"); err == nil || !strings.Contains(err.Error(), "voyage one is open: close it first") {
		t.Errorf("forget an open voyage: %v", err)
	}
	if _, err := armada(t, dir, "forget", "nine"); err == nil || !strings.Contains(err.Error(), `no voyage "nine"`) {
		t.Errorf("forget no voyage: %v", err)
	}
	if out, err := armada(t, dir, "forget"); err != nil || out != "No voyage is forgotten.\n" {
		t.Errorf("the list without any: %q, %v", out, err)
	}
	if _, err := armada(t, dir, "forget", "--undo"); err == nil || !strings.Contains(err.Error(), "--undo takes the name") {
		t.Errorf("undo without a name: %v", err)
	}
	if _, err := armada(t, dir, "forget", "--undo", "two"); err == nil || !strings.Contains(err.Error(), "voyage two is not forgotten") {
		t.Errorf("undo on a voyage that is not forgotten: %v", err)
	}

	// Forgotten, it is in neither the tree nor its JSON, and everything
	// of it stays.
	if _, err := armada(t, dir, "close", "one"); err != nil {
		t.Fatal(err)
	}
	if out, err := armada(t, dir, "forget", "one"); err != nil || out != "Voyage one forgotten: `armada forget --undo one` brings it back\n" {
		t.Errorf("forget: %q, %v", out, err)
	}
	if out, err := armada(t, dir, "status"); err != nil || strings.Contains(out, "one") || strings.Contains(out, "CLOSED") {
		t.Errorf("status after forgetting: %q, %v", out, err)
	}
	if out, err := armada(t, dir, "status", "--json"); err != nil || strings.Contains(out, `"one"`) || !strings.Contains(out, `"two"`) {
		t.Errorf("status --json after forgetting: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(folder, "voyage.json")); err != nil {
		t.Errorf("the folder is gone: %v", err)
	}
	if out, err := exec.Command("git", "-C", dir, "branch", "--list", "one").Output(); err != nil || !strings.Contains(string(out), "one") {
		t.Errorf("the branch is gone: %q, %v", out, err)
	}
	if _, err := armada(t, dir, "forget", "one"); err == nil || !strings.Contains(err.Error(), "voyage one is forgotten already") {
		t.Errorf("forget twice: %v", err)
	}

	// The list names it, and its name stays taken.
	if out, err := armada(t, dir, "forget"); err != nil || out != "one\n`armada forget --undo <name>` brings one back to the tree.\n" {
		t.Errorf("the list: %q, %v", out, err)
	}
	if _, err := armada(t, dir, "new", "one", "--base", "main"); err == nil ||
		!strings.Contains(err.Error(), `voyage "one" exists already, forgotten: `+"`armada forget --undo one` brings it back, and `armada rm one` deletes it") {
		t.Errorf("a new voyage by a forgotten one's name: %v", err)
	}

	// Brought back, it is among the closed voyages again.
	if out, err := armada(t, dir, "forget", "--undo", "one"); err != nil || out != "Voyage one is back among the closed voyages\n" {
		t.Errorf("undo: %q, %v", out, err)
	}
	if out, err := armada(t, dir, "status"); err != nil || !strings.HasSuffix(out, "\nCLOSED\none  done\n") {
		t.Errorf("status after undo: %q, %v", out, err)
	}

	// Resuming a forgotten voyage brings it back open.
	if _, err := armada(t, dir, "forget", "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := armada(t, dir, "resume", "one", "--no-open"); err != nil {
		t.Errorf("resume a forgotten voyage: %v", err)
	}
	if m, err := voyage.Find(dir, "one"); err != nil || m.Closed || m.Forgotten {
		t.Errorf("resumed: %+v, %v", m, err)
	}

	// A forgotten voyage can be deleted by its name.
	if _, err := armada(t, dir, "close", "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := armada(t, dir, "forget", "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := armada(t, dir, "rm", "one", "--yes"); err != nil {
		t.Errorf("rm a forgotten voyage: %v", err)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Errorf("the folder after rm: %v", err)
	}

	// A record that cannot be written is said.
	if _, err := armada(t, dir, "close", "two"); err != nil {
		t.Fatal(err)
	}
	two, err := voyage.Find(dir, "two")
	if err != nil {
		t.Fatal(err)
	}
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
	if _, err := armada(t, dir, "forget", "two"); err != nil {
		t.Fatal(err)
	}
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
	other := repo(t)
	for _, args := range [][]string{{"forget"}, {"forget", "one"}} {
		if _, err := armada(t, other, args...); err == nil {
			t.Errorf("%v without a fleet", args)
		}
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
		filepath.Join(folder, "plan.md"):                       "plan",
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
	want := "Delete group/one for good? Lost: changes that are not committed, 2 commits that are not pushed, plan.md, 1 report. [y/N] Nothing deleted.\n"
	if err != nil || out != want {
		t.Errorf("rm without a yes: %q, %v", out, err)
	}
	if _, err := os.Stat(worktree); err != nil {
		t.Error("the worktree went without a yes")
	}

	// With a yes: the session, worktree, branch, folder and its group go.
	os.Remove(log)
	stdin = "y\n"
	if out, err := armada(t, dir, "rm", "group/one"); err != nil || !strings.HasSuffix(out, "Voyage group/one deleted\n") {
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
	if out, err := armada(t, dir, "rm", "two", "-y"); err != nil || out != "Voyage two deleted\n" {
		t.Errorf("rm --yes: %q, %v", out, err)
	}

	// status names Armada's worktrees that have no voyage, and only those.
	gitRun(t, dir, "worktree", "add", "-q", "-b", "x", filepath.Join(dir, ".armada", "worktrees", "lost"))
	gitRun(t, dir, "worktree", "add", "-q", "-b", "y", filepath.Join(dir, ".claude", "worktrees", "other"))
	want = "No voyages.\nWorktree without a voyage: " + filepath.Join(".armada", "worktrees", "lost") + "\n"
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
	if !v.Unnamed() || v.Branch != "armada/"+v.ID || v.Worktree != filepath.Join(".armada", "worktrees", v.ID) ||
		v.Folder != filepath.Join(dir, ".armada", "voyages", v.ID) {
		t.Errorf("unnamed voyage: %+v", v)
	}
	if calls, _ := os.ReadFile(log); !strings.Contains(string(calls), "a voyage that has no name yet. Its folder is "+v.Folder) ||
		!strings.Contains(string(calls), "the ticket") {
		t.Errorf("calls: %s", calls)
	}
	// A second one at the same moment gets another id.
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
		`{"block_id":"block:a","label":"admiral · `+v.ID+`"},{"block_id":"block:o","label":"admiral · `+other.ID+`"}]}]}]}`)
	for name, want := range map[string]string{"Bad Name": "invalid voyage name", other.ID: "exists already"} {
		if _, err := armada(t, worktree, "rename", name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("rename to %q: %v", name, err)
		}
	}
	os.Remove(rexLog)
	if out, err := armada(t, worktree, "rename", "cloud/tidy"); err != nil || out != "Voyage cloud/tidy: branch cloud/tidy\n" {
		t.Fatalf("rename: %q, %v", out, err)
	}
	if calls, _ := os.ReadFile(rexLog); !strings.Contains(string(calls), "block rename block:a admiral · cloud/tidy\n") || strings.Contains(string(calls), "block:o") {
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

func TestStatusJSON(t *testing.T) {
	dir := repo(t)
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	// No voyages is an empty list, not null.
	fakeclaude.Install(t, "[]")
	if out, err := armada(t, dir, "status", "--json"); err != nil || out != "[]\n" {
		t.Errorf("status --json without voyages: %q, %v", out, err)
	}

	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+busy))
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	if _, err := armada(t, dir, "new", "one", "--base", "main"); err != nil {
		t.Fatal(err)
	}
	worktree := worktreeOf(t, dir, "one")
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	if _, err := armada(t, worktree, "start", "reviewer", "--task", taskFile(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := armada(t, worktree, "pr", "12"); err != nil {
		t.Fatal(err)
	}
	// A worktree without a voyage is in the plain tree only.
	gitRun(t, dir, "worktree", "add", "-q", "-b", "x", filepath.Join(dir, ".armada", "worktrees", "lost"))
	if out, _ := armada(t, dir, "status"); !strings.Contains(out, "Worktree without a voyage") {
		t.Errorf("status: %s", out)
	}

	out, err := armada(t, dir, "status", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got []voyage.View
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v in %s", err, out)
	}
	m, _ := voyage.Find(dir, "one")
	if len(got) != 1 || got[0].ID != m.ID || got[0].Name != "one" || got[0].PR != 12 || got[0].Stage != "review" ||
		got[0].Closed || got[0].Active.IsZero() || len(got[0].Agents) != 2 {
		t.Fatalf("status --json: %s", out)
	}
	// The stage is the role file's word, read each time: a role of the
	// user's own names its own, and a role that names none leaves the
	// admiral's.
	stageNow := func() string {
		t.Helper()
		var views []voyage.View
		out, err := armada(t, dir, "status", "--json")
		if err != nil || json.Unmarshal([]byte(out), &views) != nil || len(views) != 1 {
			t.Fatalf("status --json: %s, %v", out, err)
		}
		return views[0].Stage
	}
	reviewerFile := filepath.Join(dir, ".armada", "roles", "reviewer.md")
	kept, _ := os.ReadFile(reviewerFile)
	for text, want := range map[string]string{
		"---\nstage: inspect\n---\nInspect.\n": "inspect",
		"Inspect.\n":                           "plan",
		"---\nstage\n---\n":                    "plan",
	} {
		if err := os.WriteFile(reviewerFile, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := stageNow(); got != want {
			t.Errorf("the reviewer's file %q: stage %q, want %q", text, got, want)
		}
	}
	if err := os.WriteFile(reviewerFile, kept, 0o644); err != nil {
		t.Fatal(err)
	}
	admiral, reviewer := got[0].Agents[0], got[0].Agents[1]
	if admiral.Role != "admiral" || admiral.State != voyage.Idle || admiral.SessionID != "aaaaaaaa-full" || !admiral.Since.IsZero() {
		t.Errorf("admiral: %+v", admiral)
	}
	if reviewer.Role != "reviewer" || reviewer.State != voyage.Working || reviewer.SessionID != "bbbbbbbb-full" || reviewer.Since.IsZero() {
		t.Errorf("reviewer: %+v", reviewer)
	}
	// The names a script reads.
	for _, key := range []string{"id", "name", "pr", "stage", "active", "agents", "role", "state", "sessionId", "since"} {
		if !strings.Contains(out, `"`+key+`": `) {
			t.Errorf("status --json has no %q: %s", key, out)
		}
	}
	if strings.Contains(out, filepath.Join("worktrees", "lost")) {
		t.Errorf("status --json names a worktree without a voyage: %s", out)
	}
}

func TestScreenActions(t *testing.T) {
	dir := repo(t)
	remote := t.TempDir()
	gitRun(t, remote, "init", "-q", "--bare")
	gitRun(t, dir, "remote", "add", "origin", remote)
	gitRun(t, dir, "push", "-q", "origin", "main")
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	fakegh.Install(t, "[]")

	// Outside Rex the screen has no panes to open: it attaches the terminal.
	act := screenActions(dir, false)
	if act.Open != nil {
		t.Error("the screen opens panes outside Rex")
	}

	// n: the voyage starts without a name and goes by its id, until its
	// admiral names it.
	created, said, err := act.New()
	if err != nil || created == "" || said != "Voyage "+created+" started on branch armada/"+created {
		t.Errorf("new: %q, %q, %v", created, said, err)
	}
	// The other keys are tried on a voyage with a name.
	if _, err := armada(t, dir, "new", "one"); err != nil {
		t.Fatal(err)
	}

	// d: an open voyage is refused, by the question and by the removal.
	if _, err := act.Ask("one"); err == nil || !strings.Contains(err.Error(), "close it first") {
		t.Errorf("ask about an open voyage: %v", err)
	}
	if _, err := act.Remove("one"); err == nil || !strings.Contains(err.Error(), "close it first") {
		t.Errorf("remove an open voyage: %v", err)
	}

	// c: the line says what became of the worktree.
	if said, err := act.Close("one"); err != nil || said != "Voyage one closed, worktree kept: the branch has no PR" {
		t.Errorf("close: %q, %v", said, err)
	}

	// d: the question names what is lost, and nothing when nothing is.
	if question, err := act.Ask("one"); err != nil || question != "Delete one for good?" {
		t.Errorf("ask with nothing to lose: %q, %v", question, err)
	}
	m, _ := voyage.Find(dir, "one")
	// What the admiral wrote in the folder is named file by file, whatever
	// it is called; a hidden file is not.
	for _, file := range []string{"plan.md", "notes.md", ".DS_Store", "tasks/reviewer-1.report.md", "tasks/reviewer-2.report.md"} {
		if err := os.WriteFile(filepath.Join(m.Folder, file), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if question, err := act.Ask("one"); err != nil || question != "Delete one for good? Lost: notes.md, plan.md, 2 reports." {
		t.Errorf("ask: %q, %v", question, err)
	}

	// r: the voyage opens again, and its admiral restarts.
	fakeclaude.Install(t, "[]")
	if said, err := act.Resume("one"); err != nil || said != "Voyage one: restarted admiral" {
		t.Errorf("resume: %q, %v", said, err)
	}
	if m, _ = voyage.Find(dir, "one"); m.Closed {
		t.Error("the resumed voyage is still closed")
	}

	// In Rex, Enter shows the voyage in panes and focuses the agent's, or
	// the admiral's when the agent has none.
	log := fakerex.Install(t)
	calls := func() string {
		data, _ := os.ReadFile(log)
		os.Remove(log)
		return string(data)
	}
	fakerex.SetWindows(t, windows())
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	act = screenActions(dir, true)
	if act.Open == nil {
		t.Fatal("the screen opens no panes in Rex")
	}
	if err := act.Open("one", "reviewer"); err != nil {
		t.Errorf("open: %v", err)
	}
	if got := calls(); !strings.Contains(got, " --label admiral · one ") || !strings.HasSuffix(got, "focus block:admiral · one\n") {
		t.Errorf("open: %s", got)
	}
	// A resumed voyage is shown at once.
	if said, err := act.Resume("one"); err != nil || said != "Voyage one: nothing to restart" {
		t.Errorf("resume in Rex: %q, %v", said, err)
	}
	if got := calls(); !strings.HasSuffix(got, "focus block:admiral · one\n") {
		t.Errorf("resume in Rex: %s", got)
	}
	// So is a new one: its admiral's pane opens and gets the focus.
	created, said, err = act.New()
	if err != nil || created == "" || said != "Voyage "+created+" started on branch armada/"+created {
		t.Errorf("new in Rex: %q, %q, %v", created, said, err)
	}
	if got := calls(); !strings.Contains(got, " --label admiral · "+created+" ") || !strings.HasSuffix(got, "focus block:admiral · "+created+"\n") {
		t.Errorf("new in Rex: %s", got)
	}
	// When it cannot be shown, the line still says what was restarted.
	fakerex.SetWindows(t, "")
	if said, err := act.Resume("one"); err == nil || said != "Voyage one: nothing to restart" {
		t.Errorf("resume with Rex failing: %q, %v", said, err)
	}

	// d, after c: the voyage is gone.
	fakerex.SetWindows(t, windows())
	if _, err := act.Close("one"); err != nil {
		t.Fatal(err)
	}
	if said, err := act.Remove("one"); err != nil || said != "Voyage one deleted" {
		t.Errorf("remove: %q, %v", said, err)
	}
	if _, err := voyage.Find(dir, "one"); err == nil {
		t.Error("the removed voyage is still there")
	}
}

func TestCloseAndRemoveCloseThePanes(t *testing.T) {
	dir, _ := started(t, "one")
	fakegh.Install(t, "[]")
	log := fakerex.Install(t)
	calls := func() string {
		data, _ := os.ReadFile(log)
		os.Remove(log)
		return string(data)
	}
	closed := func() bool {
		t.Helper()
		m, err := voyage.Find(dir, "one")
		if err != nil {
			t.Fatal(err)
		}
		return m.Closed
	}

	// The voyage's panes close in whatever tab they are, and no others.
	fakerex.SetWindows(t, `{"windows":[`+
		`{"window_id":"window:a","layers":[{"blocks":[{"block_id":"block:l","label":"admiral · one"},`+
		`{"block_id":"block:u","label":"one"},{"block_id":"block:n","label":"my notes"}]}]},`+
		`{"window_id":"window:b","layers":[{"blocks":[{"block_id":"block:r","label":"reviewer · one"},`+
		`{"block_id":"block:o","label":"admiral · onefold"}]}]}]}`)
	if _, err := armada(t, dir, "close", "one"); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "window ls --json\nblock close block:l block:r\n" {
		t.Errorf("close: %s", got)
	}

	// Resume in Rex shows the voyage, as open does.
	fakerex.SetWindows(t, windows())
	if out, err := armada(t, dir, "resume", "one"); err != nil || out != "Voyage one: nothing to restart\n" {
		t.Errorf("resume: %q, %v", out, err)
	}
	if got := calls(); !strings.Contains(got, " --label admiral · one ") || !strings.HasSuffix(got, "focus block:admiral · one\n") {
		t.Errorf("resume: %s", got)
	}

	// With --no-open it shows nothing: the governor resumes a voyage that
	// way, as the voyage would take the governor's place beside the tree.
	fakerex.SetWindows(t, windows())
	if out, err := armada(t, dir, "resume", "one", "--no-open"); err != nil || out != "Voyage one: nothing to restart\n" {
		t.Errorf("resume --no-open: %q, %v", out, err)
	}
	if got := calls(); got != "" {
		t.Errorf("resume --no-open: %s", got)
	}

	// Leaving the screen from a pane that is in no tab closes nothing.
	fakerex.SetWindows(t, `{"windows":[{"window_id":"window:a","layers":[{"blocks":[{"block_id":"block:l","label":"admiral · one"}]}]}]}`)
	if err := closePanes(dir); err != nil {
		t.Errorf("close panes: %v", err)
	}
	if got := calls(); got != "window ls --json\n" {
		t.Errorf("close panes: %s", got)
	}

	// In Rex, a Rex that fails stops the close before it is recorded.
	fakerex.SetWindows(t, "")
	if _, err := armada(t, dir, "close", "one"); err == nil || closed() {
		t.Errorf("close in Rex with Rex failing: %v, closed %v", err, closed())
	}
	// From a shell outside Rex it is no obstacle.
	t.Setenv("REX_BLOCK", "")
	if _, err := armada(t, dir, "close", "one"); err != nil || !closed() {
		t.Errorf("close outside Rex with Rex failing: %v, closed %v", err, closed())
	}

	// Remove: the same, and the panes the voyage still has close.
	t.Setenv("REX_BLOCK", "block:test")
	if _, err := armada(t, dir, "rm", "one", "--yes"); err == nil {
		t.Error("want an error from rm in Rex when Rex fails")
	}
	if _, err := voyage.Find(dir, "one"); err != nil {
		t.Fatalf("the voyage went though Rex failed: %v", err)
	}
	fakerex.SetWindows(t, windows("l=admiral · one", "n=my notes"))
	calls()
	if out, err := armada(t, dir, "rm", "one", "--yes"); err != nil || out != "Voyage one deleted\n" {
		t.Errorf("rm: %q, %v", out, err)
	}
	if got := calls(); got != "window ls --json\nblock close block:l\n" {
		t.Errorf("rm: %s", got)
	}
}

func TestStartAndRenameWhenRexFails(t *testing.T) {
	dir, worktree := started(t, "one")
	task := taskFile(t)
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+busy, "cccccccc "+busy))
	fakerex.Install(t)
	fakerex.SetWindows(t, "")
	stderr := errOutput(t)

	// In Rex the agent starts all the same, and Armada says its pane did
	// not open.
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	if out, err := armada(t, worktree, "start", "reviewer", "--task", task); err != nil || out != "reviewer: task reviewer-1\n" {
		t.Errorf("start: %q, %v", out, err)
	}
	if got := stderr.String(); !strings.HasPrefix(got, "The agent runs, but its pane did not open: ") {
		t.Errorf("start said: %q", got)
	}
	if m, _ := voyage.Find(dir, "one"); len(m.Tasks) != 1 || m.Tasks[0].Status != voyage.TaskWorking || m.Agents["reviewer"].SessionID != "bbbbbbbb-full" {
		t.Errorf("voyage: %+v", m)
	}
	// The same for a rename and the panes' labels.
	stderr.Reset()
	if out, err := armada(t, worktree, "rename", "two"); err != nil || out != "Voyage two: branch two\n" {
		t.Errorf("rename: %q, %v", out, err)
	}
	if got := stderr.String(); !strings.HasPrefix(got, "The voyage is renamed, but its panes are not: ") {
		t.Errorf("rename said: %q", got)
	}

	// Outside Rex nothing is said.
	t.Setenv("REX_BLOCK", "")
	stderr.Reset()
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	if _, err := armada(t, worktree, "start", "challenger", "--task", task); err != nil {
		t.Errorf("start outside Rex: %v", err)
	}
	if _, err := armada(t, worktree, "rename", "three"); err != nil {
		t.Errorf("rename outside Rex: %v", err)
	}
	if got := stderr.String(); got != "" {
		t.Errorf("said outside Rex: %q", got)
	}
}

func TestWhenClaudeFails(t *testing.T) {
	dir, worktree := started(t, "one")
	task := taskFile(t)
	fakegh.Install(t, "[]")
	fakerex.Install(t)
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+busy))
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	if _, err := armada(t, worktree, "start", "reviewer", "--task", task); err != nil {
		t.Fatal(err)
	}
	find := func() voyage.Voyage {
		t.Helper()
		m, err := voyage.Find(dir, "one")
		if err != nil {
			t.Fatal(err)
		}
		return m
	}

	// A stop that fails is an error and leaves the task as it was; the
	// other roles are still seen to.
	t.Setenv(fakeclaude.FailEnv, "stop")
	out, err := armada(t, worktree, "stop", "reviewer", "implementor")
	if err == nil || !strings.Contains(err.Error(), "claude stop bbbbbbbb: fake claude: stop failed") || out != "implementor: not running\n" {
		t.Errorf("stop: %q, %v", out, err)
	}
	if m := find(); m.Tasks[0].Status != voyage.TaskWorking {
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
		if _, err := armada(t, c.dir, c.args...); err == nil || !strings.Contains(err.Error(), "claude agents") {
			t.Errorf("%v with no list of sessions: %v", c.args, err)
		}
	}
	if m := find(); m.Closed || len(m.Tasks) != 1 || m.Tasks[0].Status != voyage.TaskWorking {
		t.Errorf("voyage: %+v", m)
	}

	// A session that cannot be removed cannot be continued: the new task
	// fails.
	t.Setenv(fakeclaude.FailEnv, "rm")
	if _, err := armada(t, worktree, "start", "reviewer", "--task", task); err == nil || !strings.Contains(err.Error(), "claude rm bbbbbbbb") {
		t.Errorf("a second start: %v", err)
	}
	if m := find(); len(m.Tasks) != 2 || m.Tasks[1].Status != voyage.TaskFailed {
		t.Errorf("tasks: %+v", m.Tasks)
	}

	// Close: an agent's session that cannot be removed stops it, and the
	// voyage stays open.
	if _, err := armada(t, dir, "close", "one"); err == nil || find().Closed {
		t.Errorf("close: %v, closed %v", err, find().Closed)
	}
	// The admiral's goes last, after the close is recorded.
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	if _, err := armada(t, dir, "close", "one"); err == nil || !find().Closed {
		t.Errorf("close with only the admiral left: %v, closed %v", err, find().Closed)
	}

	// Remove: nothing goes while a session cannot be removed.
	if _, err := armada(t, dir, "rm", "one", "--yes"); err == nil || !strings.Contains(err.Error(), "claude rm aaaaaaaa") {
		t.Errorf("rm: %v", err)
	}
	if _, err := os.Stat(worktree); err != nil {
		t.Errorf("the worktree went: %v", err)
	}
	t.Setenv(fakeclaude.FailEnv, "")
	if out, err := armada(t, dir, "rm", "one", "--yes"); err != nil || out != "Voyage one deleted\n" {
		t.Errorf("rm: %q, %v", out, err)
	}
}

func TestPlace(t *testing.T) {
	roles := []string{"admiral", "challenger", "implementor", "reviewer"}
	for _, c := range []struct {
		about             string
		shown             map[string]string
		role, last        string
		anchor, direction string
		ratio             int
	}{
		{"the first pane opens beside the tree and takes most of its width", nil, "admiral", "", "tree", "right", treeShare},
		{"an admiral that went comes back on the left", map[string]string{"implementor": "i", "reviewer": "r"}, "admiral", "r", "i", "left", 50},
		{"an agent goes below the newest", map[string]string{"admiral": "a", "challenger": "c"}, "implementor", "c", "c", "below", 50},
		{"a pane that went comes back above the next", map[string]string{"admiral": "a", "reviewer": "r"}, "challenger", "", "r", "above", 50},
		{"the first agent goes right of the admiral", map[string]string{"admiral": "a"}, "challenger", "", "a", "right", 50},
		{"beside whatever pane there is, when it is none of the above", map[string]string{"scout": "s"}, "reviewer", "", "s", "right", 50},
	} {
		anchor, direction, ratio := place(c.shown, roles, c.role, c.last, "tree")
		if anchor != c.anchor || direction != c.direction || ratio != c.ratio {
			t.Errorf("%s: got %s %s %d, want %s %s %d", c.about, anchor, direction, ratio, c.anchor, c.direction, c.ratio)
		}
	}
	if got := anyPane(nil); got != "" {
		t.Errorf("any pane of none: %q", got)
	}
}

func TestIgnore(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".gitignore")
	// A missing file is written; one that has the entry, with or without
	// its slash, is left as it is.
	if err := ignore(file, ".armada/"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != ".armada/\n" {
		t.Errorf("a new file: %q", got)
	}
	for before, after := range map[string]string{
		"bin/":              "bin/\n.armada/\n",
		"bin/\n":            "bin/\n.armada/\n",
		"bin/\n.armada/\n":  "bin/\n.armada/\n",
		".armada\nbin/\n":   ".armada\nbin/\n",
		"# .armada/\nbin\n": "# .armada/\nbin\n.armada/\n",
	} {
		if err := os.WriteFile(file, []byte(before), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := ignore(file, ".armada/"); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(file); string(got) != after {
			t.Errorf("%q: got %q, want %q", before, got, after)
		}
	}
	if err := ignore(t.TempDir(), ".armada/"); err == nil {
		t.Error("want an error for a file that cannot be read")
	}
}

// The governor is one session per repo, in the main checkout: started the
// first time it is opened, brought back when Claude Code no longer lists
// it, shown beside the tree in place of a voyage, and ended on the user's
// word.
func TestGovernor(t *testing.T) {
	dir, worktree := started(t, "one")
	pane := "governor · " + filepath.Base(dir)
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv(fakeclaude.LogEnv, log)
	claudeCalls := func() string {
		data, _ := os.ReadFile(log)
		os.Remove(log)
		return string(data)
	}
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
	if _, err := armada(t, worktree, "start", "governor", "--task", taskFile(t)); err == nil || !strings.Contains(err.Error(), "the governor is not a role to start") {
		t.Errorf("start governor: %v", err)
	}
	if _, _, ok := paneParts(pane); ok {
		t.Error("the governor's pane is taken for a voyage's")
	}

	// The first time it is started, in the main checkout, and told to read
	// its guide.
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+done))
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	if out, err := armada(t, dir, "governor"); err != nil || out != "The governor is started: claude attach bbbbbbbb\n" {
		t.Errorf("governor: %q, %v", out, err)
	}
	if got := claudeCalls(); !strings.Contains(got, "--bg -n "+filepath.Base(dir)+" governor -- You are the governor of the Armada fleet of the repo in "+dir+". Run `armada guide governor` and follow it.\n") {
		t.Errorf("starting the governor: %s", got)
	}
	if got := record(); got != "bbbbbbbb-full" {
		t.Errorf("recorded: %q", got)
	}
	// After that it runs, and nothing is started.
	if out, err := armada(t, dir, "governor"); err != nil || out != "The governor runs: claude attach bbbbbbbb\n" {
		t.Errorf("governor again: %q, %v", out, err)
	}
	if got := claudeCalls(); strings.Contains(got, "--bg") {
		t.Errorf("a second governor is started: %s", got)
	}
	// The status has its line over the voyages; the JSON is the voyages'.
	if out, err := armada(t, dir, "status"); err != nil || !strings.HasPrefix(ansi.Strip(out), "Governor         ○ idle\n\nTODAY\none") {
		t.Errorf("status: %q, %v", out, err)
	}
	if out, err := armada(t, dir, "status", "--json"); err != nil || !strings.HasPrefix(out, "[\n") || strings.Contains(out, "governor") {
		t.Errorf("status --json: %q, %v", out, err)
	}

	// One that Claude Code no longer lists shows as stopped, and comes back
	// from its transcript.
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	if out, err := armada(t, dir, "status"); err != nil || !strings.HasPrefix(ansi.Strip(out), "Governor         ■ stopped\n") {
		t.Errorf("status with the governor gone: %q, %v", out, err)
	}
	claudeCalls()
	if out, err := armada(t, dir, "governor"); err != nil || out != "The governor is back: claude attach bbbbbbbb\n" {
		t.Errorf("governor after a restart: %q, %v", out, err)
	}
	if got := claudeCalls(); !strings.Contains(got, "rm bbbbbbbb\n--bg --resume bbbbbbbb-full\n") {
		t.Errorf("bringing the governor back: %s", got)
	}
	t.Setenv(fakeclaude.FailEnv, "--bg")
	if _, err := armada(t, dir, "governor"); err == nil || !strings.Contains(err.Error(), "the governor did not come back") {
		t.Errorf("a governor that does not come back: %v", err)
	}
	t.Setenv(fakeclaude.FailEnv, "")

	// In Rex it is shown to the right of the tree, in place of the voyage
	// there, and the user's own panes are left alone.
	rexLog := fakerex.Install(t)
	rexCalls := func() string {
		data, _ := os.ReadFile(rexLog)
		os.Remove(rexLog)
		return string(data)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+done))
	fakerex.SetWindows(t, windows("a=admiral · one", "u=notes"))
	if _, err := armada(t, dir, "governor"); err != nil {
		t.Errorf("governor in Rex: %v", err)
	}
	if got := rexCalls(); !strings.Contains(got, "block close block:a\n") || strings.Contains(got, "block:u") ||
		!strings.Contains(got, "split -b block:test --split=right --ratio 80 --label "+pane+" --focus=false -c "+dir+" --json -- claude attach bbbbbbbb\n") ||
		!strings.HasSuffix(got, "focus block:"+pane+"\n") {
		t.Errorf("governor in Rex: %s", got)
	}
	// One that is shown already is focused, not opened twice. The screen's
	// Enter does the same.
	fakerex.SetWindows(t, windows("g="+pane))
	if _, err := armada(t, dir, "governor"); err != nil {
		t.Errorf("governor shown already: %v", err)
	}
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
	if _, err := armada(t, dir, "open", "one"); err != nil {
		t.Errorf("open: %v", err)
	}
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
	fakerex.SetWindows(t, `{"windows":[]}`)
	if _, err := armada(t, dir, "governor"); err == nil || !strings.Contains(err.Error(), "no tab holds the pane") {
		t.Errorf("governor without a tab: %v", err)
	}
	fakerex.SetWindows(t, "")
	if _, err := armada(t, dir, "governor"); err == nil {
		t.Error("governor with Rex failing: no error")
	}
	if _, err := armada(t, dir, "governor", "--end"); err == nil || record() == "" {
		t.Errorf("ending with Rex failing: %v, record %q", err, record())
	}

	// Ending it removes the session and closes its pane, and the record
	// goes: the next governor is a new one.
	fakerex.SetWindows(t, windows("g="+pane, "a=admiral · one"))
	rexCalls()
	claudeCalls()
	t.Setenv(fakeclaude.FailEnv, "rm")
	if _, err := armada(t, dir, "governor", "--end"); err == nil || record() == "" {
		t.Errorf("ending when the session cannot be removed: %v, record %q", err, record())
	}
	t.Setenv(fakeclaude.FailEnv, "")
	claudeCalls()
	rexCalls()
	if out, err := armada(t, dir, "governor", "--end"); err != nil || out != "The governor's session is ended: the next one starts anew.\n" {
		t.Errorf("governor --end: %q, %v", out, err)
	}
	if got := claudeCalls(); !strings.Contains(got, "rm bbbbbbbb\n") {
		t.Errorf("ending the governor: %s", got)
	}
	if got := rexCalls(); !strings.Contains(got, "block close block:g\n") || strings.Contains(got, "block:a") {
		t.Errorf("ending the governor: %s", got)
	}
	if got := record(); got != "" {
		t.Errorf("the record after the end: %q", got)
	}
	if out, err := armada(t, dir, "governor", "--end"); err != nil || out != "The governor has no session to end.\n" {
		t.Errorf("governor --end with none: %q, %v", out, err)
	}

	// The screen's c ends one too, also one that no longer runs.
	fakerex.SetWindows(t, windows())
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "cccccccc "+done))
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	if id, err := act.Governor(); err != nil || id != "cccccccc-full" {
		t.Errorf("a new governor: %q, %v", id, err)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done))
	claudeCalls()
	if said, err := act.EndGovernor(); err != nil || said != "The governor's session is ended: the next one starts anew." || record() != "" {
		t.Errorf("the screen ending the governor: %q, %v", said, err)
	}
	if got := claudeCalls(); !strings.Contains(got, "rm cccccccc\n") {
		t.Errorf("ending a governor that does not run: %s", got)
	}
}

// What can go wrong around the governor is said, and nothing half-done is
// recorded.
// Armada notes which guide the governor's session has read, and says when
// the role's file has another one since.
func TestGovernorGuide(t *testing.T) {
	dir := repo(t)
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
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
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, append(text, []byte(line+"\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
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
	fakeclaude.Install(t, agents("bbbbbbbb "+done))
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	if out, err := armada(t, dir, "governor"); err != nil || out != "The governor is started: claude attach bbbbbbbb\n" {
		t.Errorf("governor: %q, %v", out, err)
	}
	if got := noted(); got != first || got == "" {
		t.Errorf("noted at the start: %q, want %q", got, first)
	}
	if got := status(); got != "Governor         ○ idle\n\nNo voyages.\n" {
		t.Errorf("status: %q", got)
	}

	// The file changes: the governor follows an old guide, and the status
	// and the command say so.
	change("Answer in one line.")
	if got := status(); got != "Governor         ○ idle  old guide\n\nNo voyages.\n" {
		t.Errorf("status with an old guide: %q", got)
	}
	const note = "The governor's guide has changed since it read it: tell it to run `armada guide governor` again.\n"
	if out, err := armada(t, dir, "governor"); err != nil || out != "The governor runs: claude attach bbbbbbbb\n"+note {
		t.Errorf("governor with an old guide: %q, %v", out, err)
	}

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
	if got := status(); got != "Governor         ○ idle\n\nNo voyages.\n" {
		t.Errorf("status after reading again: %q", got)
	}
	if out, err := armada(t, dir, "governor"); err != nil || out != "The governor runs: claude attach bbbbbbbb\n" {
		t.Errorf("governor after reading again: %q, %v", out, err)
	}

	// A session on the roles says it when it is the governor's file that
	// it changed, and not when it is another's.
	t.Setenv(fakeclaude.EditEnv, filepath.Join(dir, ".armada", "roles", "reviewer.md"))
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
	if got := status(); got != "Governor         ○ idle\n\nNo voyages.\n" {
		t.Errorf("status after the edit was read: %q", got)
	}

	// A guide of another role is nobody's to note, and without the role's
	// file nothing is said of the governor.
	if _, err := armada(t, dir, "guide", "reviewer"); err != nil || noted() != second {
		t.Errorf("after the reviewer's guide: %q, %v", noted(), err)
	}
	whole, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if got := status(); got != "Governor         ○ idle\n\nNo voyages.\n" {
		t.Errorf("status without the role file: %q", got)
	}
	if err := os.WriteFile(file, whole, 0o644); err != nil {
		t.Fatal(err)
	}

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

// An agent stopped before its voyage is closed or deleted is still on
// Claude Code's list, and is taken off it too.
func TestStoppedAgentsAreRemoved(t *testing.T) {
	dir, worktree := started(t, "one")
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	fakeclaude.Install(t, agents("aaaaaaaa "+done, "bbbbbbbb "+busy))
	if _, err := armada(t, worktree, "start", "reviewer", "--task", taskFile(t)); err != nil {
		t.Fatal(err)
	}
	fakeclaude.Install(t, agents("aaaaaaaa "+done, `bbbbbbbb "state":"stopped"`))
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv(fakeclaude.LogEnv, log)
	for _, args := range [][]string{{"close", "one"}, {"rm", "one", "--yes"}} {
		os.Remove(log)
		if _, err := armada(t, dir, args...); err != nil {
			t.Fatal(err)
		}
		if calls, _ := os.ReadFile(log); !strings.Contains(string(calls), "rm bbbbbbbb\n") {
			t.Errorf("%v leaves the stopped agent: %s", args, calls)
		}
	}
}

// Stopping an agent that does not run leaves the record alone: another
// command may be writing it.
func TestStopWritesNothingForNothing(t *testing.T) {
	dir, worktree := started(t, "one")
	m, err := voyage.Find(dir, "one")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(m.Folder, "voyage.json"), old, old); err != nil {
		t.Fatal(err)
	}
	if out, err := armada(t, worktree, "stop", "reviewer"); err != nil || out != "reviewer: not running\n" {
		t.Errorf("stop: %q, %v", out, err)
	}
	if m, err := voyage.Find(dir, "one"); err != nil || time.Since(m.Active) < 47*time.Hour {
		t.Errorf("the record was written: %v, %v", m.Active, err)
	}
}

// Resuming a voyage that is not there says so, and nothing else.
func TestResumeNoVoyage(t *testing.T) {
	dir, _ := started(t, "one")
	if out, err := armada(t, dir, "resume", "nine"); err == nil || out != "" {
		t.Errorf("resume: %q, %v", out, err)
	}
}

func TestGovernorErrors(t *testing.T) {
	dir := repo(t)
	// Without Armada's folder there is no governor.
	if _, err := armada(t, dir, "governor"); err == nil || !strings.Contains(err.Error(), "armada init") {
		t.Errorf("governor without init: %v", err)
	}
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	fakeclaude.Install(t, "[]")

	// A session that does not start leaves no record.
	if _, err := armada(t, dir, "governor"); err == nil || !strings.Contains(err.Error(), "the governor did not start") {
		t.Errorf("a governor that does not start: %v", err)
	}
	if g, err := governor.Load(dir); err != nil || g.SessionID != "" {
		t.Errorf("recorded all the same: %+v, %v", g, err)
	}

	// Claude Code not answering stops the governor, its end and the tree.
	if err := (governor.Governor{SessionID: "bbbbbbbb-full"}).Save(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeclaude.FailEnv, "agents")
	for _, args := range [][]string{{"governor"}, {"governor", "--end"}, {"status"}} {
		if _, err := armada(t, dir, args...); err == nil || !strings.Contains(err.Error(), "claude agents") {
			t.Errorf("%v with Claude Code failing: %v", args, err)
		}
	}
	t.Setenv(fakeclaude.FailEnv, "")

	// A record that does not read is said by each of them.
	if err := os.WriteFile(governor.File(dir), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"governor"}, {"governor", "--end"}, {"status"}} {
		if _, err := armada(t, dir, args...); err == nil || !strings.Contains(err.Error(), "governor.json") {
			t.Errorf("%v with a broken record: %v", args, err)
		}
	}
	os.Remove(governor.File(dir))

	// The governor's guide is a role file: without it, Armada says how to
	// get it back.
	os.Remove(filepath.Join(dir, ".armada", "roles", "governor.md"))
	if _, err := armada(t, dir, "governor"); err == nil || !strings.Contains(err.Error(), "`armada init` writes the roles") {
		t.Errorf("governor without its role file: %v", err)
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

func TestFirstRun(t *testing.T) {
	// The screen in a repo without a fleet shows what setting one up
	// writes, and loads no fleet.
	dir := repo(t)
	load := screenLoader(dir, func() bool { return true })
	fresh, err := load()
	want := "This repo has no fleet yet. Enter sets one up:\n\n" +
		"- Makes the folder .armada/ here.\n" +
		"- Writes a file for each role to .armada/roles/, yours to edit: admiral, challenger, governor, implementor and reviewer.\n" +
		"- Adds .armada/ to .gitignore.\n\n" +
		"Nothing else in the repo changes."
	if err != nil || !fresh.Fresh || fresh.Stale || fresh.Welcome != want || hasFleet(dir) {
		t.Errorf("a repo without a fleet: %+v, %v", fresh, err)
	}
	// A repo that ignores the folder already keeps its .gitignore, and
	// the welcome says so.
	other := repo(t)
	if err := os.WriteFile(filepath.Join(other, ".git", "info", "exclude"), []byte(".armada/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := welcome(other); !strings.HasSuffix(got, "reviewer.\n- Leaves .gitignore as it is: git ignores the folder already.\n\nNothing else in the repo changes.") {
		t.Errorf("welcome in a repo that ignores the folder: %q", got)
	}

	// Enter sets the fleet up as armada init does, and says what to do
	// next. The screen then shows the fleet, with the governor not started.
	fakeclaude.Install(t, "[]")
	said, err := screenActions(dir, false).SetUp()
	if err != nil || said != "The fleet is ready in .armada/. n starts a voyage, and g opens the governor, who starts them on your word." {
		t.Errorf("set up: %q, %v", said, err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if string(data) != ".armada/\n" || !hasFleet(dir) {
		t.Errorf(".gitignore after the set-up: %q", data)
	}
	if _, err := os.Stat(filepath.Join(dir, ".armada", "roles", "governor.md")); err != nil {
		t.Errorf("the set-up wrote no role files: %v", err)
	}
	fleet, err := load()
	if err != nil || fleet.Fresh || !fleet.Stale || fleet.Governor == nil || fleet.Governor.State != voyage.NotStarted {
		t.Errorf("after the set-up: %+v, %v", fleet, err)
	}
	// A set-up that cannot write says so.
	blocked := repo(t)
	if err := os.WriteFile(filepath.Join(blocked, ".armada"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := screenActions(blocked, false).SetUp(); err == nil {
		t.Error("a set-up over a file: no error")
	}
}

func TestReplacedBuild(t *testing.T) {
	// The screen notices when the file it runs from changes: a new build
	// was installed over it.
	file := filepath.Join(t.TempDir(), "armada")
	if err := os.WriteFile(file, []byte("one"), 0o755); err != nil {
		t.Fatal(err)
	}
	stale := changed(file)
	if stale() {
		t.Error("a file that has not changed")
	}
	// A file that is gone for a moment, as in the middle of an install,
	// has not changed yet.
	os.Remove(file)
	if stale() {
		t.Error("a file that is gone")
	}
	if err := os.WriteFile(file, []byte("another"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !stale() {
		t.Error("a file that was replaced")
	}
	// The same size at another time is a change too.
	again := changed(file)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(file, later, later); err != nil {
		t.Fatal(err)
	}
	if !again() {
		t.Error("a file written again")
	}
	// A file that cannot be read from the start never counts as changed,
	// and the build that runs this test is the one it was started from.
	if changed(filepath.Join(t.TempDir(), "missing"))() || replaced()() {
		t.Error("a missing file, or this build, counts as replaced")
	}
}

// earlier makes a role's file and the repo's record as an earlier build
// left them: the file is that build's default, marked, with the user's
// change applied if any, and the default is kept and on record.
func earlier(t *testing.T, dir, name string, change func(string) string) {
	t.Helper()
	fresh, _ := role.Default(name)
	old := strings.Replace(fresh, "description: ", "description: An earlier wording. ", 1)
	text := role.Mark(old)
	if change != nil {
		text = change(text)
	}
	for file, content := range map[string]string{role.File(dir, name): text, update.Original(dir, role.Hash(old)): old} {
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rec, _, err := update.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	rec.Defaults[name] = []string{role.Hash(old)}
	data, _ := json.Marshal(rec)
	if err := os.WriteFile(filepath.Join(dir, ".armada", "armada.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUpdate(t *testing.T) {
	// A repo without a fleet has no news, and a fresh set-up is none.
	dir := repo(t)
	act := screenActions(dir, false)
	if line, talk, err := act.News(); err != nil || line != "" || talk || hasFleet(dir) {
		t.Errorf("news without a fleet: %q, %v, %v", line, talk, err)
	}
	if out, err := armada(t, dir, "init"); err != nil || !strings.HasSuffix(out, "Roles written to .armada/roles: admiral, challenger, governor, implementor, reviewer\n") {
		t.Fatalf("init: %q, %v", out, err)
	}
	if line, talk, err := act.News(); err != nil || line != "" || talk {
		t.Errorf("news after a set-up: %q, %v, %v", line, talk, err)
	}
	if _, err := act.Discuss(); err == nil || !strings.Contains(err.Error(), "nothing to go through") {
		t.Errorf("a session with nothing to go through: %v", err)
	}
	// The roles say that they follow their defaults, unchanged.
	if out, err := armada(t, dir, "role", "ls"); err != nil || strings.Count(out, "\n  default: unchanged\n") != 5 {
		t.Errorf("role ls: %q, %v", out, err)
	}

	// The build's defaults are newer than the admiral's and the
	// reviewer's files. Nobody changed the admiral's, and the user gave
	// the reviewer's a description of their own, where the default
	// changed too.
	earlier(t, dir, "admiral", nil)
	earlier(t, dir, "reviewer", func(text string) string {
		return strings.Replace(text, "description: An earlier wording. ", "description: Mine. ", 1)
	})
	if out, err := armada(t, dir, "role", "ls"); err != nil || !strings.Contains(out, "reviewer\n  model: default\n  tools: Read, Bash, Grep, Glob\n  stage: review\n  default: changed\n") {
		t.Errorf("role ls with a changed file: %q, %v", out, err)
	}
	// The screen updates the files when it starts, and says what it did
	// and what waits, with a session on offer.
	line, talk, err := act.News()
	want := "This build of Armada replaced admiral.md with its new default. reviewer.md has a new default that does not merge with your changes."
	if err != nil || line != want || !talk {
		t.Fatalf("news: %q, %v, %v", line, talk, err)
	}
	fresh, _ := role.Default("admiral")
	if data, _ := os.ReadFile(role.File(dir, "admiral")); string(data) != role.Mark(fresh) {
		t.Error("the admiral's file is not the new default")
	}
	rec, _, _ := update.Load(dir)
	if rec.Unread == nil {
		t.Fatal("nothing waits to be read")
	}
	// The session is Claude Code in the main checkout, told what was done
	// and where it is kept, and which file waits with what.
	session, err := act.Discuss()
	if err != nil || session.Dir != dir || len(session.Args) != 2 || session.Args[0] != "claude" {
		t.Fatalf("the session: %+v, %v", session, err)
	}
	old := role.Hash(strings.Replace(mustDefault(t, "reviewer"), "description: ", "description: An earlier wording. ", 1))
	for _, part := range []string{
		"What the build did: This build of Armada replaced admiral.md with its new default. The report is .armada/updates/" + rec.Unread.ID + "/report.md: read it first.",
		"the files as they were are in .armada/updates/" + rec.Unread.ID + "/before.",
		"- .armada/roles/reviewer.md has changes of mine where its default changed too. The default it started from is .armada/defaults/" + old + ".md, and the new default is .armada/defaults/" + role.Hash(mustDefault(t, "reviewer")) + ".md, with the mark " + role.Hash(mustDefault(t, "reviewer")) + ".",
		"Change a role file only with my yes. Write nothing outside .armada/roles,",
	} {
		if !strings.Contains(session.Args[1], part) {
			t.Errorf("the session's brief lacks %q:\n%s", part, session.Args[1])
		}
	}
	// Read, the update is no news any more. The file that waits still is.
	if err := act.Read(); err != nil {
		t.Fatal(err)
	}
	line, talk, err = act.News()
	if err != nil || line != "reviewer.md has a new default that does not merge with your changes." || !talk {
		t.Errorf("news after reading: %q, %v, %v", line, talk, err)
	}
	if session, err := act.Discuss(); err != nil || strings.Contains(session.Args[1], "What the build did") || !strings.Contains(session.Args[1], "These files wait for us") {
		t.Errorf("a session on what waits: %v", err)
	}
	// A file from another repo, marked with a default this one has no
	// copy of, waits too.
	if err := os.WriteFile(role.File(dir, "governor"), []byte("---\ndescription: Theirs.\ndefault: 0123456789ab\n---\n\nGovern.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if session, err := act.Discuss(); err != nil || !strings.Contains(session.Args[1], "- .armada/roles/governor.md is marked with a default this repo has no copy of, as a file from another repo is.") {
		t.Errorf("a session on a file from elsewhere: %v", err)
	}

	// armada init updates too, and says what it did and where that is.
	earlier(t, dir, "implementor", nil)
	out, err := armada(t, dir, "init")
	rec, _, _ = update.Load(dir)
	if err != nil || rec.Unread == nil || !strings.HasSuffix(out, "This build of Armada replaced implementor.md with its new default. reviewer.md has a new default that does not merge with your changes. governor.md is marked with a default this repo has no copy of.\n"+
		"The report and the files as they were are in .armada/updates/"+rec.Unread.ID+". In the screen, u goes through it with Claude.\n") {
		t.Errorf("init as an update: %q, %v", out, err)
	}
	// It writes again a default the user deleted, which the screen's own
	// update leaves deleted.
	os.Remove(role.File(dir, "challenger"))
	if _, _, err := act.News(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(role.File(dir, "challenger")); err == nil {
		t.Error("the screen brought a deleted role back")
	}
	if _, err := armada(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(role.File(dir, "challenger")); err != nil {
		t.Error("init did not bring the deleted role back")
	}

	// A repo from before the marks, with every file a default, has them
	// marked. That is said once, with nothing to go through.
	plain := repo(t)
	if err := os.MkdirAll(role.Dir(plain), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range role.Defaults() {
		if err := os.WriteFile(role.File(plain, name), []byte(mustDefault(t, name)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	act = screenActions(plain, false)
	line, talk, err = act.News()
	if err != nil || talk || line != "This build of Armada marked admiral.md, challenger.md, governor.md, implementor.md and reviewer.md as defaults." {
		t.Errorf("news of marks: %q, %v, %v", line, talk, err)
	}
	if line, _, err := act.News(); err != nil || line != "" {
		t.Errorf("news of marks, again: %q, %v", line, err)
	}

	// A folder that a newer build has changed is not for this one: every
	// command says so, and the screen has no news of it but the error.
	rec, _, _ = update.Load(plain)
	rec.Layout, rec.Version = update.Layout+1, "v9"
	data, _ := json.Marshal(rec)
	if err := os.WriteFile(filepath.Join(plain, ".armada", "armada.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"status"}, {"init"}, {"new", "x"}, {"role", "ls"}} {
		if _, err := armada(t, plain, args...); err == nil || !strings.Contains(err.Error(), "written by a newer Armada (v9, layout 2)") {
			t.Errorf("%v in a newer folder: %v", args, err)
		}
	}
	if _, _, err := act.News(); err == nil {
		t.Error("news of a newer folder: no error")
	}
	if _, err := act.Discuss(); err == nil {
		t.Error("a session in a newer folder: no error")
	}
	// A record that does not read is an error to the news, too.
	if err := os.WriteFile(filepath.Join(dir, ".armada", "armada.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := act.News(); err == nil {
		t.Error("news with a broken record: no error")
	}
}

func mustDefault(t *testing.T, name string) string {
	t.Helper()
	text, ok := role.Default(name)
	if !ok {
		t.Fatalf("no default for %s", name)
	}
	return text
}

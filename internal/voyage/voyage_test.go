package voyage

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/testkit"
)

func TestLoad(t *testing.T) {
	root := t.TempDir()
	if _, err := Load(root); err == nil {
		t.Fatal("want an error without .armada")
	}

	if err := os.Mkdir(filepath.Join(root, folder.Name), 0o755); err != nil {
		t.Fatal(err)
	}
	voyages, err := Load(root)
	if err != nil || len(voyages) != 0 {
		t.Fatalf("want no voyages and no error, got %v, %v", voyages, err)
	}

	base := filepath.Join(root, folder.Name, "voyages")
	testkit.Write(t, filepath.Join(base, "b", "voyage.json"), `{"name":"b"}`)
	testkit.Write(t, filepath.Join(base, "261215-104230", "voyage.json"), `{"name":"group/a"}`)
	testkit.Write(t, filepath.Join(base, "261215-104301", "voyage.json"), `{}`)
	voyages, err = Load(root)
	if err != nil {
		t.Fatal(err)
	}
	// Sorted by name; a voyage's id is its folder's name, and its name
	// too until it gets one.
	if len(voyages) != 3 || voyages[0].Name != "261215-104301" || !voyages[0].Unnamed() || voyages[1].Name != "b" ||
		voyages[2].Name != "group/a" || voyages[2].ID != "261215-104230" || voyages[2].Unnamed() {
		t.Fatalf("got %+v", voyages)
	}

	testkit.Write(t, filepath.Join(base, "c", "voyage.json"), `{`)
	if _, err := Load(root); err == nil {
		t.Fatal("want an error for broken JSON")
	}
}

func TestStage(t *testing.T) {
	task := func(role string) Task { return Task{Role: role} }
	// The stages are the roles': what their files name. The challenger's
	// names none, and the tester is a role of the user's own.
	stages := map[string]string{"admiral": "plan", "implementor": "implement", "reviewer": "review", "tester": "test"}
	cases := []struct {
		m    Voyage
		want string
	}{
		// Before a task whose role names a stage, the admiral's.
		{Voyage{}, "plan"},
		{Voyage{Tasks: []Task{task("challenger")}}, "plan"},
		// Then the stage of the newest task whose role names one: a fix
		// round is back at implement, and a role without a stage leaves
		// the stage as it was.
		{Voyage{Tasks: []Task{task("implementor")}}, "implement"},
		{Voyage{Tasks: []Task{task("implementor"), task("reviewer")}}, "review"},
		{Voyage{Tasks: []Task{task("implementor"), task("reviewer"), task("implementor")}}, "implement"},
		{Voyage{Tasks: []Task{task("reviewer"), task("challenger")}}, "review"},
		{Voyage{Tasks: []Task{task("reviewer"), task("tester")}}, "test"},
		// A closed voyage is done, whatever it held.
		{Voyage{Tasks: []Task{task("reviewer")}, Closed: true}, StageDone},
	}
	for _, c := range cases {
		if got := c.m.Stage(stages); got != c.want {
			t.Errorf("%+v: got %s, want %s", c.m, got, c.want)
		}
	}
	// Where no role names a stage, a voyage has none.
	if got := (Voyage{Tasks: []Task{task("reviewer")}}).Stage(nil); got != "" {
		t.Errorf("without stages: got %q", got)
	}
}

func TestView(t *testing.T) {
	started := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	m := Voyage{
		Name: "m",
		PR:   7,
		Agents: map[string]Agent{
			"admiral":     {SessionID: "admiral"},
			"challenger":  {SessionID: "challenger"},
			"implementor": {SessionID: "implementor"},
		},
		Tasks: []Task{
			{Role: "challenger", Status: TaskReported},
			{Role: "implementor", Status: TaskWorking, StartedAt: started},
		},
	}
	state := func(sessions map[string]claude.Session, role string) AgentView {
		for _, a := range m.View(sessions, nil).Agents {
			if a.Role == role {
				return a
			}
		}
		t.Fatalf("no %s", role)
		return AgentView{}
	}

	// The admiral's turn ended while its agents work: it is idle.
	sessions := map[string]claude.Session{
		"admiral":     {Status: "idle", State: "working"},
		"challenger":  {Status: "idle", State: "done"},
		"implementor": {Status: "busy", State: "working"},
	}
	for role, want := range map[string]string{
		"admiral": Idle, "challenger": Reported, "implementor": Working,
	} {
		if got := state(sessions, role).State; got != want {
			t.Errorf("%s: got %s, want %s", role, got, want)
		}
	}
	// The admiral comes first, then the roles as they got their first task.
	if got := strings.Join(m.Roles(), " "); got != "admiral challenger implementor" {
		t.Errorf("roles: %s", got)
	}
	if got := state(sessions, "implementor").Since; !got.Equal(started) {
		t.Errorf("since: got %v", got)
	}
	if m.View(sessions, nil).NeedsUser() {
		t.Error("nobody waits for the user")
	}

	sessions = map[string]claude.Session{
		"admiral":     {Status: "waiting", WaitingFor: "permission prompt", State: "blocked"},
		"implementor": {Status: "idle", State: "blocked"},
	}
	for role, want := range map[string]string{
		"admiral": Waiting, "challenger": Reported, "implementor": Asking,
	} {
		if got := state(sessions, role).State; got != want {
			t.Errorf("%s: got %s, want %s", role, got, want)
		}
	}
	// The challenger has reported, so that its session is gone is nothing
	// to see to. An agent without a report has stopped.
	if !state(sessions, "challenger").Gone || state(sessions, "implementor").Gone {
		t.Error("only the challenger's session is gone")
	}
	if got := state(nil, "implementor"); got.State != Stopped || got.Gone {
		t.Errorf("an unfinished agent whose session is gone: %+v", got)
	}
	if !m.View(sessions, nil).NeedsUser() {
		t.Error("the admiral waits for the user")
	}

	sessions["implementor"] = claude.Session{Status: "idle", State: "done"}
	if got := state(sessions, "implementor").State; got != Idle {
		t.Errorf("implementor: got %s, want %s", got, Idle)
	}

	// An admiral whose turn ended with a question waits for the user, as
	// its questions are the user's to answer. One that is done is idle.
	sessions["admiral"] = claude.Session{Status: "idle", State: "blocked"}
	if got := state(sessions, "admiral").State; got != Waiting || !m.View(sessions, nil).NeedsUser() {
		t.Errorf("the admiral after a question: got %s, want %s", got, Waiting)
	}
	sessions["admiral"] = claude.Session{Status: "idle", State: "done"}
	if got := state(sessions, "admiral").State; got != Idle || m.View(sessions, nil).NeedsUser() {
		t.Errorf("the admiral when done: got %s, want %s", got, Idle)
	}

	// A turn that has ended can leave the state at working. The admiral is
	// then idle, and an agent with a task still counts as working.
	sessions = map[string]claude.Session{
		"admiral":     {Status: "idle", State: "working"},
		"implementor": {Status: "idle", State: "working"},
	}
	for role, want := range map[string]string{"admiral": Idle, "implementor": Working} {
		if got := state(sessions, role).State; got != want {
			t.Errorf("%s with a turn that ended: got %s, want %s", role, got, want)
		}
	}
	sessions["admiral"] = claude.Session{Status: "busy", State: "working"}
	if got := state(sessions, "admiral").State; got != Working {
		t.Errorf("the admiral in a turn: got %s, want %s", got, Working)
	}

	// A session is busy between turns too, while a background command of
	// its runs, as the admiral's wait for its agents does. The tempo tells
	// a turn from the time between turns. An agent with a task works all
	// the while.
	for _, c := range []struct {
		role    string
		session claude.Session
		want    string
	}{
		{"admiral", claude.Session{Status: "busy", State: "working", Tempo: "active"}, Working},
		{"admiral", claude.Session{Status: "busy", State: "working", Tempo: "idle"}, Idle},
		{"admiral", claude.Session{Status: "busy", State: "blocked", Tempo: "idle"}, Waiting},
		{"implementor", claude.Session{Status: "busy", State: "working", Tempo: "idle"}, Working},
	} {
		sessions[c.role] = c.session
		if got := state(sessions, c.role).State; got != c.want {
			t.Errorf("%s, busy with tempo %q and state %s: got %s, want %s", c.role, c.session.Tempo, c.session.State, got, c.want)
		}
	}
}

// An agent without tasks, the admiral or the governor, has no state before
// its session starts, and waits for the user on a permission prompt.
func TestStanding(t *testing.T) {
	if got := Standing("governor", "", nil); got.State != NotStarted || got.Role != "governor" {
		t.Errorf("without a session: %+v", got)
	}
	sessions := map[string]claude.Session{"g": {Status: "waiting", WaitingFor: "permission prompt"}}
	if got := Standing("governor", "g", sessions); got.State != Waiting || got.SessionID != "g" {
		t.Errorf("on a permission prompt: %+v", got)
	}
	if got := Standing("governor", "gone", sessions); got.State != Stopped {
		t.Errorf("not listed: %+v", got)
	}
}

func TestViewFromFiles(t *testing.T) {
	m := Voyage{
		Name:   "m",
		Folder: t.TempDir(),
		Agents: map[string]Agent{"admiral": {SessionID: "a"}, "reviewer": {SessionID: "r"}},
		Tasks: []Task{
			{ID: "reviewer-1", Role: "reviewer", Status: TaskWorking},
			{ID: "challenger-1", Role: "challenger", Status: TaskFailed},
		},
	}
	sessions := map[string]claude.Session{
		"a": {Status: "idle", State: "done"},
		"r": {Status: "idle", State: "done"},
	}
	agent := func(role string) AgentView {
		t.Helper()
		for _, a := range m.View(sessions, nil).Agents {
			if a.Role == role {
				return a
			}
		}
		t.Fatalf("no %s", role)
		return AgentView{}
	}

	// A report shows as soon as its file is there, before "armada wait"
	// has recorded it.
	if got := agent("reviewer").State; got != Idle {
		t.Errorf("finished without a report: %s", got)
	}
	testkit.Write(t, m.ReportFile("reviewer-1"), "pass")
	if got := agent("reviewer").State; got != Reported {
		t.Errorf("with a report written: %s", got)
	}
	if m.Tasks[0].Status != TaskWorking {
		t.Errorf("looking changed the task: %+v", m.Tasks[0])
	}

	// A role whose agent never started has a task and no session.
	if got := agent("challenger"); got.State != NotStarted || got.SessionID != "" {
		t.Errorf("an agent that never started: %+v", got)
	}

	// After the roles with tasks come the agents without one, by name.
	m.Agents["zeta"] = Agent{SessionID: "z"}
	m.Agents["beta"] = Agent{SessionID: "b"}
	if got := strings.Join(m.Roles(), " "); got != "admiral reviewer challenger beta zeta" {
		t.Errorf("roles: %s", got)
	}
}

func TestCheckName(t *testing.T) {
	for _, name := range []string{"one", "A", "api/rate-limit", "a/b/c", "v1.2_x-y", "261215-104230"} {
		if err := CheckName(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A pane is found by a label of name, space and role, and the name is
	// a branch too: no spaces, and nothing git or a path would read as
	// something else.
	for _, name := range []string{"", "bad name", "one\n", "/a", "a/", "a//b", "..", "a/../b", "a..b", "ä", "a:b"} {
		if err := CheckName(name); err == nil {
			t.Errorf("want an error for %q", name)
		}
	}
}

func TestNewID(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 15, 10, 42, 30, 0, time.Local)
	taken := func(path string) {
		t.Helper()
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// The time to the second; a letter more when a voyage's folder, or a
	// worktree a voyage left behind, has it.
	if got := NewID(root, now); got != "261215-104230" {
		t.Errorf("a free second: %s", got)
	}
	taken(FolderOf(root, "261215-104230"))
	if got := NewID(root, now); got != "261215-104230a" {
		t.Errorf("with the second taken: %s", got)
	}
	taken(filepath.Join(root, WorktreeOf("261215-104230a")))
	if got := NewID(root, now); got != "261215-104230b" {
		t.Errorf("with a worktree in the way: %s", got)
	}

	// With every letter taken the id is still one nothing has, and a name
	// a voyage can go by.
	for _, letter := range "bcdefghijklmnopqrstuvwxyz" {
		taken(FolderOf(root, "261215-104230"+string(letter)))
	}
	got := NewID(root, now)
	if _, err := os.Stat(FolderOf(root, got)); err == nil || !strings.HasPrefix(got, "261215-104230-") || CheckName(got) != nil {
		t.Errorf("with every letter taken: %s", got)
	}
	if got := PlaceholderBranch("261215-104230"); got != "armada/261215-104230" {
		t.Errorf("placeholder branch: %s", got)
	}
}

func TestTasks(t *testing.T) {
	m := Voyage{Folder: filepath.Join("repo", folder.Name, "voyages", "261215-104230")}
	now := time.Date(2026, 12, 15, 10, 42, 30, 500, time.FixedZone("east", 3600))

	// Tasks are numbered per role, and start as working.
	first := m.AddTask("reviewer", now)
	other := m.AddTask("implementor", now)
	second := m.AddTask("reviewer", now.Add(time.Minute))
	if first.ID != "reviewer-1" || other.ID != "implementor-1" || second.ID != "reviewer-2" || first.Role != "reviewer" || first.Status != TaskWorking {
		t.Errorf("tasks: %+v", m.Tasks)
	}
	// The start is kept in UTC, to the second.
	if want := time.Date(2026, 12, 15, 9, 42, 30, 0, time.UTC); first.StartedAt != want {
		t.Errorf("started at %v, want %v", first.StartedAt, want)
	}

	if last, has := m.LastTask("reviewer"); !has || last.ID != "reviewer-2" {
		t.Errorf("the reviewer's newest task: %+v, %v", last, has)
	}
	if _, has := m.LastTask("challenger"); has {
		t.Error("a role without a task has a newest one")
	}

	m.SetStatus("reviewer-1", TaskReported)
	m.SetStatus("reviewer-9", TaskFailed)
	statuses := []string{m.Tasks[0].Status, m.Tasks[1].Status, m.Tasks[2].Status}
	if !slices.Equal(statuses, []string{TaskReported, TaskWorking, TaskWorking}) {
		t.Errorf("statuses: %v", statuses)
	}

	tasks := filepath.Join("repo", folder.Name, "voyages", "261215-104230", "tasks")
	if got := m.TaskFile("reviewer-2"); got != filepath.Join(tasks, "reviewer-2.task.md") {
		t.Errorf("task file: %s", got)
	}
	if got := m.ReportFile("reviewer-2"); got != filepath.Join(tasks, "reviewer-2.report.md") {
		t.Errorf("report file: %s", got)
	}
}

func TestSaveAndFind(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const id = "261215-104230"
	m := Voyage{
		ID:       id,
		Name:     "api/rate-limit",
		Branch:   "api/rate-limit",
		Base:     "origin/main",
		Worktree: WorktreeOf(id),
		PR:       128,
		Agents:   map[string]Agent{"admiral": {SessionID: "s1"}},
		Folder:   FolderOf(root, id),
	}
	m.AddTask("reviewer", time.Now())
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}

	// The file holds what the voyage is called and has, with its worktree
	// relative to the main checkout. Where the repo is, it does not say.
	data, err := os.ReadFile(filepath.Join(m.Folder, "voyage.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"name", "branch", "base", "worktree", "pr", "agents", "sessionId", "tasks", "id", "role", "status", "startedAt"} {
		if !strings.Contains(string(data), `"`+key+`": `) {
			t.Errorf("voyage.json has no %q: %s", key, data)
		}
	}
	if strings.Contains(string(data), root) || strings.Contains(string(data), "closed") {
		t.Errorf("voyage.json holds the repo's folder, or a closed that is not so: %s", data)
	}
	if info, err := os.Stat(filepath.Join(m.Folder, "tasks")); err != nil || !info.IsDir() {
		t.Errorf("the tasks folder: %v", err)
	}

	// A voyage is found by its name, and comes back as it was saved.
	got, err := Find(root, "api/rate-limit")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != id || got.Folder != m.Folder || got.Name != m.Name || got.Branch != m.Branch || got.Base != m.Base || got.Worktree != m.Worktree ||
		got.PR != 128 || got.Closed || got.Active.IsZero() || got.Agents["admiral"].SessionID != "s1" || !slices.EqualFunc(got.Tasks, m.Tasks, func(a, b Task) bool {
		return a.ID == b.ID && a.Role == b.Role && a.Status == b.Status && a.StartedAt.Equal(b.StartedAt)
	}) {
		t.Errorf("found %+v, saved %+v", got, m)
	}
	if _, err := Find(root, id); err == nil || err.Error() != `no voyage "`+id+`"` {
		t.Errorf("a named voyage found by its id: %v", err)
	}

	// And by its worktree, through a link to it too.
	worktree := filepath.Join(root, m.Worktree)
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(worktree, link); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{worktree, worktree + string(filepath.Separator), link} {
		if got, err := ForWorktree(root, folder); err != nil || got.ID != id {
			t.Errorf("the voyage of %s: %+v, %v", folder, got, err)
		}
	}
	for _, folder := range []string{root, filepath.Join(worktree, "sub"), filepath.Join(root, "missing")} {
		if _, err := ForWorktree(root, folder); err == nil || !strings.Contains(err.Error(), "is not a voyage's worktree") {
			t.Errorf("the voyage of %s: %v", folder, err)
		}
	}

	// Saving again replaces the file, and leaves nothing beside it.
	m.Closed = true
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if got, err := Find(root, "api/rate-limit"); err != nil || !got.Closed {
		t.Errorf("saved again: %+v, %v", got, err)
	}
	if left, _ := filepath.Glob(filepath.Join(m.Folder, "*.tmp")); len(left) != 0 {
		t.Errorf("left beside voyage.json: %v", left)
	}

	// A voyage whose folder cannot be made is not saved.
	lost := Voyage{Folder: filepath.Join(m.Folder, "voyage.json", "inside")}
	if err := lost.Save(); err == nil {
		t.Error("want an error for a folder that cannot be made")
	}
	// Without .armada nothing is found.
	if _, err := Find(t.TempDir(), "api/rate-limit"); err == nil {
		t.Error("want an error from Find without .armada")
	}
	if _, err := ForWorktree(t.TempDir(), worktree); err == nil {
		t.Error("want an error from ForWorktree without .armada")
	}
}

// voyage.json is read by people and by later builds: what is zero is left
// out, agents are sorted, and an empty list is a list.
func TestFormat(t *testing.T) {
	m := Voyage{ID: "x", Name: "x", Branch: "a<b>&c", Base: "main", Worktree: "w", Folder: filepath.Join(t.TempDir(), "x")}
	saved := func() string {
		t.Helper()
		if err := m.Save(); err != nil {
			t.Fatal(err)
		}
		return testkit.Read(t, filepath.Join(m.Folder, "voyage.json"))
	}
	if got, want := saved(), `{
  "name": "x",
  "branch": "a<b>&c",
  "base": "main",
  "worktree": "w",
  "agents": {},
  "tasks": []
}
`; got != want {
		t.Errorf("an empty voyage: %s, want %s", got, want)
	}

	m.PR, m.Closed, m.Forgotten = 7, true, true
	m.Agents = map[string]Agent{"reviewer": {SessionID: "r"}, "admiral": {SessionID: "a"}, "implementor": {SessionID: "i"}}
	m.AddTask("reviewer", time.Date(2026, 12, 15, 10, 42, 30, 0, time.UTC))
	m.Tasks[0].BlockedBy = []string{}
	want := `{
  "name": "x",
  "branch": "a<b>&c",
  "base": "main",
  "worktree": "w",
  "pr": 7,
  "closed": true,
  "forgotten": true,
  "agents": {
    "admiral": {
      "sessionId": "a"
    },
    "implementor": {
      "sessionId": "i"
    },
    "reviewer": {
      "sessionId": "r"
    }
  },
  "tasks": [
    {
      "id": "reviewer-1",
      "role": "reviewer",
      "status": "working",
      "startedAt": "2026-12-15T10:42:30Z"
    }
  ]
}
`
	// Maps have no order of their own, so once could be luck.
	for range 20 {
		if got := saved(); got != want {
			t.Fatalf("a voyage: %s, want %s", got, want)
		}
	}
}

// Builds before encoding/json/v2 wrote null for an empty list, and escaped
// "<", ">" and "&".
func TestLoadOlderFile(t *testing.T) {
	root := t.TempDir()
	testkit.Write(t, filepath.Join(FolderOf(root, "x"), "voyage.json"), `{
  "name": "x",
  "branch": "a\u003cb\u003e\u0026c",
  "base": "a\u003cb",
  "worktree": "w",
  "agents": null,
  "tasks": null
}
`)
	m, err := Find(root, "x")
	if err != nil || m.Branch != "a<b>&c" || m.Base != "a<b" || len(m.Agents) != 0 || len(m.Tasks) != 0 {
		t.Errorf("got %+v, %v", m, err)
	}
}

// Commands change a voyage at the same time, each from its own copy, and
// none loses what another wrote.
func TestChange(t *testing.T) {
	root := t.TempDir()
	v := Voyage{Name: "one", Folder: FolderOf(root, "1"), Agents: map[string]Agent{}}
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	const writers = 20
	var group sync.WaitGroup
	for range writers {
		mine := v
		group.Go(func() {
			if err := mine.Change(func(v *Voyage) { v.AddTask("reviewer", time.Now()) }); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	// A copy from before all that changes its own field only, and is the
	// whole record afterwards.
	if err := v.Change(func(v *Voyage) { v.PR = 7 }); err != nil {
		t.Fatal(err)
	}
	got, err := Find(root, "one")
	if err != nil || got.PR != 7 || len(got.Tasks) != writers || len(v.Tasks) != writers {
		t.Fatalf("after %d changes: %+v, %v", writers, got, err)
	}
	ids := map[string]bool{}
	for _, task := range got.Tasks {
		ids[task.ID] = true
	}
	if len(ids) != writers {
		t.Errorf("tasks share ids: %+v", got.Tasks)
	}

	// A record that does not read is left as it is.
	file := filepath.Join(v.Folder, "voyage.json")
	testkit.Write(t, file, "{")
	if err := v.Change(func(v *Voyage) { v.PR = 8 }); err == nil || testkit.Read(t, file) != "{" {
		t.Errorf("changed a broken record: %v", err)
	}
	// A voyage that was deleted meanwhile does not come back.
	if err := os.RemoveAll(v.Folder); err != nil {
		t.Fatal(err)
	}
	if err := v.Change(func(v *Voyage) { v.PR = 8 }); err == nil || testkit.Exists(v.Folder) {
		t.Errorf("changed a deleted voyage: %v", err)
	}
}

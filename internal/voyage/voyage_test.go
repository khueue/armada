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

// mail makes letters to the named ones, numbered from 1.
func mail(to ...string) []Letter {
	var letters []Letter
	for i, name := range to {
		letters = append(letters, Letter{Number: i + 1, To: name, From: "admiral"})
	}
	return letters
}

func TestStage(t *testing.T) {
	// The stages are the roles': what their files name. The challenger's
	// names none, and the tester is a role of the user's own.
	stages := map[string]string{"admiral": "plan", "governor": "rule", "implementor": "implement", "reviewer": "review", "tester": "test"}
	for _, c := range []struct {
		to   []string
		want string
	}{
		// Before a letter to a role that names a stage, the admiral's.
		{nil, "plan"},
		{[]string{"challenger"}, "plan"},
		// Then the stage of the role that got the newest one: a fix round
		// is back at implement, and a role without a stage leaves the
		// stage as it was.
		{[]string{"implementor"}, "implement"},
		{[]string{"implementor", "reviewer"}, "review"},
		{[]string{"implementor", "reviewer", "implementor"}, "implement"},
		{[]string{"reviewer", "challenger"}, "review"},
		{[]string{"reviewer", "tester"}, "test"},
		// An answer to the admiral, or a letter to the governor, moves
		// nothing.
		{[]string{"reviewer", "admiral", "governor"}, "review"},
	} {
		if got := (Voyage{Letters: mail(c.to...)}).Stage(stages); got != c.want {
			t.Errorf("%v: got %s, want %s", c.to, got, c.want)
		}
	}
	// A closed voyage is done, whatever it held.
	if got := (Voyage{Letters: mail("reviewer"), Closed: true}).Stage(stages); got != StageDone {
		t.Errorf("closed: got %s", got)
	}
	// Where no role names a stage, a voyage has none.
	if got := (Voyage{Letters: mail("reviewer")}).Stage(nil); got != "" {
		t.Errorf("without stages: got %q", got)
	}
}

func TestView(t *testing.T) {
	told := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	m := Voyage{
		Name: "m",
		PR:   7,
		Agents: map[string]Agent{
			"admiral":     {SessionID: "admiral", Read: 3},
			"challenger":  {SessionID: "challenger", Read: 1},
			"implementor": {SessionID: "implementor", Read: 2, ToldAt: told},
			"governor":    {Read: 1},
		},
		Letters: mail("challenger", "implementor", "admiral", "implementor", "implementor", "governor"),
	}
	view := func(sessions map[string]claude.Session, role string) AgentView {
		for _, a := range m.View(sessions, nil).Agents {
			if a.Role == role {
				return a
			}
		}
		t.Fatalf("no %s", role)
		return AgentView{}
	}

	// The admiral comes first, then the roles as they got their first
	// letter. The governor is none of the voyage's.
	if got := strings.Join(m.Roles(), " "); got != "admiral challenger implementor" {
		t.Errorf("roles: %s", got)
	}
	// Then come the agents without a letter, by name.
	more := Voyage{Letters: mail("reviewer"), Agents: map[string]Agent{"zeta": {}, "beta": {}, "reviewer": {}}}
	if got := strings.Join(more.Roles(), " "); got != "admiral reviewer beta zeta" {
		t.Errorf("roles without letters: %s", got)
	}

	// A role shows what its session does, and nothing of what it was asked.
	for _, c := range []struct {
		session claude.Session
		want    string
	}{
		{claude.Session{Status: "busy", State: "working"}, Working},
		{claude.Session{Status: "busy", State: "working", Tempo: "idle"}, Working}, // a background command of its
		{claude.Session{Status: "idle", State: "done"}, Idle},
		{claude.Session{Status: "idle", State: "working"}, Idle},
		{claude.Session{Status: "idle", State: "blocked"}, Idle}, // its questions are in its letters
		{claude.Session{Status: "waiting", State: "blocked"}, Waiting},
		{claude.Session{State: "done"}, Stopped}, // listed, without a process
		{claude.Session{}, Stopped},
	} {
		got := view(map[string]claude.Session{"implementor": c.session}, "implementor")
		if got.State != c.want || got.Unread != 2 {
			t.Errorf("%+v: got %+v, want %s", c.session, got, c.want)
		}
		// It has worked since it was last told of a letter.
		if want := c.want == Working; got.Since.Equal(told) != want {
			t.Errorf("%+v: since %v", c.session, got.Since)
		}
	}
	if got := view(nil, "challenger").Unread; got != 0 {
		t.Errorf("a challenger that has read its letter: %d unread", got)
	}

	// The admiral works only while it takes a turn. A session is busy
	// between turns too, while a background command of its runs, as
	// "armada wait" does: the tempo tells the two apart. When its turn
	// ended with a question it waits for the user.
	for _, c := range []struct {
		session claude.Session
		want    string
	}{
		{claude.Session{Status: "busy", State: "working"}, Working},
		{claude.Session{Status: "busy", State: "working", Tempo: "active"}, Working},
		{claude.Session{Status: "busy", State: "working", Tempo: "idle"}, Idle},
		{claude.Session{Status: "busy", State: "blocked", Tempo: "idle"}, Waiting},
		{claude.Session{Status: "idle", State: "working"}, Idle},
		{claude.Session{Status: "idle", State: "done"}, Idle},
		{claude.Session{Status: "idle", State: "blocked"}, Waiting},
		{claude.Session{Status: "waiting", State: "blocked"}, Waiting},
		{claude.Session{State: "done"}, Stopped},
	} {
		sessions := map[string]claude.Session{"admiral": c.session}
		if got := view(sessions, "admiral").State; got != c.want {
			t.Errorf("admiral, %+v: got %s, want %s", c.session, got, c.want)
		}
		if got := m.View(sessions, nil).NeedsUser(); got != (c.want == Waiting) {
			t.Errorf("admiral, %+v: needs the user: %v", c.session, got)
		}
	}

	// A role whose agent did not start has a letter and no session.
	m.Agents["implementor"] = Agent{}
	if got := view(nil, "implementor"); got.State != NotStarted || got.Unread != 3 {
		t.Errorf("an agent that never started: %+v", got)
	}
}

// An agent that talks to the user, the admiral or the governor, has no
// state before its session starts, and waits on a permission prompt.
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
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Post("admiral", "user", []byte("Hello.\n")); err != nil {
		t.Fatal(err)
	}
	if err := m.Change(func(m *Voyage) { m.MarkTold("admiral", 1, time.Now()) }); err != nil {
		t.Fatal(err)
	}
	if err := m.MarkRead("admiral", 1); err != nil {
		t.Fatal(err)
	}

	// The file holds what the voyage is called and has, with its worktree
	// relative to the main checkout. Where the repo is, it does not say.
	data, err := os.ReadFile(filepath.Join(m.Folder, "voyage.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"name", "branch", "base", "worktree", "pr", "letters", "agents", "sessionId", "read", "countAtRead", "told", "toldAt"} {
		if !strings.Contains(string(data), `"`+key+`": `) {
			t.Errorf("voyage.json has no %q: %s", key, data)
		}
	}
	if strings.Contains(string(data), root) || strings.Contains(string(data), "closed") {
		t.Errorf("voyage.json holds the repo's folder, or a closed that is not so: %s", data)
	}
	if info, err := os.Stat(filepath.Join(m.Folder, "letters")); err != nil || !info.IsDir() {
		t.Errorf("the letters folder: %v", err)
	}

	// A voyage is found by its name, and comes back as it was saved.
	got, err := Find(root, "api/rate-limit")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != id || got.Folder != m.Folder || got.Name != m.Name || got.Branch != m.Branch || got.Base != m.Base || got.Worktree != m.Worktree ||
		got.PR != 128 || got.Closed || got.Active.IsZero() || got.Count != 1 || got.Agents["admiral"] != m.Agents["admiral"] || !slices.Equal(got.Letters, m.Letters) {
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
// out, agents are sorted, and the time is in UTC, to the second.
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
  "agents": {}
}
`; got != want {
		t.Errorf("an empty voyage: %s, want %s", got, want)
	}

	m.PR, m.Closed, m.Forgotten = 7, true, true
	m.Agents = map[string]Agent{"reviewer": {SessionID: "r"}, "admiral": {SessionID: "a"}, "governor": {Read: 1, CountAtRead: 2}}
	m.Count = 3
	m.MarkTold("reviewer", 3, time.Date(2026, 12, 15, 11, 42, 30, 500, time.FixedZone("east", 3600)))
	want := `{
  "name": "x",
  "branch": "a<b>&c",
  "base": "main",
  "worktree": "w",
  "pr": 7,
  "closed": true,
  "forgotten": true,
  "letters": 3,
  "agents": {
    "admiral": {
      "sessionId": "a"
    },
    "governor": {
      "read": 1,
      "countAtRead": 2
    },
    "reviewer": {
      "sessionId": "r",
      "told": 3,
      "toldAt": "2026-12-15T10:42:30Z"
    }
  }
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
	if err != nil || m.Branch != "a<b>&c" || m.Base != "a<b" || m.Agents == nil || len(m.Agents) != 0 {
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
			if _, err := mine.Post("reviewer", "admiral", []byte("Hello.\n")); err != nil {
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
	if err != nil || got.PR != 7 || len(got.Letters) != writers || len(v.Letters) != writers || got.Count != writers {
		t.Fatalf("after %d changes: %+v, %v", writers, got, err)
	}
	for i, l := range got.Letters {
		if l.Number != i+1 {
			t.Errorf("letter %d has number %d", i+1, l.Number)
		}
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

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

func TestView(t *testing.T) {
	told := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	v := Voyage{
		Name: "m",
		PR:   7,
		Agents: map[string]Agent{
			"admiral":    {SessionID: "admiral", Read: 3},
			"mutineer":   {SessionID: "mutineer", Read: 1},
			"shipwright": {SessionID: "shipwright", Read: 2, ToldAt: told},
			"governor":   {Read: 1},
		},
		Letters: mail("mutineer", "shipwright", "admiral", "shipwright", "shipwright", "governor"),
	}
	view := func(sessions map[string]claude.Session, role string) AgentView {
		for _, a := range v.View(sessions).Agents {
			if a.Role == role {
				return a
			}
		}
		t.Fatalf("no %s", role)
		return AgentView{}
	}

	// The admiral comes first, then the roles as they got their first
	// letter. The governor is none of the voyage's.
	if got := strings.Join(v.Roles(), " "); got != "admiral mutineer shipwright" {
		t.Errorf("roles: %s", got)
	}
	// Then come the agents without a letter, by name.
	more := Voyage{Letters: mail("surveyor"), Agents: map[string]Agent{"zeta": {}, "beta": {}, "surveyor": {}}}
	if got := strings.Join(more.Roles(), " "); got != "admiral surveyor beta zeta" {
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
		got := view(map[string]claude.Session{"shipwright": c.session}, "shipwright")
		if got.State != c.want || got.Unread != 2 || got.OnPrompt != (c.want == Waiting) {
			t.Errorf("%+v: got %+v, want %s", c.session, got, c.want)
		}
		// It has worked since it was last told of a letter.
		if want := c.want == Working; got.Since.Equal(told) != want {
			t.Errorf("%+v: since %v", c.session, got.Since)
		}
	}
	if got := view(nil, "mutineer").Unread; got != 0 {
		t.Errorf("a mutineer that has read its letter: %d unread", got)
	}

	// The admiral works only while it takes a turn. A session is busy
	// between turns too, while a background command of its runs, as
	// "armada wait" does: the tempo tells the two apart. Between turns it
	// waits for the user, as no agent works here, however Claude Code sums
	// up its last turn.
	for _, c := range []struct {
		session claude.Session
		want    string
	}{
		{claude.Session{Status: "busy", State: "working"}, Working},
		{claude.Session{Status: "busy", State: "working", Tempo: "active"}, Working},
		{claude.Session{Status: "busy", State: "working", Tempo: "idle"}, Waiting},
		{claude.Session{Status: "busy", State: "blocked", Tempo: "idle"}, Waiting},
		{claude.Session{Status: "busy", State: "blocked", Tempo: "blocked"}, Waiting},
		{claude.Session{Status: "busy", State: "blocked", Tempo: "active"}, Working},
		{claude.Session{Status: "idle", State: "working"}, Waiting},
		{claude.Session{Status: "idle", State: "done"}, Waiting},
		{claude.Session{Status: "idle", State: "blocked"}, Waiting},
		{claude.Session{Status: "waiting", State: "blocked"}, Waiting},
		{claude.Session{State: "done"}, Stopped},
	} {
		sessions := map[string]claude.Session{"admiral": c.session}
		if got := view(sessions, "admiral").State; got != c.want {
			t.Errorf("admiral, %+v: got %s, want %s", c.session, got, c.want)
		}
		if got := view(sessions, "admiral").OnPrompt; got != (c.session.Status == "waiting") {
			t.Errorf("admiral, %+v: on a prompt: %v", c.session, got)
		}
	}

	// While an agent works an admiral between turns is idle, also when Claude
	// Code says that it asked something. An agent in any other state, on a
	// permission prompt too, is not at work.
	between := claude.Session{Status: "idle", State: "done"}
	blocked := claude.Session{Status: "idle", State: "blocked"}
	works := claude.Session{Status: "busy", State: "working"}
	prompt := claude.Session{Status: "waiting", State: "blocked"}
	for _, c := range []struct {
		admiral, shipwright claude.Session
		want                string
	}{
		{between, works, Idle},
		{claude.Session{Status: "busy", State: "working", Tempo: "idle"}, works, Idle},
		{blocked, works, Idle},
		{claude.Session{Status: "busy", State: "blocked", Tempo: "blocked"}, works, Idle},
		{prompt, works, Waiting},
		{works, works, Working},
		{claude.Session{}, works, Stopped},
		{between, between, Waiting},
		{between, prompt, Waiting},
		{between, claude.Session{}, Waiting},
		{works, between, Working},
	} {
		sessions := map[string]claude.Session{"admiral": c.admiral, "shipwright": c.shipwright}
		if got := view(sessions, "admiral").State; got != c.want {
			t.Errorf("admiral %+v, shipwright %+v: got %s, want %s", c.admiral, c.shipwright, got, c.want)
		}
	}

	// An agent told of a letter a moment ago is about to work, though its
	// session does not show it yet: the admiral is idle. One that has got to
	// a permission prompt meanwhile waits for the user, and so does the
	// admiral. After the grace only the session counts.
	for _, c := range []struct {
		ago        time.Duration
		shipwright claude.Session
		want       string
	}{
		{Grace / 2, between, Idle},
		{Grace / 2, claude.Session{}, Idle},
		{Grace / 2, prompt, Waiting},
		{2 * Grace, between, Waiting},
	} {
		v.Agents["shipwright"] = Agent{SessionID: "shipwright", Read: 2, ToldAt: time.Now().Add(-c.ago)}
		sessions := map[string]claude.Session{"admiral": between, "shipwright": c.shipwright}
		if got := view(sessions, "admiral").State; got != c.want {
			t.Errorf("told %v ago, shipwright %+v: the admiral is %s, want %s", c.ago, c.shipwright, got, c.want)
		}
	}

	// The admiral's own letter does not count as an agent at work, but when
	// it has just been told of one that it has not read, it is about to take
	// a turn. On a prompt it waits for the user all the same. Later only the
	// user can get it going.
	for _, c := range []struct {
		read    int
		ago     time.Duration
		admiral claude.Session
		want    string
	}{
		{3, 0, between, Waiting},
		{0, Grace / 2, between, Idle},
		{0, 2 * Grace, between, Waiting},
		{0, 0, blocked, Idle},
		{0, 0, prompt, Waiting},
		{0, 0, claude.Session{}, Stopped},
	} {
		v.Agents["admiral"] = Agent{SessionID: "admiral", Read: c.read, Told: 3, ToldAt: time.Now().Add(-c.ago)}
		if got := view(map[string]claude.Session{"admiral": c.admiral}, "admiral"); got.State != c.want || (got.Unread == 0) != (c.read == 3) {
			t.Errorf("read up to %d, told %v ago, %+v: got %+v, want %s", c.read, c.ago, c.admiral, got, c.want)
		}
	}

	// A letter it was never told of counts from when it was filed. One it
	// was told of does not, nor one whose file is gone.
	file := filepath.Join(t.TempDir(), "003-shipwright.md")
	testkit.Write(t, file, "Done.")
	v.Letters[2].Path = file
	for _, c := range []struct {
		ago  time.Duration
		told int
		want string
	}{
		{Grace / 2, 0, Idle},
		{Grace / 2, 3, Waiting},
		{2 * Grace, 0, Waiting},
	} {
		filed := time.Now().Add(-c.ago)
		if err := os.Chtimes(file, filed, filed); err != nil {
			t.Fatal(err)
		}
		v.Agents["admiral"] = Agent{SessionID: "admiral", Told: c.told}
		if got := view(map[string]claude.Session{"admiral": between}, "admiral"); got.State != c.want || got.Unread != 1 {
			t.Errorf("filed %v ago, told of %d: got %+v, want %s", c.ago, c.told, got, c.want)
		}
	}
	// Of more than one it is the newest that counts, as an older one may
	// have been missed long ago.
	newer := filepath.Join(filepath.Dir(file), "007-shipwright.md")
	testkit.Write(t, newer, "And the tests.")
	one := v.Letters
	v.Letters = append(slices.Clone(one), Letter{Number: 7, To: "admiral", From: "shipwright", Path: newer})
	v.Agents["admiral"] = Agent{SessionID: "admiral"}
	for _, c := range []struct {
		older, newer time.Duration
		want         string
	}{
		{2 * Grace, Grace / 2, Idle},
		{Grace / 2, 2 * Grace, Waiting},
	} {
		for path, ago := range map[string]time.Duration{file: c.older, newer: c.newer} {
			filed := time.Now().Add(-ago)
			if err := os.Chtimes(path, filed, filed); err != nil {
				t.Fatal(err)
			}
		}
		if got := view(map[string]claude.Session{"admiral": between}, "admiral"); got.State != c.want || got.Unread != 2 {
			t.Errorf("filed %v and %v ago: got %+v, want %s", c.older, c.newer, got, c.want)
		}
	}
	v.Letters = one

	v.Letters[2].Path = file + ".gone"
	if got := view(map[string]claude.Session{"admiral": between}, "admiral"); got.State != Waiting {
		t.Errorf("a letter whose file is gone: %+v", got)
	}

	// A role whose agent did not start has a letter and no session.
	v.Agents["shipwright"] = Agent{}
	if got := view(nil, "shipwright"); got.State != NotStarted || got.Unread != 3 {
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
	if got := Standing("governor", "g", sessions); got.State != Waiting || !got.OnPrompt || got.SessionID != "g" {
		t.Errorf("on a permission prompt: %+v", got)
	}
	if got := Standing("governor", "gone", sessions); got.State != Stopped {
		t.Errorf("not listed: %+v", got)
	}
}

// A turn is under way in an agent that works or is on a prompt, and may be
// about to start in one that got a letter in the last seconds, whatever its
// session shows.
func TestInTurn(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	between := claude.Session{Status: "idle", State: "done"}
	blocked := claude.Session{Status: "idle", State: "blocked"}
	works := claude.Session{Status: "busy", State: "working"}
	prompt := claude.Session{Status: "waiting", State: "blocked"}
	lately, long := time.Now().Add(-Grace/2), time.Now().Add(-2*Grace)
	for _, c := range []struct {
		name    string
		to      string
		agent   Agent
		filed   time.Time
		session claude.Session
		want    bool
	}{
		{"a role just told", "shipwright", Agent{SessionID: "s", Told: 1, ToldAt: lately}, long, between, true},
		{"a role that has read it already", "shipwright", Agent{SessionID: "s", Read: 1, Told: 1, ToldAt: lately}, long, between, true},
		{"a role that is brought back", "shipwright", Agent{SessionID: "s", Told: 1, ToldAt: lately}, long, claude.Session{}, true},
		{"a role about to be told", "shipwright", Agent{SessionID: "s"}, lately, between, true},
		{"a role about to be started", "shipwright", Agent{}, lately, claude.Session{}, true},
		{"a role told long ago", "shipwright", Agent{SessionID: "s", Told: 1, ToldAt: long}, long, between, false},
		{"a role at work", "shipwright", Agent{SessionID: "s", Told: 1, ToldAt: lately}, long, works, false},
		{"a role on a prompt", "shipwright", Agent{SessionID: "s", Told: 1, ToldAt: lately}, long, prompt, false},
		{"an admiral just told", "admiral", Agent{SessionID: "s", Told: 1, ToldAt: lately}, long, between, true},
		{"an admiral that asked", "admiral", Agent{SessionID: "s", Told: 1, ToldAt: lately}, long, blocked, true},
		{"an admiral that has read it", "admiral", Agent{SessionID: "s", Read: 1, Told: 1, ToldAt: lately}, long, between, false},
		{"an admiral told long ago", "admiral", Agent{SessionID: "s", Told: 1, ToldAt: long}, long, between, false},
		{"an admiral at work", "admiral", Agent{SessionID: "s", Told: 1, ToldAt: lately}, long, works, false},
		{"an admiral that does not run", "admiral", Agent{SessionID: "s"}, lately, claude.Session{}, false},
	} {
		file := filepath.Join(t.TempDir(), "001-user.md")
		testkit.Write(t, file, "Go on.")
		if err := os.Chtimes(file, c.filed, c.filed); err != nil {
			t.Fatal(err)
		}
		v := Voyage{Agents: map[string]Agent{c.to: c.agent}, Letters: []Letter{{Number: 1, To: c.to, From: "user", Path: file}}}
		want := []string{}
		switch {
		case c.want:
			want = append(want, "the "+c.to+" is about to start on a letter")
		case c.session == works:
			want = append(want, "the "+c.to+" works")
		case c.session == prompt:
			want = append(want, "the "+c.to+" waits for the user in the middle of a turn")
		}
		if got := v.InTurn(map[string]claude.Session{"s": c.session}); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", c.name, got, want)
		}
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
	// worktree an older voyage left behind in .armada/worktrees, has it.
	if got := NewID(root, now); got != "261215-104230" {
		t.Errorf("a free second: %s", got)
	}
	taken(FolderOf(root, "261215-104230"))
	if got := NewID(root, now); got != "261215-104230a" {
		t.Errorf("with the second taken: %s", got)
	}
	taken(filepath.Join(root, OldWorktreeOf("261215-104230a")))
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
	v := Voyage{
		ID:       id,
		Name:     "api/rate-limit",
		Branch:   "api/rate-limit",
		Base:     "origin/main",
		Worktree: WorktreeOf(id),
		PR:       128,
		Agents:   map[string]Agent{"admiral": {SessionID: "s1"}},
		Folder:   FolderOf(root, id),
	}
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Post("admiral", "user", []byte("Hello.\n")); err != nil {
		t.Fatal(err)
	}
	if err := v.Change(func(v *Voyage) { v.MarkTold("admiral", 1, time.Now()) }); err != nil {
		t.Fatal(err)
	}
	if err := v.MarkRead("admiral", 1); err != nil {
		t.Fatal(err)
	}

	// The file holds what the voyage is called and has, with its worktree
	// relative to the main checkout. Where the repo is, it does not say.
	data, err := os.ReadFile(filepath.Join(v.Folder, "voyage.json"))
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
	if info, err := os.Stat(filepath.Join(v.Folder, "letters")); err != nil || !info.IsDir() {
		t.Errorf("the letters folder: %v", err)
	}

	// A voyage is found by its name, and comes back as it was saved.
	got, err := Find(root, "api/rate-limit")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != id || got.Folder != v.Folder || got.Name != v.Name || got.Branch != v.Branch || got.Base != v.Base || got.Worktree != v.Worktree ||
		got.PR != 128 || got.State != Open || got.Active.IsZero() || got.Count != 1 || got.Agents["admiral"] != v.Agents["admiral"] || !slices.Equal(got.Letters, v.Letters) {
		t.Errorf("found %+v, saved %+v", got, v)
	}
	if _, err := Find(root, id); err == nil || err.Error() != `no voyage "`+id+`"` {
		t.Errorf("a named voyage found by its id: %v", err)
	}

	// And by its worktree, through a link to it too.
	worktree := filepath.Join(root, v.Worktree)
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
	// A voyage without a worktree, as a quick one, has no path to one, and
	// the main checkout is still no voyage's.
	quick := Voyage{ID: "261216-101500", Name: "typo", Quick: true, Folder: FolderOf(root, "261216-101500")}
	if err := quick.Save(); err != nil {
		t.Fatal(err)
	}
	if got := quick.WorktreePath(root); got != "" {
		t.Errorf("the worktree of a voyage without one: %q", got)
	}
	if got, err := ForWorktree(root, root); err == nil {
		t.Errorf("the main checkout is %s's worktree", got.Name)
	}

	// Saving again replaces the file, and leaves nothing beside it.
	v.State = Paused
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	if got, err := Find(root, "api/rate-limit"); err != nil || got.State != Paused {
		t.Errorf("saved again: %+v, %v", got, err)
	}
	if left, _ := filepath.Glob(filepath.Join(v.Folder, "*.tmp")); len(left) != 0 {
		t.Errorf("left beside voyage.json: %v", left)
	}

	// A voyage whose folder cannot be made is not saved.
	lost := Voyage{Folder: filepath.Join(v.Folder, "voyage.json", "inside")}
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
	v := Voyage{ID: "x", Name: "x", Branch: "a<b>&c", Base: "main", Worktree: "w", Folder: filepath.Join(t.TempDir(), "x")}
	saved := func() string {
		t.Helper()
		if err := v.Save(); err != nil {
			t.Fatal(err)
		}
		return testkit.Read(t, filepath.Join(v.Folder, "voyage.json"))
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

	// A quick voyage has no worktree, and says it is quick.
	quick := Voyage{ID: "q", Name: "typo", Branch: "typo", Base: "main", Quick: true, Folder: filepath.Join(t.TempDir(), "q")}
	if err := quick.Save(); err != nil {
		t.Fatal(err)
	}
	if got, want := testkit.Read(t, filepath.Join(quick.Folder, "voyage.json")), `{
  "name": "typo",
  "branch": "typo",
  "base": "main",
  "quick": true,
  "agents": {}
}
`; got != want {
		t.Errorf("a quick voyage: %s, want %s", got, want)
	}

	v.PR, v.State, v.Forgotten = 7, Archived, true
	v.Agents = map[string]Agent{"surveyor": {SessionID: "r"}, "admiral": {SessionID: "a"}, "governor": {Read: 1, CountAtRead: 2}}
	v.Count = 3
	v.MarkTold("surveyor", 3, time.Date(2026, 12, 15, 11, 42, 30, 500, time.FixedZone("east", 3600)))
	want := `{
  "name": "x",
  "branch": "a<b>&c",
  "base": "main",
  "worktree": "w",
  "pr": 7,
  "state": "archived",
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
    "surveyor": {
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
	v, err := Find(root, "x")
	if err != nil || v.Branch != "a<b>&c" || v.Base != "a<b" || v.Agents == nil || len(v.Agents) != 0 {
		t.Errorf("got %+v, %v", v, err)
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
			if _, err := mine.Post("surveyor", "admiral", []byte("Hello.\n")); err != nil {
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

// A voyage.json from before State says "closed": such a voyage is paused
// while its worktree is there and archived when it is gone, and the next
// change writes State in place of "closed". A stopgap, until the upgrader.
func TestClosedIsRead(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, folder.Name, "voyages")
	testkit.Write(t, filepath.Join(base, "a", "voyage.json"), `{"name":"kept","worktree":"w/a","closed":true}`)
	testkit.Write(t, filepath.Join(base, "b", "voyage.json"), `{"name":"gone","worktree":"w/b","closed":true}`)
	testkit.Write(t, filepath.Join(base, "c", "voyage.json"), `{"name":"open"}`)
	if err := os.MkdirAll(filepath.Join(root, "w", "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"kept": Paused, "gone": Archived, "open": Open} {
		v, err := Find(root, name)
		if err != nil || v.State != want || v.Closed {
			t.Errorf("%s: %+v, %v, want %s", name, v, err, want)
		}
	}
	v, _ := Find(root, "kept")
	if err := v.Change(func(v *Voyage) { v.PR = 3 }); err != nil {
		t.Fatal(err)
	}
	if got := testkit.Read(t, filepath.Join(base, "a", "voyage.json")); strings.Contains(got, "closed") || !strings.Contains(got, `"state": "paused"`) {
		t.Errorf("written again: %s", got)
	}
}

func TestCreatedAt(t *testing.T) {
	want := time.Date(2026, 12, 15, 10, 42, 30, 0, time.Local)
	for _, id := range []string{"261215-104230", "261215-104230a", "261215-104230-xyz"} {
		if got, ok := CreatedAt(id); !ok || !got.Equal(want) {
			t.Errorf("%s: %v, %v", id, got, ok)
		}
		if got := (Voyage{ID: id}).View(nil).Created; !got.Equal(want) {
			t.Errorf("the view of %s: %v", id, got)
		}
	}
	for _, id := range []string{"", "x", "261315-104230", "my-voyage-name"} {
		if got, ok := CreatedAt(id); ok || !got.IsZero() {
			t.Errorf("%q: %v, %v", id, got, ok)
		}
	}
}

func TestIsWorktree(t *testing.T) {
	for rel, want := range map[string]bool{
		WorktreeOf("261215-104230"):                               true,
		OldWorktreeOf("261215-104230"):                            true,
		filepath.Join(".armada", "voyages", "261215-104230", "x"): false,
		filepath.Join(".armada", "voyages", "worktree"):           false,
		filepath.Join(".claude", "worktrees", "261215-104230"):    false,
		filepath.Join(".armada", "voyages", "a", "b", "worktree"): false,
		"worktree": false,
	} {
		if got := IsWorktree(rel); got != want {
			t.Errorf("IsWorktree(%s) = %v", rel, got)
		}
	}
}

// A voyage is resumed before it is shown when it is not open, or when its
// admiral, or an agent that owes a letter, does not run. A letter that was
// read and not answered is owed as an unread one is.
func TestNeedsResume(t *testing.T) {
	runs := claude.Session{Status: "idle"}
	both := map[string]claude.Session{"a": runs, "s": runs}
	noSurveyor := map[string]claude.Session{"a": runs, "s": {State: "done"}} // listed, without a process
	letter := mail("surveyor")
	answered := append(mail("surveyor"), Letter{Number: 2, From: "surveyor", To: "admiral"})
	for _, c := range []struct {
		when     string
		v        Voyage
		surveyor Agent
		sessions map[string]claude.Session
		want     bool
	}{
		{"all run", Voyage{State: Open, Letters: letter}, Agent{SessionID: "s"}, both, false},
		{"the admiral is gone", Voyage{State: Open}, Agent{SessionID: "s"}, map[string]claude.Session{"s": runs}, true},
		{"a letter not read", Voyage{State: Open, Letters: letter}, Agent{SessionID: "s"}, noSurveyor, true},
		{"a letter read and not answered", Voyage{State: Open, Letters: letter}, Agent{SessionID: "s", Read: 1, CountAtRead: 1}, noSurveyor, true},
		{"a letter answered", Voyage{State: Open, Letters: answered}, Agent{SessionID: "s", Read: 1, CountAtRead: 1}, noSurveyor, false},
		{"never got a letter", Voyage{State: Open}, Agent{SessionID: "s"}, noSurveyor, false},
		{"never started", Voyage{State: Open, Letters: letter}, Agent{}, noSurveyor, false},
		{"paused", Voyage{State: Paused}, Agent{SessionID: "s"}, both, true},
		{"archived", Voyage{State: Archived}, Agent{SessionID: "s"}, both, true},
		{"quick and paused", Voyage{State: Paused, Quick: true}, Agent{SessionID: "s"}, nil, false},
	} {
		c.v.Agents = map[string]Agent{"admiral": {SessionID: "a"}, "surveyor": c.surveyor}
		if got := c.v.NeedsResume(c.sessions); got != c.want || c.v.View(c.sessions).NeedsResume != c.want {
			t.Errorf("%s: %v, want %v", c.when, got, c.want)
		}
	}
}

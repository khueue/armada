package voyage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/claude"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	root := t.TempDir()
	if _, err := Load(root); err == nil {
		t.Fatal("want an error without .armada")
	}

	if err := os.Mkdir(filepath.Join(root, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	voyages, err := Load(root)
	if err != nil || len(voyages) != 0 {
		t.Fatalf("want no voyages and no error, got %v, %v", voyages, err)
	}

	base := filepath.Join(root, Dir, "voyages")
	write(t, filepath.Join(base, "b", "voyage.json"), `{"name":"b"}`)
	write(t, filepath.Join(base, "261215-1042", "voyage.json"), `{"name":"group/a"}`)
	write(t, filepath.Join(base, "261215-1042", "comments.md"), "")
	write(t, filepath.Join(base, "261215-1043", "voyage.json"), `{}`)
	voyages, err = Load(root)
	if err != nil {
		t.Fatal(err)
	}
	// Sorted by name; a voyage's id is its folder's name, and its name
	// too until it gets one.
	if len(voyages) != 3 || voyages[0].Name != "261215-1043" || !voyages[0].Unnamed() || voyages[1].Name != "b" ||
		voyages[2].Name != "group/a" || voyages[2].ID != "261215-1042" || voyages[2].Unnamed() {
		t.Fatalf("got %+v", voyages)
	}
	voyages = voyages[1:]
	if voyages[0].HasComments || !voyages[1].HasComments {
		t.Fatalf("comments: got %+v", voyages)
	}

	write(t, filepath.Join(base, "c", "voyage.json"), `{`)
	if _, err := Load(root); err == nil {
		t.Fatal("want an error for broken JSON")
	}
}

func TestStage(t *testing.T) {
	task := func(role string) Task { return Task{Role: role} }
	cases := []struct {
		m    Voyage
		want string
	}{
		{Voyage{}, StageBrief},
		{Voyage{Tasks: []Task{task("challenger")}}, StageBrief},
		{Voyage{Tasks: []Task{task("implementor")}}, StageImplement},
		{Voyage{Tasks: []Task{task("implementor"), task("reviewer")}}, StageReview},
		{Voyage{Tasks: []Task{task("reviewer")}, HasComments: true}, StageComments},
		{Voyage{HasComments: true, Closed: true}, StageDone},
	}
	for _, c := range cases {
		if got := c.m.Stage(); got != c.want {
			t.Errorf("%+v: got %s, want %s", c.m, got, c.want)
		}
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
		for _, a := range m.View(sessions).Agents {
			if a.Role == role {
				return a
			}
		}
		t.Fatalf("no %s", role)
		return AgentView{}
	}

	sessions := map[string]claude.Session{
		"admiral":     {Status: "idle", State: "blocked"},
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
	if m.View(sessions).NeedsUser() {
		t.Error("nobody waits for the user")
	}

	sessions = map[string]claude.Session{
		"admiral":     {Status: "waiting", WaitingFor: "permission prompt", State: "blocked"},
		"implementor": {Status: "idle", State: "blocked"},
	}
	for role, want := range map[string]string{
		"admiral": Waiting, "challenger": Stopped, "implementor": Asking,
	} {
		if got := state(sessions, role).State; got != want {
			t.Errorf("%s: got %s, want %s", role, got, want)
		}
	}
	if !m.View(sessions).NeedsUser() {
		t.Error("the admiral waits for the user")
	}

	sessions["implementor"] = claude.Session{Status: "idle", State: "done"}
	if got := state(sessions, "implementor").State; got != Idle {
		t.Errorf("implementor: got %s, want %s", got, Idle)
	}
}

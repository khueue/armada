package cmd

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

func TestStatusJSON(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	// No voyages is an empty list, not null.
	fakeclaude.Install(t)
	says(t, "[]\n", dir, "status", "--json")

	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	must(t, dir, "new", "one", "--base", "main")
	worktree := worktreeOf(t, dir, "one")
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	must(t, worktree, "start", "reviewer", "--task", taskFile(t))
	must(t, worktree, "pr", "12")
	// A worktree without a voyage is in the plain tree only.
	testkit.Git(t, dir, "worktree", "add", "-q", "-b", "x", filepath.Join(dir, ".armada", "worktrees", "lost"))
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
	m := find(t, dir, "one")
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
	kept := testkit.Read(t, reviewerFile)
	for text, want := range map[string]string{
		"---\nstage: inspect\n---\nInspect.\n": "inspect",
		"Inspect.\n":                           "plan",
		"---\nstage\n---\n":                    "plan",
	} {
		testkit.Write(t, reviewerFile, text)
		if got := stageNow(); got != want {
			t.Errorf("the reviewer's file %q: stage %q, want %q", text, got, want)
		}
	}
	testkit.Write(t, reviewerFile, kept)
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

// Scripts read this text: what is zero is left out, and the rest keeps its
// order and indent, with a newline at the end.
func TestStatusJSONFormat(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	fakeclaude.Install(t)
	file := filepath.Join(dir, ".armada", "voyages", "261215-104230", "voyage.json")
	testkit.Write(t, file, `{"name": "a<b", "agents": null, "tasks": null}`)
	changed := time.Date(2026, 12, 15, 10, 42, 30, 0, time.Local)
	if err := os.Chtimes(file, changed, changed); err != nil {
		t.Fatal(err)
	}
	says(t, `[
  {
    "id": "261215-104230",
    "name": "a<b",
    "stage": "plan",
    "active": "`+changed.Format(time.RFC3339)+`",
    "agents": [
      {
        "role": "admiral",
        "state": "not started"
      }
    ]
  }
]
`, dir, "status", "--json")
}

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
	write(t, worktree, "surveyor")
	must(t, worktree, "pr", "12")
	// A worktree without a voyage is in the plain tree only.
	testkit.Git(t, dir, "worktree", "add", "-q", "-b", "x", filepath.Join(dir, ".armada", "voyages", "lost", "worktree"))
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
	v := find(t, dir, "one")
	if len(got) != 1 || got[0].ID != v.ID || got[0].Name != "one" || got[0].PR != 12 ||
		got[0].State != voyage.Open || got[0].Active.IsZero() || len(got[0].Agents) != 2 {
		t.Fatalf("status --json: %s", out)
	}
	admiral, surveyor := got[0].Agents[0], got[0].Agents[1]
	if admiral.Role != "admiral" || admiral.State != voyage.Idle || admiral.SessionID != "aaaaaaaa-full" || !admiral.Since.IsZero() {
		t.Errorf("admiral: %+v", admiral)
	}
	if surveyor.Role != "surveyor" || surveyor.State != voyage.Working || surveyor.SessionID != "bbbbbbbb-full" || surveyor.Since.IsZero() || surveyor.Unread != 1 {
		t.Errorf("surveyor: %+v", surveyor)
	}
	// A script tells an admiral on a permission prompt from one that waits
	// between turns.
	for session, onPrompt := range map[string]bool{done: false, waiting: true} {
		fakeclaude.SetSessions(t, "aaaaaaaa "+session, "bbbbbbbb "+done)
		waits, err := armada(t, dir, "status", "--json")
		if err != nil || !strings.Contains(waits, `"state": "awaiting you"`) || strings.Contains(waits, `"onPrompt": true`) != onPrompt {
			t.Errorf("an admiral that is %s: %v, %s", session, err, waits)
		}
	}
	// The names a script reads.
	for _, key := range []string{"id", "name", "pr", "active", "agents", "role", "state", "sessionId", "since", "unread"} {
		if !strings.Contains(out, `"`+key+`": `) {
			t.Errorf("status --json has no %q: %s", key, out)
		}
	}
	if strings.Contains(out, "lost") {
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
	testkit.Write(t, file, `{"name": "a<b", "course": "duel", "agents": null}`)
	changed := time.Date(2026, 12, 15, 10, 42, 30, 0, time.Local)
	if err := os.Chtimes(file, changed, changed); err != nil {
		t.Fatal(err)
	}
	says(t, `[
  {
    "id": "261215-104230",
    "name": "a<b",
    "state": "open",
    "course": "duel",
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

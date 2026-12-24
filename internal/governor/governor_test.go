package governor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

func TestRecord(t *testing.T) {
	root := t.TempDir()
	// Without Armada's folder there is nowhere to record a governor.
	if err := (Governor{SessionID: "g-full"}).Save(root); err == nil {
		t.Error("saved without the .armada folder")
	}
	if err := os.MkdirAll(folder.Internal(root), 0o755); err != nil {
		t.Fatal(err)
	}

	// A repo whose governor never started has no record, and that reads
	// as a governor without a session.
	g, err := Load(root)
	if err != nil || g.SessionID != "" {
		t.Fatalf("no record: %+v, %v", g, err)
	}
	if err := Forget(root); err != nil {
		t.Errorf("forgetting what is not there: %v", err)
	}

	if err := (Governor{SessionID: "g-full"}).Save(root); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(File(root)); string(data) != "{\n  \"sessionId\": \"g-full\"\n}\n" {
		t.Errorf("governor.json: %q", data)
	}
	if err := (Governor{SessionID: "g-full", Guide: "a<b"}).Save(root); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(File(root)); string(data) != "{\n  \"sessionId\": \"g-full\",\n  \"guide\": \"a<b\"\n}\n" {
		t.Errorf("governor.json with a guide: %q", data)
	}
	// A build before encoding/json/v2 wrote "<" as an escape.
	testkit.Write(t, File(root), `{"sessionId": "g-full", "guide": "a\u003cb"}`)
	if g, err = Load(root); err != nil || g.Guide != "a<b" {
		t.Errorf("an older record: %+v, %v", g, err)
	}
	if g, err = Load(root); err != nil || g.SessionID != "g-full" {
		t.Fatalf("loaded: %+v, %v", g, err)
	}

	// Forgotten, the next governor is a new one.
	if err := Forget(root); err != nil {
		t.Fatal(err)
	}
	if g, err = Load(root); err != nil || g.SessionID != "" {
		t.Errorf("after forgetting: %+v, %v", g, err)
	}

	// A record that does not read is said, with its file.
	testkit.Write(t, File(root), "not json")
	if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "governor.json") {
		t.Errorf("a broken record: %v", err)
	}
	// So is one that is no file, and it is not removed as one.
	os.Remove(File(root))
	if err := os.MkdirAll(filepath.Join(File(root), "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil {
		t.Error("loaded a folder")
	}
	if err := Forget(root); err == nil {
		t.Error("forgot a folder with something in it")
	}
}

// The governor talks to the user, like an admiral: it works only while it takes
// a turn. Unlike an admiral it is idle between turns, and waits for the user
// only when Claude Code says that it asked something.
func TestView(t *testing.T) {
	g := Governor{SessionID: "g-full"}
	for want, sessions := range map[string]map[string]claude.Session{
		voyage.Stopped: {},
		voyage.Idle:    {"g-full": {Status: "idle", State: "done"}},
		voyage.Working: {"g-full": {Status: "busy", State: "working"}},
		voyage.Waiting: {"g-full": {Status: "idle", State: "blocked"}},
	} {
		if got := g.View(sessions, ""); got.State != want || got.Role != "governor" || got.SessionID != "g-full" {
			t.Errorf("got %+v, want %s", got, want)
		}
	}
	// Busy between turns, with a background command running, it is idle.
	between := map[string]claude.Session{"g-full": {Status: "busy", State: "working", Tempo: "idle"}}
	if got := g.View(between, "").State; got != voyage.Idle {
		t.Errorf("between turns: %s", got)
	}
	// After a question the tempo is blocked, and it waits for the user.
	asked := map[string]claude.Session{"g-full": {Status: "busy", State: "blocked", Tempo: "blocked"}}
	if got := g.View(asked, "").State; got != voyage.Waiting {
		t.Errorf("after a question, with a background command: %s", got)
	}
	// The question is the last turn's: in a new turn it works, and without a
	// process it is stopped.
	for want, session := range map[string]claude.Session{
		voyage.Working: {Status: "busy", State: "blocked", Tempo: "active"},
		voyage.Stopped: {State: "blocked"},
	} {
		if got := g.View(map[string]claude.Session{"g-full": session}, "").State; got != want {
			t.Errorf("listed as blocked, %+v: got %s, want %s", session, got, want)
		}
	}
	prompt := map[string]claude.Session{"g-full": {Status: "waiting", WaitingFor: "permission prompt"}}
	if got := g.View(prompt, "").State; got != voyage.Waiting {
		t.Errorf("on a permission prompt: %s", got)
	}
	if got := (Governor{}).View(between, "").State; got != voyage.NotStarted {
		t.Errorf("never started: %s", got)
	}
}

// A governor follows an old guide when its session read another one than
// the role's file has now. Where one of the two is not known, as with a
// session from before Armada noted it, nothing is said.
func TestOldGuide(t *testing.T) {
	for _, c := range []struct {
		g     Governor
		guide string
		want  bool
	}{
		{Governor{SessionID: "g-full", Guide: "aaa"}, "bbb", true},
		{Governor{SessionID: "g-full", Guide: "aaa"}, "aaa", false},
		{Governor{SessionID: "g-full"}, "bbb", false},
		{Governor{SessionID: "g-full", Guide: "aaa"}, "", false},
		{Governor{Guide: "aaa"}, "bbb", false},
	} {
		if got := c.g.OldGuide(c.guide); got != c.want {
			t.Errorf("%+v with the guide %q: %v", c.g, c.guide, got)
		}
		if got := c.g.View(nil, c.guide).OldGuide; got != c.want {
			t.Errorf("the view of %+v with the guide %q: %v", c.g, c.guide, got)
		}
	}
	// The record keeps the guide, and one without it is written as before.
	root := t.TempDir()
	if err := os.MkdirAll(folder.Internal(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (Governor{SessionID: "g-full", Guide: "aaa"}).Save(root); err != nil {
		t.Fatal(err)
	}
	if g, err := Load(root); err != nil || g.Guide != "aaa" {
		t.Errorf("loaded %+v, %v", g, err)
	}
	if err := (Governor{SessionID: "g-full"}).Save(root); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(File(root)); strings.Contains(string(data), "guide") {
		t.Errorf("a record without a guide: %s", data)
	}
}

func TestLock(t *testing.T) {
	// A repo without Armada's folder gets none from a lock.
	root := t.TempDir()
	if _, err := Lock(root); err == nil || testkit.Exists(filepath.Join(root, folder.Name)) {
		t.Errorf("a lock without the .armada folder: %v", err)
	}
	// A clone with the roles checked in has no internal/ yet.
	testkit.Write(t, filepath.Join(root, folder.Name, "roles", "governor.md"), "x")
	for range 2 {
		unlock, err := Lock(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := (Governor{SessionID: "g-full"}).Save(root); err != nil {
			t.Error(err)
		}
		unlock()
	}
}

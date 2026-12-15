package claude_test

import (
	"os"
	"testing"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fakeclaude"
)

func TestMain(m *testing.M) {
	fakeclaude.RunIfInvoked()
	os.Exit(m.Run())
}

func TestSessions(t *testing.T) {
	fakeclaude.Install(t, `[{"id":"8f8910ae","sessionId":"8f8910ae-96d9","status":"waiting","waitingFor":"permission prompt","state":"blocked"}]`)
	sessions, err := claude.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := sessions["8f8910ae-96d9"]
	if !ok || s.ID != "8f8910ae" || s.Status != "waiting" || s.State != "blocked" || s.WaitingFor != "permission prompt" {
		t.Fatalf("got %+v", sessions)
	}
}

func TestSessionsErrors(t *testing.T) {
	fakeclaude.Install(t, "")
	if _, err := claude.Sessions(); err == nil {
		t.Fatal("want an error when claude fails")
	}
	fakeclaude.Install(t, "not json")
	if _, err := claude.Sessions(); err == nil {
		t.Fatal("want an error for output that is not JSON")
	}
}

func TestAttach(t *testing.T) {
	cmd := claude.Attach("abc")
	if got := cmd.Args; len(got) != 3 || got[1] != "attach" || got[2] != "abc" {
		t.Fatalf("got %v", got)
	}
}

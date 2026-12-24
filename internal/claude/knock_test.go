package claude_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fakeclaude"
)

// A session that runs is handed a prompt in a terminal that hangs up once
// Claude Code says the prompt is sent.
func TestKnock(t *testing.T) {
	calls := fakeclaude.Install(t)
	dir := t.TempDir()
	start := time.Now()
	if err := claude.Knock(dir, "aaaaaaaa-1111", "You have a letter"); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "--resume aaaaaaaa-1111 You have a letter\n" {
		t.Errorf("calls: %s", got)
	}
	// The stand-in shows the session for a minute, unless it is hung up on.
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("it took %v", took)
	}

	// A prompt that Claude Code does not take is an error, in its words.
	t.Setenv(fakeclaude.KnockEnv, "refused")
	if err := claude.Knock(dir, "aaaaaaaa-1111", "x"); err == nil || !strings.Contains(err.Error(), "claude --resume aaaaaaaa: the prompt was not sent: No conversation found") {
		t.Errorf("refused: %v", err)
	}
	if err := claude.Knock(dir, "aaaaaaaa-1111", "x"); errors.Is(err, claude.ErrOtherBuild) {
		t.Errorf("refused for another reason: %v", err)
	}
	// A session that runs another build is told apart from that, and takes
	// the prompt once it is respawned.
	t.Setenv(fakeclaude.KnockEnv, "other build")
	if err := claude.Knock(dir, "aaaaaaaa-1111", "x"); !errors.Is(err, claude.ErrOtherBuild) || !strings.Contains(err.Error(), "`claude attach aaaaaaaa`") {
		t.Errorf("another build: %v", err)
	}
	calls()
	if err := claude.Respawn("aaaaaaaa"); err != nil || calls() != "respawn aaaaaaaa\n" {
		t.Errorf("respawn: %v", err)
	}
	if err := claude.Knock(dir, "aaaaaaaa-1111", "x"); err != nil {
		t.Errorf("respawned: %v", err)
	}
	// One it says nothing of, after a while, is an error too.
	t.Setenv(fakeclaude.KnockEnv, "silent")
	was := claude.KnockWait
	claude.KnockWait = 200 * time.Millisecond
	t.Cleanup(func() { claude.KnockWait = was })
	if err := claude.Knock(dir, "aaaaaaaa-1111", "x"); err == nil || !strings.Contains(err.Error(), "did not say that the prompt was sent") {
		t.Errorf("silent: %v", err)
	}
	// And a claude that cannot be run.
	t.Setenv("PATH", t.TempDir())
	if err := claude.Knock(dir, "aaaaaaaa-1111", "x"); err == nil {
		t.Error("knocked without a claude")
	}
}

// A session without a process is listed, and does not run.
func TestRuns(t *testing.T) {
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+fakeclaude.Done, "bbbbbbbb "+fakeclaude.Busy, "cccccccc "+fakeclaude.Waiting, "dddddddd "+fakeclaude.Ended)
	sessions, err := claude.Sessions()
	if err != nil || len(sessions) != 4 {
		t.Fatalf("got %+v, %v", sessions, err)
	}
	for id, want := range map[string][3]bool{
		"aaaaaaaa-full": {true, false, false},
		"bbbbbbbb-full": {true, true, false},
		"cccccccc-full": {true, false, true},
		"dddddddd-full": {false, false, false},
		"not listed":    {false, false, false},
	} {
		if s := sessions[id]; [3]bool{s.Runs(), s.Busy(), s.OnPrompt()} != want {
			t.Errorf("%s: %+v", id, s)
		}
	}
}

package claude_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fakeclaude"
)

func TestMain(m *testing.M) {
	fakeclaude.RunIfInvoked()
	os.Exit(m.Run())
}

func TestSessions(t *testing.T) {
	fakeclaude.Install(t)
	fakeclaude.SetAgents(t, `[{"id":"8f8910ae","sessionId":"8f8910ae-96d9","status":"waiting","waitingFor":"permission prompt","state":"blocked"}]`)
	sessions, err := claude.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := sessions["8f8910ae-96d9"]
	if !ok || s.ID != "8f8910ae" || s.Status != "waiting" || s.State != "blocked" || s.WaitingFor != "permission prompt" {
		t.Fatalf("got %+v", sessions)
	}
}

// A name cut in the middle of an emoji ends in half of one. The session is
// listed all the same, and so are the others.
func TestSessionsWithHalfAnEmoji(t *testing.T) {
	fakeclaude.Install(t)
	fakeclaude.SetAgents(t, `[{"id":"aaaaaaaa","sessionId":"a","name":"cut \ud83d","status":"idle"},{"id":"bbbbbbbb","sessionId":"b","status":"idle"}]`)
	sessions, err := claude.Sessions()
	if err != nil || len(sessions) != 2 {
		t.Errorf("got %+v, %v", sessions, err)
	}
}

// A busy session's tempo comes from Claude Code's own record of it. A
// record that is missing, or not as expected, leaves the tempo empty, and
// the session is then in a turn for as long as it is busy.
func TestTempo(t *testing.T) {
	fakeclaude.Install(t)
	fakeclaude.SetAgents(t, `[
		{"id":"aaaaaaaa","sessionId":"a","status":"busy","state":"working"},
		{"id":"bbbbbbbb","sessionId":"b","status":"busy","state":"working"},
		{"id":"cccccccc","sessionId":"c","status":"busy","state":"working"},
		{"id":"dddddddd","sessionId":"d","status":"busy","state":"working"},
		{"id":"eeeeeeee","sessionId":"e","status":"idle","state":"done"},
		{"id":"ffffffff","sessionId":"f","status":"busy","state":"blocked"},
		{"id":"gggggggg","sessionId":"g","status":"busy","state":"working"}
	]`)
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	record := func(id, content string) {
		t.Helper()
		job := filepath.Join(dir, "jobs", id)
		if err := os.MkdirAll(job, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(job, "state.json"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	record("aaaaaaaa", `{"state":"working","tempo":"active"}`)
	record("bbbbbbbb", `{"state":"working","tempo":"idle","inFlight":{"tasks":1},"detail":"cut \ud83d"}`)
	record("cccccccc", `not json`)
	record("eeeeeeee", `{"tempo":"idle"}`)
	record("ffffffff", `{"state":"blocked","tempo":"blocked","inFlight":{"tasks":1}}`)
	record("gggggggg", `{"tempo":"new"}`)
	sessions, err := claude.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]struct {
		tempo  string
		inTurn bool
	}{
		"a": {"active", true},
		"b": {"idle", false},    // between turns, with a background command, and half an emoji in the record
		"c": {"", true},         // a record that is not JSON
		"d": {"", true},         // no record
		"e": {"", false},        // not busy: the record is not read
		"f": {"blocked", false}, // between turns after a question, with a background command
		"g": {"new", false},     // only "active" is a turn
	} {
		if s := sessions[id]; s.Tempo != want.tempo || s.InTurn() != want.inTurn {
			t.Errorf("%s: got tempo %q and in turn %v, want %q and %v", id, s.Tempo, s.InTurn(), want.tempo, want.inTurn)
		}
	}

	// Without CLAUDE_CONFIG_DIR the record is under ~/.claude.
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HOME", home)
	dir = filepath.Join(home, ".claude")
	record("dddddddd", `{"tempo":"idle"}`)
	if sessions, err = claude.Sessions(); err != nil {
		t.Fatal(err)
	}
	if s := sessions["d"]; s.Tempo != "idle" || s.InTurn() {
		t.Errorf("under the home folder: got %+v", s)
	}

	// Without a home folder there is no record to read.
	t.Setenv("HOME", "")
	if sessions, err = claude.Sessions(); err != nil {
		t.Fatal(err)
	}
	if s := sessions["d"]; s.Tempo != "" || !s.InTurn() {
		t.Errorf("without a home folder: got %+v", s)
	}
}

func TestSessionsErrors(t *testing.T) {
	fakeclaude.Install(t)
	fakeclaude.SetAgents(t, "")
	if _, err := claude.Sessions(); err == nil {
		t.Fatal("want an error when claude fails")
	}
	fakeclaude.SetAgents(t, "not json")
	if _, err := claude.Sessions(); err == nil {
		t.Fatal("want an error for output that is not JSON")
	}
}

func TestAttach(t *testing.T) {
	// Claude Code's commands take the start of the session id.
	if got := claude.ShortID("8f8910ae-96d9-4c1e"); got != "8f8910ae" {
		t.Errorf("short id: %s", got)
	}
	cmd := claude.Attach("8f8910ae-96d9-4c1e")
	if got := cmd.Args; len(got) != 3 || got[1] != "attach" || got[2] != "8f8910ae" {
		t.Fatalf("got %v", got)
	}
	if got := claude.Attach("abc").Args[2]; got != "abc" {
		t.Errorf("a short session id: %s", got)
	}
}

// One session that runs and one that was stopped.
const listed = `[{"id":"aaaaaaaa","sessionId":"aaaaaaaa-1111","status":"idle","state":"done"},` +
	`{"id":"bbbbbbbb","sessionId":"bbbbbbbb-2222","status":null,"state":"stopped"}]`

func TestSessionsLeavesOutTheStopped(t *testing.T) {
	fakeclaude.Install(t)
	fakeclaude.SetAgents(t, listed)
	sessions, err := claude.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if _, runs := sessions["aaaaaaaa-1111"]; !runs || len(sessions) != 1 {
		t.Errorf("got %+v", sessions)
	}
}

func TestStart(t *testing.T) {
	dir := t.TempDir()
	calls := fakeclaude.Install(t)
	fakeclaude.SetAgents(t, listed)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")

	// The session id is that of the session claude answers with, and the
	// role's settings go along.
	id, err := claude.Start(dir, "one surveyor", claude.Options{Model: "opus", Tools: []string{"Read", "Grep"}}, "Your letter")
	if err != nil || id != "aaaaaaaa-1111" {
		t.Fatalf("start: %q, %v", id, err)
	}
	if got := calls(); got != "--bg -n one surveyor --model opus --tools Read,Grep -- Your letter\nagents --json --all\n" {
		t.Errorf("calls: %s", got)
	}
	// Without settings the session gets claude's own.
	if _, err := claude.Start(dir, "one", claude.Options{}, "Hello"); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "--bg -n one -- Hello\nagents --json --all\n" {
		t.Errorf("calls without settings: %s", got)
	}

	// One that edits in place gets Claude Code's setting for it.
	if _, err := claude.Start(dir, "one", claude.Options{InPlace: true}, "Hello"); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != `--bg -n one --settings {"worktree":{"bgIsolation":"none"}} -- Hello`+"\nagents --json --all\n" {
		t.Errorf("calls in place: %s", got)
	}

	// Each way a start goes wrong is an error, in claude's words where it
	// has some.
	for id, want := range map[string]string{
		"cccccccc": "claude started session cccccccc but does not list it",
		"bbbbbbbb": "claude started session bbbbbbbb but does not list it",
		"nothex":   "claude --bg: no session id in",
		"":         "Workspace not trusted.",
	} {
		t.Setenv(fakeclaude.IDEnv, id)
		if got, err := claude.Start(dir, "one", claude.Options{}, "Hello"); err == nil || got != "" || !strings.Contains(err.Error(), want) {
			t.Errorf("start answered with %q: %q, %v", id, got, err)
		}
	}
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	t.Setenv(fakeclaude.FailEnv, "agents")
	if _, err := claude.Start(dir, "one", claude.Options{}, "Hello"); err == nil || !strings.Contains(err.Error(), "claude agents") {
		t.Errorf("start with no list of sessions: %v", err)
	}
}

func TestContinueAndResume(t *testing.T) {
	dir := t.TempDir()
	calls := fakeclaude.Install(t)
	fakeclaude.SetAgents(t, listed)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")

	// A session that is listed is removed before it gets its new prompt,
	// or claude starts a copy.
	if err := claude.Continue(dir, "aaaaaaaa-1111", claude.Options{Tools: []string{"Read"}}, "Next letter"); err != nil {
		t.Fatal(err)
	}
	if got := calls(); !strings.HasPrefix(got, "agents --json --all\nrm aaaaaaaa\n") ||
		!strings.HasSuffix(got, "rm aaaaaaaa\n--bg --resume aaaaaaaa-1111 --tools Read -- Next letter\n") {
		t.Errorf("continue: %s", got)
	}

	// Without a prompt nothing follows the settings: the session comes
	// back and takes no turn. A stopped one is taken off the list first.
	if err := claude.Resume(dir, "bbbbbbbb-2222", claude.Options{Model: "haiku"}, ""); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "rm bbbbbbbb\n--bg --resume bbbbbbbb-2222 --model haiku\n" {
		t.Errorf("resume: %s", got)
	}

	// The leave to edit in place does not survive a resume, so it is given
	// again.
	if err := claude.Resume(dir, "bbbbbbbb-2222", claude.Options{InPlace: true}, ""); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "rm bbbbbbbb\n"+`--bg --resume bbbbbbbb-2222 --settings {"worktree":{"bgIsolation":"none"}}`+"\n" {
		t.Errorf("resume in place: %s", got)
	}

	// A listed session that cannot be removed is not continued. One that
	// is not listed has nothing to remove, and that is no obstacle.
	t.Setenv(fakeclaude.FailEnv, "rm")
	if err := claude.Continue(dir, "aaaaaaaa-1111", claude.Options{}, "Next letter"); err == nil || !strings.Contains(err.Error(), "claude rm aaaaaaaa") {
		t.Errorf("continue a session that cannot be removed: %v", err)
	}
	if got := calls(); strings.Contains(got, "--bg") {
		t.Errorf("continued all the same: %s", got)
	}
	if err := claude.Resume(dir, "cccccccc-3333", claude.Options{}, ""); err != nil {
		t.Errorf("resume a session that is not listed: %v", err)
	}
	t.Setenv(fakeclaude.FailEnv, "agents")
	if err := claude.Continue(dir, "aaaaaaaa-1111", claude.Options{}, "Next letter"); err == nil {
		t.Error("want an error from continue with no list of sessions")
	}
	t.Setenv(fakeclaude.FailEnv, "")
	t.Setenv(fakeclaude.IDEnv, "")
	if err := claude.Resume(dir, "aaaaaaaa-1111", claude.Options{}, ""); err == nil || !strings.Contains(err.Error(), "Workspace not trusted.") {
		t.Errorf("a resume that claude refuses: %v", err)
	}
}

func TestStopAndRemove(t *testing.T) {
	calls := fakeclaude.Install(t)
	if err := claude.Stop("aaaaaaaa"); err != nil {
		t.Errorf("stop: %v", err)
	}
	if err := claude.Remove("aaaaaaaa"); err != nil {
		t.Errorf("remove: %v", err)
	}
	if got := calls(); got != "stop aaaaaaaa\nrm aaaaaaaa\n" {
		t.Errorf("calls: %s", got)
	}
	// What claude says when it fails is in the error.
	t.Setenv(fakeclaude.FailEnv, "stop")
	if err := claude.Stop("aaaaaaaa"); err == nil || err.Error() != "claude stop aaaaaaaa: fake claude: stop failed" {
		t.Errorf("a stop that fails: %v", err)
	}
	t.Setenv(fakeclaude.FailEnv, "rm")
	if err := claude.Remove("aaaaaaaa"); err == nil || err.Error() != "claude rm aaaaaaaa: fake claude: rm failed" {
		t.Errorf("a remove that fails: %v", err)
	}
}

func TestLastWrite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	transcript := filepath.Join(dir, "projects", "-repo", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(transcript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(transcript, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(transcript, at, at); err != nil {
		t.Fatal(err)
	}
	if got, ok := claude.LastWrite("s1"); !ok || !got.Equal(at) {
		t.Errorf("a transcript: %v, %v", got, ok)
	}
	for _, id := range []string{"s2", "", "*", "../s1"} {
		if _, ok := claude.LastWrite(id); ok {
			t.Errorf("%q has no transcript", id)
		}
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HOME", "")
	if _, ok := claude.LastWrite("s1"); ok {
		t.Error("without Claude Code's folder")
	}
}

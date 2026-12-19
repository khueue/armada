package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTurnStart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	write := func(lines ...string) {
		t.Helper()
		path := filepath.Join(dir, "projects", "-repo", "s1.jsonl")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	turn := func(want string) {
		t.Helper()
		got, ok := TurnStart("s1")
		if want == "" {
			if ok {
				t.Errorf("a turn at %v", got)
			}
			return
		}
		if at, _ := time.Parse(time.RFC3339, want); !ok || !got.Equal(at) {
			t.Errorf("got %v, %v, want %s", got, ok, want)
		}
	}
	ended := func(want string) {
		t.Helper()
		got, ok := TurnEnd("s1")
		if want == "" {
			if ok {
				t.Errorf("a turn ended at %v", got)
			}
			return
		}
		if at, _ := time.Parse(time.RFC3339, want); !ok || !got.Equal(at) {
			t.Errorf("ended %v, %v, want %s", got, ok, want)
		}
	}
	// The last prompt, in blocks of text or as a string, starts the turn: not
	// a tool's result, nor an entry Claude Code adds of its own.
	write(
		`{"type":"user","timestamp":"2026-12-19T10:00:00Z","message":{"content":"first"}}`,
		`{"type":"user","timestamp":"2026-12-19T11:00:00Z","message":{"content":[{"type":"text","text":"go"}]}}`,
		`{"type":"assistant","timestamp":"2026-12-19T11:00:05Z","message":{"content":[{"type":"text","text":"ok"}]}}`,
		`{"type":"user","timestamp":"2026-12-19T11:00:09Z","message":{"content":[{"type":"tool_result","content":"x"}]}}`,
		`{"type":"user","isMeta":true,"timestamp":"2026-12-19T11:00:10Z","message":{"content":"caveat"}}`,
		`not json "user"`,
		`{"type":"user","timestamp":"2026-12-19T11:00:11Z","message":{"content":{"odd":1}}}`,
		`{"type":"user","timestamp":"2026-12-19T11:00:12Z","message":{"content":""}}`,
	)
	turn("2026-12-19T11:00:00Z")
	ended("")
	write(`{"type":"user","timestamp":"2026-12-19T09:00:00Z","message":{"content":"first"}}`)
	turn("2026-12-19T09:00:00Z")

	// A turn ends where Claude Code says so, and entries it writes after
	// that, as the file's time of change, say nothing. A session between
	// turns has no turn that started.
	write(
		`{"type":"user","timestamp":"2026-12-19T11:00:00Z","message":{"content":"go"}}`,
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-12-19T11:05:00Z"}`,
		`{"type":"pr-link","timestamp":"2026-12-19T11:06:00Z"}`,
		`{"type":"system","subtype":"other","timestamp":"2026-12-19T11:07:00Z"}`,
	)
	ended("2026-12-19T11:05:00Z")
	turn("")

	// Only the transcript's end is read: a prompt before it is not found,
	// and the line cut in the middle is passed over.
	turnLook = 60
	t.Cleanup(func() { turnLook = 8 << 20 })
	write(
		`{"type":"user","timestamp":"2026-12-19T10:00:00Z","message":{"content":"first"}}`,
		`{"type":"assistant","timestamp":"2026-12-19T11:00:05Z"}`,
	)
	turn("")

	ended("")

	// Without a transcript nothing is known.
	if _, ok := TurnStart("none"); ok {
		t.Error("a session without a transcript")
	}
	if _, ok := TurnEnd("none"); ok {
		t.Error("a session without a transcript has a turn that ended")
	}
}

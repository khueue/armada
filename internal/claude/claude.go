// Package claude holds the Claude Code commands Armada calls, and their
// output.
package claude

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/khueue/armada/internal/jsonfmt"
	"github.com/khueue/armada/internal/proc"
)

// Session is one entry of "claude agents --json".
type Session struct {
	ID         string `json:"id"`
	SessionID  string `json:"sessionId"`
	Status     string `json:"status"`
	State      string `json:"state"`
	WaitingFor string `json:"waitingFor"`

	// Tempo is not on the list: it is read from Claude Code's own record
	// of a busy session, and is "active" in a turn. Between turns it is
	// "idle", or "blocked" after a question. Empty when the record does not
	// say.
	Tempo string `json:"-"`
}

// InTurn says whether the session takes a turn now. Busy alone does not
// say: the list also calls a session busy between turns, while a
// background command of its runs. An admiral that waits for its agents
// with a background command is busy all along. Only "active" is a turn: the
// tempo has more than one value between turns. Without a tempo, busy is all
// there is to go by.
func (s Session) InTurn() bool {
	return s.Busy() && (s.Tempo == "active" || s.Tempo == "")
}

// Runs says whether the session has a process. Claude Code also lists
// sessions without one, as done and with no status: after a restart of the
// machine, or when it ended the process of one that was idle for long. To
// Armada such a session is gone, though it can be attached to.
func (s Session) Runs() bool {
	return s.Status != ""
}

// Busy says whether the session is at work: in a turn, or between turns
// with a background command of its running.
func (s Session) Busy() bool {
	return s.Status == "busy"
}

// OnPrompt says whether the session waits for the user in the middle of a
// turn, on a permission prompt or a question.
func (s Session) OnPrompt() bool {
	return s.Status == "waiting"
}

// Sessions lists Claude Code's sessions, keyed by session id. One that was
// stopped is still on Claude Code's list, and is left out here: to Armada
// it is gone, and comes back as any session that is gone does.
func Sessions() (map[string]Session, error) {
	out, err := run("agents", "--json", "--all")
	if err != nil {
		return nil, err
	}
	var list []Session
	if err := jsonfmt.UnmarshalLenient(out, &list); err != nil {
		return nil, fmt.Errorf("claude agents: %w", err)
	}
	sessions := make(map[string]Session, len(list))
	for _, s := range list {
		if s.State == "stopped" {
			continue
		}
		if s.Busy() {
			s.Tempo = tempo(s.ID)
		}
		sessions[s.SessionID] = s
	}
	return sessions, nil
}

// configDir is Claude Code's folder: CLAUDE_CONFIG_DIR, or .claude in the
// home folder. "" when neither is known.
func configDir() string {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude")
}

// transcript returns the path of the session's transcript: Claude Code
// keeps it in projects/<its folder>/<session id>.jsonl in its own folder.
// It is not made for others to read either, so "" when it is not found.
func transcript(sessionID string) string {
	dir := configDir()
	if dir == "" || sessionID == "" || strings.ContainsAny(sessionID, `/\*?[`) {
		return ""
	}
	paths, err := filepath.Glob(filepath.Join(dir, "projects", "*", sessionID+".jsonl"))
	if err != nil || len(paths) != 1 {
		return ""
	}
	return paths[0]
}

// turnLook is how much of a transcript's end TurnStart and TurnEnd read.
var turnLook int64 = 8 << 20

// entry is a line of a transcript, as far as Armada reads it.
type entry struct {
	Type      string    `json:"type"`
	Subtype   string    `json:"subtype"`
	IsMeta    bool      `json:"isMeta"`
	Timestamp time.Time `json:"timestamp"`
	Message   struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// turnEnded says whether the entry is the one Claude Code writes when a
// turn ends.
func (e entry) turnEnded() bool {
	return e.Type == "system" && e.Subtype == "turn_duration"
}

// started says whether the entry is a prompt, which starts a turn: an
// entry of the user's that holds text rather than a tool's result.
func (e entry) started() bool {
	return e.Type == "user" && !e.IsMeta && prompt(e.Message.Content)
}

// lastTurn finds the last prompt or end of a turn in the session's
// transcript, whichever is later. Only the transcript's last megabytes are
// read. ok is false when neither is found there, or the transcript is not.
func lastTurn(sessionID string) (last entry, ok bool) {
	file, err := os.Open(transcript(sessionID))
	if err != nil {
		return entry{}, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return entry{}, false
	}
	from := max(info.Size()-turnLook, 0)
	data := make([]byte, info.Size()-from)
	if _, err := file.ReadAt(data, from); err != nil {
		return entry{}, false
	}
	lines := strings.Split(string(data), "\n")
	if from > 0 {
		lines = lines[1:] // cut in the middle
	}
	for _, line := range slices.Backward(lines) {
		if !strings.Contains(line, `"user"`) && !strings.Contains(line, `"turn_duration"`) {
			continue
		}
		var e entry
		if jsonfmt.UnmarshalLenient([]byte(line), &e) != nil || e.Timestamp.IsZero() {
			continue
		}
		if e.turnEnded() || e.started() {
			return e, true
		}
	}
	return entry{}, false
}

// TurnStart returns when the session's turn started, for a session in one:
// the time of the last prompt in its transcript, when no end of a turn came
// after it. Claude Code keeps the transcript in projects/<its folder>/<session
// id>.jsonl in its own folder, and it is not made for others to read either:
// a transcript that is not found or not as expected gives false.
func TurnStart(sessionID string) (time.Time, bool) {
	last, ok := lastTurn(sessionID)
	if !ok || !last.started() {
		return time.Time{}, false
	}
	return last.Timestamp, true
}

// TurnEnd returns when the session's last turn ended, for a session between
// turns: the time of the entry Claude Code writes then, when no prompt came
// after it. The transcript's file keeps being written after a turn, so the
// time of its last change says nothing.
func TurnEnd(sessionID string) (time.Time, bool) {
	last, ok := lastTurn(sessionID)
	if !ok || !last.turnEnded() {
		return time.Time{}, false
	}
	return last.Timestamp, true
}

// prompt says whether a user's entry in a transcript is a prompt: text, as
// a string or in blocks, and no tool's result.
func prompt(content json.RawMessage) bool {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text != ""
	}
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(content, &blocks) != nil {
		return false
	}
	has := false
	for _, b := range blocks {
		switch b.Type {
		case "text":
			has = true
		case "tool_result":
			return false
		}
	}
	return has
}

// tempo reads a session's tempo from the record Claude Code keeps of it:
// jobs/<id>/state.json in Claude Code's folder. The record is not made
// for others to read, so one that is missing, or not as expected, gives
// "": the session is then taken at the list's word.
func tempo(id string) string {
	dir := configDir()
	if dir == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, "jobs", id, "state.json"))
	if err != nil {
		return ""
	}
	var record struct {
		Tempo string `json:"tempo"`
	}
	if jsonfmt.UnmarshalLenient(data, &record) != nil {
		return ""
	}
	return record.Tempo
}

// SessionEnv is the variable in which Claude Code names a session to the
// commands that session runs: it holds the session's id.
const SessionEnv = "CLAUDE_CODE_SESSION_ID"

// Attach returns the command that opens a session in the terminal.
func Attach(sessionID string) *exec.Cmd {
	return exec.Command("claude", "attach", ShortID(sessionID))
}

// Interactive returns a session that starts with the prompt and talks to the
// user in the terminal, with dir as its folder.
func Interactive(dir, prompt string) *exec.Cmd {
	cmd := exec.Command("claude", prompt)
	cmd.Dir = dir
	return cmd
}

// ShortID is the id Claude Code's commands take: the start of the session
// id.
func ShortID(sessionID string) string {
	return sessionID[:min(len(sessionID), 8)]
}

var shortID = regexp.MustCompile(`backgrounded · ([0-9a-f]{8})`)

// Options is what a session is started and resumed with.
type Options struct {
	Model string   // empty for Claude Code's default
	Tools []string // the built-in tools the session gets; empty for all

	// InPlace lets the session edit files in the folder it starts in.
	// Without it Claude Code refuses a background session's edits outside
	// a worktree.
	InPlace bool
}

// inPlace is the setting behind Options.InPlace.
const inPlace = `{"worktree":{"bgIsolation":"none"}}`

func (o Options) flags() []string {
	var args []string
	if o.Model != "" {
		args = append(args, "--model", o.Model)
	}
	if len(o.Tools) > 0 {
		args = append(args, "--tools", strings.Join(o.Tools, ","))
	}
	if o.InPlace {
		args = append(args, "--settings", inPlace)
	}
	return args
}

// Start starts a background session in dir and returns its session id.
func Start(dir, name string, o Options, prompt string) (string, error) {
	args := append([]string{"--bg", "-n", name}, o.flags()...)
	id, err := background(dir, append(args, "--", prompt))
	if err != nil {
		return "", err
	}
	sessions, err := Sessions()
	if err != nil {
		return "", err
	}
	for _, s := range sessions {
		if s.ID == id {
			return s.SessionID, nil
		}
	}
	return "", fmt.Errorf("claude started session %s but does not list it", id)
}

// Continue stops a session, in the middle of its work if need be, and gives
// it a new prompt in the same conversation. A session that is still listed
// has to be removed first, or Claude Code starts a copy. Knock reaches a
// session that runs without stopping it.
func Continue(dir, sessionID string, o Options, prompt string) error {
	sessions, err := Sessions()
	if err != nil {
		return err
	}
	if s, listed := sessions[sessionID]; listed {
		if err := Remove(s.ID); err != nil {
			return err
		}
		return resume(dir, sessionID, o, prompt)
	}
	return Resume(dir, sessionID, o, prompt)
}

// Resume starts a session that does not run again, from its transcript.
// With a prompt the session takes a turn; without one it comes back idle,
// with its conversation, and waits. A stopped session is taken off Claude
// Code's list first, or Claude Code starts a copy. The options are given
// again: a resumed session keeps its model, but not its limit on tools and
// not its leave to edit in place.
func Resume(dir, sessionID string, o Options, prompt string) error {
	_ = Remove(ShortID(sessionID)) // fails when it is not listed, which is fine
	return resume(dir, sessionID, o, prompt)
}

// resume is Resume for a session that is off Claude Code's list.
func resume(dir, sessionID string, o Options, prompt string) error {
	args := append([]string{"--bg", "--resume", sessionID}, o.flags()...)
	if prompt != "" {
		args = append(args, "--", prompt)
	}
	_, err := background(dir, args)
	return err
}

// Stop ends a session's work. Its conversation can be continued later. id
// is the short id.
func Stop(id string) error {
	_, err := run("stop", id)
	return err
}

// Respawn restarts a session on the build of Claude Code that is installed.
// It keeps its conversation, its model and its tools, and a terminal it is
// attached in stays open, but what was typed there and not sent is lost. Only
// call it for a session that is idle. id is the short id.
func Respawn(id string) error {
	_, err := run("respawn", id)
	return err
}

// Remove stops a session and takes it off Claude Code's list. Its
// transcript stays. id is the short id.
func Remove(id string) error {
	_, err := run("rm", id)
	return err
}

// run runs one of Claude Code's commands and returns what it prints.
func run(args ...string) ([]byte, error) {
	cmd := proc.Prepare(exec.Command("claude", args...))
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		said := strings.TrimSpace(stderr.String() + stdout.String())
		if said == "" {
			said = err.Error()
		}
		what := args[0]
		if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
			what += " " + args[1] // the session's id
		}
		return nil, fmt.Errorf("claude %s: %s", what, said)
	}
	return stdout.Bytes(), nil
}

func background(dir string, args []string) (string, error) {
	cmd := proc.Prepare(exec.Command("claude", args...))
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("claude %s: %s", strings.Join(args[:min(2, len(args))], " "), strings.TrimSpace(string(out)))
	}
	match := shortID.FindSubmatch(out)
	if match == nil {
		return "", fmt.Errorf("claude --bg: no session id in %q", strings.TrimSpace(string(out)))
	}
	return string(match[1]), nil
}

package claude_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/testkit"
)

// said is a line of a transcript, as Claude Code writes one for each part of
// a message.
func said(kind, text string) string {
	return fmt.Sprintf(`{"isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":%q,%q:%q}]}}`, kind, kind, text)
}

func TestAsks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	if claude.Asks("a") {
		t.Error("no transcripts at all")
	}
	testkit.Write(t, filepath.Join(dir, "projects", "-other", "b.jsonl"), said("text", "Whose?"))
	if claude.Asks("a") || claude.Asks("") {
		t.Error("no transcript of the session")
	}

	question, statement := said("text", "Which one?"), said("text", "Done.")
	const (
		call   = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"ls ?"}}]}}`
		result = `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":"\"assistant\" ok?"}]}}`
		user   = `{"type":"user","message":{"role":"user","content":"Is it \"assistant\"?"}}`
		after  = `{"type":"system","subtype":"turn_duration","durationMs":5}`
	)
	file := filepath.Join(dir, "projects", "-repo", "a.jsonl")
	for name, c := range map[string]struct {
		lines []string
		want  bool
	}{
		"a question":                    {[]string{user, statement, question, after}, true},
		"a question, then a statement":  {[]string{question, user, statement, after}, false},
		"a tool call after it":          {[]string{question, call, result}, true},
		"a tool call after a statement": {[]string{statement, call, result}, false},
		"thinking after it":             {[]string{statement, said("thinking", "Shall I?")}, false},
		"an empty text after it":        {[]string{question, said("text", "\n")}, true},
		"a subagent's question":         {[]string{statement, strings.Replace(question, "false", "true", 1)}, false},
		"an error shown as a message":   {[]string{question, `{"type":"assistant","isApiErrorMessage":true,"message":{"content":[{"type":"text","text":"API Error"}]}}`}, true},
		"half an emoji":                 {[]string{`{"type":"assistant","message":{"content":[{"type":"text","text":"cut \ud83d, or?"}]}}`}, true},
		"content that is no list":       {[]string{`{"type":"assistant","message":{"content":"Or?"}}`}, false},
		"not JSON":                      {[]string{`"assistant"?`}, false},
		"nothing":                       {nil, false},
	} {
		testkit.Write(t, file, strings.Join(c.lines, "\n")+"\n")
		if got := claude.Asks("a"); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}

	// The question mark may have white space and closing marks after it, and
	// must otherwise be the last of the message.
	for text, want := range map[string]bool{
		"Go?": true, "Go? \n": true, "**Go?**": true, "_Go?_": true, "`go?`": true, "(Or \"go?\")": true,
		"Go? I would.": false, "Go?\n\n- Yes\n- No": false, "?!": false, "Go": false,
	} {
		testkit.Write(t, file, said("text", text))
		if got := claude.Asks("a"); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}

	// Only the end of a long transcript is read, where the first line may be
	// cut. A question further back than that is not found.
	filler := strings.Repeat(after+"\n", 2000)
	testkit.Write(t, file, strings.Repeat(filler, 10)+question+"\n"+filler)
	if !claude.Asks("a") {
		t.Error("near the end of a long transcript")
	}
	testkit.Write(t, file, question+"\n"+strings.Repeat(filler, 10))
	if claude.Asks("a") {
		t.Error("far from the end of a long transcript")
	}

	// A folder in the file's place cannot be read.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0o755); err != nil {
		t.Fatal(err)
	}
	if claude.Asks("a") {
		t.Error("a folder")
	}

	// Without a home folder there is nothing to look in.
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HOME", "")
	if claude.Asks("b") {
		t.Error("without a home folder")
	}
}

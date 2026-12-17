package claude

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/jsonfmt"
)

// transcriptEnd is how much of a transcript is read, from its end: the tree
// is drawn often, and transcripts grow to many megabytes. What Claude Code
// writes after a session's last message is some kilobytes.
const transcriptEnd = 256 << 10

// Asks says whether the last message that the session wrote to the user ends
// with a question mark. The transcript is Claude Code's own and not made for
// others to read, so one that is missing, or not as expected, asks nothing.
func Asks(sessionID string) bool {
	text := strings.TrimRight(lastMessage(sessionID), " \t\r\n*_`\"'”’)]")
	return strings.HasSuffix(text, "?")
}

// lastMessage is the last text that the session itself wrote to the user, or
// "" when the end of its transcript holds none.
func lastMessage(sessionID string) string {
	lines := bytes.Split(transcriptTail(sessionID), []byte("\n"))
	for _, line := range slices.Backward(lines) {
		// Most lines are something else, and need no reading.
		if !bytes.Contains(line, []byte(`"assistant"`)) {
			continue
		}
		var entry struct {
			Type string `json:"type"`
			// Sidechain is set on what a subagent wrote. Claude Code keeps
			// that in files of its own.
			Sidechain bool `json:"isSidechain"`
			// APIError is set on an error that Claude Code shows as a message.
			APIError bool `json:"isApiErrorMessage"`
			Message  struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		}
		// The first line may be cut, as the file is read from its middle.
		if jsonfmt.UnmarshalLenient(line, &entry) != nil || entry.Type != "assistant" || entry.Sidechain || entry.APIError {
			continue
		}
		// A message is a line per part: its thinking, its text and each tool
		// call.
		for _, part := range slices.Backward(entry.Message.Content) {
			if part.Type == "text" && strings.TrimSpace(part.Text) != "" {
				return part.Text
			}
		}
	}
	return ""
}

// transcriptTail reads the end of the session's transcript:
// projects/<folder>/<session id>.jsonl in Claude Code's folder. The folder
// is named after the one the session was started in, in a way that Claude
// Code does not document, so the file is looked for in each of them.
func transcriptTail(sessionID string) []byte {
	dir := configDir()
	if dir == "" || sessionID == "" {
		return nil
	}
	projects := filepath.Join(dir, "projects")
	folders, err := os.ReadDir(projects)
	if err != nil {
		return nil
	}
	for _, folder := range folders {
		file, err := os.Open(filepath.Join(projects, folder.Name(), sessionID+".jsonl"))
		if err != nil {
			continue
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			return nil
		}
		from := max(0, info.Size()-transcriptEnd)
		tail, err := io.ReadAll(io.NewSectionReader(file, from, info.Size()-from))
		if err != nil {
			return nil
		}
		return tail
	}
	return nil
}

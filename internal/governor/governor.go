// Package governor holds the repo's governor: the one agent that is no
// part of a voyage. It stays in the main checkout, starts voyages on the
// user's word and answers questions about them. Armada keeps its session's
// id in .armada/governor.json.
package governor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
)

// Governor is the content of governor.json.
type Governor struct {
	SessionID string `json:"sessionId"`
}

// File is where the repo's governor is recorded.
func File(root string) string {
	return filepath.Join(root, voyage.Dir, "governor.json")
}

// Load reads the governor's record. A repo whose governor never started
// has none, and that is a governor without a session.
func Load(root string) (Governor, error) {
	var g Governor
	data, err := os.ReadFile(File(root))
	if os.IsNotExist(err) {
		return g, nil
	}
	if err != nil {
		return g, err
	}
	if err := json.Unmarshal(data, &g); err != nil {
		return Governor{}, fmt.Errorf("%s: %w", File(root), err)
	}
	return g, nil
}

// Save writes the record.
func (g Governor) Save(root string) error {
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(File(root), append(data, '\n'), 0o644)
}

// Forget removes the record, so that the next governor starts a session of
// its own, with nothing of the old conversation.
func Forget(root string) error {
	if err := os.Remove(File(root)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// View is the governor as the tree shows it.
func (g Governor) View(sessions map[string]claude.Session) voyage.AgentView {
	return voyage.Standing(role.Governor, g.SessionID, sessions)
}

// Package governor holds the repo's governor: the one agent that is no
// part of a voyage. It stays in the main checkout, starts voyages on the
// user's word and answers questions about them. Armada keeps its session's
// id in .armada/governor.json, with the guide that session has read.
package governor

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"

	"github.com/khueue/armada/internal/atomicfile"
	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/jsonfmt"
	"github.com/khueue/armada/internal/lock"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
)

// Governor is the content of governor.json.
type Governor struct {
	SessionID string `json:"sessionId"`
	// Guide is the mark of the guide the session last read: of what
	// "armada guide governor" printed then.
	Guide string `json:"guide,omitempty"`
}

// File is where the repo's governor is recorded.
func File(root string) string {
	return filepath.Join(root, folder.Name, "governor.json")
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

// Save writes the record, replacing it in one step: the screen may be
// reading it.
func (g Governor) Save(root string) error {
	data, err := jsonfmt.Marshal(g)
	if err != nil {
		return err
	}
	return atomicfile.Write(File(root), data)
}

// Lock keeps every other command from starting, bringing back or ending the
// governor's session until unlock is called.
func Lock(root string) (unlock func(), err error) {
	return lock.Take(filepath.Join(root, folder.Name, "locks", "governor"))
}

// Forget removes the record, so that the next governor starts a session of
// its own, with nothing of the old conversation.
func Forget(root string) error {
	if err := os.Remove(File(root)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// OldGuide says whether the session follows another guide than the role's
// file has now. guide is the mark of that one. When either is not known,
// nothing is said.
func (g Governor) OldGuide(guide string) bool {
	return g.SessionID != "" && g.Guide != "" && guide != "" && g.Guide != guide
}

// View is the governor as the tree shows it, with guide as OldGuide takes
// it. It has no agents to wait for, so between turns it is idle, unless Claude
// Code says that its last turn ended with a question.
func (g Governor) View(sessions map[string]claude.Session, guide string) voyage.AgentView {
	a := voyage.Standing(role.Governor, g.SessionID, sessions)
	if a.State == voyage.Idle && sessions[g.SessionID].State == "blocked" {
		a.State = voyage.Waiting
	}
	a.OldGuide = g.OldGuide(guide)
	return a
}

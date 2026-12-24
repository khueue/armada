// Package governor holds the repo's governor: the one agent that is no
// part of a voyage. It stays in the main checkout, and on the user's word
// starts, pauses, archives, resumes and forgets voyages, makes small changes
// itself and answers questions. Armada keeps its session's id in
// .armada/internal/governor.json, with the guide that session has read.
package governor

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"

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
	return filepath.Join(folder.Internal(root), "governor.json")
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
	return jsonfmt.Write(File(root), g)
}

// Lock keeps every other command from starting, bringing back, telling or
// ending the governor's session until unlock is called. A clone of a repo that
// has its roles checked in has .armada/ without internal/, so that is made
// first, and only that: a repo without .armada/ gets none from a lock.
func Lock(root string) (unlock func(), err error) {
	if err := os.Mkdir(folder.Internal(root), 0o755); err != nil && !os.IsExist(err) {
		return nil, err
	}
	return lock.Take(filepath.Join(folder.Internal(root), "locks", "governor"))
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

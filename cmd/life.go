package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/gh"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
)

// nameFree says what is wrong with a new name for a voyage, if anything.
// No name is fine.
func nameFree(root, name string) error {
	voyages, err := voyage.Load(root)
	if err != nil || name == "" {
		return err
	}
	if err := voyage.CheckName(name); err != nil {
		return err
	}
	i := slices.IndexFunc(voyages, func(v voyage.Voyage) bool { return v.Name == name || v.ID == name })
	switch {
	case i < 0:
		return nil
	case voyages[i].Forgotten:
		return fmt.Errorf("voyage %q exists already, forgotten: `armada forget --undo %s` brings it back, and `armada rm %s` deletes it", name, voyages[i].Name, voyages[i].Name)
	}
	return fmt.Errorf("voyage %q exists already", name)
}

// createVoyage makes a voyage: its worktree, its folder and its admiral.
// message, if any, follows the admiral's instruction to read the guide.
func createVoyage(root, name, base, branch, message string) (voyage.Voyage, error) {
	if err := nameFree(root, name); err != nil {
		return voyage.Voyage{}, err
	}
	if base == "" {
		base = git.DefaultBase(root)
	}
	id := voyage.NewID(root, time.Now())
	m := voyage.Voyage{
		ID:       id,
		Name:     name,
		Branch:   branch,
		Base:     base,
		Worktree: voyage.WorktreeOf(id),
		Agents:   map[string]voyage.Agent{},
		Tasks:    []voyage.Task{},
		Folder:   voyage.FolderOf(root, id),
	}
	// A voyage without a name goes by its id until the admiral names it.
	if name == "" {
		m.Name = id
	}
	if m.Branch == "" {
		m.Branch = name
	}
	if m.Branch == "" {
		m.Branch = voyage.PlaceholderBranch(id)
	}

	admiral, err := role.Find(root, role.Admiral)
	if err != nil {
		return m, err
	}
	if err := git.Fetch(root, m.Base); err != nil {
		return m, err
	}
	worktree := filepath.Join(root, m.Worktree)
	if err := git.AddWorktree(root, worktree, m.Branch, m.Base); err != nil {
		return m, err
	}
	if err := m.Save(); err != nil {
		return m, err
	}

	prompt := "You are the admiral of the Armada voyage \"" + m.Name + "\". Its folder is " + m.Folder +
		". Run `armada guide` and follow it."
	if m.Unnamed() {
		prompt = "You are the admiral of an Armada voyage that has no name yet. Its folder is " + m.Folder +
			". Run `armada guide` and follow it."
	}
	if message != "" {
		prompt += "\n\n" + message
	}
	sessionID, err := claude.Start(worktree, m.Name, options(admiral), prompt)
	if err != nil {
		return m, fmt.Errorf("the voyage is created, but its admiral did not start: %w", err)
	}
	m.Agents["admiral"] = voyage.Agent{SessionID: sessionID}
	return m, m.Save()
}

// closeVoyage ends a voyage: it stops and removes the fleet's sessions,
// closes its panes, and removes the worktree when nothing in it can be
// lost. It returns what it did with the worktree, in a sentence.
func closeVoyage(root, name string) (string, error) {
	m, err := voyage.Find(root, name)
	if err != nil {
		return "", err
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return "", err
	}
	// The admiral goes last, after everything is recorded: when the admiral runs
	// this itself, removing its session ends this command too.
	for _, role := range m.Roles()[1:] {
		if err := removeSession(sessions, m.Agents[role].SessionID); err != nil {
			return "", err
		}
	}
	if _, err := exec.LookPath("rex"); err == nil {
		if err := closeVoyagePanes(name); err != nil && rex.Self() != "" {
			return "", err
		}
	}

	said := "worktree removed"
	if reason := keepWorktree(root, &m); reason != "" {
		said = "worktree kept: " + reason
	} else if err := git.RemoveWorktree(root, filepath.Join(root, m.Worktree)); err != nil {
		said = "worktree kept: " + err.Error()
	}
	m.Closed = true
	if err := m.Save(); err != nil {
		return "", err
	}
	if err := removeSession(sessions, m.Agents["admiral"].SessionID); err != nil {
		return "", err
	}
	return said, nil
}

// removeSession takes a session off Claude Code's list, given the sessions
// that run. One that was stopped is still on that list, though not among
// those that run, and one that is gone is not: there is no telling them
// apart, and nothing runs in either, so for them a failure is none.
func removeSession(sessions map[string]claude.Session, sessionID string) error {
	if session, listed := sessions[sessionID]; listed {
		return claude.Remove(session.ID)
	}
	if sessionID != "" {
		_ = claude.Remove(claude.ShortID(sessionID))
	}
	return nil
}

// keepWorktree says why the voyage's worktree must stay, or "" when it can
// go: its PR is merged or closed, it is clean, and nothing is unpushed. It
// records the PR's number in the voyage.
func keepWorktree(root string, m *voyage.Voyage) string {
	worktree := filepath.Join(root, m.Worktree)
	if _, err := os.Stat(worktree); err != nil {
		return "it is gone already"
	}
	pr, has, err := gh.ForBranch(root, m.Branch)
	switch {
	case err != nil:
		return "could not look up the PR (" + err.Error() + ")"
	case !has:
		return "the branch has no PR"
	}
	m.PR = pr.Number
	if pr.State == "OPEN" {
		return fmt.Sprintf("PR #%d is open", pr.Number)
	}
	if dirty, err := git.Dirty(worktree); err != nil || dirty {
		return "it has changes that are not committed"
	}
	if n, err := git.Unpushed(root, m.Branch); err != nil || n > 0 {
		return "the branch has commits that are not pushed"
	}
	return ""
}

// resumeVoyage brings a voyage back: the admiral, and every agent whose task
// has no report, are restarted from their transcripts when Claude Code no
// longer lists them. They are told nothing: each comes back idle, with its
// conversation, and waits for the user or the admiral. The others come back
// with their next task. It returns the roles it restarted.
func resumeVoyage(root, name string) ([]string, error) {
	m, err := voyage.Find(root, name)
	if err != nil {
		return nil, err
	}
	worktree := filepath.Join(root, m.Worktree)
	if _, err := os.Stat(worktree); err != nil {
		return nil, fmt.Errorf("voyage %s has no worktree any more", name)
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return nil, err
	}
	var restarted []string
	var errs []error
	for _, name := range m.Roles() {
		sessionID := m.Agents[name].SessionID
		if _, listed := sessions[sessionID]; listed || sessionID == "" {
			continue
		}
		if task, has := m.LastTask(name); name != "admiral" && (!has || task.Status != voyage.TaskWorking) {
			continue
		}
		r, err := role.Find(root, name)
		if err == nil {
			err = claude.Resume(worktree, sessionID, options(r), "")
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		restarted = append(restarted, name)
	}
	// An open voyage is in the tree, whether it was forgotten or not.
	if m.Closed || m.Forgotten {
		m.Closed, m.Forgotten = false, false
		errs = append(errs, m.Save())
	}
	return restarted, errors.Join(errs...)
}

// options are the settings a role's sessions start with.
func options(r role.Role) claude.Options {
	return claude.Options{Model: r.Model, Tools: r.Tools}
}

package cmd

import (
	"fmt"
	"os"

	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/voyage"
)

// currentVoyage returns the main checkout and the voyage whose worktree
// Armada is started in.
func currentVoyage() (string, voyage.Voyage, error) {
	root, err := repoRoot()
	if err != nil {
		return "", voyage.Voyage{}, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", voyage.Voyage{}, err
	}
	worktree, err := git.Toplevel(dir)
	if err != nil {
		return "", voyage.Voyage{}, err
	}
	m, err := voyage.ForWorktree(root, worktree)
	if m.Agents == nil {
		m.Agents = map[string]voyage.Agent{}
	}
	return root, m, err
}

// closedVoyage finds a voyage for what only a closed one allows.
func closedVoyage(root, name string) (voyage.Voyage, error) {
	m, err := voyage.Find(root, name)
	if err == nil && !m.Closed {
		err = fmt.Errorf("voyage %s is open: close it first", name)
	}
	return m, err
}

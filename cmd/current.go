package cmd

import (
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
	v, err := voyage.ForWorktree(root, worktree)
	return root, v, err
}

// stepVoyage finds a voyage for a step of its life, and refuses one that is
// not ready for the step.
func stepVoyage(root, name, step string) (voyage.Voyage, error) {
	v, err := voyage.Find(root, name)
	if err == nil {
		err = voyage.CheckStep(v.Name, v.State, step)
	}
	return v, err
}

// holdStep is stepVoyage for taking the step: no other command takes one with
// the voyage until release is called.
func holdStep(root, name, step string) (v voyage.Voyage, release func(), err error) {
	v, release, err = voyage.Hold(root, name)
	if err != nil {
		return v, nil, err
	}
	if err := voyage.CheckStep(v.Name, v.State, step); err != nil {
		release()
		return v, nil, err
	}
	return v, release, nil
}

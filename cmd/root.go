// Package cmd holds Armada's commands.
package cmd

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/ui"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "armada",
	Short: "armada - a small fleet of Claude Code agents per change to a repo",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		if _, err := voyage.Load(root); err != nil {
			return err
		}
		load := func() ([]voyage.View, error) { return views(root) }
		inRex := rex.Self() != ""
		err = ui.Run(filepath.Base(root), load, screenActions(root, inRex))
		if !inRex {
			return err
		}
		// The panes beside the tree belong to it, and go when it does.
		return errors.Join(err, closePanes(root))
	},
}

// screenActions is what the screen's keys do to the repo's voyages. In Rex
// Enter shows a voyage in panes, and a new or resumed voyage is shown at
// once; elsewhere the screen attaches the terminal itself.
func screenActions(root string, inRex bool) ui.Actions {
	act := ui.Actions{
		New: func(name string) (string, string, error) {
			m, err := createVoyage(root, name, "", "", "")
			if err == nil && inRex {
				err = openVoyage(root, m.Name, "admiral")
			}
			return m.Name, "Voyage " + m.Name + " started on branch " + m.Branch, err
		},
		Close: func(name string) (string, error) {
			said, err := closeVoyage(root, name)
			return "Voyage " + name + " closed, " + said, err
		},
		Resume: func(name string) (string, error) {
			restarted, err := resumeVoyage(root, name)
			if err == nil && inRex {
				err = openVoyage(root, name, "admiral")
			}
			return "Voyage " + name + ": " + resumed(restarted), err
		},
		Ask: func(name string) (string, error) { return removeQuestion(root, name) },
		Remove: func(name string) (string, error) {
			return "Voyage " + name + " removed", removeVoyage(root, name)
		},
	}
	if inRex {
		act.Open = func(name, role string) error { return openVoyage(root, name, role) }
	}
	return act
}

// Execute runs the root command.
func Execute() error {
	rootCmd.SilenceErrors = true
	rootCmd.SilenceUsage = true
	return rootCmd.Execute()
}

// repoRoot returns the main checkout of the repo Armada is started in.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return git.MainCheckout(dir)
}

// views loads the repo's voyages and combines them with Claude Code's
// sessions.
func views(root string) ([]voyage.View, error) {
	voyages, err := voyage.Load(root)
	if err != nil {
		return nil, err
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return nil, err
	}
	return viewsOf(voyages, sessions, role.Stages(root)), nil
}

// viewsOf combines voyages, which are sorted by name, with Claude Code's
// sessions and the stages the roles' files name.
func viewsOf(voyages []voyage.Voyage, sessions map[string]claude.Session, stages map[string]string) []voyage.View {
	views := make([]voyage.View, 0, len(voyages))
	for _, m := range voyages {
		views = append(views, m.View(sessions, stages))
	}
	return views
}

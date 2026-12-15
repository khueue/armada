// Package cmd holds Armada's commands.
package cmd

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/rex"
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
		act := ui.Actions{
			New: func(name string) (string, string, error) {
				m, err := createVoyage(root, name, "", "", "")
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
		if !inRex {
			return ui.Run(filepath.Base(root), load, act)
		}
		// The panes beside the tree belong to it, and go when it does.
		act.Open = func(name, role string) error { return openVoyage(root, name, role) }
		err = ui.Run(filepath.Base(root), load, act)
		return errors.Join(err, closePanes(root))
	},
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
	return viewsOf(voyages, sessions), nil
}

// viewsOf combines voyages, which are sorted by name, with Claude Code's
// sessions.
func viewsOf(voyages []voyage.Voyage, sessions map[string]claude.Session) []voyage.View {
	views := make([]voyage.View, 0, len(voyages))
	for _, m := range voyages {
		views = append(views, m.View(sessions))
	}
	return views
}

// Package cmd holds Armada's commands.
package cmd

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/gh"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/jsonfmt"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/ui"
	"github.com/khueue/armada/internal/update"
	"github.com/khueue/armada/internal/version"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "armada",
	Short: "armada - a few Claude Code agents per change to a repo",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, first, err := updatedRoot()
		if err != nil {
			return err
		}
		inRex := rex.Self() != ""
		act := screenActions(root, inRex)
		act.News = after(first, act.News)
		err = ui.Run(root, version.Short(), switches(root), screenLoader(root, inRex, replaced()), act)
		// A repo the user left at the welcome has no panes to close.
		if !inRex || !hasFleet(root) {
			return err
		}
		// The panes beside the tree belong to it, and go when it does.
		return errors.Join(err, closePanes(root))
	},
}

// switchesFile is where the screen keeps what the user has turned on in it.
func switchesFile(root string) string {
	return filepath.Join(folder.Internal(root), "screen.json")
}

// switches returns the screen's switches as the last one left them. They are
// all off when there is no telling: that is worth no error.
func switches(root string) fleet.Switches {
	var s fleet.Switches
	data, err := os.ReadFile(switchesFile(root))
	if err != nil || json.Unmarshal(data, &s) != nil {
		return fleet.Switches{}
	}
	return s
}

// screenLoader is what the screen shows: a welcome in a repo without a
// fleet, and otherwise the fleet, with a word on whether the build that
// draws it is still the one installed and, in Rex, on what is shown beside it.
func screenLoader(root string, inRex bool, stale func() bool) fleet.Loader {
	return func() (fleet.Fleet, error) {
		if !hasFleet(root) {
			return fleet.Fleet{Fresh: true, Welcome: welcome()}, nil
		}
		f, err := loadFleet(root)
		f.Stale = stale()
		if err == nil && inRex {
			f.Beside = besideTree(root, f.Voyages)
		}
		return f, err
	}
}

// replaced returns a check of whether the file this build runs from has
// changed since: a new build was installed over it, and the screen still
// runs the old one, while the agents it starts run the new.
func replaced() func() bool {
	path, err := os.Executable()
	if err != nil {
		return func() bool { return false }
	}
	return changed(path)
}

// changed returns a check of whether the file has changed since now. A file
// that cannot be read, as in the middle of an install, has not.
func changed(path string) func() bool {
	was, err := os.Stat(path)
	if err != nil {
		return func() bool { return false }
	}
	return func() bool {
		now, err := os.Stat(path)
		return err == nil && (!now.ModTime().Equal(was.ModTime()) || now.Size() != was.Size())
	}
}

// screenActions is what the screen's keys do to the repo's voyages and its
// governor. In Rex Enter shows a voyage, or the governor, in panes, and a
// new or resumed voyage is shown at once; elsewhere the screen attaches the
// terminal itself.
func screenActions(root string, inRex bool) fleet.Actions {
	act := fleet.Actions{
		New: func() (string, string, error) {
			v, err := createVoyage(root, "", "", "", "")
			if err == nil && inRex {
				err = openVoyage(root, v.Name, role.Admiral)
			}
			return v.Name, "Voyage " + v.Name + " started on branch " + v.Branch, err
		},
		Pause: func(name string) (string, error) {
			return pauseVoyage(root, name, false)
		},
		Resume: func(name string) (string, error) {
			said, err := resumeVoyage(root, name)
			if err == nil && inRex {
				err = openVoyage(root, name, role.Admiral)
			}
			return said, err
		},
		AskArchive: func(name string) (string, error) { return archiveQuestion(root, name) },
		Archive:    func(name string) (string, error) { return archiveVoyage(root, name) },
		AskDelete:  func(name string) (string, error) { return deleteQuestion(root, name) },
		Delete:     func(name string) (string, error) { return deleteVoyage(root, name) },
		Governor: func() (string, error) {
			sessionID, _, err := ensureGovernor(root)
			if err == nil && inRex {
				err = showGovernor(root, sessionID)
			}
			return sessionID, err
		},
		Forget:        func(name string) (string, error) { return forgetVoyage(root, name) },
		PauseGovernor: func() (string, error) { return pauseGovernor(root) },
		EndGovernor:   func() (string, error) { return endGovernor(root) },
		SetUp: func() (string, error) {
			_, err := update.Run(root, version.String(), true)
			return "The fleet is ready in " + folder.Name + "/. n starts a voyage, g opens the governor, who starts them on your word, and s changes the roles and settings with Claude.", err
		},
		News: func() (string, error) { return news(root) },
		Settings: func() (fleet.Session, error) {
			session, err := settingsSession(root)
			if err == nil && inRex {
				// It runs in the tree's pane, which is narrow beside others.
				err = closePanes(root)
			}
			return session, err
		},
		Read: func() error { return update.Read(root) },
		Keep: func(s fleet.Switches) error { return jsonfmt.Write(switchesFile(root), s) },
		// What verbose mode shows about the voyages and the agents.
		Work:      git.WorkIn,
		PR:        func(number int) (gh.Status, error) { return gh.StatusOf(root, number) },
		TurnEnd:   claude.TurnEnd,
		TurnStart: claude.TurnStart,
	}
	if inRex {
		act.Open = func(name, role string) error {
			_, err := showVoyage(root, name, role)
			return err
		}
	}
	return act
}

// Execute runs the root command.
func Execute() error {
	rootCmd.SilenceErrors = true
	rootCmd.SilenceUsage = true
	return rootCmd.Execute()
}

// repoRoot returns the main checkout of the repo Armada is started in. A
// folder there that has another layout than this build's is refused.
func repoRoot() (string, error) {
	root, err := mainCheckout()
	if err != nil {
		return "", err
	}
	return root, update.Check(root)
}

// updatedRoot is repoRoot for the screen: it updates the folder first, and
// returns the news of that, for the screen to show. An update that failed is part
// of that news where the folder can be used all the same. Where it cannot, as
// after a move to a new layout that failed, there is no tree to show.
func updatedRoot() (root string, first func() (string, error), err error) {
	root, err = mainCheckout()
	if err != nil {
		return "", nil, err
	}
	told, failed := news(root)
	if err := update.Check(root); err != nil {
		if failed != nil {
			err = failed
		}
		return "", nil, err
	}
	return root, func() (string, error) { return told, failed }, nil
}

// after returns a function that is first the first time it is called, and then
// the other one.
func after(first, then func() (string, error)) func() (string, error) {
	return func() (string, error) {
		now := first
		first = then
		return now()
	}
}

func mainCheckout() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return git.MainCheckout(dir)
}

// loadFleet loads the repo's governor and voyages, and combines them with
// Claude Code's sessions.
func loadFleet(root string) (fleet.Fleet, error) {
	voyages, err := voyage.Load(root)
	if err != nil {
		return fleet.Fleet{}, err
	}
	g, err := governor.Load(root)
	if err != nil {
		return fleet.Fleet{}, err
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return fleet.Fleet{}, err
	}
	view := g.View(sessions, governorGuide(root))
	// The governor's letters are in the voyages they are about, also in one
	// that the tree does not show.
	for _, v := range voyages {
		view.Unread += len(v.Unread(role.Governor))
	}
	return fleet.Fleet{Governor: &view, Voyages: viewsOf(root, voyages, sessions)}, nil
}

// viewsOf combines voyages, which are sorted by name, with Claude Code's
// sessions. A forgotten voyage is not shown. An archived voyage has no
// worktree.
func viewsOf(root string, voyages []voyage.Voyage, sessions map[string]claude.Session) []voyage.View {
	views := make([]voyage.View, 0, len(voyages))
	for _, v := range voyages {
		if v.Forgotten {
			continue
		}
		view := v.View(sessions)
		if v.State != voyage.Archived {
			view.Worktree = v.WorktreePath(root)
		}
		views = append(views, view)
	}
	return views
}

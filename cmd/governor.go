package cmd

import (
	"fmt"
	"os/exec"
	"path/filepath"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

// governorRole is the governor's role, for the files where "role" is a
// variable.
const governorRole = role.Governor

var governorEnd bool

var governorCmd = &cobra.Command{
	Use:   "governor",
	Short: "Open the governor, who starts voyages on your word, starting it when it does not run",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if governorEnd {
			said, err := endGovernor(root)
			if err != nil {
				return err
			}
			fmt.Fprintln(out, said)
			return nil
		}
		sessionID, said, err := ensureGovernor(root)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "The governor %s: claude attach %s\n", said, claude.ShortID(sessionID))
		fmt.Fprint(out, oldGuideNote(root))
		if rex.Self() != "" {
			return showGovernor(root, sessionID)
		}
		return nil
	},
}

// oldGuideNote is the line that says what to do about a governor whose
// guide has changed since its session read it, and nothing otherwise.
func oldGuideNote(root string) string {
	g, err := governor.Load(root)
	if err != nil || !g.OldGuide(governorGuide(root)) {
		return ""
	}
	return "The governor's guide has changed since it read it: tell it to run `armada guide " + role.Governor + "` again.\n"
}

// governorPane is the label of the governor's pane. Where a voyage's pane
// names its voyage, the governor's names the repo.
func governorPane(root string) string {
	return paneLabel(filepath.Base(root), governorRole)
}

// ensureGovernor makes sure the governor's session runs, and returns its
// id and what it did, in a word or two. It starts the first session, and
// brings back from its transcript one that Claude Code no longer lists:
// that one comes back idle, with its conversation.
func ensureGovernor(root string) (sessionID, said string, err error) {
	if _, err := voyage.Load(root); err != nil {
		return "", "", err
	}
	settings, err := role.Find(root, role.Governor)
	if err != nil {
		return "", "", err
	}
	g, err := governor.Load(root)
	if err != nil {
		return "", "", err
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return "", "", err
	}
	if g.SessionID == "" {
		prompt := "You are the governor of the Armada fleet of the repo in " + root +
			". Run `armada guide " + role.Governor + "` and follow it."
		g.SessionID, err = claude.Start(root, filepath.Base(root)+" "+role.Governor, options(settings), prompt)
		if err != nil {
			return "", "", fmt.Errorf("the governor did not start: %w", err)
		}
		// It reads its guide as its first step, and that is the guide of
		// this moment. "armada guide" notes a later reading.
		g.Guide = governorGuide(root)
		return g.SessionID, "is started", g.Save(root)
	}
	if _, listed := sessions[g.SessionID]; !listed {
		if err := claude.Resume(root, g.SessionID, options(settings), ""); err != nil {
			return "", "", fmt.Errorf("the governor did not come back, and `armada governor --end` lets a new one start: %w", err)
		}
		return g.SessionID, "is back", nil
	}
	return g.SessionID, "runs", nil
}

// showGovernor shows the governor to the right of the pane Armada runs in,
// in place of any voyage there, and focuses it.
func showGovernor(root, sessionID string) error {
	voyages, err := voyage.Load(root)
	if err != nil {
		return err
	}
	tabs, err := rex.Tabs()
	if err != nil {
		return err
	}
	for _, tab := range tabs {
		if !tab.Has(rex.Self()) {
			continue
		}
		pane := ""
		var others []string
		for _, p := range tab.Panes {
			if p.Label == governorPane(root) {
				pane = p.ID
			} else if _, _, ok := paneOf(p.Label, voyages); ok {
				others = append(others, p.ID)
			}
		}
		if err := rex.Close(others...); err != nil {
			return err
		}
		if pane == "" {
			pane, err = rex.Split(rex.Self(), "right", treeShare, governorPane(root), root, "claude", "attach", claude.ShortID(sessionID))
			if err != nil {
				return err
			}
		}
		return rex.Focus(pane)
	}
	return fmt.Errorf("no tab holds the pane Armada runs in")
}

// endGovernor ends the governor's session and forgets it, and closes its
// panes: the next governor starts anew, with nothing of the old
// conversation. It returns what it did, in a sentence.
func endGovernor(root string) (string, error) {
	g, err := governor.Load(root)
	if err != nil {
		return "", err
	}
	if g.SessionID == "" {
		return "The governor has no session to end.", nil
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return "", err
	}
	if session, listed := sessions[g.SessionID]; listed {
		if err := claude.Remove(session.ID); err != nil {
			return "", err
		}
	} else {
		// One that was stopped is still on Claude Code's list, and one that
		// is gone is not: either way nothing is left running.
		_ = claude.Remove(claude.ShortID(g.SessionID))
	}
	if _, err := exec.LookPath("rex"); err == nil {
		if err := closeGovernorPanes(root); err != nil && rex.Self() != "" {
			return "", err
		}
	}
	return "The governor's session is ended: the next one starts anew.", governor.Forget(root)
}

// closeGovernorPanes closes the governor's panes, in whatever tab they are.
func closeGovernorPanes(root string) error {
	tabs, err := rex.Tabs()
	if err != nil {
		return err
	}
	var mine []string
	for _, tab := range tabs {
		for _, p := range tab.Panes {
			if p.Label == governorPane(root) {
				mine = append(mine, p.ID)
			}
		}
	}
	return rex.Close(mine...)
}

func init() {
	governorCmd.Flags().BoolVar(&governorEnd, "end", false, "end the governor's session, so that the next one starts anew")
	rootCmd.AddCommand(governorCmd)
}

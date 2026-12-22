package cmd

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var governorPause, governorEnd bool

var governorCmd = &cobra.Command{
	Use:   "governor",
	Short: "Open the governor, who starts, pauses, archives, resumes and forgets voyages, makes the quick ones itself and answers questions",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if governorPause || governorEnd {
			step := pauseGovernor
			if governorEnd {
				step = endGovernor
			}
			said, err := step(root)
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

// ensureGovernor makes sure the governor's session runs, and returns its
// id and what it did, in a word or two. It starts the first session, and
// brings back from its transcript one that no longer runs: that one comes
// back idle, with its conversation. Another command that does the same is
// waited for, so that there is one session.
func ensureGovernor(root string) (sessionID, said string, err error) {
	if err := voyage.NeedFleet(root); err != nil {
		return "", "", err
	}
	settings, err := role.Find(root, role.Governor)
	if err != nil {
		return "", "", err
	}
	// It edits in the folder it runs in, the main checkout, which is no
	// worktree: there it makes the change of a quick voyage.
	o := options(settings)
	o.InPlace = true
	unlock, err := governor.Lock(root)
	if err != nil {
		return "", "", err
	}
	defer unlock()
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
		g.SessionID, err = claude.Start(root, filepath.Base(root)+" "+role.Governor, o, prompt)
		if err != nil {
			return "", "", fmt.Errorf("the governor did not start: %w", err)
		}
		// It reads its guide as its first step, and that is the guide of
		// this moment. "armada guide" notes a later reading.
		g.Guide = governorGuide(root)
		return g.SessionID, "is started", g.Save(root)
	}
	if !sessions[g.SessionID].Runs() {
		if err := claude.Resume(root, g.SessionID, o, ""); err != nil {
			return "", "", fmt.Errorf("the governor did not come back, and `armada governor --end` lets a new one start: %w", err)
		}
		return g.SessionID, "is back", nil
	}
	return g.SessionID, "runs", nil
}

// pauseGovernor stops the governor's session, closes its pane and hides its
// shell, and keeps the record: opening the governor brings the session back,
// with its conversation. A command that is starting it is waited for. It
// returns what it did, in a sentence.
func pauseGovernor(root string) (string, error) {
	if err := voyage.NeedFleet(root); err != nil {
		return "", err
	}
	unlock, err := governor.Lock(root)
	if err != nil {
		return "", err
	}
	defer unlock()
	g, err := governor.Load(root)
	if err != nil {
		return "", err
	}
	if g.SessionID == "" {
		return "The governor has no session to pause.", nil
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return "", err
	}
	if !sessions[g.SessionID].Runs() {
		return "The governor is paused already.", nil
	}
	if err := removeSession(sessions, g.SessionID); err != nil {
		return "", err
	}
	if err := withRex(func() error { return putAway(governorPanes(root)) }); err != nil {
		return "", err
	}
	return "The governor is paused: opening it brings it back, with its conversation.", nil
}

// endGovernor ends a paused governor's session and forgets it, and closes
// its panes, its shell too: the next governor starts anew, with nothing of
// the old conversation. One that runs is refused: pause it first. A command
// that is starting it is waited for. It returns what it did, in a sentence.
func endGovernor(root string) (string, error) {
	if err := voyage.NeedFleet(root); err != nil {
		return "", err
	}
	unlock, err := governor.Lock(root)
	if err != nil {
		return "", err
	}
	defer unlock()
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
	if sessions[g.SessionID].Runs() {
		return "", errors.New("the governor runs: pause it first")
	}
	if err := removeSession(sessions, g.SessionID); err != nil {
		return "", err
	}
	inShell := false
	err = withRex(func() (err error) {
		inShell, err = endPanes(governorPanes(root))
		return err
	})
	if err != nil {
		return "", err
	}
	err = governor.Forget(root)
	// Run in the governor's own shell, this ends with it, so that goes last.
	if inShell && err == nil {
		err = rex.Close(rex.Self())
	}
	return "The governor's session is ended: the next one starts anew.", err
}

func init() {
	governorCmd.Flags().BoolVar(&governorPause, "pause", false, "stop the governor's session: opening it brings it back, with its conversation")
	governorCmd.Flags().BoolVar(&governorEnd, "end", false, "end a paused governor's session, so that the next one starts anew")
	governorCmd.MarkFlagsMutuallyExclusive("pause", "end")
	rootCmd.AddCommand(governorCmd)
}

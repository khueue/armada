package cmd

import (
	"fmt"
	"path/filepath"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var governorEnd bool

var governorCmd = &cobra.Command{
	Use:   "governor",
	Short: "Open the governor, who starts, pauses, archives, resumes and forgets voyages, makes small changes and answers questions",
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
	// The small changes it makes are edits in the main checkout.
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

// endGovernor ends the governor's session and forgets it, and closes its
// panes: the next governor starts anew, with nothing of the old
// conversation. A command that is starting it is waited for. It returns what
// it did, in a sentence.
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
	if err := removeSession(sessions, g.SessionID); err != nil {
		return "", err
	}
	if err := withRex(func() error { return closeGovernorPanes(root) }); err != nil {
		return "", err
	}
	return "The governor's session is ended: the next one starts anew.", governor.Forget(root)
}

func init() {
	governorCmd.Flags().BoolVar(&governorEnd, "end", false, "end the governor's session, so that the next one starts anew")
	rootCmd.AddCommand(governorCmd)
}

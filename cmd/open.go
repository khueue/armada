package cmd

import (
	"errors"
	"fmt"
	"slices"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var openCmd = &cobra.Command{
	Use:   "open <name>",
	Short: "Show the voyage's agents in panes to the right of this one, resuming it first when it needs that",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		said, err := showVoyage(root, args[0], role.Admiral)
		if said != "" {
			fmt.Fprintln(cmd.OutOrStdout(), said)
		}
		return err
	},
}

// showVoyage shows the voyage as openVoyage does, and focuses the role's
// pane. A voyage that is paused or archived, or whose admiral or an agent
// that owes a letter does not run, is resumed first, without a question:
// resuming loses nothing. It returns what the resume did, or "". An agent
// that could not be brought back is in the error, and the voyage is shown
// without it, unless no other has a session to show: showing it would first
// close what is shown now.
func showVoyage(root, name, agent string) (string, error) {
	if rex.Self() == "" {
		return "", errNeedRex
	}
	v, err := voyage.Find(root, name)
	if err != nil {
		return "", err
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return "", err
	}
	said := ""
	if v.NeedsResume(sessions) {
		said, err = resumeVoyage(root, name)
		if _, ok := errors.AsType[voyage.NotBack](err); err != nil && (!ok || !hasSession(v)) {
			return said, err
		}
	}
	return said, errors.Join(err, openVoyage(root, name, agent))
}

// hasSession says whether Claude Code lists a session of one of the voyage's
// agents, which is what panes shows. It looks anew, as a resume may have
// started some.
func hasSession(v voyage.Voyage) bool {
	if err := v.Reload(); err != nil {
		return false
	}
	sessions, err := claude.Sessions()
	return err == nil && slices.ContainsFunc(v.Roles(), func(name string) bool {
		_, listed := sessions[v.Agents[name].SessionID]
		return listed
	})
}

func init() {
	rootCmd.AddCommand(openCmd)
}

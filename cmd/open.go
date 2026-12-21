package cmd

import (
	"fmt"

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
// resuming loses nothing. It returns what the resume did, or "".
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
	if needsResume(v, sessions) {
		if said, err = resumeVoyage(root, name); err != nil {
			return said, err
		}
	}
	return said, openVoyage(root, name, agent)
}

// needsResume says whether the voyage is to be resumed before it is shown:
// it is not open, or its admiral, or an agent that owes a letter, does not
// run. A quick voyage never is: it has nothing to resume.
func needsResume(v voyage.Voyage, sessions map[string]claude.Session) bool {
	if v.Quick {
		return false
	}
	if v.State != voyage.Open {
		return true
	}
	for _, name := range v.Roles() {
		agent := v.Agents[name]
		if (name == role.Admiral || agent.SessionID != "" && v.Owes(name)) && !sessions[agent.SessionID].Runs() {
			return true
		}
	}
	return false
}

func init() {
	rootCmd.AddCommand(openCmd)
}

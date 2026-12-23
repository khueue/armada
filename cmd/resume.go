package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var resumeCmd = &cobra.Command{
	Use:   "resume <name>",
	Short: "Bring a voyage back after a restart, or open a paused or archived one again",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		said, err := resumeVoyage(root, args[0])
		if said != "" {
			fmt.Fprintln(cmd.OutOrStdout(), said)
		}
		if err != nil {
			return err
		}
		// The governor's pane is beside the tree, where the voyage would be
		// shown: the user is talking to it, and it keeps its place.
		if rex.Self() != "" && !isGovernor(root) {
			return openVoyage(root, args[0], role.Admiral)
		}
		return nil
	},
}

// resumeVoyage brings a voyage back: it makes the worktree again when it is
// gone, but for a voyage that has none, and the admiral, and every agent that owes a letter, are restarted
// from their transcripts when they no longer run.
// They are told nothing: each comes back idle, with its conversation, and
// waits for the user or the admiral. The others come back with their next
// letter. An admiral that never started is started, as a new voyage's is. It
// returns what it did, in a sentence: when some came back and others did
// not, with a voyage.NotBack.
func resumeVoyage(root, name string) (string, error) {
	v, err := voyage.Find(root, name)
	// A quick voyage has no agent to bring back and no worktree to make, so
	// a resume would only open it again, and it is refused.
	if err == nil && v.Quick {
		err = fmt.Errorf("voyage %s is quick, and has nothing to resume: its change is on the branch %s", name, v.Branch)
	}
	if err == nil {
		err = v.KeepState()
	}
	if err != nil {
		return "", err
	}
	// Nothing is done when Claude Code cannot say what runs.
	if _, err := claude.Sessions(); err != nil {
		return "", err
	}
	var did []string
	// A voyage without a worktree gets none.
	if _, err := os.Stat(v.WorktreePath(root)); err != nil && v.Worktree != "" {
		if err := remakeWorktree(root, v); err != nil {
			return "", err
		}
		did = append(did, "made its worktree again")
	}
	var restarted, missing []string
	var errs []error
	for _, agent := range v.Roles() {
		what, err := resumeAgent(root, &v, agent)
		switch {
		case err != nil:
			missing = append(missing, agent)
			errs = append(errs, fmt.Errorf("%s: %w", agent, err))
		case what == wasStarted:
			did = append(did, "started "+agent)
		case what == wasRestarted:
			restarted = append(restarted, agent)
		}
	}
	if len(restarted) > 0 {
		did = append(did, "restarted "+strings.Join(restarted, ", "))
	}
	// An open voyage is in the tree, whether it was forgotten or not. For one
	// that was open the writing alone counts: it has changed today.
	changed := v.Change(func(v *voyage.Voyage) { v.State, v.Forgotten = voyage.Open, false })
	err = errors.Join(append(errs, changed)...)
	if changed == nil && len(missing) > 0 {
		err = voyage.NotBack{Roles: missing, Err: err}
	}
	switch {
	case len(did) > 0:
		return "Voyage " + name + ": " + strings.Join(did, ", "), err
	case err != nil:
		return "", err
	}
	return "Voyage " + name + ": nothing to restart", nil
}

// remakeWorktree makes the voyage's worktree again from its branch, at the
// path voyage.json records: Claude Code finds a session's transcript by the
// folder it ran in.
func remakeWorktree(root string, v voyage.Voyage) error {
	if !git.HasBranch(root, v.Branch) {
		return fmt.Errorf("voyage %s has no worktree, and its branch %s is gone: there is nothing to make it again from", v.Name, v.Branch)
	}
	at, err := git.CheckedOut(root, v.Branch)
	if err != nil {
		return err
	}
	if at != "" {
		return fmt.Errorf("voyage %s has no worktree, and its branch %s is checked out in %s: check out another branch there first", v.Name, v.Branch, at)
	}
	return git.AddWorktreeOn(root, v.WorktreePath(root), v.Branch)
}

// What resumeAgent did with an agent.
const (
	leftAlone = iota
	wasStarted
	wasRestarted
)

// resumeAgent restarts the agent when resumeVoyage brings it back, or starts
// the admiral when it never was, and says which it did. It looks at the
// session while no other command starts or stops the agent: a letter may have
// brought it back a moment ago, and to restart it then would cut it off.
func resumeAgent(root string, v *voyage.Voyage, name string) (did int, err error) {
	unlock, err := v.LockAgent(name)
	if err != nil {
		return leftAlone, err
	}
	defer unlock()
	agent := v.Agents[name]
	switch {
	case agent.SessionID == "" && name == role.Admiral:
		return wasStarted, startAdmiral(root, v)
	case agent.SessionID == "" || name != role.Admiral && !v.Owes(name):
		return leftAlone, nil
	}
	session, err := settled(agent)
	if err != nil || session.Runs() {
		return leftAlone, err
	}
	r, err := role.FindEnabled(root, name)
	if err != nil {
		return leftAlone, err
	}
	return wasRestarted, claude.Resume(v.WorktreePath(root), agent.SessionID, options(r), "")
}

func init() {
	rootCmd.AddCommand(resumeCmd)
}

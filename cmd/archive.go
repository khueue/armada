package cmd

import (
	"bufio"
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

var archiveYes bool

var archiveCmd = &cobra.Command{
	Use:   "archive <name>",
	Short: "Archive a paused voyage: remove its worktree, and keep its branch and folder",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		question, err := archiveQuestion(root, args[0])
		if err != nil {
			return err
		}
		if !archiveYes && !confirmed(cmd, question) {
			fmt.Fprintln(cmd.OutOrStdout(), "Nothing archived.")
			return nil
		}
		said, err := archiveVoyage(root, args[0])
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), said)
		return nil
	},
}

// confirmed puts the question and says whether the answer is yes. Anything
// but "y" is no, and so is no answer at all.
func confirmed(cmd *cobra.Command, question string) bool {
	fmt.Fprint(cmd.OutOrStdout(), question+" [y/N] ")
	answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	return strings.TrimSpace(answer) == "y"
}

// question asks whether to take a step that loses what is listed, a line
// each, and says on the last line what stays, when stays is not "".
func question(ask string, lost []string, stays string) string {
	var b strings.Builder
	b.WriteString(ask + " This goes:\n")
	for _, item := range lost {
		b.WriteString("  - " + item + "\n")
	}
	if stays != "" {
		b.WriteString("Stays: " + stays)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// archiveQuestion asks whether to archive the voyage, naming what would be
// lost. Only a paused voyage can be archived.
func archiveQuestion(root, name string) (string, error) {
	v, err := stepVoyage(root, name, voyage.Archive)
	if err != nil {
		return "", err
	}
	lost := worktreeLosses(v.WorktreePath(root))
	switch has, err := hasShell(root, name); {
	case err != nil:
		lost = append(lost, "what runs in the voyage's shell, if it has one")
	case has:
		lost = append(lost, "what runs in the voyage's shell")
	}
	if len(lost) == 0 {
		return "Archive " + name + "? Nothing is lost: the branch and the folder stay.", nil
	}
	return question("Archive "+name+"?", lost, "the branch, and the voyage's folder with its letters. Resuming makes the worktree again from the branch, with what is committed."), nil
}

// worktreeLosses lists what removing the worktree destroys that the branch
// does not bring back: changes that are not committed, and the files git
// ignores, how many with a few by name.
func worktreeLosses(worktree string) []string {
	if _, err := os.Stat(worktree); err != nil {
		return nil
	}
	var lost []string
	if dirty, err := git.Dirty(worktree); err != nil || dirty {
		lost = append(lost, "changes that are not committed")
	}
	ignored, err := git.IgnoredFiles(worktree)
	switch {
	case err != nil:
		lost = append(lost, "the files git ignores, if any")
	case len(ignored) == 1:
		lost = append(lost, "1 ignored file: "+ignored[0])
	case len(ignored) > 1:
		lost = append(lost, fmt.Sprintf("%d ignored files, such as %s", len(ignored), strings.Join(ignored[:min(len(ignored), 3)], ", ")))
	}
	return lost
}

// archiveVoyage archives a paused voyage: it takes the sessions and panes
// the voyage still has, as one whose admiral could not be stopped has, and
// then removes the worktree with whatever is in it, so that no session runs
// in a folder that is gone. When a session cannot be removed, nothing is.
// The branch and the folder stay. A voyage whose worktree
// is gone already is only marked archived. It returns what it did, in a
// sentence.
func archiveVoyage(root, name string) (string, error) {
	v, err := stepVoyage(root, name, voyage.Archive)
	if err != nil {
		return "", err
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return "", err
	}
	for _, agent := range v.Roles() {
		if err := removeSession(sessions, v.Agents[agent].SessionID); err != nil {
			return "", fmt.Errorf("voyage %s stays paused, with its worktree: the %s's session could not be removed: %w", name, agent, err)
		}
	}
	// No shell opens from here until the voyage is archived: it would stay
	// behind without its worktree.
	unlock, err := v.LockAgent(role.Shell)
	if err != nil {
		return "", err
	}
	defer unlock()
	inShell := false
	err = withRex(func() (err error) {
		inShell, err = endPanes(voyagePanes(root, name))
		return err
	})
	if err != nil {
		return "", fmt.Errorf("voyage %s stays paused, with its worktree: its panes could not be closed: %w", name, err)
	}
	// A voyage without a worktree, as a quick one, has none to remove: the
	// main checkout is no voyage's.
	said := "its worktree is removed, and its branch and folder stay"
	switch _, err := os.Stat(v.WorktreePath(root)); {
	case v.Worktree == "":
		said = "it has no worktree, and its branch and folder stay"
	case err != nil:
		said = "its worktree was gone already"
	}
	if v.Worktree != "" {
		if err := git.DiscardWorktree(root, v.WorktreePath(root)); err != nil {
			return "", err
		}
	}
	err = v.TryChange(func(v *voyage.Voyage) error {
		if err := voyage.CheckStep(v.Name, v.State, voyage.Archive, v.Quick); err != nil {
			return err
		}
		v.State = voyage.Archived
		return nil
	})
	if err != nil {
		return "", err
	}
	// Run in the voyage's own shell, this ends with it, so that goes last.
	if inShell {
		if err := rex.Close(rex.Self()); err != nil {
			return "", fmt.Errorf("voyage %s is archived, but its shell could not be closed: %w", name, err)
		}
	}
	return "Voyage " + name + " archived: " + said, nil
}

func init() {
	archiveCmd.Flags().BoolVarP(&archiveYes, "yes", "y", false, "do not ask")
	rootCmd.AddCommand(archiveCmd)
}

package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var deleteYes bool

var deleteCmd = &cobra.Command{
	Use:   "delete <name>",
	Short: "Delete an archived voyage for good: its local branch and its folder",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		question, err := deleteQuestion(root, args[0])
		if err != nil {
			return err
		}
		if !deleteYes && !confirmed(cmd, question) {
			fmt.Fprintln(cmd.OutOrStdout(), "Nothing deleted.")
			return nil
		}
		said, err := deleteVoyage(root, args[0])
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), said)
		return nil
	},
}

// deleteQuestion asks whether to delete the voyage, naming what would be
// lost, and what stays: the remote branch and the PR, when there are. Only
// an archived voyage can be deleted.
func deleteQuestion(root, name string) (string, error) {
	v, err := stepVoyage(root, name, voyage.Delete)
	if err == nil {
		err = deletable(root, v)
	}
	if err != nil {
		return "", err
	}
	var stays []string
	if git.Pushed(root, v.Branch) {
		stays = append(stays, "the remote branch")
	}
	if v.PR != 0 {
		stays = append(stays, fmt.Sprintf("PR #%d", v.PR))
	}
	ask, lost := "Delete "+name+" for good?", losses(root, v)
	if len(lost) == 0 && len(stays) == 0 {
		return ask + " Nothing is lost.", nil
	}
	if len(lost) == 0 {
		return ask + " Nothing is lost. Stays: " + strings.Join(stays, " and ") + ".", nil
	}
	if len(stays) == 0 {
		return question(ask, lost, ""), nil
	}
	return question(ask, lost, strings.Join(stays, " and ")+"."), nil
}

// losses lists what deleting the voyage destroys that exists nowhere else:
// the commits that no other branch or tag has, what the admiral wrote in the
// voyage's folder, and its letters.
func losses(root string, v voyage.Voyage) []string {
	var lost []string
	if git.HasBranch(root, v.Branch) {
		switch n, err := git.OnlyOn(root, v.Branch); {
		case err != nil:
			lost = append(lost, "commits that may be on no other branch or tag")
		case n == 1:
			lost = append(lost, "1 commit that no other branch or tag has")
		case n > 1:
			lost = append(lost, fmt.Sprintf("%d commits that no other branch or tag has", n))
		}
	}
	// What the admiral keeps in the voyage's folder, such as a plan, notes or
	// a folder of pictures, by name. The rest is Armada's own, and the
	// letters are counted below.
	var files []string
	if entries, err := os.ReadDir(v.Folder); err == nil {
		for _, f := range entries {
			name := f.Name()
			if strings.HasPrefix(name, ".") || slices.Contains([]string{"voyage.json", "letters", "locks"}, name) {
				continue
			}
			if f.IsDir() {
				name += "/"
			}
			files = append(files, name)
		}
	}
	if len(files) > 0 {
		lost = append(lost, strings.Join(files, ", "))
	}
	switch len(v.Letters) {
	case 0:
	case 1:
		lost = append(lost, "1 letter")
	default:
		lost = append(lost, fmt.Sprintf("%d letters", len(v.Letters)))
	}
	return lost
}

// deletable says why an archived voyage cannot be deleted, or nil when it can.
// One whose worktree is in its folder, and still there, is refused: deleting
// the folder would take the worktree with it, and whatever in it is not
// committed. Archiving removes the worktree, so it is there only when it was
// made again by hand. One whose branch a checkout is on is refused too.
func deletable(root string, v voyage.Voyage) error {
	worktree := v.WorktreePath(root)
	if _, err := os.Stat(worktree); err == nil && strings.HasPrefix(worktree, v.Folder+string(filepath.Separator)) {
		return fmt.Errorf("voyage %s still has its worktree, in its folder: remove it with `git worktree remove %s` first", v.Name, worktree)
	}
	// Git deletes no branch that a checkout is on.
	at, err := git.CheckedOut(root, v.Branch)
	if err != nil {
		return err
	}
	if at != "" {
		return fmt.Errorf("voyage %s's branch %s is checked out in %s: switch to another branch there first", v.Name, v.Branch, at)
	}
	return nil
}

// deleteVoyage deletes an archived voyage: its local branch and its folder.
// The remote branch and the PR are left alone. It returns what it did, in a
// sentence.
func deleteVoyage(root, name string) (string, error) {
	v, release, err := holdStep(root, name, voyage.Delete)
	if err != nil {
		return "", err
	}
	defer release()
	if err := deletable(root, v); err != nil {
		return "", err
	}
	if git.HasBranch(root, v.Branch) {
		if err := git.DeleteBranch(root, v.Branch); err != nil {
			return "", err
		}
	}
	// The record goes first: with the lock's file gone another command could
	// take the lock anew, and must then find no voyage.
	if err := os.Remove(filepath.Join(v.Folder, "voyage.json")); err != nil {
		return "", err
	}
	if err := os.RemoveAll(v.Folder); err != nil {
		return "", err
	}
	return "Voyage " + name + " deleted", nil
}

func init() {
	deleteCmd.Flags().BoolVarP(&deleteYes, "yes", "y", false, "do not ask")
	rootCmd.AddCommand(deleteCmd)
}

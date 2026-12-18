package cmd

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var rmYes bool

var rmCmd = &cobra.Command{
	Use:   "rm <name>",
	Short: "Delete a paused or archived voyage for good: its folder, worktree and local branch",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		question, err := removeQuestion(root, args[0])
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if !rmYes {
			fmt.Fprint(out, question+" [y/N] ")
			answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
			if strings.TrimSpace(answer) != "y" {
				fmt.Fprintln(out, "Nothing deleted.")
				return nil
			}
		}
		said, err := removeVoyage(root, args[0])
		if err != nil {
			return err
		}
		fmt.Fprintln(out, said)
		return nil
	},
}

// removeQuestion asks whether to delete the voyage, naming what would be
// lost. An open voyage cannot be deleted.
func removeQuestion(root, name string) (string, error) {
	v, err := stepVoyage(root, name, voyage.Forget)
	if err != nil {
		return "", err
	}
	question := "Delete " + name + " for good?"
	if lost := losses(root, v); len(lost) > 0 {
		question += " Lost: " + strings.Join(lost, ", ") + "."
	}
	return question, nil
}

// losses lists what deleting the voyage destroys that exists nowhere else.
func losses(root string, v voyage.Voyage) []string {
	var lost []string
	worktree := v.WorktreePath(root)
	if _, err := os.Stat(worktree); err == nil {
		if dirty, err := git.Dirty(worktree); err != nil || dirty {
			lost = append(lost, "changes that are not committed")
		}
	}
	if git.HasBranch(root, v.Branch) {
		switch n, err := git.Unpushed(root, v.Branch); {
		case err != nil:
			lost = append(lost, "commits that may not be pushed")
		case n == 1:
			lost = append(lost, "1 commit that is not pushed")
		case n > 1:
			lost = append(lost, fmt.Sprintf("%d commits that are not pushed", n))
		}
	}
	// What the admiral keeps in the voyage's folder, such as a plan, notes or
	// a folder of pictures. The rest is Armada's own, and the letters are
	// counted below.
	if files, err := os.ReadDir(v.Folder); err == nil {
		for _, f := range files {
			name := f.Name()
			if strings.HasPrefix(name, ".") || slices.Contains([]string{"voyage.json", "letters", "locks"}, name) {
				continue
			}
			if f.IsDir() {
				name += "/"
			}
			lost = append(lost, name)
		}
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

// removeVoyage deletes a closed voyage: any sessions and panes it still has,
// its worktree with whatever is in it, its local branch and its folder. The
// remote branch and the PR are left alone. It returns what it did, in a
// sentence.
func removeVoyage(root, name string) (string, error) {
	v, err := stepVoyage(root, name, voyage.Forget)
	if err != nil {
		return "", err
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return "", err
	}
	for _, agent := range v.Roles() {
		if err := removeSession(sessions, v.Agents[agent].SessionID); err != nil {
			return "", err
		}
	}
	if err := withRex(func() error { return closeVoyagePanes(name) }); err != nil {
		return "", err
	}
	if err := git.DiscardWorktree(root, v.WorktreePath(root)); err != nil {
		return "", err
	}
	if git.HasBranch(root, v.Branch) {
		if err := git.DeleteBranch(root, v.Branch); err != nil {
			return "", err
		}
	}
	if err := os.RemoveAll(v.Folder); err != nil {
		return "", err
	}
	return "Voyage " + name + " deleted", nil
}

func init() {
	rmCmd.Flags().BoolVarP(&rmYes, "yes", "y", false, "do not ask")
	rootCmd.AddCommand(rmCmd)
}

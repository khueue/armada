package cmd

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var rmYes bool

var rmCmd = &cobra.Command{
	Use:   "rm <name>",
	Short: "Delete a closed voyage for good: its folder, worktree and local branch",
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
		if err := removeVoyage(root, args[0]); err != nil {
			return err
		}
		fmt.Fprintf(out, "Voyage %s deleted\n", args[0])
		return nil
	},
}

// removeQuestion asks whether to delete the voyage, naming what would be
// lost. Only a closed voyage can be deleted.
func removeQuestion(root, name string) (string, error) {
	m, err := voyage.Find(root, name)
	if err != nil {
		return "", err
	}
	if !m.Closed {
		return "", fmt.Errorf("voyage %s is not closed: close it first", name)
	}
	question := "Delete " + name + " for good?"
	if lost := losses(root, m); len(lost) > 0 {
		question += " Lost: " + strings.Join(lost, ", ") + "."
	}
	return question, nil
}

// losses lists what deleting the voyage destroys that exists nowhere else.
func losses(root string, m voyage.Voyage) []string {
	var lost []string
	worktree := filepath.Join(root, m.Worktree)
	if _, err := os.Stat(worktree); err == nil {
		if dirty, err := git.Dirty(worktree); err != nil || dirty {
			lost = append(lost, "changes that are not committed")
		}
	}
	if git.HasBranch(root, m.Branch) {
		switch n, err := git.Unpushed(root, m.Branch); {
		case err != nil:
			lost = append(lost, "commits that may not be pushed")
		case n == 1:
			lost = append(lost, "1 commit that is not pushed")
		case n > 1:
			lost = append(lost, fmt.Sprintf("%d commits that are not pushed", n))
		}
	}
	// What the admiral wrote in the voyage's folder, such as a plan or
	// notes. voyage.json is Armada's own record of the voyage.
	if files, err := os.ReadDir(m.Folder); err == nil {
		for _, f := range files {
			if !f.IsDir() && f.Name() != "voyage.json" && !strings.HasPrefix(f.Name(), ".") {
				lost = append(lost, f.Name())
			}
		}
	}
	switch reports, _ := filepath.Glob(filepath.Join(m.Folder, "tasks", "*.report.md")); len(reports) {
	case 0:
	case 1:
		lost = append(lost, "1 report")
	default:
		lost = append(lost, fmt.Sprintf("%d reports", len(reports)))
	}
	return lost
}

// removeVoyage deletes a closed voyage: any sessions and panes it still
// has, its worktree with whatever is in it, its local branch and its folder.
// The remote branch and the PR are left alone.
func removeVoyage(root, name string) error {
	m, err := voyage.Find(root, name)
	if err != nil {
		return err
	}
	if !m.Closed {
		return fmt.Errorf("voyage %s is not closed: close it first", name)
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return err
	}
	for _, role := range m.Roles() {
		if session, listed := sessions[m.Agents[role].SessionID]; listed {
			if err := claude.Remove(session.ID); err != nil {
				return err
			}
		}
	}
	if _, err := exec.LookPath("rex"); err == nil {
		if err := closeVoyagePanes(name); err != nil && rex.Self() != "" {
			return err
		}
	}
	if err := git.DiscardWorktree(root, filepath.Join(root, m.Worktree)); err != nil {
		return err
	}
	if git.HasBranch(root, m.Branch) {
		if err := git.DeleteBranch(root, m.Branch); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(m.Folder); err != nil {
		return err
	}
	return nil
}

// orphans lists Armada's worktrees that no voyage has, relative to the
// main checkout.
func orphans(root string) ([]string, error) {
	voyages, err := voyage.Load(root)
	if err != nil {
		return nil, err
	}
	paths, err := git.Worktrees(root)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, path := range paths {
		rel, err := filepath.Rel(root, path)
		if err != nil || filepath.Dir(rel) != voyage.Worktrees {
			continue
		}
		if !slices.ContainsFunc(voyages, func(m voyage.Voyage) bool { return filepath.Clean(m.Worktree) == rel }) {
			found = append(found, rel)
		}
	}
	return found, nil
}

func init() {
	rmCmd.Flags().BoolVarP(&rmYes, "yes", "y", false, "do not ask")
	rootCmd.AddCommand(rmCmd)
}

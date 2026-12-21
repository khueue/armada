package cmd

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var recordBase string

var recordCmd = &cobra.Command{
	Use:   "record",
	Short: "Record the branch the main checkout is on as a quick voyage, once its change is committed",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		v, err := recordVoyage(root, recordBase)
		if err != nil {
			return err
		}
		folder, err := filepath.Rel(root, v.Folder)
		if err != nil {
			folder = v.Folder
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s: quick, on branch %s, from %s, in %s\n", v.Name, v.Branch, v.Base, folder)
		return nil
	},
}

// recordVoyage records the branch the main checkout is on as a quick
// voyage: its folder and voyage.json, named as the branch is, with no
// worktree and no agent. Its base is the local default branch unless
// another is given, and is to be given where the default branch is not
// known. It must be a local branch: the tree's mark compares
// with it, and landing moves it. The default branch is no change's, a
// branch with no commits of its own has no change yet, and a branch is one
// voyage's.
func recordVoyage(root, base string) (voyage.Voyage, error) {
	if err := voyage.NeedFleet(root); err != nil {
		return voyage.Voyage{}, err
	}
	branch := git.CurrentBranch(root)
	if branch == "" {
		return voyage.Voyage{}, fmt.Errorf("the main checkout %s is on no branch: switch to the branch of the change first", root)
	}
	// Without origin/HEAD the default branch is not known: git would guess
	// the branch the checkout is on, which is the change's.
	known := git.KnowsDefault(root)
	if base == "" && !known {
		return voyage.Voyage{}, errors.New("the default branch is not known here, as origin/HEAD is not set: name the branch the change lands on with --base")
	}
	if base == "" {
		base = git.LocalDefault(root)
	}
	if !git.HasBranch(root, base) {
		return voyage.Voyage{}, notLocal(root, base)
	}
	if branch == base || known && branch == git.LocalDefault(root) {
		return voyage.Voyage{}, fmt.Errorf("the main checkout is on %s, the default branch, which is no change's: make the change on a branch of its own, such as `git switch -c <name> %s`", branch, base)
	}
	// A branch with nothing its base lacks would read as landed. When git
	// cannot say, nothing is refused.
	if ahead, err := git.Ahead(root, base, branch); err == nil && ahead == 0 {
		return voyage.Voyage{}, fmt.Errorf("the branch %s has nothing that its base %s lacks: commit the change first", branch, base)
	}
	voyages, err := voyage.Load(root)
	if err != nil {
		return voyage.Voyage{}, err
	}
	if i := slices.IndexFunc(voyages, func(v voyage.Voyage) bool { return v.Branch == branch }); i >= 0 {
		return voyage.Voyage{}, fmt.Errorf("voyage %s has the branch %s already", voyages[i].Name, branch)
	}
	if err := nameFree(root, branch); err != nil {
		return voyage.Voyage{}, err
	}
	id := voyage.NewID(root, time.Now())
	v := voyage.Voyage{
		ID:     id,
		Name:   branch,
		Branch: branch,
		Base:   base,
		Quick:  true,
		State:  voyage.Open,
		Agents: map[string]voyage.Agent{},
		Folder: voyage.FolderOf(root, id),
	}
	return v, v.Save()
}

// notLocal says that a quick voyage's base is no local branch, and how to
// make one from a remote's branch, when it is one. Landing moves the base,
// and a remote's branch is the remote's: a fetch into its name would make a
// local branch that hides it.
func notLocal(root, base string) error {
	said := fmt.Sprintf("a quick voyage's base is a local branch, the one it lands on, and %s is none", base)
	if remote, branch, ok := strings.Cut(base, "/"); ok && git.HasRemote(root, remote) {
		return fmt.Errorf("%s: make one, such as `git branch %s %s`, or name one with --base", said, branch, base)
	}
	return fmt.Errorf("%s: name one with --base", said)
}

func init() {
	recordCmd.Flags().StringVar(&recordBase, "base", "", "the local branch the change lands on (default: the local default branch)")
	rootCmd.AddCommand(recordCmd)
}

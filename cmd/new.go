package cmd

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var (
	newBase   string
	newBranch string
)

var newCmd = &cobra.Command{
	Use:   "new [name] [-- <first message to the admiral>]",
	Short: "Create a voyage: its worktree, its folder and its admiral",
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		// What follows "--" is the message; one word before it is the name.
		given, message := "", args
		if dash := cmd.ArgsLenAtDash(); len(args) > 0 && dash != 0 {
			given, message = args[0], args[1:]
		}
		m, err := createVoyage(root, given, newBase, newBranch, strings.Join(message, " "))
		if err != nil {
			return err
		}
		name := m.Name
		fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s: branch %s, worktree %s\n", name, m.Branch, m.Worktree)
		return nil
	},
}

// createVoyage makes a voyage: its worktree, its folder and its admiral.
// message, if any, follows the admiral's instruction to read the guide.
func createVoyage(root, name, base, branch, message string) (voyage.Voyage, error) {
	if err := nameFree(root, name); err != nil {
		return voyage.Voyage{}, err
	}
	if base == "" {
		base = git.DefaultBase(root)
	}
	id := voyage.NewID(root, time.Now())
	m := voyage.Voyage{
		ID:       id,
		Name:     name,
		Branch:   branch,
		Base:     base,
		Worktree: voyage.WorktreeOf(id),
		Agents:   map[string]voyage.Agent{},
		Tasks:    []voyage.Task{},
		Folder:   voyage.FolderOf(root, id),
	}
	// A voyage without a name goes by its id until the admiral names it.
	if name == "" {
		m.Name = id
	}
	if m.Branch == "" {
		m.Branch = name
	}
	if m.Branch == "" {
		m.Branch = voyage.PlaceholderBranch(id)
	}

	admiral, err := role.Find(root, role.Admiral)
	if err != nil {
		return m, err
	}
	if err := git.Fetch(root, m.Base); err != nil {
		return m, err
	}
	worktree := m.WorktreePath(root)
	if err := git.AddWorktree(root, worktree, m.Branch, m.Base); err != nil {
		return m, err
	}
	if err := m.Save(); err != nil {
		return m, err
	}

	prompt := "You are the admiral of the Armada voyage \"" + m.Name + "\". Its folder is " + m.Folder +
		". Run `armada guide` and follow it."
	if m.Unnamed() {
		prompt = "You are the admiral of an Armada voyage that has no name yet. Its folder is " + m.Folder +
			". Run `armada guide` and follow it."
	}
	if message != "" {
		prompt += "\n\n" + message
	}
	sessionID, err := claude.Start(worktree, m.Name, options(admiral), prompt)
	if err != nil {
		return m, fmt.Errorf("the voyage is created, but its admiral did not start: %w", err)
	}
	m.Agents[role.Admiral] = voyage.Agent{SessionID: sessionID}
	return m, m.Save()
}

// nameFree says what is wrong with a new name for a voyage, if anything.
// No name is fine.
func nameFree(root, name string) error {
	voyages, err := voyage.Load(root)
	if err != nil || name == "" {
		return err
	}
	if err := voyage.CheckName(name); err != nil {
		return err
	}
	i := slices.IndexFunc(voyages, func(v voyage.Voyage) bool { return v.Name == name || v.ID == name })
	switch {
	case i < 0:
		return nil
	case voyages[i].Forgotten:
		return fmt.Errorf("voyage %q exists already, forgotten: `armada forget --undo %s` brings it back, and `armada rm %s` deletes it", name, voyages[i].Name, voyages[i].Name)
	}
	return fmt.Errorf("voyage %q exists already", name)
}

// options are the settings a role's sessions start with.
func options(r role.Role) claude.Options {
	return claude.Options{Model: r.Model, Tools: r.Tools}
}

func init() {
	newFlags()
	rootCmd.AddCommand(newCmd)
}

// newFlags gives the command its flags. Tests call it again for a clean
// start: cobra remembers where "--" was from one run to the next.
func newFlags() {
	newCmd.ResetFlags()
	newCmd.Flags().StringVar(&newBase, "base", "", "what the voyage's branch starts from (default: the remote's default branch)")
	newCmd.Flags().StringVar(&newBranch, "branch", "", "the voyage's branch (default: the voyage's name, or armada/<id> without one)")
}

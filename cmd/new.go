package cmd

import (
	"errors"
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

// user is who a letter is from when no agent wrote it.
const user = "user"

var newCmd = &cobra.Command{
	Use:   "new [name] [-- <first letter to the admiral>]",
	Short: "Create a voyage: its worktree, its folder and its admiral",
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		given, letter, err := nameAndLetter(args, cmd.ArgsLenAtDash())
		if err != nil {
			return err
		}
		m, err := createVoyage(root, given, newBase, newBranch, letter)
		if err != nil {
			return err
		}
		name := m.Name
		fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s: branch %s, worktree %s\n", name, m.Branch, m.Worktree)
		return nil
	},
}

// nameAndLetter splits what "armada new" is given. What follows "--" is the
// first letter, and one word before it the name: dash is how many words come
// before it, or -1 without one.
func nameAndLetter(args []string, dash int) (name, letter string, err error) {
	before := args
	if dash >= 0 {
		before, letter = args[:dash], strings.Join(args[dash:], " ")
		if strings.TrimSpace(letter) == "" {
			return "", "", errors.New("the first letter is empty: leave out the -- to start without one")
		}
	}
	if len(before) > 1 {
		return "", "", fmt.Errorf("a voyage takes one name, not %d words: the first letter to its admiral comes after --", len(before))
	}
	return strings.Join(before, ""), letter, nil
}

// createVoyage makes a voyage: its worktree, its folder and its admiral.
// letter, if any, is the voyage's first, to the admiral: from the governor
// when its session runs this, and otherwise from the user.
func createVoyage(root, name, base, branch, letter string) (voyage.Voyage, error) {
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

	// Nothing is made when there is no role to start.
	if _, err := role.Find(root, role.Admiral); err != nil {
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

	if letter != "" {
		from := user
		if isGovernor(root) {
			from = role.Governor
		}
		if _, err := m.Post(role.Admiral, from, []byte(letter+"\n")); err != nil {
			return m, err
		}
	}
	unlock, err := m.LockAgent(role.Admiral)
	if err != nil {
		return m, err
	}
	defer unlock()
	if err := startAdmiral(root, &m); err != nil {
		return m, fmt.Errorf("voyage %s is created, but its admiral did not start: `armada resume %s` starts it once the cause is gone: %w", m.Name, m.Name, err)
	}
	return m, nil
}

// startAdmiral starts the voyage's admiral with its first prompt, which
// tells it of the letters it has. The caller holds the admiral's lock.
func startAdmiral(root string, m *voyage.Voyage) error {
	admiral, err := role.Find(root, role.Admiral)
	if err != nil {
		return err
	}
	prompt := "You are the admiral of the Armada voyage \"" + m.Name + "\". Its folder is " + m.Folder +
		". Run `armada guide` and follow it."
	if m.Unnamed() {
		prompt = "You are the admiral of an Armada voyage that has no name yet. Its folder is " + m.Folder +
			". Run `armada guide` and follow it."
	}
	newest := m.Newest(role.Admiral)
	if newest > 0 {
		prompt += " You have a letter in your inbox, " + m.Inbox(role.Admiral) + ": run `armada inbox`."
	}
	sessionID, err := claude.Start(m.WorktreePath(root), m.Name, options(admiral), prompt)
	if err != nil {
		return err
	}
	// The admiral runs by now, and may have named the voyage already.
	return m.Change(func(m *voyage.Voyage) {
		a := m.Agents[role.Admiral]
		a.SessionID = sessionID
		m.Agents[role.Admiral] = a
		if newest > 0 {
			m.MarkTold(role.Admiral, newest, time.Now())
		}
	})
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
	newCmd.Flags().StringVar(&newBase, "base", "", "what the voyage's branch starts from (default: the remote's default branch)")
	newCmd.Flags().StringVar(&newBranch, "branch", "", "the voyage's branch (default: the voyage's name, or armada/<id> without one)")
	rootCmd.AddCommand(newCmd)
}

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
	newQuick  bool
)

// user is who a letter is from when no agent wrote it.
const user = "user"

var newCmd = &cobra.Command{
	Use:   "new [name] [-- <first letter to the admiral>]",
	Short: "Create a voyage: its worktree, its folder and its admiral, or with --quick no admiral",
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		given, letter, err := nameAndLetter(args, cmd.ArgsLenAtDash())
		if err != nil {
			return err
		}
		if newQuick && letter != "" {
			return errors.New("a quick voyage has no admiral to write to: leave out the -- and what follows it")
		}
		v, err := createVoyage(root, given, newBase, newBranch, letter, newQuick)
		if err != nil {
			return err
		}
		name := v.Name
		fmt.Fprintf(cmd.OutOrStdout(), "Voyage %s: branch %s, worktree %s\n", name, v.Branch, v.Worktree)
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
// when its session runs this, and otherwise from the user. A quick voyage
// gets no admiral, and starts from the local default branch, which is the
// one it lands on.
func createVoyage(root, name, base, branch, letter string, quick bool) (voyage.Voyage, error) {
	if err := nameFree(root, name); err != nil {
		return voyage.Voyage{}, err
	}
	switch {
	case base != "":
	case quick:
		base = git.LocalDefault(root)
	default:
		base = git.DefaultBase(root)
	}
	if quick && !git.HasBranch(root, base) {
		return voyage.Voyage{}, notLocal(root, base)
	}
	id := voyage.NewID(root, time.Now())
	v := voyage.Voyage{
		ID:       id,
		Name:     name,
		Branch:   branch,
		Base:     base,
		Worktree: voyage.WorktreeOf(id),
		Quick:    quick,
		State:    voyage.Open,
		Agents:   map[string]voyage.Agent{},
		Folder:   voyage.FolderOf(root, id),
	}
	// A voyage without a name goes by its id until it is given one.
	if name == "" {
		v.Name = id
	}
	if v.Branch == "" {
		v.Branch = name
	}
	if v.Branch == "" {
		v.Branch = voyage.PlaceholderBranch(id)
	}

	// Nothing is made when there is no role to start.
	if _, err := role.Find(root, role.Admiral); err != nil && !quick {
		return v, err
	}
	if err := git.Fetch(root, v.Base); err != nil {
		return v, err
	}
	worktree := v.WorktreePath(root)
	if err := git.AddWorktree(root, worktree, v.Branch, v.Base); err != nil {
		return v, err
	}
	if err := v.Save(); err != nil {
		return v, err
	}
	if quick {
		return v, nil
	}

	if letter != "" {
		from := user
		if isGovernor(root) {
			from = role.Governor
		}
		if _, err := v.Post(role.Admiral, from, []byte(letter+"\n")); err != nil {
			return v, err
		}
	}
	unlock, err := v.LockAgent(role.Admiral)
	if err != nil {
		return v, err
	}
	defer unlock()
	if err := startAdmiral(root, &v); err != nil {
		return v, fmt.Errorf("voyage %s is created, but its admiral did not start: `armada resume %s` starts it once the cause is gone: %w", v.Name, v.Name, err)
	}
	return v, nil
}

// notLocal says that a quick voyage's base is no local branch, and how to
// make one from a remote's branch, when it is one. Landing moves the base, and a remote's branch is the remote's:
// a fetch into its name would make a local branch that hides it.
func notLocal(root, base string) error {
	said := fmt.Sprintf("a quick voyage starts from a local branch, the one it lands on, and %s is none", base)
	if remote, branch, ok := strings.Cut(base, "/"); ok && git.HasRemote(root, remote) {
		return fmt.Errorf("%s: make one, such as `git branch %s %s`, or name one with --base", said, branch, base)
	}
	return fmt.Errorf("%s: name one with --base", said)
}

// startAdmiral starts the voyage's admiral with its first prompt, which
// tells it of the letters it has. The caller holds the admiral's lock.
func startAdmiral(root string, v *voyage.Voyage) error {
	admiral, err := role.Find(root, role.Admiral)
	if err != nil {
		return err
	}
	prompt := "You are the admiral of the Armada voyage \"" + v.Name + "\". Its folder is " + v.Folder +
		". Run `armada guide` and follow it."
	if v.Unnamed() {
		prompt = "You are the admiral of an Armada voyage that has no name yet. Its folder is " + v.Folder +
			". Run `armada guide` and follow it."
	}
	newest := v.Newest(role.Admiral)
	if newest > 0 {
		prompt += " You have a letter in your inbox, " + v.Inbox(role.Admiral) + ": run `armada inbox`."
	}
	sessionID, err := claude.Start(v.WorktreePath(root), v.Name, options(admiral), prompt)
	if err != nil {
		return err
	}
	// The admiral runs by now, and may have named the voyage already.
	return v.Change(func(v *voyage.Voyage) {
		a := v.Agents[role.Admiral]
		a.SessionID = sessionID
		v.Agents[role.Admiral] = a
		if newest > 0 {
			v.MarkTold(role.Admiral, newest, time.Now())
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
		return fmt.Errorf("voyage %q exists already, forgotten: `armada forget --undo %s` brings it back, and `armada delete %s` deletes it once it is archived", name, voyages[i].Name, voyages[i].Name)
	}
	return fmt.Errorf("voyage %q exists already", name)
}

// options are the settings a role's sessions start with.
func options(r role.Role) claude.Options {
	return claude.Options{Model: r.Model, Tools: r.Tools}
}

func init() {
	newCmd.Flags().StringVar(&newBase, "base", "", "what the voyage's branch starts from (default: the remote's default branch, or for a quick voyage the local one)")
	newCmd.Flags().BoolVar(&newQuick, "quick", false, "start no admiral: the governor, or you, make the change in the worktree")
	newCmd.Flags().StringVar(&newBranch, "branch", "", "the voyage's branch (default: the voyage's name, or armada/<id> without one)")
	rootCmd.AddCommand(newCmd)
}

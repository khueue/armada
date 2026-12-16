package cmd

import (
	"fmt"
	"strings"

	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

// forgetUndo brings a forgotten voyage back among the closed ones.
var forgetUndo bool

var forgetCmd = &cobra.Command{
	Use:   "forget [name]",
	Short: "Take a closed voyage off the tree, keeping its folder and branch; without a name, list the forgotten ones",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		switch {
		case len(args) == 0 && forgetUndo:
			return fmt.Errorf("--undo takes the name of a forgotten voyage: `armada forget` lists them")
		case len(args) == 0:
			list, err := forgotten(root)
			if err != nil {
				return err
			}
			fmt.Fprint(out, list)
			return nil
		case forgetUndo:
			said, err := unforgetVoyage(root, args[0])
			if err != nil {
				return err
			}
			fmt.Fprintln(out, said)
			return nil
		}
		said, err := forgetVoyage(root, args[0])
		if err != nil {
			return err
		}
		fmt.Fprintln(out, said)
		return nil
	},
}

// forgetVoyage takes a closed voyage off the tree. Nothing of it goes: its
// folder, its branch and its PR stay, and "armada forget --undo" brings it
// back. It returns what it did, in a sentence.
func forgetVoyage(root, name string) (string, error) {
	m, err := voyage.Find(root, name)
	if err != nil {
		return "", err
	}
	switch {
	case !m.Closed:
		return "", fmt.Errorf("voyage %s is open: close it first", name)
	case m.Forgotten:
		return "", fmt.Errorf("voyage %s is forgotten already", name)
	}
	m.Forgotten = true
	if err := m.Save(); err != nil {
		return "", err
	}
	return fmt.Sprintf("Voyage %s forgotten: `armada forget --undo %s` brings it back", name, name), nil
}

// unforgetVoyage brings a forgotten voyage back to the tree, among the
// closed ones.
func unforgetVoyage(root, name string) (string, error) {
	m, err := voyage.Find(root, name)
	if err != nil {
		return "", err
	}
	if !m.Forgotten {
		return "", fmt.Errorf("voyage %s is not forgotten", name)
	}
	m.Forgotten = false
	if err := m.Save(); err != nil {
		return "", err
	}
	return fmt.Sprintf("Voyage %s is back among the closed voyages", name), nil
}

// forgotten lists the forgotten voyages, a line each, with their pull
// requests.
func forgotten(root string) (string, error) {
	voyages, err := voyage.Load(root)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, m := range voyages {
		if !m.Forgotten {
			continue
		}
		b.WriteString(m.Name)
		if m.PR != 0 {
			fmt.Fprintf(&b, "  PR #%d", m.PR)
		}
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		return "No voyage is forgotten.\n", nil
	}
	return b.String() + "`armada forget --undo <name>` brings one back to the tree.\n", nil
}

func init() {
	forgetCmd.Flags().BoolVar(&forgetUndo, "undo", false, "bring a forgotten voyage back to the tree, among the closed ones")
	rootCmd.AddCommand(forgetCmd)
}

package cmd

import (
	"fmt"
	"io"

	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var inboxCmd = &cobra.Command{
	Use:   "inbox",
	Short: "Print where the caller's unread letters are and who wrote them, and mark them read",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		if err := voyage.NeedFleet(root); err != nil {
			return err
		}
		name, m, err := asker(root)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		switch name {
		case role.Governor:
			return governorInbox(out, root, true)
		case "":
			// In the main checkout the inbox is the governor's. Somebody
			// else who looks in it leaves the letters unread.
			if _, _, err := currentVoyage(); err == nil {
				return errNoAsker
			}
			return governorInbox(out, root, false)
		}
		return readInbox(out, &m, name)
	},
}

// readInbox prints the unread letters of an agent of the voyage, and then
// marks those it printed as read.
func readInbox(out io.Writer, m *voyage.Voyage, name string) error {
	unread := m.Unread(name)
	if len(unread) == 0 {
		fmt.Fprintln(out, "No unread letters.")
		return nil
	}
	for _, l := range unread {
		if _, err := fmt.Fprintf(out, "%s: %s\n", l.From, l.Path); err != nil {
			return err
		}
	}
	return m.MarkRead(name, unread[len(unread)-1].Number)
}

// governorInbox prints the governor's unread letters, of every voyage, and
// with mark marks those it printed as read.
func governorInbox(out io.Writer, root string, mark bool) error {
	voyages, err := voyage.Load(root)
	if err != nil {
		return err
	}
	found := false
	for _, m := range voyages {
		unread := m.Unread(role.Governor)
		if len(unread) == 0 {
			continue
		}
		found = true
		for _, l := range unread {
			if _, err := fmt.Fprintf(out, "%s, %s: %s\n", m.Name, l.From, l.Path); err != nil {
				return err
			}
		}
		if mark {
			if err := m.MarkRead(role.Governor, unread[len(unread)-1].Number); err != nil {
				return err
			}
		}
	}
	switch {
	case !found:
		fmt.Fprintln(out, "No unread letters.")
	case !mark:
		fmt.Fprintln(out, "These are the governor's, and stay unread until its own session runs this.")
	}
	return nil
}

func init() {
	rootCmd.AddCommand(inboxCmd)
}

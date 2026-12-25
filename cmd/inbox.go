package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var inboxCmd = &cobra.Command{
	Use:   "inbox",
	Short: "Print the caller's unread letters, and mark them read",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		if err := voyage.NeedFleet(root); err != nil {
			return err
		}
		name, v, err := asker(root)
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
		return readInbox(out, &v, name)
	},
}

// readInbox prints the unread letters of an agent of the voyage, and then
// marks those it printed as read.
func readInbox(out io.Writer, v *voyage.Voyage, name string) error {
	unread := v.Unread(name)
	if len(unread) == 0 {
		fmt.Fprintln(out, "No unread letters.")
		return nil
	}
	if err := printLetters(out, countUnread(len(unread)), "", unread); err != nil {
		return err
	}
	return v.MarkRead(name, unread[len(unread)-1].Number)
}

// countUnread is what an inbox opens with, so that a reader whose output is
// cut knows that there is more.
func countUnread(n int) string {
	return count(n, "unread letter") + ":\n\n"
}

// count says how many of a thing there are.
func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

// printLetters prints the opening, and each letter whole under a line with
// its number, its writer, the voyage when one is given, and its file. When
// one cannot be read it prints none.
func printLetters(out io.Writer, opening, of string, letters []voyage.Letter) error {
	if of != "" {
		of = ", voyage " + of
	}
	var all strings.Builder
	all.WriteString(opening)
	for _, l := range letters {
		text, err := os.ReadFile(l.Path)
		if err != nil {
			return fmt.Errorf("letter %d: %w", l.Number, err)
		}
		fmt.Fprintf(&all, "--- Letter %d from %s%s: %s\n\n%s\n\n", l.Number, l.From, of, l.Path, strings.TrimSpace(string(text)))
	}
	_, err := io.WriteString(out, all.String())
	return err
}

// governorInbox prints the governor's unread letters, of every voyage, and
// with mark marks those it printed as read.
func governorInbox(out io.Writer, root string, mark bool) error {
	voyages, err := voyage.Load(root)
	if err != nil {
		return err
	}
	total := 0
	for _, v := range voyages {
		total += len(v.Unread(role.Governor))
	}
	opening := countUnread(total)
	for _, v := range voyages {
		unread := v.Unread(role.Governor)
		if len(unread) == 0 {
			continue
		}
		if err := printLetters(out, opening, v.Name, unread); err != nil {
			return err
		}
		opening = ""
		if mark {
			if err := v.MarkRead(role.Governor, unread[len(unread)-1].Number); err != nil {
				return err
			}
		}
	}
	switch {
	case total == 0:
		fmt.Fprintln(out, "No unread letters.")
	case !mark:
		fmt.Fprintln(out, "These are the governor's, and stay unread until its own session runs this.")
	}
	return nil
}

func init() {
	rootCmd.AddCommand(inboxCmd)
}

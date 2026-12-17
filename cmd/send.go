package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var (
	sendFrom      string
	sendVoyage    string
	sendInterrupt bool
)

var sendCmd = &cobra.Command{
	Use:   "send <to> <file>",
	Short: "Send a role, the admiral or the governor a letter, and tell it so; \"-\" reads the letter from stdin",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		to := args[0]
		if sendInterrupt && !voyage.Directs(to) {
			return fmt.Errorf("the %s is the user's session, and is not interrupted", to)
		}
		m, err := voyageFor(root, sendVoyage)
		if err != nil {
			return err
		}
		if m.Closed {
			return fmt.Errorf("voyage %s is closed: `armada resume %s` opens it again", m.Name, m.Name)
		}
		// A letter to nobody would wait for ever.
		if to != role.Governor {
			if _, err := role.Find(root, to); err != nil {
				return err
			}
		}
		from, err := writer(root, m, sendFrom)
		if err != nil {
			return err
		}
		text, err := letterText(cmd.InOrStdin(), args[1])
		if err != nil {
			return err
		}
		letter, err := m.Post(to, from, text)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "Letter %d: %s\n", letter.Number, letter.Path)
		did, err := reach(root, &m, to, sendInterrupt)
		if err != nil {
			return fmt.Errorf("the letter is in the inbox, but %w", err)
		}
		fmt.Fprintf(out, "The %s %s.\n", to, did.said)
		if did.anew {
			if err := showPanes(root, m); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "%v\n", err)
			}
		}
		return nil
	},
}

// voyageFor returns the named voyage, or without a name the one whose
// worktree Armada is started in.
func voyageFor(root, name string) (voyage.Voyage, error) {
	if name != "" {
		return voyage.Find(root, name)
	}
	_, m, err := currentVoyage()
	if err != nil {
		return m, fmt.Errorf("%w: name the voyage with --voyage <name>", err)
	}
	return m, nil
}

// letterText reads a letter from the file, or from stdin for "-". The file
// stays where it is.
func letterText(stdin io.Reader, file string) ([]byte, error) {
	var text []byte
	var err error
	if file == "-" {
		text, err = io.ReadAll(stdin)
	} else {
		text, err = os.ReadFile(file)
	}
	if err != nil {
		return nil, fmt.Errorf("the letter: %w", err)
	}
	if strings.TrimSpace(string(text)) == "" {
		return nil, errors.New("the letter is empty")
	}
	return text, nil
}

func init() {
	sendCmd.Flags().StringVar(&sendFrom, "from", "", "who the letter is from (default: the agent that runs this)")
	sendCmd.Flags().StringVar(&sendVoyage, "voyage", "", "the voyage the letter is about (default: the one whose worktree this runs in)")
	sendCmd.Flags().BoolVar(&sendInterrupt, "interrupt", false, "stop the role in the middle of its work and tell it now")
	rootCmd.AddCommand(sendCmd)
}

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

var sendVoyage string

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
		v, err := voyageFor(root, sendVoyage)
		if err != nil {
			return err
		}
		if v.State != voyage.Open {
			return fmt.Errorf("voyage %s is %s: `armada resume %s` opens it again", v.Name, v.State, v.Name)
		}
		// A quick voyage is the governor's: an agent of its own would run
		// unseen, as the tree shows none.
		if v.Quick && to != role.Governor {
			return fmt.Errorf("voyage %s is a quick one, and has no agents of its own: it is the governor's, which makes its change", v.Name)
		}
		// A letter to nobody would wait for ever.
		if to != role.Governor {
			if _, err := role.FindEnabled(root, to); err != nil {
				return err
			}
		}
		from, err := writer(root, v)
		if err != nil {
			return err
		}
		text, err := letterText(cmd.InOrStdin(), args[1])
		if err != nil {
			return err
		}
		letter, err := v.Post(to, from, text)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "Letter %d: %s\n", letter.Number, letter.Path)
		did, err := reach(root, &v, to)
		if err != nil {
			return fmt.Errorf("the letter is in the inbox, but %w", err)
		}
		fmt.Fprintf(out, "The %s %s.\n", to, did.said)
		if did.anew {
			if err := showPanes(root, v); err != nil {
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
	_, v, err := currentVoyage()
	if err != nil {
		return v, fmt.Errorf("%w: name the voyage with --voyage <name>", err)
	}
	return v, nil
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
	sendCmd.Flags().StringVar(&sendVoyage, "voyage", "", "the voyage the letter is about (default: the one whose worktree this runs in)")
	rootCmd.AddCommand(sendCmd)
}

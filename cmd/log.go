package cmd

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var logBrief, logFollow bool

// briefWidth is how much of a letter a brief log shows, in columns: a letter
// may open with a long paragraph on one line.
const briefWidth = 80

var logCmd = &cobra.Command{
	Use:   "log [voyage]",
	Short: "Print a voyage's letters in the order they were written, and who wrote to whom",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		var v voyage.Voyage
		if len(args) == 1 {
			v, err = voyage.Find(root, args[0])
		} else if _, v, err = currentVoyage(); err != nil {
			err = fmt.Errorf("%w: name the voyage, as in `armada log <voyage>`", err)
		}
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		last := 0
		for {
			for _, l := range v.Letters {
				if l.Number <= last {
					continue
				}
				if err := logLetter(out, l, logBrief); err != nil {
					return err
				}
				last = l.Number
			}
			// No letter comes in a voyage that is not open.
			if !logFollow || v.State != voyage.Open {
				break
			}
			time.Sleep(waitEvery)
			if err := v.Reload(); err != nil {
				return err
			}
		}
		_, err = io.WriteString(out, tally(v.Letters))
		return err
	},
}

// logLetter prints one letter: whole under a line that says when it was
// written, by whom and to whom, or with brief all on one line, with the
// start of the letter's first line. A letter is never changed, so it was
// written when its file was.
func logLetter(out io.Writer, l voyage.Letter, brief bool) error {
	info, err := os.Stat(l.Path)
	if err != nil {
		return fmt.Errorf("letter %d: %w", l.Number, err)
	}
	data, err := os.ReadFile(l.Path)
	if err != nil {
		return fmt.Errorf("letter %d: %w", l.Number, err)
	}
	text := strings.TrimSpace(string(data))
	when := info.ModTime().Format("2006-01-02 15:04")
	if brief {
		first, _, _ := strings.Cut(text, "\n")
		_, err = fmt.Fprintf(out, "%3d  %s  %s → %s: %s\n", l.Number, when, l.From, l.To, ansi.Truncate(strings.TrimSpace(first), briefWidth, "…"))
		return err
	}
	_, err = fmt.Fprintf(out, "--- Letter %d, %s, from %s to %s: %s\n\n%s\n\n", l.Number, when, l.From, l.To, l.Path, text)
	return err
}

// tally says how many letters there are, and how many each wrote to whom,
// the most first.
func tally(letters []voyage.Letter) string {
	if len(letters) == 0 {
		return "No letters.\n"
	}
	counts := map[string]int{}
	for _, l := range letters {
		counts[l.From+" → "+l.To]++
	}
	pairs := slices.SortedFunc(maps.Keys(counts), func(a, b string) int {
		return cmp.Or(counts[b]-counts[a], strings.Compare(a, b))
	})
	var text strings.Builder
	text.WriteString(count(len(letters), "letter") + ":\n")
	for _, pair := range pairs {
		fmt.Fprintf(&text, "%3d  %s\n", counts[pair], pair)
	}
	return text.String()
}

func init() {
	logCmd.Flags().BoolVar(&logBrief, "brief", false, "print one line per letter, with the start of its first line")
	logCmd.Flags().BoolVar(&logFollow, "follow", false, "go on, and print new letters as they come, for as long as the voyage is open")
	rootCmd.AddCommand(logCmd)
}

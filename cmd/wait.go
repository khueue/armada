package cmd

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

// Why "armada wait" returned: the first line it prints, the same each time, so
// that the admiral can go by it. None of them is a failure, and all exit with
// 0: Claude Code shows a background command that exits with anything else as
// one that broke.
const (
	whyLetter = "You have unread letters: `armada inbox` prints them and marks them read."
	whyPrompt = "An agent waits for the user in the middle of a turn: tell the user which."
	whyNobody = "Nobody is at work: write to those that owe a letter, or go on."
)

var waitPast bool

var waitCmd = &cobra.Command{
	Use:   "wait [--past <role>...]",
	Short: "Return when the caller has a letter, an agent waits for the user, or nobody is at work",
	Args: func(cmd *cobra.Command, args []string) error {
		if waitPast {
			return cobra.MinimumNArgs(1)(cmd, args)
		}
		return cobra.NoArgs(cmd, args)
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		if err := voyage.NeedFleet(root); err != nil {
			return err
		}
		caller, v, err := asker(root)
		if err != nil {
			return err
		}
		if caller == "" || caller == role.Governor {
			return fmt.Errorf("only an agent of a voyage can wait for the others")
		}
		for _, name := range args {
			if others := otherRoles(v, caller); !slices.Contains(others, name) {
				return fmt.Errorf("voyage %s has no agent %q to wait past: it has %s", v.Name, name, cmp.Or(strings.Join(others, ", "), "nobody else"))
			}
		}
		// The roles whose prompt the caller knows of, each until it has been
		// seen off it. Such a role counts as at work.
		past := slices.Clone(args)
		for {
			if err := v.Reload(); err != nil {
				return err
			}
			sessions, err := claude.Sessions()
			if err != nil {
				return err
			}
			if unread := v.Unread(caller); len(unread) > 0 {
				printArrived(cmd.OutOrStdout(), v, caller, unread, sessions)
				return nil
			}
			past = slices.DeleteFunc(past, func(name string) bool {
				return !sessions[v.Agents[name].SessionID].OnPrompt()
			})
			others := otherRoles(v, caller)
			for _, name := range others {
				if session := sessions[v.Agents[name].SessionID]; session.OnPrompt() && !slices.Contains(past, name) {
					fmt.Fprintf(cmd.OutOrStdout(), "%s\n%s: waits on a %s\nThen wait again, past that prompt: `armada wait --past %s`\n",
						whyPrompt, name, session.WaitingFor, strings.Join(append(past, name), " "))
					return nil
				}
			}
			if len(past) == 0 && !anyAtWork(v, others, sessions) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\n%s\n", whyNobody, owing(v, others))
				return nil
			}
			time.Sleep(waitEvery)
		}
	},
}

// otherRoles lists the voyage's roles but the one that asks.
func otherRoles(v voyage.Voyage, caller string) []string {
	var others []string
	for _, name := range v.Roles() {
		if name != caller {
			others = append(others, name)
		}
	}
	return others
}

func anyAtWork(v voyage.Voyage, names []string, sessions map[string]claude.Session) bool {
	for _, name := range names {
		if v.AtWork(name, sessions) {
			return true
		}
	}
	return false
}

// printArrived prints who wrote the letters and where they are, and for
// each writer among the voyage's other agents whether it is still at work.
// It marks nothing as read.
func printArrived(out io.Writer, v voyage.Voyage, caller string, letters []voyage.Letter, sessions map[string]claude.Session) {
	fmt.Fprintln(out, whyLetter)
	for _, l := range letters {
		state := ""
		if l.From != caller && v.Agents[l.From].SessionID != "" {
			state = " (not at work)"
			if v.AtWork(l.From, sessions) {
				state = " (still at work)"
			}
		}
		fmt.Fprintf(out, "%s%s: %s\n", l.From, state, l.Path)
	}
}

// owing says which of the agents owe a letter.
func owing(v voyage.Voyage, names []string) string {
	var owe []string
	for _, name := range names {
		if voyage.Directs(name) && v.Owes(name) {
			owe = append(owe, name)
		}
	}
	if len(owe) == 0 {
		return "Nobody owes a letter."
	}
	return "These owe a letter: " + strings.Join(owe, ", ")
}

func init() {
	waitCmd.Flags().BoolVar(&waitPast, "past", false, "do not return for the prompt that each of the named roles is on now")
	rootCmd.AddCommand(waitCmd)
}

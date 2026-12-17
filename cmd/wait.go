package cmd

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

// Exit codes of "armada wait".
const (
	exitPrompt = 3 // an agent waits for the user in the middle of a turn
	exitNobody = 4 // no agent is at work
)

var waitCmd = &cobra.Command{
	Use:   "wait",
	Short: "Return when the caller has a letter, an agent waits for the user, or nobody is at work",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := repoRoot()
		if err != nil {
			return err
		}
		if err := voyage.NeedFleet(root); err != nil {
			return err
		}
		caller, m, err := asker(root)
		if err != nil {
			return err
		}
		if caller == "" || caller == role.Governor {
			return fmt.Errorf("only an agent of a voyage can wait for the others")
		}
		missed := map[string]int{} // the newest letter that a role could not be told of
		for {
			sessions, err := look(&m)
			if err != nil {
				return err
			}
			if unread := m.Unread(caller); len(unread) > 0 {
				printArrived(cmd.OutOrStdout(), m, caller, unread, sessions)
				return nil
			}
			others := otherRoles(m, caller)
			for _, name := range others {
				if session := sessions[m.Agents[name].SessionID]; session.OnPrompt() {
					return &ExitError{exitPrompt, name + ": waits on a " + session.WaitingFor}
				}
			}
			reached := false
			for _, name := range others {
				if !unreached(m, name, sessions) || m.Newest(name) == missed[name] {
					continue
				}
				reached = true
				did, err := reach(root, &m, name, false)
				if err != nil {
					missed[name] = m.Newest(name)
				} else if did.anew {
					err = showPanes(root, m)
				}
				if err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "%v\n", err)
				}
			}
			// What was seen before reaching for someone is old by now.
			if reached {
				if sessions, err = look(&m); err != nil {
					return err
				}
			}
			if !anyAtWork(m, others, sessions) && len(m.Unread(caller)) == 0 {
				return &ExitError{exitNobody, nobody(m, others)}
			}
			time.Sleep(waitEvery)
		}
	},
}

// look reads the voyage and the sessions again.
func look(m *voyage.Voyage) (map[string]claude.Session, error) {
	if err := m.Reload(); err != nil {
		return nil, err
	}
	return claude.Sessions()
}

// otherRoles lists the voyage's roles but the one that asks.
func otherRoles(m voyage.Voyage, caller string) []string {
	var others []string
	for _, name := range m.Roles() {
		if name != caller {
			others = append(others, name)
		}
	}
	return others
}

// unreached says whether the role has a letter it has not been told of, and
// does nothing that it would see it after: it is idle, or does not run.
func unreached(m voyage.Voyage, name string, sessions map[string]claude.Session) bool {
	agent := m.Agents[name]
	session := sessions[agent.SessionID]
	return voyage.Directs(name) && !m.Closed && m.Untold(name) && !fresh(agent, time.Now()) &&
		(!session.Runs() || idle(agent, session, time.Now()))
}

// atWork says whether the agent works, or was told of a letter so recently
// that it is about to.
func atWork(m voyage.Voyage, name string, sessions map[string]claude.Session) bool {
	agent := m.Agents[name]
	return sessions[agent.SessionID].Busy() || fresh(agent, time.Now())
}

func anyAtWork(m voyage.Voyage, names []string, sessions map[string]claude.Session) bool {
	for _, name := range names {
		if atWork(m, name, sessions) {
			return true
		}
	}
	return false
}

// printArrived prints who wrote the letters and where they are, and for
// each writer among the voyage's other agents whether it is still at work.
// It marks nothing as read.
func printArrived(out io.Writer, m voyage.Voyage, caller string, letters []voyage.Letter, sessions map[string]claude.Session) {
	for _, l := range letters {
		state := ""
		if l.From != caller && m.Agents[l.From].SessionID != "" {
			state = " (not at work)"
			if atWork(m, l.From, sessions) {
				state = " (still at work)"
			}
		}
		fmt.Fprintf(out, "%s%s: %s\n", l.From, state, l.Path)
	}
	fmt.Fprintln(out, "They are unread: `armada inbox` marks them read.")
}

// nobody says that no agent is at work, and which of them owe a letter.
func nobody(m voyage.Voyage, names []string) string {
	var owing []string
	for _, name := range names {
		if voyage.Directs(name) && m.Owes(name) {
			owing = append(owing, name)
		}
	}
	if len(owing) == 0 {
		return "nobody is at work, and nobody owes a letter"
	}
	return "nobody is at work, and these owe a letter: " + strings.Join(owing, ", ")
}

func init() {
	rootCmd.AddCommand(waitCmd)
}

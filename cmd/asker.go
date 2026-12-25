package cmd

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
)

// askerWait is how long a session in a voyage's worktree that Armada does
// not know is looked for again: an agent that has just started can be
// quicker with its first command than Armada is with recording it.
var askerWait = 5 * time.Second

// asker says who runs this command, by the session that Claude Code names
// to the commands it runs: the governor, or an agent and its voyage. Anyone
// else, the user in a shell among them, is "".
func asker(root string) (name string, v voyage.Voyage, err error) {
	session := os.Getenv(claude.SessionEnv)
	if session == "" {
		return "", v, nil
	}
	for start := time.Now(); ; time.Sleep(askerWait / 10) {
		g, err := governor.Load(root)
		if err != nil {
			return "", v, err
		}
		if g.SessionID == session {
			return role.Governor, v, nil
		}
		voyages, err := voyage.Load(root)
		if err != nil {
			return "", v, err
		}
		for _, v := range voyages {
			for name, agent := range v.Agents {
				if agent.SessionID == session {
					return name, v, nil
				}
			}
		}
		if _, _, err := currentVoyage(); err != nil || time.Since(start) >= askerWait {
			return "", v, nil
		}
	}
}

// errNoAsker says that only an agent can run the command.
var errNoAsker = errors.New("cannot tell who asks: only an agent of a voyage, or the governor, has an inbox")

// writer says who a letter in the voyage is from: the one who runs this
// command. Where no Claude Code session does, that is the user.
func writer(root string, v voyage.Voyage) (string, error) {
	if os.Getenv(claude.SessionEnv) == "" {
		return voyage.User, nil
	}
	name, of, err := asker(root)
	if err != nil {
		return "", err
	}
	if name == "" || name != role.Governor && of.ID != v.ID {
		return "", fmt.Errorf("cannot tell who writes: this is a Claude Code session, but not that of an agent of %s or of the governor", v.Name)
	}
	return name, nil
}

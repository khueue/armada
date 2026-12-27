// Package rex holds the Rex commands Armada calls. In Rex's CLI a tab is a
// window and a pane is a block. Armada keeps no Rex ids: it finds an
// agent's pane by its label, in whatever Rex session it is. Every call but
// the one that lists the sessions says with "-s" which session it is about.
package rex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/jsonfmt"
	"github.com/khueue/armada/internal/proc"
)

// Self returns the pane Armada runs in, or "" outside Rex. In a Claude Code
// session it is "" too: a background session has the REX_BLOCK of whichever
// pane Claude Code's service was started from.
func Self() string {
	if os.Getenv(claude.SessionEnv) != "" {
		return ""
	}
	return os.Getenv("REX_BLOCK")
}

// Around says whether Armada runs somewhere under Rex, if not in which pane.
func Around() bool {
	return os.Getenv("REX_BLOCK") != ""
}

// Pane is a pane of a tab.
type Pane struct {
	ID    string
	Label string
}

// Tab is a tab: its panes.
type Tab struct {
	Panes []Pane
}

// Has says whether the pane is in the tab.
func (t Tab) Has(pane string) bool {
	for _, p := range t.Panes {
		if p.ID == pane {
			return true
		}
	}
	return false
}

// ErrGone says that Rex has no such pane, or no such session.
var ErrGone = errors.New("rex has no such pane or session")

// Tabs lists the tabs of every Rex session. It does not ask Rex for those of
// the session Armada runs in: in a Claude Code session Rex may take that for
// another one. A session that closes meanwhile has none.
func Tabs(ctx context.Context) ([]Tab, error) {
	out, err := runWithin(ctx, "ls", "--json")
	if err != nil {
		return nil, err
	}
	var listing struct {
		Sessions []struct {
			SessionID string `json:"session_id"`
		} `json:"sessions"`
	}
	if err := jsonfmt.UnmarshalLenient(out, &listing); err != nil {
		return nil, fmt.Errorf("rex ls: %w", err)
	}
	all := []Tab{}
	for _, session := range listing.Sessions {
		found, err := tabsOf(ctx, session.SessionID)
		if errors.Is(err, ErrGone) {
			continue
		}
		if err != nil {
			return nil, err
		}
		all = append(all, found...)
	}
	return all, nil
}

// TabWith returns the tab that holds the pane, whatever session it is in,
// with one call to Rex. A pane that is gone gives ErrGone.
func TabWith(ctx context.Context, pane string) (Tab, error) {
	found, err := tabsOf(ctx, sessionOf(pane))
	if err != nil {
		return Tab{}, err
	}
	for _, tab := range found {
		if tab.Has(pane) {
			return tab, nil
		}
	}
	return Tab{}, ErrGone
}

// sessionOf names the pane's session to Rex, for "-s". Rex takes a pane's
// full id for that.
func sessionOf(pane string) string {
	return pane
}

// notFound says whether the error is Rex not finding what the call named: a
// "session" for a listing, and a "block" for a call that acts on a pane, also
// when it is the pane's id for "-s" that Rex does not find.
func notFound(err error, kind, id string) bool {
	return strings.Contains(err.Error(), fmt.Sprintf("%s target %q not found", kind, id))
}

// tabsOf lists the tabs of one session. One that Rex does not find gives
// ErrGone.
func tabsOf(ctx context.Context, session string) ([]Tab, error) {
	out, err := runWithin(ctx, "window", "ls", "-s", session, "--json")
	if err != nil {
		if notFound(err, "session", session) {
			return nil, ErrGone
		}
		return nil, err
	}
	var listing struct {
		Windows []struct {
			Layers []struct {
				Blocks []struct {
					BlockID string `json:"block_id"`
					Label   string `json:"label"`
				} `json:"blocks"`
			} `json:"layers"`
		} `json:"windows"`
	}
	if err := jsonfmt.UnmarshalLenient(out, &listing); err != nil {
		return nil, fmt.Errorf("rex window ls: %w", err)
	}
	found := []Tab{}
	for _, w := range listing.Windows {
		tab := Tab{}
		for _, layer := range w.Layers {
			for _, b := range layer.Blocks {
				tab.Panes = append(tab.Panes, Pane{ID: b.BlockID, Label: b.Label})
			}
		}
		found = append(found, tab)
	}
	return found, nil
}

// Split adds a pane running the command, in the given direction from the
// anchor pane and taking ratio percent of it, without focusing it. It
// returns the new pane.
func Split(anchor, direction string, ratio int, label, dir string, command ...string) (string, error) {
	args := append([]string{
		"split", "-s", sessionOf(anchor), "-b", anchor, "--split=" + direction, "--ratio", strconv.Itoa(ratio),
		"--label", label, "--focus=false", "-c", dir, "--json", "--",
	}, command...)
	out, err := run(args...)
	if err != nil {
		return "", err
	}
	var created struct {
		BlockIDs []string `json:"block_ids"`
	}
	if err := jsonfmt.UnmarshalLenient(out, &created); err != nil || len(created.BlockIDs) == 0 {
		return "", fmt.Errorf("rex split: no pane in %q", strings.TrimSpace(string(out)))
	}
	return created.BlockIDs[0], nil
}

// Relabel changes a pane's label.
func Relabel(pane, label string) error {
	_, err := run("block", "rename", "-s", sessionOf(pane), pane, label)
	return err
}

// Close closes panes. What runs in them is another matter: a pane attached
// to a Claude Code session leaves the session running. Each pane is a call of
// its own, as they may be in different Rex sessions. One that is gone already
// counts as closed, and one that does not close keeps no other open.
func Close(panes ...string) error {
	var errs []error
	for _, pane := range panes {
		if _, err := run("block", "close", "-s", sessionOf(pane), pane); err != nil && !notFound(err, "block", pane) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Focus shows a pane, switching to its tab.
func Focus(pane string) error {
	_, err := run("focus", "-s", sessionOf(pane), pane)
	return err
}

func run(args ...string) ([]byte, error) {
	return runWithin(context.Background(), args...)
}

// runWithin runs rex, and stops it when the context ends.
func runWithin(ctx context.Context, args ...string) ([]byte, error) {
	// Never start a Rex server: Armada only uses one that runs.
	cmd := proc.Prepare(exec.CommandContext(ctx, "rex", append([]string{"--autostart=false"}, args...)...))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if _, limited := ctx.Deadline(); limited {
		// What rex started may hold its output open when it is stopped.
		cmd.WaitDelay = 100 * time.Millisecond
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("rex %s: %s", strings.Join(args[:min(1, len(args))], " "), strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// Package rex holds the Rex commands Armada calls. In Rex's CLI a tab is a
// window and a pane is a block. Armada keeps no Rex ids: it finds an
// agent's pane by its label.
package rex

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/khueue/armada/internal/jsonfmt"
)

// Self returns the pane Armada runs in, or "" outside Rex.
func Self() string {
	return os.Getenv("REX_BLOCK")
}

// Pane is a pane of a tab.
type Pane struct {
	ID    string
	Label string
}

// Tab is a tab and its panes.
type Tab struct {
	ID    string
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

// Tabs lists the tabs of the Rex session Armada runs in. Where Rex cannot
// tell which session that is, as in a Claude Code background session, it
// lists the tabs of every session. It gives up when the context ends.
func Tabs(ctx context.Context) ([]Tab, error) {
	if out, err := runWithin(ctx, "window", "ls", "--json"); err == nil {
		return tabs(out)
	}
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
		out, err := runWithin(ctx, "window", "ls", "-s", session.SessionID, "--json")
		if err != nil {
			return nil, err
		}
		found, err := tabs(out)
		if err != nil {
			return nil, err
		}
		all = append(all, found...)
	}
	return all, nil
}

func tabs(out []byte) ([]Tab, error) {
	var listing struct {
		Windows []struct {
			WindowID string `json:"window_id"`
			Layers   []struct {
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
		tab := Tab{ID: w.WindowID}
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
		"split", "-b", anchor, "--split=" + direction, "--ratio", strconv.Itoa(ratio),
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
	_, err := run("block", "rename", pane, label)
	return err
}

// Close closes panes. What runs in them is another matter: a pane attached
// to a Claude Code session leaves the session running.
func Close(panes ...string) error {
	if len(panes) == 0 {
		return nil
	}
	_, err := run(append([]string{"block", "close"}, panes...)...)
	return err
}

// Focus shows a pane, switching to its tab.
func Focus(pane string) error {
	_, err := run("focus", pane)
	return err
}

func run(args ...string) ([]byte, error) {
	return runWithin(context.Background(), args...)
}

// runWithin runs rex, and stops it when the context ends.
func runWithin(ctx context.Context, args ...string) ([]byte, error) {
	// Never start a Rex server: Armada only uses one that runs.
	cmd := exec.CommandContext(ctx, "rex", append([]string{"--autostart=false"}, args...)...)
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

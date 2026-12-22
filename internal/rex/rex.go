// Package rex holds the Rex commands Armada calls. In Rex's CLI a tab is a
// window and a pane is a block. Armada keeps no Rex ids: it finds an
// agent's pane by its label.
package rex

import (
	"context"
	"encoding/json"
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
	// Floating is set on a pane that is not in the tab's layout but in a
	// layer over it, as one that Hide has hidden.
	Floating bool
}

// Tab is a tab: its panes, and the Rex session it is in.
type Tab struct {
	Session string
	Panes   []Pane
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
		SessionID string `json:"session_id"`
		Windows   []struct {
			Layers []struct {
				Kind   string `json:"kind"`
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
		tab := Tab{Session: listing.SessionID}
		for _, layer := range w.Layers {
			for _, b := range layer.Blocks {
				tab.Panes = append(tab.Panes, Pane{ID: b.BlockID, Label: b.Label, Floating: layer.Kind == "floating"})
			}
		}
		found = append(found, tab)
	}
	return found, nil
}

// Split adds a pane running the command, in the given direction from the
// anchor pane and taking ratio percent of it, without focusing it. Without
// a command it runs the user's shell. It returns the new pane.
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

// Hide takes a pane of the session out of its tab's layout and minimizes
// it. What runs in it goes on, and Tabs lists it as floating. Rex's command
// line has no command for it, but its API does.
func Hide(session, pane string) error {
	out, err := call(session, "session.float_block", map[string]any{
		"session_id": session, "block_id": pane, "bounds": []float64{0.1, 0.1, 0.5, 0.5},
	})
	if err != nil {
		return err
	}
	var floated struct {
		LayerID string `json:"layer_id"`
	}
	if err := jsonfmt.UnmarshalLenient(out, &floated); err != nil || floated.LayerID == "" {
		return fmt.Errorf("rex api: no layer in %q", strings.TrimSpace(string(out)))
	}
	_, err = call(session, "session.set_layer_state", map[string]any{
		"session_id": session, "layer_id": floated.LayerID, "state": "minimized",
	})
	return err
}

// Move puts a pane of the session, hidden or not, where Split would open a
// new one. What runs in it goes on, and a pane with the focus keeps it.
func Move(session, pane, anchor, direction string, ratio int) error {
	along, side, before := "horizontal", "after", 100-ratio
	if direction == "above" || direction == "below" {
		along = "vertical"
	}
	if direction == "left" || direction == "above" {
		side, before = "before", ratio
	}
	_, err := call(session, "session.move_block", map[string]any{
		"session_id": session, "block_id": pane, "anchor_block_id": anchor,
		"direction": along, "side": side, "ratio": float64(before) / 100, // the share of the part before the border
	})
	return err
}

// call calls a method of Rex's API on the session.
func call(session, method string, args map[string]any) ([]byte, error) {
	data, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	return run("api", "call", "-s", session, method, string(data))
}

// Close closes panes. What runs in them is another matter: a pane attached
// to a Claude Code session leaves the session running, and a shell ends with
// its pane.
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

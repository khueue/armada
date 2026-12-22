// Package rex holds the Rex commands Armada calls. In Rex's CLI a tab is a
// window and a pane is a block. Armada keeps no Rex ids: it finds an
// agent's pane by its label.
package rex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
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
	layout  layout
}

// layout is a part of a tab's layout, as Rex lists it: a pane, or a split
// with a part on either side of its border.
type layout struct {
	BlockID string `json:"block_id"`
	Split   *struct {
		SplitID string `json:"split_id"`
		Before  layout `json:"before"`
		After   layout `json:"after"`
	} `json:"split"`
}

// around returns the smallest part that holds those of the panes that are in
// this one, or "" when none is.
func (l layout) around(panes []string) string {
	if l.Split == nil {
		if slices.Contains(panes, l.BlockID) {
			return l.BlockID
		}
		return ""
	}
	before, after := l.Split.Before.around(panes), l.Split.After.around(panes)
	switch {
	case before == "":
		return after
	case after == "":
		return before
	}
	return l.Split.SplitID
}

// Around returns the smallest part of the tab's layout that holds all of the
// panes, leaving out those that float over it: a pane, or the split they are
// in. It is "" when the layout holds none of them.
func (t Tab) Around(panes ...string) string {
	return t.layout.around(panes)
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
				Layout layout `json:"layout"`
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
			floating := layer.Kind == "floating"
			if !floating {
				tab.layout = layer.Layout
			}
			for _, b := range layer.Blocks {
				tab.Panes = append(tab.Panes, Pane{ID: b.BlockID, Label: b.Label, Floating: floating})
			}
		}
		found = append(found, tab)
	}
	return found, nil
}

// Split adds a pane running the command, in the given direction from the
// anchor pane and taking ratio percent of it, without focusing it. It returns
// the new pane.
func Split(anchor, direction string, ratio int, label, dir string, command ...string) (string, error) {
	args := append([]string{
		"split", "-b", anchor, "--split=" + direction, "--ratio", strconv.Itoa(ratio),
		"--label", label, "--focus=false", "-c", dir, "--json", "--",
	}, command...)
	out, err := run(args...)
	if err != nil {
		return "", err
	}
	return newPane("split", out)
}

// newPane reads the pane a command of Rex says it made.
func newPane(command string, out []byte) (string, error) {
	var created struct {
		BlockIDs []string `json:"block_ids"`
	}
	if err := jsonfmt.UnmarshalLenient(out, &created); err != nil || len(created.BlockIDs) == 0 {
		return "", fmt.Errorf("rex %s: no pane in %q", command, strings.TrimSpace(string(out)))
	}
	return created.BlockIDs[0], nil
}

// OpenShell adds a pane with the user's shell, in the folder, right of a part
// of a tab's layout, a pane or a split: a column as high as that part, which
// gives it ratio percent of its width. It is not focused. It returns the new
// pane. Rex's command line opens panes beside a pane only, but its API does it
// beside a split.
func OpenShell(session, part string, ratio int, label, dir string) (string, error) {
	return openColumn(session, part, ratio, label, map[string]any{"cwd": dir})
}

func openColumn(session, part string, ratio int, label string, options map[string]any) (string, error) {
	out, err := call(session, "session.new_split", map[string]any{
		"session_id": session, "anchor_id": part, "direction": "horizontal", "side": "after", "ratio": before(ratio),
		"layout": map[string]any{"block": map[string]any{
			"flavor": "com.superlogical.terminal.shell", "label": label, "options": options,
		}},
	})
	if err != nil {
		return "", err
	}
	return newPane("api", out)
}

// before turns the percent that the part after a border takes into what Rex's
// API asks for: the share of the part before it.
func before(ratio int) float64 {
	return float64(100-ratio) / 100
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

// Move puts a pane of the session, hidden or not, where OpenShell would open a
// new one. What runs in it goes on, and a pane with the focus keeps it. Rex
// moves a pane beside another pane only, so beside a split it takes the place
// of one opened there for it.
func Move(session, pane, part string, ratio int) error {
	if !strings.HasPrefix(part, "split:") {
		return moveBeside(session, pane, part, ratio)
	}
	// Should this end halfway, the pane goes by itself when its command ends.
	place, err := openColumn(session, part, ratio, "armada", map[string]any{
		"shell": "none", "command": []string{"sleep", "60"},
	})
	if err != nil {
		return err
	}
	return errors.Join(moveBeside(session, pane, place, 50), Close(place))
}

func moveBeside(session, pane, anchor string, ratio int) error {
	_, err := call(session, "session.move_block", map[string]any{
		"session_id": session, "block_id": pane, "anchor_block_id": anchor,
		"direction": "horizontal", "side": "after", "ratio": before(ratio),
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

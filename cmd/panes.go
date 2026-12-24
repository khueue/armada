package cmd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/rex"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/ui"
	"github.com/khueue/armada/internal/voyage"
)

// treeShare is how much of the pane Armada runs in the voyage's panes
// take, in percent, when they open beside it. The user drags the border
// from there.
const treeShare = 80

// paneSep stands between the role and the voyage in a pane's label. Neither
// a role's name nor a voyage's can hold it.
const paneSep = " · "

// paneLabel is how Armada labels, and finds, an agent's pane. The role
// comes first: it tells a voyage's panes apart, also when a narrow pane
// cuts its label short.
func paneLabel(name, agent string) string {
	return agent + paneSep + name
}

// paneParts splits a label as paneLabel makes it into voyage and role. The
// governor's pane is no voyage's: its label names the repo, and is not
// taken apart here.
func paneParts(label string) (name, agent string, ok bool) {
	agent, name, ok = strings.Cut(label, paneSep)
	return name, agent, ok && agent != "" && name != "" && agent != role.Governor
}

// paneOf splits a pane's label into voyage and role, if Armada made it:
// if it names one of the voyages.
func paneOf(label string, voyages []voyage.Voyage) (name, agent string, ok bool) {
	name, agent, ok = paneParts(label)
	return name, agent, ok &&
		slices.ContainsFunc(voyages, func(v voyage.Voyage) bool { return v.Name == name })
}

// panes makes a tab show a pane for every agent of the voyage whose session
// Claude Code lists, each attached to that session, and returns them by
// role.
//
// With beside set, the tab is the one holding that pane: the voyage's panes
// open to its right, and the panes of any other voyage there close, and the
// governor's. Without it, the tab is the one that shows the voyage already,
// and when none does nothing happens.
func panes(root string, v voyage.Voyage, sessions map[string]claude.Session, beside string) (map[string]string, error) {
	shown, err := panesNow(root, v, beside)
	if shown == nil || err != nil {
		return nil, err
	}
	last := "" // the newest pane that is not the admiral's
	agents := v.Roles()
	for _, agent := range agents {
		session, listed := sessions[v.Agents[agent].SessionID]
		pane, has := shown[agent]
		if !has && listed {
			anchor, direction, ratio := place(shown, agents, agent, last, beside)
			pane, err = rex.Split(anchor, direction, ratio, paneLabel(v.Name, agent), v.WorktreePath(root), "claude", "attach", session.ID)
			if err != nil {
				return shown, err
			}
			shown[agent] = pane
			has = true
		}
		if has && agent != role.Admiral {
			last = pane
		}
	}
	if len(shown) == 0 {
		return nil, fmt.Errorf("voyage %s has no running session to show", v.Name)
	}
	return shown, nil
}

// panesNow returns the panes the voyage has, by role, in the tab that
// panes fills, and closes there what does not belong beside them. It
// returns nil when no tab shows the voyage and beside is not set.
func panesNow(root string, v voyage.Voyage, beside string) (map[string]string, error) {
	if beside != "" {
		tab, err := tabWith(context.Background(), beside)
		if err != nil {
			return nil, err
		}
		shown, others, err := sortPanes(root, tab, v.Name)
		if err != nil {
			return nil, err
		}
		return shown, rex.Close(others...)
	}
	tabs, err := rex.Tabs(context.Background())
	if err != nil {
		return nil, err
	}
	for _, tab := range tabs {
		shown, _, err := sortPanes(root, tab, v.Name)
		if err != nil || len(shown) > 0 {
			return shown, err
		}
	}
	return nil, nil
}

// sortPanes finds Armada's panes in the tab: those of the named voyage, by
// role, and the others, which are other voyages' and the governor's. The
// user's own panes are in neither.
func sortPanes(root string, tab rex.Tab, name string) (shown map[string]string, others []string, err error) {
	voyages, err := voyage.Load(root)
	if err != nil {
		return nil, nil, err
	}
	shown = map[string]string{}
	for _, p := range tab.Panes {
		of, agent, ok := paneOf(p.Label, voyages)
		switch {
		case ok && of == name:
			shown[agent] = p.ID
		case ok, p.Label == governorPane(root):
			others = append(others, p.ID)
		}
	}
	return shown, others, nil
}

// errNoTab says that Rex does not show the pane looked for.
var errNoTab = errors.New("no tab holds the pane Armada runs in")

// tabWith returns the tab that holds the pane.
func tabWith(ctx context.Context, pane string) (rex.Tab, error) {
	tabs, err := rex.Tabs(ctx)
	if err != nil {
		return rex.Tab{}, err
	}
	for _, tab := range tabs {
		if tab.Has(pane) {
			return tab, nil
		}
	}
	return rex.Tab{}, errNoTab
}

// labelled returns the panes whose label matches, in whatever tab they are.
func labelled(match func(label string) bool) ([]rex.Pane, error) {
	tabs, err := rex.Tabs(context.Background())
	if err != nil {
		return nil, err
	}
	var found []rex.Pane
	for _, tab := range tabs {
		for _, p := range tab.Panes {
			if match(p.Label) {
				found = append(found, p)
			}
		}
	}
	return found, nil
}

// closeLabelled closes the panes whose label matches.
func closeLabelled(match func(label string) bool) error {
	found, err := labelled(match)
	if err != nil {
		return err
	}
	ids := make([]string, len(found))
	for i, p := range found {
		ids[i] = p.ID
	}
	return rex.Close(ids...)
}

// withRex does something to the panes when there is a rex to ask. Outside
// Rex there may be no panes, and what goes wrong then is nobody's concern.
func withRex(do func() error) error {
	if _, err := exec.LookPath("rex"); err != nil {
		return nil
	}
	if err := do(); err != nil && rex.Self() != "" {
		return err
	}
	return nil
}

// place says where a role's new pane goes. The admiral has the left of the
// voyage's area and the others share the right, top to bottom.
func place(shown map[string]string, agents []string, agent, last, beside string) (anchor, direction string, ratio int) {
	admiral, hasAdmiral := shown[role.Admiral]
	switch {
	case len(shown) == 0:
		return beside, "right", treeShare
	case agent == role.Admiral:
		return anyPane(shown), "left", 50
	case last != "":
		return last, "below", 50
	case later(shown, agents, agent) != "":
		return later(shown, agents, agent), "above", 50
	case hasAdmiral:
		return admiral, "right", 50
	}
	return anyPane(shown), "right", 50
}

// later returns the pane of the first role after the given one that has a
// pane, leaving the admiral out.
func later(shown map[string]string, agents []string, agent string) string {
	for _, r := range agents[max(slices.Index(agents, agent)+1, 1):] {
		if pane, ok := shown[r]; ok {
			return pane
		}
	}
	return ""
}

// anyPane returns the admiral's pane, or else any.
func anyPane(shown map[string]string) string {
	if pane, ok := shown[role.Admiral]; ok {
		return pane
	}
	for _, agent := range slices.Sorted(maps.Keys(shown)) {
		return shown[agent]
	}
	return ""
}

// errNeedRex says that panes are for Rex alone.
var errNeedRex = errors.New("panes need Rex: start Armada in a Rex terminal")

// openVoyage shows the voyage to the right of the pane Armada runs in, in
// place of any other voyage there, and focuses the role's pane, or the
// first pane there is. A quick voyage shows the governor there, which it
// starts or brings back when it does not run.
func openVoyage(root, name, agent string) error {
	if rex.Self() == "" {
		return errNeedRex
	}
	v, err := voyage.Find(root, name)
	if err != nil {
		return err
	}
	// The governor is a quick voyage's agent.
	if v.Quick {
		sessionID, _, err := ensureGovernor(root)
		if err != nil {
			return err
		}
		return showGovernor(root, sessionID)
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return err
	}
	shown, err := panes(root, v, sessions, rex.Self())
	if err != nil {
		return err
	}
	pane, ok := shown[agent]
	if !ok {
		pane = anyPane(shown)
	}
	return rex.Focus(pane)
}

// besideWithin is how long the tree waits for Rex to say what is beside it.
// The next refresh waits for that answer.
var besideWithin = time.Second

// besideTree says what has panes in the tab Armada runs in, whoever opened
// them. When Rex does not answer in time that is nothing: the tree is still
// worth drawing.
func besideTree(root string, views []voyage.View) ui.Beside {
	ctx, cancel := context.WithTimeout(context.Background(), besideWithin)
	defer cancel()
	tab, err := tabWith(ctx, rex.Self())
	if err != nil {
		return ui.Beside{}
	}
	var beside ui.Beside
	names := map[string]bool{}
	for _, p := range tab.Panes {
		if p.Label == governorPane(root) {
			beside.Governor = true
		}
		if name, _, ok := paneParts(p.Label); ok {
			names[name] = true
		}
	}
	for _, v := range views {
		if names[v.Name] {
			beside.Voyages = append(beside.Voyages, v.ID)
		}
	}
	return beside
}

// closePanes closes the agents' panes in the tab Armada runs in, the
// governor's among them. The sessions keep running.
func closePanes(root string) error {
	tab, err := tabWith(context.Background(), rex.Self())
	if errors.Is(err, errNoTab) {
		return nil
	}
	if err != nil {
		return err
	}
	_, mine, err := sortPanes(root, tab, "")
	if err != nil {
		return err
	}
	return rex.Close(mine...)
}

// closeVoyagePanes closes the voyage's panes, in whatever tab they are.
func closeVoyagePanes(name string) error {
	return closeLabelled(func(label string) bool {
		of, _, ok := paneParts(label)
		return ok && of == name
	})
}

// relabelPanes gives the panes of a voyage that changed its name their new
// labels, in whatever tab they are.
func relabelPanes(old, name string) error {
	found, err := labelled(func(label string) bool {
		of, _, ok := paneParts(label)
		return ok && of == old
	})
	if err != nil {
		return err
	}
	for _, p := range found {
		_, agent, _ := paneParts(p.Label)
		if err := rex.Relabel(p.ID, paneLabel(name, agent)); err != nil {
			return err
		}
	}
	return nil
}

// governorPane is the label of the governor's pane. Where a voyage's pane
// names its voyage, the governor's names the repo.
func governorPane(root string) string {
	return paneLabel(filepath.Base(root), role.Governor)
}

// showGovernor shows the governor to the right of the pane Armada runs in,
// in place of any voyage there, and focuses it.
func showGovernor(root, sessionID string) error {
	tab, err := tabWith(context.Background(), rex.Self())
	if err != nil {
		return err
	}
	_, others, err := sortPanes(root, tab, "")
	if err != nil {
		return err
	}
	pane := ""
	for _, p := range tab.Panes {
		if p.Label == governorPane(root) {
			pane = p.ID
		}
	}
	others = slices.DeleteFunc(others, func(id string) bool { return id == pane })
	if err := rex.Close(others...); err != nil {
		return err
	}
	if pane == "" {
		pane, err = rex.Split(rex.Self(), "right", treeShare, governorPane(root), root, "claude", "attach", claude.ShortID(sessionID))
		if err != nil {
			return err
		}
	}
	return rex.Focus(pane)
}

// closeGovernorPanes closes the governor's panes, in whatever tab they are.
func closeGovernorPanes(root string) error {
	return closeLabelled(func(label string) bool { return label == governorPane(root) })
}

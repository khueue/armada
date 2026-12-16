package cmd

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/rex"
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
func paneLabel(name, role string) string {
	return role + paneSep + name
}

// paneParts splits a label as paneLabel makes it into voyage and role. The
// governor's pane is no voyage's: its label names the repo, and is not
// taken apart here.
func paneParts(label string) (name, role string, ok bool) {
	role, name, ok = strings.Cut(label, paneSep)
	return name, role, ok && role != "" && name != "" && role != governorRole
}

// paneOf splits a pane's label into voyage and role, if Armada made it:
// if it names one of the voyages.
func paneOf(label string, voyages []voyage.Voyage) (name, role string, ok bool) {
	name, role, ok = paneParts(label)
	return name, role, ok &&
		slices.ContainsFunc(voyages, func(m voyage.Voyage) bool { return m.Name == name })
}

// panes makes a tab show a pane for every agent of the voyage whose session
// Claude Code lists, each attached to that session, and returns them by
// role.
//
// With beside set, the tab is the one holding that pane: the voyage's panes
// open to its right, and the panes of any other voyage there close, and the
// governor's. Without it, the tab is the one that shows the voyage already,
// and when none does nothing happens.
func panes(root string, m voyage.Voyage, sessions map[string]claude.Session, beside string) (map[string]string, error) {
	voyages, err := voyage.Load(root)
	if err != nil {
		return nil, err
	}
	tabs, err := rex.Tabs()
	if err != nil {
		return nil, err
	}
	shown := map[string]string{}
	found := false
	for _, tab := range tabs {
		if beside != "" && !tab.Has(beside) {
			continue
		}
		var others []string
		for _, p := range tab.Panes {
			name, role, ok := paneOf(p.Label, voyages)
			switch {
			case ok && name == m.Name:
				shown[role] = p.ID
			case ok, p.Label == governorPane(root):
				others = append(others, p.ID)
			}
		}
		if beside != "" {
			if err := rex.Close(others...); err != nil {
				return nil, err
			}
			found = true
			break
		}
		if len(shown) > 0 {
			found = true
			break
		}
	}
	if !found {
		if beside != "" {
			return nil, fmt.Errorf("no tab holds the pane Armada runs in")
		}
		return nil, nil
	}

	worktree := filepath.Join(root, m.Worktree)
	last := "" // the newest pane that is not the admiral's
	roles := m.Roles()
	for _, role := range roles {
		session, listed := sessions[m.Agents[role].SessionID]
		pane, has := shown[role]
		if !has && listed {
			anchor, direction, ratio := place(shown, roles, role, last, beside)
			pane, err = rex.Split(anchor, direction, ratio, paneLabel(m.Name, role), worktree, "claude", "attach", session.ID)
			if err != nil {
				return shown, err
			}
			shown[role] = pane
			has = true
		}
		if has && role != "admiral" {
			last = pane
		}
	}
	if len(shown) == 0 {
		return nil, fmt.Errorf("voyage %s has no running session to show", m.Name)
	}
	return shown, nil
}

// place says where a role's new pane goes. The admiral has the left of the
// voyage's area and the others share the right, top to bottom.
func place(shown map[string]string, roles []string, role, last, beside string) (anchor, direction string, ratio int) {
	admiral, hasAdmiral := shown["admiral"]
	switch {
	case len(shown) == 0:
		return beside, "right", treeShare
	case role == "admiral":
		return anyPane(shown), "left", 50
	case last != "":
		return last, "below", 50
	case later(shown, roles, role) != "":
		return later(shown, roles, role), "above", 50
	case hasAdmiral:
		return admiral, "right", 50
	}
	return anyPane(shown), "right", 50
}

// later returns the pane of the first role after the given one that has a
// pane, leaving the admiral out.
func later(shown map[string]string, roles []string, role string) string {
	for _, r := range roles[max(slices.Index(roles, role)+1, 1):] {
		if pane, ok := shown[r]; ok {
			return pane
		}
	}
	return ""
}

// anyPane returns the admiral's pane, or else any.
func anyPane(shown map[string]string) string {
	if pane, ok := shown["admiral"]; ok {
		return pane
	}
	for _, role := range slices.Sorted(maps.Keys(shown)) {
		return shown[role]
	}
	return ""
}

// openVoyage shows the voyage to the right of the pane Armada runs in, in
// place of any other voyage there, and focuses the role's pane, or the
// first pane there is.
func openVoyage(root, name, role string) error {
	if rex.Self() == "" {
		return fmt.Errorf("panes need Rex: start Armada in a Rex terminal")
	}
	m, err := voyage.Find(root, name)
	if err != nil {
		return err
	}
	sessions, err := claude.Sessions()
	if err != nil {
		return err
	}
	shown, err := panes(root, m, sessions, rex.Self())
	if err != nil {
		return err
	}
	pane, ok := shown[role]
	if !ok {
		pane = anyPane(shown)
	}
	return rex.Focus(pane)
}

// closePanes closes the agents' panes in the tab Armada runs in, the
// governor's among them. The sessions keep running.
func closePanes(root string) error {
	voyages, err := voyage.Load(root)
	if err != nil {
		return err
	}
	tabs, err := rex.Tabs()
	if err != nil {
		return err
	}
	for _, tab := range tabs {
		if !tab.Has(rex.Self()) {
			continue
		}
		var mine []string
		for _, p := range tab.Panes {
			if _, _, ok := paneOf(p.Label, voyages); ok || p.Label == governorPane(root) {
				mine = append(mine, p.ID)
			}
		}
		return rex.Close(mine...)
	}
	return nil
}

// closeVoyagePanes closes the voyage's panes, in whatever tab they are.
func closeVoyagePanes(name string) error {
	tabs, err := rex.Tabs()
	if err != nil {
		return err
	}
	var mine []string
	for _, tab := range tabs {
		for _, p := range tab.Panes {
			if n, _, ok := paneParts(p.Label); ok && n == name {
				mine = append(mine, p.ID)
			}
		}
	}
	return rex.Close(mine...)
}

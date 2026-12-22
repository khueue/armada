package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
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

// shellShare is how much of the voyage's space its shell takes, in percent,
// when it opens. That too is the user's to drag, and to balance, from there.
const shellShare = 30

// paneSep stands between the role and the voyage in a pane's label. Neither
// a role's name nor a voyage's can hold it.
const paneSep = " · "

// paneLabel is how Armada labels, and finds, an agent's pane. The role
// comes first: it tells a voyage's panes apart, also when a narrow pane
// cuts its label short.
func paneLabel(name, agent string) string {
	return agent + paneSep + name
}

// shellLabel is the label of a voyage's shell. It ends on the repo's mark:
// a voyage of another repo may have the same name, and what runs in its shell
// is not this repo's to end.
func shellLabel(root, name string) string {
	return paneLabel(name, role.Shell) + paneSep + repoMark(root)
}

// repoMark tells the repo from every other, also from one whose folder has
// the same name: it is made of the path of the main checkout.
func repoMark(root string) string {
	sum := sha256.Sum256([]byte(root))
	return hex.EncodeToString(sum[:4])
}

// paneParts splits a label as paneLabel or shellLabel makes it into voyage
// and role. A shell without the repo's mark is another repo's, or the user's.
// The governor's pane is no voyage's: its label names the repo, and is not
// taken apart here.
func paneParts(root, label string) (name, agent string, ok bool) {
	agent, name, ok = strings.Cut(label, paneSep)
	if agent == role.Shell {
		name, ok = strings.CutSuffix(name, paneSep+repoMark(root))
	}
	return name, agent, ok && agent != "" && name != "" && agent != role.Governor
}

// paneOf splits a pane's label into voyage and role, if Armada made it:
// if it names one of the voyages.
func paneOf(root, label string, voyages []voyage.Voyage) (name, agent string, ok bool) {
	name, agent, ok = paneParts(root, label)
	return name, agent, ok &&
		slices.ContainsFunc(voyages, func(v voyage.Voyage) bool { return v.Name == name })
}

// ownerOf tells whose pane has the label, if Armada made it, and whose role
// in it is: a voyage by its name, and the governor by the label of its pane,
// which no voyage can be named. The shell of either has role.Shell.
func ownerOf(root, label string, voyages []voyage.Voyage) (owner, agent string, ok bool) {
	switch label {
	case governorPane(root):
		return governorPane(root), role.Governor, true
	case governorShell(root):
		return governorPane(root), role.Shell, true
	}
	return paneOf(root, label, voyages)
}

// panes makes a tab show a pane for every agent of the voyage whose session
// Claude Code lists, each attached to that session, and returns them by
// role.
//
// With beside set, the tab is the one holding that pane: the voyage's panes
// open to its right, its shell comes back when it is hidden, and the panes of
// any other voyage there make room, and the governor's. Without it, the tab
// is the one that shows the voyage already, and when none does nothing
// happens.
func panes(root string, v voyage.Voyage, sessions map[string]claude.Session, beside string) (map[string]string, error) {
	a, err := panesNow(root, v, beside)
	if a.shown == nil || err != nil {
		return nil, err
	}
	last := "" // the newest pane that is not the admiral's
	agents := v.Roles()
	for _, agent := range agents {
		session, listed := sessions[v.Agents[agent].SessionID]
		pane, has := a.shown[agent]
		if !has && listed {
			anchor, direction, ratio := place(a.shown, agents, agent, last, beside)
			pane, err = rex.Split(anchor, direction, ratio, paneLabel(v.Name, agent), v.WorktreePath(root), "claude", "attach", session.ID)
			if err != nil {
				return a.shown, err
			}
			a.shown[agent] = pane
			has = true
		}
		if has && agent != role.Admiral {
			last = pane
		}
	}
	if !a.hasAgent() {
		return nil, fmt.Errorf("voyage %s has no running session to show", v.Name)
	}
	return a.shown, a.putBack()
}

// area is what a tab shows of a voyage, or of the governor.
type area struct {
	session string            // the Rex session the tab is in
	shown   map[string]string // its panes by role, with its shell among them
	hidden  string            // its shell, when that is to be put among them
	agents  []string          // the agents' panes of others there
	shells  []string          // the shells of others there
}

// hasAgent says whether an agent's pane is shown, and not a shell alone.
func (a area) hasAgent() bool {
	_, shell := a.shown[role.Shell]
	return len(a.shown) > 1 || len(a.shown) == 1 && !shell
}

// makeRoom closes the agents' panes of others, whose sessions go on, and
// hides their shells, as what runs in a shell ends with its pane. The shells
// go last: in a tab that is not the active one, Rex shows a hidden pane again
// when a pane that had the focus after it closes.
func (a area) makeRoom() error {
	if err := rex.Close(a.agents...); err != nil {
		return err
	}
	for _, shell := range a.shells {
		if err := rex.Hide(a.session, shell); err != nil {
			return err
		}
	}
	return nil
}

// putBack puts the shell among the panes shown, when it is to be.
func (a *area) putBack() error {
	if a.hidden == "" {
		return nil
	}
	part, ratio, err := a.leftOfShell()
	if err != nil {
		return err
	}
	if err := rex.Move(a.session, a.hidden, part, ratio); err != nil {
		return err
	}
	a.shown[role.Shell], a.hidden = a.hidden, ""
	return nil
}

// leftOfShell says what the shell goes right of, and how much of that it
// takes: the smallest part of the tab that holds all that is shown, so that it
// is a column as high as that, or the pane Armada runs in when nothing is.
// Rex is asked for the layout anew, as panes have opened and closed since it
// was read.
func (a area) leftOfShell() (part string, ratio int, err error) {
	switch len(a.shown) {
	case 0:
		return rex.Self(), treeShare, nil
	case 1:
		return anyPane(a.shown), shellShare, nil
	}
	tab, err := tabWith(context.Background(), anyPane(a.shown))
	if err != nil {
		return "", 0, err
	}
	part = tab.Around(slices.Collect(maps.Values(a.shown))...)
	if part == "" { // they all float
		part = anyPane(a.shown)
	}
	return part, shellShare, nil
}

// panesNow returns what is shown of the voyage in the tab that panes fills,
// and makes room there. It shows nothing when no tab has an agent's pane of
// the voyage and beside is not set: a shell alone draws no agents to it.
func panesNow(root string, v voyage.Voyage, beside string) (area, error) {
	if beside != "" {
		return roomFor(root, v.Name, shellLabel(root, v.Name), beside)
	}
	tabs, err := rex.Tabs(context.Background())
	if err != nil {
		return area{}, err
	}
	for _, tab := range tabs {
		a, err := sortPanes(root, tab, v.Name)
		if err != nil || a.hasAgent() {
			return a, err
		}
	}
	return area{}, nil
}

// roomFor makes room for the owner's panes in the tab that holds the pane
// beside, and returns what is shown of it there, with its shell when that is
// hidden, in whatever tab of the session.
func roomFor(root, owner, shell, beside string) (area, error) {
	tabs, err := rex.Tabs(context.Background())
	if err != nil {
		return area{}, err
	}
	tab, err := holding(tabs, beside)
	if err != nil {
		return area{}, err
	}
	a, err := sortPanes(root, tab, owner)
	if err != nil {
		return area{}, err
	}
	for _, t := range tabs {
		for _, p := range t.Panes {
			if a.shown[role.Shell] == "" && t.Session == tab.Session && p.Floating && p.Label == shell {
				a.hidden = p.ID
			}
		}
	}
	return a, a.makeRoom()
}

// sortPanes finds Armada's panes in the tab: those of the owner, a voyage or
// the governor, by role, and those of others. The user's own panes are in
// neither, nor is a hidden shell, which shows nothing, nor the pane Armada
// runs in, which may be a voyage's shell.
func sortPanes(root string, tab rex.Tab, owner string) (area, error) {
	voyages, err := voyage.Load(root)
	if err != nil {
		return area{}, err
	}
	a := area{session: tab.Session, shown: map[string]string{}}
	for _, p := range tab.Panes {
		of, agent, ok := ownerOf(root, p.Label, voyages)
		switch {
		case !ok || p.ID == rex.Self() || agent == role.Shell && p.Floating:
		case of == owner:
			a.shown[agent] = p.ID
		case agent == role.Shell:
			a.shells = append(a.shells, p.ID)
		default:
			a.agents = append(a.agents, p.ID)
		}
	}
	return a, nil
}

// errNoTab says that Rex does not show the pane looked for.
var errNoTab = errors.New("no tab holds the pane Armada runs in")

// tabWith returns the tab that holds the pane.
func tabWith(ctx context.Context, pane string) (rex.Tab, error) {
	tabs, err := rex.Tabs(ctx)
	if err != nil {
		return rex.Tab{}, err
	}
	return holding(tabs, pane)
}

// holding returns the one of the tabs that holds the pane.
func holding(tabs []rex.Tab, pane string) (rex.Tab, error) {
	for _, tab := range tabs {
		if tab.Has(pane) {
			return tab, nil
		}
	}
	return rex.Tab{}, errNoTab
}

// matcher says whether a label is that of a pane looked for, and whose role
// the pane has: role.Shell for a shell.
type matcher func(label string) (agent string, ok bool)

// labelled returns the panes that match, in whatever tab they are.
func labelled(match matcher) ([]rex.Pane, error) {
	tabs, err := rex.Tabs(context.Background())
	if err != nil {
		return nil, err
	}
	var found []rex.Pane
	for _, tab := range tabs {
		for _, p := range tab.Panes {
			if _, ok := match(p.Label); ok {
				found = append(found, p)
			}
		}
	}
	return found, nil
}

// putAway closes the agents' panes that match, in whatever tab they are, and
// hides the shell among them, last as makeRoom does: what runs in it goes on.
func putAway(match matcher) error {
	tabs, err := rex.Tabs(context.Background())
	if err != nil {
		return err
	}
	var agents []string
	var shells []area
	for _, tab := range tabs {
		a := area{session: tab.Session}
		for _, p := range tab.Panes {
			agent, ok := match(p.Label)
			switch {
			case !ok:
			case agent != role.Shell:
				agents = append(agents, p.ID)
			case !p.Floating:
				a.shells = append(a.shells, p.ID)
			}
		}
		shells = append(shells, a)
	}
	if err := rex.Close(agents...); err != nil {
		return err
	}
	for _, a := range shells {
		if err := a.makeRoom(); err != nil {
			return err
		}
	}
	return nil
}

// endPanes closes the panes that match, in whatever tab they are, and the
// shell among them, hidden or not: what runs in it ends. When that is the
// pane this runs in, which would end this too, it is left and own is set: it
// is the caller's to close, last.
func endPanes(match matcher) (own bool, err error) {
	found, err := labelled(match)
	if err != nil {
		return false, err
	}
	var ids []string
	for _, p := range found {
		if p.ID == rex.Self() {
			own = true
			continue
		}
		ids = append(ids, p.ID)
	}
	return own, rex.Close(ids...)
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

// place says where an agent's new pane goes. The admiral has the left of the
// voyage's area and the others share the right, top to bottom. The shell is
// right of them all: beside it alone the first pane, the governor's too, goes
// left, and the others go beside panes that are left of it.
func place(shown map[string]string, agents []string, agent, last, beside string) (anchor, direction string, ratio int) {
	admiral, hasAdmiral := shown[role.Admiral]
	switch {
	case len(shown) == 0:
		return beside, "right", treeShare
	case len(shown) == 1 && shown[role.Shell] != "":
		return shown[role.Shell], "left", 100 - shellShare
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

// anyPane returns the admiral's pane, or else any, a shell last.
func anyPane(shown map[string]string) string {
	if pane, ok := shown[role.Admiral]; ok {
		return pane
	}
	for _, agent := range slices.Sorted(maps.Keys(shown)) {
		if agent != role.Shell {
			return shown[agent]
		}
	}
	return shown[role.Shell]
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
		name, agent, ok := paneParts(root, p.Label)
		switch {
		case p.ID == rex.Self():
		case p.Label == governorPane(root), p.Label == governorShell(root) && !p.Floating:
			beside.Governor = true
		case ok && (agent != role.Shell || !p.Floating): // a hidden shell shows nothing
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
// governor's among them, and hides the shells there. The sessions keep
// running, and so does what runs in the shells.
func closePanes(root string) error {
	tab, err := tabWith(context.Background(), rex.Self())
	if errors.Is(err, errNoTab) {
		return nil
	}
	if err != nil {
		return err
	}
	a, err := sortPanes(root, tab, "")
	if err != nil {
		return err
	}
	return a.makeRoom()
}

// voyagePanes matches the panes of the voyage.
func voyagePanes(root, name string) matcher {
	return func(label string) (string, bool) {
		of, agent, ok := paneParts(root, label)
		return agent, ok && of == name
	}
}

// openShell shows the voyage's shell right of its panes beside the tree, or
// with no name the governor's, and focuses it: the one it has, brought back
// when it is hidden, or else a new one, in the voyage's worktree or the main
// checkout. It starts no agent, and leaves the voyage in the state it is in.
func openShell(root, name string) error {
	if rex.Self() == "" {
		return errNeedRex
	}
	owner, label, dir := governorPane(root), governorShell(root), root
	if name != "" {
		v, err := voyage.Find(root, name)
		if err != nil {
			return err
		}
		// An archive under way is waited for: it ends the shell there is
		// first, and records that the voyage is archived last.
		unlock, err := v.LockAgent(role.Shell)
		if err != nil {
			return err
		}
		defer unlock()
		if err := voyage.CheckWorktree(v.Name, v.State, v.Quick); err != nil {
			return err
		}
		owner, label, dir = name, shellLabel(root, name), v.WorktreePath(root)
		if _, err := os.Stat(dir); err != nil {
			return fmt.Errorf("the worktree of voyage %s is gone from the disk: %s", name, dir)
		}
	}
	a, err := roomFor(root, owner, label, rex.Self())
	if err != nil {
		return err
	}
	if err := a.putBack(); err != nil {
		return err
	}
	pane, has := a.shown[role.Shell]
	if !has {
		part, ratio, err := a.leftOfShell()
		if err != nil {
			return err
		}
		if pane, err = rex.OpenShell(a.session, part, ratio, label, dir); err != nil {
			return err
		}
	}
	return rex.Focus(pane)
}

// hasShell says whether the voyage has a shell, hidden or not.
func hasShell(root, name string) (bool, error) {
	has := false
	err := withRex(func() error {
		found, err := labelled(func(label string) (string, bool) { return role.Shell, label == shellLabel(root, name) })
		has = len(found) > 0
		return err
	})
	return has, err
}

// relabelPanes gives the panes of a voyage that changed its name their new
// labels, in whatever tab they are.
func relabelPanes(root, old, name string) error {
	found, err := labelled(voyagePanes(root, old))
	if err != nil {
		return err
	}
	for _, p := range found {
		_, agent, _ := paneParts(root, p.Label)
		label := paneLabel(name, agent)
		if agent == role.Shell {
			label = shellLabel(root, name)
		}
		if err := rex.Relabel(p.ID, label); err != nil {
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

// governorShell is the label of the governor's shell, with the repo's mark as
// a voyage's has. It is found by the whole of it, as the governor's pane is.
func governorShell(root string) string {
	return governorPane(root) + paneSep + role.Shell + paneSep + repoMark(root)
}

// governorPanes matches the governor's pane and its shell.
func governorPanes(root string) matcher {
	return func(label string) (string, bool) {
		_, agent, ok := ownerOf(root, label, nil)
		return agent, ok
	}
}

// showGovernor shows the governor to the right of the pane Armada runs in,
// in place of any voyage there, with its shell when that is hidden, and
// focuses the governor.
func showGovernor(root, sessionID string) error {
	a, err := roomFor(root, governorPane(root), governorShell(root), rex.Self())
	if err != nil {
		return err
	}
	pane, has := a.shown[role.Governor]
	if !has {
		anchor, direction, ratio := place(a.shown, nil, role.Governor, "", rex.Self())
		pane, err = rex.Split(anchor, direction, ratio, governorPane(root), root, "claude", "attach", claude.ShortID(sessionID))
		if err != nil {
			return err
		}
		a.shown[role.Governor] = pane
	}
	if err := a.putBack(); err != nil {
		return err
	}
	return rex.Focus(pane)
}

// Package ui draws the tree of voyages and agents.
package ui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/khueue/armada/internal/voyage"
)

var (
	voyageStyle  = lipgloss.NewStyle().Bold(true)
	dimStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	workingStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("117"))
	needsStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("215")).Bold(true)
	doneStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	shownStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("177")).Bold(true)
)

// look is the styles a line is drawn with.
type look struct {
	plain, voyage, dim, working, needs, shown lipgloss.Style
}

var (
	// treeLook draws the lines of the tree.
	treeLook = look{lipgloss.NewStyle(), voyageStyle, dimStyle, workingStyle, needsStyle, shownStyle}
	// barLook draws the selected line: every piece of it carries the
	// bar's background, and the dim ones are lighter, to be read on it.
	barLook = treeLook.on(lipgloss.Color("238"))
)

// on returns the look over a background.
func (l look) on(bg color.Color) look {
	return look{
		plain:   l.plain.Foreground(lipgloss.Color("255")).Background(bg),
		voyage:  l.voyage.Foreground(lipgloss.Color("255")).Background(bg),
		dim:     l.dim.Foreground(lipgloss.Color("247")).Background(bg),
		working: l.working.Background(bg),
		needs:   l.needs.Background(bg),
		shown:   l.shown.Background(bg),
	}
}

// state returns the style of an agent's state.
func (l look) state(state string) lipgloss.Style {
	switch state {
	case voyage.Working:
		return l.working
	case voyage.Waiting:
		return l.needs
	case voyage.NotStarted, voyage.Stopped:
		return l.dim
	}
	return l.plain
}

// mark is the sign before an agent's state, which tells the states apart
// without their colours.
func mark(state string) string {
	switch state {
	case voyage.Working:
		return "●"
	case voyage.Waiting:
		return "◆"
	case voyage.Stopped:
		return "■"
	}
	return "○"
}

// kind is what a line of the tree stands for.
type kind int

const (
	plainRow    kind = iota // a section's heading or an empty line: it cannot be selected
	governorRow             // the governor
	voyageRow               // a voyage
	agentRow                // an agent of a voyage
	foldRow                 // the heading of archived voyages that fold: Enter folds them or shows them
)

// spot tells a line of the tree from the others, also after the tree has
// changed: by the voyage's id, which stays when the voyage is renamed, and
// the agent's role.
type spot struct {
	kind kind
	id   string
	role string
}

// row is one line of the tree.
type row struct {
	spot
	text string
	lit  string // the line as the selected one, on the selection's bar

	voyage voyage.View      // on a voyage's line and its agents'
	agent  voyage.AgentView // on an agent's line
}

// selectable says whether the line can be selected.
func (r row) selectable() bool {
	return r.kind != plainRow
}

// outer says whether up and down stop on the line from outside a voyage:
// the governor's, a voyage's and the fold heading. An agent's line is
// reached only from its voyage's, with right.
func (r row) outer() bool {
	return r.selectable() && r.kind != agentRow
}

// foldOver is how many archived voyages the screen shows before it folds
// them into their heading.
const foldOver = 9

// folding is what becomes of more archived voyages than foldOver.
type folding int

const (
	foldNever folding = iota // they are shown like fewer are
	foldShut                 // their heading stands for them
	foldOpen                 // they are shown, under a heading that folds them
)

// Fleet is what the tree shows: the repo's governor, when there is one to
// show, over the voyages.
type Fleet struct {
	// Fresh is set for a repo that has no fleet yet. The screen then shows
	// Welcome, which says what setting one up writes, and asks before it
	// does.
	Fresh   bool
	Welcome string
	// Stale is set when the build that draws the screen is no longer the
	// one installed: a new one was put in its place.
	Stale bool

	Governor *voyage.AgentView
	Voyages  []voyage.View

	Beside Beside
}

// Beside is what has panes beside the tree.
type Beside struct {
	Governor bool
	Voyages  []string // by id
}

// gutterWidth is how far the screen sets the governor, the voyages and the
// agents in from the headings. The mark of what is shown beside the tree
// stands there.
const gutterWidth = 2

// gutter is what the screen draws before a line: the mark, in a colour of
// its own, or the room for it. A heading has neither.
func (b Beside) gutter(r row, l look) string {
	shown := false
	switch r.kind {
	case plainRow, foldRow:
		return ""
	case governorRow:
		shown = b.Governor
	case voyageRow:
		shown = slices.Contains(b.Voyages, r.id)
	}
	if shown {
		return l.shown.Render("▸ ")
	}
	return l.plain.Render(strings.Repeat(" ", gutterWidth))
}

// governorTitle is what the governor's line reads, in lower case as the
// agents' roles are, and bold as a voyage's name is.
const governorTitle = "governor"

// oldGuide is what the governor's line says when its guide has changed
// since its session read it.
const oldGuide = "old guide"

// governorLine is the governor's line: its name stands where a voyage's
// does, and its state lines up with the agents'.
func governorLine(g voyage.AgentView, d *details, now time.Time, l look) string {
	text := l.voyage.Render(fmt.Sprintf("%-15s  ", governorTitle)) +
		l.state(g.State).Render(mark(g.State)+" "+g.State)
	if in, ok := d.since(governorKey, now); ok {
		text += l.dim.Render("  " + age(in))
	}
	if g.OldGuide {
		text += l.plain.Render("  " + oldGuide)
	}
	return text + unread(g, l)
}

// unread is the mark for an agent's unread letters and how many they are,
// or nothing when it has none.
func unread(a voyage.AgentView, l look) string {
	if a.Unread == 0 {
		return ""
	}
	return l.plain.Render(fmt.Sprintf("  ✉ %d", a.Unread))
}

// layout lays the fleet out as a tree: the governor's line when there is
// one, then a line per voyage with its agents under it, and in verbose mode
// its details between them. The open and paused
// voyages that changed today come first, under "TODAY", and the other ones
// under "OLDER", in the order they are given, parted by empty lines. The
// archived voyages come last, under "ARCHIVED", a line each, the one
// archived last first.
func layout(governor *voyage.AgentView, views []voyage.View, d *details, now time.Time, fold folding) []row {
	nameWidth := 0
	var today, older, archived []voyage.View
	for _, v := range views {
		nameWidth = max(nameWidth, len(v.Name))
		switch {
		case v.State == voyage.Archived:
			archived = append(archived, v)
		case sameDay(v.Active, now):
			today = append(today, v)
		default:
			older = append(older, v)
		}
	}
	slices.SortStableFunc(archived, func(a, b voyage.View) int { return b.Active.Compare(a.Active) })

	var rows []row
	// add adds lines under an empty one, unless they are the first.
	add := func(more ...row) {
		if len(rows) > 0 {
			rows = append(rows, row{})
		}
		rows = append(rows, more...)
	}
	if governor != nil {
		add(row{
			kind: governorRow,
			text: governorLine(*governor, d, now, treeLook),
			lit:  governorLine(*governor, d, now, barLook),
		})
	}
	for _, section := range []struct {
		title   string
		voyages []voyage.View
	}{{"TODAY", today}, {"OLDER", older}} {
		for i, v := range section.voyages {
			lines := voyageRows(v, nameWidth, d, now)
			if i == 0 {
				lines = slices.Insert(lines, 0, row{text: dimStyle.Render(section.title)})
			}
			add(lines...)
		}
	}
	if len(archived) == 0 {
		return rows
	}
	heading := row{text: dimStyle.Render("ARCHIVED")}
	if fold != foldNever && len(archived) > foldOver {
		title := fmt.Sprintf("ARCHIVED (%d)", len(archived))
		heading = row{kind: foldRow, text: treeLook.dim.Render(title), lit: barLook.dim.Render(title)}
		if fold == foldShut {
			archived = nil
		}
	}
	add(heading)
	for _, v := range archived {
		rows = append(rows, voyageRows(v, nameWidth, d, now)...)
	}
	return rows
}

// sameDay says whether two times are on the same day, here.
func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Local().Date()
	by, bm, bd := b.Local().Date()
	return ay == by && am == bm && ad == bd
}

// voyageRows are a voyage's line, its details in verbose mode and, while it
// is open, the lines of its agents that have started, or that a letter waits
// for, which hang off it. A quick voyage has none: the governor is its agent.
func voyageRows(v voyage.View, nameWidth int, d *details, now time.Time) []row {
	rows := []row{{
		kind: voyageRow, id: v.ID,
		text:   voyageLine(v, nameWidth, treeLook),
		lit:    voyageLine(v, nameWidth, barLook),
		voyage: v,
	}}
	var agents []voyage.AgentView
	if v.State != voyage.Paused && v.State != voyage.Archived && !v.Quick {
		for _, a := range v.Agents {
			if a.State != voyage.NotStarted || a.Unread > 0 {
				agents = append(agents, a)
			}
		}
	}
	rows = append(rows, detailRows(v, d, len(agents) > 0, now)...)
	for i, a := range agents {
		branch := "├─ "
		if i == len(agents)-1 {
			branch = "└─ "
		}
		rows = append(rows, row{
			kind: agentRow, id: v.ID, role: a.Role,
			text:   branchLine(a, branch, d, agentKey(v.ID, a.Role), now, treeLook),
			lit:    branchLine(a, branch, d, agentKey(v.ID, a.Role), now, barLook),
			voyage: v,
			agent:  a,
		})
	}
	return rows
}

// voyageLine is a voyage's own line: its title, and in a column after the
// names its pull request when it has one, or after the title where that is
// longer, as a quick voyage's may be. A paused voyage's says "paused" there
// instead, and nothing else. An archived voyage's is all dim.
func voyageLine(v voyage.View, nameWidth int, l look) string {
	name, more := title(v), ""
	switch {
	case v.State == voyage.Paused:
		more = "  " + voyage.Paused
	case v.PR != 0:
		more = "  " + prText(v.PR)
	}
	if more != "" {
		name = fmt.Sprintf("%-*s", nameWidth, name)
	}
	if v.State == voyage.Archived {
		return l.dim.Render(name + more)
	}
	text := l.voyage.Render(name)
	if v.Quick {
		text = l.voyage.Render(v.Name) + l.dim.Render(strings.TrimPrefix(name, v.Name))
	}
	if more != "" {
		text += l.dim.Render(more)
	}
	return text
}

// Marks after a quick voyage's name.
const (
	quickMark    = " · quick"
	onBranchMark = " · on its branch"
)

// title is a voyage's name as its line reads it. A quick voyage's says so,
// and while it has not landed that it waits on its branch.
func title(v voyage.View) string {
	switch {
	case !v.Quick:
		return v.Name
	case v.OnBranch:
		return v.Name + quickMark + onBranchMark
	}
	return v.Name + quickMark
}

// branchLine is an agent's line, on its branch off the voyage's. An agent
// at work says for how long; in verbose mode every agent says how long it
// has been in its state, where that is known.
func branchLine(a voyage.AgentView, branch string, d *details, key string, now time.Time, l look) string {
	text := l.dim.Render(branch) + l.plain.Render(fmt.Sprintf("%-12s  ", a.Role)) +
		l.state(a.State).Render(mark(a.State)+" "+a.State)
	if in, ok := d.since(key, now); ok {
		text += l.dim.Render("  " + age(in))
	} else if !a.Since.IsZero() {
		text += l.dim.Render("  " + age(now.Sub(a.Since)))
	}
	return text + unread(a, l)
}

// Plain renders the tree for "armada status": without a selection, and without
// the gutter, as nothing is shown beside it.
func Plain(f Fleet, now time.Time) string {
	var b strings.Builder
	for _, r := range layout(f.Governor, f.Voyages, nil, now, foldNever) {
		b.WriteString(r.text)
		b.WriteString("\n")
	}
	if len(f.Voyages) == 0 {
		if f.Governor != nil {
			b.WriteString("\n")
		}
		b.WriteString("No voyages.\n")
	}
	return b.String()
}

// prText is a pull request as the tree shows it and the filter finds it, or
// nothing when there is none.
func prText(pr int) string {
	if pr == 0 {
		return ""
	}
	return fmt.Sprintf("PR #%d", pr)
}

func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

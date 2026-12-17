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
)

// look is the styles a line is drawn with.
type look struct {
	plain, voyage, dim, working, needs lipgloss.Style
}

var (
	// treeLook draws the lines of the tree.
	treeLook = look{lipgloss.NewStyle(), voyageStyle, dimStyle, workingStyle, needsStyle}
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
		return "!"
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
	foldRow                 // the heading of closed voyages that fold: Enter folds them or shows them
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

// foldOver is how many closed voyages the screen shows before it folds
// them into their heading.
const foldOver = 9

// folding is what becomes of more closed voyages than foldOver.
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

// gutter is what the screen draws before a line: the mark, in the colour of
// the name it stands before, or the room for it. A heading has neither.
func (b Beside) gutter(r row, l look) string {
	style, shown := l.plain, false
	switch r.kind {
	case plainRow, foldRow:
		return ""
	case governorRow:
		shown = b.Governor
	case voyageRow:
		style, shown = l.voyage, slices.Contains(b.Voyages, r.id)
		if r.voyage.Closed {
			style = l.dim
		}
	}
	if shown {
		return style.Render("▸ ")
	}
	return l.plain.Render(strings.Repeat(" ", gutterWidth))
}

// governorTitle is what the governor's line reads, in lower case as the
// agents' roles are. The dash before it tells it from a voyage.
const governorTitle = "governor"

// oldGuide is what the governor's line says when its guide has changed
// since its session read it.
const oldGuide = "old guide"

// governorBranch leads the governor's line. It is as wide as an agent's
// branch, but hangs off nothing.
const governorBranch = "── "

// governorLine is the governor's line: it looks as an agent's does, and its
// name and state line up with theirs.
func governorLine(g voyage.AgentView, l look) string {
	text := l.dim.Render(governorBranch) + l.plain.Render(fmt.Sprintf("%-12s  ", governorTitle)) +
		l.state(g.State).Render(mark(g.State)+" "+g.State)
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
// one, then a line per voyage with its agents under it. The open voyages
// that changed today come first, under "TODAY", and the other open ones
// under "OLDER", in the order they are given, parted by empty lines. The
// closed voyages come last, under "CLOSED", a line each, the one closed last
// first.
func layout(governor *voyage.AgentView, views []voyage.View, now time.Time, fold folding) []row {
	nameWidth := 0
	var today, older, closed []voyage.View
	for _, v := range views {
		nameWidth = max(nameWidth, len(v.Name))
		switch {
		case v.Closed:
			closed = append(closed, v)
		case sameDay(v.Active, now):
			today = append(today, v)
		default:
			older = append(older, v)
		}
	}
	slices.SortStableFunc(closed, func(a, b voyage.View) int { return b.Active.Compare(a.Active) })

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
			text: governorLine(*governor, treeLook),
			lit:  governorLine(*governor, barLook),
		})
	}
	for _, section := range []struct {
		title   string
		voyages []voyage.View
	}{{"TODAY", today}, {"OLDER", older}} {
		for i, v := range section.voyages {
			lines := voyageRows(v, nameWidth, now)
			if i == 0 {
				lines = slices.Insert(lines, 0, row{text: dimStyle.Render(section.title)})
			}
			add(lines...)
		}
	}
	if len(closed) == 0 {
		return rows
	}
	heading := row{text: dimStyle.Render("CLOSED")}
	if fold != foldNever && len(closed) > foldOver {
		title := fmt.Sprintf("CLOSED (%d)", len(closed))
		heading = row{kind: foldRow, text: treeLook.dim.Render(title), lit: barLook.dim.Render(title)}
		if fold == foldShut {
			closed = nil
		}
	}
	add(heading)
	for _, v := range closed {
		rows = append(rows, voyageRows(v, nameWidth, now)...)
	}
	return rows
}

// sameDay says whether two times are on the same day, here.
func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Local().Date()
	by, bm, bd := b.Local().Date()
	return ay == by && am == bm && ad == bd
}

// voyageRows are a voyage's line and, unless it is closed, the lines of its
// agents that have started, or that a letter waits for, which hang off it.
func voyageRows(v voyage.View, nameWidth int, now time.Time) []row {
	rows := []row{{
		kind: voyageRow, id: v.ID,
		text:   voyageLine(v, nameWidth, treeLook),
		lit:    voyageLine(v, nameWidth, barLook),
		voyage: v,
	}}
	if v.Closed {
		return rows
	}
	var agents []voyage.AgentView
	for _, a := range v.Agents {
		if a.State != voyage.NotStarted || a.Unread > 0 {
			agents = append(agents, a)
		}
	}
	for i, a := range agents {
		branch := "├─ "
		if i == len(agents)-1 {
			branch = "└─ "
		}
		rows = append(rows, row{
			kind: agentRow, id: v.ID, role: a.Role,
			text:   branchLine(a, branch, now, treeLook),
			lit:    branchLine(a, branch, now, barLook),
			voyage: v,
			agent:  a,
		})
	}
	return rows
}

// voyageLine is a voyage's own line: its name, and its pull request in a
// column when it has one. A closed voyage's is all dim.
func voyageLine(v voyage.View, nameWidth int, l look) string {
	name, pr := v.Name, ""
	if v.PR != 0 {
		name, pr = fmt.Sprintf("%-*s", nameWidth, v.Name), "  "+prText(v.PR)
	}
	if v.Closed {
		return l.dim.Render(name + pr)
	}
	text := l.voyage.Render(name)
	if pr != "" {
		text += l.dim.Render(pr)
	}
	return text
}

// branchLine is an agent's line, on its branch off the voyage's.
func branchLine(a voyage.AgentView, branch string, now time.Time, l look) string {
	text := l.dim.Render(branch) + l.plain.Render(fmt.Sprintf("%-12s  ", a.Role)) +
		l.state(a.State).Render(mark(a.State)+" "+a.State)
	if !a.Since.IsZero() {
		text += l.dim.Render("  " + age(now.Sub(a.Since)))
	}
	return text + unread(a, l)
}

// Plain renders the tree for "armada status": without a selection, and without
// the gutter, as nothing is shown beside it.
func Plain(f Fleet, now time.Time) string {
	var b strings.Builder
	for _, r := range layout(f.Governor, f.Voyages, now, foldNever) {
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

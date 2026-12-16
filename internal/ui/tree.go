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
	voyageStyle   = lipgloss.NewStyle().Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	workingStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("117"))
	reportedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("156"))
	needsStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("215")).Bold(true)
)

// look is the styles a line is drawn with.
type look struct {
	plain, voyage, dim, working, reported, needs lipgloss.Style
}

var (
	// treeLook draws the lines of the tree.
	treeLook = look{lipgloss.NewStyle(), voyageStyle, dimStyle, workingStyle, reportedStyle, needsStyle}
	// barLook draws the selected line: every piece of it carries the
	// bar's background, and the dim ones are lighter, to be read on it.
	barLook = treeLook.on(lipgloss.Color("238"))
)

// on returns the look over a background.
func (l look) on(bg color.Color) look {
	return look{
		plain:    l.plain.Foreground(lipgloss.Color("255")).Background(bg),
		voyage:   l.voyage.Foreground(lipgloss.Color("255")).Background(bg),
		dim:      l.dim.Foreground(lipgloss.Color("247")).Background(bg),
		working:  l.working.Background(bg),
		reported: l.reported.Background(bg),
		needs:    l.needs.Background(bg),
	}
}

// state returns the style of an agent's state.
func (l look) state(state string) lipgloss.Style {
	switch state {
	case voyage.Working:
		return l.working
	case voyage.Reported:
		return l.reported
	case voyage.Waiting, voyage.Asking:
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
	case voyage.Reported:
		return "✓"
	case voyage.Waiting:
		return "!"
	case voyage.Asking:
		return "?"
	case voyage.Stopped:
		return "■"
	}
	return "○"
}

// Row is one line of the tree.
type Row struct {
	Text string
	// Lit is the line as the selected one, on the selection's bar.
	Lit string
	// Voyage and Agent index into the views; Agent is -1 on a voyage's
	// line, and Voyage is -1 on the governor's line, on a section's heading
	// and on an empty line. The last two cannot be selected, but for the
	// heading of closed voyages that fold.
	Voyage int
	Agent  int
	// Governor marks the governor's line.
	Governor bool
	// Fold marks the heading of the closed voyages, where they fold: Enter
	// on it folds them into it, or shows them again.
	Fold bool
}

// selectable says whether the line can be selected: a voyage's or an
// agent's, the governor's, or the heading of closed voyages that fold.
func (r Row) selectable() bool {
	return r.Voyage >= 0 || r.Governor || r.Fold
}

// FoldOver is how many closed voyages the screen shows before it folds
// them into their heading.
const FoldOver = 9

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

	// Foldable lets the closed voyages fold into their heading when there
	// are more than FoldOver of them, as the screen does without a filter.
	// Unfolded shows them all the same.
	Foldable, Unfolded bool
}

// FleetRows lays the fleet out: the governor's line, then the voyages as
// Rows gives them.
func FleetRows(f Fleet, now time.Time) []Row {
	rows := Rows(f.Voyages, now, f.Foldable, f.Unfolded)
	if f.Governor == nil {
		return rows
	}
	governor := Row{
		Text:     governorLine(*f.Governor, treeLook),
		Lit:      governorLine(*f.Governor, barLook),
		Voyage:   -1,
		Agent:    -1,
		Governor: true,
	}
	if len(rows) == 0 {
		return []Row{governor}
	}
	return append([]Row{governor, {Voyage: -1, Agent: -1}}, rows...)
}

// governorTitle is what the governor's line reads. The capital tells it
// from a voyage, whose name is lower case, and from an agent's role.
const governorTitle = "Governor"

// oldGuide is what the governor's line says when its guide has changed
// since its session read it.
const oldGuide = "old guide"

// governorLine is the governor's line: it stands as a voyage does, and its
// state lines up with the agents'.
func governorLine(g voyage.AgentView, l look) string {
	text := l.voyage.Render(fmt.Sprintf("%-15s  ", governorTitle)) + l.state(g.State).Render(mark(g.State)+" "+g.State)
	if g.OldGuide {
		text += l.plain.Render("  " + oldGuide)
	}
	return text
}

// Rows lays the voyages out as a tree: a line per voyage, with its agents
// under it. The open voyages that changed today come first, under "TODAY",
// and the other open ones under "OLDER", in the order they are given,
// parted by empty lines. The closed voyages come last, under "CLOSED", a
// line each, the one closed last first. With foldable set, more than
// FoldOver of them fold into their heading unless unfolded is set.
func Rows(views []voyage.View, now time.Time, foldable, unfolded bool) []Row {
	nameWidth, prWidth := 0, 0
	var closed []int
	for i, v := range views {
		nameWidth = max(nameWidth, len(v.Name))
		prWidth = max(prWidth, len(prText(v.PR)))
		if v.Closed {
			closed = append(closed, i)
		}
	}
	slices.SortStableFunc(closed, func(a, b int) int { return views[b].Active.Compare(views[a].Active) })

	var rows []Row
	empty := Row{Voyage: -1, Agent: -1}
	heading := func(title string) {
		if len(rows) > 0 {
			rows = append(rows, empty)
		}
		rows = append(rows, Row{Text: dimStyle.Render(title), Voyage: -1, Agent: -1})
	}
	add := func(i int) {
		text := voyageLines(views[i], nameWidth, prWidth, now, treeLook)
		lit := voyageLines(views[i], nameWidth, prWidth, now, barLook)
		for n := range text {
			rows = append(rows, Row{Text: text[n].text, Lit: lit[n].text, Voyage: i, Agent: text[n].agent})
		}
	}
	for _, section := range []struct {
		title string
		today bool
	}{{"TODAY", true}, {"OLDER", false}} {
		first := true
		for i, v := range views {
			if v.Closed || sameDay(v.Active, now) != section.today {
				continue
			}
			if first {
				heading(section.title)
				first = false
			} else {
				rows = append(rows, empty)
			}
			add(i)
		}
	}
	if len(closed) == 0 {
		return rows
	}
	if !foldable || len(closed) <= FoldOver {
		heading("CLOSED")
		for _, i := range closed {
			add(i)
		}
		return rows
	}
	// The heading of voyages that fold says how many they are, and can be
	// selected, to fold them or show them.
	heading("")
	title := fmt.Sprintf("CLOSED (%d)", len(closed))
	rows[len(rows)-1] = Row{Text: treeLook.dim.Render(title), Lit: barLook.dim.Render(title), Voyage: -1, Agent: -1, Fold: true}
	if unfolded {
		for _, i := range closed {
			add(i)
		}
	}
	return rows
}

// sameDay says whether two times are on the same day, here.
func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Local().Date()
	by, bm, bd := b.Local().Date()
	return ay == by && am == bm && ad == bd
}

// line is one line of a voyage: its own, with agent -1, or an agent's.
type line struct {
	text  string
	agent int
}

// voyageLines are a voyage's line and its agents' lines, which hang off it.
func voyageLines(v voyage.View, nameWidth, prWidth int, now time.Time, l look) []line {
	if v.Closed {
		// A closed voyage is one dim line, without its agents.
		text := fmt.Sprintf("%-*s", nameWidth, v.Name)
		if prWidth > 0 {
			text += fmt.Sprintf("  %-*s", prWidth, prText(v.PR))
		}
		return []line{{l.dim.Render(text + "  " + v.Stage), -1}}
	}
	text := l.voyage.Render(fmt.Sprintf("%-*s", nameWidth, v.Name))
	if prWidth > 0 {
		text += l.dim.Render(fmt.Sprintf("  %-*s", prWidth, prText(v.PR)))
	}
	if v.Stage != "" {
		text += l.plain.Render("  " + v.Stage)
	}
	if v.NeedsUser() {
		text += l.plain.Render("  ") + l.needs.Render("!")
	}
	lines := []line{{text, -1}}
	last := -1
	for j, a := range v.Agents {
		if a.State != voyage.NotStarted {
			last = j
		}
	}
	for j, a := range v.Agents {
		if a.State == voyage.NotStarted {
			continue
		}
		branch := "├─ "
		if j == last {
			branch = "└─ "
		}
		text := l.dim.Render(branch) + l.plain.Render(fmt.Sprintf("%-12s  ", a.Role)) +
			l.state(a.State).Render(mark(a.State)+" "+a.State)
		if !a.Since.IsZero() {
			text += l.dim.Render("  " + age(now.Sub(a.Since)))
		}
		lines = append(lines, line{text, j})
	}
	return lines
}

// Plain renders the tree without a selection, for "armada status".
func Plain(f Fleet, now time.Time) string {
	var b strings.Builder
	for _, r := range FleetRows(f, now) {
		b.WriteString(r.Text)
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

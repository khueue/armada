package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// logo is Armada's name over the tree, in the FIGlet font Tmplr, and
// logoColours the colour of each of its lines: the sea's, lighter at the
// top.
var (
	logo = []string{
		"          ┓",
		"┏┓┏┓┏┳┓┏┓┏┫┏┓",
		"┗┻┛ ┛┗┗┗┻┗┻┗┻",
	}
	logoColours = []string{"81", "75", "69"}
)

func (m *Model) View() tea.View {
	head, foot := m.head(), m.footer()
	// The body gets the lines that the head, the footer and the empty line
	// between them leave.
	body := m.body(m.height - strings.Count(head, "\n") - 1 - lipgloss.Height(foot))
	return tea.View{AltScreen: true, Content: m.margin(head + body + "\n" + foot)}
}

// head is what stands over the tree: the logo, the repo and the filter.
func (m *Model) head() string {
	var b strings.Builder
	// The build's version stands in the logo's top left, in the room before
	// the stem of the d, and is cut when it is longer. The repo's name
	// stands under the logo.
	for i, text := range logo {
		style := voyageStyle.Foreground(lipgloss.Color(logoColours[i]))
		line := style.Render(text)
		if i == 0 && m.Version != "" {
			stem := strings.TrimLeft(text, " ")
			room := len(text) - len(stem)
			version := ansi.Truncate(m.Version, room-1, "…")
			line = dimStyle.Render(version) + strings.Repeat(" ", room-ansi.StringWidth(version)) + style.Render(stem)
		}
		b.WriteString(m.cut(line))
		b.WriteString("\n")
	}
	b.WriteString(m.cut(dimStyle.Render(m.repo)))
	b.WriteString("\n\n")
	// A repo without a fleet has nothing to filter.
	if !m.fresh {
		b.WriteString(m.cut(m.bar()))
		b.WriteString("\n\n")
	}
	return b.String()
}

// body is the tree, in at most the given number of lines, or what stands in
// its place.
func (m *Model) body(room int) string {
	switch {
	case m.err != nil:
		return needsStyle.Render(fmt.Sprintf("Error: %v", m.err)) + "\n"
	case !m.loaded:
		return "Loading…\n"
	case m.fresh:
		return prose(m.welcome, m.room()) + "\n"
	}
	var b strings.Builder
	first, end := m.visible(room)
	for i := first; i < end; i++ {
		if i == m.selected {
			b.WriteString(barMark)
			b.WriteString(m.cut(m.rows[i].lit))
		} else {
			b.WriteString(m.cut(m.rows[i].text))
		}
		b.WriteString("\n")
	}
	// Without a voyage to show, the tree says why, under the governor.
	none := ""
	switch {
	case len(m.all) == 0:
		none = "No voyages."
	case m.shown == 0:
		none = "No voyages match."
	}
	if none != "" {
		if len(m.rows) > 0 {
			b.WriteString("\n")
		}
		b.WriteString(none + "\n")
	}
	return b.String()
}

// bar is the filter's line over the tree: what is typed, and how many of
// the voyages it leaves.
func (m *Model) bar() string {
	if m.mode != modeFilter && m.filter == "" {
		return dimStyle.Render("/ filter")
	}
	text := dimStyle.Render("/ ") + m.filter
	if m.mode == modeFilter {
		text += "█"
	}
	if m.filter != "" {
		text += dimStyle.Render(fmt.Sprintf("  %d of %d", m.shown, len(m.all)))
	}
	return text
}

// barMark starts the selected line, for margin to make its bar of.
const barMark = "\x00"

// room is the width left of the pane inside the margin, or 0 when the
// pane's width is not known.
func (m *Model) room() int {
	return max(m.width-1, 0)
}

// cut shortens a line that does not fit: it is cut, not wrapped, so the
// tree keeps its shape in a narrow pane.
func (m *Model) cut(text string) string {
	if m.width > 0 {
		return ansi.Truncate(text, m.room(), "…")
	}
	return text
}

// margin sets the screen one column in from the pane's edge. The selected
// line's bar runs through the margin, from one edge of the pane to the
// other.
func (m *Model) margin(content string) string {
	lines := strings.Split(content, "\n")
	for i, text := range lines {
		lit, selected := strings.CutPrefix(text, barMark)
		switch {
		case selected:
			pad := max(m.room()-lipgloss.Width(lit), 0)
			lines[i] = barLook.plain.Render(" ") + lit + barLook.plain.Render(strings.Repeat(" ", pad))
		case text != "":
			lines[i] = " " + text
		}
	}
	return strings.Join(lines, "\n")
}

// footer is the line under the tree: a question, what is going on, or how
// the last action went above the keys.
func (m *Model) footer() string {
	switch {
	case m.mode == modeConfirm:
		return lipgloss.NewStyle().Width(m.room()).Inherit(needsStyle).Render(m.ask.question) +
			"\n" + dimStyle.Render("y yes · any other key no")
	case m.busy != "":
		return workingStyle.Render(m.busy)
	}
	enter := "attach"
	switch {
	case m.on(foldRow) && m.unfolded:
		enter = "fold"
	case m.on(foldRow):
		enter = "show"
	case m.act.Open != nil:
		enter = "open"
	}
	items := []string{"↑↓ move", "enter " + enter, "/ filter", "n new", "c close", "r resume", "d delete", "f forget", "q quit"}
	if m.governor != nil {
		items = slices.Insert(items, 3, "g governor")
	}
	switch {
	case m.fresh:
		items = []string{"enter set up", "q quit"}
	case m.mode == modeFilter:
		items = []string{"↑↓ move", "enter keep", "esc clear"}
	case m.filter != "":
		items = slices.Insert(items, 3, "esc clear")
	}
	lines := []string{dimStyle.Render(wrap(items, m.room()))}
	wide := lipgloss.NewStyle().Width(m.room()) // wraps to the pane
	if m.said != "" {
		said := wide
		if m.failed {
			said = said.Inherit(needsStyle)
		}
		lines = slices.Insert(lines, 0, said.Render(m.said))
	}
	// What a new build did to the role files stands over that, until the
	// user has gone through it or put it away.
	if m.news != "" && !m.fresh {
		keys := "esc hides this"
		if m.talk {
			keys = "u goes through it with Claude · " + keys
		}
		lines = slices.Insert(lines, 0, wide.Render(m.news), dimStyle.Render(keys), "")
	}
	// The screen keeps running the build it was started from.
	if m.stale {
		lines = slices.Insert(lines, 0, wide.Inherit(needsStyle).Render(staleNote))
	}
	return strings.Join(lines, "\n")
}

// staleNote tells the user that the screen runs a build that has been
// replaced: what it starts, and what its agents run, is the new one.
const staleNote = "A new build of Armada is installed. Quit with q and start it again."

// visible returns where the rows that fit the given number of lines start
// and end, scrolled to the selection. While the window's height is not known
// that is all of them.
func (m *Model) visible(room int) (first, end int) {
	if m.height > 0 {
		room = max(room, 1) // the selected line at least
	}
	if room <= 0 || room >= len(m.rows) {
		return 0, len(m.rows)
	}
	first = max(m.selected-room+1, 0)
	return first, first + room
}

// prose wraps a text to the width. A line that starts with "- " is an item
// of a list: its further lines stand under its first word.
func prose(text string, width int) string {
	const dash = "- "
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		item, listed := strings.CutPrefix(line, dash)
		if !listed || width <= len(dash) {
			lines = append(lines, lipgloss.NewStyle().Width(max(width, 0)).Render(line))
			continue
		}
		lead := dash
		for part := range strings.SplitSeq(lipgloss.NewStyle().Width(width-len(dash)).Render(item), "\n") {
			lines = append(lines, lead+part)
			lead = strings.Repeat(" ", len(dash))
		}
	}
	return strings.Join(lines, "\n")
}

// wrap joins the items with dots, on as many lines as the width needs.
func wrap(items []string, width int) string {
	var lines []string
	line := ""
	for _, item := range items {
		switch {
		case line == "":
			line = item
		case width > 0 && lipgloss.Width(line+" · "+item) > width:
			lines = append(lines, line)
			line = item
		default:
			line += " · " + item
		}
	}
	return strings.Join(append(lines, line), "\n")
}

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
	head := m.head()
	room := m.height - strings.Count(head, "\n") - 1 // the tree and the footer, under an empty line
	foot := m.footer(m.switches.Keys)
	// The tree takes the room first, as it does with the short keys, and the
	// keys' list gets what is left: cut, with a line
	// that says so, or the short keys in its place when even that is too
	// much.
	if short := m.footer(false); m.switches.Keys && m.height > 0 && foot != short {
		tree := strings.Count(m.body(room-lipgloss.Height(short)), "\n")
		switch left := room - tree; {
		case lipgloss.Height(foot) <= left:
		case left > lipgloss.Height(short):
			foot = strings.Join(append(strings.Split(foot, "\n")[:left-1], dimStyle.Render("…")), "\n")
		default:
			foot = short
		}
	}
	body := m.body(room - lipgloss.Height(foot))
	return tea.View{AltScreen: true, Content: m.margin(head + body + "\n" + foot)}
}

// repoStyle is the style of the repo's name: a light yellow, which says
// nothing in the tree.
var repoStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("221"))

// head is what stands over the tree: the logo, the repo and the filter.
func (m *Model) head() string {
	var b strings.Builder
	// The build's version stands in the logo's top left, in the room before
	// the stem of the d, and is cut when it is longer. The repo's name
	// stands under the logo, in a light yellow after a dim "repo: ".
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
	b.WriteString(m.cut(dimStyle.Render("repo: ") + repoStyle.Render(m.repo)))
	b.WriteString("\n\n")
	return b.String()
}

// body is what stands under the head, in at most the given number of lines:
// the governor's line, the filter under it, as it filters the voyages and
// not the governor, and the voyages. The first two stay where they are, and
// the voyages scroll under them. A repo without a fleet has a welcome there.
func (m *Model) body(room int) string {
	if m.fresh {
		return prose(m.welcome, m.room()) + "\n"
	}
	var b strings.Builder
	line := func(i int) {
		if i == m.selected {
			b.WriteString(barMark)
			b.WriteString(m.cut(m.beside.gutter(m.rows[i], barLook) + m.rows[i].lit))
		} else {
			b.WriteString(m.cut(m.beside.gutter(m.rows[i], treeLook) + m.rows[i].text))
		}
		b.WriteString("\n")
	}
	// pin is the first row that scrolls: the one after the governor's line
	// and the empty line under it. A pane too low to hold those, the filter
	// and a line of the voyages pins only the filter, and the governor's
	// line scrolls with the voyages under it.
	const pinned = 5 // the governor, the filter, an empty line under each, and a voyage's line
	pin := 0
	if m.err == nil && m.loaded && len(m.rows) > 0 && m.rows[0].kind == governorRow && (m.height == 0 || room >= pinned) {
		line(0)
		b.WriteString("\n")
		pin = min(2, len(m.rows))
	}
	b.WriteString(m.cut(m.bar()))
	b.WriteString("\n\n")
	switch {
	case m.err != nil:
		return b.String() + needsStyle.Render(fmt.Sprintf("Error: %v", m.err)) + "\n"
	case !m.loaded:
		return b.String() + "Loading…\n"
	}
	first, end := m.visible(pin, room-strings.Count(b.String(), "\n"))
	for i := first; i < end; i++ {
		line(i)
	}
	// Without a voyage to show, the tree says why, under the filter.
	switch {
	case len(m.all) == 0:
		b.WriteString("No voyages.\n")
	case m.shown == 0:
		b.WriteString("No voyages match.\n")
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
// the last action went above the keys. With explain the keys are listed
// with what each does, as "?" has them.
func (m *Model) footer(explain bool) string {
	switch {
	case m.mode == modeConfirm:
		return lipgloss.NewStyle().Width(m.room()).Inherit(needsStyle).Render(m.ask.question) +
			"\n" + dimStyle.Render("y yes · any other key no")
	case m.busy != "":
		// What was done beside the action is said while it runs, as the
		// action's own end takes its place.
		lines := []string{workingStyle.Render(strings.TrimSpace(m.busy + "\n" + m.aside))}
		if m.said != "" {
			lines = append(lines, m.outcome())
		}
		return strings.Join(lines, "\n")
	case m.aside != "":
		return workingStyle.Render(m.aside)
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
	// Esc quits too, when it has nothing to clear or hide first.
	quit := "q/esc quit"
	if !m.fresh && (m.said != "" || m.filter != "" || m.news != "") {
		quit = "q quit"
	}
	// The keys stand in groups, a line each with its label: getting around,
	// the governor's, and the voyages' in the order of their lives.
	nav := []string{"↑↓←→ move", "enter " + enter, "/ filter"}
	if m.said != "" || m.filter != "" {
		nav = append(nav, "esc clear")
	}
	groups := []keyGroup{{"nav", append(nav, "? keys", "v verbose", quit)}}
	if m.governor != nil {
		groups = append(groups, keyGroup{"governor", []string{"g open", "s shell", "c path", "p pause", "d end"}})
	}
	groups = append(groups, keyGroup{"voyage", []string{"n new", "s shell", "c path", "p pause", "a archive", "f forget", "d delete"}})
	switch {
	case m.fresh:
		groups = []keyGroup{{"", []string{"enter set up", quit}}}
	case m.mode == modeFilter:
		groups = []keyGroup{{"", []string{"↑↓ move", "enter keep", "esc clear"}}}
	}
	var legends []string
	for _, group := range groups {
		legends = append(legends, group.legend(m.room()))
	}
	legend := strings.Join(legends, "\n")
	if explain && !m.fresh && m.mode == modeTree {
		legend = explained(m.keys(), m.room())
	}
	// A line at a time, or the short ones are filled out to the longest.
	var lines []string
	for line := range strings.SplitSeq(legend, "\n") {
		lines = append(lines, dimStyle.Render(line))
	}
	wide := lipgloss.NewStyle().Width(m.room()) // wraps to the pane
	// How the last action went has a line of air before the keys.
	if m.said != "" {
		lines = slices.Insert(lines, 0, m.outcome(), "")
	}
	// What a new build did to the role files stands over that, until the
	// user has gone through it or put it away.
	if m.news != "" && !m.fresh {
		lines = slices.Insert(lines, 0, wide.Render(m.news), dimStyle.Render("u goes through it with Claude · esc hides this"), "")
	}
	// The screen keeps running the build it was started from.
	if m.stale {
		lines = slices.Insert(lines, 0, wide.Inherit(needsStyle).Render(staleNote))
	}
	return strings.Join(lines, "\n")
}

// outcome is how the last action went, with a mark in front, which tells
// without colour whether it went well.
func (m *Model) outcome() string {
	mark, said := doneStyle.Render("✓ "), lipgloss.NewStyle()
	if m.failed {
		mark, said = needsStyle.Render("✗ "), needsStyle
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, mark, said.Width(max(m.room()-2, 0)).Render(m.said))
}

// keyHelp is a key and what it does.
type keyHelp struct{ key, does string }

// keys are the tree's keys with what each does, for the selected line where
// that makes a difference.
func (m *Model) keys() []keyHelp {
	enter := "attach this terminal to the agent. A paused or archived voyage, or one whose admiral, or an agent that owes a letter, does not run, is resumed first"
	governor := "attach this terminal to the governor"
	if m.act.Open != nil {
		governor = "show the governor beside the tree"
	}
	switch {
	case m.on(foldRow) && m.unfolded:
		enter = "fold the archived voyages"
	case m.on(foldRow):
		enter = "show the archived voyages"
	case m.on(governorRow):
		enter = governor
	case m.on(voyageRow) && m.current().voyage.Quick:
		enter = governor + ": it lands the quick voyage or opens its PR. A quick voyage is never resumed, and stays paused or archived"
	case m.on(agentRow) && m.act.Open != nil:
		enter = "show the voyage's agents beside the tree, with this agent's pane focused. A voyage whose admiral, or an agent that owes a letter, does not run is resumed first, without a question: resuming loses nothing"
	case m.act.Open != nil:
		enter = "show the voyage's agents beside the tree. A paused or archived voyage, or one whose admiral, or an agent that owes a letter, does not run, is resumed first, without a question: resuming loses nothing"
	}
	pause := "pause the voyage: its agents stop and their panes close. Nothing is lost. Asks first"
	del := "delete an archived voyage for good: its local branch, and its folder with the plan, notes and letters. The remote branch and the PR stay. Says what would be lost and asks first"
	shell := "open a shell in the voyage's worktree, in a pane right of all the voyage's, or go to the one it has. It is hidden when the voyage's panes close, and what runs in it goes on. An archive ends it"
	path := "copy the absolute path of the voyage's worktree"
	if m.on(governorRow) {
		shell = "open a shell in the main checkout, in a pane right of the governor's, or go to the one there is. It is hidden when the governor's pane closes, and what runs in it goes on. Ending the governor's session ends it"
		path = "copy the absolute path of the main checkout"
		pause = "pause the governor: its session stops and its pane closes. Enter brings it back, with its conversation. Asks first"
		del = "end a paused governor's session: the next one starts anew, with nothing of this conversation. Asks first"
	}
	if m.act.Shell == nil {
		shell = "open a shell, in a pane: that needs Rex"
	}
	quit := "quit. The agents keep running"
	if m.act.Open != nil {
		quit = "quit, close the agents' panes and hide the shells. The agents keep running, and so does what runs in the shells"
	}
	keys := []keyHelp{
		{"↑↓", "move over the governor and the voyages, as k and j do. Among a voyage's agents they move over its agents and stay among them: ← steps out"},
		{"→←", "step into the voyage, onto its first agent, and back out to the voyage, as l and h do"},
		{"enter", enter},
		{"/", "show only the voyages that match what you type"},
		{"n", "start a voyage: a branch, a worktree and an admiral to talk to"},
		{"s", shell},
		{"c", path},
		{"p", pause},
		{"a", "archive a paused voyage: its worktree goes, with what is not committed and the files git ignores, and what runs in its shell ends. The branch and the folder stay, and Enter makes the worktree again. Says what would be lost and asks first"},
		{"f", "forget a paused or archived voyage: it leaves the tree and nothing is deleted. armada forget --undo brings it back. Asks first"},
		{"d", del},
	}
	if m.governor != nil {
		keys = append(keys, keyHelp{"g", "open the governor, who starts, pauses, archives, resumes and forgets voyages, makes the quick ones itself and answers questions"})
	}
	return append(keys,
		keyHelp{"?", "show or hide this list of the keys. The next start has it as you leave it"},
		keyHelp{"v", "show or hide the details of the voyages and the agents. The next start has them as you leave them"},
		keyHelp{"q", quit},
		keyHelp{"esc", "step back: clear how the last action went, clear the filter, hide the news of a build, and with none of those left quit"},
	)
}

// explained lists the keys, a line each. What does not fit the width goes
// on under its own text.
func explained(keys []keyHelp, width int) string {
	const column = 7 // the longest key and two spaces
	var lines []string
	for _, k := range keys {
		lead := k.key + strings.Repeat(" ", column-lipgloss.Width(k.key))
		for part := range strings.SplitSeq(lipgloss.NewStyle().Width(max(width-column, 0)).Render(k.does), "\n") {
			lines = append(lines, lead+strings.TrimRight(part, " "))
			lead = strings.Repeat(" ", column)
		}
	}
	return strings.Join(lines, "\n")
}

// staleNote tells the user that the screen runs a build that has been
// replaced: what it starts, and what its agents run, is the new one.
const staleNote = "A new build of Armada is installed. Quit with q and start it again."

// visible returns where the rows from pin on that fit the given number of
// lines start and end, scrolled to the selection and to the lines under it
// that are its own, as a voyage's details in verbose mode: those up to the
// next line that can be selected, or an empty one. When they do not all
// fit, the selected line stays. While the window's height is not known that
// is all of them.
func (m *Model) visible(pin, room int) (first, end int) {
	if m.height > 0 {
		room = max(room, 1) // the selected line at least
	}
	if room <= 0 || room >= len(m.rows)-pin {
		return pin, len(m.rows)
	}
	last := m.selected
	for last+1 < len(m.rows) && !m.rows[last+1].selectable() && m.rows[last+1].text != "" {
		last++
	}
	first = max(min(last-room+1, m.selected), pin)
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

// keyGroup is a line of keys under the tree, with its label.
type keyGroup struct {
	label string
	keys  []string
}

// labelWidth is the column the keys of a labelled line start in: the
// longest label, its colon and two spaces.
const labelWidth = len("governor:  ")

// legend is the group's line of keys. When the keys do not fit, they wrap
// under their own first key, not under the label.
func (g keyGroup) legend(width int) string {
	if g.label == "" {
		return wrap(g.keys, width)
	}
	if width > 0 {
		width = max(width-labelWidth, 1)
	}
	lead := g.label + ":" + strings.Repeat(" ", labelWidth-len(g.label)-1)
	var lines []string
	for line := range strings.SplitSeq(wrap(g.keys, width), "\n") {
		lines = append(lines, lead+line)
		lead = strings.Repeat(" ", labelWidth)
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

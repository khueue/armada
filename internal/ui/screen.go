package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/voyage"
)

const refreshEvery = 3 * time.Second

// Loader returns the fleet as the screen shows it.
type Loader func() (Fleet, error)

// Actions is what the screen can do to voyages and to the governor. Each of
// New, Close, Resume, Remove and EndGovernor returns a line saying what
// happened.
type Actions struct {
	// Open shows a voyage's panes and focuses the role's. It is nil
	// outside Rex, where Enter attaches this terminal instead.
	Open func(name, role string) error
	// New starts a voyage and returns what it goes by: its id, until its
	// admiral names it.
	New    func() (created, said string, err error)
	Close  func(name string) (string, error)
	Resume func(name string) (string, error)
	// Ask returns the question to put before Remove, which deletes a
	// voyage, naming what is lost.
	Ask    func(name string) (string, error)
	Remove func(name string) (string, error)
	// Governor makes sure the governor's session runs and returns its id.
	// In Rex it shows the governor's pane too; elsewhere the screen
	// attaches this terminal to the session.
	Governor func() (sessionID string, err error)
	// EndGovernor ends the governor's session, so that the next one starts
	// anew.
	EndGovernor func() (string, error)
}

type loadedMsg struct {
	fleet Fleet
	err   error
	again bool // schedule the next refresh
}

type tickMsg struct{}

// doneMsg ends an action.
type doneMsg struct {
	said   string
	err    error
	want   string // the voyage to select
	attach string // the session to attach this terminal to, outside Rex
}

// askMsg puts a question that only "y" answers with yes.
type askMsg struct {
	question string
	busy     string
	yes      func() (string, error)
}

const (
	modeTree    = iota
	modeConfirm // asked a question about the selected voyage
	modeFilter  // typing the filter
)

// Model is the screen.
type Model struct {
	load     Loader
	act      Actions
	repo     string
	governor *voyage.AgentView // the governor, when the loader has one
	all      []voyage.View     // every voyage
	views    []voyage.View     // the voyages the filter lets through
	rows     []Row
	selected int // index into rows
	err      error
	loaded   bool
	height   int
	width    int

	mode   int
	ask    askMsg // the question asked
	filter string // what the shown voyages must hold
	want   string // the voyage to select after the next load
	busy   string // the action under way
	said   string // how the last action went
	failed bool
}

// NewModel returns the screen for the repo with the given name.
func NewModel(repo string, load Loader, act Actions) *Model {
	return &Model{load: load, act: act, repo: repo}
}

// Run shows the screen until the user quits.
func Run(repo string, load Loader, act Actions) error {
	_, err := tea.NewProgram(NewModel(repo, load, act)).Run()
	return err
}

func (m *Model) Init() tea.Cmd {
	return m.refresh
}

// refresh loads the fleet and keeps the refreshes going.
func (m *Model) refresh() tea.Msg {
	fleet, err := m.load()
	return loadedMsg{fleet: fleet, err: err, again: true}
}

// reload loads the fleet once, between refreshes.
func (m *Model) reload() tea.Msg {
	fleet, err := m.load()
	return loadedMsg{fleet: fleet, err: err}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height, m.width = msg.Height, msg.Width
	case loadedMsg:
		m.setFleet(msg.fleet, msg.err)
		if msg.again {
			return m, tea.Tick(refreshEvery, func(time.Time) tea.Msg { return tickMsg{} })
		}
	case tickMsg:
		return m, m.refresh
	case doneMsg:
		m.busy, m.said, m.failed = "", msg.said, msg.err != nil
		if msg.want != "" {
			m.want = msg.want
		}
		if msg.err != nil {
			m.said = fmt.Sprintf("Error: %v", msg.err)
		} else if msg.attach != "" {
			return m, tea.ExecProcess(claude.Attach(msg.attach), func(error) tea.Msg { return doneMsg{} })
		}
		return m, m.reload
	case askMsg:
		m.mode, m.ask = modeConfirm, msg
	case tea.KeyPressMsg:
		switch m.mode {
		case modeFilter:
			m.typeFilter(msg)
			return m, nil
		case modeConfirm:
			m.mode = modeTree
			if msg.String() == "y" {
				return m, m.run(m.ask.busy, m.ask.yes)
			}
			return m, nil
		}
		return m, m.key(msg.String())
	}
	return m, nil
}

// key handles a key in the tree.
func (m *Model) key(key string) tea.Cmd {
	name, _ := m.selection()
	switch key {
	case "ctrl+c", "q":
		return tea.Quit
	case "esc":
		// Esc takes a filter away before it quits.
		if m.filter == "" {
			return tea.Quit
		}
		m.filter = ""
		m.show()
	case "/":
		m.mode = modeFilter
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "enter":
		return m.attach()
	case "g":
		// The governor from anywhere in the tree.
		for i, r := range m.rows {
			if r.Governor {
				m.selected = i
				return m.openGovernor()
			}
		}
	case "n":
		// A voyage starts at once, without a name: its admiral names it
		// when it knows what the voyage is for.
		if m.busy == "" {
			m.busy, m.said = "Starting a voyage…", ""
			return func() tea.Msg {
				created, said, err := m.act.New()
				return doneMsg{said: said, err: err, want: created}
			}
		}
	case "c":
		if m.onGovernor() && m.governor.State != voyage.NotStarted && m.busy == "" {
			m.mode = modeConfirm
			m.ask = askMsg{"End the governor's session? The next one starts anew.", "Ending the governor's session…", m.act.EndGovernor}
		}
		if name != "" && m.busy == "" {
			m.mode = modeConfirm
			m.ask = askMsg{"Close " + name + "? Its agents stop.", "Closing " + name + "…", func() (string, error) { return m.act.Close(name) }}
		}
	case "d":
		if name != "" && m.busy == "" {
			return func() tea.Msg {
				question, err := m.act.Ask(name)
				if err != nil {
					return doneMsg{err: err}
				}
				return askMsg{question, "Deleting " + name + "…", func() (string, error) { return m.act.Remove(name) }}
			}
		}
	case "r":
		if name != "" {
			return m.run("Resuming "+name+"…", func() (string, error) { return m.act.Resume(name) })
		}
	}
	return nil
}

// typeFilter handles a key while the filter is typed. The tree follows
// every key, and the arrows still move in it, as the letters are text here.
func (m *Model) typeFilter(msg tea.KeyPressMsg) {
	switch msg.String() {
	case "enter":
		m.mode = modeTree
		return
	case "up":
		m.move(-1)
		return
	case "down":
		m.move(1)
		return
	case "esc", "ctrl+c":
		m.mode, m.filter = modeTree, ""
	case "backspace":
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
		}
	default:
		m.filter += msg.Text
	}
	m.show()
}

// matches says whether a voyage passes the filter. Each of the filter's
// words must be found, in either case: its letters in the voyage's name, in
// their order though not side by side, or the word as it stands in the pull
// request or the stage, which are too short to be guessed at.
func matches(v voyage.View, filter string) bool {
	name := strings.ToLower(v.Name)
	rest := strings.ToLower(prText(v.PR) + " " + v.Stage)
	for word := range strings.FieldsSeq(strings.ToLower(filter)) {
		if !spelled(name, word) && !strings.Contains(rest, word) {
			return false
		}
	}
	return true
}

// spelled says whether the text holds the word's letters in their order.
func spelled(text, word string) bool {
	letters := []rune(word)
	for _, r := range text {
		if len(letters) > 0 && r == letters[0] {
			letters = letters[1:]
		}
	}
	return len(letters) == 0
}

// run starts an action, unless one is under way.
func (m *Model) run(busy string, action func() (string, error)) tea.Cmd {
	if m.busy != "" {
		return nil
	}
	m.busy, m.said = busy, ""
	return func() tea.Msg {
		said, err := action()
		return doneMsg{said: said, err: err}
	}
}

// setFleet takes a fresh load.
func (m *Model) setFleet(fleet Fleet, err error) {
	m.err = err
	m.loaded = true
	if err != nil {
		return
	}
	m.governor, m.all = fleet.Governor, fleet.Voyages
	m.show()
}

// show lays out the governor and the voyages that pass the filter, and
// keeps the selection where it was: on the governor, or on the same voyage
// and agent where they are still shown. With nothing to keep it goes to
// the first voyage, and to the governor when there is none.
func (m *Model) show() {
	name, role := m.selection()
	onGovernor := m.onGovernor()
	if m.want != "" {
		for _, v := range m.all {
			if v.Name != m.want {
				continue
			}
			name, role, m.want, onGovernor = v.Name, "", "", false
			if !matches(v, m.filter) {
				m.filter = "" // a voyage just started is not hidden
			}
			break
		}
	}
	views := make([]voyage.View, 0, len(m.all))
	for _, v := range m.all {
		if matches(v, m.filter) {
			views = append(views, v)
		}
	}
	m.views = views
	m.rows = FleetRows(Fleet{Governor: m.governor, Voyages: views}, time.Now())
	m.selected = -1
	first := -1 // the first voyage's line
	for i, r := range m.rows {
		if r.Governor && onGovernor {
			m.selected = i
		}
		if r.Voyage >= 0 && first < 0 {
			first = i
		}
		if r.Voyage < 0 || onGovernor || views[r.Voyage].Name != name {
			continue
		}
		if r.Agent < 0 && (role == "" || m.selected < 0) {
			m.selected = i
		}
		if r.Agent >= 0 && views[r.Voyage].Agents[r.Agent].Role == role {
			m.selected = i
		}
	}
	if m.selected < 0 {
		m.selected = first
	}
	if m.selected < 0 {
		m.move(1)
	}
}

// onGovernor says whether the governor's line is the selected one.
func (m *Model) onGovernor() bool {
	return m.selected >= 0 && m.selected < len(m.rows) && m.rows[m.selected].Governor
}

// selection names the selected voyage and, on an agent's line, its role.
// On the governor's line it names none.
func (m *Model) selection() (name, role string) {
	if m.selected < 0 || m.selected >= len(m.rows) || m.rows[m.selected].Voyage < 0 {
		return "", ""
	}
	r := m.rows[m.selected]
	name = m.views[r.Voyage].Name
	if r.Agent >= 0 {
		role = m.views[r.Voyage].Agents[r.Agent].Role
	}
	return name, role
}

// move steps the selection past lines that cannot be selected.
func (m *Model) move(step int) {
	for i := m.selected + step; i >= 0 && i < len(m.rows); i += step {
		if m.rows[i].Voyage >= 0 || m.rows[i].Governor {
			m.selected = i
			return
		}
	}
}

// openGovernor shows the governor, starting its session or bringing it
// back when it does not run: in Rex as a pane beside the tree, elsewhere in
// this terminal.
func (m *Model) openGovernor() tea.Cmd {
	if m.busy != "" {
		return nil
	}
	m.busy, m.said = "Opening the governor…", ""
	return func() tea.Msg {
		sessionID, err := m.act.Governor()
		if m.act.Open != nil {
			sessionID = "" // Rex shows it in a pane
		}
		return doneMsg{err: err, attach: sessionID}
	}
}

// attach shows the selected agent, or the admiral on a voyage's line: in Rex
// as a pane beside the tree, elsewhere in this terminal, coming back to the
// tree when the user leaves the session. On the governor's line it shows
// the governor.
func (m *Model) attach() tea.Cmd {
	if m.selected < 0 || m.selected >= len(m.rows) {
		return nil
	}
	r := m.rows[m.selected]
	if r.Governor {
		return m.openGovernor()
	}
	agent := m.views[r.Voyage].Agents[max(r.Agent, 0)]
	if m.act.Open != nil {
		name := m.views[r.Voyage].Name
		return func() tea.Msg { return doneMsg{err: m.act.Open(name, agent.Role)} }
	}
	if agent.State == voyage.NotStarted || agent.State == voyage.Stopped {
		return nil
	}
	return tea.ExecProcess(claude.Attach(agent.SessionID), func(error) tea.Msg { return doneMsg{} })
}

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
	view := tea.View{AltScreen: true}
	var b strings.Builder
	// The repo's name stands under the logo.
	for i, text := range logo {
		b.WriteString(m.cut(voyageStyle.Foreground(lipgloss.Color(logoColours[i])).Render(text)))
		b.WriteString("\n")
	}
	b.WriteString(m.cut(dimStyle.Render(m.repo)))
	b.WriteString("\n\n")
	b.WriteString(m.cut(m.bar()))
	b.WriteString("\n\n")
	switch {
	case m.err != nil:
		b.WriteString(needsStyle.Render(fmt.Sprintf("Error: %v", m.err)))
		b.WriteString("\n")
	case !m.loaded:
		b.WriteString("Loading…\n")
	default:
		for _, i := range m.visible() {
			if i == m.selected {
				b.WriteString(barMark)
				b.WriteString(m.cut(m.rows[i].Lit))
			} else {
				b.WriteString(m.cut(m.rows[i].Text))
			}
			b.WriteString("\n")
		}
		// Without a voyage to show, the tree says why, under the governor.
		none := ""
		switch {
		case len(m.all) == 0:
			none = "No voyages."
		case len(m.views) == 0:
			none = "No voyages match."
		}
		if none != "" {
			if len(m.rows) > 0 {
				b.WriteString("\n")
			}
			b.WriteString(none + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(m.footer())
	view.Content = m.margin(b.String())
	return view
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
		text += dimStyle.Render(fmt.Sprintf("  %d of %d", len(m.views), len(m.all)))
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
	if m.act.Open != nil {
		enter = "open"
	}
	items := []string{"↑↓ move", "enter " + enter, "/ filter", "n new", "c close", "r resume", "d delete", "q quit"}
	if m.governor != nil {
		items = slices.Insert(items, 3, "g governor")
	}
	switch {
	case m.mode == modeFilter:
		items = []string{"↑↓ move", "enter keep", "esc clear"}
	case m.filter != "":
		items = slices.Insert(items, 3, "esc clear")
	}
	keys := dimStyle.Render(wrap(items, m.room()))
	said := lipgloss.NewStyle().Width(m.room()) // wraps to the pane
	switch {
	case m.said == "":
		return keys
	case m.failed:
		said = said.Inherit(needsStyle)
	}
	return said.Render(m.said) + "\n" + keys
}

// visible returns the rows that fit the window, scrolled to the selection.
func (m *Model) visible() []int {
	// The logo, the repo, the filter and three empty lines stand around
	// the rows, over the footer.
	room := m.height - len(logo) - 5 - lipgloss.Height(m.footer())
	if m.height > 0 {
		room = max(room, 1) // the selected line at least
	}
	if room <= 0 || room >= len(m.rows) {
		room = len(m.rows)
	}
	first := min(max(m.selected-room+1, 0), len(m.rows)-room)
	rows := make([]int, 0, room)
	for i := first; i < first+room; i++ {
		rows = append(rows, i)
	}
	return rows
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

package ui

import (
	"fmt"
	"os/exec"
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
// New, Close, Resume, Remove, Forget and EndGovernor returns a line saying
// what happened.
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
	// Forget takes a closed voyage off the tree, and keeps everything of
	// it.
	Forget func(name string) (string, error)
	// Governor makes sure the governor's session runs and returns its id.
	// In Rex it shows the governor's pane too; elsewhere the screen
	// attaches this terminal to the session.
	Governor func() (sessionID string, err error)
	// EndGovernor ends the governor's session, so that the next one starts
	// anew.
	EndGovernor func() (string, error)
	// SetUp gives a repo without a fleet its fleet, and returns a line
	// saying what to do next.
	SetUp func() (string, error)
	// News brings the repo's role files up to this build's and returns a
	// line on what the user has not gone through yet, "" for nothing, and
	// whether there is something in it to go through with Claude.
	News func() (line string, talk bool, err error)
	// Discuss returns the Claude Code session that goes through the news
	// with the user, to run in this terminal.
	Discuss func() (*exec.Cmd, error)
	// Read notes that the user has gone through the news, or put it away.
	Read func() error
}

type loadedMsg struct {
	fleet Fleet
	err   error
	again bool // schedule the next refresh
}

type tickMsg struct{}

// newsMsg is what a new build did to the repo's role files.
type newsMsg struct {
	line string
	talk bool
	err  error
}

// firstMsg is the screen's start: the news, and then the first load, which
// reads the role files the news may have changed.
type firstMsg struct {
	news   newsMsg
	loaded loadedMsg
}

// sessionMsg is the session on the news, ready to take the terminal.
type sessionMsg struct{ session *exec.Cmd }

// talkedMsg says that the session on the news has ended.
type talkedMsg struct{ err error }

// doneMsg ends an action.
type doneMsg struct {
	said   string
	err    error
	want   string // the id of the voyage to select
	attach string // the session to attach this terminal to, outside Rex
}

// asideMsg ends something done beside the actions, such as showing a pane.
// An action under way goes on.
type asideMsg struct{ err error }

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
	// Version is the build's version, shown beside the logo. Empty shows
	// none.
	Version string

	load     Loader
	act      Actions
	repo     string
	fresh    bool              // the repo has no fleet yet
	welcome  string            // what setting one up writes
	stale    bool              // a new build is installed over the one running
	news     string            // what a new build did to the role files, until read
	talk     bool              // the news is worth a session with Claude
	governor *voyage.AgentView // the governor, when the loader has one
	all      []voyage.View     // every voyage
	views    []voyage.View     // the voyages the filter lets through
	rows     []Row
	selected int  // index into rows
	unfolded bool // the closed voyages are shown, also when they fold
	err      error
	loaded   bool
	height   int
	width    int

	mode   int
	ask    askMsg // the question asked
	filter string // what the shown voyages must hold
	want   string // the id of the voyage to select after the next load
	busy   string // the action under way
	said   string // how the last action went
	failed bool
}

// NewModel returns the screen for the repo with the given name.
func NewModel(repo string, load Loader, act Actions) *Model {
	return &Model{load: load, act: act, repo: repo}
}

// Run shows the screen until the user quits. version is the build's, and
// stands beside the logo.
func Run(repo, version string, load Loader, act Actions) error {
	m := NewModel(repo, load, act)
	m.Version = version
	_, err := tea.NewProgram(m).Run()
	return err
}

func (m *Model) Init() tea.Cmd {
	return m.first
}

// first brings the role files up to this build's, and then loads the fleet
// and starts the refreshes.
func (m *Model) first() tea.Msg {
	return firstMsg{news: m.readNews(), loaded: m.refresh().(loadedMsg)}
}

// readNews asks what a new build did to the role files.
func (m *Model) readNews() newsMsg {
	if m.act.News == nil {
		return newsMsg{}
	}
	line, talk, err := m.act.News()
	return newsMsg{line: line, talk: talk, err: err}
}

// setNews takes the news in. News that cannot be had is an error like any
// other, and the tree goes on without.
func (m *Model) setNews(msg newsMsg) {
	m.news, m.talk = msg.line, msg.talk
	if msg.err != nil {
		m.news, m.said, m.failed = "", fmt.Sprintf("Error: %v", msg.err), true
	}
}

// take takes a load in, and schedules the next one when it was a refresh.
func (m *Model) take(msg loadedMsg) tea.Cmd {
	m.setFleet(msg.fleet, msg.err)
	if msg.again {
		return tea.Tick(refreshEvery, func(time.Time) tea.Msg { return tickMsg{} })
	}
	return nil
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
	case firstMsg:
		m.setNews(msg.news)
		return m, m.take(msg.loaded)
	case loadedMsg:
		return m, m.take(msg)
	case talkedMsg:
		// The session is over: the news is read, and what still waits for
		// the user is found again.
		if msg.err != nil {
			m.said, m.failed = fmt.Sprintf("Error: %v", msg.err), true
		}
		return m, func() tea.Msg {
			if err := m.act.Read(); err != nil {
				return newsMsg{err: err}
			}
			return m.readNews()
		}
	case newsMsg:
		m.setNews(msg)
		return m, m.reload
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
			return m, tea.ExecProcess(claude.Attach(msg.attach), func(error) tea.Msg { return asideMsg{} })
		}
		return m, m.reload
	case asideMsg:
		switch {
		case msg.err != nil:
			m.said, m.failed = fmt.Sprintf("Error: %v", msg.err), true
		case m.failed:
			m.said, m.failed = "", false
		}
		return m, m.reload
	case sessionMsg:
		return m, tea.ExecProcess(msg.session, func(err error) tea.Msg { return talkedMsg{err} })
	case askMsg:
		m.mode, m.ask = modeConfirm, msg
	case tea.KeyPressMsg:
		if m.fresh {
			return m, m.welcomeKey(msg.String())
		}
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

// welcomeKey handles a key in a repo without a fleet: Enter sets one up,
// and the tree's other keys have nothing to act on yet.
func (m *Model) welcomeKey(key string) tea.Cmd {
	switch key {
	case "ctrl+c", "q", "esc":
		return tea.Quit
	case "enter":
		return m.run("Setting up…", m.act.SetUp)
	}
	return nil
}

// key handles a key in the tree.
func (m *Model) key(key string) tea.Cmd {
	name, _ := m.selection()
	switch key {
	case "ctrl+c", "q":
		return tea.Quit
	case "esc":
		// Esc takes a filter away, and then the news, before it quits.
		switch {
		case m.filter != "":
			m.filter = ""
			m.show()
		case m.news != "":
			m.news = ""
			return func() tea.Msg {
				if err := m.act.Read(); err != nil {
					return asideMsg{err}
				}
				return nil
			}
		default:
			return tea.Quit
		}
	case "u":
		// The news of a new build, gone through with Claude in this
		// terminal.
		if m.news != "" && m.talk && m.busy == "" {
			return func() tea.Msg {
				session, err := m.act.Discuss()
				if err != nil {
					return asideMsg{err}
				}
				return sessionMsg{session}
			}
		}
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
	case "f":
		// Forgetting loses nothing, so it asks nothing.
		if name != "" {
			return m.run("Forgetting "+name+"…", func() (string, error) { return m.act.Forget(name) })
		}
	case "d":
		if name != "" && m.busy == "" {
			return func() tea.Msg {
				question, err := m.act.Ask(name)
				if err != nil {
					return asideMsg{err}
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
	m.fresh, m.welcome, m.stale = fleet.Fresh, fleet.Welcome, fleet.Stale
	m.show()
}

// show lays out the governor and the voyages that pass the filter, and
// keeps the selection where it was: on the governor, or on the same voyage
// and agent where they are still shown. A voyage that is gone, as one just
// forgotten or deleted, leaves it on the line that takes its place. With
// nothing to keep it goes to the first voyage, and to the governor when
// there is none.
func (m *Model) show() {
	id, role := m.selectedID()
	onGovernor, onFold, was := m.onGovernor(), m.onFold(), m.selected
	gone := id != "" && !slices.ContainsFunc(m.all, func(v voyage.View) bool { return v.ID == id })
	if m.want != "" {
		for _, v := range m.all {
			if v.ID != m.want {
				continue
			}
			id, role, m.want, onGovernor, onFold = v.ID, "", "", false, false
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
	m.rows = FleetRows(Fleet{Governor: m.governor, Voyages: views, Foldable: m.filter == "", Unfolded: m.unfolded}, time.Now())
	m.selected = -1
	first, fold := -1, -1 // the first voyage's line, and the closed voyages' heading
	for i, r := range m.rows {
		if r.Governor && onGovernor || r.Fold && onFold {
			m.selected = i
		}
		if r.Voyage >= 0 && first < 0 {
			first = i
		}
		if r.Fold {
			fold = i
		}
		if r.Voyage < 0 || onGovernor || onFold || views[r.Voyage].ID != id {
			continue
		}
		if r.Agent < 0 && (role == "" || m.selected < 0) {
			m.selected = i
		}
		if r.Agent >= 0 && views[r.Voyage].Agents[r.Agent].Role == role {
			m.selected = i
		}
	}
	// A voyage folded away, as one just closed, leaves the selection on
	// the heading it is folded into.
	if m.selected < 0 && id != "" && fold >= 0 && slices.ContainsFunc(views, func(v voyage.View) bool { return v.ID == id && v.Closed }) {
		m.selected = fold
	}
	if m.selected < 0 && gone && len(m.rows) > 0 {
		m.selected = min(was, len(m.rows)-1)
		if !m.rows[m.selected].selectable() {
			m.move(-1)
		}
		if !m.rows[m.selected].selectable() {
			m.selected = -1
		}
	}
	if m.selected < 0 {
		m.selected = first
	}
	if m.selected < 0 {
		m.move(1)
	}
}

// onFold says whether the heading of the closed voyages is the selected
// line.
func (m *Model) onFold() bool {
	return m.selected >= 0 && m.selected < len(m.rows) && m.rows[m.selected].Fold
}

// onGovernor says whether the governor's line is the selected one.
func (m *Model) onGovernor() bool {
	return m.selected >= 0 && m.selected < len(m.rows) && m.rows[m.selected].Governor
}

// selection names the selected voyage and, on an agent's line, its role.
// On the governor's line it names none.
func (m *Model) selection() (name, role string) {
	v, role := m.selectedVoyage()
	return v.Name, role
}

// selectedID is selection by the voyage's id, which stays when the voyage
// is renamed.
func (m *Model) selectedID() (id, role string) {
	v, role := m.selectedVoyage()
	return v.ID, role
}

func (m *Model) selectedVoyage() (v voyage.View, role string) {
	if m.selected < 0 || m.selected >= len(m.rows) || m.rows[m.selected].Voyage < 0 {
		return voyage.View{}, ""
	}
	r := m.rows[m.selected]
	v = m.views[r.Voyage]
	if r.Agent >= 0 {
		role = v.Agents[r.Agent].Role
	}
	return v, role
}

// move steps the selection past lines that cannot be selected.
func (m *Model) move(step int) {
	for i := m.selected + step; i >= 0 && i < len(m.rows); i += step {
		if m.rows[i].selectable() {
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
// the governor, and on the heading of the closed voyages it folds them or
// shows them.
func (m *Model) attach() tea.Cmd {
	if m.selected < 0 || m.selected >= len(m.rows) {
		return nil
	}
	r := m.rows[m.selected]
	switch {
	case r.Governor:
		return m.openGovernor()
	case r.Fold:
		m.unfolded = !m.unfolded
		m.show()
		return nil
	}
	agent := m.views[r.Voyage].Agents[max(r.Agent, 0)]
	if m.act.Open != nil {
		name := m.views[r.Voyage].Name
		return func() tea.Msg { return asideMsg{m.act.Open(name, agent.Role)} }
	}
	if agent.State == voyage.NotStarted || agent.State == voyage.Stopped {
		return nil
	}
	return tea.ExecProcess(claude.Attach(agent.SessionID), func(error) tea.Msg { return asideMsg{} })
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
	// The build's version stands beside the logo, on the line its letters
	// stand on, and the repo's name under it.
	for i, text := range logo {
		line := voyageStyle.Foreground(lipgloss.Color(logoColours[i])).Render(text)
		if i == len(logo)-1 && m.Version != "" {
			line += "  " + dimStyle.Render(m.Version)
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
	switch {
	case m.err != nil:
		b.WriteString(needsStyle.Render(fmt.Sprintf("Error: %v", m.err)))
		b.WriteString("\n")
	case !m.loaded:
		b.WriteString("Loading…\n")
	case m.fresh:
		b.WriteString(prose(m.welcome, m.room()))
		b.WriteString("\n")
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
	switch {
	case m.onFold() && m.unfolded:
		enter = "fold"
	case m.onFold():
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

package ui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/voyage"
)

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

// keep notes the switches for the next start, before anything else is done:
// of two quick presses the last must be the one that is kept. When that
// fails the key has worked all the same, until the screen quits.
func (m *Model) keep() {
	if m.act.Keep == nil {
		return
	}
	if err := m.act.Keep(m.switches); err != nil {
		m.fail(fmt.Errorf("the screen will not remember this: %w", err))
	}
}

// key handles a key in the tree.
func (m *Model) key(key string) tea.Cmd {
	name := m.current().voyage.Name // none on the governor's line
	switch key {
	case "ctrl+c", "q":
		return tea.Quit
	case "esc":
		// Esc takes away how the last action went, then a filter, and then
		// the news, before it quits. It leaves the list of keys and verbose
		// mode on: only their own keys turn them off.
		switch {
		case m.said != "":
			m.said, m.failed = "", false
		case m.filter != "":
			m.filter = ""
			m.show()
		case m.news != "":
			m.news = ""
			return m.putAway
		default:
			return tea.Quit
		}
	case "u":
		// The news of a new build, gone through with Claude in this
		// terminal.
		if m.news != "" && m.busy == "" {
			return m.discuss
		}
	case "v":
		// Verbose mode: more about each voyage and agent, asked for only
		// while it is on.
		m.switches.Details = !m.switches.Details
		m.keep()
		m.show()
		return m.fetch()
	case "?":
		// The keys, listed with what each does.
		m.switches.Keys = !m.switches.Keys
		m.keep()
	case "/":
		m.mode = modeFilter
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "right", "l":
		m.in()
	case "left", "h":
		m.out()
	case "enter":
		return m.attach()
	case "g":
		// The governor from anywhere in the tree.
		if i := m.find(spot{kind: governorRow}); i >= 0 {
			m.selected = i
			return m.openGovernor()
		}
	case "n":
		// A voyage starts at once, without a name: its admiral names it
		// when it knows what the voyage is for.
		return m.start("Starting a voyage…", func() doneMsg {
			created, said, err := m.act.New()
			return doneMsg{said: said, err: err, want: created}
		})
	case "s":
		return m.shell()
	case "c":
		// Through the terminal, which does not say whether it took it.
		if folder, ok := m.folder(); ok {
			m.said, m.failed = "Copied "+folder, false
			return tea.SetClipboard(folder)
		}
	case "p":
		if m.on(governorRow) && m.busy == "" && m.governorCan(voyage.Pause) {
			m.mode = modeConfirm
			m.ask = askMsg{"Pause the governor? Its session stops, and Enter brings it back with its conversation.", "Pausing the governor…", m.act.PauseGovernor}
		}
		if name != "" && m.busy == "" && m.can(voyage.Pause) {
			m.mode = modeConfirm
			m.ask = askMsg{"Pause " + name + "? Its agents stop.", "Pausing " + name + "…", func() (string, error) { return m.act.Pause(name) }}
		}
	case "a":
		if name != "" && m.busy == "" && m.can(voyage.Archive) {
			return func() tea.Msg {
				question, err := m.act.AskArchive(name)
				if err != nil {
					return asideMsg{err}
				}
				return askMsg{question, "Archiving " + name + "…", func() (string, error) { return m.act.Archive(name) }}
			}
		}
	case "f":
		// Forgetting loses nothing, but the voyage leaves the tree: it asks
		// first, as a slip of the key would be hard to see.
		if name != "" && m.busy == "" && m.can(voyage.Forget) {
			m.mode = modeConfirm
			m.ask = askMsg{"Forget " + name + "? It leaves the tree, and nothing is deleted: armada forget --undo brings it back.", "Forgetting " + name + "…", func() (string, error) { return m.act.Forget(name) }}
		}
	case "d":
		if m.on(governorRow) && m.busy == "" && m.governorCan(voyage.Delete) {
			m.mode = modeConfirm
			m.ask = askMsg{"End the governor's session? The next one starts anew.", "Ending the governor's session…", m.act.EndGovernor}
		}
		if name != "" && m.busy == "" && m.can(voyage.Delete) {
			return func() tea.Msg {
				question, err := m.act.AskDelete(name)
				if err != nil {
					return asideMsg{err}
				}
				return askMsg{question, "Deleting " + name + "…", func() (string, error) { return m.act.Delete(name) }}
			}
		}
	}
	return nil
}

// folder returns the folder of the selected line: the worktree of its
// voyage, and on the governor's line the main checkout. A voyage without one
// has the line under the tree say why, and other lines say nothing.
func (m *Model) folder() (path string, ok bool) {
	if m.on(governorRow) {
		return m.Root, true
	}
	if !m.on(voyageRow) && !m.on(agentRow) {
		return "", false
	}
	v := m.current().voyage
	if err := voyage.CheckWorktree(v.Name, v.State, v.Quick); err != nil {
		m.fail(err)
		return "", false
	}
	return v.Worktree, true
}

// shell shows the shell of the selected line's folder in a pane beside the
// tree. It runs beside the actions, as Enter does in Rex, and not while
// another pane opens.
func (m *Model) shell() tea.Cmd {
	if _, ok := m.folder(); !ok {
		return nil
	}
	if m.act.Shell == nil {
		m.fail(errors.New("a shell pane needs Rex: start Armada in a Rex terminal"))
		return nil
	}
	if m.aside != "" {
		return nil
	}
	name := m.current().voyage.Name // none on the governor's line
	m.aside = "Opening a shell in " + cmp.Or(name, "the main checkout") + "…"
	return func() tea.Msg { return openedMsg{m.act.Shell(name)} }
}

// can says whether the selected voyage can take the step. When it cannot,
// the line under the tree says why, and which step comes first.
func (m *Model) can(step string) bool {
	v := m.current().voyage
	if err := voyage.CheckStep(v.Name, v.State, step, v.Quick); err != nil {
		m.fail(err)
		return false
	}
	return true
}

// governorCan says whether the governor can take the step: a pause when its
// session runs, and an end, the governor's delete, when it is paused. A
// governor that never started can take neither, and nothing is said. When it
// cannot, the line under the tree says why.
func (m *Model) governorCan(step string) bool {
	switch state := m.governor.State; {
	case state == voyage.NotStarted:
		return false
	case step == voyage.Pause && state == voyage.Stopped:
		m.fail(errors.New("the governor is paused already: Enter brings it back"))
		return false
	case step == voyage.Delete && state != voyage.Stopped:
		m.fail(errors.New("the governor runs: pause it first"))
		return false
	}
	return true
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

// start starts an action, unless one is under way.
func (m *Model) start(busy string, action func() doneMsg) tea.Cmd {
	if m.busy != "" {
		return nil
	}
	m.busy, m.said = busy, ""
	return func() tea.Msg { return action() }
}

// run starts an action that says what it did, and no more.
func (m *Model) run(busy string, action func() (string, error)) tea.Cmd {
	return m.start(busy, func() doneMsg {
		said, err := action()
		return doneMsg{said: said, err: err}
	})
}

// openGovernor shows the governor, starting its session or bringing it
// back when it does not run: in Rex as a pane beside the tree, elsewhere in
// this terminal.
func (m *Model) openGovernor() tea.Cmd {
	return m.start("Opening the governor…", func() doneMsg {
		sessionID, err := m.act.Governor()
		if m.act.Open != nil || err != nil {
			sessionID = "" // Rex shows it in a pane, and one that failed is not attached to
		}
		return doneMsg{err: err, attach: sessionID}
	})
}

// attach shows the selected agent, or the admiral on a voyage's line, and
// the governor on a quick voyage's: in Rex as a pane beside the tree,
// elsewhere in this terminal, coming back to the tree when the user leaves
// the session. A voyage that is paused or archived, or whose admiral or an
// agent that owes a letter does not run, is resumed first: in Rex the
// selected agent is then shown, and elsewhere Enter again attaches, or this
// one when an agent could not be brought back: see without. On the
// governor's line it shows the governor, and on the heading of the archived
// voyages it folds them or shows them.
func (m *Model) attach() tea.Cmd {
	r := m.current()
	agent := r.agent
	switch r.kind {
	case plainRow:
		return nil
	case governorRow:
		return m.openGovernor()
	case foldRow:
		m.unfolded = !m.unfolded
		m.show()
		return nil
	case voyageRow:
		// A quick voyage has no admiral: the governor is its agent, and
		// outside Rex Enter attaches to it, whatever the voyage's state.
		if !r.voyage.Quick {
			agent = r.voyage.Agents[0]
		} else if m.act.Open == nil {
			return m.openGovernor()
		}
	}
	// In Rex, Open resumes a voyage that needs it, and shows the selected
	// agent. It runs beside the actions, so that one voyage can be looked at
	// while another is paused, and says what it does meanwhile, as a resume
	// takes seconds. One voyage is shown at a time.
	if m.act.Open != nil {
		if m.aside != "" {
			return nil
		}
		name := r.voyage.Name
		m.aside = "Opening " + name + "…"
		if r.voyage.NeedsResume {
			m.aside = "Resuming " + name + "…"
		}
		return func() tea.Msg { return openedMsg{m.act.Open(name, agent.Role)} }
	}
	if r.voyage.NeedsResume {
		name := r.voyage.Name
		return m.start("Resuming "+name+"…", func() doneMsg {
			said, err := m.act.Resume(name)
			return doneMsg{said: said, err: err, attach: without(r.voyage, agent, err)}
		})
	}
	if gone(agent) {
		return nil
	}
	return tea.ExecProcess(claude.Attach(agent.SessionID), func(error) tea.Msg { return asideMsg{} })
}

// gone says whether the agent has no session that runs.
func gone(a voyage.AgentView) bool {
	return a.State == voyage.NotStarted || a.State == voyage.Stopped
}

// without returns the session to attach to after a resume that left agents
// behind, as it would each time: the selected agent's, or when that is one
// of them the admiral's. It is "" when the resume went well or failed
// altogether, and when the session did not run before it: Enter again then
// attaches.
func without(v voyage.View, agent voyage.AgentView, err error) string {
	left, ok := errors.AsType[voyage.NotBack](err)
	if !ok {
		return ""
	}
	if slices.Contains(left.Roles, agent.Role) {
		agent = v.Agents[0]
	}
	if gone(agent) {
		return ""
	}
	return agent.SessionID
}

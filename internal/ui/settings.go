package ui

import tea "charm.land/bubbletea/v2"

// sessionMsg is the session on the settings, ready to take the terminal.
type sessionMsg struct{ session Session }

// endedMsg says that the session on the settings has ended.
type endedMsg struct {
	session Session
	err     error
}

// after finds how the session left things.
func (e endedMsg) after() tea.Msg {
	settled, err := e.session.After(e.err)
	return settledMsg{settled, err}
}

// settledMsg is how the session on the settings left things.
type settledMsg struct {
	Settled
	err error
}

// settings opens the session on the settings, in this terminal. It is an action
// like any other until the session has ended and what it left is known. In Rex it
// closes the panes beside the tree, so it waits for one that is opening.
func (m *Model) settings() tea.Cmd {
	if m.busy != "" || m.aside != "" {
		return nil
	}
	m.busy, m.said = "Opening the settings…", ""
	return func() tea.Msg {
		session, err := m.act.Settings()
		if err != nil {
			return doneMsg{err: err}
		}
		return sessionMsg{session}
	}
}

// settled takes in how the session left things: what is said of it stands under
// what went wrong, when both are there.
func (m *Model) settled(msg settledMsg) {
	m.busy, m.news, m.switches = "", msg.News, msg.Switches
	m.said, m.failed = msg.Said, false
	if msg.err != nil {
		m.fail(msg.err)
		if msg.Said != "" {
			m.said += "\n" + msg.Said
		}
	}
}

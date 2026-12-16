package ui

import (
	"os/exec"

	tea "charm.land/bubbletea/v2"
)

// newsMsg is what a new build did to the repo's role files.
type newsMsg struct {
	line string
	talk bool
	err  error
}

// sessionMsg is the session on the news, ready to take the terminal.
type sessionMsg struct{ session *exec.Cmd }

// talkedMsg says that the session on the news has ended.
type talkedMsg struct{ err error }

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
		m.news = ""
		m.fail(msg.err)
	}
}

// discuss goes through the news with Claude, in this terminal.
func (m *Model) discuss() tea.Msg {
	session, err := m.act.Discuss()
	if err != nil {
		return asideMsg{err}
	}
	return sessionMsg{session}
}

// talked notes that the news is read, after the session on it, and finds
// again what still waits for the user.
func (m *Model) talked() tea.Msg {
	if err := m.act.Read(); err != nil {
		return newsMsg{err: err}
	}
	return m.readNews()
}

// putAway notes that the news is read without a word on it.
func (m *Model) putAway() tea.Msg {
	if err := m.act.Read(); err != nil {
		return asideMsg{err}
	}
	return nil
}

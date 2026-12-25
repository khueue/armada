package ui

import (
	"os/exec"

	tea "charm.land/bubbletea/v2"
)

// newsMsg is what a new build did to the repo's folder.
type newsMsg struct {
	news News
	err  error
}

// sessionMsg is the session on the news, ready to take the terminal.
type sessionMsg struct{ session *exec.Cmd }

// talkedMsg says that the session on the news has ended.
type talkedMsg struct{ err error }

// readNews asks what a new build did to the folder.
func (m *Model) readNews() newsMsg {
	if m.act.News == nil {
		return newsMsg{}
	}
	news, err := m.act.News()
	return newsMsg{news: news, err: err}
}

// setNews takes the news in. An update that failed is an error like any other,
// and the news there is stands all the same.
func (m *Model) setNews(msg newsMsg) {
	m.news = msg.news
	if msg.err != nil {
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
// again what still waits for the user. When that cannot be noted the news stays.
func (m *Model) talked() tea.Msg {
	err := m.act.Read()
	msg := m.readNews()
	if err != nil {
		msg.err = err
	}
	return msg
}

// putAway notes that the news is read without a word on it.
func (m *Model) putAway() tea.Msg {
	if err := m.act.Read(); err != nil {
		return asideMsg{err}
	}
	return nil
}

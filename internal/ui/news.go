package ui

import tea "charm.land/bubbletea/v2"

// newsMsg is what a new build did to the repo's folder.
type newsMsg struct {
	news string
	err  error
}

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

// putAway notes that the news is read without a word on it.
func (m *Model) putAway() tea.Msg {
	if err := m.act.Read(); err != nil {
		return asideMsg{err}
	}
	return nil
}

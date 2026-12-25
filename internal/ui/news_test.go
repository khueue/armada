package ui

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestNews(t *testing.T) {
	// What a new build did to the role files stands over the keys, with a
	// session on offer, until the user has gone through it or put it away.
	line := "This build of Armada replaced admiral.md with its new default."
	var newsErr, discussErr, readErr error
	var calls []string
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{
		News: func() (News, error) {
			calls = append(calls, "news")
			return News{Line: line, Discuss: true}, newsErr
		},
		Discuss: func() (*exec.Cmd, error) {
			calls = append(calls, "discuss")
			return exec.Command("true"), discussErr
		},
		Read: func() error {
			calls = append(calls, "read")
			return readErr
		},
	})
	// The news is had before the first load, which reads the files it may
	// have changed, and the refreshes start as before.
	_, tick := m.Update(m.Init()())
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	if tick == nil || !m.loaded || !slices.Equal(calls, []string{"news"}) {
		t.Fatalf("the start: loaded %v, calls %v", m.loaded, calls)
	}
	want := "\n This build of Armada replaced admiral.md with its new default.\n u goes through it with Claude · esc hides this\n\n nav:       ↑↓←→ move"
	if got := shown(m); !strings.Contains(got, want) {
		t.Errorf("the news: %s", got)
	}

	// u opens the session in this terminal. When it ends the news is
	// read, and asked for again: what still waits for the user stays.
	msg := press(m, "u")()
	session, ok := msg.(sessionMsg)
	if !ok || session.session.Path == "" {
		t.Fatalf("u: %T", msg)
	}
	if _, run := m.Update(msg); run == nil {
		t.Error("the session does not take the terminal")
	}
	line = "admiral.md has a new default that does not merge with your changes."
	_, after := m.Update(talkedMsg{})
	_, reload := m.Update(after())
	if reload == nil || !slices.Equal(calls, []string{"news", "discuss", "read", "news"}) || !strings.Contains(shown(m), "\n admiral.md has a new default that does not merge with your changes.\n u goes") {
		t.Errorf("after the session: calls %v\n%s", calls, shown(m))
	}
	// A session that ended badly is said, and so is a read that failed.
	readErr = errors.New("disk full")
	_, after = m.Update(talkedMsg{err: errors.New("exit status 1")})
	if !strings.Contains(shown(m), "Error: exit status 1") {
		t.Errorf("a session that failed: %s", shown(m))
	}
	m.Update(after())
	if got := shown(m); !strings.Contains(got, "Error: disk full") || !strings.Contains(got, "\n u goes through") {
		t.Errorf("a read that failed: %s", got)
	}
	readErr = nil

	// A session that cannot start is said too.
	m.setNews(newsMsg{news: News{Line: line, Discuss: true}})
	discussErr = errors.New("nothing to go through")
	m.Update(press(m, "u")())
	if !strings.Contains(shown(m), "Error: nothing to go through") {
		t.Errorf("a session that cannot start: %s", shown(m))
	}

	// Esc takes away how the last action went first, then a filter, then
	// the news, and then quits.
	m.filter = "solo"
	if got := shown(m); !strings.Contains(got, "esc clear") || strings.Contains(got, "q/esc") {
		t.Errorf("the keys under a notice: %s", got)
	}
	if press(m, "esc") != nil || m.said != "" || m.failed || m.filter == "" || strings.Contains(shown(m), "Error: ") {
		t.Errorf("esc with a notice: said %q, filter %q", m.said, m.filter)
	}
	press(m, "esc")
	if m.filter != "" || m.news.Line == "" {
		t.Errorf("esc with a filter: filter %q, news %+v", m.filter, m.news)
	}
	calls = nil
	hide := press(m, "esc")
	if m.news != (News{}) || hide == nil || hide() != nil || !slices.Equal(calls, []string{"read"}) || strings.Contains(shown(m), "esc hides this") {
		t.Errorf("esc with news: %+v, calls %v", m.news, calls)
	}
	if quit := press(m, "esc"); quit == nil {
		t.Error("esc with nothing to take away does not quit")
	} else if _, ok := quit().(tea.QuitMsg); !ok {
		t.Error("esc with nothing to take away does not quit")
	}
	// A read that fails when the news is put away is said.
	m.setNews(newsMsg{news: News{Line: line, Discuss: true}})
	readErr = errors.New("disk full")
	m.Update(press(m, "esc")())
	if !strings.Contains(shown(m), "Error: disk full") {
		t.Errorf("hiding with a read that failed: %s", shown(m))
	}

	// News with nothing to go through is only there to hide: u is off.
	m.said, m.failed = "", false
	readErr, calls = nil, nil
	m.setNews(newsMsg{news: News{Line: "This build of Armada moved its own files."}})
	if got := shown(m); !strings.Contains(got, "\n This build of Armada moved its own files.\n esc hides this\n\n nav:") || strings.Contains(got, "u goes through") {
		t.Errorf("news to hide: %s", got)
	}
	if press(m, "u") != nil {
		t.Error("u opens a session on news with nothing to go through")
	}
	if hide := press(m, "esc"); hide == nil || hide() != nil || m.news != (News{}) || !slices.Equal(calls, []string{"read"}) {
		t.Errorf("hiding it: %+v, calls %v", m.news, calls)
	}

	// An update that failed is an error, and the news there is stands with it, u
	// too.
	m.said = ""
	newsErr = errors.New("no such role")
	m.Update(m.first())
	if got := shown(m); !strings.Contains(got, "Error: no such role") || !strings.Contains(got, "\n "+line+"\n u goes through it with Claude · esc hides this\n") || !strings.Contains(got, "solo") {
		t.Errorf("news beside an error: %s", got)
	}
	if press(m, "u") == nil {
		t.Error("u is off beside an error")
	}
	// Without news the error stands alone, and the tree goes on.
	m.said = ""
	newsErr, m.act.News = nil, func() (News, error) { return News{}, errors.New("no record") }
	m.Update(m.first())
	if got := shown(m); !strings.Contains(got, "Error: no record") || strings.Contains(got, "esc hides this") || !strings.Contains(got, "solo") {
		t.Errorf("news that cannot be had: %s", got)
	}
	// Without news nothing is shown, and u does nothing.
	quiet := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample()}, nil }, Actions{})
	quiet.Update(quiet.Init()())
	if strings.Contains(shown(quiet), "esc hides") || press(quiet, "u") != nil {
		t.Error("a screen without news shows some")
	}
}

func TestStaleBuild(t *testing.T) {
	// When a new build is installed over the one that draws the screen,
	// the screen says so, over whatever else it has to say.
	stale := false
	m := NewModel("repo", func() (Fleet, error) { return Fleet{Voyages: sample(), Stale: stale}, nil }, Actions{})
	m.Update(m.refresh())
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	if got := m.View().Content; strings.Contains(got, "A new build") {
		t.Errorf("a build that is the installed one: %s", got)
	}
	// Without a version the logo stands alone.
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, " ┗┻┛ ┛┗┗┗┻┗┻┗┻\n repo: repo\n\n") {
		t.Errorf("without a version: %s", got)
	}
	// The repo's name has a colour of its own.
	if got := m.View().Content; !strings.Contains(got, repoStyle.Render("repo")) {
		t.Errorf("the repo's name has no colour: %q", got)
	}
	stale = true
	m.said = "Voyage one closed, worktree kept"
	m.Update(m.refresh())
	if got := shown(m); !strings.Contains(got, "\n A new build of Armada is installed. Quit with q and start it again.\n ✓ Voyage one closed, worktree kept\n\n nav:       ↑↓←→ move") {
		t.Errorf("a build that was replaced: %s", got)
	}
}

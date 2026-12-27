package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/khueue/armada/internal/fleet"
)

func TestNews(t *testing.T) {
	// What a new build did to the folder stands over the keys, until the user
	// has gone through it or put it away.
	line := "This build of Armada replaced admiral.md with its new default."
	var newsErr, readErr error
	var calls []string
	m := NewModel("repo", func() (fleet.Fleet, error) { return fleet.Fleet{Voyages: sample()}, nil }, fleet.Actions{
		News: func() (string, error) {
			calls = append(calls, "news")
			return line, newsErr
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
	want := "\n This build of Armada replaced admiral.md with its new default.\n s goes through it with Claude · esc hides this\n\n nav:       ↑↓←→ move"
	if got := shown(m); !strings.Contains(got, want) {
		t.Errorf("the news: %s", got)
	}

	// Esc takes away how the last action went first, then a filter, then
	// the news, and then quits.
	m.fail(errors.New("no such thing"))
	m.filter = "solo"
	if got := shown(m); !strings.Contains(got, "esc clear") || strings.Contains(got, "q/esc") {
		t.Errorf("the keys under a notice: %s", got)
	}
	if press(m, "esc") != nil || m.said != "" || m.failed || m.filter == "" || strings.Contains(shown(m), "Error: ") {
		t.Errorf("esc with a notice: said %q, filter %q", m.said, m.filter)
	}
	press(m, "esc")
	if m.filter != "" || m.news == "" {
		t.Errorf("esc with a filter: filter %q, news %q", m.filter, m.news)
	}
	calls = nil
	hide := press(m, "esc")
	if m.news != "" || hide == nil || hide() != nil || !slices.Equal(calls, []string{"read"}) || strings.Contains(shown(m), "esc hides this") {
		t.Errorf("esc with news: %q, calls %v", m.news, calls)
	}
	if quit := press(m, "esc"); quit == nil {
		t.Error("esc with nothing to take away does not quit")
	} else if _, ok := quit().(tea.QuitMsg); !ok {
		t.Error("esc with nothing to take away does not quit")
	}
	// A read that fails when the news is put away is said.
	m.setNews(newsMsg{news: line})
	readErr = errors.New("disk full")
	m.Update(press(m, "esc")())
	if !strings.Contains(shown(m), "Error: disk full") {
		t.Errorf("hiding with a read that failed: %s", shown(m))
	}

	// An update that failed is an error, and the news there is stands with it.
	m.said = ""
	newsErr = errors.New("no such role")
	m.Update(m.first())
	if got := shown(m); !strings.Contains(got, "Error: no such role") || !strings.Contains(got, "\n "+line+"\n s goes through it with Claude · esc hides this\n") || !strings.Contains(got, "solo") {
		t.Errorf("news beside an error: %s", got)
	}
	// Without news the error stands alone, and the tree goes on.
	m.said = ""
	m.act.News = func() (string, error) { return "", errors.New("no record") }
	m.Update(m.first())
	if got := shown(m); !strings.Contains(got, "Error: no record") || strings.Contains(got, "esc hides this") || !strings.Contains(got, "solo") {
		t.Errorf("news that cannot be had: %s", got)
	}
	// Without news nothing is shown of any.
	quiet := NewModel("repo", func() (fleet.Fleet, error) { return fleet.Fleet{Voyages: sample()}, nil }, fleet.Actions{})
	quiet.Update(quiet.Init()())
	if strings.Contains(shown(quiet), "esc hides") {
		t.Error("a screen without news shows some")
	}
}

func TestStaleBuild(t *testing.T) {
	// When a new build is installed over the one that draws the screen,
	// the screen says so, over whatever else it has to say.
	stale := false
	m := NewModel("repo", func() (fleet.Fleet, error) { return fleet.Fleet{Voyages: sample(), Stale: stale}, nil }, fleet.Actions{})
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

package ui

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/khueue/armada/internal/gh"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/voyage"
)

// answer runs what the screen asked for and gives it the answers, as Bubble
// Tea does. It runs nothing that waits, such as a refresh's tick: the
// screens here are loaded with reload, which schedules none.
func answer(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			answer(m, c)
		}
	case workMsg, prMsg, turnMsg:
		m.Update(msg)
	}
}

// load loads the screen once and answers what it asks for.
func load(m *Model) {
	_, cmd := m.Update(m.reload())
	answer(m, cmd)
}

// calls counts what verbose mode asks for.
type calls struct {
	sync.Mutex
	work, pr, wrote map[string]int
}

func (c *calls) add(of map[string]int, key string) {
	c.Lock()
	defer c.Unlock()
	of[key]++
}

func (c *calls) total(of map[string]int) int {
	c.Lock()
	defer c.Unlock()
	n := 0
	for _, v := range of {
		n += v
	}
	return n
}

func TestVerbose(t *testing.T) {
	now := time.Now()
	idOf := func(ago time.Duration) string { return now.Add(-ago).Format("060102-150405") }
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"}
	open := voyage.View{
		ID: idOf(3*24*time.Hour + time.Hour), Name: "step-back", PR: 8, Active: now, Worktree: "/wt/open",
		Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Waiting, SessionID: "a1"},
			{Role: "shipwright", State: voyage.Stopped, SessionID: "s1"},
		},
	}
	paused := voyage.View{ID: idOf(2 * time.Hour), Name: "paused-one", State: voyage.Paused, Active: now, Worktree: "/wt/paused"}
	archived := voyage.View{ID: "old", Name: "gone", PR: 3, State: voyage.Archived, Active: now}
	for _, v := range []*voyage.View{&open, &paused, &archived} {
		v.Created, _ = voyage.CreatedAt(v.ID)
	}
	fleet := Fleet{Governor: &governor, Voyages: []voyage.View{open, paused, archived}}
	c := &calls{work: map[string]int{}, pr: map[string]int{}, wrote: map[string]int{}}
	act := Actions{
		Work: func(path string) (git.Work, error) {
			c.add(c.work, path)
			if path == "/wt/open" {
				return git.Work{Uncommitted: 2, Unpushed: 1, Pushed: true}, nil
			}
			return git.Work{Pushed: true}, nil
		},
		PR: func(number int) (gh.Status, error) {
			c.add(c.pr, prText(number))
			if number == 8 {
				return gh.Status{State: "merged", Checks: "pass"}, nil
			}
			return gh.Status{}, errors.New("gh: not logged in")
		},
		TurnEnd: func(session string) (time.Time, bool) {
			c.add(c.wrote, session)
			return now.Add(-2 * time.Hour), session == "a1"
		},
	}
	m := NewModel("infra", func() (Fleet, error) { return fleet, nil }, act)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 60})
	load(m)

	// Off, the screen asks for nothing, and shows the keys' short lines.
	if got := shown(m); strings.Contains(got, "old") || !strings.Contains(got, "v verbose") || c.total(c.work)+c.total(c.pr)+c.total(c.wrote) > 0 {
		t.Errorf("verbose mode off: %v %v %v\n%s", c.work, c.pr, c.wrote, got)
	}

	// On, it asks for the work in each worktree and each pull request's
	// state, once, and when the agents between turns came to them.
	answer(m, press(m, "v"))
	got := shown(m)
	for _, want := range []string{
		"\n   step-back   PR #8\n   │  " + open.ID + " · 3 days old · PR merged, checks pass\n   │  2 files not committed · 1 commit not pushed\n   ├─ admiral       ◆ awaiting you  2h00m\n   └─ shipwright    ■ stopped\n",
		"\n   paused-one  paused\n      " + paused.ID + " · 2 hours old\n      clean, all pushed\n",
		// An id that tells no time is shown alone.
		"\n   gone        PR #3\n      old\n",
		"\n   governor         ○ idle\n",
		"\n v      leave verbose mode",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("verbose mode lacks %q:\n%s", want, got)
		}
	}
	if c.work["/wt/open"] != 1 || c.work["/wt/paused"] != 1 || len(c.work) != 2 || c.pr["PR #8"] != 1 || c.pr["PR #3"] != 1 ||
		c.wrote["a1"] != 1 || c.wrote["g"] != 1 || len(c.wrote) != 2 {
		t.Errorf("asked for: %v %v %v", c.work, c.pr, c.wrote)
	}

	// The detail lines cannot be selected: moving steps over them.
	for range 8 {
		press(m, "down")
		if !m.current().selectable() {
			t.Fatalf("selected a line that cannot be: %q", m.current().text)
		}
	}
	for range 8 {
		press(m, "up")
	}
	if !m.on(governorRow) {
		t.Errorf("up to the top: %q", m.current().text)
	}

	// A refresh asks for the work again, and not for a merged pull request,
	// nor yet for one that failed, nor for a transcript looked for.
	load(m)
	if c.work["/wt/open"] != 2 || c.total(c.pr) != 2 || c.total(c.wrote) != 2 {
		t.Errorf("after a refresh: %v %v %v", c.work, c.pr, c.wrote)
	}
	// A minute on, the failed one is asked for again.
	seen := m.prs[archived.ID]
	seen.at = seen.at.Add(-prEvery)
	m.prs[archived.ID] = seen
	load(m)
	if c.pr["PR #3"] != 2 || c.pr["PR #8"] != 1 {
		t.Errorf("a minute on: %v", c.pr)
	}

	// An agent's time in its state starts when the screen sees it change.
	fleet.Voyages[0].Agents[1].State = voyage.Idle
	governor.State = voyage.Working
	load(m)
	if got := shown(m); !strings.Contains(got, "└─ shipwright    ○ idle  0s") || !strings.Contains(got, "governor         ● working  0s") {
		t.Errorf("after a change:\n%s", got)
	}

	// v leaves verbose mode, which then asks for nothing.
	press(m, "v")
	before := c.total(c.work) + c.total(c.pr) + c.total(c.wrote)
	load(m)
	if got := shown(m); m.verbose || strings.Contains(got, "days old") || strings.Contains(got, "0s") || c.total(c.work)+c.total(c.pr)+c.total(c.wrote) != before {
		t.Errorf("after v: %v %v %v\n%s", c.work, c.pr, c.wrote, got)
	}

	// ? does nothing now.
	press(m, "?")
	if m.verbose {
		t.Error("? turned verbose mode on")
	}
}

// Without the means to ask, verbose mode shows what it knows without them.
func TestVerboseWithoutActions(t *testing.T) {
	v := voyage.View{ID: "x", Name: "x", PR: 4, Active: time.Now(), Worktree: "/wt/x"}
	m := NewModel("infra", func() (Fleet, error) { return Fleet{Voyages: []voyage.View{v}}, nil }, Actions{})
	load(m)
	answer(m, press(m, "v"))
	if got := shown(m); !strings.Contains(got, "\n   x  PR #4\n      x\n\n") {
		t.Errorf("without actions:\n%s", got)
	}
}

func TestWorkText(t *testing.T) {
	for _, c := range []struct {
		work git.Work
		want string
	}{
		{git.Work{Pushed: true}, "clean, all pushed"},
		{git.Work{}, "all committed"},
		{git.Work{Uncommitted: 1}, "1 file not committed"},
		{git.Work{Uncommitted: 3, Pushed: true}, "3 files not committed · all pushed"},
		{git.Work{Pushed: true, NoCommits: true}, "clean, no commits yet"},
		{git.Work{Uncommitted: 7, Pushed: true, NoCommits: true}, "7 files not committed · no commits yet"},
		{git.Work{Unpushed: 2, Pushed: true}, "all committed · 2 commits not pushed"},
	} {
		if got := workText(c.work); got != c.want {
			t.Errorf("%+v: %q, want %q", c.work, got, c.want)
		}
	}
}

func TestOldness(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second:    "just started",
		time.Minute:         "1 minute old",
		90 * time.Minute:    "1 hour old",
		47 * time.Hour:      "1 day old",
		10 * 24 * time.Hour: "10 days old",
	} {
		if got := oldness(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

// An agent found at work when the screen starts has its time from its last
// prompt; one between turns from its transcript's last write. Before v
// neither is looked for.
func TestVerboseTimeAtStart(t *testing.T) {
	now := time.Now()
	v := voyage.View{ID: "x", Name: "x", Active: now, Agents: []voyage.AgentView{
		{Role: "admiral", State: voyage.Working, SessionID: "w"},
		{Role: "shipwright", State: voyage.Idle, SessionID: "i"},
	}}
	var asked []string
	var mu sync.Mutex
	look := func(kind string, ago time.Duration) func(string) (time.Time, bool) {
		return func(session string) (time.Time, bool) {
			mu.Lock()
			defer mu.Unlock()
			asked = append(asked, kind+" "+session)
			return now.Add(-ago), true
		}
	}
	m := NewModel("infra", func() (Fleet, error) { return Fleet{Voyages: []voyage.View{v}}, nil },
		Actions{TurnStart: look("turn", 35*time.Second), TurnEnd: look("ended", 5*time.Minute)})
	load(m)
	if got := shown(m); strings.Contains(got, "35s") || len(asked) > 0 {
		t.Errorf("before v: %v\n%s", asked, got)
	}
	answer(m, press(m, "v"))
	got := shown(m)
	if !strings.Contains(got, "├─ admiral       ● working  35s") || !strings.Contains(got, "└─ shipwright    ○ idle  5m") {
		t.Errorf("after v:\n%s", got)
	}
	load(m)
	if len(asked) != 2 {
		t.Errorf("asked: %v", asked)
	}
}

// In a pane of 28 lines the voyage's details are seen, and the list of
// keys gets what the tree leaves.
func TestVerboseInALowPane(t *testing.T) {
	now := time.Now()
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g"}
	v := voyage.View{ID: now.Add(-50 * time.Hour).Format("060102-150405"), Name: "step-back", Active: now, Worktree: "/wt", Agents: []voyage.AgentView{
		{Role: "admiral", State: voyage.Waiting, SessionID: "a"},
		{Role: "shipwright", State: voyage.Working, SessionID: "s"},
		{Role: "surveyor", State: voyage.Idle, SessionID: "r"},
	}}
	v.Created, _ = voyage.CreatedAt(v.ID)
	views := append([]voyage.View{v}, closedViews(10)[1:]...)
	m := NewModel("infra", func() (Fleet, error) { return Fleet{Governor: &governor, Voyages: views}, nil },
		Actions{Work: func(string) (git.Work, error) { return git.Work{Pushed: true}, nil }})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 28})
	load(m)
	answer(m, press(m, "v"))
	got := shown(m)
	if strings.Count(got, "\n") >= 28 || !strings.Contains(got, "│  "+v.ID+" · 2 days old\n") || !strings.Contains(got, "│  clean, all pushed\n") ||
		!strings.Contains(got, "└─ surveyor") || !strings.Contains(got, "ARCHIVED (10)") || !strings.HasSuffix(strings.TrimRight(got, "\n"), "…") {
		t.Errorf("in 28 lines:\n%s", got)
	}
}

// A tree that scrolls keeps the selected voyage's details in view with its
// line, also those of the last voyage, which have no line under them.
func TestVerboseScrollsToTheDetails(t *testing.T) {
	now := time.Now()
	var views []voyage.View
	for i := range 8 {
		v := voyage.View{ID: now.Add(-time.Duration(i+2) * 24 * time.Hour).Format("060102-150405"), Name: fmt.Sprintf("v%d", i), State: voyage.Paused, Active: now.Add(-time.Duration(i) * time.Minute)}
		v.Created, _ = voyage.CreatedAt(v.ID)
		views = append(views, v)
	}
	m := NewModel("infra", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	load(m)
	answer(m, press(m, "v"))
	for i := range views {
		got := shown(m)
		if name, _ := selection(m); name != views[i].Name || strings.Count(got, "\n") >= 20 || !strings.Contains(got, fmt.Sprintf("v%d  paused\n      %s · %d days old\n", i, views[i].ID, i+2)) {
			t.Fatalf("on %s, at %s:\n%s", views[i].Name, name, got)
		}
		press(m, "j")
	}
	if got := shown(m); strings.Contains(got, "v0  paused") {
		t.Errorf("the tree did not scroll:\n%s", got)
	}
}

// Only the voyages whose lines are shown are asked about: not the archived
// ones folded away, nor those the filter hides.
func TestVerboseAsksForShownVoyages(t *testing.T) {
	views := closedViews(10)
	views[0].PR, views[0].Worktree = 1, "/wt/open"
	for i := range views[1:] {
		views[i+1].PR = 100 + i
	}
	views = append(views, voyage.View{ID: "other", Name: "other", PR: 2, Active: now, Worktree: "/wt/other"},
		// A quick voyage has no worktree to ask about: the main checkout is
		// none of its.
		voyage.View{ID: "quick", Name: "quick", Quick: true, Active: now})
	var mu sync.Mutex
	asked := map[string]int{}
	add := func(what string) {
		mu.Lock()
		defer mu.Unlock()
		asked[what]++
	}
	m := NewModel("infra", func() (Fleet, error) { return Fleet{Voyages: views}, nil }, Actions{
		Work: func(path string) (git.Work, error) { add(path); return git.Work{}, nil },
		PR:   func(n int) (gh.Status, error) { add(prText(n)); return gh.Status{State: "open"}, nil },
	})
	m.filter = "open"
	load(m)
	answer(m, press(m, "v"))
	if len(asked) != 2 || asked["/wt/open"] != 1 || asked["PR #1"] != 1 {
		t.Errorf("under a filter, with the archived folded: %v", asked)
	}
	// Once shown, the others are asked about at the next refresh.
	m.filter = ""
	m.unfolded = true
	m.show()
	load(m)
	if asked["/wt/other"] != 1 || asked["PR #2"] != 1 || asked["PR #109"] != 1 || asked["PR #1"] != 1 || asked[""] != 0 {
		t.Errorf("all shown: %v", asked)
	}
}

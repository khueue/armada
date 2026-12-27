package web

import (
	"bytes"
	"html/template"
	"net/http"
	"path/filepath"
	"slices"
	"time"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/voyage"
)

var templates = template.Must(template.ParseFS(assets, "assets/*.html"))

// treeData is what the tree's template draws.
type treeData struct {
	Err   error
	Fresh bool // the repo's fleet is gone
	Stale bool

	Root     string // the main checkout, which is the governor's folder
	Governor *agentLine
	Sections []section
	Archived []voyageLine
	Fold     bool // the archived voyages fold into their heading

	Filter     string
	Shown, All int
}

type section struct {
	Title   string
	Voyages []voyageLine
}

// voyageLine is a voyage's line, with those of its agents.
type voyageLine struct {
	ID, Name string
	More     string // its pull request, or that it is paused
	Archived bool
	Worktree string   // "" for one that has none
	Steps    []string // what can be done with it now
	Agents   []agentLine
}

// agentLine is an agent's line, or the governor's.
type agentLine struct {
	Role, State string
	Mark        string // the sign for the state
	Class       string // the state's, for the style
	Age         string // how long it has worked
	Note        string
	Unread      int
	// Attach is the command that opens the agent's session, on the line of one
	// that waits for the user: the page cannot answer it.
	Attach string
}

// treeOf works out what the tree shows of the fleet, for a page with the
// filter.
func treeOf(f fleet.Fleet, err error, filter string, now time.Time) treeData {
	if err != nil || f.Fresh {
		return treeData{Err: err, Fresh: f.Fresh}
	}
	t := treeData{Stale: f.Stale, Filter: filter, All: len(f.Voyages)}
	if f.Governor != nil {
		line := agentLineOf(*f.Governor, now)
		line.Role = fleet.GovernorTitle
		if f.Governor.OldGuide {
			line.Note = fleet.OldGuide
		}
		t.Governor = &line
	}
	shown := slices.DeleteFunc(slices.Clone(f.Voyages), func(v voyage.View) bool { return !fleet.Matches(v, filter) })
	t.Shown = len(shown)
	sections := fleet.Split(shown, now)
	for _, s := range []struct {
		title   string
		voyages []voyage.View
	}{{"Today", sections.Today}, {"Older", sections.Older}} {
		if len(s.voyages) > 0 {
			t.Sections = append(t.Sections, section{s.title, voyageLines(s.voyages, now)})
		}
	}
	t.Archived = voyageLines(sections.Archived, now)
	t.Fold = filter == "" && len(t.Archived) > fleet.FoldOver
	return t
}

func voyageLines(views []voyage.View, now time.Time) []voyageLine {
	lines := make([]voyageLine, 0, len(views))
	for _, v := range views {
		line := voyageLine{ID: v.ID, Name: v.Name, More: fleet.PRText(v.PR), Archived: v.State == voyage.Archived, Worktree: v.Worktree, Steps: stepsOf(v)}
		if v.State == voyage.Paused {
			line.More = voyage.Paused
		}
		for _, a := range fleet.Agents(v) {
			line.Agents = append(line.Agents, agentLineOf(a, now))
		}
		lines = append(lines, line)
	}
	return lines
}

func agentLineOf(a voyage.AgentView, now time.Time) agentLine {
	line := agentLine{Role: a.Role, State: a.State, Mark: fleet.Mark(a.State), Unread: a.Unread}
	switch a.State {
	case voyage.Working:
		line.Class = "working"
	case voyage.Waiting:
		line.Class = "waiting"
		if a.SessionID != "" {
			line.Attach = "claude attach " + claude.ShortID(a.SessionID)
		}
	case voyage.NotStarted, voyage.Stopped:
		line.Class = "still"
	}
	if !a.Since.IsZero() {
		line.Age = fleet.Age(now.Sub(a.Since))
	}
	return line
}

// page answers with the whole page. It loads no fleet: the script asks for the
// tree at once.
func (s *Server) page(w http.ResponseWriter, _ *http.Request) {
	render(w, "page.html", struct{ Repo, Version string }{filepath.Base(s.root), s.Version})
}

// tree answers with the tree alone, for the page to put in place of the one
// it shows.
func (s *Server) tree(w http.ResponseWriter, r *http.Request) {
	f, err := s.fleet()
	data := treeOf(f, err, r.URL.Query().Get("q"), time.Now())
	data.Root = s.root
	render(w, "tree.html", data)
}

// render answers with the template, whole or not at all.
func render(w http.ResponseWriter, name string, data any) {
	var page bytes.Buffer
	if err := templates.ExecuteTemplate(&page, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = page.WriteTo(w) // a page that is gone needs no answer
}

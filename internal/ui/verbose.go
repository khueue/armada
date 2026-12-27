package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/gh"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/voyage"
)

// prEvery is how often verbose mode asks again for the state of a pull
// request that is not merged or closed.
const prEvery = time.Minute

// governorKey is the governor's key among the agents' states.
const governorKey = "governor"

// agentKey is an agent's key among the agents' states: its voyage's id and
// its role.
func agentKey(id, role string) string {
	return id + "/" + role
}

// stateMark is an agent's state as the screen last saw it, and since when it
// has been in it: zero while that is not known.
type stateMark struct {
	state, session string
	since          time.Time
	// between says that the agent is between turns, so that its state
	// started when its last turn ended. working says that
	// it is in a turn, which started at its last prompt.
	between, working bool
}

// prSeen is the state of a voyage's pull request as verbose mode last asked
// for it. ok is false while no answer has come.
type prSeen struct {
	number int
	status gh.Status
	ok     bool
	at     time.Time // when it was last asked for
}

// details is what verbose mode shows beyond the tree, as far as it is known.
type details struct {
	work  map[string]git.Work  // by voyage id
	prs   map[string]prSeen    // by voyage id
	marks map[string]stateMark // by agent key
}

// since returns how long the agent has been in its state, when that is known.
func (d *details) since(key string, now time.Time) (time.Duration, bool) {
	if d == nil {
		return 0, false
	}
	mark, ok := d.marks[key]
	if !ok || mark.since.IsZero() {
		return 0, false
	}
	return max(now.Sub(mark.since), 0), true
}

// workMsg, prMsg and turnMsg bring what verbose mode asked for.
type (
	workMsg struct {
		id   string
		work git.Work
		err  error
	}
	prMsg struct {
		id     string
		number int
		status gh.Status
		err    error
	}
	turnMsg struct {
		key, session, state string
		at                  time.Time
		ok                  bool
	}
)

// details returns what verbose mode shows, or nil when it is off.
func (m *Model) details() *details {
	if !m.switches.Details {
		return nil
	}
	return &details{work: m.work, prs: m.prs, marks: m.marks}
}

// track notes each agent's state, and since when it has been in it: since
// the screen saw it change, or saw the agent come, and for an agent at work
// since it was told of its letter. What was there at the first load is not
// known, but for the agents whose transcripts say it: when the last turn of
// one between turns ended, and when the turn of one at work started.
func (m *Model) track(fleet fleet.Fleet, now time.Time) {
	first := m.marks == nil
	marks := map[string]stateMark{}
	note := func(key string, a voyage.AgentView) {
		old, had := m.marks[key]
		mark := stateMark{state: a.State, session: a.SessionID, between: between(a), working: a.State == voyage.Working}
		switch {
		case had && old.state == a.State && old.session == a.SessionID:
			mark.since = old.since
		case !first:
			mark.since = now
		}
		if a.State == voyage.Working && !a.Since.IsZero() {
			mark.since = a.Since
		}
		marks[key] = mark
	}
	if g := fleet.Governor; g != nil {
		note(governorKey, *g)
	}
	for _, v := range fleet.Voyages {
		for _, a := range v.Agents {
			note(agentKey(v.ID, a.Role), a)
		}
	}
	m.marks = marks
}

// between says whether an agent is between turns: idle, or awaiting the
// user without a prompt in the middle of a turn.
func between(a voyage.AgentView) bool {
	return a.State == voyage.Idle || a.State == voyage.Waiting && !a.OnPrompt
}

// fetch asks, off the screen's thread, for what verbose mode shows and does
// not have, or has had for too long, of the voyages whose lines are shown:
// not of those folded away or filtered out. It asks for each worktree's
// work at every refresh, for each pull request's state about once a minute
// until it is merged or closed, and once for each agent found in its state
// at the first load, when that state started. An answer that is under way
// is not asked for again. Nothing is asked for while verbose mode is off.
func (m *Model) fetch() tea.Cmd {
	if !m.switches.Details {
		return nil
	}
	if m.asked == nil {
		m.asked, m.work, m.prs = map[string]bool{}, map[string]git.Work{}, map[string]prSeen{}
	}
	var cmds []tea.Cmd
	now := time.Now()
	ask := func(key string, cmd tea.Cmd) {
		if !m.asked[key] {
			m.asked[key] = true
			cmds = append(cmds, cmd)
		}
	}
	for _, r := range m.rows {
		if r.kind != voyageRow {
			continue
		}
		id, path, number := r.voyage.ID, r.voyage.Worktree, r.voyage.PR
		if path != "" && m.act.Work != nil {
			ask("work "+id, func() tea.Msg {
				w, err := m.act.Work(path)
				return workMsg{id: id, work: w, err: err}
			})
		}
		seen, had := m.prs[id]
		due := !had || seen.number != number || !(seen.ok && seen.status.Done()) && now.Sub(seen.at) >= prEvery
		if number != 0 && m.act.PR != nil && due {
			ask("pr "+id, func() tea.Msg {
				s, err := m.act.PR(number)
				return prMsg{id: id, number: number, status: s, err: err}
			})
		}
	}
	for key, mark := range m.marks {
		if !mark.since.IsZero() || mark.session == "" {
			continue
		}
		session, state := mark.session, mark.state
		look, kind := m.act.TurnEnd, "ended "
		switch {
		case mark.working:
			look, kind = m.act.TurnStart, "turn "
		case !mark.between:
			continue
		}
		if look != nil {
			ask(kind+session, func() tea.Msg {
				at, ok := look(session)
				return turnMsg{key: key, session: session, state: state, at: at, ok: ok}
			})
		}
	}
	return tea.Batch(cmds...)
}

// took takes in an answer that verbose mode asked for. A failed one leaves
// its part out, and is asked for again in its time.
func (m *Model) took(msg tea.Msg) {
	switch msg := msg.(type) {
	case workMsg:
		delete(m.asked, "work "+msg.id)
		if msg.err != nil {
			delete(m.work, msg.id)
		} else {
			m.work[msg.id] = msg.work
		}
	case prMsg:
		delete(m.asked, "pr "+msg.id)
		seen := m.prs[msg.id]
		if seen.number != msg.number {
			seen = prSeen{number: msg.number}
		}
		seen.at = time.Now()
		if msg.err == nil {
			seen.status, seen.ok = msg.status, true
		}
		m.prs[msg.id] = seen
	case turnMsg:
		// The question stays asked: a session's transcript is looked for
		// once for each.
		if mark, ok := m.marks[msg.key]; ok && msg.ok && mark.session == msg.session && mark.state == msg.state && mark.since.IsZero() {
			mark.since = msg.at
			m.marks[msg.key] = mark
		}
	}
	m.show()
}

// detailRows are the lines under a voyage's own in verbose mode, before its
// agents: its id, its age and its pull request's state, and what is not committed
// and not pushed in its worktree. Each part that is not known is left out,
// and a line with nothing in it. The lines hang on the voyage's branch when
// it has agents under it.
func detailRows(v voyage.View, d *details, agents bool, now time.Time) []row {
	if d == nil {
		return nil
	}
	// The id first: it is the name of the voyage's folder.
	first := []string{v.ID}
	if !v.Created.IsZero() {
		first = append(first, oldness(now.Sub(v.Created)))
	}
	if seen, ok := d.prs[v.ID]; ok && seen.ok && seen.number == v.PR && v.PR != 0 {
		pr := "PR " + seen.status.State
		if seen.status.Checks != "" {
			pr += ", checks " + seen.status.Checks
		}
		first = append(first, pr)
	}
	var lines []string
	if len(first) > 0 {
		lines = append(lines, strings.Join(first, " · "))
	}
	if w, ok := d.work[v.ID]; ok && v.Worktree != "" {
		lines = append(lines, workText(w))
	}
	lead := "   "
	if agents {
		lead = "│  "
	}
	rows := make([]row, 0, len(lines))
	for _, line := range lines {
		// The gutter's room, as the voyage's line has it before its name.
		rows = append(rows, row{text: strings.Repeat(" ", gutterWidth) + dimStyle.Render(lead+line), voyage: v})
	}
	return rows
}

// workText says what is not committed and not pushed in a worktree. Commits
// not pushed are left out where that is not known.
func workText(w git.Work) string {
	switch {
	case w.Uncommitted == 0 && w.NoCommits:
		return "clean, no commits yet"
	case w.Uncommitted == 0 && w.Pushed && w.Unpushed == 0:
		return "clean, all pushed"
	}
	parts := []string{"all committed"}
	if w.Uncommitted > 0 {
		parts[0] = count(w.Uncommitted, "file") + " not committed"
	}
	switch {
	case !w.Pushed:
	case w.NoCommits:
		parts = append(parts, "no commits yet")
	case w.Unpushed == 0:
		parts = append(parts, "all pushed")
	default:
		parts = append(parts, count(w.Unpushed, "commit")+" not pushed")
	}
	return strings.Join(parts, " · ")
}

// oldness says how old a voyage is, in its largest whole unit.
func oldness(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just started"
	case d < time.Hour:
		return count(int(d.Minutes()), "minute") + " old"
	case d < 24*time.Hour:
		return count(int(d.Hours()), "hour") + " old"
	}
	return count(int(d.Hours()/24), "day") + " old"
}

// count says how many of a thing there are.
func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

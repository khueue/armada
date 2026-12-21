package ui

import (
	"slices"
	"strings"
	"time"

	"github.com/khueue/armada/internal/voyage"
)

// setFleet takes a fresh load.
func (m *Model) setFleet(fleet Fleet, err error) {
	m.err = err
	m.loaded = true
	if err != nil {
		return
	}
	m.governor, m.all, m.beside = fleet.Governor, fleet.Voyages, fleet.Beside
	m.fresh, m.welcome, m.stale = fleet.Fresh, fleet.Welcome, fleet.Stale
	m.show()
}

// show lays out the governor and the voyages that pass the filter, and
// keeps the selection where it was: on the governor, or on the same voyage
// and agent where they are still shown. A voyage that is gone, as one just
// forgotten or deleted, leaves it on the line that takes its place. With
// nothing to keep it goes to the first voyage, and to the governor when
// there is none.
func (m *Model) show() {
	at, line := m.current().spot, m.selected
	// From an agent's line, the line that takes the place of a voyage that
	// is gone is reckoned from where the voyage's own line was.
	if at.kind == agentRow {
		line = m.find(spot{kind: voyageRow, id: at.id})
	}
	gone := at.id != "" && !slices.ContainsFunc(m.all, func(v voyage.View) bool { return v.ID == at.id })
	for _, v := range m.all {
		if m.want != "" && v.ID == m.want {
			at, m.want = spot{kind: voyageRow, id: v.ID}, ""
			if !matches(v, m.filter) {
				m.filter = "" // a voyage just started is not hidden
			}
		}
	}
	var views []voyage.View
	archived := false // the selected voyage is, and passes the filter
	for _, v := range m.all {
		if matches(v, m.filter) {
			views = append(views, v)
			archived = archived || v.State == voyage.Archived && v.ID == at.id
		}
	}
	fold := foldNever
	switch {
	case m.filter != "":
	case m.unfolded:
		fold = foldOpen
	default:
		fold = foldShut
	}
	m.shown, m.rows = len(views), layout(m.governor, views, m.details(), time.Now(), fold)

	m.selected = m.find(at)
	if m.selected < 0 {
		m.selected = m.find(spot{kind: voyageRow, id: at.id})
	}
	// A voyage folded away, as one just archived, leaves the selection on
	// the heading it is folded into.
	if m.selected < 0 && archived {
		m.selected = m.find(spot{kind: foldRow})
	}
	// It lands on a line that up and down stop on, as no line but right
	// steps into a voyage.
	if m.selected < 0 && gone {
		m.selected = min(line, len(m.rows)-1)
		if !m.current().outer() {
			m.step(-1)
		}
		if !m.current().outer() {
			m.selected = -1
		}
	}
	if m.selected < 0 {
		m.selected = slices.IndexFunc(m.rows, func(r row) bool { return r.kind == voyageRow })
	}
	if m.selected < 0 {
		m.step(1)
	}
}

// find returns the line that stands for the spot, or -1.
func (m *Model) find(at spot) int {
	return slices.IndexFunc(m.rows, func(r row) bool { return r.selectable() && r.spot == at })
}

// current is the selected line, or an empty one when none is.
func (m *Model) current() row {
	if m.selected < 0 || m.selected >= len(m.rows) {
		return row{}
	}
	return m.rows[m.selected]
}

// on says whether the selected line is of the given kind.
func (m *Model) on(k kind) bool {
	return m.current().kind == k
}

// move moves the selection up or down. Outside a voyage it passes over the
// agents' lines, as over the headings. On an agent's line it moves among the
// agents of that voyage, and at their ends it walks out: up onto the
// voyage's line, and down onto the next line that the voyage's line would
// move to, or nowhere when there is none.
func (m *Model) move(dir int) {
	at := m.current()
	if at.kind == agentRow {
		i := m.selected + dir
		for i >= 0 && i < len(m.rows) && !m.rows[i].selectable() {
			i += dir
		}
		if i >= 0 && i < len(m.rows) && m.rows[i].kind == agentRow && m.rows[i].id == at.id {
			m.selected = i
			return
		}
		if dir < 0 {
			m.out()
			return
		}
	}
	m.step(dir)
}

// step moves the selection to the next line up or down that up and down
// stop on from outside a voyage, and leaves it where it is when there is
// none.
func (m *Model) step(dir int) {
	for i := m.selected + dir; i >= 0 && i < len(m.rows); i += dir {
		if m.rows[i].outer() {
			m.selected = i
			return
		}
	}
}

// in steps into the selected voyage, onto its first agent's line. A line
// with no agents' lines under it keeps the selection.
func (m *Model) in() {
	at := m.current()
	if at.kind != voyageRow {
		return
	}
	if i := slices.IndexFunc(m.rows, func(r row) bool { return r.kind == agentRow && r.id == at.id }); i >= 0 {
		m.selected = i
	}
}

// out steps out of a voyage, from an agent's line onto the voyage's.
func (m *Model) out() {
	at := m.current()
	if at.kind != agentRow {
		return
	}
	if i := m.find(spot{kind: voyageRow, id: at.id}); i >= 0 {
		m.selected = i
	}
}

// matches says whether a voyage passes the filter. Each of the filter's
// words must be found, in either case: its letters in the voyage's name, in
// their order though not side by side, or the word as it stands in the pull
// request, which is too short to be guessed at.
func matches(v voyage.View, filter string) bool {
	name := strings.ToLower(v.Name)
	pr := strings.ToLower(prText(v.PR))
	for word := range strings.FieldsSeq(strings.ToLower(filter)) {
		if !spelled(name, word) && !strings.Contains(pr, word) {
			return false
		}
	}
	return true
}

// spelled says whether the text holds the word's letters in their order.
func spelled(text, word string) bool {
	letters := []rune(word)
	for _, r := range text {
		if len(letters) > 0 && r == letters[0] {
			letters = letters[1:]
		}
	}
	return len(letters) == 0
}

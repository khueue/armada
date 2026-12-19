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
	if m.selected < 0 && gone {
		m.selected = min(line, len(m.rows)-1)
		if !m.current().selectable() {
			m.move(-1)
		}
		if !m.current().selectable() {
			m.selected = -1
		}
	}
	if m.selected < 0 {
		m.selected = slices.IndexFunc(m.rows, func(r row) bool { return r.kind == voyageRow })
	}
	if m.selected < 0 {
		m.move(1)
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

// move steps the selection past lines that cannot be selected.
func (m *Model) move(step int) {
	for i := m.selected + step; i >= 0 && i < len(m.rows); i += step {
		if m.rows[i].selectable() {
			m.selected = i
			return
		}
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

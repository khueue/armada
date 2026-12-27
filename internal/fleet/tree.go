package fleet

import (
	"fmt"
	"slices"
	"time"

	"github.com/khueue/armada/internal/voyage"
)

// FoldOver is how many archived voyages a front end shows before it folds
// them into their heading.
const FoldOver = 9

// GovernorTitle is what the governor's line reads, in lower case as the
// agents' roles are.
const GovernorTitle = "governor"

// OldGuide is what the governor's line says when its guide has changed
// since its session read it.
const OldGuide = "old guide"

// Sections is the voyages as the tree parts them.
type Sections struct {
	Today, Older, Archived []voyage.View
}

// Split parts the voyages into the tree's sections. The open and paused
// voyages that changed today are in Today, and the other ones in Older, in the
// order they are given. The archived voyages are in Archived, the one archived
// last first.
func Split(views []voyage.View, now time.Time) Sections {
	var s Sections
	for _, v := range views {
		switch {
		case v.State == voyage.Archived:
			s.Archived = append(s.Archived, v)
		case sameDay(v.Active, now):
			s.Today = append(s.Today, v)
		default:
			s.Older = append(s.Older, v)
		}
	}
	slices.SortStableFunc(s.Archived, func(a, b voyage.View) int { return b.Active.Compare(a.Active) })
	return s
}

// sameDay says whether two times are on the same day, here.
func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Local().Date()
	by, bm, bd := b.Local().Date()
	return ay == by && am == bm && ad == bd
}

// Agents returns the agents that have a line under the voyage's: while it is
// open, those that have started, or that a letter waits for.
func Agents(v voyage.View) []voyage.AgentView {
	if v.State == voyage.Paused || v.State == voyage.Archived {
		return nil
	}
	var agents []voyage.AgentView
	for _, a := range v.Agents {
		if a.State != voyage.NotStarted || a.Unread > 0 {
			agents = append(agents, a)
		}
	}
	return agents
}

// Mark is the sign before an agent's state, which tells the states apart
// without their colours.
func Mark(state string) string {
	switch state {
	case voyage.Working:
		return "●"
	case voyage.Waiting:
		return "◆"
	case voyage.Stopped:
		return "■"
	}
	return "○"
}

// PRText is a pull request as the tree shows it and the filter finds it, or
// nothing when there is none.
func PRText(pr int) string {
	if pr == 0 {
		return ""
	}
	return fmt.Sprintf("PR #%d", pr)
}

// Age is how long something has lasted, as the tree says it.
func Age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

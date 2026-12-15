// Package ui draws the tree of voyages and agents.
package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/khueue/armada/internal/voyage"
)

var (
	voyageStyle   = lipgloss.NewStyle().Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	workingStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("117"))
	reportedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("156"))
	needsStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("215")).Bold(true)
	selectedStyle = lipgloss.NewStyle().Reverse(true)
)

// Row is one line of the tree.
type Row struct {
	Text string
	// Voyage and Agent index into the views; Agent is -1 on a voyage's
	// line, and Voyage is -1 on a section's heading and on the empty line
	// before it, which cannot be selected.
	Voyage int
	Agent  int
}

// Rows lays the voyages out as a tree: a line per voyage, with its agents
// under it. Voyages that changed today come first, under "today", and the
// rest under "older"; within each they keep their order.
func Rows(views []voyage.View, now time.Time) []Row {
	nameWidth, prWidth := 0, 0
	for _, v := range views {
		nameWidth = max(nameWidth, len(v.Name))
		prWidth = max(prWidth, len(prText(v.PR)))
	}

	var rows []Row
	for _, section := range []struct {
		title string
		today bool
	}{{"today", true}, {"older", false}} {
		first := true
		for i, v := range views {
			if sameDay(v.Active, now) != section.today {
				continue
			}
			if first {
				if len(rows) > 0 {
					rows = append(rows, Row{Voyage: -1, Agent: -1})
				}
				rows = append(rows, Row{Text: dimStyle.Render(section.title), Voyage: -1, Agent: -1})
				first = false
			}
			rows = append(rows, voyageRows(i, v, nameWidth, prWidth, now)...)
		}
	}
	return rows
}

// sameDay says whether two times are on the same day, here.
func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Local().Date()
	by, bm, bd := b.Local().Date()
	return ay == by && am == bm && ad == bd
}

// voyageRows are a voyage's line and its agents' lines.
func voyageRows(i int, v voyage.View, nameWidth, prWidth int, now time.Time) []Row {
	if v.Closed {
		// A closed voyage is one dim line, without its agents.
		line := fmt.Sprintf("%-*s", nameWidth, v.Name)
		if prWidth > 0 {
			line += fmt.Sprintf("  %-*s", prWidth, prText(v.PR))
		}
		return []Row{{Text: dimStyle.Render(line + "  " + v.Stage), Voyage: i, Agent: -1}}
	}
	line := voyageStyle.Render(fmt.Sprintf("%-*s", nameWidth, v.Name))
	if prWidth > 0 {
		line += dimStyle.Render(fmt.Sprintf("  %-*s", prWidth, prText(v.PR)))
	}
	line += "  " + v.Stage
	if v.NeedsUser() {
		line += "  " + needsStyle.Render("●")
	}
	rows := []Row{{Text: line, Voyage: i, Agent: -1}}
	for j, a := range v.Agents {
		if a.State == voyage.NotStarted {
			continue
		}
		text := fmt.Sprintf("    %-12s  %s", a.Role, stateStyle(a.State).Render(a.State))
		if !a.Since.IsZero() {
			text += dimStyle.Render("  " + age(now.Sub(a.Since)))
		}
		rows = append(rows, Row{Text: text, Voyage: i, Agent: j})
	}
	return rows
}

// Plain renders the tree without a selection, for "armada status".
func Plain(views []voyage.View, now time.Time) string {
	if len(views) == 0 {
		return "No voyages.\n"
	}
	var b strings.Builder
	for _, r := range Rows(views, now) {
		b.WriteString(r.Text)
		b.WriteString("\n")
	}
	return b.String()
}

func prText(pr int) string {
	if pr == 0 {
		return ""
	}
	return fmt.Sprintf("PR #%d", pr)
}

func stateStyle(state string) lipgloss.Style {
	switch state {
	case voyage.Working:
		return workingStyle
	case voyage.Reported:
		return reportedStyle
	case voyage.Waiting, voyage.Asking:
		return needsStyle
	case voyage.NotStarted, voyage.Stopped:
		return dimStyle
	}
	return lipgloss.NewStyle()
}

func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

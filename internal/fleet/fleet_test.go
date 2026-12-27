package fleet

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/voyage"
)

var now = time.Date(2026, 12, 14, 12, 0, 0, 0, time.Local)

func names(views []voyage.View) string {
	var all []string
	for _, v := range views {
		all = append(all, v.Name)
	}
	return strings.Join(all, " ")
}

func TestSplit(t *testing.T) {
	yesterday := now.Add(-24 * time.Hour)
	s := Split([]voyage.View{
		{Name: "a", State: voyage.Open, Active: yesterday},
		{Name: "b", State: voyage.Archived, Active: yesterday},
		{Name: "c", State: voyage.Paused, Active: now},
		{Name: "d", State: voyage.Archived, Active: now},
		{Name: "e", State: voyage.Open, Active: now},
	}, now)
	if today, older, archived := names(s.Today), names(s.Older), names(s.Archived); today != "c e" || older != "a" || archived != "d b" {
		t.Errorf("today %q, older %q, archived %q", today, older, archived)
	}
}

func TestAgents(t *testing.T) {
	v := voyage.View{State: voyage.Open, Agents: []voyage.AgentView{
		{Role: "admiral", State: voyage.Idle},
		{Role: "scribe", State: voyage.NotStarted},
		{Role: "watch", State: voyage.NotStarted, Unread: 1},
	}}
	var roles []string
	for _, a := range Agents(v) {
		roles = append(roles, a.Role)
	}
	if !slices.Equal(roles, []string{"admiral", "watch"}) {
		t.Errorf("an open voyage's: %v", roles)
	}
	for _, state := range []string{voyage.Paused, voyage.Archived} {
		if v.State = state; Agents(v) != nil {
			t.Errorf("%s: %v", state, Agents(v))
		}
	}
}

func TestMatches(t *testing.T) {
	v := voyage.View{Name: "api/Rate-limit", PR: 128}
	for filter, want := range map[string]bool{
		"": true, "arl": true, "RATE": true, "lra": false,
		"#128": true, "12": true, "18": false,
		"api #128": true, "api #7": false,
	} {
		if got := Matches(v, filter); got != want {
			t.Errorf("%q: %v", filter, got)
		}
	}
}

func TestGovernorCan(t *testing.T) {
	for _, c := range []struct {
		state, step string
		can         bool
		why         string
	}{
		{voyage.NotStarted, voyage.Pause, false, ""},
		{voyage.NotStarted, voyage.Delete, false, ""},
		{voyage.Idle, voyage.Pause, true, ""},
		{voyage.Idle, voyage.Delete, false, "the governor runs: pause it first"},
		{voyage.Stopped, voyage.Pause, false, "the governor is paused already: Enter brings it back"},
		{voyage.Stopped, voyage.Delete, true, ""},
	} {
		can, err := GovernorCan(c.state, c.step)
		why := ""
		if err != nil {
			why = err.Error()
		}
		if can != c.can || why != c.why {
			t.Errorf("%s when %s: %v, %q", c.step, c.state, can, why)
		}
	}
}

func TestWords(t *testing.T) {
	for state, want := range map[string]string{voyage.Working: "●", voyage.Waiting: "◆", voyage.Stopped: "■", voyage.Idle: "○", voyage.NotStarted: "○"} {
		if got := Mark(state); got != want {
			t.Errorf("%s: %s", state, got)
		}
	}
	for d, want := range map[time.Duration]string{42 * time.Second: "42s", 12 * time.Minute: "12m", 125 * time.Minute: "2h05m"} {
		if got := Age(d); got != want {
			t.Errorf("%v: %s", d, got)
		}
	}
	if PRText(0) != "" || PRText(7) != "PR #7" {
		t.Errorf("%q, %q", PRText(0), PRText(7))
	}
}

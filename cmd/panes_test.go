package cmd

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakegh"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

func TestPanes(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	must(t, dir, "new", "one", "--base", "main")
	worktree := worktreeOf(t, dir, "one")

	refused(t, "need Rex", dir, "open", "one")

	calls := fakerex.Install(t)
	split := func(anchor, direction string, ratio int, role, id string) string {
		return fmt.Sprintf("split -s %s -b %s --split=%s --ratio %d --label %s · one --focus=false -c %s --json -- claude attach %s\n",
			anchor, anchor, direction, ratio, role, worktree, id)
	}
	// The voyage "two" is shown in another tab, which is left alone.
	show := func(panes ...string) {
		t.Helper()
		fakerex.SetTabs(t, fakerex.Tab("other", "x=admiral · two"), beside(panes...))
	}

	// The voyage is shown nowhere: a start opens no pane.
	show()
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy, "cccccccc "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	write(t, worktree, "shipwright")
	if got := calls(); got != everySession {
		t.Errorf("start with the voyage not shown: %s", got)
	}
	if _, err := armada(t, dir, "open", "missing"); err == nil {
		t.Error("want an error for a voyage that does not exist")
	}
	calls()

	// Open: the admiral to the right of this pane, the others to its right.
	must(t, dir, "open", "one")
	want := ownTab +
		split("block:test", "right", 80, "admiral", "aaaaaaaa") +
		split("block:admiral · one", "right", 50, "shipwright", "bbbbbbbb") +
		focused("block:admiral · one")
	if got := calls(); got != want {
		t.Errorf("open:\n%s\nwant:\n%s", got, want)
	}

	// With the voyage shown, a start adds the agent's pane below the last.
	show("l=admiral · one", "i=shipwright · one")
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	write(t, worktree, "surveyor")
	want = everySession + split("block:i", "below", 50, "surveyor", "cccccccc")
	if got := calls(); got != want {
		t.Errorf("start with the voyage shown:\n%s\nwant:\n%s", got, want)
	}

	// Opening swaps: another voyage's panes in this tab close first. A
	// pane counts as a voyage's when its label names one.
	two := voyage.Voyage{Name: "two", Folder: voyage.FolderOf(dir, "two")}
	if err := two.Save(); err != nil {
		t.Fatal(err)
	}
	// lost admiral comes back on the left, and the asked-for pane is focused.
	show("i=shipwright · one", "r=surveyor · one", "o1=admiral · two", "o2=surveyor · two", "u=my notes")
	if err := openVoyage(dir, "one", "surveyor"); err != nil {
		t.Fatal(err)
	}
	want = ownTab + closed("block:o1", "block:o2") + split("block:i", "left", 50, "admiral", "aaaaaaaa") + focused("block:r")
	if got := calls(); got != want {
		t.Errorf("open again:\n%s\nwant:\n%s", got, want)
	}

	// A pane that went comes back above the one that was below it.
	show("l=admiral · one", "r=surveyor · one")
	if err := openVoyage(dir, "one", "shipwright"); err != nil {
		t.Fatal(err)
	}
	want = ownTab + split("block:r", "above", 50, "shipwright", "bbbbbbbb") + focused("block:shipwright · one")
	if got := calls(); got != want {
		t.Errorf("open with a pane gone:\n%s\nwant:\n%s", got, want)
	}

	// One that runs keeps the pane it has or lacks: a knock opens none.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy, "cccccccc "+busy)
	write(t, worktree, "surveyor")
	if got := calls(); got != "" {
		t.Errorf("a knock: %s", got)
	}

	// Leaving the screen closes the agents' panes in its tab, of any
	// voyage, and nothing else.
	show("l=admiral · one", "o=surveyor · two", "u=my notes")
	if err := closePanes(dir); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != ownTab+closed("block:l", "block:o") {
		t.Errorf("close panes: %s", got)
	}
	show()
	if err := closePanes(dir); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != ownTab {
		t.Errorf("close no panes: %s", got)
	}

	// This pane is in no tab.
	fakerex.SetTabs(t)
	refused(t, "no tab holds", dir, "open", "one")

	// Nothing to show, and Rex failing.
	show()
	fakeclaude.SetSessions(t)
	refused(t, "no running session", dir, "open", "one")
	fakerex.SetWindows(t, "")
	if _, err := armada(t, dir, "open", "one"); err == nil {
		t.Error("want an error when rex fails")
	}
	if err := closePanes(dir); err == nil {
		t.Error("want an error when rex fails")
	}
}

func TestPauseClosesThePanes(t *testing.T) {
	dir, _ := started(t, "one")
	fakegh.Install(t, "[]")
	calls := fakerex.Install(t)
	paused := func() bool { return find(t, dir, "one").State != voyage.Open }

	// The voyage's panes close in whatever tab they are, and no others.
	fakerex.SetTabs(t, fakerex.Tab("a", "l=admiral · one", "u=one", "n=my notes"), fakerex.Tab("b", "r=surveyor · one", "o=admiral · onefold"))
	must(t, dir, "pause", "one")
	if got := calls(); got != everySession+closed("block:l", "block:r") {
		t.Errorf("pause: %s", got)
	}

	// Resume in Rex shows the voyage, as open does.
	fakerex.SetTabs(t, beside())
	says(t, "Voyage one: nothing to restart\n", dir, "resume", "one")
	if got := calls(); !strings.Contains(got, " --label admiral · one ") || !strings.HasSuffix(got, focused("block:admiral · one")) {
		t.Errorf("resume: %s", got)
	}

	// Leaving the screen from a pane that is in no tab closes nothing.
	fakerex.SetTabs(t, fakerex.Tab("a", "l=admiral · one"))
	if err := closePanes(dir); err != nil {
		t.Errorf("close panes: %v", err)
	}
	if got := calls(); got != ownTab {
		t.Errorf("close panes: %s", got)
	}

	// In Rex, a Rex that fails stops the pause before it is recorded.
	fakerex.SetWindows(t, "")
	if _, err := armada(t, dir, "pause", "one"); err == nil || paused() {
		t.Errorf("pause in Rex with Rex failing: %v, paused %v", err, paused())
	}
	// From a shell outside Rex it is no obstacle.
	t.Setenv("REX_BLOCK", "")
	if _, err := armada(t, dir, "pause", "one"); err != nil || !paused() {
		t.Errorf("pause outside Rex with Rex failing: %v, paused %v", err, paused())
	}
}

// Every background session of Claude Code has the REX_BLOCK of the pane its
// service was started from, which may be in another Rex session than the
// voyage's tab. An agent there finds the voyage's panes all the same, and
// those in two sessions close.
func TestPanesInAnotherRexSession(t *testing.T) {
	dir, worktree := started(t, "one")
	fakegh.Install(t, "[]")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside("n=my notes"))
	fakerex.SetOtherTabs(t, fakerex.Tab("o", "s=shell"), fakerex.Tab("v", "l=admiral · one"))
	stderr := errOutput(t)

	if got := write(t, worktree, "surveyor"); got != "The surveyor is started.\n" {
		t.Errorf("send: %q", got)
	}
	want := everySession + "split -s block:l -b block:l --split=right --ratio 50 --label surveyor · one --focus=false -c " +
		worktree + " --json -- claude attach bbbbbbbb\n"
	if got := calls(); got != want {
		t.Errorf("send:\n%s\nwant:\n%s", got, want)
	}

	by(t, "aaaaaaaa")
	must(t, worktree, "rename", "two")
	if got := calls(); got != everySession+"block rename -s block:l block:l admiral · two\n" {
		t.Errorf("rename: %s", got)
	}

	// A pane that closes meanwhile keeps no other from its new label, and is
	// told of.
	fakerex.SetOtherTabs(t, fakerex.Tab("v", "g=admiral · two", "r=surveyor · two"))
	t.Setenv(fakerex.GoneEnv, "block:g")
	must(t, worktree, "rename", "three")
	if got := calls(); got != everySession+"block rename -s block:g block:g admiral · three\nblock rename -s block:r block:r surveyor · three\n" {
		t.Errorf("rename with a pane gone: %s", got)
	}
	if got := stderr.String(); !strings.HasPrefix(got, "The voyage is renamed, but not all of its panes are: ") || !strings.Contains(got, "block:g") {
		t.Errorf("rename with a pane gone said: %q", got)
	}
	t.Setenv(fakerex.GoneEnv, "")
	must(t, worktree, "rename", "two")
	calls()
	stderr.Reset()

	// From a shell in a pane it is the same.
	by(t, "")
	fakerex.SetTabs(t, beside("r=surveyor · two"))
	fakerex.SetOtherTabs(t, fakerex.Tab("v", "s=shell", "l=admiral · two"))
	must(t, dir, "pause", "two")
	if got := calls(); got != everySession+closed("block:r", "block:l") {
		t.Errorf("pause: %s", got)
	}
	if got := stderr.String(); got != "" {
		t.Errorf("said: %q", got)
	}
}

// Removing a role's session closes its pane, which Rex may still list. A pane
// that is gone when its turn to close comes does not fail the pause.
func TestPauseWithAPaneGone(t *testing.T) {
	dir, _ := started(t, "one")
	fakegh.Install(t, "[]")
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside("g=surveyor · one", "l=admiral · one"))
	t.Setenv(fakerex.GoneEnv, "block:g")
	must(t, dir, "pause", "one")
	if got := calls(); got != everySession+closed("block:g", "block:l") {
		t.Errorf("pause: %s", got)
	}
	if state := find(t, dir, "one").State; state != voyage.Paused {
		t.Errorf("the voyage is %s", state)
	}
}

// A Claude Code session has no pane of its own to show anything beside,
// whatever REX_BLOCK says, also where that pane is alive.
func TestNothingIsShownFromAClaudeSession(t *testing.T) {
	dir, _ := started(t, "one")
	fakegh.Install(t, "[]")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "99999999 "+done)
	if err := (governor.Governor{SessionID: "99999999-full"}).Save(dir); err != nil {
		t.Fatal(err)
	}
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside())
	// The governor, an agent, and a session of the user's own.
	for _, id := range []string{"99999999", "aaaaaaaa", "eeeeeeee"} {
		by(t, id)
		says(t, "Voyage one: nothing to restart\n", dir, "resume", "one")
		refused(t, "not from a Claude Code session", dir, "open", "one")
		if out := must(t, dir, "governor"); !strings.HasPrefix(out, "The governor runs: claude attach 99999999\n") {
			t.Errorf("governor by %s: %q", id, out)
		}
		if got := calls(); got != "" {
			t.Errorf("rex calls by %s: %s", id, got)
		}
	}
}

func TestPlace(t *testing.T) {
	roles := []string{"admiral", "mutineer", "shipwright", "surveyor"}
	for _, c := range []struct {
		about             string
		shown             map[string]string
		role, last        string
		anchor, direction string
		ratio             int
	}{
		{"the first pane opens beside the tree and takes most of its width", nil, "admiral", "", "tree", "right", treeShare},
		{"an admiral that went comes back on the left", map[string]string{"shipwright": "i", "surveyor": "r"}, "admiral", "r", "i", "left", 50},
		{"an agent goes below the newest", map[string]string{"admiral": "a", "mutineer": "c"}, "shipwright", "c", "c", "below", 50},
		{"a pane that went comes back above the next", map[string]string{"admiral": "a", "surveyor": "r"}, "mutineer", "", "r", "above", 50},
		{"the first agent goes right of the admiral", map[string]string{"admiral": "a"}, "mutineer", "", "a", "right", 50},
		{"beside whatever pane there is, when it is none of the above", map[string]string{"scout": "s"}, "surveyor", "", "s", "right", 50},
	} {
		anchor, direction, ratio := place(c.shown, roles, c.role, c.last, "tree")
		if anchor != c.anchor || direction != c.direction || ratio != c.ratio {
			t.Errorf("%s: got %s %s %d, want %s %s %d", c.about, anchor, direction, ratio, c.anchor, c.direction, c.ratio)
		}
	}
	if got := anyPane(nil); got != "" {
		t.Errorf("any pane of none: %q", got)
	}
}

// The screen marks what has panes in its own tab, as Rex lists them.
func TestBesideTheTree(t *testing.T) {
	dir := testkit.Repo(t)
	must(t, dir, "init")
	fakeclaude.Install(t)
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	must(t, dir, "new", "one", "--base", "main")
	must(t, dir, "new", "two", "--base", "main")
	calls := fakerex.Install(t)
	one, governs := []string{find(t, dir, "one").ID}, "g=governor · "+filepath.Base(dir)
	load := func(inRex bool) fleet.Beside {
		t.Helper()
		f, err := screenLoader(dir, inRex, func() bool { return false })()
		if err != nil || len(f.Voyages) != 2 {
			t.Fatalf("load: %+v, %v", f, err)
		}
		return f.Beside
	}
	other := fakerex.Tab("other", "x=admiral · two", governs)
	for _, c := range []struct {
		panes []string
		want  fleet.Beside
	}{
		{nil, fleet.Beside{}},
		{[]string{"n=my notes", "z=admiral · of-another-repo", "y=governor · of-another-repo"}, fleet.Beside{}},
		{[]string{"l=admiral · one", "r=surveyor · one"}, fleet.Beside{Voyages: one}},
		// The user closed the admiral's pane: the voyage is still shown.
		{[]string{"r=surveyor · one"}, fleet.Beside{Voyages: one}},
		{[]string{governs}, fleet.Beside{Governor: true}},
	} {
		fakerex.SetTabs(t, other, beside(c.panes...))
		if got := load(true); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: %+v, want %+v", c.panes, got, c.want)
		}
	}
	// One question to Rex a load, and none outside Rex.
	calls()
	load(true)
	if got := calls(); got != ownTab {
		t.Errorf("calls: %s", got)
	}
	if got := load(false); !reflect.DeepEqual(got, fleet.Beside{}) || calls() != "" {
		t.Errorf("outside Rex: %+v", got)
	}
	// Without an answer the tree is drawn, with nothing marked.
	fakerex.SetWindows(t, "")
	if got := load(true); !reflect.DeepEqual(got, fleet.Beside{}) {
		t.Errorf("with Rex failing: %+v", got)
	}
	// Nor does a Rex that hangs hold the tree up.
	fakerex.SetTabs(t, beside("l=admiral · one"))
	t.Setenv(fakerex.HangEnv, "1")
	was := besideWithin
	besideWithin = 200 * time.Millisecond
	t.Cleanup(func() { besideWithin = was })
	start := time.Now()
	if got := load(true); !reflect.DeepEqual(got, fleet.Beside{}) {
		t.Errorf("with Rex hanging: %+v", got)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("a load with Rex hanging took %v", took)
	}
}

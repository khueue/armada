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
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/ui"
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
		return fmt.Sprintf("split -b %s --split=%s --ratio %d --label %s · one --focus=false -c %s --json -- claude attach %s\n",
			anchor, direction, ratio, role, worktree, id)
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
	write(t, worktree, "implementor")
	if got := calls(); got != "window ls --json\n" {
		t.Errorf("start with the voyage not shown: %s", got)
	}
	if _, err := armada(t, dir, "open", "missing"); err == nil {
		t.Error("want an error for a voyage that does not exist")
	}
	calls()

	// Open: the admiral to the right of this pane, the others to its right.
	must(t, dir, "open", "one")
	want := "window ls --json\n" +
		split("block:test", "right", 80, "admiral", "aaaaaaaa") +
		split("block:admiral · one", "right", 50, "implementor", "bbbbbbbb") +
		"focus block:admiral · one\n"
	if got := calls(); got != want {
		t.Errorf("open:\n%s\nwant:\n%s", got, want)
	}

	// With the voyage shown, a start adds the agent's pane below the last.
	show("l=admiral · one", "i=implementor · one")
	t.Setenv(fakeclaude.IDEnv, "cccccccc")
	write(t, worktree, "reviewer")
	want = "window ls --json\n" + split("block:i", "below", 50, "reviewer", "cccccccc")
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
	show("i=implementor · one", "r=reviewer · one", "o1=admiral · two", "o2=reviewer · two", "u=my notes")
	if err := openVoyage(dir, "one", "reviewer"); err != nil {
		t.Fatal(err)
	}
	want = "window ls --json\nblock close block:o1 block:o2\n" + split("block:i", "left", 50, "admiral", "aaaaaaaa") + "focus block:r\n"
	if got := calls(); got != want {
		t.Errorf("open again:\n%s\nwant:\n%s", got, want)
	}

	// A pane that went comes back above the one that was below it.
	show("l=admiral · one", "r=reviewer · one")
	if err := openVoyage(dir, "one", "implementor"); err != nil {
		t.Fatal(err)
	}
	want = "window ls --json\n" + split("block:r", "above", 50, "implementor", "bbbbbbbb") + "focus block:implementor · one\n"
	if got := calls(); got != want {
		t.Errorf("open with a pane gone:\n%s\nwant:\n%s", got, want)
	}

	// A session that Rex cannot place, as the admiral's is, looks in every
	// Rex session for the tab that shows the voyage.
	t.Setenv(fakerex.LostEnv, "1")
	show("l=admiral · one", "i=implementor · one")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy, "cccccccc "+ended)
	write(t, worktree, "reviewer")
	want = "window ls --json\nls --json\nwindow ls -s session:s1 --json\n" + split("block:i", "below", 50, "reviewer", "cccccccc")
	if got := calls(); got != want {
		t.Errorf("start from a lost session:\n%s\nwant:\n%s", got, want)
	}
	t.Setenv(fakerex.LostEnv, "")

	// One that runs keeps the pane it has or lacks: a knock opens none.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy, "cccccccc "+busy)
	write(t, worktree, "reviewer")
	if got := calls(); got != "" {
		t.Errorf("a knock: %s", got)
	}

	// Leaving the screen closes the agents' panes in its tab, of any
	// voyage, and nothing else.
	show("l=admiral · one", "o=reviewer · two", "u=my notes")
	if err := closePanes(dir); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "window ls --json\nblock close block:l block:o\n" {
		t.Errorf("close panes: %s", got)
	}
	show()
	if err := closePanes(dir); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got != "window ls --json\n" {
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

func TestCloseAndRemoveCloseThePanes(t *testing.T) {
	dir, _ := started(t, "one")
	fakegh.Install(t, "[]")
	calls := fakerex.Install(t)
	closed := func() bool { return find(t, dir, "one").State != voyage.Open }

	// The voyage's panes close in whatever tab they are, and no others.
	fakerex.SetTabs(t, fakerex.Tab("a", "l=admiral · one", "u=one", "n=my notes"), fakerex.Tab("b", "r=reviewer · one", "o=admiral · onefold"))
	must(t, dir, "close", "one")
	if got := calls(); got != "window ls --json\nblock close block:l block:r\n" {
		t.Errorf("close: %s", got)
	}

	// Resume in Rex shows the voyage, as open does.
	fakerex.SetTabs(t, beside())
	says(t, "Voyage one: nothing to restart\n", dir, "resume", "one")
	if got := calls(); !strings.Contains(got, " --label admiral · one ") || !strings.HasSuffix(got, "focus block:admiral · one\n") {
		t.Errorf("resume: %s", got)
	}

	// The governor is shown nothing: the voyage would take its place beside
	// the tree.
	if err := (governor.Governor{SessionID: "99999999-full"}).Save(dir); err != nil {
		t.Fatal(err)
	}
	by(t, "99999999")
	fakerex.SetTabs(t, beside())
	says(t, "Voyage one: nothing to restart\n", dir, "resume", "one")
	by(t, "")
	if got := calls(); got != "" {
		t.Errorf("resume by the governor: %s", got)
	}

	// Leaving the screen from a pane that is in no tab closes nothing.
	fakerex.SetTabs(t, fakerex.Tab("a", "l=admiral · one"))
	if err := closePanes(dir); err != nil {
		t.Errorf("close panes: %v", err)
	}
	if got := calls(); got != "window ls --json\n" {
		t.Errorf("close panes: %s", got)
	}

	// In Rex, a Rex that fails stops the close before it is recorded.
	fakerex.SetWindows(t, "")
	if _, err := armada(t, dir, "close", "one"); err == nil || closed() {
		t.Errorf("close in Rex with Rex failing: %v, closed %v", err, closed())
	}
	// From a shell outside Rex it is no obstacle.
	t.Setenv("REX_BLOCK", "")
	if _, err := armada(t, dir, "close", "one"); err != nil || !closed() {
		t.Errorf("close outside Rex with Rex failing: %v, closed %v", err, closed())
	}

	// Remove: the same, and the panes the voyage still has close.
	t.Setenv("REX_BLOCK", "block:test")
	if _, err := armada(t, dir, "rm", "one", "--yes"); err == nil {
		t.Error("want an error from rm in Rex when Rex fails")
	}
	if _, err := voyage.Find(dir, "one"); err != nil {
		t.Fatalf("the voyage went though Rex failed: %v", err)
	}
	fakerex.SetTabs(t, beside("l=admiral · one", "n=my notes"))
	calls()
	says(t, "Voyage one deleted\n", dir, "rm", "one", "--yes")
	if got := calls(); got != "window ls --json\nblock close block:l\n" {
		t.Errorf("rm: %s", got)
	}
}

func TestPlace(t *testing.T) {
	roles := []string{"admiral", "challenger", "implementor", "reviewer"}
	for _, c := range []struct {
		about             string
		shown             map[string]string
		role, last        string
		anchor, direction string
		ratio             int
	}{
		{"the first pane opens beside the tree and takes most of its width", nil, "admiral", "", "tree", "right", treeShare},
		{"an admiral that went comes back on the left", map[string]string{"implementor": "i", "reviewer": "r"}, "admiral", "r", "i", "left", 50},
		{"an agent goes below the newest", map[string]string{"admiral": "a", "challenger": "c"}, "implementor", "c", "c", "below", 50},
		{"a pane that went comes back above the next", map[string]string{"admiral": "a", "reviewer": "r"}, "challenger", "", "r", "above", 50},
		{"the first agent goes right of the admiral", map[string]string{"admiral": "a"}, "challenger", "", "a", "right", 50},
		{"beside whatever pane there is, when it is none of the above", map[string]string{"scout": "s"}, "reviewer", "", "s", "right", 50},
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
	load := func(inRex bool) ui.Beside {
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
		want  ui.Beside
	}{
		{nil, ui.Beside{}},
		{[]string{"n=my notes", "z=admiral · of-another-repo", "y=governor · of-another-repo"}, ui.Beside{}},
		{[]string{"l=admiral · one", "r=reviewer · one"}, ui.Beside{Voyages: one}},
		// The user closed the admiral's pane: the voyage is still shown.
		{[]string{"r=reviewer · one"}, ui.Beside{Voyages: one}},
		{[]string{governs}, ui.Beside{Governor: true}},
	} {
		fakerex.SetTabs(t, other, beside(c.panes...))
		if got := load(true); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: %+v, want %+v", c.panes, got, c.want)
		}
	}
	// One question to Rex a load, and none outside Rex.
	calls()
	load(true)
	if got := calls(); got != "window ls --json\n" {
		t.Errorf("calls: %s", got)
	}
	if got := load(false); !reflect.DeepEqual(got, ui.Beside{}) || calls() != "" {
		t.Errorf("outside Rex: %+v", got)
	}
	// Without an answer the tree is drawn, with nothing marked.
	fakerex.SetWindows(t, "")
	if got := load(true); !reflect.DeepEqual(got, ui.Beside{}) {
		t.Errorf("with Rex failing: %+v", got)
	}
	// Nor does a Rex that hangs hold the tree up.
	fakerex.SetTabs(t, beside("l=admiral · one"))
	t.Setenv(fakerex.HangEnv, "1")
	was := besideWithin
	besideWithin = 200 * time.Millisecond
	t.Cleanup(func() { besideWithin = was })
	start := time.Now()
	if got := load(true); !reflect.DeepEqual(got, ui.Beside{}) {
		t.Errorf("with Rex hanging: %+v", got)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("a load with Rex hanging took %v", took)
	}
}

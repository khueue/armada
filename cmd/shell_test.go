package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/governor"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/voyage"
)

const listed = "window ls --json\n"

// hides is the calls that hide the pane with the id.
func hides(id string) string {
	return `api call -s session:s1 session.float_block {"block_id":"block:` + id + `","bounds":[0.1,0.1,0.5,0.5],"session_id":"session:s1"}` + "\n" +
		`api call -s session:s1 session.set_layer_state {"layer_id":"layer:floated","session_id":"session:s1","state":"minimized"}` + "\n"
}

// moves is the call that puts the pane right of another.
func moves(id, anchor string, before float64) string {
	return fmt.Sprintf(`api call -s session:s1 session.move_block {"anchor_block_id":"block:%s","block_id":"block:%s","direction":"horizontal","ratio":%v,"session_id":"session:s1","side":"after"}`+"\n",
		anchor, id, before)
}

// opens is the call that opens a shell right of a pane or a split.
func opens(part string, before float64, label, dir string) string {
	return column(part, before, label, `{"cwd":"`+dir+`"}`)
}

func column(part string, before float64, label, options string) string {
	return fmt.Sprintf(`api call -s session:s1 session.new_split {"anchor_id":"%s","direction":"horizontal","layout":{"block":{"flavor":"com.superlogical.terminal.shell","label":"%s","options":%s}},"ratio":%v,"session_id":"session:s1","side":"after"}`+"\n",
		part, label, options, before)
}

// movesBeside is the calls that put the pane right of a split: in the place
// of a pane opened there.
func movesBeside(id, split string) string {
	return column(split, 0.7, "armada", `{"command":["sleep","60"],"shell":"none"}`) + moves(id, "armada", 0.5) + "block close block:armada\n"
}

// splits is the call that opens a pane with the label.
func splits(anchor, direction string, ratio int, label, dir, command string) string {
	return fmt.Sprintf("split -b block:%s --split=%s --ratio %d --label %s --focus=false -c %s --json --%s\n", anchor, direction, ratio, label, dir, command)
}

// expect compares the calls to Rex with those wanted.
func expect(t *testing.T, about, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", about, got, want)
	}
}

// s in Rex shows the voyage's shell among its panes: the one there is, or
// a hidden one, or a new one. It starts and resumes nothing.
func TestShell(t *testing.T) {
	dir, worktree := started(t, "one")
	mark := repoMark(dir)
	must(t, dir, "new", "two", "--base", "main")
	if act := screenActions(dir, false); act.Shell != nil {
		t.Error("the screen opens a shell outside Rex")
	}
	if err := openShell(dir, "one"); err == nil || !strings.Contains(err.Error(), "need Rex") {
		t.Errorf("a shell outside Rex: %v", err)
	}
	calls := fakerex.Install(t)
	claudeCalls := fakeclaude.Install(t)
	shell := func(name string) string {
		t.Helper()
		if err := screenActions(dir, true).Shell(name); err != nil {
			t.Fatal(err)
		}
		return calls()
	}

	for _, c := range []struct {
		about string
		panes []string
		want  string
	}{
		{"nothing shown", nil, opens("block:test", 0.2, "shell · one · "+mark, worktree) + "focus block:shell · one · " + mark + "\n"},
		{
			"in place of another voyage, whose shell is hidden",
			[]string{"a=admiral · two", "t=shell · two · " + mark, "u=notes"},
			"block close block:a\n" + hides("t") + opens("block:test", 0.2, "shell · one · "+mark, worktree) + "focus block:shell · one · " + mark + "\n",
		},
		{"right of the admiral", []string{"l=admiral · one"}, opens("block:l", 0.7, "shell · one · "+mark, worktree) + "focus block:shell · one · " + mark + "\n"},
		{
			"right of all the voyage's panes, and of no other",
			[]string{"u=notes", "l=admiral · one", "m=mutineer · one", "r=surveyor · one"},
			listed + opens("split:l", 0.7, "shell · one · "+mark, worktree) + "focus block:shell · one · " + mark + "\n",
		},
		{
			"right of what is among the voyage's panes",
			[]string{"l=admiral · one", "u=notes", "r=surveyor · one"},
			listed + opens("split:l", 0.7, "shell · one · "+mark, worktree) + "focus block:shell · one · " + mark + "\n",
		},
		{
			"right of the panes in the layout, when one floats",
			[]string{"~l=admiral · one", "r=surveyor · one"},
			listed + opens("block:r", 0.7, "shell · one · "+mark, worktree) + "focus block:shell · one · " + mark + "\n",
		},
		{
			"right of the admiral, when all float",
			[]string{"~r=surveyor · one", "~l=admiral · one"},
			listed + opens("block:l", 0.7, "shell · one · "+mark, worktree) + "focus block:shell · one · " + mark + "\n",
		},
		{"right of another agent when the admiral has no pane", []string{"r=surveyor · one"}, opens("block:r", 0.7, "shell · one · "+mark, worktree) + "focus block:shell · one · " + mark + "\n"},
		{"the one there is", []string{"l=admiral · one", "s=shell · one · " + mark}, "focus block:s\n"},
		{"a hidden one, right of the admiral", []string{"l=admiral · one", "~s=shell · one · " + mark}, moves("s", "l", 0.7) + "focus block:s\n"},
		{
			"a hidden one, right of all",
			[]string{"l=admiral · one", "r=surveyor · one", "~s=shell · one · " + mark},
			listed + movesBeside("s", "split:l") + "focus block:s\n",
		},
		{"a hidden one, alone", []string{"~s=shell · one · " + mark, "~t=shell · two · " + mark}, moves("s", "test", 0.2) + "focus block:s\n"},
	} {
		fakerex.SetTabs(t, beside(c.panes...))
		expect(t, c.about, shell("one"), listed+c.want)
	}
	// One hidden in another tab comes to this one.
	fakerex.SetTabs(t, fakerex.Tab("other", "x=admiral · one", "~s=shell · one · "+mark), beside())
	expect(t, "hidden in another tab", shell("one"), listed+moves("s", "test", 0.2)+"focus block:s\n")

	// A paused voyage stays paused, and no session is asked for.
	fakerex.SetTabs(t, beside())
	must(t, dir, "pause", "one")
	calls()
	claudeCalls()
	shell("one")
	if got := claudeCalls(); got != "" || find(t, dir, "one").State != voyage.Paused {
		t.Errorf("a shell in a paused voyage: %s, %s", got, find(t, dir, "one").State)
	}

	// What cannot be done is said, and nothing is moved.
	if err := os.RemoveAll(worktree); err != nil {
		t.Fatal(err)
	}
	calls()
	if err := openShell(dir, "one"); err == nil || err.Error() != "the worktree of voyage one is gone from the disk: "+worktree || calls() != "" {
		t.Errorf("a worktree that is gone: %v", err)
	}
	if err := (&voyage.Voyage{Name: "typo", Quick: true, Folder: voyage.FolderOf(dir, "typo")}).Save(); err != nil {
		t.Fatal(err)
	}
	if err := openShell(dir, "typo"); err == nil || !strings.Contains(err.Error(), "has no worktree") {
		t.Errorf("a quick voyage: %v", err)
	}
	if err := openShell(dir, "missing"); err == nil {
		t.Error("a shell for a voyage that does not exist")
	}
	fakerex.SetTabs(t)
	if err := openShell(dir, "two"); err == nil || !strings.Contains(err.Error(), "no tab holds") {
		t.Errorf("a shell from no tab: %v", err)
	}
	fakerex.SetWindows(t, "")
	if err := openShell(dir, "two"); err == nil {
		t.Error("a shell with Rex failing: no error")
	}

	// The pane opened to bring the shell back goes also when Rex moves none.
	fakerex.SetTabs(t, beside("l=admiral · two", "r=surveyor · two", "~s=shell · two · "+mark))
	t.Setenv(fakerex.StuckEnv, "1")
	calls()
	if err := openShell(dir, "two"); err == nil || !strings.Contains(err.Error(), "stuck") {
		t.Errorf("a shell that Rex does not move: %v", err)
	}
	expect(t, "a shell that Rex does not move", calls(), listed+listed+movesBeside("s", "split:l"))
}

// A shell is never taken for an agent's pane, and ends in the same place
// whether it opens before the agents or after them.
func TestShellAmongTheAgents(t *testing.T) {
	dir, worktree := started(t, "one")
	mark := repoMark(dir)
	must(t, dir, "new", "two", "--base", "main")
	calls := fakerex.Install(t)
	open := func(about, want string, panes ...string) {
		t.Helper()
		fakerex.SetTabs(t, beside(panes...))
		if err := openVoyage(dir, "one", "admiral"); err != nil {
			t.Fatalf("%s: %v", about, err)
		}
		expect(t, about, calls(), listed+want)
	}
	const attach = " claude attach "
	admiralLeft := splits("s", "left", 70, "admiral · one", worktree, attach+"aaaaaaaa")

	open("the admiral is focused, not the shell", "focus block:l\n", "s=shell · one · "+mark, "l=admiral · one")
	open("the admiral opens left of a shell that was first", admiralLeft+"focus block:admiral · one\n", "s=shell · one · "+mark)
	open("a hidden shell comes back", moves("s", "l", 0.7)+"focus block:l\n", "l=admiral · one", "~s=shell · one · "+mark)
	open("another voyage's shell is hidden", "block close block:x\n"+hides("t")+splits("test", "right", 80, "admiral · one", worktree, attach+"aaaaaaaa")+"focus block:admiral · one\n",
		"x=admiral · two", "t=shell · two · "+mark, "~h=shell · two · "+mark)

	// A tab with only the shell does not show the voyage: a letter opens no
	// pane beside it. With the admiral there the agent's pane opens between
	// the two, and the shell stays where it is.
	fakeclaude.SetSessions(t, "aaaaaaaa "+done, "bbbbbbbb "+busy)
	t.Setenv(fakeclaude.IDEnv, "bbbbbbbb")
	fakerex.SetTabs(t, beside("s=shell · one · "+mark))
	write(t, worktree, "shipwright")
	expect(t, "a letter with only the shell shown", calls(), listed)
	open("agents beside a shell that was first",
		admiralLeft+splits("admiral · one", "right", 50, "shipwright · one", worktree, attach+"bbbbbbbb")+"focus block:admiral · one\n", "s=shell · one · "+mark)

	// An admiral that comes last goes left of the agent beside the shell.
	open("an admiral after the agent and the shell",
		splits("r", "left", 50, "admiral · one", worktree, attach+"aaaaaaaa")+"focus block:admiral · one\n", "r=shipwright · one", "s=shell · one · "+mark)

	// An agent that runs without the admiral goes left of the shell too.
	fakeclaude.SetSessions(t, "bbbbbbbb "+busy)
	open("an agent alone with the shell",
		splits("s", "left", 70, "shipwright · one", worktree, attach+"bbbbbbbb")+"focus block:shipwright · one\n", "s=shell · one · "+mark)

	// With no session there is no agent to show, and a shell is none.
	fakeclaude.SetSessions(t)
	fakerex.SetTabs(t, beside("s=shell · one · "+mark))
	if err := openVoyage(dir, "one", "admiral"); err == nil || !strings.Contains(err.Error(), "no running session") {
		t.Errorf("a shell taken for an agent: %v", err)
	}

	// The tree marks a voyage whose shell is shown, and not a hidden one's.
	for pane, want := range map[string]int{"s=shell · one · " + mark: 1, "~s=shell · one · " + mark: 0} {
		fakerex.SetTabs(t, beside(pane))
		if got := besideTree(dir, []voyage.View{{ID: "1", Name: "one"}}); len(got.Voyages) != want {
			t.Errorf("%s: marked %v", pane, got.Voyages)
		}
	}
}

// What closes the voyage's panes hides its shell, but for an archive, which
// says so first and ends it.
func TestShellOutlivesThePanes(t *testing.T) {
	dir, _ := started(t, "one")
	mark := repoMark(dir)
	calls := fakerex.Install(t)

	fakerex.SetTabs(t, beside("l=admiral · one", "s=shell · one · "+mark, "u=notes"))
	if err := closePanes(dir); err != nil {
		t.Fatal(err)
	}
	expect(t, "quitting the tree", calls(), listed+"block close block:l\n"+hides("s"))

	// A rename relabels it, hidden or not.
	fakerex.SetTabs(t, beside("~s=shell · one · "+mark))
	if err := relabelPanes(dir, "one", "uno"); err != nil {
		t.Fatal(err)
	}
	expect(t, "a rename", calls(), listed+"block rename block:s shell · uno · "+mark+"\n")

	// A pause hides it in whatever tab it is, also when it is typed there.
	fakerex.SetTabs(t, beside("~h=shell · one · "+mark), fakerex.Tab("b", "l=admiral · one", "s=shell · one · "+mark))
	t.Setenv("REX_BLOCK", "block:s")
	must(t, dir, "pause", "one")
	expect(t, "a pause", calls(), listed+"block close block:l\n"+hides("s"))
	t.Setenv("REX_BLOCK", "block:test")

	// The archive names it, hidden or not, and nothing without one.
	question := func() string {
		t.Helper()
		got, err := archiveQuestion(dir, "one")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := question(); !strings.HasPrefix(got, "Archive one? This goes:\n  - what runs in the voyage's shell\nStays: ") {
		t.Errorf("the question with a shell: %s", got)
	}
	fakerex.SetTabs(t, beside("t=shell · two · "+mark))
	if got := question(); !strings.HasPrefix(got, "Archive one? Nothing is lost") {
		t.Errorf("the question without a shell: %s", got)
	}
	fakerex.SetWindows(t, "")
	if got := question(); !strings.Contains(got, "\n  - what runs in the voyage's shell, if it has one\n") {
		t.Errorf("the question with Rex failing: %s", got)
	}

	// Typed in the shell itself, it closes that last: the voyage is
	// archived by then.
	calls()
	fakerex.SetTabs(t, beside("~h=shell · one · "+mark, "s=shell · one · "+mark))
	t.Setenv("REX_BLOCK", "block:s")
	if _, err := archiveVoyage(dir, "one"); err != nil {
		t.Fatal(err)
	}
	expect(t, "an archive from the shell", calls(), listed+"block close block:h\nblock close block:s\n")
	if got := find(t, dir, "one").State; got != voyage.Archived {
		t.Errorf("after the archive: %s", got)
	}
}

// The pane Armada runs in is never hidden to make room, also when it is a
// voyage's shell: the other voyage opens to its right.
func TestOpenFromAShell(t *testing.T) {
	dir, worktree := started(t, "one")
	mark := repoMark(dir)
	must(t, dir, "new", "two", "--base", "main")
	calls := fakerex.Install(t)
	t.Setenv("REX_BLOCK", "block:s")
	fakerex.SetTabs(t, fakerex.Tab("w", "s=shell · two · "+mark))
	must(t, dir, "open", "one")
	expect(t, "open", calls(), listed+splits("s", "right", 80, "admiral · one", worktree, " claude attach aaaaaaaa")+"focus block:admiral · one\n")
	if got := besideTree(dir, []voyage.View{{ID: "2", Name: "two"}}); len(got.Voyages) != 0 {
		t.Errorf("the tree's own pane is marked: %v", got)
	}
}

// The governor's shell is in the main checkout, right of the governor's pane,
// and is hidden and ended with the governor as a voyage's is.
func TestGovernorShell(t *testing.T) {
	dir, _ := started(t, "one")
	pane := "governor · " + filepath.Base(dir)
	mark := repoMark(dir)
	shell := pane + " · shell · " + mark
	if err := (governor.Governor{SessionID: "aaaaaaaa-full"}).Save(dir); err != nil {
		t.Fatal(err)
	}
	calls := fakerex.Install(t)
	act := screenActions(dir, true)
	show := func(about, want string, panes ...string) {
		t.Helper()
		fakerex.SetTabs(t, beside(panes...))
		if err := act.Shell(""); err != nil {
			t.Fatalf("%s: %v", about, err)
		}
		expect(t, about, calls(), listed+want)
	}
	show("in place of a voyage", "block close block:l\n"+hides("s")+opens("block:test", 0.2, shell, dir)+"focus block:"+shell+"\n", "l=admiral · one", "s=shell · one · "+mark)
	show("right of the governor", opens("block:g", 0.7, shell, dir)+"focus block:"+shell+"\n", "g="+pane)
	show("the one there is", "focus block:h\n", "h="+shell)
	show("a hidden one", moves("h", "g", 0.7)+"focus block:h\n", "g="+pane, "~h="+shell)

	// The governor opens left of it, or brings it back, and is focused.
	attach := " claude attach aaaaaaaa"
	for _, c := range []struct{ about, pane, want string }{
		{"the governor left of its shell", "h=" + shell, splits("h", "left", 70, pane, dir, attach)},
		{"the governor with its shell hidden", "~h=" + shell, splits("test", "right", 80, pane, dir, attach) + moves("h", pane, 0.7)},
	} {
		fakerex.SetTabs(t, beside(c.pane))
		if _, err := act.Governor(); err != nil {
			t.Fatal(err)
		}
		expect(t, c.about, calls(), listed+c.want+"focus block:"+pane+"\n")
	}

	// It is marked as the governor when it is shown.
	for pane, want := range map[string]bool{"h=" + shell: true, "~h=" + shell: false} {
		fakerex.SetTabs(t, beside(pane))
		if got := besideTree(dir, nil); got.Governor != want || len(got.Voyages) != 0 {
			t.Errorf("%s: marked %+v", pane, got)
		}
	}
	calls()

	// A voyage takes its place.
	fakerex.SetTabs(t, beside("g="+pane, "h="+shell))
	if err := openVoyage(dir, "one", "admiral"); err != nil {
		t.Fatal(err)
	}
	if got := calls(); !strings.HasPrefix(got, listed+"block close block:g\n"+hides("h")) {
		t.Errorf("a voyage in its place: %s", got)
	}
	// Pausing the governor hides it, and ending its session ends it, last
	// when that is run in the shell.
	must(t, dir, "governor", "--pause")
	expect(t, "a pause", calls(), listed+"block close block:g\n"+hides("h"))
	fakeclaude.SetSessions(t)
	t.Setenv("REX_BLOCK", "block:h")
	must(t, dir, "governor", "--end")
	expect(t, "the end", calls(), listed+"block close block:g\nblock close block:h\n")
	if g, err := governor.Load(dir); err != nil || g.SessionID != "" {
		t.Errorf("after the end: %+v, %v", g, err)
	}
}

// Another repo in the same Rex session may have a voyage of the same name,
// and a folder of the same name. Its shells are not touched: neither shown,
// hidden, relabelled nor ended.
func TestShellOfAnotherRepo(t *testing.T) {
	dir, worktree := started(t, "one")
	calls := fakerex.Install(t)
	pane := "governor · " + filepath.Base(dir)
	other := repoMark("/elsewhere/" + filepath.Base(dir))
	theirs := []string{
		"a=shell · one · " + other, "~b=shell · one · " + other, "c=" + pane + " · shell · " + other, "~d=" + pane + " · shell · " + other,
		"e=shell · one", "f=" + pane + " · shell",
	}
	fakerex.SetTabs(t, beside(theirs...))
	mine := "shell · one · " + repoMark(dir)
	if err := openShell(dir, "one"); err != nil {
		t.Fatal(err)
	}
	expect(t, "s", calls(), listed+opens("block:test", 0.2, mine, worktree)+"focus block:"+mine+"\n")
	if err := openShell(dir, ""); err != nil {
		t.Fatal(err)
	}
	mine = governorShell(dir)
	expect(t, "s on the governor", calls(), listed+opens("block:test", 0.2, mine, dir)+"focus block:"+mine+"\n")
	if got := besideTree(dir, []voyage.View{{ID: "1", Name: "one"}}); got.Governor || len(got.Voyages) != 0 {
		t.Errorf("marked: %+v", got)
	}
	calls()
	for about, do := range map[string]func() error{
		"quitting":           func() error { return closePanes(dir) },
		"a rename":           func() error { return relabelPanes(dir, "one", "uno") },
		"a pause":            func() error { return putAway(voyagePanes(dir, "one")) },
		"an archive":         func() error { _, err := endPanes(voyagePanes(dir, "one")); return err },
		"the governor's end": func() error { _, err := endPanes(governorPanes(dir)); return err },
		"the archive's question": func() error {
			has, err := hasShell(dir, "one")
			if has {
				t.Error("another repo's shell is named")
			}
			return err
		},
	} {
		if err := do(); err != nil {
			t.Errorf("%s: %v", about, err)
		}
		expect(t, about, calls(), listed)
	}
}

// A shell asked for while its voyage is archived waits, and is refused: it
// would be left without a worktree. Another voyage's opens meanwhile.
func TestShellDuringAnArchive(t *testing.T) {
	dir, _ := started(t, "one")
	must(t, dir, "new", "two", "--base", "main")
	must(t, dir, "pause", "one")
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, beside())
	// The archive holds the lock from before it closes the panes.
	v := find(t, dir, "one")
	unlock, err := v.LockAgent(role.Shell)
	if err != nil {
		t.Fatal(err)
	}
	opened := make(chan error, 1)
	go func() { opened <- openShell(dir, "one") }()
	if err := openShell(dir, "two"); err != nil {
		t.Errorf("another voyage's shell: %v", err)
	}
	select {
	case err := <-opened:
		t.Fatalf("a shell opened during the archive: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	calls()
	if err := v.Change(func(v *voyage.Voyage) { v.State = voyage.Archived }); err != nil {
		t.Fatal(err)
	}
	unlock()
	if err := <-opened; err == nil || !strings.Contains(err.Error(), "voyage one is archived") || calls() != "" {
		t.Errorf("a shell after the archive: %v", err)
	}

	// The archive waits for the lock in its turn.
	must(t, dir, "pause", "two")
	v = find(t, dir, "two")
	if unlock, err = v.LockAgent(role.Shell); err != nil {
		t.Fatal(err)
	}
	archived := make(chan error, 1)
	go func() { _, err := archiveVoyage(dir, "two"); archived <- err }()
	select {
	case err := <-archived:
		t.Fatalf("an archive while a shell opens: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	unlock()
	if err := <-archived; err != nil || find(t, dir, "two").State != voyage.Archived {
		t.Errorf("the archive after the shell: %v", err)
	}
}

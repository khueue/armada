package rex_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/claude"
	"github.com/khueue/armada/internal/fake"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/rex"
)

func TestMain(m *testing.M) {
	fakerex.RunIfInvoked()
	os.Unsetenv("REX_BLOCK")
	os.Unsetenv(claude.SessionEnv) // an agent may run the tests
	remove := fake.Shadow("rex")
	code := m.Run()
	remove()
	os.Exit(code)
}

func TestSelf(t *testing.T) {
	if got := rex.Self(); got != "" || rex.Around() {
		t.Errorf("outside Rex: %q, around %v", got, rex.Around())
	}
	fakerex.Install(t)
	if got := rex.Self(); got != "block:test" || !rex.Around() {
		t.Errorf("in Rex: %q, around %v", got, rex.Around())
	}
	// In a Claude Code session the variable may name anyone's pane.
	t.Setenv(claude.SessionEnv, "aaaaaaaa-full")
	if got := rex.Self(); got != "" || !rex.Around() {
		t.Errorf("in a Claude Code session: %q, around %v", got, rex.Around())
	}
}

func TestTabs(t *testing.T) {
	calls := fakerex.Install(t)
	// A tab's panes are those of all its layers.
	fakerex.SetWindows(t, `{"windows":[`+
		`{"window_id":"window:a","layers":[{"blocks":[{"block_id":"block:1","label":"admiral · one"}]},{"blocks":[{"block_id":"block:2","label":""}]}]},`+
		`{"window_id":"window:b","layers":[]}]}`)
	fakerex.SetOtherTabs(t, fakerex.Tab("c", "3=admiral · two"))
	// The tabs are those of every session, whichever pane Rex takes Armada
	// to be in: one of either session, one that is gone, or none.
	for _, self := range []string{"block:1", "block:3", "block:gone", ""} {
		t.Setenv("REX_BLOCK", self)
		tabs, err := rex.Tabs(t.Context())
		if err != nil {
			t.Fatalf("in %q: %v", self, err)
		}
		if len(tabs) != 3 || len(tabs[0].Panes) != 2 || tabs[0].Panes[0] != (rex.Pane{ID: "block:1", Label: "admiral · one"}) ||
			len(tabs[1].Panes) != 0 || !tabs[2].Has("block:3") {
			t.Fatalf("in %q: %+v", self, tabs)
		}
		if !tabs[0].Has("block:2") || tabs[0].Has("block:9") || tabs[1].Has("block:1") {
			t.Errorf("in %q: has: %+v", self, tabs)
		}
		if got := calls(); got != "ls --json\nwindow ls -s session:s1 --json\nwindow ls -s session:s2 --json\n" {
			t.Errorf("calls in %q: %s", self, got)
		}
	}

	// A session that closes between the two calls is passed over.
	t.Setenv(fakerex.GoneEnv, "session:gone")
	tabs, err := rex.Tabs(t.Context())
	if got := calls(); err != nil || len(tabs) != 3 || !strings.Contains(got, "window ls -s session:gone --json\n") {
		t.Errorf("with a session that closes: %+v, %v, calls: %s", tabs, err, got)
	}

	// Output that is not what Rex prints, and a Rex that fails, are errors.
	fakerex.SetWindows(t, "not json")
	if _, err := rex.Tabs(t.Context()); err == nil || !strings.Contains(err.Error(), "rex window ls") {
		t.Errorf("output that is not JSON: %v", err)
	}
	fakerex.SetWindows(t, "")
	if _, err := rex.Tabs(t.Context()); err == nil || !strings.Contains(err.Error(), "fake rex: boom") {
		t.Errorf("a rex that fails: %v", err)
	}
}

// The tab of a known pane is found with one call, in whatever session it is.
func TestTabWith(t *testing.T) {
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, fakerex.Tab("a", "1=one"))
	fakerex.SetOtherTabs(t, fakerex.Tab("b", "2=two"), fakerex.Tab("c", "3=three", "4=four"))
	tab, err := rex.TabWith(t.Context(), "block:4")
	if err != nil || len(tab.Panes) != 2 || !tab.Has("block:3") {
		t.Errorf("got %+v, %v", tab, err)
	}
	if got := calls(); got != "window ls -s block:4 --json\n" {
		t.Errorf("calls: %s", got)
	}
	// One that is gone is told from a Rex that fails.
	if _, err := rex.TabWith(t.Context(), "block:9"); !errors.Is(err, rex.ErrGone) {
		t.Errorf("a pane that is gone: %v", err)
	}
	fakerex.SetWindows(t, "")
	if _, err := rex.TabWith(t.Context(), "block:4"); err == nil || errors.Is(err, rex.ErrGone) {
		t.Errorf("a rex that fails: %v", err)
	}
}

// A label cut in the middle of an emoji does not hide the panes.
func TestTabsWithHalfAnEmoji(t *testing.T) {
	fakerex.Install(t)
	fakerex.SetTabs(t, fakerex.Tab("a", `1=cut \ud83d`, "2=admiral"))
	tabs, err := rex.Tabs(t.Context())
	if err != nil || len(tabs) != 1 || len(tabs[0].Panes) != 2 || tabs[0].Panes[0].Label != "cut \uFFFD" || tabs[0].Panes[1].Label != "admiral" {
		t.Errorf("got %+v, %v", tabs, err)
	}
}

// Every call names the session by the pane it is about, so that a pane in
// another session than the one Armada runs in is found.
func TestPanes(t *testing.T) {
	calls := fakerex.Install(t)
	fakerex.SetTabs(t, fakerex.Tab("t", "test=shell", "x=x"))
	fakerex.SetOtherTabs(t, fakerex.Tab("o", "a=a", "y=y"))
	pane, err := rex.Split("block:a", "below", 50, "surveyor · one", "/work", "claude", "attach", "abc")
	if err != nil || pane != "block:surveyor · one" {
		t.Fatalf("split: %q, %v", pane, err)
	}
	if err := rex.Relabel(pane, "surveyor · two"); err != nil {
		t.Errorf("relabel: %v", err)
	}
	if err := rex.Focus(pane); err != nil {
		t.Errorf("focus: %v", err)
	}
	if err := rex.Close("block:x", "block:y"); err != nil {
		t.Errorf("close: %v", err)
	}
	// One that is gone counts as closed, and the next is closed too.
	if err := rex.Close("block:gone", "block:x"); err != nil {
		t.Errorf("close a pane that is gone: %v", err)
	}
	// Closing no panes asks Rex nothing.
	if err := rex.Close(); err != nil {
		t.Errorf("close nothing: %v", err)
	}
	want := "split -s block:a -b block:a --split=below --ratio 50 --label surveyor · one --focus=false -c /work --json -- claude attach abc\n" +
		"block rename -s block:surveyor · one block:surveyor · one surveyor · two\n" +
		"focus -s block:surveyor · one block:surveyor · one\n" +
		"block close -s block:x block:x\nblock close -s block:y block:y\n" +
		"block close -s block:gone block:gone\nblock close -s block:x block:x\n"
	if got := calls(); got != want {
		t.Errorf("calls:\n%s\nwant:\n%s", got, want)
	}

	// One that fails to close keeps no other open, and each is told of.
	fakerex.SetWindows(t, "")
	if err := rex.Close("block:x", "block:y"); err == nil || strings.Count(err.Error(), "fake rex: boom") != 2 {
		t.Errorf("close with a rex that fails: %v", err)
	}
	if got := calls(); got != "block close -s block:x block:x\nblock close -s block:y block:y\n" {
		t.Errorf("calls with a rex that fails: %s", got)
	}
}

func TestWithoutAServer(t *testing.T) {
	// The fake that no test installed fails as Rex does with no server to
	// talk to: every call is an error that names the command.
	if _, err := rex.Tabs(t.Context()); err == nil || !strings.HasPrefix(err.Error(), "rex ls: ") {
		t.Errorf("tabs: %v", err)
	}
	if _, err := rex.Split("block:a", "right", 50, "label", "/work", "true"); err == nil || !strings.HasPrefix(err.Error(), "rex split: ") {
		t.Errorf("split: %v", err)
	}
	for _, c := range []struct {
		command string
		err     error
	}{
		{"block", rex.Relabel("block:a", "label")},
		{"block", rex.Close("block:a")},
		{"focus", rex.Focus("block:a")},
	} {
		if c.err == nil || !strings.HasPrefix(c.err.Error(), "rex "+c.command+": ") {
			t.Errorf("%s: %v", c.command, c.err)
		}
	}
}

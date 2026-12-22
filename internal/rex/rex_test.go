package rex_test

import (
	"os"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/fake"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/rex"
)

func TestMain(m *testing.M) {
	fakerex.RunIfInvoked()
	os.Unsetenv("REX_BLOCK")
	remove := fake.Shadow("rex")
	code := m.Run()
	remove()
	os.Exit(code)
}

func TestSelf(t *testing.T) {
	if got := rex.Self(); got != "" {
		t.Errorf("outside Rex: %q", got)
	}
	fakerex.Install(t)
	if got := rex.Self(); got != "block:test" {
		t.Errorf("in Rex: %q", got)
	}
}

func TestTabs(t *testing.T) {
	calls := fakerex.Install(t)
	// A tab's panes are those of all its layers.
	fakerex.SetWindows(t, `{"session_id":"session:s1","windows":[`+
		`{"window_id":"window:a","layers":[{"kind":"tiled","blocks":[{"block_id":"block:1","label":"admiral · one"}]},{"kind":"floating","blocks":[{"block_id":"block:2","label":""}]}]},`+
		`{"window_id":"window:b","layers":[]}]}`)
	check := func(about string) {
		t.Helper()
		tabs, err := rex.Tabs(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", about, err)
		}
		if len(tabs) != 2 || len(tabs[0].Panes) != 2 || tabs[0].Panes[0] != (rex.Pane{ID: "block:1", Label: "admiral · one"}) ||
			tabs[0].Session != "session:s1" || !tabs[0].Panes[1].Floating || len(tabs[1].Panes) != 0 {
			t.Fatalf("%s: %+v", about, tabs)
		}
		if !tabs[0].Has("block:2") || tabs[0].Has("block:9") || tabs[1].Has("block:1") {
			t.Errorf("%s: has: %+v", about, tabs)
		}
	}
	check("tabs")
	if got := calls(); got != "window ls --json\n" {
		t.Errorf("calls: %s", got)
	}

	// Where Rex cannot tell which session it is asked from, the tabs are
	// those of every session.
	t.Setenv(fakerex.LostEnv, "1")
	check("tabs from a session Rex cannot place")
	if got := calls(); got != "window ls --json\nls --json\nwindow ls -s session:s1 --json\n" {
		t.Errorf("calls from a session Rex cannot place: %s", got)
	}

	// Output that is not what Rex prints, and a Rex that fails, are errors
	// either way.
	for _, lost := range []string{"", "1"} {
		t.Setenv(fakerex.LostEnv, lost)
		fakerex.SetWindows(t, "not json")
		if _, err := rex.Tabs(t.Context()); err == nil || !strings.Contains(err.Error(), "rex window ls") {
			t.Errorf("output that is not JSON, lost %q: %v", lost, err)
		}
		fakerex.SetWindows(t, "")
		if _, err := rex.Tabs(t.Context()); err == nil || !strings.Contains(err.Error(), "fake rex: boom") {
			t.Errorf("a rex that fails, lost %q: %v", lost, err)
		}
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

func TestPanes(t *testing.T) {
	calls := fakerex.Install(t)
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
	// Closing no panes asks Rex nothing.
	if err := rex.Close(); err != nil {
		t.Errorf("close nothing: %v", err)
	}
	want := "split -b block:a --split=below --ratio 50 --label surveyor · one --focus=false -c /work --json -- claude attach abc\n" +
		"block rename block:surveyor · one surveyor · two\n" +
		"focus block:surveyor · one\n" +
		"block close block:x block:y\n"
	if got := calls(); got != want {
		t.Errorf("calls:\n%s\nwant:\n%s", got, want)
	}
}

// A pane is hidden and put back through Rex's API, where a ratio is the
// share of the part before the border, whichever part the pane is.
func TestHideAndMove(t *testing.T) {
	calls := fakerex.Install(t)
	if err := rex.Hide("session:s1", "block:a"); err != nil {
		t.Errorf("hide: %v", err)
	}
	want := `api call -s session:s1 session.float_block {"block_id":"block:a","bounds":[0.1,0.1,0.5,0.5],"session_id":"session:s1"}` + "\n" +
		`api call -s session:s1 session.set_layer_state {"layer_id":"layer:floated","session_id":"session:s1","state":"minimized"}` + "\n"
	if got := calls(); got != want {
		t.Errorf("hide:\n%s\nwant:\n%s", got, want)
	}
	move := func(anchor, ratio string) string {
		return `api call -s session:s1 session.move_block {"anchor_block_id":"` + anchor + `","block_id":"block:a","direction":"horizontal","ratio":` + ratio + `,"session_id":"session:s1","side":"after"}` + "\n"
	}
	if err := rex.Move("session:s1", "block:a", "block:b", 80); err != nil {
		t.Errorf("move: %v", err)
	}
	if got, want := calls(), move("block:b", "0.2"); got != want {
		t.Errorf("move:\n%s\nwant:\n%s", got, want)
	}
	// Rex moves no pane beside a split: it takes the place of one opened there.
	if err := rex.Move("session:s1", "block:a", "split:b", 30); err != nil {
		t.Errorf("move beside a split: %v", err)
	}
	want = `api call -s session:s1 session.new_split {"anchor_id":"split:b","direction":"horizontal","layout":{"block":{"flavor":"com.superlogical.terminal.shell","label":"armada","options":{"command":["sleep","60"],"shell":"none"}}},"ratio":0.7,"session_id":"session:s1","side":"after"}` + "\n" +
		move("block:armada", "0.5") + "block close block:armada\n"
	if got := calls(); got != want {
		t.Errorf("move beside a split:\n%s\nwant:\n%s", got, want)
	}
}

// The smallest part of a tab that holds some panes is one of them, or the
// split they are in, whatever else that holds.
func TestAround(t *testing.T) {
	fakerex.Install(t)
	fakerex.SetTabs(t, fakerex.Tab("w", "a=", "b=", "c=", "d=", "~f="))
	tabs, err := rex.Tabs(t.Context())
	if err != nil || len(tabs) != 1 {
		t.Fatalf("tabs: %v, %v", tabs, err)
	}
	for _, c := range []struct {
		panes []string
		want  string
	}{
		{nil, ""},
		{[]string{"block:f", "block:gone"}, ""},
		{[]string{"block:d"}, "block:d"},
		{[]string{"block:b", "block:f"}, "block:b"},
		{[]string{"block:d", "block:c"}, "split:c"},
		{[]string{"block:b", "block:d"}, "split:b"},
		{[]string{"block:a", "block:b", "block:c", "block:d"}, "split:a"},
	} {
		if got := tabs[0].Around(c.panes...); got != c.want {
			t.Errorf("around %v: %q, want %q", c.panes, got, c.want)
		}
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
		{"api", rex.Hide("session:a", "block:a")},
		{"api", rex.Move("session:a", "block:a", "block:b", 30)},
		{"api", rex.Move("session:a", "block:a", "split:b", 30)},
	} {
		if c.err == nil || !strings.HasPrefix(c.err.Error(), "rex "+c.command+": ") {
			t.Errorf("%s: %v", c.command, c.err)
		}
	}
}

package web

import (
	"context"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/ui"
	"github.com/khueue/armada/internal/voyage"
)

// sample is a fleet with a line of every kind.
func sample(now time.Time) fleet.Fleet {
	governor := voyage.AgentView{Role: "governor", State: voyage.Idle, SessionID: "g", OldGuide: true, Unread: 2}
	return fleet.Fleet{Governor: &governor, Voyages: []voyage.View{
		{ID: "1", Name: "api/limit", PR: 12, State: voyage.Open, Active: now.Add(-72 * time.Hour), Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Idle, SessionID: "a"},
			{Role: "scribe", State: voyage.NotStarted},
			{Role: "surveyor", State: voyage.Working, SessionID: "s", Since: now.Add(-12 * time.Minute)},
		}},
		{ID: "2", Name: "docs", State: voyage.Open, Active: now, Agents: []voyage.AgentView{
			{Role: "admiral", State: voyage.Waiting, SessionID: "0123456789abcdef", Unread: 1},
			{Role: "scribe", State: voyage.Stopped, SessionID: "x"},
		}},
		{ID: "3", Name: "old", PR: 3, State: voyage.Archived, Active: now.Add(-48 * time.Hour)},
		{ID: "4", Name: "older", State: voyage.Archived, Active: now.Add(-96 * time.Hour)},
		{ID: "5", Name: "rest", PR: 4, State: voyage.Paused, Active: now, Agents: []voyage.AgentView{{Role: "admiral", State: voyage.Stopped, SessionID: "y"}}},
	}}
}

// serve returns a server over the loader. It listens until the test ends.
func serve(t *testing.T, load fleet.Loader) *Server {
	t.Helper()
	s, err := New("/repos/infra", load, fleet.Actions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.listen.Close() })
	return s
}

// ask sends the server a request, changed by change when that is not nil. The
// path comes after the secret.
func ask(s *Server, method, path string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, s.URL()+path, nil)
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w
}

func steady(f fleet.Fleet) fleet.Loader {
	return func() (fleet.Fleet, error) { return f, nil }
}

// Only this machine reaches the server, at an address nobody can guess.
func TestAddress(t *testing.T) {
	a, b := serve(t, steady(fleet.Fleet{})), serve(t, steady(fleet.Fleet{}))
	addr, ok := a.listen.Addr().(*net.TCPAddr)
	if !ok || !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) {
		t.Errorf("it listens on %v", a.listen.Addr())
	}
	if !regexp.MustCompile(`^http://127\.0\.0\.1:[0-9]+/[A-Z2-7]{26,}/$`).MatchString(a.URL()) || a.secret == b.secret {
		t.Errorf("addresses: %s, %s", a.URL(), b.URL())
	}
}

func TestGuards(t *testing.T) {
	loads := 0
	s := serve(t, func() (fleet.Fleet, error) { loads++; return fleet.Fleet{}, nil })
	header := func(name, value string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set(name, value) }
	}
	for _, path := range []string{"", "tree", "style.css", "page.js"} {
		// Another site can point a name of its own at this machine, and is
		// then of one origin with the server to the browser.
		for _, host := range []string{"evil.example", "evil.example:80", "localhost" + strings.TrimPrefix(s.host(), "127.0.0.1"), "127.0.0.1", ""} {
			w := ask(s, "GET", path, func(r *http.Request) {
				r.Host = host
				r.Header.Set("Sec-Fetch-Site", "same-origin")
			})
			if w.Code != http.StatusForbidden {
				t.Errorf("%q asked for at %q: %d", path, host, w.Code)
			}
		}
		for _, secret := range []string{"/", "/wrong/", "/" + s.secret[1:] + "/", "/" + strings.ToLower(s.secret) + "/", "//" + s.secret + "/"} {
			if w := ask(s, "GET", path, func(r *http.Request) { r.URL.Path = secret + path }); w.Code != http.StatusNotFound {
				t.Errorf("%q under %q: %d", path, secret, w.Code)
			}
		}
	}
	// A POST comes from the page itself or not at all.
	for _, site := range []string{"cross-site", "same-site"} {
		if w := ask(s, "POST", "tree", header("Sec-Fetch-Site", site)); w.Code != http.StatusForbidden {
			t.Errorf("a %s POST: %d", site, w.Code)
		}
	}
	if w := ask(s, "POST", "tree", header("Origin", "http://evil.example")); w.Code != http.StatusForbidden {
		t.Errorf("a POST from another origin: %d", w.Code)
	}
	if loads != 0 {
		t.Errorf("a refused request loaded the fleet %d times", loads)
	}
}

// Every answer, a refusal too, keeps the page from being framed, stored and
// told of, and from running or loading anything that is not the binary's.
func TestHeaders(t *testing.T) {
	s := serve(t, steady(fleet.Fleet{}))
	for name, w := range map[string]*httptest.ResponseRecorder{
		"the page":   ask(s, "GET", "", nil),
		"the tree":   ask(s, "GET", "tree", nil),
		"the script": ask(s, "GET", "page.js", nil),
		"no file":    ask(s, "GET", "nothing", nil),
		"no host":    ask(s, "GET", "", func(r *http.Request) { r.Host = "evil.example" }),
	} {
		for header, want := range map[string]string{
			"Content-Security-Policy":      "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
			"Referrer-Policy":              "no-referrer",
			"Cache-Control":                "no-store",
			"X-Content-Type-Options":       "nosniff",
			"Cross-Origin-Resource-Policy": "same-origin",
		} {
			if got := w.Header().Get(header); got != want {
				t.Errorf("%s: %s is %q", name, header, got)
			}
		}
	}
	// So nothing in the page may need more: no script or style in the page
	// itself, and nothing from elsewhere.
	page := ask(s, "GET", "", nil).Body.String()
	if inline := regexp.MustCompile(`<style|\sstyle=|\son[a-z]+=|<script>|https?://`).FindString(page); inline != "" {
		t.Errorf("the page has %q", inline)
	}
}

func TestFiles(t *testing.T) {
	s := serve(t, steady(fleet.Fleet{}))
	s.Version = "v1.2<3"
	for path, want := range map[string]string{"": "text/html", "tree": "text/html", "style.css": "text/css", "page.js": "text/javascript"} {
		if w := ask(s, "GET", path, nil); w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), want) {
			t.Errorf("%q: %d, %s", path, w.Code, w.Header().Get("Content-Type"))
		}
	}
	if page := ask(s, "GET", "", nil).Body.String(); !strings.Contains(page, "<h1>infra</h1>") || !strings.Contains(page, "v1.2&lt;3") {
		t.Errorf("the page: %s", page)
	}
	if w := ask(s, "GET", "page.html", nil); w.Code != http.StatusNotFound {
		t.Errorf("a template: %d", w.Code)
	}
}

var (
	attach = regexp.MustCompile(`(?s)<p class="attach">.*?</p>`)
	tag    = regexp.MustCompile(`<[^>]*>`)
)

// words is what the page's tree reads, in words, without the command to attach.
func words(page string) string {
	page = tag.ReplaceAllString(attach.ReplaceAllString(page, ""), " ")
	return strings.Join(strings.Fields(html.UnescapeString(page)), " ")
}

// The page and the screen show one fleet alike: the sections, the order, the
// names, the states with their signs and times, the pull requests and the
// letters.
func TestSameTreeAsTheScreen(t *testing.T) {
	now := time.Now()
	f := sample(now)
	screen := strings.NewReplacer("├─", "", "└─", "", "TODAY", "Today", "OLDER", "Older", "ARCHIVED", "Archived").Replace(ansi.Strip(ui.Plain(f, now)))
	want := strings.Join(strings.Fields(screen), " ")
	if got := words(ask(serve(t, steady(f)), "GET", "tree", nil).Body.String()); got != want {
		t.Errorf("the page:   %s\nthe screen: %s", got, want)
	}
	if !strings.Contains(want, "Today docs admiral ◆ awaiting you ✉ 1 scribe ■ stopped rest paused Older api/limit PR #12 admiral ○ idle surveyor ● working 12m Archived old PR #3 older") {
		t.Errorf("the screen: %s", want)
	}
}

func TestTree(t *testing.T) {
	now := time.Now()
	f := sample(now)
	s := serve(t, func() (fleet.Fleet, error) { return f, nil })
	tree := func(query string) string {
		s.loaded = time.Time{}
		return ask(s, "GET", "tree"+query, nil).Body.String()
	}
	// Only an agent that waits for the user has the command to attach.
	if got := tree(""); strings.Count(got, `class="attach"`) != 1 || !strings.Contains(got, "<code>claude attach 01234567</code>") {
		t.Errorf("the command: %s", got)
	}
	// The filter is the asking page's own.
	if got := words(tree("?q=doc")); !strings.HasSuffix(got, "1 of 5 Today docs admiral ◆ awaiting you ✉ 1 scribe ■ stopped") {
		t.Errorf("filtered: %s", got)
	}
	if got := words(tree("?q=zzz")); !strings.HasSuffix(got, "0 of 5 No voyages match.") {
		t.Errorf("filtered to nothing: %s", got)
	}
	// Names are text.
	f.Voyages[1].Name = "<img src=x onerror=alert(1)>"
	if got := tree(""); strings.Contains(got, "<img") || !strings.Contains(got, "&lt;img src=x onerror=alert(1)&gt;") {
		t.Errorf("a name with a tag: %s", got)
	}
	f.Stale = true
	if got := tree(""); !strings.Contains(got, "A new build of Armada is installed") {
		t.Errorf("a new build: %s", got)
	}
	// Many archived voyages fold, unless the filter looks among them.
	for range fleet.FoldOver {
		f.Voyages = append(f.Voyages, voyage.View{ID: "z", Name: "z", State: voyage.Archived})
	}
	if got := tree(""); !strings.Contains(got, `<details id="fold">`) || !strings.Contains(got, "Archived (11)") {
		t.Errorf("folded: %s", got)
	}
	if got := tree("?q=z"); strings.Contains(got, "<details") {
		t.Errorf("folded while filtered: %s", got)
	}
	f = fleet.Fleet{}
	if got := words(tree("")); got != "No voyages." {
		t.Errorf("no voyages: %q", got)
	}
	f = fleet.Fleet{Fresh: true}
	if got := words(tree("")); got != "This repo has no fleet any more. Run armada init to set one up." {
		t.Errorf("no fleet: %q", got)
	}
}

// A load that fails shows why, and no tree that looks current.
func TestFailedLoad(t *testing.T) {
	f, err := sample(time.Now()), errors.New("claude agents: <b>gone</b>")
	s := serve(t, func() (fleet.Fleet, error) { return f, err })
	if got := ask(s, "GET", "tree", nil).Body.String(); words(got) != "Error: claude agents: <b>gone</b>" || strings.Contains(got, "<b>") {
		t.Errorf("a failed load: %s", got)
	}
}

// Tabs that ask at about the same time share a load.
func TestSharedLoad(t *testing.T) {
	loads := 0
	s := serve(t, func() (fleet.Fleet, error) { loads++; return fleet.Fleet{}, nil })
	done := make(chan bool)
	for range 5 {
		go func() { ask(s, "GET", "tree", nil); done <- true }()
	}
	for range 5 {
		<-done
	}
	if ask(s, "GET", "", nil); loads != 1 {
		t.Errorf("%d loads", loads)
	}
	s.loaded = s.loaded.Add(-fleet.RefreshEvery)
	if ask(s, "GET", "tree", nil); loads != 2 {
		t.Errorf("%d loads after a while", loads)
	}
}

func TestServe(t *testing.T) {
	under, finish := make(chan bool), make(chan bool)
	s := serve(t, func() (fleet.Fleet, error) { under <- true; <-finish; return fleet.Fleet{}, nil })
	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- s.Serve(ctx) }()
	// A request under way is answered before the server ends.
	answer := make(chan string, 1)
	go func() {
		r, err := http.Get(s.URL() + "tree")
		if err != nil {
			answer <- err.Error()
			return
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(r.Body)
		answer <- words(string(body))
	}()
	<-under
	stop()
	select {
	case err := <-served:
		t.Fatalf("it ended with a request under way: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	finish <- true
	if got := <-answer; got != "No voyages." {
		t.Errorf("the answer: %q", got)
	}
	if err := <-served; err != nil {
		t.Errorf("the end: %v", err)
	}
	if _, err := http.Get(s.URL()); err == nil {
		t.Error("it answers after its end")
	}
	// One whose listener fails says so.
	s = serve(t, steady(fleet.Fleet{}))
	s.listen.Close()
	if err := s.Serve(t.Context()); err == nil {
		t.Error("a closed listener: no error")
	}
}

func TestRender(t *testing.T) {
	w := httptest.NewRecorder()
	if render(w, "nothing.html", nil); w.Code != http.StatusInternalServerError {
		t.Errorf("no such template: %d", w.Code)
	}
}

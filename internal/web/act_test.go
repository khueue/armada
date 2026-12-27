package web

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/voyage"
)

// dock is a fleet whose actions note what they are called with.
type dock struct {
	voyages []voyage.View
	lost    string // what an archive would lose
	err     error  // what the actions fail with
	did     []string
}

func (d *dock) load() (fleet.Fleet, error) {
	return fleet.Fleet{Voyages: slices.Clone(d.voyages)}, nil
}

func (d *dock) actions() fleet.Actions {
	act := func(what string) func(string) (string, error) {
		return func(name string) (string, error) {
			d.did = append(d.did, what+" "+name)
			return "Voyage " + name + ": " + what, d.err
		}
	}
	return fleet.Actions{
		New: func() (string, string, error) {
			d.did = append(d.did, "new")
			return "9", "Voyage 9 started", d.err
		},
		Pause: act("pause"), Archive: act("archive"), Resume: act("resume"), Delete: act("delete"), Forget: act("forget"),
		AskArchive: func(name string) (string, error) { return "Archive " + name + "? " + d.lost, nil },
		AskDelete:  func(name string) (string, error) { return "", errors.New(name + " is checked out") },
	}
}

// acts returns a server over the dock, and what asks it for an action.
func acts(t *testing.T, d *dock) (s *Server, do func(step, id, yes string) answer) {
	t.Helper()
	s = serve(t, d.load)
	s.act = d.actions()
	return s, func(step, id, yes string) answer {
		t.Helper()
		w := post(s, url.Values{"step": {step}, "id": {id}, "yes": {yes}}, "same-origin")
		var a answer
		if err := json.Unmarshal(w.Body.Bytes(), &a); w.Code != http.StatusOK || err != nil {
			t.Fatalf("%s %s: %d, %s, %v", step, id, w.Code, w.Body, err)
		}
		return a
	}
}

func post(s *Server, form url.Values, site string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", s.URL()+"do", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", site)
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w
}

func TestActions(t *testing.T) {
	d := &dock{lost: "Nothing is lost.", voyages: []voyage.View{
		{ID: "1", Name: "one", State: voyage.Open},
		{ID: "2", Name: "two", State: voyage.Paused, NeedsResume: true},
		{ID: "3", Name: "three", State: voyage.Archived, NeedsResume: true},
	}}
	_, do := acts(t, d)
	for _, c := range []struct {
		step, id, yes string
		want          answer
		did           string
	}{
		{"new", "", "", answer{Said: "Voyage 9 started", Created: "9"}, "new"},
		// The screen's question comes first, and only a yes to it goes ahead.
		{"pause", "1", "", answer{Ask: "Pause one? Its agents stop."}, ""},
		{"pause", "1", "yes", answer{Ask: "Pause one? Its agents stop.", Changed: true}, ""},
		{"pause", "1", "Pause one? Its agents stop.", answer{Said: "Voyage one: pause"}, "pause one"},
		{"archive", "2", "", answer{Ask: "Archive two? Nothing is lost."}, ""},
		{"archive", "2", "Archive two? Nothing is lost.", answer{Said: "Voyage two: archive"}, "archive two"},
		{"forget", "2", "", answer{Ask: fleet.AskForget("two")}, ""},
		{"forget", "2", fleet.AskForget("two"), answer{Said: "Voyage two: forget"}, "forget two"},
		{"delete", "3", "", answer{Error: "Error: three is checked out"}, ""},
		// Resuming loses nothing, and asks nothing.
		{"resume", "2", "", answer{Said: "Voyage two: resume"}, "resume two"},
		{"resume", "1", "", answer{Error: "Error: voyage one has nothing to resume"}, ""},
		// The server goes by the state, whatever the page shows, also when
		// the page brings the yes along.
		{"archive", "1", "Archive one? Nothing is lost.", answer{Error: "Error: voyage one is open: pause it first"}, ""},
		{"delete", "2", "", answer{Error: "Error: voyage two is paused: archive it first"}, ""},
		{"pause", "7", "", answer{Error: "Error: the voyage is not in the tree any more"}, ""},
		{"pause", "one", "", answer{Error: "Error: the voyage is not in the tree any more"}, ""},
		{"scuttle", "1", "", answer{Error: `Error: no step "scuttle"`}, ""},
	} {
		d.did = nil
		if got := do(c.step, c.id, c.yes); !reflect.DeepEqual(got, c.want) || strings.Join(d.did, ", ") != c.did {
			t.Errorf("%s %s %q: %+v, did %v", c.step, c.id, c.yes, got, d.did)
		}
	}
	// What an action did is said beside what went wrong.
	d.err = errors.New("the scribe is not back")
	if got := do("resume", "2", ""); got.Said != "Voyage two: resume" || got.Error != "Error: the scribe is not back" {
		t.Errorf("a resume that left one behind: %+v", got)
	}
}

// What changes between the question and the yes is looked at again: what would
// be lost, and the name.
func TestChangedMeanwhile(t *testing.T) {
	d := &dock{lost: "Nothing is lost.", voyages: []voyage.View{{ID: "2", Name: "two", State: voyage.Paused}}}
	_, do := acts(t, d)
	asked := do("archive", "2", "").Ask
	d.lost = "1 file is lost."
	got := do("archive", "2", asked)
	if want := (answer{Ask: "Archive two? 1 file is lost.", Changed: true}); got != want || len(d.did) > 0 {
		t.Errorf("a new file: %+v, did %v", got, d.did)
	}
	d.voyages[0].Name = "second"
	if got := do("archive", "2", got.Ask); !got.Changed || len(d.did) > 0 {
		t.Errorf("a new name: %+v, did %v", got, d.did)
	}
	if do("archive", "2", "Archive second? 1 file is lost."); !slices.Equal(d.did, []string{"archive second"}) {
		t.Errorf("did %v", d.did)
	}
}

// Nothing but a POST from the page itself acts.
func TestOnlyThePageActs(t *testing.T) {
	d := &dock{}
	s, _ := acts(t, d)
	form := url.Values{"step": {"new"}}
	for _, site := range []string{"cross-site", "same-site"} {
		if w := post(s, form, site); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", site, w.Code)
		}
	}
	for _, method := range []string{"GET", "HEAD"} {
		if w := ask(s, method, "do?step=new", nil); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", method, w.Code)
		}
	}
	// The step comes in the body, not in the address.
	if w := ask(s, "POST", "do?step=new", nil); !strings.Contains(w.Body.String(), "not in the tree") {
		t.Errorf("a step in the address: %s", w.Body)
	}
	form.Set("yes", strings.Repeat("y", 2<<20))
	if w := post(s, form, "same-origin"); !strings.Contains(w.Body.String(), "too large") {
		t.Errorf("a long yes: %s", w.Body)
	}
	if len(d.did) > 0 {
		t.Errorf("did %v", d.did)
	}
}

// One action runs at a time, whichever tab asks, and another is refused with
// what is under way. The tree is loaded anew after it.
func TestOneActionAtATime(t *testing.T) {
	d := &dock{voyages: []voyage.View{{ID: "2", Name: "two", State: voyage.Paused, NeedsResume: true}}}
	s, do := acts(t, d)
	under, finish := make(chan bool), make(chan bool)
	s.act.Resume = func(string) (string, error) { under <- true; <-finish; return "Back.", nil }
	if _, err := s.fleet(); err != nil {
		t.Fatal(err)
	}
	first := make(chan answer)
	go func() { first <- do("resume", "2", "") }()
	<-under
	if got := do("new", "", ""); got.Error != "Another action is under way: Resuming two… Try again when it is done." || len(d.did) > 0 {
		t.Errorf("meanwhile: %+v, did %v", got, d.did)
	}
	if s.Busy() != "Resuming two…" {
		t.Errorf("busy with %q", s.Busy())
	}
	finish <- true
	if got := <-first; got.Said != "Back." || s.Busy() != "" {
		t.Errorf("the first: %+v, busy with %q", got, s.Busy())
	}
	if s.mu.Lock(); !s.loaded.IsZero() {
		t.Error("the tree is not loaded anew")
	}
	s.mu.Unlock()
}

// The question before a step can take a while to work out. That is under way
// too, and is named.
func TestQuestionUnderWay(t *testing.T) {
	d := &dock{voyages: []voyage.View{{ID: "2", Name: "two", State: voyage.Paused}}}
	s, do := acts(t, d)
	under, finish := make(chan bool), make(chan bool)
	s.act.AskArchive = func(string) (string, error) { under <- true; <-finish; return "Archive two?", nil }
	first := make(chan answer)
	go func() { first <- do("archive", "2", "") }()
	<-under
	if got := do("new", "", ""); got.Error != "Another action is under way: Looking at a voyage before a step… Try again when it is done." || len(d.did) > 0 {
		t.Errorf("meanwhile: %+v, did %v", got, d.did)
	}
	finish <- true
	if got := <-first; got.Ask != "Archive two?" || s.Busy() != "" {
		t.Errorf("the question: %+v, busy with %q", got, s.Busy())
	}
	// In the moment that an action starts or ends there is nothing to name.
	s.acting.Lock()
	defer s.acting.Unlock()
	if got := do("new", "", ""); got.Error != "Another action is under way. Try again when it is done." {
		t.Errorf("nothing to name: %+v", got)
	}
}

func TestFailedLoadBeforeAnAction(t *testing.T) {
	s := serve(t, func() (fleet.Fleet, error) { return fleet.Fleet{}, errors.New("claude agents: gone") })
	if got := s.take("pause", "1", ""); got.Error != "Error: claude agents: gone" {
		t.Errorf("%+v", got)
	}
}

// The page has a button for each step that the voyage can take now.
func TestSteps(t *testing.T) {
	for want, v := range map[string]voyage.View{
		"pause":                 {State: voyage.Open},
		"resume pause":          {State: voyage.Open, NeedsResume: true},
		"resume archive forget": {State: voyage.Paused, NeedsResume: true},
		"resume forget delete":  {State: voyage.Archived, NeedsResume: true},
	} {
		if got := strings.Join(stepsOf(v), " "); got != want {
			t.Errorf("%s: %s, want %s", v.State, got, want)
		}
	}
	d := &dock{voyages: []voyage.View{{ID: "1", Name: "one", State: voyage.Open, Active: time.Now(), Worktree: `/repos/infra/"one"`}}}
	s, _ := acts(t, d)
	if got := ask(s, "GET", "tree", nil).Body.String(); !strings.Contains(got, `data-path="/repos/infra/&#34;one&#34;" data-steps="pause "`) {
		t.Errorf("the line: %s", got)
	}
}

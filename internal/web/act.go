package web

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/voyage"
)

// The page's steps that voyage has no word for, as they need no other first.
const (
	stepNew    = "new"
	stepResume = "resume"
)

// steps are the steps of a voyage that the page has a button for, in the order
// of its life.
var steps = []string{stepResume, voyage.Pause, voyage.Archive, voyage.Forget, voyage.Delete}

// check says why the voyage cannot take the step now, or nil when it can.
func check(v voyage.View, step string) error {
	if step == stepResume {
		if !v.NeedsResume {
			return fmt.Errorf("voyage %s has nothing to resume", v.Name)
		}
		return nil
	}
	if !slices.Contains(steps, step) {
		return fmt.Errorf("no step %q", step)
	}
	return voyage.CheckStep(v.Name, v.State, step)
}

// stepsOf returns what can be done with the voyage now. A paused voyage can
// be paused again, which takes what it has left, but has no button for it.
func stepsOf(v voyage.View) []string {
	return slices.DeleteFunc(slices.Clone(steps), func(step string) bool {
		return check(v, step) != nil || step == voyage.Pause && v.State == voyage.Paused
	})
}

// errNoVoyage says that the voyage the page names is deleted or forgotten.
var errNoVoyage = errors.New("the voyage is not in the tree any more")

// answer is what the page is told of an action.
type answer struct {
	Said  string `json:"said,omitempty"`  // what it did
	Error string `json:"error,omitempty"` // what went wrong, also beside Said
	// Ask is a question to answer first. The page sends it back with the yes,
	// and the action runs only when it still is the question then. Changed says
	// that it is not, and that this is the new one.
	Ask     string `json:"ask,omitempty"`
	Changed bool   `json:"changed,omitempty"`
	Created string `json:"created,omitempty"` // the id of a voyage it started
}

// do runs an action that the page asks for, one at a time. It ends when the
// action does, also when the page is gone by then.
func (s *Server) do(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var a answer
	if err := r.ParseForm(); err != nil {
		a.Error = err.Error()
	} else {
		a = s.take(r.PostForm.Get("step"), r.PostForm.Get("id"), r.PostForm.Get("yes"))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, a) // a page that is gone needs no answer
}

// take takes the step with the voyage that has the id. yes is the question
// that the user has said yes to, or "".
func (s *Server) take(step, id, yes string) answer {
	if !s.acting.TryLock() {
		under := "Another action is under way."
		if busy := s.Busy(); busy != "" { // "" in the moment that one starts or ends
			under = "Another action is under way: " + busy
		}
		return answer{Error: under + " Try again when it is done."}
	}
	defer s.acting.Unlock()
	defer s.busy.Store(nil)
	if step == stepNew {
		s.begin("Starting a voyage…")
		created, said, err := s.act.New()
		return s.ended(answer{Created: created}, said, err)
	}
	s.begin("Looking at a voyage before a step…")
	// The voyage may have a new name or state since the page was drawn.
	f, err := s.load()
	if err != nil {
		return failed(err)
	}
	i := slices.IndexFunc(f.Voyages, func(v voyage.View) bool { return v.ID == id })
	if i < 0 {
		return failed(errNoVoyage)
	}
	v := f.Voyages[i]
	if err := check(v, step); err != nil {
		return failed(err)
	}
	question, busy, run := s.step(step, v.Name)
	ask, err := question()
	if err != nil {
		return failed(err)
	}
	if ask != yes {
		return answer{Ask: ask, Changed: yes != ""}
	}
	s.begin(busy + " " + v.Name + "…")
	said, err := run(v.Name)
	return s.ended(answer{}, said, err)
}

// step returns the question to put before the step, what to say while it runs,
// and what runs it. A resume loses nothing, and has no question.
func (s *Server) step(step, name string) (question func() (string, error), busy string, run func(string) (string, error)) {
	plain := func(text string) func() (string, error) {
		return func() (string, error) { return text, nil }
	}
	switch step {
	case voyage.Pause:
		return plain(fleet.AskPause(name)), "Pausing", s.act.Pause
	case voyage.Archive:
		return func() (string, error) { return s.act.AskArchive(name) }, "Archiving", s.act.Archive
	case voyage.Forget:
		return plain(fleet.AskForget(name)), "Forgetting", s.act.Forget
	case voyage.Delete:
		return func() (string, error) { return s.act.AskDelete(name) }, "Deleting", s.act.Delete
	}
	return plain(""), "Resuming", s.act.Resume
}

// Busy says what the action under way does, or "" when there is none.
func (s *Server) Busy() string {
	if busy := s.busy.Load(); busy != nil {
		return *busy
	}
	return ""
}

func (s *Server) begin(busy string) {
	s.busy.Store(&busy)
}

// ended is the answer after an action that has run. The tree has changed.
func (s *Server) ended(a answer, said string, err error) answer {
	s.outdate()
	a.Said = said
	if err != nil {
		a.Error = failed(err).Error
	}
	return a
}

func failed(err error) answer {
	return answer{Error: fmt.Sprintf("Error: %v", err)}
}

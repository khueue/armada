package gh_test

import (
	"os"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/fakegh"
	"github.com/khueue/armada/internal/gh"
)

func TestMain(m *testing.M) {
	fakegh.RunIfInvoked()
	os.Exit(m.Run())
}

func TestForBranch(t *testing.T) {
	dir := t.TempDir()

	// The newest pull request of the branch, whatever its state.
	fakegh.Install(t, `[{"number":7,"state":"MERGED"},{"number":3,"state":"CLOSED"}]`)
	if pr, has, err := gh.ForBranch(dir, "work"); err != nil || !has || pr != (gh.PR{Number: 7, State: "MERGED"}) {
		t.Errorf("a branch with pull requests: %+v, %v, %v", pr, has, err)
	}

	// A branch without one is no error.
	fakegh.Install(t, "[]")
	if pr, has, err := gh.ForBranch(dir, "work"); err != nil || has || pr != (gh.PR{}) {
		t.Errorf("a branch without a pull request: %+v, %v, %v", pr, has, err)
	}

	// A gh that fails says why, and so does output that is not gh's.
	fakegh.Install(t, "")
	if _, has, err := gh.ForBranch(dir, "work"); err == nil || has || !strings.Contains(err.Error(), "gh pr list: fake gh: not logged in") {
		t.Errorf("a gh that fails: %v, %v", has, err)
	}
	fakegh.Install(t, "not json")
	if _, has, err := gh.ForBranch(dir, "work"); err == nil || has || !strings.HasPrefix(err.Error(), "gh pr list: ") {
		t.Errorf("output that is not JSON: %v, %v", has, err)
	}
}

func TestStatusOf(t *testing.T) {
	dir := t.TempDir()
	for answer, want := range map[string]gh.Status{
		`{"state":"MERGED","isDraft":false,"statusCheckRollup":[{"status":"COMPLETED","conclusion":"SUCCESS"},{"state":"SUCCESS"}]}`: {State: "merged", Checks: "pass"},
		`{"state":"OPEN","isDraft":true,"statusCheckRollup":[]}`:                                                                     {State: "draft"},
		`{"state":"OPEN","statusCheckRollup":[{"status":"COMPLETED","conclusion":"SKIPPED"},{"status":"IN_PROGRESS"}]}`:              {State: "open", Checks: "running"},
		`{"state":"OPEN","statusCheckRollup":[{"status":"IN_PROGRESS"},{"status":"COMPLETED","conclusion":"FAILURE"}]}`:              {State: "open", Checks: "fail"},
		`{"state":"CLOSED","statusCheckRollup":[{"state":"PENDING"},{"state":"ERROR"}]}`:                                             {State: "closed", Checks: "fail"},
	} {
		fakegh.Install(t, answer)
		if got, err := gh.StatusOf(dir, 8); err != nil || got != want {
			t.Errorf("%s: %+v, %v, want %+v", answer, got, err, want)
		}
	}
	if s := (gh.Status{State: "merged"}); !s.Done() || (gh.Status{State: "draft"}).Done() {
		t.Error("only a merged or closed pull request is done")
	}

	// A gh that fails says why, and so does output without a state.
	for _, answer := range []string{"", "not json", "{}"} {
		fakegh.Install(t, answer)
		if _, err := gh.StatusOf(dir, 8); err == nil || !strings.HasPrefix(err.Error(), "gh pr view: ") {
			t.Errorf("%q: %v", answer, err)
		}
	}
}

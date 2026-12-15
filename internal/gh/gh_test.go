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

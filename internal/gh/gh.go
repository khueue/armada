// Package gh holds the GitHub CLI commands Armada calls.
package gh

import (
	"cmp"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/khueue/armada/internal/jsonfmt"
)

// PR is a pull request, as far as Armada cares.
type PR struct {
	Number int    `json:"number"`
	State  string `json:"state"` // OPEN, MERGED or CLOSED
}

// ForBranch returns the newest pull request of the branch, if it has one.
func ForBranch(dir, branch string) (PR, bool, error) {
	cmd := exec.Command("gh", "pr", "list", "--head", branch, "--state", "all", "--json", "number,state", "--limit", "1")
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return PR{}, false, fmt.Errorf("gh pr list: %s", strings.TrimSpace(stderr.String()+" "+err.Error()))
	}
	var prs []PR
	if err := jsonfmt.UnmarshalLenient(out, &prs); err != nil {
		return PR{}, false, fmt.Errorf("gh pr list: %w", err)
	}
	if len(prs) == 0 {
		return PR{}, false, nil
	}
	return prs[0], true, nil
}

// Status is a pull request's state as the tree shows it: draft, open,
// merged or closed, and its checks: pass, fail, running, or "" when it has
// none.
type Status struct {
	State  string
	Checks string
}

// Done says whether the pull request is merged or closed: its state does
// not change again.
func (s Status) Done() bool {
	return s.State == "merged" || s.State == "closed"
}

// statusLimit is how long StatusOf waits for gh.
var statusLimit = 20 * time.Second

// StatusOf returns the pull request's state and its checks' in one call,
// and gives up after a while.
func StatusOf(dir string, number int) (Status, error) {
	ctx, cancel := context.WithTimeout(context.Background(), statusLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "pr", "view", strconv.Itoa(number), "--json", "state,isDraft,statusCheckRollup")
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return Status{}, fmt.Errorf("gh pr view: %s", strings.TrimSpace(stderr.String()+" "+err.Error()))
	}
	var pr struct {
		State   string `json:"state"`
		IsDraft bool   `json:"isDraft"`
		Checks  []struct {
			Status     string `json:"status"`     // a check run's: COMPLETED when done
			Conclusion string `json:"conclusion"` // a check run's, when done
			State      string `json:"state"`      // a status context's
		} `json:"statusCheckRollup"`
	}
	if err := jsonfmt.UnmarshalLenient(out, &pr); err != nil {
		return Status{}, fmt.Errorf("gh pr view: %w", err)
	}
	s := Status{State: strings.ToLower(pr.State)}
	if s.State == "open" && pr.IsDraft {
		s.State = "draft"
	}
	if s.State == "" {
		return Status{}, fmt.Errorf("gh pr view: no state")
	}
	running := false
	for _, c := range pr.Checks {
		result := c.State
		if c.State == "" {
			result = c.Conclusion
			if c.Status != "COMPLETED" {
				result = "PENDING"
			}
		}
		switch result {
		case "SUCCESS", "NEUTRAL", "SKIPPED":
			s.Checks = cmp.Or(s.Checks, "pass")
		case "PENDING", "EXPECTED", "":
			running = true
		default:
			s.Checks = "fail"
		}
	}
	if running && s.Checks != "fail" {
		s.Checks = "running"
	}
	return s, nil
}

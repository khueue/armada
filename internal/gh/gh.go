// Package gh holds the GitHub CLI command Armada calls.
package gh

import (
	"fmt"
	"os/exec"
	"strings"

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

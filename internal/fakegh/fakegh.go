// Package fakegh lets tests run Armada against a stand-in for the gh CLI.
// The stand-in is the test binary itself, put on PATH under the name "gh".
package fakegh

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/khueue/armada/internal/fake"
)

const answerEnv = "FAKE_GH_ANSWER"

// RunIfInvoked turns the process into the fake gh when it was started under
// that name. Call it first thing in TestMain.
func RunIfInvoked() {
	if filepath.Base(os.Args[0]) != "gh" {
		return
	}
	answer := os.Getenv(answerEnv)
	if answer == "" {
		fmt.Fprintln(os.Stderr, "fake gh: not logged in")
		os.Exit(1)
	}
	fmt.Println(answer)
	os.Exit(0)
}

// Install puts the fake on PATH for the test, answering every call with the
// given JSON. An empty answer makes it fail.
func Install(t *testing.T, answerJSON string) {
	t.Helper()
	fake.Put(t, "gh")
	t.Setenv(answerEnv, answerJSON)
}

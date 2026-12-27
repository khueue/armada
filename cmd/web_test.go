package cmd

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/testkit"
)

func TestWeb(t *testing.T) {
	fakeclaude.Install(t)
	dir := testkit.Repo(t)
	refused(t, `run "armada init" first`, dir, "web")
	must(t, dir, "init")

	t.Chdir(dir)
	resetFlags(rootCmd)
	read, write := io.Pipe()
	rootCmd.SetOut(write)
	rootCmd.SetArgs([]string{"web"})
	ended := make(chan error, 1)
	go func() { ended <- Execute(); write.Close() }()

	// It prints the address, and serves the repo's tree there.
	var said strings.Builder
	address := ""
	buf := make([]byte, 1024)
	for address == "" {
		n, err := read.Read(buf)
		if err != nil {
			t.Fatalf("no address in %q: %v, %v", said.String(), err, <-ended)
		}
		said.Write(buf[:n])
		if m := regexp.MustCompile(`The page: (http://127\.0\.0\.1:\S+)\n`).FindStringSubmatch(said.String()); m != nil {
			address = m[1]
		}
	}
	go func() { _, _ = io.Copy(io.Discard, read) }()
	r, err := http.Get(address + "tree")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if tree, _ := io.ReadAll(r.Body); r.StatusCode != http.StatusOK || !strings.Contains(string(tree), "not started") || !strings.Contains(string(tree), "No voyages.") {
		t.Errorf("the tree: %d, %s", r.StatusCode, tree)
	}

	// Ctrl-C ends it, and that is no failure.
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	if err := <-ended; err != nil {
		t.Errorf("the end: %v", err)
	}
}

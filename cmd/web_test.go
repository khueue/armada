package cmd

import (
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/proc"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

func TestWeb(t *testing.T) {
	fakeclaude.Install(t)
	dir := testkit.Repo(t)
	refused(t, `run "armada init" first`, dir, "web")
	must(t, dir, "init")

	t.Cleanup(func() { proc.Apart = false })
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

	// It acts on the voyages: here it starts one, and Ctrl-C comes meanwhile.
	t.Setenv(fakeclaude.IDEnv, "aaaaaaaa")
	fakeclaude.SetSessions(t, "aaaaaaaa "+done)
	held, release := fakeclaude.Hold(t, "--bg")
	acted := make(chan string, 1)
	go func() {
		r, err := http.PostForm(address+"do", url.Values{"step": {"new"}})
		if err != nil {
			acted <- err.Error()
			return
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(r.Body)
		acted <- string(body)
	}()
	held()

	// Ctrl-C ends it, and that is no failure.
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-ended:
		t.Fatalf("it ended in the middle of an action: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	release()
	if got := <-acted; !strings.Contains(got, `started on branch`) || strings.Contains(got, `"error"`) {
		t.Errorf("a new voyage: %s", got)
	}
	if err := <-ended; err != nil {
		t.Errorf("the end: %v", err)
	}
	if voyages, err := voyage.Load(dir); err != nil || len(voyages) != 1 || voyages[0].Agents["admiral"].SessionID != "aaaaaaaa-full" {
		t.Errorf("the voyages: %+v, %v", voyages, err)
	}
}

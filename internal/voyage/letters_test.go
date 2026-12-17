package voyage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/testkit"
)

func TestLetters(t *testing.T) {
	root := t.TempDir()
	m := Voyage{Name: "one", Folder: FolderOf(root, "1"), Agents: map[string]Agent{}}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	post := func(to, from string) Letter {
		t.Helper()
		l, err := m.Post(to, from, []byte("From "+from+".\n"))
		if err != nil {
			t.Fatal(err)
		}
		return l
	}

	// One count for the whole voyage, whoever a letter is to, and a file
	// per letter in the inbox of the one it is to.
	first := post("implementor", "admiral")
	second := post("admiral", "implementor")
	if want := filepath.Join(m.Folder, "letters", "implementor", "001-admiral.md"); first.Number != 1 || first.Path != want || testkit.Read(t, want) != "From admiral.\n" {
		t.Errorf("the first letter: %+v", first)
	}
	if want := filepath.Join(m.Folder, "letters", "admiral", "002-implementor.md"); second.Number != 2 || second.Path != want {
		t.Errorf("the second letter: %+v", second)
	}

	// Files that are not named as letters are none, and a letter that the
	// record does not know of keeps its number.
	for _, name := range []string{"notes.md", "007-Admiral.md", "008-admiral.md.tmp", "99999999999999999999-admiral.md"} {
		testkit.Write(t, filepath.Join(m.Inbox("implementor"), name), "x")
	}
	testkit.Write(t, filepath.Join(m.Inbox("implementor"), "009-user.md"), "x")
	if err := m.Reload(); err != nil || len(m.Letters) != 3 || m.Letters[2].From != "user" {
		t.Fatalf("letters: %+v, %v", m.Letters, err)
	}
	if got := post("reviewer", "admiral"); got.Number != 10 || m.Newest("reviewer") != 10 || m.Newest("implementor") != 9 || m.Newest("governor") != 0 {
		t.Errorf("after one put there by hand: %+v", got)
	}

	// A folder that cannot be written takes no letter, and no number goes.
	if err := os.Chmod(m.Inbox("reviewer"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(m.Inbox("reviewer"), 0o755) })
	if _, err := m.Post("reviewer", "admiral", []byte("x")); err == nil {
		t.Error("a letter in a folder that cannot be written")
	}
	testkit.Write(t, filepath.Join(m.LettersDir(), "tester"), "a file where the inbox should be")
	if _, err := m.Post("tester", "admiral", []byte("x")); err == nil {
		t.Error("a letter in an inbox that cannot be made")
	}
	if got := post("implementor", "admiral"); got.Number != 11 {
		t.Errorf("after letters that failed: %+v", got)
	}

	gone := Voyage{Folder: FolderOf(root, "2")}
	if err := gone.Reload(); err == nil {
		t.Error("reloaded a voyage that is not there")
	}
	if _, err := gone.LockAgent("reviewer"); err == nil {
		t.Error("locked an agent of a voyage that is not there")
	}
	if err := os.MkdirAll(gone.Folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := gone.LockAgent("reviewer"); err == nil {
		t.Error("locked an agent of a voyage without a record")
	}
}

// What an agent has read, has been told of and owes.
func TestReadToldAndOwes(t *testing.T) {
	m := Voyage{Name: "one", Folder: FolderOf(t.TempDir(), "1"), Agents: map[string]Agent{}}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	post := func(to, from string) {
		t.Helper()
		if _, err := m.Post(to, from, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	read := func(number int) {
		t.Helper()
		if err := m.MarkRead("implementor", number); err != nil {
			t.Fatal(err)
		}
	}
	is := func(when string, unread int, untold, owes bool) {
		t.Helper()
		if got := m.Unread("implementor"); len(got) != unread || m.Untold("implementor") != untold || m.Owes("implementor") != owes {
			t.Errorf("%s: %d unread, untold %v, owes %v", when, len(got), m.Untold("implementor"), m.Owes("implementor"))
		}
	}
	is("before any letter", 0, false, false)
	post("implementor", "admiral") // 1
	is("with a letter", 1, true, true)
	m.MarkTold("implementor", 1, time.Now())
	if err := m.Change(func(v *Voyage) { v.MarkTold("implementor", 1, time.Now()) }); err != nil {
		t.Fatal(err)
	}
	is("told of it", 1, false, true)
	read(1)
	is("having read it", 0, false, true)
	post("admiral", "implementor") // 2
	is("having answered", 0, false, false)

	// Letters that cross: what it sent before it read the newest is no
	// answer to that one, though it has a higher number.
	post("implementor", "admiral") // 3
	post("admiral", "implementor") // 4
	is("with a new one", 1, true, true)
	read(3)
	is("having read the one that crossed its own", 0, false, true)
	post("admiral", "implementor") // 5
	is("having answered that too", 0, false, false)

	// A letter that came while the inbox was printed stays unread, and
	// reading an older one again changes nothing.
	post("implementor", "admiral") // 6
	post("implementor", "admiral") // 7
	read(6)
	read(1)
	is("with one that came meanwhile", 1, true, true)
}

// While one command sees to an agent another waits, and then sees what the
// first one recorded.
func TestLockAgent(t *testing.T) {
	m := Voyage{Name: "one", Folder: FolderOf(t.TempDir(), "1"), Agents: map[string]Agent{}}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	other := m
	unlock, err := m.LockAgent("reviewer")
	if err != nil {
		t.Fatal(err)
	}
	seen := make(chan int)
	go func() {
		release, err := other.LockAgent("reviewer")
		if err != nil {
			t.Error(err)
			close(seen)
			return
		}
		release()
		seen <- other.PR
	}()
	// The voyage itself is not locked by it.
	if err := m.Change(func(m *Voyage) { m.PR = 7 }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-seen:
		t.Error("two have the lock")
	case <-time.After(50 * time.Millisecond):
	}
	unlock()
	if got := <-seen; got != 7 {
		t.Errorf("the second saw PR %d", got)
	}

	// The locks are in a folder of their own, and nothing else is new.
	entries, err := os.ReadDir(m.Folder)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if got := strings.Join(names, " "); got != "letters locks voyage.json" {
		t.Errorf("the voyage's folder holds %q", got)
	}
	for _, name := range []string{"voyage", "agent-reviewer"} {
		if !testkit.Exists(filepath.Join(m.Folder, "locks", name)) {
			t.Errorf("no lock %q", name)
		}
	}
}

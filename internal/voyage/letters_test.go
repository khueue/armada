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
	v := Voyage{Name: "one", Folder: FolderOf(root, "1"), Agents: map[string]Agent{}}
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	post := func(to, from string) Letter {
		t.Helper()
		l, err := v.Post(to, from, []byte("From "+from+".\n"))
		if err != nil {
			t.Fatal(err)
		}
		return l
	}

	// One count for the whole voyage, whoever a letter is to, and a file
	// per letter in the inbox of the one it is to.
	first := post("shipwright", "admiral")
	second := post("admiral", "shipwright")
	if want := filepath.Join(v.Folder, "letters", "shipwright", "001-admiral.md"); first.Number != 1 || first.Path != want || testkit.Read(t, want) != "From admiral.\n" {
		t.Errorf("the first letter: %+v", first)
	}
	if want := filepath.Join(v.Folder, "letters", "admiral", "002-shipwright.md"); second.Number != 2 || second.Path != want {
		t.Errorf("the second letter: %+v", second)
	}

	// Files that are not named as letters are none, and a letter that the
	// record does not know of keeps its number.
	for _, name := range []string{"notes.md", "007-Admiral.md", "008-admiral.md.tmp", "99999999999999999999-admiral.md"} {
		testkit.Write(t, filepath.Join(v.Inbox("shipwright"), name), "x")
	}
	testkit.Write(t, filepath.Join(v.Inbox("shipwright"), "009-user.md"), "x")
	if err := v.Reload(); err != nil || len(v.Letters) != 3 || v.Letters[2].From != "user" {
		t.Fatalf("letters: %+v, %v", v.Letters, err)
	}
	if got := post("surveyor", "admiral"); got.Number != 10 || v.Newest("surveyor") != 10 || v.Newest("shipwright") != 9 || v.Newest("governor") != 0 {
		t.Errorf("after one put there by hand: %+v", got)
	}

	// A folder that cannot be written takes no letter, and no number goes.
	if err := os.Chmod(v.Inbox("surveyor"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(v.Inbox("surveyor"), 0o755) })
	if _, err := v.Post("surveyor", "admiral", []byte("x")); err == nil {
		t.Error("a letter in a folder that cannot be written")
	}
	testkit.Write(t, filepath.Join(v.LettersDir(), "tester"), "a file where the inbox should be")
	if _, err := v.Post("tester", "admiral", []byte("x")); err == nil {
		t.Error("a letter in an inbox that cannot be made")
	}
	if got := post("shipwright", "admiral"); got.Number != 11 {
		t.Errorf("after letters that failed: %+v", got)
	}

	gone := Voyage{Folder: FolderOf(root, "2")}
	if err := gone.Reload(); err == nil {
		t.Error("reloaded a voyage that is not there")
	}
	if _, err := gone.LockAgent("surveyor"); err == nil {
		t.Error("locked an agent of a voyage that is not there")
	}
	if err := os.MkdirAll(gone.Folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := gone.LockAgent("surveyor"); err == nil {
		t.Error("locked an agent of a voyage without a record")
	}
}

// What an agent has read, has been told of and owes.
func TestReadToldAndOwes(t *testing.T) {
	v := Voyage{Name: "one", Folder: FolderOf(t.TempDir(), "1"), Agents: map[string]Agent{}}
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	post := func(to, from string) {
		t.Helper()
		if _, err := v.Post(to, from, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	read := func(number int) {
		t.Helper()
		if err := v.MarkRead("shipwright", number); err != nil {
			t.Fatal(err)
		}
	}
	is := func(when string, unread int, untold, owes bool) {
		t.Helper()
		if got := v.Unread("shipwright"); len(got) != unread || v.Untold("shipwright") != untold || v.Owes("shipwright") != owes {
			t.Errorf("%s: %d unread, untold %v, owes %v", when, len(got), v.Untold("shipwright"), v.Owes("shipwright"))
		}
	}
	is("before any letter", 0, false, false)
	post("shipwright", "admiral") // 1
	is("with a letter", 1, true, true)
	v.MarkTold("shipwright", 1, time.Now())
	if err := v.Change(func(v *Voyage) { v.MarkTold("shipwright", 1, time.Now()) }); err != nil {
		t.Fatal(err)
	}
	is("told of it", 1, false, true)
	read(1)
	is("having read it", 0, false, true)
	post("admiral", "shipwright") // 2
	is("having answered", 0, false, false)

	// Letters that cross: what it sent before it read the newest is no
	// answer to that one, though it has a higher number.
	post("shipwright", "admiral") // 3
	post("admiral", "shipwright") // 4
	is("with a new one", 1, true, true)
	read(3)
	is("having read the one that crossed its own", 0, false, true)
	post("admiral", "shipwright") // 5
	is("having answered that too", 0, false, false)

	// A letter that came while the inbox was printed stays unread, and
	// reading an older one again changes nothing.
	post("shipwright", "admiral") // 6
	post("shipwright", "admiral") // 7
	read(6)
	read(1)
	is("with one that came meanwhile", 1, true, true)
}

// Between roles no letter makes a debt and none settles one: a role owes the
// admiral, whoever else it writes to.
func TestOwesTheAdmiral(t *testing.T) {
	type step struct{ to, from string } // a letter, or without "to" the surveyor reads its inbox
	read := step{}
	for _, c := range []struct {
		when  string
		steps []step
		owes  bool
	}{
		{"it answers only another role", []step{{"surveyor", "admiral"}, read, {"mutineer", "surveyor"}}, true},
		{"it then writes to the admiral too", []step{{"surveyor", "admiral"}, read, {"mutineer", "surveyor"}, {"admiral", "surveyor"}}, false},
		{"it reads a role's note after its result", []step{{"surveyor", "admiral"}, read, {"admiral", "surveyor"}, {"surveyor", "mutineer"}, read}, false},
		{"it reads a role's note before its result", []step{{"surveyor", "admiral"}, read, {"surveyor", "mutineer"}, read}, true},
		{"it reads the task and a role's note in one go", []step{{"surveyor", "admiral"}, {"surveyor", "mutineer"}, read}, true},
		{"it has a role's note unread", []step{{"surveyor", "mutineer"}}, true},
		{"it has only read a role's note", []step{{"surveyor", "mutineer"}, read}, false},
		{"it has read the user's letter", []step{{"surveyor", User}, read}, true},
		{"it has read the governor's letter", []step{{"surveyor", "governor"}, read}, true},
		{"it has answered the governor alone", []step{{"surveyor", "governor"}, read, {"governor", "surveyor"}}, true},
	} {
		v := Voyage{Name: "one", Folder: FolderOf(t.TempDir(), "1"), Agents: map[string]Agent{}}
		if err := v.Save(); err != nil {
			t.Fatal(err)
		}
		for _, s := range c.steps {
			var err error
			if s == read {
				err = v.MarkRead("surveyor", v.Newest("surveyor"))
			} else {
				_, err = v.Post(s.to, s.from, []byte("x"))
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if got := v.Owes("surveyor"); got != c.owes {
			t.Errorf("%s: owes %v, want %v", c.when, got, c.owes)
		}
	}
}

// While one command sees to an agent another waits, and then sees what the
// first one recorded.
func TestLockAgent(t *testing.T) {
	v := Voyage{Name: "one", Folder: FolderOf(t.TempDir(), "1"), Agents: map[string]Agent{}}
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	other := v
	unlock, err := v.LockAgent("surveyor")
	if err != nil {
		t.Fatal(err)
	}
	seen := make(chan int)
	go func() {
		release, err := other.LockAgent("surveyor")
		if err != nil {
			t.Error(err)
			close(seen)
			return
		}
		release()
		seen <- other.PR
	}()
	// The voyage itself is not locked by it.
	if err := v.Change(func(v *Voyage) { v.PR = 7 }); err != nil {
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
	entries, err := os.ReadDir(v.Folder)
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
	for _, name := range []string{"voyage", "agent-surveyor"} {
		if !testkit.Exists(filepath.Join(v.Folder, "locks", name)) {
			t.Errorf("no lock %q", name)
		}
	}
}

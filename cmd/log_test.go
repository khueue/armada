package cmd

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/khueue/armada/internal/voyage"
)

// The log is the voyage's letters in the order they were written, whoever
// they are to, and then who wrote to whom. It marks none of them read.
func TestLog(t *testing.T) {
	dir, worktree := started(t, "one")
	says(t, "No letters.\n", worktree, "log")

	written := time.Date(2026, 12, 25, 20, 31, 0, 0, time.Local)
	post := func(to, from, text string) voyage.Letter {
		t.Helper()
		v := find(t, dir, "one")
		l, err := v.Post(to, from, []byte(text))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(l.Path, written, written); err != nil {
			t.Fatal(err)
		}
		return l
	}
	first := post("surveyor", "admiral", "\nLook at this.\n\nAll of it.\n")
	says(t, "--- Letter 1, 2026-12-25 20:31, from admiral to surveyor: "+first.Path+"\n\nLook at this.\n\nAll of it.\n\n1 letter:\n  1  admiral → surveyor\n", worktree, "log")

	post("mutineer", "surveyor", "Is it so?")
	post("surveyor", "mutineer", "It is.")
	post("mutineer", "surveyor", "Then I say so.")
	brief := `  1  2026-12-25 20:31  admiral → surveyor: Look at this.
  2  2026-12-25 20:31  surveyor → mutineer: Is it so?
  3  2026-12-25 20:31  mutineer → surveyor: It is.
  4  2026-12-25 20:31  surveyor → mutineer: Then I say so.
4 letters:
  2  surveyor → mutineer
  1  admiral → surveyor
  1  mutineer → surveyor
`
	says(t, brief, worktree, "log", "--brief")
	says(t, brief, dir, "log", "one", "--brief") // from the main checkout, by name
	if got := len(find(t, dir, "one").Unread("surveyor")); got != 2 {
		t.Errorf("the surveyor has %d unread letters after the log, want 2", got)
	}

	post("admiral", "scribe", strings.Repeat("a", 80)+"\nMore.")
	post("admiral", "scribe", strings.Repeat("b", 81))
	if out := must(t, worktree, "log", "--brief"); !strings.Contains(out, "scribe → admiral: "+strings.Repeat("a", 80)+"\n") || !strings.Contains(out, "scribe → admiral: "+strings.Repeat("b", 79)+"…\n") {
		t.Errorf("a brief log of long lines: %q", out)
	}

	refused(t, "is not a voyage's worktree: name the voyage, as in `armada log <voyage>`", dir, "log")
	refused(t, `no voyage "two"`, dir, "log", "two")
	// A folder in a letter's place cannot be read as one, whoever runs this.
	if err := errors.Join(os.Remove(first.Path), os.Mkdir(first.Path, 0o755)); err != nil {
		t.Fatal(err)
	}
	refused(t, "letter 1: ", worktree, "log")
}

// A log that follows prints each letter once, as it comes, and ends when the
// voyage is no longer open.
func TestLogFollows(t *testing.T) {
	dir, worktree := started(t, "one")
	v := find(t, dir, "one")
	if _, err := v.Post("surveyor", "admiral", []byte("One.")); err != nil {
		t.Fatal(err)
	}
	later := make(chan error, 1)
	go func() {
		time.Sleep(20 * time.Millisecond)
		_, err := v.Post("admiral", "surveyor", []byte("Two."))
		if err == nil {
			time.Sleep(20 * time.Millisecond)
			err = v.Change(func(v *voyage.Voyage) { v.State = voyage.Paused })
		}
		later <- err
	}()
	out := must(t, worktree, "log", "--brief", "--follow")
	if err := <-later; err != nil {
		t.Fatal(err)
	}
	day := time.Now().Format("2006-01-02")
	var lines []string
	for line := range strings.Lines(out) {
		// The time of day is whatever it is.
		if number, rest, ok := strings.Cut(line, "  "+day+" "); ok {
			line = number + rest[len("15:04"):]
		}
		lines = append(lines, line)
	}
	want := "  1  admiral → surveyor: One.\n  2  surveyor → admiral: Two.\n2 letters:\n  1  admiral → surveyor\n  1  surveyor → admiral\n"
	if got := strings.Join(lines, ""); got != want {
		t.Errorf("the log says %q, want %q", got, want)
	}
}

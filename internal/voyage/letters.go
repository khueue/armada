package voyage

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/khueue/armada/internal/atomicfile"
	"github.com/khueue/armada/internal/role"
)

// Letter is what one agent writes another: a file in the inbox of the one
// it is to. What it is, such as work to do, a question or a result, it says
// itself.
type Letter struct {
	// Number is the letter's place among all of the voyage's letters,
	// whoever they are to.
	Number int
	To     string
	From   string
	Path   string
}

// User is who a letter is from when no agent wrote it.
const User = "user"

// letterName is the name of a letter's file: its number and who wrote it.
var letterName = regexp.MustCompile(`^([0-9]+)-([a-z][a-z0-9-]*)\.md$`)

// LettersDir is the folder with the voyage's inboxes.
func (v Voyage) LettersDir() string {
	return filepath.Join(v.Folder, "letters")
}

// Inbox is the folder with the letters to the named agent.
func (v Voyage) Inbox(name string) string {
	return filepath.Join(v.LettersDir(), name)
}

// readLetters lists the voyage's letters, the oldest first. A file that is
// not named as a letter is none.
func (v Voyage) readLetters() ([]Letter, error) {
	files, err := filepath.Glob(filepath.Join(v.LettersDir(), "*", "*.md"))
	if err != nil {
		return nil, err
	}
	var letters []Letter
	for _, file := range files {
		parts := letterName.FindStringSubmatch(filepath.Base(file))
		if parts == nil {
			continue
		}
		number, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		letters = append(letters, Letter{Number: number, To: filepath.Base(filepath.Dir(file)), From: parts[2], Path: file})
	}
	slices.SortStableFunc(letters, func(a, b Letter) int { return a.Number - b.Number })
	return letters, nil
}

// Post puts a letter in the inbox of the one it is to. It takes the next
// number and puts the whole file in place while no other command changes
// the voyage, so letters are numbered in the order they can be read in.
func (v *Voyage) Post(to, from string, text []byte) (Letter, error) {
	var letter Letter
	err := v.TryChange(func(v *Voyage) error {
		number := v.Count + 1
		if n := len(v.Letters); n > 0 {
			number = max(number, v.Letters[n-1].Number+1)
		}
		letter = Letter{Number: number, To: to, From: from, Path: filepath.Join(v.Inbox(to), fmt.Sprintf("%03d-%s.md", number, from))}
		if err := os.MkdirAll(v.Inbox(to), 0o755); err != nil {
			return err
		}
		if err := atomicfile.Write(letter.Path, text); err != nil {
			return err
		}
		v.Count = number
		v.Letters = append(v.Letters, letter)
		return nil
	})
	return letter, err
}

// Unread lists the letters to the named agent that it has not read, the
// oldest first.
func (v Voyage) Unread(name string) []Letter {
	var unread []Letter
	for _, l := range v.Letters {
		if l.To == name && l.Number > v.Agents[name].Read {
			unread = append(unread, l)
		}
	}
	return unread
}

// Untold says whether the named agent has an unread letter that it has not
// been told of.
func (v Voyage) Untold(name string) bool {
	unread := v.Unread(name)
	return len(unread) > 0 && unread[len(unread)-1].Number > v.Agents[name].Told
}

// Owes says whether the named agent owes a letter: it has unread letters, or
// has sent none that settles it since it read the newest that asks for one.
// One that never got such a letter owes nothing.
func (v Voyage) Owes(name string) bool {
	if len(v.Unread(name)) > 0 {
		return true
	}
	a := v.Agents[name]
	return a.CountAtRead > 0 && !slices.ContainsFunc(v.Letters, func(l Letter) bool {
		return l.From == name && l.Number > a.CountAtRead && l.settles()
	})
}

// asks says whether the one the letter is to owes a letter once it has read
// it. What one role writes to another asks for none, or a closing note would
// leave its reader owing for ever.
func (l Letter) asks() bool {
	return !Directs(l.To) || !Directs(l.From) || l.From == User
}

// settles says whether the one who wrote the letter owes none after it. A
// role settles with the admiral: one that has only written to another role
// has not said what came of its work.
func (l Letter) settles() bool {
	return !Directs(l.From) || l.To == role.Admiral
}

// MarkRead records that the named agent has read its letters up to the one
// with the given number.
func (v *Voyage) MarkRead(name string, number int) error {
	return v.Change(func(v *Voyage) {
		a := v.Agents[name]
		if number > a.Read {
			if slices.ContainsFunc(v.Unread(name), func(l Letter) bool { return l.Number <= number && l.asks() }) {
				a.CountAtRead = v.Count
			}
			a.Read = number
			v.Agents[name] = a
		}
	})
}

// MarkTold records, in a Change, that the named agent has been told of its
// letters up to now.
func (v *Voyage) MarkTold(name string, number int, now time.Time) {
	a := v.Agents[name]
	a.Told, a.ToldAt = max(a.Told, number), now.UTC().Truncate(time.Second)
	v.Agents[name] = a
}

// Newest is the number of the newest letter to the named agent, or 0.
func (v Voyage) Newest(name string) int {
	for _, l := range slices.Backward(v.Letters) {
		if l.To == name {
			return l.Number
		}
	}
	return 0
}

// Directs says whether the named one is a role the admiral directs: neither
// the admiral nor the governor, whose sessions are the user's.
func Directs(name string) bool {
	return name != role.Admiral && name != role.Governor
}

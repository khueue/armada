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

// letterName is the name of a letter's file: its number and who wrote it.
var letterName = regexp.MustCompile(`^([0-9]+)-([a-z][a-z0-9-]*)\.md$`)

// LettersDir is the folder with the voyage's inboxes.
func (m Voyage) LettersDir() string {
	return filepath.Join(m.Folder, "letters")
}

// Inbox is the folder with the letters to the named agent.
func (m Voyage) Inbox(name string) string {
	return filepath.Join(m.LettersDir(), name)
}

// readLetters lists the voyage's letters, the oldest first. A file that is
// not named as a letter is none.
func (m Voyage) readLetters() ([]Letter, error) {
	files, err := filepath.Glob(filepath.Join(m.LettersDir(), "*", "*.md"))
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
func (m *Voyage) Post(to, from string, text []byte) (Letter, error) {
	var letter Letter
	err := m.TryChange(func(m *Voyage) error {
		number := m.Count + 1
		if n := len(m.Letters); n > 0 {
			number = max(number, m.Letters[n-1].Number+1)
		}
		letter = Letter{Number: number, To: to, From: from, Path: filepath.Join(m.Inbox(to), fmt.Sprintf("%03d-%s.md", number, from))}
		if err := os.MkdirAll(m.Inbox(to), 0o755); err != nil {
			return err
		}
		if err := atomicfile.Write(letter.Path, text); err != nil {
			return err
		}
		m.Count = number
		m.Letters = append(m.Letters, letter)
		return nil
	})
	return letter, err
}

// Unread lists the letters to the named agent that it has not read, the
// oldest first.
func (m Voyage) Unread(name string) []Letter {
	var unread []Letter
	for _, l := range m.Letters {
		if l.To == name && l.Number > m.Agents[name].Read {
			unread = append(unread, l)
		}
	}
	return unread
}

// Untold says whether the named agent has an unread letter that it has not
// been told of.
func (m Voyage) Untold(name string) bool {
	unread := m.Unread(name)
	return len(unread) > 0 && unread[len(unread)-1].Number > m.Agents[name].Told
}

// Owes says whether the named agent owes a letter: it has unread letters, or
// has sent none since it read its newest. One that never got a letter owes
// nothing.
func (m Voyage) Owes(name string) bool {
	if len(m.Unread(name)) > 0 {
		return true
	}
	a := m.Agents[name]
	return a.Read > 0 && !slices.ContainsFunc(m.Letters, func(l Letter) bool {
		return l.From == name && l.Number > a.CountAtRead
	})
}

// MarkRead records that the named agent has read its letters up to the one
// with the given number.
func (m *Voyage) MarkRead(name string, number int) error {
	return m.Change(func(m *Voyage) {
		a := m.Agents[name]
		if number > a.Read {
			a.Read, a.CountAtRead = number, m.Count
			m.Agents[name] = a
		}
	})
}

// MarkTold records, in a Change, that the named agent has been told of its
// letters up to now.
func (m *Voyage) MarkTold(name string, number int, now time.Time) {
	a := m.Agents[name]
	a.Told, a.ToldAt = max(a.Told, number), now.UTC().Truncate(time.Second)
	m.Agents[name] = a
}

// Newest is the number of the newest letter to the named agent, or 0.
func (m Voyage) Newest(name string) int {
	for _, l := range slices.Backward(m.Letters) {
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

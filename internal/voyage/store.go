package voyage

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/khueue/armada/internal/atomicfile"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/jsonfmt"
)

var validName = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)

// CheckName says what is wrong with a voyage's name, if anything.
func CheckName(name string) error {
	if !validName.MatchString(name) || strings.Contains(name, "..") {
		return fmt.Errorf("invalid voyage name %q: use letters, digits, \".\", \"_\" and \"-\", with \"/\" to group", name)
	}
	return nil
}

// FolderOf returns the folder of the voyage with the given id.
func FolderOf(root, id string) string {
	return filepath.Join(root, folder.Name, "voyages", id)
}

// Worktrees is the folder of Armada's worktrees, relative to the main
// checkout. Every worktree in it is Armada's.
var Worktrees = filepath.Join(folder.Name, "worktrees")

// WorktreeOf returns a voyage's worktree, relative to the main checkout.
func WorktreeOf(id string) string {
	return filepath.Join(Worktrees, id)
}

// WorktreePath returns where the voyage's worktree is.
func (m Voyage) WorktreePath(root string) string {
	return filepath.Join(root, m.Worktree)
}

// NewID returns an id for a voyage that starts now: the date and time to
// the second, with a letter added when that is taken.
func NewID(root string, now time.Time) string {
	id := now.Format("060102-150405")
	for _, suffix := range " abcdefghijklmnopqrstuvwxyz" {
		try := strings.TrimSpace(id + string(suffix))
		_, folder := os.Stat(FolderOf(root, try))
		_, worktree := os.Stat(filepath.Join(root, WorktreeOf(try)))
		if folder != nil && worktree != nil {
			return try
		}
	}
	return id + "-" + strconv.FormatInt(now.UnixNano(), 36)
}

// PlaceholderBranch is the branch of a voyage that has no name yet.
func PlaceholderBranch(id string) string {
	return "armada/" + id
}

// Unnamed says whether the voyage still goes by its id.
func (m Voyage) Unnamed() bool {
	return m.Name == m.ID
}

// NeedFleet says what to do in a repo that has not been set up, and nothing
// in one that has.
func NeedFleet(root string) error {
	if _, err := os.Stat(filepath.Join(root, folder.Name)); err != nil {
		return fmt.Errorf("no %s folder in %s: run \"armada init\" first", folder.Name, root)
	}
	return nil
}

// Load reads every voyage under root's .armada folder, sorted by name.
func Load(root string) ([]Voyage, error) {
	if err := NeedFleet(root); err != nil {
		return nil, err
	}
	base := filepath.Join(root, folder.Name)
	voyages := []Voyage{}
	files, err := filepath.Glob(filepath.Join(base, "voyages", "*", "voyage.json"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		v, err := read(file)
		if err != nil {
			return nil, err
		}
		voyages = append(voyages, v)
	}
	slices.SortFunc(voyages, func(a, b Voyage) int { return strings.Compare(a.Name, b.Name) })
	return voyages, nil
}

// read reads one voyage.json.
func read(file string) (Voyage, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Voyage{}, err
	}
	var v Voyage
	if err := json.Unmarshal(data, &v); err != nil {
		return Voyage{}, fmt.Errorf("%s: %w", file, err)
	}
	v.Folder = filepath.Dir(file)
	v.ID = filepath.Base(v.Folder)
	if v.Name == "" {
		v.Name = v.ID
	}
	if v.Agents == nil {
		v.Agents = map[string]Agent{}
	}
	if info, err := os.Stat(file); err == nil {
		v.Active = info.ModTime()
	}
	v.Letters, err = v.readLetters()
	return v, err
}

// Find loads the voyage with the given name.
func Find(root, name string) (Voyage, error) {
	voyages, err := Load(root)
	if err != nil {
		return Voyage{}, err
	}
	for _, m := range voyages {
		if m.Name == name {
			return m, nil
		}
	}
	return Voyage{}, fmt.Errorf("no voyage %q", name)
}

// ForWorktree loads the voyage whose worktree is the given folder.
func ForWorktree(root, worktree string) (Voyage, error) {
	voyages, err := Load(root)
	if err != nil {
		return Voyage{}, err
	}
	want := resolve(worktree)
	for _, m := range voyages {
		if resolve(m.WorktreePath(root)) == want {
			return m, nil
		}
	}
	return Voyage{}, fmt.Errorf("%s is not a voyage's worktree", worktree)
}

func resolve(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return filepath.Clean(path)
}

// Change changes the voyage's record and nothing that another command has
// written in it: it reads voyage.json again, makes the change and writes the
// file, while any other Change of the voyage waits. m is then the voyage as
// recorded. The change is made under the lock, so it must be quick: find out
// first what to write.
func (m *Voyage) Change(change func(*Voyage)) error {
	return m.update(func(m *Voyage) error {
		change(m)
		return nil
	})
}

// update is Change for a change that can fail. The record is then left as
// it was.
func (m *Voyage) update(change func(*Voyage) error) error {
	unlock, err := lock(filepath.Join(m.Folder, "locks", "voyage"))
	if err != nil {
		return err
	}
	defer unlock()
	now, err := read(filepath.Join(m.Folder, "voyage.json"))
	if err != nil {
		return err
	}
	if err := change(&now); err != nil {
		return err
	}
	if err := now.Save(); err != nil {
		return err
	}
	*m = now
	return nil
}

// LockAgent keeps every other command from starting, stopping or telling
// the named agent until unlock is called, however long that takes. m is
// then the voyage as recorded. Changes to the voyage do not wait for it.
func (m *Voyage) LockAgent(name string) (unlock func(), err error) {
	unlock, err = lock(filepath.Join(m.Folder, "locks", "agent-"+name))
	if err != nil {
		return nil, err
	}
	if err := m.Reload(); err != nil {
		unlock()
		return nil, err
	}
	return unlock, nil
}

// Reload reads the voyage again.
func (m *Voyage) Reload() error {
	now, err := read(filepath.Join(m.Folder, "voyage.json"))
	if err != nil {
		return err
	}
	*m = now
	return nil
}

// lock takes the lock that the file stands for, waiting for whoever has it.
// It makes the file's folder, but not the voyage's: a voyage that was deleted
// does not come back.
func lock(path string) (unlock func(), err error) {
	if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		if err == nil {
			// Closing lets go of the lock, as the end of the process does.
			return func() { file.Close() }, nil
		}
		if !errors.Is(err, syscall.EINTR) {
			file.Close()
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
}

// Save writes voyage.json whole, replacing it in one step. It is for a new
// voyage: one that is there already is changed with Change.
func (m Voyage) Save() error {
	if err := os.MkdirAll(m.LettersDir(), 0o755); err != nil {
		return err
	}
	data, err := jsonfmt.Marshal(m)
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(m.Folder, "voyage.json"), data)
}

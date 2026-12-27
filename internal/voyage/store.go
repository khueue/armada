package voyage

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/jsonfmt"
	"github.com/khueue/armada/internal/lock"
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

// WorktreeOf returns a new voyage's worktree, relative to the main checkout:
// the folder worktree in the voyage's folder. voyage.json records the path,
// and that is where a voyage's worktree is, wherever it points.
func WorktreeOf(id string) string {
	return filepath.Join(folder.Name, "voyages", id, "worktree")
}

// IsWorktree says whether rel, relative to the main checkout, is where
// Armada puts a voyage's worktree.
func IsWorktree(rel string) bool {
	rel = filepath.Clean(rel)
	return rel == WorktreeOf(filepath.Base(filepath.Dir(rel)))
}

// WorktreePath returns where the voyage's worktree is.
func (v Voyage) WorktreePath(root string) string {
	return filepath.Join(root, v.Worktree)
}

// NewID returns an id for a voyage that starts now, which no voyage's folder
// has.
func NewID(root string, now time.Time) string {
	return folder.NewID(now, func(id string) bool {
		_, err := os.Stat(FolderOf(root, id))
		return err == nil
	})
}

// PlaceholderBranch is the branch of a voyage that has no name yet.
func PlaceholderBranch(id string) string {
	return "armada/" + id
}

// Unnamed says whether the voyage still goes by its id.
func (v Voyage) Unnamed() bool {
	return v.Name == v.ID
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
	if v.State == "" {
		v.State = Open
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
	for _, v := range voyages {
		if v.Name == name {
			return v, nil
		}
	}
	return Voyage{}, fmt.Errorf("no voyage %q", name)
}

// Hold finds the voyage with the given name for a step of its life, and keeps
// every other command from taking one with it until release is called: a step is
// more than one change, and two at once could leave an open voyage without its
// worktree. A step takes seconds, so when another command is at one Hold does
// not wait: it says so. The voyage is as recorded once no other is.
func Hold(root, name string) (v Voyage, release func(), err error) {
	v, err = Find(root, name)
	if err != nil {
		return v, nil, err
	}
	release, err = v.hold()
	if err == nil {
		if err = v.Reload(); err != nil {
			release()
		}
	}
	switch {
	case errors.Is(err, lock.ErrTaken):
		err = fmt.Errorf("another command is starting, pausing, resuming, archiving, forgetting or deleting voyage %s: try again when it is done", name)
	case errors.Is(err, os.ErrNotExist):
		err = fmt.Errorf("no voyage %q", name) // deleted since it was found
	}
	if err != nil {
		return v, nil, err
	}
	return v, release, nil
}

// hold takes the lock that Hold holds, or gives lock.ErrTaken.
func (v Voyage) hold() (release func(), err error) {
	return lock.Try(filepath.Join(v.Folder, "locks", "step"))
}

// Create writes the record of a new voyage, and holds the voyage as Hold does
// until release is called: a voyage is not ready for a step before its admiral
// has started.
func (v Voyage) Create() (release func(), err error) {
	if err := os.MkdirAll(v.Folder, 0o755); err != nil {
		return nil, err
	}
	release, err = v.hold()
	if err != nil {
		return nil, err
	}
	if err := v.Save(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// ForWorktree loads the voyage whose worktree is the given folder.
func ForWorktree(root, worktree string) (Voyage, error) {
	voyages, err := Load(root)
	if err != nil {
		return Voyage{}, err
	}
	want := resolve(worktree)
	for _, v := range voyages {
		if resolve(v.WorktreePath(root)) == want {
			return v, nil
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
// file, while any other Change of the voyage waits. v is then the voyage as
// recorded. The change is made under the lock, so it must be quick: find out
// first what to write.
func (v *Voyage) Change(change func(*Voyage)) error {
	return v.TryChange(func(v *Voyage) error {
		change(v)
		return nil
	})
}

// TryChange is Change for a change that can fail. The record is then left as
// it was.
func (v *Voyage) TryChange(change func(*Voyage) error) error {
	unlock, err := lock.Take(filepath.Join(v.Folder, "locks", "voyage"))
	if err != nil {
		return err
	}
	defer unlock()
	now, err := read(filepath.Join(v.Folder, "voyage.json"))
	if err != nil {
		return err
	}
	if err := change(&now); err != nil {
		return err
	}
	if err := now.Save(); err != nil {
		return err
	}
	*v = now
	return nil
}

// LockAgent keeps every other command from starting, stopping or telling
// the named agent until unlock is called, however long that takes. v is
// then the voyage as recorded. Changes to the voyage do not wait for it.
func (v *Voyage) LockAgent(name string) (unlock func(), err error) {
	unlock, err = lock.Take(filepath.Join(v.Folder, "locks", "agent-"+name))
	if err != nil {
		return nil, err
	}
	if err := v.Reload(); err != nil {
		unlock()
		return nil, err
	}
	return unlock, nil
}

// Reload reads the voyage again.
func (v *Voyage) Reload() error {
	now, err := read(filepath.Join(v.Folder, "voyage.json"))
	if err != nil {
		return err
	}
	*v = now
	return nil
}

// Save writes voyage.json whole, replacing it in one step. It is for a new
// voyage: one that is there already is changed with Change.
func (v Voyage) Save() error {
	if err := os.MkdirAll(v.LettersDir(), 0o755); err != nil {
		return err
	}
	return jsonfmt.Write(filepath.Join(v.Folder, "voyage.json"), v)
}

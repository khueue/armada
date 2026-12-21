package voyage

import (
	"encoding/json/v2"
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

// OldWorktrees is the folder where older voyages have their worktrees,
// relative to the main checkout. Every worktree in it is Armada's.
var OldWorktrees = filepath.Join(folder.Name, "worktrees")

// WorktreeOf returns a new voyage's worktree, relative to the main checkout:
// the folder worktree in the voyage's folder. An older voyage's is
// OldWorktreeOf, and voyage.json records which.
func WorktreeOf(id string) string {
	return filepath.Join(folder.Name, "voyages", id, "worktree")
}

// OldWorktreeOf returns where an older voyage's worktree is, relative to
// the main checkout.
func OldWorktreeOf(id string) string {
	return filepath.Join(OldWorktrees, id)
}

// IsWorktree says whether rel, relative to the main checkout, is where
// Armada puts a voyage's worktree, now or before.
func IsWorktree(rel string) bool {
	rel = filepath.Clean(rel)
	return filepath.Dir(rel) == OldWorktrees || rel == WorktreeOf(filepath.Base(filepath.Dir(rel)))
}

// WorktreePath returns where the voyage's worktree is, or "" for a voyage
// that has none, as a quick one: an empty path is no folder, and above all
// not the main checkout.
func (v Voyage) WorktreePath(root string) string {
	if v.Worktree == "" {
		return ""
	}
	return filepath.Join(root, v.Worktree)
}

// NewID returns an id for a voyage that starts now, which neither a voyage
// nor a worktree that one left behind in OldWorktrees has. A worktree in a
// voyage's folder has the folder too.
func NewID(root string, now time.Time) string {
	return folder.NewID(now, func(id string) bool {
		_, voyage := os.Stat(FolderOf(root, id))
		_, worktree := os.Stat(filepath.Join(root, OldWorktreeOf(id)))
		return voyage == nil || worktree == nil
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
	// A stopgap, to go when the upgrader comes: a voyage.json from before
	// State says "closed" instead. Such a voyage is paused while its
	// worktree is there, and archived when it is gone. "closed" is not
	// written again: the next change writes State in its place.
	if v.State == "" {
		v.State = Open
		if v.Closed {
			v.fromClosed = true
			v.State = Archived
			if _, err := os.Stat(v.WorktreePath(filepath.Dir(filepath.Dir(filepath.Dir(v.Folder))))); err == nil {
				v.State = Paused
			}
		}
	}
	v.Closed = false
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

// ForWorktree loads the voyage whose worktree is the given folder. A voyage
// without a worktree is none's, so the main checkout is no voyage's.
func ForWorktree(root, worktree string) (Voyage, error) {
	voyages, err := Load(root)
	if err != nil {
		return Voyage{}, err
	}
	want := resolve(worktree)
	for _, v := range voyages {
		if v.Worktree != "" && resolve(v.WorktreePath(root)) == want {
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

// KeepState writes the state of a voyage whose voyage.json says "closed",
// as read from whether its worktree is there, so that a step that makes or
// removes the worktree does not change the state it read. Part of the
// stopgap in read, to go with it.
func (v *Voyage) KeepState() error {
	if !v.fromClosed {
		return nil
	}
	return v.Change(func(*Voyage) {})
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

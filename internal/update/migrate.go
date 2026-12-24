package update

import (
	"os"
	"path/filepath"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/jsonfmt"
)

// firstRecordFile is where the first layout has the record: at the folder's
// top, as it had everything that is now in internal/.
func firstRecordFile(root string) string {
	return filepath.Join(root, folder.Name, "armada.json")
}

// Migrate gives the repo's folder this build's layout, and says whether it
// had an older one. It refuses a folder that a newer build has changed, and
// leaves a repo without a folder without one.
//
// Each step can be done twice, and the record moves last. So a migration
// that was cut short leaves a folder of the first layout, and the next one
// finishes it. Only what Armada made is moved, by name.
//
// It looks before it takes the lock, as the screen calls it at every start: a
// folder that needs no move is not written to, and may be one that cannot be.
func Migrate(root string) (moved bool, err error) {
	rec, _, err := Load(root)
	if err != nil {
		return false, err
	}
	if rec.Layout >= Layout {
		return false, Check(root)
	}
	unlock, err := takeLock(root)
	if err != nil {
		return false, err
	}
	defer unlock()
	return migrate(root)
}

// migrate is Migrate for one that has the lock.
func migrate(root string) (moved bool, err error) {
	rec, _, err := Load(root)
	if err != nil {
		return false, err
	}
	if rec.Layout >= Layout {
		return false, Check(root)
	}
	top, internal := filepath.Join(root, folder.Name), folder.Internal(root)
	rec.Layout = Layout
	for _, step := range []func() error{
		func() error { return moveAll(filepath.Join(top, "defaults"), DefaultsDir(root)) },
		func() error { return moveAll(filepath.Join(top, "updates"), filepath.Join(internal, "updates")) },
		func() error {
			return move(filepath.Join(top, "governor.json"), filepath.Join(internal, "governor.json"))
		},
		func() error { return os.RemoveAll(filepath.Join(top, "locks")) },
		func() error { return ignore(root) },
		// The record gets its new number where it stands, and then moves:
		// the folder never has two.
		func() error { return jsonfmt.Write(firstRecordFile(root), rec) },
		func() error { return move(firstRecordFile(root), recordFile(root)) },
	} {
		if err := step(); err != nil {
			return false, err
		}
	}
	return true, nil
}

// ignore has git ignore the repo's folder, by a .gitignore inside it, unless
// it has one: that one is the user's.
func ignore(root string) error {
	file := filepath.Join(root, folder.Name, ".gitignore")
	if _, err := os.Lstat(file); err == nil {
		return nil
	}
	return os.WriteFile(file, []byte("*\n"), 0o644)
}

// move moves a file. One that is not there has been moved before, or never
// was.
func move(from, to string) error {
	if err := os.Rename(from, to); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// moveAll moves what a folder holds into another, and removes it. The other
// may hold some of it already, from a migration that was cut short.
func moveAll(from, to string) error {
	entries, err := os.ReadDir(from)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		if err := move(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
			return err
		}
	}
	return os.Remove(from)
}

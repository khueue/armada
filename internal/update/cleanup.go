package update

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/role"
)

// keptUpdates is how many updates the folder keeps the files of.
const keptUpdates = 10

// cleanUp removes what the folder no longer needs of earlier builds, for one
// that has the lock: the oldest updates, and the defaults that nothing names any
// more. Nothing can bring those back, so it first finds all that is needed, and
// when it cannot read a part of that it removes nothing. It takes only what
// Armada made, by name.
func cleanUp(root string) error {
	rec, _, err := Load(root)
	if err != nil {
		return err
	}
	var unread Report
	if rec.Unread != nil {
		unread = *rec.Unread
	}

	updates := updatesDir(root)
	ids, err := named(updates, func(e os.DirEntry) bool { return e.IsDir() && folder.IsID(e.Name()) })
	if err != nil {
		return err
	}
	// An id is a time, so the newest are the last by name. The update that the
	// user has not read stays, whatever its age.
	old := ids[:max(len(ids)-keptUpdates, 0)]
	old = slices.DeleteFunc(slices.Clone(old), func(id string) bool { return id == unread.ID })

	// A default is needed when it is this build's, when a role file follows it,
	// also one that waits for the user, when the news names it, and when a file
	// kept from an update follows it.
	needed := map[string]bool{}
	for _, name := range role.Defaults() {
		text, _ := role.Default(name)
		needed[role.Hash(text)] = true
	}
	for _, e := range unread.Entries {
		needed[e.From], needed[e.To] = true, true
	}
	followers := []string{role.Dir(root)}
	for _, id := range ids {
		if !slices.Contains(old, id) {
			followers = append(followers, Before(root, id))
		}
	}
	for _, dir := range followers {
		if err := addMarks(needed, dir); err != nil {
			return err
		}
	}
	defaults, err := named(DefaultsDir(root), func(e os.DirEntry) bool {
		mark, ok := strings.CutSuffix(e.Name(), ".md")
		return ok && e.Type().IsRegular() && role.IsMark(mark) && !needed[mark]
	})
	if err != nil {
		return err
	}

	for _, id := range old {
		if err := os.RemoveAll(filepath.Join(updates, id)); err != nil {
			return err
		}
	}
	for _, name := range defaults {
		if err := os.Remove(filepath.Join(DefaultsDir(root), name)); err != nil {
			return err
		}
	}
	return nil
}

// addMarks adds the marks of the role files in dir to marks.
func addMarks(marks map[string]bool, dir string) error {
	files, err := named(dir, func(e os.DirEntry) bool { return strings.HasSuffix(e.Name(), ".md") })
	if err != nil {
		return err
	}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("finding the defaults in use: %w", err)
		}
		_, mark := role.Unmark(string(data))
		marks[mark] = true
	}
	return nil
}

// named returns the names of what dir holds that is picked, sorted, and none
// when there is no such folder.
func named(dir string, picked func(os.DirEntry) bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if picked(e) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

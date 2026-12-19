package update

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/khueue/armada/internal/role"
)

// This file is a stopgap, to go when the upgrader comes: with it go the
// call in Run, the Was field of an entry and what reads it.

// renames maps the new name of a role Armada comes with to its old one.
var renames = map[string]string{
	"mutineer":   "challenger",
	"shipwright": "implementor",
	"surveyor":   "reviewer",
}

// rename moves what the repo has of a renamed default from its old name to
// its new one, before the update looks at the role: the new name is the old
// role under another name. When the repo was offered the old default and
// never the new one, the marks move to the new name, and a role file with a
// mark moves with them, kept as it was in before under its old name. A file
// without a mark is the user's and stays where it is: the marks stay too,
// so the new default is written beside it as a role new to the repo. When
// the new name has a file already, nothing moves.
//
// It returns the roles it moved a file to, by new name, with the old name,
// and says whether the record changed and whether a file was kept.
func rename(root string, rec Record, before string) (moved map[string]string, changed, kept bool, err error) {
	moved = map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(renames)) {
		old := renames[name]
		if len(rec.Defaults[old]) == 0 || len(rec.Defaults[name]) > 0 {
			continue
		}
		if _, err := os.Stat(role.File(root, name)); !os.IsNotExist(err) {
			if err != nil {
				return moved, changed, kept, err
			}
			continue
		}
		data, err := os.ReadFile(role.File(root, old))
		switch {
		case os.IsNotExist(err):
			// Deleted by the user: the new name counts as offered, so it
			// stays deleted.
		case err != nil:
			return moved, changed, kept, err
		default:
			if _, mark := role.Unmark(string(data)); mark == "" {
				continue
			}
			if err := errors.Join(os.MkdirAll(before, 0o755), os.WriteFile(filepath.Join(before, old+".md"), data, 0o644)); err != nil {
				return moved, changed, kept, err
			}
			kept = true
			if err := os.Rename(role.File(root, old), role.File(root, name)); err != nil {
				return moved, changed, kept, err
			}
			moved[name] = old
		}
		rec.Defaults[name] = rec.Defaults[old]
		delete(rec.Defaults, old)
		changed = true
	}
	return moved, changed, kept, nil
}

// Package update brings a repo's .armada folder up to what the running
// build expects: the role files Armada comes with, and the folder's layout.
//
// A role file that Armada wrote carries a mark, the hash of the default it
// started from, and the folder keeps every default it has been offered. So
// a new default replaces a file the user never changed, is merged into one
// they did change, and leaves alone one that has no mark, which is theirs.
package update

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/jsonfmt"
	"github.com/khueue/armada/internal/lock"
	"github.com/khueue/armada/internal/role"
)

// Layout is the layout of .armada that this build reads and writes. It
// goes up when a build must change what is there before it can use it.
const Layout = 2

// What an update did to a role file, or found it could not do.
const (
	Written  = "written"  // the repo did not have the file: a role new to it, or one asked for again
	Replaced = "replaced" // never changed by the user: the new default took its place
	Merged   = "merged"   // changed by the user: the new default's changes were merged in
	Conflict = "conflict" // changed by the user where the default changed too: left as it is
	Unknown  = "unknown"  // marked with a default the repo has no copy of: left as it is
)

// Entry is what an update did to one role file.
type Entry struct {
	Role   string `json:"role"`
	Action string `json:"action"`
	From   string `json:"from,omitempty"` // the mark the file had
	To     string `json:"to,omitempty"`   // the mark of the build's default
}

// Report is what one update did.
type Report struct {
	// ID names the folder under .armada/internal/updates that holds the files
	// as they were. It is empty when none changed.
	ID      string  `json:"id,omitempty"`
	Entries []Entry `json:"entries,omitempty"`
	// SetUp is set when the folder had no role files: the entries are
	// then a first set-up, which is no news to anyone.
	SetUp bool `json:"-"`
}

// Record is what Armada notes about a repo's folder, in armada.json.
type Record struct {
	// Layout is the layout the folder has.
	Layout int `json:"layout"`
	// Version is the build that last set the folder up or updated it.
	Version string `json:"version,omitempty"`
	// Defaults lists, for each role Armada comes with, the marks of the
	// defaults this repo has been offered, oldest first.
	Defaults map[string][]string `json:"defaults,omitempty"`
	// Unread is the last update that changed role files, until the user
	// has gone through it or put it away.
	Unread *Report `json:"unread,omitzero"`
}

// DefaultsDir returns where the folder keeps the defaults of the role files
// it has been offered.
func DefaultsDir(root string) string {
	return filepath.Join(folder.Internal(root), "defaults", "roles")
}

// Original returns where the folder keeps the default with the given mark.
func Original(root, mark string) string {
	return filepath.Join(DefaultsDir(root), mark+".md")
}

// Before returns where the folder keeps the role files that an update
// changed, as they were.
func Before(root, id string) string {
	return filepath.Join(folder.Internal(root), "updates", id, "before")
}

func recordFile(root string) string {
	return filepath.Join(folder.Internal(root), "armada.json")
}

// Load reads the folder's record, and says whether it has one. Where the
// record stands tells the first layout from the later ones, whatever it says
// itself: see Migrate. A folder without a record has this build's layout.
func Load(root string) (Record, bool, error) {
	rec := Record{Layout: Layout, Defaults: map[string][]string{}}
	file := recordFile(root)
	data, err := os.ReadFile(file)
	first := os.IsNotExist(err)
	if first {
		file = firstRecordFile(root)
		data, err = os.ReadFile(file)
	}
	if os.IsNotExist(err) {
		return rec, false, nil
	}
	if err != nil {
		return rec, false, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, false, fmt.Errorf("%s: %w", file, err)
	}
	if first {
		rec.Layout = 1
	}
	if rec.Defaults == nil {
		rec.Defaults = map[string][]string{}
	}
	return rec, true, nil
}

// hasFolder says whether there is anything at the folder's place.
func hasFolder(root string) bool {
	_, err := os.Lstat(filepath.Join(root, folder.Name))
	return !os.IsNotExist(err)
}

// takeLock has those that change the record, the layout or the role files take
// turns: the screen and "armada init" may start at the same moment. Whoever has
// it loads the record anew, as the one before may have changed it. A folder that
// a newer build has changed is refused before the lock is made in it. The lock is
// in internal/, which a migration leaves in place, and makes that folder. Nobody
// takes it twice: they would wait for themselves.
func takeLock(root string) (unlock func(), err error) {
	if rec, _, err := Load(root); err != nil {
		return nil, err
	} else if rec.Layout > Layout {
		return nil, Check(root)
	}
	if err := os.MkdirAll(folder.Internal(root), 0o755); err != nil {
		return nil, err
	}
	return lock.Take(filepath.Join(folder.Internal(root), "locks", "update"))
}

func (rec Record) save(root string) error {
	return jsonfmt.Write(recordFile(root), rec)
}

// Check says what keeps this build from using the repo's folder: a newer
// build has given it a layout this one does not know, or it still has an
// older one, which only Migrate changes.
func Check(root string) error {
	rec, _, err := Load(root)
	if err != nil {
		return err
	}
	if rec.Layout > Layout {
		return fmt.Errorf("%s was written by a newer Armada (%s, layout %d) than this one (layout %d): install the newer build",
			filepath.Join(root, folder.Name), rec.Version, rec.Layout, Layout)
	}
	if rec.Layout < Layout {
		return fmt.Errorf("`%s/` has an older layout. The user must start `armada`, or run `armada init`, to move it. An agent stops here and tells the user", folder.Name)
	}
	return nil
}

// Read notes that the user has gone through the last update, or put it
// away.
func Read(root string) error {
	if !hasFolder(root) {
		return nil
	}
	unlock, err := takeLock(root)
	if err != nil {
		return err
	}
	defer unlock()
	rec, has, err := Load(root)
	if err != nil || !has || rec.Unread == nil {
		return err
	}
	rec.Unread = nil
	return rec.save(root)
}

// SetUp gives the repo its folder, with the role files Armada comes with, and
// has git ignore it. A folder that is there gets this build's layout, and moved
// says whether it had an older one, and then the update that Run does, with the
// defaults that the user deleted. All of it is done under one lock.
func SetUp(root, build string) (moved bool, report Report, err error) {
	unlock, err := takeLock(root)
	if err != nil {
		return false, Report{}, err
	}
	defer unlock()
	if moved, err = migrate(root); err != nil {
		return moved, Report{}, err
	}
	if err := os.MkdirAll(filepath.Join(root, folder.Name, "voyages"), 0o755); err != nil {
		return moved, Report{}, err
	}
	if err := ignore(root); err != nil {
		return moved, Report{}, err
	}
	report, err = run(root, build, true)
	return moved, report, err
}

// Run brings the role files of the repo's folder up to the build's
// defaults, and returns what it did. build is the build's version, for the
// record. With restore it writes a default again that the user has deleted:
// that is for when they ask for it, and not for an update that runs by
// itself.
//
// A folder with no role files gets them all, and that is a set-up, not an
// update: it is no news. Otherwise the files that change are kept as they
// were, and the record holds what was done until the user has read it.
func Run(root, build string, restore bool) (Report, error) {
	unlock, err := takeLock(root)
	if err != nil {
		return Report{}, err
	}
	defer unlock()
	return run(root, build, restore)
}

// run is Run for one that has the lock.
func run(root, build string, restore bool) (Report, error) {
	rec, had, err := Load(root)
	if err != nil {
		return Report{}, err
	}
	if rec.Layout != Layout {
		return Report{}, Check(root)
	}
	report := Report{ID: folder.NewID(time.Now(), func(id string) bool {
		_, err := os.Stat(Before(root, id))
		return err == nil
	})}
	_, statErr := os.Stat(role.Dir(root))
	report.SetUp = os.IsNotExist(statErr)
	for _, dir := range []string{role.Dir(root), DefaultsDir(root)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Report{}, err
		}
	}

	changed, kept := false, false // the record, and a file as it was
	for _, name := range role.Defaults() {
		fresh, _ := role.Default(name)
		to := role.Hash(fresh)
		if err := keep(Original(root, to), fresh); err != nil {
			return report, err
		}
		offered := rec.Defaults[name]
		// A build whose default this repo has had and left behind is the
		// older one: a newer build has been here, and its file stays.
		if slices.Contains(offered, to) && offered[len(offered)-1] != to {
			continue
		}
		if !slices.Contains(offered, to) {
			rec.Defaults[name] = append(offered, to)
			changed = true
		}

		file := role.File(root, name)
		data, err := os.ReadFile(file)
		entry := Entry{Role: name, To: to}
		text := "" // what the file becomes, when it changes
		switch {
		case os.IsNotExist(err):
			// A default the repo was offered and no longer has is one the
			// user deleted.
			if len(offered) > 0 && !restore {
				continue
			}
			entry.Action, text = Written, role.Mark(fresh)
		case err != nil:
			return report, err
		default:
			rest, mark := role.Unmark(string(data))
			entry.From = mark
			switch {
			case mark == "" || mark == to:
				continue // the user's own, or up to date
			case role.Unchanged(string(data)):
				entry.Action, text = Replaced, role.Mark(fresh)
			default:
				original, err := os.ReadFile(Original(root, mark))
				if err != nil {
					entry.Action = Unknown
					break
				}
				merged, clean, err := git.MergeFile(rest, string(original), fresh)
				switch {
				case err != nil:
					return report, err
				case !clean:
					entry.Action = Conflict
				default:
					entry.Action, text = Merged, role.MarkAs(merged, to)
				}
			}
		}
		if text != "" {
			if data != nil {
				before := Before(root, report.ID)
				if err := errors.Join(os.MkdirAll(before, 0o755), os.WriteFile(filepath.Join(before, name+".md"), data, 0o644)); err != nil {
					return report, err
				}
				kept = true
			}
			if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
				return report, err
			}
		}
		report.Entries = append(report.Entries, entry)
	}

	if !kept {
		report.ID = ""
	}
	news := !report.SetUp && slices.ContainsFunc(report.Entries, Entry.Changes)
	if news {
		// What waits for the user is found again at every run, so only
		// what was done is held for them to read.
		unread := Report{ID: report.ID}
		for _, e := range report.Entries {
			if e.Changes() {
				unread.Entries = append(unread.Entries, e)
			}
		}
		rec.Unread = &unread
	}
	if !had || changed || news {
		rec.Layout, rec.Version = Layout, build
		if err := rec.save(root); err != nil {
			return report, err
		}
	}
	return report, nil
}

// keep writes a default to the folder's copies unless it is there.
func keep(file, text string) error {
	if _, err := os.Stat(file); err == nil {
		return nil
	}
	return os.WriteFile(file, []byte(text), 0o644)
}

// Changes says whether the entry is something the update did, and not
// something that waits for the user.
func (e Entry) Changes() bool {
	return e.Action != Conflict && e.Action != Unknown
}

// Waiting returns the entries of files that wait for the user.
func (r Report) Waiting() []Entry {
	var waiting []Entry
	for _, e := range r.Entries {
		if !e.Changes() {
			waiting = append(waiting, e)
		}
	}
	return waiting
}

// Line says in a sentence or two what the entries are, for the user to
// read at a glance. It is "" for none.
func Line(entries []Entry) string {
	by := map[string][]string{}
	for _, e := range entries {
		by[e.Action] = append(by[e.Action], e.Role+".md")
	}
	var did []string
	for _, part := range []struct{ action, one, many string }{
		{Written, "wrote %s", "wrote %s"},
		{Replaced, "replaced %s with its new default", "replaced %s with their new defaults"},
		{Merged, "merged a new default into %s", "merged new defaults into %s"},
	} {
		if files := by[part.action]; len(files) > 0 {
			did = append(did, fmt.Sprintf(pick(len(files), part.one, part.many), List(files)))
		}
	}
	var said []string
	if len(did) > 0 {
		said = append(said, "This build of Armada "+List(did)+".")
	}
	for _, part := range []struct{ action, one, many string }{
		{Conflict, "%s has a new default that does not merge with your changes.", "%s have new defaults that do not merge with your changes."},
		{Unknown, "%s is marked with a default this repo has no copy of.", "%s are marked with defaults this repo has no copy of."},
	} {
		if files := by[part.action]; len(files) > 0 {
			said = append(said, fmt.Sprintf(pick(len(files), part.one, part.many), List(files)))
		}
	}
	return strings.Join(said, " ")
}

func pick(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// List joins the items as a sentence does: "a, b and c".
func List(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

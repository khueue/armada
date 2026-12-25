// Package update brings a repo's .armada folder up to what the running
// build expects: the folder's layout, and the role files Armada comes with. It
// then clears out what nothing in the folder needs any more.
//
// A role file that Armada wrote carries a mark, the hash of the default it
// started from, and the folder keeps the defaults that its files follow. So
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

	"github.com/khueue/armada/internal/atomicfile"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/jsonfmt"
	"github.com/khueue/armada/internal/lock"
	"github.com/khueue/armada/internal/role"
)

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
	ID string `json:"id,omitempty"`
	// Moves is what the steps to a new layout said, a sentence each.
	Moves   []string `json:"moves,omitempty"`
	Entries []Entry  `json:"entries,omitempty"`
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
	// Unread is what the user has not gone through or put away: the last
	// update that changed role files, and every move to a new layout.
	Unread *Report `json:"unread,omitzero"`
}

// DefaultsDir returns where the folder keeps the defaults it has been offered,
// those that something in it still names.
func DefaultsDir(root string) string {
	return filepath.Join(folder.Internal(root), "defaults", "roles")
}

// Original returns where the folder keeps the default with the given mark.
func Original(root, mark string) string {
	return filepath.Join(DefaultsDir(root), mark+".md")
}

// Before returns where the folder keeps the role files that an update
// changed, as they were. The newest updates have theirs: see cleanUp.
func Before(root, id string) string {
	return filepath.Join(updatesDir(root), id, "before")
}

func updatesDir(root string) string {
	return filepath.Join(folder.Internal(root), "updates")
}

func recordFile(root string) string {
	return filepath.Join(folder.Internal(root), "armada.json")
}

// head is what a build must know of a record before it can read the rest. Every
// layout has these two in the same way, and nothing else is sure to be in an
// older or a newer one as this build knows it.
type head struct {
	Layout  int    `json:"layout"`
	Version string `json:"version"`
}

// headOf reads the head of the folder's record, and nothing else of it. The
// first layout had the record at the folder's top, as it had everything that is
// now in internal/, so one that stands there is of that layout, whatever it says
// itself. A folder without a record has this build's layout.
func headOf(root string) (head, error) {
	h := head{Layout: Layout}
	first := filepath.Join(root, folder.Name, "armada.json")
	for _, file := range []string{recordFile(root), first} {
		data, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return h, err
		}
		if err := json.Unmarshal(data, &h); err != nil {
			return h, fmt.Errorf("%s: %w", file, err)
		}
		if file == first {
			h.Layout = 1
		}
		break
	}
	return h, nil
}

// Load reads the folder's record, and says whether it has one. A folder that
// has another layout than this build's is refused, as Check does.
func Load(root string) (Record, bool, error) {
	rec := Record{Layout: Layout, Defaults: map[string][]string{}}
	if err := Check(root); err != nil {
		return rec, false, err
	}
	data, err := os.ReadFile(recordFile(root))
	if os.IsNotExist(err) {
		return rec, false, nil
	}
	if err != nil {
		return rec, false, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, false, fmt.Errorf("%s: %w", recordFile(root), err)
	}
	if rec.Defaults == nil {
		rec.Defaults = map[string][]string{}
	}
	return rec, true, nil
}

// hasFolder says whether there is anything at the folder's place.
func hasFolder(root string) bool {
	_, err := os.Stat(filepath.Join(root, folder.Name))
	return !os.IsNotExist(err)
}

// takeLock has those that change the record, the layout or the role files take
// turns: the screen and "armada init" may start at the same moment. Whoever has
// it reads the record anew, as the one before may have changed it. A folder that
// a newer build has changed is refused before the lock is made in it. The lock is
// in internal/, which every step leaves in place, and makes that folder. Nobody
// takes it twice: they would wait for themselves.
func takeLock(root string) (unlock func(), err error) {
	h, err := headOf(root)
	if err != nil {
		return nil, err
	}
	if h.Layout > Layout {
		return nil, h.check(root)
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
// older one, which only Run changes.
func Check(root string) error {
	h, err := headOf(root)
	if err != nil {
		return err
	}
	return h.check(root)
}

func (h head) check(root string) error {
	if h.Layout > Layout {
		return fmt.Errorf("%s was written by a newer Armada (%s, layout %d) than this one (layout %d): install the newer build",
			filepath.Join(root, folder.Name), h.Version, h.Layout, Layout)
	}
	if h.Layout < Layout {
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

// Run is the upgrader: the one way in for all that a build brings to a repo's
// folder. It takes the steps from the folder's layout to this build's, brings the
// role files up to the build's defaults, and then removes what nothing needs any
// more, all of it under one lock. It returns what it did, but for the last, which
// is no news. build is the build's version, for the record.
//
// asked is set when the user has asked for it, with "armada init" or with Enter
// on the screen's welcome. It then makes the folder in a repo without one, and
// writes a default again that the user has deleted. An update that runs by itself
// does neither, and leaves no trace in a repo without a folder.
//
// When it fails, Check tells whether the folder can be used all the same.
func Run(root, build string, asked bool) (report Report, err error) {
	if !asked && !hasFolder(root) {
		return Report{}, nil
	}
	unlock, err := takeLock(root)
	if err != nil {
		return Report{}, err
	}
	defer unlock()
	moves, err := climb(root, steps)
	if err == nil {
		err = Check(root) // a newer build may have had the lock before
	}
	if err == nil && asked {
		err = setUp(root)
	}
	if err == nil {
		report, err = updateRoles(root, build, asked)
	}
	if err == nil {
		if err = cleanUp(root); err != nil {
			err = fmt.Errorf("clearing out old updates and defaults: %w", err)
		}
	}
	report.Moves = moves
	return report, err
}

// setUp gives the repo what its folder needs besides the role files, and has git
// ignore it by a .gitignore inside it, unless it has one: that one is the user's.
func setUp(root string) error {
	top := filepath.Join(root, folder.Name)
	if err := os.MkdirAll(filepath.Join(top, "voyages"), 0o755); err != nil {
		return err
	}
	return keep(filepath.Join(top, ".gitignore"), "*\n")
}

// updateRoles brings the role files up to the build's defaults, for one that has
// the lock. With restore it writes a default again that the user has deleted.
//
// A folder with no role files gets them all, and that is a set-up, not an
// update: it is no news. Otherwise the files that change are kept as they
// were, and the record holds what was done until the user has read it.
//
// It stops at a role it cannot update, and then saves what it did before that:
// the next update finds those files up to date, and would not tell of them.
func updateRoles(root, build string, restore bool) (Report, error) {
	rec, had, err := Load(root)
	if err != nil {
		return Report{}, err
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
	var failed error
	for _, name := range role.Defaults() {
		fresh, _ := role.Default(name)
		to := role.Hash(fresh)
		offered := rec.Defaults[name]
		entry, was, err := updateRole(root, name, report.ID, offered, restore)
		kept = kept || was
		if err != nil {
			failed = err
			break
		}
		// Only now has the repo been offered it: a file that could not be
		// written is not one that the user deleted.
		if !slices.Contains(offered, to) {
			rec.Defaults[name] = append(offered, to)
			changed = true
		}
		if entry.Action != "" {
			report.Entries = append(report.Entries, entry)
		}
	}

	if !kept {
		report.ID = ""
	}
	news := !report.SetUp && slices.ContainsFunc(report.Entries, Entry.Changes)
	if news {
		// What waits for the user is found again at every run, so only
		// what was done is held for them to read. What was done to the role
		// files before is replaced, and the moves are not.
		unread := Report{ID: report.ID}
		if rec.Unread != nil {
			unread.Moves = rec.Unread.Moves
		}
		for _, e := range report.Entries {
			if e.Changes() {
				unread.Entries = append(unread.Entries, e)
			}
		}
		rec.Unread = &unread
	}
	if !had && failed == nil || changed || news {
		rec.Version = build
		failed = errors.Join(failed, rec.save(root))
	}
	return report, failed
}

// updateRole brings one role's file up to the build's default, and keeps the
// default. offered is the marks of those that the repo has had for it. It returns
// what it did or found, with no action for nothing, and whether it kept the file
// as it was, under the update's id. One that fails leaves the file as it was, and
// no copy: each later try would make another, and take the place of a real update
// among those that cleanUp leaves.
func updateRole(root, name, id string, offered []string, restore bool) (entry Entry, kept bool, err error) {
	fresh, _ := role.Default(name)
	to := role.Hash(fresh)
	if err := keep(Original(root, to), fresh); err != nil {
		return Entry{}, false, err
	}
	// A build whose default this repo has had and left behind is the older one:
	// a newer build has been here, and its file stays.
	if slices.Contains(offered, to) && offered[len(offered)-1] != to {
		return Entry{}, false, nil
	}

	file := role.File(root, name)
	data, err := os.ReadFile(file)
	entry = Entry{Role: name, To: to}
	text := "" // what the file becomes, when it changes
	switch {
	case os.IsNotExist(err):
		// A default the repo was offered and no longer has is one the user
		// deleted.
		if len(offered) > 0 && !restore {
			return Entry{}, false, nil
		}
		entry.Action, text = Written, role.Mark(fresh)
	case err != nil:
		return Entry{}, false, err
	default:
		rest, mark := role.Unmark(string(data))
		entry.From = mark
		switch {
		case mark == "" || mark == to:
			return Entry{}, false, nil // the user's own, or up to date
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
				return Entry{}, false, err
			case !clean:
				entry.Action = Conflict
			default:
				entry.Action, text = Merged, role.MarkAs(merged, to)
			}
		}
	}
	if text == "" {
		return entry, false, nil
	}
	before := Before(root, id)
	was := filepath.Join(before, name+".md")
	err = nil
	if data != nil {
		err = errors.Join(os.MkdirAll(before, 0o755), os.WriteFile(was, data, 0o644))
	}
	if err == nil {
		err = atomicfile.Write(file, []byte(text))
	}
	if err != nil {
		// The folders go when nothing else is in them.
		for _, made := range []string{was, before, filepath.Dir(before)} {
			os.Remove(made)
		}
		return Entry{}, false, err
	}
	return entry, data != nil, nil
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

// Line says in a few sentences what the report holds, for the user to read at a
// glance: the moves, and then the role files. It is "" for nothing.
func (r Report) Line() string {
	by := map[string][]string{}
	for _, e := range r.Entries {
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
	said := slices.Clone(r.Moves)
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

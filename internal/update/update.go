// Package update brings a repo's .armada folder up to what the running
// build expects: the role files Armada comes with, and the folder's layout.
//
// A role file that Armada wrote carries a mark, the hash of the default it
// started from, and the folder keeps every default it has been offered. So
// a new default replaces a file the user never changed, is merged into one
// they did change, and leaves alone one that has no mark, which is theirs.
package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/khueue/armada/internal/atomicfile"
	"github.com/khueue/armada/internal/git"
	"github.com/khueue/armada/internal/role"
)

// Layout is the layout of .armada that this build reads and writes. It
// goes up when a build must change what is there before it can use it.
const Layout = 1

// What an update did to a role file, or found it could not do.
const (
	Written  = "written"  // the repo did not have the file: a role new to it, or one asked for again
	Marked   = "marked"   // a default from before the marks, now marked
	Replaced = "replaced" // never changed by the user: the new default took its place
	Merged   = "merged"   // changed by the user: the new default's changes were merged in
	Conflict = "conflict" // changed by the user where the default changed too: left as it is
	Unknown  = "unknown"  // marked with a default the repo has no copy of: left as it is
	Unmarked = "unmarked" // from before the marks and not the default: left as it is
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
	// ID names the folder under .armada/updates that holds the report and
	// the files as they were. It is empty when nothing was kept.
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
	Unread *Report `json:"unread,omitempty"`
}

// Dir is Armada's folder in a repo.
func Dir(root string) string {
	return filepath.Join(root, ".armada")
}

// Original returns where the folder keeps the default with the given mark.
func Original(root, mark string) string {
	return filepath.Join(Dir(root), "defaults", mark+".md")
}

// Folder returns where the folder keeps what belongs to an update: the
// report, and under "before" the role files as they were.
func Folder(root, id string) string {
	return filepath.Join(Dir(root), "updates", id)
}

// newID returns an id for an update at the given time: the date and time to
// the second, with a letter added for each update that has it already.
func newID(root string, now time.Time) string {
	id := now.Format("060102-150405")
	for {
		if _, err := os.Stat(Folder(root, id)); err != nil {
			return id
		}
		id += "a"
	}
}

func recordFile(root string) string {
	return filepath.Join(Dir(root), "armada.json")
}

// Load reads the folder's record, and says whether it has one. A folder
// from before the record has the first layout.
func Load(root string) (Record, bool, error) {
	rec := Record{Layout: Layout, Defaults: map[string][]string{}}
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

func (rec Record) save(root string) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(recordFile(root), append(data, '\n'))
}

// Check says what keeps this build from using the repo's folder: a newer
// build has given it a layout this one does not know.
func Check(root string) error {
	rec, _, err := Load(root)
	if err != nil {
		return err
	}
	if rec.Layout > Layout {
		return fmt.Errorf("%s was written by a newer Armada (%s, layout %d) than this one (layout %d): install the newer build",
			Dir(root), rec.Version, rec.Layout, Layout)
	}
	return nil
}

// Read notes that the user has gone through the last update, or put it
// away.
func Read(root string) error {
	rec, has, err := Load(root)
	if err != nil || !has || rec.Unread == nil {
		return err
	}
	rec.Unread = nil
	return rec.save(root)
}

// Run brings the role files of the repo's folder up to the build's
// defaults, and returns what it did. build is the build's version, for the
// record. With restore it writes a default again that the user has deleted:
// that is for when they ask for it, and not for an update that runs by
// itself.
//
// A folder with no role files gets them all, and that is a set-up, not an
// update: it is no news, and nothing of it is kept. Otherwise the report
// and the files as they were go to a folder under .armada/updates, and the
// record holds the report until the user has read it.
func Run(root, build string, restore bool) (Report, error) {
	rec, had, err := Load(root)
	if err != nil {
		return Report{}, err
	}
	if rec.Layout > Layout {
		return Report{}, Check(root)
	}
	report := Report{ID: newID(root, time.Now())}
	_, statErr := os.Stat(role.Dir(root))
	report.SetUp = os.IsNotExist(statErr)
	for _, dir := range []string{role.Dir(root), filepath.Dir(Original(root, "x"))} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Report{}, err
		}
	}

	before := map[string]string{} // the files as they were, of those that changed
	changed := false              // the record has something new to hold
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
			// user deleted. Without a record nobody can tell, and the
			// file is written, as it always was.
			if len(offered) > 0 && had && !restore {
				continue
			}
			entry.Action, text = Written, role.Mark(fresh)
		case err != nil:
			return report, err
		default:
			rest, mark := role.Unmark(string(data))
			entry.From = mark
			switch {
			case mark == "" && rest == fresh:
				entry.Action, text = Marked, role.Mark(fresh)
			case mark == "" && !had:
				// From before the marks: an older default, or the
				// user's changes. It is said once, and left to them.
				entry.Action = Unmarked
			case mark == "" || mark == to:
				continue // the user's own, or up to date
			case role.Hash(rest) == mark:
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
					entry.Action, text = Merged, remark(merged, to)
				}
			}
		}
		if text != "" {
			if data != nil {
				before[name] = string(data)
			}
			if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
				return report, err
			}
		}
		report.Entries = append(report.Entries, entry)
	}

	news := !report.SetUp && slices.ContainsFunc(report.Entries, func(e Entry) bool { return e.Changes() })
	if news {
		if err := report.write(root, build, before); err != nil {
			return report, err
		}
		// What waits for the user is found again at every run, so only
		// what was done is held for them to read.
		unread := Report{ID: report.ID}
		for _, e := range report.Entries {
			if e.Changes() {
				unread.Entries = append(unread.Entries, e)
			}
		}
		if unread.Talk() {
			rec.Unread = &unread
		}
	} else {
		report.ID = ""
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

// remark gives a merged text the mark of the default it now follows. The
// text is the user's, so the mark is not its hash, and the file counts as
// changed.
func remark(text, mark string) string {
	marked := role.Mark(text)
	return strings.Replace(marked, "default: "+role.Hash(text), "default: "+mark, 1)
}

// Changes says whether the entry is something the update did, and not
// something that waits for the user.
func (e Entry) Changes() bool {
	return e.Action != Conflict && e.Action != Unknown
}

// Talk says whether the report holds anything worth going through with the
// user: more than marks on files that are as they were.
func (r Report) Talk() bool {
	return slices.ContainsFunc(r.Entries, func(e Entry) bool { return e.Action != Marked })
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
		{Marked, "marked %s as a default", "marked %s as defaults"},
	} {
		if files := by[part.action]; len(files) > 0 {
			did = append(did, fmt.Sprintf(pick(len(files), part.one, part.many), list(files)))
		}
	}
	var said []string
	if len(did) > 0 {
		said = append(said, "This build of Armada "+list(did)+".")
	}
	for _, part := range []struct{ action, one, many string }{
		{Conflict, "%s has a new default that does not merge with your changes.", "%s have new defaults that do not merge with your changes."},
		{Unknown, "%s is marked with a default this repo has no copy of.", "%s are marked with defaults this repo has no copy of."},
		{Unmarked, "%s is not the default and has no mark, so updates leave it alone.", "%s are not the defaults and have no mark, so updates leave them alone."},
	} {
		if files := by[part.action]; len(files) > 0 {
			said = append(said, fmt.Sprintf(pick(len(files), part.one, part.many), list(files)))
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

// list joins the items as a sentence does: "a, b and c".
func list(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// write keeps the report where a person or a session can read it, with the
// files as they were.
func (r Report) write(root, build string, before map[string]string) error {
	dir := Folder(root, r.ID)
	if err := os.MkdirAll(filepath.Join(dir, "before"), 0o755); err != nil {
		return err
	}
	var errs []error
	for name, text := range before {
		errs = append(errs, os.WriteFile(filepath.Join(dir, "before", name+".md"), []byte(text), 0o644))
	}
	errs = append(errs, os.WriteFile(filepath.Join(dir, "report.md"), []byte(r.Text(root, build)), 0o644))
	return errors.Join(errs...)
}

// Text is the report as a file: what was done to each role file, and where
// the texts are that show it.
func (r Report) Text(root, build string) string {
	rel := func(path string) string {
		if p, err := filepath.Rel(root, path); err == nil {
			return p
		}
		return path
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Armada update %s\n\nBuild: %s\n\n%s\n", r.ID, build, Line(r.Entries))
	for _, e := range r.Entries {
		fmt.Fprintf(&b, "\n## %s.md: %s\n\n", e.Role, e.Action)
		fmt.Fprintf(&b, "%s\n\n", map[string]string{
			Written:  "The repo did not have this file: the role is new with this build, or was asked for again. It was written.",
			Marked:   "The file was the default already. It got its mark, and is otherwise as it was.",
			Replaced: "The file was a default that nobody had changed. The new default took its place.",
			Merged:   "The file had changes of the user's. The new default's changes were merged into it, and the user's are kept.",
			Conflict: "The file has changes of the user's where the default changed too. It was left as it is, and still follows the old default.",
			Unknown:  "The file is marked with a default that this repo has no copy of, as a file from another repo is. It was left as it is.",
			Unmarked: "The file is from before the marks and is not the default: an older default, or the user's changes. It was left as it is, and without a mark updates leave it alone.",
		}[e.Action])
		fmt.Fprintf(&b, "- The file: %s\n", rel(role.File(root, e.Role)))
		if e.Action == Replaced || e.Action == Merged {
			fmt.Fprintf(&b, "- As it was: %s\n", rel(filepath.Join(Folder(root, r.ID), "before", e.Role+".md")))
		}
		if e.From != "" && e.From != e.To {
			fmt.Fprintf(&b, "- The default it started from: %s\n", rel(Original(root, e.From)))
		}
		fmt.Fprintf(&b, "- The build's default: %s\n", rel(Original(root, e.To)))
	}
	return b.String()
}

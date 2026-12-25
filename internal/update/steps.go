package update

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/jsonfmt"
)

// step brings a folder from one layout to the next.
type step struct {
	from int    // the layout it starts from
	said string // what it does, as the news tells the user
	// take does it, in the .armada folder at top.
	take func(top, said string) error
}

// steps are the steps from the first layout to this build's, in order. A new
// layout is a new step at the end, and a step that has shipped stays as it is.
//
// The rules for a step:
//
//   - It can be done twice, as one that was cut short is done again.
//   - It ends by writing its own next number in the record, and what it said for
//     the news in the same write, with raise.
//   - It asks the live code for no path, name or number, as those are the
//     newest layout's: it writes out the ones of its own two layouts. For the
//     same reason it changes the record as loose JSON, and touches nothing in it
//     that it does not know.
//   - It leaves voyages/ and roles/ alone, and internal/locks/update where it
//     is. Agents run in the worktrees and read the letters meanwhile, and the
//     update that takes the step holds that lock.
//   - It takes what Armada made, by name. A file of the user's that it
//     overwrites or removes it keeps first, in internal/updates/<id>/before/, as
//     an update does. No step has needed that yet.
var steps = []step{
	{from: 1, said: "This build of Armada moved its own files into .armada/internal/.", take: intoInternal},
}

// Layout is the layout of .armada that this build reads and writes: the one
// that the last step ends on.
var Layout = len(steps) + 1

// climb takes the steps from the folder's layout to the newest, for one that
// has the lock, and returns what those it took said. It reads the number again
// after each, so a run that was cut short goes on from the last step that
// finished.
func climb(root string, steps []step) (moves []string, err error) {
	for {
		was, err := headOf(root)
		if err != nil || was.Layout > len(steps) {
			return moves, err
		}
		i := slices.IndexFunc(steps, func(s step) bool { return s.from == was.Layout })
		if i < 0 {
			return moves, fmt.Errorf("%s has layout %d, which no build has written", filepath.Join(root, folder.Name), was.Layout)
		}
		if err := steps[i].take(filepath.Join(root, folder.Name), steps[i].said); err != nil {
			return moves, fmt.Errorf("moving %s from layout %d: %w", folder.Name, was.Layout, err)
		}
		is, err := headOf(root)
		if err != nil {
			return moves, err
		}
		if is.Layout != was.Layout+1 {
			return moves, fmt.Errorf("the step from layout %d left %s with layout %d", was.Layout, folder.Name, is.Layout)
		}
		moves = append(moves, steps[i].said)
	}
}

// intoInternal is the step from layout 1 to 2: what is Armada's own moves from
// the folder's top into internal/. The record moves last, and where it stands is
// what tells the two layouts apart: see headOf.
func intoInternal(top, said string) error {
	internal := filepath.Join(top, "internal")
	record := filepath.Join(top, "armada.json")
	for _, do := range []func() error{
		func() error { return os.MkdirAll(internal, 0o755) },
		func() error {
			return moveAll(filepath.Join(top, "defaults"), filepath.Join(internal, "defaults", "roles"))
		},
		func() error { return moveAll(filepath.Join(top, "updates"), filepath.Join(internal, "updates")) },
		func() error {
			return move(filepath.Join(top, "governor.json"), filepath.Join(internal, "governor.json"))
		},
		func() error { return os.RemoveAll(filepath.Join(top, "locks")) },
		func() error { return keep(filepath.Join(top, ".gitignore"), "*\n") },
		// The record gets its new number where it stands, and then moves:
		// the folder never has two.
		func() error { return raise(record, 2, said) },
		func() error { return move(record, filepath.Join(internal, "armada.json")) },
	} {
		if err := do(); err != nil {
			return err
		}
	}
	return nil
}

// raise gives a record its next number, adds what the step said to the news that
// the user has not read, once, and leaves the rest of it as it is. A record that
// is not there has been moved before.
func raise(record string, to int, said string) error {
	data, err := os.ReadFile(record)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var rec map[string]jsontext.Value
	if err := json.Unmarshal(data, &rec); err != nil {
		return fmt.Errorf("%s: %w", record, err)
	}
	if rec == nil {
		rec = map[string]jsontext.Value{}
	}
	unread, moves := map[string]jsontext.Value{}, []string{}
	if had := rec["unread"]; had != nil && had.Kind() != 'n' {
		if err := json.Unmarshal(had, &unread); err != nil {
			return fmt.Errorf("%s: %w", record, err)
		}
	}
	if had := unread["moves"]; had != nil {
		if err := json.Unmarshal(had, &moves); err != nil {
			return fmt.Errorf("%s: %w", record, err)
		}
	}
	if !slices.Contains(moves, said) {
		moves = append(moves, said)
	}
	if unread["moves"], err = json.Marshal(moves); err != nil {
		return err
	}
	if rec["unread"], err = json.Marshal(unread, json.Deterministic(true)); err != nil {
		return err
	}
	rec["layout"] = jsontext.Value(strconv.Itoa(to))
	return jsonfmt.Write(record, rec)
}

// keep writes a file unless there is one.
func keep(file, text string) error {
	if _, err := os.Lstat(file); err == nil {
		return nil
	}
	return os.WriteFile(file, []byte(text), 0o644)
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
// may hold some of it already, from a step that was cut short.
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

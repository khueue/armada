package update

import (
	"encoding/json/v2"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/role"
	"github.com/khueue/armada/internal/testkit"
)

// Each that changes the record waits for whoever is at it, and then goes by
// what that one wrote. Here the faster one is the test, which has the lock and
// leaves news. One that took no lock would be done while the test has it.
func TestOneAtATime(t *testing.T) {
	news := &Report{ID: "x", Entries: []Entry{{Role: "admiral", Action: Replaced}}}
	for name, c := range map[string]struct {
		do     func(root string) error
		unread bool
	}{
		"run":   {func(root string) error { _, err := Run(root, "v2", false); return err }, true},
		"asked": {func(root string) error { _, err := Run(root, "v2", true); return err }, true},
		"read":  {Read, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := first(t)
			unlock, err := takeLock(root)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- c.do(root) }()
			select {
			case err := <-done:
				unlock()
				t.Fatalf("it did not wait: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			if _, err := climb(root, steps); err != nil {
				t.Fatal(err)
			}
			rec, _, err := Load(root)
			if err != nil {
				t.Fatal(err)
			}
			rec.Unread = news
			if err := rec.save(root); err != nil {
				t.Fatal(err)
			}
			unlock()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if rec, _, err := Load(root); err != nil || (rec.Unread != nil) != c.unread {
				t.Errorf("the news after it: %+v, %v", rec.Unread, err)
			}
		})
	}
}

// Many at once on a folder of the first layout, whose governor's file has a new
// default, and on a repo without a folder: none fails, one of them does the
// work, and the news of it stays.
func TestManyAtOnce(t *testing.T) {
	old := older(t, "governor")
	for range 10 {
		root, fresh := first(t), t.TempDir()
		top := filepath.Join(root, folder.Name)
		testkit.Write(t, role.File(root, "governor"), role.Mark(old))
		testkit.Write(t, filepath.Join(top, "defaults", role.Hash(old)+".md"), old)
		data, err := json.Marshal(Record{Layout: 1, Defaults: map[string][]string{"governor": {role.Hash(old)}}})
		if err != nil {
			t.Fatal(err)
		}
		testkit.Write(t, filepath.Join(top, "armada.json"), string(data))

		var all sync.WaitGroup
		var mu sync.Mutex
		moves, setUps := 0, 0
		for i := range 8 {
			all.Go(func() {
				// Half of them are screens, which update without being asked.
				old, err := Run(root, "v2", i%2 == 0)
				if err != nil {
					t.Errorf("the first layout: %v", err)
				}
				report, err := Run(fresh, "v2", true)
				if err != nil {
					t.Errorf("a first set-up: %v", err)
				}
				mu.Lock()
				defer mu.Unlock()
				if len(old.Moves) > 0 {
					moves++
				}
				if report.SetUp {
					setUps++
				}
			})
		}
		all.Wait()
		if moves != 1 || setUps != 1 {
			t.Errorf("%d moved the folder and %d set one up", moves, setUps)
		}
		rec, has, err := Load(root)
		if err != nil || !has || rec.Unread == nil || !strings.HasPrefix(rec.Unread.Line(), intoInternalSaid+" ") || !strings.Contains(rec.Unread.Line(), "replaced governor.md") {
			t.Errorf("the record: %+v, %v", rec, err)
		}
		if rec, has, err := Load(fresh); err != nil || !has || rec.Unread != nil || len(rec.Defaults) != len(role.Defaults()) {
			t.Errorf("the record of a first set-up: %+v, %v", rec, err)
		}
	}
}

// A folder that a newer build has changed is refused by all of them before
// anything is written in it, the lock's file among that. So is a broken record.
func TestRefusedWithoutATrace(t *testing.T) {
	for _, record := range []string{`{"layout": 9, "version": "v9", "unread": {"id": "x"}}`, "{"} {
		root := t.TempDir()
		testkit.Write(t, recordFile(root), record)
		for name, do := range map[string]func() error{
			"run":   func() error { _, err := Run(root, "v2", false); return err },
			"asked": func() error { _, err := Run(root, "v2", true); return err },
			"read":  func() error { return Read(root) },
		} {
			if err := do(); err == nil {
				t.Errorf("%s of %s: no error", name, record)
			}
			var there []string
			err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() || path == filepath.Join(folder.Internal(root), "locks") {
					there = append(there, folder.Rel(root, path))
				}
				return err
			})
			if err != nil || len(there) != 1 || testkit.Read(t, recordFile(root)) != record {
				t.Errorf("%s of %s left %v, %v", name, record, there, err)
			}
		}
	}
}

// So is one that a newer build changed while this one waited for the lock.
func TestRefusedAfterTheWait(t *testing.T) {
	root := t.TempDir()
	unlock, err := takeLock(root)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := Run(root, "v2", true); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("it did not wait: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	testkit.Write(t, recordFile(root), `{"layout": 9, "version": "v9"}`)
	unlock()
	if err := <-done; err == nil || !strings.Contains(err.Error(), "newer Armada (v9, layout 9)") {
		t.Errorf("a folder that became newer: %v", err)
	}
	if testkit.Exists(role.Dir(root)) || testkit.Exists(filepath.Join(root, folder.Name, "voyages")) {
		t.Error("something was written in it")
	}
}

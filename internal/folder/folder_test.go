package folder

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRel(t *testing.T) {
	root := t.TempDir()
	if got := Rel(root, filepath.Join(root, Name, "roles")); got != filepath.Join(Name, "roles") {
		t.Errorf("a path in the checkout: %s", got)
	}
	if got := Rel(root, "roles"); got != "roles" {
		t.Errorf("a path that is none from there: %s", got)
	}
}

// Two things made in the same second have an id each.
func TestNewID(t *testing.T) {
	now, taken := time.Date(2026, 12, 15, 10, 42, 30, 0, time.Local), map[string]bool{}
	var ids []string
	for range 28 {
		id := NewID(now, func(id string) bool { return taken[id] })
		if taken[id] {
			t.Errorf("%s is taken", id)
		}
		if !IsID(id) {
			t.Errorf("%s is no id", id)
		}
		taken[id], ids = true, append(ids, id)
	}
	if ids[0] != "261215-104230" || ids[1] != "261215-104230a" || ids[26] != "261215-104230z" || !strings.HasPrefix(ids[27], "261215-104230-") {
		t.Errorf("ids: %v", ids)
	}
	for _, other := range []string{"", "notes", "261215", "261215-104230A", "261215-104230ab", "261215-104230-", "261215-104230 copy", "x261215-104230", "261215-104230\n"} {
		if IsID(other) {
			t.Errorf("%q is an id", other)
		}
	}
}

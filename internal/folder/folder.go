// Package folder names Armada's folder in a repo, and what is in it.
package folder

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Name is the folder's name, in the repo's main checkout.
const Name = ".armada"

// Internal returns the folder in it that holds what is Armada's own: the
// records, what the screen remembers, the locks, the defaults the repo has been
// offered, and the role files as they were before an update.
func Internal(root string) string {
	return filepath.Join(root, Name, "internal")
}

// Rel returns the path as it is from the main checkout, for a person or an
// agent to read.
func Rel(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return rel
	}
	return path
}

// NewID returns an id for what is made now, a voyage or an update: the date
// and time to the second, with a letter added when that is taken.
func NewID(now time.Time, taken func(id string) bool) string {
	id := now.Format("060102-150405")
	for _, suffix := range " abcdefghijklmnopqrstuvwxyz" {
		if try := strings.TrimSpace(id + string(suffix)); !taken(try) {
			return try
		}
	}
	return id + "-" + strconv.FormatInt(now.UnixNano(), 36)
}

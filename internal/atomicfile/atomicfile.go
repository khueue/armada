// Package atomicfile replaces files in one step, so that whoever reads one
// meanwhile gets the old content or the new, and never half of it.
package atomicfile

import (
	"fmt"
	"os"
	"path/filepath"
)

// Write puts data in the file at path. A file that is there keeps its mode, and
// one behind a link is replaced where it is, with the link left as it was. When
// it fails the file is as it was, and nothing is left beside it.
func Write(path string, data []byte) error {
	target, err := filepath.EvalSymlinks(path)
	if err == nil {
		path = target
	} else if _, there := os.Lstat(path); there == nil {
		// A link to nowhere: a rename would take its place.
		return fmt.Errorf("%s: %w", path, err)
	}
	was, err := os.Stat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	tmp := path + ".tmp"
	os.Remove(tmp) // left by one that was killed, and maybe read-only
	err = os.WriteFile(tmp, data, 0o644)
	if err == nil && was != nil {
		err = os.Chmod(tmp, was.Mode().Perm())
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

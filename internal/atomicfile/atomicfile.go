// Package atomicfile replaces files in one step, so that whoever reads one
// meanwhile gets the old content or the new, and never half of it.
package atomicfile

import "os"

// Write puts data in the file at path.
func Write(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Package lock has the commands that change one thing take turns, by a lock
// on a file.
package lock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// ErrTaken says that another command has the lock.
var ErrTaken = errors.New("the lock is taken")

// Take takes the lock that the file stands for, waiting for whoever has it.
// It makes the file's folder, but not the one that folder is in: a voyage
// that was deleted does not come back.
func Take(path string) (unlock func(), err error) {
	return take(path, syscall.LOCK_EX)
}

// Try is Take for a lock that is not worth waiting for: when another command
// has it, it gives ErrTaken at once.
func Try(path string) (unlock func(), err error) {
	return take(path, syscall.LOCK_EX|syscall.LOCK_NB)
}

func take(path string, how int) (unlock func(), err error) {
	if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	for {
		err := syscall.Flock(int(file.Fd()), how)
		if err == nil {
			// Closing lets go of the lock, as the end of the process does.
			return func() { file.Close() }, nil
		}
		if !errors.Is(err, syscall.EINTR) {
			file.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) {
				err = ErrTaken
			}
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
}

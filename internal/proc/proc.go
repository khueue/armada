// Package proc says how the programs that Armada calls are started.
package proc

import (
	"os/exec"
	"syscall"
)

// Apart has every program started from here on run in a session of its own,
// away from the terminal. Ctrl-C there goes to all that runs in the terminal,
// and a server that lets an action finish needs what the action calls to
// finish too. A program that would ask something in the terminal fails instead,
// as nobody looks there. Set it once, before anything runs at the same time.
var Apart bool

// Prepare readies a command that takes nothing from the terminal, and returns
// it.
func Prepare(cmd *exec.Cmd) *exec.Cmd {
	if Apart {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	return cmd
}

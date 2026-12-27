package proc

import (
	"os/exec"
	"syscall"
	"testing"
)

func TestPrepare(t *testing.T) {
	defer func() { Apart = false }()
	for _, apart := range []bool{false, true} {
		Apart = apart
		cmd := Prepare(exec.Command("sleep", "10"))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		group, err := syscall.Getpgid(cmd.Process.Pid)
		if err != nil || (group == cmd.Process.Pid) != apart {
			t.Errorf("apart %v: process %d in group %d, %v", apart, cmd.Process.Pid, group, err)
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
}

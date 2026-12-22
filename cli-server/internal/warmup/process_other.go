//go:build !windows

package warmup

import (
	"errors"
	"os/exec"
	"syscall"
)

// processControl isolates the platform differences around child processes.
type processControl interface {
	preStart(cmd *exec.Cmd)
	postStart(cmd *exec.Cmd)
	kill(cmd *exec.Cmd) error
	close()
}

type processControlImpl struct{}

func newProcessControl(string) processControl { return &processControlImpl{} }

func (c *processControlImpl) preStart(cmd *exec.Cmd) {
	// Put the child in its own process group so cancellation can kill the
	// whole tree, including grandchildren left behind by wrapper scripts.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func (c *processControlImpl) postStart(*exec.Cmd) {}

func (c *processControlImpl) kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return errors.New("process was not started")
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err == nil {
		return nil
	}
	return cmd.Process.Kill()
}

func (c *processControlImpl) close() {}

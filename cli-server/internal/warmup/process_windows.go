//go:build windows

package warmup

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type processControl interface {
	preStart(cmd *exec.Cmd)
	postStart(cmd *exec.Cmd)
	kill(cmd *exec.Cmd) error
	close()
}

type windowsProcessControl struct {
	mu         sync.Mutex
	rawCmdLine string
	job        windows.Handle
	killed     bool
}

func newProcessControl(rawCmdLine string) processControl {
	return &windowsProcessControl{rawCmdLine: rawCmdLine}
}

func (c *windowsProcessControl) preStart(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
		CmdLine:       c.rawCmdLine,
	}
	if c.rawCmdLine != "" {
		// The raw command line already contains everything, including the
		// program name. os/exec must not escape the arguments again.
		cmd.Args = nil
	}
}

// postStart puts the child into a kill-on-close job object. Closing the job
// (on timeout or shutdown) terminates cmd.exe and every descendant, which a
// plain Process.Kill cannot do for a .cmd shim.
func (c *windowsProcessControl) postStart(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	pid := uint32(cmd.Process.Pid)

	c.mu.Lock()
	if c.killed {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()

	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	assignErr := windows.AssignProcessToJobObject(job, process)
	_ = windows.CloseHandle(process)
	if assignErr != nil {
		_ = windows.CloseHandle(job)
		return
	}

	c.mu.Lock()
	if c.killed {
		c.mu.Unlock()
		_ = windows.CloseHandle(job)
		return
	}
	if c.job != 0 {
		_ = windows.CloseHandle(c.job)
	}
	c.job = job
	c.mu.Unlock()
}

func (c *windowsProcessControl) kill(cmd *exec.Cmd) error {
	c.mu.Lock()
	c.killed = true
	job := c.job
	c.job = 0
	c.mu.Unlock()

	if job != 0 {
		// KILL_ON_JOB_CLOSE takes the whole tree down.
		closeErr := windows.CloseHandle(job)
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		if closeErr != nil {
			return closeErr
		}
		return nil
	}
	if cmd.Process == nil {
		return nil
	}
	// The job object could not be attached (for example the process was
	// already running when the context ended). Fall back to taskkill /T.
	killTreeWithTaskkill(cmd.Process.Pid)
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

func (c *windowsProcessControl) close() {
	c.mu.Lock()
	job := c.job
	c.job = 0
	c.mu.Unlock()
	if job != 0 {
		_ = windows.CloseHandle(job)
	}
}

func killTreeWithTaskkill(pid int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	path := taskkillPath()
	if path == "" {
		return
	}
	cmd := exec.CommandContext(ctx, path, "/T", "/F", "/PID", strconv.Itoa(pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	_ = cmd.Run()
}

func taskkillPath() string {
	if path, err := exec.LookPath("taskkill"); err == nil {
		return path
	}
	if root := strings.TrimSpace(os.Getenv("SystemRoot")); root != "" {
		candidate := root + `\System32\taskkill.exe`
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

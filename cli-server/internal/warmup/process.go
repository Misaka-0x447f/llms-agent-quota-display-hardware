package warmup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"time"
)

const maxCapturedOutput = 512 << 10

// limitedBuffer keeps at most limit bytes and silently discards the rest.
// Only stdout is captured; stderr is discarded since it is never used in a
// response or log.
type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		b.limit = maxCapturedOutput
	}
	remaining := b.limit - b.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			b.buf.Write(p[:remaining])
		} else {
			b.buf.Write(p)
		}
	}
	// Always report the whole write so the child is never blocked or failed
	// just because it was verbose.
	return len(p), nil
}

func (b *limitedBuffer) String() string { return b.buf.String() }

// plan is one fully-resolved process invocation.
type plan struct {
	what    string
	model   string
	inv     invocation
	workdir string
	env     []string
}

// procResult describes a finished (or failed-to-start) process.
type procResult struct {
	ExitCode int
	Stdout   string
	StartErr error
	WaitErr  error
	TimedOut bool
	Canceled bool
}

// runProcess starts the command with a hidden window on Windows, captures a
// bounded amount of output, and ties its lifetime to ctx. Cancellation kills
// the entire process tree where the platform allows it.
func runProcess(ctx context.Context, p *plan) procResult {
	cmd := exec.CommandContext(ctx, p.inv.Path, p.inv.Args...)
	control := newProcessControl(p.inv.RawCmdLine)
	defer control.close()
	control.preStart(cmd)
	cmd.Dir = p.workdir
	cmd.Env = p.env
	cmd.WaitDelay = 5 * time.Second
	cmd.Cancel = func() error { return control.kill(cmd) }

	stdout := &limitedBuffer{}
	cmd.Stdout = stdout
	cmd.Stderr = io.Discard

	res := procResult{ExitCode: -1}
	if err := cmd.Start(); err != nil {
		res.StartErr = err
		res.Stdout = stdout.String()
		classifyContext(ctx, &res)
		return res
	}
	control.postStart(cmd)

	waitErr := cmd.Wait()
	res.Stdout = stdout.String()
	if waitErr == nil {
		res.ExitCode = 0
		return res
	}
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode()
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
	}
	if ctx.Err() != nil {
		classifyContext(ctx, &res)
		return res
	}
	if !errors.As(waitErr, &exitErr) {
		res.WaitErr = waitErr
	}
	return res
}

func classifyContext(ctx context.Context, res *procResult) {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		res.TimedOut = true
	case ctx.Err() != nil:
		res.Canceled = true
	}
}

package warmup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"time"
)

const (
	maxCapturedOutput = 512 << 10
	maxCapturedTail   = 16 << 10
)

// limitedBuffer keeps at most limit bytes and silently discards the rest. It
// holds the stdout prefix needed for agy models parsing. Diagnostic output
// uses tailBuffer instead, so long output does not lose the final error line.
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

// tailBuffer keeps only the most recent limit bytes.
type tailBuffer struct {
	buf       []byte
	limit     int
	truncated bool
	midLine   bool
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		b.limit = maxCapturedTail
	}
	if len(p) >= b.limit {
		if len(p) > b.limit || len(b.buf) > 0 {
			b.truncated = true
			var previous byte
			if len(p) > b.limit {
				previous = p[len(p)-b.limit-1]
			} else {
				previous = b.buf[len(b.buf)-1]
			}
			b.midLine = previous != '\n'
		}
		b.buf = append(b.buf[:0], p[len(p)-b.limit:]...)
		return len(p), nil
	}
	if overflow := len(b.buf) + len(p) - b.limit; overflow > 0 {
		b.truncated = true
		b.midLine = b.buf[overflow-1] != '\n'
		b.buf = append(b.buf[overflow:], p...)
	} else {
		b.buf = append(b.buf, p...)
	}
	return len(p), nil
}

func (b *tailBuffer) String() string { return string(b.buf) }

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
	ExitCode            int
	Stdout              string
	StdoutTail          string
	StdoutTailTruncated bool
	StdoutTailMidLine   bool
	Stderr              string
	StderrTruncated     bool
	StderrMidLine       bool
	StartErr            error
	WaitErr             error
	TimedOut            bool
	Canceled            bool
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
	stdoutTail := &tailBuffer{limit: maxCapturedTail}
	stderr := &tailBuffer{limit: maxCapturedTail}
	cmd.Stdout = io.MultiWriter(stdout, stdoutTail)
	cmd.Stderr = stderr

	res := procResult{ExitCode: -1}
	if err := cmd.Start(); err != nil {
		res.StartErr = err
		res.Stdout = stdout.String()
		res.StdoutTail = stdoutTail.String()
		res.StdoutTailTruncated = stdoutTail.truncated
		res.StdoutTailMidLine = stdoutTail.midLine
		res.Stderr = stderr.String()
		res.StderrTruncated = stderr.truncated
		res.StderrMidLine = stderr.midLine
		classifyContext(ctx, &res)
		return res
	}
	control.postStart(cmd)

	waitErr := cmd.Wait()
	res.Stdout = stdout.String()
	res.StdoutTail = stdoutTail.String()
	res.StdoutTailTruncated = stdoutTail.truncated
	res.StdoutTailMidLine = stdoutTail.midLine
	res.Stderr = stderr.String()
	res.StderrTruncated = stderr.truncated
	res.StderrMidLine = stderr.midLine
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

// Package logging writes the server log. Every line is timestamped, limited
// to one physical line, and scrubbed of common credential shapes before it
// reaches the file. The log rotates by size so it cannot grow without bound.
package logging

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// renameFile is a package-level seam so tests can inject a rename failure
// (for example a backup file locked by another process on Windows).
var renameFile = os.Rename

const (
	// DefaultMaxBytes is the size at which the active log is rotated.
	DefaultMaxBytes int64 = 1 << 20
	// DefaultMaxBackups is the number of historical logs kept.
	DefaultMaxBackups = 3
	// reopenInterval throttles retries after the active file could not be opened.
	reopenInterval = 5 * time.Second
	// rotateInterval throttles rotation retries after a Windows sharing/lock
	// failure; the active file may temporarily exceed MaxBytes during this window.
	rotateInterval = 30 * time.Second
)

// Options controls a Logger. Zero values select the defaults.
type Options struct {
	MaxBytes   int64
	MaxBackups int
	// Mirror receives the same lines as the file. Development builds use it
	// to also show the log on stderr; the Windows tray build leaves it nil.
	Mirror io.Writer
}

// Logger is a small size-rotating file logger. A nil *Logger is safe to use
// and discards everything. All methods are safe for concurrent use.
type Logger struct {
	mu         sync.Mutex
	path       string
	file       *os.File
	size       int64
	maxBytes   int64
	maxBackups int
	mirror     io.Writer
	closed     bool
	now        func() time.Time
	// nextOpenAttempt throttles re-open attempts after the active file disappeared
	// (for example a transient sharing/antivirus error during rotation).
	nextOpenAttempt time.Time
	// rotationFailedUntil throttles rotation retries after renaming the active file
	// failed; the size cap is not strict during that window.
	rotationFailedUntil time.Time
}

func newLogger(path string, opts Options) *Logger {
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	if opts.MaxBackups <= 0 {
		opts.MaxBackups = DefaultMaxBackups
	}
	return &Logger{
		path:       path,
		maxBytes:   opts.MaxBytes,
		maxBackups: opts.MaxBackups,
		mirror:     opts.Mirror,
		now:        time.Now,
	}
}

// Open prepares path and its parent directory and opens the log for append.
func Open(path string, opts Options) (*Logger, error) {
	logger := newLogger(path, opts)
	if err := logger.openLocked(); err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}
	return logger, nil
}

// OpenDeferred always returns a usable logger. If the first open fails (for
// example a temporarily unavailable user cache or an antivirus lock), logging
// is retried on later writes instead of terminating the tray service.
func OpenDeferred(path string, opts Options) *Logger {
	logger := newLogger(path, opts)
	if err := logger.openLocked(); err != nil {
		logger.nextOpenAttempt = time.Now().Add(reopenInterval)
	}
	return logger
}

// Infof logs an informational line.
func (l *Logger) Infof(format string, args ...any) { l.logf("INFO", format, args...) }

// Warnf logs a warning line.
func (l *Logger) Warnf(format string, args ...any) { l.logf("WARN", format, args...) }

// Errorf logs an error line.
func (l *Logger) Errorf(format string, args ...any) { l.logf("ERROR", format, args...) }

func (l *Logger) logf(level, format string, args ...any) {
	if l == nil {
		return
	}
	message := Sanitize(fmt.Sprintf(format, args...), 0)
	line := l.timestamp() + " " + level + " " + message + "\n"

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.mirror != nil {
		_, _ = io.WriteString(l.mirror, line)
	}
	if l.closed {
		return
	}
	if l.file == nil {
		now := time.Now()
		if !l.nextOpenAttempt.IsZero() && now.Before(l.nextOpenAttempt) {
			return
		}
		if err := l.openLocked(); err != nil {
			l.nextOpenAttempt = now.Add(reopenInterval)
			return
		}
	}
	if l.maxBytes > 0 && l.size > 0 && l.size+int64(len(line)) > l.maxBytes &&
		(l.rotationFailedUntil.IsZero() || !time.Now().Before(l.rotationFailedUntil)) {
		l.rotateLocked()
	}
	if l.file == nil {
		return
	}
	n, err := l.file.WriteString(line)
	if err != nil {
		// One retry after reopening keeps a transient Windows sharing or
		// antivirus error from silently dropping the rest of the log.
		if l.reopenLocked() == nil {
			n, err = l.file.WriteString(line)
		}
	}
	if err == nil {
		l.size += int64(n)
	}
}

func (l *Logger) timestamp() string {
	now := time.Now
	if l.now != nil {
		now = l.now
	}
	return now().Format("2006-01-02T15:04:05.000Z07:00")
}

// rotateLocked closes the active file, shifts server.log.N, and opens a fresh
// active file. Archive deletions/renames that fail (other than a missing older
// file) abort this rotation and back off; otherwise a locked backup could leave
// a gap while still rotating the active file. The active log may temporarily
// exceed MaxBytes while rotation is blocked.
func (l *Logger) rotateLocked() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	oldest := fmt.Sprintf("%s.%d", l.path, l.maxBackups)
	if err := os.Remove(oldest); err != nil && !errors.Is(err, os.ErrNotExist) {
		l.rotationFailedUntil = time.Now().Add(rotateInterval)
		_ = l.openLocked()
		return
	}
	for i := l.maxBackups - 1; i >= 1; i-- {
		from := fmt.Sprintf("%s.%d", l.path, i)
		to := fmt.Sprintf("%s.%d", l.path, i+1)
		if err := renameFile(from, to); err != nil && !errors.Is(err, os.ErrNotExist) {
			l.rotationFailedUntil = time.Now().Add(rotateInterval)
			_ = l.openLocked()
			return
		}
	}
	if err := renameFile(l.path, l.path+".1"); err != nil {
		l.rotationFailedUntil = time.Now().Add(rotateInterval)
	}
	if err := l.openLocked(); err != nil {
		l.rotationFailedUntil = time.Now().Add(rotateInterval)
	}
}

func (l *Logger) reopenLocked() error {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	return l.openLocked()
}

func (l *Logger) openLocked() error {
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	l.file = file
	l.size = 0
	l.nextOpenAttempt = time.Time{}
	if info, statErr := file.Stat(); statErr == nil {
		l.size = info.Size()
	}
	return nil
}

// Close flushes and closes the file. Logging after Close only mirrors.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

// Sanitize scrubs credentials, collapses all whitespace (so a log message can
// never inject extra lines), and optionally truncates to maxRunes runes.
func Sanitize(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(Redact(s)), " ")
	if maxRunes > 0 {
		runes := []rune(s)
		if len(runes) > maxRunes {
			s = string(runes[:maxRunes]) + "..."
		}
	}
	return s
}

var (
	reAuthHeader = regexp.MustCompile(`(?i)(["']?authorization["']?\s*[:=]\s*["']?)(?:(bearer|basic|token)\s+)?[^\s"',;}]+`)
	reBearer     = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{6,}`)
	reSK         = regexp.MustCompile(`\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{8,}`)
	reJWT        = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)
	reGoogleKey  = regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}\b`)
	reGitHub     = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{16,}|github_pat_[A-Za-z0-9_]{20,})\b`)
	reKeyValue   = regexp.MustCompile(`(?i)(["']?(?:api[_-]?key|apikey|access[_-]?token|refresh[_-]?token|id[_-]?token|auth[_-]?token|token|secret|client[_-]?secret|password|passwd|session[_-]?id|cookie)["']?\s*[:=]\s*["']?)([^"'\s,;&}\]]+)`)
)

// Redact replaces common credential shapes with <redacted>. It is a best
// effort guard, not a guarantee: the server avoids reading credential files
// in the first place.
func Redact(s string) string {
	s = reAuthHeader.ReplaceAllStringFunc(s, func(match string) string {
		parts := reAuthHeader.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		if parts[2] != "" {
			return parts[1] + parts[2] + " <redacted>"
		}
		return parts[1] + "<redacted>"
	})
	s = reBearer.ReplaceAllString(s, "Bearer <redacted>")
	s = reSK.ReplaceAllString(s, "<redacted>")
	s = reJWT.ReplaceAllString(s, "<redacted>")
	s = reGoogleKey.ReplaceAllString(s, "<redacted>")
	s = reGitHub.ReplaceAllString(s, "<redacted>")
	s = reKeyValue.ReplaceAllString(s, "${1}<redacted>")
	return s
}

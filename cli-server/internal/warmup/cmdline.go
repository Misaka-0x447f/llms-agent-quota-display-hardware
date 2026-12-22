package warmup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// invocation is how a CLI is actually started. On Windows, a .cmd or .bat
// shim cannot be passed to CreateProcess directly; it is run through cmd.exe
// with a fully escaped raw command line, following the post-BatBadBut
// approach used by cross-spawn and Rust.
type invocation struct {
	Path       string
	Args       []string
	RawCmdLine string
}

// invocationFor builds the process invocation for a resolved CLI path. goos
// is a parameter so the Windows branch can be tested on Linux.
func invocationFor(goos, resolvedPath string, args []string, comspec string) (invocation, error) {
	if goos != "windows" || !isBatchPath(resolvedPath) {
		return invocation{Path: resolvedPath, Args: args}, nil
	}
	if comspec == "" {
		comspec = "cmd.exe"
	}
	for _, value := range append([]string{resolvedPath, comspec}, args...) {
		if strings.ContainsAny(value, "\r\n\x00") {
			return invocation{}, fmt.Errorf("a command path or argument contains a line break or NUL, which cannot be passed safely through cmd.exe")
		}
	}

	command := escapeBatchCommand(filepath.Clean(resolvedPath))
	parts := make([]string, 0, 1+len(args))
	parts = append(parts, command)
	for _, arg := range args {
		parts = append(parts, escapeBatchArgument(arg))
	}
	shellCommand := strings.Join(parts, " ")

	// /s makes cmd.exe strip the outermost pair of quotes; the inner quotes
	// then survive exactly as built above. /v:off keeps delayed expansion
	// disabled even if the registry enabled it; /e:on is required by the
	// %cd:~,% percent escape; /d skips AutoRun commands.
	raw := quoteMSVCRT(comspec, `\"`) + ` /d /e:on /v:off /s /c "` + shellCommand + `"`
	return invocation{Path: comspec, RawCmdLine: raw}, nil
}

// isBatchPath reports whether path names a .cmd or .bat file, ignoring
// trailing dots and spaces that Windows silently strips.
func isBatchPath(path string) bool {
	trimmed := strings.ToLower(strings.TrimRight(path, ". "))
	return strings.HasSuffix(trimmed, ".cmd") || strings.HasSuffix(trimmed, ".bat")
}

// percentReplacement interrupts %VAR% expansion, which cmd.exe performs even
// inside quotes. %cd:~,% is an empty substring of the %cd% variable (command
// extensions are enabled with /e:on).
const percentReplacement = "%%cd:~,%"

// escapeBatchCommand quotes a batch file path.
func escapeBatchCommand(value string) string {
	value = strings.ReplaceAll(value, "%", percentReplacement)
	return `"` + value + `"`
}

// escapeBatchArgument quotes one argument so that batch files forwarding
// their arguments with %* cannot be tricked into a second command. Embedded
// double quotes are doubled, not backslash-escaped.
func escapeBatchArgument(value string) string {
	return strings.ReplaceAll(quoteMSVCRT(value, `""`), "%", percentReplacement)
}

// quoteMSVCRT quotes a value using the Microsoft C runtime rules. escapedQuote
// is `\"` for normal arguments and `""` for batch arguments. Cross-spawn's
// algorithm is followed exactly.
func quoteMSVCRT(value, escapedQuote string) string {
	var b strings.Builder
	b.WriteByte('"')
	backslashes := 0
	for _, r := range value {
		if r == '\\' {
			backslashes++
			continue
		}
		if r == '"' {
			b.WriteString(strings.Repeat(`\`, backslashes*2))
			b.WriteString(escapedQuote)
		} else {
			b.WriteString(strings.Repeat(`\`, backslashes))
			b.WriteRune(r)
		}
		backslashes = 0
	}
	b.WriteString(strings.Repeat(`\`, backslashes*2))
	b.WriteByte('"')
	return b.String()
}

// commandInterpreter locates cmd.exe without consulting any user shell
// configuration.
func commandInterpreter() string {
	if comspec := strings.TrimSpace(os.Getenv("COMSPEC")); comspec != "" {
		return comspec
	}
	if root := strings.TrimSpace(os.Getenv("SystemRoot")); root != "" {
		candidate := filepath.Join(root, "System32", "cmd.exe")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return "cmd.exe"
}

// Package warmup implements the built-in commands that start a quota
// window: Codex CLI for ChatGPT, and the agy CLI for Antigravity's Gemini and
// Claude/GPT pools. Only fixed argument lists are executed; the HTTP request
// chooses a target, nothing else.
package warmup

import "fmt"

const (
	// TargetChatGPT runs the Codex CLI and is used for chatgpt:7d.
	TargetChatGPT = "chatgpt"
	// TargetAntigravityGemini runs agy with a Gemini-pool model (antigravity:7d).
	TargetAntigravityGemini = "antigravity-gemini"
	// TargetAntigravityThreeParty runs agy with a Claude/GPT-pool model (antigravity:3p-7d).
	TargetAntigravityThreeParty = "antigravity-3p"
	// TargetClaude is recognized but intentionally not implemented in this round.
	TargetClaude = "claude"
)

var supportedTargets = []string{
	TargetChatGPT,
	TargetAntigravityGemini,
	TargetAntigravityThreeParty,
}

// SupportedTargets returns the targets this server can warm, in the order the
// device should map them.
func SupportedTargets() []string {
	return append([]string(nil), supportedTargets...)
}

// IsSupportedTarget reports whether target has a built-in command.
func IsSupportedTarget(target string) bool {
	for _, candidate := range supportedTargets {
		if target == candidate {
			return true
		}
	}
	return false
}

func unsupportedTargetError(target string) error {
	if target == TargetClaude {
		return fmt.Errorf("target %q is not supported by this release", target)
	}
	return fmt.Errorf("unknown target %q", target)
}

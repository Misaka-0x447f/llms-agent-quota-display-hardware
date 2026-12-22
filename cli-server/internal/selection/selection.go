// Package selection chooses the lightest usable model for the built-in
// warm-up commands. It reads only model catalogs (the Codex models cache and
// the output of `agy models`); it never opens login or credential files.
package selection

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Pool identifies which Antigravity quota pool a target warms.
const (
	// maxModelCacheBytes bounds the local Codex model catalog read; the file is
	// typically a few KiB, and a corrupt/oversized cache must not OOM the tray.
	maxModelCacheBytes = 1 << 20

	PoolGemini     = "gemini"
	PoolThreeParty = "3p"
)

// budgetMarkers are the wording hints in ~/.codex/models_cache.json that
// identify the cheaper tiers. This mirrors windowping's cheapest_model.
var budgetMarkers = []string{"affordable", "cheap", "low cost", "low-cost", "mini", "luna"}

type codexModel struct {
	Slug        string          `json:"slug"`
	Visibility  json.RawMessage `json:"visibility"`
	Description string          `json:"description"`
	Priority    any             `json:"priority"`
}

type codexCatalog struct {
	Models []codexModel `json:"models"`
}

// SelectCodexModel returns the cheapest catalogued Codex model slug, or ""
// when the cache cannot be read or no entry clearly belongs to a budget tier.
// Ties break toward the lexicographically smaller slug. An empty result means
// the caller should omit -m and let the CLI use its default.
func SelectCodexModel(cachePath string) string {
	file, err := os.Open(cachePath)
	if err != nil {
		return ""
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil ||
		(info.Mode().IsRegular() && info.Size() > maxModelCacheBytes) {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(file, maxModelCacheBytes+1))
	if err != nil || len(data) > maxModelCacheBytes {
		return ""
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return ""
	}

	var models []codexModel
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal(trimmed, &models); err != nil {
			return ""
		}
	case '{':
		var catalog codexCatalog
		if err := json.Unmarshal(trimmed, &catalog); err != nil {
			return ""
		}
		models = catalog.Models
	default:
		return ""
	}

	bestSlug := ""
	bestPriority := 0
	found := false
	for _, entry := range models {
		slug := strings.TrimSpace(entry.Slug)
		if slug == "" || !codexVisibilityAllowed(entry.Visibility) {
			continue
		}
		haystack := strings.ToLower(entry.Description + " " + slug)
		budget := false
		for _, marker := range budgetMarkers {
			if strings.Contains(haystack, marker) {
				budget = true
				break
			}
		}
		if !budget {
			continue
		}
		priority := codexPriority(entry.Priority)
		if !found || priority > bestPriority || (priority == bestPriority && slug < bestSlug) {
			bestSlug, bestPriority, found = slug, priority, true
		}
	}
	return bestSlug
}

// codexVisibilityAllowed accepts an absent or null visibility and the value
// "list". Any other value (including "") hides the entry, matching windowping.
func codexVisibilityAllowed(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	var visibility string
	if err := json.Unmarshal(trimmed, &visibility); err != nil {
		return false
	}
	return visibility == "list"
}

// codexPriority treats only whole numbers as priorities; anything else is
// ignored by the catalog heuristic.
func codexPriority(value any) int {
	number, ok := value.(float64)
	if !ok || math.IsNaN(number) || math.IsInf(number, 0) || number != math.Trunc(number) {
		return 0
	}
	if number < -1e9 || number > 1e9 {
		return 0
	}
	return int(number)
}

// AgyModel is one row of `agy models`.
type AgyModel struct {
	ID    string
	Label string
}

var (
	ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	agyModelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]*$`)
)

// ParseAgyModels parses the tab-separated `<id>\t<label>` lines of
// `agy models` (agy 1.1.12 and later). Progress, banner, and blank lines are
// ignored; malformed IDs and duplicates are dropped.
func ParseAgyModels(output string) []AgyModel {
	cleaned := ansiEscape.ReplaceAllString(output, "")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")

	models := make([]AgyModel, 0)
	seen := make(map[string]bool)
	for _, rawLine := range strings.Split(cleaned, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		id, label, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		id = strings.TrimSpace(id)
		label = strings.TrimSpace(label)
		if id == "" || label == "" || len(id) > 128 || !agyModelID.MatchString(id) {
			continue
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		models = append(models, AgyModel{ID: id, Label: label})
	}
	return models
}

// ModelInPool reports whether id belongs to the Gemini pool (gemini-*) or the
// Claude/GPT pool (claude-* or gpt-*).
func ModelInPool(id, pool string) bool {
	lower := strings.ToLower(id)
	switch pool {
	case PoolGemini:
		return strings.HasPrefix(lower, "gemini-")
	case PoolThreeParty:
		return strings.HasPrefix(lower, "claude-") || strings.HasPrefix(lower, "gpt-")
	default:
		return false
	}
}

// agyWeight mirrors magpie's agy_warmup heuristic: a budget word
// (flash/lite/oss/haiku/mini/nano) lowers the weight by 2, a low/minimal
// effort lowers it by 1, and a high/xhigh/max effort raises it by 1. Lower is
// lighter.
func agyWeight(id string) int {
	words := strings.Split(strings.ToLower(id), "-")
	weight := 4
	budget := false
	for _, word := range words {
		switch word {
		case "flash", "lite", "oss", "haiku", "mini", "nano":
			budget = true
		}
	}
	if budget {
		weight -= 2
	}
	switch words[len(words)-1] {
	case "low", "minimal":
		weight--
	case "high", "xhigh", "max":
		weight++
	}
	return weight
}

// SelectAgyModel picks the lightest model of pool from models. Sorting is
// deterministic: weight, then shorter ID, then lexicographic ID.
func SelectAgyModel(models []AgyModel, pool string) (AgyModel, bool) {
	candidates := make([]AgyModel, 0, len(models))
	for _, model := range models {
		if ModelInPool(model.ID, pool) {
			candidates = append(candidates, model)
		}
	}
	if len(candidates) == 0 {
		return AgyModel{}, false
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		wi, wj := agyWeight(candidates[i].ID), agyWeight(candidates[j].ID)
		if wi != wj {
			return wi < wj
		}
		if len(candidates[i].ID) != len(candidates[j].ID) {
			return len(candidates[i].ID) < len(candidates[j].ID)
		}
		return candidates[i].ID < candidates[j].ID
	})
	return candidates[0], true
}

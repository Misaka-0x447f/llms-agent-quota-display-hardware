package selection

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeCache(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "models_cache.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSelectCodexModelChoosesBudgetTierWithHighestPriority(t *testing.T) {
	path := writeCache(t, `{
	  "models": [
	    {"slug": "gpt-5.1", "visibility": "list", "priority": 100, "description": "Flagship model"},
	    {"slug": "gpt-5.1-luna", "visibility": "list", "priority": 2, "description": "Fast and affordable"},
	    {"slug": "gpt-5.1-mini", "visibility": "list", "priority": 1, "description": "Small model"},
	    {"slug": "gpt-5.1-nano", "priority": 0, "description": "Low-cost tier"},
	    {"slug": "gpt-5.1-pro", "visibility": "list", "priority": 50, "description": "Think harder"}
	  ]
	}`)
	if got := SelectCodexModel(path); got != "gpt-5.1-luna" {
		t.Fatalf("SelectCodexModel = %q, want gpt-5.1-luna", got)
	}
}

func TestSelectCodexModelTieBreaksLexicographically(t *testing.T) {
	path := writeCache(t, `{
	  "models": [
	    {"slug": "gpt-tie-b-mini", "visibility": "list", "priority": 5, "description": "cheap"},
	    {"slug": "gpt-tie-a-mini", "visibility": "list", "priority": 5, "description": "cheap"}
	  ]
	}`)
	if got := SelectCodexModel(path); got != "gpt-tie-a-mini" {
		t.Fatalf("SelectCodexModel = %q, want gpt-tie-a-mini", got)
	}
}

func TestSelectCodexModelSkipsHiddenAndUnlisted(t *testing.T) {
	path := writeCache(t, `{
	  "models": [
	    {"slug": "gpt-hidden-mini", "visibility": "hide", "priority": 99, "description": "cheap"},
	    {"slug": "gpt-empty-mini", "visibility": "", "priority": 99, "description": "cheap"},
	    {"slug": "gpt-visible-mini", "visibility": "list", "priority": 1, "description": "cheap"}
	  ]
	}`)
	if got := SelectCodexModel(path); got != "gpt-visible-mini" {
		t.Fatalf("SelectCodexModel = %q, want gpt-visible-mini", got)
	}
}

func TestSelectCodexModelAllowsMissingVisibility(t *testing.T) {
	path := writeCache(t, `{"models": [{"slug": "gpt-oss-120b", "priority": 1, "description": "cheap"}]}`)
	if got := SelectCodexModel(path); got != "gpt-oss-120b" {
		t.Fatalf("SelectCodexModel = %q, want gpt-oss-120b", got)
	}
}

func TestSelectCodexModelRootArrayAndNonIntegerPriority(t *testing.T) {
	path := writeCache(t, `[
	  {"slug": "gpt-a-mini", "priority": "high", "description": "cheap"},
	  {"slug": "gpt-b-mini", "priority": 1.5, "description": "cheap"},
	  {"slug": "gpt-c-mini", "priority": 2, "description": "cheap"}
	]`)
	if got := SelectCodexModel(path); got != "gpt-c-mini" {
		t.Fatalf("SelectCodexModel = %q, want gpt-c-mini", got)
	}
}

func TestSelectCodexModelDescriptionMarkersCaseInsensitive(t *testing.T) {
	for _, description := range []string{"LOW-COST option", "super CHEAP", "Affordable", "has MINI in description"} {
		path := writeCache(t, `{"models": [{"slug": "gpt-x", "priority": 1, "description": "`+description+`"}]}`)
		if got := SelectCodexModel(path); got != "gpt-x" {
			t.Errorf("description %q: SelectCodexModel = %q, want gpt-x", description, got)
		}
	}
}

func TestSelectCodexModelRejectsOversizedCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "models_cache.json")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxModelCacheBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if got := SelectCodexModel(path); got != "" {
		t.Errorf("SelectCodexModel = %q, want empty for oversized cache", got)
	}
}

func TestSelectCodexModelReturnsEmptyWhenUnavailable(t *testing.T) {
	cases := map[string]string{
		"missing file": "",
		"empty file":   "",
		"bad json":     `{"models": [`,
		"wrong shape":  `{"models": "nope"}`,
		"null":         `null`,
		"no budget":    `{"models": [{"slug": "gpt-5", "priority": 100, "description": "flagship"}]}`,
		"empty models": `{"models": []}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if name == "missing file" {
				if got := SelectCodexModel(filepath.Join(t.TempDir(), "missing.json")); got != "" {
					t.Fatalf("SelectCodexModel(missing) = %q, want empty", got)
				}
				return
			}
			path := writeCache(t, content)
			if got := SelectCodexModel(path); got != "" {
				t.Fatalf("SelectCodexModel = %q, want empty", got)
			}
		})
	}
}

func TestParseAgyModels(t *testing.T) {
	output := "\x1b[2K⠋ Loading models...\r\n" +
		"Available models:\n" +
		"gemini-3.8-flash-high\tGemini 3.8 Flash (High)\n" +
		"claude-sonnet-4-5\tClaude Sonnet 4.5\n" +
		"gpt-oss-120b\tGPT OSS 120B\n" +
		"\x1b[32mgemini-3.8-flash-low\tGemini 3.8 Flash (Low)\x1b[0m\n" +
		"gemini-3.8-flash-high\tDuplicate should be dropped\n" +
		"bad id\tLabel with space in id\n" +
		"no-tab-line just a label\n" +
		"\tlabel\n" +
		"onlyid\t\n" +
		"\x1b[1mprogress without tab\x1b[0m\n"
	got := ParseAgyModels(output)
	want := []AgyModel{
		{ID: "gemini-3.8-flash-high", Label: "Gemini 3.8 Flash (High)"},
		{ID: "claude-sonnet-4-5", Label: "Claude Sonnet 4.5"},
		{ID: "gpt-oss-120b", Label: "GPT OSS 120B"},
		{ID: "gemini-3.8-flash-low", Label: "Gemini 3.8 Flash (Low)"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseAgyModels = %#v\nwant %#v", got, want)
	}
}

func TestParseAgyModelsRejectsSpaceAlignedOutput(t *testing.T) {
	output := "gemini-3.8-flash-high    Gemini 3.8 Flash (High)\nclaude-sonnet-4-5      Claude Sonnet 4.5\n"
	if got := ParseAgyModels(output); len(got) != 0 {
		t.Fatalf("ParseAgyModels(space aligned) = %#v, want empty", got)
	}
}

func TestAgyWeight(t *testing.T) {
	cases := []struct {
		id   string
		want int
	}{
		{"gemini-3.8-flash-low", 1},
		{"gemini-3.8-flash-high", 3},
		{"gemini-3.8-flash-medium", 2},
		{"gemini-2.5-flash-lite", 2},
		{"gemini-4-neon-high", 5},
		{"gemini-2.5-pro", 4},
		{"claude-haiku-4-5", 2},
		{"gpt-oss-120b", 2},
		{"gemini-mini", 2},
		{"gemini", 4},
		{"gemini-3-pro-low", 3},
		{"gpt-5.4-xhigh", 5},
		{"claude-sonnet-4-5-minimal", 3},
	}
	for _, tc := range cases {
		if got := agyWeight(tc.id); got != tc.want {
			t.Errorf("agyWeight(%q) = %d, want %d", tc.id, got, tc.want)
		}
	}
}

func TestModelInPool(t *testing.T) {
	cases := []struct {
		id, pool string
		want     bool
	}{
		{"gemini-3.8-flash-high", PoolGemini, true},
		{"Gemini-3.8-Flash-High", PoolGemini, true},
		{"claude-sonnet-4-5", PoolGemini, false},
		{"claude-sonnet-4-5", PoolThreeParty, true},
		{"gpt-oss-120b", PoolThreeParty, true},
		{"GPT-5.4-mini", PoolThreeParty, true},
		{"gemini-3.8-flash-high", PoolThreeParty, false},
		{"other-model", PoolThreeParty, false},
		{"gemini", PoolGemini, false},
		{"gemini-3.8-flash-high", "unknown", false},
	}
	for _, tc := range cases {
		if got := ModelInPool(tc.id, tc.pool); got != tc.want {
			t.Errorf("ModelInPool(%q, %q) = %v, want %v", tc.id, tc.pool, got, tc.want)
		}
	}
}

func modelIDs(models []AgyModel) []string {
	out := make([]string, len(models))
	for i, model := range models {
		out[i] = model.ID
	}
	return out
}

func TestSelectAgyModelGeminiPool(t *testing.T) {
	models := []AgyModel{
		{ID: "gemini-4-neon-high"},
		{ID: "gemini-3.8-flash-high"},
		{ID: "gemini-3.8-flash-medium"},
		{ID: "gemini-2.5-flash-lite"},
		{ID: "gemini-2.5-pro"},
		{ID: "gemini-3.8-flash-low"},
		{ID: "claude-haiku-4-5"},
		{ID: "gpt-oss-120b"},
	}
	got, ok := SelectAgyModel(models, PoolGemini)
	if !ok || got.ID != "gemini-3.8-flash-low" {
		t.Fatalf("SelectAgyModel(Gemini) = %+v, %v; want gemini-3.8-flash-low", got, ok)
	}
}

func TestSelectAgyModelThreePartyPool(t *testing.T) {
	models := []AgyModel{
		{ID: "gemini-3.8-flash-low"},
		{ID: "claude-sonnet-4-5"},
		{ID: "claude-haiku-4-5"},
		{ID: "gpt-oss-120b"},
		{ID: "gpt-5.4"},
	}
	got, ok := SelectAgyModel(models, PoolThreeParty)
	if !ok || got.ID != "gpt-oss-120b" {
		t.Fatalf("SelectAgyModel(3p) = %+v, %v; want gpt-oss-120b", got, ok)
	}
}

func TestSelectAgyModelDeterministicAcrossOrder(t *testing.T) {
	orders := [][]AgyModel{
		{{ID: "gemini-b-flash"}, {ID: "gemini-a-flash"}, {ID: "gemini-c-flash"}},
		{{ID: "gemini-c-flash"}, {ID: "gemini-a-flash"}, {ID: "gemini-b-flash"}},
		{{ID: "gemini-a-flash"}, {ID: "gemini-b-flash"}, {ID: "gemini-c-flash"}},
	}
	for i, models := range orders {
		got, ok := SelectAgyModel(models, PoolGemini)
		if !ok || got.ID != "gemini-a-flash" {
			t.Fatalf("order %d: SelectAgyModel = %+v, %v; want gemini-a-flash", i, got, ok)
		}
	}
}

func TestSelectAgyModelShorterIDWinsAtEqualWeight(t *testing.T) {
	models := []AgyModel{{ID: "gpt-oss-120b"}, {ID: "gpt-oss"}}
	got, ok := SelectAgyModel(models, PoolThreeParty)
	if !ok || got.ID != "gpt-oss" {
		t.Fatalf("SelectAgyModel = %+v, %v; want gpt-oss", got, ok)
	}
}

func TestSelectAgyModelNoCandidate(t *testing.T) {
	if got, ok := SelectAgyModel([]AgyModel{{ID: "gemini-3.8-flash-low"}}, PoolThreeParty); ok {
		t.Fatalf("SelectAgyModel(3p) = %+v, true; want false", got)
	}
	if got, ok := SelectAgyModel([]AgyModel{{ID: "claude-haiku-4-5"}}, PoolGemini); ok {
		t.Fatalf("SelectAgyModel(Gemini) = %+v, true; want false", got)
	}
	if _, ok := SelectAgyModel(nil, PoolGemini); ok {
		t.Fatal("SelectAgyModel(nil) returned ok")
	}
}

func TestParseAndSelectAgyModelsTogether(t *testing.T) {
	output := "gemini-4-neon-high\tGemini 4 Neon (High)\n" +
		"gemini-3.8-flash-high\tGemini 3.8 Flash (High)\n" +
		"gpt-oss-120b\tGPT OSS 120B\n" +
		"claude-haiku-4-5\tClaude Haiku 4.5\n"
	models := ParseAgyModels(output)
	if ids := modelIDs(models); len(ids) != 4 {
		t.Fatalf("parsed IDs = %v", ids)
	}
	gemini, ok := SelectAgyModel(models, PoolGemini)
	if !ok || gemini.ID != "gemini-3.8-flash-high" {
		t.Fatalf("Gemini = %+v, %v", gemini, ok)
	}
	threeParty, ok := SelectAgyModel(models, PoolThreeParty)
	if !ok || threeParty.ID != "gpt-oss-120b" {
		t.Fatalf("3p = %+v, %v; want gpt-oss-120b (same weight as claude-haiku, shorter)", threeParty, ok)
	}
}

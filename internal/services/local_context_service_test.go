package services

import (
	"path/filepath"
	"testing"
)

func TestLocalContextFTSMatchQueryQuotesAgentInput(t *testing.T) {
	got := localContextFTSMatchQuery([]string{"OR", `release"notes`, "desktop"})
	want := `"OR" "release""notes" "desktop"`
	if got != want {
		t.Fatalf("FTS match query = %q, want %q", got, want)
	}
}

func TestLocalContextReadSkipReasonBlocksSensitiveAndProtectedPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if reason := localContextReadSkipReason(filepath.Join(home, "projects", "api-token.md")); reason == "" {
		t.Fatal("sensitive-looking Markdown path must be blocked")
	}
	if reason := localContextReadSkipReason(filepath.Join(home, "Documents", "notes.md")); reason == "" {
		t.Fatal("protected user folder must be blocked")
	}
	if reason := localContextReadSkipReason(filepath.Join(home, ".codex", "skills", "example", "SKILL.md")); reason != "" {
		t.Fatalf("approved local tool path was blocked: %s", reason)
	}
}

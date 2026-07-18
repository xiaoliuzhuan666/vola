package platforms

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/runtimecfg"
)

func TestScanLocalCodexMigrationBuildsStructuredInventory(t *testing.T) {
	home := createCodexMigrationFixtureTree(t)
	t.Setenv("HOME", home)

	scan, err := scanLocalCodexMigration()
	if err != nil {
		t.Fatalf("scanLocalCodexMigration: %v", err)
	}
	if len(scan.ProfileRules) < 2 {
		t.Fatalf("expected profile rules, got %+v", scan.ProfileRules)
	}
	if len(scan.MemoryItems) == 0 {
		t.Fatal("expected memory items")
	}
	hasChronicle := false
	for _, item := range scan.MemoryItems {
		if item.Title == "chronicle/apps/browser" {
			hasChronicle = true
		}
	}
	if !hasChronicle {
		t.Fatalf("expected chronicle memory item, got %+v", scan.MemoryItems)
	}
	if len(scan.Projects) == 0 {
		t.Fatal("expected project summaries")
	}
	if len(scan.Inventory.Bundles) < 2 {
		t.Fatalf("expected imported Codex skill bundles, got %+v", scan.Inventory.Bundles)
	}
	if len(scan.Inventory.Conversations) != 1 {
		t.Fatalf("expected one Codex conversation, got %+v", scan.Inventory.Conversations)
	}
	if len(scan.Tools) == 0 {
		t.Fatal("expected plugin metadata records")
	}
	if len(scan.Automations) == 0 {
		t.Fatal("expected automation metadata records")
	}
	for _, record := range scan.Automations {
		if record.Metadata["schedule"] != "FREQ=DAILY;BYHOUR=9;BYMINUTE=0" {
			t.Fatalf("expected parsed automation schedule, got %+v", record)
		}
		if record.Metadata["prompt"] != "Review the latest imports." {
			t.Fatalf("expected parsed automation prompt, got %+v", record)
		}
	}
	for _, record := range scan.Archives {
		if record.Name == "runtime-state" {
			t.Fatalf("expected runtime-state archive to be excluded, got %+v", scan.Archives)
		}
	}
	convo := scan.Inventory.Conversations[0]
	if convo.ProjectName != "vola" {
		t.Fatalf("expected project name derived from workspace, got %+v", convo)
	}
	if len(convo.Messages) < 4 {
		t.Fatalf("expected conversation messages, got %+v", convo.Messages)
	}
	if convo.Messages[1].Parts[0].Type != "thinking" {
		t.Fatalf("expected reasoning part, got %+v", convo.Messages[1])
	}
	if convo.Messages[2].Parts[0].Type != "tool_call" {
		t.Fatalf("expected tool call part, got %+v", convo.Messages[2])
	}
	if convo.Messages[3].Parts[0].Type != "tool_result" {
		t.Fatalf("expected tool result part, got %+v", convo.Messages[3])
	}
}

func TestPreviewImportCodexIncludesBundlesAndConversations(t *testing.T) {
	home := createCodexMigrationFixtureTree(t)
	t.Setenv("HOME", home)

	preview, err := PreviewImport(context.Background(), &runtimecfg.CLIConfig{}, "codex", "agent")
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}
	names := map[string]bool{}
	for _, category := range preview.Categories {
		names[category.Name] = true
	}
	for _, required := range []string{"profile_rules", "memory_items", "projects", "bundles", "conversations", "agent_artifacts"} {
		if !names[required] {
			t.Fatalf("missing preview category %q in %+v", required, preview.Categories)
		}
	}
}

func TestScanCodexJSONLLinesSkipsOversizedLine(t *testing.T) {
	lines := []string{}
	input := strings.Join([]string{
		`{"id":"before"}`,
		`{"id":"` + strings.Repeat("x", 80) + `"}`,
		`{"id":"after"}`,
	}, "\n")

	err := scanCodexJSONLLinesWithMax(strings.NewReader(input), 32, func(line string) error {
		lines = append(lines, line)
		return nil
	})
	if err != nil {
		t.Fatalf("scanCodexJSONLLinesWithMax: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected two lines after skipping oversized input, got %d: %+v", len(lines), lines)
	}
	if !strings.Contains(lines[0], "before") || !strings.Contains(lines[1], "after") {
		t.Fatalf("unexpected scanned lines: %+v", lines)
	}
}

func TestParseCodexSessionFileSkipsOversizedConversation(t *testing.T) {
	sessionPath := filepath.Join(t.TempDir(), "oversized-session.jsonl")
	writeFixtureFile(t, sessionPath, strings.Repeat("x", codexSessionConversationMaxBytes+1))

	scanned, ok, err := parseCodexSessionFile(sessionPath, false, nil)
	if err != nil {
		t.Fatalf("parseCodexSessionFile: %v", err)
	}
	if !ok {
		t.Fatal("expected oversized session to remain in inventory")
	}
	if scanned.Conversation != nil {
		t.Fatalf("expected oversized conversation to be skipped, got %+v", scanned.Conversation)
	}
	if scanned.Summary.ID != "oversized-session" {
		t.Fatalf("expected summary id from filename, got %+v", scanned.Summary)
	}
	if scanned.SkippedPath != sessionPath {
		t.Fatalf("expected skipped path, got %q", scanned.SkippedPath)
	}
}

func TestParseCodexSessionFileKeepsOversizedConversationMetadata(t *testing.T) {
	sessionPath := filepath.Join(t.TempDir(), "rollout-2026-07-18T10-00-00-session-large.jsonl")
	metadata := `{"timestamp":"2026-07-18T10:00:00Z","type":"session_meta","payload":{"id":"session-large","timestamp":"2026-07-18T10:00:00Z","cwd":"/Users/demo/workspace/vola","originator":"Codex Desktop","source":"desktop","model_provider":"openai"}}` + "\n"
	writeFixtureFile(t, sessionPath, metadata+strings.Repeat("x", codexSessionConversationMaxBytes))
	titles := map[string]codexSessionIndexEntry{
		"session-large": {ID: "session-large", ThreadName: "Large Codex task", UpdatedAt: "2026-07-18T10:30:00Z"},
	}

	scanned, ok, err := parseCodexSessionFile(sessionPath, false, titles)
	if err != nil {
		t.Fatalf("parseCodexSessionFile: %v", err)
	}
	if !ok || scanned.Conversation != nil {
		t.Fatalf("expected metadata-only oversized session, got ok=%v session=%+v", ok, scanned)
	}
	if scanned.Summary.ID != "session-large" || scanned.Summary.ThreadName != "Large Codex task" {
		t.Fatalf("expected source id and indexed title, got %+v", scanned.Summary)
	}
	if scanned.Summary.CWD != "/Users/demo/workspace/vola" || scanned.Summary.UpdatedAt != "2026-07-18T10:30:00Z" {
		t.Fatalf("expected workspace and updated time from metadata, got %+v", scanned.Summary)
	}
	if scanned.SkippedPath != sessionPath {
		t.Fatalf("expected skipped path, got %q", scanned.SkippedPath)
	}
}

func TestReadCodexThreadCatalogUsesReadOnlyMetadata(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "state_5.sqlite")
	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		t.Fatalf("open fixture catalog: %v", err)
	}
	_, err = db.Exec(`CREATE TABLE threads (
		id TEXT PRIMARY KEY,
		rollout_path TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		recency_at INTEGER NOT NULL DEFAULT 0,
		model_provider TEXT NOT NULL,
		cwd TEXT NOT NULL,
		title TEXT NOT NULL,
		archived INTEGER NOT NULL DEFAULT 0,
		thread_source TEXT NOT NULL DEFAULT 'user'
	)`)
	if err != nil {
		t.Fatalf("create fixture catalog: %v", err)
	}
	_, err = db.Exec(`INSERT INTO threads (id, rollout_path, created_at, updated_at, recency_at, model_provider, cwd, title, archived, thread_source)
		VALUES ('session-catalog', '/tmp/session-catalog.jsonl', 1784336400, 1784340000, 1784343600, 'openai', '/Users/demo/workspace/vola', 'Catalog title', 0, 'subagent')`)
	if err != nil {
		t.Fatalf("insert fixture catalog: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE thread_spawn_edges (parent_thread_id TEXT NOT NULL, child_thread_id TEXT NOT NULL PRIMARY KEY, status TEXT NOT NULL)`); err != nil {
		t.Fatalf("create fixture spawn edges: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO thread_spawn_edges (parent_thread_id, child_thread_id, status) VALUES ('parent-session', 'session-catalog', 'open')`); err != nil {
		t.Fatalf("insert fixture spawn edge: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close fixture catalog: %v", err)
	}

	catalog, err := readCodexThreadCatalog(context.Background(), databasePath)
	if err != nil {
		t.Fatalf("readCodexThreadCatalog: %v", err)
	}
	entry, ok := catalog["session-catalog"]
	if !ok {
		t.Fatalf("expected catalog entry, got %+v", catalog)
	}
	if entry.Title != "Catalog title" || entry.CWD != "/Users/demo/workspace/vola" || entry.UpdatedAt != formatCodexCatalogTime(1784343600) {
		t.Fatalf("unexpected catalog entry: %+v", entry)
	}
	if entry.ThreadKind != models.ConversationThreadSubagent || entry.ParentID != "parent-session" {
		t.Fatalf("expected subagent parent metadata, got %+v", entry)
	}
}

func TestMergeCodexThreadCatalogKeepsCatalogOnlyRollout(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	rolloutPath := filepath.Join(home, ".codex", "sessions", "2026", "07", "18", "catalog-only.jsonl")
	writeFixtureFile(t, rolloutPath, `{"type":"event_msg","payload":{}}`+"\n")

	items := mergeCodexThreadCatalog(nil, map[string]codexThreadCatalogEntry{
		"catalog-only": {
			ID: "catalog-only", RolloutPath: rolloutPath, Title: "Catalog only task", ThreadKind: models.ConversationThreadUser,
			CWD: "/Users/demo/workspace/vola", StartedAt: "2026-07-18T10:00:00Z", UpdatedAt: "2026-07-18T10:30:00Z",
		},
	})
	if len(items) != 1 || items[0].ID != "catalog-only" || items[0].FilePath != rolloutPath {
		t.Fatalf("expected catalog-only rollout metadata, got %+v", items)
	}
}

func TestSummarizeCodexSkippedSessionsLimitsExamples(t *testing.T) {
	summary := summarizeCodexSkippedSessions([]string{
		"skip c",
		"skip a",
		"skip b",
		"skip d",
	})
	if !strings.Contains(summary, "Skipped 4 Codex session conversations") {
		t.Fatalf("expected skipped count in summary, got %q", summary)
	}
	if strings.Contains(summary, "skip d") {
		t.Fatalf("expected only three examples, got %q", summary)
	}
}

func TestValueBasedDiscoverSourcesExcludeRuntimeNoise(t *testing.T) {
	home := createCodexMigrationFixtureTree(t)
	createClaudeMigrationFixtureTreeWithRuntimeNoise(t, home)
	t.Setenv("HOME", home)

	codex, err := Resolve("codex")
	if err != nil {
		t.Fatalf("Resolve(codex): %v", err)
	}
	claude, err := Resolve("claude")
	if err != nil {
		t.Fatalf("Resolve(claude): %v", err)
	}

	assertMissingSource(t, codex.DiscoverSources(),
		filepath.Join(home, ".codex", "logs_2.sqlite"),
		filepath.Join(home, ".codex", "state_5.sqlite"),
		filepath.Join(home, ".codex", "shell_snapshots"),
		filepath.Join(home, ".codex", "worktrees"),
		filepath.Join(home, ".codex", ".codex-global-state.json"),
	)
	assertMissingSource(t, claude.DiscoverSources(),
		filepath.Join(home, ".claude", "todos"),
		filepath.Join(home, ".claude", "plans"),
		filepath.Join(home, ".claude", "channels"),
		filepath.Join(home, ".claude", ".credentials.json"),
	)
}

func createCodexMigrationFixtureTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	writeFixtureFile(t, filepath.Join(home, ".codex", "AGENTS.md"), "# Global\n\nKeep answers short.\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "rules", "default.rules"), "prefix_rule(pattern=[\"go\", \"test\", \"./...\"], decision=\"allow\")\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "memories", "team.md"), "Remember the migration fixtures.\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "memories_extensions", "chronicle", "apps", "browser.md"), "Browser sessions are useful for visual checks.\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "config.toml"), strings.Join([]string{
		`model = "gpt-5.4"`,
		`approval_policy = "never"`,
		``,
		`[projects."/Users/demo/workspace/vola"]`,
		`trust_level = "trusted"`,
		``,
		`[mcp_servers.vola-local]`,
		`command = "/usr/local/bin/neu"`,
		`args = ["mcp", "stdio", "--token-env", "VOLA_TOKEN"]`,
		``,
		`[mcp_servers.vola-local.env]`,
		`VOLA_TOKEN = "ndt_test_secret"`,
	}, "\n")+"\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "auth.json"), "{\n  \"auth_mode\": \"chatgpt\",\n  \"tokens\": {\n    \"access_token\": \"secret-access\"\n  }\n}\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "session_index.jsonl"), `{"id":"session-001","thread_name":"Inspect import plan","updated_at":"2026-04-16T10:05:00Z"}`+"\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "sessions", "2026", "04", "16", "session-001.jsonl"), strings.Join([]string{
		`{"timestamp":"2026-04-16T10:00:00Z","type":"session_meta","payload":{"id":"session-001","timestamp":"2026-04-16T10:00:00Z","cwd":"/Users/demo/workspace/vola","originator":"Codex Desktop","cli_version":"0.118.0","source":"desktop","model_provider":"openai"}}`,
		`{"timestamp":"2026-04-16T10:00:01Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Plan the import migration."}]}}`,
		`{"timestamp":"2026-04-16T10:00:02Z","type":"response_item","payload":{"type":"reasoning","summary":[{"type":"summary_text","text":"Reviewing migration structure"}]}}`,
		`{"timestamp":"2026-04-16T10:00:03Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","arguments":"{\"cmd\":\"rg --files\"}","call_id":"call-1"}}`,
		`{"timestamp":"2026-04-16T10:00:04Z","type":"response_item","payload":{"type":"function_call_output","call_id":"call-1","output":"internal/platforms/codex_migration.go"}}`,
		`{"timestamp":"2026-04-16T10:00:05Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Start with a deterministic local scan."}]}}`,
	}, "\n")+"\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "automations", "auto-1", "automation.toml"), strings.Join([]string{
		`name = "Daily import review"`,
		`kind = "heartbeat"`,
		`status = "ACTIVE"`,
		`rrule = "FREQ=DAILY;BYHOUR=9;BYMINUTE=0"`,
		`prompt = "Review the latest imports."`,
	}, "\n")+"\n")
	writeFixtureFile(t, filepath.Join(home, ".agents", "skills", "sample", "SKILL.md"), "# Sample\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "skills", "builtin", "SKILL.md"), "# Builtin\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", ".tmp", "plugins", "plugins", "sample-plugin", ".codex-plugin", "plugin.json"), "{\n  \"name\": \"sample-plugin\",\n  \"version\": \"1.0.0\",\n  \"description\": \"Sample plugin\",\n  \"category\": \"dev\",\n  \"skills\": [\"sample\"],\n  \"mcpServers\": {\"sample\": {}},\n  \"capabilities\": [\"search\"]\n}\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "logs_2.sqlite"), "ignore")
	writeFixtureFile(t, filepath.Join(home, ".codex", "state_5.sqlite"), "ignore")
	writeFixtureFile(t, filepath.Join(home, ".codex", ".codex-global-state.json"), "{}\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "shell_snapshots", "shell.sh"), "echo hi\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "worktrees", "state.txt"), "ignore\n")
	writeFixtureFile(t, filepath.Join(home, ".codex", "history.jsonl"), "{}\n")
	return home
}

func createClaudeMigrationFixtureTreeWithRuntimeNoise(t *testing.T, home string) {
	t.Helper()
	writeFixtureFile(t, filepath.Join(home, ".claude", "todos", "todo.md"), "skip\n")
	writeFixtureFile(t, filepath.Join(home, ".claude", "plans", "plan.md"), "skip\n")
	writeFixtureFile(t, filepath.Join(home, ".claude", "channels", "main.md"), "skip\n")
	writeFixtureFile(t, filepath.Join(home, ".claude", ".credentials.json"), "{\n  \"api_key\": \"secret\"\n}\n")
}

func assertMissingSource(t *testing.T, sources []Source, targets ...string) {
	t.Helper()
	for _, target := range targets {
		for _, source := range sources {
			if source.Path == target {
				t.Fatalf("unexpected source discovered: %s", target)
			}
		}
	}
}

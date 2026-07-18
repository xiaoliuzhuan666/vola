package platforms

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/storage/sqlite"
	"github.com/google/uuid"
)

type LocalConversationDiscovery struct {
	Conversation models.LocalConversation
	Artifacts    []models.LocalConversationArtifact
}

type codexThreadCatalogEntry struct {
	ID            string
	RolloutPath   string
	Title         string
	ThreadKind    string
	ParentID      string
	CWD           string
	StartedAt     string
	UpdatedAt     string
	ModelProvider string
	Archived      bool
}

var localConversationPathPattern = regexp.MustCompile(`(?:[A-Za-z0-9_./~:-]+/)?[A-Za-z0-9_.-]+\.(?:md|mdc|markdown)`)
var localConversationPatchPathPattern = regexp.MustCompile(`(?m)\*\*\*\s+(?:Add|Update|Delete) File:\s*([^\r\n]+)`)

// DiscoverLocalConversations only reads local platform files. It does not
// write FileTree entries or trigger Git mirror synchronization.
func DiscoverLocalConversations(ctx context.Context, platform string, sinceDays int, analyzeArtifacts bool) ([]LocalConversationDiscovery, []string, error) {
	platform = strings.TrimSpace(strings.ToLower(platform))
	if platform == "claude" {
		platform = "claude-code"
	}
	if platform != "codex" && platform != "claude-code" {
		return nil, nil, fmt.Errorf("unsupported conversation platform %q", platform)
	}
	if sinceDays <= 0 {
		sinceDays = 30
	}
	cutoff := time.Now().UTC().Add(-time.Duration(sinceDays) * 24 * time.Hour)
	if platform == "codex" {
		return discoverCodexConversations(ctx, cutoff, analyzeArtifacts)
	}
	return discoverClaudeConversations(ctx, cutoff, analyzeArtifacts)
}

func ReadLocalConversation(platform, sourcePath string) (*sqlite.NormalizedConversation, error) {
	platform = strings.ToLower(strings.TrimSpace(platform))
	sourcePath = filepath.Clean(strings.TrimSpace(sourcePath))
	if sourcePath == "." || !filepath.IsAbs(sourcePath) {
		return nil, fmt.Errorf("conversation source path is invalid")
	}
	switch platform {
	case "codex":
		indexEntries, err := readCodexSessionIndex(expandUser("~/.codex/session_index.jsonl"))
		if err != nil {
			return nil, err
		}
		scanned, ok, err := parseCodexSessionFile(sourcePath, false, indexEntries)
		if err != nil {
			return nil, err
		}
		if !ok || scanned.Conversation == nil {
			return nil, fmt.Errorf("Codex conversation content is unavailable")
		}
		normalized := sqlite.NormalizeLocalConversation(*scanned.Conversation, "codex")
		return &normalized, nil
	case "claude", "claude-code":
		convo, ok, err := parseClaudeConversationFile(sourcePath)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("Claude Code conversation content is unavailable")
		}
		normalized := sqlite.NormalizeLocalConversation(convo, "claude-code")
		return &normalized, nil
	default:
		return nil, fmt.Errorf("unsupported conversation platform %q", platform)
	}
}

func LocalConversationSourceChecksum(sourcePath string) string {
	return localConversationFileChecksum(sourcePath)
}

func AnalyzeLocalConversationDiscovery(item models.LocalConversation) (LocalConversationDiscovery, error) {
	normalized, err := ReadLocalConversation(item.Platform, item.SourcePath)
	if err != nil {
		return LocalConversationDiscovery{}, err
	}
	item.ContentAvailable = true
	item.MessageCount = normalized.TurnCount
	if item.MessageCount <= 0 {
		item.MessageCount = len(normalized.Turns)
	}
	if item.Title == "" || item.Title == item.SourceConversationID {
		item.Title = firstNonEmptyLine(normalized.Title, item.Title)
	}
	if item.StartedAt == "" {
		item.StartedAt = normalized.CreatedAt
	}
	if normalized.UpdatedAt != "" {
		item.UpdatedAt = normalized.UpdatedAt
	}
	if item.Model == "" {
		item.Model = normalized.Model
	}
	item.Summary = normalizedConversationSummary(*normalized)
	return LocalConversationDiscovery{
		Conversation: item,
		Artifacts:    extractLocalConversationArtifacts(item, *normalized),
	}, nil
}

func normalizedConversationSummary(conversation sqlite.NormalizedConversation) string {
	for _, turn := range conversation.Turns {
		if !strings.EqualFold(turn.Role, "assistant") {
			continue
		}
		for _, part := range turn.Parts {
			if part.Type == "text" && strings.TrimSpace(part.Text) != "" {
				return firstNonEmptyLine(part.Text, "")
			}
		}
	}
	return ""
}

func discoverCodexConversations(ctx context.Context, cutoff time.Time, analyzeArtifacts bool) ([]LocalConversationDiscovery, []string, error) {
	indexEntries, err := readCodexSessionIndex(expandUser("~/.codex/session_index.jsonl"))
	if err != nil {
		return nil, nil, err
	}
	summaries := []codexSessionSummary{}
	if _, err := scanCodexSessionMetadataDirectory(&summaries, expandUser("~/.codex/sessions"), false, indexEntries); err != nil {
		return nil, nil, err
	}
	if _, err := scanCodexSessionMetadataDirectory(&summaries, expandUser("~/.codex/archived_sessions"), true, indexEntries); err != nil {
		return nil, nil, err
	}
	if catalog, catalogErr := readCodexThreadCatalog(ctx, expandUser("~/.codex/state_5.sqlite")); catalogErr == nil {
		summaries = mergeCodexThreadCatalog(summaries, catalog)
	}
	summaries = deduplicateCodexSessionSummaries(summaries)
	items := make([]LocalConversationDiscovery, 0, len(summaries))
	sourceIDs := make([]string, 0, len(summaries))
	for _, summary := range summaries {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		updatedAt := parseDiscoveryTime(summary.UpdatedAt)
		info, statErr := os.Lstat(summary.FilePath)
		if updatedAt.IsZero() {
			if statErr == nil {
				updatedAt = info.ModTime()
			}
		}
		if !updatedAt.IsZero() && updatedAt.Before(cutoff) {
			continue
		}
		scanned := codexScannedSession{Summary: summary}
		contentReadable := statErr == nil && info.Mode().IsRegular() && info.Size() <= codexSessionConversationMaxBytes
		if analyzeArtifacts && contentReadable {
			parsed, ok, parseErr := parseCodexSessionFile(summary.FilePath, summary.Archived, indexEntries)
			if parseErr != nil {
				return nil, nil, parseErr
			}
			if ok {
				if parsed.Summary.ID == "" {
					parsed.Summary.ID = summary.ID
				}
				if parsed.Summary.FilePath == "" {
					parsed.Summary.FilePath = summary.FilePath
				}
				parsed.Summary.ThreadKind = summary.ThreadKind
				parsed.Summary.ParentID = summary.ParentID
				parsed.Summary.Archived = summary.Archived
				if summary.ThreadName != "" {
					parsed.Summary.ThreadName = summary.ThreadName
				}
				if summary.CWD != "" {
					parsed.Summary.CWD = summary.CWD
				}
				if summary.StartedAt != "" {
					parsed.Summary.StartedAt = summary.StartedAt
				}
				if summary.UpdatedAt != "" {
					parsed.Summary.UpdatedAt = summary.UpdatedAt
				}
				if summary.ModelProvider != "" {
					parsed.Summary.ModelProvider = summary.ModelProvider
				}
				scanned = parsed
				summary = parsed.Summary
			}
			contentReadable = scanned.Conversation != nil
		}
		sourceID := strings.TrimSpace(summary.ID)
		if sourceID == "" {
			sourceID = stableConversationID("codex", summary.FilePath, summary.StartedAt)
		}
		projectRoot := strings.TrimSpace(summary.CWD)
		if projectRoot != "" {
			projectRoot = filepath.Clean(projectRoot)
		}
		item := models.LocalConversation{
			ID:                   uuid.New(),
			Platform:             "codex",
			SourceConversationID: sourceID,
			Title:                strings.TrimSpace(summary.ThreadName),
			ProjectRoot:          projectRoot,
			ProjectOrigin:        "source",
			SourcePath:           summary.FilePath,
			StartedAt:            summary.StartedAt,
			UpdatedAt:            summary.UpdatedAt,
			Model:                summary.ModelProvider,
			ThreadKind:           firstNonEmptyLine(summary.ThreadKind, models.ConversationThreadUser),
			ParentSourceID:       strings.TrimSpace(summary.ParentID),
			ContentAvailable:     contentReadable,
			SourceChecksum:       localConversationFileChecksum(summary.FilePath),
			StoragePolicy:        models.ConversationPolicyAsk,
			PolicyOrigin:         "account",
			ImportOrigin:         models.ConversationImportLocalScan,
			ScanStatus:           models.ConversationScanActive,
			SyntheticID:          strings.TrimSpace(summary.ID) == "",
		}
		if item.ProjectRoot != "" && item.ProjectRoot != "." {
			item.ProjectName = filepath.Base(item.ProjectRoot)
		}
		if item.Title == "" {
			item.Title = sourceID
		}
		if scanned.Conversation != nil {
			if item.Title == sourceID {
				item.Title = firstNonEmptyLine(scanned.Conversation.Name, item.Title)
			}
			item.Summary = firstNonEmptyLine(scanned.Conversation.Summary, "")
			item.MessageCount = len(scanned.Conversation.Messages)
			if item.StartedAt == "" {
				item.StartedAt = scanned.Conversation.StartedAt
			}
			if item.UpdatedAt == "" && len(scanned.Conversation.Messages) > 0 {
				item.UpdatedAt = scanned.Conversation.Messages[len(scanned.Conversation.Messages)-1].Timestamp
			}
		}
		if item.UpdatedAt == "" && !updatedAt.IsZero() {
			item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		}
		var artifacts []models.LocalConversationArtifact
		if analyzeArtifacts && scanned.Conversation != nil {
			artifacts = extractLocalConversationArtifacts(item, sqlite.NormalizeLocalConversation(*scanned.Conversation, "codex"))
		}
		items = append(items, LocalConversationDiscovery{Conversation: item, Artifacts: artifacts})
		sourceIDs = append(sourceIDs, sourceID)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Conversation.UpdatedAt > items[j].Conversation.UpdatedAt })
	return items, sourceIDs, nil
}

func readCodexThreadCatalog(ctx context.Context, path string) (map[string]codexThreadCatalogEntry, error) {
	result := map[string]codexThreadCatalogEntry{}
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return result, nil
		}
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return result, nil
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout=1000"); err != nil {
		return nil, err
	}
	if _, err := db.ExecContext(ctx, "PRAGMA query_only=ON"); err != nil {
		return nil, err
	}
	columns, err := codexThreadCatalogColumns(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, required := range []string{"id", "rollout_path", "created_at", "updated_at", "model_provider", "cwd", "title", "archived"} {
		if !columns[required] {
			return nil, fmt.Errorf("Codex thread catalog is missing column %q", required)
		}
	}
	recencyColumn := "updated_at"
	if columns["recency_at"] {
		recencyColumn = "CASE WHEN recency_at > 0 THEN recency_at ELSE updated_at END"
	}
	threadKindColumn := "'user'"
	if columns["thread_source"] {
		threadKindColumn = "thread_source"
	}
	rows, err := db.QueryContext(ctx, `SELECT id, rollout_path, created_at, `+recencyColumn+`, model_provider, cwd, title, archived, `+threadKindColumn+` FROM threads`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item codexThreadCatalogEntry
		var createdAt, updatedAt int64
		var archived int
		if err := rows.Scan(&item.ID, &item.RolloutPath, &createdAt, &updatedAt, &item.ModelProvider, &item.CWD, &item.Title, &archived, &item.ThreadKind); err != nil {
			return nil, err
		}
		item.ID = strings.TrimSpace(item.ID)
		if item.ID == "" {
			continue
		}
		item.RolloutPath = filepath.Clean(strings.TrimSpace(item.RolloutPath))
		item.Title = strings.TrimSpace(item.Title)
		item.ThreadKind = normalizeCodexThreadKind(item.ThreadKind)
		item.CWD = strings.TrimSpace(item.CWD)
		item.StartedAt = formatCodexCatalogTime(createdAt)
		item.UpdatedAt = formatCodexCatalogTime(updatedAt)
		item.ModelProvider = strings.TrimSpace(item.ModelProvider)
		item.Archived = archived != 0
		result[item.ID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	edges, edgeErr := db.QueryContext(ctx, `SELECT parent_thread_id, child_thread_id FROM thread_spawn_edges`)
	if edgeErr == nil {
		defer edges.Close()
		for edges.Next() {
			var parentID, childID string
			if err := edges.Scan(&parentID, &childID); err != nil {
				return nil, err
			}
			childID = strings.TrimSpace(childID)
			entry, ok := result[childID]
			if !ok {
				continue
			}
			entry.ParentID = strings.TrimSpace(parentID)
			result[childID] = entry
		}
		if err := edges.Err(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func normalizeCodexThreadKind(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case models.ConversationThreadSubagent:
		return models.ConversationThreadSubagent
	case models.ConversationThreadAutomation:
		return models.ConversationThreadAutomation
	default:
		return models.ConversationThreadUser
	}
}

func codexThreadCatalogColumns(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(threads)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var position, notNull, primaryKey int
		var name, columnType string
		var defaultValue interface{}
		if err := rows.Scan(&position, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		columns[strings.ToLower(strings.TrimSpace(name))] = true
	}
	return columns, rows.Err()
}

func formatCodexCatalogTime(value int64) string {
	if value <= 0 {
		return ""
	}
	if value > 10_000_000_000 {
		return time.UnixMilli(value).UTC().Format(time.RFC3339Nano)
	}
	return time.Unix(value, 0).UTC().Format(time.RFC3339Nano)
}

func mergeCodexThreadCatalog(items []codexSessionSummary, catalog map[string]codexThreadCatalogEntry) []codexSessionSummary {
	seen := map[string]struct{}{}
	for index := range items {
		id := strings.TrimSpace(items[index].ID)
		seen[id] = struct{}{}
		entry, ok := catalog[id]
		if !ok {
			continue
		}
		if entry.Title != "" {
			items[index].ThreadName = entry.Title
		}
		items[index].ThreadKind = entry.ThreadKind
		items[index].ParentID = entry.ParentID
		if entry.CWD != "" {
			items[index].CWD = entry.CWD
		}
		if entry.StartedAt != "" {
			items[index].StartedAt = entry.StartedAt
		}
		if entry.UpdatedAt != "" {
			items[index].UpdatedAt = entry.UpdatedAt
		}
		if entry.ModelProvider != "" {
			items[index].ModelProvider = entry.ModelProvider
		}
		items[index].Archived = entry.Archived
	}
	for id, entry := range catalog {
		if _, ok := seen[id]; ok || !isSafeCodexCatalogRolloutPath(entry.RolloutPath) {
			continue
		}
		items = append(items, codexSessionSummary{
			ID: id, ThreadName: entry.Title, ThreadKind: entry.ThreadKind, ParentID: entry.ParentID,
			CWD: entry.CWD, StartedAt: entry.StartedAt, UpdatedAt: entry.UpdatedAt,
			ModelProvider: entry.ModelProvider, FilePath: entry.RolloutPath, Archived: entry.Archived,
		})
	}
	return items
}

func isSafeCodexCatalogRolloutPath(raw string) bool {
	target := filepath.Clean(strings.TrimSpace(raw))
	if target == "." || !filepath.IsAbs(target) {
		return false
	}
	info, err := os.Lstat(target)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	resolvedTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return false
	}
	for _, root := range []string{expandUser("~/.codex/sessions"), expandUser("~/.codex/archived_sessions")} {
		resolvedRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		relative, err := filepath.Rel(resolvedRoot, resolvedTarget)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

func deduplicateCodexSessionSummaries(items []codexSessionSummary) []codexSessionSummary {
	byID := map[string]codexSessionSummary{}
	order := []string{}
	for _, item := range items {
		key := strings.TrimSpace(item.ID)
		if key == "" {
			key = filepath.Clean(item.FilePath)
		}
		current, ok := byID[key]
		if !ok {
			byID[key] = item
			order = append(order, key)
			continue
		}
		currentTime := parseDiscoveryTime(current.UpdatedAt)
		itemTime := parseDiscoveryTime(item.UpdatedAt)
		preferItem := current.Archived && !item.Archived
		if current.Archived == item.Archived && itemTime.After(currentTime) {
			preferItem = true
		}
		if preferItem {
			byID[key] = item
		}
	}
	result := make([]codexSessionSummary, 0, len(order))
	for _, key := range order {
		result = append(result, byID[key])
	}
	return result
}

func discoverClaudeConversations(ctx context.Context, cutoff time.Time, analyzeArtifacts bool) ([]LocalConversationDiscovery, []string, error) {
	root := expandUser("~/.claude/projects")
	items := []LocalConversationDiscovery{}
	sourceIDs := []string{}
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return items, sourceIDs, nil
		}
		return nil, nil, err
	}
	if !info.IsDir() {
		return items, sourceIDs, nil
	}
	err = filepath.Walk(root, func(path string, fileInfo os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if fileInfo.IsDir() || !strings.HasSuffix(strings.ToLower(fileInfo.Name()), ".jsonl") {
			return nil
		}
		updatedAt := fileInfo.ModTime()
		convo, ok, parseErr := parseClaudeConversationFile(path)
		if parseErr != nil {
			return parseErr
		}
		if !ok {
			return nil
		}
		if parsed := parseDiscoveryTime(conversationLastTimestamp(convo)); !parsed.IsZero() {
			updatedAt = parsed
		}
		if updatedAt.Before(cutoff) {
			return nil
		}
		sourceID := strings.TrimSpace(convo.SessionID)
		if sourceID == "" {
			sourceID = stableConversationID("claude-code", path, convo.StartedAt)
		}
		projectName := strings.TrimSpace(convo.ProjectName)
		item := models.LocalConversation{
			ID:                   uuid.New(),
			Platform:             "claude-code",
			SourceConversationID: sourceID,
			Title:                firstNonEmptyLine(convo.Name, sourceID),
			ProjectName:          projectName,
			ProjectOrigin:        "source",
			SourcePath:           path,
			StartedAt:            convo.StartedAt,
			UpdatedAt:            updatedAt.UTC().Format(time.RFC3339),
			Summary:              convo.Summary,
			MessageCount:         len(convo.Messages),
			ThreadKind:           models.ConversationThreadUser,
			ContentAvailable:     true,
			SourceChecksum:       localConversationFileChecksum(path),
			StoragePolicy:        models.ConversationPolicyAsk,
			PolicyOrigin:         "account",
			ImportOrigin:         models.ConversationImportLocalScan,
			ScanStatus:           models.ConversationScanActive,
		}
		var artifacts []models.LocalConversationArtifact
		if analyzeArtifacts {
			artifacts = extractLocalConversationArtifacts(item, sqlite.NormalizeLocalConversation(convo, "claude-code"))
		}
		items = append(items, LocalConversationDiscovery{Conversation: item, Artifacts: artifacts})
		sourceIDs = append(sourceIDs, sourceID)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Conversation.UpdatedAt > items[j].Conversation.UpdatedAt })
	return items, sourceIDs, nil
}

func conversationLastTimestamp(convo sqlite.ClaudeConversation) string {
	for i := len(convo.Messages) - 1; i >= 0; i-- {
		if timestamp := strings.TrimSpace(convo.Messages[i].Timestamp); timestamp != "" {
			return timestamp
		}
	}
	return convo.StartedAt
}

func parseDiscoveryTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05 -0700 MST"} {
		if value, err := time.Parse(layout, raw); err == nil {
			return value
		}
	}
	return time.Time{}
}

func stableConversationID(platform, sourcePath, startedAt string) string {
	hash := sha256.Sum256([]byte(platform + "\x00" + filepath.Clean(sourcePath) + "\x00" + startedAt))
	return "synthetic-" + hex.EncodeToString(hash[:12])
}

func localConversationFileChecksum(path string) string {
	pathInfo, err := os.Lstat(path)
	if err != nil || !pathInfo.Mode().IsRegular() {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	if info.Size() > 32<<20 {
		return fmt.Sprintf("stat:%d:%d", info.Size(), info.ModTime().UnixNano())
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return ""
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func extractLocalConversationArtifacts(conversation models.LocalConversation, normalized sqlite.NormalizedConversation) []models.LocalConversationArtifact {
	byKey := map[string]models.LocalConversationArtifact{}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for turnIndex, turn := range normalized.Turns {
		for partIndex, part := range turn.Parts {
			if strings.TrimSpace(part.Type) != "tool_call" {
				continue
			}
			toolName := strings.ToLower(strings.TrimSpace(part.Name))
			write := isConversationWriteTool(toolName)
			relationship := "referenced"
			evidenceType := "tool_reference"
			status := models.ArtifactReviewCandidate
			confidence := 0.72
			if write {
				relationship = "updated"
				evidenceType = "tool_write"
				status = models.ArtifactReviewConfirmed
				confidence = 0.99
				if strings.Contains(toolName, "add") || strings.Contains(part.ArgsText, "*** Add File") {
					relationship = "created"
				}
				if part.ArgsTruncated {
					status = models.ArtifactReviewCandidate
					confidence = 0.65
				}
			}
			paths := extractConversationPaths(part.ArgsText)
			if strings.Contains(toolName, "apply_patch") {
				for _, match := range localConversationPatchPathPattern.FindAllStringSubmatch(part.ArgsText, -1) {
					if len(match) > 1 {
						paths = append(paths, strings.TrimSpace(match[1]))
					}
				}
			}
			for _, rawPath := range paths {
				path, ok := resolveConversationArtifactPath(conversation.ProjectRoot, rawPath)
				if !ok || !isConversationArtifactPath(path) {
					continue
				}
				artifact := buildLocalConversationArtifact(conversation, path, relationship, evidenceType,
					fmt.Sprintf("turn_%04d/part_%02d", turnIndex+1, partIndex+1), confidence, status, now)
				mergeConversationArtifact(byKey, artifact)
			}
		}
		for _, path := range localConversationPathPattern.FindAllString(turnText(turn), -1) {
			resolved, ok := resolveConversationArtifactPath(conversation.ProjectRoot, path)
			if !ok || !isConversationArtifactPath(resolved) {
				continue
			}
			artifact := buildLocalConversationArtifact(conversation, resolved, "referenced", "text_reference",
				fmt.Sprintf("turn_%04d/text", turnIndex+1), 0.45, models.ArtifactReviewCandidate, now)
			mergeConversationArtifact(byKey, artifact)
		}
	}
	items := make([]models.LocalConversationArtifact, 0, len(byKey))
	for _, item := range byKey {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].SourcePath < items[j].SourcePath })
	return items
}

func turnText(turn sqlite.NormalizedTurn) string {
	parts := make([]string, 0, len(turn.Parts)+1)
	for _, part := range turn.Parts {
		parts = append(parts, part.Text, part.ArgsText)
	}
	return strings.Join(append(parts, ""), "\n")
}

func extractConversationPaths(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	paths := []string{}
	var value interface{}
	if json.Unmarshal([]byte(raw), &value) == nil {
		collectConversationJSONPaths(value, &paths)
	}
	paths = append(paths, localConversationPathPattern.FindAllString(raw, -1)...)
	return uniqueConversationStrings(paths)
}

func collectConversationJSONPaths(value interface{}, paths *[]string) {
	switch typed := value.(type) {
	case map[string]interface{}:
		for key, child := range typed {
			key = strings.ToLower(strings.TrimSpace(key))
			if key == "path" || key == "file_path" || key == "filename" || key == "target_file" || key == "output_file" {
				if text, ok := child.(string); ok {
					*paths = append(*paths, text)
				}
			}
			collectConversationJSONPaths(child, paths)
		}
	case []interface{}:
		for _, child := range typed {
			collectConversationJSONPaths(child, paths)
		}
	}
}

func uniqueConversationStrings(values []string) []string {
	seen := map[string]struct{}{}
	result := []string{}
	for _, value := range values {
		value = strings.Trim(strings.TrimSpace(value), "`'\"")
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func resolveConversationArtifactPath(projectRoot, raw string) (string, bool) {
	raw = strings.TrimSpace(strings.Trim(raw, "`'\""))
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return "", false
	}
	if strings.HasPrefix(raw, "~") {
		raw = expandUser(raw)
	}
	if filepath.IsAbs(raw) {
		return filepath.Clean(raw), true
	}
	projectRoot = strings.TrimSpace(projectRoot)
	if projectRoot == "" || !filepath.IsAbs(projectRoot) {
		return "", false
	}
	clean := filepath.Clean(filepath.Join(projectRoot, raw))
	rel, err := filepath.Rel(projectRoot, clean)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", false
	}
	return clean, true
}

func isConversationArtifactPath(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	ext := strings.ToLower(filepath.Ext(path))
	return name == "skill.md" || ext == ".md" || ext == ".mdc" || ext == ".markdown"
}

func buildLocalConversationArtifact(conversation models.LocalConversation, path, relationship, evidenceType, evidenceRef string, confidence float64, status, now string) models.LocalConversationArtifact {
	name := filepath.Base(path)
	return models.LocalConversationArtifact{
		ID:           uuid.New(),
		ArtifactType: classifyConversationArtifact(path),
		Relationship: relationship,
		SourcePath:   path,
		DisplayName:  name,
		ProjectName:  conversation.ProjectName,
		EvidenceType: evidenceType,
		EvidenceRef:  evidenceRef,
		Confidence:   confidence,
		ReviewStatus: status,
		ReviewedBy:   "system",
		Checksum:     localConversationFileChecksum(path),
		Available:    fileExists(path),
		DetectedAt:   now,
		UpdatedAt:    now,
	}
}

func mergeConversationArtifact(target map[string]models.LocalConversationArtifact, artifact models.LocalConversationArtifact) {
	key := artifact.SourcePath + "\x00" + artifact.Relationship
	current, ok := target[key]
	if !ok || artifact.Confidence > current.Confidence {
		target[key] = artifact
	}
}

func classifyConversationArtifact(path string) string {
	lower := strings.ToLower(filepath.ToSlash(path))
	name := strings.ToLower(filepath.Base(path))
	if name == "skill.md" || strings.Contains(lower, "/skills/") {
		return "skill"
	}
	if strings.Contains(lower, "decision") || strings.Contains(lower, "adr") {
		return "decision"
	}
	if strings.Contains(lower, "report") || strings.Contains(lower, "audit") || strings.Contains(lower, "research") {
		return "report"
	}
	if ext := strings.ToLower(filepath.Ext(path)); ext == ".md" || ext == ".markdown" {
		return "markdown"
	}
	return "other"
}

func isConversationWriteTool(name string) bool {
	for _, marker := range []string{"write", "create", "edit", "patch", "save", "move", "rename"} {
		if strings.Contains(name, marker) {
			return true
		}
	}
	return false
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

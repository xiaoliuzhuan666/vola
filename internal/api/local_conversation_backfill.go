package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/hubpath"
	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/services"
	sqlitestorage "github.com/agi-bar/vola/internal/storage/sqlite"
	"github.com/google/uuid"
)

func (s *Server) backfillLegacyConversations(ctx context.Context, userID uuid.UUID) (int, error) {
	if s == nil || s.FileTreeService == nil || s.LocalConversationService == nil || !s.LocalConversationService.Enabled() {
		return 0, nil
	}
	platformEntries, err := s.FileTreeService.List(ctx, userID, "/conversations", models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, services.ErrEntryNotFound) {
			return 0, nil
		}
		return 0, err
	}
	backfilled := 0
	for _, platformEntry := range platformEntries {
		if !platformEntry.IsDirectory {
			continue
		}
		platformRoot := strings.TrimSuffix(hubpath.NormalizeStorage(platformEntry.Path), "/")
		platform := path.Base(platformRoot)
		if platform == "" || platform == "." || platform == "/" {
			continue
		}
		manifest, manifestErr := s.readLegacyConversationManifest(ctx, userID, platform)
		if manifestErr != nil {
			slog.Warn("legacy conversation manifest could not be read", "platform", platform, "error", manifestErr)
			manifest = map[string]map[string]interface{}{}
		}
		bundleEntries, listErr := s.FileTreeService.List(ctx, userID, platformRoot, models.TrustLevelFull)
		if listErr != nil {
			if errors.Is(listErr, services.ErrEntryNotFound) {
				continue
			}
			return backfilled, listErr
		}
		for _, bundleEntry := range bundleEntries {
			if !bundleEntry.IsDirectory {
				continue
			}
			root := strings.TrimSuffix(hubpath.NormalizeStorage(bundleEntry.Path), "/")
			candidate, artifacts, ok, candidateErr := s.buildLegacyConversationCandidate(ctx, userID, platform, root, bundleEntry, manifest[root])
			if candidateErr != nil {
				slog.Warn("legacy conversation bundle could not be backfilled", "path", root, "error", candidateErr)
				continue
			}
			if !ok {
				continue
			}
			if _, err := s.LocalConversationService.Backfill(ctx, userID, candidate, artifacts); err != nil {
				return backfilled, err
			}
			backfilled++
		}
	}
	return backfilled, nil
}

func (s *Server) readLegacyConversationManifest(ctx context.Context, userID uuid.UUID, platform string) (map[string]map[string]interface{}, error) {
	result := map[string]map[string]interface{}{}
	entry, err := s.FileTreeService.Read(ctx, userID, hubpath.ConversationIndexPath(platform), models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, services.ErrEntryNotFound) {
			return result, nil
		}
		return nil, err
	}
	var items []map[string]interface{}
	if err := json.Unmarshal([]byte(entry.Content), &items); err != nil {
		return nil, err
	}
	for _, item := range items {
		root := strings.TrimSuffix(hubpath.NormalizeStorage(legacyConversationString(item, "root_path")), "/")
		if root != "" && root != "/" {
			result[root] = item
		}
	}
	return result, nil
}

func (s *Server) buildLegacyConversationCandidate(ctx context.Context, userID uuid.UUID, platform, root string, bundle models.FileTreeEntry, manifest map[string]interface{}) (models.LocalConversation, []models.LocalConversationArtifact, bool, error) {
	conversationEntry, err := s.readOptionalConversationEntry(ctx, userID, path.Join(root, "conversation.json"))
	if err != nil {
		return models.LocalConversation{}, nil, false, err
	}
	transcriptEntry, err := s.readOptionalConversationEntry(ctx, userID, path.Join(root, "conversation.md"))
	if err != nil {
		return models.LocalConversation{}, nil, false, err
	}
	indexEntry, err := s.readOptionalConversationEntry(ctx, userID, path.Join(root, "index.json"))
	if err != nil {
		return models.LocalConversation{}, nil, false, err
	}
	artifactsEntry, err := s.readOptionalConversationEntry(ctx, userID, path.Join(root, "artifacts.json"))
	if err != nil {
		return models.LocalConversation{}, nil, false, err
	}
	if conversationEntry == nil && transcriptEntry == nil && indexEntry == nil && artifactsEntry == nil {
		return models.LocalConversation{}, nil, false, nil
	}

	var normalized sqlitestorage.NormalizedConversation
	if conversationEntry != nil {
		if err := json.Unmarshal([]byte(conversationEntry.Content), &normalized); err != nil {
			return models.LocalConversation{}, nil, false, fmt.Errorf("parse conversation.json: %w", err)
		}
	}
	indexData := map[string]interface{}{}
	if indexEntry != nil && strings.TrimSpace(indexEntry.Content) != "" {
		if err := json.Unmarshal([]byte(indexEntry.Content), &indexData); err != nil {
			return models.LocalConversation{}, nil, false, fmt.Errorf("parse index.json: %w", err)
		}
	}

	sourcePlatform := firstLegacyConversationValue(
		normalized.SourcePlatform,
		legacyConversationString(indexData, "source_platform"),
		legacyConversationString(indexData, "platform"),
		legacyConversationString(bundle.Metadata, "source_platform"),
		platform,
	)
	sourceID := firstLegacyConversationValue(
		normalized.SourceConversationID,
		legacyConversationString(indexData, "source_conversation_id"),
		legacyConversationString(bundle.Metadata, "source_conversation_id"),
		legacyConversationString(manifest, "source_conversation_id"),
		legacyConversationString(manifest, "session_id"),
	)
	syntheticID := false
	if sourceID == "" {
		hash := sha256.Sum256([]byte(sourcePlatform + "\x00" + root))
		sourceID = "legacy-hub-" + hex.EncodeToString(hash[:12])
		syntheticID = true
	}
	title := firstLegacyConversationValue(
		normalized.Title,
		legacyConversationString(indexData, "title"),
		legacyConversationString(bundle.Metadata, "conversation_title"),
		legacyConversationString(manifest, "title"),
		path.Base(root),
	)
	projectName := firstLegacyConversationValue(
		normalized.ProjectName,
		legacyConversationString(indexData, "project_name"),
		legacyConversationString(bundle.Metadata, "conversation_project_name"),
		legacyConversationString(manifest, "project_name"),
	)
	startedAt := firstLegacyConversationValue(
		normalized.CreatedAt,
		legacyConversationString(indexData, "started_at"),
		legacyConversationString(bundle.Metadata, "conversation_started_at"),
		legacyConversationString(manifest, "started_at"),
	)
	updatedAt := firstLegacyConversationValue(
		normalized.UpdatedAt,
		legacyConversationString(indexData, "updated_at"),
		legacyConversationString(bundle.Metadata, "conversation_ended_at"),
		legacyConversationString(manifest, "updated_at"),
	)
	if updatedAt == "" && !bundle.UpdatedAt.IsZero() {
		updatedAt = bundle.UpdatedAt.UTC().Format(time.RFC3339Nano)
	}
	messageCount := normalized.TurnCount
	if messageCount <= 0 {
		messageCount = len(normalized.Turns)
	}
	if messageCount <= 0 {
		messageCount = firstLegacyConversationInt(
			legacyConversationInt(indexData, "message_count"),
			legacyConversationInt(bundle.Metadata, "conversation_message_count"),
			legacyConversationInt(manifest, "message_count"),
		)
	}
	sourcePath := firstLegacyConversationPath(normalized.SourcePaths)
	if sourcePath == "" {
		sourcePath = firstLegacyConversationPath(legacyConversationStrings(manifest, "source_paths"))
	}
	hubContentAvailable := conversationEntry != nil && transcriptEntry != nil
	importOrigin := models.ConversationImportLegacyHubArchive
	if legacyConversationString(indexData, "version") == "vola.conversation-index/v1" || legacyConversationString(bundle.Metadata, "storage_policy") != "" {
		importOrigin = models.ConversationImportHubSync
	}
	policy := models.ConversationPolicyHubIndex
	if hubContentAvailable {
		policy = models.ConversationPolicyHubFull
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	artifacts, err := legacyConversationArtifacts(artifactsEntry)
	if err != nil {
		return models.LocalConversation{}, nil, false, err
	}
	return models.LocalConversation{
		ID:                   uuid.New(),
		Platform:             sourcePlatform,
		SourceConversationID: sourceID,
		Title:                title,
		ProjectName:          projectName,
		ProjectOrigin:        "hub",
		SourcePath:           sourcePath,
		StartedAt:            startedAt,
		UpdatedAt:            updatedAt,
		MessageCount:         messageCount,
		Model:                firstLegacyConversationValue(normalized.Model, legacyConversationString(bundle.Metadata, "conversation_model")),
		ThreadKind:           models.ConversationThreadUser,
		ContentAvailable:     legacyLocalConversationSourceAvailable(sourcePath),
		StoragePolicy:        policy,
		PolicyOrigin:         importOrigin,
		HubBundlePath:        root,
		HubContentAvailable:  hubContentAvailable,
		ImportOrigin:         importOrigin,
		ScanStatus:           models.ConversationScanActive,
		LastScannedAt:        now,
		CreatedAt:            now,
		SyntheticID:          syntheticID,
	}, artifacts, true, nil
}

func (s *Server) readOptionalConversationEntry(ctx context.Context, userID uuid.UUID, target string) (*models.FileTreeEntry, error) {
	entry, err := s.FileTreeService.Read(ctx, userID, target, models.TrustLevelFull)
	if errors.Is(err, services.ErrEntryNotFound) {
		return nil, nil
	}
	return entry, err
}

func legacyConversationArtifacts(entry *models.FileTreeEntry) ([]models.LocalConversationArtifact, error) {
	if entry == nil || strings.TrimSpace(entry.Content) == "" {
		return nil, nil
	}
	var document struct {
		Artifacts []map[string]interface{} `json:"artifacts"`
	}
	if err := json.Unmarshal([]byte(entry.Content), &document); err != nil {
		return nil, fmt.Errorf("parse artifacts.json: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	items := make([]models.LocalConversationArtifact, 0, len(document.Artifacts))
	for _, raw := range document.Artifacts {
		sourceRef := firstLegacyConversationValue(
			legacyConversationString(raw, "source_ref"),
			legacyConversationString(raw, "source_path"),
			legacyConversationString(raw, "hub_path"),
		)
		if sourceRef == "" {
			continue
		}
		itemID := uuid.New()
		reviewStatus := legacyConversationString(raw, "review_status")
		switch reviewStatus {
		case models.ArtifactReviewConfirmed, models.ArtifactReviewRejected, models.ArtifactReviewCandidate:
		default:
			reviewStatus = models.ArtifactReviewCandidate
		}
		relationship := legacyConversationString(raw, "relationship")
		if relationship == "" {
			relationship = "referenced"
		}
		displayName := legacyConversationString(raw, "display_name")
		if displayName == "" {
			displayName = path.Base(sourceRef)
		}
		items = append(items, models.LocalConversationArtifact{
			ID: itemID, ArtifactType: legacyConversationString(raw, "artifact_type"), Relationship: relationship,
			SourcePath: sourceRef, HubPath: legacyConversationString(raw, "hub_path"), DisplayName: displayName,
			ProjectName: legacyConversationString(raw, "project_name"), EvidenceType: legacyConversationString(raw, "evidence_type"),
			EvidenceRef: legacyConversationString(raw, "evidence_ref"), Confidence: legacyConversationFloat(raw, "confidence"),
			ReviewStatus: reviewStatus, ReviewedBy: firstLegacyConversationValue(legacyConversationString(raw, "reviewed_by"), "system"),
			Checksum: legacyConversationString(raw, "checksum"), Available: false, DetectedAt: now, UpdatedAt: now,
		})
	}
	return items, nil
}

func legacyConversationString(source map[string]interface{}, key string) string {
	if source == nil {
		return ""
	}
	value, ok := source[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}

func legacyConversationInt(source map[string]interface{}, key string) int {
	if source == nil {
		return 0
	}
	switch typed := source[key].(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	case int64:
		return int(typed)
	case json.Number:
		value, _ := typed.Int64()
		return int(value)
	case string:
		value, _ := strconv.Atoi(strings.TrimSpace(typed))
		return value
	default:
		return 0
	}
}

func legacyConversationFloat(source map[string]interface{}, key string) float64 {
	if source == nil {
		return 0
	}
	switch typed := source[key].(type) {
	case float64:
		return typed
	case json.Number:
		value, _ := typed.Float64()
		return value
	case string:
		value, _ := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return value
	default:
		return 0
	}
}

func legacyConversationStrings(source map[string]interface{}, key string) []string {
	if source == nil {
		return nil
	}
	switch typed := source[key].(type) {
	case []string:
		return append([]string{}, typed...)
	case []interface{}:
		result := []string{}
		for _, value := range typed {
			if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
				result = append(result, strings.TrimSpace(text))
			}
		}
		return result
	default:
		return nil
	}
}

func firstLegacyConversationValue(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func firstLegacyConversationInt(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func firstLegacyConversationPath(values []string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return filepath.Clean(value)
		}
	}
	return ""
}

func legacyLocalConversationSourceAvailable(sourcePath string) bool {
	if sourcePath == "" || !filepath.IsAbs(sourcePath) {
		return false
	}
	info, err := os.Lstat(sourcePath)
	return err == nil && info.Mode().IsRegular()
}

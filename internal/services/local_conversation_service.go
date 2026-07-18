package services

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/agi-bar/vola/internal/models"
	"github.com/google/uuid"
)

type LocalConversationRepository interface {
	UpsertConversation(context.Context, uuid.UUID, models.LocalConversation) (*models.LocalConversation, error)
	BackfillConversation(context.Context, uuid.UUID, models.LocalConversation) (*models.LocalConversation, error)
	UpsertArtifacts(context.Context, uuid.UUID, []models.LocalConversationArtifact) error
	MarkMissing(context.Context, uuid.UUID, string, string, []string, string) error
	ListConversations(context.Context, uuid.UUID, models.LocalConversationListFilter) ([]models.LocalConversation, bool, error)
	GetConversation(context.Context, uuid.UUID, uuid.UUID) (*models.LocalConversationDetail, error)
	GetConversationBySource(context.Context, uuid.UUID, string, string) (*models.LocalConversation, error)
	UpdateArtifact(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string, string, string) (*models.LocalConversationArtifact, error)
	UpdateProject(context.Context, uuid.UUID, uuid.UUID, string, string) (*models.LocalConversation, error)
	SavePreference(context.Context, uuid.UUID, models.ConversationStoragePreference) (*models.ConversationStoragePreference, error)
	ListPreferences(context.Context, uuid.UUID) ([]models.ConversationStoragePreference, error)
	DeletePreference(context.Context, uuid.UUID, string, string, string) (bool, error)
	UpdateHubState(context.Context, uuid.UUID, uuid.UUID, string, string) error
	ListUploadedConversations(context.Context, uuid.UUID, string) ([]models.LocalConversation, error)
}

type LocalConversationService struct {
	repo LocalConversationRepository
}

func NewLocalConversationService(repo LocalConversationRepository) *LocalConversationService {
	return &LocalConversationService{repo: repo}
}

func (s *LocalConversationService) Enabled() bool {
	return s != nil && s.repo != nil
}

func (s *LocalConversationService) Upsert(ctx context.Context, userID uuid.UUID, item models.LocalConversation, artifacts []models.LocalConversationArtifact) (*models.LocalConversation, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("local conversation service not configured")
	}
	stored, err := s.repo.UpsertConversation(ctx, userID, item)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpsertArtifacts(ctx, stored.ID, artifacts); err != nil {
		return nil, err
	}
	return s.repo.GetConversationBySource(ctx, userID, item.Platform, item.SourceConversationID)
}

func (s *LocalConversationService) Backfill(ctx context.Context, userID uuid.UUID, item models.LocalConversation, artifacts []models.LocalConversationArtifact) (*models.LocalConversation, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("local conversation service not configured")
	}
	stored, err := s.repo.BackfillConversation(ctx, userID, item)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpsertArtifacts(ctx, stored.ID, artifacts); err != nil {
		return nil, err
	}
	return s.repo.GetConversationBySource(ctx, userID, item.Platform, item.SourceConversationID)
}

func (s *LocalConversationService) MarkMissing(ctx context.Context, userID uuid.UUID, platform, cutoff string, sourceIDs []string, scannedAt string) error {
	if !s.Enabled() {
		return fmt.Errorf("local conversation service not configured")
	}
	return s.repo.MarkMissing(ctx, userID, platform, cutoff, sourceIDs, scannedAt)
}

func (s *LocalConversationService) List(ctx context.Context, userID uuid.UUID, platform, project, threadKind string, limit int, cursor string) (*models.LocalConversationListResult, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("local conversation service not configured")
	}
	offset, err := decodeConversationCursor(cursor)
	if err != nil {
		return nil, err
	}
	items, more, err := s.repo.ListConversations(ctx, userID, models.LocalConversationListFilter{
		Platform: platform, ProjectName: project, ThreadKind: threadKind, Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, err
	}
	preferences, err := s.repo.ListPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	for index := range items {
		items[index].EffectivePolicy, items[index].EffectivePolicyOrigin, items[index].HasConversationOverride =
			resolveConversationPreference(items[index], preferences)
	}
	result := &models.LocalConversationListResult{Items: items}
	if more {
		result.NextCursor = encodeConversationCursor(offset + len(items))
	}
	return result, nil
}

func resolveConversationPreference(conversation models.LocalConversation, preferences []models.ConversationStoragePreference) (string, string, bool) {
	find := func(scopeType, scopeKey, platform string) (string, bool) {
		if strings.TrimSpace(scopeKey) == "" {
			return "", false
		}
		for _, pref := range preferences {
			if pref.ScopeType == scopeType && pref.ScopeKey == scopeKey && pref.Platform == platform {
				return pref.Policy, true
			}
		}
		return "", false
	}
	if policy, ok := find("conversation", conversation.SourceConversationID, conversation.Platform); ok {
		return policy, "conversation", true
	}
	if policy, ok := find("conversation", conversation.ID.String(), conversation.Platform); ok {
		return policy, "conversation", true
	}
	if policy, ok := find("project", conversation.ProjectName, conversation.Platform); ok {
		return policy, "project", false
	}
	if policy, ok := find("platform", conversation.Platform, conversation.Platform); ok {
		return policy, "platform", false
	}
	if policy, ok := find("account", "default", ""); ok {
		return policy, "account", false
	}
	return models.ConversationPolicyAsk, "ask", false
}

func (s *LocalConversationService) Get(ctx context.Context, userID, conversationID uuid.UUID) (*models.LocalConversationDetail, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("local conversation service not configured")
	}
	detail, err := s.repo.GetConversation(ctx, userID, conversationID)
	if err != nil {
		return nil, err
	}
	preferences, err := s.repo.ListPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	detail.Conversation.EffectivePolicy, detail.Conversation.EffectivePolicyOrigin, detail.Conversation.HasConversationOverride =
		resolveConversationPreference(detail.Conversation, preferences)
	return detail, nil
}

func (s *LocalConversationService) GetBySource(ctx context.Context, userID uuid.UUID, platform, sourceID string) (*models.LocalConversation, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("local conversation service not configured")
	}
	return s.repo.GetConversationBySource(ctx, userID, platform, sourceID)
}

func (s *LocalConversationService) UpdateArtifact(ctx context.Context, userID, conversationID, artifactID uuid.UUID, reviewStatus, relationship, projectName string) (*models.LocalConversationArtifact, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("local conversation service not configured")
	}
	if reviewStatus == "" {
		reviewStatus = models.ArtifactReviewCandidate
	}
	switch reviewStatus {
	case models.ArtifactReviewCandidate, models.ArtifactReviewConfirmed, models.ArtifactReviewRejected:
	default:
		return nil, fmt.Errorf("invalid review_status %q", reviewStatus)
	}
	if relationship == "" {
		relationship = "referenced"
	}
	return s.repo.UpdateArtifact(ctx, userID, conversationID, artifactID, reviewStatus, relationship, strings.TrimSpace(projectName))
}

func (s *LocalConversationService) UpdateProject(ctx context.Context, userID, conversationID uuid.UUID, projectName, projectRoot string) (*models.LocalConversation, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("local conversation service not configured")
	}
	projectName = strings.TrimSpace(projectName)
	projectRoot = strings.TrimSpace(projectRoot)
	if projectName == "" || !filepath.IsAbs(projectRoot) {
		return nil, fmt.Errorf("project_name and an absolute project_root are required")
	}
	resolvedRoot, err := filepath.EvalSymlinks(projectRoot)
	if err != nil {
		return nil, fmt.Errorf("project_root is unavailable")
	}
	info, err := os.Stat(resolvedRoot)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("project_root must be an existing directory")
	}
	return s.repo.UpdateProject(ctx, userID, conversationID, projectName, resolvedRoot)
}

func (s *LocalConversationService) SavePreference(ctx context.Context, userID uuid.UUID, pref models.ConversationStoragePreference) (*models.ConversationStoragePreference, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("local conversation service not configured")
	}
	if !models.IsConversationStoragePolicy(pref.Policy) || pref.Policy == models.ConversationPolicyAsk {
		return nil, fmt.Errorf("storage preference must choose a concrete policy")
	}
	pref, err := s.normalizeStoragePreference(ctx, userID, pref)
	if err != nil {
		return nil, err
	}
	return s.repo.SavePreference(ctx, userID, pref)
}

func (s *LocalConversationService) DeletePreference(ctx context.Context, userID uuid.UUID, pref models.ConversationStoragePreference) (bool, error) {
	if !s.Enabled() {
		return false, fmt.Errorf("local conversation service not configured")
	}
	normalized, err := s.normalizeStoragePreferenceScope(ctx, userID, pref)
	if err != nil {
		return false, err
	}
	return s.repo.DeletePreference(ctx, userID, normalized.ScopeType, normalized.ScopeKey, normalized.Platform)
}

func (s *LocalConversationService) ResolvePreference(ctx context.Context, userID, conversationID uuid.UUID) (*models.ConversationStoragePreferenceResolution, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("local conversation service not configured")
	}
	conversation, err := s.repo.GetConversation(ctx, userID, conversationID)
	if err != nil {
		return nil, err
	}
	record := conversation.Conversation
	preferences, err := s.repo.ListPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	levels := []models.ConversationStoragePreferenceLevel{
		{ScopeType: "account", ScopeKey: "default", Policy: models.ConversationPolicyAsk},
		{ScopeType: "platform", ScopeKey: record.Platform, Platform: record.Platform, Policy: models.ConversationPolicyAsk},
		{ScopeType: "project", ScopeKey: record.ProjectName, Platform: record.Platform, Policy: models.ConversationPolicyAsk},
		{ScopeType: "conversation", ScopeKey: record.SourceConversationID, Platform: record.Platform, Policy: models.ConversationPolicyAsk},
	}
	for index := range levels {
		if levels[index].ScopeType == "project" && strings.TrimSpace(levels[index].ScopeKey) == "" {
			continue
		}
		for _, pref := range preferences {
			if pref.ScopeType != levels[index].ScopeType {
				continue
			}
			keyMatches := pref.ScopeKey == levels[index].ScopeKey
			if levels[index].ScopeType == "conversation" && pref.ScopeKey == record.ID.String() {
				keyMatches = true
			}
			if !keyMatches || pref.Platform != levels[index].Platform {
				continue
			}
			levels[index].Policy = pref.Policy
			levels[index].Configured = true
			break
		}
	}
	effectivePolicy := models.ConversationPolicyAsk
	effectiveOrigin := "ask"
	for index := len(levels) - 1; index >= 0; index-- {
		if levels[index].Configured {
			effectivePolicy = levels[index].Policy
			effectiveOrigin = levels[index].ScopeType
			break
		}
	}
	hubMode := "none"
	if strings.TrimSpace(record.HubBundlePath) != "" {
		hubMode = "index"
		if record.HubContentAvailable {
			hubMode = "full"
		}
	}
	desiredHubMode := "none"
	if effectivePolicy == models.ConversationPolicyHubIndex {
		desiredHubMode = "index"
	} else if effectivePolicy == models.ConversationPolicyHubFull {
		desiredHubMode = "full"
	}
	return &models.ConversationStoragePreferenceResolution{
		ConversationID: record.ID, EffectivePolicy: effectivePolicy, EffectiveOrigin: effectiveOrigin,
		HubCopyPolicy: record.StoragePolicy,
		HubCopy: models.ConversationHubCopyState{
			Mode: hubMode, RootPath: record.HubBundlePath, IndexAvailable: hubMode != "none",
			FullContentAvailable: hubMode == "full", Verification: "cached",
		},
		NeedsApply: effectivePolicy != models.ConversationPolicyAsk && desiredHubMode != hubMode,
		Levels:     levels,
	}, nil
}

func (s *LocalConversationService) normalizeStoragePreference(ctx context.Context, userID uuid.UUID, pref models.ConversationStoragePreference) (models.ConversationStoragePreference, error) {
	normalized, err := s.normalizeStoragePreferenceScope(ctx, userID, pref)
	if err != nil {
		return pref, err
	}
	normalized.Policy = pref.Policy
	return normalized, nil
}

func (s *LocalConversationService) normalizeStoragePreferenceScope(ctx context.Context, userID uuid.UUID, pref models.ConversationStoragePreference) (models.ConversationStoragePreference, error) {
	pref.ScopeType = strings.ToLower(strings.TrimSpace(pref.ScopeType))
	pref.ScopeKey = strings.TrimSpace(pref.ScopeKey)
	pref.Platform = strings.ToLower(strings.TrimSpace(pref.Platform))
	switch pref.ScopeType {
	case "account":
		pref.ScopeKey = "default"
		pref.Platform = ""
	case "platform":
		if pref.Platform == "" {
			pref.Platform = strings.ToLower(pref.ScopeKey)
		}
		if pref.Platform == "" || strings.ContainsAny(pref.Platform, "/\\") {
			return pref, fmt.Errorf("platform preference requires a valid platform")
		}
		pref.ScopeKey = pref.Platform
	case "project":
		if pref.ScopeKey == "" || pref.Platform == "" || strings.ContainsAny(pref.Platform, "/\\") {
			return pref, fmt.Errorf("project preference requires scope_key and platform")
		}
	case "conversation":
		var conversation *models.LocalConversationDetail
		if conversationID, parseErr := uuid.Parse(pref.ScopeKey); parseErr == nil {
			conversation, _ = s.repo.GetConversation(ctx, userID, conversationID)
		}
		if conversation == nil && pref.Platform != "" {
			item, err := s.repo.GetConversationBySource(ctx, userID, pref.Platform, pref.ScopeKey)
			if err == nil {
				conversation = &models.LocalConversationDetail{Conversation: *item}
			}
		}
		if conversation == nil {
			return pref, fmt.Errorf("conversation preference does not match a local conversation")
		}
		pref.ScopeKey = conversation.Conversation.SourceConversationID
		pref.Platform = conversation.Conversation.Platform
	default:
		return pref, fmt.Errorf("scope_type must be account, platform, project, or conversation")
	}
	return pref, nil
}

func (s *LocalConversationService) UpdateHubState(ctx context.Context, userID, conversationID uuid.UUID, policy, hubPath string) error {
	if !s.Enabled() {
		return fmt.Errorf("local conversation service not configured")
	}
	if !models.IsConversationStoragePolicy(policy) {
		return fmt.Errorf("invalid storage policy %q", policy)
	}
	return s.repo.UpdateHubState(ctx, userID, conversationID, policy, hubPath)
}

func (s *LocalConversationService) ListUploaded(ctx context.Context, userID uuid.UUID, platform string) ([]models.LocalConversation, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("local conversation service not configured")
	}
	return s.repo.ListUploadedConversations(ctx, userID, platform)
}

func encodeConversationCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

func decodeConversationCursor(cursor string) (int, error) {
	if strings.TrimSpace(cursor) == "" {
		return 0, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, fmt.Errorf("invalid conversation cursor")
	}
	offset, err := strconv.Atoi(string(decoded))
	if err != nil || offset < 0 {
		return 0, fmt.Errorf("invalid conversation cursor")
	}
	return offset, nil
}

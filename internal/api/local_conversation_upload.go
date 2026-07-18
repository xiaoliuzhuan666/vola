package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/hubpath"
	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/platforms"
	"github.com/agi-bar/vola/internal/services"
	sqlitestorage "github.com/agi-bar/vola/internal/storage/sqlite"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type localConversationUploadPreviewRequest struct {
	ConversationIDs []string `json:"conversation_ids"`
	Policy          string   `json:"policy"`
}

type localConversationUploadRequest struct {
	PreviewToken string `json:"preview_token"`
}

type localConversationUploadPreviewItem struct {
	ConversationID string `json:"conversation_id"`
	Title          string `json:"title"`
	Platform       string `json:"platform"`
	CurrentPolicy  string `json:"current_policy"`
	TargetPolicy   string `json:"target_policy"`
	HubRoot        string `json:"hub_root,omitempty"`
	MessageCount   int    `json:"message_count"`
	ArtifactCount  int    `json:"artifact_count"`
	ContentBytes   int    `json:"content_bytes"`
	BlockedReason  string `json:"blocked_reason,omitempty"`
}

type localConversationUploadPreview struct {
	PreviewToken      string                               `json:"preview_token"`
	Revision          string                               `json:"revision"`
	Policy            string                               `json:"policy"`
	Items             []localConversationUploadPreviewItem `json:"items"`
	AddPaths          []string                             `json:"add_paths"`
	UpdatePaths       []string                             `json:"update_paths"`
	DeletePaths       []string                             `json:"delete_paths"`
	MessageCount      int                                  `json:"message_count"`
	ArtifactCount     int                                  `json:"artifact_count"`
	ContentBytes      int                                  `json:"content_bytes"`
	SensitiveFindings []string                             `json:"sensitive_findings,omitempty"`
	Blocked           int                                  `json:"blocked"`
	ExpiresAt         string                               `json:"expires_at"`
}

type localConversationUploadPreviewState struct {
	UserID    uuid.UUID
	Request   localConversationUploadPreviewRequest
	Revision  string
	ExpiresAt time.Time
}

type localConversationUploadResult struct {
	Policy       string   `json:"policy"`
	Uploaded     int      `json:"uploaded"`
	Deleted      int      `json:"deleted"`
	Paths        []string `json:"paths"`
	LocalIndexed bool     `json:"local_indexed"`
	HubUploaded  bool     `json:"hub_uploaded"`
	HubChanged   bool     `json:"-"`
}

type localConversationHubPayload struct {
	Detail           *models.LocalConversationDetail
	RootPath         string
	IndexPath        string
	ArtifactsPath    string
	TranscriptPath   string
	ConversationPath string
	IndexJSON        string
	ArtifactsJSON    string
	Transcript       string
	ConversationJSON string
	Sensitive        []string
}

var conversationSensitiveAssignment = regexp.MustCompile(`(?i)(api[_-]?key|password|client[_-]?secret|access[_-]?token|refresh[_-]?token)\s*[=:]`)
var conversationSensitiveToken = regexp.MustCompile(`\b(?:sk|ghp|xox[baprs])-[A-Za-z0-9_-]{12,}\b`)

func (s *Server) handleLocalConversationUploadPreview(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) || s.FileTreeService == nil {
		if s.FileTreeService == nil {
			respondNotConfigured(w, "file tree service")
		}
		return
	}
	var req localConversationUploadPreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	if err := validateConversationUploadRequest(req); err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	userID, _ := userIDFromCtx(r.Context())
	expiresAt := time.Now().UTC().Add(15 * time.Minute)
	preview, err := s.buildLocalConversationUploadPreview(r.Context(), userID, req, expiresAt)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	preview.PreviewToken = uuid.NewString()
	s.localConversationPreviews.Store(preview.PreviewToken, localConversationUploadPreviewState{
		UserID: userID, Request: req, Revision: preview.Revision, ExpiresAt: expiresAt,
	})
	respondOK(w, preview)
}

func (s *Server) handleLocalConversationUpload(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) || s.FileTreeService == nil {
		if s.FileTreeService == nil {
			respondNotConfigured(w, "file tree service")
		}
		return
	}
	var req localConversationUploadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.PreviewToken) == "" {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "preview_token is required")
		return
	}
	value, ok := s.localConversationPreviews.LoadAndDelete(strings.TrimSpace(req.PreviewToken))
	if !ok {
		respondError(w, http.StatusConflict, ErrCodeConflict, "upload preview is missing or already used")
		return
	}
	state, ok := value.(localConversationUploadPreviewState)
	userID, _ := userIDFromCtx(r.Context())
	if !ok || state.UserID != userID || time.Now().UTC().After(state.ExpiresAt) {
		respondError(w, http.StatusConflict, ErrCodeConflict, "upload preview has expired")
		return
	}
	current, err := s.buildLocalConversationUploadPreview(r.Context(), userID, state.Request, state.ExpiresAt)
	if err != nil {
		respondError(w, http.StatusConflict, ErrCodeConflict, err.Error())
		return
	}
	if current.Revision != state.Revision {
		respondError(w, http.StatusConflict, ErrCodeConflict, "conversation sources changed after preview; create a new preview")
		return
	}
	if current.Blocked > 0 {
		respondError(w, http.StatusConflict, ErrCodeConflict, "one or more conversations cannot use the selected policy")
		return
	}
	result, err := s.applyLocalConversationUpload(r.Context(), userID, state.Request)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	if result.HubChanged {
		respondOKWithLocalGitSync(w, result, s.syncLocalGitMirror(r.Context(), userID))
		return
	}
	respondOK(w, result)
}

func (s *Server) handleLocalConversationHubCopyDelete(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) || s.FileTreeService == nil {
		if s.FileTreeService == nil {
			respondNotConfigured(w, "file tree service")
		}
		return
	}
	conversationID, err := uuid.Parse(strings.TrimSpace(chi.URLParam(r, "id")))
	if err != nil {
		respondValidationError(w, "id", "conversation id must be a valid UUID")
		return
	}
	userID, _ := userIDFromCtx(r.Context())
	detail, err := s.LocalConversationService.Get(r.Context(), userID, conversationID)
	if err != nil {
		if errors.Is(err, sqlitestorage.ErrLocalConversationNotFound) {
			respondNotFound(w, "conversation")
			return
		}
		respondInternalError(w, err)
		return
	}
	hubChanged := false
	if root := strings.TrimSpace(detail.Conversation.HubBundlePath); root != "" {
		if err := deleteConversationHubPath(r.Context(), s.FileTreeService, userID, root); err != nil {
			respondInternalError(w, err)
			return
		}
		hubChanged = true
	}
	if err := s.LocalConversationService.UpdateHubState(r.Context(), userID, conversationID, models.ConversationPolicyLocalIndexOnly, ""); err != nil {
		respondInternalError(w, err)
		return
	}
	if hubChanged {
		if err := s.rebuildConversationPlatformIndex(r.Context(), userID, detail.Conversation.Platform); err != nil {
			respondInternalError(w, err)
			return
		}
	}
	result := localConversationUploadResult{
		Policy: models.ConversationPolicyLocalIndexOnly, LocalIndexed: true, HubUploaded: false, HubChanged: hubChanged,
	}
	if hubChanged {
		result.Deleted = 1
		respondOKWithLocalGitSync(w, result, s.syncLocalGitMirror(r.Context(), userID))
		return
	}
	respondOK(w, result)
}

func validateConversationUploadRequest(req localConversationUploadPreviewRequest) error {
	if len(req.ConversationIDs) == 0 || len(req.ConversationIDs) > 50 {
		return fmt.Errorf("conversation_ids must contain between 1 and 50 items")
	}
	if req.Policy != models.ConversationPolicyLocalIndexOnly && req.Policy != models.ConversationPolicyHubIndex && req.Policy != models.ConversationPolicyHubFull {
		return fmt.Errorf("policy must be LOCAL_INDEX_ONLY, HUB_INDEX, or HUB_FULL")
	}
	for _, raw := range req.ConversationIDs {
		if _, err := uuid.Parse(strings.TrimSpace(raw)); err != nil {
			return fmt.Errorf("conversation_ids contains an invalid UUID")
		}
	}
	return nil
}

func (s *Server) buildLocalConversationUploadPreview(ctx context.Context, userID uuid.UUID, req localConversationUploadPreviewRequest, expiresAt time.Time) (*localConversationUploadPreview, error) {
	preview := &localConversationUploadPreview{
		Policy: req.Policy, ExpiresAt: expiresAt.Format(time.RFC3339Nano),
		Items: []localConversationUploadPreviewItem{}, AddPaths: []string{}, UpdatePaths: []string{}, DeletePaths: []string{},
		SensitiveFindings: []string{},
	}
	revisionParts := []string{req.Policy}
	for _, rawID := range req.ConversationIDs {
		conversationID, _ := uuid.Parse(strings.TrimSpace(rawID))
		detail, err := s.LocalConversationService.Get(ctx, userID, conversationID)
		if err != nil {
			return nil, err
		}
		payload, payloadErr := buildLocalConversationHubPayload(detail, req.Policy)
		item := localConversationUploadPreviewItem{
			ConversationID: conversationID.String(), Title: detail.Conversation.Title, Platform: detail.Conversation.Platform,
			CurrentPolicy: detail.Conversation.StoragePolicy, TargetPolicy: req.Policy, HubRoot: payload.RootPath,
			MessageCount:  detail.Conversation.MessageCount,
			ArtifactCount: len(detail.ConfirmedArtifacts) + len(detail.CandidateArtifacts) + len(detail.RejectedArtifacts),
		}
		if payloadErr != nil {
			item.BlockedReason = payloadErr.Error()
			preview.Blocked++
		} else {
			if req.Policy != models.ConversationPolicyLocalIndexOnly || strings.TrimSpace(detail.Conversation.HubBundlePath) != "" {
				hubRevisionParts, revisionErr := s.conversationHubRevisionParts(ctx, userID, detail.Conversation, payload)
				if revisionErr != nil {
					return nil, revisionErr
				}
				revisionParts = append(revisionParts, hubRevisionParts...)
			}
			if req.Policy == models.ConversationPolicyHubFull {
				revisionParts = append(revisionParts, platforms.LocalConversationSourceChecksum(detail.Conversation.SourcePath))
			}
			item.ContentBytes = len(payload.IndexJSON) + len(payload.ArtifactsJSON) + len(payload.Transcript) + len(payload.ConversationJSON)
			preview.ContentBytes += item.ContentBytes
			preview.SensitiveFindings = append(preview.SensitiveFindings, payload.Sensitive...)
			add, update, remove := s.previewConversationHubPaths(ctx, userID, detail.Conversation, payload, req.Policy)
			preview.AddPaths = append(preview.AddPaths, add...)
			preview.UpdatePaths = append(preview.UpdatePaths, update...)
			preview.DeletePaths = append(preview.DeletePaths, remove...)
		}
		preview.MessageCount += item.MessageCount
		preview.ArtifactCount += item.ArtifactCount
		preview.Items = append(preview.Items, item)
		revisionParts = append(revisionParts, conversationUploadRevisionParts(detail)...)
	}
	sort.Strings(preview.AddPaths)
	sort.Strings(preview.UpdatePaths)
	sort.Strings(preview.DeletePaths)
	preview.SensitiveFindings = uniqueSortedConversationStrings(preview.SensitiveFindings)
	hash := sha256.Sum256([]byte(strings.Join(revisionParts, "\x00")))
	preview.Revision = hex.EncodeToString(hash[:])
	return preview, nil
}

func buildLocalConversationHubPayload(detail *models.LocalConversationDetail, policy string) (*localConversationHubPayload, error) {
	conversation := detail.Conversation
	root := strings.TrimSuffix(hubpath.NormalizeStorage(conversation.HubBundlePath), "/")
	if root == "" || root == "/" {
		root = hubpath.ConversationDir(conversation.Platform, conversation.ID.String())
	}
	payload := &localConversationHubPayload{
		Detail: detail, RootPath: root, IndexPath: path.Join(root, "index.json"), ArtifactsPath: path.Join(root, "artifacts.json"),
		TranscriptPath:   path.Join(root, "conversation.md"),
		ConversationPath: path.Join(root, "conversation.json"),
	}
	indexDoc := map[string]interface{}{
		"version": "vola.conversation-index/v1", "conversation_id": conversation.ID.String(),
		"source_platform": conversation.Platform, "source_conversation_id": conversation.SourceConversationID,
		"title": conversation.Title, "project_name": conversation.ProjectName, "started_at": conversation.StartedAt,
		"updated_at": conversation.UpdatedAt, "message_count": conversation.MessageCount, "model": conversation.Model,
		"summary": conversation.Summary, "storage_policy": policy,
		"artifact_count":           len(detail.ConfirmedArtifacts) + len(detail.CandidateArtifacts) + len(detail.RejectedArtifacts),
		"confirmed_artifact_count": len(detail.ConfirmedArtifacts), "content_included": policy == models.ConversationPolicyHubFull,
		"policy_updated_at":                time.Now().UTC().Format(time.RFC3339Nano),
		"local_source_available_at_upload": conversation.ContentAvailable,
	}
	indexJSON, err := json.MarshalIndent(indexDoc, "", "  ")
	if err != nil {
		return nil, err
	}
	payload.IndexJSON = string(indexJSON) + "\n"
	artifacts := append([]models.LocalConversationArtifact{}, detail.ConfirmedArtifacts...)
	artifacts = append(artifacts, detail.CandidateArtifacts...)
	artifacts = append(artifacts, detail.RejectedArtifacts...)
	artifactDocs := make([]map[string]interface{}, 0, len(artifacts))
	for _, artifact := range artifacts {
		artifactDocs = append(artifactDocs, map[string]interface{}{
			"id": artifact.ID.String(), "artifact_type": artifact.ArtifactType, "relationship": artifact.Relationship,
			"source_ref": portableConversationArtifactRef(conversation, artifact.SourcePath), "hub_path": artifact.HubPath,
			"display_name": artifact.DisplayName, "project_name": artifact.ProjectName, "evidence_type": artifact.EvidenceType,
			"confidence": artifact.Confidence, "review_status": artifact.ReviewStatus, "reviewed_by": artifact.ReviewedBy,
			"checksum": artifact.Checksum, "available_at_upload": artifact.Available,
		})
	}
	artifactJSON, err := json.MarshalIndent(map[string]interface{}{"version": "vola.conversation-artifacts/v1", "artifacts": artifactDocs}, "", "  ")
	if err != nil {
		return nil, err
	}
	payload.ArtifactsJSON = string(artifactJSON) + "\n"
	if policy != models.ConversationPolicyHubFull {
		return payload, nil
	}
	if !conversation.ContentAvailable {
		return payload, fmt.Errorf("full conversation content is unavailable on this device")
	}
	normalized, err := platforms.ReadLocalConversation(conversation.Platform, conversation.SourcePath)
	if err != nil {
		return payload, err
	}
	normalized.SourcePaths = nil
	normalized.ImportedAt = time.Now().UTC().Format(time.RFC3339Nano)
	normalized.ImportStrategy = "local-conversation-user-upload"
	normalized.ProjectName = conversation.ProjectName
	payload.Transcript = sqlitestorage.RenderNormalizedConversationMarkdown(*normalized)
	conversationJSON, err := sqlitestorage.MarshalNormalizedConversationDocument(*normalized, payload.TranscriptPath)
	if err != nil {
		return payload, err
	}
	payload.ConversationJSON = string(conversationJSON) + "\n"
	combined := payload.Transcript + "\n" + payload.ConversationJSON
	if conversationSensitiveAssignment.MatchString(combined) {
		payload.Sensitive = append(payload.Sensitive, "可能包含密码、密钥或 Token 字段")
	}
	if conversationSensitiveToken.MatchString(combined) {
		payload.Sensitive = append(payload.Sensitive, "可能包含可识别的访问 Token")
	}
	return payload, nil
}

func (s *Server) previewConversationHubPaths(ctx context.Context, userID uuid.UUID, conversation models.LocalConversation, payload *localConversationHubPayload, policy string) (add, update, remove []string) {
	if policy == models.ConversationPolicyLocalIndexOnly {
		if conversation.HubBundlePath != "" {
			remove = append(remove, conversation.HubBundlePath)
		}
		return
	}
	paths := []string{payload.IndexPath, payload.ArtifactsPath}
	if policy == models.ConversationPolicyHubFull {
		paths = append(paths, payload.TranscriptPath, payload.ConversationPath)
	} else if conversation.StoragePolicy == models.ConversationPolicyHubFull || conversation.HubBundlePath != "" {
		for _, target := range []string{payload.TranscriptPath, payload.ConversationPath} {
			if conversationHubPathExists(ctx, s.FileTreeService, userID, target) {
				remove = append(remove, target)
			}
		}
	}
	for _, target := range paths {
		if conversationHubPathExists(ctx, s.FileTreeService, userID, target) {
			update = append(update, target)
		} else {
			add = append(add, target)
		}
	}
	return
}

func (s *Server) applyLocalConversationUpload(ctx context.Context, userID uuid.UUID, req localConversationUploadPreviewRequest) (*localConversationUploadResult, error) {
	result := &localConversationUploadResult{Policy: req.Policy, LocalIndexed: true, HubUploaded: req.Policy != models.ConversationPolicyLocalIndexOnly}
	platformSet := map[string]struct{}{}
	details := map[uuid.UUID]*models.LocalConversationDetail{}
	validatedPlatforms := map[string]struct{}{}
	for _, rawID := range req.ConversationIDs {
		conversationID, _ := uuid.Parse(strings.TrimSpace(rawID))
		detail, err := s.LocalConversationService.Get(ctx, userID, conversationID)
		if err != nil {
			return nil, err
		}
		details[conversationID] = detail
		needsHubMutation := req.Policy != models.ConversationPolicyLocalIndexOnly || strings.TrimSpace(detail.Conversation.HubBundlePath) != ""
		if !needsHubMutation {
			continue
		}
		platform := detail.Conversation.Platform
		if _, ok := validatedPlatforms[platform]; ok {
			continue
		}
		if err := s.validateConversationPlatformIndex(ctx, userID, platform); err != nil {
			return nil, err
		}
		validatedPlatforms[platform] = struct{}{}
	}
	for _, rawID := range req.ConversationIDs {
		conversationID, _ := uuid.Parse(strings.TrimSpace(rawID))
		detail := details[conversationID]
		payload, err := buildLocalConversationHubPayload(detail, req.Policy)
		if err != nil {
			return nil, err
		}
		if req.Policy == models.ConversationPolicyLocalIndexOnly {
			if root := strings.TrimSpace(detail.Conversation.HubBundlePath); root != "" {
				if err := deleteConversationHubPath(ctx, s.FileTreeService, userID, root); err != nil {
					return nil, err
				}
				result.Deleted++
				result.Paths = append(result.Paths, root)
				platformSet[detail.Conversation.Platform] = struct{}{}
			}
			if err := s.LocalConversationService.UpdateHubState(ctx, userID, conversationID, req.Policy, ""); err != nil {
				return nil, err
			}
			continue
		}
		metadataConversation := sqlitestorage.NormalizedConversation{
			SourcePlatform: detail.Conversation.Platform, SourceConversationID: detail.Conversation.SourceConversationID,
			Title: detail.Conversation.Title, ProjectName: detail.Conversation.ProjectName, CreatedAt: detail.Conversation.StartedAt,
			UpdatedAt: detail.Conversation.UpdatedAt, TurnCount: detail.Conversation.MessageCount,
		}
		metadata := sqlitestorage.ConversationBundleDirectoryMetadata(metadataConversation, payload.TranscriptPath, payload.ConversationPath)
		metadata["storage_policy"] = req.Policy
		metadata["artifact_count"] = len(detail.ConfirmedArtifacts) + len(detail.CandidateArtifacts) + len(detail.RejectedArtifacts)
		metadata["confirmed_artifact_count"] = len(detail.ConfirmedArtifacts)
		metadata["content_included"] = req.Policy == models.ConversationPolicyHubFull
		metadata["policy_updated_at"] = time.Now().UTC().Format(time.RFC3339Nano)
		if _, err := s.FileTreeService.EnsureDirectoryWithMetadata(ctx, userID, payload.RootPath, metadata, models.TrustLevelWork); err != nil {
			return nil, err
		}
		writes := []struct{ path, content, contentType, kind string }{
			{payload.IndexPath, payload.IndexJSON, "application/json", "file"},
			{payload.ArtifactsPath, payload.ArtifactsJSON, "application/json", "file"},
		}
		if req.Policy == models.ConversationPolicyHubFull {
			writes = append(writes,
				struct{ path, content, contentType, kind string }{payload.TranscriptPath, payload.Transcript, "text/markdown", "file"},
				struct{ path, content, contentType, kind string }{payload.ConversationPath, payload.ConversationJSON, "application/json", "file"},
			)
		}
		for _, write := range writes {
			if _, err := s.FileTreeService.WriteEntry(ctx, userID, write.path, write.content, write.contentType, models.FileTreeWriteOptions{
				Kind: write.kind, MinTrustLevel: models.TrustLevelWork,
				Metadata: map[string]interface{}{"source_platform": detail.Conversation.Platform, "storage_policy": req.Policy, "conversation_id": conversationID.String()},
			}); err != nil {
				return nil, err
			}
			result.Paths = append(result.Paths, write.path)
		}
		if req.Policy == models.ConversationPolicyHubIndex {
			for _, target := range []string{payload.TranscriptPath, payload.ConversationPath} {
				if err := deleteConversationHubPath(ctx, s.FileTreeService, userID, target); err != nil {
					return nil, err
				}
			}
		}
		if err := s.LocalConversationService.UpdateHubState(ctx, userID, conversationID, req.Policy, payload.RootPath); err != nil {
			return nil, err
		}
		platformSet[detail.Conversation.Platform] = struct{}{}
		result.Uploaded++
	}
	for platform := range platformSet {
		if err := s.rebuildConversationPlatformIndex(ctx, userID, platform); err != nil {
			return nil, err
		}
	}
	result.HubChanged = len(platformSet) > 0
	sort.Strings(result.Paths)
	return result, nil
}

func (s *Server) validateConversationPlatformIndex(ctx context.Context, userID uuid.UUID, platform string) error {
	indexPath := hubpath.ConversationIndexPath(platform)
	entry, err := s.FileTreeService.Read(ctx, userID, indexPath, models.TrustLevelFull)
	if errors.Is(err, services.ErrEntryNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var manifest []map[string]interface{}
	if err := json.Unmarshal([]byte(entry.Content), &manifest); err != nil {
		return fmt.Errorf("read existing conversation platform index: %w", err)
	}
	platformRoot := strings.TrimSuffix(hubpath.NormalizeStorage(path.Join("/conversations", platform)), "/") + "/"
	for _, item := range manifest {
		root, _ := item["root_path"].(string)
		root = strings.TrimSuffix(hubpath.NormalizeStorage(root), "/")
		if root == "" || root == "/" || !strings.HasPrefix(root+"/", platformRoot) {
			return fmt.Errorf("existing conversation platform index contains an invalid root_path")
		}
	}
	return nil
}

func (s *Server) rebuildConversationPlatformIndex(ctx context.Context, userID uuid.UUID, platform string) error {
	indexPath := hubpath.ConversationIndexPath(platform)
	manifestByRoot := map[string]map[string]interface{}{}
	existing, readErr := s.FileTreeService.Read(ctx, userID, indexPath, models.TrustLevelFull)
	if readErr == nil {
		var existingManifest []map[string]interface{}
		if err := json.Unmarshal([]byte(existing.Content), &existingManifest); err != nil {
			return fmt.Errorf("read existing conversation platform index: %w", err)
		}
		platformRoot := strings.TrimSuffix(hubpath.NormalizeStorage(path.Join("/conversations", platform)), "/") + "/"
		for _, entry := range existingManifest {
			root, _ := entry["root_path"].(string)
			root = strings.TrimSuffix(hubpath.NormalizeStorage(root), "/")
			if root == "" || root == "/" || !strings.HasPrefix(root+"/", platformRoot) {
				return fmt.Errorf("existing conversation platform index contains an invalid root_path")
			}
			exists, existsErr := conversationHubSubtreeExists(ctx, s.FileTreeService, userID, root)
			if existsErr != nil {
				return existsErr
			}
			if exists {
				manifestByRoot[root] = entry
			}
		}
	} else if !errors.Is(readErr, services.ErrEntryNotFound) {
		return readErr
	}
	items, err := s.LocalConversationService.ListUploaded(ctx, userID, platform)
	if err != nil {
		return err
	}
	for _, item := range items {
		root := strings.TrimSuffix(hubpath.NormalizeStorage(item.HubBundlePath), "/")
		if root == "" || root == "/" {
			continue
		}
		manifestEntry := manifestByRoot[root]
		if manifestEntry == nil {
			manifestEntry = map[string]interface{}{}
		}
		manifestEntry["root_path"] = root
		manifestEntry["index_path"] = path.Join(root, "index.json")
		manifestEntry["artifacts_path"] = path.Join(root, "artifacts.json")
		manifestEntry["title"] = item.Title
		manifestEntry["source_conversation_id"] = item.SourceConversationID
		manifestEntry["project_name"] = item.ProjectName
		manifestEntry["started_at"] = item.StartedAt
		manifestEntry["updated_at"] = item.UpdatedAt
		manifestEntry["message_count"] = item.MessageCount
		manifestEntry["storage_policy"] = item.StoragePolicy
		manifestEntry["content_included"] = item.StoragePolicy == models.ConversationPolicyHubFull
		manifestByRoot[root] = manifestEntry
	}
	if len(manifestByRoot) == 0 {
		return deleteConversationHubPath(ctx, s.FileTreeService, userID, indexPath)
	}
	roots := make([]string, 0, len(manifestByRoot))
	for root := range manifestByRoot {
		roots = append(roots, root)
	}
	sort.Strings(roots)
	manifest := make([]map[string]interface{}, 0, len(roots))
	for _, root := range roots {
		manifest = append(manifest, manifestByRoot[root])
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	_, err = s.FileTreeService.WriteEntry(ctx, userID, indexPath, string(data)+"\n", "application/json", models.FileTreeWriteOptions{
		Kind: "file", MinTrustLevel: models.TrustLevelWork,
		Metadata: map[string]interface{}{"source_platform": platform, "storage_policy": "mixed", "content_included": false},
	})
	return err
}

func conversationUploadRevisionParts(detail *models.LocalConversationDetail) []string {
	conversation := detail.Conversation
	parts := []string{
		conversation.ID.String(), conversation.SourceConversationID, conversation.Title, conversation.ProjectName,
		conversation.StartedAt, conversation.UpdatedAt, strconv.Itoa(conversation.MessageCount), conversation.Model,
		conversation.Summary, conversation.SourceChecksum, conversation.StoragePolicy, conversation.HubBundlePath,
		strconv.FormatBool(conversation.ContentAvailable), strconv.FormatBool(conversation.HubContentAvailable),
	}
	artifacts := append([]models.LocalConversationArtifact{}, detail.ConfirmedArtifacts...)
	artifacts = append(artifacts, detail.CandidateArtifacts...)
	artifacts = append(artifacts, detail.RejectedArtifacts...)
	sort.Slice(artifacts, func(i, j int) bool { return artifacts[i].ID.String() < artifacts[j].ID.String() })
	for _, artifact := range artifacts {
		parts = append(parts,
			artifact.ID.String(), artifact.ArtifactType, artifact.Relationship, artifact.SourcePath, artifact.HubPath,
			artifact.DisplayName, artifact.ProjectName, artifact.EvidenceType, artifact.EvidenceRef,
			strconv.FormatFloat(artifact.Confidence, 'g', -1, 64), artifact.ReviewStatus, artifact.ReviewedBy,
			artifact.Checksum, strconv.FormatBool(artifact.Available),
		)
	}
	return parts
}

func (s *Server) conversationHubRevisionParts(ctx context.Context, userID uuid.UUID, conversation models.LocalConversation, payload *localConversationHubPayload) ([]string, error) {
	targets := uniqueSortedConversationStrings([]string{
		payload.RootPath, payload.IndexPath, payload.ArtifactsPath, payload.TranscriptPath, payload.ConversationPath,
		hubpath.ConversationIndexPath(conversation.Platform),
	})
	parts := make([]string, 0, len(targets)*3)
	for _, target := range targets {
		entry, err := s.FileTreeService.Read(ctx, userID, target, models.TrustLevelFull)
		if errors.Is(err, services.ErrEntryNotFound) {
			parts = append(parts, target, "missing")
			continue
		}
		if err != nil {
			return nil, err
		}
		parts = append(parts, target, strconv.FormatInt(entry.Version, 10), entry.Checksum)
	}
	return parts, nil
}

func portableConversationArtifactRef(conversation models.LocalConversation, sourcePath string) string {
	if root := strings.TrimSpace(conversation.ProjectRoot); root != "" {
		if relative, err := filepath.Rel(root, sourcePath); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(relative)
		}
	}
	if !filepath.IsAbs(sourcePath) {
		clean := path.Clean(filepath.ToSlash(sourcePath))
		if clean != "." && clean != ".." && !strings.HasPrefix(clean, "../") {
			return clean
		}
	}
	return filepath.Base(sourcePath)
}

func conversationHubPathExists(ctx context.Context, fileTree *services.FileTreeService, userID uuid.UUID, target string) bool {
	_, err := fileTree.Read(ctx, userID, target, models.TrustLevelFull)
	return err == nil
}

func conversationHubSubtreeExists(ctx context.Context, fileTree *services.FileTreeService, userID uuid.UUID, target string) (bool, error) {
	snapshot, err := fileTree.Snapshot(ctx, userID, target, models.TrustLevelFull)
	if errors.Is(err, services.ErrEntryNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return len(snapshot.Entries) > 0, nil
}

func deleteConversationHubPath(ctx context.Context, fileTree *services.FileTreeService, userID uuid.UUID, target string) error {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil
	}
	err := fileTree.Delete(ctx, userID, target)
	if errors.Is(err, services.ErrEntryNotFound) {
		return nil
	}
	return err
}

func uniqueSortedConversationStrings(values []string) []string {
	seen := map[string]struct{}{}
	result := []string{}
	for _, value := range values {
		if value = strings.TrimSpace(value); value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

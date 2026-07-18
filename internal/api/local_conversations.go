package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/platforms"
	"github.com/agi-bar/vola/internal/services"
	sqlitestorage "github.com/agi-bar/vola/internal/storage/sqlite"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const (
	localConversationJobRunning = "running"
	localConversationJobDone    = "done"
	localConversationJobFailed  = "failed"
)

type localConversationDiscoveryRequest struct {
	Platforms               []string `json:"platforms"`
	SinceDays               int      `json:"since_days"`
	ProjectNames            []string `json:"project_names,omitempty"`
	IncludeArtifactAnalysis bool     `json:"include_artifact_analysis"`
}

type localConversationDiscoveryStatus struct {
	ID                 string            `json:"job_id"`
	State              string            `json:"state"`
	Platforms          []string          `json:"platforms"`
	SinceDays          int               `json:"since_days"`
	Discovered         int               `json:"discovered"`
	ConfirmedArtifacts int               `json:"confirmed_artifacts"`
	CandidateArtifacts int               `json:"candidate_artifacts"`
	KindCounts         map[string]int    `json:"kind_counts"`
	PlatformStates     map[string]string `json:"platform_states"`
	PlatformErrors     map[string]string `json:"platform_errors,omitempty"`
	StartedAt          string            `json:"started_at"`
	UpdatedAt          string            `json:"updated_at"`
	CompletedAt        string            `json:"completed_at,omitempty"`
}

type localConversationDiscoveryJob struct {
	mu      sync.RWMutex
	userID  uuid.UUID
	request localConversationDiscoveryRequest
	status  localConversationDiscoveryStatus
}

func (j *localConversationDiscoveryJob) snapshot() localConversationDiscoveryStatus {
	j.mu.RLock()
	defer j.mu.RUnlock()
	status := j.status
	status.Platforms = append([]string{}, j.status.Platforms...)
	status.PlatformStates = cloneConversationStringMap(j.status.PlatformStates)
	status.PlatformErrors = cloneConversationStringMap(j.status.PlatformErrors)
	status.KindCounts = cloneConversationIntMap(j.status.KindCounts)
	return status
}

func (s *Server) ensureLocalConversationService(w http.ResponseWriter) bool {
	if !s.ensureLocalPlatformMode(w) {
		return false
	}
	if s.LocalConversationService == nil || !s.LocalConversationService.Enabled() {
		respondNotConfigured(w, "local conversation service")
		return false
	}
	return true
}

func (s *Server) handleLocalConversationDiscoveryTaskStart(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) {
		return
	}
	var req localConversationDiscoveryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	platformsList, err := normalizeConversationPlatforms(req.Platforms)
	if err != nil {
		respondValidationError(w, "platforms", err.Error())
		return
	}
	req.Platforms = platformsList
	if req.SinceDays <= 0 {
		req.SinceDays = 30
	}
	if req.SinceDays > 3650 {
		respondValidationError(w, "since_days", "since_days must not exceed 3650")
		return
	}
	userID, _ := userIDFromCtx(r.Context())
	s.localConversationJobsMu.Lock()
	if running := s.runningLocalConversationDiscovery(userID, req.Platforms); running != nil {
		s.localConversationJobsMu.Unlock()
		respondError(w, http.StatusConflict, ErrCodeConflict, "a conversation discovery task is already running for this platform")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	jobID := uuid.NewString()
	states := make(map[string]string, len(req.Platforms))
	for _, platform := range req.Platforms {
		states[platform] = "pending"
	}
	job := &localConversationDiscoveryJob{
		userID:  userID,
		request: req,
		status: localConversationDiscoveryStatus{
			ID: jobID, State: localConversationJobRunning, Platforms: req.Platforms, SinceDays: req.SinceDays,
			PlatformStates: states, PlatformErrors: map[string]string{}, KindCounts: map[string]int{}, StartedAt: now, UpdatedAt: now,
		},
	}
	s.localConversationJobs.Store(jobID, job)
	s.localConversationJobsMu.Unlock()
	go s.runLocalConversationDiscoveryJob(job)
	writeJSON(w, http.StatusAccepted, APISuccess{OK: true, Data: job.snapshot()})
}

func (s *Server) runningLocalConversationDiscovery(userID uuid.UUID, platforms []string) *localConversationDiscoveryJob {
	targets := normalizedStringSet(platforms)
	var running *localConversationDiscoveryJob
	s.localConversationJobs.Range(func(_, value interface{}) bool {
		job, ok := value.(*localConversationDiscoveryJob)
		if !ok || job.userID != userID {
			return true
		}
		snapshot := job.snapshot()
		if snapshot.State != localConversationJobRunning {
			return true
		}
		for _, platform := range snapshot.Platforms {
			if _, ok := targets[platform]; ok {
				running = job
				return false
			}
		}
		return true
	})
	return running
}

func (s *Server) runLocalConversationDiscoveryJob(job *localConversationDiscoveryJob) {
	ctx := context.Background()
	successfulPlatforms := 0
	projectFilter := normalizedStringSet(job.request.ProjectNames)
	for _, platform := range job.request.Platforms {
		job.mu.Lock()
		job.status.PlatformStates[platform] = "running"
		job.status.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		job.mu.Unlock()

		discoveries, sourceIDs, err := platforms.DiscoverLocalConversations(ctx, platform, job.request.SinceDays, false)
		if err != nil {
			job.mu.Lock()
			job.status.PlatformStates[platform] = "failed"
			job.status.PlatformErrors[platform] = err.Error()
			job.status.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
			job.mu.Unlock()
			continue
		}
		scannedAt := time.Now().UTC().Format(time.RFC3339Nano)
		for _, discovery := range discoveries {
			if len(projectFilter) > 0 {
				name := strings.ToLower(strings.TrimSpace(discovery.Conversation.ProjectName))
				if _, ok := projectFilter[name]; !ok {
					continue
				}
			}
			existing, existingErr := s.LocalConversationService.GetBySource(ctx, job.userID, discovery.Conversation.Platform, discovery.Conversation.SourceConversationID)
			if existingErr != nil && !errors.Is(existingErr, sqlitestorage.ErrLocalConversationNotFound) {
				err = existingErr
				break
			}
			if existing != nil && existing.SourceChecksum == discovery.Conversation.SourceChecksum &&
				(existing.MessageCount > 0 || !discovery.Conversation.ContentAvailable || !job.request.IncludeArtifactAnalysis) {
				discovery.Conversation.MessageCount = existing.MessageCount
				discovery.Conversation.Summary = existing.Summary
				if discovery.Conversation.Title == "" {
					discovery.Conversation.Title = existing.Title
				}
			} else if job.request.IncludeArtifactAnalysis && discovery.Conversation.ContentAvailable {
				enriched, analyzeErr := platforms.AnalyzeLocalConversationDiscovery(discovery.Conversation)
				if analyzeErr != nil {
					discovery.Conversation.ContentAvailable = false
					discovery.Conversation.ScanStatus = models.ConversationScanError
				} else {
					discovery = enriched
				}
			}
			discovery.Conversation.LastScannedAt = scannedAt
			stored, storeErr := s.LocalConversationService.Upsert(ctx, job.userID, discovery.Conversation, discovery.Artifacts)
			if storeErr != nil {
				err = storeErr
				break
			}
			_ = stored
			confirmed, candidates := stored.ConfirmedArtifactCount, stored.CandidateArtifactCount
			threadKind := strings.TrimSpace(discovery.Conversation.ThreadKind)
			if threadKind == "" {
				threadKind = models.ConversationThreadUser
			}
			job.mu.Lock()
			job.status.Discovered++
			job.status.KindCounts[threadKind]++
			job.status.ConfirmedArtifacts += confirmed
			job.status.CandidateArtifacts += candidates
			job.status.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
			job.mu.Unlock()
		}
		if err == nil {
			cutoff := time.Now().UTC().Add(-time.Duration(job.request.SinceDays) * 24 * time.Hour).Format(time.RFC3339Nano)
			err = s.LocalConversationService.MarkMissing(ctx, job.userID, platform, cutoff, sourceIDs, scannedAt)
		}
		job.mu.Lock()
		if err != nil {
			job.status.PlatformStates[platform] = "failed"
			job.status.PlatformErrors[platform] = err.Error()
		} else {
			job.status.PlatformStates[platform] = "done"
			successfulPlatforms++
		}
		job.status.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		job.mu.Unlock()
	}
	completedAt := time.Now().UTC().Format(time.RFC3339Nano)
	job.mu.Lock()
	job.status.State = localConversationJobDone
	if successfulPlatforms == 0 && len(job.request.Platforms) > 0 {
		job.status.State = localConversationJobFailed
	}
	job.status.CompletedAt = completedAt
	job.status.UpdatedAt = completedAt
	job.mu.Unlock()
}

func (s *Server) handleLocalConversationDiscoveryTaskGet(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) {
		return
	}
	jobID := strings.TrimSpace(chi.URLParam(r, "id"))
	value, ok := s.localConversationJobs.Load(jobID)
	if !ok {
		respondNotFound(w, "conversation discovery task")
		return
	}
	job, ok := value.(*localConversationDiscoveryJob)
	userID, _ := userIDFromCtx(r.Context())
	if !ok || job.userID != userID {
		respondNotFound(w, "conversation discovery task")
		return
	}
	respondOK(w, job.snapshot())
}

func (s *Server) handleLocalConversationsList(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) {
		return
	}
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			respondValidationError(w, "limit", "limit must be a positive integer")
			return
		}
		limit = parsed
	}
	userID, _ := userIDFromCtx(r.Context())
	if _, err := s.backfillLegacyConversations(r.Context(), userID); err != nil {
		respondInternalError(w, err)
		return
	}
	result, err := s.LocalConversationService.List(r.Context(), userID, r.URL.Query().Get("platform"), r.URL.Query().Get("project"), r.URL.Query().Get("kind"), limit, r.URL.Query().Get("cursor"))
	if err != nil {
		if strings.Contains(err.Error(), "cursor") {
			respondValidationError(w, "cursor", err.Error())
			return
		}
		respondInternalError(w, err)
		return
	}
	respondOK(w, result)
}

func (s *Server) handleLocalConversationGet(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) {
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(chi.URLParam(r, "id")))
	if err != nil {
		respondValidationError(w, "id", "conversation id must be a valid UUID")
		return
	}
	userID, _ := userIDFromCtx(r.Context())
	detail, err := s.LocalConversationService.Get(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, sqlitestorage.ErrLocalConversationNotFound) {
			respondNotFound(w, "conversation")
			return
		}
		respondInternalError(w, err)
		return
	}
	if s.FileTreeService != nil && strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("include_content")), "true") && detail.Conversation.HubContentAvailable && strings.TrimSpace(detail.Conversation.HubBundlePath) != "" {
		entry, readErr := s.FileTreeService.Read(r.Context(), userID, path.Join(detail.Conversation.HubBundlePath, "conversation.md"), models.TrustLevelFull)
		if readErr == nil {
			detail.Transcript = entry.Content
			detail.ContentSource = "hub"
		} else if !errors.Is(readErr, services.ErrEntryNotFound) {
			respondInternalError(w, readErr)
			return
		}
	}
	respondOK(w, detail)
}

func (s *Server) handleLocalConversationArtifactUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) {
		return
	}
	conversationID, err := uuid.Parse(strings.TrimSpace(chi.URLParam(r, "id")))
	if err != nil {
		respondValidationError(w, "id", "conversation id must be a valid UUID")
		return
	}
	artifactID, err := uuid.Parse(strings.TrimSpace(chi.URLParam(r, "artifact_id")))
	if err != nil {
		respondValidationError(w, "artifact_id", "artifact id must be a valid UUID")
		return
	}
	var req struct {
		ReviewStatus string `json:"review_status"`
		Relationship string `json:"relationship"`
		ProjectName  string `json:"project_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.ReviewStatus) == "" || strings.TrimSpace(req.Relationship) == "" {
		respondValidationError(w, "review_status", "review_status and relationship are required")
		return
	}
	userID, _ := userIDFromCtx(r.Context())
	artifact, err := s.LocalConversationService.UpdateArtifact(r.Context(), userID, conversationID, artifactID, req.ReviewStatus, req.Relationship, req.ProjectName)
	if err != nil {
		if errors.Is(err, sqlitestorage.ErrLocalConversationNotFound) {
			respondNotFound(w, "conversation artifact")
			return
		}
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	respondOK(w, artifact)
}

func (s *Server) handleLocalConversationProjectUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) {
		return
	}
	conversationID, err := uuid.Parse(strings.TrimSpace(chi.URLParam(r, "id")))
	if err != nil {
		respondValidationError(w, "id", "conversation id must be a valid UUID")
		return
	}
	var req struct {
		ProjectName string `json:"project_name"`
		ProjectRoot string `json:"project_root"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	userID, _ := userIDFromCtx(r.Context())
	conversation, err := s.LocalConversationService.UpdateProject(r.Context(), userID, conversationID, req.ProjectName, req.ProjectRoot)
	if err != nil {
		if errors.Is(err, sqlitestorage.ErrLocalConversationNotFound) {
			respondNotFound(w, "conversation")
			return
		}
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	respondOK(w, conversation)
}

func (s *Server) handleLocalConversationStoragePreferenceSave(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) {
		return
	}
	var pref models.ConversationStoragePreference
	if err := json.NewDecoder(r.Body).Decode(&pref); err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	userID, _ := userIDFromCtx(r.Context())
	stored, err := s.LocalConversationService.SavePreference(r.Context(), userID, pref)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	respondOK(w, stored)
}

func (s *Server) handleLocalConversationStoragePreferenceDelete(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) {
		return
	}
	var pref models.ConversationStoragePreference
	if err := json.NewDecoder(r.Body).Decode(&pref); err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	userID, _ := userIDFromCtx(r.Context())
	deleted, err := s.LocalConversationService.DeletePreference(r.Context(), userID, pref)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	respondOK(w, map[string]bool{"deleted": deleted})
}

func (s *Server) handleLocalConversationStoragePreferenceResolve(w http.ResponseWriter, r *http.Request) {
	if !s.ensureLocalConversationService(w) {
		return
	}
	conversationID, err := uuid.Parse(strings.TrimSpace(chi.URLParam(r, "id")))
	if err != nil {
		respondValidationError(w, "id", "conversation id must be a valid UUID")
		return
	}
	userID, _ := userIDFromCtx(r.Context())
	resolution, err := s.LocalConversationService.ResolvePreference(r.Context(), userID, conversationID)
	if err != nil {
		if errors.Is(err, sqlitestorage.ErrLocalConversationNotFound) {
			respondNotFound(w, "conversation")
			return
		}
		respondInternalError(w, err)
		return
	}
	respondOK(w, resolution)
}

func normalizeConversationPlatforms(values []string) ([]string, error) {
	if len(values) == 0 {
		values = []string{"codex", "claude-code"}
	}
	seen := map[string]struct{}{}
	result := []string{}
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "claude" {
			value = "claude-code"
		}
		if value != "codex" && value != "claude-code" {
			return nil, errors.New("supported platforms are codex and claude-code")
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result, nil
}

func artifactReviewCounts(items []models.LocalConversationArtifact) (int, int) {
	confirmed := 0
	candidates := 0
	for _, item := range items {
		if item.ReviewStatus == models.ArtifactReviewConfirmed {
			confirmed++
		} else if item.ReviewStatus == models.ArtifactReviewCandidate {
			candidates++
		}
	}
	return confirmed, candidates
}

func normalizedStringSet(values []string) map[string]struct{} {
	result := map[string]struct{}{}
	for _, value := range values {
		if value = strings.ToLower(strings.TrimSpace(value)); value != "" {
			result[value] = struct{}{}
		}
	}
	return result
}

func cloneConversationStringMap(source map[string]string) map[string]string {
	result := make(map[string]string, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func cloneConversationIntMap(source map[string]int) map[string]int {
	result := make(map[string]int, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

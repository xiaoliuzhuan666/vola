package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/runtimecfg"
	"github.com/google/uuid"
)

const (
	localCloudBackgroundMinInterval = 5
	localCloudBackgroundMaxInterval = 24 * 60
)

type localCloudBackgroundResponse struct {
	Enabled             bool                             `json:"enabled"`
	AutoPush            bool                             `json:"auto_push"`
	IntervalMinutes     int                              `json:"interval_minutes"`
	State               string                           `json:"state"`
	Direction           string                           `json:"direction,omitempty"`
	BaselineReady       bool                             `json:"baseline_ready"`
	LastCheckedAt       string                           `json:"last_checked_at,omitempty"`
	LastAutoPushAt      string                           `json:"last_auto_push_at,omitempty"`
	NextCheckAt         string                           `json:"next_check_at,omitempty"`
	LastError           string                           `json:"last_error,omitempty"`
	ConsecutiveFailures int                              `json:"consecutive_failures,omitempty"`
	PendingFingerprint  string                           `json:"pending_fingerprint,omitempty"`
	PendingSummary      runtimecfg.LocalCloudSyncSummary `json:"pending_summary"`
	LocalOnlySkipped    int                              `json:"local_only_skipped,omitempty"`
}

type localCloudBackgroundUpdateRequest struct {
	Enabled         bool `json:"enabled"`
	AutoPush        bool `json:"auto_push"`
	IntervalMinutes int  `json:"interval_minutes"`
}

func (s *Server) handleLocalCloudBackgroundStatus(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "background cloud sync is only available in desktop local mode")
		return
	}
	if !s.agentCheckAuth(w, r, models.TrustLevelFull, models.ScopeAdmin) {
		return
	}
	status, err := loadLocalCloudBackgroundStatus()
	if err != nil {
		respondInternalError(w, err)
		return
	}
	respondOK(w, status)
}

func (s *Server) handleLocalCloudBackgroundUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "background cloud sync is only available in desktop local mode")
		return
	}
	if !s.agentCheckAuth(w, r, models.TrustLevelFull, models.ScopeAdmin) {
		return
	}
	s.localCloudSyncMu.Lock()
	defer s.localCloudSyncMu.Unlock()
	var req localCloudBackgroundUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	if req.IntervalMinutes < localCloudBackgroundMinInterval || req.IntervalMinutes > localCloudBackgroundMaxInterval {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, fmt.Sprintf("interval_minutes must be between %d and %d", localCloudBackgroundMinInterval, localCloudBackgroundMaxInterval))
		return
	}
	configPath, cfg, err := runtimecfg.LoadConfig("")
	if err != nil {
		respondInternalError(w, err)
		return
	}
	if req.AutoPush && strings.TrimSpace(cfg.Local.CloudSync.BaselineFingerprint) == "" {
		respondError(w, http.StatusConflict, ErrCodeConflict, "complete one confirmed upload or recovery before enabling automatic upload")
		return
	}
	cfg.Local.CloudSync.Enabled = req.Enabled
	cfg.Local.CloudSync.AutoPush = req.Enabled && req.AutoPush
	cfg.Local.CloudSync.IntervalMinutes = req.IntervalMinutes
	if req.Enabled {
		cfg.Local.CloudSync.State = "waiting"
		cfg.Local.CloudSync.NextCheckAt = time.Now().UTC().Format(time.RFC3339)
		cfg.Local.CloudSync.LastError = ""
		cfg.Local.CloudSync.ConsecutiveFailures = 0
	} else {
		cfg.Local.CloudSync.State = "disabled"
		cfg.Local.CloudSync.NextCheckAt = ""
	}
	if err := runtimecfg.SaveConfig(configPath, cfg); err != nil {
		respondInternalError(w, err)
		return
	}
	respondOK(w, backgroundResponseFromConfig(cfg.Local.CloudSync))
}

func (s *Server) handleLocalCloudBackgroundCheck(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "background cloud sync is only available in desktop local mode")
		return
	}
	if !s.agentCheckAuth(w, r, models.TrustLevelFull, models.ScopeAdmin) {
		return
	}
	if !s.localCloudSyncMu.TryLock() {
		respondError(w, http.StatusConflict, ErrCodeConflict, "a cloud sync check is already running")
		return
	}
	defer s.localCloudSyncMu.Unlock()
	status, err := s.checkLocalCloudInBackground(r.Context(), true)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	respondOK(w, status)
}

func (s *Server) StartLocalCloudBackgroundSync(ctx context.Context) {
	if !s.isLocalMode() || s.LocalOwnerID == uuid.Nil {
		return
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		s.runLocalCloudBackgroundCheckIfDue(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.runLocalCloudBackgroundCheckIfDue(ctx)
			}
		}
	}()
}

func markLocalCloudBackgroundCurrent(bundle *models.Bundle) error {
	configPath, cfg, err := runtimecfg.LoadConfig("")
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	interval := cfg.Local.CloudSync.IntervalMinutes
	if interval < localCloudBackgroundMinInterval {
		interval = 15
	}
	cfg.Local.CloudSync.State = "current"
	cfg.Local.CloudSync.Direction = "current"
	cfg.Local.CloudSync.LastCheckedAt = now.Format(time.RFC3339)
	cfg.Local.CloudSync.LastError = ""
	cfg.Local.CloudSync.ConsecutiveFailures = 0
	cfg.Local.CloudSync.PendingFingerprint = ""
	cfg.Local.CloudSync.PendingSummary = runtimecfg.LocalCloudSyncSummary{}
	cfg.Local.CloudSync.LocalOnlySkipped = 0
	if fingerprint, fingerprintErr := localCloudSyncContentFingerprint(bundle); fingerprintErr == nil {
		cfg.Local.CloudSync.BaselineFingerprint = fingerprint
		cfg.Local.CloudSync.LocalFingerprint = fingerprint
		cfg.Local.CloudSync.CloudFingerprint = fingerprint
	}
	if cfg.Local.CloudSync.Enabled {
		cfg.Local.CloudSync.NextCheckAt = now.Add(time.Duration(interval) * time.Minute).Format(time.RFC3339)
	} else {
		cfg.Local.CloudSync.NextCheckAt = ""
	}
	return runtimecfg.SaveConfig(configPath, cfg)
}

func disableLocalCloudBackgroundSync() error {
	configPath, cfg, err := runtimecfg.LoadConfig("")
	if err != nil {
		return err
	}
	cfg.Local.CloudSync.Enabled = false
	cfg.Local.CloudSync.AutoPush = false
	cfg.Local.CloudSync.State = "disabled"
	cfg.Local.CloudSync.Direction = ""
	cfg.Local.CloudSync.NextCheckAt = ""
	cfg.Local.CloudSync.LastError = ""
	cfg.Local.CloudSync.ConsecutiveFailures = 0
	cfg.Local.CloudSync.PendingFingerprint = ""
	cfg.Local.CloudSync.PendingSummary = runtimecfg.LocalCloudSyncSummary{}
	cfg.Local.CloudSync.LocalOnlySkipped = 0
	cfg.Local.CloudSync.BaselineFingerprint = ""
	cfg.Local.CloudSync.LocalFingerprint = ""
	cfg.Local.CloudSync.CloudFingerprint = ""
	return runtimecfg.SaveConfig(configPath, cfg)
}

func (s *Server) runLocalCloudBackgroundCheckIfDue(ctx context.Context) {
	_, cfg, err := runtimecfg.LoadConfig("")
	if err != nil || !cfg.Local.CloudSync.Enabled {
		return
	}
	if next, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(cfg.Local.CloudSync.NextCheckAt)); parseErr == nil && time.Now().UTC().Before(next) {
		return
	}
	if !s.localCloudSyncMu.TryLock() {
		return
	}
	defer s.localCloudSyncMu.Unlock()
	_, _ = s.checkLocalCloudInBackground(ctx, false)
}

func (s *Server) checkLocalCloudInBackground(ctx context.Context, manual bool) (localCloudBackgroundResponse, error) {
	configPath, cfg, err := runtimecfg.LoadConfig("")
	if err != nil {
		return localCloudBackgroundResponse{}, err
	}
	interval := cfg.Local.CloudSync.IntervalMinutes
	if interval < localCloudBackgroundMinInterval {
		interval = 15
	}
	now := time.Now().UTC()
	cfg.Local.CloudSync.LastCheckedAt = now.Format(time.RFC3339)
	cfg.Local.CloudSync.NextCheckAt = now.Add(time.Duration(interval) * time.Minute).Format(time.RFC3339)
	cfg.Local.CloudSync.State = "checking"
	cfg.Local.CloudSync.LastError = ""
	if err := runtimecfg.SaveConfig(configPath, cfg); err != nil {
		return localCloudBackgroundResponse{}, err
	}

	_, bundle, skipped, fingerprint, cloudRevision, checkErr := s.prepareLocalCloudPull(ctx, s.LocalOwnerID)
	if checkErr != nil {
		_, _ = s.recordLocalDeviceEvent(ctx, s.LocalOwnerID, "error", checkErr.Error())
		return s.saveLocalCloudBackgroundError(configPath, cfg, now, interval, checkErr)
	}
	preview, checkErr := s.SyncService.PreviewBundle(ctx, s.LocalOwnerID, *bundle)
	if checkErr != nil {
		return s.saveLocalCloudBackgroundError(configPath, cfg, now, interval, checkErr)
	}
	summary := localCloudBackgroundPreviewSummary(preview)
	localBundle, checkErr := s.prepareLocalCloudComparisonBundle(ctx, s.LocalOwnerID)
	if checkErr != nil {
		return s.saveLocalCloudBackgroundError(configPath, cfg, now, interval, checkErr)
	}
	localFingerprint, checkErr := localCloudSyncContentFingerprint(localBundle)
	if checkErr != nil {
		return s.saveLocalCloudBackgroundError(configPath, cfg, now, interval, checkErr)
	}
	cloudFingerprint, checkErr := localCloudSyncContentFingerprint(bundle)
	if checkErr != nil {
		return s.saveLocalCloudBackgroundError(configPath, cfg, now, interval, checkErr)
	}
	if _, latest, reloadErr := runtimecfg.LoadConfig(""); reloadErr == nil {
		cfg = latest
	}
	cfg.Local.CloudSync.LastCheckedAt = now.Format(time.RFC3339)
	cfg.Local.CloudSync.NextCheckAt = now.Add(time.Duration(interval) * time.Minute).Format(time.RFC3339)
	cfg.Local.CloudSync.LastError = ""
	cfg.Local.CloudSync.ConsecutiveFailures = 0
	cfg.Local.CloudSync.PendingSummary = summary
	cfg.Local.CloudSync.LocalOnlySkipped = skipped.Total
	cfg.Local.CloudSync.PendingFingerprint = fingerprint
	cfg.Local.CloudSync.LocalFingerprint = localFingerprint
	cfg.Local.CloudSync.CloudFingerprint = cloudFingerprint
	baseline := strings.TrimSpace(cfg.Local.CloudSync.BaselineFingerprint)
	cfg.Local.CloudSync.Direction = localCloudSyncDirection(localFingerprint, cloudFingerprint, baseline)
	if cfg.Local.CloudSync.Direction == "local_changed" && cfg.Local.CloudSync.AutoPush {
		if checkErr := s.autoPushLocalCloudBundle(ctx, cloudRevision, localBundle); checkErr != nil {
			if isLocalCloudRevisionConflict(checkErr) {
				cfg.Local.CloudSync.State = "changes_available"
				cfg.Local.CloudSync.Direction = "both_changed"
				cfg.Local.CloudSync.LastError = ""
			} else {
				return s.saveLocalCloudBackgroundError(configPath, cfg, now, interval, checkErr)
			}
		} else {
			if _, latest, reloadErr := runtimecfg.LoadConfig(""); reloadErr == nil {
				cfg = latest
			}
			cfg.Local.CloudSync.LastCheckedAt = now.Format(time.RFC3339)
			cfg.Local.CloudSync.NextCheckAt = now.Add(time.Duration(interval) * time.Minute).Format(time.RFC3339)
			cfg.Local.CloudSync.State = "current"
			cfg.Local.CloudSync.Direction = "current"
			cfg.Local.CloudSync.BaselineFingerprint = localFingerprint
			cfg.Local.CloudSync.LocalFingerprint = localFingerprint
			cfg.Local.CloudSync.CloudFingerprint = localFingerprint
			cfg.Local.CloudSync.LastAutoPushAt = time.Now().UTC().Format(time.RFC3339)
			cfg.Local.CloudSync.PendingFingerprint = ""
			cfg.Local.CloudSync.PendingSummary = runtimecfg.LocalCloudSyncSummary{}
			cfg.Local.CloudSync.LocalOnlySkipped = 0
		}
	}
	switch cfg.Local.CloudSync.Direction {
	case "current":
		cfg.Local.CloudSync.State = "current"
		cfg.Local.CloudSync.BaselineFingerprint = localFingerprint
		cfg.Local.CloudSync.PendingFingerprint = ""
	case "unclassified":
		cfg.Local.CloudSync.State = "changes_available"
	case "cloud_changed":
		cfg.Local.CloudSync.State = "changes_available"
	case "local_changed":
		cfg.Local.CloudSync.State = "changes_available"
	default:
		cfg.Local.CloudSync.State = "changes_available"
	}
	if manual && !cfg.Local.CloudSync.Enabled {
		cfg.Local.CloudSync.NextCheckAt = ""
	}
	if err := runtimecfg.SaveConfig(configPath, cfg); err != nil {
		return localCloudBackgroundResponse{}, err
	}
	_, _ = s.recordLocalDeviceEvent(ctx, s.LocalOwnerID, "check", "")
	return backgroundResponseFromConfig(cfg.Local.CloudSync), nil
}

func isLocalCloudRevisionConflict(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "returned 409") || strings.Contains(message, "revision conflict")
}

func (s *Server) autoPushLocalCloudBundle(ctx context.Context, expectedRevision string, bundle *models.Bundle) error {
	if bundle == nil {
		return fmt.Errorf("local bundle is required")
	}
	status, profile, err := s.localCloudStatusWithProfile(ctx, false)
	if err != nil {
		return err
	}
	if !status.Connected {
		return fmt.Errorf("official cloud account is not connected")
	}
	currentDevice, err := s.recordLocalDeviceEvent(ctx, s.LocalOwnerID, "heartbeat", "")
	if err != nil {
		return fmt.Errorf("update local device record: %w", err)
	}
	manifest, err := buildLocalDeviceAssetManifest(bundle, currentDevice)
	if err != nil {
		return fmt.Errorf("build device asset manifest: %w", err)
	}
	if err := addLocalDeviceAssetManifestToBundle(bundle, manifest); err != nil {
		return fmt.Errorf("add device asset manifest: %w", err)
	}
	if _, err := newLocalCloudClient(status.APIBase, profile.Token).importBundleConditional(ctx, expectedRevision, *bundle); err != nil {
		return fmt.Errorf("automatic cloud upload: %w", err)
	}
	if _, err := s.recordLocalDeviceEvent(ctx, s.LocalOwnerID, "push", ""); err != nil {
		return fmt.Errorf("automatic upload completed but device record update failed: %w", err)
	}
	if err := s.writeLocalDeviceAssetManifest(ctx, s.LocalOwnerID, manifest); err != nil {
		return fmt.Errorf("automatic upload completed but asset receipt update failed: %w", err)
	}
	return nil
}

func (s *Server) prepareLocalCloudComparisonBundle(ctx context.Context, userID uuid.UUID) (*models.Bundle, error) {
	if err := s.prepareLocalMCPDeviceConfigForSync(ctx, userID); err != nil {
		return nil, fmt.Errorf("prepare portable MCP definitions: %w", err)
	}
	bundle, err := s.SyncService.ExportBundleJSON(ctx, userID, models.BundleFilters{})
	if err != nil {
		return nil, err
	}
	policies, err := s.readLocalAssetPolicies(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("read local asset policies: %w", err)
	}
	addLocalOnlyDeletionsToBundle(bundle, policies)
	applyLocalAssetPoliciesToBundle(bundle, policies)
	return bundle, nil
}

func localCloudSyncContentFingerprint(bundle *models.Bundle) (string, error) {
	if bundle == nil {
		return "", fmt.Errorf("bundle is required")
	}
	documents := make(map[string]models.BundleDocumentFile, len(bundle.Documents))
	for documentPath, document := range bundle.Documents {
		if strings.HasPrefix(documentPath, localDeviceLedgerRoot+"/") || strings.HasPrefix(documentPath, localDeviceAssetManifestRoot+"/") {
			continue
		}
		if documentPath == portableMCPDefinitionPath {
			var definition portableMCPDefinition
			if err := json.Unmarshal([]byte(document.Content), &definition); err != nil {
				return "", err
			}
			definition.GeneratedAt = ""
			content, err := json.Marshal(definition)
			if err != nil {
				return "", err
			}
			document.Content = string(content)
		}
		documents[documentPath] = document
	}
	content := struct {
		Version   string                               `json:"version"`
		Mode      string                               `json:"mode,omitempty"`
		Profile   map[string]string                    `json:"profile,omitempty"`
		Skills    map[string]models.BundleSkill        `json:"skills,omitempty"`
		Memory    []models.BundleMemoryItem            `json:"memory,omitempty"`
		Documents map[string]models.BundleDocumentFile `json:"documents,omitempty"`
	}{
		Version:   bundle.Version,
		Mode:      normalizedLocalCloudBundleMode(bundle.Mode),
		Profile:   bundle.Profile,
		Skills:    bundle.Skills,
		Memory:    bundle.Memory,
		Documents: documents,
	}
	data, err := json.Marshal(content)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func normalizedLocalCloudBundleMode(mode string) string {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		return "merge"
	}
	return mode
}

func localCloudSyncDirection(localFingerprint, cloudFingerprint, baseline string) string {
	localFingerprint = strings.TrimSpace(localFingerprint)
	cloudFingerprint = strings.TrimSpace(cloudFingerprint)
	baseline = strings.TrimSpace(baseline)
	switch {
	case localFingerprint != "" && localFingerprint == cloudFingerprint:
		return "current"
	case baseline == "":
		return "unclassified"
	case localFingerprint == baseline && cloudFingerprint != baseline:
		return "cloud_changed"
	case cloudFingerprint == baseline && localFingerprint != baseline:
		return "local_changed"
	default:
		return "both_changed"
	}
}

func (s *Server) saveLocalCloudBackgroundError(configPath string, cfg *runtimecfg.CLIConfig, now time.Time, interval int, checkErr error) (localCloudBackgroundResponse, error) {
	if _, latest, reloadErr := runtimecfg.LoadConfig(""); reloadErr == nil {
		cfg = latest
	}
	cfg.Local.CloudSync.State = "error"
	cfg.Local.CloudSync.Direction = ""
	cfg.Local.CloudSync.LastCheckedAt = now.Format(time.RFC3339)
	cfg.Local.CloudSync.ConsecutiveFailures++
	cfg.Local.CloudSync.NextCheckAt = now.Add(localCloudBackgroundRetryDelay(interval, cfg.Local.CloudSync.ConsecutiveFailures)).Format(time.RFC3339)
	cfg.Local.CloudSync.LastError = checkErr.Error()
	_ = runtimecfg.SaveConfig(configPath, cfg)
	return backgroundResponseFromConfig(cfg.Local.CloudSync), checkErr
}

func localCloudBackgroundRetryDelay(intervalMinutes, failures int) time.Duration {
	if intervalMinutes < localCloudBackgroundMinInterval {
		intervalMinutes = 15
	}
	if failures < 1 {
		failures = 1
	}
	multiplier := 1 << min(failures-1, 6)
	delay := time.Duration(intervalMinutes*multiplier) * time.Minute
	if delay > 6*time.Hour {
		return 6 * time.Hour
	}
	return delay
}

func localCloudBackgroundPreviewSummary(preview *models.BundlePreviewResult) runtimecfg.LocalCloudSyncSummary {
	var summary runtimecfg.LocalCloudSyncSummary
	if preview == nil {
		return summary
	}
	for _, entry := range preview.Profile {
		addLocalCloudBackgroundAction(&summary, entry.Action)
	}
	for _, entry := range preview.Memory {
		addLocalCloudBackgroundAction(&summary, entry.Action)
	}
	for _, skill := range preview.Skills {
		for _, entry := range skill.Files {
			addLocalCloudBackgroundAction(&summary, entry.Action)
		}
	}
	for _, entry := range preview.Documents {
		if strings.HasPrefix(entry.Path, localDeviceLedgerRoot+"/") || strings.HasPrefix(entry.Path, localDeviceAssetManifestRoot+"/") {
			continue
		}
		addLocalCloudBackgroundAction(&summary, entry.Action)
	}
	return summary
}

func addLocalCloudBackgroundAction(summary *runtimecfg.LocalCloudSyncSummary, action string) {
	switch action {
	case "create":
		summary.Create++
	case "update":
		summary.Update++
	case "delete":
		summary.Delete++
	case "skip":
		summary.Skip++
	case "conflict":
		summary.Conflict++
	}
}

func loadLocalCloudBackgroundStatus() (localCloudBackgroundResponse, error) {
	_, cfg, err := runtimecfg.LoadConfig("")
	if err != nil {
		return localCloudBackgroundResponse{}, err
	}
	return backgroundResponseFromConfig(cfg.Local.CloudSync), nil
}

func backgroundResponseFromConfig(syncConfig runtimecfg.LocalCloudSyncConfig) localCloudBackgroundResponse {
	state := strings.TrimSpace(syncConfig.State)
	if state == "" {
		if syncConfig.Enabled {
			state = "waiting"
		} else {
			state = "disabled"
		}
	}
	return localCloudBackgroundResponse{
		Enabled:             syncConfig.Enabled,
		AutoPush:            syncConfig.AutoPush,
		IntervalMinutes:     syncConfig.IntervalMinutes,
		State:               state,
		Direction:           syncConfig.Direction,
		BaselineReady:       strings.TrimSpace(syncConfig.BaselineFingerprint) != "",
		LastCheckedAt:       syncConfig.LastCheckedAt,
		LastAutoPushAt:      syncConfig.LastAutoPushAt,
		NextCheckAt:         syncConfig.NextCheckAt,
		LastError:           syncConfig.LastError,
		ConsecutiveFailures: syncConfig.ConsecutiveFailures,
		PendingFingerprint:  syncConfig.PendingFingerprint,
		PendingSummary:      syncConfig.PendingSummary,
		LocalOnlySkipped:    syncConfig.LocalOnlySkipped,
	}
}

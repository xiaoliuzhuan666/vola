package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/runtimecfg"
	"github.com/agi-bar/vola/internal/services"
	"github.com/google/uuid"
)

const localDeviceLedgerRoot = "/projects/private-doc-library/.vola/devices"

type localDeviceRecord struct {
	Version      string   `json:"version"`
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Platform     string   `json:"platform"`
	Architecture string   `json:"architecture,omitempty"`
	Current      bool     `json:"current,omitempty"`
	LastSeenAt   string   `json:"last_seen_at"`
	LastPushAt   string   `json:"last_push_at,omitempty"`
	LastPullAt   string   `json:"last_pull_at,omitempty"`
	LastError    string   `json:"last_error,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
}

type localDeviceLedgerResponse struct {
	Version         string              `json:"version"`
	CurrentDeviceID string              `json:"current_device_id"`
	StoragePath     string              `json:"storage_path"`
	Devices         []localDeviceRecord `json:"devices"`
}

type localDeviceRenameRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleLocalDeviceLedger(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "device ledger is only available in desktop local mode")
		return
	}
	if !s.agentCheckAuth(w, r, models.TrustLevelFull, models.ScopeAdmin) {
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}
	current, err := s.recordLocalDeviceEvent(r.Context(), userID, "heartbeat", "")
	if err != nil {
		respondInternalError(w, err)
		return
	}
	devices, err := s.listLocalDeviceRecords(r.Context(), userID, current.ID)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	respondOK(w, localDeviceLedgerResponse{
		Version:         "vola.device-ledger/v1",
		CurrentDeviceID: current.ID,
		StoragePath:     localDeviceLedgerRoot,
		Devices:         devices,
	})
}

func (s *Server) handleLocalDeviceHeartbeat(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "device ledger is only available in desktop local mode")
		return
	}
	if !s.agentCheckAuth(w, r, models.TrustLevelFull, models.ScopeAdmin) {
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}
	record, err := s.recordLocalDeviceEvent(r.Context(), userID, "heartbeat", "")
	if err != nil {
		respondInternalError(w, err)
		return
	}
	respondOK(w, record)
}

func (s *Server) handleLocalDeviceRename(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "device ledger is only available in desktop local mode")
		return
	}
	if !s.agentCheckAuth(w, r, models.TrustLevelFull, models.ScopeAdmin) {
		return
	}
	var req localDeviceRenameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 80 {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "device name must be between 1 and 80 characters")
		return
	}
	configPath, cfg, err := runtimecfg.LoadConfig("")
	if err != nil {
		respondInternalError(w, err)
		return
	}
	cfg.Local.DeviceName = name
	if err := runtimecfg.SaveConfig(configPath, cfg); err != nil {
		respondInternalError(w, err)
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}
	record, err := s.recordLocalDeviceEvent(r.Context(), userID, "heartbeat", "")
	if err != nil {
		respondInternalError(w, err)
		return
	}
	respondOK(w, record)
}

func (s *Server) recordLocalDeviceEvent(ctx context.Context, userID uuid.UUID, event, eventError string) (localDeviceRecord, error) {
	if s.FileTreeService == nil {
		return localDeviceRecord{}, errors.New("file tree service not configured")
	}
	configPath, cfg, err := runtimecfg.LoadConfig("")
	if err != nil {
		return localDeviceRecord{}, err
	}
	changed := false
	if strings.TrimSpace(cfg.Local.DeviceID) == "" {
		cfg.Local.DeviceID = uuid.NewString()
		changed = true
	}
	if strings.TrimSpace(cfg.Local.DeviceName) == "" {
		hostname, _ := os.Hostname()
		hostname = strings.TrimSpace(hostname)
		if hostname == "" {
			hostname = "Vola Desktop"
		}
		cfg.Local.DeviceName = hostname
		changed = true
	}
	if changed {
		if err := runtimecfg.SaveConfig(configPath, cfg); err != nil {
			return localDeviceRecord{}, err
		}
	}

	recordPath := path.Join(localDeviceLedgerRoot, cfg.Local.DeviceID+".json")
	record := localDeviceRecord{
		Version:      "vola.device/v1",
		ID:           cfg.Local.DeviceID,
		Name:         cfg.Local.DeviceName,
		Platform:     runtime.GOOS,
		Architecture: runtime.GOARCH,
		Capabilities: []string{"portable-documents", "skill-install", "mcp-bindings"},
	}
	if entry, readErr := s.FileTreeService.Read(ctx, userID, recordPath, models.TrustLevelFull); readErr == nil {
		_ = json.Unmarshal([]byte(entry.Content), &record)
		record.ID = cfg.Local.DeviceID
		record.Name = cfg.Local.DeviceName
		record.Platform = runtime.GOOS
		record.Architecture = runtime.GOARCH
	} else if !errors.Is(readErr, services.ErrEntryNotFound) {
		return localDeviceRecord{}, readErr
	}
	now := time.Now().UTC().Format(time.RFC3339)
	record.LastSeenAt = now
	switch event {
	case "push":
		record.LastPushAt = now
		record.LastError = ""
	case "pull":
		record.LastPullAt = now
		record.LastError = ""
	case "check":
		record.LastError = ""
	case "error":
		record.LastError = strings.TrimSpace(eventError)
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return localDeviceRecord{}, err
	}
	_, err = s.FileTreeService.WriteEntry(ctx, userID, recordPath, string(append(data, '\n')), "application/json", models.FileTreeWriteOptions{
		Kind: "device_record",
		Metadata: map[string]interface{}{
			"source":           "vola-device-registry",
			"asset_type":       "device_record",
			"source_of_truth":  "device",
			"sync_scope":       "personal_devices",
			"sync_channel":     "vola-cloud",
			"exclude_from_git": true,
			"portable_copy":    true,
		},
		MinTrustLevel: models.TrustLevelWork,
	})
	if err != nil {
		return localDeviceRecord{}, err
	}
	return record, nil
}

func (s *Server) listLocalDeviceRecords(ctx context.Context, userID uuid.UUID, currentID string) ([]localDeviceRecord, error) {
	snapshot, err := s.FileTreeService.Snapshot(ctx, userID, localDeviceLedgerRoot, models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, services.ErrEntryNotFound) {
			return []localDeviceRecord{}, nil
		}
		return nil, err
	}
	devices := make([]localDeviceRecord, 0, len(snapshot.Entries))
	for _, entry := range snapshot.Entries {
		if entry.IsDirectory || entry.DeletedAt != nil || !strings.HasSuffix(entry.Path, ".json") {
			continue
		}
		var record localDeviceRecord
		if err := json.Unmarshal([]byte(entry.Content), &record); err != nil || strings.TrimSpace(record.ID) == "" {
			continue
		}
		record.Current = record.ID == currentID
		devices = append(devices, record)
	}
	sort.SliceStable(devices, func(i, j int) bool {
		if devices[i].Current != devices[j].Current {
			return devices[i].Current
		}
		return devices[i].LastSeenAt > devices[j].LastSeenAt
	})
	return devices, nil
}

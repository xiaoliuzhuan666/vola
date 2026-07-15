package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/services"
	"github.com/google/uuid"
)

func (s *Server) handleLocalMCPServersGet(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "MCP device configuration is only available in desktop local mode")
		return
	}
	if !s.agentCheckAuth(w, r, models.TrustLevelFull, models.ScopeAdmin) {
		return
	}
	if s.VaultService == nil || s.FileTreeService == nil {
		respondNotConfigured(w, "vault or file tree service")
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}
	config, err := s.readLocalMCPRuntimeConfig(r.Context(), userID)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	if localMCPRuntimeHasPlaintextSecrets(config) {
		stored, obsoleteScopes, err := s.encryptLocalMCPRuntimeConfig(r.Context(), userID, config, config)
		if err != nil {
			respondInternalError(w, err)
			return
		}
		if err := s.persistLocalMCPRuntimeConfig(r.Context(), userID, stored, obsoleteScopes); err != nil {
			respondInternalError(w, err)
			return
		}
		config = stored
	}
	hydrated, err := s.localMCPRuntimeConfigForUI(r.Context(), userID, config)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	respondOK(w, hydrated)
}

func (s *Server) handleLocalMCPPortableGet(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "MCP portable definitions are only available in desktop local mode")
		return
	}
	if !s.agentCheckAuth(w, r, models.TrustLevelFull, models.ScopeAdmin) {
		return
	}
	if s.FileTreeService == nil {
		respondNotConfigured(w, "file tree service")
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}
	entry, err := s.FileTreeService.Read(r.Context(), userID, portableMCPDefinitionPath, models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, services.ErrEntryNotFound) {
			respondOK(w, portableMCPDefinition{
				Version:      "vola.mcp-portable/v1",
				SecretPolicy: "device_local",
				Servers:      []portableMCPServerDefinition{},
			})
			return
		}
		respondInternalError(w, err)
		return
	}
	var config portableMCPDefinition
	if err := json.Unmarshal([]byte(entry.Content), &config); err != nil {
		respondInternalError(w, err)
		return
	}
	if config.Servers == nil {
		config.Servers = []portableMCPServerDefinition{}
	}
	respondOK(w, config)
}

func (s *Server) handleLocalMCPServersUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "MCP device configuration is only available in desktop local mode")
		return
	}
	if !s.agentCheckAuth(w, r, models.TrustLevelFull, models.ScopeAdmin) {
		return
	}
	if s.VaultService == nil || s.FileTreeService == nil {
		respondNotConfigured(w, "vault or file tree service")
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}
	var incoming localMCPRuntimeConfig
	if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	existing, err := s.readLocalMCPRuntimeConfig(r.Context(), userID)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	stored, obsoleteScopes, err := s.encryptLocalMCPRuntimeConfig(r.Context(), userID, existing, incoming)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	if err := s.persistLocalMCPRuntimeConfig(r.Context(), userID, stored, obsoleteScopes); err != nil {
		respondInternalError(w, err)
		return
	}
	hydrated, err := s.localMCPRuntimeConfigForUI(r.Context(), userID, stored)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	respondOK(w, hydrated)
}

func (s *Server) persistLocalMCPRuntimeConfig(ctx context.Context, userID uuid.UUID, config localMCPRuntimeConfig, obsoleteScopes []string) error {
	content, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if _, err := s.FileTreeService.WriteEntry(ctx, userID, localMCPRuntimeConfigPath, string(append(content, '\n')), "application/json", models.FileTreeWriteOptions{
		Kind: "mcp_device_config",
		Metadata: map[string]interface{}{
			"source":           "vola-mcp-device",
			"asset_type":       "mcp_runtime_config",
			"sync_scope":       "local_only",
			"secret_policy":    "encrypted_vault_refs",
			"exclude_from_git": true,
		},
		MinTrustLevel: models.TrustLevelFull,
	}); err != nil {
		return err
	}
	for _, scope := range obsoleteScopes {
		if err := s.VaultService.Delete(ctx, userID, scope); err != nil {
			return fmt.Errorf("delete obsolete MCP credential: %w", err)
		}
	}
	if err := s.syncPortableMCPDefinitions(ctx, userID); err != nil {
		return err
	}
	if s.MCPGateway != nil {
		return s.MCPGateway.Reload(ctx)
	}
	return nil
}

func (s *Server) readLocalMCPRuntimeConfig(ctx context.Context, userID uuid.UUID) (localMCPRuntimeConfig, error) {
	config := localMCPRuntimeConfig{Version: "1.0.0", Servers: []localMCPRuntimeServer{}}
	if s.FileTreeService == nil {
		return config, fmt.Errorf("file tree service not configured")
	}
	entry, err := s.FileTreeService.Read(ctx, userID, localMCPRuntimeConfigPath, models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, services.ErrEntryNotFound) {
			return config, nil
		}
		return config, err
	}
	if err := json.Unmarshal([]byte(entry.Content), &config); err != nil {
		return config, err
	}
	if config.Servers == nil {
		config.Servers = []localMCPRuntimeServer{}
	}
	return config, nil
}

func (s *Server) prepareLocalMCPDeviceConfigForSync(ctx context.Context, userID uuid.UUID) error {
	if s.FileTreeService == nil {
		return fmt.Errorf("file tree service not configured")
	}
	entry, err := s.FileTreeService.Read(ctx, userID, localMCPRuntimeConfigPath, models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, services.ErrEntryNotFound) {
			return s.syncPortableMCPDefinitions(ctx, userID)
		}
		return err
	}
	if s.VaultService == nil {
		return fmt.Errorf("vault service not configured")
	}
	var config localMCPRuntimeConfig
	if err := json.Unmarshal([]byte(entry.Content), &config); err != nil {
		return err
	}
	stored, obsoleteScopes, err := s.encryptLocalMCPRuntimeConfig(ctx, userID, config, config)
	if err != nil {
		return err
	}
	canonical, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return err
	}
	metadataReady := metadataScope(entry.Metadata) == "local_only" && entry.Metadata["exclude_from_git"] == true && entry.Metadata["secret_policy"] == "encrypted_vault_refs"
	if strings.TrimSpace(entry.Content) != strings.TrimSpace(string(canonical)) || !metadataReady {
		return s.persistLocalMCPRuntimeConfig(ctx, userID, stored, obsoleteScopes)
	}
	return s.syncPortableMCPDefinitions(ctx, userID)
}

func (s *Server) encryptLocalMCPRuntimeConfig(ctx context.Context, userID uuid.UUID, existing, incoming localMCPRuntimeConfig) (localMCPRuntimeConfig, []string, error) {
	existingByID := make(map[string]localMCPRuntimeServer, len(existing.Servers))
	obsoleteScopes := map[string]struct{}{}
	for _, server := range existing.Servers {
		existingByID[server.ID] = server
		for key, scope := range server.EnvRefs {
			if scope == localMCPSecretScope(server.ID, key) {
				obsoleteScopes[scope] = struct{}{}
			}
		}
	}
	stored := localMCPRuntimeConfig{Version: strings.TrimSpace(incoming.Version), Servers: make([]localMCPRuntimeServer, 0, len(incoming.Servers))}
	if stored.Version == "" {
		stored.Version = "1.0.0"
	}
	seenIDs := map[string]struct{}{}
	for _, server := range incoming.Servers {
		server.ID = strings.TrimSpace(server.ID)
		if !localMCPServerIDPattern.MatchString(server.ID) || len(server.ID) > 128 {
			return stored, nil, fmt.Errorf("MCP server id must contain only letters, numbers, underscores, and hyphens")
		}
		if _, exists := seenIDs[server.ID]; exists {
			return stored, nil, fmt.Errorf("duplicate MCP server id %q", server.ID)
		}
		seenIDs[server.ID] = struct{}{}
		for _, key := range localMCPRuntimeEnvKeys(server) {
			if !localMCPEnvKeyPattern.MatchString(key) {
				return stored, nil, fmt.Errorf("invalid environment variable name %q", key)
			}
		}
	}
	for _, server := range incoming.Servers {
		server.ID = strings.TrimSpace(server.ID)
		old := existingByID[server.ID]
		keys := localMCPRuntimeEnvKeys(server)
		refs := make(map[string]string, len(keys))
		for _, key := range keys {
			value := server.Env[key]
			scope := localMCPSecretScope(server.ID, key)
			switch {
			case strings.TrimSpace(value) != "":
				if err := s.VaultService.Write(ctx, userID, scope, value, "MCP device credential", models.TrustLevelFull); err != nil {
					return stored, nil, err
				}
				refs[key] = scope
			case old.EnvRefs[key] == scope:
				if _, err := s.VaultService.Read(ctx, userID, scope, models.TrustLevelFull); err == nil {
					refs[key] = scope
				}
			case strings.TrimSpace(old.Env[key]) != "":
				if err := s.VaultService.Write(ctx, userID, scope, old.Env[key], "Migrated MCP device credential", models.TrustLevelFull); err != nil {
					return stored, nil, err
				}
				refs[key] = scope
			}
			if ref := refs[key]; ref != "" {
				delete(obsoleteScopes, ref)
			}
		}
		server.Env = nil
		server.EnvKeys = keys
		server.EnvRefs = refs
		server.CredentialKeys = nil
		server.ReadyOnDevice = false
		if len(refs) != len(keys) || localMCPServerHasPortablePath(server) {
			server.Enabled = false
		}
		stored.Servers = append(stored.Servers, server)
	}
	obsolete := make([]string, 0, len(obsoleteScopes))
	for scope := range obsoleteScopes {
		obsolete = append(obsolete, scope)
	}
	sort.Strings(obsolete)
	return stored, obsolete, nil
}

func localMCPRuntimeHasPlaintextSecrets(config localMCPRuntimeConfig) bool {
	for _, server := range config.Servers {
		for _, value := range server.Env {
			if strings.TrimSpace(value) != "" {
				return true
			}
		}
	}
	return false
}

func (s *Server) localMCPRuntimeConfigForUI(ctx context.Context, userID uuid.UUID, config localMCPRuntimeConfig) (localMCPRuntimeConfig, error) {
	for index := range config.Servers {
		server := &config.Servers[index]
		keys := localMCPRuntimeEnvKeys(*server)
		configured := make([]string, 0, len(keys))
		uiEnv := make(map[string]string, len(keys))
		for _, key := range keys {
			uiEnv[key] = ""
			if strings.TrimSpace(server.Env[key]) != "" {
				configured = append(configured, key)
				continue
			}
			if scope := strings.TrimSpace(server.EnvRefs[key]); scope == localMCPSecretScope(server.ID, key) {
				if _, err := s.VaultService.Read(ctx, userID, scope, models.TrustLevelFull); err == nil {
					configured = append(configured, key)
				}
			}
		}
		server.Env = uiEnv
		server.EnvKeys = keys
		server.CredentialKeys = configured
		server.ReadyOnDevice = len(configured) == len(keys) && !localMCPServerHasPortablePath(*server)
		server.EnvRefs = nil
	}
	return config, nil
}

func localMCPRuntimeEnvKeys(server localMCPRuntimeServer) []string {
	set := make(map[string]struct{}, len(server.Env)+len(server.EnvRefs)+len(server.EnvKeys))
	for key := range server.Env {
		if key = strings.TrimSpace(key); key != "" {
			set[key] = struct{}{}
		}
	}
	for key := range server.EnvRefs {
		if key = strings.TrimSpace(key); key != "" {
			set[key] = struct{}{}
		}
	}
	for _, key := range server.EnvKeys {
		if key = strings.TrimSpace(key); key != "" {
			set[key] = struct{}{}
		}
	}
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func localMCPSecretScope(serverID, key string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(serverID) + "\x00" + strings.TrimSpace(key)))
	return "mcp-" + hex.EncodeToString(sum[:20])
}

func localMCPServerHasPortablePath(server localMCPRuntimeServer) bool {
	for _, value := range append([]string{server.Command}, server.Args...) {
		if strings.Contains(value, "${VOLA_MCP_") {
			return true
		}
	}
	return false
}

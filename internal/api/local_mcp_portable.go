package api

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/services"
	"github.com/google/uuid"
)

const (
	localMCPRuntimeConfigPath = "/settings/mcp-servers.json"
	portableMCPDefinitionPath = "/projects/private-doc-library/.vola/mcp/servers.json"
)

type localMCPRuntimeConfig struct {
	Version string                  `json:"version"`
	Servers []localMCPRuntimeServer `json:"servers"`
}

type localMCPRuntimeServer struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Enabled          bool              `json:"enabled"`
	Command          string            `json:"command"`
	Args             []string          `json:"args"`
	Env              map[string]string `json:"env,omitempty"`
	EnvKeys          []string          `json:"env_keys,omitempty"`
	EnvRefs          map[string]string `json:"env_refs,omitempty"`
	CredentialKeys   []string          `json:"credential_keys,omitempty"`
	RequiredBindings []string          `json:"required_bindings,omitempty"`
	ReadyOnDevice    bool              `json:"ready_on_device,omitempty"`
}

type portableMCPDefinition struct {
	Version      string                        `json:"version"`
	GeneratedAt  string                        `json:"generated_at"`
	SecretPolicy string                        `json:"secret_policy"`
	Servers      []portableMCPServerDefinition `json:"servers"`
}

type portableMCPServerDefinition struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Enabled          bool              `json:"enabled"`
	Command          string            `json:"command"`
	Args             []string          `json:"args"`
	Env              map[string]string `json:"env"`
	EnvKeys          []string          `json:"env_keys,omitempty"`
	RequiredBindings []string          `json:"required_bindings,omitempty"`
	ReadyOnDevice    bool              `json:"ready_on_device"`
}

func (s *Server) syncPortableMCPDefinitions(ctx context.Context, userID uuid.UUID) error {
	if s.FileTreeService == nil {
		return nil
	}
	entry, err := s.FileTreeService.Read(ctx, userID, localMCPRuntimeConfigPath, models.TrustLevelFull)
	if err != nil {
		if !errors.Is(err, services.ErrEntryNotFound) {
			return err
		}
		if _, portableErr := s.FileTreeService.Read(ctx, userID, portableMCPDefinitionPath, models.TrustLevelFull); portableErr != nil {
			if errors.Is(portableErr, services.ErrEntryNotFound) {
				return nil
			}
			return portableErr
		}
	}
	var runtimeConfig localMCPRuntimeConfig
	if err == nil {
		if err := json.Unmarshal([]byte(entry.Content), &runtimeConfig); err != nil {
			return err
		}
	}
	policies, err := s.readLocalAssetPolicies(ctx, userID)
	if err != nil {
		return err
	}
	portable := filterPortableMCPServers(buildPortableMCPDefinition(runtimeConfig), policies)
	data, err := json.MarshalIndent(portable, "", "  ")
	if err != nil {
		return err
	}
	_, err = s.FileTreeService.WriteEntry(ctx, userID, portableMCPDefinitionPath, string(append(data, '\n')), "application/json", models.FileTreeWriteOptions{
		Kind: "mcp_portable_definition",
		Metadata: map[string]interface{}{
			"source":              "vola-mcp-portable",
			"asset_type":          "mcp",
			"source_of_truth":     "vola_hub",
			"sync_scope":          "personal_devices",
			"sync_channel":        "vola-cloud",
			"exclude_from_git":    true,
			"portable_copy":       true,
			"secret_policy":       "device_local",
			"runtime_config_path": localMCPRuntimeConfigPath,
		},
		MinTrustLevel: models.TrustLevelWork,
	})
	return err
}

func buildPortableMCPDefinition(config localMCPRuntimeConfig) portableMCPDefinition {
	definition := portableMCPDefinition{
		Version:      "vola.mcp-portable/v1",
		GeneratedAt:  nowRFC3339(),
		SecretPolicy: "device_local",
		Servers:      make([]portableMCPServerDefinition, 0, len(config.Servers)),
	}
	for _, server := range config.Servers {
		envKeySet := make(map[string]struct{}, len(server.Env)+len(server.EnvRefs)+len(server.EnvKeys))
		for key := range server.Env {
			envKeySet[key] = struct{}{}
		}
		for key := range server.EnvRefs {
			envKeySet[key] = struct{}{}
		}
		for _, key := range server.EnvKeys {
			envKeySet[key] = struct{}{}
		}
		envKeys := make([]string, 0, len(envKeySet))
		env := make(map[string]string, len(envKeySet))
		for key := range envKeySet {
			key = strings.TrimSpace(key)
			if key == "" {
				continue
			}
			envKeys = append(envKeys, key)
			env[key] = "${" + key + "}"
		}
		sort.Strings(envKeys)
		command, args, bindings := sanitizePortableMCPPaths(server.Command, server.Args)
		bindings = uniqueSortedStrings(append(bindings, server.RequiredBindings...))
		definition.Servers = append(definition.Servers, portableMCPServerDefinition{
			ID:               strings.TrimSpace(server.ID),
			Name:             strings.TrimSpace(server.Name),
			Enabled:          server.Enabled,
			Command:          command,
			Args:             args,
			Env:              env,
			EnvKeys:          envKeys,
			RequiredBindings: bindings,
			ReadyOnDevice:    false,
		})
	}
	return definition
}

func uniqueSortedStrings(values []string) []string {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			set[value] = struct{}{}
		}
	}
	result := make([]string, 0, len(set))
	for value := range set {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func sanitizePortableMCPPaths(command string, args []string) (string, []string, []string) {
	bindings := make([]string, 0)
	sanitizedCommand, replaced := sanitizePortableMCPPathValue(command, "${VOLA_MCP_COMMAND}")
	if replaced {
		bindings = append(bindings, "command:${VOLA_MCP_COMMAND}")
	}
	sanitizedArgs := make([]string, len(args))
	for index, arg := range args {
		position := strconv.Itoa(index + 1)
		placeholder := "${VOLA_MCP_ARG_" + position + "}"
		sanitizedArgs[index], replaced = sanitizePortableMCPPathValue(arg, placeholder)
		if replaced {
			bindings = append(bindings, "arg:"+position+":"+placeholder)
		}
	}
	return strings.TrimSpace(sanitizedCommand), sanitizedArgs, bindings
}

func sanitizePortableMCPPathValue(value, placeholder string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if isDeviceLocalPath(trimmed) {
		return placeholder, true
	}
	if name, candidate, found := strings.Cut(trimmed, "="); found && isDeviceLocalPath(strings.TrimSpace(candidate)) {
		return name + "=" + placeholder, true
	}
	if embeddedDeviceLocalPathPattern.MatchString(trimmed) {
		return placeholder, true
	}
	return trimmed, false
}

func isDeviceLocalPath(value string) bool {
	if strings.HasPrefix(value, "~/") || strings.HasPrefix(value, "/") || strings.HasPrefix(value, `\\`) {
		return true
	}
	return len(value) >= 3 && ((value[0] >= 'A' && value[0] <= 'Z') || (value[0] >= 'a' && value[0] <= 'z')) && value[1] == ':' && (value[2] == '\\' || value[2] == '/')
}

func nowRFC3339() string {
	return timeNow().UTC().Format(time.RFC3339)
}

var timeNow = time.Now

var embeddedDeviceLocalPathPattern = regexp.MustCompile("(?i)(^|[\\s='\\\"])(?:file://|~/|/|[a-z]:[\\\\/]|\\\\\\\\)")

var (
	localMCPServerIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	localMCPEnvKeyPattern   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

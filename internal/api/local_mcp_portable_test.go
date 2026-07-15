package api

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/services"
	sqlitestorage "github.com/agi-bar/vola/internal/storage/sqlite"
	"github.com/agi-bar/vola/internal/vault"
	"github.com/google/uuid"
)

func TestBuildPortableMCPDefinitionRemovesSecretValues(t *testing.T) {
	definition := buildPortableMCPDefinition(localMCPRuntimeConfig{
		Version: "1.0.0",
		Servers: []localMCPRuntimeServer{
			{
				ID:      "project-search",
				Name:    "Project Search",
				Enabled: true,
				Command: "/Users/example/bin/project-search",
				Args:    []string{"--config=/Users/example/.config/project-search.json", `C:\\Users\\example\\project.json`, "--mode", "stdio"},
				Env: map[string]string{
					"API_TOKEN": "secret-value-that-must-not-sync",
				},
			},
			{
				ID:      "embedded-paths",
				Name:    "Embedded Paths",
				Enabled: true,
				Command: "sh -c '/Users/example/bin/server'",
				Args: []string{
					"--root /Users/example/project",
					`{"config":"C:\\Users\\example\\mcp.json"}`,
					"file:///Users/example/data",
				},
			},
		},
	})

	data, err := json.Marshal(definition)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if strings.Contains(content, "secret-value-that-must-not-sync") {
		t.Fatalf("portable MCP definition leaked a secret value: %s", content)
	}
	if strings.Contains(content, "/Users/example") || strings.Contains(content, `C:\\Users\\example`) {
		t.Fatalf("portable MCP definition leaked a device-local path: %s", content)
	}
	if !strings.Contains(content, `${API_TOKEN}`) {
		t.Fatalf("portable MCP definition should retain an environment variable placeholder: %s", content)
	}
	if len(definition.Servers) != 2 || len(definition.Servers[0].RequiredBindings) != 3 {
		t.Fatalf("expected command and two argument bindings, got %#v", definition.Servers)
	}
	if definition.Servers[0].Command != "${VOLA_MCP_COMMAND}" || definition.Servers[0].Args[0] != "--config=${VOLA_MCP_ARG_1}" || definition.Servers[0].Args[2] != "--mode" {
		t.Fatalf("portable MCP definition should replace only device paths: %#v", definition.Servers[0])
	}
	if definition.Servers[0].ReadyOnDevice {
		t.Fatal("portable MCP definition must require per-device confirmation")
	}
	if definition.Servers[1].Command != "${VOLA_MCP_COMMAND}" || len(definition.Servers[1].RequiredBindings) != 4 {
		t.Fatalf("embedded device paths were not replaced: %#v", definition.Servers[1])
	}
	for index, arg := range definition.Servers[1].Args {
		if arg != "${VOLA_MCP_ARG_"+strconv.Itoa(index+1)+"}" {
			t.Fatalf("embedded path argument %d was not replaced: %#v", index, definition.Servers[1].Args)
		}
	}
}

func TestSyncPortableMCPDefinitionsSkipsMissingRuntimeAndPortableFiles(t *testing.T) {
	ctx := context.Background()
	server, userID, closeStore := newPortableMCPTestServer(t, ctx)
	defer closeStore()

	if err := server.syncPortableMCPDefinitions(ctx, userID); err != nil {
		t.Fatalf("syncPortableMCPDefinitions: %v", err)
	}
	if _, err := server.FileTreeService.Read(ctx, userID, portableMCPDefinitionPath, models.TrustLevelFull); !errors.Is(err, services.ErrEntryNotFound) {
		t.Fatalf("portable definition should remain absent, got error %v", err)
	}
}

func TestSyncPortableMCPDefinitionsClearsExistingPortableFileWhenRuntimeIsRemoved(t *testing.T) {
	ctx := context.Background()
	server, userID, closeStore := newPortableMCPTestServer(t, ctx)
	defer closeStore()

	if _, err := server.FileTreeService.WriteEntry(ctx, userID, portableMCPDefinitionPath, `{"version":"vola.mcp-portable/v1","servers":[{"id":"old"}]}`, "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("WriteEntry: %v", err)
	}
	if err := server.syncPortableMCPDefinitions(ctx, userID); err != nil {
		t.Fatalf("syncPortableMCPDefinitions: %v", err)
	}
	entry, err := server.FileTreeService.Read(ctx, userID, portableMCPDefinitionPath, models.TrustLevelFull)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !strings.Contains(entry.Content, `"servers": []`) {
		t.Fatalf("existing portable definition was not cleared: %s", entry.Content)
	}
}

func TestPrepareLocalMCPDeviceConfigForSyncMigratesAndExcludesLegacySecrets(t *testing.T) {
	ctx := context.Background()
	server, userID, closeStore := newPortableMCPTestServer(t, ctx)
	defer closeStore()
	secret := "legacy-secret-before-cloud-sync"
	legacyConfig := `{
		"version":"1.0.0",
		"servers":[{"id":"legacy","name":"Legacy","enabled":true,"command":"npx","args":[],"env":{"API_TOKEN":"` + secret + `"}}]
	}`
	if _, err := server.FileTreeService.WriteEntry(ctx, userID, localMCPRuntimeConfigPath, legacyConfig, "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("WriteEntry legacy config: %v", err)
	}

	if err := server.prepareLocalMCPDeviceConfigForSync(ctx, userID); err != nil {
		t.Fatalf("prepareLocalMCPDeviceConfigForSync: %v", err)
	}
	entry, err := server.FileTreeService.Read(ctx, userID, localMCPRuntimeConfigPath, models.TrustLevelFull)
	if err != nil {
		t.Fatalf("Read migrated config: %v", err)
	}
	if strings.Contains(entry.Content, secret) || !strings.Contains(entry.Content, `"env_refs"`) {
		t.Fatalf("legacy secret was not replaced by a vault reference: %s", entry.Content)
	}
	if metadataScope(entry.Metadata) != "local_only" || entry.Metadata["exclude_from_git"] != true {
		t.Fatalf("MCP device config is not excluded from sync: %+v", entry.Metadata)
	}
	storedSecret, err := server.VaultService.Read(ctx, userID, localMCPSecretScope("legacy", "API_TOKEN"), models.TrustLevelFull)
	if err != nil || storedSecret != secret {
		t.Fatalf("read migrated MCP credential: value=%q err=%v", storedSecret, err)
	}
}

func TestEncryptLocalMCPRuntimeConfigDoesNotUseOrDeleteArbitraryVaultScope(t *testing.T) {
	ctx := context.Background()
	server, userID, closeStore := newPortableMCPTestServer(t, ctx)
	defer closeStore()
	if err := server.VaultService.Write(ctx, userID, "unrelated-secret", "must-remain-private", "Unrelated", models.TrustLevelFull); err != nil {
		t.Fatalf("Write unrelated vault entry: %v", err)
	}
	config := localMCPRuntimeConfig{Version: "1.0.0", Servers: []localMCPRuntimeServer{{
		ID:      "unsafe-ref",
		Name:    "Unsafe Ref",
		Enabled: true,
		Command: "npx",
		EnvKeys: []string{"API_TOKEN"},
		EnvRefs: map[string]string{"API_TOKEN": "unrelated-secret"},
	}}}
	stored, obsolete, err := server.encryptLocalMCPRuntimeConfig(ctx, userID, config, config)
	if err != nil {
		t.Fatalf("encryptLocalMCPRuntimeConfig: %v", err)
	}
	if len(stored.Servers) != 1 || stored.Servers[0].Enabled || len(stored.Servers[0].EnvRefs) != 0 || len(obsolete) != 0 {
		t.Fatalf("arbitrary vault scope must not be accepted or scheduled for deletion: stored=%+v obsolete=%v", stored, obsolete)
	}
	value, err := server.VaultService.Read(ctx, userID, "unrelated-secret", models.TrustLevelFull)
	if err != nil || value != "must-remain-private" {
		t.Fatalf("unrelated vault entry was changed: value=%q err=%v", value, err)
	}
}

func TestLocalMCPRuntimeConfigForUIDoesNotAcceptArbitraryVaultScope(t *testing.T) {
	ctx := context.Background()
	server, userID, closeStore := newPortableMCPTestServer(t, ctx)
	defer closeStore()
	if err := server.VaultService.Write(ctx, userID, "unrelated-secret", "must-remain-private", "Unrelated", models.TrustLevelFull); err != nil {
		t.Fatalf("Write unrelated vault entry: %v", err)
	}
	config, err := server.localMCPRuntimeConfigForUI(ctx, userID, localMCPRuntimeConfig{
		Version: "1.0.0",
		Servers: []localMCPRuntimeServer{{
			ID:      "unsafe-ref",
			Name:    "Unsafe Ref",
			Enabled: true,
			Command: "npx",
			EnvKeys: []string{"API_TOKEN"},
			EnvRefs: map[string]string{"API_TOKEN": "unrelated-secret"},
		}},
	})
	if err != nil {
		t.Fatalf("localMCPRuntimeConfigForUI: %v", err)
	}
	if len(config.Servers) != 1 || config.Servers[0].ReadyOnDevice || len(config.Servers[0].CredentialKeys) != 0 || len(config.Servers[0].EnvRefs) != 0 {
		t.Fatalf("arbitrary vault scope must not appear ready in the UI: %+v", config.Servers)
	}
}

func newPortableMCPTestServer(t *testing.T, ctx context.Context) (*Server, uuid.UUID, func()) {
	t.Helper()
	store, err := sqlitestorage.Open(filepath.Join(t.TempDir(), "local.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		_ = store.Close()
		t.Fatalf("EnsureOwner: %v", err)
	}
	deviceVault, err := vault.NewVault(strings.Repeat("0", 64))
	if err != nil {
		_ = store.Close()
		t.Fatalf("NewVault: %v", err)
	}
	server := &Server{
		FileTreeService: services.NewFileTreeServiceWithRepo(sqlitestorage.NewFileTreeRepo(store)),
		VaultService:    services.NewVaultServiceWithRepo(sqlitestorage.NewVaultRepo(store), deviceVault),
	}
	return server, user.ID, func() { _ = store.Close() }
}

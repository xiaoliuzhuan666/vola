package mcp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/services"
	sqlitestorage "github.com/agi-bar/vola/internal/storage/sqlite"
	"github.com/agi-bar/vola/internal/vault"
	"github.com/google/uuid"
)

func TestMCPGateway_MergeTools(t *testing.T) {
	gateway := NewGateway(nil, uuid.New())
	gateway.running = true

	// 模拟拉起一个 ManagedServer，并填充 Tools
	serverID := "filesystem"
	gateway.servers[serverID] = &ManagedServer{
		Config: ConfigMCPServer{
			ID:      serverID,
			Name:    "Filesystem Server",
			Enabled: true,
		},
		active: true,
		tools: []MCPTool{
			{
				Name:        "read_file",
				Description: "Read a file from disk",
			},
		},
	}

	nativeTools := []MCPTool{
		{
			Name:        "read_profile",
			Description: "Read profile memory",
		},
	}

	merged := gateway.MergeTools(nativeTools)

	// 期望 merged 包含 2 个 Tools：read_profile 和 filesystem__read_file
	if len(merged) != 2 {
		t.Fatalf("expected 2 tools, got %d", len(merged))
	}

	foundNative := false
	foundExternal := false
	for _, tool := range merged {
		if tool.Name == "read_profile" {
			foundNative = true
		} else if tool.Name == "filesystem__read_file" {
			foundExternal = true
		}
	}

	if !foundNative {
		t.Error("native tool 'read_profile' not found in merged list")
	}
	if !foundExternal {
		t.Error("prefixed external tool 'filesystem__read_file' not found in merged list")
	}
}

func TestMCPGateway_IsExternalTool(t *testing.T) {
	gateway := NewGateway(nil, uuid.New())
	gateway.running = true

	serverID := "filesystem"
	gateway.servers[serverID] = &ManagedServer{
		Config: ConfigMCPServer{
			ID:      serverID,
			Enabled: true,
		},
		active: true,
	}

	// 测试正确的外部 Tool 格式
	sID, origName, ok := gateway.IsExternalTool("filesystem__read_file")
	if !ok {
		t.Fatal("expected IsExternalTool to return true")
	}
	if sID != "filesystem" {
		t.Errorf("expected serverID=filesystem, got %s", sID)
	}
	if origName != "read_file" {
		t.Errorf("expected originalToolName=read_file, got %s", origName)
	}

	// 测试不匹配的 Tool 格式
	_, _, ok = gateway.IsExternalTool("read_profile")
	if ok {
		t.Fatal("expected IsExternalTool to return false for native tool")
	}

	// 测试禁用的外部服务 Tool 格式
	gateway.servers[serverID].active = false
	_, _, ok = gateway.IsExternalTool("filesystem__read_file")
	if ok {
		t.Fatal("expected IsExternalTool to return false for inactive server")
	}
}

func TestMCPGatewayLoadConfigHydratesDeviceVaultReferences(t *testing.T) {
	ctx := context.Background()
	store, err := sqlitestorage.Open(filepath.Join(t.TempDir(), "local.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()
	owner, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	deviceVault, err := vault.NewVault(strings.Repeat("0", 64))
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	fileTreeService := services.NewFileTreeServiceWithRepo(sqlitestorage.NewFileTreeRepo(store))
	vaultService := services.NewVaultServiceWithRepo(sqlitestorage.NewVaultRepo(store), deviceVault)
	scope := mcpCredentialScope("ready", "API_TOKEN")
	if err := vaultService.Write(ctx, owner.ID, scope, "device-secret", "MCP device credential", models.TrustLevelFull); err != nil {
		t.Fatalf("Write vault credential: %v", err)
	}
	config := `{
		"version":"1.0.0",
		"servers":[
			{"id":"ready","enabled":true,"command":"npx","env_keys":["API_TOKEN"],"env_refs":{"API_TOKEN":"` + scope + `"}},
			{"id":"missing","enabled":true,"command":"npx","env_keys":["API_TOKEN"],"env_refs":{"API_TOKEN":"mcp-missing-token"}}
		]
	}`
	if _, err := fileTreeService.WriteEntry(ctx, owner.ID, "/settings/mcp-servers.json", config, "application/json", models.FileTreeWriteOptions{MinTrustLevel: models.TrustLevelFull}); err != nil {
		t.Fatalf("WriteEntry: %v", err)
	}

	gateway := NewGateway(fileTreeService, owner.ID, vaultService)
	loaded, err := gateway.loadConfig(ctx)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if len(loaded.Servers) != 2 {
		t.Fatalf("loaded servers = %d, want 2", len(loaded.Servers))
	}
	if !loaded.Servers[0].Enabled || loaded.Servers[0].Env["API_TOKEN"] != "device-secret" || len(loaded.Servers[0].EnvRefs) != 0 {
		t.Fatalf("ready server was not hydrated safely: %+v", loaded.Servers[0])
	}
	if loaded.Servers[1].Enabled {
		t.Fatalf("server with missing device credential must be disabled: %+v", loaded.Servers[1])
	}
}

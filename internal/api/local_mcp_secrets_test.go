package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/agi-bar/vola/internal/models"
	sqlitestorage "github.com/agi-bar/vola/internal/storage/sqlite"
)

func TestLocalMCPServerCredentialsStayInDeviceVault(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	secret := "secret-value-that-must-stay-local"
	putBody := []byte(`{
		"version":"1.0.0",
		"servers":[{
			"id":"private-search",
			"name":"Private Search",
			"enabled":true,
			"command":"npx",
			"args":["-y","private-search"],
			"env":{"API_TOKEN":"` + secret + `"},
			"env_keys":["API_TOKEN"]
		}]
	}`)

	status, savedEnvelope := doJSON(t, http.MethodPut, ts.URL+"/api/local/mcp/servers", adminToken, putBody)
	if status != http.StatusOK || !savedEnvelope.OK {
		t.Fatalf("save MCP device config failed: status=%d body=%+v", status, savedEnvelope)
	}
	if bytes.Contains(savedEnvelope.Data, []byte(secret)) || !bytes.Contains(savedEnvelope.Data, []byte(`"credential_keys":["API_TOKEN"]`)) {
		t.Fatalf("save response leaked or omitted credential status: %s", savedEnvelope.Data)
	}

	status, storedEnvelope := doJSON(t, http.MethodGet, ts.URL+"/api/tree/settings/mcp-servers.json", adminToken, nil)
	if status != http.StatusOK || !storedEnvelope.OK {
		t.Fatalf("read stored MCP device config failed: status=%d body=%+v", status, storedEnvelope)
	}
	var storedEntry models.FileTreeEntry
	if err := json.Unmarshal(storedEnvelope.Data, &storedEntry); err != nil {
		t.Fatalf("decode stored MCP device config: %v", err)
	}
	if stringsContainAny(storedEntry.Content, secret, `"env":{"API_TOKEN"`) || !bytes.Contains([]byte(storedEntry.Content), []byte(`"env_refs"`)) {
		t.Fatalf("stored MCP config must contain only vault references: %s", storedEntry.Content)
	}

	status, portableEnvelope := doJSON(t, http.MethodGet, ts.URL+"/api/tree/projects/private-doc-library/.vola/mcp/servers.json", adminToken, nil)
	if status != http.StatusOK || !portableEnvelope.OK {
		t.Fatalf("read portable MCP definition failed: status=%d body=%+v", status, portableEnvelope)
	}
	var portableEntry models.FileTreeEntry
	if err := json.Unmarshal(portableEnvelope.Data, &portableEntry); err != nil {
		t.Fatalf("decode portable MCP definition: %v", err)
	}
	if bytes.Contains([]byte(portableEntry.Content), []byte(secret)) || !bytes.Contains([]byte(portableEntry.Content), []byte(`${API_TOKEN}`)) {
		t.Fatalf("portable MCP definition leaked or omitted credential placeholder: %s", portableEntry.Content)
	}

	status, readEnvelope := doJSON(t, http.MethodGet, ts.URL+"/api/local/mcp/servers", adminToken, nil)
	if status != http.StatusOK || !readEnvelope.OK || bytes.Contains(readEnvelope.Data, []byte(secret)) {
		t.Fatalf("device MCP API leaked credential: status=%d body=%s", status, readEnvelope.Data)
	}

	retainBody := []byte(`{
		"version":"1.0.0",
		"servers":[{
			"id":"private-search",
			"name":"Private Search",
			"enabled":true,
			"command":"npx",
			"args":["-y","private-search"],
			"env":{"API_TOKEN":""},
			"env_keys":["API_TOKEN"]
		}]
	}`)
	status, retainedEnvelope := doJSON(t, http.MethodPut, ts.URL+"/api/local/mcp/servers", adminToken, retainBody)
	if status != http.StatusOK || !retainedEnvelope.OK || !bytes.Contains(retainedEnvelope.Data, []byte(`"ready_on_device":true`)) {
		t.Fatalf("blank value should retain stored credential: status=%d body=%s", status, retainedEnvelope.Data)
	}
	assertVaultEntryCount(t, store, 1)

	removeBody := []byte(`{
		"version":"1.0.0",
		"servers":[{
			"id":"private-search",
			"name":"Private Search",
			"enabled":true,
			"command":"npx",
			"args":["-y","private-search"],
			"env":{},
			"env_keys":[]
		}]
	}`)
	status, removedEnvelope := doJSON(t, http.MethodPut, ts.URL+"/api/local/mcp/servers", adminToken, removeBody)
	if status != http.StatusOK || !removedEnvelope.OK {
		t.Fatalf("remove MCP credential failed: status=%d body=%s", status, removedEnvelope.Data)
	}
	assertVaultEntryCount(t, store, 0)
}

func TestLocalMCPPortableGetReturnsEmptyConfigWhenDefinitionMissing(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	status, envelope := doJSON(t, http.MethodGet, ts.URL+"/api/local/mcp/portable", adminToken, nil)
	if status != http.StatusOK || !envelope.OK {
		t.Fatalf("empty portable MCP config failed: status=%d body=%+v", status, envelope)
	}
	if !bytes.Contains(envelope.Data, []byte(`"version":"vola.mcp-portable/v1"`)) || !bytes.Contains(envelope.Data, []byte(`"servers":[]`)) {
		t.Fatalf("unexpected empty portable MCP config: %s", envelope.Data)
	}
}

func TestLocalMCPServersGetMigratesLegacyPlaintextCredentials(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	legacySecret := "legacy-secret-that-must-be-migrated"
	legacyBody := []byte(`{
		"content":"{\n  \"version\": \"1.0.0\",\n  \"servers\": [{\n    \"id\": \"legacy\",\n    \"name\": \"Legacy\",\n    \"enabled\": true,\n    \"command\": \"npx\",\n    \"args\": [],\n    \"env\": {\"API_TOKEN\": \"` + legacySecret + `\"}\n  }]\n}",
		"mime_type":"application/json"
	}`)
	status, writtenEnvelope := doJSON(t, http.MethodPut, ts.URL+"/api/tree/settings/mcp-servers.json", adminToken, legacyBody)
	if status != http.StatusOK || !writtenEnvelope.OK {
		t.Fatalf("write legacy MCP config failed: status=%d body=%+v", status, writtenEnvelope)
	}

	status, migratedEnvelope := doJSON(t, http.MethodGet, ts.URL+"/api/local/mcp/servers", adminToken, nil)
	if status != http.StatusOK || !migratedEnvelope.OK || bytes.Contains(migratedEnvelope.Data, []byte(legacySecret)) {
		t.Fatalf("legacy MCP migration failed or leaked secret: status=%d body=%s", status, migratedEnvelope.Data)
	}
	if !bytes.Contains(migratedEnvelope.Data, []byte(`"credential_keys":["API_TOKEN"]`)) {
		t.Fatalf("migrated MCP credential status missing: %s", migratedEnvelope.Data)
	}

	status, storedEnvelope := doJSON(t, http.MethodGet, ts.URL+"/api/tree/settings/mcp-servers.json", adminToken, nil)
	if status != http.StatusOK || !storedEnvelope.OK {
		t.Fatalf("read migrated MCP config failed: status=%d body=%+v", status, storedEnvelope)
	}
	var storedEntry models.FileTreeEntry
	if err := json.Unmarshal(storedEnvelope.Data, &storedEntry); err != nil {
		t.Fatalf("decode migrated MCP config: %v", err)
	}
	if stringsContainAny(storedEntry.Content, legacySecret, `"env":{"API_TOKEN"`) || !bytes.Contains([]byte(storedEntry.Content), []byte(`"env_refs"`)) {
		t.Fatalf("legacy plaintext remained in MCP config: %s", storedEntry.Content)
	}
}

func assertVaultEntryCount(t *testing.T, store *sqlitestorage.Store, expected int) {
	t.Helper()
	var count int
	if err := store.DB().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM vault_entries`).Scan(&count); err != nil {
		t.Fatalf("count vault entries: %v", err)
	}
	if count != expected {
		t.Fatalf("vault entry count = %d, want %d", count, expected)
	}
}

func stringsContainAny(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if bytes.Contains([]byte(value), []byte(candidate)) {
			return true
		}
	}
	return false
}

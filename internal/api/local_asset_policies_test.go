package api

import (
	"encoding/json"
	"testing"

	"github.com/agi-bar/vola/internal/models"
)

func TestApplyLocalAssetPoliciesToBundleExcludesLocalOnlyAssets(t *testing.T) {
	bundle := &models.Bundle{
		Profile: map[string]string{"preferences": "keep"},
		Memory:  []models.BundleMemoryItem{{Content: "keep memory"}},
		Skills: map[string]models.BundleSkill{
			"local-skill":  {Files: map[string]string{"SKILL.md": "local"}},
			"shared-skill": {Files: map[string]string{"SKILL.md": "shared"}},
		},
		Documents: map[string]models.BundleDocumentFile{
			localMCPRuntimeConfigPath:                 {Content: `{"env":{"API_TOKEN":"legacy-secret"}}`, Metadata: map[string]interface{}{"sync_scope": "local_only"}},
			localLibraryTrackedRootsJSONPath:          {Content: `{"roots":[{"path":"/Users/example/private"}]}`, Metadata: map[string]interface{}{"sync_scope": "local_only"}},
			"/projects/private-doc-library/local.md":  {Content: "local"},
			"/projects/private-doc-library/shared.md": {Content: "shared"},
			"/projects/private-doc-library/meta.md": {
				Content:  "metadata local",
				Metadata: map[string]interface{}{"sync_scope": "local_only"},
			},
		},
	}
	policies := map[string]string{
		"skill:/skills/local-skill":                        "local_only",
		"document:/projects/private-doc-library/local.md":  "local_only",
		"skill:/skills/shared-skill":                       "personal_devices",
		"document:/projects/private-doc-library/shared.md": "personal_devices",
	}
	addLocalOnlyDeletionsToBundle(bundle, policies)
	applyLocalAssetPoliciesToBundle(bundle, policies)
	if _, exists := bundle.Skills["local-skill"]; exists {
		t.Fatal("local-only Skill must not be included in the cloud bundle")
	}
	if _, exists := bundle.Skills["shared-skill"]; !exists {
		t.Fatal("personal-device Skill should remain in the cloud bundle")
	}
	for _, path := range []string{"/projects/private-doc-library/local.md", "/projects/private-doc-library/meta.md"} {
		if _, exists := bundle.Documents[path]; exists {
			t.Fatalf("local-only document %s must not be included in the cloud bundle", path)
		}
	}
	if _, exists := bundle.Documents[localMCPRuntimeConfigPath]; exists {
		t.Fatal("MCP device runtime config must never be included in the cloud bundle")
	}
	if _, exists := bundle.Documents[localLibraryTrackedRootsJSONPath]; exists {
		t.Fatal("device-local directory authorization must never be included in the cloud bundle")
	}
	if bundle.Stats.TotalSkills != 1 || bundle.Stats.DocumentFiles != 1 || bundle.Stats.MemoryItems != 1 || bundle.Stats.ProfileItems != 1 {
		t.Fatalf("bundle stats were not recalculated after policy filtering: %+v", bundle.Stats)
	}
	if len(bundle.DeletedSkills) != 1 || bundle.DeletedSkills[0] != "local-skill" {
		t.Fatalf("local-only Skill deletion was not declared: %+v", bundle.DeletedSkills)
	}
	if len(bundle.DeletedDocuments) != 2 {
		t.Fatalf("local-only document deletions were not declared: %+v", bundle.DeletedDocuments)
	}
	for _, path := range bundle.DeletedDocuments {
		if path == localMCPRuntimeConfigPath || path == localLibraryTrackedRootsJSONPath {
			t.Fatalf("device-local control path must not become a cloud deletion command: %+v", bundle.DeletedDocuments)
		}
	}
}

func TestFilterPortableMCPServersExcludesLocalOnlyDefinitions(t *testing.T) {
	definition := portableMCPDefinition{Servers: []portableMCPServerDefinition{
		{ID: "local", Name: "Local"},
		{ID: "shared", Name: "Shared"},
	}}
	filtered := filterPortableMCPServers(definition, map[string]string{
		"mcp:local":  "local_only",
		"mcp:shared": "personal_devices",
	})
	if len(filtered.Servers) != 1 || filtered.Servers[0].ID != "shared" {
		t.Fatalf("unexpected portable MCP policy result: %+v", filtered.Servers)
	}
}

func TestApplyLocalAssetPoliciesToIncomingBundleBlocksCloudHistory(t *testing.T) {
	policyContent, err := json.Marshal(localAssetPolicyDocument{
		Version: "vola.asset-policies/v1",
		Policies: map[string]string{
			"document:/projects/private-doc-library/cloud-local.md": "local_only",
			"skill:/skills/cloud-local":                             "local_only",
			"mcp:cloud-local":                                       "local_only",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	portableContent, err := json.Marshal(portableMCPDefinition{
		Version: "vola.mcp-portable/v1",
		Servers: []portableMCPServerDefinition{
			{ID: "cloud-local", Name: "Cloud Local"},
			{ID: "shared", Name: "Shared"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	bundle := &models.Bundle{
		Skills: map[string]models.BundleSkill{
			"cloud-local": {Files: map[string]string{"SKILL.md": "local"}},
			"shared":      {Files: map[string]string{"SKILL.md": "shared"}},
		},
		Documents: map[string]models.BundleDocumentFile{
			localMCPRuntimeConfigPath:                       {Content: `{"env":{"API_TOKEN":"historical-secret"}}`},
			localLibraryTrackedRootsJSONPath:                {Content: `{"roots":[{"path":"/Users/example/private"}]}`},
			localAssetPolicyPath:                            {Content: string(policyContent)},
			portableMCPDefinitionPath:                       {Content: string(portableContent)},
			"/projects/private-doc-library/cloud-local.md":  {Content: "old cloud copy"},
			"/projects/private-doc-library/device-local.md": {Content: "another old cloud copy"},
			"/projects/private-doc-library/shared.md":       {Content: "shared"},
		},
	}
	incoming, found, err := localAssetPoliciesFromBundle(bundle)
	if err != nil || !found {
		t.Fatalf("localAssetPoliciesFromBundle: found=%v err=%v", found, err)
	}
	effective := mergeLocalAssetPolicies(map[string]string{
		"document:/projects/private-doc-library/device-local.md": "local_only",
	}, incoming)
	summary, err := applyLocalAssetPoliciesToIncomingBundle(bundle, effective, true)
	if err != nil {
		t.Fatalf("applyLocalAssetPoliciesToIncomingBundle: %v", err)
	}
	if summary.Total != 6 || summary.Documents != 4 || summary.Skills != 1 || summary.MCP != 1 {
		t.Fatalf("unexpected local-only filter summary: %+v", summary)
	}
	if _, ok := bundle.Skills["cloud-local"]; ok {
		t.Fatal("cloud history must not restore a local-only Skill")
	}
	for _, path := range []string{
		localMCPRuntimeConfigPath,
		localLibraryTrackedRootsJSONPath,
		"/projects/private-doc-library/cloud-local.md",
		"/projects/private-doc-library/device-local.md",
	} {
		if _, ok := bundle.Documents[path]; ok {
			t.Fatalf("cloud history must not restore local-only document %s", path)
		}
	}
	var portable portableMCPDefinition
	if err := json.Unmarshal([]byte(bundle.Documents[portableMCPDefinitionPath].Content), &portable); err != nil {
		t.Fatal(err)
	}
	if len(portable.Servers) != 1 || portable.Servers[0].ID != "shared" {
		t.Fatalf("local-only MCP returned from cloud: %+v", portable.Servers)
	}
	mergedPolicies, _, err := localAssetPoliciesFromBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if mergedPolicies["document:/projects/private-doc-library/device-local.md"] != "local_only" {
		t.Fatalf("local device policy was not preserved: %+v", mergedPolicies)
	}
}

func TestApplyLocalAssetPoliciesToIncomingBundleRejectsCloudDeletionCommands(t *testing.T) {
	bundle := &models.Bundle{
		DeletedSkills:    []string{"private-local"},
		DeletedDocuments: []string{"/projects/private-doc-library/private-local.md"},
	}
	if _, err := applyLocalAssetPoliciesToIncomingBundle(bundle, map[string]string{}, false); err == nil {
		t.Fatal("cloud deletion commands must never be applied to a desktop pull")
	}
}

func TestLocalCloudBundleFingerprintIgnoresExportTime(t *testing.T) {
	bundle := &models.Bundle{
		Version:   models.BundleVersionV1,
		CreatedAt: "2026-07-11T08:00:00Z",
		Documents: map[string]models.BundleDocumentFile{
			"/projects/private-doc-library/example.md": {Content: "same content"},
		},
	}
	first, err := localCloudBundleFingerprint(bundle)
	if err != nil {
		t.Fatal(err)
	}
	bundle.CreatedAt = "2026-07-11T08:01:00Z"
	second, err := localCloudBundleFingerprint(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("export time changed recovery fingerprint: %s != %s", first, second)
	}
	bundle.Documents["/projects/private-doc-library/example.md"] = models.BundleDocumentFile{Content: "changed content"}
	changed, err := localCloudBundleFingerprint(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if changed == second {
		t.Fatal("content change did not change recovery fingerprint")
	}
}

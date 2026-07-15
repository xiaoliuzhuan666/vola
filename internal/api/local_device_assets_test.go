package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/agi-bar/vola/internal/models"
)

func TestBuildLocalDeviceAssetManifestContainsOnlyPortableReceipts(t *testing.T) {
	portable, err := json.Marshal(portableMCPDefinition{
		Version: "vola.mcp-portable/v1",
		Servers: []portableMCPServerDefinition{{
			ID:               "project-search",
			Name:             "Project Search",
			Command:          "${VOLA_MCP_COMMAND}",
			Env:              map[string]string{"API_TOKEN": "${API_TOKEN}"},
			RequiredBindings: []string{"command:${VOLA_MCP_COMMAND}"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	bundle := &models.Bundle{
		Skills: map[string]models.BundleSkill{
			"release": {Files: map[string]string{"SKILL.md": "# Release\n"}},
		},
		Documents: map[string]models.BundleDocumentFile{
			"/projects/private-doc-library/sources/project/guide.md": {
				Content:  "# Guide\n",
				Metadata: map[string]interface{}{"checksum": "sha256:document"},
			},
			portableMCPDefinitionPath:                  {Content: string(portable)},
			localDeviceAssetManifestPath("old-device"): {Content: `{"ignored":true}`},
		},
	}
	manifest, err := buildLocalDeviceAssetManifest(bundle, localDeviceRecord{ID: "device-1", Name: "Work Mac"})
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Assets) != 3 {
		t.Fatalf("manifest assets = %+v", manifest.Assets)
	}
	content, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	serialized := string(content)
	for _, forbidden := range []string{"/Users/", "API_TOKEN_VALUE", "old-device"} {
		if strings.Contains(serialized, forbidden) {
			t.Fatalf("device manifest leaked %q: %s", forbidden, serialized)
		}
	}
	for _, expected := range []string{
		"document:/projects/private-doc-library/sources/project/guide.md",
		"skill:/skills/release",
		"mcp:project-search",
	} {
		if !strings.Contains(serialized, expected) {
			t.Fatalf("device manifest missing %q: %s", expected, serialized)
		}
	}
	if err := addLocalDeviceAssetManifestToBundle(bundle, manifest); err != nil {
		t.Fatal(err)
	}
	if _, ok := bundle.Documents[localDeviceAssetManifestPath("device-1")]; !ok {
		t.Fatalf("bundle is missing current device manifest: %+v", bundle.Documents)
	}
}

func TestLocalDeviceSkillChecksumIsStableAcrossMapOrder(t *testing.T) {
	first := models.BundleSkill{Files: map[string]string{"b.md": "b", "a.md": "a"}}
	second := models.BundleSkill{Files: map[string]string{"a.md": "a", "b.md": "b"}}
	if localDeviceSkillChecksum(first) != localDeviceSkillChecksum(second) {
		t.Fatal("Skill checksum depends on map iteration order")
	}
}

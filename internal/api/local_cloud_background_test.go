package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/agi-bar/vola/internal/models"
)

func TestLocalCloudBackgroundPreviewSummaryIgnoresControlDocuments(t *testing.T) {
	preview := &models.BundlePreviewResult{
		Profile: []models.BundlePreviewEntry{
			{Path: "/profile/preferences.md", Action: "create"},
		},
		Skills: map[string]models.BundleSkillPreview{
			"example": {
				Files: []models.BundlePreviewEntry{{Path: "/skills/example/SKILL.md", Action: "delete"}},
			},
		},
		Documents: []models.BundlePreviewEntry{
			{Path: "/projects/private-doc-library/.vola/devices/current.json", Action: "update"},
			{Path: "/projects/private-doc-library/.vola/device-assets/current.json", Action: "create"},
			{Path: "/projects/private-doc-library/readme.md", Action: "skip"},
		},
	}

	summary := localCloudBackgroundPreviewSummary(preview)
	if summary.Create != 1 || summary.Delete != 1 || summary.Skip != 1 || summary.Update != 0 || summary.Conflict != 0 {
		t.Fatalf("unexpected background preview summary: %+v", summary)
	}
}

func TestLocalCloudBackgroundRetryDelay(t *testing.T) {
	if got := localCloudBackgroundRetryDelay(5, 1); got != 5*time.Minute {
		t.Fatalf("first retry delay = %s, want 5m", got)
	}
	if got := localCloudBackgroundRetryDelay(5, 4); got != 40*time.Minute {
		t.Fatalf("fourth retry delay = %s, want 40m", got)
	}
	if got := localCloudBackgroundRetryDelay(60, 10); got != 6*time.Hour {
		t.Fatalf("capped retry delay = %s, want 6h", got)
	}
}

func TestIsLocalCloudRevisionConflict(t *testing.T) {
	if !isLocalCloudRevisionConflict(fmt.Errorf("official cloud returned 409: cloud bundle changed")) {
		t.Fatal("expected HTTP 409 to be treated as a revision conflict")
	}
	if isLocalCloudRevisionConflict(fmt.Errorf("official cloud returned 502: unavailable")) {
		t.Fatal("unexpected revision conflict for HTTP 502")
	}
}

func TestDecodeLocalCloudErrorHidesHTMLResponse(t *testing.T) {
	err := decodeLocalCloudError(502, []byte("<html><body><h1>502 Bad Gateway</h1></body></html>"))
	if got := err.Error(); got != "official cloud returned 502: Bad Gateway" {
		t.Fatalf("unexpected cloud error: %q", got)
	}
	if strings.Contains(err.Error(), "<html") {
		t.Fatalf("cloud error exposed HTML response: %q", err)
	}
}

func TestLocalCloudSyncDirectionUsesSharedBaseline(t *testing.T) {
	for _, test := range []struct {
		name     string
		local    string
		cloud    string
		baseline string
		want     string
	}{
		{name: "same", local: "a", cloud: "a", baseline: "old", want: "current"},
		{name: "first difference", local: "a", cloud: "b", want: "unclassified"},
		{name: "cloud only", local: "base", cloud: "cloud", baseline: "base", want: "cloud_changed"},
		{name: "local only", local: "local", cloud: "base", baseline: "base", want: "local_changed"},
		{name: "both", local: "local", cloud: "cloud", baseline: "base", want: "both_changed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := localCloudSyncDirection(test.local, test.cloud, test.baseline); got != test.want {
				t.Fatalf("direction = %q, want %q", got, test.want)
			}
		})
	}
}

func TestLocalCloudSyncContentFingerprintIgnoresVolatileControlData(t *testing.T) {
	portable := portableMCPDefinition{Version: "vola.mcp-portable/v1", GeneratedAt: "2026-07-11T08:00:00Z", SecretPolicy: "device_local"}
	portableContent, err := json.Marshal(portable)
	if err != nil {
		t.Fatal(err)
	}
	bundle := &models.Bundle{
		Version: models.BundleVersionV1,
		Mode:    "merge",
		Documents: map[string]models.BundleDocumentFile{
			"/projects/private-doc-library/readme.md":     {Content: "same"},
			localDeviceLedgerRoot + "/device.json":        {Content: "heartbeat one"},
			localDeviceAssetManifestRoot + "/device.json": {Content: "manifest one"},
			portableMCPDefinitionPath:                     {Content: string(portableContent)},
		},
		DeletedDocuments: []string{"/projects/private-doc-library/old.md"},
	}
	first, err := localCloudSyncContentFingerprint(bundle)
	if err != nil {
		t.Fatal(err)
	}
	bundle.Mode = ""
	portable.GeneratedAt = "2026-07-11T09:00:00Z"
	portableContent, _ = json.Marshal(portable)
	bundle.Documents[localDeviceLedgerRoot+"/device.json"] = models.BundleDocumentFile{Content: "heartbeat two"}
	bundle.Documents[localDeviceAssetManifestRoot+"/device.json"] = models.BundleDocumentFile{Content: "manifest two"}
	bundle.Documents[portableMCPDefinitionPath] = models.BundleDocumentFile{Content: string(portableContent)}
	bundle.DeletedDocuments = nil
	second, err := localCloudSyncContentFingerprint(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("volatile control data changed fingerprint: %s != %s", first, second)
	}
	bundle.Documents["/projects/private-doc-library/readme.md"] = models.BundleDocumentFile{Content: "changed"}
	changed, err := localCloudSyncContentFingerprint(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if changed == second {
		t.Fatal("user document change did not change fingerprint")
	}
}

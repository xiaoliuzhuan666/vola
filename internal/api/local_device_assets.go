package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/models"
	"github.com/google/uuid"
)

const localDeviceAssetManifestRoot = "/projects/private-doc-library/.vola/device-assets"

type localDeviceAssetManifest struct {
	Version     string                    `json:"version"`
	DeviceID    string                    `json:"device_id"`
	DeviceName  string                    `json:"device_name"`
	GeneratedAt string                    `json:"generated_at"`
	Assets      []localDeviceAssetReceipt `json:"assets"`
}

type localDeviceAssetReceipt struct {
	AssetID      string `json:"asset_id"`
	AssetType    string `json:"asset_type"`
	Checksum     string `json:"checksum"`
	Availability string `json:"availability"`
}

func buildLocalDeviceAssetManifest(bundle *models.Bundle, device localDeviceRecord) (localDeviceAssetManifest, error) {
	manifest := localDeviceAssetManifest{
		Version:     "vola.device-assets/v1",
		DeviceID:    device.ID,
		DeviceName:  device.Name,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Assets:      []localDeviceAssetReceipt{},
	}
	if bundle == nil {
		return manifest, nil
	}
	for documentPath, document := range bundle.Documents {
		if strings.Contains(documentPath, "/.vola/") {
			continue
		}
		checksum := strings.TrimSpace(stringMetadataValue(document.Metadata, "checksum"))
		if checksum == "" {
			checksum = localDeviceAssetSHA256([]byte(document.Content))
		}
		manifest.Assets = append(manifest.Assets, localDeviceAssetReceipt{
			AssetID:      "document:" + documentPath,
			AssetType:    "document",
			Checksum:     checksum,
			Availability: "portable_copy",
		})
	}
	for skillName, skill := range bundle.Skills {
		manifest.Assets = append(manifest.Assets, localDeviceAssetReceipt{
			AssetID:      "skill:/skills/" + strings.TrimSpace(skillName),
			AssetType:    "skill",
			Checksum:     localDeviceSkillChecksum(skill),
			Availability: "hub_bundle",
		})
	}
	if document, ok := bundle.Documents[portableMCPDefinitionPath]; ok {
		var definition portableMCPDefinition
		if err := json.Unmarshal([]byte(document.Content), &definition); err != nil {
			return manifest, err
		}
		for _, server := range definition.Servers {
			content, err := json.Marshal(server)
			if err != nil {
				return manifest, err
			}
			manifest.Assets = append(manifest.Assets, localDeviceAssetReceipt{
				AssetID:      "mcp:" + strings.TrimSpace(server.ID),
				AssetType:    "mcp",
				Checksum:     localDeviceAssetSHA256(content),
				Availability: "portable_definition",
			})
		}
	}
	sort.SliceStable(manifest.Assets, func(i, j int) bool {
		return manifest.Assets[i].AssetID < manifest.Assets[j].AssetID
	})
	return manifest, nil
}

func localDeviceSkillChecksum(skill models.BundleSkill) string {
	hash := sha256.New()
	textPaths := make([]string, 0, len(skill.Files))
	for filePath := range skill.Files {
		textPaths = append(textPaths, filePath)
	}
	sort.Strings(textPaths)
	for _, filePath := range textPaths {
		hash.Write([]byte("text\x00" + filePath + "\x00" + skill.Files[filePath] + "\x00"))
	}
	binaryPaths := make([]string, 0, len(skill.BinaryFiles))
	for filePath := range skill.BinaryFiles {
		binaryPaths = append(binaryPaths, filePath)
	}
	sort.Strings(binaryPaths)
	for _, filePath := range binaryPaths {
		blob := skill.BinaryFiles[filePath]
		value := strings.TrimSpace(blob.SHA256)
		if value == "" {
			value = blob.ContentBase64
		}
		hash.Write([]byte("binary\x00" + filePath + "\x00" + value + "\x00"))
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

func localDeviceAssetSHA256(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func addLocalDeviceAssetManifestToBundle(bundle *models.Bundle, manifest localDeviceAssetManifest) error {
	if bundle == nil {
		return nil
	}
	content, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if bundle.Documents == nil {
		bundle.Documents = map[string]models.BundleDocumentFile{}
	}
	bundle.Documents[localDeviceAssetManifestPath(manifest.DeviceID)] = models.BundleDocumentFile{
		Content:     string(append(content, '\n')),
		ContentType: "application/json",
		Kind:        "device_asset_manifest",
		Metadata:    localDeviceAssetManifestMetadata(),
	}
	bundle.Stats = calculateLocalCloudBundleStats(*bundle)
	return nil
}

func (s *Server) writeLocalDeviceAssetManifest(ctx context.Context, userID uuid.UUID, manifest localDeviceAssetManifest) error {
	content, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	_, err = s.FileTreeService.WriteEntry(ctx, userID, localDeviceAssetManifestPath(manifest.DeviceID), string(append(content, '\n')), "application/json", models.FileTreeWriteOptions{
		Kind:          "device_asset_manifest",
		Metadata:      localDeviceAssetManifestMetadata(),
		MinTrustLevel: models.TrustLevelWork,
	})
	return err
}

func localDeviceAssetManifestPath(deviceID string) string {
	return localDeviceAssetManifestRoot + "/" + strings.TrimSpace(deviceID) + ".json"
}

func localDeviceAssetManifestMetadata() map[string]interface{} {
	return map[string]interface{}{
		"source":           "vola-device-assets",
		"asset_type":       "device_asset_manifest",
		"source_of_truth":  "device",
		"sync_scope":       "personal_devices",
		"sync_channel":     "vola-cloud",
		"exclude_from_git": true,
		"portable_copy":    true,
	}
}

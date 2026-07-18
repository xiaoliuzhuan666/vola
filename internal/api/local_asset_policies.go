package api

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/services"
	"github.com/google/uuid"
)

const localAssetPolicyPath = "/projects/private-doc-library/.vola/asset-policies.json"

type localAssetPolicyDocument struct {
	Version  string            `json:"version"`
	Policies map[string]string `json:"policies"`
}

type localAssetPolicyFilterSummary struct {
	Total     int `json:"total"`
	Documents int `json:"documents"`
	Skills    int `json:"skills"`
	MCP       int `json:"mcp"`
}

func (s *Server) readLocalAssetPolicies(ctx context.Context, userID uuid.UUID) (map[string]string, error) {
	policies := map[string]string{}
	if s.FileTreeService == nil {
		return policies, nil
	}
	entry, err := s.FileTreeService.Read(ctx, userID, localAssetPolicyPath, models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, services.ErrEntryNotFound) {
			return policies, nil
		}
		return nil, err
	}
	return parseLocalAssetPolicyDocument(entry.Content)
}

func parseLocalAssetPolicyDocument(content string) (map[string]string, error) {
	var document localAssetPolicyDocument
	if err := json.Unmarshal([]byte(content), &document); err != nil {
		return nil, err
	}
	policies := map[string]string{}
	for assetID, scope := range document.Policies {
		assetID = strings.TrimSpace(assetID)
		scope = strings.TrimSpace(strings.ToLower(scope))
		if assetID == "" {
			continue
		}
		switch scope {
		case "local_only", "personal_devices", "team":
			policies[assetID] = scope
		}
	}
	return policies, nil
}

func localAssetPoliciesFromBundle(bundle *models.Bundle) (map[string]string, bool, error) {
	if bundle == nil {
		return map[string]string{}, false, nil
	}
	document, ok := bundle.Documents[localAssetPolicyPath]
	if !ok {
		return map[string]string{}, false, nil
	}
	policies, err := parseLocalAssetPolicyDocument(document.Content)
	return policies, true, err
}

func mergeLocalAssetPolicies(local, incoming map[string]string) map[string]string {
	merged := make(map[string]string, len(local)+len(incoming))
	for assetID, scope := range local {
		merged[assetID] = scope
	}
	for assetID, scope := range incoming {
		if merged[assetID] == "local_only" || scope == "local_only" {
			merged[assetID] = "local_only"
			continue
		}
		merged[assetID] = scope
	}
	return merged
}

func addLocalOnlyDeletionsToBundle(bundle *models.Bundle, policies map[string]string) {
	if bundle == nil {
		return
	}
	deletedSkills := map[string]struct{}{}
	deletedDocuments := map[string]struct{}{}
	for assetID, scope := range policies {
		if scope != "local_only" {
			continue
		}
		if skillName := strings.TrimPrefix(assetID, "skill:/skills/"); skillName != assetID {
			skillName = strings.TrimSpace(skillName)
			if skillName != "" && !strings.Contains(skillName, "/") {
				deletedSkills[skillName] = struct{}{}
			}
			continue
		}
		if documentPath := strings.TrimPrefix(assetID, "document:"); documentPath != assetID {
			documentPath = strings.TrimSpace(documentPath)
			if strings.HasPrefix(documentPath, "/projects/private-doc-library/") && !strings.Contains(documentPath, "/.vola/") {
				deletedDocuments[documentPath] = struct{}{}
			}
		}
	}
	for documentPath, document := range bundle.Documents {
		if metadataScope(document.Metadata) == "local_only" && strings.HasPrefix(documentPath, "/projects/private-doc-library/") && !strings.Contains(documentPath, "/.vola/") {
			deletedDocuments[documentPath] = struct{}{}
		}
	}
	bundle.DeletedSkills = sortedLocalAssetPolicyKeys(deletedSkills)
	bundle.DeletedDocuments = sortedLocalAssetPolicyKeys(deletedDocuments)
}

func sortedLocalAssetPolicyKeys(values map[string]struct{}) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func applyLocalAssetPoliciesToIncomingBundle(bundle *models.Bundle, policies map[string]string, rewritePolicyDocument bool) (localAssetPolicyFilterSummary, error) {
	summary := localAssetPolicyFilterSummary{}
	if bundle == nil {
		return summary, nil
	}
	if len(bundle.DeletedSkills) > 0 || len(bundle.DeletedDocuments) > 0 {
		return summary, errors.New("cloud export contains unexpected explicit deletion commands")
	}
	beforeSkills := len(bundle.Skills)
	beforeDocuments := len(bundle.Documents)
	applyLocalAssetPoliciesToBundle(bundle, policies)
	summary.Skills = beforeSkills - len(bundle.Skills)
	summary.Documents = beforeDocuments - len(bundle.Documents)
	if document, ok := bundle.Documents[portableMCPDefinitionPath]; ok {
		var definition portableMCPDefinition
		if err := json.Unmarshal([]byte(document.Content), &definition); err != nil {
			return summary, err
		}
		beforeServers := len(definition.Servers)
		definition = filterPortableMCPServers(definition, policies)
		summary.MCP = beforeServers - len(definition.Servers)
		content, err := json.MarshalIndent(definition, "", "  ")
		if err != nil {
			return summary, err
		}
		document.Content = string(append(content, '\n'))
		bundle.Documents[portableMCPDefinitionPath] = document
	}
	if rewritePolicyDocument {
		if document, ok := bundle.Documents[localAssetPolicyPath]; ok {
			content, err := json.MarshalIndent(localAssetPolicyDocument{
				Version:  "vola.asset-policies/v1",
				Policies: policies,
			}, "", "  ")
			if err != nil {
				return summary, err
			}
			document.Content = string(append(content, '\n'))
			bundle.Documents[localAssetPolicyPath] = document
		}
	}
	summary.Total = summary.Documents + summary.Skills + summary.MCP
	bundle.Stats = calculateLocalCloudBundleStats(*bundle)
	return summary, nil
}

func applyLocalAssetPoliciesToBundle(bundle *models.Bundle, policies map[string]string) {
	if bundle == nil {
		return
	}
	for skillName := range bundle.Skills {
		assetID := "skill:/skills/" + strings.TrimSpace(skillName)
		if policies[assetID] == "local_only" {
			delete(bundle.Skills, skillName)
		}
	}
	for documentPath, document := range bundle.Documents {
		if documentPath == localMCPRuntimeConfigPath || documentPath == localLibraryTrackedRootsJSONPath || documentPath == localLibraryTrackedRootsMarkdownPath {
			delete(bundle.Documents, documentPath)
			continue
		}
		assetID := "document:" + documentPath
		if policies[assetID] == "local_only" || metadataScope(document.Metadata) == "local_only" {
			delete(bundle.Documents, documentPath)
		}
	}
	bundle.Stats = calculateLocalCloudBundleStats(*bundle)
}

func metadataScope(metadata map[string]interface{}) string {
	if metadata == nil {
		return ""
	}
	value, _ := metadata["sync_scope"].(string)
	return strings.TrimSpace(strings.ToLower(value))
}

func calculateLocalCloudBundleStats(bundle models.Bundle) models.BundleStats {
	stats := models.BundleStats{
		TotalSkills:   len(bundle.Skills),
		ProfileItems:  len(bundle.Profile),
		MemoryItems:   len(bundle.Memory),
		DocumentFiles: len(bundle.Documents),
	}
	for _, content := range bundle.Profile {
		stats.TotalBytes += int64(len(content))
	}
	for _, item := range bundle.Memory {
		stats.TotalBytes += int64(len(item.Content))
	}
	for _, skill := range bundle.Skills {
		for _, content := range skill.Files {
			stats.TotalFiles++
			stats.TotalBytes += int64(len(content))
		}
		for _, blob := range skill.BinaryFiles {
			stats.TotalFiles++
			stats.BinaryFiles++
			stats.TotalBytes += blob.SizeBytes
		}
	}
	for _, document := range bundle.Documents {
		stats.TotalFiles++
		stats.TotalBytes += int64(len(document.Content))
	}
	return stats
}

func filterPortableMCPServers(definition portableMCPDefinition, policies map[string]string) portableMCPDefinition {
	filtered := make([]portableMCPServerDefinition, 0, len(definition.Servers))
	for _, server := range definition.Servers {
		if policies["mcp:"+server.ID] == "local_only" {
			continue
		}
		filtered = append(filtered, server)
	}
	definition.Servers = filtered
	return definition
}

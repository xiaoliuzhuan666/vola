package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/hubpath"
	"github.com/agi-bar/vola/internal/models"
	"github.com/google/uuid"
)

const (
	bundleModeMerge             = "merge"
	bundleModeMirror            = "mirror"
	bundlePrivateDocumentPrefix = "/projects/private-doc-library"
)

type validatedBundleBlob struct {
	data        []byte
	contentType string
}

type validatedBundleSkill struct {
	textFiles   map[string]string
	binaryFiles map[string]validatedBundleBlob
}

type validatedBundleMemoryItem struct {
	content   string
	title     string
	source    string
	createdAt time.Time
	expiresAt *time.Time
}

type validatedBundleDocumentFile struct {
	path        string
	content     string
	contentType string
	kind        string
	metadata    map[string]interface{}
}

type preparedBundlePreview struct {
	mode                 string
	profile              map[string]string
	memory               []validatedBundleMemoryItem
	skills               map[string]validatedBundleSkill
	skillNames           []string
	documents            map[string]validatedBundleDocumentFile
	documentPaths        []string
	deletedSkillNames    []string
	deletedDocumentPaths []string
}

func normalizeBundleMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", bundleModeMerge:
		return bundleModeMerge
	case bundleModeMirror:
		return bundleModeMirror
	default:
		return ""
	}
}

func (s *ImportService) ImportBundle(ctx context.Context, userID uuid.UUID, bundle models.Bundle) (*models.BundleImportResult, error) {
	if s.fileTree == nil {
		return nil, fmt.Errorf("import.ImportBundle: file tree service not configured")
	}
	if s.memory == nil {
		return nil, fmt.Errorf("import.ImportBundle: memory service not configured")
	}
	if bundle.Version != models.BundleVersionV1 {
		return nil, fmt.Errorf("import.ImportBundle: unsupported bundle version %q", bundle.Version)
	}

	mode := normalizeBundleMode(bundle.Mode)
	if mode == "" {
		return nil, fmt.Errorf("import.ImportBundle: invalid mode %q", bundle.Mode)
	}

	result := &models.BundleImportResult{
		Version: bundle.Version,
		Mode:    mode,
	}

	normalizedProfile := make(map[string]string, len(bundle.Profile))
	for category, content := range bundle.Profile {
		category = strings.TrimSpace(category)
		if category == "" {
			return nil, fmt.Errorf("import.ImportBundle: profile category is required")
		}
		normalizedProfile[category] = content
	}

	validatedMemory := make([]validatedBundleMemoryItem, 0, len(bundle.Memory))
	for idx, item := range bundle.Memory {
		if strings.TrimSpace(item.Content) == "" {
			return nil, fmt.Errorf("import.ImportBundle: memory[%d] content is required", idx)
		}
		createdAt, expiresAt, err := parseBundleMemoryTimes(item)
		if err != nil {
			return nil, fmt.Errorf("import.ImportBundle: memory[%d]: %w", idx, err)
		}
		validatedMemory = append(validatedMemory, validatedBundleMemoryItem{
			content:   item.Content,
			title:     item.Title,
			source:    item.Source,
			createdAt: createdAt,
			expiresAt: expiresAt,
		})
	}

	validatedSkills := make(map[string]validatedBundleSkill, len(bundle.Skills))
	skillNames := make([]string, 0, len(bundle.Skills))
	for skillName, skill := range bundle.Skills {
		if err := validateSlug(skillName, 128); err != nil {
			return nil, fmt.Errorf("import.ImportBundle: invalid skill name %q: %w", skillName, err)
		}

		normalized := validatedBundleSkill{
			textFiles:   make(map[string]string, len(skill.Files)),
			binaryFiles: make(map[string]validatedBundleBlob, len(skill.BinaryFiles)),
		}
		hasSkillDoc := false

		for relPath, content := range skill.Files {
			cleanPath, err := cleanBundleRelativePath(relPath)
			if err != nil {
				return nil, fmt.Errorf("import.ImportBundle: skill %q: %w", skillName, err)
			}
			if _, exists := normalized.textFiles[cleanPath]; exists {
				return nil, fmt.Errorf("import.ImportBundle: skill %q: duplicate file %q", skillName, cleanPath)
			}
			if _, exists := normalized.binaryFiles[cleanPath]; exists {
				return nil, fmt.Errorf("import.ImportBundle: skill %q: file %q declared as both text and binary", skillName, cleanPath)
			}
			normalized.textFiles[cleanPath] = content
			if cleanPath == "SKILL.md" {
				hasSkillDoc = true
			}
		}

		for relPath, blob := range skill.BinaryFiles {
			cleanPath, err := cleanBundleRelativePath(relPath)
			if err != nil {
				return nil, fmt.Errorf("import.ImportBundle: skill %q: %w", skillName, err)
			}
			if cleanPath == "SKILL.md" {
				return nil, fmt.Errorf("import.ImportBundle: skill %q: SKILL.md must be a text file", skillName)
			}
			if _, exists := normalized.textFiles[cleanPath]; exists {
				return nil, fmt.Errorf("import.ImportBundle: skill %q: file %q declared as both text and binary", skillName, cleanPath)
			}
			if _, exists := normalized.binaryFiles[cleanPath]; exists {
				return nil, fmt.Errorf("import.ImportBundle: skill %q: duplicate file %q", skillName, cleanPath)
			}
			data, contentType, err := decodeBundleBlob(cleanPath, blob)
			if err != nil {
				return nil, fmt.Errorf("import.ImportBundle: skill %q: %w", skillName, err)
			}
			normalized.binaryFiles[cleanPath] = validatedBundleBlob{
				data:        data,
				contentType: contentType,
			}
		}

		if !hasSkillDoc {
			return nil, fmt.Errorf("import.ImportBundle: skill %q missing SKILL.md", skillName)
		}

		validatedSkills[skillName] = normalized
		skillNames = append(skillNames, skillName)
	}
	sort.Strings(skillNames)

	validatedDocuments := make([]validatedBundleDocumentFile, 0, len(bundle.Documents))
	documentPaths := make([]string, 0, len(bundle.Documents))
	declaredDocumentPaths := make(map[string]struct{}, len(bundle.Documents))
	for rawPath, doc := range bundle.Documents {
		cleanPath, err := cleanBundleDocumentPath(rawPath)
		if err != nil {
			return nil, err
		}
		if _, exists := declaredDocumentPaths[cleanPath]; exists {
			return nil, fmt.Errorf("import.ImportBundle: duplicate document %q", cleanPath)
		}
		contentType := strings.TrimSpace(doc.ContentType)
		if contentType == "" {
			contentType = contentTypeFromExt(cleanPath)
		}
		kind := strings.TrimSpace(doc.Kind)
		if kind == "" {
			kind = "project_file"
		}
		metadata := cloneMetadataMap(doc.Metadata)
		if EntrySourceFromMetadata(metadata) == "" {
			metadata = WithSourceMetadata(metadata, firstNonEmpty(bundle.Source, "bundle-import"))
		}
		validatedDocuments = append(validatedDocuments, validatedBundleDocumentFile{
			path:        cleanPath,
			content:     doc.Content,
			contentType: contentType,
			kind:        kind,
			metadata:    metadata,
		})
		documentPaths = append(documentPaths, cleanPath)
		declaredDocumentPaths[cleanPath] = struct{}{}
	}
	sort.Strings(documentPaths)

	deletedSkillNames := make([]string, 0, len(bundle.DeletedSkills))
	deletedSkillSet := make(map[string]struct{}, len(bundle.DeletedSkills))
	for _, rawSkillName := range bundle.DeletedSkills {
		skillName := strings.TrimSpace(rawSkillName)
		if err := validateSlug(skillName, 128); err != nil {
			return nil, fmt.Errorf("import.ImportBundle: invalid deleted skill name %q: %w", rawSkillName, err)
		}
		if _, writesSameSkill := validatedSkills[skillName]; writesSameSkill {
			return nil, fmt.Errorf("import.ImportBundle: skill %q cannot be written and deleted in the same bundle", skillName)
		}
		if _, exists := deletedSkillSet[skillName]; exists {
			continue
		}
		deletedSkillSet[skillName] = struct{}{}
		deletedSkillNames = append(deletedSkillNames, skillName)
	}
	sort.Strings(deletedSkillNames)

	deletedDocumentPaths := make([]string, 0, len(bundle.DeletedDocuments))
	deletedDocumentSet := make(map[string]struct{}, len(bundle.DeletedDocuments))
	for _, rawDocumentPath := range bundle.DeletedDocuments {
		documentPath, err := cleanBundleDocumentPath(rawDocumentPath)
		if err != nil {
			return nil, err
		}
		if strings.Contains(documentPath, "/.vola/") {
			return nil, fmt.Errorf("import.ImportBundle: control document %q cannot be explicitly deleted", documentPath)
		}
		if _, writesSameDocument := declaredDocumentPaths[documentPath]; writesSameDocument {
			return nil, fmt.Errorf("import.ImportBundle: document %q cannot be written and deleted in the same bundle", documentPath)
		}
		if _, exists := deletedDocumentSet[documentPath]; exists {
			continue
		}
		deletedDocumentSet[documentPath] = struct{}{}
		deletedDocumentPaths = append(deletedDocumentPaths, documentPath)
	}
	sort.Strings(deletedDocumentPaths)

	for category, content := range normalizedProfile {
		if err := s.memory.UpsertProfile(ctx, userID, category, content, "bundle-import"); err != nil {
			return nil, err
		}
		result.ProfileCategories++
	}

	for _, item := range validatedMemory {
		if _, err := s.memory.ImportScratch(ctx, userID, item.content, item.source, item.title, item.createdAt, item.expiresAt); err != nil {
			return nil, err
		}
		result.MemoryImported++
	}

	for _, skillName := range skillNames {
		skill := validatedSkills[skillName]
		skillMetadata := WithSourceMetadata(nil, bundle.Source)
		if EntrySourceFromMetadata(skillMetadata) == "" {
			skillMetadata = WithSourceMetadata(skillMetadata, "import")
		}
		declared := make(map[string]struct{}, len(skill.textFiles)+len(skill.binaryFiles))

		for relPath, content := range skill.textFiles {
			fullPath := path.Join("/skills", skillName, relPath)
			if _, err := s.fileTree.WriteEntry(ctx, userID, fullPath, content, contentTypeFromExt(relPath), models.FileTreeWriteOptions{
				Metadata:      skillMetadata,
				MinTrustLevel: models.TrustLevelGuest,
			}); err != nil {
				return nil, err
			}
			declared[relPath] = struct{}{}
			result.FilesWritten++
		}

		for relPath, blob := range skill.binaryFiles {
			fullPath := path.Join("/skills", skillName, relPath)
			if _, err := s.fileTree.WriteBinaryEntry(ctx, userID, fullPath, blob.data, blob.contentType, models.FileTreeWriteOptions{
				Metadata:      skillMetadata,
				MinTrustLevel: models.TrustLevelGuest,
			}); err != nil {
				return nil, err
			}
			declared[relPath] = struct{}{}
			result.FilesWritten++
		}

		if mode == bundleModeMirror {
			skillRoot := path.Join("/skills", skillName)
			snapshot, err := s.fileTree.Snapshot(ctx, userID, skillRoot, models.TrustLevelFull)
			if err != nil {
				return nil, err
			}
			for _, entry := range snapshot.Entries {
				if entry.IsDirectory {
					continue
				}
				publicPath := hubpath.NormalizePublic(entry.Path)
				relPath := strings.TrimPrefix(publicPath, strings.TrimSuffix(skillRoot, "/")+"/")
				if _, ok := declared[relPath]; ok {
					continue
				}
				if err := s.fileTree.Delete(ctx, userID, entry.Path); err != nil {
					return nil, err
				}
				result.FilesDeleted++
			}
		}

		result.SkillsWritten++
	}

	documentByPath := make(map[string]validatedBundleDocumentFile, len(validatedDocuments))
	for _, doc := range validatedDocuments {
		documentByPath[doc.path] = doc
	}
	for _, docPath := range documentPaths {
		doc := documentByPath[docPath]
		if _, err := s.fileTree.WriteEntry(ctx, userID, doc.path, doc.content, doc.contentType, models.FileTreeWriteOptions{
			Kind:          doc.kind,
			Metadata:      doc.metadata,
			MinTrustLevel: models.TrustLevelWork,
		}); err != nil {
			return nil, err
		}
		result.FilesWritten++
	}

	for _, skillName := range deletedSkillNames {
		deleted, err := s.deleteBundleEntryTree(ctx, userID, path.Join("/skills", skillName))
		if err != nil {
			return nil, err
		}
		result.FilesDeleted += deleted
	}
	for _, documentPath := range deletedDocumentPaths {
		deleted, err := s.deleteBundleEntryTree(ctx, userID, documentPath)
		if err != nil {
			return nil, err
		}
		result.FilesDeleted += deleted
	}

	if mode == bundleModeMirror && len(bundle.Documents) > 0 {
		snapshot, err := s.fileTree.Snapshot(ctx, userID, bundlePrivateDocumentPrefix, models.TrustLevelFull)
		if err != nil && !errors.Is(err, ErrEntryNotFound) {
			return nil, err
		}
		if snapshot != nil {
			for _, entry := range snapshot.Entries {
				if entry.IsDirectory || entry.DeletedAt != nil {
					continue
				}
				publicPath := hubpath.NormalizePublic(entry.Path)
				if strings.Contains(publicPath, "/.vola/") {
					continue
				}
				if _, explicitlyDeleted := deletedDocumentSet[publicPath]; explicitlyDeleted {
					continue
				}
				if _, ok := declaredDocumentPaths[publicPath]; ok {
					continue
				}
				if err := s.fileTree.Delete(ctx, userID, entry.Path); err != nil {
					return nil, err
				}
				result.FilesDeleted++
			}
		}
	}

	return result, nil
}

func (s *ImportService) deleteBundleEntryTree(ctx context.Context, userID uuid.UUID, entryPath string) (int, error) {
	snapshot, err := s.fileTree.Snapshot(ctx, userID, entryPath, models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, ErrEntryNotFound) {
			return 0, nil
		}
		return 0, err
	}
	deleted := 0
	for _, entry := range snapshot.Entries {
		if !entry.IsDirectory && entry.DeletedAt == nil {
			deleted++
		}
	}
	if deleted == 0 {
		return 0, nil
	}
	if err := s.fileTree.Delete(ctx, userID, entryPath); err != nil {
		if errors.Is(err, ErrEntryNotFound) {
			return 0, nil
		}
		return 0, err
	}
	return deleted, nil
}

func (s *ImportService) PreviewBundle(ctx context.Context, userID uuid.UUID, bundle models.Bundle) (*models.BundlePreviewResult, error) {
	if s.fileTree == nil {
		return nil, fmt.Errorf("import.PreviewBundle: file tree service not configured")
	}
	if s.memory == nil {
		return nil, fmt.Errorf("import.PreviewBundle: memory service not configured")
	}

	prepared, err := prepareBundlePreview(bundle)
	if err != nil {
		return nil, err
	}

	preview := &models.BundlePreviewResult{
		Version: bundle.Version,
		Mode:    prepared.mode,
		Skills:  make(map[string]models.BundleSkillPreview, len(prepared.skills)+len(prepared.deletedSkillNames)),
	}

	profileCategories := make([]string, 0, len(prepared.profile))
	for category := range prepared.profile {
		profileCategories = append(profileCategories, category)
	}
	sort.Strings(profileCategories)
	for _, category := range profileCategories {
		action, err := s.previewTextPath(ctx, userID, hubpath.ProfilePath(category), prepared.profile[category], "text/markdown")
		if err != nil {
			return nil, err
		}
		entry := models.BundlePreviewEntry{
			Path:   hubpath.ProfilePath(category),
			Action: action,
			Kind:   "profile",
		}
		preview.Profile = append(preview.Profile, entry)
		applyBundlePreviewAction(&preview.Summary, action)
	}

	for _, item := range prepared.memory {
		scratchPath := importedScratchPath(item)
		existing, _, blobExists, err := s.loadPreviewEntry(ctx, userID, scratchPath)
		if err != nil {
			return nil, err
		}
		action := previewTextAction(existing, blobExists, item.content, "text/markdown")
		entry := models.BundlePreviewEntry{
			Path:   scratchPath,
			Action: action,
			Kind:   "memory",
		}
		preview.Memory = append(preview.Memory, entry)
		applyBundlePreviewAction(&preview.Summary, action)
	}

	for _, skillName := range prepared.skillNames {
		skill := prepared.skills[skillName]
		skillRoot := path.Join("/skills", skillName)
		snapshot, err := s.fileTree.Snapshot(ctx, userID, skillRoot, models.TrustLevelFull)
		if err != nil {
			if errors.Is(err, ErrEntryNotFound) {
				snapshot = &models.EntrySnapshot{Path: skillRoot}
			} else {
				return nil, err
			}
		}

		existing := make(map[string]models.FileTreeEntry, len(snapshot.Entries))
		for _, entry := range snapshot.Entries {
			if entry.IsDirectory {
				continue
			}
			publicPath := hubpath.NormalizePublic(entry.Path)
			relPath := strings.TrimPrefix(publicPath, strings.TrimSuffix(skillRoot, "/")+"/")
			existing[relPath] = entry
		}

		skillPreview := models.BundleSkillPreview{}
		declared := make(map[string]struct{}, len(skill.textFiles)+len(skill.binaryFiles))

		textPaths := sortedStringKeys(skill.textFiles)
		for _, relPath := range textPaths {
			declared[relPath] = struct{}{}
			entry, hasEntry := existing[relPath]
			var current *models.FileTreeEntry
			var blobExists bool
			if hasEntry {
				current = &entry
				_, blobExists, err = s.fileTree.ReadBlobByEntryID(ctx, entry.ID)
				if err != nil {
					return nil, err
				}
			}
			action := previewTextAction(current, blobExists, skill.textFiles[relPath], contentTypeFromExt(relPath))
			skillPreview.Files = append(skillPreview.Files, models.BundlePreviewEntry{
				Path:   path.Join(skillRoot, relPath),
				Action: action,
				Kind:   "text",
			})
			applyBundlePreviewAction(&skillPreview.Summary, action)
			applyBundlePreviewAction(&preview.Summary, action)
		}

		binaryPaths := sortedBlobKeys(skill.binaryFiles)
		for _, relPath := range binaryPaths {
			declared[relPath] = struct{}{}
			entry, hasEntry := existing[relPath]
			var current *models.FileTreeEntry
			var currentBlob []byte
			var blobExists bool
			if hasEntry {
				current = &entry
				currentBlob, blobExists, err = s.fileTree.ReadBlobByEntryID(ctx, entry.ID)
				if err != nil {
					return nil, err
				}
			}
			action := previewBinaryAction(current, currentBlob, blobExists, skill.binaryFiles[relPath])
			skillPreview.Files = append(skillPreview.Files, models.BundlePreviewEntry{
				Path:   path.Join(skillRoot, relPath),
				Action: action,
				Kind:   "binary",
			})
			applyBundlePreviewAction(&skillPreview.Summary, action)
			applyBundlePreviewAction(&preview.Summary, action)
		}

		if prepared.mode == bundleModeMirror {
			existingPaths := sortedEntryKeys(existing)
			for _, relPath := range existingPaths {
				if _, ok := declared[relPath]; ok {
					continue
				}
				skillPreview.Files = append(skillPreview.Files, models.BundlePreviewEntry{
					Path:   path.Join(skillRoot, relPath),
					Action: "delete",
					Kind:   "file",
				})
				applyBundlePreviewAction(&skillPreview.Summary, "delete")
				applyBundlePreviewAction(&preview.Summary, "delete")
			}
		}

		preview.Skills[skillName] = skillPreview
	}

	for _, documentPath := range prepared.documentPaths {
		document := prepared.documents[documentPath]
		action, err := s.previewTextPath(ctx, userID, document.path, document.content, document.contentType)
		if err != nil {
			return nil, err
		}
		preview.Documents = append(preview.Documents, models.BundlePreviewEntry{
			Path:   document.path,
			Action: action,
			Kind:   document.kind,
		})
		applyBundlePreviewAction(&preview.Summary, action)
	}

	for _, skillName := range prepared.deletedSkillNames {
		skillRoot := path.Join("/skills", skillName)
		snapshot, err := s.fileTree.Snapshot(ctx, userID, skillRoot, models.TrustLevelFull)
		skillPreview := models.BundleSkillPreview{}
		if err != nil {
			if !errors.Is(err, ErrEntryNotFound) {
				return nil, err
			}
			skillPreview.Files = append(skillPreview.Files, models.BundlePreviewEntry{Path: skillRoot, Action: "skip", Kind: "skill"})
			applyBundlePreviewAction(&skillPreview.Summary, "skip")
			applyBundlePreviewAction(&preview.Summary, "skip")
		} else {
			for _, entry := range snapshot.Entries {
				if entry.IsDirectory || entry.DeletedAt != nil {
					continue
				}
				skillPreview.Files = append(skillPreview.Files, models.BundlePreviewEntry{Path: hubpath.NormalizePublic(entry.Path), Action: "delete", Kind: "file"})
				applyBundlePreviewAction(&skillPreview.Summary, "delete")
				applyBundlePreviewAction(&preview.Summary, "delete")
			}
		}
		preview.Skills[skillName] = skillPreview
	}

	for _, documentPath := range prepared.deletedDocumentPaths {
		entry, _, _, err := s.loadPreviewEntry(ctx, userID, documentPath)
		if err != nil {
			return nil, err
		}
		action := "skip"
		if entry != nil {
			action = "delete"
		}
		preview.Documents = append(preview.Documents, models.BundlePreviewEntry{Path: documentPath, Action: action, Kind: "document"})
		applyBundlePreviewAction(&preview.Summary, action)
	}

	if prepared.mode == bundleModeMirror && len(prepared.documents) > 0 {
		explicitlyDeleted := make(map[string]struct{}, len(prepared.deletedDocumentPaths))
		for _, documentPath := range prepared.deletedDocumentPaths {
			explicitlyDeleted[documentPath] = struct{}{}
		}
		snapshot, err := s.fileTree.Snapshot(ctx, userID, bundlePrivateDocumentPrefix, models.TrustLevelFull)
		if err != nil && !errors.Is(err, ErrEntryNotFound) {
			return nil, err
		}
		if snapshot != nil {
			for _, entry := range snapshot.Entries {
				if entry.IsDirectory || entry.DeletedAt != nil {
					continue
				}
				publicPath := hubpath.NormalizePublic(entry.Path)
				if strings.Contains(publicPath, "/.vola/") {
					continue
				}
				if _, deleted := explicitlyDeleted[publicPath]; deleted {
					continue
				}
				if _, declared := prepared.documents[publicPath]; declared {
					continue
				}
				preview.Documents = append(preview.Documents, models.BundlePreviewEntry{Path: publicPath, Action: "delete", Kind: "document"})
				applyBundlePreviewAction(&preview.Summary, "delete")
			}
		}
	}
	sort.Slice(preview.Documents, func(i, j int) bool { return preview.Documents[i].Path < preview.Documents[j].Path })

	return preview, nil
}

func (s *ExportService) ExportBundle(ctx context.Context, userID uuid.UUID) (*models.Bundle, error) {
	bundle := &models.Bundle{
		Version:   models.BundleVersionV1,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Source:    "vola",
		Mode:      bundleModeMerge,
		Profile:   map[string]string{},
		Skills:    map[string]models.BundleSkill{},
		Memory:    []models.BundleMemoryItem{},
		Documents: map[string]models.BundleDocumentFile{},
	}

	if s.Memory != nil {
		profiles, err := s.Memory.GetProfile(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, profile := range profiles {
			bundle.Profile[profile.Category] = profile.Content
			bundle.Stats.ProfileItems++
			bundle.Stats.TotalBytes += int64(len(profile.Content))
		}

		scratch, err := s.Memory.GetScratchActive(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, entry := range scratch {
			item := models.BundleMemoryItem{
				Content:   entry.Content,
				Title:     entry.Title,
				Source:    entry.Source,
				CreatedAt: entry.CreatedAt.UTC().Format(time.RFC3339),
			}
			if entry.ExpiresAt != nil {
				item.ExpiresAt = entry.ExpiresAt.UTC().Format(time.RFC3339)
			}
			bundle.Memory = append(bundle.Memory, item)
			bundle.Stats.MemoryItems++
			bundle.Stats.TotalBytes += int64(len(entry.Content))
		}
	}

	if s.FileTree != nil {
		snapshot, err := s.FileTree.Snapshot(ctx, userID, "/skills", models.TrustLevelFull)
		if err != nil {
			return nil, err
		}
		for _, entry := range snapshot.Entries {
			if entry.IsDirectory {
				continue
			}
			publicPath := hubpath.NormalizePublic(entry.Path)
			parts := strings.SplitN(strings.TrimPrefix(publicPath, "/skills/"), "/", 2)
			if len(parts) != 2 {
				continue
			}
			skillName := parts[0]
			relPath := parts[1]

			skill := bundle.Skills[skillName]
			if skill.Files == nil {
				skill.Files = map[string]string{}
			}
			if skill.BinaryFiles == nil {
				skill.BinaryFiles = map[string]models.BundleBlobFile{}
			}

			if data, ok, err := s.FileTree.ReadBlobByEntryID(ctx, entry.ID); err != nil {
				return nil, err
			} else if ok {
				hash := sha256.Sum256(data)
				skill.BinaryFiles[relPath] = models.BundleBlobFile{
					ContentBase64: base64.StdEncoding.EncodeToString(data),
					ContentType:   entry.ContentType,
					SizeBytes:     int64(len(data)),
					SHA256:        hex.EncodeToString(hash[:]),
				}
				bundle.Stats.BinaryFiles++
				bundle.Stats.TotalBytes += int64(len(data))
			} else {
				skill.Files[relPath] = entry.Content
				bundle.Stats.TotalBytes += int64(len(entry.Content))
			}

			bundle.Skills[skillName] = skill
			bundle.Stats.TotalFiles++
		}
	}

	if s.FileTree != nil {
		snapshot, err := s.FileTree.Snapshot(ctx, userID, bundlePrivateDocumentPrefix, models.TrustLevelFull)
		if err != nil && !errors.Is(err, ErrEntryNotFound) {
			return nil, err
		}
		if snapshot != nil {
			for _, entry := range snapshot.Entries {
				if entry.IsDirectory {
					continue
				}
				publicPath := hubpath.NormalizePublic(entry.Path)
				if _, ok, err := s.FileTree.ReadBlobByEntryID(ctx, entry.ID); err != nil {
					return nil, err
				} else if ok {
					continue
				}
				metadata := cloneMetadataMap(entry.Metadata)
				if _, ok := metadata["sync_channel"]; !ok {
					metadata["sync_channel"] = "vola-cloud"
				}
				if _, ok := metadata["exclude_from_git"]; !ok {
					metadata["exclude_from_git"] = true
				}
				bundle.Documents[publicPath] = models.BundleDocumentFile{
					Content:     entry.Content,
					ContentType: entry.ContentType,
					Kind:        entry.Kind,
					Metadata:    metadata,
				}
			}
		}
	}

	bundle.Stats = recalculateBundleStats(*bundle)
	bundle.Stats.TotalSkills = len(bundle.Skills)
	return bundle, nil
}

func prepareBundlePreview(bundle models.Bundle) (*preparedBundlePreview, error) {
	if bundle.Version != models.BundleVersionV1 {
		return nil, fmt.Errorf("import.PreviewBundle: unsupported bundle version %q", bundle.Version)
	}

	mode := normalizeBundleMode(bundle.Mode)
	if mode == "" {
		return nil, fmt.Errorf("import.PreviewBundle: invalid mode %q", bundle.Mode)
	}

	normalizedProfile := make(map[string]string, len(bundle.Profile))
	for category, content := range bundle.Profile {
		category = strings.TrimSpace(category)
		if category == "" {
			return nil, fmt.Errorf("import.PreviewBundle: profile category is required")
		}
		normalizedProfile[category] = content
	}

	validatedMemory := make([]validatedBundleMemoryItem, 0, len(bundle.Memory))
	for idx, item := range bundle.Memory {
		if strings.TrimSpace(item.Content) == "" {
			return nil, fmt.Errorf("import.PreviewBundle: memory[%d] content is required", idx)
		}
		createdAt, expiresAt, err := parseBundleMemoryTimes(item)
		if err != nil {
			return nil, fmt.Errorf("import.PreviewBundle: memory[%d]: %w", idx, err)
		}
		validatedMemory = append(validatedMemory, validatedBundleMemoryItem{
			content:   item.Content,
			title:     item.Title,
			source:    item.Source,
			createdAt: createdAt,
			expiresAt: expiresAt,
		})
	}

	validatedSkills := make(map[string]validatedBundleSkill, len(bundle.Skills))
	skillNames := make([]string, 0, len(bundle.Skills))
	for skillName, skill := range bundle.Skills {
		if err := validateSlug(skillName, 128); err != nil {
			return nil, fmt.Errorf("import.PreviewBundle: invalid skill name %q: %w", skillName, err)
		}

		normalized := validatedBundleSkill{
			textFiles:   make(map[string]string, len(skill.Files)),
			binaryFiles: make(map[string]validatedBundleBlob, len(skill.BinaryFiles)),
		}
		hasSkillDoc := false

		for relPath, content := range skill.Files {
			cleanPath, err := cleanBundleRelativePath(relPath)
			if err != nil {
				return nil, fmt.Errorf("import.PreviewBundle: skill %q: %w", skillName, err)
			}
			if _, exists := normalized.textFiles[cleanPath]; exists {
				return nil, fmt.Errorf("import.PreviewBundle: skill %q: duplicate file %q", skillName, cleanPath)
			}
			if _, exists := normalized.binaryFiles[cleanPath]; exists {
				return nil, fmt.Errorf("import.PreviewBundle: skill %q: file %q declared as both text and binary", skillName, cleanPath)
			}
			normalized.textFiles[cleanPath] = content
			if cleanPath == "SKILL.md" {
				hasSkillDoc = true
			}
		}

		for relPath, blob := range skill.BinaryFiles {
			cleanPath, err := cleanBundleRelativePath(relPath)
			if err != nil {
				return nil, fmt.Errorf("import.PreviewBundle: skill %q: %w", skillName, err)
			}
			if cleanPath == "SKILL.md" {
				return nil, fmt.Errorf("import.PreviewBundle: skill %q: SKILL.md must be a text file", skillName)
			}
			if _, exists := normalized.textFiles[cleanPath]; exists {
				return nil, fmt.Errorf("import.PreviewBundle: skill %q: file %q declared as both text and binary", skillName, cleanPath)
			}
			if _, exists := normalized.binaryFiles[cleanPath]; exists {
				return nil, fmt.Errorf("import.PreviewBundle: skill %q: duplicate file %q", skillName, cleanPath)
			}
			data, contentType, err := decodeBundleBlob(cleanPath, blob)
			if err != nil {
				return nil, fmt.Errorf("import.PreviewBundle: skill %q: %w", skillName, err)
			}
			normalized.binaryFiles[cleanPath] = validatedBundleBlob{
				data:        data,
				contentType: contentType,
			}
		}

		if !hasSkillDoc {
			return nil, fmt.Errorf("import.PreviewBundle: skill %q missing SKILL.md", skillName)
		}

		validatedSkills[skillName] = normalized
		skillNames = append(skillNames, skillName)
	}
	sort.Strings(skillNames)

	validatedDocuments := make(map[string]validatedBundleDocumentFile, len(bundle.Documents))
	documentPaths := make([]string, 0, len(bundle.Documents))
	for rawPath, document := range bundle.Documents {
		cleanPath, err := cleanBundleDocumentPath(rawPath)
		if err != nil {
			return nil, err
		}
		if _, exists := validatedDocuments[cleanPath]; exists {
			return nil, fmt.Errorf("import.PreviewBundle: duplicate document %q", cleanPath)
		}
		contentType := strings.TrimSpace(document.ContentType)
		if contentType == "" {
			contentType = contentTypeFromExt(cleanPath)
		}
		kind := strings.TrimSpace(document.Kind)
		if kind == "" {
			kind = "project_file"
		}
		validatedDocuments[cleanPath] = validatedBundleDocumentFile{path: cleanPath, content: document.Content, contentType: contentType, kind: kind}
		documentPaths = append(documentPaths, cleanPath)
	}
	sort.Strings(documentPaths)

	deletedSkillNames := make([]string, 0, len(bundle.DeletedSkills))
	deletedSkillSet := make(map[string]struct{}, len(bundle.DeletedSkills))
	for _, rawSkillName := range bundle.DeletedSkills {
		skillName := strings.TrimSpace(rawSkillName)
		if err := validateSlug(skillName, 128); err != nil {
			return nil, fmt.Errorf("import.PreviewBundle: invalid deleted skill name %q: %w", rawSkillName, err)
		}
		if _, writesSameSkill := validatedSkills[skillName]; writesSameSkill {
			return nil, fmt.Errorf("import.PreviewBundle: skill %q cannot be written and deleted in the same bundle", skillName)
		}
		if _, exists := deletedSkillSet[skillName]; exists {
			continue
		}
		deletedSkillSet[skillName] = struct{}{}
		deletedSkillNames = append(deletedSkillNames, skillName)
	}
	sort.Strings(deletedSkillNames)

	deletedDocumentPaths := make([]string, 0, len(bundle.DeletedDocuments))
	deletedDocumentSet := make(map[string]struct{}, len(bundle.DeletedDocuments))
	for _, rawDocumentPath := range bundle.DeletedDocuments {
		documentPath, err := cleanBundleDocumentPath(rawDocumentPath)
		if err != nil {
			return nil, err
		}
		if strings.Contains(documentPath, "/.vola/") {
			return nil, fmt.Errorf("import.PreviewBundle: control document %q cannot be explicitly deleted", documentPath)
		}
		if _, writesSameDocument := validatedDocuments[documentPath]; writesSameDocument {
			return nil, fmt.Errorf("import.PreviewBundle: document %q cannot be written and deleted in the same bundle", documentPath)
		}
		if _, exists := deletedDocumentSet[documentPath]; exists {
			continue
		}
		deletedDocumentSet[documentPath] = struct{}{}
		deletedDocumentPaths = append(deletedDocumentPaths, documentPath)
	}
	sort.Strings(deletedDocumentPaths)

	return &preparedBundlePreview{
		mode:                 mode,
		profile:              normalizedProfile,
		memory:               validatedMemory,
		skills:               validatedSkills,
		skillNames:           skillNames,
		documents:            validatedDocuments,
		documentPaths:        documentPaths,
		deletedSkillNames:    deletedSkillNames,
		deletedDocumentPaths: deletedDocumentPaths,
	}, nil
}

func (s *ImportService) loadPreviewEntry(ctx context.Context, userID uuid.UUID, fullPath string) (*models.FileTreeEntry, []byte, bool, error) {
	entry, err := s.fileTree.Read(ctx, userID, fullPath, models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, ErrEntryNotFound) {
			return nil, nil, false, nil
		}
		return nil, nil, false, err
	}
	blob, ok, err := s.fileTree.ReadBlobByEntryID(ctx, entry.ID)
	if err != nil {
		return nil, nil, false, err
	}
	return entry, blob, ok, nil
}

func (s *ImportService) previewTextPath(ctx context.Context, userID uuid.UUID, fullPath, desiredContent, desiredContentType string) (string, error) {
	entry, _, blobExists, err := s.loadPreviewEntry(ctx, userID, fullPath)
	if err != nil {
		return "", err
	}
	return previewTextAction(entry, blobExists, desiredContent, desiredContentType), nil
}

func previewTextAction(entry *models.FileTreeEntry, blobExists bool, desiredContent, desiredContentType string) string {
	if entry == nil {
		return "create"
	}
	if blobExists {
		return "update"
	}
	if entry.Content == desiredContent && entry.ContentType == desiredContentType {
		return "skip"
	}
	return "update"
}

func previewBinaryAction(entry *models.FileTreeEntry, blob []byte, blobExists bool, desired validatedBundleBlob) string {
	if entry == nil {
		return "create"
	}
	if !blobExists {
		return "update"
	}
	if bytes.Equal(blob, desired.data) && entry.ContentType == desired.contentType {
		return "skip"
	}
	return "update"
}

func importedScratchPath(item validatedBundleMemoryItem) string {
	legacyID := importedScratchLegacyID(item.source, item.title, item.createdAt)
	slugBase := item.title
	if strings.TrimSpace(slugBase) == "" {
		slugBase = item.source
	}
	slug := fmt.Sprintf("%s-%s", slugBase, legacyID.String()[:8])
	return hubpath.ScratchPath(item.createdAt, slug)
}

func applyBundlePreviewAction(summary *models.BundlePreviewSummary, action string) {
	switch action {
	case "create":
		summary.Create++
	case "update":
		summary.Update++
	case "delete":
		summary.Delete++
	case "skip":
		summary.Skip++
	case "conflict":
		summary.Conflict++
	}
}

func sortedStringKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedBlobKeys(values map[string]validatedBundleBlob) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedEntryKeys(values map[string]models.FileTreeEntry) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func cleanBundleRelativePath(relPath string) (string, error) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(relPath, "\\", "/"))
	trimmed = strings.TrimPrefix(trimmed, "/")
	if trimmed == "" {
		return "", fmt.Errorf("relative path is required")
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == "" || strings.HasPrefix(cleaned, "../") || cleaned == ".." {
		return "", fmt.Errorf("invalid relative path %q", relPath)
	}
	return cleaned, nil
}

func cleanBundleDocumentPath(rawPath string) (string, error) {
	publicPath := hubpath.NormalizePublic(strings.ReplaceAll(strings.TrimSpace(rawPath), "\\", "/"))
	prefix := strings.TrimSuffix(bundlePrivateDocumentPrefix, "/") + "/"
	if publicPath == bundlePrivateDocumentPrefix || !strings.HasPrefix(publicPath, prefix) {
		return "", fmt.Errorf("import.ImportBundle: document path %q must be under %s", rawPath, bundlePrivateDocumentPrefix)
	}
	cleaned := path.Clean(publicPath)
	if cleaned == "." || cleaned == "/" || strings.Contains(cleaned, "/../") {
		return "", fmt.Errorf("import.ImportBundle: invalid document path %q", rawPath)
	}
	return cleaned, nil
}

func cloneMetadataMap(meta map[string]interface{}) map[string]interface{} {
	if len(meta) == 0 {
		return map[string]interface{}{}
	}
	cloned := make(map[string]interface{}, len(meta))
	for key, value := range meta {
		cloned[key] = value
	}
	return cloned
}

func decodeBundleBlob(relPath string, blob models.BundleBlobFile) ([]byte, string, error) {
	data, err := base64.StdEncoding.DecodeString(blob.ContentBase64)
	if err != nil {
		return nil, "", fmt.Errorf("invalid base64 for %s: %w", relPath, err)
	}
	if blob.SizeBytes > 0 && int64(len(data)) != blob.SizeBytes {
		return nil, "", fmt.Errorf("size mismatch for %s: got %d want %d", relPath, len(data), blob.SizeBytes)
	}
	if blob.SHA256 != "" {
		sum := sha256.Sum256(data)
		if !strings.EqualFold(blob.SHA256, hex.EncodeToString(sum[:])) {
			return nil, "", fmt.Errorf("sha256 mismatch for %s", relPath)
		}
	}

	contentType := strings.TrimSpace(blob.ContentType)
	if contentType == "" {
		contentType = mime.TypeByExtension(filepath.Ext(relPath))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return data, contentType, nil
}

func parseBundleMemoryTimes(item models.BundleMemoryItem) (time.Time, *time.Time, error) {
	createdAt := time.Now().UTC()
	if strings.TrimSpace(item.CreatedAt) != "" {
		parsed, err := time.Parse(time.RFC3339, item.CreatedAt)
		if err != nil {
			return time.Time{}, nil, fmt.Errorf("invalid created_at %q", item.CreatedAt)
		}
		createdAt = parsed.UTC()
	}

	var expiresAt *time.Time
	if strings.TrimSpace(item.ExpiresAt) != "" {
		parsed, err := time.Parse(time.RFC3339, item.ExpiresAt)
		if err != nil {
			return time.Time{}, nil, fmt.Errorf("invalid expires_at %q", item.ExpiresAt)
		}
		ts := parsed.UTC()
		expiresAt = &ts
	}
	return createdAt, expiresAt, nil
}

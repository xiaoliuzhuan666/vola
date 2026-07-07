package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/hubpath"
	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/services"
	"github.com/google/uuid"
)

const (
	localLibraryTrackedRootsVersion      = "vola.local_library_roots/v1"
	localLibraryTrackedRootsJSONPath     = "/projects/local-knowledge-index/tracked-roots.json"
	localLibraryTrackedRootsMarkdownPath = "/projects/local-knowledge-index/tracked-roots.md"
)

type localLibraryTrackedRootInput struct {
	Path  string `json:"path"`
	Label string `json:"label,omitempty"`
}

type localLibraryTrackedRoot struct {
	Path          string `json:"path"`
	Label         string `json:"label,omitempty"`
	AddedAt       string `json:"added_at,omitempty"`
	LastScannedAt string `json:"last_scanned_at,omitempty"`
	LastProjects  int    `json:"last_projects,omitempty"`
	LastMarkdown  int    `json:"last_markdown,omitempty"`
	Exists        bool   `json:"exists"`
}

type localLibraryTrackedRootsRequest struct {
	Roots []localLibraryTrackedRootInput `json:"roots"`
}

type localLibraryTrackedRootsResponse struct {
	Version     string                    `json:"version"`
	GeneratedAt string                    `json:"generated_at"`
	ProjectName string                    `json:"project_name"`
	Roots       []localLibraryTrackedRoot `json:"roots"`
	Warnings    []string                  `json:"warnings,omitempty"`
}

func (s *Server) handleLocalLibraryTrackedRootsGet(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local library roots are only available in local mode")
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}
	resp, err := s.localLibraryTrackedRootsResponse(r.Context(), userID)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	respondOK(w, resp)
}

func (s *Server) handleLocalLibraryTrackedRootsUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local library roots are only available in local mode")
		return
	}
	if s.FileTreeService == nil || s.ProjectService == nil {
		respondNotConfigured(w, "project and file tree services")
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}
	var req localLibraryTrackedRootsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	existing, err := s.readLocalLibraryTrackedRoots(r.Context(), userID)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	roots, warnings, err := normalizeLocalLibraryTrackedRoots(req.Roots, existing)
	if err != nil {
		respondValidationError(w, "roots", err.Error())
		return
	}
	if err := s.writeLocalLibraryTrackedRoots(s.requestSourceContext(r, "local-library-roots"), userID, roots); err != nil {
		respondInternalError(w, err)
		return
	}
	resp, err := s.localLibraryTrackedRootsResponse(r.Context(), userID)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	resp.Warnings = append(resp.Warnings, warnings...)
	respondOKWithLocalGitSync(w, resp, s.syncLocalGitMirror(r.Context(), userID))
}

func (s *Server) localLibraryRootsForRequest(ctx context.Context, userID uuid.UUID, requested []string) ([]string, error) {
	if len(compactLocalLibraryStrings(requested, 0)) > 0 {
		return requested, nil
	}
	tracked, err := s.loadLocalLibraryTrackedRoots(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(tracked) == 0 {
		return nil, nil
	}
	roots := make([]string, 0, len(tracked))
	for _, root := range tracked {
		roots = append(roots, root.Path)
	}
	return roots, nil
}

func (s *Server) syncLocalLibraryTrackedRootStats(ctx context.Context, userID uuid.UUID, scan *localLibraryScanResponse) {
	if scan == nil || s.FileTreeService == nil || s.ProjectService == nil {
		return
	}
	roots, err := s.readLocalLibraryTrackedRoots(ctx, userID)
	if err != nil || len(roots) == 0 {
		return
	}
	rootState := make(map[string]localLibraryRoot, len(scan.Roots))
	for _, root := range scan.Roots {
		rootState[root.Path] = root
	}
	changed := false
	for i := range roots {
		state, ok := rootState[roots[i].Path]
		if !ok {
			continue
		}
		if roots[i].Exists != state.Exists {
			roots[i].Exists = state.Exists
			changed = true
		}
		if !state.Scanned {
			continue
		}
		projects := localLibraryProjectCountWithin(scan.Projects, roots[i].Path)
		markdown := localLibraryMarkdownCountWithin(scan.Markdown, roots[i].Path)
		if roots[i].LastScannedAt != scan.GeneratedAt || roots[i].LastProjects != projects || roots[i].LastMarkdown != markdown {
			roots[i].LastScannedAt = scan.GeneratedAt
			roots[i].LastProjects = projects
			roots[i].LastMarkdown = markdown
			changed = true
		}
	}
	if !changed {
		return
	}
	_ = s.writeLocalLibraryTrackedRoots(ctx, userID, roots)
}

func (s *Server) localLibraryTrackedRootsResponse(ctx context.Context, userID uuid.UUID) (*localLibraryTrackedRootsResponse, error) {
	roots, err := s.loadLocalLibraryTrackedRoots(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &localLibraryTrackedRootsResponse{
		Version:     localLibraryTrackedRootsVersion,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		ProjectName: localLibraryProjectName,
		Roots:       roots,
	}, nil
}

func (s *Server) loadLocalLibraryTrackedRoots(ctx context.Context, userID uuid.UUID) ([]localLibraryTrackedRoot, error) {
	roots, err := s.readLocalLibraryTrackedRoots(ctx, userID)
	if err != nil {
		return nil, err
	}
	annotateLocalLibraryTrackedRoots(roots)
	sort.SliceStable(roots, func(i, j int) bool {
		left := localTrackedRootSortKey(roots[i])
		right := localTrackedRootSortKey(roots[j])
		if left != right {
			return left < right
		}
		return roots[i].Path < roots[j].Path
	})
	return roots, nil
}

func (s *Server) readLocalLibraryTrackedRoots(ctx context.Context, userID uuid.UUID) ([]localLibraryTrackedRoot, error) {
	if s.FileTreeService == nil {
		return nil, nil
	}
	entry, err := s.FileTreeService.Read(ctx, userID, localLibraryTrackedRootsJSONPath, models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, services.ErrEntryNotFound) {
			return []localLibraryTrackedRoot{}, nil
		}
		return nil, err
	}
	var payload localLibraryTrackedRootsResponse
	if err := json.Unmarshal([]byte(entry.Content), &payload); err != nil {
		return nil, err
	}
	roots := payload.Roots
	annotateLocalLibraryTrackedRoots(roots)
	return roots, nil
}

func (s *Server) writeLocalLibraryTrackedRoots(ctx context.Context, userID uuid.UUID, roots []localLibraryTrackedRoot) error {
	if s.FileTreeService == nil || s.ProjectService == nil {
		return fmt.Errorf("project and file tree services are required")
	}
	if _, err := s.ProjectService.Get(ctx, userID, localLibraryProjectName); err != nil {
		if _, err := s.ProjectService.Create(ctx, userID, localLibraryProjectName); err != nil {
			return err
		}
	}
	annotateLocalLibraryTrackedRoots(roots)
	payload := localLibraryTrackedRootsResponse{
		Version:     localLibraryTrackedRootsVersion,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		ProjectName: localLibraryProjectName,
		Roots:       roots,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	if _, err := s.FileTreeService.WriteEntry(ctx, userID, localLibraryTrackedRootsJSONPath, string(append(data, '\n')), "application/json", models.FileTreeWriteOptions{
		Kind:          "project_file",
		MinTrustLevel: models.TrustLevelWork,
		Metadata: map[string]interface{}{
			"source":           services.SourceOrDefault(ctx, "local-library-roots"),
			"source_kind":      "local_library_roots",
			"source_path":      localLibraryTrackedRootsJSONPath,
			"source_count":     len(roots),
			"sync_channel":     "vola-cloud",
			"exclude_from_git": true,
		},
	}); err != nil {
		return err
	}
	markdown := renderLocalLibraryTrackedRootsMarkdown(payload)
	if _, err := s.FileTreeService.WriteEntry(ctx, userID, localLibraryTrackedRootsMarkdownPath, markdown, "text/markdown", models.FileTreeWriteOptions{
		Kind:          "project_file",
		MinTrustLevel: models.TrustLevelWork,
		Metadata: map[string]interface{}{
			"source":           services.SourceOrDefault(ctx, "local-library-roots"),
			"source_kind":      "local_library_roots",
			"source_path":      localLibraryTrackedRootsMarkdownPath,
			"source_count":     len(roots),
			"sync_channel":     "vola-cloud",
			"exclude_from_git": true,
		},
	}); err != nil {
		return err
	}
	return nil
}

func normalizeLocalLibraryTrackedRoots(inputs []localLibraryTrackedRootInput, existing []localLibraryTrackedRoot) ([]localLibraryTrackedRoot, []string, error) {
	existingByPath := map[string]localLibraryTrackedRoot{}
	for _, root := range existing {
		existingByPath[root.Path] = root
	}
	if len(inputs) == 0 {
		return []localLibraryTrackedRoot{}, nil, nil
	}
	out := make([]localLibraryTrackedRoot, 0, len(inputs))
	warnings := []string{}
	seen := map[string]bool{}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, input := range inputs {
		resolved, err := resolveLocalLibraryRoots([]string{input.Path})
		if err != nil {
			return nil, nil, err
		}
		if len(resolved) == 0 {
			continue
		}
		pathValue := resolved[0]
		if reason := localLibraryRootScanSkipReason(pathValue); reason != "" {
			warnings = append(warnings, fmt.Sprintf("Skipped %s: %s", pathValue, reason))
			continue
		}
		if seen[pathValue] {
			continue
		}
		seen[pathValue] = true
		root := localLibraryTrackedRoot{
			Path:  pathValue,
			Label: strings.TrimSpace(input.Label),
		}
		if current, ok := existingByPath[pathValue]; ok {
			root.AddedAt = current.AddedAt
			root.LastScannedAt = current.LastScannedAt
			root.LastProjects = current.LastProjects
			root.LastMarkdown = current.LastMarkdown
			if root.Label == "" {
				root.Label = current.Label
			}
		}
		if root.Label == "" {
			root.Label = filepath.Base(pathValue)
		}
		if root.AddedAt == "" {
			root.AddedAt = now
		}
		out = append(out, root)
	}
	annotateLocalLibraryTrackedRoots(out)
	sort.SliceStable(out, func(i, j int) bool {
		left := localTrackedRootSortKey(out[i])
		right := localTrackedRootSortKey(out[j])
		if left != right {
			return left < right
		}
		return out[i].Path < out[j].Path
	})
	return out, compactLocalLibraryStrings(warnings, 32), nil
}

func annotateLocalLibraryTrackedRoots(roots []localLibraryTrackedRoot) {
	for i := range roots {
		info, err := os.Stat(roots[i].Path)
		roots[i].Exists = err == nil && info.IsDir()
	}
}

func localTrackedRootSortKey(root localLibraryTrackedRoot) string {
	label := strings.TrimSpace(root.Label)
	if label != "" {
		return strings.ToLower(label)
	}
	return strings.ToLower(filepath.Base(root.Path))
}

func localLibraryProjectCountWithin(projects []localLibraryProjectCandidate, root string) int {
	count := 0
	for _, project := range projects {
		if pathIsWithin(project.Path, root) {
			count++
		}
	}
	return count
}

func localLibraryMarkdownCountWithin(markdown []localLibraryMarkdownCandidate, root string) int {
	count := 0
	for _, doc := range markdown {
		if pathIsWithin(doc.Path, root) {
			count++
		}
	}
	return count
}

func renderLocalLibraryTrackedRootsMarkdown(resp localLibraryTrackedRootsResponse) string {
	var b strings.Builder
	b.WriteString("# Tracked Local Roots\n\n")
	b.WriteString("这些目录会作为 Vola 整理本地 Markdown 的优先来源。原始文件仍保留在本机目录里。\n\n")
	b.WriteString(fmt.Sprintf("- Generated at: %s\n", resp.GeneratedAt))
	b.WriteString(fmt.Sprintf("- Project: `%s`\n", hubpath.ProjectDir(localLibraryProjectName)))
	b.WriteString(fmt.Sprintf("- Roots: %d\n\n", len(resp.Roots)))
	if len(resp.Roots) == 0 {
		b.WriteString("当前还没有登记目录。可以在 Vola 的项目页添加项目根目录。\n")
		return b.String()
	}
	b.WriteString("| Label | Path | Exists | Last scan | Markdown | Projects |\n| --- | --- | --- | --- | ---: | ---: |\n")
	for _, root := range resp.Roots {
		exists := "no"
		if root.Exists {
			exists = "yes"
		}
		lastScan := "-"
		if strings.TrimSpace(root.LastScannedAt) != "" {
			lastScan = root.LastScannedAt
		}
		b.WriteString(fmt.Sprintf(
			"| %s | `%s` | %s | %s | %d | %d |\n",
			markdownTableCell(firstNonEmpty(root.Label, filepath.Base(root.Path))),
			root.Path,
			exists,
			markdownTableCell(lastScan),
			root.LastMarkdown,
			root.LastProjects,
		))
	}
	return b.String()
}

package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/platforms"
	sqlitestorage "github.com/agi-bar/vola/internal/storage/sqlite"
)

type localCodexProjectDocsImportRequest struct {
	MaxMarkdown int `json:"max_markdown,omitempty"`
	MaxProjects int `json:"max_projects,omitempty"`
}

type localCodexProjectDocsImportResponse struct {
	Platform         string                               `json:"platform"`
	ImportedAt       string                               `json:"imported_at"`
	Status           string                               `json:"status"`
	Message          string                               `json:"message,omitempty"`
	TrackedRoots     []localLibraryTrackedRoot            `json:"tracked_roots"`
	AddedRoots       []localLibraryTrackedRoot            `json:"added_roots"`
	SkippedRoots     []string                             `json:"skipped_roots,omitempty"`
	CodexImport      localPlatformDashboardImportResponse `json:"codex_import"`
	LocalLibraryScan *localLibraryScanResponse            `json:"local_library_scan,omitempty"`
	KnowledgeIndex   *localKnowledgeIndexResponse         `json:"knowledge_index,omitempty"`
	Warnings         []string                             `json:"warnings,omitempty"`
}

func (s *Server) handleLocalCodexProjectDocsImport(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "codex project docs import is only available in local mode")
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}

	var req localCodexProjectDocsImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	if req.MaxMarkdown <= 0 {
		req.MaxMarkdown = defaultLocalLibraryMaxMarkdown
	} else if req.MaxMarkdown > hardLocalLibraryMaxMarkdown {
		req.MaxMarkdown = hardLocalLibraryMaxMarkdown
	}
	if req.MaxProjects <= 0 {
		req.MaxProjects = defaultLocalLibraryMaxProjects
	} else if req.MaxProjects > hardLocalLibraryMaxProjects {
		req.MaxProjects = hardLocalLibraryMaxProjects
	}

	adapter, err := resolveCodexAdapter()
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	projects, notes, err := platforms.DiscoverCodexProjectRecords()
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	discoveredProjectCount := len(projects)
	if len(projects) > req.MaxProjects {
		notes = append(notes, "Codex project root import was limited to the first "+strconv.Itoa(req.MaxProjects)+" projects to keep the desktop app responsive.")
		projects = projects[:req.MaxProjects]
	}

	ctx := s.requestSourceContext(r, "codex-project-docs-import")
	existingRoots, err := s.readLocalLibraryTrackedRoots(r.Context(), userID)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	combinedRoots, addedRoots, skippedRoots, err := s.mergeCodexProjectTrackedRoots(projects, existingRoots)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	if len(combinedRoots) > 0 || len(existingRoots) > 0 {
		if err := s.writeLocalLibraryTrackedRoots(ctx, userID, combinedRoots); err != nil {
			respondInternalError(w, err)
			return
		}
		if len(addedRoots) > 0 {
			if err := s.invalidateLocalKnowledgeIndex(context.Background(), userID); err != nil {
				respondInternalError(w, err)
				return
			}
		}
	}

	refreshedRoots, err := s.loadLocalLibraryTrackedRoots(r.Context(), userID)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	resp := localCodexProjectDocsImportResponse{
		Platform:     adapter.ID(),
		ImportedAt:   time.Now().UTC().Format(time.RFC3339),
		Status:       "registered",
		Message:      "Codex project folders were registered. Build the Markdown index next.",
		TrackedRoots: refreshedRoots,
		AddedRoots:   localTrackedRootsSubset(refreshedRoots, addedRoots),
		SkippedRoots: skippedRoots,
		CodexImport: localPlatformDashboardImportResponse{
			Platform: adapter.ID(),
			Mode:     "agent",
			Agent: &sqlitestorage.AgentImportResult{
				Platform: adapter.ID(),
				Projects: discoveredProjectCount,
				Paths:    compactLocalLibraryStrings(localCodexProjectSourcePaths(projects), 24),
			},
		},
		Warnings: compactLocalLibraryStrings(notes, 12),
	}
	respondOK(w, resp)
}

func resolveCodexAdapter() (platforms.Adapter, error) {
	return platforms.Resolve("codex")
}

func (s *Server) mergeCodexProjectTrackedRoots(projects []sqlitestorage.AgentProjectRecord, existing []localLibraryTrackedRoot) ([]localLibraryTrackedRoot, []localLibraryTrackedRoot, []string, error) {
	if len(projects) == 0 {
		annotateLocalLibraryTrackedRoots(existing)
		return existing, nil, nil, nil
	}
	existingByPath := make(map[string]localLibraryTrackedRoot, len(existing))
	seen := make(map[string]bool, len(existing))
	combined := make([]localLibraryTrackedRoot, 0, len(existing)+len(projects))
	for _, root := range existing {
		existingByPath[root.Path] = root
		seen[root.Path] = true
		combined = append(combined, root)
	}

	inputs := make([]localLibraryTrackedRootInput, 0, len(projects))
	skipped := []string{}
	for _, project := range projects {
		rootPath, ok := codexProjectRootFromRecord(project)
		if !ok {
			if fallback := strings.TrimSpace(project.Name); fallback != "" {
				skipped = append(skipped, fallback)
			}
			continue
		}
		if seen[rootPath] {
			continue
		}
		seen[rootPath] = true
		inputs = append(inputs, localLibraryTrackedRootInput{
			Path:  rootPath,
			Label: strings.TrimSpace(project.Name),
		})
	}

	added := []localLibraryTrackedRoot{}
	if len(inputs) > 0 {
		normalized, warnings, err := normalizeLocalLibraryTrackedRoots(inputs, existing)
		if err != nil {
			return nil, nil, nil, err
		}
		skipped = append(skipped, warnings...)
		added = append(added, normalized...)
		combined = append(combined, normalized...)
	}

	annotateLocalLibraryTrackedRoots(combined)
	sortLocalTrackedRoots(combined)
	return combined, added, compactLocalLibraryStrings(skipped, 32), nil
}

func codexProjectRootFromRecord(project sqlitestorage.AgentProjectRecord) (string, bool) {
	for _, sourcePath := range project.SourcePaths {
		pathValue := normalizeCodexRootPath(sourcePath)
		if pathValue == "" {
			continue
		}
		return pathValue, true
	}
	return "", false
}

func normalizeCodexRootPath(raw string) string {
	pathValue := strings.TrimSpace(raw)
	if pathValue == "" {
		return ""
	}
	clean := filepath.Clean(pathValue)
	if !filepath.IsAbs(clean) {
		return ""
	}
	if reason := localLibraryRootScanSkipReason(clean); reason != "" {
		return ""
	}
	info, err := os.Stat(clean)
	if err == nil && info.IsDir() {
		if candidate := inspectLocalProjectCandidate(clean); candidate != nil && candidate.Score >= 4 {
			return clean
		}
		return ""
	}
	dir := filepath.Dir(clean)
	if dir == "." || dir == string(filepath.Separator) {
		return ""
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		if candidate := inspectLocalProjectCandidate(dir); candidate != nil && candidate.Score >= 4 {
			return dir
		}
	}
	return ""
}

func sortLocalTrackedRoots(roots []localLibraryTrackedRoot) {
	sort.SliceStable(roots, func(i, j int) bool {
		left := localTrackedRootSortKey(roots[i])
		right := localTrackedRootSortKey(roots[j])
		if left != right {
			return left < right
		}
		return roots[i].Path < roots[j].Path
	})
}

func localTrackedRootsSubset(all []localLibraryTrackedRoot, subset []localLibraryTrackedRoot) []localLibraryTrackedRoot {
	if len(subset) == 0 {
		return []localLibraryTrackedRoot{}
	}
	paths := make(map[string]bool, len(subset))
	for _, root := range subset {
		paths[root.Path] = true
	}
	out := make([]localLibraryTrackedRoot, 0, len(subset))
	for _, root := range all {
		if paths[root.Path] {
			out = append(out, root)
		}
	}
	return out
}

func localCodexProjectSourcePaths(projects []sqlitestorage.AgentProjectRecord) []string {
	out := []string{}
	for _, project := range projects {
		for _, sourcePath := range project.SourcePaths {
			if strings.TrimSpace(sourcePath) != "" {
				out = append(out, sourcePath)
			}
		}
	}
	return out
}

package api

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agi-bar/vola/internal/hubpath"
	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/services"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const (
	localLibraryVersion               = "vola.local_library_scan/v1"
	localDocumentLibraryVersion       = "vola.local_document_library/v1"
	localLibraryProjectName           = "local-knowledge-index"
	localDocumentLibraryProjectName   = "private-doc-library"
	localDocumentLibraryRoot          = "/projects/private-doc-library"
	localDocumentTeamRoot             = "/team/documents"
	localDocumentPublicShareRoot      = "/shares/public-documents"
	maxMarkdownReadBytes              = 64 * 1024
	maxLocalDocumentPreviewBytes      = 256 * 1024
	maxLocalDocumentUploadBytes       = 1024 * 1024
	defaultLocalDocumentUploadLimit   = 80
	defaultLocalLibraryMaxMarkdown    = 900
	defaultLocalLibraryMaxProjects    = 160
	hardLocalLibraryMaxMarkdown       = 1500
	hardLocalLibraryMaxProjects       = 240
	hardLocalLibraryMaxRoots          = 240
	hardLocalLibraryMaxEntriesPerRoot = 60000
	hardLocalLibraryMaxEntriesTotal   = 180000
)

var (
	errLocalLibraryScanBudgetReached      = errors.New("local library scan budget reached")
	errLocalLibraryTotalScanBudgetReached = errors.New("local library total scan budget reached")
)

type localLibraryScanRequest struct {
	Roots       []string `json:"roots,omitempty"`
	MaxMarkdown int      `json:"max_markdown,omitempty"`
	MaxProjects int      `json:"max_projects,omitempty"`
}

type localLibraryImportRequest struct {
	Roots       []string `json:"roots,omitempty"`
	MaxMarkdown int      `json:"max_markdown,omitempty"`
	MaxProjects int      `json:"max_projects,omitempty"`
}

type localLibraryUploadRequest struct {
	Paths             []string `json:"paths"`
	DestinationRoot   string   `json:"destination_root,omitempty"`
	TeamID            string   `json:"team_id,omitempty"`
	ShareToTeam       bool     `json:"share_to_team,omitempty"`
	CreatePublicShare bool     `json:"create_public_share,omitempty"`
	ShareTitle        string   `json:"share_title,omitempty"`
	ExpiresInDays     int      `json:"expires_in_days,omitempty"`
	AllowSensitive    bool     `json:"allow_sensitive,omitempty"`
	MaxFiles          int      `json:"max_files,omitempty"`
}

type localLibraryRoot struct {
	Path    string `json:"path"`
	Exists  bool   `json:"exists"`
	Scanned bool   `json:"scanned"`
	Error   string `json:"error,omitempty"`
}

type localLibraryStats struct {
	RootsRequested int `json:"roots_requested"`
	RootsScanned   int `json:"roots_scanned"`
	MarkdownFound  int `json:"markdown_found"`
	MarkdownShown  int `json:"markdown_shown"`
	ProjectsFound  int `json:"projects_found"`
	ProjectsShown  int `json:"projects_shown"`
	DirsSkipped    int `json:"dirs_skipped"`
	FilesScanned   int `json:"files_scanned"`
	SensitiveFiles int `json:"sensitive_files"`
}

type localLibraryProjectCandidate struct {
	Name          string   `json:"name"`
	Path          string   `json:"path"`
	Score         int      `json:"score"`
	Markers       []string `json:"markers"`
	Reasons       []string `json:"reasons"`
	MarkdownCount int      `json:"markdown_count"`
	UpdatedAt     string   `json:"updated_at,omitempty"`
}

type localLibraryMarkdownCandidate struct {
	Title              string   `json:"title"`
	Path               string   `json:"path"`
	ProjectName        string   `json:"project_name,omitempty"`
	ProjectPath        string   `json:"project_path,omitempty"`
	Category           string   `json:"category"`
	GenericCandidate   bool     `json:"generic_candidate"`
	SensitiveCandidate bool     `json:"sensitive_candidate"`
	SizeBytes          int64    `json:"size_bytes"`
	UpdatedAt          string   `json:"updated_at,omitempty"`
	Score              int      `json:"score"`
	Headings           []string `json:"headings,omitempty"`
	Excerpt            string   `json:"excerpt,omitempty"`
}

type localLibraryScanResponse struct {
	Version     string                          `json:"version"`
	GeneratedAt string                          `json:"generated_at"`
	Roots       []localLibraryRoot              `json:"roots"`
	Stats       localLibraryStats               `json:"stats"`
	Projects    []localLibraryProjectCandidate  `json:"projects"`
	Markdown    []localLibraryMarkdownCandidate `json:"markdown"`
	Warnings    []string                        `json:"warnings,omitempty"`
}

type localLibraryImportResponse struct {
	Version     string            `json:"version"`
	GeneratedAt string            `json:"generated_at"`
	ProjectName string            `json:"project_name"`
	Paths       []string          `json:"paths"`
	Stats       localLibraryStats `json:"stats"`
	Warnings    []string          `json:"warnings,omitempty"`
}

type localDocumentUploadedFile struct {
	Title              string `json:"title"`
	SourcePath         string `json:"source_path"`
	HubPath            string `json:"hub_path"`
	IndexSourcePath    string `json:"index_source_path,omitempty"`
	IndexDocPath       string `json:"index_doc_path,omitempty"`
	TeamPath           string `json:"team_path,omitempty"`
	ProjectName        string `json:"project_name,omitempty"`
	ProjectPath        string `json:"project_path,omitempty"`
	SizeBytes          int64  `json:"size_bytes"`
	SHA1               string `json:"sha1"`
	SHA256             string `json:"sha256"`
	SensitiveCandidate bool   `json:"sensitive_candidate,omitempty"`
	GitRoot            string `json:"git_root,omitempty"`
	GitRelativePath    string `json:"git_relative_path,omitempty"`
	GitTracked         bool   `json:"git_tracked"`
	GitIgnored         bool   `json:"git_ignored"`
	GitStaged          bool   `json:"git_staged"`
	GitWorktreeStatus  string `json:"git_worktree_status,omitempty"`
	GitIndexStatus     string `json:"git_index_status,omitempty"`
	GitError           string `json:"git_error,omitempty"`
}

type localDocumentPublicShareFile struct {
	Title      string `json:"title"`
	SourcePath string `json:"source_path,omitempty"`
	HubPath    string `json:"hub_path,omitempty"`
	Content    string `json:"content"`
	SHA1       string `json:"sha1"`
	SizeBytes  int64  `json:"size_bytes"`
}

type localDocumentPublicShare struct {
	Version   string                         `json:"version"`
	ID        string                         `json:"id"`
	Title     string                         `json:"title"`
	OwnerSlug string                         `json:"owner_slug"`
	CreatedAt string                         `json:"created_at"`
	ExpiresAt string                         `json:"expires_at,omitempty"`
	Files     []localDocumentPublicShareFile `json:"files"`
}

type localDocumentPublicShareResponse struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	ExpiresAt string `json:"expires_at,omitempty"`
}

type localLibraryUploadResponse struct {
	Version         string                            `json:"version"`
	GeneratedAt     string                            `json:"generated_at"`
	DestinationRoot string                            `json:"destination_root"`
	TeamID          string                            `json:"team_id,omitempty"`
	TeamRoot        string                            `json:"team_root,omitempty"`
	Files           []localDocumentUploadedFile       `json:"files"`
	IndexPath       string                            `json:"index_path,omitempty"`
	EvolutionPath   string                            `json:"evolution_path,omitempty"`
	WikiRootPath    string                            `json:"wiki_root_path,omitempty"`
	WikiIndexPath   string                            `json:"wiki_index_path,omitempty"`
	WikiLogPath     string                            `json:"wiki_log_path,omitempty"`
	WikiReadmePath  string                            `json:"wiki_readme_path,omitempty"`
	PublicShare     *localDocumentPublicShareResponse `json:"public_share,omitempty"`
	CodexPrompt     string                            `json:"codex_prompt"`
	ThinkingPrompt  string                            `json:"thinking_prompt"`
	Warnings        []string                          `json:"warnings,omitempty"`
}

type localDocumentReadStatusSuggestion struct {
	Path        string `json:"path"`
	Label       string `json:"label,omitempty"`
	Reason      string `json:"reason,omitempty"`
	ProjectName string `json:"project_name,omitempty"`
}

type localDocumentReadStatusResponse struct {
	Path               string                              `json:"path"`
	Title              string                              `json:"title,omitempty"`
	Mode               string                              `json:"mode"`
	SourceOfTruth      string                              `json:"source_of_truth,omitempty"`
	PortableReadPolicy string                              `json:"portable_read_policy,omitempty"`
	OriginalPath       string                              `json:"original_path,omitempty"`
	HubPath            string                              `json:"hub_path,omitempty"`
	ProjectName        string                              `json:"project_name,omitempty"`
	ProjectPath        string                              `json:"project_path,omitempty"`
	OriginalExists     bool                                `json:"original_exists"`
	HubExists          bool                                `json:"hub_exists"`
	Message            string                              `json:"message,omitempty"`
	Suggestions        []localDocumentReadStatusSuggestion `json:"suggestions,omitempty"`
}

type localDocumentPreviewResponse struct {
	Version            string                  `json:"version"`
	GeneratedAt        string                  `json:"generated_at"`
	Path               string                  `json:"path"`
	Title              string                  `json:"title"`
	SourceMode         string                  `json:"source_mode"`
	Content            string                  `json:"content"`
	Excerpt            string                  `json:"excerpt,omitempty"`
	Headings           []string                `json:"headings,omitempty"`
	HeadingItems       []localKnowledgeHeading `json:"heading_items,omitempty"`
	SizeBytes          int64                   `json:"size_bytes"`
	UpdatedAt          string                  `json:"updated_at,omitempty"`
	Truncated          bool                    `json:"truncated"`
	SensitiveCandidate bool                    `json:"sensitive_candidate,omitempty"`
}

type localLibraryScanner struct {
	maxMarkdown int
	maxProjects int
}

func (s *Server) handleLocalLibraryScan(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local library scan is only available in local mode")
		return
	}
	var req localLibraryScanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	userID, _ := userIDFromCtx(r.Context())
	rootConfigs, err := localLibraryScanRootConfigsFromPaths(req.Roots)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	useDefaultRoots := false
	if userID != uuid.Nil {
		resolvedRoots, useDefault, err := s.localLibraryRootConfigsForRequest(r.Context(), userID, req.Roots)
		if err != nil {
			respondInternalError(w, err)
			return
		}
		rootConfigs = resolvedRoots
		useDefaultRoots = useDefault
	}
	resp, err := runLocalLibraryScanWithRootConfigs(r.Context(), rootConfigs, useDefaultRoots, req.MaxMarkdown, req.MaxProjects)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	if userID != uuid.Nil {
		s.syncLocalLibraryTrackedRootStats(r.Context(), userID, resp)
	}
	respondOK(w, resp)
}

func (s *Server) handleLocalLibraryImport(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local library import is only available in local mode")
		return
	}
	if s.ProjectService == nil || s.FileTreeService == nil {
		respondNotConfigured(w, "project and file tree services")
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}
	var req localLibraryImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	rootConfigs, useDefaultRoots, err := s.localLibraryRootConfigsForRequest(r.Context(), userID, req.Roots)
	if err != nil {
		respondInternalError(w, err)
		return
	}
	scan, err := runLocalLibraryScanWithRootConfigs(r.Context(), rootConfigs, useDefaultRoots, req.MaxMarkdown, req.MaxProjects)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	s.syncLocalLibraryTrackedRootStats(r.Context(), userID, scan)

	ctx := s.requestSourceContext(r, "local-library-scan")
	if _, err := s.ProjectService.Get(ctx, userID, localLibraryProjectName); err != nil {
		if _, err := s.ProjectService.Create(ctx, userID, localLibraryProjectName); err != nil {
			respondInternalError(w, err)
			return
		}
	}

	contextMD := renderLocalLibraryContext(scan)
	if err := s.ProjectService.UpdateContext(ctx, userID, localLibraryProjectName, contextMD); err != nil {
		respondInternalError(w, err)
		return
	}

	paths := []string{hubpath.ProjectContextPath(localLibraryProjectName)}
	writes := map[string]string{
		"project-index.md":  renderLocalLibraryProjectsMarkdown(scan),
		"markdown-index.md": renderLocalLibraryMarkdown(scan),
	}
	for filename, content := range writes {
		target := filepath.ToSlash(filepath.Join(hubpath.ProjectDir(localLibraryProjectName), filename))
		if _, err := s.FileTreeService.WriteEntry(ctx, userID, target, content, "text/markdown", models.FileTreeWriteOptions{
			Kind:          "project_file",
			MinTrustLevel: models.TrustLevelWork,
			Metadata: map[string]interface{}{
				"source":         services.SourceOrDefault(ctx, "local-library-scan"),
				"source_kind":    "local_library_scan",
				"generated_at":   scan.GeneratedAt,
				"source_roots":   localLibraryScannedRootPaths(scan.Roots),
				"source_project": localLibraryProjectName,
			},
		}); err != nil {
			respondInternalError(w, err)
			return
		}
		paths = append(paths, target)
	}

	indexJSON, err := json.MarshalIndent(scan, "", "  ")
	if err != nil {
		respondInternalError(w, err)
		return
	}
	jsonPath := filepath.ToSlash(filepath.Join(hubpath.ProjectDir(localLibraryProjectName), "index.json"))
	if _, err := s.FileTreeService.WriteEntry(ctx, userID, jsonPath, string(append(indexJSON, '\n')), "application/json", models.FileTreeWriteOptions{
		Kind:          "project_file",
		MinTrustLevel: models.TrustLevelWork,
		Metadata: map[string]interface{}{
			"source":         services.SourceOrDefault(ctx, "local-library-scan"),
			"source_kind":    "local_library_scan",
			"generated_at":   scan.GeneratedAt,
			"source_roots":   localLibraryScannedRootPaths(scan.Roots),
			"source_project": localLibraryProjectName,
		},
	}); err != nil {
		respondInternalError(w, err)
		return
	}
	paths = append(paths, jsonPath)

	resp := localLibraryImportResponse{
		Version:     localLibraryVersion,
		GeneratedAt: scan.GeneratedAt,
		ProjectName: localLibraryProjectName,
		Paths:       paths,
		Stats:       scan.Stats,
		Warnings:    scan.Warnings,
	}
	respondOKWithLocalGitSync(w, resp, s.syncLocalGitMirror(r.Context(), userID))
}

func (s *Server) handleLocalLibraryUpload(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local document upload is only available in local mode")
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

	var req localLibraryUploadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	req.Paths = compactLocalLibraryStrings(req.Paths, 0)
	if len(req.Paths) == 0 {
		respondValidationError(w, "paths", "at least one markdown path is required")
		return
	}
	limit := req.MaxFiles
	if limit <= 0 || limit > defaultLocalDocumentUploadLimit {
		limit = defaultLocalDocumentUploadLimit
	}
	if len(req.Paths) > limit {
		req.Paths = req.Paths[:limit]
	}

	destinationRoot, err := normalizeLocalDocumentDestinationRoot(req.DestinationRoot)
	if err != nil {
		respondValidationError(w, "destination_root", err.Error())
		return
	}
	ctx := s.requestSourceContext(r, "local-document-library")
	if destinationRoot == localDocumentLibraryRoot {
		if _, err := s.ProjectService.Get(ctx, userID, localDocumentLibraryProjectName); err != nil {
			if _, err := s.ProjectService.Create(ctx, userID, localDocumentLibraryProjectName); err != nil {
				respondInternalError(w, err)
				return
			}
		}
	}

	var teamTarget scopedHubTarget
	shareToTeam := req.ShareToTeam && strings.TrimSpace(req.TeamID) != ""
	if shareToTeam {
		target, targetOK := s.resolveScopedHubTarget(w, r, req.TeamID, true)
		if !targetOK {
			return
		}
		teamTarget = target
	}

	now := time.Now().UTC()
	device, err := s.recordLocalDeviceEvent(r.Context(), userID, "heartbeat", "")
	if err != nil {
		respondInternalError(w, err)
		return
	}
	deviceName := device.Name
	sourceDeviceID := device.ID
	resp := localLibraryUploadResponse{
		Version:         localDocumentLibraryVersion,
		GeneratedAt:     now.Format(time.RFC3339),
		DestinationRoot: destinationRoot,
	}
	if shareToTeam && teamTarget.Team != nil {
		resp.TeamID = teamTarget.Team.ID.String()
		resp.TeamRoot = localDocumentTeamRoot
	}

	publicFiles := []localDocumentPublicShareFile{}
	for _, rawPath := range req.Paths {
		uploaded, content, warning, err := buildLocalDocumentUploadItem(r.Context(), rawPath, destinationRoot, deviceName, now, req.AllowSensitive)
		if warning != "" {
			resp.Warnings = append(resp.Warnings, warning)
		}
		if err != nil {
			resp.Warnings = append(resp.Warnings, fmt.Sprintf("%s: %v", rawPath, err))
			continue
		}
		if _, err := s.FileTreeService.WriteEntry(ctx, userID, uploaded.HubPath, content, "text/markdown", models.FileTreeWriteOptions{
			Kind:          "project_file",
			MinTrustLevel: models.TrustLevelWork,
			Metadata: localDocumentUploadMetadata(uploaded, sourceDeviceID, deviceName, now, map[string]interface{}{
				"share_state": "personal",
			}),
		}); err != nil {
			respondInternalError(w, err)
			return
		}
		if shareToTeam {
			teamPath := pathpkg.Join(localDocumentTeamRoot, strings.TrimPrefix(strings.TrimPrefix(uploaded.HubPath, destinationRoot), "/"))
			if _, err := s.FileTreeService.WriteEntry(ctx, teamTarget.UserID, teamPath, content, "text/markdown", models.FileTreeWriteOptions{
				Kind:          "team_document",
				MinTrustLevel: models.TrustLevelWork,
				Metadata: localDocumentUploadMetadata(uploaded, sourceDeviceID, deviceName, now, map[string]interface{}{
					"share_state":          "team",
					"personal_source_path": uploaded.HubPath,
				}),
			}); err != nil {
				respondInternalError(w, err)
				return
			}
			uploaded.TeamPath = teamPath
		}
		resp.Files = append(resp.Files, uploaded)
		publicFiles = append(publicFiles, localDocumentPublicShareFile{
			Title:     uploaded.Title,
			HubPath:   uploaded.HubPath,
			Content:   content,
			SHA1:      uploaded.SHA1,
			SizeBytes: uploaded.SizeBytes,
		})
	}
	if len(resp.Files) == 0 {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "no markdown files were uploaded")
		return
	}

	indexPath := pathpkg.Join(destinationRoot, "index.md")
	evolutionPath := pathpkg.Join(destinationRoot, "evolution.md")
	indexContent := renderLocalDocumentLibraryIndex(resp)
	evolutionContent := renderLocalDocumentEvolutionPlaybook(resp)
	wiki := buildLocalDocumentWikiArtifacts(resp)
	if _, err := s.FileTreeService.WriteEntry(ctx, userID, indexPath, indexContent, "text/markdown", models.FileTreeWriteOptions{
		Kind:          "project_file",
		MinTrustLevel: models.TrustLevelWork,
		Metadata: map[string]interface{}{
			"source":               "local-document-library",
			"source_kind":          "document_library_index",
			"generated_at":         resp.GeneratedAt,
			"sync_channel":         "vola-cloud",
			"exclude_from_git":     true,
			"portable_copy":        true,
			"portable_read_policy": "hub_only",
		},
	}); err != nil {
		respondInternalError(w, err)
		return
	}
	if _, err := s.FileTreeService.WriteEntry(ctx, userID, evolutionPath, evolutionContent, "text/markdown", models.FileTreeWriteOptions{
		Kind:          "project_file",
		MinTrustLevel: models.TrustLevelWork,
		Metadata: map[string]interface{}{
			"source":               "local-document-library",
			"source_kind":          "document_library_evolution",
			"generated_at":         resp.GeneratedAt,
			"sync_channel":         "vola-cloud",
			"exclude_from_git":     true,
			"portable_copy":        true,
			"portable_read_policy": "hub_only",
		},
	}); err != nil {
		respondInternalError(w, err)
		return
	}
	resp.IndexPath = indexPath
	resp.EvolutionPath = evolutionPath
	resp.WikiRootPath = wiki.RootPath
	resp.WikiIndexPath = wiki.IndexPath
	resp.WikiLogPath = wiki.LogPath
	resp.WikiReadmePath = wiki.ReadmePath
	for i := range resp.Files {
		for _, item := range wiki.Items {
			if item.SourcePath == resp.Files[i].SourcePath {
				resp.Files[i].IndexSourcePath = item.SourceDocPath
				resp.Files[i].IndexDocPath = item.ProjectDocPath
				break
			}
		}
	}
	for _, generated := range wiki.Files {
		content := generated.Content
		if generated.Path == resp.WikiLogPath {
			content, err = s.appendLocalDocumentWikiLog(ctx, userID, generated.Path, generated.Content)
			if err != nil {
				respondInternalError(w, err)
				return
			}
		}
		if _, err := s.FileTreeService.WriteEntry(ctx, userID, generated.Path, content, "text/markdown", models.FileTreeWriteOptions{
			Kind:          "project_file",
			MinTrustLevel: models.TrustLevelWork,
			Metadata: map[string]interface{}{
				"source":               "local-document-library",
				"source_kind":          generated.Kind,
				"generated_at":         resp.GeneratedAt,
				"document_role":        "derived_index",
				"sync_channel":         "vola-cloud",
				"exclude_from_git":     true,
				"portable_copy":        true,
				"portable_read_policy": "hub_only",
			},
		}); err != nil {
			respondInternalError(w, err)
			return
		}
	}
	if shareToTeam {
		for _, teamDoc := range []struct {
			path    string
			content string
			kind    string
		}{
			{path: pathpkg.Join(localDocumentTeamRoot, "index.md"), content: indexContent, kind: "team_document_index"},
			{path: pathpkg.Join(localDocumentTeamRoot, "evolution.md"), content: evolutionContent, kind: "team_document_evolution"},
		} {
			if _, err := s.FileTreeService.WriteEntry(ctx, teamTarget.UserID, teamDoc.path, teamDoc.content, "text/markdown", models.FileTreeWriteOptions{
				Kind:          "team_document",
				MinTrustLevel: models.TrustLevelWork,
				Metadata: map[string]interface{}{
					"source":                "local-document-library",
					"source_kind":           teamDoc.kind,
					"generated_at":          resp.GeneratedAt,
					"personal_source_index": indexPath,
					"team_id":               resp.TeamID,
				},
			}); err != nil {
				respondInternalError(w, err)
				return
			}
		}
	}

	if req.CreatePublicShare {
		share, err := s.createLocalDocumentPublicShare(r, userID, req.ShareTitle, req.ExpiresInDays, publicFiles)
		if err != nil {
			respondInternalError(w, err)
			return
		}
		resp.PublicShare = share
	}
	resp.CodexPrompt = buildLocalDocumentLibraryCodexPrompt(resp)
	resp.ThinkingPrompt = buildLocalDocumentThinkingPrompt(resp)
	respondOKWithLocalGitSync(w, resp, s.syncLocalGitMirror(r.Context(), userID))
}

func (s *Server) handleLocalDocumentReadStatus(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local document read status is only available in local mode")
		return
	}
	if s.FileTreeService == nil {
		respondNotConfigured(w, "file tree service")
		return
	}
	userID, ok := userIDFromCtx(r.Context())
	if !ok {
		respondUnauthorized(w)
		return
	}
	pathValue := strings.TrimSpace(r.URL.Query().Get("path"))
	if pathValue == "" {
		respondValidationError(w, "path", "path is required")
		return
	}
	status, err := s.buildLocalDocumentReadStatus(r.Context(), userID, pathValue)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	respondOK(w, status)
}

func (s *Server) handleLocalDocumentPreview(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local document preview is only available in local mode")
		return
	}
	pathValue := strings.TrimSpace(r.URL.Query().Get("path"))
	if pathValue == "" {
		respondValidationError(w, "path", "path is required")
		return
	}
	preview, err := buildLocalDocumentPreview(pathValue)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	respondOK(w, preview)
}

func buildLocalDocumentPreview(rawPath string) (*localDocumentPreviewResponse, error) {
	resolved, err := resolveLocalLibraryRoots([]string{rawPath})
	if err != nil {
		return nil, err
	}
	if len(resolved) == 0 {
		return nil, fmt.Errorf("path is required")
	}
	pathValue := resolved[0]
	if reason := localLibraryRootScanSkipReason(pathValue); reason != "" {
		return nil, fmt.Errorf("preview skipped: %s", reason)
	}
	if !isMarkdownFilename(filepath.Base(pathValue)) {
		return nil, fmt.Errorf("only Markdown files can be previewed")
	}
	if isSensitiveLocalMarkdownPath(pathValue) {
		return nil, fmt.Errorf("sensitive-looking Markdown files are not previewed automatically")
	}
	if hasSymlink, err := localPathHasSymlinkComponent(pathValue); err != nil {
		return nil, err
	} else if hasSymlink {
		return nil, fmt.Errorf("symlinked files are not previewed automatically")
	}
	info, err := os.Stat(pathValue)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("path is a directory")
	}
	data, err := readFilePrefix(pathValue, maxLocalDocumentPreviewBytes+1)
	if err != nil {
		return nil, err
	}
	truncated := int64(len(data)) > maxLocalDocumentPreviewBytes || info.Size() > maxLocalDocumentPreviewBytes
	if int64(len(data)) > maxLocalDocumentPreviewBytes {
		data = data[:maxLocalDocumentPreviewBytes]
	}
	if !utf8.Valid(data) {
		data = []byte(strings.ToValidUTF8(string(data), ""))
	}
	text := string(data)
	title, headings := extractMarkdownTitleAndHeadings(text)
	headingItems, headingTexts := extractKnowledgeHeadings(text)
	if title == "" {
		title = markdownTitleFromFilename(pathValue)
	}
	if len(headingTexts) > 0 {
		headings = headingTexts
	}
	return &localDocumentPreviewResponse{
		Version:            localDocumentLibraryVersion,
		GeneratedAt:        time.Now().UTC().Format(time.RFC3339),
		Path:               pathValue,
		Title:              title,
		SourceMode:         "original",
		Content:            text,
		Excerpt:            localLibrarySnippet(firstMarkdownParagraphOrText(text)),
		Headings:           headings,
		HeadingItems:       headingItems,
		SizeBytes:          info.Size(),
		UpdatedAt:          info.ModTime().UTC().Format(time.RFC3339),
		Truncated:          truncated,
		SensitiveCandidate: isSensitiveLocalMarkdownPath(pathValue),
	}, nil
}

func localPathHasSymlinkComponent(pathValue string) (bool, error) {
	clean := filepath.Clean(pathValue)
	if !filepath.IsAbs(clean) {
		return false, fmt.Errorf("path must be absolute")
	}
	volume := filepath.VolumeName(clean)
	rest := strings.TrimPrefix(clean, volume)
	parts := strings.Split(strings.Trim(rest, string(filepath.Separator)), string(filepath.Separator))
	current := volume + string(filepath.Separator)
	for _, part := range parts {
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return false, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return true, nil
		}
	}
	return false, nil
}

func (s *Server) buildLocalDocumentReadStatus(ctx context.Context, userID uuid.UUID, pathValue string) (*localDocumentReadStatusResponse, error) {
	publicPath := hubpath.NormalizePublic(pathValue)
	entry, err := s.FileTreeService.Read(ctx, userID, publicPath, models.TrustLevelFull)
	if err != nil {
		return nil, err
	}
	meta := toStringInterfaceMap(entry.Metadata)
	originalPath := strings.TrimSpace(stringMetadataValue(meta, "original_path"))
	sourceOfTruth := strings.TrimSpace(stringMetadataValue(meta, "source_of_truth"))
	policy := strings.TrimSpace(stringMetadataValue(meta, "portable_read_policy"))
	projectName := strings.TrimSpace(stringMetadataValue(meta, "source_project"))
	projectPath := strings.TrimSpace(stringMetadataValue(meta, "source_project_path"))
	mode := "hub_only"
	message := "当前读的是 Vola Hub 副本。"
	originalExists := false
	if originalPath != "" {
		if info, statErr := os.Stat(originalPath); statErr == nil && !info.IsDir() {
			originalExists = true
		}
	}
	if originalExists && policy == "prefer_original_then_hub" {
		mode = "prefer_original"
		message = "当前电脑存在原始文件，建议优先读原文；缺失时再退回 Vola Hub 副本。"
	} else if originalPath != "" && policy == "prefer_original_then_hub" {
		mode = "hub_fallback"
		message = "当前电脑缺少原始文件路径，先读 Vola Hub 副本。"
	}
	resp := &localDocumentReadStatusResponse{
		Path:               publicPath,
		Title:              fileTitleFromEntry(entry),
		Mode:               mode,
		SourceOfTruth:      sourceOfTruth,
		PortableReadPolicy: policy,
		OriginalPath:       originalPath,
		HubPath:            publicPath,
		ProjectName:        projectName,
		ProjectPath:        projectPath,
		OriginalExists:     originalExists,
		HubExists:          true,
		Message:            message,
		Suggestions:        []localDocumentReadStatusSuggestion{},
	}
	if !originalExists && originalPath != "" {
		trackedRoots, trackedErr := s.loadLocalLibraryTrackedRoots(ctx, userID)
		if trackedErr == nil {
			resp.Suggestions = suggestTrackedRootsForMissingDocument(trackedRoots, projectName, projectPath, originalPath)
		}
	}
	return resp, nil
}

func suggestTrackedRootsForMissingDocument(roots []localLibraryTrackedRoot, projectName, projectPath, originalPath string) []localDocumentReadStatusSuggestion {
	projectName = strings.TrimSpace(projectName)
	projectBase := strings.ToLower(strings.TrimSpace(filepath.Base(projectPath)))
	originalDirBase := strings.ToLower(strings.TrimSpace(filepath.Base(filepath.Dir(originalPath))))
	out := make([]localDocumentReadStatusSuggestion, 0, len(roots))
	for _, root := range roots {
		label := strings.TrimSpace(root.Label)
		if label == "" {
			label = filepath.Base(root.Path)
		}
		rootBase := strings.ToLower(filepath.Base(root.Path))
		score := 0
		reason := ""
		if projectName != "" && strings.EqualFold(label, projectName) {
			score += 3
			reason = "目录标签和原项目名一致"
		}
		if projectBase != "" && rootBase == projectBase {
			score += 2
			if reason == "" {
				reason = "目录名和原项目根目录一致"
			}
		}
		if originalDirBase != "" && rootBase == originalDirBase {
			score += 1
			if reason == "" {
				reason = "目录名和原文所在目录接近"
			}
		}
		if score <= 0 {
			continue
		}
		out = append(out, localDocumentReadStatusSuggestion{
			Path:        root.Path,
			Label:       label,
			Reason:      reason,
			ProjectName: projectName,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Reason != out[j].Reason {
			return out[i].Reason < out[j].Reason
		}
		return out[i].Path < out[j].Path
	})
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

func toStringInterfaceMap(value interface{}) map[string]interface{} {
	if value == nil {
		return map[string]interface{}{}
	}
	if typed, ok := value.(map[string]interface{}); ok && typed != nil {
		return typed
	}
	return map[string]interface{}{}
}

func stringMetadataValue(meta map[string]interface{}, key string) string {
	value, _ := meta[key].(string)
	return value
}

func fileTitleFromEntry(entry *models.FileTreeEntry) string {
	if entry == nil {
		return ""
	}
	if title, ok := entry.Metadata["title"].(string); ok && strings.TrimSpace(title) != "" {
		return strings.TrimSpace(title)
	}
	return markdownTitleFromFilename(entry.Path)
}

func runLocalLibraryScan(ctx context.Context, roots []string, maxMarkdown, maxProjects int) (*localLibraryScanResponse, error) {
	rootConfigs, err := localLibraryScanRootConfigsFromPaths(roots)
	if err != nil {
		return nil, err
	}
	return runLocalLibraryScanWithRootConfigs(ctx, rootConfigs, false, maxMarkdown, maxProjects)
}

func runLocalLibraryScanWithRootConfigs(ctx context.Context, rootConfigs []localLibraryScanRootConfig, useDefaultRoots bool, maxMarkdown, maxProjects int) (*localLibraryScanResponse, error) {
	if useDefaultRoots {
		var err error
		rootConfigs, err = localLibraryScanRootConfigsFromPaths(nil)
		if err != nil {
			return nil, err
		}
	}
	scanner := localLibraryScanner{
		maxMarkdown: maxMarkdown,
		maxProjects: maxProjects,
	}
	return scanner.scan(ctx, rootConfigs)
}

func (s localLibraryScanner) scan(ctx context.Context, rootConfigs []localLibraryScanRootConfig) (*localLibraryScanResponse, error) {
	warnings := []string{}
	if s.maxMarkdown <= 0 {
		s.maxMarkdown = defaultLocalLibraryMaxMarkdown
	} else if s.maxMarkdown > hardLocalLibraryMaxMarkdown {
		warnings = append(warnings, fmt.Sprintf("Markdown result limit reduced from %d to %d to keep the desktop app responsive.", s.maxMarkdown, hardLocalLibraryMaxMarkdown))
		s.maxMarkdown = hardLocalLibraryMaxMarkdown
	}
	if s.maxProjects <= 0 {
		s.maxProjects = defaultLocalLibraryMaxProjects
	} else if s.maxProjects > hardLocalLibraryMaxProjects {
		warnings = append(warnings, fmt.Sprintf("Project result limit reduced from %d to %d to keep the desktop app responsive.", s.maxProjects, hardLocalLibraryMaxProjects))
		s.maxProjects = hardLocalLibraryMaxProjects
	}
	requestedRoots := len(rootConfigs)
	if len(rootConfigs) > hardLocalLibraryMaxRoots {
		responseRootLimitWarning := fmt.Sprintf("Scan root count reduced from %d to %d to keep the desktop app responsive.", len(rootConfigs), hardLocalLibraryMaxRoots)
		warnings = append(warnings, responseRootLimitWarning)
		rootConfigs = rootConfigs[:hardLocalLibraryMaxRoots]
	}
	response := &localLibraryScanResponse{
		Version:     localLibraryVersion,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Roots:       make([]localLibraryRoot, 0, len(rootConfigs)),
		Projects:    []localLibraryProjectCandidate{},
		Markdown:    []localLibraryMarkdownCandidate{},
		Warnings:    warnings,
	}
	response.Stats.RootsRequested = requestedRoots

	projectMap := map[string]*localLibraryProjectCandidate{}
	var markdown []localLibraryMarkdownCandidate
	markdownCollectLimit := max(s.maxMarkdown*2, s.maxMarkdown)
	totalEntries := 0

	for _, rootConfig := range rootConfigs {
		root := rootConfig.Path
		rootStatus := localLibraryRoot{Path: root}
		if reason := localLibraryRootScanSkipReason(root); reason != "" {
			rootStatus.Exists = true
			rootStatus.Error = reason
			response.Roots = append(response.Roots, rootStatus)
			response.Warnings = append(response.Warnings, fmt.Sprintf("Skipped %s: %s", root, reason))
			continue
		}
		info, err := os.Stat(root)
		if err != nil {
			rootStatus.Exists = false
			rootStatus.Error = err.Error()
			response.Roots = append(response.Roots, rootStatus)
			continue
		}
		if !info.IsDir() {
			rootStatus.Exists = true
			rootStatus.Error = "not a directory"
			response.Roots = append(response.Roots, rootStatus)
			continue
		}
		rootStatus.Exists = true
		rootStatus.Scanned = true
		rootIndex := len(response.Roots)
		response.Roots = append(response.Roots, rootStatus)
		response.Stats.RootsScanned++
		entriesInRoot := 0

		err = filepath.WalkDir(root, func(pathValue string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				response.Warnings = append(response.Warnings, fmt.Sprintf("%s: %v", pathValue, walkErr))
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if pathValue != root && localLibraryPathMatchesExclude(root, pathValue, d.Name(), rootConfig.ExcludePatterns) {
				if d.IsDir() {
					response.Stats.DirsSkipped++
					return filepath.SkipDir
				}
				return nil
			}
			entriesInRoot++
			totalEntries++
			if entriesInRoot > hardLocalLibraryMaxEntriesPerRoot {
				response.Warnings = append(response.Warnings, fmt.Sprintf("Stopped scanning %s after %d filesystem entries. Choose a narrower project folder.", root, hardLocalLibraryMaxEntriesPerRoot))
				return errLocalLibraryScanBudgetReached
			}
			if totalEntries > hardLocalLibraryMaxEntriesTotal {
				response.Warnings = append(response.Warnings, fmt.Sprintf("Stopped local Markdown scanning after %d filesystem entries. Choose fewer project folders.", hardLocalLibraryMaxEntriesTotal))
				return errLocalLibraryTotalScanBudgetReached
			}
			if d.IsDir() {
				if pathValue != root && shouldSkipLocalLibraryDir(pathValue, d.Name()) {
					response.Stats.DirsSkipped++
					return filepath.SkipDir
				}
				if candidate := inspectLocalProjectCandidate(pathValue); candidate != nil {
					existing := projectMap[candidate.Path]
					if existing == nil || candidate.Score > existing.Score {
						projectMap[candidate.Path] = candidate
					}
				}
				return nil
			}
			response.Stats.FilesScanned++
			if !isMarkdownFilename(d.Name()) {
				return nil
			}
			response.Stats.MarkdownFound++
			if isSensitiveLocalMarkdownPath(pathValue) {
				response.Stats.SensitiveFiles++
			}
			if len(markdown) >= markdownCollectLimit {
				return nil
			}
			candidate, err := inspectLocalMarkdown(pathValue)
			if err != nil {
				response.Warnings = append(response.Warnings, fmt.Sprintf("%s: %v", pathValue, err))
				return nil
			}
			markdown = append(markdown, candidate)
			return nil
		})
		if err != nil {
			if errors.Is(err, errLocalLibraryScanBudgetReached) {
				response.Roots[rootIndex].Error = "stopped after local scan safety limit"
				continue
			}
			if errors.Is(err, errLocalLibraryTotalScanBudgetReached) {
				response.Roots[rootIndex].Error = "stopped after total local scan safety limit"
				break
			}
			return nil, err
		}
	}

	projects := make([]localLibraryProjectCandidate, 0, len(projectMap))
	for _, project := range projectMap {
		if project.Score < 4 {
			continue
		}
		projects = append(projects, *project)
	}
	sortLocalProjects(projects)
	linkMarkdownToProjects(markdown, projects)
	sortLocalMarkdown(markdown)

	projectCounts := map[string]int{}
	for _, doc := range markdown {
		if doc.ProjectPath != "" {
			projectCounts[doc.ProjectPath]++
		}
	}
	for i := range projects {
		projects[i].MarkdownCount = projectCounts[projects[i].Path]
	}
	sortLocalProjects(projects)

	response.Stats.ProjectsFound = len(projects)
	if len(projects) > s.maxProjects {
		response.Projects = append(response.Projects, projects[:s.maxProjects]...)
	} else {
		response.Projects = append(response.Projects, projects...)
	}
	response.Stats.ProjectsShown = len(response.Projects)
	if len(markdown) > s.maxMarkdown {
		response.Markdown = append(response.Markdown, markdown[:s.maxMarkdown]...)
	} else {
		response.Markdown = append(response.Markdown, markdown...)
	}
	response.Stats.MarkdownShown = len(response.Markdown)
	if response.Stats.MarkdownFound > response.Stats.MarkdownShown {
		response.Warnings = append(response.Warnings, fmt.Sprintf("Found %d Markdown files; showing %d. Narrow the scan roots or search terms before saving a document pack.", response.Stats.MarkdownFound, response.Stats.MarkdownShown))
	}
	if response.Stats.ProjectsFound > response.Stats.ProjectsShown {
		response.Warnings = append(response.Warnings, fmt.Sprintf("Found %d project candidates; showing %d.", response.Stats.ProjectsFound, response.Stats.ProjectsShown))
	}
	return response, nil
}

func resolveLocalLibraryRoots(roots []string) ([]string, error) {
	if len(roots) == 0 {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		roots = []string{
			filepath.Join(home, ".agents", "skills"),
			filepath.Join(home, ".codex", "skills"),
			filepath.Join(home, ".codex", "rules"),
			filepath.Join(home, ".codex", "memories"),
			filepath.Join(home, ".codex", "memories_extensions"),
			filepath.Join(home, ".codex", "plugins", "cache"),
		}
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(roots))
	for _, raw := range roots {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.HasPrefix(raw, "~") {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			raw = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(raw, "~"), string(filepath.Separator)))
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			return nil, err
		}
		abs = filepath.Clean(abs)
		if !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("at least one root is required")
	}
	sort.Strings(out)
	return out, nil
}

func localLibraryRootScanSkipReason(pathValue string) string {
	clean := filepath.Clean(pathValue)
	if clean == "." || clean == string(filepath.Separator) {
		return "the whole filesystem is not a valid scan root"
	}
	if clean == filepath.Clean("/Applications") || clean == filepath.Clean("/System") || clean == filepath.Clean("/Library") || clean == filepath.Clean("/Network") || clean == filepath.Clean("/Volumes") {
		return "system or application folders are not scanned automatically"
	}
	if isLocalLibraryToolRoot(clean) {
		return ""
	}
	if reason := localLibraryProtectedRootReason(clean); reason != "" {
		return reason
	}
	if isWithinLocalLibraryHomeContainer(clean, []string{"Desktop", "Documents", "Downloads"}) {
		return "automatic scanning skips folders under Desktop, Documents, and Downloads; choose a non-protected project folder"
	}
	return ""
}

func localLibraryProtectedRootReason(pathValue string) string {
	clean := filepath.Clean(pathValue)
	for _, protected := range []string{
		filepath.Clean("/Applications"),
		filepath.Clean("/System"),
		filepath.Clean("/Library"),
		filepath.Clean("/Network"),
		filepath.Clean("/Volumes"),
	} {
		if pathIsWithin(clean, protected) {
			return "system or application folders are not scanned automatically"
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	home = filepath.Clean(home)
	if clean == home {
		return "the home folder is too broad for automatic scanning"
	}
	for _, name := range []string{"Music", "Pictures", "Movies", "Library", "Applications"} {
		protected := filepath.Join(home, name)
		if clean == protected || pathIsWithin(clean, protected) {
			return fmt.Sprintf("%s is a macOS protected media or app folder", protected)
		}
	}
	for _, name := range []string{"Desktop", "Documents", "Downloads"} {
		protected := filepath.Join(home, name)
		if clean == protected {
			return "automatic scanning skips Desktop, Documents, and Downloads"
		}
	}
	return ""
}

func isLocalLibraryToolRoot(pathValue string) bool {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return false
	}
	clean := filepath.Clean(pathValue)
	for _, allowed := range []string{
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".codex", "skills"),
		filepath.Join(home, ".codex", "rules"),
		filepath.Join(home, ".codex", "memories"),
		filepath.Join(home, ".codex", "memories_extensions"),
		filepath.Join(home, ".codex", "plugins", "cache"),
	} {
		if clean == filepath.Clean(allowed) || pathIsWithin(clean, filepath.Clean(allowed)) {
			return true
		}
	}
	return false
}

func isWithinLocalLibraryHomeContainer(pathValue string, names []string) bool {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return false
	}
	clean := filepath.Clean(pathValue)
	for _, name := range names {
		container := filepath.Join(home, name)
		if pathIsWithin(clean, container) && clean != filepath.Clean(container) {
			return true
		}
	}
	return false
}

func shouldSkipLocalLibraryDir(pathValue, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	lower := strings.ToLower(name)
	skipNames := map[string]bool{
		".git": true, ".hg": true, ".svn": true, ".idea": true, ".vscode": true,
		"node_modules": true, "dist": true, "build": true, "target": true, "out": true,
		".next": true, ".nuxt": true, ".codegraph": true, ".venv": true, "venv": true,
		"__pycache__": true, "pods": true, "deriveddata": true, "coverage": true,
		"unpackage": true, ".playwright-mcp": true, "music": true, "pictures": true,
		"movies": true, "photos library.photoslibrary": true,
	}
	if skipNames[lower] {
		return true
	}
	if strings.HasSuffix(lower, ".photoslibrary") || localLibraryProtectedRootReason(pathValue) != "" {
		return true
	}
	clean := filepath.ToSlash(strings.ToLower(pathValue))
	return strings.Contains(clean, "/node_modules/") || strings.Contains(clean, "/.git/")
}

func localLibraryPathMatchesExclude(root, pathValue, name string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	rel, err := filepath.Rel(root, pathValue)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || rel == "" {
		return false
	}
	name = strings.TrimSpace(name)
	for _, pattern := range patterns {
		pattern = filepath.ToSlash(strings.TrimSpace(pattern))
		pattern = strings.Trim(pattern, "/")
		if pattern == "" {
			continue
		}
		if !strings.Contains(pattern, "/") {
			if matched, _ := pathpkg.Match(pattern, name); matched {
				return true
			}
			if pattern == name {
				return true
			}
			continue
		}
		if strings.HasSuffix(pattern, "/**") {
			base := strings.TrimSuffix(pattern, "/**")
			if rel == base || strings.HasPrefix(rel, base+"/") {
				return true
			}
		}
		if matched, _ := pathpkg.Match(pattern, rel); matched {
			return true
		}
		if pattern == rel {
			return true
		}
	}
	return false
}

func inspectLocalProjectCandidate(dir string) *localLibraryProjectCandidate {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	markers := []string{}
	reasons := []string{}
	score := 0
	hasGit := false
	hasDocs := false
	for _, entry := range entries {
		name := entry.Name()
		lower := strings.ToLower(name)
		switch lower {
		case ".git":
			if entry.IsDir() {
				hasGit = true
				score += 3
				reasons = append(reasons, "git repository")
			}
		case "docs":
			if entry.IsDir() {
				hasDocs = true
			}
		case "package.json", "go.mod", "cargo.toml", "pyproject.toml", "pom.xml", "build.gradle", "settings.gradle", "composer.json", "gemfile":
			markers = append(markers, name)
			score += 6
		case "dockerfile", "docker-compose.yml", "docker-compose.yaml":
			markers = append(markers, name)
			score += 4
		case "pages.json", "project.config.json", "vite.config.ts", "vite.config.js", "next.config.js", "next.config.mjs", "nuxt.config.ts":
			markers = append(markers, name)
			score += 4
		case "agents.md", "readme.md":
			markers = append(markers, name)
			score += 2
		}
	}
	if len(markers) == 0 && !hasGit {
		return nil
	}
	if hasDocs {
		score += 1
		reasons = append(reasons, "docs directory")
	}
	if isLikelyDependencyPath(dir) {
		score -= 5
		reasons = append(reasons, "dependency-like path")
	}
	if len(markers) > 0 {
		reasons = append(reasons, "project markers")
	}
	info, _ := os.Stat(dir)
	updatedAt := ""
	if info != nil {
		updatedAt = info.ModTime().UTC().Format(time.RFC3339)
	}
	return &localLibraryProjectCandidate{
		Name:      filepath.Base(dir),
		Path:      dir,
		Score:     score,
		Markers:   compactLocalLibraryStrings(markers, 12),
		Reasons:   compactLocalLibraryStrings(reasons, 6),
		UpdatedAt: updatedAt,
	}
}

func inspectLocalMarkdown(pathValue string) (localLibraryMarkdownCandidate, error) {
	info, err := os.Stat(pathValue)
	if err != nil {
		return localLibraryMarkdownCandidate{}, err
	}
	sensitive := isSensitiveLocalMarkdownPath(pathValue)
	doc := localLibraryMarkdownCandidate{
		Title:              markdownTitleFromFilename(pathValue),
		Path:               pathValue,
		Category:           "project-note",
		SensitiveCandidate: sensitive,
		SizeBytes:          info.Size(),
		UpdatedAt:          info.ModTime().UTC().Format(time.RFC3339),
	}
	if sensitive {
		doc.Category = "sensitive-metadata"
		doc.Score = scoreLocalMarkdown(doc)
		return doc, nil
	}
	data, err := readFilePrefix(pathValue, maxMarkdownReadBytes)
	if err != nil {
		return localLibraryMarkdownCandidate{}, err
	}
	text := string(data)
	title, headings := extractMarkdownTitleAndHeadings(text)
	if title != "" {
		doc.Title = title
	}
	doc.Headings = headings
	doc.Excerpt = localLibrarySnippet(firstMarkdownParagraphOrText(text))
	doc.Category, doc.GenericCandidate = classifyLocalMarkdown(pathValue, doc.Title, text)
	doc.Score = scoreLocalMarkdown(doc)
	return doc, nil
}

func readFilePrefix(pathValue string, limit int64) ([]byte, error) {
	file, err := os.Open(pathValue)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit))
}

func isMarkdownFilename(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".mdx")
}

func isLikelyDependencyPath(pathValue string) bool {
	clean := filepath.ToSlash(strings.ToLower(pathValue))
	return strings.Contains(clean, "/node_modules/") ||
		strings.Contains(clean, "/uni_modules/") ||
		strings.Contains(clean, "/vendor/") ||
		strings.Contains(clean, "/pods/")
}

func isSensitiveLocalMarkdownPath(pathValue string) bool {
	lower := strings.ToLower(filepath.ToSlash(pathValue))
	keywords := []string{"secret", "token", "credential", "password", "passwd", "api-key", "apikey", "recovery", "账号", "密码", "密钥", "授权", "凭证"}
	for _, keyword := range keywords {
		if strings.Contains(lower, strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

func extractMarkdownTitleAndHeadings(text string) (string, []string) {
	headings := []string{}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "#") {
			continue
		}
		heading := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
		if heading == "" {
			continue
		}
		headings = append(headings, heading)
		if len(headings) >= 6 {
			break
		}
	}
	title := ""
	if len(headings) > 0 {
		title = headings[0]
	}
	return title, headings
}

func markdownTitleFromFilename(pathValue string) string {
	name := filepath.Base(pathValue)
	ext := filepath.Ext(name)
	name = strings.TrimSuffix(name, ext)
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")
	return strings.TrimSpace(name)
}

func firstMarkdownParagraphOrText(text string) string {
	lines := strings.Split(text, "\n")
	parts := []string{}
	started := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			if started {
				break
			}
			continue
		}
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "```") || strings.HasPrefix(line, "---") {
			if started {
				break
			}
			continue
		}
		started = true
		parts = append(parts, line)
		if len(strings.Join(parts, " ")) > 260 {
			break
		}
	}
	return strings.Join(parts, " ")
}

func classifyLocalMarkdown(pathValue, title, text string) (string, bool) {
	haystack := strings.ToLower(filepath.ToSlash(pathValue) + " " + title + " " + firstNRunes(text, 2000))
	base := strings.ToLower(filepath.Base(pathValue))
	cleanPath := strings.ToLower(filepath.ToSlash(pathValue))
	if base == "skill.md" {
		return "skill", true
	}
	if base == "agents.md" {
		return "agent-instructions", true
	}
	if strings.Contains(cleanPath, "/.codex/") || strings.Contains(cleanPath, "/.agents/skills/") {
		return "codex-note", false
	}
	genericTerms := []string{
		"方案", "指南", "规范", "调研", "验收", "部署", "迁移", "备份", "恢复", "排查", "清单",
		"guide", "playbook", "runbook", "checklist", "best practice", "research", "deployment", "deploy", "docker", "backup", "restore",
	}
	for _, term := range genericTerms {
		if strings.Contains(haystack, strings.ToLower(term)) {
			return "general-playbook", true
		}
	}
	if strings.Contains(haystack, "/course") || strings.Contains(haystack, "课程") || strings.Contains(haystack, "学习") {
		return "learning-note", false
	}
	return "project-note", false
}

func scoreLocalMarkdown(doc localLibraryMarkdownCandidate) int {
	score := 0
	if doc.GenericCandidate {
		score += 20
	}
	if doc.ProjectPath != "" {
		score += 5
	}
	if len(doc.Headings) > 0 {
		score += 3
	}
	if doc.Excerpt != "" {
		score += 2
	}
	if doc.SensitiveCandidate {
		score -= 10
	}
	return score
}

func linkMarkdownToProjects(markdown []localLibraryMarkdownCandidate, projects []localLibraryProjectCandidate) {
	for i := range markdown {
		bestPath := ""
		bestName := ""
		for _, project := range projects {
			if !pathIsWithin(markdown[i].Path, project.Path) {
				continue
			}
			if len(project.Path) > len(bestPath) {
				bestPath = project.Path
				bestName = project.Name
			}
		}
		markdown[i].ProjectPath = bestPath
		markdown[i].ProjectName = bestName
		markdown[i].Score = scoreLocalMarkdown(markdown[i])
	}
}

func pathIsWithin(child, parent string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && rel != "..")
}

func sortLocalProjects(projects []localLibraryProjectCandidate) {
	sort.SliceStable(projects, func(i, j int) bool {
		if projects[i].Score != projects[j].Score {
			return projects[i].Score > projects[j].Score
		}
		if projects[i].MarkdownCount != projects[j].MarkdownCount {
			return projects[i].MarkdownCount > projects[j].MarkdownCount
		}
		return projects[i].Path < projects[j].Path
	})
}

func sortLocalMarkdown(markdown []localLibraryMarkdownCandidate) {
	sort.SliceStable(markdown, func(i, j int) bool {
		if markdown[i].Score != markdown[j].Score {
			return markdown[i].Score > markdown[j].Score
		}
		if markdown[i].UpdatedAt != markdown[j].UpdatedAt {
			return markdown[i].UpdatedAt > markdown[j].UpdatedAt
		}
		return markdown[i].Path < markdown[j].Path
	})
}

func compactLocalLibraryStrings(values []string, limit int) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func localLibrarySnippet(raw string) string {
	raw = strings.Join(strings.Fields(raw), " ")
	if len(raw) <= 240 {
		return raw
	}
	truncated := raw[:237]
	for !utf8.ValidString(truncated) && len(truncated) > 0 {
		truncated = truncated[:len(truncated)-1]
	}
	return strings.TrimSpace(truncated) + "..."
}

func firstNRunes(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	count := 0
	for idx := range text {
		if count >= limit {
			return text[:idx]
		}
		count++
	}
	return text
}

func renderLocalLibraryContext(scan *localLibraryScanResponse) string {
	var b strings.Builder
	b.WriteString("# Local Knowledge Index\n\n")
	b.WriteString("本地资料索引：记录 Codex、项目目录和 Markdown 路径，原文件不会被移动或改写。\n\n")
	b.WriteString(fmt.Sprintf("- Generated at: %s\n", scan.GeneratedAt))
	b.WriteString(fmt.Sprintf("- Roots scanned: %d / %d\n", scan.Stats.RootsScanned, scan.Stats.RootsRequested))
	b.WriteString(fmt.Sprintf("- Project candidates: %d\n", scan.Stats.ProjectsFound))
	b.WriteString(fmt.Sprintf("- Markdown files: %d\n", scan.Stats.MarkdownFound))
	b.WriteString(fmt.Sprintf("- Sensitive-looking Markdown files: %d\n\n", scan.Stats.SensitiveFiles))
	b.WriteString("## Scanned Roots\n\n")
	for _, root := range scan.Roots {
		status := "scanned"
		if !root.Exists {
			status = "missing"
		} else if !root.Scanned {
			status = "skipped"
		}
		b.WriteString(fmt.Sprintf("- `%s` - %s", root.Path, status))
		if root.Error != "" {
			b.WriteString(fmt.Sprintf(" (%s)", root.Error))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Fast Search Hints\n\n")
	b.WriteString("- Search this project for a customer name, product name, API name, cloud provider, deployment tool, or error keyword.\n")
	b.WriteString("- Open `project-index.md` when you need to find a repository or app folder.\n")
	b.WriteString("- Open `markdown-index.md` when you need a reusable plan, checklist, deployment note, or research record.\n\n")
	b.WriteString("- `skill`, `agent-instructions`, and `codex-note` rows usually come from Codex or agent configuration paths.\n\n")
	b.WriteString("## Top Project Candidates\n\n")
	b.WriteString("| Name | Score | Markdown | Path |\n| --- | ---: | ---: | --- |\n")
	for _, project := range firstLocalProjects(scan.Projects, 25) {
		b.WriteString(fmt.Sprintf("| %s | %d | %d | `%s` |\n", markdownTableCell(project.Name), project.Score, project.MarkdownCount, project.Path))
	}
	b.WriteString("\n## Top Markdown Candidates\n\n")
	b.WriteString("| Title | Category | Project | Path |\n| --- | --- | --- | --- |\n")
	for _, doc := range firstLocalMarkdown(scan.Markdown, 35) {
		project := doc.ProjectName
		if project == "" {
			project = "-"
		}
		b.WriteString(fmt.Sprintf("| %s | %s | %s | `%s` |\n", markdownTableCell(doc.Title), markdownTableCell(doc.Category), markdownTableCell(project), doc.Path))
	}
	return b.String()
}

func renderLocalLibraryProjectsMarkdown(scan *localLibraryScanResponse) string {
	var b strings.Builder
	b.WriteString("# Local Project Candidates\n\n")
	b.WriteString(fmt.Sprintf("Generated at: %s\n\n", scan.GeneratedAt))
	b.WriteString("| Name | Score | Markdown | Markers | Path |\n| --- | ---: | ---: | --- | --- |\n")
	for _, project := range scan.Projects {
		b.WriteString(fmt.Sprintf(
			"| %s | %d | %d | %s | `%s` |\n",
			markdownTableCell(project.Name),
			project.Score,
			project.MarkdownCount,
			markdownTableCell(strings.Join(project.Markers, ", ")),
			project.Path,
		))
	}
	return b.String()
}

func renderLocalLibraryMarkdown(scan *localLibraryScanResponse) string {
	var b strings.Builder
	b.WriteString("# Local Markdown Index\n\n")
	b.WriteString(fmt.Sprintf("Generated at: %s\n\n", scan.GeneratedAt))
	b.WriteString("| Title | Category | Project | Sensitive | Path |\n| --- | --- | --- | --- | --- |\n")
	for _, doc := range scan.Markdown {
		project := doc.ProjectName
		if project == "" {
			project = "-"
		}
		sensitive := "no"
		if doc.SensitiveCandidate {
			sensitive = "yes"
		}
		b.WriteString(fmt.Sprintf(
			"| %s | %s | %s | %s | `%s` |\n",
			markdownTableCell(doc.Title),
			markdownTableCell(doc.Category),
			markdownTableCell(project),
			sensitive,
			doc.Path,
		))
		if doc.Excerpt != "" {
			b.WriteString(fmt.Sprintf("<!-- %s -->\n", strings.ReplaceAll(doc.Excerpt, "--", "- -")))
		}
	}
	return b.String()
}

func firstLocalProjects(values []localLibraryProjectCandidate, limit int) []localLibraryProjectCandidate {
	if len(values) <= limit {
		return values
	}
	return values[:limit]
}

func firstLocalMarkdown(values []localLibraryMarkdownCandidate, limit int) []localLibraryMarkdownCandidate {
	if len(values) <= limit {
		return values
	}
	return values[:limit]
}

func markdownTableCell(value string) string {
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "|", "\\|")
	return strings.TrimSpace(value)
}

func localLibraryScannedRootPaths(roots []localLibraryRoot) []string {
	out := []string{}
	for _, root := range roots {
		if root.Scanned {
			out = append(out, root.Path)
		}
	}
	return out
}

func normalizeLocalDocumentDestinationRoot(raw string) (string, error) {
	root := strings.TrimSpace(raw)
	if root == "" {
		return localDocumentLibraryRoot, nil
	}
	root = hubpath.NormalizePublic(root)
	if root == "/" {
		return "", fmt.Errorf("destination root must be under /projects or /notes")
	}
	if !strings.HasPrefix(root, "/projects/") && !strings.HasPrefix(root, "/notes/") {
		return "", fmt.Errorf("destination root must be under /projects or /notes")
	}
	return strings.TrimSuffix(root, "/"), nil
}

func buildLocalDocumentUploadItem(ctx context.Context, rawPath, destinationRoot, deviceName string, now time.Time, allowSensitive bool) (localDocumentUploadedFile, string, string, error) {
	abs, err := filepath.Abs(strings.TrimSpace(rawPath))
	if err != nil {
		return localDocumentUploadedFile{}, "", "", err
	}
	abs = filepath.Clean(abs)
	if !isMarkdownFilename(filepath.Base(abs)) {
		return localDocumentUploadedFile{}, "", "", fmt.Errorf("only .md and .mdx files are supported")
	}
	if isSensitiveLocalMarkdownPath(abs) && !allowSensitive {
		return localDocumentUploadedFile{}, "", fmt.Sprintf("%s skipped because the path looks sensitive", abs), fmt.Errorf("sensitive-looking path requires allow_sensitive")
	}
	info, err := os.Stat(abs)
	if err != nil {
		return localDocumentUploadedFile{}, "", "", err
	}
	if info.IsDir() {
		return localDocumentUploadedFile{}, "", "", fmt.Errorf("path is a directory")
	}
	contentBytes, err := readLocalDocumentUploadFile(abs)
	if err != nil {
		return localDocumentUploadedFile{}, "", "", err
	}
	candidate, err := inspectLocalMarkdown(abs)
	if err != nil {
		return localDocumentUploadedFile{}, "", "", err
	}
	projectName, projectPath := inferLocalDocumentProject(abs)
	if projectName == "" {
		projectName = "unassigned"
	}
	hash := sha1.Sum(contentBytes)
	sum := hex.EncodeToString(hash[:])
	sha256Hash := sha256.Sum256(contentBytes)
	sha256Sum := hex.EncodeToString(sha256Hash[:])
	title := strings.TrimSpace(candidate.Title)
	if title == "" {
		title = markdownTitleFromFilename(abs)
	}
	gitStatus := inspectLocalKnowledgeGitStatus(ctx, abs)
	docSlug := localDocumentSlug(title, "document")
	projectSlug := localDocumentSlug(projectName, "project")
	targetPath := pathpkg.Join(destinationRoot, "sources", projectSlug, sum[:12]+"-"+docSlug+filepath.Ext(abs))
	if !strings.HasPrefix(targetPath, "/") {
		targetPath = "/" + targetPath
	}
	return localDocumentUploadedFile{
		Title:              title,
		SourcePath:         abs,
		HubPath:            targetPath,
		ProjectName:        projectName,
		ProjectPath:        projectPath,
		SizeBytes:          int64(len(contentBytes)),
		SHA1:               sum,
		SHA256:             sha256Sum,
		SensitiveCandidate: candidate.SensitiveCandidate,
		GitRoot:            gitStatus.GitRoot,
		GitRelativePath:    gitStatus.GitRelativePath,
		GitTracked:         gitStatus.GitTracked,
		GitIgnored:         gitStatus.GitIgnored,
		GitStaged:          gitStatus.GitStaged,
		GitWorktreeStatus:  gitStatus.GitWorktreeStatus,
		GitIndexStatus:     gitStatus.GitIndexStatus,
		GitError:           gitStatus.GitError,
	}, string(contentBytes), "", nil
}

func readLocalDocumentUploadFile(pathValue string) ([]byte, error) {
	file, err := os.Open(pathValue)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxLocalDocumentUploadBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxLocalDocumentUploadBytes {
		return nil, fmt.Errorf("file exceeds %d bytes", maxLocalDocumentUploadBytes)
	}
	return data, nil
}

func inferLocalDocumentProject(pathValue string) (string, string) {
	dir := filepath.Dir(pathValue)
	bestName := ""
	bestPath := ""
	for {
		candidate := inspectLocalProjectCandidate(dir)
		if candidate != nil && candidate.Score >= 4 {
			bestName = candidate.Name
			bestPath = candidate.Path
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir || parent == "." || parent == string(filepath.Separator) {
			break
		}
		dir = parent
	}
	return bestName, bestPath
}

func localDocumentSlug(value, fallback string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = fallback
	}
	if len(out) > 72 {
		out = strings.Trim(out[:72], "-")
	}
	if out == "" {
		return fallback
	}
	return out
}

func localDocumentUploadMetadata(item localDocumentUploadedFile, sourceDeviceID, deviceName string, now time.Time, extra map[string]interface{}) map[string]interface{} {
	meta := map[string]interface{}{
		"source":               "local-document-library",
		"source_kind":          "local_document_upload",
		"original_path":        item.SourcePath,
		"source_project":       item.ProjectName,
		"source_project_path":  item.ProjectPath,
		"device_name":          deviceName,
		"source_device_id":     sourceDeviceID,
		"sha1":                 item.SHA1,
		"sha256":               item.SHA256,
		"checksum":             "sha256:" + item.SHA256,
		"uploaded_at":          now.Format(time.RFC3339),
		"document_role":        "source",
		"sync_channel":         "vola-cloud",
		"exclude_from_git":     true,
		"source_of_truth":      "local_project",
		"portable_copy":        true,
		"portable_read_policy": "prefer_original_then_hub",
		"git_root":             item.GitRoot,
		"git_relative_path":    item.GitRelativePath,
		"git_tracked":          item.GitTracked,
		"git_ignored":          item.GitIgnored,
		"git_staged":           item.GitStaged,
		"git_worktree_status":  item.GitWorktreeStatus,
		"git_index_status":     item.GitIndexStatus,
		"git_error":            item.GitError,
	}
	for key, value := range extra {
		meta[key] = value
	}
	return meta
}

func localDocumentGitStateLabel(item localDocumentUploadedFile) string {
	if strings.TrimSpace(item.GitError) != "" {
		return "Git status unknown"
	}
	if strings.TrimSpace(item.GitRoot) == "" {
		return "Not in project Git"
	}
	if item.GitIgnored {
		return "Ignored by project Git"
	}
	if item.GitStaged {
		return "Staged in project Git"
	}
	if !item.GitTracked {
		return "Untracked in project Git"
	}
	if strings.TrimSpace(item.GitWorktreeStatus) != "" {
		return "Tracked with local changes"
	}
	return "Tracked by project Git"
}

func renderLocalDocumentLibraryIndex(resp localLibraryUploadResponse) string {
	var b strings.Builder
	b.WriteString("# Private Document Library\n\n")
	b.WriteString("这些 Markdown 已保存到 Vola Hub，适合跨电脑、跨 Agent 读取。原始本地文件不会被修改。\n\n")
	b.WriteString(fmt.Sprintf("- Generated at: %s\n", resp.GeneratedAt))
	b.WriteString(fmt.Sprintf("- Documents: %d\n", len(resp.Files)))
	if resp.TeamRoot != "" {
		b.WriteString(fmt.Sprintf("- Team copy root: `%s`\n", resp.TeamRoot))
	}
	if resp.PublicShare != nil {
		b.WriteString(fmt.Sprintf("- Public read-only snapshot: %s\n", resp.PublicShare.URL))
	}
	b.WriteString("\n## Documents\n\n")
	b.WriteString("| Title | Project | Git state | Hub path | Original path |\n| --- | --- | --- | --- | --- |\n")
	for _, file := range resp.Files {
		project := file.ProjectName
		if project == "" {
			project = "-"
		}
		b.WriteString(fmt.Sprintf(
			"| %s | %s | %s | `%s` | `%s` |\n",
			markdownTableCell(file.Title),
			markdownTableCell(project),
			markdownTableCell(localDocumentGitStateLabel(file)),
			file.HubPath,
			file.SourcePath,
		))
	}
	b.WriteString("\n## How to use with Codex\n\n")
	b.WriteString("- 同一台电脑优先读取 original path。\n")
	b.WriteString("- 换电脑或本地路径不存在时，读取 Hub path。\n")
	b.WriteString("- 每次使用前先看 `evolution.md`，只挑 3-5 个问题继续推进。\n")
	return b.String()
}

func (s *Server) appendLocalDocumentWikiLog(ctx context.Context, userID uuid.UUID, targetPath, newContent string) (string, error) {
	if s.FileTreeService == nil {
		return newContent, nil
	}
	entry, err := s.FileTreeService.Read(ctx, userID, targetPath, models.TrustLevelFull)
	if err != nil {
		if errors.Is(err, services.ErrEntryNotFound) {
			return newContent, nil
		}
		return "", err
	}
	current := strings.TrimSpace(entry.Content)
	incoming := strings.TrimSpace(newContent)
	if current == "" {
		return incoming + "\n", nil
	}
	if strings.HasPrefix(current, "# Document Library Log") && strings.HasPrefix(incoming, "# Document Library Log") {
		parts := strings.SplitN(incoming, "\n\n", 2)
		if len(parts) == 2 {
			return current + "\n\n" + strings.TrimSpace(parts[1]) + "\n", nil
		}
	}
	return current + "\n\n" + incoming + "\n", nil
}

type localDocumentWikiArtifacts struct {
	RootPath   string
	IndexPath  string
	LogPath    string
	ReadmePath string
	Files      []localDocumentGeneratedFile
	Items      []localDocumentWikiItem
}

type localDocumentGeneratedFile struct {
	Path    string
	Kind    string
	Content string
}

type localDocumentWikiItem struct {
	Title           string
	SourcePath      string
	HubPath         string
	SHA1            string
	ProjectName     string
	ProjectPath     string
	GitRoot         string
	GitRelativePath string
	GitState        string
	Category        string
	Summary         string
	SourceDocPath   string
	ProjectDocPath  string
}

func buildLocalDocumentWikiArtifacts(resp localLibraryUploadResponse) localDocumentWikiArtifacts {
	rootPath := pathpkg.Join(resp.DestinationRoot, ".vola", "index")
	items := make([]localDocumentWikiItem, 0, len(resp.Files))
	files := []localDocumentGeneratedFile{}
	projectBuckets := map[string][]localDocumentWikiItem{}
	projectOrder := []string{}
	for _, file := range resp.Files {
		projectName := strings.TrimSpace(file.ProjectName)
		if projectName == "" {
			projectName = "unassigned"
		}
		projectSlug := localDocumentSlug(projectName, "project")
		titleSlug := localDocumentSlug(file.Title, "document")
		uniqueSlug := titleSlug
		if len(file.SHA1) >= 8 {
			uniqueSlug = file.SHA1[:8] + "-" + titleSlug
		}
		summary := fmt.Sprintf("原文保留在 `%s`，Vola 副本保留在 `%s`。", file.SourcePath, file.HubPath)
		if strings.TrimSpace(file.ProjectPath) != "" {
			summary = fmt.Sprintf("%s 项目根目录：`%s`。", summary, file.ProjectPath)
		}
		sourceDocPath := pathpkg.Join(rootPath, "sources", projectSlug, uniqueSlug+".md")
		projectDocPath := pathpkg.Join(rootPath, "projects", projectSlug+".md")
		item := localDocumentWikiItem{
			Title:           file.Title,
			SourcePath:      file.SourcePath,
			HubPath:         file.HubPath,
			SHA1:            file.SHA1,
			ProjectName:     projectName,
			ProjectPath:     file.ProjectPath,
			GitRoot:         file.GitRoot,
			GitRelativePath: file.GitRelativePath,
			GitState:        localDocumentGitStateLabel(file),
			Category:        "source",
			Summary:         summary,
			SourceDocPath:   sourceDocPath,
			ProjectDocPath:  projectDocPath,
		}
		items = append(items, item)
		if _, ok := projectBuckets[projectSlug]; !ok {
			projectOrder = append(projectOrder, projectSlug)
		}
		projectBuckets[projectSlug] = append(projectBuckets[projectSlug], item)
		files = append(files, localDocumentGeneratedFile{
			Path:    sourceDocPath,
			Kind:    "document_library_wiki_source",
			Content: renderLocalDocumentWikiSource(item),
		})
	}
	sort.Strings(projectOrder)
	for _, projectSlug := range projectOrder {
		projectItems := projectBuckets[projectSlug]
		sort.SliceStable(projectItems, func(i, j int) bool {
			return projectItems[i].Title < projectItems[j].Title
		})
		files = append(files, localDocumentGeneratedFile{
			Path:    projectItems[0].ProjectDocPath,
			Kind:    "document_library_wiki_project",
			Content: renderLocalDocumentWikiProject(projectItems[0].ProjectName, projectItems),
		})
	}
	indexPath := pathpkg.Join(rootPath, "index.md")
	logPath := pathpkg.Join(rootPath, "log.md")
	readmePath := pathpkg.Join(rootPath, "README.md")
	files = append(files,
		localDocumentGeneratedFile{
			Path:    indexPath,
			Kind:    "document_library_wiki_index",
			Content: renderLocalDocumentWikiIndex(resp, items),
		},
		localDocumentGeneratedFile{
			Path:    logPath,
			Kind:    "document_library_wiki_log",
			Content: renderLocalDocumentWikiLog(resp, items),
		},
		localDocumentGeneratedFile{
			Path:    readmePath,
			Kind:    "document_library_wiki_readme",
			Content: renderLocalDocumentWikiReadme(resp, items),
		},
	)
	return localDocumentWikiArtifacts{
		RootPath:   rootPath,
		IndexPath:  indexPath,
		LogPath:    logPath,
		ReadmePath: readmePath,
		Files:      files,
		Items:      items,
	}
}

func renderLocalDocumentWikiSource(item localDocumentWikiItem) string {
	lines := []string{
		"# " + item.Title,
		"",
		"## Summary",
		"",
		item.Summary,
		"",
		"## Source",
		"",
		"- Original path: `" + item.SourcePath + "`",
		"- Vola Hub copy: `" + item.HubPath + "`",
		"- Project: `" + item.ProjectName + "`",
	}
	if strings.TrimSpace(item.ProjectPath) != "" {
		lines = append(lines, "- Project root: `"+item.ProjectPath+"`")
	}
	if strings.TrimSpace(item.GitRoot) != "" {
		lines = append(lines,
			"- Git root: `"+item.GitRoot+"`",
			"- Git path: `"+item.GitRelativePath+"`",
			"- Git state when saved: "+item.GitState,
		)
	} else {
		lines = append(lines, "- Git state when saved: "+item.GitState)
	}
	lines = append(lines,
		"",
		"## Links",
		"",
		"- Project page: [["+item.ProjectName+"]]",
		"- Library index: [[Document Library Index]]",
	)
	return strings.Join(lines, "\n") + "\n"
}

func renderLocalDocumentWikiProject(projectName string, items []localDocumentWikiItem) string {
	lines := []string{
		"# " + projectName,
		"",
		"## Sources",
		"",
	}
	for _, item := range items {
		lines = append(lines, "- [["+item.Title+"]]"+fmt.Sprintf(" (`%s`)", item.SourcePath))
	}
	lines = append(lines,
		"",
		"## Notes",
		"",
		"- 这里先保留来源清单，后续可以继续补 decisions、open questions、backlinks。",
	)
	return strings.Join(lines, "\n") + "\n"
}

func renderLocalDocumentWikiIndex(resp localLibraryUploadResponse, items []localDocumentWikiItem) string {
	projects := map[string]string{}
	for _, item := range items {
		projects[item.ProjectName] = item.ProjectDocPath
	}
	projectNames := make([]string, 0, len(projects))
	for name := range projects {
		projectNames = append(projectNames, name)
	}
	sort.Strings(projectNames)
	lines := []string{
		"# Document Library Index",
		"",
		"这是 Vola 生成的整理产物目录。原始 Markdown 不会被改写。",
		"",
		"## Projects",
		"",
	}
	for _, name := range projectNames {
		lines = append(lines, "- [["+name+"]]")
	}
	lines = append(lines,
		"",
		"## Sources",
		"",
	)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].ProjectName != items[j].ProjectName {
			return items[i].ProjectName < items[j].ProjectName
		}
		return items[i].Title < items[j].Title
	})
	for _, item := range items {
		lines = append(lines, "- [["+item.Title+"]]"+fmt.Sprintf(" (`%s`)", item.ProjectName))
	}
	lines = append(lines,
		"",
		"## Key files",
		"",
		"- `README.md` 说明这个目录怎么用。",
		"- `log.md` 记录每次整理做了什么。",
	)
	return strings.Join(lines, "\n") + "\n"
}

func renderLocalDocumentWikiLog(resp localLibraryUploadResponse, items []localDocumentWikiItem) string {
	lines := []string{
		"# Document Library Log",
		"",
		"## " + resp.GeneratedAt,
		"",
		fmt.Sprintf("- Imported %d Markdown files.", len(items)),
		fmt.Sprintf("- Destination root: `%s`", resp.DestinationRoot),
		fmt.Sprintf("- Wiki root: `%s`", pathpkg.Join(resp.DestinationRoot, ".vola", "index")),
		"- Next suggested action: pick 3-5 source docs and continue with decisions, open questions, and backlinks.",
		"",
		"### Sources",
		"",
	}
	for _, item := range items {
		lines = append(lines, "- [["+item.Title+"]] from `"+item.SourcePath+"`")
	}
	return strings.Join(lines, "\n") + "\n"
}

func renderLocalDocumentWikiReadme(resp localLibraryUploadResponse, items []localDocumentWikiItem) string {
	lines := []string{
		"# Local Document Wiki",
		"",
		"这个目录是 Vola 为本地项目文档生成的整理产物。",
		"",
		"## What is here",
		"",
		"- `index.md`：项目和来源总目录。",
		"- `log.md`：每次整理记录。",
		"- `sources/`：每篇原始文档的整理卡片。",
		"- `projects/`：按项目聚合的入口页。",
		"",
		"## Rules",
		"",
		"- 原始 Markdown 继续留在本地项目目录。",
		"- Vola Hub 保留副本，方便跨电脑继续读。",
		"- 这里的页面用于整理、链接和后续迭代，不替代原文。",
		"",
		"## Current batch",
		"",
		fmt.Sprintf("- Generated at: %s", resp.GeneratedAt),
		fmt.Sprintf("- Source docs: %d", len(items)),
	}
	return strings.Join(lines, "\n") + "\n"
}

func renderLocalDocumentEvolutionPlaybook(resp localLibraryUploadResponse) string {
	return strings.Join([]string{
		"# Document Evolution Playbook",
		"",
		"目标：把散落 Markdown 变成可持续维护的工作资料，而不是越积越多的阅读负担。",
		"",
		"## Ingest",
		"",
		"- 每次只处理一个项目或一个主题。",
		"- 保留原文，不改写来源文件。",
		"- 给每篇文档生成 3-5 句摘要，并标注 Hub path 与 original path。",
		"- 提取稳定概念，写入 concepts 区。",
		"- 建立反向链接，记录哪些资料互相支持或冲突。",
		"",
		"## Think",
		"",
		"- 读文档前先写下当前问题。",
		"- 每次最多选择 5 篇文档。",
		"- 读完后必须产出一个动作：更新 Skill、沉淀 MCP 使用说明、写项目决策、列出待验证问题，或归档无用资料。",
		"- 如果只是在继续收集资料，先停下来写“我现在还不知道什么”。",
		"",
		"## Maintain",
		"",
		"- `index.md` 放目录。",
		"- `evolution.md` 放规则。",
		"- `open-questions.md` 放未确认问题。",
		"- `decisions.md` 放已经采纳的判断。",
		"- `backlinks.md` 放文档之间的引用关系。",
		"",
		"## Suggested next prompt",
		"",
		"请读取这批 Vola 文档库资料，先不要总结全部内容。请回答：",
		"",
		"1. 当前真正要解决的问题是什么？",
		"2. 只看哪 3-5 个文件就够？",
		"3. 哪些内容应该沉淀成 Skill、MCP 说明或项目决策？",
		"4. 哪些资料已经过时或互相矛盾？",
		"5. 下一步最小可验证动作是什么？",
		"",
	}, "\n")
}

func buildLocalDocumentLibraryCodexPrompt(resp localLibraryUploadResponse) string {
	lines := []string{}
	for _, file := range resp.Files {
		lines = append(lines, fmt.Sprintf(
			"- Vola: `%s`\n  Original: `%s`\n  Project: `%s`\n  Git: %s",
			file.HubPath,
			file.SourcePath,
			strings.TrimSpace(file.ProjectName),
			localDocumentGitStateLabel(file),
		))
	}
	return fmt.Sprintf(
		"请读取这批 Vola 私有文档库资料。优先读 Original path；如果当前电脑没有原项目，再读 Vola Hub copy。\n\n%s\n\n先判断这批资料服务于什么问题，再选择最相关的 3-5 篇读取。不要把所有文档平均总结；请输出：核心问题、关键资料、可沉淀的 Skill/MCP/项目决策、待验证问题、下一步动作。",
		strings.Join(lines, "\n"),
	)
}

func buildLocalDocumentThinkingPrompt(resp localLibraryUploadResponse) string {
	return fmt.Sprintf(
		"这批文档有 %d 篇。请先写下你要解决的问题，再只选 3-5 篇阅读。读完必须产出一个动作：更新 Skill、MCP 说明、项目决策、待验证问题，或删除/归档建议。",
		len(resp.Files),
	)
}

func (s *Server) createLocalDocumentPublicShare(r *http.Request, userID uuid.UUID, title string, expiresInDays int, files []localDocumentPublicShareFile) (*localDocumentPublicShareResponse, error) {
	if s.FileTreeService == nil || s.UserService == nil {
		return nil, fmt.Errorf("public document share requires user and file tree services")
	}
	ownerSlug, _ := r.Context().Value(ctxKeyUserSlug).(string)
	if strings.TrimSpace(ownerSlug) == "" {
		user, err := s.UserService.GetByID(r.Context(), userID)
		if err != nil {
			return nil, err
		}
		ownerSlug = user.Slug
	}
	shareID := uuid.NewString()
	now := time.Now().UTC()
	expiresAt := ""
	if expiresInDays > 0 {
		expiresAt = now.Add(time.Duration(expiresInDays) * 24 * time.Hour).Format(time.RFC3339)
	}
	if strings.TrimSpace(title) == "" {
		title = fmt.Sprintf("Vola document share %s", now.Format("2006-01-02"))
	}
	share := localDocumentPublicShare{
		Version:   localDocumentLibraryVersion,
		ID:        shareID,
		Title:     strings.TrimSpace(title),
		OwnerSlug: ownerSlug,
		CreatedAt: now.Format(time.RFC3339),
		ExpiresAt: expiresAt,
		Files:     files,
	}
	data, err := json.MarshalIndent(share, "", "  ")
	if err != nil {
		return nil, err
	}
	sharePath := pathpkg.Join(localDocumentPublicShareRoot, shareID+".json")
	if _, err := s.FileTreeService.WriteEntry(s.requestSourceContext(r, "local-document-public-share"), userID, sharePath, string(append(data, '\n')), "application/json", models.FileTreeWriteOptions{
		Kind:          "public_share",
		MinTrustLevel: models.TrustLevelFull,
		Metadata: map[string]interface{}{
			"source":      "local-document-library",
			"source_kind": "public_document_share",
			"share_id":    shareID,
			"created_at":  share.CreatedAt,
			"expires_at":  share.ExpiresAt,
		},
	}); err != nil {
		return nil, err
	}
	url := fmt.Sprintf("%s/api/public/document-shares/%s/%s", s.baseURL(r), ownerSlug, shareID)
	return &localDocumentPublicShareResponse{ID: shareID, Title: share.Title, URL: url, ExpiresAt: expiresAt}, nil
}

func (s *Server) handlePublicDocumentShare(w http.ResponseWriter, r *http.Request) {
	if s.UserService == nil || s.FileTreeService == nil {
		respondNotConfigured(w, "user and file tree services")
		return
	}
	ownerSlug := strings.TrimSpace(chi.URLParam(r, "owner_slug"))
	shareID := strings.TrimSpace(chi.URLParam(r, "share_id"))
	if _, err := uuid.Parse(shareID); err != nil {
		respondNotFound(w, "share")
		return
	}
	owner, err := s.UserService.GetBySlug(r.Context(), ownerSlug)
	if err != nil {
		respondNotFound(w, "owner")
		return
	}
	sharePath := pathpkg.Join(localDocumentPublicShareRoot, shareID+".json")
	entry, err := s.FileTreeService.Read(r.Context(), owner.ID, sharePath, models.TrustLevelFull)
	if err != nil {
		respondNotFound(w, "share")
		return
	}
	var share localDocumentPublicShare
	if err := json.Unmarshal([]byte(entry.Content), &share); err != nil {
		respondInternalError(w, err)
		return
	}
	if share.ExpiresAt != "" {
		expiresAt, err := time.Parse(time.RFC3339, share.ExpiresAt)
		if err == nil && time.Now().UTC().After(expiresAt) {
			respondError(w, http.StatusGone, ErrCodeNotFound, "share expired")
			return
		}
	}
	respondOK(w, share)
}

package api

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agi-bar/vola/internal/runtimecfg"
	"github.com/agi-bar/vola/internal/services"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const (
	localKnowledgeIndexVersion          = "vola.local_knowledge_index/v1"
	localKnowledgeIndexTaskVersion      = "vola.local_knowledge_index_task/v1"
	maxKnowledgeIndexReadBytes          = 256 * 1024
	localKnowledgeIndexTaskPageLimit    = 120
	localKnowledgeIndexTaskPageLimitMax = 300
	localKnowledgeIndexTaskRetention    = 6 * time.Hour
	localKnowledgeIndexTaskDiskVersion  = "vola.local_knowledge_index_task_cache/v1"
)

type localKnowledgeIndexRequest struct {
	Roots       []string `json:"roots,omitempty"`
	MaxMarkdown int      `json:"max_markdown,omitempty"`
	MaxProjects int      `json:"max_projects,omitempty"`
}

type localKnowledgeHeading struct {
	Level  int    `json:"level"`
	Text   string `json:"text"`
	Anchor string `json:"anchor"`
}

type localKnowledgeLink struct {
	SourcePath string `json:"source_path,omitempty"`
	Kind       string `json:"kind"`
	Text       string `json:"text"`
	Target     string `json:"target"`
	TargetPath string `json:"target_path,omitempty"`
	Resolved   bool   `json:"resolved"`
}

type localKnowledgeBacklink struct {
	SourcePath  string `json:"source_path"`
	SourceTitle string `json:"source_title"`
	Kind        string `json:"kind"`
	Text        string `json:"text"`
}

type localKnowledgeDocument struct {
	ID                  string                   `json:"id"`
	Title               string                   `json:"title"`
	Path                string                   `json:"path"`
	ProjectName         string                   `json:"project_name,omitempty"`
	ProjectPath         string                   `json:"project_path,omitempty"`
	Category            string                   `json:"category"`
	GenericCandidate    bool                     `json:"generic_candidate"`
	SensitiveCandidate  bool                     `json:"sensitive_candidate"`
	SizeBytes           int64                    `json:"size_bytes"`
	UpdatedAt           string                   `json:"updated_at,omitempty"`
	Score               int                      `json:"score"`
	Headings            []string                 `json:"headings,omitempty"`
	HeadingItems        []localKnowledgeHeading  `json:"heading_items,omitempty"`
	Concepts            []string                 `json:"concepts,omitempty"`
	OutgoingLinks       []localKnowledgeLink     `json:"outgoing_links,omitempty"`
	Backlinks           []localKnowledgeBacklink `json:"backlinks,omitempty"`
	Excerpt             string                   `json:"excerpt,omitempty"`
	Summary             string                   `json:"summary,omitempty"`
	SuggestedOutputPath string                   `json:"suggested_output_path,omitempty"`
	GitRoot             string                   `json:"git_root,omitempty"`
	GitRelativePath     string                   `json:"git_relative_path,omitempty"`
	GitTracked          bool                     `json:"git_tracked"`
	GitIgnored          bool                     `json:"git_ignored"`
	GitStaged           bool                     `json:"git_staged"`
	GitWorktreeStatus   string                   `json:"git_worktree_status,omitempty"`
	GitIndexStatus      string                   `json:"git_index_status,omitempty"`
	GitError            string                   `json:"git_error,omitempty"`
}

type localKnowledgeConcept struct {
	Name          string   `json:"name"`
	Slug          string   `json:"slug"`
	Category      string   `json:"category"`
	Count         int      `json:"count"`
	DocumentPaths []string `json:"document_paths"`
	Related       []string `json:"related,omitempty"`
}

type localKnowledgeTreeNode struct {
	ID       string                   `json:"id"`
	Kind     string                   `json:"kind"`
	Label    string                   `json:"label"`
	Path     string                   `json:"path,omitempty"`
	Count    int                      `json:"count,omitempty"`
	Children []localKnowledgeTreeNode `json:"children,omitempty"`
}

type localKnowledgeCompilePlan struct {
	OutputDir   string   `json:"output_dir"`
	SourceDirs  []string `json:"source_dirs"`
	Steps       []string `json:"steps"`
	Prompt      string   `json:"prompt"`
	SourcePaths []string `json:"source_paths"`
}

type localKnowledgeIndexResponse struct {
	Version     string                         `json:"version"`
	GeneratedAt string                         `json:"generated_at"`
	Roots       []localLibraryRoot             `json:"roots"`
	Stats       localLibraryStats              `json:"stats"`
	Projects    []localLibraryProjectCandidate `json:"projects"`
	Documents   []localKnowledgeDocument       `json:"documents"`
	Concepts    []localKnowledgeConcept        `json:"concepts"`
	Links       []localKnowledgeLink           `json:"links"`
	Tree        []localKnowledgeTreeNode       `json:"tree"`
	Compile     localKnowledgeCompilePlan      `json:"compile"`
	Warnings    []string                       `json:"warnings,omitempty"`
}

type localKnowledgeIndexTaskStatus string

const (
	localKnowledgeIndexTaskQueued    localKnowledgeIndexTaskStatus = "queued"
	localKnowledgeIndexTaskRunning   localKnowledgeIndexTaskStatus = "running"
	localKnowledgeIndexTaskCanceling localKnowledgeIndexTaskStatus = "canceling"
	localKnowledgeIndexTaskDone      localKnowledgeIndexTaskStatus = "done"
	localKnowledgeIndexTaskFailed    localKnowledgeIndexTaskStatus = "failed"
	localKnowledgeIndexTaskCanceled  localKnowledgeIndexTaskStatus = "canceled"
)

type localKnowledgeIndexTaskProgress struct {
	Percent int    `json:"percent"`
	Title   string `json:"title"`
	Detail  string `json:"detail"`
}

type localKnowledgeIndexTaskResponse struct {
	Version       string                          `json:"version"`
	ID            string                          `json:"id"`
	Status        localKnowledgeIndexTaskStatus   `json:"status"`
	StartedAt     string                          `json:"started_at,omitempty"`
	UpdatedAt     string                          `json:"updated_at,omitempty"`
	FinishedAt    string                          `json:"finished_at,omitempty"`
	Progress      localKnowledgeIndexTaskProgress `json:"progress"`
	Roots         []string                        `json:"roots,omitempty"`
	RootCount     int                             `json:"root_count"`
	MaxMarkdown   int                             `json:"max_markdown,omitempty"`
	MaxProjects   int                             `json:"max_projects,omitempty"`
	DocumentCount int                             `json:"document_count"`
	ProjectCount  int                             `json:"project_count"`
	ConceptCount  int                             `json:"concept_count"`
	WarningCount  int                             `json:"warning_count"`
	Stats         *localLibraryStats              `json:"stats,omitempty"`
	Error         string                          `json:"error,omitempty"`
	Done          bool                            `json:"done"`
	Failed        bool                            `json:"failed"`
	Canceled      bool                            `json:"canceled"`
}

type localKnowledgeIndexTaskPageResponse struct {
	Version    string                          `json:"version"`
	Task       localKnowledgeIndexTaskResponse `json:"task"`
	Offset     int                             `json:"offset"`
	Limit      int                             `json:"limit"`
	Total      int                             `json:"total"`
	NextOffset *int                            `json:"next_offset,omitempty"`
	Index      localKnowledgeIndexResponse     `json:"index"`
}

type localKnowledgeIndexTask struct {
	mu              sync.Mutex
	id              string
	userID          uuid.UUID
	req             localKnowledgeIndexRequest
	roots           []string
	rootConfigs     []localLibraryScanRootConfig
	useDefaultRoots bool
	cancel          context.CancelFunc
	status          localKnowledgeIndexTaskStatus
	startedAt       time.Time
	updatedAt       time.Time
	finishedAt      time.Time
	progress        localKnowledgeIndexTaskProgress
	result          *localKnowledgeIndexResponse
	err             string
}

type localKnowledgeIndexTaskDiskRecord struct {
	Version string                          `json:"version"`
	UserID  string                          `json:"user_id,omitempty"`
	Task    localKnowledgeIndexTaskResponse `json:"task"`
	Result  *localKnowledgeIndexResponse    `json:"result,omitempty"`
}

type parsedKnowledgeDocument struct {
	doc   localKnowledgeDocument
	links []localKnowledgeLink
}

func (s *Server) handleLocalKnowledgeIndex(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local knowledge index is only available in local mode")
		return
	}
	var req localKnowledgeIndexRequest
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
	resp, err := buildLocalKnowledgeIndexWithRootConfigs(r.Context(), rootConfigs, useDefaultRoots, req.MaxMarkdown, req.MaxProjects)
	if err != nil {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	if userID != uuid.Nil {
		s.syncLocalLibraryTrackedRootStats(r.Context(), userID, localKnowledgeIndexScanSummary(resp))
	}
	respondOK(w, resp)
}

func (s *Server) handleLocalKnowledgeIndexTaskStart(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local knowledge index task is only available in local mode")
		return
	}
	var req localKnowledgeIndexRequest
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
	s.pruneLocalKnowledgeIndexTasks(time.Now().UTC())
	taskCtx, cancel := context.WithCancel(context.Background())
	now := time.Now().UTC()
	task := &localKnowledgeIndexTask{
		id:              uuid.NewString(),
		userID:          userID,
		req:             req,
		roots:           localLibraryScanRootConfigPaths(rootConfigs),
		rootConfigs:     append([]localLibraryScanRootConfig{}, rootConfigs...),
		useDefaultRoots: useDefaultRoots,
		cancel:          cancel,
		status:          localKnowledgeIndexTaskQueued,
		startedAt:       now,
		updatedAt:       now,
		progress: localKnowledgeIndexTaskProgress{
			Percent: 5,
			Title:   "queued",
			Detail:  "waiting to start local knowledge indexing",
		},
	}
	s.localKnowledgeIndexJobs.Store(task.id, task)
	_ = s.saveLocalKnowledgeIndexTask(task)
	go s.runLocalKnowledgeIndexTask(taskCtx, task)
	writeJSON(w, http.StatusAccepted, APISuccess{OK: true, Data: task.snapshot()})
}

func (s *Server) handleLocalKnowledgeIndexTaskLatest(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local knowledge index task is only available in local mode")
		return
	}
	s.pruneLocalKnowledgeIndexTasks(time.Now().UTC())
	userID, _ := userIDFromCtx(r.Context())
	task, ok := s.latestLocalKnowledgeIndexTask(userID)
	if !ok {
		respondError(w, http.StatusNotFound, ErrCodeNotFound, "local knowledge index task not found")
		return
	}
	respondOK(w, task.snapshot())
}

func (s *Server) handleLocalKnowledgeIndexTaskGet(w http.ResponseWriter, r *http.Request) {
	task, ok := s.localKnowledgeIndexTaskFromRequest(w, r)
	if !ok {
		return
	}
	respondOK(w, task.snapshot())
}

func (s *Server) handleLocalKnowledgeIndexTaskCancel(w http.ResponseWriter, r *http.Request) {
	task, ok := s.localKnowledgeIndexTaskFromRequest(w, r)
	if !ok {
		return
	}
	task.requestCancel()
	if task.cancel != nil {
		task.cancel()
	}
	respondOK(w, task.snapshot())
}

func (s *Server) handleLocalKnowledgeIndexTaskPage(w http.ResponseWriter, r *http.Request) {
	task, ok := s.localKnowledgeIndexTaskFromRequest(w, r)
	if !ok {
		return
	}
	offset := parseLocalKnowledgeIndexTaskQueryInt(r, "offset", 0)
	limit := parseLocalKnowledgeIndexTaskQueryInt(r, "limit", localKnowledgeIndexTaskPageLimit)
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = localKnowledgeIndexTaskPageLimit
	}
	if limit > localKnowledgeIndexTaskPageLimitMax {
		limit = localKnowledgeIndexTaskPageLimitMax
	}
	result, status := task.resultSnapshot()
	if status != localKnowledgeIndexTaskDone || result == nil {
		respondError(w, http.StatusConflict, ErrCodeConflict, "local knowledge index task is not finished")
		return
	}
	total := len(result.Documents)
	if offset > total {
		offset = total
	}
	end := min(offset+limit, total)
	pageIndex := *result
	pageIndex.Documents = append([]localKnowledgeDocument{}, result.Documents[offset:end]...)
	var nextOffset *int
	if end < total {
		next := end
		nextOffset = &next
	}
	respondOK(w, localKnowledgeIndexTaskPageResponse{
		Version:    localKnowledgeIndexTaskVersion,
		Task:       task.snapshot(),
		Offset:     offset,
		Limit:      limit,
		Total:      total,
		NextOffset: nextOffset,
		Index:      pageIndex,
	})
}

func (s *Server) localKnowledgeIndexTaskFromRequest(w http.ResponseWriter, r *http.Request) (*localKnowledgeIndexTask, bool) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local knowledge index task is only available in local mode")
		return nil, false
	}
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "task id is required")
		return nil, false
	}
	value, ok := s.localKnowledgeIndexJobs.Load(id)
	if !ok {
		task, err := s.loadLocalKnowledgeIndexTask(id)
		if err != nil {
			respondError(w, http.StatusNotFound, ErrCodeNotFound, "local knowledge index task not found")
			return nil, false
		}
		value = task
		s.localKnowledgeIndexJobs.Store(id, task)
	}
	task, ok := value.(*localKnowledgeIndexTask)
	if !ok {
		s.localKnowledgeIndexJobs.Delete(id)
		respondError(w, http.StatusNotFound, ErrCodeNotFound, "local knowledge index task not found")
		return nil, false
	}
	userID, _ := userIDFromCtx(r.Context())
	if task.userID != uuid.Nil && userID != uuid.Nil && task.userID != userID {
		respondError(w, http.StatusNotFound, ErrCodeNotFound, "local knowledge index task not found")
		return nil, false
	}
	return task, true
}

func (s *Server) runLocalKnowledgeIndexTask(ctx context.Context, task *localKnowledgeIndexTask) {
	task.startRunning()
	_ = s.saveLocalKnowledgeIndexTask(task)
	resp, err := buildLocalKnowledgeIndexWithRootConfigs(ctx, task.rootConfigs, task.useDefaultRoots, task.req.MaxMarkdown, task.req.MaxProjects)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			task.finishCanceled()
			_ = s.saveLocalKnowledgeIndexTask(task)
			return
		}
		task.finishFailed(err)
		_ = s.saveLocalKnowledgeIndexTask(task)
		return
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		task.finishCanceled()
		_ = s.saveLocalKnowledgeIndexTask(task)
		return
	}
	task.setProgress(88, "updating tracked roots", "saving scan stats for registered project folders")
	if task.userID != uuid.Nil {
		s.syncLocalLibraryTrackedRootStats(ctx, task.userID, localKnowledgeIndexScanSummary(resp))
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		task.finishCanceled()
		_ = s.saveLocalKnowledgeIndexTask(task)
		return
	}
	task.setProgress(94, "updating search index", "writing local context search index")
	if err := saveLocalContextFTSIndex(ctx, task.id, resp); err != nil {
		resp.Warnings = append(resp.Warnings, "local context search index was not updated: "+err.Error())
	}
	task.finishDone(resp)
	_ = s.saveLocalKnowledgeIndexTask(task)
}

func (s *Server) pruneLocalKnowledgeIndexTasks(now time.Time) {
	s.localKnowledgeIndexJobs.Range(func(key, value any) bool {
		task, ok := value.(*localKnowledgeIndexTask)
		if !ok {
			s.localKnowledgeIndexJobs.Delete(key)
			return true
		}
		task.mu.Lock()
		finishedAt := task.finishedAt
		startedAt := task.startedAt
		task.mu.Unlock()
		if !finishedAt.IsZero() && now.Sub(finishedAt) > localKnowledgeIndexTaskRetention {
			s.localKnowledgeIndexJobs.Delete(key)
		} else if finishedAt.IsZero() && !startedAt.IsZero() && now.Sub(startedAt) > 24*time.Hour {
			s.localKnowledgeIndexJobs.Delete(key)
		}
		return true
	})
	if dir, err := localKnowledgeIndexTaskCacheDir(); err == nil {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			if now.Sub(info.ModTime()) > localKnowledgeIndexTaskRetention {
				_ = os.Remove(filepath.Join(dir, entry.Name()))
			}
		}
	}
}

func (s *Server) invalidateLocalKnowledgeIndex(ctx context.Context, userID uuid.UUID) error {
	s.localKnowledgeIndexJobs.Range(func(key, value any) bool {
		task, ok := value.(*localKnowledgeIndexTask)
		if !ok || !localKnowledgeIndexTaskVisibleToUser(task, userID) {
			return true
		}
		task.mu.Lock()
		cancel := task.cancel
		task.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		s.localKnowledgeIndexJobs.Delete(key)
		return true
	})
	if dir, err := localKnowledgeIndexTaskCacheDir(); err == nil {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			id := strings.TrimSuffix(entry.Name(), ".json")
			task, err := s.loadLocalKnowledgeIndexTask(id)
			if err == nil && localKnowledgeIndexTaskVisibleToUser(task, userID) {
				_ = os.Remove(filepath.Join(dir, entry.Name()))
			}
		}
	}
	return services.NewLocalContextService().ClearIndex(ctx)
}

func (s *Server) saveLocalKnowledgeIndexTask(task *localKnowledgeIndexTask) error {
	if task == nil {
		return nil
	}
	dir, err := localKnowledgeIndexTaskCacheDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	task.mu.Lock()
	record := localKnowledgeIndexTaskDiskRecord{
		Version: localKnowledgeIndexTaskDiskVersion,
		Task:    task.snapshotLocked(),
		Result:  task.result,
	}
	if task.userID != uuid.Nil {
		record.UserID = task.userID.String()
	}
	id := task.id
	task.mu.Unlock()
	path, err := localKnowledgeIndexTaskCachePath(id)
	if err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Server) loadLocalKnowledgeIndexTask(id string) (*localKnowledgeIndexTask, error) {
	path, err := localKnowledgeIndexTaskCachePath(id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var record localKnowledgeIndexTaskDiskRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, err
	}
	if record.Version != localKnowledgeIndexTaskDiskVersion {
		return nil, fmt.Errorf("unsupported task cache version")
	}
	task := taskFromLocalKnowledgeIndexDiskRecord(record)
	if task.id == "" {
		return nil, fmt.Errorf("task id is required")
	}
	return task, nil
}

func (s *Server) latestLocalKnowledgeIndexTask(userID uuid.UUID) (*localKnowledgeIndexTask, bool) {
	var latest *localKnowledgeIndexTask
	latestTime := time.Time{}
	s.localKnowledgeIndexJobs.Range(func(_, value any) bool {
		task, ok := value.(*localKnowledgeIndexTask)
		if !ok || !localKnowledgeIndexTaskVisibleToUser(task, userID) {
			return true
		}
		updated := task.sortTime()
		if latest == nil || updated.After(latestTime) {
			latest = task
			latestTime = updated
		}
		return true
	})
	dir, err := localKnowledgeIndexTaskCacheDir()
	if err != nil {
		return latest, latest != nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return latest, latest != nil
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		task, err := s.loadLocalKnowledgeIndexTask(id)
		if err != nil || !localKnowledgeIndexTaskVisibleToUser(task, userID) {
			continue
		}
		updated := task.sortTime()
		if latest == nil || updated.After(latestTime) {
			latest = task
			latestTime = updated
		}
	}
	if latest != nil {
		s.localKnowledgeIndexJobs.Store(latest.id, latest)
	}
	return latest, latest != nil
}

func localKnowledgeIndexTaskVisibleToUser(task *localKnowledgeIndexTask, userID uuid.UUID) bool {
	if task == nil {
		return false
	}
	return task.userID == uuid.Nil || userID == uuid.Nil || task.userID == userID
}

func taskFromLocalKnowledgeIndexDiskRecord(record localKnowledgeIndexTaskDiskRecord) *localKnowledgeIndexTask {
	taskResp := record.Task
	taskID := strings.TrimSpace(taskResp.ID)
	startedAt, _ := time.Parse(time.RFC3339, taskResp.StartedAt)
	updatedAt, _ := time.Parse(time.RFC3339, taskResp.UpdatedAt)
	finishedAt, _ := time.Parse(time.RFC3339, taskResp.FinishedAt)
	userID := uuid.Nil
	if strings.TrimSpace(record.UserID) != "" {
		if parsed, err := uuid.Parse(record.UserID); err == nil {
			userID = parsed
		}
	}
	status := taskResp.Status
	errText := taskResp.Error
	if status == localKnowledgeIndexTaskQueued || status == localKnowledgeIndexTaskRunning || status == localKnowledgeIndexTaskCanceling {
		status = localKnowledgeIndexTaskFailed
		errText = "task stopped before completion"
		if finishedAt.IsZero() {
			finishedAt = time.Now().UTC()
		}
		taskResp.Progress = localKnowledgeIndexTaskProgress{
			Percent: 100,
			Title:   "task stopped",
			Detail:  errText,
		}
	}
	return &localKnowledgeIndexTask{
		id:         taskID,
		userID:     userID,
		req:        localKnowledgeIndexRequest{Roots: append([]string{}, taskResp.Roots...), MaxMarkdown: taskResp.MaxMarkdown, MaxProjects: taskResp.MaxProjects},
		roots:      append([]string{}, taskResp.Roots...),
		status:     status,
		startedAt:  startedAt,
		updatedAt:  updatedAt,
		finishedAt: finishedAt,
		progress:   taskResp.Progress,
		result:     record.Result,
		err:        errText,
	}
}

func localKnowledgeIndexTaskCacheDir() (string, error) {
	base := filepath.Dir(runtimecfg.DefaultSQLitePath())
	if strings.TrimSpace(base) == "" || base == "." {
		return "", fmt.Errorf("local app data directory is unavailable")
	}
	return filepath.Join(base, "cache", "local-knowledge-index-tasks"), nil
}

func localKnowledgeIndexTaskCachePath(id string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return "", err
	}
	dir, err := localKnowledgeIndexTaskCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, parsed.String()+".json"), nil
}

func localKnowledgeIndexScanSummary(resp *localKnowledgeIndexResponse) *localLibraryScanResponse {
	if resp == nil {
		return nil
	}
	markdown := make([]localLibraryMarkdownCandidate, 0, len(resp.Documents))
	for _, doc := range resp.Documents {
		markdown = append(markdown, localLibraryMarkdownCandidate{Path: doc.Path})
	}
	return &localLibraryScanResponse{
		Version:     resp.Version,
		GeneratedAt: resp.GeneratedAt,
		Roots:       resp.Roots,
		Stats:       resp.Stats,
		Projects:    resp.Projects,
		Markdown:    markdown,
		Warnings:    append([]string{}, resp.Warnings...),
	}
}

func parseLocalKnowledgeIndexTaskQueryInt(r *http.Request, key string, fallback int) int {
	value := strings.TrimSpace(r.URL.Query().Get(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func (task *localKnowledgeIndexTask) startRunning() {
	task.mu.Lock()
	defer task.mu.Unlock()
	if task.isFinishedLocked() {
		return
	}
	now := time.Now().UTC()
	task.status = localKnowledgeIndexTaskRunning
	task.updatedAt = now
	task.progress = localKnowledgeIndexTaskProgress{
		Percent: 18,
		Title:   "scanning Markdown",
		Detail:  "reading project folders and parsing Markdown files",
	}
}

func (task *localKnowledgeIndexTask) setProgress(percent int, title, detail string) {
	task.mu.Lock()
	defer task.mu.Unlock()
	if task.isFinishedLocked() {
		return
	}
	task.updatedAt = time.Now().UTC()
	task.progress = localKnowledgeIndexTaskProgress{
		Percent: percent,
		Title:   title,
		Detail:  detail,
	}
}

func (task *localKnowledgeIndexTask) requestCancel() {
	task.mu.Lock()
	defer task.mu.Unlock()
	if task.isFinishedLocked() {
		return
	}
	task.status = localKnowledgeIndexTaskCanceling
	task.updatedAt = time.Now().UTC()
	if task.progress.Percent < 10 {
		task.progress.Percent = 10
	}
	task.progress.Title = "cancel requested"
	task.progress.Detail = "stopping local knowledge indexing"
}

func (task *localKnowledgeIndexTask) finishDone(resp *localKnowledgeIndexResponse) {
	task.mu.Lock()
	defer task.mu.Unlock()
	if task.isFinishedLocked() {
		return
	}
	now := time.Now().UTC()
	task.status = localKnowledgeIndexTaskDone
	task.updatedAt = now
	task.finishedAt = now
	task.result = resp
	task.err = ""
	count := 0
	if resp != nil {
		count = len(resp.Documents)
	}
	task.progress = localKnowledgeIndexTaskProgress{
		Percent: 100,
		Title:   "index ready",
		Detail:  fmt.Sprintf("indexed %d Markdown files", count),
	}
}

func (task *localKnowledgeIndexTask) finishFailed(err error) {
	task.mu.Lock()
	defer task.mu.Unlock()
	if task.isFinishedLocked() {
		return
	}
	now := time.Now().UTC()
	task.status = localKnowledgeIndexTaskFailed
	task.updatedAt = now
	task.finishedAt = now
	task.err = err.Error()
	task.progress = localKnowledgeIndexTaskProgress{
		Percent: 100,
		Title:   "index failed",
		Detail:  task.err,
	}
}

func (task *localKnowledgeIndexTask) finishCanceled() {
	task.mu.Lock()
	defer task.mu.Unlock()
	if task.status == localKnowledgeIndexTaskDone || task.status == localKnowledgeIndexTaskFailed || task.status == localKnowledgeIndexTaskCanceled {
		return
	}
	now := time.Now().UTC()
	task.status = localKnowledgeIndexTaskCanceled
	task.updatedAt = now
	task.finishedAt = now
	task.err = ""
	task.progress = localKnowledgeIndexTaskProgress{
		Percent: 100,
		Title:   "index canceled",
		Detail:  "local knowledge indexing was canceled",
	}
}

func (task *localKnowledgeIndexTask) resultSnapshot() (*localKnowledgeIndexResponse, localKnowledgeIndexTaskStatus) {
	task.mu.Lock()
	defer task.mu.Unlock()
	return task.result, task.status
}

func (task *localKnowledgeIndexTask) snapshot() localKnowledgeIndexTaskResponse {
	task.mu.Lock()
	defer task.mu.Unlock()
	return task.snapshotLocked()
}

func (task *localKnowledgeIndexTask) snapshotLocked() localKnowledgeIndexTaskResponse {
	resp := localKnowledgeIndexTaskResponse{
		Version:     localKnowledgeIndexTaskVersion,
		ID:          task.id,
		Status:      task.status,
		Progress:    task.progress,
		Roots:       append([]string{}, task.roots...),
		RootCount:   len(task.roots),
		MaxMarkdown: task.req.MaxMarkdown,
		MaxProjects: task.req.MaxProjects,
		Error:       task.err,
		Done:        task.status == localKnowledgeIndexTaskDone,
		Failed:      task.status == localKnowledgeIndexTaskFailed,
		Canceled:    task.status == localKnowledgeIndexTaskCanceled,
	}
	if !task.startedAt.IsZero() {
		resp.StartedAt = task.startedAt.Format(time.RFC3339)
	}
	if !task.updatedAt.IsZero() {
		resp.UpdatedAt = task.updatedAt.Format(time.RFC3339)
	}
	if !task.finishedAt.IsZero() {
		resp.FinishedAt = task.finishedAt.Format(time.RFC3339)
	}
	if task.result != nil {
		resp.DocumentCount = len(task.result.Documents)
		resp.ProjectCount = len(task.result.Projects)
		resp.ConceptCount = len(task.result.Concepts)
		resp.WarningCount = len(task.result.Warnings)
		stats := task.result.Stats
		resp.Stats = &stats
	}
	return resp
}

func (task *localKnowledgeIndexTask) sortTime() time.Time {
	task.mu.Lock()
	defer task.mu.Unlock()
	if !task.finishedAt.IsZero() {
		return task.finishedAt
	}
	if !task.updatedAt.IsZero() {
		return task.updatedAt
	}
	return task.startedAt
}

func (task *localKnowledgeIndexTask) isFinishedLocked() bool {
	return task.status == localKnowledgeIndexTaskDone || task.status == localKnowledgeIndexTaskFailed || task.status == localKnowledgeIndexTaskCanceled
}

func buildLocalKnowledgeIndex(ctx context.Context, roots []string, maxMarkdown, maxProjects int) (*localKnowledgeIndexResponse, error) {
	scan, err := runLocalLibraryScan(ctx, roots, maxMarkdown, maxProjects)
	if err != nil {
		return nil, err
	}
	return buildLocalKnowledgeIndexFromScan(ctx, scan)
}

func buildLocalKnowledgeIndexWithRootConfigs(ctx context.Context, rootConfigs []localLibraryScanRootConfig, useDefaultRoots bool, maxMarkdown, maxProjects int) (*localKnowledgeIndexResponse, error) {
	scan, err := runLocalLibraryScanWithRootConfigs(ctx, rootConfigs, useDefaultRoots, maxMarkdown, maxProjects)
	if err != nil {
		return nil, err
	}
	return buildLocalKnowledgeIndexFromScan(ctx, scan)
}

func buildLocalKnowledgeIndexFromScan(ctx context.Context, scan *localLibraryScanResponse) (*localKnowledgeIndexResponse, error) {
	index := &localKnowledgeIndexResponse{
		Version:     localKnowledgeIndexVersion,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Roots:       scan.Roots,
		Stats:       scan.Stats,
		Projects:    scan.Projects,
		Documents:   []localKnowledgeDocument{},
		Concepts:    []localKnowledgeConcept{},
		Links:       []localKnowledgeLink{},
		Tree:        []localKnowledgeTreeNode{},
		Warnings:    append([]string{}, scan.Warnings...),
	}

	parsed := make([]parsedKnowledgeDocument, 0, len(scan.Markdown))
	for _, candidate := range scan.Markdown {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if candidate.SensitiveCandidate {
			continue
		}
		doc, links, err := parseKnowledgeDocument(candidate)
		if err != nil {
			index.Warnings = append(index.Warnings, fmt.Sprintf("%s: %v", candidate.Path, err))
			continue
		}
		parsed = append(parsed, parsedKnowledgeDocument{doc: doc, links: links})
	}

	annotateKnowledgeDocumentsGitStatus(ctx, parsed)
	resolveKnowledgeLinks(parsed)
	index.Documents = make([]localKnowledgeDocument, 0, len(parsed))
	for _, item := range parsed {
		index.Documents = append(index.Documents, item.doc)
		index.Links = append(index.Links, item.doc.OutgoingLinks...)
	}
	sort.SliceStable(index.Links, func(i, j int) bool {
		if index.Links[i].SourcePath != index.Links[j].SourcePath {
			return index.Links[i].SourcePath < index.Links[j].SourcePath
		}
		return index.Links[i].Target < index.Links[j].Target
	})
	index.Concepts = buildKnowledgeConcepts(index.Documents)
	index.Tree = buildKnowledgeTree(index.Projects, index.Documents, index.Concepts)
	index.Compile = buildKnowledgeCompilePlan(index)
	return index, nil
}

func parseKnowledgeDocument(candidate localLibraryMarkdownCandidate) (localKnowledgeDocument, []localKnowledgeLink, error) {
	data, err := readFilePrefix(candidate.Path, maxKnowledgeIndexReadBytes)
	if err != nil {
		return localKnowledgeDocument{}, nil, err
	}
	text := string(data)
	headingItems, headingTexts := extractKnowledgeHeadings(text)
	links := extractKnowledgeLinks(candidate.Path, text)
	concepts := deriveKnowledgeConcepts(candidate, headingItems, links, text)
	summary := localLibrarySnippet(firstMarkdownParagraphOrText(text))
	if summary == "" {
		summary = candidate.Excerpt
	}
	doc := localKnowledgeDocument{
		ID:                  knowledgeID(candidate.Path),
		Title:               candidate.Title,
		Path:                candidate.Path,
		ProjectName:         candidate.ProjectName,
		ProjectPath:         candidate.ProjectPath,
		Category:            candidate.Category,
		GenericCandidate:    candidate.GenericCandidate,
		SensitiveCandidate:  candidate.SensitiveCandidate,
		SizeBytes:           candidate.SizeBytes,
		UpdatedAt:           candidate.UpdatedAt,
		Score:               candidate.Score,
		Headings:            headingTexts,
		HeadingItems:        headingItems,
		Concepts:            concepts,
		OutgoingLinks:       links,
		Backlinks:           []localKnowledgeBacklink{},
		Excerpt:             candidate.Excerpt,
		Summary:             summary,
		SuggestedOutputPath: suggestedKnowledgeOutputPath(candidate),
	}
	if len(headingItems) > 0 && strings.TrimSpace(headingItems[0].Text) != "" {
		doc.Title = headingItems[0].Text
	}
	return doc, links, nil
}

type localKnowledgeDocumentGitStatus struct {
	Path              string `json:"path"`
	GitRoot           string `json:"git_root,omitempty"`
	GitRelativePath   string `json:"git_relative_path,omitempty"`
	GitTracked        bool   `json:"git_tracked"`
	GitIgnored        bool   `json:"git_ignored"`
	GitStaged         bool   `json:"git_staged"`
	GitWorktreeStatus string `json:"git_worktree_status,omitempty"`
	GitIndexStatus    string `json:"git_index_status,omitempty"`
	GitError          string `json:"git_error,omitempty"`
}

func annotateKnowledgeDocumentGitStatus(ctx context.Context, doc *localKnowledgeDocument) {
	if doc == nil || strings.TrimSpace(doc.Path) == "" {
		return
	}
	status := inspectLocalKnowledgeGitStatus(ctx, doc.Path)
	applyLocalKnowledgeGitStatus(doc, status)
}

func applyLocalKnowledgeGitStatus(doc *localKnowledgeDocument, status localKnowledgeDocumentGitStatus) {
	doc.GitRoot = status.GitRoot
	doc.GitRelativePath = status.GitRelativePath
	doc.GitTracked = status.GitTracked
	doc.GitIgnored = status.GitIgnored
	doc.GitStaged = status.GitStaged
	doc.GitWorktreeStatus = status.GitWorktreeStatus
	doc.GitIndexStatus = status.GitIndexStatus
	doc.GitError = status.GitError
}

type localKnowledgeGitRootCacheEntry struct {
	root string
	err  error
}

type localKnowledgeGitDocRef struct {
	index int
	rel   string
}

func annotateKnowledgeDocumentsGitStatus(ctx context.Context, parsed []parsedKnowledgeDocument) {
	if len(parsed) == 0 {
		return
	}
	rootCache := map[string]localKnowledgeGitRootCacheEntry{}
	groups := map[string][]localKnowledgeGitDocRef{}

	for index := range parsed {
		doc := &parsed[index].doc
		status := localKnowledgeDocumentGitStatus{Path: filepath.Clean(doc.Path)}
		if strings.TrimSpace(doc.Path) == "" {
			status.GitError = "path is required"
			applyLocalKnowledgeGitStatus(doc, status)
			continue
		}
		if !filepath.IsAbs(doc.Path) {
			status.GitError = "path must be absolute"
			applyLocalKnowledgeGitStatus(doc, status)
			continue
		}
		absPath, err := filepath.Abs(doc.Path)
		if err != nil {
			status.GitError = err.Error()
			applyLocalKnowledgeGitStatus(doc, status)
			continue
		}
		absPath = filepath.Clean(absPath)
		status.Path = absPath
		info, err := os.Stat(absPath)
		if err != nil {
			status.GitError = err.Error()
			applyLocalKnowledgeGitStatus(doc, status)
			continue
		}
		if info.IsDir() {
			status.GitError = "path is a directory"
			applyLocalKnowledgeGitStatus(doc, status)
			continue
		}

		root, err := localKnowledgeGitRootCached(ctx, filepath.Dir(absPath), rootCache)
		if err != nil || strings.TrimSpace(root) == "" {
			if err != nil {
				if _, ok := err.(*exec.Error); ok {
					status.GitError = "git is not installed"
				}
			}
			if status.GitError == "" && err != nil {
				status.GitError = err.Error()
			}
			if status.GitError == "" {
				status.GitError = "git is not installed"
			}
			applyLocalKnowledgeGitStatus(doc, status)
			continue
		}
		root = filepath.Clean(root)
		comparePath := absPath
		compareRoot := root
		if resolvedPath, err := filepath.EvalSymlinks(absPath); err == nil {
			comparePath = filepath.Clean(resolvedPath)
		}
		if resolvedRoot, err := filepath.EvalSymlinks(root); err == nil {
			compareRoot = filepath.Clean(resolvedRoot)
		}
		if !pathIsWithin(comparePath, compareRoot) {
			status.GitError = "path is outside git root"
			applyLocalKnowledgeGitStatus(doc, status)
			continue
		}
		rel, err := filepath.Rel(compareRoot, comparePath)
		if err != nil {
			status.GitError = err.Error()
			applyLocalKnowledgeGitStatus(doc, status)
			continue
		}
		rel = filepath.ToSlash(rel)
		status.GitRoot = root
		status.GitRelativePath = rel
		applyLocalKnowledgeGitStatus(doc, status)
		groups[root] = append(groups[root], localKnowledgeGitDocRef{index: index, rel: rel})
	}

	for root, refs := range groups {
		rels := make([]string, 0, len(refs))
		for _, ref := range refs {
			rels = append(rels, ref.rel)
		}
		tracked := localKnowledgeGitFilesTrackedBatch(ctx, root, rels)
		porcelain := localKnowledgeGitPorcelainStatusBatch(ctx, root, rels)
		for _, ref := range refs {
			doc := &parsed[ref.index].doc
			doc.GitTracked = tracked[ref.rel]
			if status, ok := porcelain[ref.rel]; ok {
				doc.GitIndexStatus = status.index
				doc.GitWorktreeStatus = status.worktree
				doc.GitIgnored = status.ignored
				if status.index != "" && status.index != "?" && status.index != "!" {
					doc.GitStaged = true
				}
			}
		}
	}
}

func localKnowledgeGitRootCached(ctx context.Context, dir string, cache map[string]localKnowledgeGitRootCacheEntry) (string, error) {
	dir = filepath.Clean(dir)
	if cached, ok := cache[dir]; ok {
		return cached.root, cached.err
	}
	root, err := localKnowledgeGitRoot(ctx, dir)
	cache[dir] = localKnowledgeGitRootCacheEntry{root: root, err: err}
	return root, err
}

func localKnowledgeGitFilesTrackedBatch(ctx context.Context, root string, rels []string) map[string]bool {
	out := map[string]bool{}
	for start := 0; start < len(rels); start += 200 {
		end := min(start+200, len(rels))
		args := append([]string{"-C", root, "ls-files", "-z", "--"}, rels[start:end]...)
		output, err := exec.CommandContext(ctx, "git", args...).Output()
		if err != nil {
			continue
		}
		for _, record := range strings.Split(string(output), "\x00") {
			record = filepath.ToSlash(strings.TrimSpace(record))
			if record != "" {
				out[record] = true
			}
		}
	}
	return out
}

type localKnowledgePorcelainStatus struct {
	index    string
	worktree string
	ignored  bool
}

func localKnowledgeGitPorcelainStatusBatch(ctx context.Context, root string, rels []string) map[string]localKnowledgePorcelainStatus {
	out := map[string]localKnowledgePorcelainStatus{}
	for start := 0; start < len(rels); start += 200 {
		end := min(start+200, len(rels))
		args := append([]string{"-C", root, "status", "--porcelain=v1", "-z", "--ignored", "--"}, rels[start:end]...)
		output, err := exec.CommandContext(ctx, "git", args...).Output()
		if err != nil || len(output) == 0 {
			continue
		}
		records := strings.Split(string(output), "\x00")
		for i := 0; i < len(records); i++ {
			record := records[i]
			if len(record) < 4 {
				continue
			}
			code := record[:2]
			rel := filepath.ToSlash(record[3:])
			if rel == "" {
				continue
			}
			if code == "??" {
				out[rel] = localKnowledgePorcelainStatus{index: "?", worktree: "?"}
			} else if code == "!!" {
				out[rel] = localKnowledgePorcelainStatus{index: "!", worktree: "!", ignored: true}
			} else {
				out[rel] = localKnowledgePorcelainStatus{
					index:    strings.TrimSpace(code[:1]),
					worktree: strings.TrimSpace(code[1:2]),
				}
			}
			if (code[0] == 'R' || code[0] == 'C') && i+1 < len(records) {
				i++
			}
		}
	}
	return out
}

func inspectLocalKnowledgeGitStatus(ctx context.Context, pathValue string) localKnowledgeDocumentGitStatus {
	status := localKnowledgeDocumentGitStatus{Path: filepath.Clean(pathValue)}
	if strings.TrimSpace(pathValue) == "" {
		status.GitError = "path is required"
		return status
	}
	if !filepath.IsAbs(pathValue) {
		status.GitError = "path must be absolute"
		return status
	}
	absPath, err := filepath.Abs(pathValue)
	if err != nil {
		status.GitError = err.Error()
		return status
	}
	absPath = filepath.Clean(absPath)
	status.Path = absPath
	if info, err := os.Stat(absPath); err != nil {
		status.GitError = err.Error()
		return status
	} else if info.IsDir() {
		status.GitError = "path is a directory"
		return status
	}

	root, err := localKnowledgeGitRoot(ctx, filepath.Dir(absPath))
	if err != nil || strings.TrimSpace(root) == "" {
		if _, ok := err.(*exec.Error); ok {
			status.GitError = "git is not installed"
		}
		return status
	}
	root = filepath.Clean(root)
	comparePath := absPath
	compareRoot := root
	if resolvedPath, err := filepath.EvalSymlinks(absPath); err == nil {
		comparePath = filepath.Clean(resolvedPath)
	}
	if resolvedRoot, err := filepath.EvalSymlinks(root); err == nil {
		compareRoot = filepath.Clean(resolvedRoot)
	}
	if !pathIsWithin(comparePath, compareRoot) {
		status.GitError = "path is outside git root"
		return status
	}
	rel, err := filepath.Rel(compareRoot, comparePath)
	if err != nil {
		status.GitError = err.Error()
		return status
	}
	rel = filepath.ToSlash(rel)
	status.GitRoot = root
	status.GitRelativePath = rel

	status.GitTracked = localKnowledgeGitFileTracked(ctx, root, rel)
	status.GitIndexStatus, status.GitWorktreeStatus, status.GitIgnored = localKnowledgeGitPorcelainStatus(ctx, root, rel)
	if status.GitIndexStatus != "" && status.GitIndexStatus != "?" && status.GitIndexStatus != "!" {
		status.GitStaged = true
	}
	return status
}

func localKnowledgeGitRoot(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--show-toplevel")
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func localKnowledgeGitFileTracked(ctx context.Context, root, relPath string) bool {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "ls-files", "--stage", "--error-unmatch", "--", relPath)
	return cmd.Run() == nil
}

func localKnowledgeGitPorcelainStatus(ctx context.Context, root, relPath string) (string, string, bool) {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "status", "--porcelain=v1", "-z", "--ignored", "--", relPath)
	output, err := cmd.Output()
	if err != nil || len(output) < 2 {
		return "", "", false
	}
	record := strings.SplitN(string(output), "\x00", 2)[0]
	if len(record) < 2 {
		return "", "", false
	}
	code := record[:2]
	if code == "??" {
		return "?", "?", false
	}
	if code == "!!" {
		return "!", "!", true
	}
	indexStatus := strings.TrimSpace(code[:1])
	worktreeStatus := strings.TrimSpace(code[1:2])
	return indexStatus, worktreeStatus, false
}

func extractKnowledgeHeadings(text string) ([]localKnowledgeHeading, []string) {
	items := []localKnowledgeHeading{}
	texts := []string{}
	inFence := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(trimmed, "#") {
			continue
		}
		level := 0
		for level < len(trimmed) && trimmed[level] == '#' {
			level++
		}
		if level == 0 || level > 6 {
			continue
		}
		if level < len(trimmed) && trimmed[level] != ' ' && trimmed[level] != '\t' {
			continue
		}
		textValue := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
		textValue = strings.Trim(textValue, "# \t")
		if textValue == "" {
			continue
		}
		items = append(items, localKnowledgeHeading{Level: level, Text: textValue, Anchor: knowledgeAnchor(textValue)})
		texts = append(texts, textValue)
		if len(items) >= 80 {
			break
		}
	}
	return items, texts
}

var (
	wikiLinkRe     = regexp.MustCompile(`\[\[([^\]\|#]+)(?:#[^\]\|]+)?(?:\|([^\]]+))?\]\]`)
	markdownLinkRe = regexp.MustCompile(`!?\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	frontmatterTag = regexp.MustCompile(`(?m)^\s*tags\s*:\s*(.+)$`)
	inlineTagRe    = regexp.MustCompile(`(^|\s)#([\p{Han}A-Za-z][\p{Han}A-Za-z0-9_-]{1,40})`)
)

func extractKnowledgeLinks(sourcePath, text string) []localKnowledgeLink {
	links := []localKnowledgeLink{}
	for _, match := range wikiLinkRe.FindAllStringSubmatch(text, -1) {
		target := strings.TrimSpace(match[1])
		label := target
		if len(match) > 2 && strings.TrimSpace(match[2]) != "" {
			label = strings.TrimSpace(match[2])
		}
		if target == "" {
			continue
		}
		links = append(links, localKnowledgeLink{
			SourcePath: sourcePath,
			Kind:       "wiki",
			Text:       label,
			Target:     target,
		})
		if len(links) >= 80 {
			return compactKnowledgeLinks(links)
		}
	}
	for _, match := range markdownLinkRe.FindAllStringSubmatch(text, -1) {
		label := strings.TrimSpace(match[1])
		target := strings.TrimSpace(match[2])
		if target == "" || strings.HasPrefix(target, "#") {
			continue
		}
		kind := "markdown"
		if strings.HasPrefix(strings.ToLower(target), "http://") || strings.HasPrefix(strings.ToLower(target), "https://") {
			kind = "external"
		}
		if label == "" {
			label = target
		}
		links = append(links, localKnowledgeLink{
			SourcePath: sourcePath,
			Kind:       kind,
			Text:       label,
			Target:     target,
		})
		if len(links) >= 80 {
			return compactKnowledgeLinks(links)
		}
	}
	return compactKnowledgeLinks(links)
}

func compactKnowledgeLinks(links []localKnowledgeLink) []localKnowledgeLink {
	seen := map[string]bool{}
	out := []localKnowledgeLink{}
	for _, link := range links {
		key := link.Kind + "\x00" + link.Target + "\x00" + link.Text
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, link)
		if len(out) >= 60 {
			break
		}
	}
	return out
}

func resolveKnowledgeLinks(parsed []parsedKnowledgeDocument) {
	pathToIndex := map[string]int{}
	titleToPath := map[string]string{}
	baseToPath := map[string]string{}
	for i := range parsed {
		pathToIndex[parsed[i].doc.Path] = i
		titleSlug := knowledgeSlug(parsed[i].doc.Title)
		if titleSlug != "" && titleToPath[titleSlug] == "" {
			titleToPath[titleSlug] = parsed[i].doc.Path
		}
		base := strings.TrimSuffix(filepath.Base(parsed[i].doc.Path), filepath.Ext(parsed[i].doc.Path))
		baseSlug := knowledgeSlug(base)
		if baseSlug != "" && baseToPath[baseSlug] == "" {
			baseToPath[baseSlug] = parsed[i].doc.Path
		}
	}

	for i := range parsed {
		sourcePath := parsed[i].doc.Path
		for linkIndex := range parsed[i].doc.OutgoingLinks {
			link := &parsed[i].doc.OutgoingLinks[linkIndex]
			targetPath := resolveKnowledgeTarget(sourcePath, *link, pathToIndex, titleToPath, baseToPath)
			if targetPath == "" {
				continue
			}
			link.TargetPath = targetPath
			link.Resolved = true
			targetIndex, ok := pathToIndex[targetPath]
			if !ok || targetPath == sourcePath {
				continue
			}
			parsed[targetIndex].doc.Backlinks = append(parsed[targetIndex].doc.Backlinks, localKnowledgeBacklink{
				SourcePath:  sourcePath,
				SourceTitle: parsed[i].doc.Title,
				Kind:        link.Kind,
				Text:        link.Text,
			})
		}
	}

	for i := range parsed {
		sort.SliceStable(parsed[i].doc.Backlinks, func(left, right int) bool {
			return parsed[i].doc.Backlinks[left].SourcePath < parsed[i].doc.Backlinks[right].SourcePath
		})
		if len(parsed[i].doc.Backlinks) > 40 {
			parsed[i].doc.Backlinks = parsed[i].doc.Backlinks[:40]
		}
	}
}

func resolveKnowledgeTarget(sourcePath string, link localKnowledgeLink, pathToIndex map[string]int, titleToPath, baseToPath map[string]string) string {
	target := stripKnowledgeTargetFragment(link.Target)
	if target == "" || link.Kind == "external" {
		return ""
	}
	if link.Kind == "wiki" {
		slug := knowledgeSlug(target)
		if path := titleToPath[slug]; path != "" {
			return path
		}
		if path := baseToPath[slug]; path != "" {
			return path
		}
		if path := baseToPath[knowledgeSlug(target+".md")]; path != "" {
			return path
		}
		return ""
	}

	candidates := []string{}
	if filepath.IsAbs(target) {
		candidates = append(candidates, filepath.Clean(target))
	} else {
		base := filepath.Dir(sourcePath)
		candidates = append(candidates, filepath.Clean(filepath.Join(base, target)))
		if filepath.Ext(target) == "" {
			candidates = append(candidates, filepath.Clean(filepath.Join(base, target+".md")))
			candidates = append(candidates, filepath.Clean(filepath.Join(base, target, "README.md")))
		}
	}
	for _, candidate := range candidates {
		if _, ok := pathToIndex[candidate]; ok {
			return candidate
		}
	}
	return ""
}

func stripKnowledgeTargetFragment(target string) string {
	target = strings.TrimSpace(target)
	if target == "" {
		return ""
	}
	for _, sep := range []string{"#", "?", "&"} {
		if idx := strings.Index(target, sep); idx >= 0 {
			target = target[:idx]
		}
	}
	return strings.TrimSpace(target)
}

func deriveKnowledgeConcepts(candidate localLibraryMarkdownCandidate, headings []localKnowledgeHeading, links []localKnowledgeLink, text string) []string {
	values := []string{}
	add := func(value string) {
		value = normalizeKnowledgeConcept(value)
		if value != "" {
			values = append(values, value)
		}
	}
	if candidate.ProjectName != "" {
		add(candidate.ProjectName)
	}
	add(localKnowledgeCategoryName(candidate.Category))
	for _, heading := range headings {
		if heading.Level <= 2 {
			add(heading.Text)
		}
	}
	for _, link := range links {
		if link.Kind == "wiki" {
			add(link.Target)
		}
	}
	for _, tag := range extractKnowledgeTags(text) {
		add(tag)
	}
	return compactLocalLibraryStrings(values, 16)
}

func extractKnowledgeTags(text string) []string {
	tags := []string{}
	if match := frontmatterTag.FindStringSubmatch(text); len(match) > 1 {
		raw := strings.TrimSpace(strings.Trim(match[1], "[]"))
		for _, part := range strings.Split(raw, ",") {
			tags = append(tags, strings.Trim(strings.TrimSpace(part), `"'`))
		}
	}
	for _, match := range inlineTagRe.FindAllStringSubmatch(text, -1) {
		if len(match) > 2 {
			tags = append(tags, match[2])
		}
		if len(tags) >= 20 {
			break
		}
	}
	return compactLocalLibraryStrings(tags, 20)
}

func localKnowledgeCategoryName(category string) string {
	switch category {
	case "skill":
		return "Skill"
	case "agent-instructions":
		return "Agent Instructions"
	case "codex-note":
		return "Codex"
	case "general-playbook":
		return "Playbook"
	case "learning-note":
		return "Learning"
	case "project-note":
		return "Project Notes"
	default:
		return category
	}
}

func normalizeKnowledgeConcept(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "[]#`*_ \t\r\n")
	value = strings.ReplaceAll(value, "\\", "/")
	if strings.Contains(value, "/") {
		value = filepath.Base(value)
	}
	value = strings.TrimSuffix(value, filepath.Ext(value))
	value = strings.ReplaceAll(value, "_", " ")
	value = strings.ReplaceAll(value, "-", " ")
	value = strings.Join(strings.Fields(value), " ")
	if value == "" {
		return ""
	}
	runeCount := utf8.RuneCountInString(value)
	if runeCount < 2 || runeCount > 48 {
		return ""
	}
	lower := strings.ToLower(value)
	stop := map[string]bool{
		"readme": true, "index": true, "overview": true, "untitled": true, "docs": true, "doc": true,
		"文档": true, "说明": true, "概览": true, "目录": true, "摘要": true,
	}
	if stop[lower] {
		return ""
	}
	return value
}

func buildKnowledgeConcepts(docs []localKnowledgeDocument) []localKnowledgeConcept {
	type conceptAccumulator struct {
		name      string
		category  string
		docs      map[string]bool
		related   map[string]int
		mentionCt int
	}
	acc := map[string]*conceptAccumulator{}
	for _, doc := range docs {
		docConcepts := compactLocalLibraryStrings(doc.Concepts, 16)
		for _, concept := range docConcepts {
			slug := knowledgeSlug(concept)
			if slug == "" {
				continue
			}
			if acc[slug] == nil {
				acc[slug] = &conceptAccumulator{
					name:     concept,
					category: conceptCategory(concept, doc.Category),
					docs:     map[string]bool{},
					related:  map[string]int{},
				}
			}
			acc[slug].docs[doc.Path] = true
			acc[slug].mentionCt++
			for _, related := range docConcepts {
				relatedSlug := knowledgeSlug(related)
				if relatedSlug == "" || relatedSlug == slug {
					continue
				}
				acc[slug].related[related]++
			}
		}
	}

	concepts := make([]localKnowledgeConcept, 0, len(acc))
	for slug, item := range acc {
		paths := make([]string, 0, len(item.docs))
		for path := range item.docs {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		relatedNames := make([]string, 0, len(item.related))
		for name := range item.related {
			relatedNames = append(relatedNames, name)
		}
		sort.SliceStable(relatedNames, func(i, j int) bool {
			if item.related[relatedNames[i]] != item.related[relatedNames[j]] {
				return item.related[relatedNames[i]] > item.related[relatedNames[j]]
			}
			return relatedNames[i] < relatedNames[j]
		})
		if len(relatedNames) > 8 {
			relatedNames = relatedNames[:8]
		}
		concepts = append(concepts, localKnowledgeConcept{
			Name:          item.name,
			Slug:          slug,
			Category:      item.category,
			Count:         len(paths),
			DocumentPaths: paths,
			Related:       relatedNames,
		})
	}
	sort.SliceStable(concepts, func(i, j int) bool {
		if concepts[i].Count != concepts[j].Count {
			return concepts[i].Count > concepts[j].Count
		}
		return concepts[i].Name < concepts[j].Name
	})
	if len(concepts) > 240 {
		concepts = concepts[:240]
	}
	return concepts
}

func conceptCategory(concept, fallback string) string {
	lower := strings.ToLower(concept)
	switch {
	case strings.Contains(lower, "skill"):
		return "skill"
	case strings.Contains(lower, "mcp"):
		return "mcp"
	case strings.Contains(lower, "codex") || strings.Contains(lower, "agent"):
		return "agent"
	case strings.Contains(lower, "deploy") || strings.Contains(lower, "release") || strings.Contains(concept, "部署") || strings.Contains(concept, "发布"):
		return "delivery"
	case strings.Contains(lower, "research") || strings.Contains(concept, "调研"):
		return "research"
	default:
		if fallback == "" {
			return "concept"
		}
		return fallback
	}
}

func buildKnowledgeTree(projects []localLibraryProjectCandidate, docs []localKnowledgeDocument, concepts []localKnowledgeConcept) []localKnowledgeTreeNode {
	docsByPath := map[string]localKnowledgeDocument{}
	for _, doc := range docs {
		docsByPath[doc.Path] = doc
	}

	projectGroups := map[string][]localKnowledgeDocument{}
	for _, doc := range docs {
		projectKey := doc.ProjectPath
		if projectKey == "" {
			projectKey = "unassigned"
		}
		projectGroups[projectKey] = append(projectGroups[projectKey], doc)
	}
	projectNameByPath := map[string]string{}
	for _, project := range projects {
		projectNameByPath[project.Path] = project.Name
	}
	projectNodes := make([]localKnowledgeTreeNode, 0, len(projectGroups))
	for projectPath, projectDocs := range projectGroups {
		sort.SliceStable(projectDocs, func(i, j int) bool {
			if projectDocs[i].Category != projectDocs[j].Category {
				return projectDocs[i].Category < projectDocs[j].Category
			}
			return projectDocs[i].Path < projectDocs[j].Path
		})
		label := projectNameByPath[projectPath]
		if projectPath == "unassigned" {
			label = "未归属项目"
		} else if label == "" {
			label = filepath.Base(projectPath)
		}
		projectNode := localKnowledgeTreeNode{
			ID:    "project:" + knowledgeID(projectPath),
			Kind:  "project",
			Label: label,
			Path:  projectPath,
			Count: len(projectDocs),
		}
		categoryDocs := map[string][]localKnowledgeDocument{}
		for _, doc := range projectDocs {
			categoryDocs[doc.Category] = append(categoryDocs[doc.Category], doc)
		}
		categories := make([]string, 0, len(categoryDocs))
		for category := range categoryDocs {
			categories = append(categories, category)
		}
		sort.Strings(categories)
		for _, category := range categories {
			children := []localKnowledgeTreeNode{}
			for _, doc := range firstKnowledgeDocs(categoryDocs[category], 80) {
				children = append(children, knowledgeDocTreeNode(doc))
			}
			projectNode.Children = append(projectNode.Children, localKnowledgeTreeNode{
				ID:       "category:" + knowledgeID(projectPath+":"+category),
				Kind:     "category",
				Label:    localKnowledgeCategoryName(category),
				Count:    len(categoryDocs[category]),
				Children: children,
			})
		}
		projectNodes = append(projectNodes, projectNode)
	}
	sort.SliceStable(projectNodes, func(i, j int) bool {
		if projectNodes[i].Count != projectNodes[j].Count {
			return projectNodes[i].Count > projectNodes[j].Count
		}
		return projectNodes[i].Label < projectNodes[j].Label
	})

	conceptNodes := []localKnowledgeTreeNode{}
	for _, concept := range firstKnowledgeConcepts(concepts, 80) {
		children := []localKnowledgeTreeNode{}
		for _, path := range firstKnowledgePaths(concept.DocumentPaths, 20) {
			if doc, ok := docsByPath[path]; ok {
				children = append(children, knowledgeDocTreeNode(doc))
			}
		}
		conceptNodes = append(conceptNodes, localKnowledgeTreeNode{
			ID:       "concept:" + concept.Slug,
			Kind:     "concept",
			Label:    concept.Name,
			Count:    concept.Count,
			Children: children,
		})
	}

	linkedDocs := []localKnowledgeDocument{}
	for _, doc := range docs {
		if len(doc.Backlinks) > 0 || len(doc.OutgoingLinks) > 0 {
			linkedDocs = append(linkedDocs, doc)
		}
	}
	sort.SliceStable(linkedDocs, func(i, j int) bool {
		left := len(linkedDocs[i].Backlinks) + len(linkedDocs[i].OutgoingLinks)
		right := len(linkedDocs[j].Backlinks) + len(linkedDocs[j].OutgoingLinks)
		if left != right {
			return left > right
		}
		return linkedDocs[i].Path < linkedDocs[j].Path
	})
	linkNodes := []localKnowledgeTreeNode{}
	for _, doc := range firstKnowledgeDocs(linkedDocs, 80) {
		linkNodes = append(linkNodes, knowledgeDocTreeNode(doc))
	}

	return []localKnowledgeTreeNode{
		{ID: "projects", Kind: "section", Label: "项目", Count: len(projectNodes), Children: firstKnowledgeNodes(projectNodes, 80)},
		{ID: "concepts", Kind: "section", Label: "概念", Count: len(concepts), Children: conceptNodes},
		{ID: "links", Kind: "section", Label: "链接关系", Count: len(linkNodes), Children: linkNodes},
	}
}

func buildKnowledgeCompilePlan(index *localKnowledgeIndexResponse) localKnowledgeCompilePlan {
	sourcePaths := []string{}
	for _, doc := range firstKnowledgeDocs(index.Documents, 120) {
		sourcePaths = append(sourcePaths, doc.Path)
	}
	sourceDirs := []string{}
	for _, root := range index.Roots {
		if root.Scanned {
			sourceDirs = append(sourceDirs, root.Path)
		}
	}
	steps := []string{
		"读取选中的原始 Markdown，不改写原文件。",
		"为每个资料文件生成 3-5 句摘要，保留事实来源路径。",
		"提取稳定概念，按 Skill、MCP、项目事实、研究资料、交付记录分类。",
		"为高频概念撰写独立 Markdown 概念页，并使用 [[概念名]] 互相链接。",
		"生成反向链接表和孤立文档清单，方便下一次整理。",
	}
	prompt := buildKnowledgeCompilePrompt(sourcePaths, index.Concepts)
	return localKnowledgeCompilePlan{
		OutputDir:   ".vola/index",
		SourceDirs:  sourceDirs,
		Steps:       steps,
		Prompt:      prompt,
		SourcePaths: sourcePaths,
	}
}

func buildKnowledgeCompilePrompt(sourcePaths []string, concepts []localKnowledgeConcept) string {
	var b strings.Builder
	b.WriteString("请把下面的本地 Markdown 资料整理成一个结构化知识索引。\n\n")
	b.WriteString("要求：\n")
	b.WriteString("- 不改写原始文件，只在 `.vola/index/` 下生成索引 Markdown。\n")
	b.WriteString("- 每个源文件生成 3-5 句资料摘要，摘要后标注真实路径。\n")
	b.WriteString("- 提取稳定概念，为高频概念写独立概念页。\n")
	b.WriteString("- 使用 Obsidian 风格 `[[概念名]]` 建立内容间链接。\n")
	b.WriteString("- 生成 `README.md`、`concepts.md`、`backlinks.md`、`orphans.md` 四个入口文件。\n")
	b.WriteString("- 有不确定处写进 `open-questions.md`，不要编造。\n\n")
	if len(concepts) > 0 {
		b.WriteString("候选概念：\n")
		for _, concept := range firstKnowledgeConcepts(concepts, 24) {
			b.WriteString(fmt.Sprintf("- %s (%d 个文件)\n", concept.Name, concept.Count))
		}
		b.WriteString("\n")
	}
	b.WriteString("源文件路径：\n")
	for _, path := range sourcePaths {
		b.WriteString("- ")
		b.WriteString(path)
		b.WriteString("\n")
	}
	return b.String()
}

func knowledgeDocTreeNode(doc localKnowledgeDocument) localKnowledgeTreeNode {
	return localKnowledgeTreeNode{
		ID:    "doc:" + doc.ID,
		Kind:  "document",
		Label: doc.Title,
		Path:  doc.Path,
		Count: len(doc.Backlinks) + len(doc.OutgoingLinks),
	}
}

func firstKnowledgeDocs(values []localKnowledgeDocument, limit int) []localKnowledgeDocument {
	if len(values) <= limit {
		return values
	}
	return values[:limit]
}

func firstKnowledgeConcepts(values []localKnowledgeConcept, limit int) []localKnowledgeConcept {
	if len(values) <= limit {
		return values
	}
	return values[:limit]
}

func firstKnowledgePaths(values []string, limit int) []string {
	if len(values) <= limit {
		return values
	}
	return values[:limit]
}

func firstKnowledgeNodes(values []localKnowledgeTreeNode, limit int) []localKnowledgeTreeNode {
	if len(values) <= limit {
		return values
	}
	return values[:limit]
}

func suggestedKnowledgeOutputPath(candidate localLibraryMarkdownCandidate) string {
	project := candidate.ProjectName
	if project == "" {
		project = "local"
	}
	name := knowledgeSlug(candidate.Title)
	if name == "" {
		name = knowledgeSlug(filepath.Base(candidate.Path))
	}
	if name == "" {
		name = knowledgeID(candidate.Path)
	}
	return filepath.ToSlash(filepath.Join(".vola", "index", project, name+".md"))
}

func knowledgeAnchor(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			return r
		case unicode.IsSpace(r), r == '-', r == '_':
			return '-'
		default:
			return -1
		}
	}, value)
	value = strings.Trim(value, "-")
	for strings.Contains(value, "--") {
		value = strings.ReplaceAll(value, "--", "-")
	}
	return value
}

func knowledgeSlug(value string) string {
	value = normalizeKnowledgeConcept(value)
	if value == "" {
		return ""
	}
	return knowledgeAnchor(value)
}

func knowledgeID(value string) string {
	sum := sha1.Sum([]byte(value))
	return hex.EncodeToString(sum[:])[:12]
}

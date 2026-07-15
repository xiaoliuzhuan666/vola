package api

import (
	"crypto/sha256"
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
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	localContextSearchVersion       = "vola.local_context_search/v1"
	localContextReadSnippetsVersion = "vola.local_context_read_snippets/v1"
	defaultLocalContextSearchLimit  = 10
	maxLocalContextSearchLimit      = 50
	defaultLocalContextSnippetChars = 1200
	maxLocalContextSnippetChars     = 4000
	maxLocalContextQueryChars       = 1000
)

type localContextSearchRequest struct {
	Query    string `json:"query"`
	Limit    int    `json:"limit,omitempty"`
	Project  string `json:"project,omitempty"`
	Category string `json:"category,omitempty"`
}

type localContextSearchResult struct {
	Path        string   `json:"path"`
	Title       string   `json:"title"`
	ProjectName string   `json:"project_name,omitempty"`
	ProjectPath string   `json:"project_path,omitempty"`
	Category    string   `json:"category,omitempty"`
	Score       int      `json:"score"`
	Snippet     string   `json:"snippet,omitempty"`
	Concepts    []string `json:"concepts,omitempty"`
	Headings    []string `json:"headings,omitempty"`
	UpdatedAt   string   `json:"updated_at,omitempty"`
	SizeBytes   int64    `json:"size_bytes,omitempty"`
}

type localContextSearchResponse struct {
	Version     string                     `json:"version"`
	GeneratedAt string                     `json:"generated_at"`
	Query       string                     `json:"query"`
	TaskID      string                     `json:"task_id,omitempty"`
	Results     []localContextSearchResult `json:"results"`
	Warning     string                     `json:"warning,omitempty"`
}

type localContextReadSnippetsRequest struct {
	Paths    []string `json:"paths"`
	Query    string   `json:"query,omitempty"`
	MaxChars int      `json:"max_chars,omitempty"`
}

type localContextSnippetResult struct {
	Path          string `json:"path"`
	Title         string `json:"title"`
	Snippet       string `json:"snippet"`
	StartLine     int    `json:"start_line,omitempty"`
	EndLine       int    `json:"end_line,omitempty"`
	Truncated     bool   `json:"truncated"`
	SourceMode    string `json:"source_mode"`
	ReadChecksum  string `json:"read_checksum"`
	ChecksumScope string `json:"checksum_scope"`
	Warning       string `json:"warning,omitempty"`
}

type localContextReadSnippetsResponse struct {
	Version     string                      `json:"version"`
	GeneratedAt string                      `json:"generated_at"`
	Query       string                      `json:"query,omitempty"`
	TaskID      string                      `json:"task_id,omitempty"`
	Snippets    []localContextSnippetResult `json:"snippets"`
	Warnings    []string                    `json:"warnings,omitempty"`
}

func (s *Server) handleLocalContextSearch(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local context search is only available in local mode")
		return
	}
	var req localContextSearchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		respondValidationError(w, "query", "query is required")
		return
	}
	if utf8.RuneCountInString(req.Query) > maxLocalContextQueryChars {
		respondValidationError(w, "query", "query must not exceed 1000 characters")
		return
	}
	limit := req.Limit
	if limit <= 0 {
		limit = defaultLocalContextSearchLimit
	}
	if limit > maxLocalContextSearchLimit {
		limit = maxLocalContextSearchLimit
	}
	userID, _ := userIDFromCtx(r.Context())
	task, index, ok := s.latestDoneLocalKnowledgeIndex(userID)
	if !ok {
		respondError(w, http.StatusNotFound, ErrCodeNotFound, "run a local library index task before searching local context")
		return
	}
	results, taskID, ftsErr := searchLocalContextFTS(r.Context(), req, limit)
	warning := ""
	if ftsErr != nil {
		warning = "local FTS search unavailable; used latest index cache: " + ftsErr.Error()
	}
	if len(results) == 0 {
		results = searchLocalKnowledgeIndex(index, req, limit)
		taskID = task.id
	}
	if taskID == "" {
		taskID = task.id
	}
	respondOK(w, localContextSearchResponse{
		Version:     localContextSearchVersion,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Query:       req.Query,
		TaskID:      taskID,
		Results:     results,
		Warning:     warning,
	})
}

func (s *Server) handleLocalContextReadSnippets(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local context snippets are only available in local mode")
		return
	}
	var req localContextReadSnippetsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	req.Paths = compactLocalLibraryStrings(req.Paths, 24)
	if len(req.Paths) == 0 {
		respondValidationError(w, "paths", "at least one path is required")
		return
	}
	maxChars := req.MaxChars
	if maxChars <= 0 {
		maxChars = defaultLocalContextSnippetChars
	}
	if maxChars > maxLocalContextSnippetChars {
		maxChars = maxLocalContextSnippetChars
	}
	userID, _ := userIDFromCtx(r.Context())
	task, index, ok := s.latestDoneLocalKnowledgeIndex(userID)
	if !ok {
		respondError(w, http.StatusNotFound, ErrCodeNotFound, "run a local library index task before reading local context")
		return
	}
	snippets, warnings := readLocalContextSnippets(index, req.Paths, req.Query, maxChars)
	respondOK(w, localContextReadSnippetsResponse{
		Version:     localContextReadSnippetsVersion,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Query:       strings.TrimSpace(req.Query),
		TaskID:      task.id,
		Snippets:    snippets,
		Warnings:    warnings,
	})
}

func (s *Server) latestDoneLocalKnowledgeIndex(userID uuid.UUID) (*localKnowledgeIndexTask, *localKnowledgeIndexResponse, bool) {
	task, ok := s.latestLocalKnowledgeIndexTask(userID)
	if !ok {
		return nil, nil, false
	}
	result, status := task.resultSnapshot()
	if status != localKnowledgeIndexTaskDone || result == nil {
		return task, nil, false
	}
	return task, result, true
}

func searchLocalKnowledgeIndex(index *localKnowledgeIndexResponse, req localContextSearchRequest, limit int) []localContextSearchResult {
	if index == nil || limit <= 0 {
		return nil
	}
	query := strings.TrimSpace(req.Query)
	terms := localContextQueryTerms(query)
	results := []localContextSearchResult{}
	projectFilter := strings.ToLower(strings.TrimSpace(req.Project))
	categoryFilter := strings.ToLower(strings.TrimSpace(req.Category))
	for _, doc := range index.Documents {
		if projectFilter != "" && !strings.Contains(strings.ToLower(doc.ProjectName+" "+doc.ProjectPath), projectFilter) {
			continue
		}
		if categoryFilter != "" && strings.ToLower(doc.Category) != categoryFilter {
			continue
		}
		score := scoreLocalContextDocument(doc, query, terms)
		if score <= 0 {
			continue
		}
		results = append(results, localContextSearchResult{
			Path:        doc.Path,
			Title:       doc.Title,
			ProjectName: doc.ProjectName,
			ProjectPath: doc.ProjectPath,
			Category:    doc.Category,
			Score:       score,
			Snippet:     localContextCachedSnippet(doc, terms),
			Concepts:    append([]string{}, firstKnowledgeStrings(doc.Concepts, 8)...),
			Headings:    append([]string{}, firstKnowledgeStrings(doc.Headings, 24)...),
			UpdatedAt:   doc.UpdatedAt,
			SizeBytes:   doc.SizeBytes,
		})
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		if results[i].UpdatedAt != results[j].UpdatedAt {
			return results[i].UpdatedAt > results[j].UpdatedAt
		}
		return results[i].Path < results[j].Path
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results
}

func scoreLocalContextDocument(doc localKnowledgeDocument, query string, terms []string) int {
	if len(terms) == 0 {
		return 0
	}
	title := strings.ToLower(doc.Title)
	pathValue := strings.ToLower(doc.Path)
	project := strings.ToLower(doc.ProjectName + " " + doc.ProjectPath)
	category := strings.ToLower(doc.Category)
	summary := strings.ToLower(doc.Summary + " " + doc.Excerpt)
	headings := strings.ToLower(strings.Join(doc.Headings, " "))
	concepts := strings.ToLower(strings.Join(doc.Concepts, " "))
	full := strings.Join([]string{title, pathValue, project, category, summary, headings, concepts}, " ")
	score := 0
	if strings.Contains(full, strings.ToLower(query)) {
		score += 25
	}
	for _, term := range terms {
		switch {
		case strings.Contains(title, term):
			score += 30
		case strings.Contains(concepts, term):
			score += 18
		case strings.Contains(headings, term):
			score += 14
		case strings.Contains(pathValue, term):
			score += 10
		case strings.Contains(summary, term):
			score += 8
		case strings.Contains(project, term) || strings.Contains(category, term):
			score += 6
		}
	}
	return score
}

func localContextCachedSnippet(doc localKnowledgeDocument, terms []string) string {
	candidates := []string{doc.Summary, doc.Excerpt, strings.Join(doc.Headings, " / "), strings.Join(doc.Concepts, ", ")}
	for _, candidate := range candidates {
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		lower := strings.ToLower(candidate)
		for _, term := range terms {
			if strings.Contains(lower, term) {
				return localLibrarySnippet(candidate)
			}
		}
	}
	for _, candidate := range candidates {
		if strings.TrimSpace(candidate) != "" {
			return localLibrarySnippet(candidate)
		}
	}
	return ""
}

func readLocalContextSnippets(index *localKnowledgeIndexResponse, paths []string, query string, maxChars int) ([]localContextSnippetResult, []string) {
	docs := map[string]localKnowledgeDocument{}
	for _, doc := range index.Documents {
		docs[filepath.Clean(doc.Path)] = doc
	}
	terms := localContextQueryTerms(query)
	results := []localContextSnippetResult{}
	warnings := []string{}
	for _, rawPath := range paths {
		pathValue := filepath.Clean(strings.TrimSpace(rawPath))
		doc, ok := docs[pathValue]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("%s is not in the latest local context index", rawPath))
			continue
		}
		result, err := readLocalContextSnippet(doc, terms, maxChars)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", rawPath, err))
			continue
		}
		results = append(results, result)
	}
	return results, compactLocalLibraryStrings(warnings, 24)
}

func readLocalContextSnippet(doc localKnowledgeDocument, terms []string, maxChars int) (localContextSnippetResult, error) {
	pathValue := filepath.Clean(doc.Path)
	if reason := localLibraryRootScanSkipReason(pathValue); reason != "" {
		return localContextSnippetResult{}, fmt.Errorf("read skipped: %s", reason)
	}
	if !isMarkdownFilename(filepath.Base(pathValue)) {
		return localContextSnippetResult{}, fmt.Errorf("only Markdown snippets can be read now")
	}
	if isSensitiveLocalMarkdownPath(pathValue) {
		return localContextSnippetResult{}, fmt.Errorf("sensitive-looking Markdown files are not read automatically")
	}
	if hasSymlink, err := localPathHasSymlinkComponent(pathValue); err != nil {
		return localContextSnippetResult{}, err
	} else if hasSymlink {
		return localContextSnippetResult{}, fmt.Errorf("symlinked files are not read automatically")
	}
	info, err := os.Stat(pathValue)
	if err != nil {
		return localContextSnippetResult{}, err
	}
	if info.IsDir() {
		return localContextSnippetResult{}, fmt.Errorf("path is a directory")
	}
	data, err := readFilePrefix(pathValue, maxKnowledgeIndexReadBytes)
	if err != nil {
		return localContextSnippetResult{}, err
	}
	if !utf8.Valid(data) {
		data = []byte(strings.ToValidUTF8(string(data), ""))
	}
	text := string(data)
	snippet, startLine, endLine := localContextSnippetFromText(text, terms, maxChars)
	checksum := sha256.Sum256(data)
	checksumScope := "full_file"
	if info.Size() > int64(len(data)) {
		checksumScope = "read_prefix"
	}
	return localContextSnippetResult{
		Path:          pathValue,
		Title:         firstNonEmpty(doc.Title, markdownTitleFromFilename(pathValue)),
		Snippet:       snippet,
		StartLine:     startLine,
		EndLine:       endLine,
		Truncated:     info.Size() > int64(len(data)) || len(snippet) < len(text),
		SourceMode:    "original",
		ReadChecksum:  fmt.Sprintf("%x", checksum),
		ChecksumScope: checksumScope,
	}, nil
}

func localContextSnippetFromText(text string, terms []string, maxChars int) (string, int, int) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", 0, 0
	}
	lower := strings.ToLower(text)
	index := -1
	for _, term := range terms {
		if termIndex := strings.Index(lower, term); termIndex >= 0 && (index == -1 || termIndex < index) {
			index = termIndex
		}
	}
	if index < 0 {
		index = 0
	}
	start := index - maxChars/3
	if start < 0 {
		start = 0
	}
	end := start + maxChars
	if end > len(text) {
		end = len(text)
		start = max(0, end-maxChars)
	}
	for start > 0 && text[start-1] != '\n' {
		start--
	}
	for end < len(text) && text[end-1] != '\n' {
		end++
	}
	snippet := strings.TrimSpace(text[start:end])
	startLine := 1 + strings.Count(text[:start], "\n")
	endLine := startLine + strings.Count(snippet, "\n")
	return snippet, startLine, endLine
}

func localContextQueryTerms(query string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	query = strings.NewReplacer("\n", " ", "\t", " ", "，", " ", ",", " ", "。", " ", ".", " ", "：", " ", ":", " ").Replace(query)
	return compactLocalLibraryStrings(strings.Fields(query), 16)
}

func firstKnowledgeStrings(values []string, limit int) []string {
	if limit <= 0 || len(values) <= limit {
		return values
	}
	return values[:limit]
}

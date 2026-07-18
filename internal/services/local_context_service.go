package services

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/agi-bar/vola/internal/runtimecfg"
	_ "modernc.org/sqlite"
)

const (
	LocalContextFTSVersion          = "vola.local_context_fts/v1"
	MaxLocalContextReadBytes        = 256 * 1024
	DefaultLocalContextSearchLimit  = 10
	MaxLocalContextSearchLimit      = 50
	DefaultLocalContextSnippetChars = 1200
	MaxLocalContextSnippetChars     = 4000
	MaxLocalContextQueryChars       = 1000
)

type LocalContextService struct{}

type LocalContextDocument struct {
	Path        string
	Title       string
	ProjectName string
	ProjectPath string
	Category    string
	Summary     string
	Excerpt     string
	Concepts    []string
	Headings    []string
	UpdatedAt   string
	SizeBytes   int64
}

type LocalContextSearchRequest struct {
	Query    string
	Limit    int
	Project  string
	Category string
}

type LocalContextSearchResult struct {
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

type LocalContextSnippetResult struct {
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

func NewLocalContextService() *LocalContextService {
	return &LocalContextService{}
}

func (s *LocalContextService) ClearIndex(ctx context.Context) error {
	db, err := openLocalContextFTS(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM local_context_documents_fts`); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM local_context_meta`); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *LocalContextService) SaveIndex(ctx context.Context, taskID string, docs []LocalContextDocument) error {
	db, err := openLocalContextFTS(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM local_context_documents_fts`); err != nil {
		_ = tx.Rollback()
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO local_context_documents_fts (
		task_id, path, title, project_name, project_path, category, summary, excerpt, concepts, headings, updated_at, size_bytes
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	for _, doc := range docs {
		if _, err := stmt.ExecContext(ctx,
			taskID,
			doc.Path,
			doc.Title,
			doc.ProjectName,
			doc.ProjectPath,
			doc.Category,
			doc.Summary,
			doc.Excerpt,
			strings.Join(doc.Concepts, " "),
			strings.Join(doc.Headings, "\n"),
			doc.UpdatedAt,
			doc.SizeBytes,
		); err != nil {
			_ = stmt.Close()
			_ = tx.Rollback()
			return err
		}
	}
	if err := stmt.Close(); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO local_context_meta (key, value) VALUES ('version', ?)`, LocalContextFTSVersion); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO local_context_meta (key, value) VALUES ('latest_task_id', ?)`, taskID); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *LocalContextService) Search(ctx context.Context, req LocalContextSearchRequest) ([]LocalContextSearchResult, string, error) {
	if utf8.RuneCountInString(req.Query) > MaxLocalContextQueryChars {
		return nil, "", fmt.Errorf("local context query exceeds %d characters", MaxLocalContextQueryChars)
	}
	terms := LocalContextQueryTerms(req.Query)
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultLocalContextSearchLimit
	}
	if limit > MaxLocalContextSearchLimit {
		limit = MaxLocalContextSearchLimit
	}
	if len(terms) == 0 {
		return nil, "", nil
	}
	db, err := openLocalContextFTS(ctx)
	if err != nil {
		return nil, "", err
	}
	defer db.Close()
	matchQuery := localContextFTSMatchQuery(terms)
	projectFilter := "%" + strings.ToLower(strings.TrimSpace(req.Project)) + "%"
	categoryFilter := strings.ToLower(strings.TrimSpace(req.Category))
	rows, err := db.QueryContext(ctx, `SELECT
			task_id,
			path,
			title,
			project_name,
			project_path,
			category,
			snippet(local_context_documents_fts, 6, '', '', ' ... ', 24) AS snippet,
			concepts,
			headings,
			updated_at,
			size_bytes,
			bm25(local_context_documents_fts) AS rank
		FROM local_context_documents_fts
		WHERE local_context_documents_fts MATCH ?
			AND (? = '' OR lower(project_name || ' ' || project_path) LIKE ?)
			AND (? = '' OR lower(category) = ?)
		ORDER BY rank ASC
		LIMIT ?`, matchQuery, strings.TrimSpace(req.Project), projectFilter, categoryFilter, categoryFilter, limit)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	results := []LocalContextSearchResult{}
	taskID := ""
	rank := 0
	for rows.Next() {
		var result LocalContextSearchResult
		var concepts string
		var headings string
		var sizeBytes int64
		var bm25 float64
		if err := rows.Scan(&taskID, &result.Path, &result.Title, &result.ProjectName, &result.ProjectPath, &result.Category, &result.Snippet, &concepts, &headings, &result.UpdatedAt, &sizeBytes, &bm25); err != nil {
			return nil, "", err
		}
		result.SizeBytes = sizeBytes
		result.Concepts = firstLocalContextStrings(compactLocalContextStrings(strings.Fields(concepts), 0), 8)
		result.Headings = firstLocalContextStrings(compactLocalContextStrings(strings.Split(headings, "\n"), 0), 24)
		result.Score = max(1, 1000-rank)
		results = append(results, result)
		rank++
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	return results, taskID, nil
}

func localContextFTSMatchQuery(terms []string) string {
	quoted := make([]string, 0, len(terms))
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		quoted = append(quoted, `"`+strings.ReplaceAll(term, `"`, `""`)+`"`)
	}
	return strings.Join(quoted, " ")
}

func (s *LocalContextService) ReadSnippets(ctx context.Context, paths []string, query string, maxChars int) ([]LocalContextSnippetResult, []string) {
	paths = compactLocalContextStrings(paths, 24)
	if maxChars <= 0 {
		maxChars = DefaultLocalContextSnippetChars
	}
	if maxChars > MaxLocalContextSnippetChars {
		maxChars = MaxLocalContextSnippetChars
	}
	indexed, err := s.indexedDocuments(ctx, paths)
	if err != nil {
		return nil, []string{err.Error()}
	}
	terms := LocalContextQueryTerms(query)
	results := []LocalContextSnippetResult{}
	warnings := []string{}
	for _, rawPath := range paths {
		pathValue := filepath.Clean(strings.TrimSpace(rawPath))
		title, ok := indexed[pathValue]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("%s is not in the local context FTS index", rawPath))
			continue
		}
		result, err := readLocalContextSnippetFile(pathValue, title, terms, maxChars)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", rawPath, err))
			continue
		}
		results = append(results, result)
	}
	return results, compactLocalContextStrings(warnings, 24)
}

func (s *LocalContextService) indexedDocuments(ctx context.Context, paths []string) (map[string]string, error) {
	db, err := openLocalContextFTS(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	out := map[string]string{}
	for _, rawPath := range paths {
		pathValue := filepath.Clean(strings.TrimSpace(rawPath))
		if pathValue == "" {
			continue
		}
		var title string
		if err := db.QueryRowContext(ctx, `SELECT title FROM local_context_documents_fts WHERE path = ? LIMIT 1`, pathValue).Scan(&title); err != nil {
			if err == sql.ErrNoRows {
				continue
			}
			return nil, err
		}
		out[pathValue] = title
	}
	return out, nil
}

func openLocalContextFTS(ctx context.Context) (*sql.DB, error) {
	dbPath, err := LocalContextFTSPath()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	if err := initLocalContextFTS(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func LocalContextFTSPath() (string, error) {
	base := filepath.Dir(runtimecfg.DefaultSQLitePath())
	if strings.TrimSpace(base) == "" || base == "." {
		return "", fmt.Errorf("local app data directory is unavailable")
	}
	return filepath.Join(base, "cache", "local-context", "search.db"), nil
}

func initLocalContextFTS(ctx context.Context, db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS local_context_meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS local_context_documents_fts USING fts5(
			task_id UNINDEXED,
			path UNINDEXED,
			title,
			project_name,
			project_path,
			category,
			summary,
			excerpt,
			concepts,
			headings,
			updated_at UNINDEXED,
			size_bytes UNINDEXED,
			tokenize='unicode61'
		);`,
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func readLocalContextSnippetFile(pathValue, title string, terms []string, maxChars int) (LocalContextSnippetResult, error) {
	pathValue = filepath.Clean(pathValue)
	if !strings.HasSuffix(strings.ToLower(filepath.Base(pathValue)), ".md") {
		return LocalContextSnippetResult{}, fmt.Errorf("only Markdown snippets can be read now")
	}
	if reason := localContextReadSkipReason(pathValue); reason != "" {
		return LocalContextSnippetResult{}, fmt.Errorf("read skipped: %s", reason)
	}
	if hasSymlink, err := localContextPathHasSymlinkComponent(pathValue); err != nil {
		return LocalContextSnippetResult{}, err
	} else if hasSymlink {
		return LocalContextSnippetResult{}, fmt.Errorf("symlinked files are not read automatically")
	}
	info, err := os.Stat(pathValue)
	if err != nil {
		return LocalContextSnippetResult{}, err
	}
	if info.IsDir() {
		return LocalContextSnippetResult{}, fmt.Errorf("path is a directory")
	}
	data, err := readLocalContextFilePrefix(pathValue, MaxLocalContextReadBytes)
	if err != nil {
		return LocalContextSnippetResult{}, err
	}
	if !utf8.Valid(data) {
		data = []byte(strings.ToValidUTF8(string(data), ""))
	}
	text := string(data)
	snippet, startLine, endLine := LocalContextSnippetFromText(text, terms, maxChars)
	checksum := sha256.Sum256(data)
	checksumScope := "full_file"
	if info.Size() > int64(len(data)) {
		checksumScope = "read_prefix"
	}
	return LocalContextSnippetResult{
		Path:          pathValue,
		Title:         firstLocalContextNonEmpty(title, localContextTitleFromFilename(pathValue)),
		Snippet:       snippet,
		StartLine:     startLine,
		EndLine:       endLine,
		Truncated:     info.Size() > int64(len(data)) || len(snippet) < len(text),
		SourceMode:    "original",
		ReadChecksum:  fmt.Sprintf("%x", checksum),
		ChecksumScope: checksumScope,
	}, nil
}

func localContextReadSkipReason(pathValue string) string {
	clean := filepath.Clean(pathValue)
	lower := strings.ToLower(filepath.ToSlash(clean))
	for _, keyword := range []string{"secret", "token", "credential", "password", "passwd", "api-key", "apikey", "recovery", "账号", "密码", "密钥", "授权", "凭证"} {
		if strings.Contains(lower, strings.ToLower(keyword)) {
			return "sensitive-looking Markdown files are not read automatically"
		}
	}
	for _, protected := range []string{"/Applications", "/System", "/Library", "/Network", "/Volumes"} {
		if localContextPathWithin(clean, filepath.Clean(protected)) {
			return "system or application folders are not read automatically"
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	home = filepath.Clean(home)
	if localContextToolPathAllowed(clean, home) {
		return ""
	}
	for _, name := range []string{"Desktop", "Documents", "Downloads", "Music", "Pictures", "Movies", "Library", "Applications"} {
		if localContextPathWithin(clean, filepath.Join(home, name)) {
			return "protected user folders are not read automatically"
		}
	}
	return ""
}

func localContextToolPathAllowed(pathValue, home string) bool {
	for _, allowed := range []string{
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".codex", "skills"),
		filepath.Join(home, ".codex", "rules"),
		filepath.Join(home, ".codex", "memories"),
		filepath.Join(home, ".codex", "memories_extensions"),
		filepath.Join(home, ".codex", "plugins", "cache"),
	} {
		if localContextPathWithin(pathValue, allowed) {
			return true
		}
	}
	return false
}

func localContextPathWithin(child, parent string) bool {
	child = filepath.Clean(child)
	parent = filepath.Clean(parent)
	if child == parent {
		return true
	}
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func LocalContextQueryTerms(query string) []string {
	query = truncateLocalContextRunes(query, MaxLocalContextQueryChars)
	query = strings.ToLower(strings.TrimSpace(query))
	query = strings.NewReplacer("\n", " ", "\t", " ", "，", " ", ",", " ", "。", " ", ".", " ", "：", " ", ":", " ").Replace(query)
	return compactLocalContextStrings(strings.Fields(query), 16)
}

func truncateLocalContextRunes(value string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit])
}

func LocalContextSnippetFromText(text string, terms []string, maxChars int) (string, int, int) {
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

func localContextPathHasSymlinkComponent(pathValue string) (bool, error) {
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

func readLocalContextFilePrefix(pathValue string, limit int) ([]byte, error) {
	file, err := os.Open(pathValue)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	buffer := make([]byte, limit)
	n, err := file.Read(buffer)
	if err != nil && err.Error() != "EOF" {
		return nil, err
	}
	return buffer[:n], nil
}

func localContextTitleFromFilename(pathValue string) string {
	base := strings.TrimSuffix(filepath.Base(pathValue), filepath.Ext(pathValue))
	base = strings.ReplaceAll(base, "-", " ")
	base = strings.ReplaceAll(base, "_", " ")
	return strings.TrimSpace(base)
}

func compactLocalContextStrings(values []string, limit int) []string {
	out := []string{}
	seen := map[string]bool{}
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

func firstLocalContextStrings(values []string, limit int) []string {
	if limit <= 0 || len(values) <= limit {
		return values
	}
	return values[:limit]
}

func firstLocalContextNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func SortLocalContextResults(results []LocalContextSearchResult) {
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		if results[i].UpdatedAt != results[j].UpdatedAt {
			return results[i].UpdatedAt > results[j].UpdatedAt
		}
		return results[i].Path < results[j].Path
	})
}

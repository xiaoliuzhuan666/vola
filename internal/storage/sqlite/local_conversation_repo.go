package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/agi-bar/vola/internal/models"
	"github.com/google/uuid"
)

type LocalConversationRepo struct {
	Store *Store
}

var ErrLocalConversationNotFound = errors.New("local conversation not found")

func NewLocalConversationRepo(store *Store) *LocalConversationRepo {
	return &LocalConversationRepo{Store: store}
}

func (s *Store) initLocalConversationTables(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS local_conversation_index (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			platform TEXT NOT NULL,
			source_conversation_id TEXT NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			project_name TEXT NOT NULL DEFAULT '',
			project_root TEXT NOT NULL DEFAULT '',
			project_origin TEXT NOT NULL DEFAULT 'source',
			source_path TEXT NOT NULL DEFAULT '',
			started_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT '',
			message_count INTEGER NOT NULL DEFAULT 0,
			model TEXT NOT NULL DEFAULT '',
			thread_kind TEXT NOT NULL DEFAULT 'user',
			parent_source_conversation_id TEXT NOT NULL DEFAULT '',
			summary TEXT NOT NULL DEFAULT '',
			content_available INTEGER NOT NULL DEFAULT 0,
			source_checksum TEXT NOT NULL DEFAULT '',
			storage_policy TEXT NOT NULL DEFAULT 'ASK',
			policy_origin TEXT NOT NULL DEFAULT 'account',
			hub_bundle_path TEXT NOT NULL DEFAULT '',
			hub_content_available INTEGER NOT NULL DEFAULT 0,
			import_origin TEXT NOT NULL DEFAULT '',
			scan_status TEXT NOT NULL DEFAULT 'active',
			last_scanned_at TEXT NOT NULL,
			created_at TEXT NOT NULL,
			deleted_at TEXT,
			synthetic_id INTEGER NOT NULL DEFAULT 0,
			UNIQUE(user_id, platform, source_conversation_id),
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS local_conversation_artifacts (
			id TEXT PRIMARY KEY,
			conversation_id TEXT NOT NULL,
			artifact_type TEXT NOT NULL,
			relationship TEXT NOT NULL,
			source_path TEXT NOT NULL,
			hub_path TEXT NOT NULL DEFAULT '',
			display_name TEXT NOT NULL DEFAULT '',
			project_name TEXT NOT NULL DEFAULT '',
			evidence_type TEXT NOT NULL DEFAULT '',
			evidence_ref TEXT NOT NULL DEFAULT '',
			confidence REAL NOT NULL DEFAULT 0,
			review_status TEXT NOT NULL DEFAULT 'candidate',
			reviewed_by TEXT NOT NULL DEFAULT 'system',
			checksum TEXT NOT NULL DEFAULT '',
			available INTEGER NOT NULL DEFAULT 0,
			detected_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE(conversation_id, source_path, relationship),
			FOREIGN KEY (conversation_id) REFERENCES local_conversation_index(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS conversation_storage_preferences (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			scope_type TEXT NOT NULL,
			scope_key TEXT NOT NULL,
			platform TEXT NOT NULL DEFAULT '',
			policy TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE(user_id, scope_type, scope_key, platform),
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,
		`ALTER TABLE local_conversation_index ADD COLUMN thread_kind TEXT NOT NULL DEFAULT 'user'`,
		`ALTER TABLE local_conversation_index ADD COLUMN parent_source_conversation_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE local_conversation_index ADD COLUMN hub_content_available INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE local_conversation_index ADD COLUMN import_origin TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE local_conversation_index ADD COLUMN project_origin TEXT NOT NULL DEFAULT 'source'`,
		`CREATE INDEX IF NOT EXISTS idx_local_conversations_recent ON local_conversation_index(user_id, updated_at DESC, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_local_conversations_project ON local_conversation_index(user_id, project_name, updated_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_local_conversations_kind ON local_conversation_index(user_id, thread_kind, updated_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_local_conversation_artifacts_review ON local_conversation_artifacts(conversation_id, review_status, artifact_type)`,
		`CREATE INDEX IF NOT EXISTS idx_conversation_storage_preferences_scope ON conversation_storage_preferences(user_id, scope_type, scope_key, platform)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			if strings.HasPrefix(stmt, "ALTER TABLE local_conversation_index ADD COLUMN") && strings.Contains(strings.ToLower(err.Error()), "duplicate column name") {
				continue
			}
			return fmt.Errorf("sqlite.init local conversations: %w", err)
		}
	}
	return nil
}

func (r *LocalConversationRepo) UpsertConversation(ctx context.Context, userID uuid.UUID, item models.LocalConversation) (*models.LocalConversation, error) {
	if r == nil || r.Store == nil || r.Store.db == nil {
		return nil, fmt.Errorf("local conversation repository not configured")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if item.ID == uuid.Nil {
		item.ID = uuid.New()
	}
	if strings.TrimSpace(item.LastScannedAt) == "" {
		item.LastScannedAt = now
	}
	if strings.TrimSpace(item.CreatedAt) == "" {
		item.CreatedAt = now
	}
	if strings.TrimSpace(item.StoragePolicy) == "" {
		item.StoragePolicy = models.ConversationPolicyAsk
	}
	if strings.TrimSpace(item.ProjectOrigin) == "" {
		item.ProjectOrigin = "source"
	}
	if strings.TrimSpace(item.ThreadKind) == "" {
		item.ThreadKind = models.ConversationThreadUser
	}
	if strings.TrimSpace(item.PolicyOrigin) == "" {
		item.PolicyOrigin = "account"
	}
	if strings.TrimSpace(item.ScanStatus) == "" {
		item.ScanStatus = models.ConversationScanActive
	}
	_, err := r.Store.db.ExecContext(ctx, `
		INSERT INTO local_conversation_index (
			id, user_id, platform, source_conversation_id, title, project_name, project_root, project_origin,
			source_path, started_at, updated_at, message_count, model, thread_kind,
			parent_source_conversation_id, summary, content_available,
			source_checksum, storage_policy, policy_origin, hub_bundle_path,
			hub_content_available, import_origin, scan_status,
			last_scanned_at, created_at, deleted_at, synthetic_id
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?)
		ON CONFLICT(user_id, platform, source_conversation_id) DO UPDATE SET
			title = excluded.title,
			project_name = CASE WHEN local_conversation_index.project_origin = 'user' THEN local_conversation_index.project_name WHEN excluded.project_name <> '' THEN excluded.project_name ELSE local_conversation_index.project_name END,
			project_root = CASE WHEN local_conversation_index.project_origin = 'user' THEN local_conversation_index.project_root WHEN excluded.project_root <> '' THEN excluded.project_root ELSE local_conversation_index.project_root END,
			project_origin = CASE WHEN local_conversation_index.project_origin = 'user' THEN 'user' ELSE excluded.project_origin END,
			source_path = excluded.source_path,
			started_at = excluded.started_at,
			updated_at = excluded.updated_at,
			message_count = excluded.message_count,
			model = CASE WHEN excluded.model <> '' THEN excluded.model ELSE local_conversation_index.model END,
			thread_kind = excluded.thread_kind,
			parent_source_conversation_id = excluded.parent_source_conversation_id,
			summary = excluded.summary,
			content_available = excluded.content_available,
			source_checksum = excluded.source_checksum,
			import_origin = CASE
				WHEN local_conversation_index.import_origin = '' THEN excluded.import_origin
				WHEN excluded.import_origin = '' OR instr(local_conversation_index.import_origin, excluded.import_origin) > 0 THEN local_conversation_index.import_origin
				ELSE local_conversation_index.import_origin || '+' || excluded.import_origin
			END,
			scan_status = excluded.scan_status,
			last_scanned_at = excluded.last_scanned_at,
			deleted_at = NULL,
			synthetic_id = excluded.synthetic_id
	`, item.ID.String(), userID.String(), strings.TrimSpace(item.Platform), strings.TrimSpace(item.SourceConversationID),
		strings.TrimSpace(item.Title), strings.TrimSpace(item.ProjectName), strings.TrimSpace(item.ProjectRoot), strings.TrimSpace(item.ProjectOrigin),
		strings.TrimSpace(item.SourcePath), strings.TrimSpace(item.StartedAt), strings.TrimSpace(item.UpdatedAt), item.MessageCount,
		strings.TrimSpace(item.Model), strings.TrimSpace(item.ThreadKind), strings.TrimSpace(item.ParentSourceID),
		strings.TrimSpace(item.Summary), boolInt(item.ContentAvailable), strings.TrimSpace(item.SourceChecksum),
		item.StoragePolicy, item.PolicyOrigin, strings.TrimSpace(item.HubBundlePath), boolInt(item.HubContentAvailable),
		strings.TrimSpace(item.ImportOrigin), item.ScanStatus, item.LastScannedAt, item.CreatedAt,
		boolInt(item.SyntheticID))
	if err != nil {
		return nil, fmt.Errorf("upsert local conversation: %w", err)
	}
	return r.GetConversationBySource(ctx, userID, item.Platform, item.SourceConversationID)
}

func (r *LocalConversationRepo) BackfillConversation(ctx context.Context, userID uuid.UUID, item models.LocalConversation) (*models.LocalConversation, error) {
	if r == nil || r.Store == nil || r.Store.db == nil {
		return nil, fmt.Errorf("local conversation repository not configured")
	}
	existing, err := r.GetConversationBySource(ctx, userID, item.Platform, item.SourceConversationID)
	if err != nil && !errors.Is(err, ErrLocalConversationNotFound) {
		return nil, err
	}
	importOrigin := strings.TrimSpace(item.ImportOrigin)
	if importOrigin == "" {
		importOrigin = models.ConversationImportLegacyHubArchive
	}
	policyOrigin := strings.TrimSpace(item.PolicyOrigin)
	if policyOrigin == "" {
		policyOrigin = importOrigin
	}
	if existing == nil {
		if _, err := r.UpsertConversation(ctx, userID, item); err != nil {
			return nil, err
		}
	} else if existing.StoragePolicy == item.StoragePolicy && existing.HubBundlePath == strings.TrimSpace(item.HubBundlePath) &&
		existing.HubContentAvailable == item.HubContentAvailable && strings.Contains(existing.ImportOrigin, importOrigin) {
		return existing, nil
	}
	result, err := r.Store.db.ExecContext(ctx, `UPDATE local_conversation_index SET
		storage_policy = ?, policy_origin = ?, hub_bundle_path = ?, hub_content_available = ?,
		import_origin = CASE
			WHEN import_origin = '' THEN ?
			WHEN import_origin = ? OR instr(import_origin, ?) > 0 THEN import_origin
			ELSE import_origin || '+' || ?
		END,
		last_scanned_at = ?
		WHERE user_id = ? AND platform = ? AND source_conversation_id = ? AND deleted_at IS NULL`,
		item.StoragePolicy, policyOrigin, strings.TrimSpace(item.HubBundlePath), boolInt(item.HubContentAvailable),
		importOrigin, importOrigin, importOrigin, importOrigin,
		time.Now().UTC().Format(time.RFC3339Nano), userID.String(), item.Platform, item.SourceConversationID)
	if err != nil {
		return nil, err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return nil, ErrLocalConversationNotFound
	}
	return r.GetConversationBySource(ctx, userID, item.Platform, item.SourceConversationID)
}

func (r *LocalConversationRepo) UpsertArtifacts(ctx context.Context, conversationID uuid.UUID, items []models.LocalConversationArtifact) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := r.Store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, item := range items {
		var userReviewed int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM local_conversation_artifacts
			WHERE conversation_id = ? AND source_path = ? AND reviewed_by = 'user'`,
			conversationID.String(), item.SourcePath).Scan(&userReviewed); err != nil {
			return err
		}
		if userReviewed > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE local_conversation_artifacts SET
				artifact_type = ?, display_name = ?, evidence_type = ?, evidence_ref = ?, confidence = ?,
				checksum = ?, available = ?, updated_at = ?
				WHERE conversation_id = ? AND source_path = ? AND reviewed_by = 'user'`,
				item.ArtifactType, item.DisplayName, item.EvidenceType, item.EvidenceRef, item.Confidence,
				item.Checksum, boolInt(item.Available), item.UpdatedAt, conversationID.String(), item.SourcePath); err != nil {
				return err
			}
			continue
		}
		if item.ID == uuid.Nil {
			item.ID = uuid.New()
		}
		item.ConversationID = conversationID
		_, err := tx.ExecContext(ctx, `
			INSERT INTO local_conversation_artifacts (
				id, conversation_id, artifact_type, relationship, source_path, hub_path,
				display_name, project_name, evidence_type, evidence_ref, confidence,
				review_status, reviewed_by, checksum, available, detected_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(conversation_id, source_path, relationship) DO UPDATE SET
				artifact_type = excluded.artifact_type,
				display_name = excluded.display_name,
				project_name = CASE WHEN local_conversation_artifacts.reviewed_by = 'user' THEN local_conversation_artifacts.project_name ELSE excluded.project_name END,
				evidence_type = excluded.evidence_type,
				evidence_ref = excluded.evidence_ref,
				confidence = excluded.confidence,
				review_status = CASE WHEN local_conversation_artifacts.reviewed_by = 'user' THEN local_conversation_artifacts.review_status ELSE excluded.review_status END,
				reviewed_by = CASE WHEN local_conversation_artifacts.reviewed_by = 'user' THEN 'user' ELSE excluded.reviewed_by END,
				checksum = excluded.checksum,
				available = excluded.available,
				updated_at = excluded.updated_at
		`, item.ID.String(), conversationID.String(), item.ArtifactType, item.Relationship, item.SourcePath, item.HubPath,
			item.DisplayName, item.ProjectName, item.EvidenceType, item.EvidenceRef, item.Confidence, item.ReviewStatus,
			item.ReviewedBy, item.Checksum, boolInt(item.Available), item.DetectedAt, item.UpdatedAt)
		if err != nil {
			return fmt.Errorf("upsert local conversation artifact: %w", err)
		}
	}
	return tx.Commit()
}

func (r *LocalConversationRepo) MarkMissing(ctx context.Context, userID uuid.UUID, platform string, cutoff string, sourceIDs []string, scannedAt string) error {
	args := []any{scannedAt, userID.String(), platform, cutoff}
	query := `UPDATE local_conversation_index SET scan_status = 'missing', content_available = 0, last_scanned_at = ?
		WHERE user_id = ? AND platform = ? AND updated_at >= ? AND deleted_at IS NULL`
	if len(sourceIDs) > 0 {
		placeholders := make([]string, 0, len(sourceIDs))
		for _, sourceID := range sourceIDs {
			placeholders = append(placeholders, "?")
			args = append(args, sourceID)
		}
		query += " AND source_conversation_id NOT IN (" + strings.Join(placeholders, ",") + ")"
	}
	_, err := r.Store.db.ExecContext(ctx, query, args...)
	return err
}

func (r *LocalConversationRepo) ListConversations(ctx context.Context, userID uuid.UUID, filter models.LocalConversationListFilter) ([]models.LocalConversation, bool, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	conditions := []string{"c.user_id = ?", "c.deleted_at IS NULL"}
	args := []any{userID.String()}
	if platform := strings.TrimSpace(filter.Platform); platform != "" {
		conditions = append(conditions, "c.platform = ?")
		args = append(args, platform)
	}
	if project := strings.TrimSpace(filter.ProjectName); project != "" {
		conditions = append(conditions, "c.project_name = ?")
		args = append(args, project)
	}
	if threadKind := strings.TrimSpace(filter.ThreadKind); threadKind != "" {
		conditions = append(conditions, "c.thread_kind = ?")
		args = append(args, threadKind)
	}
	args = append(args, limit+1, maxInt(filter.Offset, 0))
	rows, err := r.Store.db.QueryContext(ctx, `
		SELECT c.id, c.platform, c.source_conversation_id, c.title, c.project_name, c.project_root, c.project_origin,
			c.source_path, c.started_at, c.updated_at, c.message_count, c.model, c.thread_kind,
			c.parent_source_conversation_id, c.summary,
			c.content_available, c.source_checksum, c.storage_policy, c.policy_origin,
			c.hub_bundle_path, c.hub_content_available, c.import_origin,
			c.scan_status, c.last_scanned_at, c.created_at,
			COALESCE(c.deleted_at, ''), c.synthetic_id,
			SUM(CASE WHEN a.review_status = 'confirmed' THEN 1 ELSE 0 END),
			SUM(CASE WHEN a.review_status = 'candidate' THEN 1 ELSE 0 END),
			SUM(CASE WHEN a.review_status = 'confirmed' AND a.artifact_type IN ('markdown','decision','report') THEN 1 ELSE 0 END),
			SUM(CASE WHEN a.review_status = 'confirmed' AND a.artifact_type = 'skill' THEN 1 ELSE 0 END)
		FROM local_conversation_index c
		LEFT JOIN local_conversation_artifacts a ON a.conversation_id = c.id
		WHERE `+strings.Join(conditions, " AND ")+`
		GROUP BY c.id
		ORDER BY c.updated_at DESC, c.id DESC
		LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := make([]models.LocalConversation, 0, limit+1)
	for rows.Next() {
		item, err := scanLocalConversation(rows)
		if err != nil {
			return nil, false, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, hasMore, nil
}

func (r *LocalConversationRepo) GetConversation(ctx context.Context, userID, id uuid.UUID) (*models.LocalConversationDetail, error) {
	row := r.Store.db.QueryRowContext(ctx, localConversationSelect+` WHERE c.user_id = ? AND c.id = ? AND c.deleted_at IS NULL GROUP BY c.id`, userID.String(), id.String())
	item, err := scanLocalConversation(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrLocalConversationNotFound
		}
		return nil, err
	}
	artifacts, err := r.listArtifacts(ctx, id)
	if err != nil {
		return nil, err
	}
	detail := &models.LocalConversationDetail{Conversation: item, LocalIndexed: true, HubUploaded: strings.TrimSpace(item.HubBundlePath) != ""}
	for _, artifact := range artifacts {
		switch artifact.ReviewStatus {
		case models.ArtifactReviewConfirmed:
			detail.ConfirmedArtifacts = append(detail.ConfirmedArtifacts, artifact)
		case models.ArtifactReviewRejected:
			detail.RejectedArtifacts = append(detail.RejectedArtifacts, artifact)
		default:
			detail.CandidateArtifacts = append(detail.CandidateArtifacts, artifact)
		}
	}
	return detail, nil
}

func (r *LocalConversationRepo) GetConversationBySource(ctx context.Context, userID uuid.UUID, platform, sourceID string) (*models.LocalConversation, error) {
	row := r.Store.db.QueryRowContext(ctx, localConversationSelect+` WHERE c.user_id = ? AND c.platform = ? AND c.source_conversation_id = ? AND c.deleted_at IS NULL GROUP BY c.id`, userID.String(), platform, sourceID)
	item, err := scanLocalConversation(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrLocalConversationNotFound
		}
		return nil, err
	}
	return &item, nil
}

func (r *LocalConversationRepo) UpdateArtifact(ctx context.Context, userID, conversationID, artifactID uuid.UUID, reviewStatus, relationship, projectName string) (*models.LocalConversationArtifact, error) {
	tx, err := r.Store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var sourcePath string
	if err := tx.QueryRowContext(ctx, `SELECT source_path FROM local_conversation_artifacts
		WHERE id = ? AND conversation_id = ? AND EXISTS (
			SELECT 1 FROM local_conversation_index c WHERE c.id = conversation_id AND c.user_id = ? AND c.deleted_at IS NULL
		)`, artifactID.String(), conversationID.String(), userID.String()).Scan(&sourcePath); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrLocalConversationNotFound
		}
		return nil, err
	}
	var conflictingUserRows int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM local_conversation_artifacts
		WHERE conversation_id = ? AND source_path = ? AND relationship = ? AND id <> ? AND reviewed_by = 'user'`,
		conversationID.String(), sourcePath, relationship, artifactID.String()).Scan(&conflictingUserRows); err != nil {
		return nil, err
	}
	if conflictingUserRows > 0 {
		return nil, fmt.Errorf("another user-reviewed relation already uses relationship %q", relationship)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM local_conversation_artifacts
		WHERE conversation_id = ? AND source_path = ? AND id <> ? AND reviewed_by <> 'user'`,
		conversationID.String(), sourcePath, artifactID.String()); err != nil {
		return nil, err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE local_conversation_artifacts
		SET review_status = ?, relationship = ?, project_name = ?, reviewed_by = 'user', updated_at = ?
		WHERE id = ? AND conversation_id = ? AND EXISTS (
			SELECT 1 FROM local_conversation_index c WHERE c.id = conversation_id AND c.user_id = ? AND c.deleted_at IS NULL
		)`, reviewStatus, relationship, projectName, time.Now().UTC().Format(time.RFC3339Nano), artifactID.String(), conversationID.String(), userID.String())
	if err != nil {
		return nil, err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return nil, ErrLocalConversationNotFound
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.getArtifact(ctx, conversationID, artifactID)
}

func (r *LocalConversationRepo) UpdateProject(ctx context.Context, userID, conversationID uuid.UUID, projectName, projectRoot string) (*models.LocalConversation, error) {
	result, err := r.Store.db.ExecContext(ctx, `UPDATE local_conversation_index
		SET project_name = ?, project_root = ?, project_origin = 'user'
		WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		projectName, projectRoot, conversationID.String(), userID.String())
	if err != nil {
		return nil, err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return nil, ErrLocalConversationNotFound
	}
	detail, err := r.GetConversation(ctx, userID, conversationID)
	if err != nil {
		return nil, err
	}
	return &detail.Conversation, nil
}

func (r *LocalConversationRepo) SavePreference(ctx context.Context, userID uuid.UUID, pref models.ConversationStoragePreference) (*models.ConversationStoragePreference, error) {
	if pref.ID == uuid.Nil {
		pref.ID = uuid.New()
	}
	pref.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	_, err := r.Store.db.ExecContext(ctx, `
		INSERT INTO conversation_storage_preferences (id, user_id, scope_type, scope_key, platform, policy, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id, scope_type, scope_key, platform) DO UPDATE SET policy = excluded.policy, updated_at = excluded.updated_at
	`, pref.ID.String(), userID.String(), pref.ScopeType, pref.ScopeKey, pref.Platform, pref.Policy, pref.UpdatedAt)
	if err != nil {
		return nil, err
	}
	row := r.Store.db.QueryRowContext(ctx, `SELECT id, scope_type, scope_key, platform, policy, updated_at
		FROM conversation_storage_preferences WHERE user_id = ? AND scope_type = ? AND scope_key = ? AND platform = ?`,
		userID.String(), pref.ScopeType, pref.ScopeKey, pref.Platform)
	var id string
	if err := row.Scan(&id, &pref.ScopeType, &pref.ScopeKey, &pref.Platform, &pref.Policy, &pref.UpdatedAt); err != nil {
		return nil, err
	}
	pref.ID, _ = uuid.Parse(id)
	return &pref, nil
}

func (r *LocalConversationRepo) ListPreferences(ctx context.Context, userID uuid.UUID) ([]models.ConversationStoragePreference, error) {
	rows, err := r.Store.db.QueryContext(ctx, `SELECT id, scope_type, scope_key, platform, policy, updated_at
		FROM conversation_storage_preferences WHERE user_id = ? ORDER BY updated_at DESC, id`, userID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.ConversationStoragePreference{}
	for rows.Next() {
		var item models.ConversationStoragePreference
		var id string
		if err := rows.Scan(&id, &item.ScopeType, &item.ScopeKey, &item.Platform, &item.Policy, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.ID, _ = uuid.Parse(id)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *LocalConversationRepo) DeletePreference(ctx context.Context, userID uuid.UUID, scopeType, scopeKey, platform string) (bool, error) {
	result, err := r.Store.db.ExecContext(ctx, `DELETE FROM conversation_storage_preferences
		WHERE user_id = ? AND scope_type = ? AND scope_key = ? AND platform = ?`,
		userID.String(), scopeType, scopeKey, platform)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func (r *LocalConversationRepo) UpdateHubState(ctx context.Context, userID, conversationID uuid.UUID, policy, hubPath string) error {
	result, err := r.Store.db.ExecContext(ctx, `UPDATE local_conversation_index
		SET storage_policy = ?, hub_bundle_path = ?, hub_content_available = ?
		WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, policy, hubPath,
		boolInt(policy == models.ConversationPolicyHubFull && strings.TrimSpace(hubPath) != ""), conversationID.String(), userID.String())
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return ErrLocalConversationNotFound
	}
	return nil
}

func (r *LocalConversationRepo) ListUploadedConversations(ctx context.Context, userID uuid.UUID, platform string) ([]models.LocalConversation, error) {
	conditions := []string{"c.user_id = ?", "c.deleted_at IS NULL", "c.hub_bundle_path <> ''"}
	args := []any{userID.String()}
	if platform = strings.TrimSpace(platform); platform != "" {
		conditions = append(conditions, "c.platform = ?")
		args = append(args, platform)
	}
	rows, err := r.Store.db.QueryContext(ctx, localConversationSelect+` WHERE `+strings.Join(conditions, " AND ")+` GROUP BY c.id ORDER BY c.updated_at DESC, c.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.LocalConversation{}
	for rows.Next() {
		item, scanErr := scanLocalConversation(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const localConversationSelect = `
	SELECT c.id, c.platform, c.source_conversation_id, c.title, c.project_name, c.project_root, c.project_origin,
		c.source_path, c.started_at, c.updated_at, c.message_count, c.model, c.thread_kind,
		c.parent_source_conversation_id, c.summary,
		c.content_available, c.source_checksum, c.storage_policy, c.policy_origin,
		c.hub_bundle_path, c.hub_content_available, c.import_origin,
		c.scan_status, c.last_scanned_at, c.created_at,
		COALESCE(c.deleted_at, ''), c.synthetic_id,
		SUM(CASE WHEN a.review_status = 'confirmed' THEN 1 ELSE 0 END),
		SUM(CASE WHEN a.review_status = 'candidate' THEN 1 ELSE 0 END),
		SUM(CASE WHEN a.review_status = 'confirmed' AND a.artifact_type IN ('markdown','decision','report') THEN 1 ELSE 0 END),
		SUM(CASE WHEN a.review_status = 'confirmed' AND a.artifact_type = 'skill' THEN 1 ELSE 0 END)
	FROM local_conversation_index c
	LEFT JOIN local_conversation_artifacts a ON a.conversation_id = c.id`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanLocalConversation(row rowScanner) (models.LocalConversation, error) {
	var item models.LocalConversation
	var id string
	var available, hubContentAvailable, synthetic int
	err := row.Scan(&id, &item.Platform, &item.SourceConversationID, &item.Title, &item.ProjectName, &item.ProjectRoot, &item.ProjectOrigin,
		&item.SourcePath, &item.StartedAt, &item.UpdatedAt, &item.MessageCount, &item.Model, &item.ThreadKind,
		&item.ParentSourceID, &item.Summary,
		&available, &item.SourceChecksum, &item.StoragePolicy, &item.PolicyOrigin, &item.HubBundlePath,
		&hubContentAvailable, &item.ImportOrigin,
		&item.ScanStatus, &item.LastScannedAt, &item.CreatedAt, &item.DeletedAt, &synthetic,
		&item.ConfirmedArtifactCount, &item.CandidateArtifactCount, &item.DocumentCount, &item.SkillCount)
	if err != nil {
		return item, err
	}
	item.ID, _ = uuid.Parse(id)
	item.ContentAvailable = available != 0
	item.HubContentAvailable = hubContentAvailable != 0
	item.SyntheticID = synthetic != 0
	return item, nil
}

func (r *LocalConversationRepo) listArtifacts(ctx context.Context, conversationID uuid.UUID) ([]models.LocalConversationArtifact, error) {
	rows, err := r.Store.db.QueryContext(ctx, `SELECT id, conversation_id, artifact_type, relationship, source_path,
		hub_path, display_name, project_name, evidence_type, evidence_ref, confidence, review_status,
		reviewed_by, checksum, available, detected_at, updated_at
		FROM local_conversation_artifacts WHERE conversation_id = ? ORDER BY review_status, confidence DESC, display_name`, conversationID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.LocalConversationArtifact{}
	for rows.Next() {
		item, err := scanArtifact(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *LocalConversationRepo) getArtifact(ctx context.Context, conversationID, artifactID uuid.UUID) (*models.LocalConversationArtifact, error) {
	row := r.Store.db.QueryRowContext(ctx, `SELECT id, conversation_id, artifact_type, relationship, source_path,
		hub_path, display_name, project_name, evidence_type, evidence_ref, confidence, review_status,
		reviewed_by, checksum, available, detected_at, updated_at
		FROM local_conversation_artifacts WHERE conversation_id = ? AND id = ?`, conversationID.String(), artifactID.String())
	item, err := scanArtifact(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrLocalConversationNotFound
		}
		return nil, err
	}
	return &item, nil
}

func scanArtifact(row rowScanner) (models.LocalConversationArtifact, error) {
	var item models.LocalConversationArtifact
	var id, conversationID string
	var available int
	err := row.Scan(&id, &conversationID, &item.ArtifactType, &item.Relationship, &item.SourcePath,
		&item.HubPath, &item.DisplayName, &item.ProjectName, &item.EvidenceType, &item.EvidenceRef,
		&item.Confidence, &item.ReviewStatus, &item.ReviewedBy, &item.Checksum, &available,
		&item.DetectedAt, &item.UpdatedAt)
	if err != nil {
		return item, err
	}
	item.ID, _ = uuid.Parse(id)
	item.ConversationID, _ = uuid.Parse(conversationID)
	item.Available = available != 0
	return item, nil
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

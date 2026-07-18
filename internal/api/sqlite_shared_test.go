package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agi-bar/vola/internal/auth"
	"github.com/agi-bar/vola/internal/backups"
	"github.com/agi-bar/vola/internal/config"
	"github.com/agi-bar/vola/internal/localgitsync"
	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/runtimecfg"
	"github.com/agi-bar/vola/internal/services"
	sqlitestorage "github.com/agi-bar/vola/internal/storage/sqlite"
	"github.com/agi-bar/vola/internal/vault"
	"github.com/google/uuid"
)

type testEnvelope struct {
	OK           bool            `json:"ok"`
	Data         json.RawMessage `json:"data"`
	LocalGitSync json.RawMessage `json:"local_git_sync,omitempty"`
	Code         string          `json:"code,omitempty"`
	Message      string          `json:"message,omitempty"`
	Error        struct {
		Message string `json:"message"`
	} `json:"error"`
}

type fakeGitHubTokenState struct {
	login      string
	fullName   string
	permission string
}

func newTestHTTPServer(t *testing.T, gitOpts ...localgitsync.Option) (*httptest.Server, *sqlitestorage.Store, string, string, string) {
	cfg := &config.Config{
		JWTSecret:                testJWTSecret,
		VaultMasterKey:           strings.Repeat("0", 64),
		CORSOrigins:              []string{"http://localhost:3000"},
		RateLimit:                100,
		MaxBodySize:              10 * 1024 * 1024,
		PublicBaseURL:            "http://127.0.0.1:0",
		EnableSystemSettings:     true,
		EnablePublicRegistration: true,
	}
	return newTestHTTPServerWithConfig(t, cfg, gitOpts...)
}

func newTestHTTPServerWithConfig(t *testing.T, cfg *config.Config, gitOpts ...localgitsync.Option) (*httptest.Server, *sqlitestorage.Store, string, string, string) {
	t.Helper()
	ctx := context.Background()
	store, err := sqlitestorage.Open(filepath.Join(t.TempDir(), "local.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	admin, err := store.CreateToken(ctx, user.ID, "admin", []string{models.ScopeAdmin}, models.TrustLevelFull, time.Hour)
	if err != nil {
		t.Fatalf("CreateToken admin: %v", err)
	}
	readBundle, err := store.CreateToken(ctx, user.ID, "read", []string{models.ScopeReadBundle}, models.TrustLevelWork, time.Hour)
	if err != nil {
		t.Fatalf("CreateToken read: %v", err)
	}
	writeBundle, err := store.CreateToken(ctx, user.ID, "write", []string{models.ScopeWriteBundle}, models.TrustLevelWork, time.Hour)
	if err != nil {
		t.Fatalf("CreateToken write: %v", err)
	}

	v, err := vault.NewVault(cfg.VaultMasterKey)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	fileTreeSvc := services.NewFileTreeServiceWithRepo(sqlitestorage.NewFileTreeRepo(store))
	store.SetUserStorageQuotaBytes(cfg.UserStorageQuotaBytes)
	fileTreeSvc.SetUserStorageQuotaBytes(cfg.UserStorageQuotaBytes)
	memorySvc := services.NewMemoryServiceWithRepo(sqlitestorage.NewMemoryRepo(store), nil)
	userSvc := services.NewUserServiceWithRepo(sqlitestorage.NewUserRepo(store))
	teamSvc := services.NewTeamServiceWithRepo(sqlitestorage.NewTeamRepo(store))
	connSvc := services.NewConnectionServiceWithRepo(sqlitestorage.NewConnectionRepo(store))
	vaultSvc := services.NewVaultServiceWithRepo(sqlitestorage.NewVaultRepo(store), v)
	modelProviderSvc := services.NewModelProviderService(fileTreeSvc, vaultSvc)
	growthProposalSvc := services.NewGrowthProposalService(fileTreeSvc)
	skillLearningSvc := services.NewSkillLearningServiceWithDeps(fileTreeSvc, modelProviderSvc, growthProposalSvc)
	roleSvc := services.NewRoleServiceWithRepo(sqlitestorage.NewRoleRepo(store), fileTreeSvc)
	inboxSvc := services.NewInboxServiceWithRepo(sqlitestorage.NewInboxRepo(store), fileTreeSvc)
	projectSvc := services.NewProjectServiceWithRepo(sqlitestorage.NewProjectRepo(store), roleSvc, fileTreeSvc)
	tokenSvc := services.NewTokenServiceWithRepo(sqlitestorage.NewTokenRepo(store))
	importSvc := services.NewImportService(nil, fileTreeSvc, memorySvc, vaultSvc)
	exportSvc := services.NewExportService(fileTreeSvc, memorySvc, projectSvc, vaultSvc, inboxSvc, roleSvc, userSvc)
	syncSvc := services.NewSyncServiceWithRepo(sqlitestorage.NewSyncRepo(store), importSvc, exportSvc, fileTreeSvc, memorySvc)
	dashboardSvc := services.NewDashboardServiceWithRepo(sqlitestorage.NewDashboardRepo(store))
	localConversationSvc := services.NewLocalConversationService(sqlitestorage.NewLocalConversationRepo(store))
	localGitSyncSvc := localgitsync.New(store, v, gitOpts...)
	backupSvc := backups.NewService(store, exportSvc, vaultSvc)
	tokenGen := func(userID uuid.UUID, slug string) (string, error) {
		return auth.GenerateToken(userID, slug, cfg.JWTSecret)
	}
	authSvc := services.NewAuthServiceWithRepo(sqlitestorage.NewAuthRepo(store), tokenGen, nil)
	oauthSvc := services.NewOAuthServiceWithRepo(sqlitestorage.NewOAuthRepo(store), cfg.JWTSecret)

	s := NewServerWithDeps(ServerDeps{
		Storage:                  "sqlite",
		Config:                   cfg,
		LocalOwnerID:             user.ID,
		UserService:              userSvc,
		TeamService:              teamSvc,
		AuthService:              authSvc,
		ConnectionService:        connSvc,
		FileTreeService:          fileTreeSvc,
		VaultService:             vaultSvc,
		MemoryService:            memorySvc,
		ProjectService:           projectSvc,
		SkillLearningService:     skillLearningSvc,
		ModelProviderService:     modelProviderSvc,
		GrowthProposalService:    growthProposalSvc,
		RoleService:              roleSvc,
		InboxService:             inboxSvc,
		DashboardService:         dashboardSvc,
		LocalConversationService: localConversationSvc,
		TokenService:             tokenSvc,
		ImportService:            importSvc,
		ExportService:            exportSvc,
		SyncService:              syncSvc,
		OAuthService:             oauthSvc,
		LocalGitSync:             localGitSyncSvc,
		BackupService:            backupSvc,
		Vault:                    v,
		JWTSecret:                cfg.JWTSecret,
		GitHubClientID:           cfg.GithubClientID,
		GitHubClientSecret:       cfg.GithubClientSecret,
	})
	ts := httptest.NewServer(s.Router)
	t.Cleanup(ts.Close)
	return ts, store, admin.Token, readBundle.Token, writeBundle.Token
}

func newHostedTestHTTPServerWithConfig(t *testing.T, cfg *config.Config, gitOpts ...localgitsync.Option) (*httptest.Server, *sqlitestorage.Store, string) {
	t.Helper()
	ctx := context.Background()
	store, err := sqlitestorage.Open(filepath.Join(t.TempDir(), "hosted.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	admin, err := store.CreateToken(ctx, user.ID, "admin", []string{models.ScopeAdmin}, models.TrustLevelFull, time.Hour)
	if err != nil {
		t.Fatalf("CreateToken admin: %v", err)
	}

	v, err := vault.NewVault(cfg.VaultMasterKey)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	fileTreeSvc := services.NewFileTreeServiceWithRepo(sqlitestorage.NewFileTreeRepo(store))
	store.SetUserStorageQuotaBytes(cfg.UserStorageQuotaBytes)
	fileTreeSvc.SetUserStorageQuotaBytes(cfg.UserStorageQuotaBytes)
	memorySvc := services.NewMemoryServiceWithRepo(sqlitestorage.NewMemoryRepo(store), nil)
	userSvc := services.NewUserServiceWithRepo(sqlitestorage.NewUserRepo(store))
	teamSvc := services.NewTeamServiceWithRepo(sqlitestorage.NewTeamRepo(store))
	connSvc := services.NewConnectionServiceWithRepo(sqlitestorage.NewConnectionRepo(store))
	vaultSvc := services.NewVaultServiceWithRepo(sqlitestorage.NewVaultRepo(store), v)
	modelProviderSvc := services.NewModelProviderService(fileTreeSvc, vaultSvc)
	growthProposalSvc := services.NewGrowthProposalService(fileTreeSvc)
	skillLearningSvc := services.NewSkillLearningServiceWithDeps(fileTreeSvc, modelProviderSvc, growthProposalSvc)
	roleSvc := services.NewRoleServiceWithRepo(sqlitestorage.NewRoleRepo(store), fileTreeSvc)
	inboxSvc := services.NewInboxServiceWithRepo(sqlitestorage.NewInboxRepo(store), fileTreeSvc)
	projectSvc := services.NewProjectServiceWithRepo(sqlitestorage.NewProjectRepo(store), roleSvc, fileTreeSvc)
	tokenSvc := services.NewTokenServiceWithRepo(sqlitestorage.NewTokenRepo(store))
	importSvc := services.NewImportService(nil, fileTreeSvc, memorySvc, vaultSvc)
	exportSvc := services.NewExportService(fileTreeSvc, memorySvc, projectSvc, vaultSvc, inboxSvc, roleSvc, userSvc)
	syncSvc := services.NewSyncServiceWithRepo(sqlitestorage.NewSyncRepo(store), importSvc, exportSvc, fileTreeSvc, memorySvc)
	dashboardSvc := services.NewDashboardServiceWithRepo(sqlitestorage.NewDashboardRepo(store))
	hostedRoot := filepath.Join(t.TempDir(), "hosted-root")
	hostedGitOpts := append([]localgitsync.Option{
		localgitsync.WithExecutionMode(localgitsync.ExecutionModeHosted),
		localgitsync.WithHostedRoot(hostedRoot),
		localgitsync.WithGitMirrorPublicBaseURL("http://127.0.0.1:0"),
		localgitsync.WithStateSigningSecret(cfg.JWTSecret),
	}, gitOpts...)
	localGitSyncSvc := localgitsync.New(store, v, hostedGitOpts...)
	backupSvc := backups.NewService(store, exportSvc, vaultSvc)
	tokenGen := func(userID uuid.UUID, slug string) (string, error) {
		return auth.GenerateToken(userID, slug, cfg.JWTSecret)
	}
	authSvc := services.NewAuthServiceWithRepo(sqlitestorage.NewAuthRepo(store), tokenGen, nil)
	oauthSvc := services.NewOAuthServiceWithRepo(sqlitestorage.NewOAuthRepo(store), cfg.JWTSecret)

	s := NewServerWithDeps(ServerDeps{
		Storage:               "sqlite",
		Config:                cfg,
		UserService:           userSvc,
		TeamService:           teamSvc,
		AuthService:           authSvc,
		ConnectionService:     connSvc,
		FileTreeService:       fileTreeSvc,
		VaultService:          vaultSvc,
		MemoryService:         memorySvc,
		ProjectService:        projectSvc,
		SkillLearningService:  skillLearningSvc,
		ModelProviderService:  modelProviderSvc,
		GrowthProposalService: growthProposalSvc,
		RoleService:           roleSvc,
		InboxService:          inboxSvc,
		DashboardService:      dashboardSvc,
		TokenService:          tokenSvc,
		ImportService:         importSvc,
		ExportService:         exportSvc,
		SyncService:           syncSvc,
		OAuthService:          oauthSvc,
		LocalGitSync:          localGitSyncSvc,
		BackupService:         backupSvc,
		Vault:                 v,
		JWTSecret:             cfg.JWTSecret,
		GitHubClientID:        cfg.GithubClientID,
		GitHubClientSecret:    cfg.GithubClientSecret,
		GitHubAppClientID:     cfg.GitHubAppClientID,
		GitHubAppClientSecret: cfg.GitHubAppClientSecret,
		GitHubAppSlug:         cfg.GitHubAppSlug,
	})
	ts := httptest.NewServer(s.Router)
	t.Cleanup(ts.Close)
	return ts, store, admin.Token
}

func newBackupServiceForSQLiteTest(t *testing.T, store *sqlitestorage.Store) *backups.Service {
	t.Helper()
	v, err := vault.NewVault(strings.Repeat("0", 64))
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	fileTreeSvc := services.NewFileTreeServiceWithRepo(sqlitestorage.NewFileTreeRepo(store))
	memorySvc := services.NewMemoryServiceWithRepo(sqlitestorage.NewMemoryRepo(store), nil)
	userSvc := services.NewUserServiceWithRepo(sqlitestorage.NewUserRepo(store))
	vaultSvc := services.NewVaultServiceWithRepo(sqlitestorage.NewVaultRepo(store), v)
	roleSvc := services.NewRoleServiceWithRepo(sqlitestorage.NewRoleRepo(store), fileTreeSvc)
	inboxSvc := services.NewInboxServiceWithRepo(sqlitestorage.NewInboxRepo(store), fileTreeSvc)
	projectSvc := services.NewProjectServiceWithRepo(sqlitestorage.NewProjectRepo(store), roleSvc, fileTreeSvc)
	exportSvc := services.NewExportService(fileTreeSvc, memorySvc, projectSvc, vaultSvc, inboxSvc, roleSvc, userSvc)
	return backups.NewService(store, exportSvc, vaultSvc)
}

func TestSQLiteSharedServerHealthAndAuth(t *testing.T) {
	ts, _, _, _, _ := newTestHTTPServer(t)

	resp, err := http.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", resp.StatusCode)
	}
	var health testEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if !health.OK || !bytes.Contains(health.Data, []byte(`"storage":"sqlite"`)) {
		t.Fatalf("unexpected health payload: %+v", health)
	}

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/auth/login", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", "application/json")
	authResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/auth/login: %v", err)
	}
	defer authResp.Body.Close()
	if authResp.StatusCode == http.StatusNotImplemented {
		t.Fatalf("expected shared auth route, got %d", authResp.StatusCode)
	}
	if authResp.StatusCode != http.StatusUnauthorized && authResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unexpected auth status = %d", authResp.StatusCode)
	}

	rootResp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	defer rootResp.Body.Close()
	if rootResp.StatusCode != http.StatusOK {
		t.Fatalf("root status = %d", rootResp.StatusCode)
	}
	var rootBody bytes.Buffer
	if _, err := rootBody.ReadFrom(rootResp.Body); err != nil {
		t.Fatalf("read root body: %v", err)
	}
	if !strings.Contains(rootBody.String(), "<!doctype html>") && !strings.Contains(strings.ToLower(rootBody.String()), "<html") {
		t.Fatalf("expected embedded frontend HTML, got %q", rootBody.String())
	}
}

func TestPublicConfigUsesLocalModeInsteadOfStorageBackend(t *testing.T) {
	s := NewServerWithDeps(ServerDeps{
		Storage:      "postgres",
		LocalOwnerID: uuid.New(),
		Config: &config.Config{
			CORSOrigins:              []string{"http://localhost:3000"},
			RateLimit:                100,
			MaxBodySize:              10 * 1024 * 1024,
			EnableSystemSettings:     true,
			EnablePublicRegistration: true,
		},
	})
	ts := httptest.NewServer(s.Router)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatalf("GET /api/config: %v", err)
	}
	defer resp.Body.Close()

	var payload testEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	for _, expected := range []string{`"storage":"postgres"`, `"local_mode":true`, `"system_settings_enabled":true`, `"public_registration_enabled":true`, `"git_mirror_manual_sync_cooldown_seconds":0`} {
		if !bytes.Contains(payload.Data, []byte(expected)) {
			t.Fatalf("expected %q in config payload: %s", expected, string(payload.Data))
		}
	}
	if !bytes.Contains(payload.Data, []byte(`"billing_enabled":false`)) {
		t.Fatalf("expected billing flag to default false in config payload: %s", string(payload.Data))
	}
}

func TestSQLiteSharedServerSystemSettingsDisabledBlocksLocalSettingsAPI(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:            testJWTSecret,
		VaultMasterKey:       strings.Repeat("0", 64),
		CORSOrigins:          []string{"http://localhost:3000"},
		RateLimit:            100,
		MaxBodySize:          10 * 1024 * 1024,
		PublicBaseURL:        "http://127.0.0.1:0",
		EnableSystemSettings: false,
	}
	ts, _, adminToken, _, _ := newTestHTTPServerWithConfig(t, cfg)

	status, blockedConfig := doJSON(t, http.MethodGet, ts.URL+"/api/local/config", adminToken, nil)
	if status != http.StatusForbidden || blockedConfig.OK {
		t.Fatalf("GET /api/local/config should be forbidden when system settings disabled: status=%d body=%+v", status, blockedConfig)
	}

	status, blockedMirror := doJSON(t, http.MethodGet, ts.URL+"/api/local/git-mirror", adminToken, nil)
	if status != http.StatusForbidden || blockedMirror.OK {
		t.Fatalf("GET /api/local/git-mirror should be forbidden when system settings disabled: status=%d body=%+v", status, blockedMirror)
	}

	resp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatalf("GET /api/config: %v", err)
	}
	defer resp.Body.Close()
	var payload testEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode config payload: %v", err)
	}
	if !bytes.Contains(payload.Data, []byte(`"system_settings_enabled":false`)) {
		t.Fatalf("expected disabled system settings in public config: %s", string(payload.Data))
	}
	if !bytes.Contains(payload.Data, []byte(`"billing_enabled":false`)) {
		t.Fatalf("expected disabled billing flag in public config: %s", string(payload.Data))
	}
}

func TestPublicConfigExposesBillingFlagWhenEnabled(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:      testJWTSecret,
		VaultMasterKey: strings.Repeat("0", 64),
		CORSOrigins:    []string{"http://localhost:3000"},
		RateLimit:      100,
		MaxBodySize:    10 * 1024 * 1024,
		PublicBaseURL:  "http://127.0.0.1:0",
		EnableBilling:  true,
	}
	ts, _, _, _, _ := newTestHTTPServerWithConfig(t, cfg)

	resp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatalf("GET /api/config: %v", err)
	}
	defer resp.Body.Close()

	var payload testEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode config payload: %v", err)
	}
	if !bytes.Contains(payload.Data, []byte(`"billing_enabled":true`)) {
		t.Fatalf("expected enabled billing flag in public config: %s", string(payload.Data))
	}
}

func TestPublicRegistrationDisabledBlocksRegister(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:                testJWTSecret,
		VaultMasterKey:           strings.Repeat("0", 64),
		CORSOrigins:              []string{"http://localhost:3000"},
		RateLimit:                100,
		MaxBodySize:              10 * 1024 * 1024,
		PublicBaseURL:            "https://vola.example.com",
		EnablePublicRegistration: false,
	}
	ts, _, _ := newHostedTestHTTPServerWithConfig(t, cfg)

	resp, err := http.Post(ts.URL+"/api/auth/register", "application/json", bytes.NewReader([]byte(`{
		"email":"blocked@example.com",
		"password":"blockedpass22",
		"display_name":"Blocked User",
		"slug":"blocked-user"
	}`)))
	if err != nil {
		t.Fatalf("POST /api/auth/register: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("register status = %d body=%s", resp.StatusCode, string(body))
	}
}

func TestSQLiteSharedServerOpsStatusReportsBackupReadiness(t *testing.T) {
	ts, _, adminToken, readBundleToken, _ := newTestHTTPServer(t)

	status, denied := doJSON(t, http.MethodGet, ts.URL+"/api/ops/status", readBundleToken, nil)
	if status != http.StatusForbidden || denied.OK {
		t.Fatalf("read bundle token should not read ops status: status=%d body=%+v", status, denied)
	}

	status, ops := doJSON(t, http.MethodGet, ts.URL+"/api/ops/status", adminToken, nil)
	if status != http.StatusOK || !ops.OK {
		t.Fatalf("GET /api/ops/status failed: status=%d body=%+v", status, ops)
	}
	for _, expected := range []string{
		`"status":"warning"`,
		`"storage":"sqlite"`,
		`"service_configured":true`,
		`"targets_configured":0`,
		`"id":"remote_backup_artifact"`,
		`"path":"docs/deployment-reliability.zh-CN.md"`,
	} {
		if !bytes.Contains(ops.Data, []byte(expected)) {
			t.Fatalf("expected %q in ops status payload: %s", expected, string(ops.Data))
		}
	}
}

func TestSQLiteSharedServerOpsInstanceStatusAggregatesBackupReadiness(t *testing.T) {
	ts, store, adminToken, readBundleToken, _ := newTestHTTPServer(t)
	ctx := context.Background()

	status, denied := doJSON(t, http.MethodGet, ts.URL+"/api/ops/instance-status", readBundleToken, nil)
	if status != http.StatusForbidden || denied.OK {
		t.Fatalf("read bundle token should not read ops instance status: status=%d body=%+v", status, denied)
	}

	status, created := doJSON(t, http.MethodPost, ts.URL+"/api/admin/users", adminToken, []byte(`{
		"email": "backup-user@example.com",
		"password": "password-123",
		"display_name": "Backup User",
		"slug": "backup-user"
	}`))
	if status != http.StatusCreated || !created.OK {
		t.Fatalf("POST /api/admin/users failed: status=%d body=%+v", status, created)
	}
	var createdPayload struct {
		User models.AdminUserAccount `json:"user"`
	}
	if err := json.Unmarshal(created.Data, &createdPayload); err != nil {
		t.Fatalf("decode created user: %v", err)
	}
	now := time.Now().UTC().Add(-time.Minute)
	if err := store.UpsertActiveLocalGitMirror(ctx, models.LocalGitMirror{
		UserID:            createdPayload.User.ID,
		RootPath:          filepath.Join(t.TempDir(), "git-mirror"),
		IsActive:          true,
		ExecutionMode:     localgitsync.ExecutionModeLocal,
		SyncState:         localgitsync.SyncStateIdle,
		AutoCommitEnabled: true,
		AutoPushEnabled:   true,
		AuthMode:          localgitsync.AuthModeLocalCredentials,
		RemoteName:        localgitsync.DefaultRemoteName,
		RemoteURL:         "https://github.com/example/vola-backup.git",
		RemoteBranch:      localgitsync.DefaultRemoteBranch,
		LastSyncedAt:      &now,
		LastPushAt:        &now,
		CreatedAt:         now,
		UpdatedAt:         now,
	}); err != nil {
		t.Fatalf("UpsertActiveLocalGitMirror: %v", err)
	}
	targetID := uuid.New()
	if err := store.UpsertBackupTarget(ctx, backups.Target{
		ID:                      targetID,
		UserID:                  createdPayload.User.ID,
		Kind:                    backups.KindS3,
		Name:                    "Instance S3",
		Enabled:                 true,
		SecretConfigured:        true,
		LastBackupAt:            &now,
		LastBackupObject:        "vola/test-instance.zip",
		RetentionKeepLast:       7,
		RetentionKeepDays:       0,
		CreatedAt:               now,
		UpdatedAt:               now,
		AutoBackupEnabled:       true,
		AutoBackupIntervalHours: 24,
	}); err != nil {
		t.Fatalf("UpsertBackupTarget: %v", err)
	}
	if err := store.InsertBackupRun(ctx, backups.Run{
		ID:          uuid.New(),
		UserID:      createdPayload.User.ID,
		TargetID:    targetID,
		TargetName:  "Instance S3",
		TargetKind:  backups.KindS3,
		Trigger:     backups.RunTriggerManual,
		Status:      backups.RunStatusSuccess,
		ObjectName:  "vola/test-instance.zip",
		SizeBytes:   1234,
		StartedAt:   now,
		CompletedAt: &now,
		DurationMs:  12,
		CreatedAt:   now,
	}); err != nil {
		t.Fatalf("InsertBackupRun: %v", err)
	}

	status, instance := doJSON(t, http.MethodGet, ts.URL+"/api/ops/instance-status", adminToken, nil)
	if status != http.StatusOK || !instance.OK {
		t.Fatalf("GET /api/ops/instance-status failed: status=%d body=%+v", status, instance)
	}
	for _, expected := range []string{
		`"status":"ok"`,
		`"users_total":2`,
		`"users_with_git_backup":1`,
		`"users_with_external_backup":1`,
		`"users_with_remote_backup_artifact":1`,
		`"latest_external_backup_object":"vola/test-instance.zip"`,
		`"user_slug":"backup-user"`,
		`"id":"instance_remote_backup_artifact"`,
	} {
		if !bytes.Contains(instance.Data, []byte(expected)) {
			t.Fatalf("expected %q in ops instance status: %s", expected, string(instance.Data))
		}
	}
}

func TestInstanceAdminAPIsRejectNonOwnerAdminToken(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()

	status, created := doJSON(t, http.MethodPost, ts.URL+"/api/admin/users", adminToken, []byte(`{
		"email": "regular-admin@example.com",
		"password": "password-123",
		"display_name": "Regular Admin",
		"slug": "regular-admin"
	}`))
	if status != http.StatusCreated || !created.OK {
		t.Fatalf("POST /api/admin/users failed: status=%d body=%+v", status, created)
	}
	var createdPayload struct {
		User models.AdminUserAccount `json:"user"`
	}
	if err := json.Unmarshal(created.Data, &createdPayload); err != nil {
		t.Fatalf("decode created user: %v", err)
	}
	userAdmin, err := store.CreateToken(ctx, createdPayload.User.ID, "regular-admin-token", []string{models.ScopeAdmin}, models.TrustLevelFull, time.Hour)
	if err != nil {
		t.Fatalf("CreateToken regular admin: %v", err)
	}

	status, ownStatus := doJSON(t, http.MethodGet, ts.URL+"/api/ops/status", userAdmin.Token, nil)
	if status != http.StatusOK || !ownStatus.OK {
		t.Fatalf("user admin token should read own ops status: status=%d body=%+v", status, ownStatus)
	}

	status, instanceStatus := doJSON(t, http.MethodGet, ts.URL+"/api/ops/instance-status", userAdmin.Token, nil)
	if status != http.StatusForbidden || instanceStatus.OK {
		t.Fatalf("user admin token should not read instance ops status: status=%d body=%+v", status, instanceStatus)
	}

	status, users := doJSON(t, http.MethodGet, ts.URL+"/api/admin/users", userAdmin.Token, nil)
	if status != http.StatusForbidden || users.OK {
		t.Fatalf("user admin token should not list instance users: status=%d body=%+v", status, users)
	}

	status, login := doAuthJSON(t, http.MethodPost, ts.URL+"/api/auth/login", []byte(`{
		"email": "regular-admin@example.com",
		"password": "password-123"
	}`))
	if status != http.StatusOK {
		t.Fatalf("login regular admin failed: status=%d body=%+v", status, login)
	}
	status, jwtUsers := doJSON(t, http.MethodGet, ts.URL+"/api/admin/users", login.AccessToken, nil)
	if status != http.StatusForbidden || jwtUsers.OK {
		t.Fatalf("regular JWT session should not list instance users: status=%d body=%+v", status, jwtUsers)
	}
}

func TestHostedInstanceAdminAPIsAllowConfiguredAdminUser(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:            testJWTSecret,
		VaultMasterKey:       strings.Repeat("0", 64),
		CORSOrigins:          []string{"http://localhost:3000"},
		RateLimit:            100,
		MaxBodySize:          10 * 1024 * 1024,
		PublicBaseURL:        "http://127.0.0.1:0",
		EnableSystemSettings: true,
	}
	ts, store, adminToken := newHostedTestHTTPServerWithConfig(t, cfg)
	ctx := context.Background()

	status, denied := doJSON(t, http.MethodGet, ts.URL+"/api/admin/users", adminToken, nil)
	if status != http.StatusForbidden || denied.OK {
		t.Fatalf("hosted admin token should not list users before instance admin config: status=%d body=%+v", status, denied)
	}

	owner, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	cfg.InstanceAdminUserIDs = []uuid.UUID{owner.ID}

	status, users := doJSON(t, http.MethodGet, ts.URL+"/api/admin/users", adminToken, nil)
	if status != http.StatusOK || !users.OK {
		t.Fatalf("configured hosted instance admin should list users: status=%d body=%+v", status, users)
	}
	status, instanceStatus := doJSON(t, http.MethodGet, ts.URL+"/api/ops/instance-status", adminToken, nil)
	if status != http.StatusOK || !instanceStatus.OK {
		t.Fatalf("configured hosted instance admin should read instance ops status: status=%d body=%+v", status, instanceStatus)
	}
}

func TestAdminUsersCanCreateAccountAndAssignQuota(t *testing.T) {
	ts, store, adminToken, readBundleToken, _ := newTestHTTPServer(t)

	status, denied := doJSON(t, http.MethodGet, ts.URL+"/api/admin/users", readBundleToken, nil)
	if status != http.StatusForbidden || denied.OK {
		t.Fatalf("read bundle token should not list admin users: status=%d body=%+v", status, denied)
	}

	status, created := doJSON(t, http.MethodPost, ts.URL+"/api/admin/users", adminToken, []byte(`{
		"email": "tester@example.com",
		"password": "password-123",
		"display_name": "Test User",
		"slug": "tester",
		"storage_quota_bytes": 12
	}`))
	if status != http.StatusCreated || !created.OK {
		t.Fatalf("POST /api/admin/users failed: status=%d body=%+v", status, created)
	}
	var createPayload struct {
		User models.AdminUserAccount `json:"user"`
	}
	if err := json.Unmarshal(created.Data, &createPayload); err != nil {
		t.Fatalf("decode created user: %v", err)
	}
	if createPayload.User.StorageQuotaBytes == nil || *createPayload.User.StorageQuotaBytes != 12 || createPayload.User.EffectiveStorageQuotaBytes != 12 {
		t.Fatalf("unexpected quota in created user: %+v", createPayload.User)
	}

	ctx := context.Background()
	if _, err := store.WriteEntry(ctx, createPayload.User.ID, "/notes/ok.txt", "123456789012", "text/plain", models.FileTreeWriteOptions{
		MinTrustLevel: models.TrustLevelGuest,
	}); err != nil {
		t.Fatalf("WriteEntry at user quota: %v", err)
	}
	if _, err := store.WriteEntry(ctx, createPayload.User.ID, "/notes/over.txt", "1", "text/plain", models.FileTreeWriteOptions{
		MinTrustLevel: models.TrustLevelGuest,
	}); !errors.Is(err, services.ErrStorageQuotaExceeded) {
		t.Fatalf("WriteEntry over user quota error = %v, want storage quota exceeded", err)
	}

	status, updated := doJSON(t, http.MethodPut, ts.URL+"/api/admin/users/"+createPayload.User.ID.String()+"/quota", adminToken, []byte(`{"storage_quota_bytes": null}`))
	if status != http.StatusOK || !updated.OK {
		t.Fatalf("PUT /api/admin/users/{id}/quota failed: status=%d body=%+v", status, updated)
	}
	if !bytes.Contains(updated.Data, []byte(`"storage_quota_bytes":null`)) {
		t.Fatalf("expected inherited quota after null update: %s", string(updated.Data))
	}
}

func TestTeamsSupportMultipleMembershipsAndIsolatedSkills(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	status, createdUser := doJSON(t, http.MethodPost, ts.URL+"/api/admin/users", adminToken, []byte(`{
		"email": "bob@example.com",
		"password": "password-123",
		"display_name": "Bob",
		"slug": "bob"
	}`))
	if status != http.StatusCreated || !createdUser.OK {
		t.Fatalf("create bob failed: status=%d body=%+v", status, createdUser)
	}

	status, login := doAuthJSON(t, http.MethodPost, ts.URL+"/api/auth/login", []byte(`{
		"email": "bob@example.com",
		"password": "password-123"
	}`))
	if status != http.StatusOK {
		t.Fatalf("login bob failed: status=%d body=%+v", status, login)
	}
	var authResp models.AuthResponse
	authResp = login

	status, personal := doJSON(t, http.MethodPut, ts.URL+"/api/tree/skills/private/SKILL.md", adminToken, []byte(`{
		"content": "# Private",
		"mime_type": "text/markdown",
		"min_trust_level": 2
	}`))
	if status != http.StatusOK || !personal.OK {
		t.Fatalf("write owner personal skill failed: status=%d body=%+v", status, personal)
	}

	status, teamOneResp := doJSON(t, http.MethodPost, ts.URL+"/api/teams", adminToken, []byte(`{
		"slug": "growth",
		"name": "Growth"
	}`))
	if status != http.StatusCreated || !teamOneResp.OK {
		t.Fatalf("create team growth failed: status=%d body=%+v", status, teamOneResp)
	}
	var teamOnePayload struct {
		Team models.Team `json:"team"`
	}
	if err := json.Unmarshal(teamOneResp.Data, &teamOnePayload); err != nil {
		t.Fatalf("decode team one: %v", err)
	}

	status, teamTwoResp := doJSON(t, http.MethodPost, ts.URL+"/api/teams", adminToken, []byte(`{
		"slug": "ops",
		"name": "Ops"
	}`))
	if status != http.StatusCreated || !teamTwoResp.OK {
		t.Fatalf("create team ops failed: status=%d body=%+v", status, teamTwoResp)
	}
	var teamTwoPayload struct {
		Team models.Team `json:"team"`
	}
	if err := json.Unmarshal(teamTwoResp.Data, &teamTwoPayload); err != nil {
		t.Fatalf("decode team two: %v", err)
	}

	status, memberOne := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamOnePayload.Team.ID.String()+"/members", adminToken, []byte(`{
		"user_slug": "bob",
		"role": "member"
	}`))
	if status != http.StatusCreated || !memberOne.OK {
		t.Fatalf("add bob to growth failed: status=%d body=%+v", status, memberOne)
	}
	status, memberTwo := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamTwoPayload.Team.ID.String()+"/members", adminToken, []byte(`{
		"user_slug": "bob",
		"role": "viewer"
	}`))
	if status != http.StatusCreated || !memberTwo.OK {
		t.Fatalf("add bob to ops failed: status=%d body=%+v", status, memberTwo)
	}

	status, teamSkill := doJSON(t, http.MethodPut, ts.URL+"/api/teams/"+teamOnePayload.Team.ID.String()+"/tree/skills/shared/SKILL.md", adminToken, []byte(`{
		"content": "# Shared",
		"mime_type": "text/markdown",
		"min_trust_level": 2
	}`))
	if status != http.StatusOK || !teamSkill.OK {
		t.Fatalf("write team skill failed: status=%d body=%+v", status, teamSkill)
	}

	status, bobTeams := doJSON(t, http.MethodGet, ts.URL+"/api/teams", authResp.AccessToken, nil)
	if status != http.StatusOK || !bobTeams.OK {
		t.Fatalf("bob list teams failed: status=%d body=%+v", status, bobTeams)
	}
	var listPayload struct {
		Teams []models.Team `json:"teams"`
	}
	if err := json.Unmarshal(bobTeams.Data, &listPayload); err != nil {
		t.Fatalf("decode bob teams: %v", err)
	}
	if len(listPayload.Teams) != 2 {
		t.Fatalf("bob team count = %d, want 2: %s", len(listPayload.Teams), string(bobTeams.Data))
	}

	status, readTeamSkill := doJSON(t, http.MethodGet, ts.URL+"/api/teams/"+teamOnePayload.Team.ID.String()+"/tree/skills/shared/SKILL.md", authResp.AccessToken, nil)
	if status != http.StatusOK || !readTeamSkill.OK {
		t.Fatalf("bob read team skill failed: status=%d body=%+v", status, readTeamSkill)
	}

	status, readPrivateSkill := doJSON(t, http.MethodGet, ts.URL+"/api/tree/skills/private/SKILL.md", authResp.AccessToken, nil)
	if status != http.StatusNotFound || readPrivateSkill.OK {
		t.Fatalf("bob should not read owner's personal skill: status=%d body=%+v", status, readPrivateSkill)
	}

	status, bobWriteGrowth := doJSON(t, http.MethodPut, ts.URL+"/api/teams/"+teamOnePayload.Team.ID.String()+"/tree/team/notes.md", authResp.AccessToken, []byte(`{
		"content": "member can write",
		"mime_type": "text/markdown"
	}`))
	if status != http.StatusOK || !bobWriteGrowth.OK {
		t.Fatalf("bob member write failed: status=%d body=%+v", status, bobWriteGrowth)
	}

	status, bobWriteOps := doJSON(t, http.MethodPut, ts.URL+"/api/teams/"+teamTwoPayload.Team.ID.String()+"/tree/team/notes.md", authResp.AccessToken, []byte(`{
		"content": "viewer cannot write",
		"mime_type": "text/markdown"
	}`))
	if status != http.StatusForbidden || bobWriteOps.OK {
		t.Fatalf("bob viewer write should be forbidden: status=%d body=%+v", status, bobWriteOps)
	}
}

func TestSQLiteBackupTargetsPersistAutomationSchedule(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	status, saved := doJSON(t, http.MethodPost, ts.URL+"/api/backup/targets", adminToken, []byte(`{
		"kind": "webdav",
		"name": "Nightly WebDAV",
		"enabled": true,
		"webdav_url": "https://dav.example.com/vola",
		"webdav_username": "demo@example.com",
		"auto_backup_enabled": true,
		"auto_backup_interval_hours": 6
	}`))
	if status != http.StatusOK || !saved.OK {
		t.Fatalf("POST /api/backup/targets failed: status=%d body=%+v", status, saved)
	}
	for _, expected := range []string{
		`"auto_backup_enabled":true`,
		`"auto_backup_interval_hours":6`,
		`"secret_configured":false`,
	} {
		if !bytes.Contains(saved.Data, []byte(expected)) {
			t.Fatalf("expected %q in saved backup target: %s", expected, string(saved.Data))
		}
	}

	status, listed := doJSON(t, http.MethodGet, ts.URL+"/api/backup/targets", adminToken, nil)
	if status != http.StatusOK || !listed.OK {
		t.Fatalf("GET /api/backup/targets failed: status=%d body=%+v", status, listed)
	}
	if !bytes.Contains(listed.Data, []byte(`"auto_backup_interval_hours":6`)) {
		t.Fatalf("expected automation schedule in backup targets list: %s", string(listed.Data))
	}
}

func TestSQLiteBackupRestorePreviewReadsNeuDriveZip(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	var payload bytes.Buffer
	zipWriter := zip.NewWriter(&payload)
	for pathValue, content := range map[string]string{
		"export/skills/demo/SKILL.md":              "# Demo",
		"export/memory/profile/preferences.md":     "prefers local backups",
		"export/vault/scopes.json":                 "{}",
		"export/memory/projects/example/README.md": "# Project",
	} {
		file, err := zipWriter.Create(pathValue)
		if err != nil {
			t.Fatalf("Create zip entry %s: %v", pathValue, err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatalf("Write zip entry %s: %v", pathValue, err)
		}
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatalf("Close zip writer: %v", err)
	}

	status, preview := doMultipartForm(t, http.MethodPost, ts.URL+"/api/backup/restore/preview", adminToken, "file", "vola-export.zip", payload.Bytes(), nil)
	if status != http.StatusOK || !preview.OK {
		t.Fatalf("POST /api/backup/restore/preview failed: status=%d body=%+v", status, preview)
	}
	for _, expected := range []string{
		`"recognized":true`,
		`"total_files":4`,
		`"id":"skills"`,
		`"id":"memory_profile"`,
		`"id":"projects"`,
		`"id":"vault"`,
		`"备份包包含 Vault 范围`,
	} {
		if !bytes.Contains(preview.Data, []byte(expected)) {
			t.Fatalf("expected %q in restore preview: %s", expected, string(preview.Data))
		}
	}
}

func TestSQLiteBackupRestoreApplySupportsSkipOverwriteAndRejectsUnsafePaths(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	var payload bytes.Buffer
	zipWriter := zip.NewWriter(&payload)
	for pathValue, content := range map[string]string{
		"export/skills/demo/SKILL.md": "first version",
	} {
		file, err := zipWriter.Create(pathValue)
		if err != nil {
			t.Fatalf("Create zip entry %s: %v", pathValue, err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatalf("Write zip entry %s: %v", pathValue, err)
		}
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatalf("Close zip writer: %v", err)
	}

	status, applied := doMultipartForm(t, http.MethodPost, ts.URL+"/api/backup/restore/apply", adminToken, "file", "vola-export.zip", payload.Bytes(), map[string]string{"mode": "skip"})
	if status != http.StatusOK || !applied.OK {
		t.Fatalf("POST /api/backup/restore/apply failed: status=%d body=%+v", status, applied)
	}
	for _, expected := range []string{`"applied":1`, `"action":"created"`, `"/skills/demo/SKILL.md"`} {
		if !bytes.Contains(applied.Data, []byte(expected)) {
			t.Fatalf("expected %q in restore apply response: %s", expected, string(applied.Data))
		}
	}

	status, skipped := doMultipartForm(t, http.MethodPost, ts.URL+"/api/backup/restore/apply", adminToken, "file", "vola-export.zip", payload.Bytes(), map[string]string{"mode": "skip"})
	if status != http.StatusOK || !skipped.OK {
		t.Fatalf("restore apply skip failed: status=%d body=%+v", status, skipped)
	}
	if !bytes.Contains(skipped.Data, []byte(`"skipped":1`)) {
		t.Fatalf("expected skip result: %s", string(skipped.Data))
	}

	status, overwritten := doMultipartForm(t, http.MethodPost, ts.URL+"/api/backup/restore/apply", adminToken, "file", "vola-export.zip", payload.Bytes(), map[string]string{"mode": "overwrite"})
	if status != http.StatusOK || !overwritten.OK {
		t.Fatalf("restore apply overwrite failed: status=%d body=%+v", status, overwritten)
	}
	if !bytes.Contains(overwritten.Data, []byte(`"overwritten":1`)) {
		t.Fatalf("expected overwrite result: %s", string(overwritten.Data))
	}

	var unsafePayload bytes.Buffer
	unsafeZip := zip.NewWriter(&unsafePayload)
	unsafeFile, err := unsafeZip.Create("export/../skills/bad/SKILL.md")
	if err != nil {
		t.Fatalf("Create unsafe zip entry: %v", err)
	}
	if _, err := unsafeFile.Write([]byte("bad")); err != nil {
		t.Fatalf("Write unsafe zip entry: %v", err)
	}
	if err := unsafeZip.Close(); err != nil {
		t.Fatalf("Close unsafe zip: %v", err)
	}
	status, rejected := doMultipartForm(t, http.MethodPost, ts.URL+"/api/backup/restore/apply", adminToken, "file", "unsafe.zip", unsafePayload.Bytes(), map[string]string{"mode": "overwrite"})
	if status != http.StatusBadRequest || rejected.OK {
		t.Fatalf("unsafe restore should be rejected: status=%d body=%+v", status, rejected)
	}
}

func TestSQLiteBackupRunHistoryRecordsManualSuccessAndFailure(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	var forceFailure bool
	backupServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Fatalf("unexpected backup method %s", r.Method)
		}
		if forceFailure {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer backupServer.Close()

	status, saved := doJSON(t, http.MethodPost, ts.URL+"/api/backup/targets", adminToken, []byte(`{
		"kind": "webdav",
		"name": "History WebDAV",
		"enabled": true,
		"webdav_url": "`+backupServer.URL+`",
		"retention_keep_last": 3,
		"retention_keep_days": 14
	}`))
	if status != http.StatusOK || !saved.OK {
		t.Fatalf("POST /api/backup/targets failed: status=%d body=%+v", status, saved)
	}
	var target backups.Target
	if err := json.Unmarshal(saved.Data, &target); err != nil {
		t.Fatalf("unmarshal saved target: %v", err)
	}

	status, runOK := doJSON(t, http.MethodPost, ts.URL+"/api/backup/targets/"+target.ID.String()+"/run", adminToken, []byte(`{}`))
	if status != http.StatusOK || !runOK.OK {
		t.Fatalf("manual backup run failed: status=%d body=%+v", status, runOK)
	}
	for _, expected := range []string{`"status":"success"`, `"trigger":"manual"`, `"retention_keep_last":3`, `"retention_keep_days":14`} {
		if !bytes.Contains(runOK.Data, []byte(expected)) {
			t.Fatalf("expected %q in run result: %s", expected, string(runOK.Data))
		}
	}

	forceFailure = true
	status, runFailed := doJSON(t, http.MethodPost, ts.URL+"/api/backup/targets/"+target.ID.String()+"/run", adminToken, []byte(`{}`))
	if status != http.StatusBadRequest || runFailed.OK {
		t.Fatalf("manual backup failure should return 400: status=%d body=%+v", status, runFailed)
	}

	status, history := doJSON(t, http.MethodGet, ts.URL+"/api/backup/runs?limit=5", adminToken, nil)
	if status != http.StatusOK || !history.OK {
		t.Fatalf("GET /api/backup/runs failed: status=%d body=%+v", status, history)
	}
	for _, expected := range []string{`"status":"success"`, `"status":"failed"`, `"target_name":"History WebDAV"`} {
		if !bytes.Contains(history.Data, []byte(expected)) {
			t.Fatalf("expected %q in backup history: %s", expected, string(history.Data))
		}
	}

	status, ops := doJSON(t, http.MethodGet, ts.URL+"/api/ops/status", adminToken, nil)
	if status != http.StatusOK || !ops.OK {
		t.Fatalf("GET /api/ops/status failed: status=%d body=%+v", status, ops)
	}
	for _, expected := range []string{`"history_count":2`, `"recent_runs"`, `"last_run_status":"failed"`} {
		if !bytes.Contains(ops.Data, []byte(expected)) {
			t.Fatalf("expected %q in ops status: %s", expected, string(ops.Data))
		}
	}
}

func TestSQLiteBackupRunHistoryRecordsAutomaticSuccessAndFailure(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	var forceFailure bool
	backupServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Fatalf("unexpected backup method %s", r.Method)
		}
		if forceFailure {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer backupServer.Close()

	status, saved := doJSON(t, http.MethodPost, ts.URL+"/api/backup/targets", adminToken, []byte(`{
		"kind": "webdav",
		"name": "Auto WebDAV",
		"enabled": true,
		"webdav_url": "`+backupServer.URL+`",
		"auto_backup_enabled": true,
		"auto_backup_interval_hours": 1
	}`))
	if status != http.StatusOK || !saved.OK {
		t.Fatalf("POST /api/backup/targets failed: status=%d body=%+v", status, saved)
	}

	backupSvc := newBackupServiceForSQLiteTest(t, store)
	result, err := backupSvc.RunDueTargets(context.Background(), time.Now().UTC(), 10)
	if err != nil {
		t.Fatalf("RunDueTargets success: %v", err)
	}
	if result.Succeeded != 1 || result.Failed != 0 {
		t.Fatalf("expected one successful auto backup, got %+v", result)
	}

	forceFailure = true
	result, err = backupSvc.RunDueTargets(context.Background(), time.Now().UTC().Add(2*time.Hour), 10)
	if err != nil {
		t.Fatalf("RunDueTargets failure: %v", err)
	}
	if result.Succeeded != 0 || result.Failed != 1 {
		t.Fatalf("expected one failed auto backup, got %+v", result)
	}

	status, history := doJSON(t, http.MethodGet, ts.URL+"/api/backup/runs?limit=5", adminToken, nil)
	if status != http.StatusOK || !history.OK {
		t.Fatalf("GET /api/backup/runs failed: status=%d body=%+v", status, history)
	}
	for _, expected := range []string{`"trigger":"auto"`, `"status":"success"`, `"status":"failed"`, `"target_name":"Auto WebDAV"`} {
		if !bytes.Contains(history.Data, []byte(expected)) {
			t.Fatalf("expected %q in automatic backup history: %s", expected, string(history.Data))
		}
	}

	status, ops := doJSON(t, http.MethodGet, ts.URL+"/api/ops/status", adminToken, nil)
	if status != http.StatusOK || !ops.OK {
		t.Fatalf("GET /api/ops/status failed: status=%d body=%+v", status, ops)
	}
	for _, expected := range []string{`"last_run_status":"failed"`, `"last_auto_backup_at"`, `"history_count":2`} {
		if !bytes.Contains(ops.Data, []byte(expected)) {
			t.Fatalf("expected %q in ops status: %s", expected, string(ops.Data))
		}
	}
}

func TestHostedGitMirrorAPIRemainsAvailableWhenSystemSettingsDisabled(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:            testJWTSecret,
		VaultMasterKey:       strings.Repeat("0", 64),
		CORSOrigins:          []string{"http://localhost:3000"},
		RateLimit:            100,
		MaxBodySize:          10 * 1024 * 1024,
		PublicBaseURL:        "http://127.0.0.1:0",
		EnableSystemSettings: false,
	}
	ts, _, adminToken := newHostedTestHTTPServerWithConfig(t, cfg)

	status, mirror := doJSON(t, http.MethodGet, ts.URL+"/api/git-mirror", adminToken, nil)
	if status != http.StatusOK || !mirror.OK {
		t.Fatalf("GET /api/git-mirror failed in hosted mode: status=%d body=%+v", status, mirror)
	}
	if !bytes.Contains(mirror.Data, []byte(`"execution_mode":"hosted"`)) {
		t.Fatalf("expected hosted execution mode in git mirror payload: %s", string(mirror.Data))
	}

	status, updated := doJSON(t, http.MethodPut, ts.URL+"/api/git-mirror", adminToken, []byte(`{
		"auto_commit_enabled": true,
		"auto_push_enabled": false,
		"auth_mode": "local_credentials",
		"remote_name": "origin",
		"remote_url": "https://github.com/acme/demo.git",
		"remote_branch": "main"
	}`))
	if status != http.StatusBadRequest || updated.OK {
		t.Fatalf("expected hosted local_credentials update to fail: status=%d body=%+v", status, updated)
	}
}

func TestHostedGitMirrorDefaultBackupRepoCreatesAndReuses(t *testing.T) {
	ghState := &fakeGitHubAppOAuthState{
		login:      "octocat",
		permission: "write",
	}
	gh := newFakeGitHubAppOAuthServer(t, ghState)
	cfg := &config.Config{
		JWTSecret:             testJWTSecret,
		VaultMasterKey:        strings.Repeat("0", 64),
		CORSOrigins:           []string{"http://localhost:3000"},
		RateLimit:             100,
		MaxBodySize:           10 * 1024 * 1024,
		PublicBaseURL:         "http://127.0.0.1:0",
		GitHubAppClientID:     "client-id",
		GitHubAppClientSecret: "client-secret",
		GitHubAppSlug:         "vola",
	}
	ts, _, adminToken := newHostedTestHTTPServerWithConfig(
		t,
		cfg,
		localgitsync.WithGitHubAPIBaseURL(gh.URL),
		localgitsync.WithGitHubBaseURL(gh.URL),
		localgitsync.WithGitHubAppConfig("client-id", "client-secret", "vola"),
		localgitsync.WithHTTPClient(gh.Client()),
	)
	connectGitHubAppUserForTest(t, ts.URL, adminToken)

	status, created := doJSON(t, http.MethodPost, ts.URL+"/api/git-mirror/github-app/default-backup-repo", adminToken, []byte(`{}`))
	if status != http.StatusOK || !created.OK {
		t.Fatalf("default backup repo create failed: status=%d body=%+v", status, created)
	}
	for _, expected := range []string{
		`"repo_name":"vola-backup"`,
		`"remote_url":"https://github.com/octocat/vola-backup.git"`,
		`"auth_mode":"github_app_user"`,
		`"auto_push_enabled":true`,
		`"remote_name":"origin"`,
		`"remote_branch":"main"`,
	} {
		if !bytes.Contains(created.Data, []byte(expected)) {
			t.Fatalf("expected %q in created payload: %s", expected, string(created.Data))
		}
	}
	if got := ghState.createCountValue(); got != 1 {
		t.Fatalf("create count after first call = %d, want 1", got)
	}

	status, reused := doJSON(t, http.MethodPost, ts.URL+"/api/git-mirror/github-app/default-backup-repo", adminToken, []byte(`{}`))
	if status != http.StatusOK || !reused.OK {
		t.Fatalf("default backup repo reuse failed: status=%d body=%+v", status, reused)
	}
	if got := ghState.createCountValue(); got != 1 {
		t.Fatalf("create count after reuse = %d, want 1", got)
	}
}

func TestHostedGitMirrorDefaultBackupRepoDisconnectsStaleGitHubAppConnection(t *testing.T) {
	ghState := &fakeGitHubAppOAuthState{
		login:           "octocat",
		permission:      "write",
		createForbidden: true,
	}
	gh := newFakeGitHubAppOAuthServer(t, ghState)
	cfg := &config.Config{
		JWTSecret:             testJWTSecret,
		VaultMasterKey:        strings.Repeat("0", 64),
		CORSOrigins:           []string{"http://localhost:3000"},
		RateLimit:             100,
		MaxBodySize:           10 * 1024 * 1024,
		PublicBaseURL:         "http://127.0.0.1:0",
		GitHubAppClientID:     "client-id",
		GitHubAppClientSecret: "client-secret",
		GitHubAppSlug:         "vola",
	}
	ts, _, adminToken := newHostedTestHTTPServerWithConfig(
		t,
		cfg,
		localgitsync.WithGitHubAPIBaseURL(gh.URL),
		localgitsync.WithGitHubBaseURL(gh.URL),
		localgitsync.WithGitHubAppConfig("client-id", "client-secret", "vola"),
		localgitsync.WithHTTPClient(gh.Client()),
	)
	connectGitHubAppUserForTest(t, ts.URL, adminToken)

	status, failed := doJSON(t, http.MethodPost, ts.URL+"/api/git-mirror/github-app/default-backup-repo", adminToken, []byte(`{}`))
	if status != http.StatusForbidden || failed.OK {
		t.Fatalf("expected default backup repo create to fail: status=%d body=%+v", status, failed)
	}
	if failed.Code != ErrCodeGitHubAppPermissionUpdateRequired {
		t.Fatalf("expected GitHub App permission update error code, got %+v", failed)
	}
	if !strings.Contains(failed.Message, "old GitHub Backup connection was disconnected") {
		t.Fatalf("expected disconnect guidance in GitHub App permission error, got %+v", failed)
	}
	if got := ghState.createCountValue(); got != 0 {
		t.Fatalf("create count after forbidden create = %d, want 0", got)
	}

	status, settingsEnv := doJSON(t, http.MethodGet, ts.URL+"/api/git-mirror", adminToken, nil)
	if status != http.StatusOK || !settingsEnv.OK {
		t.Fatalf("git mirror settings after permission failure failed: status=%d body=%+v", status, settingsEnv)
	}
	var settings localgitsync.MirrorSettings
	if err := json.Unmarshal(settingsEnv.Data, &settings); err != nil {
		t.Fatalf("unmarshal settings: %v", err)
	}
	if settings.GitHubAppUserConnected {
		t.Fatalf("expected stale GitHub App connection to be cleared, got %+v", settings)
	}
}

func TestHostedGitMirrorDefaultBackupRepoRequiresGitHubAppConnection(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:             testJWTSecret,
		VaultMasterKey:        strings.Repeat("0", 64),
		CORSOrigins:           []string{"http://localhost:3000"},
		RateLimit:             100,
		MaxBodySize:           10 * 1024 * 1024,
		PublicBaseURL:         "http://127.0.0.1:0",
		GitHubAppClientID:     "client-id",
		GitHubAppClientSecret: "client-secret",
		GitHubAppSlug:         "vola",
	}
	ts, _, adminToken := newHostedTestHTTPServerWithConfig(
		t,
		cfg,
		localgitsync.WithGitHubAppConfig("client-id", "client-secret", "vola"),
	)

	status, failed := doJSON(t, http.MethodPost, ts.URL+"/api/git-mirror/github-app/default-backup-repo", adminToken, []byte(`{}`))
	if status != http.StatusBadRequest || failed.OK {
		t.Fatalf("expected default backup repo without connection to fail: status=%d body=%+v", status, failed)
	}
	if !strings.Contains(failed.Message+failed.Error.Message, "not connected") {
		t.Fatalf("expected not connected error, got %+v", failed)
	}
}

func TestHostedGitMirrorManualSyncIsRateLimited(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:            testJWTSecret,
		VaultMasterKey:       strings.Repeat("0", 64),
		CORSOrigins:          []string{"http://localhost:3000"},
		RateLimit:            100,
		MaxBodySize:          10 * 1024 * 1024,
		PublicBaseURL:        "http://127.0.0.1:0",
		EnableSystemSettings: false,
	}
	ts, _, adminToken := newHostedTestHTTPServerWithConfig(t, cfg)
	status, updated := doJSON(t, http.MethodPut, ts.URL+"/api/git-mirror", adminToken, []byte(`{
		"auto_commit_enabled": true,
		"auto_push_enabled": false,
		"auth_mode": "github_token",
		"remote_name": "origin",
		"remote_url": "https://github.com/acme/demo.git",
		"remote_branch": "main"
	}`))
	if status != http.StatusOK || !updated.OK {
		t.Fatalf("PUT /api/git-mirror failed: status=%d body=%+v", status, updated)
	}

	status, first := doJSON(t, http.MethodPost, ts.URL+"/api/git-mirror/sync", adminToken, []byte(`{}`))
	if status != http.StatusOK || !first.OK {
		t.Fatalf("first sync failed: status=%d body=%+v", status, first)
	}

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/git-mirror/sync", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+adminToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("second sync request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("second sync status = %d, want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header")
	}
	var failed struct {
		Code          string `json:"code"`
		RetryAfterSec int    `json:"retry_after_sec"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&failed); err != nil {
		t.Fatalf("decode rate limit response: %v", err)
	}
	if failed.Code != ErrCodeRateLimit || failed.RetryAfterSec <= 0 {
		t.Fatalf("unexpected rate limit payload: %+v", failed)
	}
}

func TestHostedGitMirrorManualSyncRateLimitCanBeDisabled(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:                             testJWTSecret,
		VaultMasterKey:                        strings.Repeat("0", 64),
		CORSOrigins:                           []string{"http://localhost:3000"},
		RateLimit:                             100,
		MaxBodySize:                           10 * 1024 * 1024,
		PublicBaseURL:                         "http://127.0.0.1:0",
		EnableSystemSettings:                  false,
		GitMirrorManualSyncCooldownSeconds:    0,
		GitMirrorManualSyncCooldownConfigured: true,
	}
	ts, _, adminToken := newHostedTestHTTPServerWithConfig(t, cfg)
	status, updated := doJSON(t, http.MethodPut, ts.URL+"/api/git-mirror", adminToken, []byte(`{
		"auto_commit_enabled": true,
		"auto_push_enabled": false,
		"auth_mode": "github_token",
		"remote_name": "origin",
		"remote_url": "https://github.com/acme/demo.git",
		"remote_branch": "main"
	}`))
	if status != http.StatusOK || !updated.OK {
		t.Fatalf("PUT /api/git-mirror failed: status=%d body=%+v", status, updated)
	}

	for i := 0; i < 2; i++ {
		status, synced := doJSON(t, http.MethodPost, ts.URL+"/api/git-mirror/sync", adminToken, []byte(`{}`))
		if status != http.StatusOK || !synced.OK {
			t.Fatalf("sync %d failed with disabled rate limit: status=%d body=%+v", i+1, status, synced)
		}
	}
}

func TestLocalGitMirrorManualSyncIsNotRateLimitedByDefault(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	v, err := vault.NewVault(strings.Repeat("0", 64))
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	mirrorSvc := localgitsync.New(store, v)
	if _, err := mirrorSvc.RegisterMirrorAndSync(ctx, user.ID, filepath.Join(t.TempDir(), "mirror")); err != nil {
		t.Fatalf("RegisterMirrorAndSync: %v", err)
	}

	for i := 0; i < 2; i++ {
		status, synced := doJSON(t, http.MethodPost, ts.URL+"/api/git-mirror/sync", adminToken, []byte(`{}`))
		if status != http.StatusOK || !synced.OK {
			t.Fatalf("local sync %d should not be rate limited by default: status=%d body=%+v", i+1, status, synced)
		}
	}
}

func TestSQLiteSharedServerRegisterLoginRefresh(t *testing.T) {
	ts, _, _, _, _ := newTestHTTPServer(t)

	registerBody := []byte(`{"email":"new@example.com","password":"hunter22","display_name":"New User","slug":"new-user"}`)
	registerReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/auth/register", bytes.NewReader(registerBody))
	registerReq.Header.Set("Content-Type", "application/json")
	registerResp, err := http.DefaultClient.Do(registerReq)
	if err != nil {
		t.Fatalf("POST /api/auth/register: %v", err)
	}
	defer registerResp.Body.Close()
	if registerResp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(registerResp.Body)
		t.Fatalf("register status = %d body=%s", registerResp.StatusCode, string(body))
	}
	var registered models.AuthResponse
	if err := json.NewDecoder(registerResp.Body).Decode(&registered); err != nil {
		t.Fatalf("decode register: %v", err)
	}
	if registered.AccessToken == "" || registered.RefreshToken == "" {
		t.Fatalf("expected auth tokens in register response: %+v", registered)
	}

	meReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+registered.AccessToken)
	meResp, err := http.DefaultClient.Do(meReq)
	if err != nil {
		t.Fatalf("GET /api/auth/me: %v", err)
	}
	defer meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(meResp.Body)
		t.Fatalf("auth me status = %d body=%s", meResp.StatusCode, string(body))
	}
	var me testEnvelope
	if err := json.NewDecoder(meResp.Body).Decode(&me); err != nil {
		t.Fatalf("decode auth me: %v", err)
	}
	if !bytes.Contains(me.Data, []byte(`"slug":"new-user"`)) {
		t.Fatalf("unexpected auth me payload: %s", string(me.Data))
	}
	if !bytes.Contains(me.Data, []byte(`"effective_storage_quota_bytes":104857600`)) {
		t.Fatalf("auth me missing default storage quota: %s", string(me.Data))
	}
	if !bytes.Contains(me.Data, []byte(`"storage_used_bytes":0`)) {
		t.Fatalf("auth me missing storage usage: %s", string(me.Data))
	}

	refreshReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/auth/refresh", bytes.NewReader([]byte(`{"refresh_token":"`+registered.RefreshToken+`"}`)))
	refreshReq.Header.Set("Content-Type", "application/json")
	refreshResp, err := http.DefaultClient.Do(refreshReq)
	if err != nil {
		t.Fatalf("POST /api/auth/refresh: %v", err)
	}
	defer refreshResp.Body.Close()
	if refreshResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(refreshResp.Body)
		t.Fatalf("refresh status = %d body=%s", refreshResp.StatusCode, string(body))
	}
	var refreshed models.AuthResponse
	if err := json.NewDecoder(refreshResp.Body).Decode(&refreshed); err != nil {
		t.Fatalf("decode refresh: %v", err)
	}
	if refreshed.AccessToken == "" || refreshed.RefreshToken == "" {
		t.Fatalf("expected auth tokens in refresh response: %+v", refreshed)
	}
}

func TestHostedSharedServerRegisterLoginRefresh(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:                testJWTSecret,
		VaultMasterKey:           strings.Repeat("0", 64),
		CORSOrigins:              []string{"http://localhost:3000"},
		RateLimit:                100,
		MaxBodySize:              10 * 1024 * 1024,
		PublicBaseURL:            "http://127.0.0.1:0",
		EnablePublicRegistration: true,
		GitMirrorHostedRoot:      filepath.Join(t.TempDir(), "hosted-root"),
	}
	ts, _, _ := newHostedTestHTTPServerWithConfig(t, cfg)

	registerBody := []byte(`{"email":"hosted-new@example.com","password":"hostedpass22","display_name":"Hosted User","slug":"hosted-new-user"}`)
	registerReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/auth/register", bytes.NewReader(registerBody))
	registerReq.Header.Set("Content-Type", "application/json")
	registerResp, err := http.DefaultClient.Do(registerReq)
	if err != nil {
		t.Fatalf("POST hosted /api/auth/register: %v", err)
	}
	defer registerResp.Body.Close()
	if registerResp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(registerResp.Body)
		t.Fatalf("hosted register status = %d body=%s", registerResp.StatusCode, string(body))
	}
	var registered models.AuthResponse
	if err := json.NewDecoder(registerResp.Body).Decode(&registered); err != nil {
		t.Fatalf("decode hosted register: %v", err)
	}
	if registered.AccessToken == "" || registered.RefreshToken == "" {
		t.Fatalf("expected hosted auth tokens in register response: %+v", registered)
	}

	loginReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/auth/login", bytes.NewReader([]byte(`{"email":"hosted-new@example.com","password":"hostedpass22"}`)))
	loginReq.Header.Set("Content-Type", "application/json")
	loginResp, err := http.DefaultClient.Do(loginReq)
	if err != nil {
		t.Fatalf("POST hosted /api/auth/login: %v", err)
	}
	defer loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(loginResp.Body)
		t.Fatalf("hosted login status = %d body=%s", loginResp.StatusCode, string(body))
	}
	var loggedIn models.AuthResponse
	if err := json.NewDecoder(loginResp.Body).Decode(&loggedIn); err != nil {
		t.Fatalf("decode hosted login: %v", err)
	}
	if loggedIn.AccessToken == "" || loggedIn.RefreshToken == "" {
		t.Fatalf("expected hosted auth tokens in login response: %+v", loggedIn)
	}
}

func TestLocalCloudRegisterStatusPushAndPullUsesOfficialCloud(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.json")
	t.Setenv(runtimecfg.ConfigEnv, configPath)
	t.Setenv("HOME", tempDir)

	var importedBundle models.Bundle
	importCalls := 0
	cloudUsedBytes := int64(0)
	exportedBundle := models.Bundle{
		Version:   models.BundleVersionV1,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Source:    "official-cloud-test",
		Mode:      "merge",
		Profile: map[string]string{
			"preferences": "cloud profile preference",
		},
		Memory: []models.BundleMemoryItem{
			{
				Content:   "remember cloud pull",
				Title:     "cloud pull note",
				Source:    "cloud-test",
				CreatedAt: time.Now().UTC().Format(time.RFC3339),
			},
		},
		Skills: map[string]models.BundleSkill{
			"cloud-pulled": {
				Files: map[string]string{
					"SKILL.md": "# Cloud Pulled\n",
				},
			},
		},
		Documents: map[string]models.BundleDocumentFile{
			"/projects/private-doc-library/cloud-import.md": {
				Content:     "# Cloud Import\n",
				ContentType: "text/markdown",
				Kind:        "project_file",
				Metadata: map[string]interface{}{
					"sync_channel":     "vola-cloud",
					"exclude_from_git": true,
				},
			},
		},
		Stats: models.BundleStats{
			TotalSkills:   1,
			TotalFiles:    2,
			TotalBytes:    int64(len("# Cloud Pulled\n") + len("# Cloud Import\n") + len("remember cloud pull") + len("cloud profile preference")),
			ProfileItems:  1,
			MemoryItems:   1,
			DocumentFiles: 1,
		},
	}
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/register":
			if r.Method != http.MethodPost {
				t.Fatalf("unexpected register method: %s", r.Method)
			}
			writeJSON(w, http.StatusCreated, models.AuthResponse{
				AccessToken:  "cloud-access",
				RefreshToken: "cloud-refresh",
				ExpiresIn:    86400,
				User: models.User{
					Slug:        "cloud-user",
					DisplayName: "Cloud User",
					Email:       "cloud@example.com",
				},
			})
		case "/api/auth/me":
			if got := r.Header.Get("Authorization"); got != "Bearer cloud-access" {
				t.Fatalf("unexpected auth header for me: %q", got)
			}
			respondOK(w, map[string]any{
				"slug":                          "cloud-user",
				"display_name":                  "Cloud User",
				"email":                         "cloud@example.com",
				"storage_quota_bytes":           nil,
				"effective_storage_quota_bytes": int64(100 * 1024 * 1024),
				"storage_used_bytes":            cloudUsedBytes,
			})
		case "/agent/import/bundle":
			if got := r.Header.Get("Authorization"); got != "Bearer cloud-access" {
				t.Fatalf("unexpected auth header for import: %q", got)
			}
			importCalls++
			if err := json.NewDecoder(r.Body).Decode(&importedBundle); err != nil {
				t.Fatalf("decode imported bundle: %v", err)
			}
			cloudUsedBytes = importedBundle.Stats.TotalBytes
			respondOK(w, &models.BundleImportResult{
				Version:        importedBundle.Version,
				Mode:           importedBundle.Mode,
				SkillsWritten:  len(importedBundle.Skills),
				FilesWritten:   importedBundle.Stats.TotalFiles,
				MemoryImported: importedBundle.Stats.MemoryItems,
			})
		case "/agent/import/bundle/conditional":
			if got := r.Header.Get("Authorization"); got != "Bearer cloud-access" {
				t.Fatalf("unexpected auth header for conditional import: %q", got)
			}
			var request conditionalBundleImportRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Fatalf("decode conditional imported bundle: %v", err)
			}
			expectedRevision, err := localCloudSyncContentFingerprint(&exportedBundle)
			if err != nil {
				t.Fatal(err)
			}
			if request.ExpectedRevision != expectedRevision {
				respondError(w, http.StatusConflict, ErrCodeConflict, "cloud bundle changed after background check")
				return
			}
			importCalls++
			importedBundle = request.Bundle
			cloudUsedBytes = importedBundle.Stats.TotalBytes
			respondOK(w, &models.BundleImportResult{
				Version:        importedBundle.Version,
				Mode:           importedBundle.Mode,
				SkillsWritten:  len(importedBundle.Skills),
				FilesWritten:   importedBundle.Stats.TotalFiles,
				MemoryImported: importedBundle.Stats.MemoryItems,
			})
		case "/agent/export/bundle":
			if got := r.Header.Get("Authorization"); got != "Bearer cloud-access" {
				t.Fatalf("unexpected auth header for export: %q", got)
			}
			respondOK(w, exportedBundle)
		default:
			t.Fatalf("unexpected cloud request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer cloud.Close()

	if err := runtimecfg.SaveConfig(configPath, &runtimecfg.CLIConfig{
		Version: 3,
		Profiles: map[string]runtimecfg.SyncProfile{
			localCloudProfileName: {APIBase: cloud.URL},
		},
		Local: runtimecfg.LocalConfig{Connections: map[string]runtimecfg.LocalConnection{}},
	}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	if _, err := store.WriteEntry(ctx, user.ID, "/skills/cloud-demo/SKILL.md", "# Cloud Demo\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("WriteEntry skill: %v", err)
	}
	if err := store.UpsertProfile(ctx, user.ID, "preferences", "prefers bright blue", "test"); err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	if _, err := store.WriteScratchWithTitle(ctx, user.ID, "remember cloud sync", "test", "sync note"); err != nil {
		t.Fatalf("WriteScratchWithTitle: %v", err)
	}
	if _, err := store.WriteEntry(ctx, user.ID, "/projects/private-doc-library/local-source.md", "# Local Source\n", "text/markdown", models.FileTreeWriteOptions{
		Kind: "project_file",
		Metadata: map[string]interface{}{
			"sync_channel":     "vola-cloud",
			"exclude_from_git": true,
		},
	}); err != nil {
		t.Fatalf("WriteEntry local document library file: %v", err)
	}
	if _, err := store.WriteEntry(ctx, user.ID, "/skills/device-private/SKILL.md", "# Device Private\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("WriteEntry local-only Skill: %v", err)
	}
	if _, err := store.WriteEntry(ctx, user.ID, "/projects/private-doc-library/device-private.md", "# Device Private\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("WriteEntry local-only document: %v", err)
	}
	policyContent, err := json.Marshal(localAssetPolicyDocument{
		Version: "vola.asset-policies/v1",
		Policies: map[string]string{
			"skill:/skills/device-private":                             "local_only",
			"document:/projects/private-doc-library/device-private.md": "local_only",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.WriteEntry(ctx, user.ID, localAssetPolicyPath, string(policyContent), "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("WriteEntry asset policy: %v", err)
	}

	status, registered := doJSON(t, http.MethodPost, ts.URL+"/api/local/cloud/register", adminToken, []byte(`{
		"email":"cloud@example.com",
		"password":"cloudpass22",
		"display_name":"Cloud User",
		"slug":"cloud-user"
	}`))
	if status != http.StatusCreated || !registered.OK {
		t.Fatalf("local cloud register failed: status=%d body=%+v", status, registered)
	}
	if !bytes.Contains(registered.Data, []byte(`"connected":true`)) ||
		!bytes.Contains(registered.Data, []byte(`"effective_storage_quota_bytes":104857600`)) ||
		!bytes.Contains(registered.Data, []byte(`"storage_used_bytes":0`)) {
		t.Fatalf("unexpected register status payload: %s", string(registered.Data))
	}

	_, saved, err := runtimecfg.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	profile := saved.Profiles[localCloudProfileName]
	if profile.APIBase != cloud.URL || profile.Token != "cloud-access" || profile.RefreshToken != "cloud-refresh" {
		t.Fatalf("official profile not saved correctly: %+v", profile)
	}

	status, background := doJSON(t, http.MethodGet, ts.URL+"/api/local/cloud/background", adminToken, nil)
	if status != http.StatusOK || !background.OK || !bytes.Contains(background.Data, []byte(`"enabled":false`)) || !bytes.Contains(background.Data, []byte(`"interval_minutes":15`)) {
		t.Fatalf("unexpected default background sync status: status=%d body=%s", status, string(background.Data))
	}
	status, background = doJSON(t, http.MethodPut, ts.URL+"/api/local/cloud/background", adminToken, []byte(`{"enabled":true,"auto_push":true,"interval_minutes":5}`))
	if status != http.StatusConflict || background.OK {
		t.Fatalf("automatic upload without a baseline should be rejected: status=%d body=%s", status, string(background.Data))
	}
	status, background = doJSON(t, http.MethodPut, ts.URL+"/api/local/cloud/background", adminToken, []byte(`{"enabled":true,"interval_minutes":5}`))
	if status != http.StatusOK || !background.OK || !bytes.Contains(background.Data, []byte(`"enabled":true`)) {
		t.Fatalf("enable background sync failed: status=%d body=%s", status, string(background.Data))
	}
	status, background = doJSON(t, http.MethodPost, ts.URL+"/api/local/cloud/background/check", adminToken, []byte(`{}`))
	if status != http.StatusOK || !background.OK || !bytes.Contains(background.Data, []byte(`"state":"changes_available"`)) || !bytes.Contains(background.Data, []byte(`"create":`)) {
		t.Fatalf("background cloud check failed: status=%d body=%s", status, string(background.Data))
	}

	status, pushed := doJSON(t, http.MethodPost, ts.URL+"/api/local/cloud/push", adminToken, []byte(`{}`))
	if status != http.StatusOK || !pushed.OK {
		t.Fatalf("local cloud push failed: status=%d body=%+v", status, pushed)
	}
	if importCalls != 1 {
		t.Fatalf("import calls = %d, want 1", importCalls)
	}
	if importedBundle.Version != models.BundleVersionV1 || importedBundle.Stats.TotalFiles == 0 || importedBundle.Stats.MemoryItems == 0 || importedBundle.Stats.DocumentFiles == 0 {
		t.Fatalf("unexpected imported bundle: %+v", importedBundle)
	}
	if importedBundle.Documents["/projects/private-doc-library/local-source.md"].Content != "# Local Source\n" {
		t.Fatalf("local document library file was not included in cloud push: %+v", importedBundle.Documents)
	}
	if _, exists := importedBundle.Documents["/projects/private-doc-library/device-private.md"]; exists {
		t.Fatalf("local-only document was included in cloud push: %+v", importedBundle.Documents)
	}
	if _, exists := importedBundle.Skills["device-private"]; exists {
		t.Fatalf("local-only Skill was included in cloud push: %+v", importedBundle.Skills)
	}
	if len(importedBundle.DeletedDocuments) != 1 || importedBundle.DeletedDocuments[0] != "/projects/private-doc-library/device-private.md" || len(importedBundle.DeletedSkills) != 1 || importedBundle.DeletedSkills[0] != "device-private" {
		t.Fatalf("local-only cloud deletion list is incomplete: documents=%+v skills=%+v", importedBundle.DeletedDocuments, importedBundle.DeletedSkills)
	}
	deviceRecordFound := false
	deviceAssetManifestFound := false
	for path, document := range importedBundle.Documents {
		if strings.HasPrefix(path, localDeviceLedgerRoot+"/") {
			deviceRecordFound = true
			if strings.Contains(strings.ToLower(document.Content), "token") || strings.Contains(strings.ToLower(document.Content), "password") {
				t.Fatalf("portable device record contains credential-like fields: %s", document.Content)
			}
		}
		if strings.HasPrefix(path, localDeviceAssetManifestRoot+"/") {
			deviceAssetManifestFound = true
			lower := strings.ToLower(document.Content)
			if strings.Contains(lower, "token") || strings.Contains(lower, "password") || strings.Contains(document.Content, "/Users/") || strings.Contains(document.Content, "device-private") {
				t.Fatalf("device asset manifest contains private device data: %s", document.Content)
			}
		}
	}
	if !deviceRecordFound {
		t.Fatalf("cloud push did not include a portable device record: %+v", importedBundle.Documents)
	}
	if !deviceAssetManifestFound {
		t.Fatalf("cloud push did not include a device asset manifest: %+v", importedBundle.Documents)
	}
	if !bytes.Contains(pushed.Data, []byte(`"storage_used_bytes":`)) ||
		!bytes.Contains(pushed.Data, []byte(`"files_written":5`)) ||
		!bytes.Contains(pushed.Data, []byte(`"memory_imported":1`)) ||
		!bytes.Contains(pushed.Data, []byte(`"document_files":4`)) {
		t.Fatalf("unexpected push payload: %s", string(pushed.Data))
	}
	status, background = doJSON(t, http.MethodGet, ts.URL+"/api/local/cloud/background", adminToken, nil)
	if status != http.StatusOK || !background.OK || !bytes.Contains(background.Data, []byte(`"state":"current"`)) || !bytes.Contains(background.Data, []byte(`"enabled":true`)) || !bytes.Contains(background.Data, []byte(`"baseline_ready":true`)) {
		t.Fatalf("successful push did not clear background sync state: status=%d body=%s", status, string(background.Data))
	}
	status, background = doJSON(t, http.MethodPut, ts.URL+"/api/local/cloud/background", adminToken, []byte(`{"enabled":true,"auto_push":true,"interval_minutes":5}`))
	if status != http.StatusOK || !background.OK || !bytes.Contains(background.Data, []byte(`"auto_push":true`)) {
		t.Fatalf("enable safe automatic upload failed: status=%d body=%s", status, string(background.Data))
	}

	status, unconfirmed := doJSON(t, http.MethodPost, ts.URL+"/api/local/cloud/pull", adminToken, []byte(`{}`))
	if status != http.StatusBadRequest || unconfirmed.OK {
		t.Fatalf("unconfirmed cloud pull should be rejected: status=%d body=%+v", status, unconfirmed)
	}

	status, pullPreviewEnvelope := doJSON(t, http.MethodPost, ts.URL+"/api/local/cloud/pull/preview", adminToken, []byte(`{}`))
	if status != http.StatusOK || !pullPreviewEnvelope.OK {
		t.Fatalf("local cloud pull preview failed: status=%d body=%+v", status, pullPreviewEnvelope)
	}
	var pullPreview struct {
		Preview models.BundlePreviewResult `json:"preview"`
	}
	if err := json.Unmarshal(pullPreviewEnvelope.Data, &pullPreview); err != nil {
		t.Fatalf("decode cloud pull preview: %v", err)
	}
	if pullPreview.Preview.Fingerprint == "" || pullPreview.Preview.Summary.Create == 0 || len(pullPreview.Preview.Documents) == 0 {
		t.Fatalf("unexpected cloud pull preview: %+v", pullPreview.Preview)
	}
	pullRequest, err := json.Marshal(localCloudPullRequest{
		Confirmed:           true,
		ExpectedFingerprint: pullPreview.Preview.Fingerprint,
	})
	if err != nil {
		t.Fatal(err)
	}
	status, pulled := doJSON(t, http.MethodPost, ts.URL+"/api/local/cloud/pull", adminToken, pullRequest)
	if status != http.StatusOK || !pulled.OK {
		t.Fatalf("local cloud pull failed: status=%d body=%+v", status, pulled)
	}
	if !bytes.Contains(pulled.Data, []byte(`"files_written":2`)) ||
		!bytes.Contains(pulled.Data, []byte(`"memory_imported":1`)) ||
		!bytes.Contains(pulled.Data, []byte(`"total_files":2`)) ||
		!bytes.Contains(pulled.Data, []byte(`"document_files":1`)) {
		t.Fatalf("unexpected pull payload: %s", string(pulled.Data))
	}
	pulledEntry, err := store.Read(ctx, user.ID, "/skills/cloud-pulled/SKILL.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read pulled skill: %v", err)
	}
	if pulledEntry.Content != "# Cloud Pulled\n" {
		t.Fatalf("unexpected pulled skill content: %q", pulledEntry.Content)
	}
	pulledDocEntry, err := store.Read(ctx, user.ID, "/projects/private-doc-library/cloud-import.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read pulled document library file: %v", err)
	}
	if pulledDocEntry.Content != "# Cloud Import\n" || pulledDocEntry.Metadata["exclude_from_git"] != true {
		t.Fatalf("unexpected pulled document entry: %+v", pulledDocEntry)
	}
	scratch, err := store.GetScratchActive(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetScratchActive: %v", err)
	}
	foundMemory := false
	for _, item := range scratch {
		if item.Content == "remember cloud pull" {
			foundMemory = true
		}
	}
	if !foundMemory {
		t.Fatalf("pulled memory was not imported: %+v", scratch)
	}

	status, background = doJSON(t, http.MethodPost, ts.URL+"/api/local/cloud/background/check", adminToken, []byte(`{}`))
	if status != http.StatusOK || !background.OK || !bytes.Contains(background.Data, []byte(`"state":"current"`)) || !bytes.Contains(background.Data, []byte(`"direction":"current"`)) || !bytes.Contains(background.Data, []byte(`"last_auto_push_at":`)) {
		t.Fatalf("safe automatic upload did not complete: status=%d body=%s", status, string(background.Data))
	}
	if importCalls != 2 {
		t.Fatalf("import calls after safe automatic upload = %d, want 2", importCalls)
	}
}

func TestLocalCloudAPIBaseReplacesLegacyOfficialHost(t *testing.T) {
	s := &Server{}
	if got := s.localCloudAPIBase(""); got != localCloudDefaultAPIBase {
		t.Fatalf("empty cloud api base = %q, want %q", got, localCloudDefaultAPIBase)
	}
	for _, legacy := range []string{"https://vola.ai", "https://www.vola.ai/", " https://vola.ai/ "} {
		if got := s.localCloudAPIBase(legacy); got != localCloudDefaultAPIBase {
			t.Fatalf("legacy cloud api base %q resolved to %q, want %q", legacy, got, localCloudDefaultAPIBase)
		}
	}
	if got := s.localCloudAPIBase("https://custom.example.com/"); got != "https://custom.example.com" {
		t.Fatalf("custom cloud api base resolved to %q", got)
	}
}

func TestLocalCloudPushReportsUsageWhenImportConfirmationTimesOut(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.json")
	t.Setenv(runtimecfg.ConfigEnv, configPath)
	t.Setenv("HOME", tempDir)

	importSeen := make(chan struct{}, 1)
	cloudUsedBytes := int64(0)
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/me":
			respondOK(w, map[string]any{
				"slug":                          "cloud-user",
				"email":                         "cloud@example.com",
				"storage_quota_bytes":           nil,
				"effective_storage_quota_bytes": int64(100 * 1024 * 1024),
				"storage_used_bytes":            cloudUsedBytes,
			})
		case "/agent/import/bundle":
			var importedBundle models.Bundle
			if err := json.NewDecoder(r.Body).Decode(&importedBundle); err != nil {
				t.Fatalf("decode imported bundle: %v", err)
			}
			cloudUsedBytes = importedBundle.Stats.TotalBytes
			importSeen <- struct{}{}
			time.Sleep(150 * time.Millisecond)
			respondOK(w, &models.BundleImportResult{})
		default:
			t.Fatalf("unexpected cloud request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer cloud.Close()

	if err := runtimecfg.SaveConfig(configPath, &runtimecfg.CLIConfig{
		Version: 3,
		Profiles: map[string]runtimecfg.SyncProfile{
			localCloudProfileName: {
				APIBase: cloud.URL,
				Token:   "cloud-access",
			},
		},
		Local: runtimecfg.LocalConfig{Connections: map[string]runtimecfg.LocalConnection{}},
	}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	originalImportTimeout := localCloudImportHTTPTimeout
	originalPollTimeout := localCloudImportUsagePollTimeout
	originalPollInterval := localCloudImportUsagePollInterval
	localCloudImportHTTPTimeout = 25 * time.Millisecond
	localCloudImportUsagePollTimeout = time.Second
	localCloudImportUsagePollInterval = 10 * time.Millisecond
	t.Cleanup(func() {
		localCloudImportHTTPTimeout = originalImportTimeout
		localCloudImportUsagePollTimeout = originalPollTimeout
		localCloudImportUsagePollInterval = originalPollInterval
	})

	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	if _, err := store.WriteEntry(ctx, user.ID, "/skills/cloud-timeout/SKILL.md", "# Cloud Timeout\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("WriteEntry skill: %v", err)
	}

	status, pushed := doJSON(t, http.MethodPost, ts.URL+"/api/local/cloud/push", adminToken, []byte(`{}`))
	if status != http.StatusOK || !pushed.OK {
		t.Fatalf("local cloud push should report cloud usage on timeout: status=%d body=%+v", status, pushed)
	}
	select {
	case <-importSeen:
	default:
		t.Fatalf("cloud import endpoint was not called")
	}
	if !bytes.Contains(pushed.Data, []byte(`"confirmed":false`)) ||
		!bytes.Contains(pushed.Data, []byte(`"warning":`)) ||
		!bytes.Contains(pushed.Data, []byte(`"storage_used_bytes":`)) {
		t.Fatalf("unexpected timeout push payload: %s", string(pushed.Data))
	}
}

func TestLocalCloudPushReturnsCurrentQuotaWhenRepeatedImportConfirmationTimesOut(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.json")
	t.Setenv(runtimecfg.ConfigEnv, configPath)
	t.Setenv("HOME", tempDir)

	cloudUsedBytes := int64(12345)
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/me":
			respondOK(w, map[string]any{
				"slug":                          "cloud-user",
				"email":                         "cloud@example.com",
				"storage_quota_bytes":           nil,
				"effective_storage_quota_bytes": int64(100 * 1024 * 1024),
				"storage_used_bytes":            cloudUsedBytes,
			})
		case "/agent/import/bundle":
			var importedBundle models.Bundle
			if err := json.NewDecoder(r.Body).Decode(&importedBundle); err != nil {
				t.Fatalf("decode imported bundle: %v", err)
			}
			time.Sleep(150 * time.Millisecond)
			respondOK(w, &models.BundleImportResult{})
		default:
			t.Fatalf("unexpected cloud request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer cloud.Close()

	if err := runtimecfg.SaveConfig(configPath, &runtimecfg.CLIConfig{
		Version: 3,
		Profiles: map[string]runtimecfg.SyncProfile{
			localCloudProfileName: {
				APIBase: cloud.URL,
				Token:   "cloud-access",
			},
		},
		Local: runtimecfg.LocalConfig{Connections: map[string]runtimecfg.LocalConnection{}},
	}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	originalImportTimeout := localCloudImportHTTPTimeout
	originalPollTimeout := localCloudImportUsagePollTimeout
	originalPollInterval := localCloudImportUsagePollInterval
	localCloudImportHTTPTimeout = 25 * time.Millisecond
	localCloudImportUsagePollTimeout = 35 * time.Millisecond
	localCloudImportUsagePollInterval = 10 * time.Millisecond
	t.Cleanup(func() {
		localCloudImportHTTPTimeout = originalImportTimeout
		localCloudImportUsagePollTimeout = originalPollTimeout
		localCloudImportUsagePollInterval = originalPollInterval
	})

	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	if _, err := store.WriteEntry(ctx, user.ID, "/skills/cloud-repeat/SKILL.md", "# Cloud Repeat\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("WriteEntry skill: %v", err)
	}

	status, pushed := doJSON(t, http.MethodPost, ts.URL+"/api/local/cloud/push", adminToken, []byte(`{}`))
	if status != http.StatusOK || !pushed.OK {
		t.Fatalf("local cloud repeated push should return latest quota on timeout: status=%d body=%+v", status, pushed)
	}
	if !bytes.Contains(pushed.Data, []byte(`"confirmed":false`)) ||
		!bytes.Contains(pushed.Data, []byte(`"storage_used_bytes":12345`)) ||
		!bytes.Contains(pushed.Data, []byte(`"warning":`)) {
		t.Fatalf("unexpected repeated timeout push payload: %s", string(pushed.Data))
	}
}

func TestBundleMergeExplicitDeletionRemovesPrivateAssets(t *testing.T) {
	ts, store, _, _, writeBundleToken := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.WriteEntry(ctx, user.ID, "/skills/private-old/SKILL.md", "# Old\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.WriteEntry(ctx, user.ID, "/projects/private-doc-library/old.md", "# Old\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatal(err)
	}
	bundle := models.Bundle{
		Version:          models.BundleVersionV1,
		Mode:             "merge",
		DeletedSkills:    []string{"private-old"},
		DeletedDocuments: []string{"/projects/private-doc-library/old.md"},
	}
	body, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	status, imported := doJSON(t, http.MethodPost, ts.URL+"/agent/import/bundle", writeBundleToken, body)
	if status != http.StatusOK || !imported.OK || !bytes.Contains(imported.Data, []byte(`"files_deleted":2`)) {
		t.Fatalf("explicit deletion import failed: status=%d body=%+v", status, imported)
	}
	for _, deletedPath := range []string{"/skills/private-old/SKILL.md", "/projects/private-doc-library/old.md"} {
		if _, err := store.Read(ctx, user.ID, deletedPath, models.TrustLevelFull); !errors.Is(err, services.ErrEntryNotFound) {
			t.Fatalf("explicit deletion did not remove %s: %v", deletedPath, err)
		}
	}

	bundle.DeletedDocuments = []string{localAssetPolicyPath}
	body, err = json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	status, rejected := doJSON(t, http.MethodPost, ts.URL+"/agent/import/bundle", writeBundleToken, body)
	if status != http.StatusBadRequest || rejected.OK {
		t.Fatalf("control document deletion should be rejected: status=%d body=%+v", status, rejected)
	}
}

func TestSQLiteSharedServerSkillsListDashboardRoute(t *testing.T) {
	ts, store, _, _, _ := newTestHTTPServer(t)
	ctx := context.Background()

	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	if _, err := store.WriteEntry(ctx, user.ID, "/skills/demo-bundle/SKILL.md", "---\nname: Demo Bundle\ndescription: Dashboard skill bundle test\n---\n# Demo Bundle\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("WriteEntry: %v", err)
	}

	jwt, err := auth.GenerateToken(user.ID, user.Slug, testJWTSecret)
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/skills", nil)
	req.Header.Set("Authorization", "Bearer "+jwt)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/skills: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("skills status = %d body=%s", resp.StatusCode, string(body))
	}

	var payload testEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode skills payload: %v", err)
	}
	if !payload.OK {
		t.Fatalf("expected ok envelope: %+v", payload)
	}
	if !bytes.Contains(payload.Data, []byte(`"/skills/demo-bundle/SKILL.md"`)) {
		t.Fatalf("expected custom skill in payload: %s", string(payload.Data))
	}
	if !bytes.Contains(payload.Data, []byte(`"source":"system"`)) {
		t.Fatalf("expected system skills in payload: %s", string(payload.Data))
	}
}

func TestSQLiteSharedServerScopeGatingAndSyncFlow(t *testing.T) {
	ts, _, adminToken, readBundleToken, writeBundleToken := newTestHTTPServer(t)

	bundle := models.Bundle{
		Version:   models.BundleVersionV1,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Source:    "test",
		Mode:      "merge",
		Skills: map[string]models.BundleSkill{
			"demo": {
				Files: map[string]string{
					"SKILL.md": "# Demo\n",
				},
			},
		},
	}
	bundleBody, err := json.Marshal(bundle)
	if err != nil {
		t.Fatalf("Marshal bundle: %v", err)
	}

	if status, body := doJSON(t, http.MethodPost, ts.URL+"/agent/import/bundle", readBundleToken, bundleBody); status != http.StatusForbidden || body.OK {
		t.Fatalf("read bundle token should not import: status=%d body=%+v", status, body)
	}
	conditionalBody, err := json.Marshal(conditionalBundleImportRequest{ExpectedRevision: "stale", Bundle: bundle})
	if err != nil {
		t.Fatal(err)
	}
	if status, body := doJSON(t, http.MethodPost, ts.URL+"/agent/import/bundle/conditional", readBundleToken, conditionalBody); status != http.StatusForbidden || body.OK {
		t.Fatalf("read bundle token should not conditionally import: status=%d body=%+v", status, body)
	}
	if status, body := doJSON(t, http.MethodGet, ts.URL+"/agent/export/bundle", writeBundleToken, nil); status != http.StatusForbidden || body.OK {
		t.Fatalf("write bundle token should not export: status=%d body=%+v", status, body)
	}
	if status, body := doJSON(t, http.MethodPost, ts.URL+"/api/tokens/sync", writeBundleToken, []byte(`{"access":"both","ttl_minutes":30}`)); status != http.StatusForbidden || body.OK {
		t.Fatalf("write bundle token should not mint sync token: status=%d body=%+v", status, body)
	}

	status, preview := doJSON(t, http.MethodPost, ts.URL+"/agent/import/preview", adminToken, bundleBody)
	if status != http.StatusOK || !preview.OK {
		t.Fatalf("preview failed: status=%d body=%+v", status, preview)
	}
	status, imported := doJSON(t, http.MethodPost, ts.URL+"/agent/import/bundle", adminToken, bundleBody)
	if status != http.StatusOK || !imported.OK {
		t.Fatalf("import failed: status=%d body=%+v", status, imported)
	}
	if !bytes.Contains(imported.Data, []byte(`"skills_written":1`)) {
		t.Fatalf("unexpected import payload: %s", string(imported.Data))
	}

	status, exported := doJSON(t, http.MethodGet, ts.URL+"/agent/export/bundle", adminToken, nil)
	if status != http.StatusOK || !exported.OK {
		t.Fatalf("export failed: status=%d body=%+v", status, exported)
	}
	if !bytes.Contains(exported.Data, []byte(`"demo"`)) {
		t.Fatalf("unexpected export payload: %s", string(exported.Data))
	}
	exportReq, err := http.NewRequest(http.MethodGet, ts.URL+"/agent/export/bundle", nil)
	if err != nil {
		t.Fatal(err)
	}
	exportReq.Header.Set("Authorization", "Bearer "+adminToken)
	exportResp, err := http.DefaultClient.Do(exportReq)
	if err != nil {
		t.Fatal(err)
	}
	revision := exportResp.Header.Get("X-Vola-Bundle-Revision")
	_ = exportResp.Body.Close()
	if revision == "" {
		t.Fatal("bundle export did not return a revision")
	}
	staleBody, _ := json.Marshal(conditionalBundleImportRequest{ExpectedRevision: "stale", Bundle: bundle})
	if status, body := doJSON(t, http.MethodPost, ts.URL+"/agent/import/bundle/conditional", adminToken, staleBody); status != http.StatusConflict || body.OK {
		t.Fatalf("stale conditional import should be rejected: status=%d body=%+v", status, body)
	}
	conditionalBody, _ = json.Marshal(conditionalBundleImportRequest{ExpectedRevision: revision, Bundle: bundle})
	if status, body := doJSON(t, http.MethodPost, ts.URL+"/agent/import/bundle/conditional", adminToken, conditionalBody); status != http.StatusOK || !body.OK {
		t.Fatalf("current conditional import failed: status=%d body=%+v", status, body)
	}

	status, syncToken := doJSON(t, http.MethodPost, ts.URL+"/api/tokens/sync", adminToken, []byte(`{"access":"both","ttl_minutes":30}`))
	if status != http.StatusCreated || !syncToken.OK {
		t.Fatalf("sync token creation failed: status=%d body=%+v", status, syncToken)
	}
	if !bytes.Contains(syncToken.Data, []byte(`"api_base":"`+ts.URL)) {
		t.Fatalf("unexpected sync token payload: %s", string(syncToken.Data))
	}
}

func TestSQLiteSharedServerWebDashboardEndpoints(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	if err := store.UpsertProfile(ctx, userID, "preferences", "Keep responses concise.", "test"); err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	if _, err := store.WriteScratchWithTitle(ctx, userID, "Scratch memory", "test", "scratch"); err != nil {
		t.Fatalf("WriteScratchWithTitle: %v", err)
	}
	if _, err := store.CreateProject(ctx, userID, "local-dashboard"); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	status, me := doJSON(t, http.MethodGet, ts.URL+"/api/auth/me", adminToken, nil)
	if status != http.StatusOK || !me.OK {
		t.Fatalf("GET /api/auth/me failed: status=%d body=%+v", status, me)
	}
	if !bytes.Contains(me.Data, []byte(`"display_name":"Local Owner"`)) {
		t.Fatalf("unexpected auth me payload: %s", string(me.Data))
	}

	status, profile := doJSON(t, http.MethodGet, ts.URL+"/api/memory/profile", adminToken, nil)
	if status != http.StatusOK || !profile.OK {
		t.Fatalf("GET /api/memory/profile failed: status=%d body=%+v", status, profile)
	}
	if !bytes.Contains(profile.Data, []byte(`"preferences":{"preferences":"Keep responses concise."}`)) {
		t.Fatalf("unexpected profile payload: %s", string(profile.Data))
	}

	status, stats := doJSON(t, http.MethodGet, ts.URL+"/api/dashboard/stats", adminToken, nil)
	if status != http.StatusOK || !stats.OK {
		t.Fatalf("GET /api/dashboard/stats failed: status=%d body=%+v", status, stats)
	}
	for _, expected := range []string{`"files":`, `"memory":1`, `"profile":1`, `"projects":1`, `"skills":`} {
		if !bytes.Contains(stats.Data, []byte(expected)) {
			t.Fatalf("expected %q in stats payload: %s", expected, string(stats.Data))
		}
	}

	status, conflicts := doJSON(t, http.MethodGet, ts.URL+"/api/memory/conflicts", adminToken, nil)
	if status != http.StatusOK || !conflicts.OK || !bytes.Contains(conflicts.Data, []byte(`"conflicts":[]`)) {
		t.Fatalf("unexpected conflicts payload: status=%d body=%+v", status, conflicts)
	}
}

func TestSQLiteSharedServerWriteResponsesIncludeLocalGitSync(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()

	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	v, err := vault.NewVault(strings.Repeat("0", 64))
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	mirrorDir := filepath.Join(t.TempDir(), "mirror")
	mirrorSvc := localgitsync.New(store, v)
	if _, err := mirrorSvc.RegisterMirrorAndSync(ctx, user.ID, mirrorDir); err != nil {
		t.Fatalf("RegisterMirrorAndSync: %v", err)
	}

	status, body := doJSON(t, http.MethodPut, ts.URL+"/api/memory/profile", adminToken, []byte(`{"preferences":{"preferences":"Keep it concise."}}`))
	if status != http.StatusOK || !body.OK {
		t.Fatalf("profile update failed: status=%d body=%+v", status, body)
	}
	for _, expected := range []string{`"enabled":true`, `"synced":true`, `"path":"` + mirrorDir + `"`, `已同步到本地 Git 目录:`} {
		if !bytes.Contains(body.LocalGitSync, []byte(expected)) {
			t.Fatalf("expected %q in local_git_sync payload: %s", expected, string(body.LocalGitSync))
		}
	}

	mirrored, err := os.ReadFile(filepath.Join(mirrorDir, "memory", "profile", "preferences.md"))
	if err != nil {
		t.Fatalf("read mirrored profile: %v", err)
	}
	if !bytes.Contains(mirrored, []byte("Keep it concise.")) {
		t.Fatalf("unexpected mirrored profile content: %s", string(mirrored))
	}
}

func TestSQLiteSharedServerGitMirrorSettingsHideStoredGitHubToken(t *testing.T) {
	gh := newFakeGitHubServer(t, map[string]fakeGitHubTokenState{
		"ghp_valid": {
			login:      "octocat",
			fullName:   "acme/demo",
			permission: "write",
		},
	})
	ts, store, adminToken, _, _ := newTestHTTPServer(
		t,
		localgitsync.WithGitHubAPIBaseURL(gh.URL),
		localgitsync.WithHTTPClient(gh.Client()),
	)

	ctx := context.Background()
	v, err := vault.NewVault(strings.Repeat("0", 64))
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	mirrorSvc := localgitsync.New(
		store,
		v,
		localgitsync.WithGitHubAPIBaseURL(gh.URL),
		localgitsync.WithHTTPClient(gh.Client()),
	)
	if _, err := mirrorSvc.RegisterMirrorAndSync(ctx, user.ID, filepath.Join(t.TempDir(), "mirror")); err != nil {
		t.Fatalf("RegisterMirrorAndSync: %v", err)
	}

	status, updated := doJSON(t, http.MethodPut, ts.URL+"/api/local/git-mirror", adminToken, []byte(`{
		"auto_commit_enabled": true,
		"auto_push_enabled": false,
		"auth_mode": "github_token",
		"remote_url": "git@github.com:acme/demo.git",
		"remote_branch": "main",
		"github_token": "ghp_valid"
	}`))
	if status != http.StatusOK || !updated.OK {
		t.Fatalf("PUT /api/local/git-mirror failed: status=%d body=%+v", status, updated)
	}
	if bytes.Contains(updated.Data, []byte("ghp_valid")) {
		t.Fatalf("settings response must not echo raw github token: %s", string(updated.Data))
	}
	for _, expected := range []string{
		`"github_token_configured":true`,
		`"github_token_login":"octocat"`,
		`"github_repo_permission":"write"`,
		`"remote_url":"https://github.com/acme/demo.git"`,
	} {
		if !bytes.Contains(updated.Data, []byte(expected)) {
			t.Fatalf("expected %q in updated settings payload: %s", expected, string(updated.Data))
		}
	}

	status, fetched := doJSON(t, http.MethodGet, ts.URL+"/api/local/git-mirror", adminToken, nil)
	if status != http.StatusOK || !fetched.OK {
		t.Fatalf("GET /api/local/git-mirror failed: status=%d body=%+v", status, fetched)
	}
	if bytes.Contains(fetched.Data, []byte("ghp_valid")) {
		t.Fatalf("GET settings must not echo raw github token: %s", string(fetched.Data))
	}

	vaultSvc := services.NewVaultServiceWithRepo(sqlitestorage.NewVaultRepo(store), v)
	tokenValue, err := vaultSvc.Read(ctx, user.ID, "auth.github.git_mirror", models.TrustLevelFull)
	if err != nil {
		t.Fatalf("Read stored github token: %v", err)
	}
	if tokenValue != "ghp_valid" {
		t.Fatalf("stored github token = %q, want ghp_valid", tokenValue)
	}
}

func TestSQLiteSharedServerGitMirrorGitHubTestEndpointReturnsPermissionFailure(t *testing.T) {
	gh := newFakeGitHubServer(t, map[string]fakeGitHubTokenState{
		"ghp_readonly": {
			login:      "octocat",
			fullName:   "acme/demo",
			permission: "read",
		},
	})
	ts, _, adminToken, _, _ := newTestHTTPServer(
		t,
		localgitsync.WithGitHubAPIBaseURL(gh.URL),
		localgitsync.WithHTTPClient(gh.Client()),
	)

	status, tested := doJSON(t, http.MethodPost, ts.URL+"/api/local/git-mirror/github/test", adminToken, []byte(`{
		"remote_url": "git@github.com:acme/demo.git",
		"github_token": "ghp_readonly"
	}`))
	if status != http.StatusOK || !tested.OK {
		t.Fatalf("POST /api/local/git-mirror/github/test failed: status=%d body=%+v", status, tested)
	}
	for _, expected := range []string{
		`"ok":false`,
		`"permission":"read"`,
		`"normalized_remote_url":"https://github.com/acme/demo.git"`,
	} {
		if !bytes.Contains(tested.Data, []byte(expected)) {
			t.Fatalf("expected %q in github test payload: %s", expected, string(tested.Data))
		}
	}
}

func TestSQLiteSharedServerLocalConfigRoundTrip(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv(runtimecfg.ConfigEnv, configPath)

	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	status, fetched := doJSON(t, http.MethodGet, ts.URL+"/api/local/config", adminToken, nil)
	if status != http.StatusOK || !fetched.OK {
		t.Fatalf("GET /api/local/config failed: status=%d body=%+v", status, fetched)
	}

	var initial struct {
		Path string `json:"path"`
		Raw  string `json:"raw"`
	}
	if err := json.Unmarshal(fetched.Data, &initial); err != nil {
		t.Fatalf("unmarshal fetched config: %v", err)
	}
	if initial.Path != configPath {
		t.Fatalf("config path = %q, want %q", initial.Path, configPath)
	}
	if !strings.Contains(initial.Raw, `"version": 3`) || !strings.Contains(initial.Raw, `"current_target": "local"`) {
		t.Fatalf("expected default config payload, got %s", initial.Raw)
	}

	body, err := json.Marshal(map[string]string{
		"raw": "{\n  \"version\": 2,\n  \"local\": {\n    \"listen_addr\": \"127.0.0.1:42690\"\n  },\n  \"extra\": {\n    \"keep\": true\n  }\n}",
	})
	if err != nil {
		t.Fatalf("Marshal body: %v", err)
	}
	status, updated := doJSON(t, http.MethodPut, ts.URL+"/api/local/config", adminToken, body)
	if status != http.StatusOK || !updated.OK {
		t.Fatalf("PUT /api/local/config failed: status=%d body=%+v", status, updated)
	}

	var saved struct {
		Path string `json:"path"`
		Raw  string `json:"raw"`
	}
	if err := json.Unmarshal(updated.Data, &saved); err != nil {
		t.Fatalf("unmarshal updated config: %v", err)
	}
	if saved.Path != configPath {
		t.Fatalf("saved path = %q, want %q", saved.Path, configPath)
	}
	if !strings.Contains(saved.Raw, "\"extra\": {\n    \"keep\": true\n  }") {
		t.Fatalf("expected unknown field to remain, got %s", saved.Raw)
	}

	persisted, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile persisted config: %v", err)
	}
	if string(persisted) != saved.Raw {
		t.Fatalf("persisted config mismatch\npersisted=%q\nsaved=%q", string(persisted), saved.Raw)
	}
}

func TestSQLiteSharedServerLocalConfigRejectsInvalidJSON(t *testing.T) {
	t.Setenv(runtimecfg.ConfigEnv, filepath.Join(t.TempDir(), "config.json"))

	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	body, err := json.Marshal(map[string]string{"raw": "{invalid"})
	if err != nil {
		t.Fatalf("Marshal body: %v", err)
	}
	status, failed := doJSON(t, http.MethodPut, ts.URL+"/api/local/config", adminToken, body)
	if status != http.StatusBadRequest {
		t.Fatalf("PUT /api/local/config invalid json status = %d, body=%+v", status, failed)
	}
	if failed.OK {
		t.Fatalf("expected invalid config update to fail: %+v", failed)
	}
}

func TestSQLiteSharedServerWorkspaceActiveUpdate(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv(runtimecfg.ConfigEnv, configPath)

	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	// Update active team to team-xyz
	body, err := json.Marshal(map[string]string{"active_team_id": "team-xyz"})
	if err != nil {
		t.Fatalf("Marshal body: %v", err)
	}
	status, res := doJSON(t, http.MethodPut, ts.URL+"/api/local/workspace/active", adminToken, body)
	if status != http.StatusOK || !res.OK {
		t.Fatalf("PUT /api/local/workspace/active failed: status=%d body=%+v", status, res)
	}

	// Read and verify persisted config.json
	_, cfg, err := runtimecfg.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	profileName := cfg.CurrentProfile
	if profileName == "" {
		profileName = "default"
	}
	if cfg.Profiles[profileName].ActiveTeamID != "team-xyz" {
		t.Errorf("expected active_team_id to be 'team-xyz', got %q", cfg.Profiles[profileName].ActiveTeamID)
	}

	// Update active team to empty (back to personal)
	body2, err := json.Marshal(map[string]string{"active_team_id": ""})
	if err != nil {
		t.Fatalf("Marshal body: %v", err)
	}
	status2, res2 := doJSON(t, http.MethodPut, ts.URL+"/api/local/workspace/active", adminToken, body2)
	if status2 != http.StatusOK || !res2.OK {
		t.Fatalf("PUT /api/local/workspace/active failed: status=%d body=%+v", status2, res2)
	}

	// Verify it was cleared
	_, cfg2, err := runtimecfg.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg2.Profiles[profileName].ActiveTeamID != "" {
		t.Errorf("expected active_team_id to be cleared, got %q", cfg2.Profiles[profileName].ActiveTeamID)
	}
}

func TestSQLiteSharedServerTreeDirectoryWithoutTrailingSlashListsChildren(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	status, wrote := doJSON(t, http.MethodPut, ts.URL+"/api/tree/notes/test.md", adminToken, []byte(`{"content":"hello","mime_type":"text/markdown"}`))
	if status != http.StatusOK || !wrote.OK {
		t.Fatalf("write note failed: status=%d body=%+v", status, wrote)
	}

	status, listed := doJSON(t, http.MethodGet, ts.URL+"/api/tree/notes", adminToken, nil)
	if status != http.StatusOK || !listed.OK {
		t.Fatalf("list notes dir failed: status=%d body=%+v", status, listed)
	}

	var node struct {
		Path     string `json:"path"`
		Children []struct {
			Path string `json:"path"`
		} `json:"children"`
	}
	if err := json.Unmarshal(listed.Data, &node); err != nil {
		t.Fatalf("unmarshal tree node: %v", err)
	}
	if node.Path != "/notes/" {
		t.Fatalf("unexpected node path: %q", node.Path)
	}
	if len(node.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(node.Children))
	}
	if node.Children[0].Path != "/notes/test.md" {
		t.Fatalf("unexpected child path: %q", node.Children[0].Path)
	}
}

func TestSQLiteSharedServerProjectsAndSkillsEndpoints(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	if _, err := store.CreateProject(ctx, userID, "demo-project"); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if err := store.AppendProjectLog(ctx, userID, "demo-project", models.ProjectLog{
		Source:    "test",
		Action:    "created",
		Summary:   "hello project",
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("AppendProjectLog: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/SKILL.md", "# Demo\n", "text/markdown", models.FileTreeWriteOptions{
		MinTrustLevel: models.TrustLevelGuest,
	}); err != nil {
		t.Fatalf("WriteEntry skill: %v", err)
	}

	status, projects := doJSON(t, http.MethodGet, ts.URL+"/api/projects", adminToken, nil)
	if status != http.StatusOK || !projects.OK {
		t.Fatalf("GET /api/projects failed: status=%d body=%+v", status, projects)
	}
	for _, expected := range []string{`"name":"demo-project"`, `"status":"active"`} {
		if !bytes.Contains(projects.Data, []byte(expected)) {
			t.Fatalf("expected %q in projects payload: %s", expected, string(projects.Data))
		}
	}

	status, project := doJSON(t, http.MethodGet, ts.URL+"/api/projects/demo-project", adminToken, nil)
	if status != http.StatusOK || !project.OK {
		t.Fatalf("GET /api/projects/demo-project failed: status=%d body=%+v", status, project)
	}
	for _, expected := range []string{`"project"`, `"logs"`, `"created_at"`, `"hello project"`} {
		if !bytes.Contains(project.Data, []byte(expected)) {
			t.Fatalf("expected %q in project payload: %s", expected, string(project.Data))
		}
	}

	status, archived := doJSON(t, http.MethodPut, ts.URL+"/api/projects/demo-project/archive", adminToken, nil)
	if status != http.StatusOK || !archived.OK || !bytes.Contains(archived.Data, []byte(`"status":"archived"`)) {
		t.Fatalf("PUT /api/projects/demo-project/archive failed: status=%d body=%+v", status, archived)
	}

	status, skills := doJSON(t, http.MethodGet, ts.URL+"/api/tree/skills/", adminToken, nil)
	if status != http.StatusOK || !skills.OK {
		t.Fatalf("GET /api/tree/skills/ failed: status=%d body=%+v", status, skills)
	}
	for _, expected := range []string{`"/skills/demo/"`, `"kind":"skill_bundle"`, `"/skills/vola/"`} {
		if !bytes.Contains(skills.Data, []byte(expected)) {
			t.Fatalf("expected %q in skills payload: %s", expected, string(skills.Data))
		}
	}

	for _, hiddenPath := range []string{"/api/roles", "/api/inbox/assistant?status=incoming"} {
		status, hidden := doJSON(t, http.MethodGet, ts.URL+hiddenPath, adminToken, nil)
		if status != http.StatusNotFound || hidden.OK {
			t.Fatalf("expected %s to be hidden: status=%d body=%+v", hiddenPath, status, hidden)
		}
	}

	status, root := doJSON(t, http.MethodGet, ts.URL+"/api/tree/", adminToken, nil)
	if status != http.StatusOK || !root.OK {
		t.Fatalf("GET /api/tree/ failed: status=%d body=%+v", status, root)
	}
	for _, expected := range []string{`"/projects/"`, `"/skills/"`} {
		if !bytes.Contains(root.Data, []byte(expected)) {
			t.Fatalf("expected %q in root tree payload: %s", expected, string(root.Data))
		}
	}
	for _, unexpected := range []string{`"/roles"`, `"/inbox"`} {
		if bytes.Contains(root.Data, []byte(unexpected)) {
			t.Fatalf("did not expect %q in root tree payload: %s", unexpected, string(root.Data))
		}
	}
}

func TestSQLiteSharedServerImportSkillsZip(t *testing.T) {
	ts, store, _, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	skillsToken, err := store.CreateToken(ctx, userID, "skills", []string{models.ScopeWriteSkills}, models.TrustLevelWork, time.Hour)
	if err != nil {
		t.Fatalf("CreateToken skills: %v", err)
	}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	writeZipEntry := func(name string, data []byte) {
		t.Helper()
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("Create zip entry %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("Write zip entry %s: %v", name, err)
		}
	}
	writeZipEntry("claude-web-skill/SKILL.md", []byte("# Claude Web Skill\n\nImported from Claude Web.\n\nUse ~/.claude/tools/helper.py and ~/.claude/plugins/release/plugin.json with ${OPENAI_API_KEY}.\n\nReview mcp.json and hooks/preflight.sh before enabling them manually.\n"))
	writeZipEntry("claude-web-skill/scripts/run.py", []byte("print('hello from zip')\n"))
	writeZipEntry("claude-web-skill/requirements.txt", []byte("requests==2.32.0\n"))
	writeZipEntry("claude-web-skill/package.json", []byte(`{"scripts":{"check":"node check.js"}}`+"\n"))
	writeZipEntry("claude-web-skill/mcp.json", []byte(`{"mcpServers":{"demo":{}}}`+"\n"))
	writeZipEntry("claude-web-skill/hooks/preflight.sh", []byte("#!/bin/sh\necho preflight\n"))
	writeZipEntry("claude-web-skill/external/claude-plugins/release/plugin.json", []byte(`{"name":"release"}`+"\n"))
	writeZipEntry("claude-web-skill/assets/logo.png", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00})
	if err := zw.Close(); err != nil {
		t.Fatalf("Close zip writer: %v", err)
	}

	status, env := doMultipartForm(t, http.MethodPost, ts.URL+"/agent/import/skills", skillsToken.Token, "file", "vola-skills.zip", zipBuf.Bytes(), map[string]string{
		"platform": "claude-web",
	})
	if status != http.StatusOK || !env.OK {
		t.Fatalf("import skills zip failed: status=%d body=%+v", status, env)
	}
	if !bytes.Contains(env.Data, []byte(`"imported":8`)) {
		t.Fatalf("unexpected import payload: %s", string(env.Data))
	}
	if !bytes.Contains(env.Data, []byte(`"skills":["claude-web-skill"]`)) {
		t.Fatalf("expected imported skill names in payload: %s", string(env.Data))
	}
	if !bytes.Contains(env.Data, []byte(`"manifest_files":1`)) {
		t.Fatalf("expected manifest count in payload: %s", string(env.Data))
	}

	entry, err := store.Read(ctx, userID, "/skills/claude-web-skill/SKILL.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read SKILL.md: %v", err)
	}
	if !strings.Contains(entry.Content, "Imported from Claude Web") {
		t.Fatalf("unexpected SKILL.md content: %q", entry.Content)
	}
	binaryEntry, err := store.Read(ctx, userID, "/skills/claude-web-skill/assets/logo.png", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read logo: %v", err)
	}
	blob, ok, err := store.ReadBlobByEntryID(ctx, binaryEntry.ID)
	if err != nil {
		t.Fatalf("ReadBlobByEntryID: %v", err)
	}
	if !ok || len(blob) == 0 {
		t.Fatalf("expected blob content for logo, ok=%t len=%d", ok, len(blob))
	}
	if binaryEntry.Metadata["capture_mode"] != "archive" || binaryEntry.Metadata["source_platform"] != "claude-web" {
		t.Fatalf("unexpected logo metadata: %+v", binaryEntry.Metadata)
	}
	manifestEntry, err := store.Read(ctx, userID, "/skills/claude-web-skill/manifest.vola.json", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read manifest.vola.json: %v", err)
	}
	if !strings.Contains(manifestEntry.Content, `"script"`) || !strings.Contains(manifestEntry.Content, `"dependency"`) || !strings.Contains(manifestEntry.Content, `"binary"`) {
		t.Fatalf("unexpected manifest content: %s", manifestEntry.Content)
	}
	if !strings.Contains(manifestEntry.Content, `"external_reference"`) || !strings.Contains(manifestEntry.Content, `"included": false`) {
		t.Fatalf("expected missing external reference warning: %s", manifestEntry.Content)
	}
	if !strings.Contains(manifestEntry.Content, `"external/claude-plugins/release/plugin.json"`) || !strings.Contains(manifestEntry.Content, `"OPENAI_API_KEY"`) {
		t.Fatalf("expected plugin reference and env vars in manifest: %s", manifestEntry.Content)
	}

	status, env = doMultipartForm(t, http.MethodPost, ts.URL+"/agent/import/skills/external", skillsToken.Token, "file", "helper.py", []byte("print('external helper')\n"), map[string]string{
		"platform":   "claude-code",
		"skill_name": "claude-web-skill",
		"source_ref": "~/.claude/tools/helper.py",
	})
	if status != http.StatusOK || !env.OK {
		t.Fatalf("external skill asset upload failed: status=%d body=%+v", status, env)
	}
	if !bytes.Contains(env.Data, []byte(`"path":"external/claude-tools/helper.py"`)) {
		t.Fatalf("expected external asset path in payload: %s", string(env.Data))
	}
	externalEntry, err := store.Read(ctx, userID, "/skills/claude-web-skill/external/claude-tools/helper.py", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read external helper: %v", err)
	}
	if !strings.Contains(externalEntry.Content, "external helper") {
		t.Fatalf("unexpected external helper content: %q", externalEntry.Content)
	}
	manifestEntry, err = store.Read(ctx, userID, "/skills/claude-web-skill/manifest.vola.json", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read refreshed manifest.vola.json: %v", err)
	}
	if !strings.Contains(manifestEntry.Content, `"external/claude-tools/helper.py"`) || !strings.Contains(manifestEntry.Content, `"included": true`) {
		t.Fatalf("expected included external reference in refreshed manifest: %s", manifestEntry.Content)
	}
}

func TestSQLiteSharedServerTeamSkillUploadAndCopyToPersonal(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	skillsToken, err := store.CreateToken(ctx, user.ID, "skills-team-copy", []string{models.ScopeWriteSkills}, models.TrustLevelWork, time.Hour)
	if err != nil {
		t.Fatalf("CreateToken skills: %v", err)
	}

	status, teamResp := doJSON(t, http.MethodPost, ts.URL+"/api/teams", adminToken, []byte(`{
		"slug": "skills-team",
		"name": "Skills Team"
	}`))
	if status != http.StatusCreated || !teamResp.OK {
		t.Fatalf("create team failed: status=%d body=%+v", status, teamResp)
	}
	var teamPayload struct {
		Team models.Team `json:"team"`
	}
	if err := json.Unmarshal(teamResp.Data, &teamPayload); err != nil {
		t.Fatalf("decode team: %v", err)
	}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	w, err := zw.Create("shared-skill/SKILL.md")
	if err != nil {
		t.Fatalf("Create zip entry: %v", err)
	}
	if _, err := w.Write([]byte("# Shared Skill\n\nTeam owned.\n")); err != nil {
		t.Fatalf("Write zip entry: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("Close zip writer: %v", err)
	}

	status, upload := doMultipartForm(t, http.MethodPost, ts.URL+"/agent/import/skills?team_id="+teamPayload.Team.ID.String(), skillsToken.Token, "file", "team-skills.zip", zipBuf.Bytes(), map[string]string{
		"platform": "claude-web",
	})
	if status != http.StatusOK || !upload.OK {
		t.Fatalf("team skill upload failed: status=%d body=%+v", status, upload)
	}

	teamSkills := fetchTeamSkillsForTest(t, ts.URL, teamPayload.Team.ID.String(), adminToken)
	if !hasSkillSummaryPath(teamSkills, "/skills/shared-skill") {
		t.Fatalf("expected uploaded team skill in team skill list: %+v", teamSkills)
	}
	for _, skill := range teamSkills {
		if skill.Source == "system" || skill.ReadOnly {
			t.Fatalf("team skill list should not include system skills: %+v", skill)
		}
	}

	teamEntry, err := store.Read(ctx, teamPayload.Team.HubUserID, "/skills/shared-skill/SKILL.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read team skill: %v", err)
	}
	if !strings.Contains(teamEntry.Content, "Team owned") {
		t.Fatalf("unexpected team skill content: %q", teamEntry.Content)
	}
	if _, err := store.Read(ctx, user.ID, "/skills/shared-skill/SKILL.md", models.TrustLevelWork); !errors.Is(err, services.ErrEntryNotFound) {
		t.Fatalf("personal skill should not exist before copy, err=%v", err)
	}

	status, copied := doJSON(t, http.MethodPost, ts.URL+"/api/skills/copy-to-personal", skillsToken.Token, []byte(`{
		"team_id": "`+teamPayload.Team.ID.String()+`",
		"source_path": "/skills/shared-skill"
	}`))
	if status != http.StatusOK || !copied.OK {
		t.Fatalf("copy team skill to personal failed: status=%d body=%+v", status, copied)
	}
	personalEntry, err := store.Read(ctx, user.ID, "/skills/shared-skill/SKILL.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read copied personal skill: %v", err)
	}
	if !strings.Contains(personalEntry.Content, "Team owned") {
		t.Fatalf("unexpected copied skill content: %q", personalEntry.Content)
	}
	if personalEntry.Metadata["source"] != "team-copy" || personalEntry.Metadata["source_team_slug"] != "skills-team" {
		t.Fatalf("unexpected copied metadata: %+v", personalEntry.Metadata)
	}

	subscriptionEntry, err := store.Read(ctx, user.ID, teamSkillSubscriptionsPath, models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read team skill subscription record: %v", err)
	}
	var subscriptionDoc teamSkillSubscriptionsDocument
	if err := json.Unmarshal([]byte(subscriptionEntry.Content), &subscriptionDoc); err != nil {
		t.Fatalf("decode subscription record: %v", err)
	}
	if len(subscriptionDoc.Subscriptions) != 1 {
		t.Fatalf("subscription count = %d, want 1: %s", len(subscriptionDoc.Subscriptions), subscriptionEntry.Content)
	}
	if subscriptionDoc.Subscriptions[0].SourcePath != "/skills/shared-skill" ||
		subscriptionDoc.Subscriptions[0].TargetPath != "/skills/shared-skill" ||
		subscriptionDoc.Subscriptions[0].SourceFingerprint == "" {
		t.Fatalf("unexpected subscription record: %+v", subscriptionDoc.Subscriptions[0])
	}

	status, conflict := doJSON(t, http.MethodPost, ts.URL+"/api/skills/copy-to-personal", skillsToken.Token, []byte(`{
		"team_id": "`+teamPayload.Team.ID.String()+`",
		"source_path": "/skills/shared-skill"
	}`))
	if status != http.StatusConflict || conflict.OK {
		t.Fatalf("copy without overwrite should conflict: status=%d body=%+v", status, conflict)
	}

	if _, err := store.WriteEntry(ctx, teamPayload.Team.HubUserID, "/skills/shared-skill/SKILL.md", "# Shared Skill\n\nTeam owned v2.\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Update team skill: %v", err)
	}
	status, beforeUpdateStatus := doJSON(t, http.MethodGet, ts.URL+"/api/skills/team-subscriptions?team_id="+teamPayload.Team.ID.String(), skillsToken.Token, nil)
	if status != http.StatusOK || !beforeUpdateStatus.OK {
		t.Fatalf("list team skill subscriptions before update failed: status=%d body=%+v", status, beforeUpdateStatus)
	}
	var beforeUpdate teamSkillSubscriptionsResponse
	if err := json.Unmarshal(beforeUpdateStatus.Data, &beforeUpdate); err != nil {
		t.Fatalf("decode subscriptions before update: %v", err)
	}
	if len(beforeUpdate.Subscriptions) != 1 || !beforeUpdate.Subscriptions[0].UpdateAvailable {
		t.Fatalf("expected update_available before overwrite: %+v", beforeUpdate.Subscriptions)
	}
	status, teamReportEnv := doJSON(t, http.MethodGet, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/skill-subscription-report", adminToken, nil)
	if status != http.StatusOK || !teamReportEnv.OK {
		t.Fatalf("team subscription report before update failed: status=%d body=%+v", status, teamReportEnv)
	}
	var teamReport teamSkillSubscriptionReportResponse
	if err := json.Unmarshal(teamReportEnv.Data, &teamReport); err != nil {
		t.Fatalf("decode team subscription report: %v", err)
	}
	if !reportHasMemberStatus(teamReport, "/skills/shared-skill", "local", "update_available") {
		t.Fatalf("expected owner update_available in team subscription report: %+v", teamReport.Skills)
	}
	if len(teamReport.Skills) != 1 || teamReport.Skills[0].SkillPath != "/skills/shared-skill" {
		t.Fatalf("team subscription report should include only team-owned skills: %+v", teamReport.Skills)
	}

	legacyDoc := subscriptionDoc
	legacyDoc.Subscriptions[0].TeamID = uuid.NewString()
	legacyDoc.Subscriptions[0].TeamSlug = teamPayload.Team.Slug
	legacyDoc.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if _, err := store.WriteEntry(ctx, user.ID, teamSkillSubscriptionsPath, mustJSONForTest(t, legacyDoc), "application/json", models.FileTreeWriteOptions{
		Kind:          "team_skill_subscriptions",
		MinTrustLevel: models.TrustLevelWork,
	}); err != nil {
		t.Fatalf("write legacy subscription doc: %v", err)
	}
	status, legacyCheckEnv := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/skill-subscriptions/check", adminToken, nil)
	if status != http.StatusOK || !legacyCheckEnv.OK {
		t.Fatalf("legacy subscription check failed: status=%d body=%+v", status, legacyCheckEnv)
	}
	var legacyCheck teamSkillUpdateNotificationsResponse
	if err := json.Unmarshal(legacyCheckEnv.Data, &legacyCheck); err != nil {
		t.Fatalf("decode legacy subscription check: %v", err)
	}
	if len(legacyCheck.Notifications) == 0 || legacyCheck.Notifications[0].Status != "update_available" || legacyCheck.Notifications[0].UserSlug != "local" {
		t.Fatalf("expected update notification for owner legacy subscription: %+v", legacyCheck.Notifications)
	}

	status, overwritten := doJSON(t, http.MethodPost, ts.URL+"/api/skills/copy-to-personal", skillsToken.Token, []byte(`{
		"team_id": "`+teamPayload.Team.ID.String()+`",
		"source_path": "/skills/shared-skill",
		"overwrite": true
	}`))
	if status != http.StatusOK || !overwritten.OK {
		t.Fatalf("copy with overwrite failed: status=%d body=%+v", status, overwritten)
	}
	personalEntry, err = store.Read(ctx, user.ID, "/skills/shared-skill/SKILL.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read overwritten personal skill: %v", err)
	}
	if !strings.Contains(personalEntry.Content, "Team owned v2") {
		t.Fatalf("expected overwritten personal skill content, got: %q", personalEntry.Content)
	}

	status, afterUpdateStatus := doJSON(t, http.MethodGet, ts.URL+"/api/skills/team-subscriptions?team_id="+teamPayload.Team.ID.String(), skillsToken.Token, nil)
	if status != http.StatusOK || !afterUpdateStatus.OK {
		t.Fatalf("list team skill subscriptions after update failed: status=%d body=%+v", status, afterUpdateStatus)
	}
	var afterUpdate teamSkillSubscriptionsResponse
	if err := json.Unmarshal(afterUpdateStatus.Data, &afterUpdate); err != nil {
		t.Fatalf("decode subscriptions after update: %v", err)
	}
	if len(afterUpdate.Subscriptions) != 1 || afterUpdate.Subscriptions[0].UpdateAvailable {
		t.Fatalf("expected no update_available after overwrite: %+v", afterUpdate.Subscriptions)
	}
}

func TestSQLiteSharedServerTeamSkillPublicationVisibility(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	status, createdUser := doJSON(t, http.MethodPost, ts.URL+"/api/admin/users", adminToken, []byte(`{
		"email": "team-member@example.com",
		"password": "password-123",
		"display_name": "Team Member",
		"slug": "team-member"
	}`))
	if status != http.StatusCreated || !createdUser.OK {
		t.Fatalf("create team member failed: status=%d body=%+v", status, createdUser)
	}

	status, login := doAuthJSON(t, http.MethodPost, ts.URL+"/api/auth/login", []byte(`{
		"email": "team-member@example.com",
		"password": "password-123"
	}`))
	if status != http.StatusOK {
		t.Fatalf("login team member failed: status=%d body=%+v", status, login)
	}
	memberToken := login.AccessToken

	status, teamResp := doJSON(t, http.MethodPost, ts.URL+"/api/teams", adminToken, []byte(`{
		"slug": "publication-team",
		"name": "Publication Team"
	}`))
	if status != http.StatusCreated || !teamResp.OK {
		t.Fatalf("create team failed: status=%d body=%+v", status, teamResp)
	}
	var teamPayload struct {
		Team models.Team `json:"team"`
	}
	if err := json.Unmarshal(teamResp.Data, &teamPayload); err != nil {
		t.Fatalf("decode team: %v", err)
	}

	status, memberResp := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/members", adminToken, []byte(`{
		"user_slug": "team-member",
		"role": "member"
	}`))
	if status != http.StatusCreated || !memberResp.OK {
		t.Fatalf("add team member failed: status=%d body=%+v", status, memberResp)
	}

	for _, path := range []string{"/skills/published/SKILL.md", "/skills/draft/SKILL.md"} {
		status, written := doJSON(t, http.MethodPut, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/tree"+path, adminToken, []byte(`{
			"content": "# Team Skill\n\nShared.",
			"mime_type": "text/markdown",
			"min_trust_level": 2
		}`))
		if status != http.StatusOK || !written.OK {
			t.Fatalf("write team skill %s failed: status=%d body=%+v", path, status, written)
		}
	}

	status, draftSaved := doJSON(t, http.MethodPut, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/skill-publications", adminToken, []byte(`{
		"skill_path": "/skills/draft",
		"status": "draft",
		"visibility": "private"
	}`))
	if status != http.StatusOK || !draftSaved.OK {
		t.Fatalf("save draft publication failed: status=%d body=%+v", status, draftSaved)
	}

	adminSkills := fetchTeamSkillsForTest(t, ts.URL, teamPayload.Team.ID.String(), adminToken)
	if !hasSkillSummaryPath(adminSkills, "/skills/published") || !hasSkillSummaryPath(adminSkills, "/skills/draft") {
		t.Fatalf("admin should see published and draft skills: %+v", adminSkills)
	}
	memberSkills := fetchTeamSkillsForTest(t, ts.URL, teamPayload.Team.ID.String(), memberToken)
	if !hasSkillSummaryPath(memberSkills, "/skills/published") || hasSkillSummaryPath(memberSkills, "/skills/draft") {
		t.Fatalf("member should see only published skill before approval: %+v", memberSkills)
	}

	status, memberReadDraft := doJSON(t, http.MethodGet, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/tree/skills/draft/SKILL.md", memberToken, nil)
	if status != http.StatusNotFound || memberReadDraft.OK {
		t.Fatalf("member should not read draft skill: status=%d body=%+v", status, memberReadDraft)
	}
	status, memberCopyDraft := doJSON(t, http.MethodPost, ts.URL+"/api/skills/copy-to-personal", memberToken, []byte(`{
		"team_id": "`+teamPayload.Team.ID.String()+`",
		"source_path": "/skills/draft"
	}`))
	if status != http.StatusNotFound || memberCopyDraft.OK {
		t.Fatalf("member should not copy hidden draft skill: status=%d body=%+v", status, memberCopyDraft)
	}
	status, memberConvertDraft := doJSON(t, http.MethodPost, ts.URL+"/api/skills/convert/preview", memberToken, []byte(`{
		"team_id": "`+teamPayload.Team.ID.String()+`",
		"source_path": "/skills/draft",
		"source_platform": "claude-code",
		"target_platform": "codex"
	}`))
	if status != http.StatusBadRequest || memberConvertDraft.OK || !strings.Contains(memberConvertDraft.Message, "not found") {
		t.Fatalf("member should not convert hidden draft skill: status=%d body=%+v", status, memberConvertDraft)
	}

	status, memberPublish := doJSON(t, http.MethodPut, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/skill-publications", memberToken, []byte(`{
		"skill_path": "/skills/draft",
		"status": "published",
		"visibility": "team"
	}`))
	if status != http.StatusForbidden || memberPublish.OK {
		t.Fatalf("member should not publish team skill: status=%d body=%+v", status, memberPublish)
	}

	status, requested := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/skill-review-requests", memberToken, []byte(`{
		"skill_path": "/skills/draft",
		"note": "Ready for admin review."
	}`))
	if status != http.StatusOK || !requested.OK {
		t.Fatalf("member request review failed: status=%d body=%+v", status, requested)
	}
	var requestedHistory teamSkillReviewHistoryResponse
	if err := json.Unmarshal(requested.Data, &requestedHistory); err != nil {
		t.Fatalf("decode requested review history: %v", err)
	}
	if !reviewHistoryHasAction(requestedHistory.Events, "request_review", models.TeamRoleMember) {
		t.Fatalf("unexpected review request history: %+v", requestedHistory.Events)
	}

	status, approved := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/skill-review-requests/resolve", adminToken, []byte(`{
		"skill_path": "/skills/draft",
		"decision": "approved",
		"note": "Approved for team use."
	}`))
	if status != http.StatusOK || !approved.OK {
		t.Fatalf("admin approve skill review failed: status=%d body=%+v", status, approved)
	}
	var approvedHistory teamSkillReviewHistoryResponse
	if err := json.Unmarshal(approved.Data, &approvedHistory); err != nil {
		t.Fatalf("decode approved review history: %v", err)
	}
	if !reviewHistoryHasAction(approvedHistory.Events, "approved", models.TeamRoleOwner) {
		t.Fatalf("unexpected approved review history: %+v", approvedHistory.Events)
	}
	memberSkills = fetchTeamSkillsForTest(t, ts.URL, teamPayload.Team.ID.String(), memberToken)
	if !hasSkillSummaryPath(memberSkills, "/skills/draft") {
		t.Fatalf("member should see draft skill after publish: %+v", memberSkills)
	}
	status, memberCopy := doJSON(t, http.MethodPost, ts.URL+"/api/skills/copy-to-personal", memberToken, []byte(`{
		"team_id": "`+teamPayload.Team.ID.String()+`",
		"source_path": "/skills/draft"
	}`))
	if status != http.StatusOK || !memberCopy.OK {
		t.Fatalf("member copy approved skill failed: status=%d body=%+v", status, memberCopy)
	}
	status, updatedSkill := doJSON(t, http.MethodPut, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/tree/skills/draft/SKILL.md", adminToken, []byte(`{
		"content": "# Team Skill\n\nShared v2.",
		"mime_type": "text/markdown",
		"min_trust_level": 2
	}`))
	if status != http.StatusOK || !updatedSkill.OK {
		t.Fatalf("update team skill failed: status=%d body=%+v", status, updatedSkill)
	}
	status, reportEnv := doJSON(t, http.MethodGet, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/skill-subscription-report", adminToken, nil)
	if status != http.StatusOK || !reportEnv.OK {
		t.Fatalf("subscription report failed: status=%d body=%+v", status, reportEnv)
	}
	var report teamSkillSubscriptionReportResponse
	if err := json.Unmarshal(reportEnv.Data, &report); err != nil {
		t.Fatalf("decode subscription report: %v", err)
	}
	if !reportHasMemberStatus(report, "/skills/draft", "team-member", "update_available") {
		t.Fatalf("expected update_available in subscription report: %+v", report.Skills)
	}
	status, checkedEnv := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/skill-subscriptions/check", adminToken, nil)
	if status != http.StatusOK || !checkedEnv.OK {
		t.Fatalf("subscription check failed: status=%d body=%+v", status, checkedEnv)
	}
	var checked teamSkillUpdateNotificationsResponse
	if err := json.Unmarshal(checkedEnv.Data, &checked); err != nil {
		t.Fatalf("decode update notifications: %v", err)
	}
	if len(checked.Notifications) == 0 || checked.Notifications[0].Status != "update_available" || checked.Notifications[0].UserSlug != "team-member" {
		t.Fatalf("expected update notification for team member: %+v", checked.Notifications)
	}

	status, archived := doJSON(t, http.MethodPut, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/skill-publications", adminToken, []byte(`{
		"skill_path": "/skills/draft",
		"status": "archived",
		"visibility": "team"
	}`))
	if status != http.StatusOK || !archived.OK {
		t.Fatalf("admin archive skill failed: status=%d body=%+v", status, archived)
	}
	status, memberReadArchived := doJSON(t, http.MethodGet, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/tree/skills/draft/SKILL.md", memberToken, nil)
	if status != http.StatusNotFound || memberReadArchived.OK {
		t.Fatalf("member should not read archived skill: status=%d body=%+v", status, memberReadArchived)
	}
	status, adminReadArchived := doJSON(t, http.MethodGet, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/tree/skills/draft/SKILL.md", adminToken, nil)
	if status != http.StatusOK || !adminReadArchived.OK {
		t.Fatalf("admin should still read archived skill: status=%d body=%+v", status, adminReadArchived)
	}
}

func TestSQLiteSharedServerTeamAgentPublicationAndInstall(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()

	status, createdUser := doJSON(t, http.MethodPost, ts.URL+"/api/admin/users", adminToken, []byte(`{
		"email": "agent-member@example.com",
		"password": "password-123",
		"display_name": "Agent Member",
		"slug": "agent-member"
	}`))
	if status != http.StatusCreated || !createdUser.OK {
		t.Fatalf("create agent member failed: status=%d body=%+v", status, createdUser)
	}
	var createdUserPayload struct {
		User models.AdminUserAccount `json:"user"`
	}
	if err := json.Unmarshal(createdUser.Data, &createdUserPayload); err != nil {
		t.Fatalf("decode created user: %v", err)
	}

	status, login := doAuthJSON(t, http.MethodPost, ts.URL+"/api/auth/login", []byte(`{
		"email": "agent-member@example.com",
		"password": "password-123"
	}`))
	if status != http.StatusOK {
		t.Fatalf("login agent member failed: status=%d body=%+v", status, login)
	}
	memberToken := login.AccessToken

	status, teamResp := doJSON(t, http.MethodPost, ts.URL+"/api/teams", adminToken, []byte(`{
		"slug": "agent-team",
		"name": "Agent Team"
	}`))
	if status != http.StatusCreated || !teamResp.OK {
		t.Fatalf("create team failed: status=%d body=%+v", status, teamResp)
	}
	var teamPayload struct {
		Team models.Team `json:"team"`
	}
	if err := json.Unmarshal(teamResp.Data, &teamPayload); err != nil {
		t.Fatalf("decode team: %v", err)
	}
	status, memberResp := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/members", adminToken, []byte(`{
		"user_slug": "agent-member",
		"role": "member"
	}`))
	if status != http.StatusCreated || !memberResp.OK {
		t.Fatalf("add agent member failed: status=%d body=%+v", status, memberResp)
	}

	status, saved := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/agents", adminToken, []byte(`{
		"slug": "research-assistant",
		"name": "Research Assistant",
		"description": "Preconfigured research agent for the team.",
		"instructions": "Use approved team skills and cite sources.",
		"status": "draft",
		"visibility": "private",
		"default_skill_paths": ["/skills/research"],
		"target_agents": ["codex", "claude-code"],
		"model": "team-default",
		"permissions": ["read-memory", "read-projects"],
		"approval_required": ["delete-files"],
		"maintainer": "Research Ops"
	}`))
	if status != http.StatusOK || !saved.OK {
		t.Fatalf("save draft team agent failed: status=%d body=%+v", status, saved)
	}
	var savedAgents teamAgentsResponse
	if err := json.Unmarshal(saved.Data, &savedAgents); err != nil {
		t.Fatalf("decode saved agents: %v", err)
	}
	if len(savedAgents.Agents) != 1 || savedAgents.Agents[0].Status != "draft" {
		t.Fatalf("unexpected saved draft agents: %+v", savedAgents.Agents)
	}

	status, memberDraftList := doJSON(t, http.MethodGet, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/agents", memberToken, nil)
	if status != http.StatusOK || !memberDraftList.OK {
		t.Fatalf("member list draft team agents failed: status=%d body=%+v", status, memberDraftList)
	}
	var memberDraftAgents teamAgentsResponse
	if err := json.Unmarshal(memberDraftList.Data, &memberDraftAgents); err != nil {
		t.Fatalf("decode member draft agents: %v", err)
	}
	if len(memberDraftAgents.Agents) != 0 {
		t.Fatalf("member should not see draft private agents: %+v", memberDraftAgents.Agents)
	}

	status, memberPublish := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/agents", memberToken, []byte(`{
		"slug": "research-assistant",
		"name": "Research Assistant",
		"status": "published",
		"visibility": "team"
	}`))
	if status != http.StatusForbidden || memberPublish.OK {
		t.Fatalf("member should not publish team agent: status=%d body=%+v", status, memberPublish)
	}

	status, published := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/agents", adminToken, []byte(`{
		"slug": "research-assistant",
		"name": "Research Assistant",
		"description": "Preconfigured research agent for the team.",
		"instructions": "Use approved team skills and cite sources.",
		"status": "published",
		"visibility": "team",
		"default_skill_paths": ["/skills/research"],
		"target_agents": ["codex", "claude-code"],
		"model": "team-default",
		"permissions": ["read-memory", "read-projects"],
		"approval_required": ["delete-files"],
		"maintainer": "Research Ops"
	}`))
	if status != http.StatusOK || !published.OK {
		t.Fatalf("admin publish team agent failed: status=%d body=%+v", status, published)
	}

	status, memberList := doJSON(t, http.MethodGet, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/agents", memberToken, nil)
	if status != http.StatusOK || !memberList.OK {
		t.Fatalf("member list published team agents failed: status=%d body=%+v", status, memberList)
	}
	var memberAgents teamAgentsResponse
	if err := json.Unmarshal(memberList.Data, &memberAgents); err != nil {
		t.Fatalf("decode member agents: %v", err)
	}
	if len(memberAgents.Agents) != 1 || memberAgents.Agents[0].Slug != "research-assistant" {
		t.Fatalf("member should see published team agent: %+v", memberAgents.Agents)
	}

	status, installed := doJSON(t, http.MethodPost, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/agents/research-assistant/install", memberToken, nil)
	if status != http.StatusOK || !installed.OK {
		t.Fatalf("install team agent failed: status=%d body=%+v", status, installed)
	}
	agentEntry, err := store.Read(ctx, createdUserPayload.User.ID, "/agents/research-assistant/agent.vola.json", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("read installed personal agent asset: %v", err)
	}
	var installedAgent teamAgentAsset
	if err := json.Unmarshal([]byte(agentEntry.Content), &installedAgent); err != nil {
		t.Fatalf("decode installed agent asset: %v", err)
	}
	if installedAgent.InstalledFromTeamID != teamPayload.Team.ID.String() ||
		installedAgent.SourceTeamSlug != "agent-team" ||
		installedAgent.Status != "published" ||
		!stringSliceContains(installedAgent.TargetAgents, "codex") {
		t.Fatalf("unexpected installed agent asset: %+v", installedAgent)
	}
	readmeEntry, err := store.Read(ctx, createdUserPayload.User.ID, "/agents/research-assistant/README.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("read installed personal agent README: %v", err)
	}
	if !strings.Contains(readmeEntry.Content, "Default Skills") || !strings.Contains(readmeEntry.Content, "/skills/research") {
		t.Fatalf("unexpected installed agent README: %s", readmeEntry.Content)
	}
}

func fetchTeamSkillsForTest(t *testing.T, baseURL string, teamID string, token string) []models.SkillSummary {
	t.Helper()
	status, env := doJSON(t, http.MethodGet, baseURL+"/api/teams/"+teamID+"/skills", token, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("fetch team skills failed: status=%d body=%+v", status, env)
	}
	var payload struct {
		Skills []models.SkillSummary `json:"skills"`
	}
	if err := json.Unmarshal(env.Data, &payload); err != nil {
		t.Fatalf("decode team skills: %v", err)
	}
	return payload.Skills
}

func hasSkillSummaryPath(skills []models.SkillSummary, skillPath string) bool {
	for _, skill := range skills {
		if normalizeAssignedSkillPath(firstNonEmpty(skill.BundlePath, skill.Path)) == skillPath {
			return true
		}
	}
	return false
}

func mustJSONForTest(t *testing.T, value any) string {
	t.Helper()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return string(append(data, '\n'))
}

func reportHasMemberStatus(report teamSkillSubscriptionReportResponse, skillPath, userSlug, status string) bool {
	for _, skill := range report.Skills {
		if skill.SkillPath != skillPath {
			continue
		}
		for _, member := range skill.Members {
			if member.UserSlug == userSlug && member.Status == status {
				return true
			}
		}
	}
	return false
}

func reviewHistoryHasAction(events []teamSkillReviewEvent, action, actorRole string) bool {
	for _, event := range events {
		if event.Action == action && event.ActorRole == actorRole {
			return true
		}
	}
	return false
}

func stringSliceContains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func TestSQLiteSharedServerSkillAssignments(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/SKILL.md", "# Demo\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write demo skill: %v", err)
	}

	status, env := doJSON(t, http.MethodGet, ts.URL+"/api/skills/assignments", adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("get skill assignments failed: status=%d body=%+v", status, env)
	}
	if !bytes.Contains(env.Data, []byte(`"id":"claude-code"`)) || !bytes.Contains(env.Data, []byte(`"storage_path":"`+skillAssignmentsPath+`"`)) {
		t.Fatalf("unexpected assignments payload: %s", string(env.Data))
	}
	var assignmentPayload skillAssignmentsResponse
	if err := json.Unmarshal(env.Data, &assignmentPayload); err != nil {
		t.Fatalf("decode assignments payload: %v", err)
	}
	agentsByID := map[string]skillAgentTarget{}
	for _, agent := range assignmentPayload.Agents {
		agentsByID[agent.ID] = agent
	}
	for _, agentID := range []string{"cursor", "gemini-cli"} {
		agent := agentsByID[agentID]
		if agent.ID == "" || agent.SupportsApply || agent.SupportStatus != "export_only" || !agent.ExportSupported {
			t.Fatalf("expected %s to be export-only, got %+v", agentID, agent)
		}
	}

	body := []byte(`{"assignments":[{"agent_id":"claude-code","skill_paths":["/skills/demo"]},{"agent_id":"codex","skill_paths":["skills/demo/SKILL.md"]},{"agent_id":"cursor","skill_paths":["/skills/demo"]},{"agent_id":"gemini-cli","skill_paths":["/skills/demo"]},{"agent_id":"unknown","skill_paths":["/skills/demo"]}]}`)
	status, env = doJSON(t, http.MethodPut, ts.URL+"/api/skills/assignments", adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("save skill assignments failed: status=%d body=%+v", status, env)
	}
	for _, expected := range []string{`"agent_id":"claude-code"`, `"agent_id":"codex"`, `"agent_id":"cursor"`, `"agent_id":"gemini-cli"`, `"/skills/demo"`} {
		if !bytes.Contains(env.Data, []byte(expected)) {
			t.Fatalf("expected %q in save payload: %s", expected, string(env.Data))
		}
	}
	if bytes.Contains(env.Data, []byte(`"unknown"`)) {
		t.Fatalf("unknown agent should not be saved: %s", string(env.Data))
	}

	entry, err := store.Read(ctx, userID, skillAssignmentsPath, models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read skill assignments file: %v", err)
	}
	if !strings.Contains(entry.Content, skillAssignmentsVersion) || !strings.Contains(entry.Content, `"/skills/demo"`) {
		t.Fatalf("unexpected assignments file content: %s", entry.Content)
	}
}

func TestSQLiteSharedServerSkillsLearningSummary(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/ready/SKILL.md", "---\ndescription: Ready skill\nwhen_to_use: Use for releases\n---\n# Ready\n", "text/markdown", models.FileTreeWriteOptions{
		Metadata: map[string]interface{}{
			"description": "Ready skill",
			"when_to_use": "Use for releases",
		},
	}); err != nil {
		t.Fatalf("Write ready skill: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/ready/manifest.vola.json", `{
		"version":"vola.skill-manifest/v1",
		"summary":{"scripts":1,"dependency_files":1,"external_references":0}
	}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write ready manifest: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/draft/SKILL.md", "# Draft\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write draft skill: %v", err)
	}

	assignBody := []byte(`{"assignments":[{"agent_id":"claude-code","skill_paths":["/skills/ready"]}]}`)
	status, env := doJSON(t, http.MethodPut, ts.URL+"/api/skills/assignments", adminToken, assignBody)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("save skill assignments failed: status=%d body=%+v", status, env)
	}

	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/skills/learning-summary", adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("learning summary failed: status=%d body=%+v", status, env)
	}
	for _, expected := range []string{
		`"version":"vola.skill-learning-summary/v1"`,
		`"skills":2`,
		`"needs_summary":1`,
		`"needs_validation":1`,
		`"rich_assets":1`,
		`"assigned":1`,
		`"name":"ready"`,
		`"name":"draft"`,
		`"status":"needs_summary"`,
		`"assigned_agents":["Claude Code"]`,
	} {
		if !bytes.Contains(env.Data, []byte(expected)) {
			t.Fatalf("expected %q in learning summary: %s", expected, string(env.Data))
		}
	}

	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/skills/learning-runs", adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("learning run create failed: status=%d body=%+v", status, env)
	}
	for _, expected := range []string{
		`"status":"completed"`,
		`"/memory/learning/runs/`,
		`"report_path"`,
		`"skill_map_path"`,
	} {
		if !bytes.Contains(env.Data, []byte(expected)) {
			t.Fatalf("expected %q in learning run response: %s", expected, string(env.Data))
		}
	}

	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/growth-proposals?status=pending_review", adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("growth proposals list failed: status=%d body=%+v", status, env)
	}
	var proposalsResp struct {
		Proposals []services.GrowthProposal `json:"proposals"`
	}
	if err := json.Unmarshal(env.Data, &proposalsResp); err != nil {
		t.Fatalf("decode proposals: %v", err)
	}
	if len(proposalsResp.Proposals) == 0 {
		t.Fatalf("expected pending growth proposal: %s", string(env.Data))
	}
	proposalID := ""
	for _, proposal := range proposalsResp.Proposals {
		if proposal.Risk == "low" && proposal.Type == "improve_skill" {
			proposalID = proposal.ID
			break
		}
	}
	if proposalID == "" {
		t.Fatalf("expected low-risk improve_skill proposal: %+v", proposalsResp.Proposals)
	}

	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/growth-proposals/"+url.PathEscape(proposalID)+"/accept", adminToken, nil)
	if status != http.StatusOK || !env.OK || !bytes.Contains(env.Data, []byte(`"status":"accepted"`)) {
		t.Fatalf("growth proposal accept failed: status=%d body=%+v", status, env)
	}
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/growth-proposals/"+url.PathEscape(proposalID)+"/apply", adminToken, nil)
	if status != http.StatusOK || !env.OK || !bytes.Contains(env.Data, []byte(`"status":"applied"`)) {
		t.Fatalf("growth proposal apply failed: status=%d body=%+v", status, env)
	}
	readyEntry, err := store.Read(ctx, userID, "/skills/ready/SKILL.md", models.TrustLevelFull)
	if err != nil {
		t.Fatalf("Read ready skill after proposal apply: %v", err)
	}
	if !strings.Contains(readyEntry.Content, "## Verification") {
		t.Fatalf("expected verification section after proposal apply:\n%s", readyEntry.Content)
	}

	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/skills/learning-recommend?q="+url.QueryEscape("repeatable quantum coffee roasting workflow"), adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("learning recommend candidate failed: status=%d body=%+v", status, env)
	}
	if !bytes.Contains(env.Data, []byte(`"candidate_proposal"`)) || !bytes.Contains(env.Data, []byte(`"type":"new_skill"`)) {
		t.Fatalf("expected new_skill candidate proposal: %s", string(env.Data))
	}

	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/skills/learning-summary", adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("learning summary after run failed: status=%d body=%+v", status, env)
	}
	if !bytes.Contains(env.Data, []byte(`"latest_run"`)) || !bytes.Contains(env.Data, []byte(`"status":"completed"`)) {
		t.Fatalf("expected latest_run in learning summary: %s", string(env.Data))
	}
}

func TestSQLiteSharedServerModelProvidersStoresAPIKeyInVault(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}

	body := []byte(`{
		"default_summary_provider_id":"openai-main",
		"default_proposal_provider_id":"openai-main",
		"providers":[{
			"id":"openai-main",
			"type":"openai-compatible",
			"name":"OpenAI Compatible",
			"base_url":"https://api.example.test/v1",
			"api_key":"secret-value",
			"models":{"summary":"summary-model","proposal":"proposal-model"},
			"enabled":true
		}]
	}`)
	status, env := doJSON(t, http.MethodPut, ts.URL+"/api/model-providers", adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("save model providers failed: status=%d body=%+v", status, env)
	}
	if bytes.Contains(env.Data, []byte("secret-value")) {
		t.Fatalf("model provider response leaked api key: %s", string(env.Data))
	}
	for _, expected := range []string{
		`"version":"vola.model-providers/v1"`,
		`"storage_path":"/settings/model-providers.json"`,
		`"id":"openai-main"`,
		`"api_key_ref":"vault://model.openai-main"`,
		`"summary":"summary-model"`,
	} {
		if !bytes.Contains(env.Data, []byte(expected)) {
			t.Fatalf("expected %q in model providers response: %s", expected, string(env.Data))
		}
	}

	configEntry, err := store.Read(ctx, userID, services.ModelProvidersPath, models.TrustLevelFull)
	if err != nil {
		t.Fatalf("Read model providers file: %v", err)
	}
	if strings.Contains(configEntry.Content, "secret-value") {
		t.Fatalf("model providers config leaked api key: %s", configEntry.Content)
	}

	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/vault/scopes", adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("vault scopes failed: status=%d body=%+v", status, env)
	}
	if !bytes.Contains(env.Data, []byte(`"scope":"model.openai-main"`)) {
		t.Fatalf("expected model provider key scope in vault scopes: %s", string(env.Data))
	}
}

func TestSQLiteSharedServerLocalSkillSyncExportOnlyAgents(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	cursorRulesDir := filepath.Join(home, "workspace", ".cursor", "rules")
	geminiGuide := filepath.Join(home, "workspace", "GEMINI.md")
	if err := os.MkdirAll(cursorRulesDir, 0o755); err != nil {
		t.Fatalf("create cursor rules dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cursorRulesDir, "existing.mdc"), []byte("manual cursor rule\n"), 0o644); err != nil {
		t.Fatalf("write cursor rule: %v", err)
	}
	if err := os.WriteFile(geminiGuide, []byte("# Manual Gemini guide\n"), 0o644); err != nil {
		t.Fatalf("write gemini guide: %v", err)
	}
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/SKILL.md", "# Demo\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write demo skill: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/scripts/run.py", "print('demo')\n", "text/x-python", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write demo script: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/requirements.txt", "requests==2.32.0\n", "text/plain", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write demo requirements: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/external/claude-plugins/release/plugin.json", `{"name":"release"}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write demo plugin: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/manifest.vola.json", `{"version":"vola.skill-manifest/v1","skill_name":"demo"}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write demo manifest: %v", err)
	}
	if _, err := store.WriteBinaryEntry(ctx, userID, "/skills/demo/assets/logo.png", []byte{0x89, 'P', 'N', 'G', 0x00}, "image/png", models.FileTreeWriteOptions{
		Kind: "skill_asset",
		Metadata: map[string]interface{}{
			"binary": true,
		},
	}); err != nil {
		t.Fatalf("Write demo logo: %v", err)
	}

	assignBody := []byte(`{"assignments":[{"agent_id":"cursor","skill_paths":["/skills/demo"]},{"agent_id":"gemini-cli","skill_paths":["/skills/demo"]}]}`)
	status, env := doJSON(t, http.MethodPut, ts.URL+"/api/skills/assignments", adminToken, assignBody)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("save skill assignments failed: status=%d body=%+v", status, env)
	}

	previewBody, err := json.Marshal(map[string]interface{}{
		"agent_ids": []string{"cursor", "gemini-cli"},
		"target_roots": map[string]string{
			"cursor":     cursorRulesDir,
			"gemini-cli": filepath.Dir(geminiGuide),
		},
	})
	if err != nil {
		t.Fatalf("Marshal preview body: %v", err)
	}
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/preview", adminToken, previewBody)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("preview export-only local skill sync failed: status=%d body=%+v", status, env)
	}
	var preview localSkillSyncResponse
	if err := json.Unmarshal(env.Data, &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if len(preview.Agents) != 2 {
		t.Fatalf("expected two agents: %s", string(env.Data))
	}
	for _, agent := range preview.Agents {
		if agent.SupportStatus != "export_only" || agent.Supported || !agent.ExportSupported || !agent.ExportAvailable {
			t.Fatalf("unexpected export-only agent state: %+v", agent)
		}
		if agent.Summary.Export != 1 || agent.ExportFileName == "" || len(agent.DetectedRoots) == 0 {
			t.Fatalf("unexpected export-only preview: %+v", agent)
		}
		for _, change := range agent.Changes {
			if change.Action != "export" {
				t.Fatalf("export-only agent should not plan local writes: %+v", agent)
			}
		}
	}

	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/apply", adminToken, previewBody)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("apply export-only local skill sync failed: status=%d body=%+v", status, env)
	}
	var applied localSkillSyncResponse
	if err := json.Unmarshal(env.Data, &applied); err != nil {
		t.Fatalf("decode apply: %v", err)
	}
	for _, agent := range applied.Agents {
		if agent.Supported || agent.Summary.Written != 0 || agent.Summary.Deleted != 0 {
			t.Fatalf("export-only apply should not write local files: %+v", agent)
		}
	}
	if _, err := os.Stat(filepath.Join(cursorRulesDir, "demo")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Cursor rules should not receive a skill directory, err=%v", err)
	}
	if data, err := os.ReadFile(filepath.Join(cursorRulesDir, "existing.mdc")); err != nil || string(data) != "manual cursor rule\n" {
		t.Fatalf("Cursor manual rule changed: data=%q err=%v", string(data), err)
	}
	if data, err := os.ReadFile(geminiGuide); err != nil || string(data) != "# Manual Gemini guide\n" {
		t.Fatalf("Gemini guide changed: data=%q err=%v", string(data), err)
	}

	status, raw, contentType := doRaw(t, http.MethodPost, ts.URL+"/api/local/skills/sync/export", adminToken, []byte(`{"agent_id":"gemini-cli"}`))
	if status != http.StatusOK {
		t.Fatalf("export package status=%d body=%s", status, string(raw))
	}
	if !strings.Contains(contentType, "application/zip") {
		t.Fatalf("unexpected content type: %s", contentType)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("decode export zip: %v", err)
	}
	names := map[string]bool{}
	for _, file := range zr.File {
		names[file.Name] = true
	}
	for _, expected := range []string{
		"README.md",
		"skills/demo/SKILL.md",
		"skills/demo/scripts/run.py",
		"skills/demo/requirements.txt",
		"skills/demo/assets/logo.png",
		"skills/demo/external/claude-plugins/release/plugin.json",
		"skills/demo/manifest.vola.json",
	} {
		if !names[expected] {
			t.Fatalf("expected %s in export package, names=%v", expected, names)
		}
	}
	if names[".cursor/rules/demo.md"] || names["GEMINI.md"] {
		t.Fatalf("export-only package should not include agent config writes, names=%v", names)
	}
}

func TestSQLiteSharedServerLocalSkillSyncPreviewApplyCleanup(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/SKILL.md", "# Demo\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write demo skill: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/scripts/run.py", "print('demo')\n", "text/x-python", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write demo script: %v", err)
	}

	assignBody := []byte(`{"assignments":[{"agent_id":"claude-code","skill_paths":["/skills/demo"]}]}`)
	status, env := doJSON(t, http.MethodPut, ts.URL+"/api/skills/assignments", adminToken, assignBody)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("save skill assignments failed: status=%d body=%+v", status, env)
	}

	targetRoot := filepath.Join(t.TempDir(), "claude-skills")
	syncReq, err := json.Marshal(map[string]interface{}{
		"agent_ids": []string{"claude-code"},
		"target_roots": map[string]string{
			"claude-code": targetRoot,
		},
	})
	if err != nil {
		t.Fatalf("Marshal sync request: %v", err)
	}
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/preview", adminToken, syncReq)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("preview local skill sync failed: status=%d body=%+v", status, env)
	}
	var preview localSkillSyncResponse
	if err := json.Unmarshal(env.Data, &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if len(preview.Agents) != 1 || preview.Agents[0].Summary.Add != 2 {
		t.Fatalf("unexpected preview payload: %s", string(env.Data))
	}

	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/apply", adminToken, syncReq)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("apply local skill sync failed: status=%d body=%+v", status, env)
	}
	var applied localSkillSyncResponse
	if err := json.Unmarshal(env.Data, &applied); err != nil {
		t.Fatalf("decode apply: %v", err)
	}
	if len(applied.Agents) != 1 || applied.Agents[0].Summary.Written != 2 {
		t.Fatalf("unexpected apply payload: %s", string(env.Data))
	}
	if data, err := os.ReadFile(filepath.Join(targetRoot, "demo", "SKILL.md")); err != nil || string(data) != "# Demo\n" {
		t.Fatalf("unexpected local SKILL.md: data=%q err=%v", string(data), err)
	}
	if _, err := os.Stat(filepath.Join(targetRoot, "demo", localSkillManagedFileName)); err != nil {
		t.Fatalf("expected managed marker: %v", err)
	}

	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/SKILL.md", "# Demo v2\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Update demo skill: %v", err)
	}
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/preview", adminToken, syncReq)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("preview update failed: status=%d body=%+v", status, env)
	}
	if err := json.Unmarshal(env.Data, &preview); err != nil {
		t.Fatalf("decode update preview: %v", err)
	}
	if len(preview.Agents) != 1 || preview.Agents[0].Summary.Update != 1 {
		t.Fatalf("expected one update in preview: %s", string(env.Data))
	}

	manualDir := filepath.Join(targetRoot, "manual")
	if err := os.MkdirAll(manualDir, 0o755); err != nil {
		t.Fatalf("create manual dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(manualDir, "SKILL.md"), []byte("# Manual\n"), 0o644); err != nil {
		t.Fatalf("write manual skill: %v", err)
	}
	status, env = doJSON(t, http.MethodPut, ts.URL+"/api/skills/assignments", adminToken, []byte(`{"assignments":[{"agent_id":"claude-code","skill_paths":[]}]}`))
	if status != http.StatusOK || !env.OK {
		t.Fatalf("clear assignments failed: status=%d body=%+v", status, env)
	}
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/cleanup", adminToken, syncReq)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("cleanup local skill sync failed: status=%d body=%+v", status, env)
	}
	var cleaned localSkillSyncResponse
	if err := json.Unmarshal(env.Data, &cleaned); err != nil {
		t.Fatalf("decode cleanup: %v", err)
	}
	if len(cleaned.Agents) != 1 || cleaned.Agents[0].Summary.Deleted != 1 {
		t.Fatalf("unexpected cleanup payload: %s", string(env.Data))
	}
	if _, err := os.Stat(filepath.Join(targetRoot, "demo")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected managed demo skill to be removed, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(manualDir, "SKILL.md")); err != nil {
		t.Fatalf("manual skill should remain: %v", err)
	}
}

func TestSQLiteSharedServerLocalSkillSyncPreviewIncludesVerificationRisk(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/risky/SKILL.md", "---\ndescription: Risky skill\nwhen_to_use: Use for risky workflows\n---\n# Risky\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write risky skill: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/risky/manifest.vola.json", `{"version":"vola.skill-manifest/v1","summary":{"scripts":1}}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write risky manifest: %v", err)
	}
	status, env := doJSON(t, http.MethodPut, ts.URL+"/api/skills/assignments", adminToken, []byte(`{"assignments":[{"agent_id":"claude-code","skill_paths":["/skills/risky"]}]}`))
	if status != http.StatusOK || !env.OK {
		t.Fatalf("save skill assignments failed: status=%d body=%+v", status, env)
	}

	targetRoot := filepath.Join(t.TempDir(), "claude-skills")
	syncReq, err := json.Marshal(map[string]interface{}{
		"agent_ids": []string{"claude-code"},
		"target_roots": map[string]string{
			"claude-code": targetRoot,
		},
	})
	if err != nil {
		t.Fatalf("Marshal sync request: %v", err)
	}
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/preview", adminToken, syncReq)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("preview local skill sync failed: status=%d body=%+v", status, env)
	}
	var preview localSkillSyncResponse
	if err := json.Unmarshal(env.Data, &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if len(preview.Agents) != 1 || preview.Agents[0].Summary.SyncRisk != 1 {
		t.Fatalf("expected one sync risk: %s", string(env.Data))
	}
	var sawVerification bool
	for _, change := range preview.Agents[0].Changes {
		if change.SkillPath == "/skills/risky" && change.VerificationRequired && change.VerificationStatus == "manual_required" && strings.Contains(change.VerificationMessage, "脚本清单") {
			sawVerification = true
			break
		}
	}
	if !sawVerification {
		t.Fatalf("expected verification flag in sync changes: %s", string(env.Data))
	}
}

func TestSQLiteSharedServerLocalSkillSyncQualityGateBlocksAndRequiresAck(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/blocked/SKILL.md", "---\ndescription: Blocked skill\nwhen_to_use: Use for blocked workflows\n---\n# Blocked\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write blocked skill: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/blocked/package.json", "{invalid json\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write blocked package: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/blocked/manifest.vola.json", `{
		"version":"vola.skill-manifest/v1",
		"entry_file":"SKILL.md",
		"files":[
			{"path":"SKILL.md","kind":"entry","included":true},
			{"path":"package.json","kind":"dependency","included":true}
		],
		"summary":{"dependency_files":1}
	}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write blocked manifest: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/manual/SKILL.md", "---\ndescription: Manual skill\nwhen_to_use: Use for manual workflows\n---\n# Manual\n\n## Verification\n\nReview plugin before syncing.\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write manual skill: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/manual/external/claude-plugins/release/plugin.json", `{"name":"release"}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write manual plugin: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/manual/manifest.vola.json", `{
		"version":"vola.skill-manifest/v1",
		"entry_file":"SKILL.md",
		"files":[
			{"path":"SKILL.md","kind":"entry","included":true},
			{"path":"external/claude-plugins/release/plugin.json","kind":"config","included":true}
		],
		"summary":{}
	}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write manual manifest: %v", err)
	}

	status, env := doJSON(t, http.MethodPut, ts.URL+"/api/skills/assignments", adminToken, []byte(`{"assignments":[{"agent_id":"claude-code","skill_paths":["/skills/blocked","/skills/manual"]}]}`))
	if status != http.StatusOK || !env.OK {
		t.Fatalf("save skill assignments failed: status=%d body=%+v", status, env)
	}
	targetRoot := filepath.Join(t.TempDir(), "claude-skills")
	req := []byte(fmt.Sprintf(`{"agent_ids":["claude-code"],"target_roots":{"claude-code":%q}}`, targetRoot))
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/apply", adminToken, req)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("apply local skill sync failed: status=%d body=%+v", status, env)
	}
	var blocked localSkillSyncResponse
	if err := json.Unmarshal(env.Data, &blocked); err != nil {
		t.Fatalf("decode blocked apply: %v", err)
	}
	if !blocked.Blocked || blocked.Agents[0].Summary.Blocked == 0 || blocked.Agents[0].Summary.Written != 0 {
		t.Fatalf("expected blocked sync without writes: %s", string(env.Data))
	}
	if _, err := os.Stat(filepath.Join(targetRoot, "blocked", "SKILL.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("blocked skill should not be written, err=%v", err)
	}

	status, env = doJSON(t, http.MethodPut, ts.URL+"/api/skills/assignments", adminToken, []byte(`{"assignments":[{"agent_id":"claude-code","skill_paths":["/skills/manual"]}]}`))
	if status != http.StatusOK || !env.OK {
		t.Fatalf("save manual-only assignments failed: status=%d body=%+v", status, env)
	}
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/apply", adminToken, req)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("apply manual local skill sync failed: status=%d body=%+v", status, env)
	}
	var manualNoAck localSkillSyncResponse
	if err := json.Unmarshal(env.Data, &manualNoAck); err != nil {
		t.Fatalf("decode manual no ack apply: %v", err)
	}
	if !manualNoAck.Blocked || manualNoAck.Agents[0].Summary.Manual == 0 || manualNoAck.Agents[0].Summary.Written != 0 {
		t.Fatalf("expected manual review to block without ack: %s", string(env.Data))
	}
	ackReq := []byte(fmt.Sprintf(`{"agent_ids":["claude-code"],"target_roots":{"claude-code":%q},"ack_quality_review":true}`, targetRoot))
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/apply", adminToken, ackReq)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("apply manual ack local skill sync failed: status=%d body=%+v", status, env)
	}
	var manualAck localSkillSyncResponse
	if err := json.Unmarshal(env.Data, &manualAck); err != nil {
		t.Fatalf("decode manual ack apply: %v", err)
	}
	if manualAck.Blocked || manualAck.Agents[0].Summary.Manual == 0 || manualAck.Agents[0].Summary.Written == 0 {
		t.Fatalf("expected manual review ack to write files: %s", string(env.Data))
	}
	if _, err := os.Stat(filepath.Join(targetRoot, "manual", "SKILL.md")); err != nil {
		t.Fatalf("manual skill should be written after ack: %v", err)
	}
}

func TestSQLiteSharedServerLocalSkillSyncRejectsUnmanagedExistingDirectory(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/demo/SKILL.md", "# Demo\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write demo skill: %v", err)
	}
	status, env := doJSON(t, http.MethodPut, ts.URL+"/api/skills/assignments", adminToken, []byte(`{"assignments":[{"agent_id":"claude-code","skill_paths":["/skills/demo"]}]}`))
	if status != http.StatusOK || !env.OK {
		t.Fatalf("save skill assignments failed: status=%d body=%+v", status, env)
	}

	targetRoot := filepath.Join(t.TempDir(), "claude-skills")
	demoDir := filepath.Join(targetRoot, "demo")
	if err := os.MkdirAll(demoDir, 0o755); err != nil {
		t.Fatalf("create unmanaged skill dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(demoDir, "README.md"), []byte("manual\n"), 0o644); err != nil {
		t.Fatalf("write unmanaged file: %v", err)
	}
	syncReq, err := json.Marshal(map[string]interface{}{
		"agent_ids": []string{"claude-code"},
		"target_roots": map[string]string{
			"claude-code": targetRoot,
		},
	})
	if err != nil {
		t.Fatalf("Marshal sync request: %v", err)
	}
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/apply", adminToken, syncReq)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("apply local skill sync failed: status=%d body=%+v", status, env)
	}
	var applied localSkillSyncResponse
	if err := json.Unmarshal(env.Data, &applied); err != nil {
		t.Fatalf("decode apply: %v", err)
	}
	if len(applied.Agents) != 1 || applied.Agents[0].Summary.Conflict != 1 || applied.Agents[0].Summary.Written != 0 {
		t.Fatalf("expected unmanaged directory conflict and no writes: %s", string(env.Data))
	}
	if _, err := os.Stat(filepath.Join(demoDir, localSkillManagedFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unmanaged directory should not receive marker, err=%v", err)
	}
	if data, err := os.ReadFile(filepath.Join(demoDir, "README.md")); err != nil || string(data) != "manual\n" {
		t.Fatalf("unexpected unmanaged file state: data=%q err=%v", string(data), err)
	}
}

func TestSQLiteSharedServerSkillConversionPreviewApply(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	userID, err := store.FirstUserID(ctx)
	if err != nil {
		t.Fatalf("FirstUserID: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/claude-release/SKILL.md", "# Claude Release\n\nRun ~/.claude/tools/helper.py with $RELEASE_TOKEN.\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write claude skill: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/claude-release/scripts/deploy.py", "print('deploy')\n", "text/x-python", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write claude script: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/claude-release/requirements.txt", "requests==2.32.0\n", "text/plain", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write requirements: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/claude-release/external/claude-tools/helper.py", "print('helper')\n", "text/x-python", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write external helper: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/claude-release/external/claude-plugins/release/plugin.json", `{"name":"release","mcpServers":{"demo":{}}}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write external plugin: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/claude-release/mcp.json", `{"mcpServers":{"demo":{}}}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write mcp config: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/claude-release/hooks/preflight.sh", "#!/bin/sh\necho preflight\n", "text/x-shellscript", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write hook: %v", err)
	}
	if _, err := store.WriteBinaryEntry(ctx, userID, "/skills/claude-release/assets/logo.png", []byte{0x89, 'P', 'N', 'G', 0x00}, "image/png", models.FileTreeWriteOptions{
		Kind: "skill_asset",
		Metadata: map[string]interface{}{
			"binary": true,
		},
	}); err != nil {
		t.Fatalf("Write logo: %v", err)
	}

	body := []byte(`{"source_path":"/skills/claude-release","source_platform":"claude-code","target_platform":"codex"}`)
	status, env := doJSON(t, http.MethodPost, ts.URL+"/api/skills/convert/preview", adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("preview skill conversion failed: status=%d body=%+v", status, env)
	}
	var preview skillConversionResponse
	if err := json.Unmarshal(env.Data, &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if preview.TargetPath != "/skills/claude-release-codex" || preview.Summary.Converted != 1 || preview.Summary.Generated != 1 {
		t.Fatalf("unexpected preview summary: %s", string(env.Data))
	}
	if preview.Summary.Auto == 0 || len(preview.AutoItems) == 0 {
		t.Fatalf("expected automatic conversion report items: %s", string(env.Data))
	}
	if len(preview.ManualItems) < 2 {
		t.Fatalf("expected manual items for env/script/deps: %s", string(env.Data))
	}
	for _, expected := range []string{`"code":"mcp_config"`, `"code":"hook_config"`, `"code":"plugin_config"`, `"code":"assets_copied"`, `"code":"external_reference_included"`} {
		if !bytes.Contains(env.Data, []byte(expected)) {
			t.Fatalf("expected %s in conversion report: %s", expected, string(env.Data))
		}
	}

	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/skills/convert/apply", adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("apply skill conversion failed: status=%d body=%+v", status, env)
	}
	converted, err := store.Read(ctx, userID, "/skills/claude-release-codex/SKILL.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read converted SKILL.md: %v", err)
	}
	if !strings.Contains(converted.Content, "Target platform: codex") || !strings.Contains(converted.Content, "external/claude-tools/helper.py") {
		t.Fatalf("converted markdown missing conversion details: %s", converted.Content)
	}
	if strings.Contains(converted.Content, "~/.claude/tools/helper.py") {
		t.Fatalf("claude external path should be rewritten: %s", converted.Content)
	}
	if _, err := store.Read(ctx, userID, "/skills/claude-release-codex/manifest.vola.json", models.TrustLevelWork); err != nil {
		t.Fatalf("Read converted manifest: %v", err)
	}
	for _, expectedPath := range []string{
		"/skills/claude-release-codex/external/claude-plugins/release/plugin.json",
		"/skills/claude-release-codex/mcp.json",
		"/skills/claude-release-codex/hooks/preflight.sh",
		"/skills/claude-release-codex/assets/logo.png",
	} {
		if _, err := store.Read(ctx, userID, expectedPath, models.TrustLevelWork); err != nil {
			t.Fatalf("expected converted file %s: %v", expectedPath, err)
		}
	}
	status, env = doJSON(t, http.MethodPut, ts.URL+"/api/skills/assignments", adminToken, []byte(`{"assignments":[{"agent_id":"codex","skill_paths":["/skills/claude-release-codex"]}]}`))
	if status != http.StatusOK || !env.OK {
		t.Fatalf("save converted assignment failed: status=%d body=%+v", status, env)
	}
	codexRoot := filepath.Join(t.TempDir(), "codex-skills")
	localSyncBody, err := json.Marshal(map[string]interface{}{
		"agent_ids": []string{"codex"},
		"target_roots": map[string]string{
			"codex": codexRoot,
		},
	})
	if err != nil {
		t.Fatalf("Marshal local sync request: %v", err)
	}
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/skills/sync/apply", adminToken, localSyncBody)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("apply converted skill locally failed: status=%d body=%+v", status, env)
	}
	if _, err := os.Stat(filepath.Join(codexRoot, "claude-release-codex", "SKILL.md")); err != nil {
		t.Fatalf("expected converted SKILL.md in codex dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(codexRoot, "claude-release-codex", "manifest.vola.json")); err != nil {
		t.Fatalf("expected converted manifest in codex dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(codexRoot, "claude-release-codex", "external", "claude-plugins", "release", "plugin.json")); err != nil {
		t.Fatalf("expected converted plugin reference in codex dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(codexRoot, "claude-release-codex", "assets", "logo.png")); err != nil {
		t.Fatalf("expected converted binary asset in codex dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(codexRoot, "claude-release-codex", localSkillManagedFileName)); err != nil {
		t.Fatalf("expected converted skill managed marker: %v", err)
	}

	if _, err := store.WriteEntry(ctx, userID, "/skills/codex-plugin/SKILL.md", "# Codex Plugin\n\nUse Codex plugin metadata.\n", "text/markdown", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write codex skill: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/codex-plugin/.codex-plugin/plugin.json", `{"name":"sample","mcpServers":{"demo":{}}}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write codex plugin: %v", err)
	}
	if _, err := store.WriteEntry(ctx, userID, "/skills/codex-plugin/mcp.json", `{"mcpServers":{"demo":{}}}`+"\n", "application/json", models.FileTreeWriteOptions{}); err != nil {
		t.Fatalf("Write mcp config: %v", err)
	}
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/skills/convert/preview", adminToken, []byte(`{"source_path":"/skills/codex-plugin","source_platform":"codex","target_platform":"claude-code"}`))
	if status != http.StatusOK || !env.OK {
		t.Fatalf("preview codex to claude failed: status=%d body=%+v", status, env)
	}
	var codexPreview skillConversionResponse
	if err := json.Unmarshal(env.Data, &codexPreview); err != nil {
		t.Fatalf("decode codex preview: %v", err)
	}
	if len(codexPreview.Unsupported) == 0 || len(codexPreview.ManualItems) == 0 {
		t.Fatalf("expected plugin and mcp report items: %s", string(env.Data))
	}
}

func TestSQLiteSharedServerFileTreeBrowseRegression(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	writeBody := []byte(`{"content":"# Demo Skill\n","mime_type":"text/markdown"}`)
	status, wrote := doJSON(t, http.MethodPut, ts.URL+"/api/tree/skills/demo/SKILL.md", adminToken, writeBody)
	if status != http.StatusOK || !wrote.OK {
		t.Fatalf("write skill failed: status=%d body=%+v", status, wrote)
	}
	status, wrote = doJSON(t, http.MethodPut, ts.URL+"/api/tree/skills/demo/commands/run.md", adminToken, []byte(`{"content":"run\n","mime_type":"text/markdown"}`))
	if status != http.StatusOK || !wrote.OK {
		t.Fatalf("write nested skill file failed: status=%d body=%+v", status, wrote)
	}

	status, createdProject := doJSON(t, http.MethodPost, ts.URL+"/api/projects", adminToken, []byte(`{"name":"demo-project"}`))
	if status != http.StatusCreated || !createdProject.OK {
		t.Fatalf("create project failed: status=%d body=%+v", status, createdProject)
	}
	status, wrote = doJSON(t, http.MethodPut, ts.URL+"/api/tree/projects/demo-project/research/note.md", adminToken, []byte(`{"content":"note\n","mime_type":"text/markdown"}`))
	if status != http.StatusOK || !wrote.OK {
		t.Fatalf("write nested project file failed: status=%d body=%+v", status, wrote)
	}

	status, dirNoSlash := doJSON(t, http.MethodGet, ts.URL+"/api/tree/skills/demo", adminToken, nil)
	if status != http.StatusOK || !dirNoSlash.OK {
		t.Fatalf("browse dir without slash failed: status=%d body=%+v", status, dirNoSlash)
	}
	for _, expected := range []string{`"path":"/skills/demo/"`, `"is_dir":true`, `"name":"SKILL.md"`} {
		if !bytes.Contains(dirNoSlash.Data, []byte(expected)) {
			t.Fatalf("expected %q in dir browse payload: %s", expected, string(dirNoSlash.Data))
		}
	}
	var skillRoot struct {
		Path          string `json:"path"`
		BundleContext struct {
			Kind         string `json:"kind"`
			Path         string `json:"path"`
			PrimaryPath  string `json:"primary_path"`
			RelativePath string `json:"relative_path"`
		} `json:"bundle_context"`
	}
	if err := json.Unmarshal(dirNoSlash.Data, &skillRoot); err != nil {
		t.Fatalf("unmarshal skill root: %v", err)
	}
	if skillRoot.Path != "/skills/demo/" {
		t.Fatalf("skill root path = %q, want /skills/demo/", skillRoot.Path)
	}
	if skillRoot.BundleContext.Kind != "skill" || skillRoot.BundleContext.Path != "/skills/demo" {
		t.Fatalf("unexpected skill root bundle context: %+v", skillRoot.BundleContext)
	}
	if skillRoot.BundleContext.PrimaryPath != "/skills/demo/SKILL.md" {
		t.Fatalf("skill primary path = %q, want /skills/demo/SKILL.md", skillRoot.BundleContext.PrimaryPath)
	}
	if skillRoot.BundleContext.RelativePath != "" {
		t.Fatalf("skill root relative path = %q, want empty", skillRoot.BundleContext.RelativePath)
	}

	status, dirWithSlash := doJSON(t, http.MethodGet, ts.URL+"/api/tree/skills/demo/", adminToken, nil)
	if status != http.StatusOK || !dirWithSlash.OK {
		t.Fatalf("browse dir with slash failed: status=%d body=%+v", status, dirWithSlash)
	}
	for _, expected := range []string{`"path":"/skills/demo/"`, `"is_dir":true`, `"name":"SKILL.md"`} {
		if !bytes.Contains(dirWithSlash.Data, []byte(expected)) {
			t.Fatalf("expected %q in slash browse payload: %s", expected, string(dirWithSlash.Data))
		}
	}

	status, skillDeep := doJSON(t, http.MethodGet, ts.URL+"/api/tree/skills/demo/commands", adminToken, nil)
	if status != http.StatusOK || !skillDeep.OK {
		t.Fatalf("browse nested skill dir failed: status=%d body=%+v", status, skillDeep)
	}
	var skillNested struct {
		Path          string `json:"path"`
		BundleContext struct {
			Kind         string `json:"kind"`
			Path         string `json:"path"`
			RelativePath string `json:"relative_path"`
		} `json:"bundle_context"`
	}
	if err := json.Unmarshal(skillDeep.Data, &skillNested); err != nil {
		t.Fatalf("unmarshal nested skill dir: %v", err)
	}
	if skillNested.Path != "/skills/demo/commands/" {
		t.Fatalf("nested skill path = %q, want /skills/demo/commands/", skillNested.Path)
	}
	if skillNested.BundleContext.Kind != "skill" || skillNested.BundleContext.Path != "/skills/demo" || skillNested.BundleContext.RelativePath != "commands" {
		t.Fatalf("unexpected nested skill bundle context: %+v", skillNested.BundleContext)
	}

	status, systemDir := doJSON(t, http.MethodGet, ts.URL+"/api/tree/skills/portability/chatgpt", adminToken, nil)
	if status != http.StatusOK || !systemDir.OK {
		t.Fatalf("browse system dir without slash failed: status=%d body=%+v", status, systemDir)
	}
	for _, expected := range []string{`"path":"/skills/portability/chatgpt/"`, `"is_dir":true`, `"name":"SKILL.md"`} {
		if !bytes.Contains(systemDir.Data, []byte(expected)) {
			t.Fatalf("expected %q in system dir payload: %s", expected, string(systemDir.Data))
		}
	}
	var systemSkillRoot struct {
		BundleContext struct {
			Kind         string `json:"kind"`
			Path         string `json:"path"`
			PrimaryPath  string `json:"primary_path"`
			RelativePath string `json:"relative_path"`
		} `json:"bundle_context"`
	}
	if err := json.Unmarshal(systemDir.Data, &systemSkillRoot); err != nil {
		t.Fatalf("unmarshal system skill root: %v", err)
	}
	if systemSkillRoot.BundleContext.Kind != "skill" || systemSkillRoot.BundleContext.Path != "/skills/portability/chatgpt" {
		t.Fatalf("unexpected system skill bundle context: %+v", systemSkillRoot.BundleContext)
	}
	if systemSkillRoot.BundleContext.PrimaryPath != "/skills/portability/chatgpt/SKILL.md" {
		t.Fatalf("system skill primary path = %q, want /skills/portability/chatgpt/SKILL.md", systemSkillRoot.BundleContext.PrimaryPath)
	}
	if systemSkillRoot.BundleContext.RelativePath != "" {
		t.Fatalf("system skill root relative path = %q, want empty", systemSkillRoot.BundleContext.RelativePath)
	}

	status, systemSkill := doJSON(t, http.MethodGet, ts.URL+"/api/tree/skills/portability/chatgpt/SKILL.md", adminToken, nil)
	if status != http.StatusOK || !systemSkill.OK {
		t.Fatalf("read system skill failed: status=%d body=%+v", status, systemSkill)
	}
	for _, expected := range []string{`"kind":"skill"`, `## Current User Snapshot`, `Connected to ChatGPT: no`} {
		if !bytes.Contains(systemSkill.Data, []byte(expected)) {
			t.Fatalf("expected %q in rendered system skill payload: %s", expected, string(systemSkill.Data))
		}
	}

	status, projectRoot := doJSON(t, http.MethodGet, ts.URL+"/api/tree/projects/demo-project", adminToken, nil)
	if status != http.StatusOK || !projectRoot.OK {
		t.Fatalf("browse project root failed: status=%d body=%+v", status, projectRoot)
	}
	var projectBundleRoot struct {
		Path          string `json:"path"`
		BundleContext struct {
			Kind         string `json:"kind"`
			Path         string `json:"path"`
			PrimaryPath  string `json:"primary_path"`
			LogPath      string `json:"log_path"`
			RelativePath string `json:"relative_path"`
		} `json:"bundle_context"`
	}
	if err := json.Unmarshal(projectRoot.Data, &projectBundleRoot); err != nil {
		t.Fatalf("unmarshal project root: %v", err)
	}
	if projectBundleRoot.Path != "/projects/demo-project/" {
		t.Fatalf("project root path = %q, want /projects/demo-project/", projectBundleRoot.Path)
	}
	if projectBundleRoot.BundleContext.Kind != "project" || projectBundleRoot.BundleContext.Path != "/projects/demo-project" {
		t.Fatalf("unexpected project root bundle context: %+v", projectBundleRoot.BundleContext)
	}
	if projectBundleRoot.BundleContext.PrimaryPath != "/projects/demo-project/context.md" {
		t.Fatalf("project primary path = %q, want /projects/demo-project/context.md", projectBundleRoot.BundleContext.PrimaryPath)
	}
	if projectBundleRoot.BundleContext.LogPath != "/projects/demo-project/log.jsonl" {
		t.Fatalf("project log path = %q, want /projects/demo-project/log.jsonl", projectBundleRoot.BundleContext.LogPath)
	}
	if projectBundleRoot.BundleContext.RelativePath != "" {
		t.Fatalf("project root relative path = %q, want empty", projectBundleRoot.BundleContext.RelativePath)
	}

	status, projectDeep := doJSON(t, http.MethodGet, ts.URL+"/api/tree/projects/demo-project/research", adminToken, nil)
	if status != http.StatusOK || !projectDeep.OK {
		t.Fatalf("browse nested project dir failed: status=%d body=%+v", status, projectDeep)
	}
	var projectNested struct {
		Path          string `json:"path"`
		BundleContext struct {
			Kind         string `json:"kind"`
			Path         string `json:"path"`
			RelativePath string `json:"relative_path"`
		} `json:"bundle_context"`
	}
	if err := json.Unmarshal(projectDeep.Data, &projectNested); err != nil {
		t.Fatalf("unmarshal nested project dir: %v", err)
	}
	if projectNested.Path != "/projects/demo-project/research/" {
		t.Fatalf("nested project path = %q, want /projects/demo-project/research/", projectNested.Path)
	}
	if projectNested.BundleContext.Kind != "project" || projectNested.BundleContext.Path != "/projects/demo-project" || projectNested.BundleContext.RelativePath != "research" {
		t.Fatalf("unexpected nested project bundle context: %+v", projectNested.BundleContext)
	}
}

func TestSQLiteSharedServerFileTreeMissingLeafReturnsNotFound(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	status, written := doJSON(t, http.MethodPut, ts.URL+"/api/tree/notes/existing.md", adminToken, []byte(`{
		"content": "exists",
		"mime_type": "text/markdown"
	}`))
	if status != http.StatusOK || !written.OK {
		t.Fatalf("write existing file failed: status=%d body=%+v", status, written)
	}

	status, dir := doJSON(t, http.MethodGet, ts.URL+"/api/tree/notes/", adminToken, nil)
	if status != http.StatusOK || !dir.OK || !bytes.Contains(dir.Data, []byte(`"/notes/existing.md"`)) {
		t.Fatalf("read notes directory failed: status=%d body=%+v", status, dir)
	}

	status, missing := doJSON(t, http.MethodGet, ts.URL+"/api/tree/notes/missing.md", adminToken, nil)
	if status != http.StatusNotFound || missing.OK {
		t.Fatalf("missing leaf should return 404: status=%d body=%+v", status, missing)
	}
}

func TestSQLiteSharedServerTreeExposesSource(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	writeBody := []byte(`{"content":"manual note","mime_type":"text/markdown","metadata":{"source":"manual"}}`)
	status, wrote := doJSON(t, http.MethodPut, ts.URL+"/api/tree/notes/source-demo.md", adminToken, writeBody)
	if status != http.StatusOK || !wrote.OK {
		t.Fatalf("write file failed: status=%d body=%+v", status, wrote)
	}

	status, read := doJSON(t, http.MethodGet, ts.URL+"/api/tree/notes/source-demo.md", adminToken, nil)
	if status != http.StatusOK || !read.OK {
		t.Fatalf("read file failed: status=%d body=%+v", status, read)
	}
	if !bytes.Contains(read.Data, []byte(`"source":"manual"`)) {
		t.Fatalf("expected source in tree payload: %s", string(read.Data))
	}
}

func TestSQLiteSharedServerTreeDefaultsNewFileSourceToManual(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	status, wrote := doJSON(t, http.MethodPut, ts.URL+"/api/tree/notes/default-source.md", adminToken, []byte(`{"content":"manual note","mime_type":"text/markdown"}`))
	if status != http.StatusOK || !wrote.OK {
		t.Fatalf("write file failed: status=%d body=%+v", status, wrote)
	}

	status, read := doJSON(t, http.MethodGet, ts.URL+"/api/tree/notes/default-source.md", adminToken, nil)
	if status != http.StatusOK || !read.OK {
		t.Fatalf("read file failed: status=%d body=%+v", status, read)
	}
	if !bytes.Contains(read.Data, []byte(`"source":"manual"`)) {
		t.Fatalf("expected default manual source in tree payload: %s", string(read.Data))
	}
}

func TestSQLiteSharedServerTreeAllowsExplicitPlatformHeader(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header string
		source string
	}{
		{name: "vola header", header: "X-Vola-Platform", source: "kimi"},
		{name: "legacy header", header: "X-NeuDrive-Platform", source: "perplexity"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts, _, adminToken, _, _ := newTestHTTPServer(t)
			path := "/api/tree/notes/" + tc.source + "-platform-header.md"
			req, err := http.NewRequest(http.MethodPut, ts.URL+path, bytes.NewReader([]byte(`{"content":"header sourced","mime_type":"text/markdown"}`)))
			if err != nil {
				t.Fatalf("NewRequest: %v", err)
			}
			req.Header.Set("Authorization", "Bearer "+adminToken)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(tc.header, tc.source)

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("Do: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				body, _ := io.ReadAll(resp.Body)
				t.Fatalf("write file failed: status=%d body=%s", resp.StatusCode, string(body))
			}

			status, read := doJSON(t, http.MethodGet, ts.URL+path, adminToken, nil)
			if status != http.StatusOK || !read.OK {
				t.Fatalf("read file failed: status=%d body=%+v", status, read)
			}
			expected := []byte(`"source":"` + tc.source + `"`)
			if !bytes.Contains(read.Data, expected) {
				t.Fatalf("expected %s source in tree payload: %s", tc.source, string(read.Data))
			}
		})
	}
}

func TestSQLiteSharedServerImportSkillsJSONTracksPlatformSource(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}

	body := []byte(`{"skills":[{"path":"platform-demo/SKILL.md","content":"# Platform Demo\n","content_type":"text/markdown"}]}`)
	status, env := doJSON(t, http.MethodPost, ts.URL+"/api/import/skills?platform=claude-web", adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("import skills json failed: status=%d body=%+v", status, env)
	}

	entry, err := store.Read(ctx, user.ID, "/skills/platform-demo/SKILL.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read SKILL.md: %v", err)
	}
	if entry.Metadata["source_platform"] != "claude-web" {
		t.Fatalf("expected source_platform=claude-web, got %+v", entry.Metadata)
	}
}

func TestSQLiteSharedServerImportSkillsJSONAllowsExplicitSourcePlatform(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}

	body := []byte(`{"source_platform":"perplexity","skills":[{"path":"explicit-platform/SKILL.md","content":"# Explicit Platform\n","content_type":"text/markdown"}]}`)
	status, env := doJSON(t, http.MethodPost, ts.URL+"/api/import/skills", adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("import skills json failed: status=%d body=%+v", status, env)
	}

	entry, err := store.Read(ctx, user.ID, "/skills/explicit-platform/SKILL.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read SKILL.md: %v", err)
	}
	if entry.Metadata["source_platform"] != "perplexity" {
		t.Fatalf("expected source_platform=perplexity, got %+v", entry.Metadata)
	}
}

func TestSQLiteSharedServerAgentTreeDefaultsSourceToAgent(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)

	status, wrote := doJSON(t, http.MethodPut, ts.URL+"/agent/tree/notes/agent-source.md", adminToken, []byte(`{"content":"agent note","content_type":"text/markdown"}`))
	if status != http.StatusOK || !wrote.OK {
		t.Fatalf("agent tree write failed: status=%d body=%+v", status, wrote)
	}

	status, read := doJSON(t, http.MethodGet, ts.URL+"/api/tree/notes/agent-source.md", adminToken, nil)
	if status != http.StatusOK || !read.OK {
		t.Fatalf("read file failed: status=%d body=%+v", status, read)
	}
	if !bytes.Contains(read.Data, []byte(`"source":"agent"`)) {
		t.Fatalf("expected agent source in tree payload: %s", string(read.Data))
	}
}

func TestSQLiteSharedServerAgentTreePrefersPlatformTokenSource(t *testing.T) {
	ts, store, _, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	codexToken, err := store.CreateToken(ctx, user.ID, "local platform codex", []string{models.ScopeReadTree, models.ScopeWriteTree}, models.TrustLevelWork, time.Hour)
	if err != nil {
		t.Fatalf("CreateToken codex: %v", err)
	}

	status, wrote := doJSON(t, http.MethodPut, ts.URL+"/agent/tree/notes/agent-platform-source.md", codexToken.Token, []byte(`{"content":"agent note","content_type":"text/markdown"}`))
	if status != http.StatusOK || !wrote.OK {
		t.Fatalf("agent tree write failed: status=%d body=%+v", status, wrote)
	}

	entry, err := store.Read(ctx, user.ID, "/notes/agent-platform-source.md", models.TrustLevelFull)
	if err != nil {
		t.Fatalf("Read agent-platform-source.md: %v", err)
	}
	if services.EntrySourceFromMetadata(entry.Metadata) != "codex" {
		t.Fatalf("expected codex source, got %+v", entry.Metadata)
	}
}

func TestSQLiteSharedServerAgentCreateProjectUsesAgentSource(t *testing.T) {
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}

	status, env := doJSON(t, http.MethodPost, ts.URL+"/agent/projects", adminToken, []byte(`{"name":"agent-created"}`))
	if status != http.StatusCreated || !env.OK {
		t.Fatalf("agent create project failed: status=%d body=%+v", status, env)
	}

	entry, err := store.Read(ctx, user.ID, "/projects/agent-created/context.md", models.TrustLevelWork)
	if err != nil {
		t.Fatalf("Read project context: %v", err)
	}
	if services.EntrySourceFromMetadata(entry.Metadata) != "agent" {
		t.Fatalf("expected agent source, got %+v", entry.Metadata)
	}
}

func TestSQLiteSharedServerMCPSessionTracksPlatformSource(t *testing.T) {
	ts, store, _, _, _ := newTestHTTPServer(t)
	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	token, err := store.CreateToken(ctx, user.ID, "mcp-test", []string{models.ScopeAdmin}, models.TrustLevelFull, time.Hour)
	if err != nil {
		t.Fatalf("CreateToken mcp-test: %v", err)
	}

	initReq, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"codex-mcp-client","title":"Codex","version":"0.118.0"}}}`))
	if err != nil {
		t.Fatalf("NewRequest initialize: %v", err)
	}
	initReq.Header.Set("Authorization", "Bearer "+token.Token)
	initReq.Header.Set("Content-Type", "application/json")
	initResp, err := http.DefaultClient.Do(initReq)
	if err != nil {
		t.Fatalf("initialize request failed: %v", err)
	}
	defer initResp.Body.Close()
	if initResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(initResp.Body)
		t.Fatalf("initialize status=%d body=%s", initResp.StatusCode, string(body))
	}
	sessionID := initResp.Header.Get("Mcp-Session-Id")
	if strings.TrimSpace(sessionID) == "" {
		t.Fatalf("expected Mcp-Session-Id header")
	}

	writeReq, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"write_file","arguments":{"path":"/notes/mcp-session-source.md","content":"hello from mcp"}}}`))
	if err != nil {
		t.Fatalf("NewRequest write_file: %v", err)
	}
	writeReq.Header.Set("Authorization", "Bearer "+token.Token)
	writeReq.Header.Set("Content-Type", "application/json")
	writeReq.Header.Set("Mcp-Session-Id", sessionID)
	writeResp, err := http.DefaultClient.Do(writeReq)
	if err != nil {
		t.Fatalf("write_file request failed: %v", err)
	}
	defer writeResp.Body.Close()
	if writeResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(writeResp.Body)
		t.Fatalf("write_file status=%d body=%s", writeResp.StatusCode, string(body))
	}

	status, read := doJSON(t, http.MethodGet, ts.URL+"/api/tree/notes/mcp-session-source.md", token.Token, nil)
	if status != http.StatusOK || !read.OK {
		t.Fatalf("read file failed: status=%d body=%+v", status, read)
	}
	if !bytes.Contains(read.Data, []byte(`"source":"codex"`)) {
		t.Fatalf("expected codex source in tree payload: %s", string(read.Data))
	}
}

func TestSQLiteSharedServerLocalLibraryScanAndImport(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	root := t.TempDir()
	projectDir := filepath.Join(root, "demo-app")
	docsDir := filepath.Join(projectDir, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatalf("mkdir docs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "package.json"), []byte(`{"name":"demo-app"}`), 0o644); err != nil {
		t.Fatalf("write package.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "README.md"), []byte("# Demo App\n\nA small app.\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	if err := os.WriteFile(filepath.Join(docsDir, "deploy-guide.md"), []byte("# Docker 部署指南\n\nUse Docker Compose for release.\n"), 0o644); err != nil {
		t.Fatalf("write deploy guide: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "账号信息.md"), []byte("# secret\n\npassword=demo\n"), 0o644); err != nil {
		t.Fatalf("write sensitive doc: %v", err)
	}

	body, _ := json.Marshal(map[string]interface{}{
		"roots":        []string{root},
		"max_markdown": 20,
		"max_projects": 20,
	})
	status, scanned := doJSON(t, http.MethodPost, ts.URL+"/api/local/library/scan", adminToken, body)
	if status != http.StatusOK || !scanned.OK {
		t.Fatalf("scan failed: status=%d body=%+v", status, scanned)
	}
	var scan localLibraryScanResponse
	if err := json.Unmarshal(scanned.Data, &scan); err != nil {
		t.Fatalf("unmarshal scan: %v", err)
	}
	if scan.Stats.RootsScanned != 1 {
		t.Fatalf("roots scanned = %d, want 1", scan.Stats.RootsScanned)
	}
	if scan.Stats.MarkdownFound != 3 {
		t.Fatalf("markdown found = %d, want 3", scan.Stats.MarkdownFound)
	}
	if scan.Stats.SensitiveFiles != 1 {
		t.Fatalf("sensitive files = %d, want 1", scan.Stats.SensitiveFiles)
	}
	if len(scan.Projects) == 0 || scan.Projects[0].Name != "demo-app" {
		t.Fatalf("expected demo-app project candidate, got %+v", scan.Projects)
	}
	foundGuide := false
	for _, doc := range scan.Markdown {
		if strings.Contains(doc.Path, "deploy-guide.md") && doc.GenericCandidate {
			foundGuide = true
		}
	}
	if !foundGuide {
		t.Fatalf("expected generic deploy guide in markdown results: %+v", scan.Markdown)
	}

	status, imported := doJSON(t, http.MethodPost, ts.URL+"/api/local/library/import", adminToken, body)
	if status != http.StatusOK || !imported.OK {
		t.Fatalf("import failed: status=%d body=%+v", status, imported)
	}
	var importResp localLibraryImportResponse
	if err := json.Unmarshal(imported.Data, &importResp); err != nil {
		t.Fatalf("unmarshal import: %v", err)
	}
	if importResp.ProjectName != localLibraryProjectName {
		t.Fatalf("project name = %q, want %q", importResp.ProjectName, localLibraryProjectName)
	}

	status, contextFile := doJSON(t, http.MethodGet, ts.URL+"/api/tree/projects/local-knowledge-index/context.md", adminToken, nil)
	if status != http.StatusOK || !contextFile.OK {
		t.Fatalf("read context failed: status=%d body=%+v", status, contextFile)
	}
	if !bytes.Contains(contextFile.Data, []byte("demo-app")) || !bytes.Contains(contextFile.Data, []byte("deploy-guide.md")) {
		t.Fatalf("context index missing expected entries: %s", string(contextFile.Data))
	}

	status, jsonFile := doJSON(t, http.MethodGet, ts.URL+"/api/tree/projects/local-knowledge-index/index.json", adminToken, nil)
	if status != http.StatusOK || !jsonFile.OK {
		t.Fatalf("read index json failed: status=%d body=%+v", status, jsonFile)
	}
	if !bytes.Contains(jsonFile.Data, []byte("local_library_scan")) && !bytes.Contains(jsonFile.Data, []byte("vola.local_library_scan/v1")) {
		t.Fatalf("index json missing scan marker: %s", string(jsonFile.Data))
	}
}

func TestSQLiteSharedServerLocalLibraryTrackedRoots(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	if err := services.NewLocalContextService().SaveIndex(context.Background(), "stale-before-root-change", []services.LocalContextDocument{{
		Path:    "/tmp/stale-before-root-change.md",
		Title:   "Stale",
		Excerpt: "stale authorization marker",
	}}); err != nil {
		t.Fatalf("seed stale local context index: %v", err)
	}
	projectDir := filepath.Join(t.TempDir(), "tracked-app")
	docsDir := filepath.Join(projectDir, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatalf("mkdir docs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "package.json"), []byte(`{"name":"tracked-app"}`), 0o644); err != nil {
		t.Fatalf("write package.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "README.md"), []byte("# Tracked App\n\nOverview.\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	if err := os.WriteFile(filepath.Join(docsDir, "release.md"), []byte("# Release Notes\n\nVola keeps this path for Codex.\n"), 0o644); err != nil {
		t.Fatalf("write release notes: %v", err)
	}

	body, _ := json.Marshal(map[string]interface{}{
		"roots": []map[string]interface{}{
			{
				"path":  projectDir,
				"label": "Tracked App",
			},
		},
	})
	status, saved := doJSON(t, http.MethodPut, ts.URL+"/api/local/library/roots", adminToken, body)
	if status != http.StatusOK || !saved.OK {
		t.Fatalf("save tracked roots failed: status=%d body=%+v", status, saved)
	}
	var savedResp localLibraryTrackedRootsResponse
	if err := json.Unmarshal(saved.Data, &savedResp); err != nil {
		t.Fatalf("decode tracked roots save response: %v", err)
	}
	if len(savedResp.Roots) != 1 || savedResp.Roots[0].Path != projectDir || !savedResp.Roots[0].Exists {
		t.Fatalf("unexpected tracked roots save response: %+v", savedResp)
	}
	staleResults, staleTaskID, err := services.NewLocalContextService().Search(context.Background(), services.LocalContextSearchRequest{Query: "stale authorization marker"})
	if err != nil || len(staleResults) != 0 || staleTaskID != "" {
		t.Fatalf("root update did not revoke stale local context index: taskID=%q results=%+v err=%v", staleTaskID, staleResults, err)
	}

	status, scanned := doJSON(t, http.MethodPost, ts.URL+"/api/local/library/scan", adminToken, []byte(`{}`))
	if status != http.StatusOK || !scanned.OK {
		t.Fatalf("scan with tracked roots failed: status=%d body=%+v", status, scanned)
	}
	var scan localLibraryScanResponse
	if err := json.Unmarshal(scanned.Data, &scan); err != nil {
		t.Fatalf("decode scan response: %v", err)
	}
	if scan.Stats.RootsRequested != 1 || scan.Stats.RootsScanned != 1 {
		t.Fatalf("unexpected scan stats: %+v", scan.Stats)
	}
	if len(scan.Roots) != 1 || scan.Roots[0].Path != projectDir {
		t.Fatalf("scan used wrong root set: %+v", scan.Roots)
	}
	if scan.Stats.MarkdownFound != 2 {
		t.Fatalf("markdown found = %d, want 2", scan.Stats.MarkdownFound)
	}

	status, listed := doJSON(t, http.MethodGet, ts.URL+"/api/local/library/roots", adminToken, nil)
	if status != http.StatusOK || !listed.OK {
		t.Fatalf("list tracked roots failed: status=%d body=%+v", status, listed)
	}
	var listedResp localLibraryTrackedRootsResponse
	if err := json.Unmarshal(listed.Data, &listedResp); err != nil {
		t.Fatalf("decode tracked roots list response: %v", err)
	}
	if len(listedResp.Roots) != 1 || listedResp.Roots[0].LastScannedAt == "" || listedResp.Roots[0].LastMarkdown != 2 {
		t.Fatalf("tracked roots scan stats not updated: %+v", listedResp)
	}

	status, trackedFile := doJSON(t, http.MethodGet, ts.URL+"/api/tree/projects/local-knowledge-index/tracked-roots.json", adminToken, nil)
	if status != http.StatusOK || !trackedFile.OK {
		t.Fatalf("read tracked roots file failed: status=%d body=%+v", status, trackedFile)
	}
	if !bytes.Contains(trackedFile.Data, []byte(projectDir)) {
		t.Fatalf("tracked roots file missing saved path: %s", string(trackedFile.Data))
	}
	if !bytes.Contains(trackedFile.Data, []byte(`"sync_scope":"local_only"`)) {
		t.Fatalf("tracked roots authorization must be device-local: %s", string(trackedFile.Data))
	}
}

func TestSQLiteSharedServerLocalLibraryScanLimitsWarnings(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	root := t.TempDir()
	projectDir := filepath.Join(root, "large-notes")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "package.json"), []byte(`{"name":"large-notes"}`), 0o644); err != nil {
		t.Fatalf("write package.json: %v", err)
	}
	for index := 0; index < 6; index++ {
		path := filepath.Join(projectDir, fmt.Sprintf("note-%02d.md", index))
		if err := os.WriteFile(path, []byte(fmt.Sprintf("# Note %02d\n\nContext.\n", index)), 0o644); err != nil {
			t.Fatalf("write note: %v", err)
		}
	}

	body, _ := json.Marshal(map[string]interface{}{
		"roots":        []string{root},
		"max_markdown": 3,
		"max_projects": 3,
	})
	status, scanned := doJSON(t, http.MethodPost, ts.URL+"/api/local/library/scan", adminToken, body)
	if status != http.StatusOK || !scanned.OK {
		t.Fatalf("scan failed: status=%d body=%+v", status, scanned)
	}
	var scan localLibraryScanResponse
	if err := json.Unmarshal(scanned.Data, &scan); err != nil {
		t.Fatalf("unmarshal scan: %v", err)
	}
	if scan.Stats.MarkdownFound != 6 || scan.Stats.MarkdownShown != 3 || len(scan.Markdown) != 3 {
		t.Fatalf("unexpected limited scan stats: %+v markdown=%d", scan.Stats, len(scan.Markdown))
	}
	warnings := strings.Join(scan.Warnings, "\n")
	if !strings.Contains(warnings, "Found 6 Markdown files; showing 3") {
		t.Fatalf("expected limit warning, got %+v", scan.Warnings)
	}
}

func TestSQLiteSharedServerLocalDocumentLibraryUploadSharing(t *testing.T) {
	t.Setenv(runtimecfg.ConfigEnv, filepath.Join(t.TempDir(), "config.json"))
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	root := t.TempDir()
	projectDir := filepath.Join(root, "notes-app")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	hasGit := false
	if _, err := exec.LookPath("git"); err == nil {
		hasGit = true
		runGitTestCommand(t, projectDir, "init")
		runGitTestCommand(t, projectDir, "config", "user.email", "test@example.com")
		runGitTestCommand(t, projectDir, "config", "user.name", "Vola Test")
	}
	if err := os.WriteFile(filepath.Join(projectDir, "go.mod"), []byte("module notes-app\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	if hasGit {
		runGitTestCommand(t, projectDir, "add", "go.mod")
		runGitTestCommand(t, projectDir, "commit", "-m", "initial")
	}
	sourcePath := filepath.Join(projectDir, "agent-notes.md")
	if err := os.WriteFile(sourcePath, []byte("# Agent Notes\n\nUse Vola to keep Markdown paths available across machines.\n"), 0o644); err != nil {
		t.Fatalf("write markdown: %v", err)
	}

	status, teamResp := doJSON(t, http.MethodPost, ts.URL+"/api/teams", adminToken, []byte(`{
		"slug": "docs-team",
		"name": "Docs Team"
	}`))
	if status != http.StatusCreated || !teamResp.OK {
		t.Fatalf("create team failed: status=%d body=%+v", status, teamResp)
	}
	var teamPayload struct {
		Team models.Team `json:"team"`
	}
	if err := json.Unmarshal(teamResp.Data, &teamPayload); err != nil {
		t.Fatalf("decode team: %v", err)
	}

	body, _ := json.Marshal(map[string]interface{}{
		"paths":               []string{sourcePath},
		"share_to_team":       true,
		"team_id":             teamPayload.Team.ID.String(),
		"create_public_share": true,
		"share_title":         "Agent notes",
	})
	status, uploaded := doJSON(t, http.MethodPost, ts.URL+"/api/local/library/upload", adminToken, body)
	if status != http.StatusOK || !uploaded.OK {
		t.Fatalf("upload failed: status=%d body=%+v", status, uploaded)
	}
	var uploadResp localLibraryUploadResponse
	if err := json.Unmarshal(uploaded.Data, &uploadResp); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	if len(uploadResp.Files) != 1 || uploadResp.IndexPath == "" || uploadResp.EvolutionPath == "" {
		t.Fatalf("unexpected upload response: %+v", uploadResp)
	}
	if len(uploadResp.Files[0].SHA256) != 64 {
		t.Fatalf("uploaded document is missing SHA-256 provenance: %+v", uploadResp.Files[0])
	}
	if hasGit {
		if !sameGitTestPath(uploadResp.Files[0].GitRoot, projectDir) || uploadResp.Files[0].GitRelativePath != "agent-notes.md" {
			t.Fatalf("expected uploaded file git metadata: %+v", uploadResp.Files[0])
		}
		if uploadResp.Files[0].GitTracked || uploadResp.Files[0].GitStaged || uploadResp.Files[0].GitIgnored {
			t.Fatalf("new uploaded markdown should be untracked and unstaged: %+v", uploadResp.Files[0])
		}
	}
	if uploadResp.WikiRootPath == "" || uploadResp.WikiIndexPath == "" || uploadResp.WikiLogPath == "" || uploadResp.WikiReadmePath == "" {
		t.Fatalf("expected wiki output paths in upload response: %+v", uploadResp)
	}
	if uploadResp.Files[0].IndexSourcePath == "" || uploadResp.Files[0].IndexDocPath == "" {
		t.Fatalf("expected wiki source paths in uploaded file: %+v", uploadResp.Files[0])
	}
	if uploadResp.Files[0].TeamPath == "" || uploadResp.TeamRoot != localDocumentTeamRoot {
		t.Fatalf("expected team document path in upload response: %+v", uploadResp)
	}
	if uploadResp.PublicShare == nil || uploadResp.PublicShare.ID == "" {
		t.Fatalf("expected public share response: %+v", uploadResp.PublicShare)
	}

	status, personalIndex := doJSON(t, http.MethodGet, ts.URL+"/api/tree/projects/private-doc-library/index.md", adminToken, nil)
	if status != http.StatusOK || !personalIndex.OK {
		t.Fatalf("read personal index failed: status=%d body=%+v", status, personalIndex)
	}
	if !bytes.Contains(personalIndex.Data, []byte("Agent Notes")) || !bytes.Contains(personalIndex.Data, []byte(sourcePath)) {
		t.Fatalf("personal index missing uploaded document: %s", string(personalIndex.Data))
	}
	if hasGit && !bytes.Contains(personalIndex.Data, []byte("Untracked in project Git")) {
		t.Fatalf("personal index missing git state: %s", string(personalIndex.Data))
	}

	ctx := context.Background()
	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	sourceEntry, err := store.Read(ctx, user.ID, uploadResp.Files[0].HubPath, models.TrustLevelFull)
	if err != nil {
		t.Fatalf("Read uploaded source entry: %v", err)
	}
	if sourceEntry.Metadata["exclude_from_git"] != true || sourceEntry.Metadata["sync_channel"] != "vola-cloud" {
		t.Fatalf("uploaded source metadata missing sync boundary: %+v", sourceEntry.Metadata)
	}
	if strings.TrimSpace(fmt.Sprint(sourceEntry.Metadata["source_device_id"])) == "" || sourceEntry.Metadata["checksum"] != "sha256:"+uploadResp.Files[0].SHA256 {
		t.Fatalf("uploaded source metadata missing device or checksum provenance: %+v", sourceEntry.Metadata)
	}
	if hasGit {
		if sourceEntry.Metadata["git_relative_path"] != "agent-notes.md" || sourceEntry.Metadata["git_tracked"] != false {
			t.Fatalf("uploaded source metadata missing git state: %+v", sourceEntry.Metadata)
		}
	}

	status, teamIndex := doJSON(t, http.MethodGet, ts.URL+"/api/teams/"+teamPayload.Team.ID.String()+"/tree/team/documents/index.md", adminToken, nil)
	if status != http.StatusOK || !teamIndex.OK {
		t.Fatalf("read team index failed: status=%d body=%+v", status, teamIndex)
	}
	if !bytes.Contains(teamIndex.Data, []byte("Agent Notes")) {
		t.Fatalf("team index missing uploaded document: %s", string(teamIndex.Data))
	}

	status, wikiIndex := doJSON(t, http.MethodGet, ts.URL+"/api/tree"+uploadResp.WikiIndexPath, adminToken, nil)
	if status != http.StatusOK || !wikiIndex.OK {
		t.Fatalf("read wiki index failed: status=%d body=%+v", status, wikiIndex)
	}
	if !bytes.Contains(wikiIndex.Data, []byte("Document Library Index")) || !bytes.Contains(wikiIndex.Data, []byte("[[Agent Notes]]")) {
		t.Fatalf("wiki index missing expected content: %s", string(wikiIndex.Data))
	}

	status, wikiLog := doJSON(t, http.MethodGet, ts.URL+"/api/tree"+uploadResp.WikiLogPath, adminToken, nil)
	if status != http.StatusOK || !wikiLog.OK {
		t.Fatalf("read wiki log failed: status=%d body=%+v", status, wikiLog)
	}
	if !bytes.Contains(wikiLog.Data, []byte("Document Library Log")) || !bytes.Contains(wikiLog.Data, []byte("Imported 1 Markdown files.")) {
		t.Fatalf("wiki log missing expected content: %s", string(wikiLog.Data))
	}

	status, wikiSource := doJSON(t, http.MethodGet, ts.URL+"/api/tree"+uploadResp.Files[0].IndexSourcePath, adminToken, nil)
	if status != http.StatusOK || !wikiSource.OK {
		t.Fatalf("read wiki source doc failed: status=%d body=%+v", status, wikiSource)
	}
	if !bytes.Contains(wikiSource.Data, []byte("Original path")) || !bytes.Contains(wikiSource.Data, []byte(sourcePath)) {
		t.Fatalf("wiki source doc missing original path: %s", string(wikiSource.Data))
	}
	if hasGit && !bytes.Contains(wikiSource.Data, []byte("Git state when saved")) {
		t.Fatalf("wiki source doc missing git state: %s", string(wikiSource.Data))
	}

	shareURL, err := url.Parse(uploadResp.PublicShare.URL)
	if err != nil {
		t.Fatalf("parse public share URL: %v", err)
	}
	status, publicShare := doJSON(t, http.MethodGet, ts.URL+shareURL.Path, "", nil)
	if status != http.StatusOK || !publicShare.OK {
		t.Fatalf("read public share failed: status=%d body=%+v", status, publicShare)
	}
	if !bytes.Contains(publicShare.Data, []byte("Agent Notes")) || !bytes.Contains(publicShare.Data, []byte("available across machines")) {
		t.Fatalf("public share missing content: %s", string(publicShare.Data))
	}
	if bytes.Contains(publicShare.Data, []byte(sourcePath)) {
		t.Fatalf("public share leaked local source path: %s", string(publicShare.Data))
	}
}

func doJSON(t *testing.T, method, url, token string, body []byte) (int, testEnvelope) {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	var env testEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return resp.StatusCode, env
}

func doAuthJSON(t *testing.T, method, url string, body []byte) (int, models.AuthResponse) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	var authResp models.AuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&authResp); err != nil {
		t.Fatalf("decode auth response: %v", err)
	}
	return resp.StatusCode, authResp
}

func doRaw(t *testing.T, method, url, token string, body []byte) (int, []byte, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read raw response: %v", err)
	}
	return resp.StatusCode, data, resp.Header.Get("Content-Type")
}

func newFakeGitHubServer(t *testing.T, states map[string]fakeGitHubTokenState) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		state, ok := states[authHeader]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"bad credentials"}`))
			return
		}
		switch r.URL.Path {
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"login": state.login,
			})
		case "/repos/acme/demo":
			permissions := map[string]bool{
				"admin": state.permission == "admin",
				"push":  state.permission == "admin" || state.permission == "write",
				"pull":  state.permission == "admin" || state.permission == "write" || state.permission == "read",
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"full_name":   state.fullName,
				"permissions": permissions,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"not found"}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

type fakeGitHubAppOAuthState struct {
	mu              sync.Mutex
	login           string
	permission      string
	repoExists      bool
	createForbidden bool
	createCount     int
}

func (s *fakeGitHubAppOAuthState) createCountValue() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createCount
}

func (s *fakeGitHubAppOAuthState) permissionFlags() map[string]bool {
	permission := strings.TrimSpace(s.permission)
	if permission == "" {
		permission = "write"
	}
	return map[string]bool{
		"admin": permission == "admin",
		"push":  permission == "admin" || permission == "write",
		"pull":  permission == "admin" || permission == "write" || permission == "read",
	}
}

func connectGitHubAppUserForTest(t *testing.T, baseURL, token string) {
	t.Helper()
	status, started := doJSON(t, http.MethodPost, baseURL+"/api/git-mirror/github-app/browser/start", token, []byte(`{"return_to":"/sync-backup"}`))
	if status != http.StatusOK || !started.OK {
		t.Fatalf("start github app browser flow failed: status=%d body=%+v", status, started)
	}
	var payload struct {
		AuthorizationURL string `json:"authorization_url"`
	}
	if err := json.Unmarshal(started.Data, &payload); err != nil {
		t.Fatalf("unmarshal browser start: %v", err)
	}
	parsed, err := url.Parse(payload.AuthorizationURL)
	if err != nil {
		t.Fatalf("parse authorization url: %v", err)
	}
	state := parsed.Query().Get("state")
	if state == "" {
		t.Fatalf("authorization URL missing state: %s", payload.AuthorizationURL)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(baseURL + "/api/git-mirror/github-app/callback?code=test-code&state=" + url.QueryEscape(state))
	if err != nil {
		t.Fatalf("callback request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("callback status = %d body=%s", resp.StatusCode, string(body))
	}
}

func newFakeGitHubAppOAuthServer(t *testing.T, state *fakeGitHubAppOAuthState) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		login := strings.TrimSpace(state.login)
		if login == "" {
			login = "octocat"
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":             "ghu_access",
				"refresh_token":            "ghu_refresh_next",
				"expires_in":               3600,
				"refresh_token_expires_in": 7200,
				"token_type":               "bearer",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"login": login})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/"+login+"/vola-backup":
			state.mu.Lock()
			exists := state.repoExists
			permissions := state.permissionFlags()
			state.mu.Unlock()
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"not found"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"name":           "vola-backup",
				"full_name":      login + "/vola-backup",
				"default_branch": "main",
				"clone_url":      "https://github.com/" + login + "/vola-backup.git",
				"permissions":    permissions,
				"owner": map[string]any{
					"login": login,
					"type":  "User",
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/user/repos":
			state.mu.Lock()
			createForbidden := state.createForbidden
			state.mu.Unlock()
			if createForbidden {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"message":"Resource not accessible by integration","documentation_url":"https://docs.github.com/rest/repos/repos#create-a-repository-for-the-authenticated-user","status":"403"}`))
				return
			}
			var body struct {
				Name    string `json:"name"`
				Private bool   `json:"private"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Name != "vola-backup" || !body.Private {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"message":"unexpected repo create request"}`))
				return
			}
			state.mu.Lock()
			state.repoExists = true
			state.createCount++
			permissions := state.permissionFlags()
			state.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"name":           "vola-backup",
				"full_name":      login + "/vola-backup",
				"default_branch": "main",
				"clone_url":      "https://github.com/" + login + "/vola-backup.git",
				"permissions":    permissions,
				"owner": map[string]any{
					"login": login,
					"type":  "User",
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"not found"}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func doMultipartForm(t *testing.T, method, url, token, fieldName, filename string, payload []byte, fields map[string]string) (int, testEnvelope) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("WriteField %s: %v", key, err)
		}
	}
	part, err := writer.CreateFormFile(fieldName, filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := io.Copy(part, bytes.NewReader(payload)); err != nil {
		t.Fatalf("Write multipart payload: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close multipart writer: %v", err)
	}

	req, err := http.NewRequest(method, url, &body)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	var env testEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("decode multipart response: %v", err)
	}
	return resp.StatusCode, env
}

func TestAgentScratchAndEphemeralTokenEndpoints(t *testing.T) {
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	defer ts.Close()

	status, scratch := doJSON(t, http.MethodPost, ts.URL+"/agent/memory/scratch", adminToken, []byte(`{"content":"agent scratch note","title":"note"}`))
	if status != http.StatusCreated || !scratch.OK {
		t.Fatalf("POST /agent/memory/scratch failed: status=%d body=%+v", status, scratch)
	}
	for _, expected := range []string{`"imported_count":1`, `memory/scratch/`} {
		if !bytes.Contains(scratch.Data, []byte(expected)) {
			t.Fatalf("expected %q in scratch response: %s", expected, string(scratch.Data))
		}
	}

	status, syncToken := doJSON(t, http.MethodPost, ts.URL+"/agent/tokens/ephemeral", adminToken, []byte(`{"kind":"sync","purpose":"backup","access":"both","ttl_minutes":30}`))
	if status != http.StatusCreated || !syncToken.OK {
		t.Fatalf("POST /agent/tokens/ephemeral sync failed: status=%d body=%+v", status, syncToken)
	}
	for _, expected := range []string{`"token":"`, `"read:bundle"`, `"write:bundle"`} {
		if !bytes.Contains(syncToken.Data, []byte(expected)) {
			t.Fatalf("expected %q in sync token response: %s", expected, string(syncToken.Data))
		}
	}

	status, uploadToken := doJSON(t, http.MethodPost, ts.URL+"/agent/tokens/ephemeral", adminToken, []byte(`{"kind":"skills-upload","purpose":"skills","platform":"claude-web","ttl_minutes":30}`))
	if status != http.StatusCreated || !uploadToken.OK {
		t.Fatalf("POST /agent/tokens/ephemeral skills-upload failed: status=%d body=%+v", status, uploadToken)
	}
	for _, expected := range []string{`"upload_url":"`, `"browser_upload_url":"`, `"connectivity_probe_url":"`, `"write:skills"`} {
		if !bytes.Contains(uploadToken.Data, []byte(expected)) {
			t.Fatalf("expected %q in skills upload token response: %s", expected, string(uploadToken.Data))
		}
	}
}

func TestSseTriggeredSkillSilentAutoSync(t *testing.T) {
	// 1. 初始化临时的 config.json 路径和 HOME 环境变量
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.json")
	t.Setenv(runtimecfg.ConfigEnv, configPath)
	t.Setenv("HOME", tempDir)

	// 2. 初始化完整的后台基础设施
	ctx := context.Background()
	store, err := sqlitestorage.Open(filepath.Join(tempDir, "local.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	user, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}

	fileTreeSvc := services.NewFileTreeServiceWithRepo(sqlitestorage.NewFileTreeRepo(store))
	teamSvc := services.NewTeamServiceWithRepo(sqlitestorage.NewTeamRepo(store))

	// 3. 构造极简 Server 实例
	s := &Server{
		LocalOwnerID:    user.ID,
		TeamService:     teamSvc,
		FileTreeService: fileTreeSvc,
	}

	// 4. 创建一个团队，并把用户加入进去成为 Owner 角色
	team, err := teamSvc.Create(ctx, user.ID, models.CreateTeamRequest{
		Name: "Test SSE Sync Team",
		Slug: "sse-sync-team",
	})
	if err != nil {
		t.Fatalf("CreateTeam: %v", err)
	}

	// 5. 模拟团队 Skills 的目录结构并写入一个 Skill 资产包
	teamSkillDir := fmt.Sprintf("/skills/teams/%s/skills/my-test-skill", team.ID)
	_, err = store.WriteEntry(ctx, team.HubUserID, teamSkillDir+"/SKILL.md", "# My Cool Skill\n", "text/markdown", models.FileTreeWriteOptions{Kind: "skill_file"})
	if err != nil {
		t.Fatalf("Write team skill: %v", err)
	}

	// 6. 初始化订阅文件，指定将该团队 Skill 同步到本地
	personalSkillDir := "/skills/personal-copy"
	subDoc := teamSkillSubscriptionsDocument{
		Version: "vola.team-skill-subscriptions/v1",
		Subscriptions: []teamSkillSubscription{
			{
				TeamID:     team.ID.String(),
				SourcePath: teamSkillDir,
				TargetPath: personalSkillDir,
			},
		},
	}
	subDocData, _ := json.Marshal(subDoc)
	_, err = store.WriteEntry(ctx, user.ID, "/settings/team-skill-subscriptions.json", string(subDocData), "application/json", models.FileTreeWriteOptions{})
	if err != nil {
		t.Fatalf("Write subscriptions: %v", err)
	}

	// 6.5. 初始化派发关系文件，说明将该团队技能分配给 claude-code
	assignDoc := skillAssignmentsDocument{
		Version: "vola.skill-assignments/v1",
		Assignments: []skillAgentAssignment{
			{
				AgentID:    "claude-code",
				SkillPaths: []string{teamSkillDir},
			},
		},
	}
	assignDocData, _ := json.Marshal(assignDoc)
	_, err = store.WriteEntry(ctx, team.HubUserID, skillAssignmentsPath, string(assignDocData), "application/json", models.FileTreeWriteOptions{})
	if err != nil {
		t.Fatalf("Write assignments: %v", err)
	}

	// 7. 模拟当前有本地连接的配置（必须是支持自动更新的 claude-code）
	cliConf := &runtimecfg.CLIConfig{
		Version:        1,
		CurrentProfile: "default",
		Profiles: map[string]runtimecfg.SyncProfile{
			"default": {
				ActiveTeamID: team.ID.String(),
			},
		},
		Local: runtimecfg.LocalConfig{
			Connections: map[string]runtimecfg.LocalConnection{
				"claude-code": {
					Transport: "http",
				},
			},
		},
	}
	cliConfBytes, _ := json.Marshal(cliConf)
	_ = os.WriteFile(configPath, cliConfBytes, 0644)

	// 8. 手动调用 s.handleSseEvent，发送 skill_update 消息
	s.handleSseEvent(ctx, team.ID.String(), "skill_update")

	// 9. 因为 handleSseEvent 中的自动同步是异步的，我们在测试中等待它执行完成
	time.Sleep(2500 * time.Millisecond)

	// 10. 验证本地物理目标目录里，是否已经自动生成了同步后的 SKILL.md
	// 本地路径是 root + rel => ~/.claude/skills + sse-sync-team--teams--{team_id}--skills--my-test-skill
	normalizedSkillDirName := "sse-sync-team--teams-" + team.ID.String() + "-skills-my-test-skill"
	expectedPhysicalPath := filepath.Join(tempDir, ".claude", "skills", normalizedSkillDirName, "SKILL.md")

	content, err := os.ReadFile(expectedPhysicalPath)
	if err != nil {
		t.Fatalf("Auto sync failed: physical local file not found: %v", err)
	}
	if string(content) != "# My Cool Skill\n" {
		t.Errorf("expected auto synced content '# My Cool Skill\n', got %q", string(content))
	}
}

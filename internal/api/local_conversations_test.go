package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agi-bar/vola/internal/models"
	"github.com/agi-bar/vola/internal/services"
	sqlitestorage "github.com/agi-bar/vola/internal/storage/sqlite"
)

func TestLocalConversationDiscoveryIndexesWithoutHubWrite(t *testing.T) {
	home := t.TempDir()
	workspace := filepath.Join(home, "workspace", "vola")
	if err := os.MkdirAll(filepath.Join(workspace, "docs"), 0o755); err != nil {
		t.Fatalf("mkdir workspace: %v", err)
	}
	artifactPath := filepath.Join(workspace, "docs", "decision.md")
	if err := os.WriteFile(artifactPath, []byte("# Decision\n"), 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	writeClaudeDashboardFixtureFile(t, filepath.Join(home, ".codex", "session_index.jsonl"), `{"id":"recent-001","thread_name":"Document decision","updated_at":"2026-07-18T10:05:00Z"}`+"\n")
	writeClaudeDashboardFixtureFile(t, filepath.Join(home, ".codex", "sessions", "2026", "07", "18", "recent-001.jsonl"), strings.Join([]string{
		`{"timestamp":"2026-07-18T10:00:00Z","type":"session_meta","payload":{"id":"recent-001","timestamp":"2026-07-18T10:00:00Z","cwd":"` + filepath.ToSlash(workspace) + `","originator":"Codex Desktop","source":"desktop","model_provider":"openai"}}`,
		`{"timestamp":"2026-07-18T10:00:01Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Write the decision document."}]}}`,
		`{"timestamp":"2026-07-18T10:00:02Z","type":"response_item","payload":{"type":"function_call","name":"apply_patch","arguments":"{\"patch\":\"*** Add File: docs/decision.md\\n+# Decision\"}","call_id":"call-1"}}`,
		`{"timestamp":"2026-07-18T10:00:03Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Created docs/decision.md"}]}}`,
	}, "\n")+"\n")
	t.Setenv("HOME", home)

	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	job := startConversationDiscoveryForTest(t, ts.URL, adminToken)
	if job.State != localConversationJobDone || job.Discovered != 1 {
		t.Fatalf("unexpected discovery status: %+v", job)
	}

	status, env := doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations?platform=codex&limit=10", adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("list failed: status=%d env=%+v", status, env)
	}
	var list models.LocalConversationListResult
	if err := json.Unmarshal(env.Data, &list); err != nil {
		t.Fatalf("Unmarshal list: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].StoragePolicy != models.ConversationPolicyAsk || list.Items[0].ConfirmedArtifactCount != 1 {
		t.Fatalf("unexpected conversation list: %+v", list)
	}

	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations/"+list.Items[0].ID.String()+"?include_content=true", adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("detail failed: status=%d env=%+v", status, env)
	}
	var detail models.LocalConversationDetail
	if err := json.Unmarshal(env.Data, &detail); err != nil {
		t.Fatalf("Unmarshal detail: %v", err)
	}
	if len(detail.ConfirmedArtifacts) != 1 || detail.ConfirmedArtifacts[0].Relationship != "created" || detail.ConfirmedArtifacts[0].SourcePath != artifactPath {
		t.Fatalf("unexpected artifacts: %+v", detail)
	}
	if detail.HubUploaded {
		t.Fatal("local discovery must not report a Hub upload")
	}
	var hubConversationCount int
	if err := store.DB().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM file_tree WHERE path LIKE '/conversations/%'`).Scan(&hubConversationCount); err != nil {
		t.Fatalf("count Hub conversations: %v", err)
	}
	if hubConversationCount != 0 {
		t.Fatalf("local discovery wrote %d Hub conversation entries", hubConversationCount)
	}
}

func TestLocalConversationUserReviewSurvivesRescan(t *testing.T) {
	home := createCodexDashboardFixture(t)
	sessionPath := filepath.Join(home, ".codex", "sessions", "2026", "04", "16", "session-001.jsonl")
	data, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	data = append(data, []byte(`{"timestamp":"2026-04-16T10:00:06Z","type":"response_item","payload":{"type":"function_call","name":"apply_patch","arguments":"{\"patch\":\"*** Update File: docs/import-plan.md\"}","call_id":"call-2"}}`+"\n")...)
	if err := os.WriteFile(sessionPath, data, 0o644); err != nil {
		t.Fatalf("update fixture: %v", err)
	}
	t.Setenv("HOME", home)

	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	status, env := doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations?platform=codex&limit=10", adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("list failed: status=%d env=%+v", status, env)
	}
	var list models.LocalConversationListResult
	if err := json.Unmarshal(env.Data, &list); err != nil || len(list.Items) != 1 {
		t.Fatalf("unexpected list: err=%v list=%+v", err, list)
	}
	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations/"+list.Items[0].ID.String()+"?include_content=true", adminToken, nil)
	var detail models.LocalConversationDetail
	if status != http.StatusOK || json.Unmarshal(env.Data, &detail) != nil || len(detail.ConfirmedArtifacts) == 0 {
		t.Fatalf("unexpected detail: status=%d env=%+v detail=%+v", status, env, detail)
	}
	artifact := detail.ConfirmedArtifacts[0]
	body, _ := json.Marshal(map[string]string{"review_status": "rejected", "relationship": artifact.Relationship, "project_name": artifact.ProjectName})
	status, env = doJSON(t, http.MethodPatch, ts.URL+"/api/local/conversations/"+list.Items[0].ID.String()+"/artifacts/"+artifact.ID.String(), adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("reject artifact failed: status=%d env=%+v", status, env)
	}

	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations/"+list.Items[0].ID.String(), adminToken, nil)
	if status != http.StatusOK || json.Unmarshal(env.Data, &detail) != nil {
		t.Fatalf("detail after rescan failed: status=%d env=%+v", status, env)
	}
	if len(detail.RejectedArtifacts) != 1 || detail.RejectedArtifacts[0].ReviewedBy != "user" {
		t.Fatalf("user review was overwritten: %+v", detail)
	}
}

func TestLocalConversationRelationshipCorrectionSurvivesRescanWithoutDuplicate(t *testing.T) {
	home := createCodexDashboardFixture(t)
	t.Setenv("HOME", home)
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	conversation := firstLocalConversationForTest(t, ts.URL, adminToken)

	status, env := doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations/"+conversation.ID.String(), adminToken, nil)
	var detail models.LocalConversationDetail
	if status != http.StatusOK || json.Unmarshal(env.Data, &detail) != nil || len(detail.CandidateArtifacts) == 0 {
		t.Fatalf("unexpected initial detail: status=%d env=%+v detail=%+v", status, env, detail)
	}
	artifact := detail.CandidateArtifacts[0]
	if artifact.SourcePath != "/Users/demo/workspace/vola/docs/import-plan.md" {
		t.Fatalf("unexpected candidate artifact path: %+v", artifact)
	}
	body, _ := json.Marshal(map[string]string{
		"review_status": "confirmed", "relationship": "updated", "project_name": artifact.ProjectName,
	})
	status, env = doJSON(t, http.MethodPatch, ts.URL+"/api/local/conversations/"+conversation.ID.String()+"/artifacts/"+artifact.ID.String(), adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("correct relationship failed: status=%d env=%+v", status, env)
	}

	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations/"+conversation.ID.String(), adminToken, nil)
	if status != http.StatusOK || json.Unmarshal(env.Data, &detail) != nil {
		t.Fatalf("detail after relationship rescan failed: status=%d env=%+v", status, env)
	}
	all := append([]models.LocalConversationArtifact{}, detail.ConfirmedArtifacts...)
	all = append(all, detail.CandidateArtifacts...)
	all = append(all, detail.RejectedArtifacts...)
	matching := []models.LocalConversationArtifact{}
	for _, item := range all {
		if item.SourcePath == artifact.SourcePath {
			matching = append(matching, item)
		}
	}
	if len(matching) != 1 || matching[0].Relationship != "updated" || matching[0].ReviewedBy != "user" {
		t.Fatalf("relationship correction was duplicated or overwritten: %+v", matching)
	}
}

func TestLocalConversationProjectCorrectionSurvivesRescan(t *testing.T) {
	home := createCodexDashboardFixture(t)
	t.Setenv("HOME", home)
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	conversation := firstLocalConversationForTest(t, ts.URL, adminToken)
	correctedRoot := filepath.Join(home, "workspace", "corrected-vola")
	if err := os.MkdirAll(correctedRoot, 0o755); err != nil {
		t.Fatalf("create corrected project root: %v", err)
	}
	resolvedCorrectedRoot, err := filepath.EvalSymlinks(correctedRoot)
	if err != nil {
		t.Fatalf("resolve corrected project root: %v", err)
	}
	body, _ := json.Marshal(map[string]string{"project_name": "Vola", "project_root": correctedRoot})
	status, env := doJSON(t, http.MethodPatch, ts.URL+"/api/local/conversations/"+conversation.ID.String()+"/project", adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("correct project failed: status=%d env=%+v", status, env)
	}

	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations/"+conversation.ID.String(), adminToken, nil)
	var detail models.LocalConversationDetail
	if status != http.StatusOK || json.Unmarshal(env.Data, &detail) != nil {
		t.Fatalf("detail after project rescan failed: status=%d env=%+v", status, env)
	}
	if detail.Conversation.ProjectName != "Vola" || detail.Conversation.ProjectRoot != resolvedCorrectedRoot || detail.Conversation.ProjectOrigin != "user" {
		t.Fatalf("project correction was overwritten: %+v", detail.Conversation)
	}
}

func TestLocalConversationHubPoliciesMatchStoredFiles(t *testing.T) {
	home := createCodexDashboardFixture(t)
	t.Setenv("HOME", home)
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	conversation := firstLocalConversationForTest(t, ts.URL, adminToken)

	applyConversationPolicyForTest(t, ts.URL, adminToken, conversation.ID.String(), models.ConversationPolicyHubIndex)
	root := "/conversations/codex/" + conversation.ID.String() + "/"
	assertLiveFileTreeCount(t, store, root+"index.json", 1)
	assertLiveFileTreeCount(t, store, root+"artifacts.json", 1)
	assertLiveFileTreeCount(t, store, root+"conversation.md", 0)
	assertLiveFileTreeCount(t, store, root+"conversation.json", 0)
	assertLiveFileTreeCount(t, store, "/conversations/codex/index.json", 1)

	applyConversationPolicyForTest(t, ts.URL, adminToken, conversation.ID.String(), models.ConversationPolicyHubFull)
	assertLiveFileTreeCount(t, store, root+"conversation.md", 1)
	assertLiveFileTreeCount(t, store, root+"conversation.json", 1)

	applyConversationPolicyForTest(t, ts.URL, adminToken, conversation.ID.String(), models.ConversationPolicyHubIndex)
	assertLiveFileTreeCount(t, store, root+"index.json", 1)
	assertLiveFileTreeCount(t, store, root+"artifacts.json", 1)
	assertLiveFileTreeCount(t, store, root+"conversation.md", 0)
	assertLiveFileTreeCount(t, store, root+"conversation.json", 0)

	applyConversationPolicyForTest(t, ts.URL, adminToken, conversation.ID.String(), models.ConversationPolicyLocalIndexOnly)
	assertLiveFileTreeCount(t, store, root+"%", 0)
	assertLiveFileTreeCount(t, store, "/conversations/codex/index.json", 0)
	var localCount int
	if err := store.DB().QueryRow(`SELECT COUNT(*) FROM local_conversation_index WHERE id = ? AND deleted_at IS NULL`, conversation.ID.String()).Scan(&localCount); err != nil {
		t.Fatalf("count local index: %v", err)
	}
	if localCount != 1 {
		t.Fatalf("local index count = %d, want 1", localCount)
	}
}

func TestLocalConversationLocalOnlyLeavesLegacyPlatformIndexUntouched(t *testing.T) {
	home := createCodexDashboardFixture(t)
	t.Setenv("HOME", home)
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	conversation := firstLocalConversationForTest(t, ts.URL, adminToken)

	ctx := context.Background()
	owner, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	fileTree := services.NewFileTreeServiceWithRepo(sqlitestorage.NewFileTreeRepo(store))
	legacyRoot := "/conversations/codex/legacy-session"
	if _, err := fileTree.EnsureDirectoryWithMetadata(ctx, owner.ID, legacyRoot, map[string]interface{}{"capture_mode": "archive"}, models.TrustLevelWork); err != nil {
		t.Fatalf("create legacy root: %v", err)
	}
	legacyManifest := `[{"root_path":"/conversations/codex/legacy-session","transcript_path":"/conversations/codex/legacy-session/conversation.md","conversation_path":"/conversations/codex/legacy-session/conversation.json","title":"Legacy session","session_id":"legacy-session"}]` + "\n"
	indexPath := "/conversations/codex/index.json"
	before, err := fileTree.WriteEntry(ctx, owner.ID, indexPath, legacyManifest, "application/json", models.FileTreeWriteOptions{
		Kind: "file", MinTrustLevel: models.TrustLevelWork,
	})
	if err != nil {
		t.Fatalf("write legacy manifest: %v", err)
	}

	applyConversationPolicyForTest(t, ts.URL, adminToken, conversation.ID.String(), models.ConversationPolicyLocalIndexOnly)
	after, err := fileTree.Read(ctx, owner.ID, indexPath, models.TrustLevelFull)
	if err != nil {
		t.Fatalf("read legacy manifest: %v", err)
	}
	if after.Version != before.Version || after.Checksum != before.Checksum || after.Content != legacyManifest {
		t.Fatalf("LOCAL_INDEX_ONLY changed legacy manifest: before=%+v after=%+v", before, after)
	}
}

func TestLocalConversationHubUploadPreservesLegacyPlatformEntries(t *testing.T) {
	home := createCodexDashboardFixture(t)
	t.Setenv("HOME", home)
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	conversation := firstLocalConversationForTest(t, ts.URL, adminToken)

	ctx := context.Background()
	owner, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	fileTree := services.NewFileTreeServiceWithRepo(sqlitestorage.NewFileTreeRepo(store))
	legacyRoot := "/conversations/codex/legacy-session"
	if _, err := fileTree.EnsureDirectoryWithMetadata(ctx, owner.ID, legacyRoot, map[string]interface{}{"capture_mode": "archive"}, models.TrustLevelWork); err != nil {
		t.Fatalf("create legacy root: %v", err)
	}
	legacyManifest := `[{"root_path":"/conversations/codex/legacy-session","title":"Legacy session","session_id":"legacy-session"}]` + "\n"
	indexPath := "/conversations/codex/index.json"
	if _, err := fileTree.WriteEntry(ctx, owner.ID, indexPath, legacyManifest, "application/json", models.FileTreeWriteOptions{
		Kind: "file", MinTrustLevel: models.TrustLevelWork,
	}); err != nil {
		t.Fatalf("write legacy manifest: %v", err)
	}

	applyConversationPolicyForTest(t, ts.URL, adminToken, conversation.ID.String(), models.ConversationPolicyHubIndex)
	entry, err := fileTree.Read(ctx, owner.ID, indexPath, models.TrustLevelFull)
	if err != nil {
		t.Fatalf("read merged manifest: %v", err)
	}
	var manifest []map[string]interface{}
	if err := json.Unmarshal([]byte(entry.Content), &manifest); err != nil {
		t.Fatalf("unmarshal merged manifest: %v", err)
	}
	roots := map[string]bool{}
	for _, item := range manifest {
		root, _ := item["root_path"].(string)
		roots[root] = true
	}
	if !roots[legacyRoot] || !roots["/conversations/codex/"+conversation.ID.String()] {
		t.Fatalf("merged manifest lost an entry: %+v", manifest)
	}
}

func TestLocalConversationListBackfillsLegacyHubArchiveIdempotently(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ts, store, adminToken, _, _ := newTestHTTPServer(t)

	ctx := context.Background()
	owner, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	fileTree := services.NewFileTreeServiceWithRepo(sqlitestorage.NewFileTreeRepo(store))
	root := "/conversations/codex/legacy-session"
	transcriptPath := root + "/conversation.md"
	conversationPath := root + "/conversation.json"
	artifactsPath := root + "/artifacts.json"
	normalized := sqlitestorage.NormalizedConversation{
		Version: "1", SourcePlatform: "codex", SourceConversationID: "legacy-session", Title: "Legacy task",
		CreatedAt: "2026-07-01T10:00:00Z", UpdatedAt: "2026-07-01T10:10:00Z", ProjectName: "legacy-project",
		SourcePaths: []string{"/missing/device/project/session.jsonl"}, TurnCount: 2,
	}
	if _, err := fileTree.EnsureDirectoryWithMetadata(ctx, owner.ID, root,
		sqlitestorage.ConversationBundleDirectoryMetadata(normalized, transcriptPath, conversationPath), models.TrustLevelWork); err != nil {
		t.Fatalf("create legacy bundle: %v", err)
	}
	transcript, err := fileTree.WriteEntry(ctx, owner.ID, transcriptPath, "# Legacy task\n", "text/markdown", models.FileTreeWriteOptions{
		Kind: "file", MinTrustLevel: models.TrustLevelWork,
	})
	if err != nil {
		t.Fatalf("write legacy transcript: %v", err)
	}
	document, err := sqlitestorage.MarshalNormalizedConversationDocument(normalized, transcriptPath)
	if err != nil {
		t.Fatalf("marshal legacy conversation: %v", err)
	}
	conversationEntry, err := fileTree.WriteEntry(ctx, owner.ID, conversationPath, string(document)+"\n", "application/json", models.FileTreeWriteOptions{
		Kind: "file", MinTrustLevel: models.TrustLevelWork,
	})
	if err != nil {
		t.Fatalf("write legacy conversation: %v", err)
	}
	artifactsDocument := `{"version":"vola.conversation-artifacts/v1","artifacts":[{"id":"11111111-1111-4111-8111-111111111111","artifact_type":"markdown","relationship":"created","source_ref":"docs/legacy.md","display_name":"legacy.md","project_name":"legacy-project","evidence_type":"tool_write","confidence":0.99,"review_status":"confirmed","reviewed_by":"user","checksum":"legacy-checksum"}]}` + "\n"
	artifactsEntry, err := fileTree.WriteEntry(ctx, owner.ID, artifactsPath, artifactsDocument, "application/json", models.FileTreeWriteOptions{
		Kind: "file", MinTrustLevel: models.TrustLevelWork,
	})
	if err != nil {
		t.Fatalf("write legacy artifacts: %v", err)
	}

	for attempt := 0; attempt < 2; attempt++ {
		status, env := doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations?kind=user&limit=10", adminToken, nil)
		if status != http.StatusOK || !env.OK {
			t.Fatalf("list attempt %d failed: status=%d env=%+v", attempt+1, status, env)
		}
		var list models.LocalConversationListResult
		if err := json.Unmarshal(env.Data, &list); err != nil || len(list.Items) != 1 {
			t.Fatalf("unexpected backfill list: err=%v list=%+v", err, list)
		}
		item := list.Items[0]
		if item.SourceConversationID != "legacy-session" || item.StoragePolicy != models.ConversationPolicyHubFull ||
			!item.HubContentAvailable || item.ContentAvailable || item.ImportOrigin != models.ConversationImportLegacyHubArchive {
			t.Fatalf("unexpected legacy backfill: %+v", item)
		}
	}
	var localCount int
	if err := store.DB().QueryRow(`SELECT COUNT(*) FROM local_conversation_index WHERE platform = 'codex' AND source_conversation_id = 'legacy-session'`).Scan(&localCount); err != nil {
		t.Fatalf("count backfilled conversations: %v", err)
	}
	if localCount != 1 {
		t.Fatalf("legacy backfill count = %d, want 1", localCount)
	}
	status, env := doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations?kind=user&limit=10", adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("list for detail failed: status=%d env=%+v", status, env)
	}
	var list models.LocalConversationListResult
	if err := json.Unmarshal(env.Data, &list); err != nil || len(list.Items) != 1 {
		t.Fatalf("unexpected list for legacy detail: err=%v list=%+v", err, list)
	}
	status, env = doJSON(t, http.MethodGet, ts.URL+"/api/local/conversations/"+list.Items[0].ID.String()+"?include_content=true", adminToken, nil)
	var detail models.LocalConversationDetail
	if status != http.StatusOK || json.Unmarshal(env.Data, &detail) != nil || len(detail.ConfirmedArtifacts) != 1 {
		t.Fatalf("legacy artifacts were not backfilled: status=%d env=%+v detail=%+v", status, env, detail)
	}
	if detail.ConfirmedArtifacts[0].SourcePath != "docs/legacy.md" || detail.ConfirmedArtifacts[0].ReviewedBy != "user" {
		t.Fatalf("unexpected legacy artifact: %+v", detail.ConfirmedArtifacts[0])
	}
	if detail.Transcript != "# Legacy task\n" || detail.ContentSource != "hub" {
		t.Fatalf("legacy Hub transcript was not available: %+v", detail)
	}
	transcriptAfter, err := fileTree.Read(ctx, owner.ID, transcriptPath, models.TrustLevelFull)
	if err != nil {
		t.Fatalf("read legacy transcript after backfill: %v", err)
	}
	conversationAfter, err := fileTree.Read(ctx, owner.ID, conversationPath, models.TrustLevelFull)
	if err != nil {
		t.Fatalf("read legacy conversation after backfill: %v", err)
	}
	if transcriptAfter.Version != transcript.Version || transcriptAfter.Checksum != transcript.Checksum ||
		conversationAfter.Version != conversationEntry.Version || conversationAfter.Checksum != conversationEntry.Checksum {
		t.Fatal("legacy backfill modified Hub archive entries")
	}
	artifactsAfter, err := fileTree.Read(ctx, owner.ID, artifactsPath, models.TrustLevelFull)
	if err != nil {
		t.Fatalf("read legacy artifacts after backfill: %v", err)
	}
	if artifactsAfter.Version != artifactsEntry.Version || artifactsAfter.Checksum != artifactsEntry.Checksum {
		t.Fatal("legacy backfill modified Hub artifact entry")
	}
}

func TestLocalConversationStoragePreferenceResolutionAndReset(t *testing.T) {
	home := createCodexDashboardFixture(t)
	t.Setenv("HOME", home)
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	conversation := firstLocalConversationForTest(t, ts.URL, adminToken)

	preferences := []models.ConversationStoragePreference{
		{ScopeType: "account", ScopeKey: "ignored", Policy: models.ConversationPolicyLocalIndexOnly},
		{ScopeType: "platform", ScopeKey: "codex", Platform: "codex", Policy: models.ConversationPolicyHubIndex},
		{ScopeType: "project", ScopeKey: conversation.ProjectName, Platform: "codex", Policy: models.ConversationPolicyHubFull},
		{ScopeType: "conversation", ScopeKey: conversation.ID.String(), Platform: "wrong-platform", Policy: models.ConversationPolicyLocalIndexOnly},
	}
	for _, pref := range preferences {
		body, _ := json.Marshal(pref)
		status, env := doJSON(t, http.MethodPut, ts.URL+"/api/local/conversations/storage-preferences", adminToken, body)
		if status != http.StatusOK || !env.OK {
			t.Fatalf("save preference %+v failed: status=%d env=%+v", pref, status, env)
		}
	}

	resolvePath := ts.URL + "/api/local/conversations/" + conversation.ID.String() + "/storage-preference-resolution"
	status, env := doJSON(t, http.MethodGet, resolvePath, adminToken, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("resolve preference failed: status=%d env=%+v", status, env)
	}
	var resolution models.ConversationStoragePreferenceResolution
	if err := json.Unmarshal(env.Data, &resolution); err != nil {
		t.Fatalf("unmarshal resolution: %v", err)
	}
	if resolution.EffectivePolicy != models.ConversationPolicyLocalIndexOnly || resolution.EffectiveOrigin != "conversation" ||
		resolution.HubCopyPolicy != models.ConversationPolicyAsk {
		t.Fatalf("unexpected conversation resolution: %+v", resolution)
	}

	deleteBody, _ := json.Marshal(models.ConversationStoragePreference{ScopeType: "conversation", ScopeKey: conversation.ID.String()})
	status, env = doJSON(t, http.MethodDelete, ts.URL+"/api/local/conversations/storage-preferences", adminToken, deleteBody)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("delete preference failed: status=%d env=%+v", status, env)
	}
	status, env = doJSON(t, http.MethodGet, resolvePath, adminToken, nil)
	if status != http.StatusOK || json.Unmarshal(env.Data, &resolution) != nil {
		t.Fatalf("resolve after reset failed: status=%d env=%+v", status, env)
	}
	if resolution.EffectivePolicy != models.ConversationPolicyHubFull || resolution.EffectiveOrigin != "project" ||
		resolution.HubCopyPolicy != models.ConversationPolicyAsk {
		t.Fatalf("unexpected inherited resolution after reset: %+v", resolution)
	}
}

func TestLocalConversationFullUploadRejectsStalePreview(t *testing.T) {
	home := createCodexDashboardFixture(t)
	t.Setenv("HOME", home)
	ts, _, adminToken, _, _ := newTestHTTPServer(t)
	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	conversation := firstLocalConversationForTest(t, ts.URL, adminToken)

	body, _ := json.Marshal(localConversationUploadPreviewRequest{
		ConversationIDs: []string{conversation.ID.String()}, Policy: models.ConversationPolicyHubFull,
	})
	status, env := doJSON(t, http.MethodPost, ts.URL+"/api/local/conversations/upload-preview", adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("preview failed: status=%d env=%+v", status, env)
	}
	var preview localConversationUploadPreview
	if err := json.Unmarshal(env.Data, &preview); err != nil {
		t.Fatalf("Unmarshal preview: %v", err)
	}
	sessionPath := filepath.Join(home, ".codex", "sessions", "2026", "04", "16", "session-001.jsonl")
	file, err := os.OpenFile(sessionPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open source: %v", err)
	}
	_, _ = file.WriteString(`{"timestamp":"2026-04-16T10:00:07Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Source changed after preview."}]}}` + "\n")
	_ = file.Close()

	body, _ = json.Marshal(localConversationUploadRequest{PreviewToken: preview.PreviewToken})
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/conversations/upload", adminToken, body)
	if status != http.StatusConflict || env.OK {
		t.Fatalf("stale preview should fail: status=%d env=%+v", status, env)
	}
}

func TestLocalConversationUploadValidatesPlatformIndexBeforeMutation(t *testing.T) {
	home := createCodexDashboardFixture(t)
	t.Setenv("HOME", home)
	ts, store, adminToken, _, _ := newTestHTTPServer(t)
	startConversationDiscoveryForTest(t, ts.URL, adminToken)
	conversation := firstLocalConversationForTest(t, ts.URL, adminToken)

	ctx := context.Background()
	owner, err := store.EnsureOwner(ctx)
	if err != nil {
		t.Fatalf("EnsureOwner: %v", err)
	}
	fileTree := services.NewFileTreeServiceWithRepo(sqlitestorage.NewFileTreeRepo(store))
	indexPath := "/conversations/codex/index.json"
	indexEntry, err := fileTree.WriteEntry(ctx, owner.ID, indexPath, "not-json\n", "application/json", models.FileTreeWriteOptions{
		Kind: "file", MinTrustLevel: models.TrustLevelWork,
	})
	if err != nil {
		t.Fatalf("write invalid platform index: %v", err)
	}
	body, _ := json.Marshal(localConversationUploadPreviewRequest{
		ConversationIDs: []string{conversation.ID.String()}, Policy: models.ConversationPolicyHubIndex,
	})
	status, env := doJSON(t, http.MethodPost, ts.URL+"/api/local/conversations/upload-preview", adminToken, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("preview with invalid existing index failed too early: status=%d env=%+v", status, env)
	}
	var preview localConversationUploadPreview
	if err := json.Unmarshal(env.Data, &preview); err != nil {
		t.Fatalf("unmarshal preview: %v", err)
	}
	body, _ = json.Marshal(localConversationUploadRequest{PreviewToken: preview.PreviewToken})
	status, env = doJSON(t, http.MethodPost, ts.URL+"/api/local/conversations/upload", adminToken, body)
	if status != http.StatusInternalServerError || env.OK {
		t.Fatalf("apply should reject invalid platform index before mutation: status=%d env=%+v", status, env)
	}
	after, err := fileTree.Read(ctx, owner.ID, indexPath, models.TrustLevelFull)
	if err != nil {
		t.Fatalf("read invalid platform index after apply: %v", err)
	}
	if after.Version != indexEntry.Version || after.Checksum != indexEntry.Checksum || after.Content != "not-json\n" {
		t.Fatal("failed upload changed the invalid platform index")
	}
	assertLiveFileTreeCount(t, store, "/conversations/codex/"+conversation.ID.String()+"/%", 0)
}

func startConversationDiscoveryForTest(t *testing.T, baseURL, token string) localConversationDiscoveryStatus {
	t.Helper()
	body, _ := json.Marshal(localConversationDiscoveryRequest{
		Platforms: []string{"codex"}, SinceDays: 3650, IncludeArtifactAnalysis: true,
	})
	status, env := doJSON(t, http.MethodPost, baseURL+"/api/local/conversations/discovery-task", token, body)
	if status != http.StatusAccepted || !env.OK {
		t.Fatalf("start discovery failed: status=%d env=%+v", status, env)
	}
	var job localConversationDiscoveryStatus
	if err := json.Unmarshal(env.Data, &job); err != nil {
		t.Fatalf("Unmarshal job: %v", err)
	}
	for i := 0; i < 100 && job.State == localConversationJobRunning; i++ {
		time.Sleep(20 * time.Millisecond)
		status, env = doJSON(t, http.MethodGet, baseURL+"/api/local/conversations/discovery-task/"+job.ID, token, nil)
		if status != http.StatusOK || !env.OK {
			t.Fatalf("get discovery failed: status=%d env=%+v", status, env)
		}
		if err := json.Unmarshal(env.Data, &job); err != nil {
			t.Fatalf("Unmarshal job status: %v", err)
		}
	}
	if job.State == localConversationJobRunning {
		t.Fatalf("discovery did not finish: %+v", job)
	}
	return job
}

func firstLocalConversationForTest(t *testing.T, baseURL, token string) models.LocalConversation {
	t.Helper()
	status, env := doJSON(t, http.MethodGet, baseURL+"/api/local/conversations?platform=codex&limit=10", token, nil)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("list failed: status=%d env=%+v", status, env)
	}
	var list models.LocalConversationListResult
	if err := json.Unmarshal(env.Data, &list); err != nil || len(list.Items) == 0 {
		t.Fatalf("unexpected list: err=%v list=%+v", err, list)
	}
	return list.Items[0]
}

func applyConversationPolicyForTest(t *testing.T, baseURL, token, conversationID, policy string) {
	t.Helper()
	body, _ := json.Marshal(localConversationUploadPreviewRequest{ConversationIDs: []string{conversationID}, Policy: policy})
	status, env := doJSON(t, http.MethodPost, baseURL+"/api/local/conversations/upload-preview", token, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("preview %s failed: status=%d env=%+v", policy, status, env)
	}
	var preview localConversationUploadPreview
	if err := json.Unmarshal(env.Data, &preview); err != nil {
		t.Fatalf("Unmarshal preview: %v", err)
	}
	if preview.Blocked != 0 {
		t.Fatalf("preview %s blocked: %+v", policy, preview)
	}
	if preview.AddPaths == nil || preview.UpdatePaths == nil || preview.DeletePaths == nil {
		t.Fatalf("preview path lists must be arrays: %+v", preview)
	}
	body, _ = json.Marshal(localConversationUploadRequest{PreviewToken: preview.PreviewToken})
	status, env = doJSON(t, http.MethodPost, baseURL+"/api/local/conversations/upload", token, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("upload %s failed: status=%d env=%+v", policy, status, env)
	}
}

func assertLiveFileTreeCount(t *testing.T, store interface{ DB() *sql.DB }, pattern string, want int) {
	t.Helper()
	var count int
	query := `SELECT COUNT(*) FROM file_tree WHERE deleted_at IS NULL AND path = ?`
	if strings.Contains(pattern, "%") {
		query = `SELECT COUNT(*) FROM file_tree WHERE deleted_at IS NULL AND path LIKE ?`
	}
	if err := store.DB().QueryRow(query, pattern).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", pattern, err)
	}
	if count != want {
		t.Fatalf("live file count for %s = %d, want %d", pattern, count, want)
	}
}

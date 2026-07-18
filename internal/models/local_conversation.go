package models

import "github.com/google/uuid"

const (
	ConversationPolicyAsk            = "ASK"
	ConversationPolicyLocalIndexOnly = "LOCAL_INDEX_ONLY"
	ConversationPolicyHubIndex       = "HUB_INDEX"
	ConversationPolicyHubFull        = "HUB_FULL"
)

const (
	ConversationScanActive      = "active"
	ConversationScanMissing     = "missing"
	ConversationScanUnsupported = "unsupported"
	ConversationScanError       = "error"
)

const (
	ConversationThreadUser       = "user"
	ConversationThreadSubagent   = "subagent"
	ConversationThreadAutomation = "automation"
)

const (
	ConversationImportLocalScan        = "local_scan"
	ConversationImportLegacyHubArchive = "legacy_hub_archive"
	ConversationImportHubSync          = "hub_sync"
)

const (
	ArtifactReviewCandidate = "candidate"
	ArtifactReviewConfirmed = "confirmed"
	ArtifactReviewRejected  = "rejected"
)

type LocalConversation struct {
	ID                      uuid.UUID `json:"id"`
	Platform                string    `json:"platform"`
	SourceConversationID    string    `json:"source_conversation_id"`
	Title                   string    `json:"title"`
	ProjectName             string    `json:"project_name,omitempty"`
	ProjectRoot             string    `json:"project_root,omitempty"`
	ProjectOrigin           string    `json:"project_origin"`
	SourcePath              string    `json:"source_path,omitempty"`
	StartedAt               string    `json:"started_at,omitempty"`
	UpdatedAt               string    `json:"updated_at,omitempty"`
	MessageCount            int       `json:"message_count"`
	Model                   string    `json:"model,omitempty"`
	ThreadKind              string    `json:"thread_kind"`
	ParentSourceID          string    `json:"parent_source_conversation_id,omitempty"`
	Summary                 string    `json:"summary,omitempty"`
	ContentAvailable        bool      `json:"content_available"`
	SourceChecksum          string    `json:"source_checksum,omitempty"`
	StoragePolicy           string    `json:"storage_policy"`
	PolicyOrigin            string    `json:"policy_origin"`
	EffectivePolicy         string    `json:"effective_policy"`
	EffectivePolicyOrigin   string    `json:"effective_policy_origin"`
	HasConversationOverride bool      `json:"has_conversation_override"`
	HubBundlePath           string    `json:"hub_bundle_path,omitempty"`
	HubContentAvailable     bool      `json:"hub_content_available"`
	ImportOrigin            string    `json:"import_origin"`
	ScanStatus              string    `json:"scan_status"`
	LastScannedAt           string    `json:"last_scanned_at"`
	CreatedAt               string    `json:"created_at"`
	DeletedAt               string    `json:"deleted_at,omitempty"`
	SyntheticID             bool      `json:"synthetic_id"`
	ConfirmedArtifactCount  int       `json:"confirmed_artifact_count"`
	CandidateArtifactCount  int       `json:"candidate_artifact_count"`
	DocumentCount           int       `json:"document_count"`
	SkillCount              int       `json:"skill_count"`
}

type LocalConversationArtifact struct {
	ID             uuid.UUID `json:"id"`
	ConversationID uuid.UUID `json:"conversation_id"`
	ArtifactType   string    `json:"artifact_type"`
	Relationship   string    `json:"relationship"`
	SourcePath     string    `json:"source_path"`
	HubPath        string    `json:"hub_path,omitempty"`
	DisplayName    string    `json:"display_name"`
	ProjectName    string    `json:"project_name,omitempty"`
	EvidenceType   string    `json:"evidence_type"`
	EvidenceRef    string    `json:"evidence_ref,omitempty"`
	Confidence     float64   `json:"confidence"`
	ReviewStatus   string    `json:"review_status"`
	ReviewedBy     string    `json:"reviewed_by"`
	Checksum       string    `json:"checksum,omitempty"`
	Available      bool      `json:"available"`
	DetectedAt     string    `json:"detected_at"`
	UpdatedAt      string    `json:"updated_at"`
}

type LocalConversationDetail struct {
	Conversation       LocalConversation           `json:"conversation"`
	ConfirmedArtifacts []LocalConversationArtifact `json:"confirmed_artifacts"`
	CandidateArtifacts []LocalConversationArtifact `json:"candidate_artifacts"`
	RejectedArtifacts  []LocalConversationArtifact `json:"rejected_artifacts"`
	LocalIndexed       bool                        `json:"local_indexed"`
	HubUploaded        bool                        `json:"hub_uploaded"`
	Transcript         string                      `json:"transcript,omitempty"`
	ContentSource      string                      `json:"content_source,omitempty"`
}

type LocalConversationListFilter struct {
	Platform    string
	ProjectName string
	ThreadKind  string
	Limit       int
	Offset      int
}

type LocalConversationListResult struct {
	Items      []LocalConversation `json:"items"`
	NextCursor string              `json:"next_cursor,omitempty"`
}

type ConversationStoragePreference struct {
	ID        uuid.UUID `json:"id"`
	ScopeType string    `json:"scope_type"`
	ScopeKey  string    `json:"scope_key"`
	Platform  string    `json:"platform,omitempty"`
	Policy    string    `json:"policy"`
	UpdatedAt string    `json:"updated_at"`
}

type ConversationStoragePreferenceLevel struct {
	ScopeType  string `json:"scope_type"`
	ScopeKey   string `json:"scope_key"`
	Platform   string `json:"platform,omitempty"`
	Policy     string `json:"policy"`
	Configured bool   `json:"configured"`
}

type ConversationStoragePreferenceResolution struct {
	ConversationID  uuid.UUID                            `json:"conversation_id"`
	EffectivePolicy string                               `json:"effective_policy"`
	EffectiveOrigin string                               `json:"effective_origin"`
	HubCopyPolicy   string                               `json:"hub_copy_policy"`
	HubCopy         ConversationHubCopyState             `json:"hub_copy"`
	NeedsApply      bool                                 `json:"needs_apply"`
	Levels          []ConversationStoragePreferenceLevel `json:"levels"`
}

type ConversationHubCopyState struct {
	Mode                 string `json:"mode"`
	RootPath             string `json:"root_path,omitempty"`
	IndexAvailable       bool   `json:"index_available"`
	FullContentAvailable bool   `json:"full_content_available"`
	Verification         string `json:"verification"`
}

func IsConversationStoragePolicy(value string) bool {
	switch value {
	case ConversationPolicyAsk, ConversationPolicyLocalIndexOnly, ConversationPolicyHubIndex, ConversationPolicyHubFull:
		return true
	default:
		return false
	}
}

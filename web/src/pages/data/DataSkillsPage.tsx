import { Suspense, lazy, useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import { Cube, DotsThree, X } from '@phosphor-icons/react'
import '@uiw/react-markdown-preview/markdown.css'
import { api, type FileNode, type LocalSkillSyncResponse, type SkillAgentAssignment, type SkillAssignmentsState, type SkillConversionRequest, type SkillConversionResponse, type SkillLearningNote, type SkillLearningSummary, type SkillSummary, type Team, type TeamSkillPublication, type TeamSkillSubscriptionStatus, type SkillDiffFileItem } from '../../api'
import GitHubTreeList from '../../components/GitHubTreeList'
import MaterialsSectionToolbar from '../../components/MaterialsSectionToolbar'
import FileMaterialsTile from '../../components/FileMaterialsTile'
import ResourceActionMenu from '../../components/ResourceActionMenu'
import ResourceConfirmDialog from '../../components/ResourceConfirmDialog'
import SourceFilterBar from '../../components/SourceFilterBar'
import useResourceCardMenu from '../../hooks/useResourceCardMenu'
import useTreeDeleteDialog from '../../hooks/useTreeDeleteDialog'
import { useI18n } from '../../i18n'
import CustomSelect from '../../components/CustomSelect'
import {
  getMaterialsSortOptions,
  buildFileTileModel,
  buildSourceFilterOptions,
  buildSkillBundleTileModel,
  bundleBrowsePath,
  bundleRelativeDirFromPath,
  dataFileEditorRoute,
  dataSkillBundleRoute,
  fileNodeSource,
  formatDateTime,
  isTextLikeFile,
  matchesSourceFilter,
  normalizeBundleRelativeDir,
  normalizeHubPath,
  sourceLabel,
  skillSource,
  sortMaterialsItems,
  skillBundlePathFromSkillPath,
  type MaterialsSortDir,
  type MaterialsSortKey,
} from './DataShared'

type SkillBundle = SkillSummary & {
  bundleId: string
  bundlePath: string
  created_at?: string
  updated_at?: string
}

type SkillScope = 'personal' | 'team'
type TeamSkillInstallStatus = 'not_installed' | 'installed' | 'update_available' | 'personal_newer'
type PersonalSkillCopyInfo = {
  bundlePath: string
  created_at?: string
  updated_at?: string
}

const MarkdownPreview = lazy(() => import('@uiw/react-markdown-preview/nohighlight'))

const TEAM_SELECTION_KEY = 'vola:selected-team-id'
const SKILL_SCOPE_KEY = 'vola:skills-scope'

function titleFromPath(path: string) {
  const name = path.split('/').filter(Boolean).pop() || path
  return name.replace(/\.[^.]+$/, '').replace(/[-_]/g, ' ')
}

function bundleIdFromSkillPath(path: string) {
  return skillBundlePathFromSkillPath(path).replace(/^\/skills\/?/, '')
}

function isEditableFile(entry: FileNode) {
  if (entry.is_dir) return false
  return isTextLikeFile(entry.name, entry.mime_type)
}

function normalizeBundleName(value: string) {
  return value.trim().replace(/^\/+|\/+$/g, '').replace(/\s+/g, '-')
}

function skillStarterMarkdown(name: string) {
  return `---
name: ${name}
description:
---

# ${name}

## Use when

Describe when this skill should be used.

## Avoid when

Describe when this skill should not be used.
`
}

function stripMarkdownFrontmatter(content?: string | null) {
  const raw = `${content || ''}`.trim()
  if (!raw.startsWith('---')) return raw
  return raw.replace(/^---\s*\n[\s\S]*?\n---\s*\n?/, '').trim()
}

const SKILL_STARTER_PACKS = [
  {
    id: 'engineering-review-pack',
    name: 'engineering-review-pack',
    titleZh: '研发评审包',
    titleEn: 'Engineering Review Pack',
    descriptionZh: '把代码评审、测试说明、上线风险记录成团队可复用 Skill。',
    descriptionEn: 'Capture code review, testing notes, and release risk as reusable team skills.',
    tags: ['review', 'engineering', 'release'],
    skills: [
      {
        name: 'code-review-checklist',
        title: 'Code Review Checklist',
        description: 'Review code changes with the team baseline.',
        body: `## Use when
- Reviewing pull requests or local diffs.
- Checking test coverage, migration notes, and release risks.

## Checklist
- Scope matches the request.
- Tests cover changed behavior.
- Security and path handling are explicit.
- User-facing changes are documented.

## Output
- Findings first, ordered by severity.
- Mention missing tests or unverified areas.
`,
      },
      {
        name: 'release-readiness',
        title: 'Release Readiness',
        description: 'Prepare a small-team release note and verification plan.',
        body: `## Use when
- Preparing a production or desktop release.
- Summarizing what changed and how it was verified.

## Checklist
- Changed behavior.
- Migration or config impact.
- Verification commands.
- Rollback notes.

## Output
- User-visible changes.
- Verification result.
- Known limits.
`,
      },
    ],
  },
  {
    id: 'support-knowledge-pack',
    name: 'support-knowledge-pack',
    titleZh: '客户支持知识包',
    titleEn: 'Support Knowledge Pack',
    descriptionZh: '整理 FAQ、排查步骤和回复草稿，适合客服与交付团队。',
    descriptionEn: 'Organize FAQ, troubleshooting steps, and reply drafts for support teams.',
    tags: ['support', 'faq', 'customer'],
    skills: [
      {
        name: 'support-triage',
        title: 'Support Triage',
        description: 'Classify a customer issue and prepare next steps.',
        body: `## Use when
- A customer reports a bug, setup problem, or confusing workflow.

## Checklist
- Product area.
- User impact.
- Reproduction status.
- Logs, screenshots, or data needed.

## Output
- Issue summary.
- Severity.
- Next question or action.
`,
      },
      {
        name: 'support-reply-draft',
        title: 'Support Reply Draft',
        description: 'Draft a clear customer reply from known facts.',
        body: `## Use when
- Writing a reply based on confirmed product behavior.

## Rules
- Do not promise fixes without owner confirmation.
- Separate confirmed facts from assumptions.
- Keep the reply short and concrete.
`,
      },
    ],
  },
  {
    id: 'team-playbook-pack',
    name: 'team-playbook-pack',
    titleZh: '团队工作流包',
    titleEn: 'Team Workflow Pack',
    descriptionZh: '保存会议纪要、项目交接和决策记录的通用模板。',
    descriptionEn: 'Store reusable meeting, handoff, and decision-record templates.',
    tags: ['playbook', 'handoff', 'meeting'],
    skills: [
      {
        name: 'meeting-notes',
        title: 'Meeting Notes',
        description: 'Turn meeting notes into decisions, owners, and follow-ups.',
        body: `## Use when
- Summarizing a team meeting or customer call.

## Output
- Decisions.
- Open questions.
- Owners and dates.
- Follow-up draft.
`,
      },
      {
        name: 'project-handoff',
        title: 'Project Handoff',
        description: 'Prepare a concise project handoff for another agent or teammate.',
        body: `## Use when
- Passing work to another teammate or AI tool.

## Output
- Current state.
- Files or docs involved.
- Commands already run.
- Risks and next actions.
`,
      },
    ],
  },
]

function skillPackMarkdown(pack: typeof SKILL_STARTER_PACKS[number], item: typeof SKILL_STARTER_PACKS[number]['skills'][number]) {
  return `---
name: ${item.name}
description: ${item.description}
tags:
${pack.tags.map((tag) => `  - ${tag}`).join('\n')}
---

# ${item.title}

${item.body}`
}

function skillPackTargetName(pack: typeof SKILL_STARTER_PACKS[number], item: typeof SKILL_STARTER_PACKS[number]['skills'][number]) {
  return normalizeBundleName(`${pack.name}-${item.name}`)
}

function skillPackTargetBundlePath(pack: typeof SKILL_STARTER_PACKS[number], item: typeof SKILL_STARTER_PACKS[number]['skills'][number]) {
  return `/skills/${skillPackTargetName(pack, item)}`
}

function normalizeSkillPath(path: string) {
  return skillBundlePathFromSkillPath(path).replace(/\/+$/g, '')
}

function dateMillis(value?: string) {
  if (!value) return 0
  const parsed = Date.parse(value)
  return Number.isFinite(parsed) ? parsed : 0
}

function personalSkillCopyLookup(skills: SkillSummary[], skillsRoot: FileNode | null) {
  const folderLookup = (skillsRoot?.children || []).reduce<Record<string, FileNode>>((acc, child) => {
    acc[normalizeSkillPath(child.path)] = child
    return acc
  }, {})
  return skills
    .filter((skill) => skill.path.startsWith('/skills/'))
    .reduce<Record<string, PersonalSkillCopyInfo>>((acc, skill) => {
      const bundlePath = normalizeSkillPath(skill.bundle_path || skillBundlePathFromSkillPath(skill.path))
      const folder = folderLookup[bundlePath]
      acc[bundlePath] = {
        bundlePath,
        created_at: folder?.created_at,
        updated_at: folder?.updated_at || folder?.created_at,
      }
      return acc
    }, {})
}

function teamSkillSubscriptionLookup(items: TeamSkillSubscriptionStatus[]) {
  return items.reduce<Record<string, TeamSkillSubscriptionStatus>>((acc, item) => {
    acc[normalizeSkillPath(item.source_path)] = item
    return acc
  }, {})
}

function teamSkillPublicationLookup(items: TeamSkillPublication[]) {
  return items.reduce<Record<string, TeamSkillPublication>>((acc, item) => {
    acc[normalizeSkillPath(item.skill_path)] = item
    return acc
  }, {})
}

function defaultTeamSkillPublication(skill: SkillBundle): TeamSkillPublication {
  return {
    skill_path: normalizeSkillPath(skill.bundlePath || skill.path),
    status: 'published',
    visibility: 'team',
    implicit: true,
  }
}

function teamSkillInstallStatus(
  skill: SkillBundle,
  personalLookup: Record<string, PersonalSkillCopyInfo>,
  subscriptions: Record<string, TeamSkillSubscriptionStatus> = {},
): TeamSkillInstallStatus {
  const bundlePath = normalizeSkillPath(skill.bundlePath || skill.path)
  const subscription = subscriptions[bundlePath]
  if (subscription) {
    if (subscription.update_available) return 'update_available'
    return 'installed'
  }
  const personal = personalLookup[bundlePath]
  if (!personal) return 'not_installed'
  const teamUpdatedAt = dateMillis(skill.updated_at || skill.created_at)
  const personalUpdatedAt = dateMillis(personal.updated_at || personal.created_at)
  if (teamUpdatedAt && personalUpdatedAt && teamUpdatedAt > personalUpdatedAt + 1000) return 'update_available'
  if (teamUpdatedAt && personalUpdatedAt && personalUpdatedAt > teamUpdatedAt + 1000) return 'personal_newer'
  return 'installed'
}

function teamSkillInstallLabel(status: TeamSkillInstallStatus, tx: (zh: string, en: string) => string) {
  if (status === 'not_installed') return tx('未安装到个人', 'Not installed')
  if (status === 'update_available') return tx('团队有新版', 'Team update available')
  if (status === 'personal_newer') return tx('个人副本较新', 'Personal copy newer')
  return tx('已安装到个人', 'Installed')
}

function teamSkillInstallHint(status: TeamSkillInstallStatus, tx: (zh: string, en: string) => string) {
  if (status === 'not_installed') return tx('安装后可在个人空间分配给 Codex、Claude、Cursor 等工具。', 'Install it into your personal space, then assign it to Codex, Claude, Cursor, and other tools.')
  if (status === 'update_available') return tx('团队版本更新了，可以把个人副本更新到团队版本。', 'The team version changed; update your personal copy when ready.')
  if (status === 'personal_newer') return tx('你的个人副本比团队版本新，建议人工确认后再覆盖。', 'Your personal copy is newer than the team version. Review before overwriting.')
  return tx('个人空间已有同名 Skill，可直接用于 Agent 分配。', 'A matching personal skill is available for agent assignment.')
}

function teamSkillInstallActionLabel(status: TeamSkillInstallStatus, tx: (zh: string, en: string) => string) {
  if (status === 'not_installed') return tx('安装到个人', 'Install')
  if (status === 'update_available') return tx('更新个人副本', 'Update copy')
  return ''
}

function teamSkillPublicationLabel(publication: TeamSkillPublication, tx: (zh: string, en: string) => string) {
  if (publication.status === 'archived') return tx('已归档', 'Archived')
  if (publication.status === 'published' && publication.visibility === 'team') return publication.implicit ? tx('团队可见', 'Team visible') : tx('已发布', 'Published')
  return tx('草稿', 'Draft')
}

function teamSkillReviewLabel(publication: TeamSkillPublication, tx: (zh: string, en: string) => string) {
  if (publication.review_status === 'requested') return tx('待审查', 'Review requested')
  if (publication.review_status === 'approved') return tx('已通过', 'Approved')
  if (publication.review_status === 'changes_requested') return tx('需修改', 'Changes requested')
  return ''
}

function assignmentLookup(assignments: SkillAgentAssignment[]) {
  return assignments.reduce<Record<string, Set<string>>>((acc, item) => {
    acc[item.agent_id] = new Set((item.skill_paths || []).map(normalizeSkillPath))
    return acc
  }, {})
}

function normalizeAssignments(assignments: SkillAgentAssignment[], agentIds: string[]) {
  const lookup = assignmentLookup(assignments)
  return agentIds.map((agentId) => ({
    agent_id: agentId,
    skill_paths: Array.from(lookup[agentId] || []).sort(),
  }))
}

function diffSkillPaths(saved: Set<string>, draft: Set<string>) {
  const added: string[] = []
  const removed: string[] = []
  const kept: string[] = []
  draft.forEach((path) => {
    if (saved.has(path)) kept.push(path)
    else added.push(path)
  })
  saved.forEach((path) => {
    if (!draft.has(path)) removed.push(path)
  })
  return {
    added: added.sort(),
    removed: removed.sort(),
    kept: kept.sort(),
  }
}

function syncActionClass(action: string) {
  if (action === 'add') return 'preview-action preview-action-create'
  if (action === 'update') return 'preview-action preview-action-update'
  if (action === 'delete') return 'preview-action preview-action-delete'
  if (action === 'export') return 'preview-action preview-action-update'
  if (action === 'conflict') return 'preview-action preview-action-conflict'
  return 'preview-action preview-action-skip'
}

function syncActionLabel(action: string, tx: (zh: string, en: string) => string) {
  if (action === 'add') return tx('新增', 'add')
  if (action === 'update') return tx('更新', 'update')
  if (action === 'unchanged') return tx('相同', 'same')
  if (action === 'missing') return tx('本地多出', 'extra')
  if (action === 'conflict') return tx('冲突', 'conflict')
  if (action === 'delete') return tx('清理', 'clean')
  if (action === 'export') return tx('导出', 'export')
  return action
}

function syncAgentSummaryText(agent: LocalSkillSyncResponse['agents'][number], tx: (zh: string, en: string) => string) {
  const summary = agent.summary
  return tx(
    `新增 ${summary.add} / 更新 ${summary.update} / 冲突 ${summary.conflict} / 需验证 ${summary.sync_risk || 0} / 可清理 ${summary.removable} / 可导出 ${summary.export}`,
    `add ${summary.add} / update ${summary.update} / conflicts ${summary.conflict} / verify ${summary.sync_risk || 0} / removable ${summary.removable} / export ${summary.export}`,
  )
}

function syncResponseTotal(response: LocalSkillSyncResponse | null) {
  if (!response) return { add: 0, update: 0, conflict: 0, removable: 0, export: 0, written: 0, deleted: 0, syncRisk: 0, blocked: 0, manual: 0 }
  return response.agents.reduce((acc, agent) => {
    acc.add += agent.summary.add
    acc.update += agent.summary.update
    acc.conflict += agent.summary.conflict
    acc.removable += agent.summary.removable
    acc.export += agent.summary.export
    acc.written += agent.summary.written
    acc.deleted += agent.summary.deleted
    acc.syncRisk += agent.summary.sync_risk || 0
    acc.blocked += agent.summary.blocked || 0
    acc.manual += agent.summary.manual_required || 0
    return acc
  }, { add: 0, update: 0, conflict: 0, removable: 0, export: 0, written: 0, deleted: 0, syncRisk: 0, blocked: 0, manual: 0 })
}

function learningStatusLabel(status: string, tx: (zh: string, en: string) => string) {
  if (status === 'needs_summary') return tx('缺用途说明', 'Needs summary')
  if (status === 'needs_validation') return tx('需验证', 'Needs validation')
  if (status === 'ready') return tx('可用', 'Ready')
  return status
}

function qualityStatusLabel(status: string | undefined, tx: (zh: string, en: string) => string) {
  if (status === 'blocked') return tx('阻断', 'Blocked')
  if (status === 'manual_required') return tx('需审查', 'Review')
  if (status === 'warning') return tx('提醒', 'Warning')
  if (status === 'passed') return tx('通过', 'Passed')
  return tx('未评估', 'Unknown')
}

function learningRunStatusLabel(status: string, tx: (zh: string, en: string) => string) {
  if (status === 'completed') return tx('已完成', 'Completed')
  if (status === 'running') return tx('生成中', 'Running')
  if (status === 'failed') return tx('失败', 'Failed')
  return status
}

function conversionActionClass(action: string) {
  if (action === 'convert') return 'preview-action preview-action-update'
  if (action === 'copy') return 'preview-action preview-action-create'
  if (action === 'generate') return 'preview-action preview-action-skip'
  if (action === 'conflict') return 'preview-action preview-action-conflict'
  return 'preview-action preview-action-skip'
}

function conversionActionLabel(action: string, tx: (zh: string, en: string) => string) {
  if (action === 'convert') return tx('转换', 'convert')
  if (action === 'copy') return tx('复制', 'copy')
  if (action === 'generate') return tx('生成', 'generate')
  if (action === 'conflict') return tx('冲突', 'conflict')
  return action
}

function defaultConversionTargetPath(sourcePath: string, targetPlatform: 'claude-code' | 'codex') {
  const clean = normalizeSkillPath(sourcePath || '/skills/skill')
  const suffix = targetPlatform === 'codex' ? 'codex' : 'claude'
  return `${clean}-${suffix}`
}

function emptyTreeNode(path: string): FileNode {
  const normalized = path.startsWith('/') ? path : `/${path}`
  return {
    path: normalized,
    name: normalized.split('/').filter(Boolean).pop() || '/',
    is_dir: true,
    children: [],
  }
}

function teamMatches(team: Team, value: string) {
  return team.id === value || team.slug === value
}

function dataSkillsRoute(teamID?: string) {
  return teamID ? `/skills?team=${encodeURIComponent(teamID)}` : '/skills'
}

export default function DataSkillsPage() {
  const { locale, tx } = useI18n()
  const navigate = useNavigate()
  const location = useLocation()
  const params = useParams()
  const bundleKey = (params.bundleKey || '').trim()
  const query = useMemo(() => new URLSearchParams(location.search), [location.search])
  const currentRelativeDir = normalizeBundleRelativeDir(query.get('dir'))
  const currentBundlePath = bundleKey ? `/skills/${bundleKey}` : ''
  const currentBrowsePath = currentBundlePath ? bundleBrowsePath(currentBundlePath, currentRelativeDir) : ''
  const isBundleView = Boolean(currentBundlePath)

  const [skills, setSkills] = useState<SkillBundle[]>([])
  const [personalSkillCopies, setPersonalSkillCopies] = useState<Record<string, PersonalSkillCopyInfo>>({})
  const [teamSkillPublications, setTeamSkillPublications] = useState<TeamSkillPublication[]>([])
  const [teamSkillSubscriptions, setTeamSkillSubscriptions] = useState<TeamSkillSubscriptionStatus[]>([])
  const [bundleNode, setBundleNode] = useState<FileNode | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [selectedBundlePath, setSelectedBundlePath] = useState<string | null>(null)
  const [skillDetailOpen, setSkillDetailOpen] = useState(false)
  const [skillDetailBundleNode, setSkillDetailBundleNode] = useState<FileNode | null>(null)
  const [skillDetailDocumentNode, setSkillDetailDocumentNode] = useState<FileNode | null>(null)
  const [skillDetailLoading, setSkillDetailLoading] = useState(false)
  const [skillDetailError, setSkillDetailError] = useState('')
  const [selectedEntryPath, setSelectedEntryPath] = useState<string | null>(null)
  const [showNewForm, setShowNewForm] = useState(false)
  const [newBundleName, setNewBundleName] = useState('new-skill')
  const [creating, setCreating] = useState(false)
  const [creatingPackID, setCreatingPackID] = useState('')
  const [sortKey, setSortKey] = useState<MaterialsSortKey>('updated_at')
  const [sortDir, setSortDir] = useState<MaterialsSortDir>('desc')
  const [sourceFilter, setSourceFilter] = useState('all')
  const [tagFilter, setTagFilter] = useState('')
  const [teams, setTeams] = useState<Team[]>([])
  const [skillScope, setSkillScope] = useState<SkillScope>(() => {
    if (typeof window === 'undefined') return 'personal'
    const queryTeam = new URLSearchParams(window.location.search).get('team')
    if (queryTeam) return 'team'
    return window.localStorage.getItem(SKILL_SCOPE_KEY) === 'team' ? 'team' : 'personal'
  })
  const [selectedTeamID, setSelectedTeamID] = useState(() => {
    if (typeof window === 'undefined') return ''
    return new URLSearchParams(window.location.search).get('team') || window.localStorage.getItem(TEAM_SELECTION_KEY) || ''
  })
  const [assignmentState, setAssignmentState] = useState<SkillAssignmentsState | null>(null)
  const [assignmentDraft, setAssignmentDraft] = useState<SkillAgentAssignment[]>([])
  const [learningSummary, setLearningSummary] = useState<SkillLearningSummary | null>(null)
  const [learningNotes, setLearningNotes] = useState<SkillLearningNote[]>([])
  const [learningRunBusy, setLearningRunBusy] = useState(false)
  const [learningRunMessage, setLearningRunMessage] = useState('')
  const [learningRunError, setLearningRunError] = useState('')
  const [pendingGrowthProposalCount, setPendingGrowthProposalCount] = useState(0)
  const [recommendQuery, setRecommendQuery] = useState('')
  const [recommendResult, setRecommendResult] = useState<SkillLearningSummary | null>(null)
  const [recommendBusy, setRecommendBusy] = useState(false)
  const [recommendError, setRecommendError] = useState('')
  const [assignmentSaving, setAssignmentSaving] = useState(false)
  const [assignmentMessage, setAssignmentMessage] = useState('')
  const [assignmentError, setAssignmentError] = useState('')
  const [localMode, setLocalMode] = useState(false)
  const [skillSyncPreview, setSkillSyncPreview] = useState<LocalSkillSyncResponse | null>(null)
  const [skillSyncBusy, setSkillSyncBusy] = useState<'preview' | 'apply' | 'cleanup' | ''>('')
  const [skillExportBusy, setSkillExportBusy] = useState('')
  const [skillSyncMessage, setSkillSyncMessage] = useState('')
  const [skillSyncError, setSkillSyncError] = useState('')
  const [qualityReviewAcknowledged, setQualityReviewAcknowledged] = useState(false)
  const [scopeMessage, setScopeMessage] = useState('')
  const [copyingSkillPath, setCopyingSkillPath] = useState('')
  const [copiedSkillPath, setCopiedSkillPath] = useState('')
  const [teamSkillPublishingPath, setTeamSkillPublishingPath] = useState('')
  const [showDiffModal, setShowDiffModal] = useState(false)
  const [diffFiles, setDiffFiles] = useState<SkillDiffFileItem[]>([])
  const [diffTargetSkillPath, setDiffTargetSkillPath] = useState('')
  const [diffSourceSkillPath, setDiffSourceSkillPath] = useState('')
  const [backupsList, setBackupsList] = useState<any[]>([])
  const [rollbackSkillPath, setRollbackSkillPath] = useState('')
  const [showRollbackModal, setShowRollbackModal] = useState(false)
  const [rollingBack, setRollingBack] = useState(false)
  const [bulkUpdatingTeamSkills, setBulkUpdatingTeamSkills] = useState(false)
  const [conversionSourcePath, setConversionSourcePath] = useState('')
  const [conversionSourcePlatform, setConversionSourcePlatform] = useState<'claude-code' | 'codex'>('claude-code')
  const [conversionTargetPlatform, setConversionTargetPlatform] = useState<'claude-code' | 'codex'>('codex')
  const [conversionTargetPath, setConversionTargetPath] = useState('')
  const [conversionOverwrite, setConversionOverwrite] = useState(false)
  const [conversionPreview, setConversionPreview] = useState<SkillConversionResponse | null>(null)
  const [conversionBusy, setConversionBusy] = useState<'preview' | 'apply' | ''>('')
  const [conversionMessage, setConversionMessage] = useState('')
  const [conversionError, setConversionError] = useState('')
  const { activeMenuId, closeMenu, isMenuOpen, toggleMenu } = useResourceCardMenu()
  const [activeTab, setActiveTab] = useState<'library' | 'learning' | 'assignments'>('library')
  const [showLibraryTools, setShowLibraryTools] = useState(false)
  const [isCompactSkillLayout, setIsCompactSkillLayout] = useState(() => (typeof window === 'undefined' ? false : window.innerWidth < 1040))

  const changeActiveTab = (next: 'library' | 'learning' | 'assignments') => {
    setActiveTab(next)
    window.requestAnimationFrame(() => window.scrollTo({ top: 0, behavior: 'smooth' }))
  }

  const selectedTeam = useMemo(
    () => teams.find((team) => teamMatches(team, selectedTeamID)) || null,
    [selectedTeamID, teams],
  )
  const activeTeamID = skillScope === 'team' ? selectedTeam?.id || '' : ''
  const activeTeamCanWrite = skillScope !== 'team' || Boolean(selectedTeam?.can_write)
  const skillScopeLabel = skillScope === 'team' && selectedTeam
    ? `${selectedTeam.name} / ${selectedTeam.slug}`
    : tx('个人空间', 'Personal')
  const canWriteCurrentScope = activeTeamCanWrite

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const searchParams = new URLSearchParams(location.search)
      const queryTeamID = searchParams.get('team') || ''
      const teamList = await api.getTeams().catch(() => [] as Team[])
      const requestedTeamID = queryTeamID || selectedTeamID || (typeof window !== 'undefined' ? window.localStorage.getItem(TEAM_SELECTION_KEY) || '' : '')
      const requestedScope: SkillScope = queryTeamID ? 'team' : skillScope
      const nextTeam = teamList.find((team) => teamMatches(team, requestedTeamID)) || (requestedScope === 'team' ? teamList[0] || null : null)
      const nextScope: SkillScope = requestedScope === 'team' && nextTeam ? 'team' : 'personal'
      const teamID = nextScope === 'team' && nextTeam ? nextTeam.id : ''

      setTeams(teamList)
      setSkillScope(nextScope)
      setSelectedTeamID(teamID)
      if (typeof window !== 'undefined') {
        window.localStorage.setItem(SKILL_SCOPE_KEY, nextScope)
        if (teamID) window.localStorage.setItem(TEAM_SELECTION_KEY, teamID)
      }

      if (isBundleView) {
        const node = teamID ? await api.getTeamTree(teamID, currentBrowsePath) : await api.getTree(currentBrowsePath)
        setBundleNode(node)
        setSkills([])
        setAssignmentState(null)
        setAssignmentDraft([])
        setLearningSummary(null)
        closeMenu()
        setSelectedEntryPath(null)
        setSkillDetailOpen(false)
        setSkillDetailBundleNode(null)
        setSkillDetailDocumentNode(null)
        setSkillDetailError('')
        return
      }

      const [skillData, skillsRootResult, assignments, learning, notes, growthProposals, publicConfig, personalSkillData, personalSkillsRoot, publications, subscriptions] = await Promise.all([
        teamID ? api.getTeamSkills(teamID) : api.getSkills(),
        (teamID ? api.getTeamTree(teamID, '/skills') : api.getTree('/skills')).catch(() => emptyTreeNode('/skills')),
        api.getSkillAssignments(teamID || undefined),
        api.getSkillLearningSummary(teamID || undefined),
        api.getSkillLearningNotes(teamID || undefined, 14).catch(() => ({ notes: [] })),
        api.getGrowthProposals(teamID || undefined, 'pending_review').catch(() => ({ proposals: [] })),
        api.getPublicConfig(),
        teamID ? api.getSkills().catch(() => [] as SkillSummary[]) : Promise.resolve([] as SkillSummary[]),
        teamID ? api.getTree('/skills').catch(() => emptyTreeNode('/skills')) : Promise.resolve(emptyTreeNode('/skills')),
        teamID ? api.getTeamSkillPublications(teamID).catch(() => ({ publications: [] as TeamSkillPublication[] })) : Promise.resolve({ publications: [] as TeamSkillPublication[] }),
        teamID ? api.getTeamSkillSubscriptions(teamID).catch(() => ({ subscriptions: [] as TeamSkillSubscriptionStatus[] })) : Promise.resolve({ subscriptions: [] as TeamSkillSubscriptionStatus[] }),
      ])
      const skillsRoot = skillsRootResult || emptyTreeNode('/skills')

      const folderLookup = (skillsRoot.children || []).reduce<Record<string, FileNode>>((acc, child) => {
        acc[child.path] = child
        return acc
      }, {})

      const bundles = skillData
        .filter((skill) => skill.path.startsWith('/skills/'))
        .map((skill) => {
          const bundlePath = skillBundlePathFromSkillPath(skill.path)
          const folder = folderLookup[bundlePath]
          return {
            ...skill,
            bundleId: bundleIdFromSkillPath(skill.path),
            bundlePath,
            created_at: folder?.created_at,
            updated_at: folder?.updated_at || folder?.created_at,
          }
        })

      const firstBundlePath = bundles[0] ? normalizeSkillPath(bundles[0].bundlePath || bundles[0].path) : ''

      setSkills(bundles)
      setPersonalSkillCopies(teamID ? personalSkillCopyLookup(personalSkillData, personalSkillsRoot) : {})
      setTeamSkillPublications(teamID ? publications.publications || [] : [])
      setTeamSkillSubscriptions(teamID ? subscriptions.subscriptions || [] : [])
      setLocalMode(Boolean(publicConfig.local_mode))
      setAssignmentState(assignments)
      setLearningSummary(learning)
      setLearningNotes(notes.notes || [])
      setPendingGrowthProposalCount(growthProposals.proposals?.length || 0)
      setLearningRunMessage('')
      setLearningRunError('')
      setRecommendResult(null)
      setRecommendError('')
      setAssignmentDraft(normalizeAssignments(assignments.assignments || [], (assignments.agents || []).map((agent) => agent.id)))
      setConversionSourcePath((value) => value || firstBundlePath)
      setConversionTargetPath((value) => value || (firstBundlePath ? defaultConversionTargetPath(firstBundlePath, 'codex') : ''))
      setAssignmentMessage('')
      setAssignmentError('')
      setSkillSyncPreview(null)
      setSkillSyncMessage('')
      setSkillSyncError('')
      setQualityReviewAcknowledged(false)
      setScopeMessage('')
      setTeamSkillPublishingPath('')
      setBundleNode(null)
      closeMenu()
      setSelectedBundlePath(null)
      setSkillDetailOpen(false)
      setSkillDetailBundleNode(null)
      setSkillDetailDocumentNode(null)
      setSkillDetailError('')
    } catch (err: any) {
      setError(err.message || tx('加载技能失败', 'Failed to load skills'))
    } finally {
      setLoading(false)
    }
  }, [closeMenu, currentBrowsePath, isBundleView, location.search, selectedTeamID, skillScope, tx])

  const scopedGetNode = useCallback((path: string) => (
    activeTeamID ? api.getTeamTree(activeTeamID, path) : api.getTree(path)
  ), [activeTeamID])

  const scopedDeleteNode = useCallback((path: string) => (
    activeTeamID ? api.deleteTeamTree(activeTeamID, path) : api.deleteTree(path)
  ), [activeTeamID])

  const clearScopeMessages = useCallback(() => {
    setError('')
    setAssignmentMessage('')
    setAssignmentError('')
    setSkillSyncPreview(null)
    setSkillSyncMessage('')
    setSkillSyncError('')
    setQualityReviewAcknowledged(false)
    setScopeMessage('')
    setConversionPreview(null)
    setConversionMessage('')
    setConversionError('')
    setRecommendResult(null)
    setRecommendError('')
    setLearningRunMessage('')
    setLearningRunError('')
    closeMenu()
  }, [closeMenu])

  const navigateToCurrentView = useCallback((teamID?: string) => {
    if (isBundleView) {
      navigate(dataSkillBundleRoute(bundleKey, currentRelativeDir, teamID), { replace: true })
      return
    }
    navigate(dataSkillsRoute(teamID), { replace: true })
  }, [bundleKey, currentRelativeDir, isBundleView, navigate])

  const selectPersonalScope = useCallback(() => {
    setSkillScope('personal')
    setSelectedTeamID('')
    if (typeof window !== 'undefined') {
      window.localStorage.setItem(SKILL_SCOPE_KEY, 'personal')
    }
    clearScopeMessages()
    navigateToCurrentView()
  }, [clearScopeMessages, navigateToCurrentView])

  const selectTeamScope = useCallback((teamID?: string) => {
    const savedTeamID = typeof window !== 'undefined' ? window.localStorage.getItem(TEAM_SELECTION_KEY) || '' : ''
    const nextTeam = teams.find((team) => teamMatches(team, teamID || selectedTeamID || savedTeamID)) || selectedTeam || teams[0] || null
    if (!nextTeam) {
      setError(tx('还没有可用团队。', 'No team is available yet.'))
      return
    }
    setSkillScope('team')
    setSelectedTeamID(nextTeam.id)
    if (typeof window !== 'undefined') {
      window.localStorage.setItem(SKILL_SCOPE_KEY, 'team')
      window.localStorage.setItem(TEAM_SELECTION_KEY, nextTeam.id)
    }
    clearScopeMessages()
    navigateToCurrentView(nextTeam.id)
  }, [clearScopeMessages, navigateToCurrentView, selectedTeam, selectedTeamID, teams, tx])

  const {
    closeDialog: closeDeleteDialog,
    confirmDelete,
    dialog: deleteDialog,
    requestDelete,
    submitting: deleteSubmitting,
  } = useTreeDeleteDialog({ tx, onDeleted: load, getNode: scopedGetNode, deleteNode: scopedDeleteNode })

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    const onResize = () => {
      setIsCompactSkillLayout(window.innerWidth < 1040)
    }
    onResize()
    window.addEventListener('resize', onResize)
    return () => window.removeEventListener('resize', onResize)
  }, [])

  useEffect(() => {
    if (!isCompactSkillLayout) setSkillDetailOpen(false)
  }, [isCompactSkillLayout])

  useEffect(() => {
    if (!skillDetailOpen) return undefined
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setSkillDetailOpen(false)
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [skillDetailOpen])

  const currentBundleContext = bundleNode?.bundle_context
  const bundleEntries = bundleNode?.children || []
  const selectedBundle = selectedBundlePath
    ? skills.find((skill) => normalizeSkillPath(skill.bundlePath || skill.path) === normalizeSkillPath(selectedBundlePath)) || null
    : null
  const selectedDeletePath = isBundleView ? selectedEntryPath : selectedBundle?.bundlePath || null
  const canDeleteSelection = Boolean(
    selectedDeletePath && canWriteCurrentScope && !(isBundleView ? currentBundleContext?.read_only : selectedBundle?.read_only),
  )

  const sortedSkills = useMemo(
    () =>
      sortMaterialsItems({
        items: skills,
        sortKey,
        sortDir,
        getName: (skill) => skill.name,
        getUpdatedAt: (skill) => skill.updated_at || skill.created_at,
      }),
    [skills, sortDir, sortKey],
  )
  const filteredSkills = useMemo(
    () => sortedSkills.filter((skill) => {
      if (!matchesSourceFilter(skillSource(skill), sourceFilter)) return false
      if (!tagFilter) return true
      return (skill.tags || []).some((tag) => tag.toLowerCase() === tagFilter)
    }),
    [sortedSkills, sourceFilter, tagFilter],
  )
  const skillLibraryStats = useMemo(() => {
    const learningItems = learningSummary?.items || []
    const qualityRisk = learningItems.filter((item) => (
      item.quality_status === 'blocked' ||
      item.quality_status === 'manual_required' ||
      Boolean(item.quality_findings?.length)
    )).length
    const richAssets = learningSummary?.stats?.rich_assets ?? learningItems.filter((item) => item.has_scripts || item.has_dependencies || item.has_external_refs).length
    return {
      total: skills.length,
      filtered: filteredSkills.length,
      ready: learningSummary?.stats?.ready ?? skills.length,
      assigned: learningSummary?.stats?.assigned ?? assignmentState?.assignments?.length ?? 0,
      richAssets,
      qualityRisk,
    }
  }, [assignmentState?.assignments?.length, filteredSkills.length, learningSummary, skills.length])
  const teamSkillSubscriptionByPath = useMemo(
    () => teamSkillSubscriptionLookup(teamSkillSubscriptions),
    [teamSkillSubscriptions],
  )
  const teamSkillPublicationByPath = useMemo(
    () => teamSkillPublicationLookup(teamSkillPublications),
    [teamSkillPublications],
  )
  const skillTagCloud = useMemo(() => {
    const counts = new Map<string, number>()
    skills.forEach((skill) => {
      ;(skill.tags || []).forEach((rawTag) => {
        const tag = rawTag.trim().toLowerCase()
        if (!tag) return
        counts.set(tag, (counts.get(tag) || 0) + 1)
      })
    })
    return Array.from(counts.entries())
      .map(([tag, count]) => ({ tag, count }))
      .sort((left, right) => right.count - left.count || left.tag.localeCompare(right.tag))
      .slice(0, 12)
  }, [skills])
  const skillCollections = useMemo(() => {
    const sourceCounts = new Map<string, number>()
    skills.forEach((skill) => {
      const source = skillSource(skill) || 'manual'
      sourceCounts.set(source, (sourceCounts.get(source) || 0) + 1)
    })
    const sourceEntries = Array.from(sourceCounts.entries())
      .map(([source, count]) => ({ kind: 'source' as const, value: source, count }))
      .sort((left, right) => right.count - left.count || left.value.localeCompare(right.value))
      .slice(0, 3)
    const tagEntries = skillTagCloud.slice(0, 3).map((item) => ({
      kind: 'tag' as const,
      value: item.tag,
      count: item.count,
    }))
    return [...sourceEntries, ...tagEntries]
  }, [skillTagCloud, skills])
  const existingSkillBundlePaths = useMemo(() => {
    return new Set(skills.map((skill) => normalizeSkillPath(skill.bundlePath || skill.path)))
  }, [skills])
  const teamInstallSummary = useMemo(() => {
    return skills.reduce((acc, skill) => {
      if (!activeTeamID) return acc
      const status = teamSkillInstallStatus(skill, personalSkillCopies, teamSkillSubscriptionByPath)
      acc[status] += 1
      return acc
    }, {
      not_installed: 0,
      installed: 0,
      update_available: 0,
      personal_newer: 0,
    } as Record<TeamSkillInstallStatus, number>)
  }, [activeTeamID, personalSkillCopies, skills, teamSkillSubscriptionByPath])
  const teamPublicationSummary = useMemo(() => {
    return skills.reduce((acc, skill) => {
      if (!activeTeamID) return acc
      const publication = teamSkillPublicationByPath[normalizeSkillPath(skill.bundlePath || skill.path)] || defaultTeamSkillPublication(skill)
      if (publication.status === 'archived') acc.archived += 1
      else if (publication.status === 'published' && publication.visibility === 'team') acc.published += 1
      else acc.draft += 1
      return acc
    }, { published: 0, draft: 0, archived: 0 })
  }, [activeTeamID, skills, teamSkillPublicationByPath])
  const skillSourceOptions = useMemo(
    () => buildSourceFilterOptions(skills, skillSource, locale),
    [locale, skills],
  )
  const savedAssignmentLookup = useMemo(
    () => assignmentLookup(assignmentState?.assignments || []),
    [assignmentState],
  )
  const draftAssignmentLookup = useMemo(
    () => assignmentLookup(assignmentDraft),
    [assignmentDraft],
  )
  const skillAgentTargets = useMemo(() => {
    const savedLookup = assignmentLookup(assignmentState?.assignments || [])
    const draftLookup = assignmentLookup(assignmentDraft)
    return (assignmentState?.agents || []).map((agent) => {
      const saved = savedLookup[agent.id] || new Set<string>()
      const draft = draftLookup[agent.id] || saved
      const selectedCount = draft.size
      const label = agent.supports_apply
        ? tx('可自动同步', 'Auto sync')
        : agent.export_supported
          ? tx('导出包', 'Export')
          : tx('仅分配', 'Assign only')
      const pathHint = agent.install_path_hint || agent.platform || agent.id
      return {
        id: agent.id,
        name: agent.name,
        selectedCount,
        label,
        pathHint,
        supportsApply: agent.supports_apply,
        exportSupported: agent.export_supported,
      }
    })
  }, [assignmentDraft, assignmentState, tx])
  const skillNameByPath = useMemo(
    () => skills.reduce<Record<string, string>>((acc, skill) => {
      acc[normalizeSkillPath(skill.bundlePath || skill.path)] = skill.name
      return acc
    }, {}),
    [skills],
  )
  const assignmentChanged = useMemo(() => {
    const agentIds = assignmentState?.agents?.map((agent) => agent.id) || []
    return agentIds.some((agentId) => {
      const saved = savedAssignmentLookup[agentId] || new Set<string>()
      const draft = draftAssignmentLookup[agentId] || new Set<string>()
      if (saved.size !== draft.size) return true
      for (const skillPath of draft) {
        if (!saved.has(skillPath)) return true
      }
      return false
    })
  }, [assignmentState, draftAssignmentLookup, savedAssignmentLookup])

  const sortedBundleEntries = useMemo(
    () =>
      sortMaterialsItems({
        items: bundleEntries,
        sortKey,
        sortDir,
        getName: (entry) => entry.name,
        getUpdatedAt: (entry) => entry.updated_at || entry.created_at,
        groupComparator: (left, right) => {
          if (left.name === 'SKILL.md' && right.name !== 'SKILL.md') return -1
          if (right.name === 'SKILL.md' && left.name !== 'SKILL.md') return 1
          if (left.is_dir !== right.is_dir) return left.is_dir ? -1 : 1
          return 0
        },
      }),
    [bundleEntries, sortDir, sortKey],
  )
  const filteredBundleEntries = useMemo(
    () => sortedBundleEntries.filter((entry) => matchesSourceFilter(fileNodeSource(entry), sourceFilter)),
    [sortedBundleEntries, sourceFilter],
  )
  const bundleSourceOptions = useMemo(
    () => buildSourceFilterOptions(bundleEntries, fileNodeSource, locale),
    [bundleEntries, locale],
  )

  const openBundleDetail = useCallback((bundleId: string, relativeDir = '') => {
    closeMenu()
    navigate(dataSkillBundleRoute(bundleId, relativeDir, activeTeamID))
  }, [activeTeamID, closeMenu, navigate])

  const openFileEditor = useCallback((path: string) => {
    closeMenu()
    navigate(dataFileEditorRoute(path, activeTeamID))
  }, [activeTeamID, closeMenu, navigate])

  const openBundleFolder = useCallback((path: string) => {
    if (!bundleKey) return
    openBundleDetail(bundleKey, bundleRelativeDirFromPath(currentBundlePath, path))
  }, [bundleKey, currentBundlePath, openBundleDetail])

  const handleDownloadZip = useCallback(async (path: string) => {
    closeMenu()
    try {
      if (activeTeamID) await api.downloadTeamTreeZip(activeTeamID, path)
      else await api.downloadTreeZip(path)
    } catch (err: any) {
      setError(err.message || tx('下载 ZIP 失败', 'Failed to download ZIP'))
    }
  }, [activeTeamID, closeMenu, tx])

  const copyTeamSkillToPersonal = useCallback(async (sourcePath: string, overwrite = false) => {
    if (!activeTeamID || copyingSkillPath) return
    const normalizedPath = normalizeSkillPath(sourcePath)
    setCopyingSkillPath(normalizedPath)
    setError('')
    setScopeMessage('')
    try {
      const response = await api.copyTeamSkillToPersonal(activeTeamID, normalizedPath, undefined, overwrite)
      setScopeMessage(tx(
        overwrite
          ? `已更新个人副本：${response.data.target_path}`
          : `已安装到个人空间：${response.data.target_path}`,
        overwrite
          ? `Personal copy updated: ${response.data.target_path}`
          : `Installed to personal space: ${response.data.target_path}`,
      ))
      void load()
    } catch (err: any) {
      setError(err.message || tx('安装到个人空间失败', 'Failed to install to personal space'))
    } finally {
      setCopyingSkillPath('')
    }
  }, [activeTeamID, copyingSkillPath, load, tx])

  const handleCopySkillAction = useCallback(async (sourcePath: string, overwrite: boolean) => {
    if (overwrite && activeTeamID) {
      const targetPath = normalizeSkillPath(sourcePath)
      setCopyingSkillPath(targetPath)
      try {
        const diffData = await api.diffTeamSkillSubscription(activeTeamID, targetPath, targetPath)
        setDiffFiles(diffData.files)
        setDiffTargetSkillPath(targetPath)
        setDiffSourceSkillPath(sourcePath)
        setShowDiffModal(true)
      } catch (err: any) {
        setError(err.message || tx('获取版本差异失败', 'Failed to fetch version diff'))
      } finally {
        setCopyingSkillPath('')
      }
    } else {
      void copyTeamSkillToPersonal(sourcePath, false)
    }
  }, [activeTeamID, copyTeamSkillToPersonal, tx])

  const handleOpenRollback = useCallback(async (targetPath: string) => {
    const skillName = targetPath.split('/').filter(Boolean).pop() || ''
    setError('')
    try {
      const tree = await api.getTree(`/settings/team-skill-backups/${skillName}`)
      const list = (tree.children || []).filter(item => !item.is_dir && item.name.endsWith('-backup.zip'))
      setBackupsList(list)
      setRollbackSkillPath(targetPath)
      setShowRollbackModal(true)
    } catch (err: any) {
      setError(tx('暂无该技能的历史备份记录', 'No backup records found for this skill'))
    }
  }, [tx])

  const handleRollbackExecute = useCallback(async (backupFilePath: string) => {
    if (!rollbackSkillPath) return
    setError('')
    setScopeMessage('')
    try {
      const resp = await api.rollbackTeamSkillSubscription(rollbackSkillPath, backupFilePath)
      if (resp.data.success) {
        setScopeMessage(tx('成功回滚到历史版本！', 'Successfully rolled back to historical version!'))
        setShowRollbackModal(false)
        void load()
      }
    } catch (err: any) {
      setError(err.message || tx('回滚失败', 'Failed to rollback'))
    }
  }, [rollbackSkillPath, load, tx])

  const updateTeamSkillPublication = useCallback(async (sourcePath: string, status: 'draft' | 'published' | 'archived') => {
    if (!activeTeamID || teamSkillPublishingPath) return
    const normalizedPath = normalizeSkillPath(sourcePath)
    const currentPublication = teamSkillPublicationByPath[normalizedPath]
    setTeamSkillPublishingPath(normalizedPath)
    setError('')
    setScopeMessage('')
    try {
      const response = await api.saveTeamSkillPublication(activeTeamID, {
        skill_path: normalizedPath,
        status,
        visibility: status === 'published' ? 'team' : 'private',
        version: currentPublication?.version,
        release_note: currentPublication?.release_note,
        note: currentPublication?.note,
      })
      setTeamSkillPublications(response.publications || [])
      setScopeMessage(status === 'published'
        ? tx('已发布给团队成员。', 'Published for team members.')
        : status === 'archived'
          ? tx('已归档，普通成员不会再看到它。', 'Archived. Regular members will no longer see it.')
          : tx('已转为草稿，仅管理员可见。', 'Moved to draft. Only admins can see it.'))
    } catch (err: any) {
      setError(err.message || tx('更新团队可见性失败', 'Failed to update team visibility'))
    } finally {
      setTeamSkillPublishingPath('')
    }
  }, [activeTeamID, teamSkillPublicationByPath, teamSkillPublishingPath, tx])

  const requestTeamSkillReview = useCallback(async (sourcePath: string) => {
    if (!activeTeamID || teamSkillPublishingPath) return
    const normalizedPath = normalizeSkillPath(sourcePath)
    setTeamSkillPublishingPath(normalizedPath)
    setError('')
    setScopeMessage('')
    try {
      await api.requestTeamSkillReview(activeTeamID, {
        asset_type: 'skill',
        skill_path: normalizedPath,
      })
      setScopeMessage(tx('已提交给管理员审查。', 'Review requested for admins.'))
      await load()
    } catch (err: any) {
      setError(err.message || tx('提交审查失败', 'Failed to request review'))
    } finally {
      setTeamSkillPublishingPath('')
    }
  }, [activeTeamID, load, teamSkillPublishingPath, tx])

  const resolveTeamSkillReview = useCallback(async (sourcePath: string, decision: 'approved' | 'changes_requested') => {
    if (!activeTeamID || teamSkillPublishingPath) return
    const normalizedPath = normalizeSkillPath(sourcePath)
    setTeamSkillPublishingPath(normalizedPath)
    setError('')
    setScopeMessage('')
    try {
      await api.resolveTeamSkillReview(activeTeamID, {
        asset_type: 'skill',
        skill_path: normalizedPath,
        decision,
      })
      setScopeMessage(decision === 'approved'
        ? tx('审查已通过，团队成员可见。', 'Review approved. Team members can see it.')
        : tx('已要求修改，普通成员暂不可见。', 'Changes requested. Regular members cannot see it yet.'))
      await load()
    } catch (err: any) {
      setError(err.message || tx('处理审查失败', 'Failed to resolve review'))
    } finally {
      setTeamSkillPublishingPath('')
    }
  }, [activeTeamID, load, teamSkillPublishingPath, tx])

  const updateAllTeamSkillCopies = useCallback(async () => {
    if (!activeTeamID || bulkUpdatingTeamSkills) return
    const updates = Object.values(teamSkillSubscriptionByPath).filter((item) => item.update_available && !item.source_missing)
    if (updates.length === 0) return
    setBulkUpdatingTeamSkills(true)
    setError('')
    setScopeMessage('')
    try {
      for (const item of updates) {
        await api.copyTeamSkillToPersonal(activeTeamID, item.source_path, item.target_path, true)
      }
      setScopeMessage(tx(`已更新 ${updates.length} 个个人 Skill 副本。`, `Updated ${updates.length} personal skill copies.`))
      await load()
    } catch (err: any) {
      setError(err.message || tx('批量更新个人副本失败', 'Failed to update personal copies'))
    } finally {
      setBulkUpdatingTeamSkills(false)
    }
  }, [activeTeamID, bulkUpdatingTeamSkills, load, teamSkillSubscriptionByPath, tx])

  const handleCreateSkill = async (event: FormEvent) => {
    event.preventDefault()
    const bundleName = normalizeBundleName(newBundleName)
    if (!bundleName) return
    if (!canWriteCurrentScope) {
      setError(tx('当前团队角色只能查看，不能创建 Skill。', 'Your current team role can only view skills.'))
      return
    }

    setCreating(true)
    setError('')
    try {
      const path = `/skills/${bundleName}/SKILL.md`
      if (activeTeamID) {
        await api.writeTeamTree(activeTeamID, path, {
          content: skillStarterMarkdown(bundleName),
          mimeType: 'text/markdown',
          metadata: { source: 'manual', team_id: activeTeamID },
        })
        if (selectedTeam?.can_manage_members) {
          await api.saveTeamSkillPublication(activeTeamID, {
            skill_path: `/skills/${bundleName}`,
            status: 'draft',
            visibility: 'private',
          }).catch(() => null)
        } else {
          await api.requestTeamSkillReview(activeTeamID, {
            asset_type: 'skill',
            skill_path: `/skills/${bundleName}`,
            note: 'Created by a team member.',
          }).catch(() => null)
        }
      } else {
        await api.writeTree(path, {
          content: skillStarterMarkdown(bundleName),
          mimeType: 'text/markdown',
          metadata: { source: 'manual' },
        })
      }
      setShowNewForm(false)
      setNewBundleName('new-skill')
      navigate(dataFileEditorRoute(path, activeTeamID))
    } catch (err: any) {
      setError(err.message || tx('新建技能失败', 'Failed to create skill'))
    } finally {
      setCreating(false)
    }
  }

  const createSkillStarterPack = async (pack: typeof SKILL_STARTER_PACKS[number]) => {
    if (!canWriteCurrentScope || creatingPackID) return
    setCreatingPackID(pack.id)
    setError('')
    setScopeMessage('')
    try {
      let created = 0
      let skipped = 0
      for (const item of pack.skills) {
        const bundlePath = skillPackTargetBundlePath(pack, item)
        if (existingSkillBundlePaths.has(bundlePath)) {
          skipped += 1
          continue
        }
        const path = `${bundlePath}/SKILL.md`
        const content = skillPackMarkdown(pack, item)
        const metadata = { source: 'starter-pack', starter_pack: pack.id, tags: pack.tags }
        if (activeTeamID) {
          await api.writeTeamTree(activeTeamID, path, {
            content,
            mimeType: 'text/markdown',
            metadata: { ...metadata, team_id: activeTeamID },
          })
          if (selectedTeam?.can_manage_members) {
            await api.saveTeamSkillPublication(activeTeamID, {
              skill_path: bundlePath,
              status: 'draft',
              visibility: 'private',
              version: 'v0.1.0',
              release_note: tx('资料包模板，等待团队按实际流程改写。', 'Starter pack template; customize it for the team workflow.'),
            }).catch(() => null)
          } else {
            await api.requestTeamSkillReview(activeTeamID, {
              asset_type: 'skill',
              skill_path: bundlePath,
              note: 'Created from Vola starter pack.',
            }).catch(() => null)
          }
        } else {
          await api.writeTree(path, {
            content,
            mimeType: 'text/markdown',
            metadata,
          })
        }
        created += 1
      }
      setScopeMessage(created > 0
        ? tx(`已创建 ${created} 个资料包 Skill，${skipped} 个已存在。`, `Created ${created} starter-pack skills; ${skipped} already existed.`)
        : tx('这个资料包里的 Skill 已经存在。', 'All skills in this starter pack already exist.'))
      await load()
    } catch (err: any) {
      setError(err.message || tx('创建资料包失败', 'Failed to create starter pack'))
    } finally {
      setCreatingPackID('')
    }
  }

  const toggleSkillAssignment = (agentId: string, skillPath: string) => {
    if (!canWriteCurrentScope) return
    const normalizedPath = normalizeSkillPath(skillPath)
    setAssignmentMessage('')
    setAssignmentError('')
    setSkillSyncPreview(null)
    setSkillSyncMessage('')
    setSkillSyncError('')
    setAssignmentDraft((current) => {
      const agentIds = assignmentState?.agents?.map((agent) => agent.id) || []
      const next = normalizeAssignments(current, agentIds)
      const index = next.findIndex((item) => item.agent_id === agentId)
      if (index < 0) return next
      const paths = new Set(next[index].skill_paths)
      if (paths.has(normalizedPath)) {
        paths.delete(normalizedPath)
      } else {
        paths.add(normalizedPath)
      }
      next[index] = {
        ...next[index],
        skill_paths: Array.from(paths).sort(),
      }
      return next
    })
  }

  const resetSkillAssignments = () => {
    const agentIds = assignmentState?.agents?.map((agent) => agent.id) || []
    setAssignmentDraft(normalizeAssignments(assignmentState?.assignments || [], agentIds))
    setAssignmentMessage('')
    setAssignmentError('')
    setSkillSyncPreview(null)
    setSkillSyncMessage('')
    setSkillSyncError('')
  }

  const runSkillRecommendation = async (event: FormEvent) => {
    event.preventDefault()
    const queryText = recommendQuery.trim()
    if (!queryText) return
    setRecommendBusy(true)
    setRecommendError('')
    try {
      const result = await api.recommendSkills(queryText, activeTeamID || undefined)
      setRecommendResult(result)
    } catch (err: any) {
      setRecommendError(err.message || tx('推荐 Skill 失败', 'Failed to recommend skills'))
    } finally {
      setRecommendBusy(false)
    }
  }

  const createLearningRun = async () => {
    if (learningRunBusy) return
    setLearningRunBusy(true)
    setLearningRunError('')
    setLearningRunMessage('')
    try {
      const response = await api.createSkillLearningRun(activeTeamID || undefined)
      setLearningSummary((current) => ({
        version: response.version,
        scope: response.scope,
        team: response.team,
        stats: response.summary.stats,
        items: response.summary.items,
        actions: response.summary.actions,
        latest_run: response.run,
      }))
      const notes = await api.getSkillLearningNotes(activeTeamID || undefined, 14).catch(() => ({ notes: [] }))
      const growthProposals = await api.getGrowthProposals(activeTeamID || undefined, 'pending_review').catch(() => ({ proposals: [] }))
      setLearningNotes(notes.notes || [])
      setPendingGrowthProposalCount(growthProposals.proposals?.length || 0)
      setLearningRunMessage(tx('学习报告已生成。', 'Learning report created.'))
    } catch (err: any) {
      setLearningRunError(err.message || tx('生成学习报告失败', 'Failed to create learning report'))
    } finally {
      setLearningRunBusy(false)
    }
  }

  const saveSkillAssignments = async () => {
    if (!assignmentState || assignmentSaving) return
    setAssignmentSaving(true)
    setAssignmentError('')
    setAssignmentMessage('')
    try {
      const normalized = normalizeAssignments(assignmentDraft, assignmentState.agents.map((agent) => agent.id))
      const saved = await api.saveSkillAssignments(normalized, activeTeamID || undefined)
      setAssignmentState(saved.data)
      setAssignmentDraft(normalizeAssignments(saved.data.assignments || [], saved.data.agents.map((agent) => agent.id)))
      setAssignmentMessage(tx('分配已保存。', 'Assignments saved.'))
      setSkillSyncPreview(null)
      setSkillSyncMessage('')
      setSkillSyncError('')
      setQualityReviewAcknowledged(false)
    } catch (err: any) {
      setAssignmentError(err.message || tx('保存分配失败', 'Failed to save assignments'))
    } finally {
      setAssignmentSaving(false)
    }
  }

  const runLocalSkillSync = async (mode: 'preview' | 'apply' | 'cleanup') => {
    if (assignmentChanged || skillSyncBusy) return
    const previewTotal = syncResponseTotal(skillSyncPreview)
    if (mode === 'apply' && previewTotal.blocked > 0) {
      setSkillSyncError(tx(
        `有 ${previewTotal.blocked} 个阻断项，处理后再应用到本地。`,
        `${previewTotal.blocked} blocked quality findings must be fixed before applying locally.`,
      ))
      return
    }
    if (mode === 'apply' && previewTotal.manual > 0 && !qualityReviewAcknowledged) {
      const confirmed = window.confirm(tx(
        `有 ${previewTotal.manual} 个需审查项。确认你已经看过同步预览和质量提示，再继续应用？`,
        `${previewTotal.manual} items require manual review. Confirm that you reviewed the preview and quality notes before applying?`,
      ))
      if (!confirmed) return
      setQualityReviewAcknowledged(true)
    }
    setSkillSyncBusy(mode)
    setSkillSyncError('')
    setSkillSyncMessage('')
    try {
      const response = mode === 'preview'
        ? await api.previewLocalSkillSync(activeTeamID || undefined)
        : mode === 'apply'
          ? await api.applyLocalSkillSync(activeTeamID || undefined, qualityReviewAcknowledged || previewTotal.manual > 0)
          : await api.cleanupLocalSkillSync(activeTeamID || undefined)
      setSkillSyncPreview(response)
      const total = syncResponseTotal(response)
      if (mode === 'preview') {
        setQualityReviewAcknowledged(false)
        setSkillSyncMessage(tx(
          `已生成预览：新增 ${total.add}，更新 ${total.update}，冲突 ${total.conflict}，可清理 ${total.removable}，可导出 ${total.export}。`,
          `Preview ready: ${total.add} add, ${total.update} update, ${total.conflict} conflicts, ${total.removable} removable, ${total.export} export.`,
        ))
      } else if (mode === 'apply') {
        if (response.blocked || total.written === 0 && (total.blocked > 0 || total.manual > 0)) {
          setSkillSyncError(tx(
            `未应用到本地：阻断 ${total.blocked}，需审查 ${total.manual}。`,
            `Not applied locally: ${total.blocked} blocked, ${total.manual} manual review.`,
          ))
        } else {
          setSkillSyncMessage(tx(
            `已应用到本地：写入 ${total.written} 个文件。`,
            `Applied locally: ${total.written} files written.`,
          ))
        }
      } else {
        setSkillSyncMessage(tx(
          `已清理 Vola 管理的未分配 Skill：${total.deleted} 个目录。`,
          `Cleaned ${total.deleted} Vola-managed unassigned skill folders.`,
        ))
      }
    } catch (err: any) {
      setSkillSyncError(err.message || tx('本地 Skill 同步失败', 'Local skill sync failed'))
    } finally {
      setSkillSyncBusy('')
    }
  }

  const downloadLocalSkillExport = async (agentId: string) => {
    if (assignmentChanged || skillExportBusy) return
    setSkillExportBusy(agentId)
    setSkillSyncError('')
    setSkillSyncMessage('')
    try {
      await api.downloadLocalSkillSyncExport(agentId, activeTeamID || undefined)
      setSkillSyncMessage(tx('导出包已生成。', 'Export package created.'))
    } catch (err: any) {
      setSkillSyncError(err.message || tx('生成导出包失败', 'Failed to create export package'))
    } finally {
      setSkillExportBusy('')
    }
  }

  const buildConversionRequest = (): SkillConversionRequest => ({
    source_path: conversionSourcePath,
    source_platform: conversionSourcePlatform,
    target_platform: conversionTargetPlatform,
    target_path: conversionTargetPath,
    overwrite: conversionOverwrite,
    team_id: activeTeamID || undefined,
  })

  const runSkillConversion = async (mode: 'preview' | 'apply') => {
    if (!conversionSourcePath || conversionBusy) return
    setConversionBusy(mode)
    setConversionError('')
    setConversionMessage('')
    try {
      const req = buildConversionRequest()
      const response = mode === 'preview'
        ? await api.previewSkillConversion(req)
        : (await api.applySkillConversion(req)).data
      setConversionPreview(response)
      if (mode === 'preview') {
        setConversionMessage(tx(
          `转换预览已生成：转换 ${response.summary.converted}，复制 ${response.summary.copied}，冲突 ${response.summary.conflicts}，需处理 ${response.summary.manual}。`,
          `Conversion preview ready: ${response.summary.converted} converted, ${response.summary.copied} copied, ${response.summary.conflicts} conflicts, ${response.summary.manual} need review.`,
        ))
      } else {
        setConversionMessage(tx(
          `已生成转换副本：${response.target_path}`,
          `Converted copy created: ${response.target_path}`,
        ))
        void load()
      }
    } catch (err: any) {
      setConversionError(err.message || tx('Skill 转换失败', 'Skill conversion failed'))
    } finally {
      setConversionBusy('')
    }
  }

  const sortOptions = getMaterialsSortOptions(locale)
  const relativeSegments = currentRelativeDir.split('/').filter(Boolean)
  const selectedSkillDetail = useMemo(() => {
    if (!filteredSkills.length) return null
    if (selectedBundlePath) {
      const selectedPath = normalizeSkillPath(selectedBundlePath)
      const match = filteredSkills.find((skill) => normalizeSkillPath(skill.bundlePath || skill.path) === selectedPath)
      if (match) return match
    }
    return filteredSkills[0]
  }, [filteredSkills, selectedBundlePath])
  const selectedSkillDetailInfo = useMemo(() => {
    if (!selectedSkillDetail) return null
    const bundlePath = normalizeHubPath(selectedSkillDetail.bundlePath || skillBundlePathFromSkillPath(selectedSkillDetail.path))
    const learningItem = learningSummary?.items?.find((item) => normalizeHubPath(item.path) === bundlePath)
    const tile = buildSkillBundleTileModel(selectedSkillDetail, locale, learningItem)
    const normalizedSkillPath = normalizeSkillPath(selectedSkillDetail.bundlePath || selectedSkillDetail.path)
    const publication = activeTeamID
      ? teamSkillPublicationByPath[normalizedSkillPath] || defaultTeamSkillPublication(selectedSkillDetail)
      : null
    const installStatus = activeTeamID ? teamSkillInstallStatus(selectedSkillDetail, personalSkillCopies, teamSkillSubscriptionByPath) : null
    const installActionLabel = installStatus ? teamSkillInstallActionLabel(installStatus, tx) : ''
    const scoreClass = tile.learningScore !== undefined
      ? (tile.learningScore >= 80 ? 'good' : tile.learningScore >= 60 ? 'medium' : 'poor')
      : ''
    return {
      skill: selectedSkillDetail,
      tile,
      normalizedSkillPath,
      publication,
      installStatus,
      installActionLabel,
      installActionOverwrite: installStatus === 'update_available',
      installActionBusy: copyingSkillPath === normalizeSkillPath(selectedSkillDetail.bundlePath || selectedSkillDetail.path),
      reviewLabel: publication ? teamSkillReviewLabel(publication, tx) : '',
      scoreClass,
    }
  }, [
    activeTeamID,
    copyingSkillPath,
    learningSummary?.items,
    locale,
    personalSkillCopies,
    selectedSkillDetail,
    teamSkillPublicationByPath,
    teamSkillSubscriptionByPath,
    tx,
  ])
  const selectedSkillDetailBundlePath = selectedSkillDetailInfo
    ? normalizeHubPath(selectedSkillDetailInfo.skill.bundlePath || skillBundlePathFromSkillPath(selectedSkillDetailInfo.skill.path))
    : ''
  const skillDetailMarkdownSource = useMemo(() => {
    const content = stripMarkdownFrontmatter(skillDetailDocumentNode?.content)
    if (content) return content
    if (!selectedSkillDetailInfo) return ''
    const sections = [
      selectedSkillDetailInfo.tile.description || selectedSkillDetailInfo.skill.description || tx('这个 Skill 还没有写详细说明。', 'This skill does not have long-form documentation yet.'),
      selectedSkillDetailInfo.skill.when_to_use
        ? `## ${tx('使用时机', 'When to use')}\n\n${selectedSkillDetailInfo.skill.when_to_use}`
        : '',
      selectedSkillDetailInfo.skill.capabilities?.length
        ? `## ${tx('能力范围', 'Capabilities')}\n\n${selectedSkillDetailInfo.skill.capabilities.map((item) => `- ${item}`).join('\n')}`
        : '',
      selectedSkillDetailInfo.skill.tags?.length
        ? `## ${tx('标签', 'Tags')}\n\n${selectedSkillDetailInfo.skill.tags.map((item) => `- ${item}`).join('\n')}`
        : '',
    ]
    return sections.filter(Boolean).join('\n\n')
  }, [selectedSkillDetailInfo, skillDetailDocumentNode?.content, tx])
  const skillDetailFileEntries = useMemo(() => {
    const entries = skillDetailBundleNode?.children || []
    return [...entries].sort((left, right) => {
      if (left.name === 'SKILL.md' && right.name !== 'SKILL.md') return -1
      if (right.name === 'SKILL.md' && left.name !== 'SKILL.md') return 1
      if (left.is_dir !== right.is_dir) return left.is_dir ? -1 : 1
      return left.name.localeCompare(right.name, locale)
    })
  }, [locale, skillDetailBundleNode?.children])
  const skillDetailAssignedTargets = useMemo(() => {
    if (!selectedSkillDetailInfo?.tile.assignedAgents?.length) return []
    const assigned = new Set(selectedSkillDetailInfo.tile.assignedAgents)
    return skillAgentTargets.filter((agent) => assigned.has(agent.id))
  }, [selectedSkillDetailInfo?.tile.assignedAgents, skillAgentTargets])
  const selectedSkillDetailPath = selectedSkillDetailInfo?.normalizedSkillPath || ''
  const skillDetailUpdatedAt = selectedSkillDetailInfo
    ? (
      skillDetailDocumentNode?.updated_at
      || skillDetailBundleNode?.updated_at
      || selectedSkillDetailInfo.skill.updated_at
      || selectedSkillDetailInfo.skill.created_at
      || ''
    )
    : ''
  const skillDetailSpaceLabel = activeTeamID
    ? (selectedTeam?.name || tx('团队空间', 'Team hub'))
    : tx('个人空间', 'Personal hub')
  const skillDetailUpdatedLabel = skillDetailUpdatedAt
    ? `${tx('最后更新', 'Updated')} ${formatDateTime(skillDetailUpdatedAt, locale)}`
    : tx('等待同步记录', 'Waiting for sync history')
  const skillDetailVersionLabel = selectedSkillDetailInfo?.publication?.version?.trim() || ''
  const showSkillDetailPane = !isCompactSkillLayout && Boolean(selectedSkillDetailInfo)
  const showSkillDetailModal = isCompactSkillLayout && skillDetailOpen && Boolean(selectedSkillDetailInfo)
  const shouldLoadSkillDetail = Boolean(selectedSkillDetailInfo) && (!isCompactSkillLayout || skillDetailOpen)
  const skillDetailPrimaryStatus = useMemo(() => {
    if (!selectedSkillDetailInfo) return ''
    if (selectedSkillDetailInfo.reviewLabel) return selectedSkillDetailInfo.reviewLabel
    if (selectedSkillDetailInfo.publication) return teamSkillPublicationLabel(selectedSkillDetailInfo.publication, tx)
    if (selectedSkillDetailInfo.installStatus) return teamSkillInstallLabel(selectedSkillDetailInfo.installStatus, tx)
    if (selectedSkillDetailInfo.tile.qualityStatus) return qualityStatusLabel(selectedSkillDetailInfo.tile.qualityStatus, tx)
    return selectedSkillDetailInfo.skill.read_only ? tx('只读', 'Read-only') : tx('可编辑', 'Editable')
  }, [selectedSkillDetailInfo, tx])
  const skillDetailSnippet = useMemo(() => {
    const source = stripMarkdownFrontmatter(skillDetailDocumentNode?.content) || skillDetailMarkdownSource
    return source
      .split('\n')
      .filter((line) => line.trim().length > 0)
      .slice(0, 12)
      .join('\n')
      .trim()
  }, [skillDetailDocumentNode?.content, skillDetailMarkdownSource])
  const skillDetailFilePreview = useMemo(
    () => skillDetailFileEntries.slice(0, 4),
    [skillDetailFileEntries],
  )

  useEffect(() => {
    if (!shouldLoadSkillDetail || !selectedSkillDetailInfo) return undefined
    let active = true
    setSkillDetailLoading(true)
    setSkillDetailError('')
    setSkillDetailBundleNode(null)
    setSkillDetailDocumentNode(null)
    const bundlePath = normalizeHubPath(selectedSkillDetailInfo.skill.bundlePath || skillBundlePathFromSkillPath(selectedSkillDetailInfo.skill.path))
    const documentPath = normalizeHubPath(selectedSkillDetailInfo.skill.primary_path || selectedSkillDetailInfo.skill.path)
    const readNode = (path: string) => (activeTeamID ? api.getTeamTree(activeTeamID, path) : api.getTree(path))
    ;(async () => {
      const [bundleResult, documentResult] = await Promise.allSettled([
        readNode(bundlePath),
        readNode(documentPath),
      ])
      if (!active) return
      const issues: string[] = []
      if (bundleResult.status === 'fulfilled') setSkillDetailBundleNode(bundleResult.value)
      else issues.push(bundleResult.reason?.message || tx('读取 bundle 文件失败。', 'Failed to load bundle files.'))
      if (documentResult.status === 'fulfilled') setSkillDetailDocumentNode(documentResult.value)
      else issues.push(documentResult.reason?.message || tx('读取 Skill 正文失败。', 'Failed to load skill document.'))
      setSkillDetailError(issues.join(' '))
      setSkillDetailLoading(false)
    })()
    return () => {
      active = false
    }
  }, [activeTeamID, isCompactSkillLayout, selectedSkillDetailInfo, shouldLoadSkillDetail, skillDetailOpen, tx])

  const copySkillPath = useCallback(async (path: string) => {
    if (!path) return
    try {
      await navigator.clipboard?.writeText(path)
      setCopiedSkillPath(path)
      window.setTimeout(() => setCopiedSkillPath(''), 1400)
    } catch {
      setScopeMessage(tx('当前环境不能直接写入剪贴板，请手动复制路径。', 'This environment cannot write to the clipboard. Copy the path manually.'))
    }
  }, [tx])
  const skillScopeControl = (
    <div className="skill-scope-control">
      <div className="materials-toggle-group" role="tablist" aria-label={tx('Skill 范围', 'Skill scope')}>
        <button
          type="button"
          className={`materials-toggle-item ${skillScope === 'personal' ? 'is-active' : ''}`}
          onClick={selectPersonalScope}
        >
          {tx('个人', 'Personal')}
        </button>
        <button
          type="button"
          className={`materials-toggle-item ${skillScope === 'team' ? 'is-active' : ''}`}
          disabled={teams.length === 0}
          onClick={() => selectTeamScope()}
        >
          {tx('团队', 'Team')}
        </button>
      </div>
      {skillScope === 'team' && teams.length > 0 ? (
        <CustomSelect
          value={selectedTeam?.id || ''}
          onChange={(val) => selectTeamScope(val)}
          options={teams.map((team) => ({
            value: team.id,
            label: `${team.name} / ${team.slug}`
          }))}
          ariaLabel={tx('选择团队', 'Select team')}
        />
      ) : null}
      <span className="materials-tile-pill skill-scope-pill">{skillScopeLabel}</span>
    </div>
  )

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (deleteDialog || activeMenuId) return
      if (event.key === 'Escape') {
        if (isBundleView) setSelectedEntryPath(null)
        else setSelectedBundlePath(null)
        return
      }
      if (event.key === 'Delete' && selectedDeletePath && canDeleteSelection) {
        event.preventDefault()
        void requestDelete([selectedDeletePath])
        return
      }
      if (event.key !== 'Enter') return
      if (isBundleView && selectedEntryPath) {
        const entry = bundleEntries.find((item) => item.path === selectedEntryPath)
        if (!entry) return
        if (entry.is_dir) {
          openBundleFolder(entry.path)
          return
        }
        if (isEditableFile(entry)) {
          openFileEditor(entry.path)
        }
        return
      }
      if (!isBundleView && selectedBundle) {
        openBundleDetail(selectedBundle.bundleId)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [
    activeMenuId,
    bundleEntries,
    canDeleteSelection,
    deleteDialog,
    isBundleView,
    openBundleDetail,
    openBundleFolder,
    openFileEditor,
    requestDelete,
    selectedBundle,
    selectedDeletePath,
    selectedEntryPath,
  ])

  if (loading) {
    return <div className="page-loading">{tx('加载中...', 'Loading...')}</div>
  }

  if (isBundleView) {
    return (
      <div className="page materials-page">
        <section className="materials-hero">
          <div className="materials-hero-copy">
            <nav aria-label={tx('面包屑', 'Breadcrumbs')} className="materials-breadcrumbs">
              <button className="btn-text" onClick={() => navigate(dataSkillsRoute(activeTeamID))}>{tx('技能', 'Skills')}</button>
              {currentBundleContext ? (
                <>
                  <span className="breadcrumbs-sep">/</span>
                  <button className="btn-text" onClick={() => openBundleDetail(bundleKey)}>{currentBundleContext.name}</button>
                </>
              ) : null}
              {relativeSegments.map((segment, index) => {
                const relative = relativeSegments.slice(0, index + 1).join('/')
                return (
                  <span key={relative}>
                    <span className="breadcrumbs-sep">/</span>
                    <button className="btn-text" onClick={() => openBundleDetail(bundleKey, relative)}>{segment}</button>
                  </span>
                )
              })}
            </nav>
            <div className="materials-kicker">Vola Data</div>
            <h2 className="materials-title">{currentBundleContext?.name || bundleKey}</h2>
            <p className="materials-subtitle">
              {tx('在技能包内继续下钻时，顶部会持续显示该技能包的上下文。', 'The bundle context stays visible while you browse deeper inside this skill bundle.')}
            </p>
          </div>
          <div className="materials-actions">
            {skillScopeControl}
            {activeTeamID && currentBundleContext ? (
              personalSkillCopies[normalizeSkillPath(currentBundlePath)] ? (
                <span className="materials-tile-pill team-skill-install-pill is-installed">{tx('已安装到个人', 'Installed')}</span>
              ) : (
              <button
                className="btn"
                disabled={copyingSkillPath === normalizeSkillPath(currentBundlePath)}
                onClick={() => { void copyTeamSkillToPersonal(currentBundlePath) }}
              >
                {copyingSkillPath === normalizeSkillPath(currentBundlePath) ? tx('安装中...', 'Installing...') : tx('安装到个人空间', 'Install to personal')}
              </button>
              )
            ) : null}
          </div>
        </section>

        {error && <div className="alert alert-warn">{error}</div>}
        {scopeMessage && <div className="alert alert-success">{scopeMessage}</div>}
        {!error && !currentBundleContext && (
          <div className="alert alert-warn">{tx('没有找到这个技能包。', 'This skill bundle could not be found.')}</div>
        )}

        {currentBundleContext ? (
          <GitHubTreeList
            key={`${activeTeamID || 'personal'}:${currentBundlePath}`}
            rootPath={currentBundlePath}
            rootLabel={currentBundleContext.name}
            initialPath={currentBrowsePath || currentBundlePath}
            title={tx('技能文件', 'Skill files')}
            description={tx('按 GitHub 文件列表样式浏览这个技能包的所有文件。', 'Browse every file in this skill bundle with the GitHub-style file list.')}
            actionHref="/?type=Skill"
            actionLabel={tx('在首页查看', 'View on Home')}
            loadNode={scopedGetNode}
            fileRoute={(path) => dataFileEditorRoute(path, activeTeamID)}
          />
        ) : null}

        {currentBundleContext ? (
          <section className="materials-section">
            <div className="materials-section-head">
              <div>
                <h3 className="materials-section-title">{tx('Bundle 内容', 'Bundle contents')}</h3>
                <p className="materials-section-copy">{tx('这个 bundle 里的文件和文件夹按同一套文件卡片规则展示。', 'Files and folders inside this bundle use the same file-card system as the browser.')}</p>
              </div>
              <MaterialsSectionToolbar
                count={filteredBundleEntries.length}
                sortKey={sortKey}
                sortOptions={sortOptions}
                sortDir={sortDir}
                onSortKeyChange={(value) => setSortKey(value as MaterialsSortKey)}
                onSortDirToggle={() => setSortDir((value) => (value === 'desc' ? 'asc' : 'desc'))}
              >
                <button
                  className="btn btn-sm materials-toolbar-control is-danger"
                  disabled={!canDeleteSelection}
                  onClick={() => {
                    if (selectedDeletePath) void requestDelete([selectedDeletePath])
                  }}
                >
                  {tx('删除', 'Delete')}
                </button>
              </MaterialsSectionToolbar>
            </div>

            {(bundleSourceOptions.length > 1 || sourceFilter !== 'all') && (
              <SourceFilterBar options={bundleSourceOptions} value={sourceFilter} onChange={setSourceFilter} />
            )}

            {filteredBundleEntries.length === 0 ? (
              <p className="dashboard-empty-copy">{tx('这个 bundle 目录目前还是空的。', 'This bundle is currently empty.')}</p>
            ) : (
              <div className="materials-grid">
                {filteredBundleEntries.map((entry) => {
                  const tile = buildFileTileModel({
                    node: entry,
                    variant: 'bundle-entry',
                    bundleLabel: currentBundleContext.name,
                    locale,
                  })
                  return (
                    <FileMaterialsTile
                      key={entry.path}
                      node={tile.node}
                      subtitle={tile.subtitle}
                      description={tile.description}
                      extraPills={tile.source ? <span className="materials-tile-pill materials-source-pill">{sourceLabel(tile.source, locale)}</span> : undefined}
                      path={tile.path}
                      footerStart={tile.footerStart}
                      footerEnd={tile.footerEnd}
                      selected={selectedEntryPath === entry.path}
                      menuOpen={isMenuOpen(entry.path)}
                      menuButtonAriaLabel={tx(`打开 ${entry.name} 的工具菜单`, `Open tools menu for ${entry.name}`)}
                      menuPanel={(
                        <ResourceActionMenu
                          items={[
                            ...((entry.is_dir || isEditableFile(entry))
                              ? [{
                                  key: 'open',
                                  label: entry.is_dir ? tx('进入目录', 'Open folder') : tx('打开文件', 'Open file'),
                                  onSelect: () => {
                                    closeMenu()
                                    if (entry.is_dir) {
                                      openBundleFolder(entry.path)
                                    } else {
                                      openFileEditor(entry.path)
                                    }
                                  },
                                }]
                              : []),
                            {
                              key: 'download',
                              label: tx('下载 ZIP', 'Download ZIP'),
                              onSelect: () => {
                                void handleDownloadZip(entry.path)
                              },
                            },
                            {
                              key: 'select',
                              label: selectedEntryPath === entry.path ? tx('取消选中', 'Unselect') : tx('加入选择', 'Select'),
                              onSelect: () => {
                                closeMenu()
                                setSelectedEntryPath((value) => (value === entry.path ? null : entry.path))
                              },
                            },
                            ...(currentBundleContext.read_only || !canWriteCurrentScope
                              ? []
                              : [{
                                  key: 'delete',
                                  label: tx('删除', 'Delete'),
                                  tone: 'danger' as const,
                                  onSelect: () => {
                                    closeMenu()
                                    void requestDelete([entry.path])
                                  },
                                }]),
                          ]}
                        />
                      )}
                      onMenuToggle={() => toggleMenu(entry.path)}
                      onSelect={() => setSelectedEntryPath(entry.path)}
                      onOpen={entry.is_dir ? () => openBundleFolder(entry.path) : (isEditableFile(entry) ? () => openFileEditor(entry.path) : undefined)}
                    />
                  )
                })}
              </div>
            )}
          </section>
        ) : null}

        <ResourceConfirmDialog
          open={Boolean(deleteDialog)}
          kicker={tx('删除确认', 'Delete confirmation')}
          title={deleteDialog?.nonEmptyDirectories.length ? tx('这些目录不是空的', 'These folders are not empty') : tx('确认删除选中条目', 'Confirm deletion')}
          description={deleteDialog?.nonEmptyDirectories.length
            ? tx('确认后会递归删除其中所有可写文件和文件夹。只读内容不会被删除，可能会继续保留。', 'Continuing will recursively delete all writable files and folders inside. Read-only content will not be deleted and may remain in place.')
            : tx('这个操作会删除选中的技能文件或 bundle，且不可撤销。', 'This will delete the selected skill file or bundle and cannot be undone.')}
          cancelLabel={tx('取消', 'Cancel')}
          confirmLabel={deleteSubmitting ? tx('删除中...', 'Deleting...') : tx('确认删除', 'Delete')}
          tone="danger"
          submitting={deleteSubmitting}
          onCancel={closeDeleteDialog}
          onConfirm={() => void confirmDelete()}
        />
      </div>
    )
  }

  const isLibraryTab = !isBundleView && activeTab === 'library'

  return (
    <div className={`page materials-page skills-page${isLibraryTab ? ' is-library-tab' : ''}`}>
      <section className="materials-hero skills-hero">
        <div className="skills-hero-main">
          <div className="materials-hero-copy">
            <div className="materials-kicker">Vola Hub</div>
            <h2 className="materials-title">Skills</h2>
            <p className="materials-subtitle">{tx('来源、当前设备安装状态和 Agent 分配。', 'Source, current-device install status, and Agent assignment.')}</p>
          </div>
        </div>
        <div className="materials-actions skills-hero-actions">
          {skillScopeControl}
          <div className="skills-hero-button-stack">
            <button className="btn btn-primary" disabled={!canWriteCurrentScope} onClick={() => setShowNewForm(true)}>{tx('新建 Skill', 'New Skill')}</button>
            <button className="btn" onClick={() => navigate(activeTeamID ? `/import/skills?team=${encodeURIComponent(activeTeamID)}` : '/import/skills')}>{tx('导入', 'Import')}</button>
          </div>
        </div>
      </section>

      {error && <div className="alert alert-warn">{error}</div>}
      {scopeMessage && <div className="alert alert-success">{scopeMessage}</div>}

      {!isBundleView && (
        <div className="tab-strip skills-tab-strip">
          <button
            type="button"
            className={activeTab === 'library' ? 'active' : ''}
            onClick={() => changeActiveTab('library')}
          >
            Skills
          </button>
          <button
            type="button"
            className={activeTab === 'assignments' ? 'active' : ''}
            onClick={() => changeActiveTab('assignments')}
          >
            {tx('安装到工具', 'Install to tools')}
          </button>
          <button
            type="button"
            className={activeTab === 'learning' ? 'active' : ''}
            onClick={() => changeActiveTab('learning')}
          >
            {tx('检查', 'Review')}
            {pendingGrowthProposalCount > 0 && (
              <span className="skills-tab-alert-dot" aria-label={tx('有待审提案', 'Pending proposals')} />
            )}
          </button>
        </div>
      )}

      {isLibraryTab && (
        <div className="skills-library-summary">
          <div>
            <strong>{tx(`${filteredSkills.length} 个 Skill`, `${filteredSkills.length} Skills`)}</strong>
          </div>
          <button type="button" className={showLibraryTools ? 'is-active' : ''} onClick={() => setShowLibraryTools((value) => !value)}>
            {showLibraryTools ? tx('收起高级工具', 'Hide advanced tools') : tx('高级工具', 'Advanced tools')}
          </button>
        </div>
      )}

      {!isBundleView && activeTab === 'learning' && learningSummary && (
        <section className="materials-section skill-learning-section">
          <div className="materials-section-head">
            <div>
              <h3 className="materials-section-title">{tx('学习摘要', 'Learning summary')}</h3>
              <p className="materials-section-copy">{tx('根据用途说明、manifest、资产完整度、分配状态和验证风险，整理当前 Skill 库。', 'Summarizes the current skill library from metadata, manifests, assets, assignments, and validation risk.')}</p>
            </div>
            <div className="materials-actions">
              {learningSummary.latest_run?.outputs?.report_path ? (
                <button
                  type="button"
                  className="btn btn-sm"
                  onClick={() => navigate(dataFileEditorRoute(learningSummary.latest_run?.outputs.report_path || '', activeTeamID))}
                >
                  {tx('查看报告', 'View report')}
                </button>
              ) : null}
              <button
                type="button"
                className="btn btn-sm btn-primary"
                disabled={learningRunBusy}
                onClick={() => { void createLearningRun() }}
              >
                {learningRunBusy ? tx('生成中...', 'Creating...') : tx('生成学习报告', 'Create report')}
              </button>
              <button
                type="button"
                className="btn btn-sm"
                onClick={() => navigate(activeTeamID ? `/growth-proposals?team=${encodeURIComponent(activeTeamID)}` : '/growth-proposals')}
              >
                {tx(`待审提案 ${pendingGrowthProposalCount}`, `Pending ${pendingGrowthProposalCount}`)}
              </button>
              <div className="skill-learning-score">
                <strong>{learningSummary.stats.ready}</strong>
                <span>{tx('可直接使用', 'ready')}</span>
              </div>
            </div>
          </div>
          {learningRunError && <div className="alert alert-warn">{learningRunError}</div>}
          {learningRunMessage && <div className="alert alert-success">{learningRunMessage}</div>}
          {learningSummary.latest_run ? (
            <div className={`skill-learning-run is-${learningSummary.latest_run.status}`}>
              <div>
                <strong>{learningRunStatusLabel(learningSummary.latest_run.status, tx)}</strong>
                <span>{formatDateTime(learningSummary.latest_run.finished_at || learningSummary.latest_run.started_at, locale)}</span>
              </div>
              <div>
                {learningSummary.latest_run.model
                  ? <span>{learningSummary.latest_run.model.provider_id}{learningSummary.latest_run.model.model ? ` / ${learningSummary.latest_run.model.model}` : ''}</span>
                  : <span>{tx('未配置模型，已生成结构化报告', 'No model configured, structured report created')}</span>}
                {learningSummary.latest_run.steps?.some((step) => step.error) ? (
                  <em>{tx('部分步骤有错误，报告仍已保留', 'Some steps had errors, report was still kept')}</em>
                ) : null}
              </div>
            </div>
          ) : null}
          <div className="skill-learning-stats">
            <div>
              <strong>{learningSummary.stats.skills}</strong>
              <span>{tx('Skill 总数', 'Skills')}</span>
            </div>
            <div>
              <strong>{learningSummary.stats.needs_summary}</strong>
              <span>{tx('缺用途说明', 'Need summary')}</span>
            </div>
            <div>
              <strong>{learningSummary.stats.needs_validation}</strong>
              <span>{tx('需预览验证', 'Need validation')}</span>
            </div>
            <div>
              <strong>{learningSummary.stats.rich_assets}</strong>
              <span>{tx('含脚本/依赖', 'Rich assets')}</span>
            </div>
            <div>
              <strong>{learningSummary.stats.assigned}</strong>
              <span>{tx('已分配', 'Assigned')}</span>
            </div>
            <div>
              <strong>{learningSummary.stats.quality_blocked || 0}</strong>
              <span>{tx('阻断项', 'Blocked')}</span>
            </div>
            <div>
              <strong>{learningSummary.stats.quality_manual_required || 0}</strong>
              <span>{tx('需审查', 'Review')}</span>
            </div>
            <div>
              <strong>{learningSummary.stats.quality_warnings || 0}</strong>
              <span>{tx('提醒', 'Warnings')}</span>
            </div>
          </div>
          <div className="skill-learning-actions">
            {learningSummary.actions.map((action) => (
              <div key={action.code} className="skill-learning-action">
                <strong>{action.label}</strong>
                <span>{tx(`${action.count} 项`, `${action.count}`)}</span>
                <p>{action.message}</p>
              </div>
            ))}
          </div>
          <form className="skill-learning-recommend" onSubmit={runSkillRecommendation}>
            <input
              className="input"
              value={recommendQuery}
              onChange={(event) => setRecommendQuery(event.target.value)}
              placeholder={tx('输入新需求，例如：部署 Docker、分析 PDF、生成 PPT', 'Enter a request, for example: deploy Docker, analyze PDF, create slides')}
            />
            <button className="btn btn-primary" disabled={recommendBusy || !recommendQuery.trim()}>
              {recommendBusy ? tx('查找中...', 'Searching...') : tx('找相关 Skill', 'Find skills')}
            </button>
          </form>
          {recommendError && <div className="alert alert-warn">{recommendError}</div>}
          {recommendResult && (
            <div className="skill-learning-list">
              {(recommendResult.items || []).slice(0, 5).map((item) => (
                <div key={`recommend-${item.path}`} className={`skill-learning-item is-${item.status}`}>
                  <div className="skill-learning-item-head">
                    <div>
                      <strong>{item.name}</strong>
                      <small>{item.path}</small>
                    </div>
                    <em>{tx('匹配', 'match')} {item.match_score || item.score}</em>
                  </div>
                  <div className="skill-learning-badges">
                    {(item.match_reasons || []).slice(0, 3).map((reason) => <span key={reason}>{reason}</span>)}
                    {item.assigned_agents?.length ? <span>{item.assigned_agents.join(' / ')}</span> : <span>{tx('未分配', 'unassigned')}</span>}
                    <span>{qualityStatusLabel(item.quality_status, tx)}</span>
                  </div>
                  <p>{(item.quality_findings || []).slice(0, 2).map((finding) => `${finding.title}: ${finding.message}`).join('；') || item.recommendations?.slice(0, 2).join('；') || tx('可以作为这个需求的候选 Skill。', 'Candidate skill for this request.')}</p>
                </div>
              ))}
              {recommendResult.items.length === 0 && (
                <div className="empty-action-state"><p>{tx('没找到明显匹配的 Skill。', 'No strong matching skill found.')}</p></div>
              )}
              {recommendResult.candidate_proposal ? (
                <div className="skill-learning-item is-needs_summary">
                  <div className="skill-learning-item-head">
                    <div>
                      <strong>{tx('建议新建候选 Skill', 'Suggested candidate Skill')}</strong>
                      <small>{recommendResult.candidate_proposal.target_path}</small>
                    </div>
                    <em>{tx('待审提案', 'proposal')}</em>
                  </div>
                  <p>{recommendResult.candidate_proposal.reason}</p>
                  <div className="materials-actions">
                    <button
                      type="button"
                      className="btn btn-sm"
                      onClick={() => navigate(activeTeamID ? `/growth-proposals?team=${encodeURIComponent(activeTeamID)}&status=pending_review` : '/growth-proposals?status=pending_review')}
                    >
                      {tx('查看提案', 'Review proposal')}
                    </button>
                  </div>
                </div>
              ) : null}
            </div>
          )}
          {learningNotes.length > 0 && (
            <div className="skill-learning-notes">
              <h4>{tx('最近学习记录', 'Recent learning notes')}</h4>
              {learningNotes.slice(0, 3).map((note) => (
                <button key={note.path} type="button" className="skill-learning-note" onClick={() => navigate(dataFileEditorRoute(note.path, activeTeamID))}>
                  <strong>{note.title || titleFromPath(note.path)}</strong>
                  <span>{formatDateTime(note.updated_at, locale)}</span>
                </button>
              ))}
            </div>
          )}
          {learningSummary.items.filter(item => item.quality_findings && item.quality_findings.length > 0).length > 0 && (
            <div className="skill-learning-reflexions" style={{ marginTop: '24px', marginBottom: '24px' }}>
              <h4 style={{ marginBottom: '12px', fontSize: '15px', color: '#27335f', fontWeight: 'bold' }}>
                {tx('质量改进反思建议', 'Quality reflexions & recommendations')}
              </h4>
              <div className="growth-proposal-list" style={{ display: 'grid', gap: '12px' }}>
                {learningSummary.items.filter(item => item.quality_findings && item.quality_findings.length > 0).slice(0, 3).map((item) => (
                  <div key={`reflexion-${item.path}`} className="materials-panel" style={{ padding: '16px', borderLeft: '4px solid #ef4444' }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '8px' }}>
                      <strong style={{ color: '#27335f', fontSize: '14px' }}>{item.name}</strong>
                      <span className="materials-tile-pill skill-score-pill poor">{tx('健康度：', 'Health: ')}{item.score}%</span>
                    </div>
                    <p style={{ fontSize: '13px', color: 'var(--color-text-secondary)', marginBottom: '8px' }}>
                      {tx('AI 质量门岗检测到以下问题：', 'The AI quality gate detected the following issues:')}
                    </p>
                    <div style={{ background: '#fef2f2', padding: '10px', borderRadius: '8px', border: '1px solid #fee2e2' }}>
                      {item.quality_findings?.map((f, i) => (
                        <div key={i} style={{ fontSize: '12px', color: '#b91c1c', marginBottom: i < item.quality_findings!.length - 1 ? '6px' : '0' }}>
                          <strong>• {f.title}:</strong> {f.message} {f.path ? ` (${f.path})` : ''}
                        </div>
                      ))}
                    </div>
                    <div style={{ marginTop: '12px', display: 'flex', gap: '8px' }}>
                      {item.primary_path && (
                        <button
                          type="button"
                          className="btn btn-sm"
                          onClick={() => navigate(dataFileEditorRoute(item.primary_path || '', activeTeamID))}
                        >
                          {tx('前往编辑 SKILL.md', 'Edit SKILL.md')}
                        </button>
                      )}
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={() => openBundleDetail(item.path.replace(/^\/skills\/?/, ''))}
                      >
                        {tx('查看包文件夹', 'View bundle folder')}
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
          {learningSummary.items.length > 0 && (
            <div className="skill-learning-list">
              {learningSummary.items.slice(0, 8).map((item) => (
                <div key={item.path} className={`skill-learning-item is-${item.status}`}>
                  <div className="skill-learning-item-head">
                    <div>
                      <strong>{item.name}</strong>
                      <small>{item.path}</small>
                    </div>
                    <em>{learningStatusLabel(item.status, tx)} · {item.score}</em>
                  </div>
                  <div className="skill-learning-badges">
                    {item.has_manifest && <span>{tx('有 manifest', 'manifest')}</span>}
                    {item.has_scripts && <span>{tx('脚本', 'scripts')}</span>}
                    {item.has_dependencies && <span>{tx('依赖', 'deps')}</span>}
                    {item.has_external_refs && <span>{tx('外部引用', 'external refs')}</span>}
                    {item.assigned_agents?.length ? <span>{item.assigned_agents.join(' / ')}</span> : <span>{tx('未分配', 'unassigned')}</span>}
                    <span>{qualityStatusLabel(item.quality_status, tx)}</span>
                  </div>
                  {item.quality_findings?.length ? (
                    <p>{item.quality_findings.slice(0, 2).map((finding) => `${finding.title}: ${finding.message}`).join('；')}</p>
                  ) : item.recommendations?.length ? (
                    <p>{item.recommendations.slice(0, 2).join('；')}</p>
                  ) : (
                    <p>{tx('元数据和分配状态较完整。', 'Metadata and assignment state look complete.')}</p>
                  )}
                </div>
              ))}
            </div>
          )}
        </section>
      )}

      {(isBundleView || (activeTab === 'library' && showLibraryTools)) && (
        <GitHubTreeList
          className="skills-file-tree-section"
          key={activeTeamID || 'personal'}
          rootPath="/skills"
          rootLabel={tx('技能', 'Skills')}
          title={tx('技能文件', 'Skill files')}
          description={tx('按文件夹层级浏览所有技能包。', 'Browse all skill bundles by folder.')}
          actionHref="/?type=Skill"
          actionLabel={tx('在首页查看', 'View on Home')}
          loadNode={scopedGetNode}
          fileRoute={(path) => dataFileEditorRoute(path, activeTeamID)}
        />
      )}

      {!isBundleView && activeTab === 'assignments' && assignmentState && (
        <section className="materials-section">
          <div className="materials-section-head">
            <div>
              <h3 className="materials-section-title">{tx('Agent 分配', 'Agent assignments')}</h3>
              <p className="materials-section-copy">{tx('按 Agent 选择可用 Skill。Claude Code 写入 ~/.claude/skills，Codex 写入 ~/.agents/skills；Cursor 和 Gemini CLI 只保存分配并生成导出包。', 'Choose skills per agent. Claude Code writes to ~/.claude/skills, Codex writes to ~/.agents/skills, while Cursor and Gemini CLI keep assignments and export packages only.')}</p>
            </div>
            <div className="materials-actions">
              <button className="btn btn-sm" disabled={!assignmentChanged || assignmentSaving} onClick={resetSkillAssignments}>
                {tx('还原', 'Reset')}
              </button>
              <button className="btn btn-sm btn-primary" disabled={!canWriteCurrentScope || !assignmentChanged || assignmentSaving} onClick={() => { void saveSkillAssignments() }}>
                {assignmentSaving ? tx('保存中...', 'Saving...') : tx('保存分配', 'Save')}
              </button>
            </div>
          </div>

          {assignmentError && <div className="alert alert-warn">{assignmentError}</div>}
          {assignmentMessage && <div className="alert alert-success">{assignmentMessage}</div>}

          <div className="skill-assignment-grid">
            {assignmentState.agents.map((agent) => {
              const saved = savedAssignmentLookup[agent.id] || new Set<string>()
              const draft = draftAssignmentLookup[agent.id] || new Set<string>()
              const diff = diffSkillPaths(saved, draft)
              const selectedCount = draft.size
              const statusLabel = agent.supports_apply
                ? tx('可自动同步', 'Auto sync')
                : agent.export_supported
                  ? tx('可分配、可导出、暂不自动写入', 'Assignable, exportable, no auto-write')
                  : tx('可分配', 'Assignable')
              return (
                <div key={agent.id} className="materials-panel skill-assignment-card">
                  <div className="skill-assignment-card-head">
                    <div>
                      <strong>{agent.name}</strong>
                      <span>{agent.install_path_hint || agent.platform}</span>
                    </div>
                    <em>{tx(`${selectedCount} 个`, `${selectedCount}`)}</em>
                  </div>
                  <div className="skill-assignment-diff">
                    <span>{statusLabel}</span>
                    {agent.auto_apply_reason ? <span>{agent.auto_apply_reason}</span> : null}
                  </div>
                  <div className="skill-assignment-options">
                    {sortedSkills.length === 0 ? (
                      <p className="dashboard-empty-copy">{tx('暂无可分配 Skill。', 'No skills available.')}</p>
                    ) : (
                      sortedSkills.map((skill) => {
                        const skillPath = normalizeSkillPath(skill.bundlePath || skill.path)
                        return (
                          <label key={`${agent.id}-${skillPath}`} className="skill-assignment-option">
                            <input
                              type="checkbox"
                              disabled={!canWriteCurrentScope}
                              checked={draft.has(skillPath)}
                              onChange={() => toggleSkillAssignment(agent.id, skillPath)}
                            />
                            <span>
                              <strong>{skill.name}</strong>
                              <small>{skillPath}</small>
                            </span>
                          </label>
                        )
                      })
                    )}
                  </div>
                  {(diff.added.length > 0 || diff.removed.length > 0) && (
                    <div className="skill-assignment-diff">
                      {diff.added.length > 0 && (
                        <span>{tx(`新增 ${diff.added.map((item) => skillNameByPath[item] || item).join('、')}`, `Add ${diff.added.map((item) => skillNameByPath[item] || item).join(', ')}`)}</span>
                      )}
                      {diff.removed.length > 0 && (
                        <span>{tx(`移除 ${diff.removed.map((item) => skillNameByPath[item] || item).join('、')}`, `Remove ${diff.removed.map((item) => skillNameByPath[item] || item).join(', ')}`)}</span>
                      )}
                    </div>
                  )}
                </div>
              )
            })}
          </div>

          {localMode && (
            <div className="materials-panel skill-local-sync-panel">
              <div className="materials-section-head">
                <div>
                  <h3 className="materials-section-title">{tx('本地同步', 'Local sync')}</h3>
                  <p className="materials-section-copy">{tx('预览会列出新增、更新、冲突和导出项。只有 Claude Code 与 Codex 会写本地目录，且只更新由 Vola 管理的 Skill；Cursor / Gemini CLI 只导出包。', 'Preview lists additions, updates, conflicts, and export items. Only Claude Code and Codex write local folders, and only Vola-managed skills are updated; Cursor / Gemini CLI export packages only.')}</p>
                </div>
                <div className="materials-actions">
                  <button
                    className="btn btn-sm"
                    disabled={assignmentChanged || Boolean(skillSyncBusy)}
                    onClick={() => { void runLocalSkillSync('preview') }}
                  >
                    {skillSyncBusy === 'preview' ? tx('预览中...', 'Previewing...') : tx('预览同步', 'Preview')}
                  </button>
                  <button
                    className="btn btn-sm btn-primary"
                    disabled={assignmentChanged || Boolean(skillSyncBusy)}
                    onClick={() => { void runLocalSkillSync('apply') }}
                  >
                    {skillSyncBusy === 'apply' ? tx('应用中...', 'Applying...') : tx('应用 Claude/Codex', 'Apply Claude/Codex')}
                  </button>
                  <button
                    className="btn btn-sm"
                    disabled={assignmentChanged || Boolean(skillSyncBusy)}
                    onClick={() => { void runLocalSkillSync('cleanup') }}
                  >
                    {skillSyncBusy === 'cleanup' ? tx('清理中...', 'Cleaning...') : tx('清理已取消分配', 'Clean unassigned')}
                  </button>
                </div>
              </div>

              {assignmentChanged && (
                <div className="alert alert-warn">{tx('分配有未保存修改，保存后再同步到本地。', 'Save assignment changes before syncing locally.')}</div>
              )}
              {skillSyncError && <div className="alert alert-warn">{skillSyncError}</div>}
              {skillSyncMessage && <div className="alert alert-success">{skillSyncMessage}</div>}

              {skillSyncPreview && (
                <div className="data-sync-preview skill-local-sync-preview">
                  <div className="data-sync-preview-sections">
                    {skillSyncPreview.agents.map((agent) => (
                      <details key={agent.agent_id} className="data-sync-preview-section" open={agent.summary.conflict > 0 || agent.summary.add > 0 || agent.summary.update > 0 || agent.summary.removable > 0 || agent.summary.export > 0}>
                        <summary className="data-sync-preview-summary">
                          <span>
                            <strong>{agent.name}</strong>
                            <small>{agent.target_root || agent.export_file_name || agent.support_status}</small>
                          </span>
                          <span>{agent.supported ? syncAgentSummaryText(agent, tx) : tx(`可导出 ${agent.summary.export} 个`, `${agent.summary.export} export`)}</span>
                        </summary>
                        {agent.message && <p className="dashboard-empty-copy">{agent.message}</p>}
                        {agent.auto_apply_reason && <p className="dashboard-empty-copy">{agent.auto_apply_reason}</p>}
                        {agent.directory_rules?.length ? (
                          <div className="data-sync-preview-list">
                            {agent.directory_rules.map((rule, index) => (
                              <div key={`${agent.agent_id}-rule-${index}`} className="data-sync-preview-entry">
                                <span className="preview-action preview-action-skip">{tx('规则', 'rule')}</span>
                                <span className="skill-conversion-report-text">{rule}</span>
                              </div>
                            ))}
                          </div>
                        ) : null}
                        {agent.detected_roots?.length ? (
                          <div className="data-sync-preview-list">
                            {agent.detected_roots.map((root, index) => (
                              <div key={`${agent.agent_id}-root-${index}`} className="data-sync-preview-entry">
                                <span className={root.exists ? 'preview-action preview-action-update' : 'preview-action preview-action-skip'}>{root.exists ? tx('已发现', 'found') : tx('未发现', 'missing')}</span>
                                <span className="skill-local-sync-path">{root.path}</span>
                                <small>{root.role || root.message || ''}{root.exists ? ` · ${root.is_dir ? tx('目录', 'directory') : tx('文件', 'file')}` : root.message ? ` · ${root.message}` : ''}</small>
                              </div>
                            ))}
                          </div>
                        ) : null}
                        {agent.errors?.length ? (
                          <div className="alert alert-warn">
                            {agent.errors.join('；')}
                          </div>
                        ) : null}
                        {agent.summary.conflict > 0 ? (
                          <div className="alert alert-warn">
                            {tx('有同名本地目录或文件冲突。应用时 Vola 不会覆盖未由它管理的内容。', 'Conflicts detected. Vola will not overwrite content it does not manage.')}
                          </div>
                        ) : null}
                        {(agent.summary.sync_risk || 0) > 0 ? (
                          <div className="alert alert-warn">
                            {tx(
                              `有 ${agent.summary.sync_risk} 个 Skill 未通过质量门槛，其中阻断 ${agent.summary.blocked || 0}，需审查 ${agent.summary.manual_required || 0}。`,
                              `${agent.summary.sync_risk} skills need quality review: ${agent.summary.blocked || 0} blocked, ${agent.summary.manual_required || 0} manual review.`,
                            )}
                          </div>
                        ) : null}
                        {agent.changes.length === 0 ? (
                          <p className="dashboard-empty-copy">{tx('没有需要处理的本地变化。', 'No local changes to process.')}</p>
                        ) : (
                          <div className="data-sync-preview-list">
                            {agent.changes.filter((change) => change.action !== 'marker').slice(0, 24).map((change, index) => (
                              <div key={`${agent.agent_id}-${change.target_path}-${index}`} className={`data-sync-preview-entry ${change.action === 'conflict' ? 'is-danger' : ''}`}>
                                <span className={syncActionClass(change.action)}>{syncActionLabel(change.action, tx)}</span>
                                <span className="skill-local-sync-path">{change.skill_path}{change.rel_path ? `/${change.rel_path}` : ''}</span>
                                {change.verification_required ? <small>{change.verification_message || tx(`需验证：${change.verification_status || 'required'}`, `verification: ${change.verification_status || 'required'}`)}</small> : null}
                                {change.reason ? <small>{change.reason}</small> : null}
                              </div>
                            ))}
                            {agent.changes.filter((change) => change.action !== 'marker').length > 24 && (
                              <p className="dashboard-empty-copy">{tx('只显示前 24 条变化。', 'Showing the first 24 changes only.')}</p>
                            )}
                          </div>
                        )}
                        {agent.export_available && (
                          <div className="materials-actions">
                            <button
                              className="btn btn-sm"
                              disabled={assignmentChanged || Boolean(skillExportBusy)}
                              onClick={() => { void downloadLocalSkillExport(agent.agent_id) }}
                            >
                              {skillExportBusy === agent.agent_id ? tx('生成中...', 'Creating...') : tx('下载导出包', 'Download export')}
                            </button>
                          </div>
                        )}
                      </details>
                    ))}
                  </div>
                </div>
              )}
            </div>
          )}
        </section>
      )}

      {!isBundleView && activeTab === 'library' && showLibraryTools && skills.length > 0 && (
        <section className="materials-section skills-conversion-section">
          <div className="materials-section-head">
            <div>
              <h3 className="materials-section-title">{tx('Skill 转换', 'Skill conversion')}</h3>
              <p className="materials-section-copy">{tx('生成 Claude Code / Codex 互通副本，并附带脚本、依赖、外部引用和 MCP 配置检查报告。', 'Create a Claude Code / Codex compatible copy with a report for scripts, dependencies, external references, and MCP config.')}</p>
            </div>
            <div className="materials-actions">
              <button
                className="btn btn-sm"
                disabled={!conversionSourcePath || conversionSourcePlatform === conversionTargetPlatform || Boolean(conversionBusy)}
                onClick={() => { void runSkillConversion('preview') }}
              >
                {conversionBusy === 'preview' ? tx('预览中...', 'Previewing...') : tx('预览转换', 'Preview')}
              </button>
              <button
                className="btn btn-sm btn-primary"
                disabled={!canWriteCurrentScope || !conversionSourcePath || conversionSourcePlatform === conversionTargetPlatform || Boolean(conversionBusy)}
                onClick={() => { void runSkillConversion('apply') }}
              >
                {conversionBusy === 'apply' ? tx('生成中...', 'Creating...') : tx('生成转换副本', 'Create copy')}
              </button>
            </div>
          </div>

          <div className="materials-panel skill-conversion-panel">
            <div className="skill-conversion-grid">
              <div className="form-group">
                <label htmlFor="skill-conversion-source">{tx('源 Skill', 'Source skill')}</label>
                <CustomSelect
                  value={conversionSourcePath}
                  onChange={(val) => {
                    const next = val
                    setConversionSourcePath(next)
                    setConversionTargetPath(defaultConversionTargetPath(next, conversionTargetPlatform))
                    setConversionPreview(null)
                    setConversionMessage('')
                    setConversionError('')
                  }}
                  options={sortedSkills.map((skill) => {
                    const skillPath = normalizeSkillPath(skill.bundlePath || skill.path)
                    return { value: skillPath, label: skill.name }
                  })}
                  ariaLabel={tx('源 Skill', 'Source skill')}
                />
              </div>
              <div className="form-group">
                <label htmlFor="skill-conversion-source-platform">{tx('源平台', 'Source platform')}</label>
                <CustomSelect
                  value={conversionSourcePlatform}
                  onChange={(val) => {
                    const next = val as 'claude-code' | 'codex'
                    setConversionSourcePlatform(next)
                    setConversionTargetPlatform(next === 'claude-code' ? 'codex' : 'claude-code')
                    setConversionTargetPath(defaultConversionTargetPath(conversionSourcePath, next === 'claude-code' ? 'codex' : 'claude-code'))
                    setConversionPreview(null)
                  }}
                  options={[
                    { value: 'claude-code', label: 'Claude Code' },
                    { value: 'codex', label: 'Codex' },
                  ]}
                  ariaLabel={tx('源平台', 'Source platform')}
                />
              </div>
              <div className="form-group">
                <label htmlFor="skill-conversion-target-platform">{tx('目标平台', 'Target platform')}</label>
                <CustomSelect
                  value={conversionTargetPlatform}
                  onChange={(val) => {
                    const next = val as 'claude-code' | 'codex'
                    setConversionTargetPlatform(next)
                    if (next === conversionSourcePlatform) {
                      setConversionSourcePlatform(next === 'claude-code' ? 'codex' : 'claude-code')
                    }
                    setConversionTargetPath(defaultConversionTargetPath(conversionSourcePath, next))
                    setConversionPreview(null)
                  }}
                  options={[
                    { value: 'codex', label: 'Codex' },
                    { value: 'claude-code', label: 'Claude Code' },
                  ]}
                  ariaLabel={tx('目标平台', 'Target platform')}
                />
              </div>
              <div className="form-group skill-conversion-grid-wide">
                <label htmlFor="skill-conversion-target-path">{tx('目标路径', 'Target path')}</label>
                <input
                  id="skill-conversion-target-path"
                  type="text"
                  value={conversionTargetPath}
                  onChange={(event) => {
                    setConversionTargetPath(event.target.value)
                    setConversionPreview(null)
                  }}
                  placeholder="/skills/example-codex"
                />
              </div>
              <label className="skill-conversion-checkbox">
                <input
                  type="checkbox"
                  checked={conversionOverwrite}
                  onChange={(event) => {
                    setConversionOverwrite(event.target.checked)
                    setConversionPreview(null)
                  }}
                />
                <span>{tx('允许覆盖目标路径已有文件', 'Allow overwriting existing files at target path')}</span>
              </label>
            </div>

            {conversionSourcePlatform === conversionTargetPlatform && (
              <div className="alert alert-warn">{tx('源平台和目标平台不能相同。', 'Source and target platform must be different.')}</div>
            )}
            {conversionError && <div className="alert alert-warn">{conversionError}</div>}
            {conversionMessage && <div className="alert alert-success">{conversionMessage}</div>}

            {conversionPreview && (
              <div className="data-sync-preview skill-conversion-preview">
                <div className="data-sync-preview-sections">
                  <details className="data-sync-preview-section" open>
                    <summary className="data-sync-preview-summary">
                      <span>
                        <strong>{conversionPreview.source_platform} → {conversionPreview.target_platform}</strong>
                        <small>{conversionPreview.source_path} → {conversionPreview.target_path}</small>
                      </span>
                      <span>{tx(
                        `转换 ${conversionPreview.summary.converted} / 复制 ${conversionPreview.summary.copied} / 冲突 ${conversionPreview.summary.conflicts}`,
                        `convert ${conversionPreview.summary.converted} / copy ${conversionPreview.summary.copied} / conflicts ${conversionPreview.summary.conflicts}`,
                      )}</span>
                    </summary>
                    <div className="data-sync-preview-list">
                      {conversionPreview.files.slice(0, 28).map((file) => (
                        <div key={`${file.target_path}-${file.action}`} className={`data-sync-preview-entry ${file.action === 'conflict' ? 'is-danger' : ''}`}>
                          <span className={conversionActionClass(file.action)}>{conversionActionLabel(file.action, tx)}</span>
                          <span className="skill-local-sync-path">{file.rel_path}</span>
                          {file.reason ? <small>{file.reason}</small> : null}
                        </div>
                      ))}
                      {conversionPreview.files.length > 28 && (
                        <p className="dashboard-empty-copy">{tx('只显示前 28 个文件。', 'Showing the first 28 files only.')}</p>
                      )}
                    </div>
                  </details>

                  {[
                    { title: tx('可自动处理', 'Automatic'), items: conversionPreview.auto_items || [] },
                    { title: tx('需要处理', 'Needs review'), items: conversionPreview.manual_items || [] },
                    { title: tx('暂不自动转换', 'Not auto-converted'), items: conversionPreview.unsupported || [] },
                    { title: tx('提示', 'Notes'), items: conversionPreview.warnings || [] },
                  ].filter((section) => section.items.length > 0).map((section) => (
                    <details key={section.title} className="data-sync-preview-section" open>
                      <summary className="data-sync-preview-summary">
                        <strong>{section.title}</strong>
                        <span>{section.items.length}</span>
                      </summary>
                      <div className="data-sync-preview-list">
                        {section.items.slice(0, 12).map((item, index) => (
                          <div key={`${section.title}-${item.code}-${index}`} className="data-sync-preview-entry">
                            <span className="preview-action preview-action-skip">{item.code}</span>
                            <span className="skill-conversion-report-text">{item.path ? `${item.path}: ` : ''}{item.message}</span>
                          </div>
                        ))}
                      </div>
                    </details>
                  ))}
                </div>
              </div>
            )}
          </div>
        </section>
      )}

      {showNewForm && (
        <div className="materials-panel form-card skills-create-panel">
          <div className="materials-section-head">
            <div>
              <h3 className="materials-section-title">{tx('新建技能', 'New skill')}</h3>
              <p className="materials-section-copy">{tx('创建一个新的技能包，并直接进入 ', 'Create a new skill bundle and jump straight into the ')}<code>SKILL.md</code>{tx(' 编辑器。', ' editor.')}</p>
            </div>
          </div>
          <form onSubmit={handleCreateSkill}>
            <div className="form-group">
              <label htmlFor="skill-name">{tx('技能名称', 'Skill name')}</label>
              <input
                id="skill-name"
                type="text"
                value={newBundleName}
                onChange={(event) => setNewBundleName(event.target.value)}
                placeholder={tx('例如：meeting-notes', 'For example: meeting-notes')}
                disabled={creating || !canWriteCurrentScope}
                autoFocus
              />
            </div>
            <div className="form-actions">
              <button type="submit" className="btn btn-primary" disabled={creating || !canWriteCurrentScope}>
                {creating ? tx('创建中...', 'Creating...') : tx('创建', 'Create')}
              </button>
              <button type="button" className="btn" onClick={() => setShowNewForm(false)} disabled={creating}>
                {tx('取消', 'Cancel')}
              </button>
            </div>
          </form>
        </div>
      )}

      {isLibraryTab && showLibraryTools && (
        <section className="materials-section skill-pack-section">
          <div className="materials-section-head">
            <div>
              <h3 className="materials-section-title">{tx('标签、集合与资料包', 'Tags, Collections, and Packs')}</h3>
              <p className="materials-section-copy">
                {tx('用标签查看现有 Skill，用资料包快速创建小团队常用模板。资料包只写入当前 Hub，不安装第三方资源。', 'Use tags to scan existing skills and starter packs to create small-team templates. Packs only write to the current Hub and do not install third-party resources.')}
              </p>
            </div>
          </div>

          {(skillTagCloud.length > 0 || tagFilter) && (
            <div className="skill-tag-cloud">
              <button
                type="button"
                className={!tagFilter ? 'is-active' : ''}
                onClick={() => setTagFilter('')}
              >
                {tx('全部标签', 'All tags')}
              </button>
              {skillTagCloud.map((item) => (
                <button
                  key={item.tag}
                  type="button"
                  className={tagFilter === item.tag ? 'is-active' : ''}
                  onClick={() => setTagFilter((current) => current === item.tag ? '' : item.tag)}
                >
                  {item.tag}<span>{item.count}</span>
                </button>
              ))}
            </div>
          )}

          {skillCollections.length > 0 && (
            <div className="skill-collection-grid">
              {skillCollections.map((collection) => (
                <button
                  key={`${collection.kind}-${collection.value}`}
                  type="button"
                  className="skill-collection-card"
                  onClick={() => {
                    if (collection.kind === 'tag') {
                      setTagFilter((current) => current === collection.value ? '' : collection.value)
                    } else {
                      setSourceFilter(collection.value)
                      setTagFilter('')
                    }
                  }}
                >
                  <strong>{collection.kind === 'tag' ? `#${collection.value}` : sourceLabel(collection.value, locale)}</strong>
                  <span>{tx(`${collection.count} 个 Skill`, `${collection.count} skills`)}</span>
                </button>
              ))}
            </div>
          )}

          <div className="skill-pack-grid">
            {SKILL_STARTER_PACKS.map((pack) => {
              const title = locale === 'zh-CN' ? pack.titleZh : pack.titleEn
              const description = locale === 'zh-CN' ? pack.descriptionZh : pack.descriptionEn
              const existing = pack.skills.filter((item) => existingSkillBundlePaths.has(skillPackTargetBundlePath(pack, item))).length
              return (
                <div key={pack.id} className="skill-pack-card">
                  <div>
                    <strong>{title}</strong>
                    <p>{description}</p>
                  </div>
                  <div className="skill-pack-tags">
                    {pack.tags.map((tag) => <span key={tag}>{tag}</span>)}
                  </div>
                  <div className="skill-pack-footer">
                    <small>{tx(`${pack.skills.length} 个模板，已存在 ${existing}`, `${pack.skills.length} templates, ${existing} existing`)}</small>
                    <button
                      type="button"
                      className="btn btn-sm"
                      disabled={!canWriteCurrentScope || Boolean(creatingPackID)}
                      onClick={() => { void createSkillStarterPack(pack) }}
                    >
                      {creatingPackID === pack.id ? tx('创建中...', 'Creating...') : tx('创建到 Hub', 'Create in Hub')}
                    </button>
                  </div>
                </div>
              )
            })}
          </div>
        </section>
      )}

      {isLibraryTab && (
        <section className="materials-section skill-library-section skills-primary-section">
        <div className="materials-section-head skills-library-toolbar">
          <MaterialsSectionToolbar
            count={filteredSkills.length}
            sortKey={sortKey}
            sortOptions={sortOptions}
            sortDir={sortDir}
            onSortKeyChange={(value) => setSortKey(value as MaterialsSortKey)}
            onSortDirToggle={() => setSortDir((value) => (value === 'desc' ? 'asc' : 'desc'))}
          >
            <button
              className="btn btn-sm materials-toolbar-control"
              onClick={() => navigate(activeTeamID ? `/import/skills?team=${encodeURIComponent(activeTeamID)}` : '/import/skills')}
            >
              {tx('导入', 'Import')}
            </button>
            <button className="btn btn-sm materials-toolbar-control" onClick={() => setShowNewForm((value) => !value)}>
              {showNewForm ? tx('取消新建', 'Close form') : tx('新建技能', 'New skill')}
            </button>
            <button
              className="btn btn-sm materials-toolbar-control is-danger"
              disabled={!canDeleteSelection}
              onClick={() => {
                if (selectedDeletePath) void requestDelete([selectedDeletePath])
              }}
            >
              {tx('删除', 'Delete')}
            </button>
          </MaterialsSectionToolbar>
        </div>

        <div className="skills-filter-bar">
          {(skillSourceOptions.length > 1 || sourceFilter !== 'all') ? (
            <SourceFilterBar options={skillSourceOptions} value={sourceFilter} onChange={setSourceFilter} />
          ) : (
            <div className="skills-filter-placeholder">
              <span>{tx('来源', 'Source')}</span>
              <strong>{tx('全部来源', 'All sources')}</strong>
            </div>
          )}
          <div className="skills-filter-meta">
            <span>{tx(`当前范围：${skillScopeLabel}`, `Scope: ${skillScopeLabel}`)}</span>
            <span>{tx(`富资产 ${skillLibraryStats.richAssets}`, `${skillLibraryStats.richAssets} rich assets`)}</span>
            <span>{tx(`已分配 ${skillLibraryStats.assigned}`, `${skillLibraryStats.assigned} assigned`)}</span>
          </div>
        </div>

        {activeTeamID ? (
          <div className="team-skill-share-inline">
            <strong>{tx('团队共享状态', 'Team share status')}</strong>
            <div className="team-skill-share-stats">
              <span>{tx(`已发布 ${teamPublicationSummary.published}`, `${teamPublicationSummary.published} published`)}</span>
              <span>{tx(`草稿 ${teamPublicationSummary.draft}`, `${teamPublicationSummary.draft} drafts`)}</span>
              <span>{tx(`待安装 ${teamInstallSummary.not_installed}`, `${teamInstallSummary.not_installed} to install`)}</span>
              <span>{tx(`可更新 ${teamInstallSummary.update_available}`, `${teamInstallSummary.update_available} updates`)}</span>
              <span>{tx(`已安装 ${teamInstallSummary.installed + teamInstallSummary.personal_newer}`, `${teamInstallSummary.installed + teamInstallSummary.personal_newer} installed`)}</span>
              {teamInstallSummary.update_available > 0 ? (
                <button
                  type="button"
                  className="btn btn-sm btn-primary"
                  disabled={bulkUpdatingTeamSkills}
                  onClick={() => { void updateAllTeamSkillCopies() }}
                >
                  {bulkUpdatingTeamSkills ? tx('更新中...', 'Updating...') : tx('更新全部个人副本', 'Update all copies')}
                </button>
              ) : null}
            </div>
          </div>
        ) : null}

        {filteredSkills.length === 0 ? (
          <div className="empty-state">
            <p>{tx('还没有技能内容', 'No skills yet')}</p>
            <p className="empty-hint">{tx('导入或创建技能包后，会在这里看到对应文件夹。', 'Imported or newly created skill bundles will appear here.')}</p>
          </div>
        ) : (
          <div className={`skill-library-workspace${showSkillDetailPane ? ' has-preview' : ''}`}>
            <div className="skill-library-list-shell">
              <div className="skill-library-table-head" aria-hidden="true">
                <span>{tx('技能名称', 'Skill')}</span>
                <span>{tx('来源', 'Source')}</span>
                <span>{tx('状态', 'Status')}</span>
                <span>{tx('操作', 'Actions')}</span>
              </div>
              <div className="skill-library-list" role="list">
              {filteredSkills.map((skill) => {
                const bundlePath = normalizeHubPath(skill.bundlePath)
                const learningItem = learningSummary?.items?.find(
                  (item) => normalizeHubPath(item.path) === bundlePath
                )
                const tile = buildSkillBundleTileModel(skill, locale, learningItem)
                const normalizedSkillPath = normalizeSkillPath(skill.bundlePath || skill.path)
                const publication = activeTeamID
                  ? teamSkillPublicationByPath[normalizedSkillPath] || defaultTeamSkillPublication(skill)
                  : null
                const installStatus = activeTeamID ? teamSkillInstallStatus(skill, personalSkillCopies, teamSkillSubscriptionByPath) : null
                const installActionLabel = installStatus ? teamSkillInstallActionLabel(installStatus, tx) : ''
                const installActionBusy = copyingSkillPath === normalizedSkillPath
                const installActionOverwrite = installStatus === 'update_available'
                const scoreClass = tile.learningScore !== undefined
                  ? (tile.learningScore >= 80 ? 'good' : tile.learningScore >= 60 ? 'medium' : 'poor')
                  : ''
                const reviewLabel = publication ? teamSkillReviewLabel(publication, tx) : ''
                const selected = selectedSkillDetailPath === normalizedSkillPath
                const sourceText = tile.source ? sourceLabel(tile.source, locale) : tx('手动', 'Manual')
                const statusText = reviewLabel
                  || (publication ? teamSkillPublicationLabel(publication, tx) : '')
                  || (installStatus ? teamSkillInstallLabel(installStatus, tx) : '')
                  || (tile.qualityStatus ? qualityStatusLabel(tile.qualityStatus, tx) : '')
                  || (skill.read_only ? tx('只读', 'Read-only') : tx('可编辑', 'Editable'))
                const secondaryMeta = tile.learningScore !== undefined
                  ? tx(`健康度 ${tile.learningScore}%`, `Health ${tile.learningScore}%`)
                  : skill.updated_at
                    ? `${tx('更新于', 'Updated')} ${formatDateTime(skill.updated_at, locale)}`
                    : tx('等待同步记录', 'Waiting for sync history')

                return (
                  <div
                    key={skill.path}
                    className={`skill-library-row${selected ? ' is-selected' : ''}`}
                    role="listitem"
                  >
                    <button
                      type="button"
                      className="skill-library-row-main"
                      aria-pressed={selected}
                      aria-haspopup={isCompactSkillLayout ? 'dialog' : undefined}
                      aria-expanded={isCompactSkillLayout ? selected && skillDetailOpen : selected}
                      onClick={() => {
                        closeMenu()
                        setSelectedBundlePath(normalizedSkillPath)
                        if (isCompactSkillLayout) setSkillDetailOpen(true)
                      }}
                      onDoubleClick={() => openBundleDetail(skill.bundleId)}
                      onFocus={() => setSelectedBundlePath(normalizedSkillPath)}
                    >
                      <span className="materials-tile-icon icon-stack" aria-hidden="true"><Cube weight="duotone" /></span>
                      <span className="skill-library-row-copy">
                        <strong>{skill.name}</strong>
                        <small>{secondaryMeta}</small>
                        <span>{tile.description}</span>
                        {publication?.release_note ? <em>{publication.release_note}</em> : null}
                        {tile.qualityFindings && tile.qualityFindings.length > 0 ? (
                          <em className="skill-library-warning">
                            {tile.qualityFindings[0].title}: {tile.qualityFindings[0].message}
                            {tile.qualityFindings.length > 1 ? ` (+${tile.qualityFindings.length - 1} ${tx('更多问题', 'more issues')})` : ''}
                          </em>
                        ) : null}
                      </span>
                    </button>
                    <div className="skill-library-column skill-library-source">
                      <span className="skill-library-inline-label">{tx('来源', 'Source')}</span>
                      <div className="skill-library-source-stack">
                        <span className="materials-tile-pill materials-source-pill">{sourceText}</span>
                      {skill.tags?.slice(0, 2).map((tag) => (
                        <span key={`${skill.path}-${tag}`} className="materials-tile-pill skill-tag-pill">#{tag}</span>
                      ))}
                      </div>
                    </div>
                    <div className="skill-library-column skill-library-meta">
                      <span className="skill-library-inline-label">{tx('状态', 'Status')}</span>
                      {statusText ? (
                        <span className="skill-library-status-line">{statusText}</span>
                      ) : null}
                      {tile.learningScore !== undefined ? (
                        <span className={`materials-tile-pill skill-score-pill ${scoreClass}`}>
                          {tile.learningScore}%
                        </span>
                      ) : null}
                      {tile.qualityStatus ? (
                        <span className={`materials-tile-pill skill-quality-${tile.qualityStatus}`}>
                          {qualityStatusLabel(tile.qualityStatus, tx)}
                        </span>
                      ) : null}
                    </div>
                    <div className="skill-library-actions">
                      <span className="skill-library-inline-label">{tx('操作', 'Actions')}</span>
                      {installActionLabel ? (
                        <button
                          type="button"
                          className="btn btn-sm btn-primary"
                          disabled={Boolean(copyingSkillPath)}
                          title={installStatus ? teamSkillInstallHint(installStatus, tx) : undefined}
                          onClick={() => { void handleCopySkillAction(skill.bundlePath, installActionOverwrite) }}
                        >
                          {installActionBusy ? tx('处理中...', 'Working...') : installActionLabel}
                        </button>
                      ) : null}
                      <button className="btn btn-sm" type="button" onClick={() => openBundleDetail(skill.bundleId)}>
                        {tx('打开', 'Open')}
                      </button>
                      <div className="materials-tile-menu-wrap">
                        <button
                          type="button"
                          className={`materials-tile-menu-button${isMenuOpen(skill.bundlePath) ? ' is-open' : ''}`}
                          aria-label={tx(`打开 ${skill.name} 的工具菜单`, `Open tools menu for ${skill.name}`)}
                          aria-haspopup="menu"
                          aria-expanded={isMenuOpen(skill.bundlePath)}
                          onClick={() => toggleMenu(skill.bundlePath)}
                        >
                          <DotsThree aria-hidden="true" />
                        </button>
                        {isMenuOpen(skill.bundlePath) ? (
                          <div className="materials-tile-menu-panel" role="menu">
                            <ResourceActionMenu
                              items={[
                                {
                                  key: 'open',
                                  label: tx('进入 bundle', 'Open bundle'),
                                  onSelect: () => {
                                    closeMenu()
                                    openBundleDetail(skill.bundleId)
                                  },
                                },
                                {
                                  key: 'download',
                                  label: tx('下载 ZIP', 'Download ZIP'),
                                  onSelect: () => {
                                    void handleDownloadZip(skill.bundlePath)
                                  },
                                },
                                {
                                  key: 'copy-path',
                                  label: tx('复制 Hub 路径', 'Copy Hub path'),
                                  onSelect: () => {
                                    closeMenu()
                                    void copySkillPath(normalizedSkillPath)
                                  },
                                },
                                ...(activeTeamID
                                  ? [{
                                      key: 'copy-to-personal',
                                      label: installActionLabel || teamSkillInstallLabel(installStatus || 'installed', tx),
                                      disabled: Boolean(copyingSkillPath) || !installActionLabel,
                                      onSelect: () => {
                                        closeMenu()
                                        if (installActionLabel) void handleCopySkillAction(skill.bundlePath, installActionOverwrite)
                                      },
                                    }]
                                  : []),
                                ...(installStatus && installStatus !== 'not_installed'
                                  ? [{
                                      key: 'rollback-version',
                                      label: tx('历史版本回滚...', 'Rollback to backup...'),
                                      onSelect: () => {
                                        closeMenu()
                                        void handleOpenRollback(normalizedSkillPath)
                                      },
                                    }]
                                  : []),
                                ...(activeTeamID && selectedTeam?.can_manage_members
                                  ? [
                                      ...(publication?.review_status === 'requested'
                                        ? [
                                            {
                                              key: 'approve-review',
                                              label: teamSkillPublishingPath === normalizedSkillPath ? tx('处理中...', 'Working...') : tx('通过审查', 'Approve review'),
                                              disabled: Boolean(teamSkillPublishingPath),
                                              onSelect: () => {
                                                closeMenu()
                                                void resolveTeamSkillReview(skill.bundlePath, 'approved')
                                              },
                                            },
                                            {
                                              key: 'request-changes',
                                              label: tx('要求修改', 'Request changes'),
                                              disabled: Boolean(teamSkillPublishingPath),
                                              onSelect: () => {
                                                closeMenu()
                                                void resolveTeamSkillReview(skill.bundlePath, 'changes_requested')
                                              },
                                            },
                                          ]
                                        : []),
                                      ...(publication?.status === 'published' && publication.visibility === 'team'
                                        ? [{
                                            key: 'draft-publication',
                                            label: teamSkillPublishingPath === normalizedSkillPath ? tx('处理中...', 'Working...') : tx('转为草稿', 'Move to draft'),
                                            disabled: Boolean(teamSkillPublishingPath),
                                            onSelect: () => {
                                              closeMenu()
                                              void updateTeamSkillPublication(skill.bundlePath, 'draft')
                                            },
                                          }]
                                        : [{
                                            key: 'publish-skill',
                                            label: teamSkillPublishingPath === normalizedSkillPath ? tx('处理中...', 'Working...') : tx('发布给团队', 'Publish to team'),
                                            disabled: Boolean(teamSkillPublishingPath),
                                            onSelect: () => {
                                              closeMenu()
                                              void updateTeamSkillPublication(skill.bundlePath, 'published')
                                            },
                                          }]),
                                      {
                                        key: 'archive-publication',
                                        label: tx('归档团队共享', 'Archive team share'),
                                        tone: 'danger' as const,
                                        disabled: Boolean(teamSkillPublishingPath) || publication?.status === 'archived',
                                        onSelect: () => {
                                          closeMenu()
                                          void updateTeamSkillPublication(skill.bundlePath, 'archived')
                                        },
                                      },
                                    ]
                                  : []),
                                ...(activeTeamID && selectedTeam?.can_write && !selectedTeam?.can_manage_members && publication?.status !== 'published'
                                  ? [{
                                      key: 'request-review',
                                      label: teamSkillPublishingPath === normalizedSkillPath ? tx('处理中...', 'Working...') : tx('提交审查', 'Request review'),
                                      disabled: Boolean(teamSkillPublishingPath) || publication?.review_status === 'requested',
                                      onSelect: () => {
                                        closeMenu()
                                        void requestTeamSkillReview(skill.bundlePath)
                                      },
                                    }]
                                  : []),
                                ...(!skill.read_only && canWriteCurrentScope
                                  ? [{
                                      key: 'delete',
                                      label: tx('删除', 'Delete'),
                                      tone: 'danger' as const,
                                      onSelect: () => {
                                        closeMenu()
                                        void requestDelete([skill.bundlePath])
                                      },
                                    }]
                                  : []),
                              ]}
                            />
                          </div>
                        ) : null}
                      </div>
                    </div>
                  </div>
                )
              })}
            </div>
            </div>

            {showSkillDetailPane && selectedSkillDetailInfo ? (
              <aside className="skill-detail-panel skill-detail-preview-panel" aria-labelledby="skill-detail-preview-title">
                <div className="skill-detail-preview-head">
                  <div className="skill-detail-head">
                    <span className="materials-tile-icon icon-stack skill-detail-head-icon" aria-hidden="true"><Cube weight="duotone" /></span>
                    <div className="skill-detail-head-copy">
                      <div className="skill-detail-title-row">
                        <strong id="skill-detail-preview-title">{selectedSkillDetailInfo.skill.name}</strong>
                        <div className="skill-detail-title-badges">
                          {skillDetailVersionLabel ? (
                            <span className="skill-detail-title-badge">{skillDetailVersionLabel}</span>
                          ) : null}
                          <span className="skill-detail-title-badge is-soft">{skillScopeLabel}</span>
                        </div>
                      </div>
                      <div className="skill-detail-meta-row">
                        <span className="skill-detail-meta-item">
                          <span className="skill-detail-meta-avatar" aria-hidden="true">{activeTeamID ? 'T' : 'P'}</span>
                          <span>{skillDetailSpaceLabel}</span>
                        </span>
                        <span className="skill-detail-meta-sep" aria-hidden="true" />
                        <span className="skill-detail-meta-item">{skillDetailUpdatedLabel}</span>
                      </div>
                      <p className="skill-detail-description">{selectedSkillDetailInfo.tile.description}</p>
                    </div>
                  </div>
                  <div className="skill-detail-preview-actions">
                    <button className="btn btn-sm" type="button" onClick={() => openBundleDetail(selectedSkillDetailInfo.skill.bundleId)}>
                      {tx('打开文件夹', 'Open folder')}
                    </button>
                    {selectedSkillDetailInfo.installActionLabel ? (
                      <button
                        className="btn btn-sm btn-primary"
                        type="button"
                        disabled={Boolean(copyingSkillPath)}
                        onClick={() => { void handleCopySkillAction(selectedSkillDetailInfo.skill.bundlePath, selectedSkillDetailInfo.installActionOverwrite) }}
                      >
                        {selectedSkillDetailInfo.installActionBusy ? tx('处理中...', 'Working...') : selectedSkillDetailInfo.installActionLabel}
                      </button>
                    ) : null}
                  </div>
                </div>

                <div className="skill-detail-preview-body">
                  <div className="skill-detail-preview-block">
                    <div className="skill-detail-preview-block-head">
                      <strong>{tx('当前状态', 'Current status')}</strong>
                      <span>{skillDetailPrimaryStatus}</span>
                    </div>
                    <div className="skill-detail-badges">
                      {selectedSkillDetailInfo.tile.source ? <span className="materials-tile-pill materials-source-pill">{sourceLabel(selectedSkillDetailInfo.tile.source, locale)}</span> : null}
                      {selectedSkillDetailInfo.publication ? (
                        <span className={`materials-tile-pill team-skill-publication-pill is-${selectedSkillDetailInfo.publication.status}`}>
                          {teamSkillPublicationLabel(selectedSkillDetailInfo.publication, tx)}
                        </span>
                      ) : null}
                      {selectedSkillDetailInfo.reviewLabel ? (
                        <span className={`materials-tile-pill team-skill-review-pill is-${selectedSkillDetailInfo.publication?.review_status || 'none'}`}>
                          {selectedSkillDetailInfo.reviewLabel}
                        </span>
                      ) : null}
                      {selectedSkillDetailInfo.installStatus ? (
                        <span className={`materials-tile-pill team-skill-install-pill is-${selectedSkillDetailInfo.installStatus.replace('_', '-')}`}>
                          {teamSkillInstallLabel(selectedSkillDetailInfo.installStatus, tx)}
                        </span>
                      ) : null}
                      {selectedSkillDetailInfo.tile.learningScore !== undefined ? (
                        <span className={`materials-tile-pill skill-score-pill ${selectedSkillDetailInfo.scoreClass}`}>
                          {tx('健康度 ', 'Health ')}{selectedSkillDetailInfo.tile.learningScore}%
                        </span>
                      ) : null}
                    </div>
                  </div>

                  <div className="skill-detail-preview-grid">
                    <div className="skill-detail-preview-card">
                      <span>{tx('Hub 路径', 'Hub path')}</span>
                      <strong>{selectedSkillDetailPath}</strong>
                      <button className="btn btn-sm" type="button" onClick={() => void copySkillPath(selectedSkillDetailPath)}>
                        {copiedSkillPath === selectedSkillDetailPath ? tx('已复制', 'Copied') : tx('复制路径', 'Copy path')}
                      </button>
                    </div>
                    <div className="skill-detail-preview-card">
                      <span>{tx('包含文件', 'Included files')}</span>
                      <strong>{skillDetailFileEntries.length}</strong>
                      <small>{tx('读取到的 bundle 文件数', 'Bundle files loaded')}</small>
                    </div>
                  </div>

                  <div className="skill-detail-preview-block">
                    <div className="skill-detail-preview-block-head">
                      <strong>{tx('快速预览', 'Quick preview')}</strong>
                      <button className="btn btn-sm" type="button" onClick={() => openFileEditor(selectedSkillDetailInfo.skill.path)}>
                        {tx('编辑 SKILL.md', 'Edit SKILL.md')}
                      </button>
                    </div>
                    {skillDetailLoading ? (
                      <div className="skill-detail-reading-empty">
                        <strong>{tx('正在读取 Skill 正文...', 'Loading skill content...')}</strong>
                        <p>{tx('会同时加载 bundle 文件和主文档。', 'Bundle files and the primary document are loading together.')}</p>
                      </div>
                    ) : skillDetailSnippet ? (
                      <pre className="skill-detail-snippet"><code>{skillDetailSnippet}</code></pre>
                    ) : (
                      <div className="skill-detail-reading-empty">
                        <strong>{tx('还没有可读正文', 'No readable document yet')}</strong>
                        <p>{tx('这个 Skill 目前只有摘要，还没有完整的正文内容。', 'This skill currently has a summary but no full document body yet.')}</p>
                      </div>
                    )}
                  </div>

                  <div className="skill-detail-preview-block">
                    <div className="skill-detail-preview-block-head">
                      <strong>{tx('文件预览', 'Files')}</strong>
                      <button className="btn btn-sm" type="button" onClick={() => { void handleDownloadZip(selectedSkillDetailInfo.skill.bundlePath) }}>
                        {tx('下载 ZIP', 'Download ZIP')}
                      </button>
                    </div>
                    <div className="skill-detail-file-list">
                      {skillDetailFilePreview.length > 0 ? skillDetailFilePreview.map((entry) => {
                        const suffix = entry.is_dir
                          ? tx('目录', 'Folder')
                          : (entry.name.split('.').pop() || tx('文件', 'File')).toUpperCase()
                        return (
                          <button
                            key={entry.path}
                            type="button"
                            className="skill-detail-file-row"
                            onClick={() => {
                              if (entry.is_dir) openBundleFolder(entry.path)
                              else if (isEditableFile(entry)) openFileEditor(entry.path)
                            }}
                          >
                            <span className={`skill-detail-file-badge${entry.is_dir ? ' is-dir' : ''}`}>{suffix}</span>
                            <span className="skill-detail-file-copy">
                              <strong>{entry.name}</strong>
                              <small>{entry.path.replace(`${selectedSkillDetailBundlePath}/`, '')}</small>
                            </span>
                          </button>
                        )
                      }) : (
                        <div className="skill-target-empty">
                          {tx('这个 bundle 里还没有列出文件。', 'No files are listed in this bundle yet.')}
                        </div>
                      )}
                    </div>
                  </div>

                  <div className="skill-detail-preview-block">
                    <div className="skill-detail-preview-block-head">
                      <strong>{tx('支持平台', 'Supported platforms')}</strong>
                      <button type="button" className="btn btn-sm" onClick={() => changeActiveTab('assignments')}>
                        {tx('管理分配', 'Manage')}
                      </button>
                    </div>
                    <div className="skill-detail-platform-list">
                      {skillAgentTargets.length > 0 ? skillAgentTargets.map((agent) => {
                        const isAssigned = selectedSkillDetailInfo.tile.assignedAgents?.includes(agent.id) || false
                        return (
                          <div key={agent.id} className={`skill-detail-platform-row${isAssigned ? ' is-assigned' : ''}`}>
                            <span className="skill-detail-platform-name">
                              <strong>{agent.name}</strong>
                              <small>{agent.pathHint}</small>
                            </span>
                            <em>{isAssigned ? agent.label : tx('可接入', 'Available')}</em>
                          </div>
                        )
                      }) : (
                        <div className="skill-target-empty">
                          {tx('还没有读取到本机工具目标。', 'No local tool targets loaded yet.')}
                        </div>
                      )}
                    </div>
                  </div>

                  <section className={`skill-detail-sidebar-section skill-detail-quality${selectedSkillDetailInfo.tile.qualityFindings?.length ? '' : ' is-clean'}`}>
                    <strong>{tx('质量提示', 'Quality notes')}</strong>
                    {selectedSkillDetailInfo.tile.qualityFindings?.length ? (
                      selectedSkillDetailInfo.tile.qualityFindings.slice(0, 3).map((finding, index) => (
                        <p key={`${finding.title}-${index}`}>
                          <span>{finding.title}</span>
                          {finding.message}
                        </p>
                      ))
                    ) : (
                      <p>{tx('当前没有明显质量问题。', 'No obvious quality findings right now.')}</p>
                    )}
                  </section>
                </div>
              </aside>
            ) : null}

            {showSkillDetailModal ? (
              <div
                className="skill-detail-modal-backdrop"
                onMouseDown={(event) => {
                  if (event.target === event.currentTarget) setSkillDetailOpen(false)
                }}
              >
                <aside
                  className="skill-detail-panel skill-detail-modal"
                  role="dialog"
                  aria-modal="true"
                  aria-labelledby="skill-detail-modal-title"
                  onMouseDown={(event) => event.stopPropagation()}
                >
                  {selectedSkillDetailInfo ? (
                    <>
                      <div className="skill-detail-modal-head">
                        <div className="skill-detail-head">
                          <span className="materials-tile-icon icon-stack skill-detail-head-icon" aria-hidden="true"><Cube weight="duotone" /></span>
                          <div className="skill-detail-head-copy">
                            <div className="skill-detail-title-row">
                              <strong id="skill-detail-modal-title">{selectedSkillDetailInfo.skill.name}</strong>
                              <div className="skill-detail-title-badges">
                                {skillDetailVersionLabel ? (
                                  <span className="skill-detail-title-badge">{skillDetailVersionLabel}</span>
                                ) : null}
                                <span className="skill-detail-title-badge is-soft">{skillScopeLabel}</span>
                              </div>
                            </div>
                            <div className="skill-detail-meta-row">
                              <span className="skill-detail-meta-item">
                                <span className="skill-detail-meta-avatar" aria-hidden="true">{activeTeamID ? 'T' : 'P'}</span>
                                <span>{skillDetailSpaceLabel}</span>
                              </span>
                              <span className="skill-detail-meta-sep" aria-hidden="true" />
                              <span className="skill-detail-meta-item">{skillDetailUpdatedLabel}</span>
                            </div>
                            <p className="skill-detail-description">{selectedSkillDetailInfo.tile.description}</p>
                            <div className="skill-detail-badges">
                              {selectedSkillDetailInfo.tile.source ? <span className="materials-tile-pill materials-source-pill">{sourceLabel(selectedSkillDetailInfo.tile.source, locale)}</span> : null}
                              {selectedSkillDetailInfo.publication ? (
                                <span className={`materials-tile-pill team-skill-publication-pill is-${selectedSkillDetailInfo.publication.status}`}>
                                  {teamSkillPublicationLabel(selectedSkillDetailInfo.publication, tx)}
                                </span>
                              ) : null}
                              {selectedSkillDetailInfo.reviewLabel ? (
                                <span className={`materials-tile-pill team-skill-review-pill is-${selectedSkillDetailInfo.publication?.review_status || 'none'}`}>
                                  {selectedSkillDetailInfo.reviewLabel}
                                </span>
                              ) : null}
                              {selectedSkillDetailInfo.installStatus ? (
                                <span className={`materials-tile-pill team-skill-install-pill is-${selectedSkillDetailInfo.installStatus.replace('_', '-')}`}>
                                  {teamSkillInstallLabel(selectedSkillDetailInfo.installStatus, tx)}
                                </span>
                              ) : null}
                              {selectedSkillDetailInfo.tile.learningScore !== undefined ? (
                                <span className={`materials-tile-pill skill-score-pill ${selectedSkillDetailInfo.scoreClass}`}>
                                  {tx('健康度 ', 'Health ')}{selectedSkillDetailInfo.tile.learningScore}%
                                </span>
                              ) : null}
                            </div>
                          </div>
                        </div>
                        <div className="skill-detail-head-actions">
                          <button className="btn skill-detail-head-button" type="button" onClick={() => openBundleDetail(selectedSkillDetailInfo.skill.bundleId)}>
                            {tx('打开 Skill 文件夹', 'Open skill folder')}
                          </button>
                          {selectedSkillDetailInfo.installActionLabel ? (
                            <button
                              className="btn btn-primary skill-detail-head-button skill-detail-head-button-primary"
                              type="button"
                              disabled={Boolean(copyingSkillPath)}
                              onClick={() => { void handleCopySkillAction(selectedSkillDetailInfo.skill.bundlePath, selectedSkillDetailInfo.installActionOverwrite) }}
                            >
                              {selectedSkillDetailInfo.installActionBusy ? tx('处理中...', 'Working...') : selectedSkillDetailInfo.installActionLabel}
                            </button>
                          ) : null}
                          <button
                            type="button"
                            className="modal-icon-btn skill-detail-modal-close"
                            aria-label={tx('关闭详情', 'Close detail')}
                            onClick={() => setSkillDetailOpen(false)}
                          >
                            <X aria-hidden="true" />
                          </button>
                        </div>
                      </div>

                      <div className="skill-detail-modal-body">
                        <div className="skill-detail-reading-pane">
                          {skillDetailError ? (
                            <div className="skill-detail-inline-alert">{skillDetailError}</div>
                          ) : null}
                          {skillDetailLoading ? (
                            <div className="skill-detail-reading-empty">
                              <strong>{tx('正在读取 Skill 正文...', 'Loading skill content...')}</strong>
                              <p>{tx('会同时加载 bundle 文件和主文档。', 'Bundle files and the primary document are loading together.')}</p>
                            </div>
                          ) : skillDetailMarkdownSource ? (
                            <Suspense
                              fallback={(
                                <div className="skill-detail-reading-empty">
                                  <strong>{tx('正在准备阅读内容...', 'Preparing reading content...')}</strong>
                                </div>
                              )}
                            >
                              <MarkdownPreview
                                source={skillDetailMarkdownSource}
                                className="skill-detail-markdown"
                                style={{ background: 'transparent' }}
                              />
                            </Suspense>
                          ) : (
                            <div className="skill-detail-reading-empty">
                              <strong>{tx('还没有可读正文', 'No readable document yet')}</strong>
                              <p>{tx('这个 Skill 目前只有摘要，还没有完整的正文内容。', 'This skill currently has a summary but no full document body yet.')}</p>
                            </div>
                          )}
                        </div>

                        <div className="skill-detail-modal-sidebar">
                          <section className="skill-detail-sidebar-section">
                            <div className="skill-detail-sidebar-head">
                              <strong>{tx('包含文件', 'Included files')}</strong>
                              <span>{skillDetailFileEntries.length} {tx('项', 'items')}</span>
                            </div>
                            <div className="skill-detail-file-list">
                              {skillDetailFileEntries.length > 0 ? skillDetailFileEntries.map((entry) => {
                                const suffix = entry.is_dir
                                  ? tx('目录', 'Folder')
                                  : (entry.name.split('.').pop() || tx('文件', 'File')).toUpperCase()
                                return (
                                  <button
                                    key={entry.path}
                                    type="button"
                                    className="skill-detail-file-row"
                                    onClick={() => {
                                      if (entry.is_dir) openBundleFolder(entry.path)
                                      else if (isEditableFile(entry)) openFileEditor(entry.path)
                                    }}
                                  >
                                    <span className={`skill-detail-file-badge${entry.is_dir ? ' is-dir' : ''}`}>{suffix}</span>
                                    <span className="skill-detail-file-copy">
                                      <strong>{entry.name}</strong>
                                      <small>{entry.path.replace(`${selectedSkillDetailBundlePath}/`, '')}</small>
                                    </span>
                                  </button>
                                )
                              }) : (
                                <div className="skill-target-empty">
                                  {tx('这个 bundle 里还没有列出文件。', 'No files are listed in this bundle yet.')}
                                </div>
                              )}
                            </div>
                          </section>

                          <section className="skill-detail-sidebar-section">
                            <div className="skill-detail-sidebar-head">
                              <strong>{tx('Hub 路径', 'Hub path')}</strong>
                              <button className="btn btn-sm" type="button" onClick={() => void copySkillPath(selectedSkillDetailPath)}>
                                {copiedSkillPath === selectedSkillDetailPath ? tx('已复制', 'Copied') : tx('复制', 'Copy')}
                              </button>
                            </div>
                            <div className="skill-detail-path-card">
                              <code>{selectedSkillDetailPath}</code>
                              <small>{selectedSkillDetailInfo.skill.path}</small>
                            </div>
                          </section>

                          <section className="skill-detail-sidebar-section">
                            <div className="skill-detail-sidebar-head">
                              <strong>{tx('支持平台', 'Supported platforms')}</strong>
                              <button type="button" className="btn btn-sm" onClick={() => changeActiveTab('assignments')}>
                                {tx('管理分配', 'Manage')}
                              </button>
                            </div>
                            <div className="skill-detail-platform-list">
                              {skillAgentTargets.length > 0 ? skillAgentTargets.map((agent) => {
                                const isAssigned = selectedSkillDetailInfo.tile.assignedAgents?.includes(agent.id) || false
                                return (
                                  <div key={agent.id} className={`skill-detail-platform-row${isAssigned ? ' is-assigned' : ''}`}>
                                    <span className="skill-detail-platform-name">
                                      <strong>{agent.name}</strong>
                                      <small>{agent.pathHint}</small>
                                    </span>
                                    <em>{isAssigned ? agent.label : tx('可接入', 'Available')}</em>
                                  </div>
                                )
                              }) : (
                                <div className="skill-target-empty">
                                  {tx('还没有读取到本机工具目标。', 'No local tool targets loaded yet.')}
                                </div>
                              )}
                            </div>
                          </section>

                          <section className="skill-detail-sidebar-section">
                            <strong>{tx('快速操作', 'Quick actions')}</strong>
                            <div className="skill-detail-quick-actions">
                              <button className="btn btn-sm" type="button" onClick={() => openFileEditor(selectedSkillDetailInfo.skill.path)}>
                                {tx('编辑 SKILL.md', 'Edit SKILL.md')}
                              </button>
                              <button className="btn btn-sm" type="button" onClick={() => { void handleDownloadZip(selectedSkillDetailInfo.skill.bundlePath) }}>
                                {tx('下载 ZIP', 'Download ZIP')}
                              </button>
                            </div>
                          </section>

                          <section className={`skill-detail-sidebar-section skill-detail-quality${selectedSkillDetailInfo.tile.qualityFindings?.length ? '' : ' is-clean'}`}>
                            <strong>{tx('质量提示', 'Quality notes')}</strong>
                            {selectedSkillDetailInfo.tile.qualityFindings?.length ? (
                              selectedSkillDetailInfo.tile.qualityFindings.slice(0, 4).map((finding, index) => (
                                <p key={`${finding.title}-${index}`}>
                                  <span>{finding.title}</span>
                                  {finding.message}
                                </p>
                              ))
                            ) : (
                              <p>{tx('当前没有明显质量问题。', 'No obvious quality findings right now.')}</p>
                            )}
                          </section>

                          {activeTeamID && selectedTeam?.can_manage_members ? (
                            <section className="skill-detail-sidebar-section skill-detail-admin-actions">
                              <strong>{tx('团队发布', 'Team publishing')}</strong>
                              <div>
                                <button
                                  className="btn btn-sm"
                                  type="button"
                                  disabled={Boolean(teamSkillPublishingPath) || selectedSkillDetailInfo.publication?.status === 'published'}
                                  onClick={() => { void updateTeamSkillPublication(selectedSkillDetailInfo.skill.bundlePath, 'published') }}
                                >
                                  {tx('发布', 'Publish')}
                                </button>
                                <button
                                  className="btn btn-sm"
                                  type="button"
                                  disabled={Boolean(teamSkillPublishingPath) || selectedSkillDetailInfo.publication?.status === 'draft'}
                                  onClick={() => { void updateTeamSkillPublication(selectedSkillDetailInfo.skill.bundlePath, 'draft') }}
                                >
                                  {tx('草稿', 'Draft')}
                                </button>
                                <button
                                  className="btn btn-sm"
                                  type="button"
                                  disabled={Boolean(teamSkillPublishingPath) || selectedSkillDetailInfo.publication?.status === 'archived'}
                                  onClick={() => { void updateTeamSkillPublication(selectedSkillDetailInfo.skill.bundlePath, 'archived') }}
                                >
                                  {tx('归档', 'Archive')}
                                </button>
                              </div>
                            </section>
                          ) : null}

                          {skillDetailAssignedTargets.length > 0 ? (
                            <section className="skill-detail-sidebar-section">
                              <strong>{tx('已分配目标', 'Assigned targets')}</strong>
                              <div className="skill-detail-assigned-list">
                                {skillDetailAssignedTargets.map((agent) => (
                                  <span key={`assigned-${agent.id}`} className="materials-tile-pill skill-agents-pill">{agent.name}</span>
                                ))}
                              </div>
                            </section>
                          ) : null}
                        </div>
                      </div>

                      <div className="skill-detail-modal-footer">
                        <div className={`skill-detail-footer-status${skillDetailError ? ' is-warn' : ''}`}>
                          <span className="skill-detail-footer-dot" aria-hidden="true" />
                          <span>
                            {skillDetailLoading
                              ? tx('详情读取中', 'Loading details')
                              : skillDetailError
                                ? tx('部分信息未加载完整', 'Some details could not be loaded')
                                : tx('详情已就绪', 'Detail ready')}
                          </span>
                        </div>
                        <div className="skill-detail-footer-meta">
                          {skillDetailUpdatedAt ? formatDateTime(skillDetailUpdatedAt, locale) : ''}
                        </div>
                      </div>
                    </>
                  ) : (
                    <div className="skill-detail-empty">
                      <strong>{tx('选择一个 Skill', 'Select a skill')}</strong>
                      <p>{tx('详情、路径复制和团队操作会显示在这里。', 'Details, path copy, and team actions appear here.')}</p>
                    </div>
                  )}
                </aside>
              </div>
            ) : null}
          </div>
        )}
        </section>
      )}

      <ResourceConfirmDialog
        open={Boolean(deleteDialog)}
        kicker={tx('删除确认', 'Delete confirmation')}
        title={deleteDialog?.nonEmptyDirectories.length ? tx('这些目录不是空的', 'These folders are not empty') : tx('确认删除选中条目', 'Confirm deletion')}
        description={deleteDialog?.nonEmptyDirectories.length
          ? tx('确认后会递归删除其中所有可写文件和文件夹。只读内容不会被删除，可能会继续保留。', 'Continuing will recursively delete all writable files and folders inside. Read-only content will not be deleted and may remain in place.')
          : tx('这个操作会删除选中的技能文件或 bundle，且不可撤销。', 'This will delete the selected skill file or bundle and cannot be undone.')}
        cancelLabel={tx('取消', 'Cancel')}
        confirmLabel={deleteSubmitting ? tx('删除中...', 'Deleting...') : tx('确认删除', 'Delete')}
        tone="danger"
        submitting={deleteSubmitting}
        onCancel={closeDeleteDialog}
        onConfirm={() => void confirmDelete()}
      />

      {/* Diff Preview Modal */}
      {showDiffModal && (
        <div style={{
          position: 'fixed',
          top: 0, left: 0, right: 0, bottom: 0,
          backgroundColor: 'rgba(0,0,0,0.5)',
          backdropFilter: 'blur(8px)',
          display: 'flex',
          justifyContent: 'center',
          alignItems: 'center',
          zIndex: 1000,
        }}>
          <div className="card" style={{
            width: '80%',
            maxWidth: '900px',
            maxHeight: '80vh',
            display: 'flex',
            flexDirection: 'column',
            backgroundColor: 'var(--weui-BG-2, #fff)',
            borderRadius: '12px',
            overflow: 'hidden',
            boxShadow: '0 8px 32px rgba(0,0,0,0.25)',
            border: '1px solid var(--weui-FG-3, rgba(0,0,0,0.1))',
          }}>
            <div className="card-header" style={{
              padding: '16px 24px',
              borderBottom: '1px solid var(--weui-FG-3, rgba(0,0,0,0.1))',
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
            }}>
              <h4 style={{ margin: 0, fontWeight: 'bold' }}>{tx('版本更新差异对比', 'Version Update Diff')}</h4>
              <button className="btn btn-sm btn-icon" title={tx('关闭', 'Close')} aria-label={tx('关闭', 'Close')} onClick={() => setShowDiffModal(false)}><X aria-hidden="true" /></button>
            </div>
            
            <div className="card-body" style={{
              padding: '24px',
              overflowY: 'auto',
              flex: 1,
            }}>
              <p style={{ marginBottom: '16px', color: 'var(--weui-FG-1, rgba(0,0,0,0.6))' }}>
                {tx('请在覆盖您的本地个人副本前，仔细查看以下与团队最新版本的代码差异：', 'Please carefully inspect the code differences before overwriting your local copy:')}
              </p>
              
              <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
                {diffFiles.map((file) => {
                  return (
                    <div key={file.rel_path} style={{
                      border: '1px solid var(--weui-FG-3, rgba(0,0,0,0.1))',
                      borderRadius: '8px',
                      overflow: 'hidden',
                    }}>
                      <div style={{
                        padding: '8px 16px',
                        backgroundColor: 'var(--weui-BG-1, #f7f7f7)',
                        display: 'flex',
                        justifyContent: 'space-between',
                        alignItems: 'center',
                        fontSize: '14px',
                      }}>
                        <strong style={{ fontFamily: 'monospace' }}>{file.rel_path}</strong>
                        <span className={`pill ${
                          file.status === 'added' ? 'is-success' :
                          file.status === 'modified' ? 'is-warning' :
                          file.status === 'deleted' ? 'is-danger' : ''
                        }`} style={{ fontSize: '12px' }}>
                          {file.status === 'added' ? tx('新增', 'Added') :
                           file.status === 'modified' ? tx('修改', 'Modified') :
                           file.status === 'deleted' ? tx('删除', 'Deleted') : tx('未变', 'Unchanged')}
                        </span>
                      </div>
                      
                      {file.status === 'modified' && (
                        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '8px', padding: '12px', fontSize: '12px', fontFamily: 'monospace', overflowX: 'auto' }}>
                          <div style={{ padding: '8px', backgroundColor: 'rgba(250,81,81,0.05)', border: '1px solid rgba(250,81,81,0.2)', borderRadius: '4px' }}>
                            <div style={{ color: 'var(--weui-RED, #fa5151)', fontWeight: 'bold', marginBottom: '4px' }}>{tx('您的旧副本', 'Your Copy')}</div>
                            <pre style={{ margin: 0, whiteSpace: 'pre-wrap' }}>{file.target_content}</pre>
                          </div>
                          <div style={{ padding: '8px', backgroundColor: 'rgba(7,193,96,0.05)', border: '1px solid rgba(7,193,96,0.2)', borderRadius: '4px' }}>
                            <div style={{ color: 'var(--weui-BRAND, #07c160)', fontWeight: 'bold', marginBottom: '4px' }}>{tx('团队最新版', 'Team Version')}</div>
                            <pre style={{ margin: 0, whiteSpace: 'pre-wrap' }}>{file.source_content}</pre>
                          </div>
                        </div>
                      )}

                      {file.status === 'added' && (
                        <div style={{ padding: '12px', fontSize: '12px', fontFamily: 'monospace', backgroundColor: 'rgba(7,193,96,0.05)', borderTop: '1px solid var(--weui-FG-3, rgba(0,0,0,0.1))', overflowX: 'auto' }}>
                          <pre style={{ margin: 0, whiteSpace: 'pre-wrap', color: 'var(--weui-BRAND, #07c160)' }}>{file.source_content}</pre>
                        </div>
                      )}

                      {file.status === 'deleted' && (
                        <div style={{ padding: '12px', fontSize: '12px', fontFamily: 'monospace', backgroundColor: 'rgba(250,81,81,0.05)', borderTop: '1px solid var(--weui-FG-3, rgba(0,0,0,0.1))', overflowX: 'auto' }}>
                          <pre style={{ margin: 0, whiteSpace: 'pre-wrap', color: 'var(--weui-RED, #fa5151)' }}>{file.target_content}</pre>
                        </div>
                      )}
                    </div>
                  )
                })}
                {diffFiles.length === 0 && (
                  <div style={{ textAlign: 'center', padding: '32px', color: 'var(--weui-FG-1, rgba(0,0,0,0.6))' }}>
                    {tx('两个版本完全一致，无需更新。', 'Both versions are identical. No update needed.')}
                  </div>
                )}
              </div>
            </div>
            
            <div className="card-footer" style={{
              padding: '16px 24px',
              borderTop: '1px solid var(--weui-FG-3, rgba(0,0,0,0.1))',
              display: 'flex',
              justifyContent: 'flex-end',
              gap: '12px',
            }}>
              <button className="btn" onClick={() => setShowDiffModal(false)}>{tx('取消', 'Cancel')}</button>
              {diffFiles.length > 0 && (
                <button className="btn btn-primary" onClick={async () => {
                  setShowDiffModal(false)
                  await copyTeamSkillToPersonal(diffSourceSkillPath, true)
                }}>{tx('确认覆盖更新', 'Overwrite & Update')}</button>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Rollback Modal */}
      {showRollbackModal && (
        <div style={{
          position: 'fixed',
          top: 0, left: 0, right: 0, bottom: 0,
          backgroundColor: 'rgba(0,0,0,0.5)',
          backdropFilter: 'blur(8px)',
          display: 'flex',
          justifyContent: 'center',
          alignItems: 'center',
          zIndex: 1000,
        }}>
          <div className="card" style={{
            width: '80%',
            maxWidth: '500px',
            maxHeight: '60vh',
            display: 'flex',
            flexDirection: 'column',
            backgroundColor: 'var(--weui-BG-2, #fff)',
            borderRadius: '12px',
            overflow: 'hidden',
            boxShadow: '0 8px 32px rgba(0,0,0,0.25)',
            border: '1px solid var(--weui-FG-3, rgba(0,0,0,0.1))',
          }}>
            <div className="card-header" style={{
              padding: '16px 24px',
              borderBottom: '1px solid var(--weui-FG-3, rgba(0,0,0,0.1))',
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
            }}>
              <h4 style={{ margin: 0, fontWeight: 'bold' }}>{tx('选择历史备份回滚', 'Rollback to backup')}</h4>
              <button className="btn btn-sm btn-icon" title={tx('关闭', 'Close')} aria-label={tx('关闭', 'Close')} onClick={() => setShowRollbackModal(false)}><X aria-hidden="true" /></button>
            </div>
            
            <div className="card-body" style={{
              padding: '24px',
              overflowY: 'auto',
              flex: 1,
            }}>
              <p style={{ marginBottom: '16px', color: 'var(--weui-FG-1, rgba(0,0,0,0.6))', fontSize: '14px' }}>
                {tx('选择该技能在此前更新时自动保存的备份，可一键将其还原覆盖回本地个人空间：', 'Select a previously auto-saved backup to restore to your personal space:')}
              </p>
              
              <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                {backupsList.map((backup) => {
                  const dateStr = backup.name.replace('-backup.zip', '')
                  let formattedDate = dateStr
                  if (dateStr.length >= 15) {
                    formattedDate = `${dateStr.substring(0,4)}-${dateStr.substring(4,6)}-${dateStr.substring(6,8)} ${dateStr.substring(9,11)}:${dateStr.substring(11,13)}:${dateStr.substring(13,15)} UTC`
                  }
                  return (
                    <button
                      key={backup.path}
                      className="btn"
                      style={{
                        width: '100%',
                        textAlign: 'left',
                        padding: '12px 16px',
                        display: 'flex',
                        justifyContent: 'space-between',
                        alignItems: 'center',
                        border: '1px solid var(--weui-FG-3, rgba(0,0,0,0.1))',
                        borderRadius: '6px',
                      }}
                      disabled={rollingBack}
                      onClick={() => {
                        setRollingBack(true)
                        void handleRollbackExecute(backup.path).finally(() => setRollingBack(false))
                      }}
                    >
                      <span>{formattedDate}</span>
                      <small style={{ color: 'var(--weui-LINK, #576b95)' }}>{tx('点击回退', 'Restore')}</small>
                    </button>
                  )
                })}
                {backupsList.length === 0 && (
                  <div style={{ textAlign: 'center', padding: '32px', color: 'var(--weui-FG-1, rgba(0,0,0,0.6))', fontSize: '14px' }}>
                    {tx('当前技能暂无历史备份包。', 'No history backups available.')}
                  </div>
                )}
              </div>
            </div>
            
            <div className="card-footer" style={{
              padding: '16px 24px',
              borderTop: '1px solid var(--weui-FG-3, rgba(0,0,0,0.1))',
              display: 'flex',
              justifyContent: 'flex-end',
            }}>
              <button className="btn" disabled={rollingBack} onClick={() => setShowRollbackModal(false)}>{tx('关闭', 'Close')}</button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

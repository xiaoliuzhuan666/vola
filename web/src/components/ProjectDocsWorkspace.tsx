import { lazy, Suspense, useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import {
  ArrowLeft,
  ArrowRight,
  ArrowsClockwise,
  Check,
  CheckCircle,
  Copy,
  Eye,
  FileText,
  FolderOpen,
  Funnel,
  MagnifyingGlass,
  Plus,
  ShieldCheck,
  WarningCircle,
  X,
} from '@phosphor-icons/react'
import type {
  LocalDocumentLibraryUploadResponse,
  LocalDocumentPreviewResponse,
  LocalDocumentReadStatusResponse,
  LocalKnowledgeDocument,
  LocalKnowledgeIndexResponse,
  LocalKnowledgeIndexTaskResponse,
  LocalLibraryTrackedRoot,
  Team,
} from '../api'

const MarkdownPreview = lazy(() => import('@uiw/react-markdown-preview/nohighlight'))

const MIN_SELECTION = 3
const MAX_SELECTION = 5
const PAGE_SIZE = 50

type ProjectDocsStep = 1 | 2 | 3
type ProjectDocsListMode = 'recommended' | 'all'
type ProjectDocsSyncScope = 'local_only' | 'personal_devices' | 'team'
type ProjectDocsCategory = 'all' | 'entry' | 'project' | 'handoff' | 'docs' | 'other'

interface ProjectDocsProgress {
  percent: number
  title: string
  detail: string
  tone?: 'idle' | 'running' | 'done' | 'error'
}

interface ProjectDocsWorkspaceProps {
  index: LocalKnowledgeIndexResponse | null
  trackedRoots: LocalLibraryTrackedRoot[]
  recommendedPaths: string[]
  selectedPaths: string[]
  activePath: string
  teams: Team[]
  selectedTeamID: string
  syncScope: ProjectDocsSyncScope
  createPublicShare: boolean
  uploadResult: LocalDocumentLibraryUploadResponse | null
  scanning: boolean
  taskStatus: LocalKnowledgeIndexTaskResponse | null
  taskCanceling: boolean
  uploading: boolean
  progress: ProjectDocsProgress | null
  error: string
  notice: string
  importNotice: string
  activeReadStatus: LocalDocumentReadStatusResponse | null
  activeReadStatusLoading: boolean
  preview: LocalDocumentPreviewResponse | null
  previewLoading: boolean
  previewError: string
  agentPrompt: string
  copied: string
  locale: 'zh-CN' | 'en'
  tx: (zh: string, en: string) => string
  onPickRoot: () => void | Promise<void>
  onImportCodex: () => void | Promise<void>
  onScan: () => void | Promise<void>
  onCancelScan: () => void
  onTogglePath: (path: string) => void
  onOpenPath: (path: string) => void
  onClearSelection: () => void
  onTeamChange: (teamID: string) => void
  onSyncScopeChange: (scope: ProjectDocsSyncScope) => void
  onCreatePublicShareChange: (enabled: boolean) => void
  onSave: () => void
  onCopyAgentPrompt: () => void
  onCopySelectedPaths: () => void
}

function fileName(path: string) {
  return path.split('/').filter(Boolean).pop() || path
}

function projectLabel(doc: LocalKnowledgeDocument, tx: ProjectDocsWorkspaceProps['tx']) {
  return doc.project_name || fileName(doc.project_path || '') || tx('未归类项目', 'Other files')
}

function projectKey(doc: LocalKnowledgeDocument) {
  if (doc.project_path) return doc.project_path
  if (doc.project_name) return doc.project_name
  const parts = doc.path.split('/').filter(Boolean)
  return parts.length > 1 ? parts.slice(0, -1).join('/') : doc.path
}

function relativeDirectory(doc: LocalKnowledgeDocument) {
  const projectPath = (doc.project_path || '').replace(/\/$/, '')
  const relative = projectPath && doc.path.startsWith(`${projectPath}/`)
    ? doc.path.slice(projectPath.length + 1)
    : doc.path
  const parts = relative.split('/').filter(Boolean)
  if (parts.length <= 1) return '/'
  return `/${parts.slice(0, -1).join('/')}/`
}

function categoryForDocument(doc: LocalKnowledgeDocument): Exclude<ProjectDocsCategory, 'all'> {
  const path = doc.path.toLowerCase()
  const name = fileName(path)
  if (['agents.md', 'claude.md', 'readme.md', 'skill.md', 'memory.md'].includes(name)) return 'entry'
  if (path.includes('/project-facts/') || path.includes('/changes/') || path.includes('requirements') || path.includes('design.md')) return 'project'
  if (path.includes('handover') || path.includes('release') || path.includes('verification') || path.includes('验收')) return 'handoff'
  if (path.includes('/docs/') || (doc.category || '').toLowerCase().includes('doc')) return 'docs'
  return 'other'
}

function categoryLabel(category: ProjectDocsCategory, tx: ProjectDocsWorkspaceProps['tx']) {
  switch (category) {
    case 'entry': return tx('入口文档', 'Entry docs')
    case 'project': return tx('项目事实', 'Project facts')
    case 'handoff': return tx('交接与验收', 'Handoff and checks')
    case 'docs': return tx('项目文档', 'Project docs')
    case 'other': return tx('其他 Markdown', 'Other Markdown')
    default: return tx('全部类型', 'All types')
  }
}

function recommendationReason(doc: LocalKnowledgeDocument, tx: ProjectDocsWorkspaceProps['tx']) {
  const category = categoryForDocument(doc)
  if (category === 'entry') return tx('项目入口与约束', 'Project entry and rules')
  if (category === 'project') return tx('项目事实相关', 'Project facts')
  if (category === 'handoff') return tx('交接与验收相关', 'Handoff and checks')
  if (doc.score >= 0.85) return tx('内容相关度高', 'High relevance')
  if (doc.updated_at) return tx('近期项目资料', 'Recent project material')
  return tx('项目核心资料', 'Core project material')
}

function formatDate(value: string | undefined, locale: 'zh-CN' | 'en') {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleDateString(locale === 'zh-CN' ? 'zh-CN' : 'en-US')
}

function groupDocuments(docs: LocalKnowledgeDocument[], tx: ProjectDocsWorkspaceProps['tx']) {
  const groups = new Map<string, LocalKnowledgeDocument[]>()
  docs.forEach((doc) => {
    const key = projectLabel(doc, tx)
    groups.set(key, [...(groups.get(key) || []), doc])
  })
  return Array.from(groups.entries())
}

export default function ProjectDocsWorkspace({
  index,
  trackedRoots,
  recommendedPaths,
  selectedPaths,
  activePath,
  teams,
  selectedTeamID,
  syncScope,
  createPublicShare,
  uploadResult,
  scanning,
  taskStatus,
  taskCanceling,
  uploading,
  progress,
  error,
  notice,
  importNotice,
  activeReadStatus,
  activeReadStatusLoading,
  preview,
  previewLoading,
  previewError,
  agentPrompt,
  copied,
  locale,
  tx,
  onPickRoot,
  onImportCodex,
  onScan,
  onCancelScan,
  onTogglePath,
  onOpenPath,
  onClearSelection,
  onTeamChange,
  onSyncScopeChange,
  onCreatePublicShareChange,
  onSave,
  onCopyAgentPrompt,
  onCopySelectedPaths,
}: ProjectDocsWorkspaceProps) {
  const [step, setStep] = useState<ProjectDocsStep>(index ? 2 : 1)
  const [listMode, setListMode] = useState<ProjectDocsListMode>('recommended')
  const [query, setQuery] = useState('')
  const [category, setCategory] = useState<ProjectDocsCategory>('all')
  const [page, setPage] = useState(1)
  const [quickPreviewPath, setQuickPreviewPath] = useState('')
  const [scopeAction, setScopeAction] = useState<'' | 'pick' | 'codex' | 'scan'>('')
  const [handledIndexVersion, setHandledIndexVersion] = useState(index?.generated_at || '')

  useEffect(() => {
    const nextVersion = index?.generated_at || ''
    if (scanning || !nextVersion || nextVersion === handledIndexVersion) return
    setHandledIndexVersion(nextVersion)
    setStep(2)
  }, [index?.generated_at, handledIndexVersion, scanning])

  useEffect(() => {
    setPage(1)
  }, [listMode, query, category])

  useEffect(() => {
    if (!quickPreviewPath) return
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setQuickPreviewPath('')
    }
    window.addEventListener('keydown', closeOnEscape)
    return () => window.removeEventListener('keydown', closeOnEscape)
  }, [quickPreviewPath])

  const safeDocs = useMemo(
    () => (index?.documents || []).filter((doc) => !doc.sensitive_candidate),
    [index],
  )
  const selectedSet = useMemo(() => new Set(selectedPaths), [selectedPaths])
  const selectedDocs = useMemo(
    () => safeDocs.filter((doc) => selectedSet.has(doc.path)).slice(0, MAX_SELECTION),
    [safeDocs, selectedSet],
  )
  const recommendedSet = useMemo(() => new Set(recommendedPaths), [recommendedPaths])
  const recommendedDisplaySet = useMemo(() => {
    const display = new Set(recommendedPaths)
    const recommendedProjects = new Set(
      safeDocs.filter((doc) => recommendedSet.has(doc.path)).map(projectKey),
    )
    recommendedProjects.forEach((project) => {
      const projectDocs = safeDocs
        .filter((doc) => projectKey(doc) === project)
        .sort((left, right) => (right.score || 0) - (left.score || 0))
      const recommendedCount = projectDocs.filter((doc) => recommendedSet.has(doc.path)).length
      projectDocs.slice(0, Math.max(4, recommendedCount)).forEach((doc) => {
        if (display.size < 20) display.add(doc.path)
      })
    })
    return display
  }, [recommendedPaths, recommendedSet, safeDocs])
  const normalizedQuery = query.trim().toLowerCase()
  const filteredDocs = useMemo(() => {
    const matches = safeDocs.filter((doc) => {
      if (listMode === 'recommended' && !recommendedDisplaySet.has(doc.path)) return false
      if (category !== 'all' && categoryForDocument(doc) !== category) return false
      if (!normalizedQuery) return true
      return [doc.title, doc.path, doc.project_name, doc.summary, doc.excerpt]
        .filter(Boolean)
        .join('\n')
        .toLowerCase()
        .includes(normalizedQuery)
    })
    if (listMode !== 'recommended') return matches
    return matches.sort((left, right) => {
      const projectDiff = projectKey(left).localeCompare(projectKey(right))
      if (projectDiff !== 0) return projectDiff
      const recommendedDiff = Number(recommendedSet.has(right.path)) - Number(recommendedSet.has(left.path))
      if (recommendedDiff !== 0) return recommendedDiff
      return (right.score || 0) - (left.score || 0)
    })
  }, [category, listMode, normalizedQuery, recommendedDisplaySet, recommendedSet, safeDocs])
  const pageCount = Math.max(1, Math.ceil(filteredDocs.length / PAGE_SIZE))
  const visibleDocs = listMode === 'recommended'
    ? filteredDocs
    : filteredDocs.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE)
  const groupedDocs = useMemo(() => groupDocuments(visibleDocs, tx), [visibleDocs, locale])
  const visibleRoots = trackedRoots.filter((root) => !root.disabled)
  const activeSelectedDoc = selectedDocs.find((doc) => doc.path === activePath) || selectedDocs[0] || null
  const canContinue = selectedDocs.length >= MIN_SELECTION && selectedDocs.length <= MAX_SELECTION
  const quickPreviewOpen = !!quickPreviewPath

  useEffect(() => {
    if (step !== 3 || !activeSelectedDoc) return
    if (activePath !== activeSelectedDoc.path) onOpenPath(activeSelectedDoc.path)
  }, [step, activeSelectedDoc?.path, activePath])

  useEffect(() => {
    if (page > pageCount) setPage(pageCount)
  }, [page, pageCount])

  const runScopeAction = async (action: 'pick' | 'codex' | 'scan', callback: () => void | Promise<void>) => {
    setScopeAction(action)
    try {
      await callback()
    } finally {
      setScopeAction('')
    }
  }

  const openQuickPreview = (path: string) => {
    setQuickPreviewPath(path)
    onOpenPath(path)
  }

  const goToPreview = () => {
    if (!canContinue) return
    if (selectedDocs[0]) onOpenPath(selectedDocs[0].path)
    setStep(3)
  }

  return (
    <div className="project-docs-workspace">
      <header className="project-docs-header">
        <div>
          <h1>{tx('项目资料', 'Project Sources')}</h1>
          <p>{tx('从已授权目录中选择 3-5 篇资料，下一步再统一预览和保存。', 'Choose 3-5 files from authorized folders, then preview and save them together.')}</p>
        </div>
        <nav className="project-docs-steps" aria-label={tx('项目资料步骤', 'Project source steps')}>
          <button type="button" className={step === 1 ? 'is-active' : step > 1 ? 'is-complete' : ''} onClick={() => setStep(1)}>
            {step > 1 ? <Check weight="bold" /> : <span>1</span>}
            {tx('选择范围', 'Choose folders')}
          </button>
          <button type="button" className={step === 2 ? 'is-active' : step > 2 ? 'is-complete' : ''} disabled={!index} onClick={() => setStep(2)}>
            {step > 2 ? <Check weight="bold" /> : <span>2</span>}
            {tx('选择资料', 'Choose files')}
          </button>
          <button type="button" className={step === 3 ? 'is-active' : ''} disabled={!canContinue} onClick={goToPreview}>
            <span>3</span>
            {tx('预览并使用', 'Preview and use')}
          </button>
        </nav>
      </header>

      {notice ? <div className="project-docs-alert is-success" role="status"><CheckCircle weight="fill" /> <span>{notice}</span></div> : null}
      {importNotice ? <div className="project-docs-alert is-success" role="status"><CheckCircle weight="fill" /> <span>{importNotice}</span></div> : null}
      {error ? <div className="project-docs-alert is-warning" role="alert"><WarningCircle weight="fill" /> <span>{error}</span></div> : null}

      {step === 1 ? (
        <section className="project-docs-scope" aria-labelledby="project-docs-scope-title">
          <div className="project-docs-section-head">
            <div>
              <span className="project-docs-kicker">{tx('步骤 1', 'Step 1')}</span>
              <h2 id="project-docs-scope-title">{tx('授权项目目录', 'Authorize project folders')}</h2>
              <p>{tx('Vola 只读取你明确添加的目录，不会修改原文件。', 'Vola only reads folders you explicitly add and never modifies source files.')}</p>
            </div>
            <div className="project-docs-scope-actions">
              <button className="btn" type="button" disabled={scanning || !!scopeAction} onClick={() => void runScopeAction('codex', onImportCodex)}>
                <FolderOpen /> {scopeAction === 'codex' ? tx('发现中...', 'Discovering...') : tx('从 Codex 发现', 'Discover from Codex')}
              </button>
              <button className="btn btn-primary" type="button" disabled={scanning || !!scopeAction} onClick={() => void runScopeAction('pick', onPickRoot)}>
                <Plus weight="bold" /> {scopeAction === 'pick' ? tx('选择中...', 'Choosing...') : tx('添加项目目录', 'Add project folder')}
              </button>
            </div>
          </div>

          {visibleRoots.length ? (
            <div className="project-docs-root-list">
              {visibleRoots.map((root) => (
                <div className={root.exists ? 'project-docs-root' : 'project-docs-root is-missing'} key={root.path}>
                  <FolderOpen weight="duotone" />
                  <div>
                    <strong>{root.label || fileName(root.path)}</strong>
                    <span title={root.path}>{root.path}</span>
                  </div>
                  <div className="project-docs-root-meta">
                    <span>{root.exists ? tx('目录可用', 'Available') : tx('目录已失效', 'Unavailable')}</span>
                    {root.last_markdown !== undefined ? <small>{tx(`${root.last_markdown} 个 Markdown`, `${root.last_markdown} Markdown`)}</small> : null}
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <div className="project-docs-empty">
              <FolderOpen weight="duotone" />
              <strong>{tx('还没有授权目录', 'No authorized folders yet')}</strong>
              <p>{tx('添加一个项目目录，或从 Codex 最近使用过的项目中发现。', 'Add a project folder or discover one from recent Codex workspaces.')}</p>
            </div>
          )}

          {(scanning || progress || taskStatus) ? (
            <div className={`project-docs-progress is-${progress?.tone || 'running'}`} role="status">
              <div><strong>{progress?.title || tx('准备扫描', 'Ready to scan')}</strong><span>{Math.max(0, Math.min(100, Math.round(progress?.percent || 0)))}%</span></div>
              <div className="project-docs-progress-track"><span style={{ width: `${Math.max(0, Math.min(100, Math.round(progress?.percent || 0)))}%` }} /></div>
              <p>{progress?.detail || tx('正在读取授权目录。', 'Reading authorized folders.')}</p>
              {scanning ? <button className="btn btn-sm" type="button" disabled={!taskStatus || taskCanceling} onClick={onCancelScan}>{taskCanceling ? tx('停止中...', 'Stopping...') : tx('停止扫描', 'Stop scan')}</button> : null}
            </div>
          ) : null}

          <div className="project-docs-scope-footer">
            <span>{tx(`${visibleRoots.length} 个授权目录`, `${visibleRoots.length} authorized folders`)}</span>
            <div>
              {index ? <button className="btn" type="button" onClick={() => setStep(2)}>{tx('返回资料列表', 'Back to files')}</button> : null}
              <button className="btn btn-primary" type="button" disabled={!visibleRoots.length || scanning || !!scopeAction} onClick={() => void runScopeAction('scan', onScan)}>
                <ArrowsClockwise /> {scopeAction === 'scan' || scanning ? tx('整理中...', 'Indexing...') : tx('整理 Markdown', 'Index Markdown')}
              </button>
            </div>
          </div>
        </section>
      ) : null}

      {step === 2 ? (
        <section className="project-docs-selection" aria-label={tx('选择资料', 'Choose files')}>
          <div className="project-docs-scope-summary">
            <FolderOpen />
            <strong>{visibleRoots.map((root) => root.label || fileName(root.path)).slice(0, 3).join('、') || tx('已授权目录', 'Authorized folders')}</strong>
            <span>{tx(`共 ${safeDocs.length} 个 Markdown`, `${safeDocs.length} Markdown files`)}</span>
            {index?.stats.sensitive_files ? <em><WarningCircle /> {tx(`${index.stats.sensitive_files} 个敏感候选已隐藏`, `${index.stats.sensitive_files} sensitive candidates hidden`)}</em> : null}
            <button type="button" onClick={() => setStep(1)}>{tx('重新选择目录', 'Change folders')}</button>
          </div>

          <div className="project-docs-selection-toolbar">
            <label className="project-docs-search">
              <MagnifyingGlass />
              <input value={query} aria-label={tx('搜索文件或路径', 'Search files or paths')} onChange={(event) => setQuery(event.target.value)} placeholder={tx('搜索文件或路径...', 'Search files or paths...')} />
              {query ? <button type="button" title={tx('清空搜索', 'Clear search')} onClick={() => setQuery('')}><X /></button> : null}
            </label>
            <div className="project-docs-mode-switch" role="group" aria-label={tx('资料范围', 'File scope')}>
              <button type="button" className={listMode === 'recommended' ? 'is-active' : ''} onClick={() => setListMode('recommended')}>
                {tx(`推荐 ${recommendedPaths.length}`, `Recommended ${recommendedPaths.length}`)}
              </button>
              <button type="button" className={listMode === 'all' ? 'is-active' : ''} onClick={() => setListMode('all')}>
                {tx(`全部 ${safeDocs.length}`, `All ${safeDocs.length}`)}
              </button>
            </div>
            <details className="project-docs-filter-menu">
              <summary title={tx('筛选资料', 'Filter files')} aria-label={tx('筛选资料', 'Filter files')}><Funnel /></summary>
              <div>
                <label htmlFor="project-docs-category">{tx('资料类型', 'File type')}</label>
                <select id="project-docs-category" value={category} onChange={(event) => setCategory(event.target.value as ProjectDocsCategory)}>
                  {(['all', 'entry', 'project', 'handoff', 'docs', 'other'] as ProjectDocsCategory[]).map((item) => <option value={item} key={item}>{categoryLabel(item, tx)}</option>)}
                </select>
              </div>
            </details>
          </div>

          {listMode === 'recommended' ? (
            <div className="project-docs-recommendation-note">
              <ShieldCheck />
              <span>{tx(`已根据入口文档、项目约束和内容相关度推荐 ${recommendedPaths.length} 篇，可随时调整。`, `${recommendedPaths.length} files are recommended from project entry points, rules, and relevance. You can adjust the selection.`)}</span>
            </div>
          ) : null}

          {groupedDocs.length ? (
            <div className="project-docs-groups">
              {groupedDocs.map(([group, docs]) => {
                const groupSelected = docs.filter((doc) => selectedSet.has(doc.path)).length
                return (
                  <section className="project-docs-group" key={group}>
                    <header><span><FolderOpen weight="duotone" /><strong>{group}</strong></span><small>{tx(`${groupSelected} / ${docs.length} 已选`, `${groupSelected} / ${docs.length} selected`)}</small></header>
                    <div>
                      {docs.map((doc) => {
                        const selected = selectedSet.has(doc.path)
                        const selectionFull = selectedDocs.length >= MAX_SELECTION && !selected
                        return (
                          <div className={selected ? 'project-docs-row is-selected' : 'project-docs-row'} key={doc.path}>
                            <input type="checkbox" checked={selected} disabled={selectionFull} aria-label={tx(`选择 ${doc.title || fileName(doc.path)}`, `Select ${doc.title || fileName(doc.path)}`)} onChange={() => onTogglePath(doc.path)} />
                            <FileText className="project-docs-row-icon" weight={selected ? 'fill' : 'regular'} />
                            <button className="project-docs-row-main" type="button" onClick={() => openQuickPreview(doc.path)}>
                              <strong>{doc.title || fileName(doc.path)}</strong>
                              <span>{relativeDirectory(doc)}</span>
                            </button>
                            <span className="project-docs-row-reason">{recommendedSet.has(doc.path) ? recommendationReason(doc, tx) : categoryLabel(categoryForDocument(doc), tx)}</span>
                            <span className="project-docs-readable"><i /> {tx('原文可读', 'Source readable')}</span>
                            <button className="project-docs-icon-button" type="button" title={tx('预览资料', 'Preview file')} aria-label={tx('预览资料', 'Preview file')} onClick={() => openQuickPreview(doc.path)}><Eye /></button>
                          </div>
                        )
                      })}
                    </div>
                  </section>
                )
              })}
            </div>
          ) : (
            <div className="project-docs-empty is-compact">
              <MagnifyingGlass />
              <strong>{tx('没有符合条件的资料', 'No matching files')}</strong>
              <p>{tx('修改搜索词或筛选条件后再试。', 'Try a different search or filter.')}</p>
            </div>
          )}

          <div className="project-docs-list-footer">
            <span>{listMode === 'recommended' ? tx(`推荐 ${recommendedPaths.length} / ${safeDocs.length}，同时显示同项目候选`, `${recommendedPaths.length} of ${safeDocs.length} recommended, with related project options`) : tx(`显示第 ${page} / ${pageCount} 页，共 ${filteredDocs.length} 篇`, `Page ${page} of ${pageCount}, ${filteredDocs.length} files`)}</span>
            {listMode === 'recommended' ? <button type="button" onClick={() => setListMode('all')}>{tx('查看全部资料', 'View all files')}</button> : (
              <div className="project-docs-pagination">
                <button type="button" title={tx('上一页', 'Previous page')} disabled={page <= 1} onClick={() => setPage((current) => Math.max(1, current - 1))}><ArrowLeft /></button>
                <button type="button" title={tx('下一页', 'Next page')} disabled={page >= pageCount} onClick={() => setPage((current) => Math.min(pageCount, current + 1))}><ArrowRight /></button>
              </div>
            )}
          </div>

          <footer className="project-docs-sticky-footer">
            <div><i /><span>{tx(`已选 ${selectedDocs.length} 篇，来自 ${new Set(selectedDocs.map((doc) => projectLabel(doc, tx))).size} 个项目`, `${selectedDocs.length} selected from ${new Set(selectedDocs.map((doc) => projectLabel(doc, tx))).size} projects`)}</span>{selectedDocs.length < MIN_SELECTION ? <small>{tx(`还需选择 ${MIN_SELECTION - selectedDocs.length} 篇`, `Choose ${MIN_SELECTION - selectedDocs.length} more`)}</small> : null}</div>
            <div>
              <button className="btn" type="button" disabled={!selectedDocs.length} onClick={onClearSelection}>{tx('清空', 'Clear')}</button>
              <button className="btn btn-primary" type="button" disabled={!canContinue} onClick={goToPreview}>
                {tx(`下一步：预览 ${selectedDocs.length} 篇`, `Next: preview ${selectedDocs.length}`)} <ArrowRight />
              </button>
            </div>
          </footer>
        </section>
      ) : null}

      {step === 3 ? (
        <section className="project-docs-review" aria-labelledby="project-docs-review-title">
          <div className="project-docs-section-head">
            <div>
              <span className="project-docs-kicker">{tx('步骤 3', 'Step 3')}</span>
              <h2 id="project-docs-review-title">{tx(`预览 ${selectedDocs.length} 篇资料`, `Preview ${selectedDocs.length} files`)}</h2>
              <p>{tx('确认来源和同步范围后保存，原始文件仍保持不变。', 'Confirm sources and sync scope before saving. Source files remain unchanged.')}</p>
            </div>
            <button className="btn" type="button" onClick={() => setStep(2)}><ArrowLeft /> {tx('返回调整', 'Back to selection')}</button>
          </div>

          <div className="project-docs-review-layout">
            <aside className="project-docs-review-list" aria-label={tx('已选资料', 'Selected files')}>
              <strong>{tx('已选资料', 'Selected files')}</strong>
              <span>{tx(`${selectedDocs.length} / ${MAX_SELECTION} 篇`, `${selectedDocs.length} / ${MAX_SELECTION}`)}</span>
              <div>
                {selectedDocs.map((doc, index) => (
                  <button type="button" className={activeSelectedDoc?.path === doc.path ? 'is-active' : ''} onClick={() => onOpenPath(doc.path)} key={doc.path}>
                    <span>{index + 1}</span>
                    <div><strong>{doc.title || fileName(doc.path)}</strong><small>{projectLabel(doc, tx)} · {relativeDirectory(doc)}</small></div>
                  </button>
                ))}
              </div>
            </aside>

            <div className="project-docs-preview-panel">
              {activeSelectedDoc ? (
                <>
                  <header>
                    <div>
                      <h3>{activeSelectedDoc.title || fileName(activeSelectedDoc.path)}</h3>
                      <p title={activeSelectedDoc.path}>{activeSelectedDoc.path}</p>
                    </div>
                    <span className={activeReadStatus?.original_exists ? 'is-readable' : ''}>
                      <i /> {activeReadStatusLoading ? tx('检查来源...', 'Checking source...') : activeReadStatus?.original_exists ? tx('原文可读', 'Source readable') : tx('索引来源', 'Indexed source')}
                    </span>
                  </header>
                  <div className="project-docs-preview-content" data-color-mode="light">
                    {previewLoading ? <div className="project-docs-preview-state">{tx('正在读取预览...', 'Loading preview...')}</div> : null}
                    {!previewLoading && previewError ? <div className="project-docs-preview-state is-error"><WarningCircle /> {previewError}</div> : null}
                    {!previewLoading && !previewError && preview?.content ? (
                      <Suspense fallback={<div className="project-docs-preview-state">{tx('正在准备预览...', 'Preparing preview...')}</div>}>
                        <MarkdownPreview source={preview.content} />
                      </Suspense>
                    ) : null}
                    {!previewLoading && !previewError && !preview?.content ? <div className="project-docs-preview-state">{tx('暂无可预览内容。', 'No preview is available.')}</div> : null}
                  </div>
                  <footer>
                    <span>{formatDate(preview?.updated_at || activeSelectedDoc.updated_at, locale)}</span>
                    <span>{tx(`${preview?.size_bytes || activeSelectedDoc.size_bytes || 0} 字节`, `${preview?.size_bytes || activeSelectedDoc.size_bytes || 0} bytes`)}</span>
                    {preview?.truncated ? <em>{tx('预览已截断', 'Preview truncated')}</em> : null}
                  </footer>
                </>
              ) : null}
            </div>
          </div>

          <section className="project-docs-save-options">
            <div>
              <h3>{tx('保存与同步', 'Save and sync')}</h3>
              <p>{tx('Vola 会保存便携副本，并记录这批资料的同步范围。', 'Vola saves portable copies and records the sync scope for this set.')}</p>
            </div>
            <div className="project-docs-scope-switch" role="group" aria-label={tx('同步范围', 'Sync scope')}>
              <button type="button" className={syncScope === 'local_only' ? 'is-active' : ''} onClick={() => onSyncScopeChange('local_only')}>{tx('仅本机', 'This device')}</button>
              <button type="button" className={syncScope === 'personal_devices' ? 'is-active' : ''} onClick={() => onSyncScopeChange('personal_devices')}>{tx('我的设备', 'My devices')}</button>
              <button type="button" className={syncScope === 'team' ? 'is-active' : ''} disabled={!teams.length} onClick={() => onSyncScopeChange('team')}>{tx('团队', 'Team')}</button>
            </div>
            {syncScope === 'team' ? (
              <label className="project-docs-team-select">
                <span>{tx('保存到团队', 'Save to team')}</span>
                <select value={selectedTeamID} onChange={(event) => onTeamChange(event.target.value)}>
                  {teams.map((team) => <option value={team.id} key={team.id}>{team.name}</option>)}
                </select>
              </label>
            ) : null}
            <label className="project-docs-share-toggle">
              <input type="checkbox" checked={createPublicShare} onChange={(event) => onCreatePublicShareChange(event.target.checked)} />
              <span><strong>{tx('生成公开只读链接', 'Create a public read-only link')}</strong><small>{tx('默认关闭，需要时再开启。', 'Off by default. Enable only when needed.')}</small></span>
            </label>
          </section>

          {uploadResult ? (
            <div className="project-docs-save-result" role="status">
              <CheckCircle weight="fill" />
              <div><strong>{tx(`已保存 ${uploadResult.files.length} 篇资料`, `${uploadResult.files.length} files saved`)}</strong><span>{uploadResult.destination_root}</span></div>
              <Link to={uploadResult.team_root ? '/team' : '/projects'}>{tx('查看已保存资料', 'View saved files')}</Link>
            </div>
          ) : null}

          <footer className="project-docs-sticky-footer is-review">
            <button className="btn" type="button" onClick={() => setStep(2)}><ArrowLeft /> {tx('返回调整', 'Back')}</button>
            <div>
              <button className="btn" type="button" disabled={!agentPrompt} onClick={onCopySelectedPaths}><Copy /> {copied === 'local-context-paths' ? tx('路径已复制', 'Paths copied') : tx('复制路径', 'Copy paths')}</button>
              {uploadResult ? (
                <button className="btn btn-primary" type="button" disabled={!agentPrompt} onClick={onCopyAgentPrompt}><Copy /> {copied === 'local-context-prompt' ? tx('已复制给 Agent', 'Copied for Agent') : tx('复制给 Agent', 'Copy for Agent')}</button>
              ) : (
                <>
                  <button className="btn" type="button" disabled={!agentPrompt} onClick={onCopyAgentPrompt}><Copy /> {copied === 'local-context-prompt' ? tx('已复制给 Agent', 'Copied for Agent') : tx('复制给 Agent', 'Copy for Agent')}</button>
                  <button className="btn btn-primary" type="button" disabled={uploading || !canContinue || (syncScope === 'team' && !selectedTeamID)} onClick={onSave}>
                    {uploading ? tx('保存中...', 'Saving...') : tx('保存到 Vola', 'Save to Vola')} <ArrowRight />
                  </button>
                </>
              )}
            </div>
          </footer>
        </section>
      ) : null}

      {quickPreviewOpen ? (
        <div className="project-docs-quick-preview-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) setQuickPreviewPath('') }}>
          <section className="project-docs-quick-preview" role="dialog" aria-modal="true" aria-label={tx('资料预览', 'File preview')}>
            <header>
              <div><strong>{preview?.title || fileName(quickPreviewPath)}</strong><span title={quickPreviewPath}>{quickPreviewPath}</span></div>
              <button className="project-docs-icon-button" type="button" title={tx('关闭预览', 'Close preview')} aria-label={tx('关闭预览', 'Close preview')} onClick={() => setQuickPreviewPath('')}><X /></button>
            </header>
            <div className="project-docs-quick-preview-body" data-color-mode="light">
              {previewLoading ? <div className="project-docs-preview-state">{tx('正在读取预览...', 'Loading preview...')}</div> : null}
              {!previewLoading && previewError ? <div className="project-docs-preview-state is-error"><WarningCircle /> {previewError}</div> : null}
              {!previewLoading && !previewError && preview?.content ? (
                <Suspense fallback={<div className="project-docs-preview-state">{tx('正在准备预览...', 'Preparing preview...')}</div>}>
                  <MarkdownPreview source={preview.content} />
                </Suspense>
              ) : null}
              {!previewLoading && !previewError && !preview?.content ? <div className="project-docs-preview-state">{tx('暂无可预览内容。', 'No preview is available.')}</div> : null}
            </div>
          </section>
        </div>
      ) : null}
    </div>
  )
}

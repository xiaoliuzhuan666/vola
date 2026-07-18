import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom'
import {
  api,
  isTauri,
  pickLocalDirectory,
  type FileNode,
  type LocalCodexProjectDocsImportResponse,
  type LocalLibraryImportResponse,
  type LocalLibraryMarkdownCandidate,
  type LocalLibraryProjectCandidate,
  type LocalLibraryScanResponse,
  type LocalLibraryTrackedRoot,
  type LocalLibraryTrackedRootInput,
  type LocalPlatformImportSummary,
} from '../api'
import GitHubTreeList from '../components/GitHubTreeList'
import MaterialsSectionToolbar from '../components/MaterialsSectionToolbar'
import MaterialsTile from '../components/MaterialsTile'
import FileMaterialsTile from '../components/FileMaterialsTile'
import ResourceActionMenu from '../components/ResourceActionMenu'
import ResourceConfirmDialog from '../components/ResourceConfirmDialog'
import SourceFilterBar from '../components/SourceFilterBar'
import useResourceCardMenu from '../hooks/useResourceCardMenu'
import useTreeDeleteDialog from '../hooks/useTreeDeleteDialog'
import { useI18n } from '../i18n'
import {
  buildFileTileModel,
  buildSourceFilterOptions,
  bundleBrowsePath,
  bundleCapabilityLabel,
  bundleRelativeDirFromPath,
  dataFileEditorRoute,
  dataProjectBundleRoute,
  fileNodeSource,
  getMaterialsSortOptions,
  isTextLikeFile,
  matchesSourceFilter,
  normalizeBundleRelativeDir,
  projectSource,
  sortMaterialsItems,
  sourceLabel,
  type MaterialsSortDir,
  type MaterialsSortKey,
} from './data/DataShared'

interface Project {
  name: string
  status: string
  description?: string
  primary_path?: string
  log_path?: string
  capabilities?: string[]
  last_activity?: string
  updated_at?: string
  context_md?: string
  metadata?: Record<string, any>
}

interface TrackedRootSuggestion {
  path: string
  label: string
  projectName: string
}

const PROJECT_SOURCE_FILE_EXTENSIONS = [
  '.json',
  '.jsonl',
  '.md',
  '.markdown',
  '.txt',
  '.yaml',
  '.yml',
  '.toml',
  '.rules',
  '.js',
  '.jsx',
  '.ts',
  '.tsx',
  '.go',
  '.py',
  '.sh',
  '.zsh',
]

const LOCAL_LIBRARY_MAX_MARKDOWN = 900
const LOCAL_LIBRARY_MAX_PROJECTS = 160

function normalizeSuggestedRootPath(rawPath: string): string {
  const path = `${rawPath || ''}`.trim()
  if (!path) return ''
  const trimmed = path.replace(/[\\/]+$/, '')
  const normalized = trimmed || path
  const lastSegment = normalized.split(/[\\/]/).filter(Boolean).pop() || ''
  const lowerSegment = lastSegment.toLowerCase()
  const looksLikeFile = PROJECT_SOURCE_FILE_EXTENSIONS.some((extension) => lowerSegment.endsWith(extension))
  if (!looksLikeFile) return normalized
  const parts = normalized.split(/[\\/]/)
  parts.pop()
  return parts.join(normalized.includes('\\') ? '\\' : '/') || normalized
}

function isAbsoluteLocalPath(path: string): boolean {
  return path.startsWith('/') || /^[A-Za-z]:[\\/]/.test(path)
}

export default function ProjectsPage() {
  const { locale, tx } = useI18n()
  const navigate = useNavigate()
  const location = useLocation()
  const params = useParams()
  const projectName = (params.projectName || '').trim()
  const query = useMemo(() => new URLSearchParams(location.search), [location.search])
  const currentRelativeDir = normalizeBundleRelativeDir(query.get('dir'))
  const currentBundlePath = projectName ? `/projects/${projectName}` : ''
  const currentBrowsePath = currentBundlePath ? bundleBrowsePath(currentBundlePath, currentRelativeDir) : ''
  const isBundleView = Boolean(currentBundlePath)

  const [projects, setProjects] = useState<Project[]>([])
  const [bundleNode, setBundleNode] = useState<FileNode | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [selectedProjectName, setSelectedProjectName] = useState<string | null>(null)
  const [selectedEntryPath, setSelectedEntryPath] = useState<string | null>(null)
  const [showNewForm, setShowNewForm] = useState(false)
  const [newName, setNewName] = useState('')
  const [creating, setCreating] = useState(false)
  const [sortKey, setSortKey] = useState<MaterialsSortKey>('updated_at')
  const [sortDir, setSortDir] = useState<MaterialsSortDir>('desc')
  const [sourceFilter, setSourceFilter] = useState('all')
  const [archiveTarget, setArchiveTarget] = useState<Project | null>(null)
  const [archiveSubmitting, setArchiveSubmitting] = useState(false)
  const [localModeAvailable, setLocalModeAvailable] = useState(false)
  const [trackedRoots, setTrackedRoots] = useState<LocalLibraryTrackedRoot[]>([])
  const [trackedRootsLoading, setTrackedRootsLoading] = useState(false)
  const [trackedRootsSaving, setTrackedRootsSaving] = useState(false)
  const [trackedRootPath, setTrackedRootPath] = useState('')
  const [localLibraryScan, setLocalLibraryScan] = useState<LocalLibraryScanResponse | null>(null)
  const [localLibraryImport, setLocalLibraryImport] = useState<LocalLibraryImportResponse | null>(null)
  const [localLibraryScanning, setLocalLibraryScanning] = useState(false)
  const [localLibraryImporting, setLocalLibraryImporting] = useState(false)
  const [localLibraryNotice, setLocalLibraryNotice] = useState('')
  const [codexImport, setCodexImport] = useState<LocalPlatformImportSummary | null>(null)
  const [codexProjectDocsImport, setCodexProjectDocsImport] = useState<LocalCodexProjectDocsImportResponse | null>(null)
  const [codexImporting, setCodexImporting] = useState(false)
  const { activeMenuId, closeMenu, isMenuOpen, toggleMenu } = useResourceCardMenu()

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      if (isBundleView) {
        const node = await api.getTree(currentBrowsePath)
        setBundleNode(node)
        setProjects([])
        closeMenu()
        setSelectedEntryPath(null)
        return
      }

      const data = await api.getProjects()
      setProjects(data || [])
      setBundleNode(null)
      closeMenu()
      setSelectedProjectName(null)
    } catch (err: any) {
      setError(err.message || tx('加载项目失败', 'Failed to load projects'))
    } finally {
      setLoading(false)
    }
  }, [closeMenu, currentBrowsePath, isBundleView, tx])

  const {
    closeDialog: closeDeleteDialog,
    confirmDelete,
    dialog: deleteDialog,
    requestDelete,
    submitting: deleteSubmitting,
  } = useTreeDeleteDialog({ tx, onDeleted: load })

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    let active = true
    api.getPublicConfig()
      .then((config) => {
        if (active) setLocalModeAvailable(!!config.local_mode)
      })
      .catch(() => {
        if (active) setLocalModeAvailable(false)
      })
    return () => {
      active = false
    }
  }, [])

  const trackedRootInputs = useCallback((roots: LocalLibraryTrackedRoot[]): LocalLibraryTrackedRootInput[] => (
    roots.map((root) => ({
      path: root.path,
      label: root.label || '',
      disabled: !!root.disabled,
      exclude_patterns: root.exclude_patterns || [],
    }))
  ), [])

  const loadTrackedRoots = useCallback(async () => {
    if (!localModeAvailable) return
    setTrackedRootsLoading(true)
    try {
      const response = await api.getLocalLibraryRoots()
      setTrackedRoots(response.roots || [])
    } catch (err: any) {
      setError(err.message || tx('加载已登记目录失败', 'Failed to load tracked roots'))
    } finally {
      setTrackedRootsLoading(false)
    }
  }, [localModeAvailable, tx])

  useEffect(() => {
    if (!localModeAvailable) return
    void loadTrackedRoots()
  }, [localModeAvailable, loadTrackedRoots])

  const saveTrackedRoots = useCallback(async (roots: LocalLibraryTrackedRoot[], successMessage: string) => {
    setTrackedRootsSaving(true)
    setError('')
    try {
      const response = await api.updateLocalLibraryRoots({ roots: trackedRootInputs(roots) })
      setTrackedRoots(response.roots || [])
      setLocalLibraryNotice(successMessage)
    } catch (err: any) {
      setError(err.message || tx('保存目录失败', 'Failed to save tracked roots'))
    } finally {
      setTrackedRootsSaving(false)
    }
  }, [trackedRootInputs, tx])

  const currentBundleContext = bundleNode?.bundle_context
  const bundleEntries = bundleNode?.children || []
  const selectedProject = selectedProjectName
    ? projects.find((project) => project.name === selectedProjectName) || null
    : null
  const selectedDeletePath = isBundleView ? selectedEntryPath : null
  const canDeleteSelection = Boolean(isBundleView && selectedDeletePath)

  const projectCapabilities = (project: Project) => {
    const raw = Array.isArray(project.capabilities)
      ? project.capabilities.map((value) => `${value || ''}`.trim().toLowerCase()).filter(Boolean)
      : []
    return Array.from(new Set(raw.length > 0 ? raw : ['context', 'logs']))
  }

  const projectDescription = (project: Project) =>
    project.description || tx('这个项目 bundle 还没有补充描述。', 'This project bundle does not have a description yet.')

  const handleCreate = async (event: FormEvent) => {
    event.preventDefault()
    if (!newName.trim()) return

    setCreating(true)
    setError('')
    try {
      await api.createProject(newName.trim())
      setNewName('')
      setShowNewForm(false)
      await load()
    } catch (err: any) {
      setError(err.message || tx('新建项目失败', 'Failed to create project'))
    } finally {
      setCreating(false)
    }
  }

  const requestArchive = (project: Project) => {
    closeMenu()
    setArchiveTarget(project)
  }

  const closeArchiveDialog = () => {
    if (archiveSubmitting) return
    setArchiveTarget(null)
  }

  const handleArchive = async (project: Project) => {
    setArchiveSubmitting(true)
    try {
      await api.archiveProject(project.name)
      setArchiveTarget(null)
      await load()
    } catch (err: any) {
      setError(err.message || tx('归档项目失败', 'Failed to archive project'))
    } finally {
      setArchiveSubmitting(false)
    }
  }

  const handleLocalLibraryScan = async () => {
    setLocalLibraryScanning(true)
    setLocalLibraryNotice('')
    setLocalLibraryImport(null)
    setError('')
    try {
      const request = { max_markdown: LOCAL_LIBRARY_MAX_MARKDOWN, max_projects: LOCAL_LIBRARY_MAX_PROJECTS }
      const scan = await api.scanLocalLibrary(request)
      setLocalLibraryScan(scan)
      if (trackedRoots.length) {
        await loadTrackedRoots()
      }
    } catch (err: any) {
      setError(err.message || tx('扫描本地资料失败', 'Failed to scan local material'))
    } finally {
      setLocalLibraryScanning(false)
    }
  }

  const handleCodexImport = async () => {
    setCodexImporting(true)
    setLocalLibraryNotice('')
    setError('')
    try {
      const response = await api.importCodexProjectDocs({ max_markdown: LOCAL_LIBRARY_MAX_MARKDOWN, max_projects: LOCAL_LIBRARY_MAX_PROJECTS })
      setCodexProjectDocsImport(response.data)
      setCodexImport(response.data.codex_import)
      setLocalLibraryScan(response.data.local_library_scan || null)
      setTrackedRoots(response.data.tracked_roots || [])
      const agent = response.data.codex_import.agent
      const addedRoots = response.data.added_roots?.length || 0
      const indexedDocs = response.data.knowledge_index?.documents.length || response.data.local_library_scan?.stats.markdown_shown || 0
      setLocalLibraryNotice(tx(
        `Codex 项目文档已整理：导入 ${agent?.projects || 0} 个项目，自动登记 ${addedRoots} 个目录，建立 ${indexedDocs} 个 Markdown 索引。`,
        `Codex project docs organized: imported ${agent?.projects || 0} projects, auto-tracked ${addedRoots} roots, and indexed ${indexedDocs} Markdown files.`,
      ))
      await load()
    } catch (err: any) {
      setError(err.message || tx('Codex 导入失败', 'Codex import failed'))
    } finally {
      setCodexImporting(false)
    }
  }

  const handleLocalLibraryImport = async () => {
    setLocalLibraryImporting(true)
    setLocalLibraryNotice('')
    setError('')
    try {
      const request = { max_markdown: LOCAL_LIBRARY_MAX_MARKDOWN, max_projects: LOCAL_LIBRARY_MAX_PROJECTS }
      const result = await api.importLocalLibrary(request)
      setLocalLibraryImport(result)
      setLocalLibraryNotice(tx(
        `已导入 ${result.stats.projects_shown} 个项目候选和 ${result.stats.markdown_shown} 个 Markdown 索引。`,
        `Imported ${result.stats.projects_shown} project candidates and ${result.stats.markdown_shown} Markdown index rows.`,
      ))
      if (trackedRoots.length) {
        await loadTrackedRoots()
      }
      await load()
    } catch (err: any) {
      setError(err.message || tx('导入本地资料索引失败', 'Failed to import local material index'))
    } finally {
      setLocalLibraryImporting(false)
    }
  }

  const openProjectBundle = useCallback((name: string, relativeDir = '') => {
    closeMenu()
    navigate(dataProjectBundleRoute(name, relativeDir))
  }, [closeMenu, navigate])

  const openFileEditor = useCallback((path: string) => {
    closeMenu()
    navigate(dataFileEditorRoute(path))
  }, [closeMenu, navigate])

  const openBundleFolder = useCallback((path: string) => {
    if (!projectName) return
    openProjectBundle(projectName, bundleRelativeDirFromPath(currentBundlePath, path))
  }, [currentBundlePath, openProjectBundle, projectName])

  const handleDownloadZip = useCallback(async (path: string) => {
    closeMenu()
    try {
      await api.downloadTreeZip(path)
    } catch (err: any) {
      setError(err.message || tx('下载 ZIP 失败', 'Failed to download ZIP'))
    }
  }, [closeMenu, tx])

  const formatTime = (ts?: string) => {
    if (!ts) return '-'
    try {
      return new Date(ts).toLocaleString(locale === 'zh-CN' ? 'zh-CN' : 'en-US')
    } catch {
      return ts
    }
  }

  const isTrackedRoot = useCallback((path: string) => trackedRoots.some((root) => root.path === path), [trackedRoots])
  const trackedRootPathSet = useMemo(() => new Set(trackedRoots.map((root) => root.path)), [trackedRoots])
  const activeTrackedRoots = useMemo(() => trackedRoots.filter((root) => !root.disabled), [trackedRoots])
  const visibleTrackedRoots = useMemo(() => trackedRoots.slice(0, LOCAL_LIBRARY_MAX_PROJECTS), [trackedRoots])

  const trackedRootDisplayName = useCallback((root: Pick<LocalLibraryTrackedRoot, 'label' | 'path'>) => {
    if (root.label?.trim()) return root.label.trim()
    const segments = root.path.split('/').filter(Boolean)
    return segments[segments.length - 1] || root.path
  }, [])

  const addTrackedRoots = useCallback(async (
    rootsToAdd: Array<Pick<LocalLibraryTrackedRoot, 'path' | 'label'>>,
    successMessage: string,
  ) => {
    const nextRoots = [...trackedRoots]
    const seen = new Set(nextRoots.map((root) => root.path))
    let added = 0
    for (const root of rootsToAdd) {
      const path = root.path.trim()
      if (!path || seen.has(path)) continue
      nextRoots.push({ path, label: root.label || '', disabled: false, exclude_patterns: [], exists: false })
      seen.add(path)
      added += 1
    }
    if (added === 0) {
      setLocalLibraryNotice(tx('这些目录已经登记过了。', 'These roots are already tracked.'))
      return
    }
    await saveTrackedRoots(nextRoots, successMessage)
  }, [saveTrackedRoots, trackedRoots, tx])

  const addTrackedRoot = useCallback(async (rawPath: string, label = '') => {
    const path = rawPath.trim()
    if (!path) return
    if (trackedRoots.find((root) => root.path === path)) {
      setLocalLibraryNotice(tx('这个目录已经登记过了。', 'This root is already tracked.'))
      return
    }
    await addTrackedRoots(
      [{ path, label }],
      tx('已登记新的项目目录。后续索引会优先扫描这些目录。', 'Tracked a new project root. Future indexing will prioritize these roots.'),
    )
    setTrackedRootPath('')
  }, [addTrackedRoots, trackedRoots, tx])

  const handleAddTrackedRoot = async () => {
    await addTrackedRoot(trackedRootPath)
  }

  const handlePickTrackedRoot = async () => {
    try {
      const selected = await pickLocalDirectory()
      if (!selected) return
      await addTrackedRoot(selected)
    } catch (err: any) {
      setError(err?.message || tx('打开目录选择器失败', 'Failed to open directory picker'))
    }
  }

  const handleRemoveTrackedRoot = async (path: string) => {
    const nextRoots = trackedRoots.filter((root) => root.path !== path)
    await saveTrackedRoots(nextRoots, tx('已移除这个目录。', 'Removed the tracked root.'))
  }

  const handleToggleTrackedRoot = async (path: string, disabled: boolean) => {
    const nextRoots = trackedRoots.map((root) => (
      root.path === path ? { ...root, disabled } : root
    ))
    await saveTrackedRoots(
      nextRoots,
      disabled
        ? tx('已暂停这个目录，后续索引不会读取它。', 'Paused this root; future indexing will not read it.')
        : tx('已启用这个目录，后续索引会重新读取它。', 'Enabled this root; future indexing will read it again.'),
    )
  }

  const handleTrackedRootExcludesChange = (path: string, value: string) => {
    const excludePatterns = value
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean)
    setTrackedRoots((roots) => roots.map((root) => (
      root.path === path ? { ...root, exclude_patterns: excludePatterns } : root
    )))
  }

  const handleSaveTrackedRootOptions = async () => {
    await saveTrackedRoots(trackedRoots, tx('已保存目录扫描设置。', 'Saved root scan settings.'))
  }

  const handleRememberProjectCandidate = async (project: LocalLibraryProjectCandidate) => {
    if (isTrackedRoot(project.path)) return
    await addTrackedRoot(project.path, project.name)
    setLocalLibraryNotice(tx(`已记住 ${project.name}，后续会优先整理这个项目里的 Markdown。`, `Saved ${project.name} as a tracked root for future Markdown indexing.`))
  }

  const trackedRootSuggestions = useMemo<TrackedRootSuggestion[]>(() => {
    const seen = new Set<string>()
    return projects
      .map((project) => {
        const metadata = project.metadata || {}
        const sourcePlatform = `${metadata?.source_platform || ''}`.trim().toLowerCase()
        const sourcePaths = Array.isArray(metadata?.source_paths) ? metadata.source_paths : []
        if (sourcePlatform !== 'codex' || sourcePaths.length === 0) return null
        const rootPath = normalizeSuggestedRootPath(`${sourcePaths[0] || ''}`)
        if (!rootPath || !isAbsoluteLocalPath(rootPath) || trackedRootPathSet.has(rootPath) || seen.has(rootPath)) {
          return null
        }
        seen.add(rootPath)
        return {
          path: rootPath,
          label: project.name,
          projectName: project.name,
        }
      })
      .filter((value): value is TrackedRootSuggestion => Boolean(value))
  }, [projects, trackedRootPathSet])

  const handleAddTrackedRootSuggestion = async (suggestion: TrackedRootSuggestion) => {
    await addTrackedRoot(suggestion.path, suggestion.label)
    setLocalLibraryNotice(tx(`已把 ${suggestion.projectName} 的工作目录加入整理范围。`, `Added ${suggestion.projectName}'s workspace to tracked roots.`))
  }

  const handleAddAllTrackedRootSuggestions = async () => {
    if (trackedRootSuggestions.length === 0) return
    await addTrackedRoots(
      trackedRootSuggestions.map((suggestion) => ({ path: suggestion.path, label: suggestion.label })),
      tx(
        `已加入 ${trackedRootSuggestions.length} 个 Codex 项目目录。后续索引会优先整理这些项目。`,
        `Added ${trackedRootSuggestions.length} Codex project roots. Future indexing will prioritize them.`,
      ),
    )
  }

  const localMarkdownCategoryLabel = (category: string) => {
    switch (category) {
      case 'skill':
        return 'Skill'
      case 'agent-instructions':
        return tx('Agent 说明', 'Agent instructions')
      case 'codex-note':
        return tx('Codex 资料', 'Codex material')
      case 'general-playbook':
        return tx('通用方案', 'General')
      case 'learning-note':
        return tx('学习笔记', 'Learning')
      case 'sensitive-metadata':
        return tx('敏感文件名', 'Sensitive name')
      default:
        return tx('项目笔记', 'Project note')
    }
  }

  const renderLocalProjectPreview = (project: LocalLibraryProjectCandidate) => (
    <div key={project.path} className="project-bundle-path-row">
      <span className="project-bundle-path-label">{project.name}</span>
      <code className="project-bundle-path-value">{project.path}</code>
      <div className="project-bundle-path-actions">
        <button
          className="btn btn-sm"
          type="button"
          disabled={trackedRootsSaving || isTrackedRoot(project.path)}
          onClick={() => { void handleRememberProjectCandidate(project) }}
        >
          {isTrackedRoot(project.path) ? tx('已登记', 'Tracked') : tx('记住目录', 'Track root')}
        </button>
      </div>
    </div>
  )

  const renderLocalMarkdownPreview = (doc: LocalLibraryMarkdownCandidate) => (
    <div key={doc.path} className="project-bundle-path-row">
      <span className="project-bundle-path-label">
        {doc.title} · {localMarkdownCategoryLabel(doc.category)}
      </span>
      <code className="project-bundle-path-value">{doc.path}</code>
    </div>
  )

  const renderTrackedRootPreview = (root: LocalLibraryTrackedRoot) => (
    <div key={root.path} className="project-bundle-path-row">
      <span className="project-bundle-path-label">{trackedRootDisplayName(root)}</span>
      <div className="project-bundle-path-value">
        <div>{root.path}</div>
        <small>
          {root.disabled ? tx('已暂停', 'Paused') : root.exists ? tx('目录可用', 'Available') : tx('目录不存在', 'Missing')}
          {root.last_scanned_at ? ` · ${tx('上次扫描', 'Last scan')} ${formatTime(root.last_scanned_at)}` : ''}
          {root.last_markdown ? ` · ${root.last_markdown} ${tx('篇 Markdown', 'Markdown files')}` : ''}
          {root.exclude_patterns?.length ? ` · ${tx('排除', 'Excludes')} ${root.exclude_patterns.join(', ')}` : ''}
          {root.last_error ? ` · ${root.last_error}` : ''}
        </small>
        <div className="project-bundle-path-actions" style={{ marginTop: 6 }}>
          <input
            className="form-control"
            type="text"
            value={(root.exclude_patterns || []).join(', ')}
            onChange={(event) => handleTrackedRootExcludesChange(root.path, event.target.value)}
            placeholder={tx('private/**, *.secret.md', 'private/**, *.secret.md')}
            disabled={trackedRootsSaving}
          />
          <button className="btn btn-sm" type="button" disabled={trackedRootsSaving} onClick={() => { void handleSaveTrackedRootOptions() }}>
            {tx('保存规则', 'Save rules')}
          </button>
        </div>
      </div>
      <div className="project-bundle-path-actions">
        <button className="btn btn-sm" type="button" disabled={trackedRootsSaving} onClick={() => { void handleToggleTrackedRoot(root.path, !root.disabled) }}>
          {root.disabled ? tx('启用', 'Enable') : tx('暂停', 'Pause')}
        </button>
        <button className="btn btn-sm" type="button" disabled={trackedRootsSaving} onClick={() => { void handleRemoveTrackedRoot(root.path) }}>
          {tx('移除', 'Remove')}
        </button>
      </div>
    </div>
  )

  const renderTrackedRootSuggestion = (suggestion: TrackedRootSuggestion) => (
    <div key={suggestion.path} className="project-bundle-path-row">
      <span className="project-bundle-path-label">{tx('建议', 'Suggested')}</span>
      <div className="project-bundle-path-value">
        <div>{suggestion.projectName}</div>
        <small>{suggestion.path}</small>
      </div>
      <div className="project-bundle-path-actions">
        <button className="btn btn-sm" type="button" disabled={trackedRootsSaving} onClick={() => { void handleAddTrackedRootSuggestion(suggestion) }}>
          {tx('加入目录', 'Add root')}
        </button>
      </div>
    </div>
  )

  const sortOptions = getMaterialsSortOptions(locale)
  const getProjectLastActivity = (project: Project) => project.last_activity || project.updated_at
  const sortedProjects = useMemo(
    () =>
      sortMaterialsItems({
        items: projects,
        sortKey,
        sortDir,
        getName: (project) => project.name,
        getUpdatedAt: (project) => getProjectLastActivity(project),
      }),
    [projects, sortDir, sortKey],
  )
  const filteredProjects = useMemo(
    () => sortedProjects.filter((project) => matchesSourceFilter(projectSource(project), sourceFilter)),
    [sortedProjects, sourceFilter],
  )
  const sourceOptions = useMemo(
    () => buildSourceFilterOptions(projects, projectSource, locale),
    [locale, projects],
  )

  const sortedBundleEntries = useMemo(
    () =>
      sortMaterialsItems({
        items: bundleEntries,
        sortKey,
        sortDir,
        getName: (entry) => entry.name,
        getUpdatedAt: (entry) => entry.updated_at || entry.created_at,
        groupComparator: (left, right) => {
          const leftPriority = left.name === 'context.md' ? -2 : left.name === 'log.jsonl' ? -1 : 0
          const rightPriority = right.name === 'context.md' ? -2 : right.name === 'log.jsonl' ? -1 : 0
          if (leftPriority !== rightPriority) return leftPriority - rightPriority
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

  const relativeSegments = currentRelativeDir.split('/').filter(Boolean)

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (archiveTarget || deleteDialog || activeMenuId) return
      if (event.key === 'Escape') {
        if (isBundleView) setSelectedEntryPath(null)
        else setSelectedProjectName(null)
        return
      }
      if (isBundleView && event.key === 'Delete' && selectedDeletePath) {
        event.preventDefault()
        void requestDelete([selectedDeletePath])
        return
      }
      if (!isBundleView && event.key === 'Delete' && selectedProject?.status === 'active') {
        event.preventDefault()
        requestArchive(selectedProject)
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
        if (isTextLikeFile(entry.name, entry.mime_type)) {
          openFileEditor(entry.path)
        }
        return
      }
      if (!isBundleView && selectedProject) {
        openProjectBundle(selectedProject.name)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [
    activeMenuId,
    archiveTarget,
    bundleEntries,
    deleteDialog,
    isBundleView,
    openBundleFolder,
    openFileEditor,
    openProjectBundle,
    requestDelete,
    selectedDeletePath,
    selectedEntryPath,
    selectedProject,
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
              <button className="btn-text" onClick={() => navigate('/data/projects')}>{tx('项目', 'Projects')}</button>
              {currentBundleContext ? (
                <>
                  <span className="breadcrumbs-sep">/</span>
                  <button className="btn-text" onClick={() => openProjectBundle(projectName)}>{currentBundleContext.name}</button>
                </>
              ) : null}
              {relativeSegments.map((segment, index) => {
                const relative = relativeSegments.slice(0, index + 1).join('/')
                return (
                  <span key={relative}>
                    <span className="breadcrumbs-sep">/</span>
                    <button className="btn-text" onClick={() => openProjectBundle(projectName, relative)}>{segment}</button>
                  </span>
                )
              })}
            </nav>
            <div className="materials-kicker">Vola Data</div>
            <h2 className="materials-title">{currentBundleContext?.name || projectName}</h2>
            <p className="materials-subtitle">
              {tx('项目详情现在按 project bundle 浏览模式展示，深入子目录时也会保留上下文。', 'Project details now use a project-bundle browsing view, with context preserved while you drill into subfolders.')}
            </p>
          </div>
        </section>

        {error && <div className="alert alert-error">{error}</div>}
        {!error && !currentBundleContext && (
          <div className="alert alert-warn">{tx('没有找到这个 project bundle。', 'This project bundle could not be found.')}</div>
        )}

        {currentBundleContext ? (
          <GitHubTreeList
            rootPath={currentBundlePath}
            rootLabel={currentBundleContext.name}
            initialPath={currentBrowsePath || currentBundlePath}
            title={tx('项目文件', 'Project files')}
            description={tx('按 GitHub 文件列表样式浏览这个项目的所有文件。', 'Browse every file in this project with the GitHub-style file list.')}
            actionHref="/?type=Project"
            actionLabel={tx('在首页查看', 'View on Home')}
          />
        ) : null}

        {currentBundleContext ? (
          <section className="materials-section">
            <div className="materials-section-head">
              <div>
                <h3 className="materials-section-title">{tx('Bundle 内容', 'Bundle contents')}</h3>
                <p className="materials-section-copy">{tx('项目内的文件和目录现在都在这个视图里继续浏览。', 'Continue browsing project files and directories from this bundle view.')}</p>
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
              <div className="empty-state">
                <p>{tx('这个项目目录还没有内容', 'This project folder is empty')}</p>
              </div>
            ) : (
              <div className="materials-grid">
                {filteredBundleEntries.map((entry) => {
                  const tile = buildFileTileModel({
                    node: entry,
                    variant: 'bundle-entry',
                    bundleLabel: currentBundleContext.name,
                    locale,
                  })
                  const editable = isTextLikeFile(entry.name, entry.mime_type)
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
                            ...((entry.is_dir || editable)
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
                            {
                              key: 'delete',
                              label: tx('删除', 'Delete'),
                              tone: 'danger' as const,
                              onSelect: () => {
                                closeMenu()
                                void requestDelete([entry.path])
                              },
                            },
                          ]}
                        />
                      )}
                      onMenuToggle={() => toggleMenu(entry.path)}
                      onSelect={() => setSelectedEntryPath(entry.path)}
                      onOpen={entry.is_dir ? () => openBundleFolder(entry.path) : (editable ? () => openFileEditor(entry.path) : undefined)}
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
            ? tx('确认后会递归删除其中所有可写文件和文件夹。', 'Continuing will recursively delete all writable files and folders inside.')
            : tx('这个操作会删除选中的项目文件或目录，且不可撤销。', 'This will delete the selected project file or directory and cannot be undone.')}
          cancelLabel={tx('取消', 'Cancel')}
          confirmLabel={deleteSubmitting ? tx('删除中...', 'Deleting...') : tx('确认删除', 'Delete')}
          tone="danger"
          submitting={deleteSubmitting}
          onCancel={closeDeleteDialog}
          onConfirm={() => void confirmDelete()}
        />

        <ResourceConfirmDialog
          open={Boolean(archiveTarget)}
          kicker={tx('危险操作', 'Danger zone')}
          title={archiveTarget ? tx(`确认归档项目 “${archiveTarget.name}”`, `Archive project "${archiveTarget.name}"`) : ''}
          description={tx('归档不会删除项目文件，但项目会退出活跃状态。你之后仍然可以继续在文件树里查看它。', 'Archiving does not delete project files, but the project leaves the active state. You can still view it in the file tree afterward.')}
          cancelLabel={tx('取消', 'Cancel')}
          confirmLabel={archiveSubmitting ? tx('归档中...', 'Archiving...') : tx('确认归档', 'Archive')}
          tone="danger"
          submitting={archiveSubmitting}
          onCancel={closeArchiveDialog}
          onConfirm={() => {
            if (archiveTarget) void handleArchive(archiveTarget)
          }}
        />
      </div>
    )
  }

  return (
    <div className="page materials-page">
      <section className="materials-hero">
        <div className="materials-hero-copy">
          <div className="materials-kicker">Vola Data</div>
          <h2 className="materials-title">{tx('项目', 'Projects')}</h2>
          <p className="materials-subtitle">{tx('把项目看成一组长期上下文卡片。点开后会进入 project bundle 视图。', 'Treat projects as long-lived context cards. Opening one jumps into the project bundle view.')}</p>
        </div>
      </section>

      {error && <div className="alert alert-error">{error}</div>}

      {localModeAvailable && (
        <div className="materials-panel form-card">
          <div className="materials-section-head">
            <div>
              <h3 className="materials-section-title">{tx('Codex 与本地资料整理', 'Codex and local material')}</h3>
              <p className="materials-section-copy">
                {tx('把当前机器上的 Codex 配置、skills、会话和项目文档整理到 Vola。索引用来找资料；Codex 导入会放进记忆、项目、技能和会话模块。', 'Organize Codex config, skills, conversations, and project docs from this machine into Vola. The index helps you find material; Codex import places recognized items into memory, projects, skills, and conversations.')}
              </p>
            </div>
            <div className="form-actions">
              <button className="btn btn-sm materials-toolbar-control" onClick={() => void handleLocalLibraryScan()} disabled={localLibraryScanning || localLibraryImporting || codexImporting}>
                {localLibraryScanning ? tx('扫描中...', 'Scanning...') : tx('预览资料索引', 'Preview index')}
              </button>
              <button className="btn btn-sm materials-toolbar-control" onClick={() => void handleLocalLibraryImport()} disabled={localLibraryScanning || localLibraryImporting || codexImporting}>
                {localLibraryImporting ? tx('生成中...', 'Creating...') : tx('生成项目索引', 'Create project index')}
              </button>
              <button className="btn btn-sm btn-primary materials-toolbar-control" onClick={() => void handleCodexImport()} disabled={localLibraryScanning || localLibraryImporting || codexImporting}>
                {codexImporting ? tx('整理中...', 'Organizing...') : tx('一键整理 Codex 项目文档', 'Organize Codex project docs')}
              </button>
            </div>
          </div>

          <div className="project-bundle-paths" style={{ marginTop: 12 }}>
            <div className="project-bundle-path-row">
              <span className="project-bundle-path-label">{tx('已登记目录', 'Tracked roots')}</span>
              <div className="project-bundle-path-value">
                <div>
                  {tx(
                    '先记住真正要整理的项目根目录。后面的预览资料索引和生成项目索引会优先只扫描这些目录。',
                    'Track the project roots you actually care about. Preview index and create project index will prioritize these roots.',
                  )}
                </div>
              </div>
            </div>
            <div className="project-bundle-path-row">
              <span className="project-bundle-path-label">{tx('新增目录', 'Add root')}</span>
              <div className="project-bundle-path-actions" style={{ flex: 1 }}>
                <input
                  className="form-control"
                  type="text"
                  value={trackedRootPath}
                  onChange={(event) => setTrackedRootPath(event.target.value)}
                  placeholder={tx('/Users/name/work/my-project', '/Users/name/work/my-project')}
                  disabled={trackedRootsSaving}
                />
                {isTauri ? (
                  <button className="btn btn-sm" type="button" disabled={trackedRootsSaving} onClick={() => { void handlePickTrackedRoot() }}>
                    {tx('选择目录', 'Choose folder')}
                  </button>
                ) : null}
                <button className="btn btn-sm btn-primary" type="button" disabled={trackedRootsSaving || !trackedRootPath.trim()} onClick={() => { void handleAddTrackedRoot() }}>
                  {trackedRootsSaving ? tx('保存中...', 'Saving...') : tx('登记目录', 'Track root')}
                </button>
              </div>
            </div>
            {trackedRootsLoading ? (
              <div className="project-bundle-path-row">
                <span className="project-bundle-path-label">{tx('状态', 'Status')}</span>
                <div className="project-bundle-path-value">{tx('目录列表加载中...', 'Loading tracked roots...')}</div>
              </div>
            ) : trackedRoots.length ? (
              <>
                {visibleTrackedRoots.map(renderTrackedRootPreview)}
                {trackedRoots.length > visibleTrackedRoots.length ? (
                  <div className="project-bundle-path-row">
                    <span className="project-bundle-path-label">{tx('更多目录', 'More roots')}</span>
                    <div className="project-bundle-path-value">
                      {tx(`还有 ${trackedRoots.length - visibleTrackedRoots.length} 个目录未显示；当前启用 ${activeTrackedRoots.length} 个，本次扫描最多读取前 ${LOCAL_LIBRARY_MAX_PROJECTS} 个启用目录。`, `${trackedRoots.length - visibleTrackedRoots.length} more folders are hidden; ${activeTrackedRoots.length} are enabled, and this scan reads at most the first ${LOCAL_LIBRARY_MAX_PROJECTS} enabled roots.`)}
                    </div>
                  </div>
                ) : null}
              </>
            ) : (
              <div className="project-bundle-path-row">
                <span className="project-bundle-path-label">{tx('状态', 'Status')}</span>
                <div className="project-bundle-path-value">{tx('现在还没有登记目录。你可以手动输入项目根目录，或者先预览资料索引，再从候选项目里直接记住。', 'No tracked roots yet. Paste a project root here, or preview the index first and save a candidate project directly.')}</div>
              </div>
            )}
            {trackedRootSuggestions.length > 0 && (
              <>
                <div className="project-bundle-path-row">
                  <span className="project-bundle-path-label">{tx('Codex 建议', 'Codex picks')}</span>
                  <div className="project-bundle-path-value">
                    <div>
                      {tx(
                        '这些目录来自你已经导入到 Vola 的 Codex 项目，可以直接加入到整理范围里。',
                        'These roots come from Codex projects already imported into Vola, so you can add them directly.',
                      )}
                    </div>
                    <small>
                      {tx(`共 ${trackedRootSuggestions.length} 个，仅展示还没登记过的目录。`, `${trackedRootSuggestions.length} suggestions, showing only roots that are not tracked yet.`)}
                    </small>
                  </div>
                  <div className="project-bundle-path-actions">
                    <button className="btn btn-sm" type="button" disabled={trackedRootsSaving} onClick={() => { void handleAddAllTrackedRootSuggestions() }}>
                      {tx('全部加入', 'Add all')}
                    </button>
                  </div>
                </div>
                {trackedRootSuggestions.slice(0, 6).map(renderTrackedRootSuggestion)}
                {trackedRootSuggestions.length > 6 && (
                  <div className="project-bundle-path-row">
                    <span className="project-bundle-path-label">{tx('更多', 'More')}</span>
                    <div className="project-bundle-path-value">
                      {tx(`还有 ${trackedRootSuggestions.length - 6} 个目录，使用“全部加入”会一起登记。`, `${trackedRootSuggestions.length - 6} more roots are available. Use "Add all" to register them together.`)}
                    </div>
                  </div>
                )}
              </>
            )}
          </div>

          {localLibraryNotice && <div className="alert alert-success" style={{ marginTop: 12 }}>{localLibraryNotice}</div>}

          {localLibraryScan && (
            <div className="data-record-list" style={{ marginTop: 16 }}>
              <div className="data-record-item">
                <div className="data-record-title">{tx('扫描结果', 'Scan result')}</div>
	                <div className="data-record-secondary">
	                  {tx(
	                    `${localLibraryScan.stats.roots_scanned} 个目录，找到 ${localLibraryScan.stats.markdown_found} 个 Markdown，当前展示 ${localLibraryScan.stats.markdown_shown} 个。`,
	                    `${localLibraryScan.stats.roots_scanned} roots, found ${localLibraryScan.stats.markdown_found} Markdown files, showing ${localLibraryScan.stats.markdown_shown}.`,
	                  )}
	                </div>
	                {localLibraryScan.warnings?.length ? (
	                  <div className="alert alert-warn" style={{ marginTop: 10 }}>
	                    <strong>{tx('扫描提醒', 'Scan warnings')}</strong>
	                    <ul>
	                      {localLibraryScan.warnings.slice(0, 4).map((warning) => <li key={warning}>{warning}</li>)}
	                    </ul>
	                  </div>
	                ) : null}
                {localLibraryScan.stats.sensitive_files > 0 && (
                  <div className="data-record-secondary">
                    {tx(
                      `${localLibraryScan.stats.sensitive_files} 个 Markdown 文件名看起来可能含账号或密钥，只导入路径和元数据。`,
                      `${localLibraryScan.stats.sensitive_files} Markdown filenames look account- or key-related; only path metadata is imported.`,
                    )}
                  </div>
                )}
                <div className="project-bundle-paths" style={{ marginTop: 10 }}>
                  {localLibraryScan.roots.map((root) => (
                    <div key={root.path} className="project-bundle-path-row">
                      <span className="project-bundle-path-label">{root.scanned ? tx('已扫描', 'Scanned') : tx('未扫描', 'Not scanned')}</span>
                      <code className="project-bundle-path-value">{root.path}</code>
                    </div>
                  ))}
                </div>
              </div>

              {localLibraryScan.projects.length > 0 && (
                <div className="data-record-item">
                  <div className="data-record-title">{tx('项目候选', 'Project candidates')}</div>
                  <div className="project-bundle-paths">
                    {localLibraryScan.projects.slice(0, 6).map(renderLocalProjectPreview)}
                  </div>
                </div>
              )}

              {localLibraryScan.markdown.length > 0 && (
                <div className="data-record-item">
                  <div className="data-record-title">{tx('Markdown 候选', 'Markdown candidates')}</div>
                  <div className="project-bundle-paths">
                    {localLibraryScan.markdown.slice(0, 6).map(renderLocalMarkdownPreview)}
                  </div>
                </div>
              )}
            </div>
          )}

          {localLibraryImport && (
            <div className="project-bundle-paths" style={{ marginTop: 12 }}>
              <div className="project-bundle-path-row">
                <span className="project-bundle-path-label">{tx('索引项目', 'Index project')}</span>
                <code className="project-bundle-path-value">/projects/{localLibraryImport.project_name}/</code>
              </div>
              <div className="materials-actions" style={{ marginTop: 12 }}>
                <button className="btn btn-sm" onClick={() => openProjectBundle(localLibraryImport.project_name)}>{tx('打开索引项目', 'Open index project')}</button>
              </div>
            </div>
          )}

          {codexImport?.agent && (
            <div className="codex-import-destinations">
              <Link to="/memory" className="codex-import-destination">
                <strong>{codexImport.agent.profile_categories + codexImport.agent.memory_items}</strong>
                <span>{tx('记忆与偏好', 'Memory & profile')}</span>
              </Link>
              <Link to="/data/projects" className="codex-import-destination">
                <strong>{codexImport.agent.projects}</strong>
                <span>{tx('项目', 'Projects')}</span>
              </Link>
              <Link to="/skills" className="codex-import-destination">
                <strong>{codexImport.agent.bundles}</strong>
                <span>Skills</span>
              </Link>
              <Link to="/data/conversations" className="codex-import-destination">
                <strong>{codexImport.agent.conversations}</strong>
                <span>{tx('会话', 'Conversations')}</span>
              </Link>
            </div>
          )}
          {codexProjectDocsImport?.knowledge_index && (
            <div className="data-record-card">
              <div className="data-record-title">{tx('一键整理结果', 'One-click result')}</div>
              <div className="project-bundle-path-list">
                <div className="project-bundle-path-row">
                  <span className="project-bundle-path-label">{tx('自动登记目录', 'Auto-tracked roots')}</span>
                  <code className="project-bundle-path-value">{codexProjectDocsImport.added_roots.length}</code>
                </div>
                <div className="project-bundle-path-row">
                  <span className="project-bundle-path-label">{tx('Markdown 索引', 'Markdown index')}</span>
                  <code className="project-bundle-path-value">{codexProjectDocsImport.knowledge_index.documents.length}</code>
                </div>
                <div className="project-bundle-path-row">
                  <span className="project-bundle-path-label">{tx('识别概念', 'Concepts')}</span>
                  <code className="project-bundle-path-value">{codexProjectDocsImport.knowledge_index.concepts.length}</code>
                </div>
              </div>
            </div>
          )}
        </div>
      )}

      <GitHubTreeList
        rootPath="/projects"
        rootLabel={tx('项目', 'Projects')}
        title={tx('项目文件', 'Project files')}
        description={tx('按文件夹层级浏览所有 Project bundle。', 'Browse all project bundles by folder.')}
        actionHref="/?type=Project"
        actionLabel={tx('在首页查看', 'View on Home')}
      />

      {showNewForm && (
        <div className="materials-panel form-card">
          <div className="materials-section-head">
            <div>
              <h3 className="materials-section-title">{tx('新建项目', 'New project')}</h3>
              <p className="materials-section-copy">{tx('创建一个新的项目空间，用来整理任务上下文、日志和相关资料。', 'Create a new project space to organize task context, logs, and supporting material.')}</p>
            </div>
          </div>
          <form onSubmit={handleCreate}>
            <div className="form-group">
              <label htmlFor="proj-name">{tx('项目名称', 'Project name')}</label>
              <input
                id="proj-name"
                type="text"
                value={newName}
                onChange={(event) => setNewName(event.target.value)}
                placeholder={tx('例如：blog-redesign', 'For example: blog-redesign')}
                disabled={creating}
                autoFocus
              />
            </div>
            <div className="form-actions">
              <button type="submit" className="btn btn-primary" disabled={creating}>
                {creating ? tx('创建中...', 'Creating...') : tx('创建', 'Create')}
              </button>
              <button type="button" className="btn" onClick={() => setShowNewForm(false)} disabled={creating}>
                {tx('取消', 'Cancel')}
              </button>
            </div>
          </form>
        </div>
      )}

      <section className="materials-section">
        <div className="materials-section-head">
          <div>
            <h3 className="materials-section-title">{tx('项目库', 'Project Library')}</h3>
            <p className="materials-section-copy">{tx('统一浏览项目卡片，打开后进入 project bundle。', 'Browse project cards here, then open one into its project bundle.')}</p>
          </div>
          <MaterialsSectionToolbar
            count={filteredProjects.length}
            sortKey={sortKey}
            sortOptions={sortOptions}
            sortDir={sortDir}
            onSortKeyChange={(value) => setSortKey(value as MaterialsSortKey)}
            onSortDirToggle={() => setSortDir((value) => (value === 'desc' ? 'asc' : 'desc'))}
          >
            <button className="btn btn-sm materials-toolbar-control" onClick={() => setShowNewForm((value) => !value)}>
              {showNewForm ? tx('取消新建', 'Close form') : tx('新建项目', 'New project')}
            </button>
            <button
              className="btn btn-sm materials-toolbar-control is-danger"
              disabled={selectedProject?.status !== 'active'}
              onClick={() => {
                if (selectedProject) requestArchive(selectedProject)
              }}
            >
              {tx('归档项目', 'Archive project')}
            </button>
          </MaterialsSectionToolbar>
        </div>

        {(sourceOptions.length > 1 || sourceFilter !== 'all') && (
          <SourceFilterBar options={sourceOptions} value={sourceFilter} onChange={setSourceFilter} />
        )}

        {filteredProjects.length === 0 ? (
          <div className="empty-state">
            <p>{tx('暂无项目', 'No projects yet')}</p>
            <p className="empty-hint">{tx('项目帮助 Agent 组织不同任务的上下文和进度。', 'Projects help agents organize context and progress across different tasks.')}</p>
          </div>
        ) : (
          <div className="materials-grid materials-grid-wide">
            {filteredProjects.map((project) => {
              const source = projectSource(project)
              return (
                <MaterialsTile
                  key={project.name}
                  iconClassName="icon-folder"
                  title={project.name}
                  titleActionAriaLabel={tx(`打开项目 ${project.name} 的 bundle 目录`, `Open the ${project.name} bundle folder`)}
                  subtitle={`${tx('项目 bundle', 'Project bundle')} · ${project.status}`}
                  description={projectDescription(project)}
                  path={`/projects/${project.name}/`}
                  pills={(
                    <>
                      {source ? (
                        <span className="materials-tile-pill materials-source-pill">
                          {sourceLabel(source, locale)}
                        </span>
                      ) : null}
                      {projectCapabilities(project).map((capability) => (
                        <span key={capability} className="materials-tile-pill">
                          {bundleCapabilityLabel(capability, locale)}
                        </span>
                      ))}
                    </>
                  )}
                  footerStart={tx('最后活动', 'Last activity')}
                  footerEnd={formatTime(getProjectLastActivity(project))}
                  selected={selectedProjectName === project.name}
                  menuOpen={isMenuOpen(project.name)}
                  menuButtonAriaLabel={tx(`打开项目 ${project.name} 的工具菜单`, `Open tools menu for project ${project.name}`)}
                  menuPanel={(
                    <ResourceActionMenu
                      items={[
                        {
                          key: 'bundle',
                          label: tx('打开 bundle', 'Open bundle'),
                          onSelect: () => {
                            closeMenu()
                            openProjectBundle(project.name)
                          },
                        },
                        {
                          key: 'open',
                          label: tx('打开 context', 'Open context'),
                          onSelect: () => {
                            closeMenu()
                            navigate(dataFileEditorRoute(project.primary_path || `/projects/${project.name}/context.md`))
                          },
                        },
                        {
                          key: 'log',
                          label: tx('打开日志', 'Open log'),
                          onSelect: () => {
                            closeMenu()
                            navigate(dataFileEditorRoute(project.log_path || `/projects/${project.name}/log.jsonl`))
                          },
                        },
                        {
                          key: 'select',
                          label: selectedProjectName === project.name ? tx('取消选中', 'Unselect') : tx('加入选择', 'Select'),
                          onSelect: () => {
                            closeMenu()
                            setSelectedProjectName((value) => (value === project.name ? null : project.name))
                          },
                        },
                        ...(project.status === 'active'
                          ? [{
                              key: 'archive',
                              label: tx('归档项目', 'Archive project'),
                              tone: 'danger' as const,
                              onSelect: () => requestArchive(project),
                            }]
                          : []),
                      ]}
                    />
                  )}
                  onMenuToggle={() => toggleMenu(project.name)}
                  onSelect={() => setSelectedProjectName((value) => (value === project.name ? null : project.name))}
                  onOpen={() => openProjectBundle(project.name)}
                >
                  <div className="project-bundle-paths">
                    <div className="project-bundle-path-row">
                      <span className="project-bundle-path-label">{tx('主文件', 'Primary')}</span>
                      <code className="project-bundle-path-value">{project.primary_path || `/projects/${project.name}/context.md`}</code>
                    </div>
                    <div className="project-bundle-path-row">
                      <span className="project-bundle-path-label">{tx('Log', 'Log')}</span>
                      <code className="project-bundle-path-value">{project.log_path || `/projects/${project.name}/log.jsonl`}</code>
                    </div>
                  </div>
                </MaterialsTile>
              )
            })}
          </div>
        )}
      </section>

      <ResourceConfirmDialog
        open={Boolean(archiveTarget)}
        kicker={tx('危险操作', 'Danger zone')}
        title={archiveTarget ? tx(`确认归档项目 “${archiveTarget.name}”`, `Archive project "${archiveTarget.name}"`) : ''}
        description={tx('归档不会删除项目文件，但项目会退出活跃状态。你之后仍然可以在文件树里查看它。', 'Archiving does not delete project files, but the project leaves the active state. You can still view it in the file tree later.')}
        cancelLabel={tx('取消', 'Cancel')}
        confirmLabel={archiveSubmitting ? tx('归档中...', 'Archiving...') : tx('确认归档', 'Archive')}
        tone="danger"
        submitting={archiveSubmitting}
        onCancel={closeArchiveDialog}
        onConfirm={() => {
          if (archiveTarget) void handleArchive(archiveTarget)
        }}
      />
    </div>
  )
}

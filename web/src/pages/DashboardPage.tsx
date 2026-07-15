import { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  ArrowRight,
  ArrowsClockwise,
  Brain,
  CheckCircle,
  Cloud,
  Copy,
  Cube,
  DesktopTower,
  DownloadSimple,
  FileText,
  FolderOpen,
  HardDrives,
  Key,
  MagnifyingGlass,
  Path,
  PlugsConnected,
  Plus,
  ShieldCheck,
  Stack,
  UploadSimple,
  WarningCircle,
  X,
} from '@phosphor-icons/react'
import {
  api,
  isTauri,
  type FileNode,
  type LocalCloudBackgroundStatus,
  type LocalCloudPullPreviewResponse,
  type LocalCloudStatus,
  type LocalDeviceLedgerResponse,
  type LocalDeviceRecord,
  type LocalDocumentReadStatusResponse,
  type LocalMCPServersConfig,
  type LocalSkillSyncResponse,
} from '../api'
import { useI18n } from '../i18n'

type DashboardMode = 'overview' | 'library' | 'devices'
type AssetType = 'document' | 'skill' | 'mcp' | 'memory'
type SyncScope = 'local_only' | 'personal_devices' | 'team'

interface DashboardPageProps {
  systemSettingsEnabled?: boolean
  localMode?: boolean
  mode?: DashboardMode
}

interface MCPRuntimeServer {
  id: string
  name?: string
  enabled?: boolean
  command?: string
  args?: string[]
  env?: Record<string, string>
  env_keys?: string[]
  credential_keys?: string[]
  required_bindings?: string[]
  ready_on_device?: boolean
}

interface LedgerAsset {
  id: string
  name: string
  type: AssetType
  path: string
  hubPath?: string
  originalPath?: string
  source: string
  scope: SyncScope
  currentStatus: 'ready' | 'hub' | 'pending' | 'warning' | 'conflict'
  currentLabel: string
  otherLabel: string
  updatedAt?: string
  metadata: Record<string, any>
  content?: string
  mimeType?: string
  detail?: string
  envKeys?: string[]
  pathBindings?: string[]
}

interface DeviceAssetReceipt {
  asset_id: string
  asset_type: 'document' | 'skill' | 'mcp'
  checksum: string
  availability: 'portable_copy' | 'hub_bundle' | 'portable_definition'
}

interface DeviceAssetManifest {
  version: string
  device_id: string
  device_name: string
  generated_at: string
  assets: DeviceAssetReceipt[]
}

interface DeviceReceiptSummary {
  total: number
  matching: number
  different: number
  expectedChecksum: string
}

const POLICY_PATH = '/projects/private-doc-library/.vola/asset-policies.json'
const PORTABLE_MCP_PATH = '/projects/private-doc-library/.vola/mcp/servers.json'
const RUNTIME_MCP_PATH = '/settings/mcp-servers.json'
const DEVICE_ASSET_MANIFEST_PREFIX = '/projects/private-doc-library/.vola/device-assets/'

const typeOrder: Record<AssetType, number> = { document: 0, skill: 1, mcp: 2, memory: 3 }
const statusOrder: Record<LedgerAsset['currentStatus'], number> = { conflict: 0, warning: 1, pending: 2, hub: 3, ready: 4 }

function safeJSON<T>(content?: string): T | null {
  if (!content) return null
  try {
    return JSON.parse(content) as T
  } catch {
    return null
  }
}

function fileName(path: string) {
  return path.split('/').filter(Boolean).pop() || path
}

function documentReadPath(asset: LedgerAsset, status?: LocalDocumentReadStatusResponse | null) {
  if (status?.mode === 'prefer_original' && status.original_exists && status.original_path) return status.original_path
  return status?.hub_path || asset.hubPath || asset.path
}

function documentReadMode(status: LocalDocumentReadStatusResponse | null | undefined, tx: (zh: string, en: string) => string) {
  if (status?.mode === 'prefer_original') return tx('原文', 'original')
  if (status?.mode === 'hub_fallback') return tx('Hub 副本（原路径不可用）', 'Hub copy (original unavailable)')
  return tx('Hub 副本', 'Hub copy')
}

function skillNameFromPath(path: string) {
  const parts = path.split('/').filter(Boolean)
  return parts[0] === 'skills' ? parts[1] || '' : ''
}

function scopeFrom(value: unknown, fallback: SyncScope = 'personal_devices'): SyncScope {
  if (value === 'local_only' || value === 'personal_devices' || value === 'team') return value
  if (value === 'hub_cloud') return 'personal_devices'
  return fallback
}

function typeLabel(type: AssetType, tx: (zh: string, en: string) => string) {
  if (type === 'document') return tx('文档', 'Document')
  if (type === 'skill') return 'Skill'
  if (type === 'mcp') return 'MCP'
  return 'Memory'
}

function scopeLabel(scope: SyncScope, tx: (zh: string, en: string) => string) {
  if (scope === 'local_only') return tx('仅本机', 'This device')
  if (scope === 'team') return tx('团队共享', 'Team')
  return tx('我的设备', 'My devices')
}

function formatTime(value: string | undefined, locale: string, tx: (zh: string, en: string) => string) {
  if (!value) return tx('尚未同步', 'Not synced')
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString(locale === 'zh-CN' ? 'zh-CN' : 'en-US', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function platformLabel(platform?: string) {
  if (platform === 'darwin') return 'macOS'
  if (platform === 'windows') return 'Windows'
  if (platform === 'linux') return 'Linux'
  return platform || 'Desktop'
}

function backgroundSyncStateLabel(status: LocalCloudBackgroundStatus | null, tx: (zh: string, en: string) => string) {
  if (!status?.enabled) return tx('未开启', 'Off')
  switch (status.state) {
    case 'checking': return tx('正在检查', 'Checking')
    case 'current': return tx('没有待恢复变化', 'No pending changes')
    case 'changes_available': return tx('有差异待确认', 'Differences need review')
    case 'error': return tx('检查失败', 'Check failed')
    default: return tx('等待检查', 'Waiting')
  }
}

function backgroundSyncDirectionLabel(status: LocalCloudBackgroundStatus | null, tx: (zh: string, en: string) => string) {
  switch (status?.direction) {
    case 'local_changed': return tx('只有本机变化，可以上传到 Hub', 'Only this device changed; upload is safe')
    case 'cloud_changed': return tx('只有 Hub 变化，请预览后获取', 'Only the Hub changed; preview before downloading')
    case 'both_changed': return tx('本机与 Hub 都有变化，需要人工选择', 'Both sides changed; manual choice is required')
    case 'unclassified': return tx('首次发现差异，需要先人工同步一次建立基线', 'First difference detected; sync manually once to establish a baseline')
    default: return ''
  }
}

function AssetIcon({ type }: { type: AssetType }) {
  if (type === 'skill') return <Cube weight="duotone" />
  if (type === 'mcp') return <PlugsConnected weight="duotone" />
  if (type === 'memory') return <Brain weight="duotone" />
  return <FileText weight="duotone" />
}

function StatusDot({ status }: { status: LedgerAsset['currentStatus'] }) {
  return <span className={`ledger-status-dot is-${status}`} aria-hidden="true" />
}

function buildSkillStatus(sync: LocalSkillSyncResponse | null) {
  const result = new Map<string, { status: LedgerAsset['currentStatus']; label: string }>()
  for (const agent of sync?.agents || []) {
    for (const change of agent.changes || []) {
      const skill = skillNameFromPath(change.skill_path || '')
      if (!skill) continue
      const current = result.get(skill)
      if (change.action === 'conflict') result.set(skill, { status: 'conflict', label: 'Conflict' })
      else if (!current || current.status !== 'conflict') {
        if (change.action === 'add' || change.action === 'update') result.set(skill, { status: 'pending', label: agent.name })
        else if (change.action === 'unchanged' && !current) result.set(skill, { status: 'ready', label: agent.name })
      }
    }
  }
  return result
}

function mcpServerNeedsDeviceSetup(server: MCPRuntimeServer) {
  const envKeys = server.env_keys || Object.keys(server.env || {})
  const credentialKeys = new Set(server.credential_keys || [])
  const missingCredential = envKeys.some((key) => !credentialKeys.has(key) && !String(server.env?.[key] || '').trim())
  const hasPortablePath = [server.command, ...(server.args || [])]
    .some((value) => /\$\{VOLA_MCP_[A-Z0-9_]+\}/.test(String(value || '')))
  return server.ready_on_device === false || missingCredential || hasPortablePath
}

function otherDeviceAvailabilityLabel(
  scope: SyncScope,
  cloud: LocalCloudStatus | null,
  otherDevices: number,
  receipts: DeviceReceiptSummary,
  assetType: AssetType,
  tx: (zh: string, en: string) => string,
) {
  if (scope === 'local_only') return tx('不跨设备', 'Not synced')
  if (scope === 'team') return tx('由团队空间分发', 'Distributed by team')
  if (receipts.matching > 0) {
    return assetType === 'mcp'
      ? tx(`${receipts.matching} 台定义一致`, `${receipts.matching} devices have the same definition`)
      : tx(`${receipts.matching} 台版本一致`, `${receipts.matching} devices have the same version`)
  }
  if (receipts.different > 0) {
    return assetType === 'mcp'
      ? tx(`${receipts.different} 台定义不同`, `${receipts.different} devices have a different definition`)
      : tx(`${receipts.different} 台版本待更新`, `${receipts.different} devices need an update`)
  }
  if (receipts.total > 0) {
    return tx(`${receipts.total} 台有历史回执`, `${receipts.total} devices have historical receipts`)
  }
  if (!cloud?.connected) return tx('未连接 Hub', 'Hub offline')
  if (otherDevices > 0) return tx(`可供 ${otherDevices} 台设备获取`, `Ready for ${otherDevices} devices to fetch`)
  return tx('Hub 可恢复', 'Recoverable from Hub')
}

function readDeviceAssetManifests(entries: FileNode[]) {
  const manifests: DeviceAssetManifest[] = []
  for (const entry of entries) {
    if (entry.is_dir || entry.deleted_at || !entry.path.startsWith(DEVICE_ASSET_MANIFEST_PREFIX)) continue
    const manifest = safeJSON<DeviceAssetManifest>(entry.content)
    if (!manifest?.device_id || !Array.isArray(manifest.assets)) continue
    manifests.push(manifest)
  }
  return manifests
}

function deviceReceiptSummary(assetID: string, expectedChecksum: string, currentDeviceID: string, manifests: DeviceAssetManifest[]): DeviceReceiptSummary {
  const receipts = manifests
    .filter((manifest) => manifest.device_id !== currentDeviceID)
    .flatMap((manifest) => manifest.assets.filter((asset) => asset.asset_id === assetID).map((asset) => ({ ...asset, deviceID: manifest.device_id })))
  const unique = new Map(receipts.map((receipt) => [receipt.deviceID, receipt]))
  const values = [...unique.values()]
  const expected = expectedChecksum.trim()
  return {
    total: values.length,
    matching: expected ? values.filter((receipt) => receipt.checksum === expected).length : 0,
    different: expected ? values.filter((receipt) => receipt.checksum !== expected).length : 0,
    expectedChecksum: expected,
  }
}

function buildLedgerAssets(
  entries: FileNode[],
  policies: Record<string, SyncScope>,
  devices: LocalDeviceLedgerResponse | null,
  cloud: LocalCloudStatus | null,
  skillSync: LocalSkillSyncResponse | null,
  runtimeMCPConfig: LocalMCPServersConfig | null,
  manifests: DeviceAssetManifest[],
  tx: (zh: string, en: string) => string,
) {
  const assets: LedgerAsset[] = []
  const otherDevices = Math.max(0, (devices?.devices || []).filter((device) => !device.current).length)
  const currentDeviceID = devices?.current_device_id || ''
  const currentManifest = manifests.find((manifest) => manifest.device_id === currentDeviceID)
  const currentReceiptChecksum = (assetID: string) => currentManifest?.assets.find((receipt) => receipt.asset_id === assetID)?.checksum || ''
  const skillStatus = buildSkillStatus(skillSync)

  for (const entry of entries) {
    if (entry.is_dir || entry.deleted_at) continue
    const path = entry.path
    if (!path.startsWith('/projects/private-doc-library/')) continue
    if (path.includes('/.vola/devices/') || path.startsWith(DEVICE_ASSET_MANIFEST_PREFIX) || path === POLICY_PATH || path === PORTABLE_MCP_PATH) continue
    const metadata = entry.metadata || {}
    const id = `document:${path}`
    const originalPath = String(metadata.original_path || metadata.source_path || '')
    const scope = policies[id] || scopeFrom(metadata.sync_scope || metadata.sync_channel)
    const receiptSummary = deviceReceiptSummary(id, String(metadata.checksum || currentReceiptChecksum(id)), currentDeviceID, manifests)
    assets.push({
      id,
      name: String(metadata.title || fileName(path)),
      type: 'document',
      path,
      hubPath: path,
      originalPath: originalPath || undefined,
      source: originalPath ? tx('本机项目', 'Local project') : tx('Vola 文档库', 'Vola library'),
      scope,
      currentStatus: originalPath ? 'ready' : 'hub',
      currentLabel: originalPath ? tx('原文优先', 'Original preferred') : tx('Hub 副本', 'Hub copy'),
      otherLabel: otherDeviceAvailabilityLabel(scope, cloud, otherDevices, receiptSummary, 'document', tx),
      updatedAt: entry.updated_at,
      metadata,
      content: entry.content,
      mimeType: entry.mime_type,
    })
  }

  const skills = new Map<string, FileNode>()
  for (const entry of entries) {
    if (entry.is_dir || entry.deleted_at || !entry.path.startsWith('/skills/')) continue
    const name = skillNameFromPath(entry.path)
    if (!name || name === '_candidates') continue
    const preferred = skills.get(name)
    if (!preferred || entry.path.endsWith('/SKILL.md')) skills.set(name, entry)
  }
  for (const [name, entry] of skills) {
    const id = `skill:/skills/${name}`
    const syncState = skillStatus.get(name)
    const status = syncState?.status || 'hub'
    const scope = policies[id] || 'personal_devices'
    const receiptSummary = deviceReceiptSummary(id, currentReceiptChecksum(id), currentDeviceID, manifests)
    assets.push({
      id,
      name,
      type: 'skill',
      path: `/skills/${name}`,
      hubPath: `/skills/${name}`,
      source: tx('个人 Skill', 'Personal Skill'),
      scope,
      currentStatus: status,
      currentLabel: status === 'ready'
        ? tx('已安装', 'Installed')
        : status === 'conflict'
          ? tx('目录冲突', 'Folder conflict')
          : status === 'pending'
            ? tx('待更新', 'Install pending')
            : tx('Hub 可用', 'Hub ready'),
      otherLabel: otherDeviceAvailabilityLabel(scope, cloud, otherDevices, receiptSummary, 'skill', tx),
      updatedAt: entry.updated_at,
      metadata: entry.metadata || {},
      content: entry.content,
      mimeType: entry.mime_type,
      detail: syncState?.label,
    })
  }

  const runtimeEntry = entries.find((entry) => entry.path === RUNTIME_MCP_PATH && !entry.is_dir)
  const portableEntry = entries.find((entry) => entry.path === PORTABLE_MCP_PATH && !entry.is_dir)
  const runtimeServers = runtimeMCPConfig?.servers || safeJSON<{ servers?: MCPRuntimeServer[] }>(runtimeEntry?.content)?.servers || []
  const portableServers = safeJSON<{ servers?: MCPRuntimeServer[] }>(portableEntry?.content)?.servers || []
  const serverMap = new Map<string, { server: MCPRuntimeServer; local: boolean }>()
  for (const server of portableServers) serverMap.set(server.id, { server, local: false })
  for (const server of runtimeServers) serverMap.set(server.id, { server, local: true })
  for (const [serverID, value] of serverMap) {
    const server = value.server
    const envKeys = server.env_keys || Object.keys(server.env || {})
    const id = `mcp:${serverID}`
    const needsSetup = !value.local || mcpServerNeedsDeviceSetup(server)
    const scope = policies[id] || 'personal_devices'
    const receiptSummary = deviceReceiptSummary(id, currentReceiptChecksum(id), currentDeviceID, manifests)
    const needsPerDeviceSetup = envKeys.length > 0 || (server.required_bindings || []).length > 0
    const mcpOtherLabel = scope === 'local_only' || receiptSummary.total > 0 || !needsPerDeviceSetup
      ? otherDeviceAvailabilityLabel(scope, cloud, otherDevices, receiptSummary, 'mcp', tx)
      : tx('需逐台配置', 'Configure per device')
    assets.push({
      id,
      name: server.name || serverID,
      type: 'mcp',
      path: RUNTIME_MCP_PATH,
      hubPath: PORTABLE_MCP_PATH,
      source: value.local ? tx('当前设备配置', 'Device config') : tx('Hub 定义', 'Hub definition'),
      scope,
      currentStatus: needsSetup ? 'warning' : 'ready',
      currentLabel: needsSetup ? tx('等待路径或凭证', 'Needs setup') : tx('本机已配置', 'Configured'),
      otherLabel: mcpOtherLabel,
      updatedAt: value.local ? runtimeEntry?.updated_at : portableEntry?.updated_at,
      metadata: { secret_policy: 'device_local' },
      detail: server.command,
      envKeys,
      pathBindings: server.required_bindings || [],
    })
  }

  for (const entry of entries) {
    if (entry.is_dir || entry.deleted_at) continue
    if (!entry.path.startsWith('/memory/') && !entry.path.startsWith('/prompts/') && !entry.path.startsWith('/playbooks/')) continue
    const id = `memory:${entry.path}`
    const scope: SyncScope = 'personal_devices'
    assets.push({
      id,
      name: fileName(entry.path),
      type: 'memory',
      path: entry.path,
      hubPath: entry.path,
      source: tx('Vola Hub', 'Vola Hub'),
      scope,
      currentStatus: 'hub',
      currentLabel: tx('Hub 可用', 'Hub ready'),
      otherLabel: otherDeviceAvailabilityLabel(scope, cloud, otherDevices, { total: 0, matching: 0, different: 0, expectedChecksum: '' }, 'memory', tx),
      updatedAt: entry.updated_at,
      metadata: entry.metadata || {},
      content: entry.content,
      mimeType: entry.mime_type,
    })
  }

  return assets.sort((a, b) => {
    const statusDiff = statusOrder[a.currentStatus] - statusOrder[b.currentStatus]
    if (statusDiff !== 0) return statusDiff
    const typeDiff = typeOrder[a.type] - typeOrder[b.type]
    return typeDiff !== 0 ? typeDiff : a.name.localeCompare(b.name)
  })
}

export default function DashboardPage({ localMode = false, mode = 'overview' }: DashboardPageProps) {
  const { locale, tx } = useI18n()
  const navigate = useNavigate()
  const [entries, setEntries] = useState<FileNode[]>([])
  const [cloud, setCloud] = useState<LocalCloudStatus | null>(null)
  const [backgroundSync, setBackgroundSync] = useState<LocalCloudBackgroundStatus | null>(null)
  const [devices, setDevices] = useState<LocalDeviceLedgerResponse | null>(null)
  const [skillSync, setSkillSync] = useState<LocalSkillSyncResponse | null>(null)
  const [runtimeMCPConfig, setRuntimeMCPConfig] = useState<LocalMCPServersConfig | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [query, setQuery] = useState('')
  const [typeFilter, setTypeFilter] = useState<'all' | AssetType>('all')
  const [selectedID, setSelectedID] = useState('')
  const [contextAssetIDs, setContextAssetIDs] = useState<string[]>([])
  const [contextOpen, setContextOpen] = useState(false)
  const [contextQuestion, setContextQuestion] = useState('')
  const [contextReadStatuses, setContextReadStatuses] = useState<Record<string, LocalDocumentReadStatusResponse>>({})
  const [contextLoading, setContextLoading] = useState(false)
  const [selectedDeviceID, setSelectedDeviceID] = useState('')
  const [readStatus, setReadStatus] = useState<LocalDocumentReadStatusResponse | null>(null)
  const [syncOpen, setSyncOpen] = useState(false)
  const [addOpen, setAddOpen] = useState(false)
  const [addScope, setAddScope] = useState<SyncScope>('personal_devices')
  const [addKind, setAddKind] = useState<'' | 'document' | 'skill' | 'mcp'>('')
  const [syncBusy, setSyncBusy] = useState<'push' | 'pull' | ''>('')
  const [backgroundBusy, setBackgroundBusy] = useState(false)
  const [launchAtLogin, setLaunchAtLogin] = useState<boolean | null>(null)
  const [launchAtLoginBusy, setLaunchAtLoginBusy] = useState(false)
  const [pullPreview, setPullPreview] = useState<LocalCloudPullPreviewResponse | null>(null)
  const [message, setMessage] = useState('')
  const [renameValue, setRenameValue] = useState('')

  const load = async () => {
    setError('')
    const [treeResult, cloudResult, devicesResult, skillResult, backgroundResult, mcpResult] = await Promise.allSettled([
      api.getTreeSnapshot('/'),
      localMode ? api.getLocalCloudStatus() : Promise.resolve(null),
      localMode ? api.getLocalDevices() : Promise.resolve(null),
      localMode ? api.previewLocalSkillSync() : Promise.resolve(null),
      localMode ? api.getLocalCloudBackground() : Promise.resolve(null),
      localMode ? api.getLocalMCPServers() : Promise.resolve(null),
    ])
    if (treeResult.status === 'fulfilled') setEntries(treeResult.value.entries || [])
    else setError(treeResult.reason?.message || tx('资料台账加载失败。', 'Failed to load the asset ledger.'))
    if (cloudResult.status === 'fulfilled') setCloud(cloudResult.value)
    if (devicesResult.status === 'fulfilled') setDevices(devicesResult.value)
    if (skillResult.status === 'fulfilled') setSkillSync(skillResult.value)
    if (backgroundResult.status === 'fulfilled') setBackgroundSync(backgroundResult.value)
    if (mcpResult.status === 'fulfilled') setRuntimeMCPConfig(mcpResult.value)
  }

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    load().finally(() => {
      if (!cancelled) setLoading(false)
    })
    const timer = window.setInterval(() => {
      if (localMode) void api.heartbeatLocalDevice().catch(() => {})
    }, 120_000)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [localMode])

  useEffect(() => {
    if (!isTauri) return
    let cancelled = false
    import('@tauri-apps/plugin-autostart')
      .then(({ isEnabled }) => isEnabled())
      .then((enabled) => { if (!cancelled) setLaunchAtLogin(enabled) })
      .catch(() => { if (!cancelled) setLaunchAtLogin(null) })
    return () => { cancelled = true }
  }, [])

  const policyEntry = entries.find((entry) => entry.path === POLICY_PATH && !entry.is_dir)
  const policyDocument = safeJSON<{ policies?: Record<string, SyncScope> }>(policyEntry?.content)
  const policies = policyDocument?.policies || {}
  const deviceAssetManifests = useMemo(() => readDeviceAssetManifests(entries), [entries])
  const assets = useMemo(
    () => buildLedgerAssets(entries, policies, devices, cloud, skillSync, runtimeMCPConfig, deviceAssetManifests, tx),
    [entries, devices, cloud, skillSync, runtimeMCPConfig, deviceAssetManifests, locale],
  )
  const filteredAssets = useMemo(() => {
    const normalized = query.trim().toLowerCase()
    return assets.filter((asset) => {
      if (typeFilter !== 'all' && asset.type !== typeFilter) return false
      if (!normalized) return true
      return [asset.name, asset.path, asset.originalPath, asset.source].some((value) => String(value || '').toLowerCase().includes(normalized))
    })
  }, [assets, query, typeFilter])
  const selected = assets.find((asset) => asset.id === selectedID) || filteredAssets[0] || assets[0]
  const contextAssets = contextAssetIDs.map((id) => assets.find((asset) => asset.id === id)).filter((asset): asset is LedgerAsset => !!asset)
  const selectableFilteredAssets = filteredAssets.filter((asset) => asset.type !== 'mcp' || asset.currentStatus === 'ready')
  const visibleContextAssets = selectableFilteredAssets.slice(0, 5)
  const attentionCount = assets.filter((asset) => ['warning', 'conflict', 'pending'].includes(asset.currentStatus)).length
  const readyCount = assets.filter((asset) => ['ready', 'hub'].includes(asset.currentStatus)).length
  const documentCount = assets.filter((asset) => asset.type === 'document').length
  const skillCount = assets.filter((asset) => asset.type === 'skill').length
  const mcpCount = assets.filter((asset) => asset.type === 'mcp').length
  const recentAssets = [...assets]
    .sort((left, right) => new Date(right.updatedAt || 0).getTime() - new Date(left.updatedAt || 0).getTime())
    .slice(0, 5)
  const currentDevice = devices?.devices.find((device) => device.current) || devices?.devices[0]
  const selectedDevice = devices?.devices.find((device) => device.id === selectedDeviceID) || currentDevice || devices?.devices[0]
  const selectedDeviceManifest = deviceAssetManifests.find((manifest) => manifest.device_id === selectedDevice?.id)
  const selectedDeviceReceiptCounts = (selectedDeviceManifest?.assets || []).reduce<Record<'document' | 'skill' | 'mcp', number>>((counts, receipt) => {
    counts[receipt.asset_type] = (counts[receipt.asset_type] || 0) + 1
    return counts
  }, { document: 0, skill: 0, mcp: 0 })

  useEffect(() => {
    if (!selected || selected.type !== 'document') {
      setReadStatus(null)
      return
    }
    let cancelled = false
    api.getLocalDocumentReadStatus(selected.path)
      .then((status) => { if (!cancelled) setReadStatus(status) })
      .catch(() => { if (!cancelled) setReadStatus(null) })
    return () => { cancelled = true }
  }, [selected?.id])

  useEffect(() => {
    if (selectedDevice?.current) setRenameValue(selectedDevice.name)
  }, [selectedDevice?.id, selectedDevice?.name])

  const copyText = async (value: string, success: string) => {
    if (!value) return
    await navigator.clipboard.writeText(value)
    setMessage(success)
    window.setTimeout(() => setMessage(''), 2200)
  }

  const toggleContextAsset = (asset: LedgerAsset) => {
    if (asset.type === 'mcp' && asset.currentStatus !== 'ready') {
      setMessage(tx('这个 MCP 尚未完成当前设备配置，不能加入上下文包。', 'This MCP is not configured on this device and cannot be added.'))
      return
    }
    setContextAssetIDs((current) => {
      if (current.includes(asset.id)) return current.filter((id) => id !== asset.id)
      if (current.length >= 5) {
        setMessage(tx('每个上下文包最多选择 5 项资料。', 'A context package can contain at most 5 assets.'))
        return current
      }
      return [...current, asset.id]
    })
  }

  const setFilteredContextSelection = (checked: boolean) => {
    const visibleIDs = new Set(filteredAssets.map((asset) => asset.id))
    if (!checked) {
      setContextAssetIDs((current) => current.filter((id) => !visibleIDs.has(id)))
      return
    }
    setContextAssetIDs(visibleContextAssets.map((asset) => asset.id))
    if (selectableFilteredAssets.length > 5) setMessage(tx('已选择当前列表前 5 项。', 'Selected the first 5 items in the current list.'))
  }

  const openContextPackage = async () => {
    if (contextAssets.length === 0) {
      setMessage(tx('请先选择 1-5 项资料。', 'Select 1-5 assets first.'))
      return
    }
    setContextOpen(true)
    setContextLoading(true)
    const documents = contextAssets.filter((asset) => asset.type === 'document')
    const results = await Promise.allSettled(documents.map((asset) => api.getLocalDocumentReadStatus(asset.path)))
    const statuses: Record<string, LocalDocumentReadStatusResponse> = {}
    results.forEach((result, index) => {
      if (result.status === 'fulfilled') statuses[documents[index].id] = result.value
    })
    setContextReadStatuses(statuses)
    setContextLoading(false)
  }

  const contextPrompt = useMemo(() => {
    if (contextAssets.length === 0) return ''
    const lines = [
      tx('# Vola Agent 上下文包', '# Vola Agent Context Package'),
      '',
      tx(`任务：${contextQuestion.trim() || '请先阅读以下资料，再根据我的后续问题回答。'}`, `Task: ${contextQuestion.trim() || 'Read the following sources before answering my next question.'}`),
      '',
      tx('## 资料', '## Sources'),
    ]
    contextAssets.forEach((asset, index) => {
      const status = contextReadStatuses[asset.id]
      const path = asset.type === 'document' ? documentReadPath(asset, status) : asset.path
      const sourceDevice = String(asset.metadata.source_device_id || asset.metadata.device_name || tx('未记录', 'not recorded'))
      const checksum = String(asset.metadata.checksum || asset.metadata.sha256 || tx('未记录', 'not recorded'))
      lines.push(
        '',
        `${index + 1}. ${asset.name}`,
        `   - ${tx('类型', 'Type')}: ${typeLabel(asset.type, tx)}`,
        `   - ${tx('同步范围', 'Sync scope')}: ${scopeLabel(asset.scope, tx)}`,
        `   - ${tx('当前设备状态', 'Device status')}: ${asset.currentLabel}`,
        `   - ${tx('读取路径', 'Read path')}: ${path}`,
      )
      if (asset.type === 'document') {
        lines.push(
          `   - ${tx('读取模式', 'Read mode')}: ${documentReadMode(status, tx)}`,
          `   - ${tx('原始来源', 'Original source')}: ${status?.original_path || asset.originalPath || tx('无', 'none')}`,
          `   - Hub: ${status?.hub_path || asset.hubPath || asset.path}`,
          `   - ${tx('来源设备', 'Source device')}: ${sourceDevice}`,
          `   - ${tx('登记 SHA-256', 'Recorded SHA-256')}: ${checksum}`,
        )
      } else if (asset.type === 'skill') {
        lines.push(`   - ${tx('要求', 'Instruction')}: ${tx('读取 SKILL.md 并遵守其中约束。', 'Read SKILL.md and follow its constraints.')}`)
      } else if (asset.type === 'mcp') {
        lines.push(`   - ${tx('要求', 'Instruction')}: ${tx('只使用当前设备已配置完成的连接。', 'Use only the connection configured on this device.')}`)
      }
    })
    lines.push(
      '',
      tx('## 使用规则', '## Rules'),
      tx('- 先读取资料，再回答；引用实际使用的路径。', '- Read the sources before answering and cite the paths actually used.'),
      tx('- 不要自行扩展到未列出的本机路径。', '- Do not expand to local paths not listed here.'),
      tx('- 不要修改原始文件，除非我明确确认。', '- Do not modify original files without my explicit confirmation.'),
      tx('- 资料冲突或缺失时停止并说明具体项目。', '- Stop and identify any missing or conflicting source.'),
    )
    return lines.join('\n')
  }, [contextAssets, contextQuestion, contextReadStatuses, locale])

  const saveScope = async (asset: LedgerAsset, scope: SyncScope) => {
    if (asset.type === 'memory') {
      setMessage(tx('Memory 当前沿用 Hub 整体同步，暂不支持单项范围。', 'Memory currently follows Hub-wide sync and does not support per-item scope.'))
      return
    }
    if (scope === 'team') {
      navigate('/team')
      return
    }
    const next = { ...policies, [asset.id]: scope }
    await api.writeTree(POLICY_PATH, {
      content: JSON.stringify({ version: 'vola.asset-policies/v1', policies: next }, null, 2) + '\n',
      mimeType: 'application/json',
      expectedChecksum: policyEntry?.checksum,
      metadata: {
        source: 'vola-device-ledger',
        asset_type: 'sync_policy',
        sync_channel: 'vola-cloud',
        exclude_from_git: true,
        portable_copy: true,
      },
    })
    setMessage(tx('同步范围已更新。', 'Sync scope updated.'))
    await load()
  }

  const runSync = async (direction: 'push' | 'pull') => {
    if (!cloud?.connected) {
      navigate('/settings/profile#cloud-account')
      return
    }
    setSyncBusy(direction)
    setError('')
    try {
      if (direction === 'push') {
        const result = await api.pushLocalCloud()
        setPullPreview(null)
        setMessage(result.warning || tx('本机 portable assets 已上传到 Hub。', 'Portable assets uploaded to the Hub.'))
      } else {
        if (!pullPreview) {
          const preview = await api.previewLocalCloudPull()
          setCloud(preview.status)
          setPullPreview(preview)
          return
        }
        const fingerprint = pullPreview.preview.fingerprint
        if (!fingerprint) throw new Error(tx('恢复预览缺少校验指纹，请重新预览。', 'The recovery preview has no fingerprint. Refresh the preview.'))
        const result = await api.pullLocalCloud({ confirmed: true, expected_fingerprint: fingerprint })
        const skipped = result.local_only_skipped?.total || 0
        setMessage(skipped > 0
          ? tx(`Hub 资产已获取，${skipped} 个“仅本机”历史副本未导入。`, `Hub assets downloaded; ${skipped} historical local-only copies were not imported.`)
          : tx('Hub 资产已获取到当前电脑。', 'Hub assets downloaded to this device.'))
        setPullPreview(null)
      }
      await load()
    } catch (err: any) {
      if (direction === 'pull') setPullPreview(null)
      setError(err?.message || tx('同步失败。', 'Sync failed.'))
    } finally {
      setSyncBusy('')
    }
  }

  const updateBackgroundSync = async (
    enabled: boolean,
    interval = backgroundSync?.interval_minutes || 15,
    autoPush = backgroundSync?.auto_push || false,
  ) => {
    setBackgroundBusy(true)
    setError('')
    try {
      const status = await api.updateLocalCloudBackground({ enabled, auto_push: enabled ? autoPush : false, interval_minutes: interval })
      setBackgroundSync(status)
      setMessage(enabled
        ? tx('后台同步检查已开启，Vola 隐藏到托盘后仍会继续检查。', 'Background sync checks are on and continue while Vola is hidden in the tray.')
        : tx('后台同步检查已关闭。', 'Background sync checks are off.'))
    } catch (err: any) {
      setError(err?.message || tx('后台同步设置保存失败。', 'Failed to save background sync settings.'))
    } finally {
      setBackgroundBusy(false)
    }
  }

  const checkBackgroundSyncNow = async () => {
    setBackgroundBusy(true)
    setError('')
    try {
      const status = await api.checkLocalCloudBackground()
      setBackgroundSync(status)
      setMessage(status.state === 'changes_available'
        ? tx('本机与 Hub 存在差异，请查看恢复预览后决定上传或获取。', 'This device differs from the Hub. Review recovery before choosing upload or download.')
        : tx('当前设备与 Hub 没有待恢复变化。', 'This device has no pending Hub changes.'))
    } catch (err: any) {
      setError(err?.message || tx('后台同步检查失败。', 'Background sync check failed.'))
    } finally {
      setBackgroundBusy(false)
    }
  }

  const updateLaunchAtLogin = async (enabled: boolean) => {
    if (!isTauri) return
    setLaunchAtLoginBusy(true)
    setError('')
    try {
      const { enable, disable, isEnabled } = await import('@tauri-apps/plugin-autostart')
      if (enabled) await enable()
      else await disable()
      setLaunchAtLogin(await isEnabled())
      setMessage(enabled
        ? tx('Vola 将在登录系统后隐藏启动并驻留托盘。', 'Vola will start hidden in the tray after system login.')
        : tx('Vola 已取消登录系统时启动。', 'Vola will no longer start at system login.'))
    } catch (err: any) {
      setError(err?.message || tx('开机启动设置失败。', 'Failed to update launch-at-login.'))
    } finally {
      setLaunchAtLoginBusy(false)
    }
  }

  const renameCurrentDevice = async () => {
    const value = renameValue.trim()
    if (!value || !selectedDevice?.current) return
    await api.renameLocalDevice(value)
    setMessage(tx('设备名称已更新。', 'Device name updated.'))
    await load()
  }

  const copyAgentPrompt = (asset: LedgerAsset) => {
    const path = asset.type === 'document' ? documentReadPath(asset, readStatus) : asset.path
    const sourceDevice = String(asset.metadata.source_device_id || asset.metadata.device_name || tx('未记录', 'Not recorded'))
    const checksum = String(asset.metadata.checksum || asset.metadata.sha256 || tx('未记录', 'Not recorded'))
    const readMode = asset.type === 'document' ? documentReadMode(readStatus, tx) : asset.currentLabel
    const prompt = asset.type === 'document'
      ? tx(
        `请读取 ${path}。当前读取模式：${readMode}；原始来源：${asset.originalPath || '无'}；Hub 路径：${asset.hubPath || asset.path}；来源设备：${sourceDevice}；登记内容校验：${checksum}。请引用实际读取来源后再回答，不要修改原始文件，除非我明确确认。`,
        `Read ${path}. Read mode: ${readMode}; original source: ${asset.originalPath || 'none'}; Hub path: ${asset.hubPath || asset.path}; source device: ${sourceDevice}; recorded checksum: ${checksum}. Cite the source actually read before answering. Do not modify the original file unless I explicitly confirm.`,
      )
      : asset.type === 'skill'
        ? tx(`请检查 Vola Skill ${asset.path} 是否已安装到当前 Agent，读取 SKILL.md 后按其中约束执行。`, `Check whether the Vola Skill ${asset.path} is installed for this Agent, then read SKILL.md and follow its constraints.`)
        : asset.type === 'mcp'
          ? tx(`请只使用当前设备已配置完成的 MCP “${asset.name}”。如果缺少路径或凭证，请停止并告诉我缺少什么。`, `Use the MCP “${asset.name}” only if it is fully configured on this device. Stop and report any missing path or credential.`)
          : tx(`请读取 Vola Hub 中的 ${asset.path}，引用来源后再使用。`, `Read ${asset.path} from Vola Hub and cite the source before using it.`)
    void copyText(prompt, tx('Agent Prompt 已复制。', 'Agent prompt copied.'))
  }

  const openAddFlow = (path: string) => {
    const separator = path.includes('?') ? '&' : '?'
    setAddOpen(false)
    setAddKind('')
    navigate(`${path}${separator}scope=${encodeURIComponent(addScope)}`)
  }

  const openAddDialog = (kind: '' | 'document' | 'skill' | 'mcp' = '') => {
    setAddKind(kind)
    setAddOpen(true)
  }

  const closeAddDialog = () => {
    setAddOpen(false)
    setAddKind('')
  }

  function renderAddDialog() {
    if (!addOpen) return null
    return (
      <div className="ledger-dialog-backdrop" onClick={closeAddDialog}>
        <section className="ledger-dialog ledger-add-dialog" role="dialog" aria-modal="true" aria-labelledby="add-dialog-title" onClick={(event) => event.stopPropagation()}>
          <div className="ledger-dialog-head"><div><span>{tx('添加资料', 'Add source')}</span><h3 id="add-dialog-title">{tx('这份资料在哪里使用？', 'Where should this source be available?')}</h3></div><button type="button" aria-label={tx('关闭', 'Close')} onClick={closeAddDialog}><X /></button></div>
          <div className="ledger-add-scope" role="group" aria-label={tx('同步范围', 'Sync scope')}>
            <button className={addScope === 'local_only' ? 'is-active' : ''} type="button" onClick={() => setAddScope('local_only')}><DesktopTower /><span><strong>{tx('仅本机', 'This device')}</strong><small>{tx('不上传到 Hub', 'Keep it on this device')}</small></span></button>
            <button className={addScope === 'personal_devices' ? 'is-active' : ''} type="button" onClick={() => setAddScope('personal_devices')}><Cloud /><span><strong>{tx('我的设备', 'My devices')}</strong><small>{tx('在我的电脑间使用', 'Use across my computers')}</small></span></button>
            <button className={addScope === 'team' ? 'is-active' : ''} type="button" onClick={() => setAddScope('team')}><Stack /><span><strong>{tx('团队共享', 'Team')}</strong><small>{tx('发布到当前团队空间', 'Publish to the active team')}</small></span></button>
          </div>
          <div className="ledger-add-types">
            {(!addKind || addKind === 'document') && (
            <button className="ledger-sync-choice" type="button" onClick={() => openAddFlow('/project-docs')}><span><FileText /><strong>{tx('项目 Markdown', 'Project Markdown')}</strong></span><small>{tx('选择明确的项目目录或 Markdown', 'Choose a specific project folder or Markdown source')}</small><ArrowRight /></button>
            )}
            {(!addKind || addKind === 'skill') && (
            <button className="ledger-sync-choice" type="button" onClick={() => openAddFlow('/import/skills?platform=local')}><span><Cube /><strong>{tx('导入 Skill', 'Import Skills')}</strong></span><small>{tx('上传完整的 Skills ZIP', 'Upload a complete Skills ZIP')}</small><ArrowRight /></button>
            )}
            {(!addKind || addKind === 'mcp') && (
            <button className="ledger-sync-choice" type="button" onClick={() => openAddFlow(addScope === 'team' ? '/team' : '/mcp-hub?add=1')}><span><PlugsConnected /><strong>{tx('添加 MCP 定义', 'Add an MCP definition')}</strong></span><small>{addScope === 'team' ? tx('进入团队空间发布 MCP', 'Publish MCP from the team workspace') : tx('定义可同步，路径和凭证留在设备', 'Definitions can sync; paths and credentials stay per device')}</small><ArrowRight /></button>
            )}
          </div>
        </section>
      </div>
    )
  }

  if (loading) return <div className="page-loading">{tx('正在读取设备和资产状态...', 'Loading devices and assets...')}</div>

  if (mode === 'overview') {
    const nextAction = assets.length === 0
      ? {
          title: tx('添加第一份项目资料', 'Add your first project source'),
          detail: tx('选择一份不适合进入项目 Git 的 Markdown；Vola 不会修改原文件。', 'Choose Markdown that should stay outside project Git. Vola will not modify the source file.'),
          label: tx('添加项目资料', 'Add project source'),
          action: () => openAddDialog('document'),
          tone: 'neutral',
        }
      : attentionCount > 0
      ? {
          title: tx(`${attentionCount} 项需要处理`, `${attentionCount} items need attention`),
          detail: tx('检查待安装 Skill、目录冲突或 MCP 的路径和凭证。', 'Review pending Skill installs, folder conflicts, or MCP paths and credentials.'),
          label: tx('查看待处理项', 'Review items'),
          action: () => navigate('/library'),
          tone: 'attention',
        }
      : !cloud?.connected && localMode
        ? {
            title: tx('当前资料只在这台电脑', 'Sources are available on this device only'),
            detail: tx('连接 Hub 后，选择“我的设备”的资料可以在其他电脑使用。', 'Connect the Hub to use sources marked My devices on your other computers.'),
            label: tx('连接 Hub', 'Connect Hub'),
            action: () => navigate('/settings/profile#cloud-account'),
            tone: 'neutral',
          }
        : {
            title: tx(`${readyCount} 项资料可用`, `${readyCount} sources are available`),
            detail: tx('当前没有必须处理的设备配置。', 'No device setup needs attention right now.'),
            label: tx('打开资料库', 'Open library'),
            action: () => navigate('/library'),
            tone: 'ready',
          }
    const nextActionIcon = assets.length === 0
      ? <FileText />
      : attentionCount > 0
        ? <WarningCircle />
        : <CheckCircle />

    return (
      <div className="workspace-home">
        <header className="workspace-page-header">
          <div>
            <span className="workspace-page-kicker">Vola Hub</span>
            <h2>{tx('总览', 'Overview')}</h2>
            <p>{tx('查看资料在当前电脑和其他设备是否可用。', 'See which sources are available on this computer and your other devices.')}</p>
          </div>
          <div className="workspace-page-actions">
            <button className="workspace-icon-button" type="button" aria-label={tx('同步', 'Sync')} title={tx('同步', 'Sync')} onClick={() => setSyncOpen(true)}><ArrowsClockwise /></button>
            <button className="workspace-primary-button" type="button" onClick={() => openAddDialog()}><Plus />{tx('添加资料', 'Add source')}</button>
          </div>
        </header>

        {message && <div className="ledger-inline-message is-success">{message}</div>}
        {error && <div className="ledger-inline-message is-error">{error}</div>}

        <section className={`workspace-next-action is-${nextAction.tone}`}>
          <span className="workspace-next-icon">{nextActionIcon}</span>
          <div><span>{tx('下一步', 'Next')}</span><strong>{nextAction.title}</strong><p>{nextAction.detail}</p></div>
          <button type="button" onClick={nextAction.action}>{nextAction.label}<ArrowRight /></button>
        </section>

        <section className="workspace-quick-add" aria-label={tx('添加资料', 'Add source')}>
          <button type="button" onClick={() => openAddDialog('document')}><FileText /><span><strong>{tx('项目资料', 'Project source')}</strong><small>Markdown</small></span><ArrowRight /></button>
          <button type="button" onClick={() => openAddDialog('skill')}><Cube /><span><strong>Skill</strong><small>{tx('导入或新建', 'Import or create')}</small></span><ArrowRight /></button>
          <button type="button" onClick={() => openAddDialog('mcp')}><PlugsConnected /><span><strong>{tx('连接', 'Connection')}</strong><small>MCP</small></span><ArrowRight /></button>
        </section>

        <div className="workspace-overview-grid">
          <section className="workspace-assets-summary">
            <div className="workspace-section-head"><div><h3>{tx('资料', 'Library')}</h3><p>{tx('来源明确、可交给 Agent 的资产。', 'Provenanced assets ready for local Agents.')}</p></div><button type="button" onClick={() => navigate('/library')}>{tx('查看全部', 'View all')}<ArrowRight /></button></div>
            <div className="workspace-count-strip">
              <button type="button" onClick={() => navigate('/library')}><strong>{documentCount}</strong><span>{tx('文档', 'Documents')}</span></button>
              <button type="button" onClick={() => navigate('/skills')}><strong>{skillCount}</strong><span>Skills</span></button>
              <button type="button" onClick={() => navigate('/mcp-hub')}><strong>{mcpCount}</strong><span>MCP</span></button>
              <button type="button" onClick={() => navigate('/library')}><strong>{attentionCount}</strong><span>{tx('待处理', 'Attention')}</span></button>
            </div>
            <div className="workspace-recent-list">
              {recentAssets.length > 0 ? recentAssets.map((asset) => (
                <button key={asset.id} type="button" onClick={() => navigate(asset.type === 'skill' ? '/skills' : asset.type === 'mcp' ? '/mcp-hub' : '/library')}>
                  <span className={`ledger-table-icon is-${asset.type}`}><AssetIcon type={asset.type} /></span>
                  <span><strong>{asset.name}</strong><small>{asset.source}</small></span>
                  <span className="workspace-recent-status"><StatusDot status={asset.currentStatus} />{asset.currentLabel}</span>
                  <ArrowRight />
                </button>
              )) : <div className="workspace-empty-list"><FolderOpen /><span><strong>{tx('还没有资料', 'No sources yet')}</strong><small>{tx('添加一份不适合进入项目 Git 的 Markdown。', 'Add Markdown that should stay outside project Git.')}</small></span></div>}
            </div>
          </section>

          <aside className="workspace-device-summary">
            <div className="workspace-section-head"><div><h3>{tx('当前电脑', 'This computer')}</h3><p>{currentDevice?.name || platformLabel(currentDevice?.platform)}</p></div>{localMode && <button type="button" onClick={() => navigate('/devices')}>{tx('设备', 'Devices')}<ArrowRight /></button>}</div>
            <dl>
              <div><dt>{tx('资料总数', 'Total sources')}</dt><dd>{assets.length}</dd></div>
              <div><dt>Vola Hub</dt><dd className={cloud?.connected ? 'is-ready' : 'is-muted'}>{cloud?.connected ? tx('已连接', 'Connected') : tx('未连接', 'Not connected')}</dd></div>
              <div><dt>{tx('设备', 'Devices')}</dt><dd>{devices?.devices.length || 1}</dd></div>
              <div><dt>{tx('最近上传', 'Last upload')}</dt><dd>{formatTime(currentDevice?.last_push_at, locale, tx)}</dd></div>
            </dl>
            <button className="workspace-device-action" type="button" onClick={() => setSyncOpen(true)}><ArrowsClockwise />{tx('查看同步状态', 'Review sync status')}</button>
          </aside>
        </div>

        {syncOpen && renderSyncDialog()}
        {renderAddDialog()}
      </div>
    )
  }

  if (mode === 'devices') {
    return (
      <div className="ledger-page ledger-device-page">
        <header className="ledger-page-header">
          <div>
            <span className="ledger-eyebrow">Vola Hub</span>
            <h2>{tx('设备', 'Devices')}</h2>
            <p>{tx('查看每台电脑最后一次活动、Hub 状态和需要恢复的配置。', 'Review each computer, its Hub activity, and setup that still needs recovery.')}</p>
          </div>
          <button className="ledger-primary-button" type="button" onClick={() => setSyncOpen(true)}>
            <ArrowsClockwise />
            {tx('同步当前设备', 'Sync this device')}
          </button>
        </header>
        {message && <div className="ledger-inline-message is-success">{message}</div>}
        {error && <div className="ledger-inline-message is-error">{error}</div>}
        <div className="ledger-device-layout">
          <section className="ledger-device-list" aria-label={tx('设备列表', 'Device list')}>
            <div className="ledger-list-heading">
              <span>{tx('我的设备', 'My devices')}</span>
              <small>{devices?.devices.length || 0}</small>
            </div>
            {(devices?.devices || []).map((device) => (
              <button
                key={device.id}
                className={`ledger-device-row ${selectedDevice?.id === device.id ? 'is-selected' : ''}`}
                type="button"
                onClick={() => setSelectedDeviceID(device.id)}
              >
                <span className="ledger-device-icon"><DesktopTower weight="duotone" /></span>
                <span className="ledger-device-copy">
                  <strong>{device.name}</strong>
                  <small>{platformLabel(device.platform)} {device.architecture || ''}</small>
                </span>
                <span className={`ledger-device-state ${device.last_error ? 'is-error' : 'is-ready'}`}>
                  {device.current ? tx('当前设备', 'Current') : formatTime(device.last_seen_at, locale, tx)}
                </span>
              </button>
            ))}
          </section>
          <aside className="ledger-inspector ledger-device-inspector">
            {selectedDevice ? (
              <>
                <div className="ledger-inspector-title">
                  <span className="ledger-asset-icon is-device"><DesktopTower weight="duotone" /></span>
                  <div>
                    <span>{selectedDevice.current ? tx('当前设备', 'Current device') : tx('已登记设备', 'Registered device')}</span>
                    <h3>{selectedDevice.name}</h3>
                    <p>{platformLabel(selectedDevice.platform)} / {selectedDevice.architecture || tx('未知架构', 'Unknown architecture')}</p>
                  </div>
                </div>
                {selectedDevice.current && (
                  <div className="ledger-form-row">
                    <label htmlFor="device-name">{tx('设备名称', 'Device name')}</label>
                    <div>
                      <input id="device-name" value={renameValue} onChange={(event) => setRenameValue(event.target.value)} />
                      <button type="button" onClick={() => { void renameCurrentDevice() }}>{tx('保存', 'Save')}</button>
                    </div>
                  </div>
                )}
                <div className="ledger-detail-section">
                  <h4>{tx('活动记录', 'Activity')}</h4>
                  <dl className="ledger-detail-list">
                    <div><dt>{tx('最近活动', 'Last seen')}</dt><dd>{formatTime(selectedDevice.last_seen_at, locale, tx)}</dd></div>
                    <div><dt>{tx('最近上传', 'Last upload')}</dt><dd>{formatTime(selectedDevice.last_push_at, locale, tx)}</dd></div>
                    <div><dt>{tx('最近获取', 'Last download')}</dt><dd>{formatTime(selectedDevice.last_pull_at, locale, tx)}</dd></div>
                    {selectedDevice.current && <div><dt>{tx('后台检查', 'Background check')}</dt><dd>{backgroundSyncStateLabel(backgroundSync, tx)}</dd></div>}
                    {selectedDevice.current && backgroundSync?.last_checked_at && <div><dt>{tx('最近检查', 'Last check')}</dt><dd>{formatTime(backgroundSync.last_checked_at, locale, tx)}</dd></div>}
                  </dl>
                </div>
                <div className="ledger-detail-section">
                  <h4>{tx('资产回执', 'Asset receipt')}</h4>
                  {selectedDeviceManifest ? (
                    <dl className="ledger-detail-list">
                      <div><dt>{tx('回执时间', 'Receipt time')}</dt><dd>{formatTime(selectedDeviceManifest.generated_at, locale, tx)}</dd></div>
                      <div><dt>{tx('文档副本', 'Document copies')}</dt><dd>{selectedDeviceReceiptCounts.document}</dd></div>
                      <div><dt>Skill bundles</dt><dd>{selectedDeviceReceiptCounts.skill}</dd></div>
                      <div><dt>{tx('MCP 定义', 'MCP definitions')}</dt><dd>{selectedDeviceReceiptCounts.mcp}</dd></div>
                    </dl>
                  ) : (
                    <p className="ledger-policy-note">{tx('这台设备还没有提交资产回执，不能判断逐项可用状态。', 'This device has not submitted an asset receipt, so per-asset availability is unknown.')}</p>
                  )}
                </div>
                <div className="ledger-detail-section">
                  <h4>{tx('本机能力', 'Device capabilities')}</h4>
                  <div className="ledger-capability-list">
                    {(selectedDevice.capabilities || []).map((capability) => <span key={capability}><CheckCircle />{capability}</span>)}
                  </div>
                </div>
                {selectedDevice.last_error && <div className="ledger-warning-box"><WarningCircle />{selectedDevice.last_error}</div>}
                <div className="ledger-inspector-actions">
                  <button type="button" onClick={() => setSyncOpen(true)}><ArrowsClockwise />{tx('同步', 'Sync')}</button>
                  <button type="button" onClick={() => navigate('/sync-backup')}><HardDrives />{tx('恢复与备份', 'Restore & backup')}</button>
                </div>
              </>
            ) : (
              <div className="ledger-empty-inspector">{tx('同步一次后，其他电脑会出现在这里。', 'Other computers appear here after a sync.')}</div>
            )}
          </aside>
        </div>
        {syncOpen && renderSyncDialog()}
      </div>
    )
  }

  function renderSyncDialog() {
    const previewSummary = pullPreview?.preview.summary || {}
    const previewSkipped = pullPreview?.local_only_skipped?.total || 0
    return (
      <div className="ledger-dialog-backdrop" onClick={() => { setSyncOpen(false); setPullPreview(null) }}>
        <section className="ledger-dialog" role="dialog" aria-modal="true" aria-labelledby="sync-dialog-title" onClick={(event) => event.stopPropagation()}>
          <div className="ledger-dialog-head">
            <div><span>Vola Hub</span><h3 id="sync-dialog-title">{tx('同步当前设备', 'Sync this device')}</h3></div>
            <button type="button" aria-label={tx('关闭', 'Close')} onClick={() => { setSyncOpen(false); setPullPreview(null) }}><X /></button>
          </div>
          {cloud?.connected ? (
            <>
              <p className="ledger-dialog-note">{tx('当前使用 merge transport。存在本机与云端同时修改时，请分别检查来源和版本，不会执行无提示的后台覆盖。', 'The current transport uses merge mode. Review source and version when both sides changed; Vola does not silently overwrite in the background.')}</p>
              <div className="ledger-background-sync">
                <div className="ledger-background-sync-title">
                  <span>
                    <strong>{tx('后台同步检查', 'Background sync checks')}</strong>
                    <small>{tx('托盘驻留期间比较本机与 Hub，写入任一侧前仍需确认', 'Compares this device with the Hub while in the tray; writes still require confirmation')}</small>
                  </span>
                  <label className="ledger-switch">
                    <input
                      type="checkbox"
                      checked={!!backgroundSync?.enabled}
                      disabled={backgroundBusy}
                      onChange={(event) => { void updateBackgroundSync(event.target.checked) }}
                    />
                    <span aria-hidden="true" />
                  </label>
                </div>
                <div className="ledger-background-sync-controls">
                  <select
                    aria-label={tx('检查间隔', 'Check interval')}
                    value={backgroundSync?.interval_minutes || 15}
                    disabled={backgroundBusy || !backgroundSync?.enabled}
                    onChange={(event) => { void updateBackgroundSync(true, Number(event.target.value)) }}
                  >
                    <option value={5}>{tx('每 5 分钟', 'Every 5 minutes')}</option>
                    <option value={15}>{tx('每 15 分钟', 'Every 15 minutes')}</option>
                    <option value={30}>{tx('每 30 分钟', 'Every 30 minutes')}</option>
                    <option value={60}>{tx('每小时', 'Hourly')}</option>
                  </select>
                  <button type="button" disabled={backgroundBusy} onClick={() => { void checkBackgroundSyncNow() }}>
                    <ArrowsClockwise />{backgroundBusy ? tx('检查中...', 'Checking...') : tx('立即检查', 'Check now')}
                  </button>
                </div>
                {isTauri && (
                  <div className="ledger-launch-login-row">
                    <span>
                      <strong>{tx('登录系统时启动', 'Launch at login')}</strong>
                      <small>{tx('隐藏启动到托盘，继续后台检查', 'Starts hidden in the tray and continues background checks')}</small>
                    </span>
                    <label className="ledger-switch">
                      <input
                        type="checkbox"
                        checked={!!launchAtLogin}
                        disabled={launchAtLoginBusy || launchAtLogin === null}
                        onChange={(event) => { void updateLaunchAtLogin(event.target.checked) }}
                      />
                      <span aria-hidden="true" />
                    </label>
                  </div>
                )}
                <div className="ledger-launch-login-row">
                  <span>
                    <strong>{tx('安全自动上传', 'Safe automatic upload')}</strong>
                    <small>{backgroundSync?.baseline_ready
                      ? tx('仅在 Hub 未变化且只有本机变化时上传', 'Uploads only when the Hub is unchanged and only this device changed')
                      : tx('完成一次确认上传或恢复后才能开启', 'Complete one confirmed upload or recovery first')}</small>
                  </span>
                  <label className="ledger-switch">
                    <input
                      type="checkbox"
                      checked={!!backgroundSync?.auto_push}
                      disabled={backgroundBusy || !backgroundSync?.enabled || !backgroundSync?.baseline_ready}
                      onChange={(event) => { void updateBackgroundSync(true, backgroundSync?.interval_minutes || 15, event.target.checked) }}
                    />
                    <span aria-hidden="true" />
                  </label>
                </div>
                {backgroundSync?.state === 'changes_available' && (
                  <p className="is-attention">
                    {backgroundSyncDirectionLabel(backgroundSync, tx)}<br />
                    {tx(
                      `差异：新增 ${backgroundSync.pending_summary.create || 0}、更新 ${backgroundSync.pending_summary.update || 0}、删除 ${backgroundSync.pending_summary.delete || 0}。`,
                      `Difference: ${backgroundSync.pending_summary.create || 0} create, ${backgroundSync.pending_summary.update || 0} update, ${backgroundSync.pending_summary.delete || 0} delete.`,
                    )}
                  </p>
                )}
                {backgroundSync?.state === 'current' && <p>{backgroundSync.last_auto_push_at
                  ? tx(`最近自动上传 ${formatTime(backgroundSync.last_auto_push_at, locale, tx)}`, `Last automatic upload ${formatTime(backgroundSync.last_auto_push_at, locale, tx)}`)
                  : tx(`最近检查 ${formatTime(backgroundSync.last_checked_at, locale, tx)}`, `Last checked ${formatTime(backgroundSync.last_checked_at, locale, tx)}`)}</p>}
                {backgroundSync?.last_error && <p className="is-error">{backgroundSync.last_error}<br />{tx(
                  `下次重试 ${formatTime(backgroundSync.next_check_at, locale, tx)}`,
                  `Next retry ${formatTime(backgroundSync.next_check_at, locale, tx)}`,
                )}</p>}
              </div>
              {!pullPreview ? (
                <button className="ledger-sync-choice" type="button" disabled={!!syncBusy} onClick={() => { void runSync('pull') }}>
                  <span><DownloadSimple /><strong>{syncBusy === 'pull' ? tx('正在读取差异...', 'Reading changes...') : tx('预览从 Hub 获取', 'Preview Hub download')}</strong></span>
                  <small>{tx('只读取差异，不会修改本机资料', 'Reads changes without modifying local data')}</small>
                  <ArrowRight />
                </button>
              ) : (
                <div className="ledger-sync-preview">
                  <div className="ledger-sync-preview-head">
                    <strong>{tx('本次恢复会影响', 'Recovery impact')}</strong>
                    <button type="button" disabled={!!syncBusy} onClick={() => setPullPreview(null)}>{tx('重新预览', 'Refresh')}</button>
                  </div>
                  <dl>
                    <div><dt>{tx('新增', 'Create')}</dt><dd>{previewSummary.create || 0}</dd></div>
                    <div><dt>{tx('更新', 'Update')}</dt><dd>{previewSummary.update || 0}</dd></div>
                    <div className={(previewSummary.delete || 0) > 0 ? 'is-warning' : ''}><dt>{tx('删除', 'Delete')}</dt><dd>{previewSummary.delete || 0}</dd></div>
                    <div><dt>{tx('不变', 'Unchanged')}</dt><dd>{previewSummary.skip || 0}</dd></div>
                    <div className={(previewSummary.conflict || 0) > 0 ? 'is-warning' : ''}><dt>{tx('冲突', 'Conflict')}</dt><dd>{previewSummary.conflict || 0}</dd></div>
                  </dl>
                  {previewSkipped > 0 && <p>{tx(`${previewSkipped} 个“仅本机”历史副本会被同步策略跳过。`, `${previewSkipped} historical local-only copies will be skipped by sync policy.`)}</p>}
                  <button className="ledger-confirm-pull" type="button" disabled={!!syncBusy} onClick={() => { void runSync('pull') }}>
                    <DownloadSimple />{syncBusy === 'pull' ? tx('正在恢复...', 'Restoring...') : tx('确认恢复到本机', 'Confirm recovery')}
                  </button>
                </div>
              )}
              <button className="ledger-sync-choice" type="button" disabled={!!syncBusy || !!pullPreview} onClick={() => { void runSync('push') }}>
                <span><UploadSimple /><strong>{tx('上传本机资产', 'Upload local assets')}</strong></span>
                <small>{tx('上传前会生成不含凭证值的 MCP portable definition', 'Creates a credential-free MCP portable definition before upload')}</small>
                <ArrowRight />
              </button>
            </>
          ) : (
            <div className="ledger-cloud-empty">
              <Cloud weight="duotone" />
              <strong>{tx('尚未连接 Vola Hub', 'Vola Hub is not connected')}</strong>
              <p>{tx('连接同一云账号后，portable assets 才能在多台电脑间使用。', 'Connect the same cloud account to use portable assets across computers.')}</p>
              <button className="ledger-primary-button" type="button" onClick={() => navigate('/settings/profile#cloud-account')}>{tx('连接云账号', 'Connect cloud account')}</button>
            </div>
          )}
        </section>
      </div>
    )
  }

  return (
    <div className="ledger-page">
      <header className="ledger-page-header">
        <div>
          <span className="ledger-eyebrow">{mode === 'library' ? tx('私有资产', 'Private assets') : tx('设备台账', 'Device ledger')}</span>
          <h2>{mode === 'library' ? tx('资料库', 'Library') : tx('我的设备资料', 'My device assets')}</h2>
          <p>{mode === 'library'
            ? tx('统一查看 Markdown、Skill、MCP 和 Memory 的来源与使用范围。', 'Review the source and availability of Markdown, Skills, MCP, and Memory.')
            : tx('确认哪些资料能在当前电脑使用，哪些仍需要路径、安装或凭证。', 'See what is usable on this computer and what still needs a path, install, or credential.')}</p>
        </div>
        <div className="ledger-header-actions">
          <button className="ledger-icon-button" type="button" aria-label={tx('同步', 'Sync')} title={tx('同步', 'Sync')} onClick={() => setSyncOpen(true)}><ArrowsClockwise /></button>
          <button className="ledger-context-button" type="button" disabled={contextAssets.length === 0} onClick={() => { void openContextPackage() }}><Stack />{contextAssets.length > 0 ? tx(`上下文包 ${contextAssets.length}`, `Context package ${contextAssets.length}`) : tx('上下文包', 'Context package')}</button>
          <button className="ledger-primary-button" type="button" onClick={() => openAddDialog()}><Plus />{tx('添加资料', 'Add source')}</button>
        </div>
      </header>

      {message && <div className="ledger-inline-message is-success">{message}</div>}
      {error && <div className="ledger-inline-message is-error">{error}</div>}

      <div className="ledger-device-strip">
        <span><DesktopTower weight="duotone" /><strong>{currentDevice?.name || tx('当前电脑', 'This computer')}</strong></span>
        <span className={cloud?.connected ? 'is-ready' : 'is-muted'}><Cloud />{cloud?.connected ? tx('Hub 已连接', 'Hub connected') : tx('仅本机', 'Local only')}</span>
        <span><HardDrives />{tx(`${devices?.devices.length || 1} 台设备`, `${devices?.devices.length || 1} devices`)}</span>
        <span>{tx('最近上传', 'Last upload')} {formatTime(currentDevice?.last_push_at, locale, tx)}</span>
      </div>

      {attentionCount > 0 && (
        <button className="ledger-attention-row" type="button" onClick={() => setTypeFilter('all')}>
          <WarningCircle weight="fill" />
          <strong>{tx(`${attentionCount} 项需要处理`, `${attentionCount} items need attention`)}</strong>
          <span>{tx('包括待安装 Skill、缺少路径或凭证的资料。', 'Includes pending Skill installs and assets missing paths or credentials.')}</span>
          <ArrowRight />
        </button>
      )}

      <div className="ledger-toolbar">
        <label className="ledger-search">
          <MagnifyingGlass />
          <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={tx('搜索名称、路径或来源', 'Search name, path, or source')} />
        </label>
        <div className="ledger-segments" role="group" aria-label={tx('资产类型', 'Asset type')}>
          {(['all', 'document', 'skill', 'mcp', 'memory'] as const).map((type) => (
            <button key={type} className={typeFilter === type ? 'is-active' : ''} type="button" onClick={() => setTypeFilter(type)}>
              {type === 'all' ? tx('全部', 'All') : typeLabel(type, tx)}
            </button>
          ))}
        </div>
      </div>

      <div className="ledger-workspace">
        <section className="ledger-table-wrap">
          <table className="ledger-table">
            <thead><tr><th className="ledger-selection-cell"><input type="checkbox" aria-label={tx('选择当前列表前五项', 'Select the first five visible assets')} checked={visibleContextAssets.length > 0 && visibleContextAssets.every((asset) => contextAssetIDs.includes(asset.id))} onChange={(event) => setFilteredContextSelection(event.target.checked)} /></th><th>{tx('名称', 'Name')}</th><th>{tx('类型', 'Type')}</th><th>{tx('范围', 'Scope')}</th><th>{tx('当前设备', 'This device')}</th><th>{tx('其他设备', 'Other devices')}</th><th>{tx('来源', 'Source')}</th></tr></thead>
            <tbody>
              {filteredAssets.map((asset) => (
                <tr
                  key={asset.id}
                  className={`${selected?.id === asset.id ? 'is-selected' : ''} ${contextAssetIDs.includes(asset.id) ? 'is-context-selected' : ''}`.trim()}
                  tabIndex={0}
                  aria-selected={selected?.id === asset.id}
                  onClick={() => setSelectedID(asset.id)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter' || event.key === ' ') {
                      event.preventDefault()
                      setSelectedID(asset.id)
                    }
                  }}
                >
                  <td className="ledger-selection-cell" onClick={(event) => event.stopPropagation()}><input type="checkbox" aria-label={tx(`选择 ${asset.name}`, `Select ${asset.name}`)} checked={contextAssetIDs.includes(asset.id)} disabled={asset.type === 'mcp' && asset.currentStatus !== 'ready'} onChange={() => toggleContextAsset(asset)} /></td>
                  <td><span className={`ledger-table-icon is-${asset.type}`}><AssetIcon type={asset.type} /></span><span><strong>{asset.name}</strong><small>{asset.path}</small></span></td>
                  <td>{typeLabel(asset.type, tx)}</td>
                  <td><span className={`ledger-scope is-${asset.scope}`}>{scopeLabel(asset.scope, tx)}</span></td>
                  <td><span className="ledger-status"><StatusDot status={asset.currentStatus} />{asset.currentLabel}</span></td>
                  <td>{asset.otherLabel}</td>
                  <td>{asset.source}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {filteredAssets.length === 0 && <div className="ledger-empty-table"><FolderOpen weight="duotone" /><strong>{tx('没有匹配的资料', 'No matching assets')}</strong><span>{tx('修改搜索条件，或添加一份本机资料。', 'Change the filters or add a local source.')}</span></div>}
        </section>

        <aside className="ledger-inspector">
          {selected ? (
            <>
              <div className="ledger-inspector-title">
                <span className={`ledger-asset-icon is-${selected.type}`}><AssetIcon type={selected.type} /></span>
                <div><span>{typeLabel(selected.type, tx)}</span><h3>{selected.name}</h3><p>{selected.source}</p></div>
              </div>
              <div className="ledger-inspector-actions">
                <button type="button" onClick={() => { void copyText(selected.type === 'document' ? documentReadPath(selected, readStatus) : selected.path, tx('路径已复制。', 'Path copied.')) }}><Copy />{tx('复制路径', 'Copy path')}</button>
                <button
                  type="button"
                  onClick={() => copyAgentPrompt(selected)}
                  disabled={selected.type === 'mcp' && selected.currentStatus !== 'ready'}
                  title={selected.type === 'mcp' && selected.currentStatus !== 'ready' ? tx('完成当前设备的路径和凭证配置后才能交给 Agent', 'Configure this device before using the MCP with an Agent') : undefined}
                ><ShieldCheck />{selected.type === 'mcp' && selected.currentStatus !== 'ready' ? tx('MCP 待配置', 'MCP needs setup') : tx('交给 Agent', 'Use with Agent')}</button>
              </div>
              <div className="ledger-detail-section">
                <h4>{tx('来源链', 'Provenance')}</h4>
                <div className="ledger-provenance">
                  <div className={readStatus?.original_exists ? 'is-ready' : selected.originalPath ? 'is-warning' : 'is-muted'}><span><Path /></span><p><strong>{tx('原始来源', 'Original source')}</strong><code>{readStatus?.original_path || selected.originalPath || tx('由 Vola Hub 管理', 'Managed by Vola Hub')}</code></p></div>
                  <ArrowRight />
                  <div className="is-ready"><span><Cloud /></span><p><strong>Vola Hub</strong><code>{readStatus?.hub_path || selected.hubPath || selected.path}</code></p></div>
                  <ArrowRight />
                  <div className={selected.currentStatus === 'warning' || selected.currentStatus === 'conflict' ? 'is-warning' : 'is-ready'}><span><DesktopTower /></span><p><strong>{currentDevice?.name || tx('当前设备', 'This device')}</strong><code>{selected.type === 'document' ? documentReadMode(readStatus, tx) : selected.currentLabel}</code></p></div>
                </div>
                {readStatus?.message && <p className="ledger-source-note">{readStatus.message}</p>}
              </div>
              <div className="ledger-detail-section">
                <h4>{tx('同步范围', 'Sync scope')}</h4>
                {selected.type === 'memory' ? (
                  <p className="ledger-policy-note">{tx('随 Hub Memory 整体同步', 'Included in Hub-wide Memory sync')}</p>
                ) : (
                  <div className="ledger-policy-control">
                    <button className={selected.scope === 'local_only' ? 'is-active' : ''} type="button" onClick={() => { void saveScope(selected, 'local_only') }}>{tx('仅本机', 'This device')}</button>
                    <button className={selected.scope === 'personal_devices' ? 'is-active' : ''} type="button" onClick={() => { void saveScope(selected, 'personal_devices') }}>{tx('我的设备', 'My devices')}</button>
                    <button className={selected.scope === 'team' ? 'is-active' : ''} type="button" onClick={() => { void saveScope(selected, 'team') }}>{tx('团队共享', 'Team')}</button>
                  </div>
                )}
              </div>
              {selected.type === 'mcp' && (
                <div className="ledger-detail-section">
                  <h4>{tx('设备安全边界', 'Per-device security')}</h4>
                  <div className="ledger-security-list">
                    <span><Key />{selected.envKeys?.length ? tx(`${selected.envKeys.length} 个环境变量只保留名称`, `${selected.envKeys.length} environment variable names only`) : tx('没有环境变量凭证', 'No environment credentials')}</span>
                    <span><Path />{selected.pathBindings?.length ? tx(`${selected.pathBindings.length} 个路径需要重新绑定`, `${selected.pathBindings.length} paths need rebinding`) : tx('没有已识别的绝对路径', 'No absolute path detected')}</span>
                  </div>
                </div>
              )}
              <div className="ledger-detail-section">
                <h4>{tx('状态', 'Status')}</h4>
                <dl className="ledger-detail-list">
                  <div><dt>{tx('当前设备', 'This device')}</dt><dd><StatusDot status={selected.currentStatus} />{selected.currentLabel}</dd></div>
                  <div><dt>{tx('其他设备', 'Other devices')}</dt><dd>{selected.otherLabel}</dd></div>
                  <div><dt>{tx('来源设备', 'Source device')}</dt><dd>{String(selected.metadata.source_device_id || selected.metadata.device_name || tx('未记录', 'Not recorded'))}</dd></div>
                  {selected.metadata.checksum && <div><dt>{tx('登记校验', 'Recorded checksum')}</dt><dd><code>{String(selected.metadata.checksum)}</code></dd></div>}
                  <div><dt>{tx('最近更新', 'Last updated')}</dt><dd>{formatTime(selected.updatedAt, locale, tx)}</dd></div>
                  <div><dt>{tx('Git', 'Git')}</dt><dd>{selected.type === 'document' ? tx('portable copy 不进入 Git', 'Portable copy excluded from Git') : tx('由资产策略管理', 'Managed by asset policy')}</dd></div>
                </dl>
              </div>
              <div className="ledger-footer-actions">
                <button type="button" onClick={() => navigate(selected.type === 'skill' ? '/skills' : selected.type === 'mcp' ? '/mcp-hub' : selected.type === 'document' ? '/project-docs' : '/memory')}>{tx('打开管理页', 'Open manager')}<ArrowRight /></button>
                <button type="button" onClick={() => setSyncOpen(true)}>{tx('同步到设备', 'Sync to devices')}<ArrowsClockwise /></button>
              </div>
            </>
          ) : (
            <div className="ledger-empty-inspector">{tx('选择一项资料查看来源和设备状态。', 'Select an asset to inspect its source and device status.')}</div>
          )}
        </aside>
      </div>

      {syncOpen && renderSyncDialog()}
      {contextOpen && (
        <div className="ledger-dialog-backdrop" onClick={() => setContextOpen(false)}>
          <section className="ledger-dialog ledger-context-dialog" role="dialog" aria-modal="true" aria-labelledby="context-dialog-title" onClick={(event) => event.stopPropagation()}>
            <div className="ledger-dialog-head"><div><span>{tx('交给本机 Agent', 'Use with local Agent')}</span><h3 id="context-dialog-title">{tx('预览上下文包', 'Preview context package')}</h3></div><button type="button" aria-label={tx('关闭', 'Close')} onClick={() => setContextOpen(false)}><X /></button></div>
            <div className="ledger-context-summary"><Stack /><span><strong>{tx(`${contextAssets.length} 项资料`, `${contextAssets.length} assets`)}</strong><small>{contextAssets.length < 3 ? tx('建议再选择几项关键资料，最多 5 项。', 'Consider selecting 3-5 key assets.') : tx('已按来源和当前设备状态生成。', 'Built from provenance and current-device status.')}</small></span></div>
            <label className="ledger-context-question" htmlFor="context-question"><span>{tx('这次要解决什么问题？', 'What should the Agent answer?')}</span><input id="context-question" maxLength={1000} value={contextQuestion} onChange={(event) => setContextQuestion(event.target.value)} placeholder={tx('可选：写下问题或任务', 'Optional: enter a question or task')} /></label>
            <div className="ledger-context-assets">
              {contextAssets.map((asset) => (
                <div key={asset.id}><span className={`ledger-table-icon is-${asset.type}`}><AssetIcon type={asset.type} /></span><p><strong>{asset.name}</strong><small>{asset.type === 'document' ? documentReadPath(asset, contextReadStatuses[asset.id]) : asset.path}</small></p><button type="button" aria-label={tx(`移除 ${asset.name}`, `Remove ${asset.name}`)} title={tx('移除', 'Remove')} onClick={() => toggleContextAsset(asset)}><X /></button></div>
              ))}
            </div>
            <label className="ledger-context-preview"><span>{contextLoading ? tx('正在确认每份文档的实际读取路径...', 'Resolving the read path for each document...') : tx('Agent Prompt', 'Agent Prompt')}</span><textarea readOnly value={contextPrompt} /></label>
            <div className="ledger-dialog-actions"><button type="button" onClick={() => { setContextAssetIDs([]); setContextOpen(false) }}>{tx('清空选择', 'Clear selection')}</button><button className="ledger-primary-button" type="button" disabled={contextLoading || !contextPrompt} onClick={() => { void copyText(contextPrompt, tx('上下文包已复制。', 'Context package copied.')) }}><Copy />{tx('复制给 Agent', 'Copy for Agent')}</button></div>
          </section>
        </div>
      )}
      {renderAddDialog()}
    </div>
  )
}

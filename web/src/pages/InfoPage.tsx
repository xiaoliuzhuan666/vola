import { useEffect, useState, type FormEvent } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { api, isTauri, type FileNode, type LocalCloudPullPreviewResponse, type LocalCloudPullResponse, type LocalCloudPushResponse, type LocalCloudStatus, type MemoryConflict } from '../api'
import { useI18n } from '../i18n'
import CustomSelect from '../components/CustomSelect'

const profileFields = [
  { key: 'preferences', label: { zh: '工作偏好', en: 'Work preferences' } },
  { key: 'relationships', label: { zh: '人际关系', en: 'Relationships' } },
  { key: 'writing_style', label: { zh: '写作风格', en: 'Writing style' } },
  { key: 'communication', label: { zh: '沟通偏好', en: 'Communication preferences' } },
  { key: 'principles', label: { zh: '决策风格', en: 'Decision style' } },
]

const commonLanguages = [
  { value: 'zh-CN', label: '中文（简体）' },
  { value: 'zh-TW', label: '中文（繁體）' },
  { value: 'en', label: 'English' },
  { value: 'ja', label: '日本語' },
  { value: 'ko', label: '한국어' },
  { value: 'fr', label: 'Français' },
  { value: 'de', label: 'Deutsch' },
  { value: 'es', label: 'Español' },
  { value: 'pt-BR', label: 'Português (Brasil)' },
  { value: 'it', label: 'Italiano' },
  { value: 'nl', label: 'Nederlands' },
  { value: 'ru', label: 'Русский' },
  { value: 'ar', label: 'العربية' },
  { value: 'hi', label: 'हिन्दी' },
  { value: 'id', label: 'Bahasa Indonesia' },
  { value: 'vi', label: 'Tiếng Việt' },
  { value: 'th', label: 'ไทย' },
  { value: 'tr', label: 'Türkçe' },
  { value: 'pl', label: 'Polski' },
]

type DesktopUpdateStatus = 'idle' | 'checking' | 'downloading' | 'ready' | 'up-to-date' | 'error'

function formatBytes(value: number | undefined, locale: string) {
  const bytes = Number(value || 0)
  if (!Number.isFinite(bytes) || bytes <= 0) return locale === 'zh-CN' ? '0 字节' : '0 bytes'
  const units = locale === 'zh-CN' ? ['字节', 'KB', 'MB', 'GB'] : ['bytes', 'KB', 'MB', 'GB']
  let current = bytes
  let unitIndex = 0
  while (current >= 1024 && unitIndex < units.length - 1) {
    current /= 1024
    unitIndex += 1
  }
  return `${current >= 10 || unitIndex === 0 ? current.toFixed(0) : current.toFixed(1)} ${units[unitIndex]}`
}

function quotaPercent(status: LocalCloudStatus | null) {
  const used = Number(status?.quota?.storage_used_bytes || 0)
  const limit = Number(status?.quota?.effective_storage_quota_bytes || 0)
  if (!Number.isFinite(used) || !Number.isFinite(limit) || limit <= 0) return 0
  return Math.min(100, Math.max(0, (used / limit) * 100))
}

function initialsFromName(value: string) {
  const parts = value.trim().split(/\s+/).filter(Boolean)
  if (!parts.length) return 'VO'
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase()
  return `${parts[0][0] || ''}${parts[1][0] || ''}`.toUpperCase()
}

function formatStatusTime(value: string | undefined, locale: string) {
  if (!value) return locale === 'zh-CN' ? '当前会话' : 'Current session'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString(locale === 'zh-CN' ? 'zh-CN' : 'en-US', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function matchAnyPrefix(path: string, prefixes: string[]) {
  return prefixes.some((prefix) => path === prefix || path.startsWith(`${prefix}/`))
}

function summarizeLocalInventory(entries: FileNode[]) {
  const files = entries.filter((entry) => !entry.deleted_at && !entry.is_dir)
  const groups = {
    skills: { count: 0, bytes: 0 },
    docs: { count: 0, bytes: 0 },
    memory: { count: 0, bytes: 0 },
    other: { count: 0, bytes: 0 },
  }

  for (const entry of files) {
    const size = Math.max(0, Number(entry.size || 0))
    if (matchAnyPrefix(entry.path, ['/skills', '/mcp', '/prompts', '/playbooks'])) {
      groups.skills.count += 1
      groups.skills.bytes += size
    } else if (matchAnyPrefix(entry.path, ['/projects', '/docs', '/project-docs', '/team'])) {
      groups.docs.count += 1
      groups.docs.bytes += size
    } else if (matchAnyPrefix(entry.path, ['/memory', '/profile', '/conversations'])) {
      groups.memory.count += 1
      groups.memory.bytes += size
    } else {
      groups.other.count += 1
      groups.other.bytes += size
    }
  }

  return {
    ...groups,
    totalBytes: files.reduce((sum, entry) => sum + Math.max(0, Number(entry.size || 0)), 0),
    totalCount: files.length,
  }
}

function formatInventoryValue(item: { count: number; bytes: number }, locale: string) {
  if (item.bytes > 0) return formatBytes(item.bytes, locale)
  return locale === 'zh-CN' ? `${item.count} 项` : `${item.count} items`
}

function friendlyCloudError(value: unknown, tx: (zh: string, en: string) => string) {
  const message = String(value || '').trim()
  if (!message) return ''
  if (/\b502\b|bad gateway/i.test(message)) {
    return tx('云服务暂时不可用（502），请稍后重试。', 'The cloud service is temporarily unavailable (502). Try again later.')
  }
  if (/<(?:!doctype|html|head|body|title|center|h\d|hr)\b/i.test(message)) {
    return tx('云服务暂时不可用，请稍后重试。', 'The cloud service is temporarily unavailable. Try again later.')
  }
  return message.length > 240 ? `${message.slice(0, 240)}...` : message
}

export default function InfoPage() {
  const { locale, tx } = useI18n()
  const location = useLocation()
  const [values, setValues] = useState<Record<string, string>>({})
  const [userProfile, setUserProfile] = useState<Record<string, any>>({})
  const [entries, setEntries] = useState<FileNode[]>([])
  const [conflicts, setConflicts] = useState<MemoryConflict[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState('')
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')

  // Cloud login states
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [syncLoading, setSyncLoading] = useState(false)
  const [pushLoading, setPushLoading] = useState(false)
  const [pullLoading, setPullLoading] = useState(false)
  const [localMode, setLocalMode] = useState(false)
  const [cloudStatus, setCloudStatus] = useState<LocalCloudStatus | null>(null)
  const [lastPush, setLastPush] = useState<LocalCloudPushResponse | null>(null)
  const [lastPull, setLastPull] = useState<LocalCloudPullResponse | null>(null)
  const [pullPreview, setPullPreview] = useState<LocalCloudPullPreviewResponse | null>(null)
  const [isSignUpMode, setIsSignUpMode] = useState(false)
  const [signupSlug, setSignupSlug] = useState('')
  const [signupDisplayName, setSignupDisplayName] = useState('')
  const [desktopUpdateStatus, setDesktopUpdateStatus] = useState<DesktopUpdateStatus>('idle')
  const [desktopUpdateDetail, setDesktopUpdateDetail] = useState('')
  const [desktopUpdateProgress, setDesktopUpdateProgress] = useState(0)
  const [profileDialogOpen, setProfileDialogOpen] = useState(false)
  const [cloudDialogOpen, setCloudDialogOpen] = useState(false)

  const load = async () => {
    setLoading(true)
    setError('')
    const [meResult, profileResult, snapshotResult, conflictsResult, configResult, cloudResult] = await Promise.allSettled([
      api.getMe(),
      api.getProfile(),
      api.getTreeSnapshot('/'),
      api.getConflicts(),
      api.getPublicConfig(),
      api.getLocalCloudStatus(),
    ])
    const me = meResult.status === 'fulfilled' ? meResult.value || {} : {}
    if (meResult.status === 'fulfilled') setUserProfile(me)
    if (profileResult.status === 'fulfilled') {
      const next = profileResult.value || {}
      const prefs = next.preferences || {}
      setValues({
        display_name: String(me.display_name || next.display_name || prefs.display_name || ''),
        language: String(me.language || locale),
        preferences: String(prefs.preferences || ''),
        relationships: String(prefs.relationships || ''),
        writing_style: String(prefs.writing_style || ''),
        communication: String(prefs.communication || ''),
        principles: String(prefs.principles || ''),
      })
    }
    if (snapshotResult.status === 'fulfilled') setEntries(snapshotResult.value.entries)
    if (conflictsResult.status === 'fulfilled') setConflicts(conflictsResult.value || [])
    if (configResult.status === 'fulfilled') {
      setLocalMode(!!configResult.value?.local_mode)
    }
    if (cloudResult.status === 'fulfilled') {
      setCloudStatus(cloudResult.value || null)
    }
    setLoading(false)
  }

  useEffect(() => {
    void load()
  }, [])

  useEffect(() => {
    if (loading || !['#cloud-account', '#sync-account'].includes(location.hash)) return
    const scrollToCloudAccount = () => {
      document.getElementById('cloud-account')?.scrollIntoView({ block: 'start', inline: 'nearest' })
    }
    const frame = window.requestAnimationFrame(() => {
      scrollToCloudAccount()
    })
    const timeout = window.setTimeout(scrollToCloudAccount, 180)
    return () => {
      window.cancelAnimationFrame(frame)
      window.clearTimeout(timeout)
    }
  }, [loading, location.hash])

  const saveProfile = async () => {
    setSaving('profile')
    setError('')
    try {
      await Promise.all([
        api.updateMe({
          display_name: values.display_name || '',
          bio: String(userProfile.bio || ''),
          timezone: String(userProfile.timezone || 'UTC'),
          language: values.language || locale,
        }),
        api.upsertProfile({
          preferences: {
            preferences: values.preferences || '',
            relationships: values.relationships || '',
            writing_style: values.writing_style || '',
            communication: values.communication || '',
            principles: values.principles || '',
          },
        }),
      ])
      setMessage(tx('Profile 已保存。', 'Profile saved.'))
      setProfileDialogOpen(false)
      await load()
    } catch (err: any) {
      setError(err?.message || tx('保存失败', 'Save failed'))
    } finally {
      setSaving('')
    }
  }

  const resolveConflict = async (id: string, resolution: string) => {
    try {
      await api.resolveConflict(id, resolution)
      setConflicts((current) => current.filter((item) => item.id !== id))
      setMessage(tx('冲突已解决。', 'Conflict resolved.'))
    } catch (err: any) {
      setError(err?.message || tx('解决冲突失败', 'Failed to resolve conflict'))
    }
  }

  const exportAll = async () => {
    await api.exportZip()
    setMessage(tx('导出已开始。', 'Export started.'))
  }

  const deleteImportedConversations = async () => {
    if (!window.confirm(tx('删除所有导入会话？此操作不可撤销。', 'Delete all imported conversations? This cannot be undone.'))) return
    const conversations = entries.filter((entry) => entry.path.startsWith('/conversations/') && (entry.is_dir || entry.name.endsWith('.md')))
    for (const entry of conversations) {
      await api.deleteTree(entry.path)
    }
    setMessage(tx('导入会话已删除。', 'Imported conversations deleted.'))
    await load()
  }

  const clearMemory = async () => {
    if (!window.confirm(tx('清空 Memory？Profile 之外的记忆会被删除。', 'Clear memory? Memory outside Profile will be deleted.'))) return
    const memory = entries.filter((entry) => entry.path.startsWith('/memory/') && !entry.path.startsWith('/memory/profile/'))
    for (const entry of memory) {
      await api.deleteTree(entry.path)
    }
    setMessage(tx('Memory 已清空。', 'Memory cleared.'))
    await load()
  }

  const revokeAllTokens = async () => {
    if (!window.confirm(tx('撤销所有 token？所有外部 Agent 将失去访问权限。', 'Revoke all tokens? External agents will lose access.'))) return
    const tokens = await api.getTokens()
    for (const token of tokens) {
      if (!token.is_revoked) await api.revokeToken(token.id)
    }
    setMessage(tx('Token 已全部撤销。', 'All tokens revoked.'))
  }

  const handleCloudLogin = async (e: FormEvent) => {
    e.preventDefault()
    if (syncLoading) return
    setSyncLoading(true)
    setError('')
    setMessage('')
    try {
      const status = await api.loginLocalCloud({ email, password })
      setCloudStatus(status)
      setPassword('')
      setCloudDialogOpen(false)
      setMessage(tx('官方云账号已连接。现在可以把本机资料上传到云端。', 'Official cloud account connected. You can now upload local data to the cloud.'))
    } catch (err: any) {
      setError(friendlyCloudError(err?.message, tx) || tx('登录失败，请检查您的邮箱和密码。', 'Login failed. Please check your email and password.'))
    } finally {
      setSyncLoading(false)
    }
  }

  const handleCloudSignup = async (e: FormEvent) => {
    e.preventDefault()
    if (syncLoading) return
    setSyncLoading(true)
    setError('')
    setMessage('')
    if (password !== confirmPassword) {
      setError(tx('两次输入的密码不一致，请重新输入。', 'Passwords do not match. Please try again.'))
      setSyncLoading(false)
      return
    }
    const accountSlug = (signupSlug.trim() || slugFromEmail(email)).toLowerCase()
    if (!accountSlug) {
      setError(tx('请填写账户名。', 'Please enter an account name.'))
      setSyncLoading(false)
      return
    }
    try {
      const status = await api.registerLocalCloud({
        email,
        password,
        slug: accountSlug,
        display_name: signupDisplayName.trim() || accountSlug,
      })
      setCloudStatus(status)
      setPassword('')
      setConfirmPassword('')
      setCloudDialogOpen(false)
      setMessage(tx('官方云账号已创建，初始额度已返回。可以上传本机资料查看用量变化。', 'Official cloud account created and quota returned. Upload local data to see usage change.'))
    } catch (err: any) {
      setError(friendlyCloudError(err?.message, tx) || tx('注册并绑定失败，请检查表单信息。', 'Failed to register and bind account. Check form fields.'))
    } finally {
      setSyncLoading(false)
    }
  }

  const handleCloudLogout = async () => {
    if (!window.confirm(tx('确定要解除这台电脑上的官方云账号绑定吗？云端账号和云端数据不会被删除。', 'Disconnect the official cloud account on this computer? The cloud account and cloud data will not be deleted.'))) return
    setSyncLoading(true)
    setError('')
    setMessage('')
    try {
      const status = await api.disconnectLocalCloud()
      setCloudStatus(status)
      setLastPush(null)
      setLastPull(null)
      setPullPreview(null)
      setCloudDialogOpen(false)
      setMessage(tx('已解除这台电脑上的官方云账号绑定。', 'Official cloud account disconnected on this computer.'))
    } catch (err: any) {
      setError(friendlyCloudError(err?.message, tx) || tx('解除绑定失败。', 'Failed to disconnect cloud account.'))
    } finally {
      setSyncLoading(false)
    }
  }

  const handleCloudPush = async () => {
    if (pushLoading || pullLoading) return
    setPushLoading(true)
    setError('')
    setMessage('')
    try {
      const result = await api.pushLocalCloud()
      setPullPreview(null)
      setLastPush(result)
      setCloudStatus(result.status)
      const quota = result.status.quota
      const usage = quota
        ? tx(`云端已用 ${formatBytes(quota.storage_used_bytes, locale)} / ${formatBytes(quota.effective_storage_quota_bytes, locale)}。`, `Cloud usage is ${formatBytes(quota.storage_used_bytes, locale)} / ${formatBytes(quota.effective_storage_quota_bytes, locale)}.`)
        : ''
      if (result.warning || result.confirmed === false) {
        setMessage(tx(`云端用量已更新。${usage}`, `Cloud usage updated. ${usage}`))
        setError(result.warning || tx('云端已收到资料，但导入确认响应超时。请稍后刷新确认导入明细。', 'Cloud received the data, but import confirmation timed out. Refresh later to confirm import details.'))
      } else {
        setMessage(tx(`本机资料已上传到官方云端。${usage}`, `Local data uploaded to official cloud. ${usage}`))
      }
    } catch (err: any) {
      setPullPreview(null)
      try {
        const status = await api.getLocalCloudStatus()
        setCloudStatus(status)
      } catch {}
      setError(friendlyCloudError(err?.message, tx) || tx('上传到云端失败。', 'Failed to upload to cloud.'))
    } finally {
      setPushLoading(false)
    }
  }

  const handleCloudPull = async () => {
    if (pullLoading || pushLoading) return
    setPullLoading(true)
    setError('')
    setMessage('')
    try {
      if (!pullPreview) {
        const preview = await api.previewLocalCloudPull()
        setPullPreview(preview)
        setCloudStatus(preview.status)
        setMessage(tx('已读取云端差异，请确认后再写入本机。', 'Cloud changes are ready for review. Confirm before writing locally.'))
        return
      }
      const fingerprint = pullPreview.preview.fingerprint
      if (!fingerprint) throw new Error(tx('恢复预览缺少校验指纹，请重新预览。', 'The recovery preview has no fingerprint. Refresh the preview.'))
      const result = await api.pullLocalCloud({ confirmed: true, expected_fingerprint: fingerprint })
      setLastPull(result)
      setPullPreview(null)
      setCloudStatus(result.status)
      const imported = result.import_result
      const skipped = result.local_only_skipped?.total || 0
      setMessage(skipped > 0
        ? tx(
          `云端资料已同步到本机，${skipped} 个“仅本机”历史副本未导入。`,
          `Cloud data synced to this device; ${skipped} historical local-only copies were not imported.`,
        )
        : tx(
          `云端资料已同步到本机：写入 ${imported?.files_written || 0} 个文件、${imported?.memory_imported || 0} 条记忆。`,
          `Cloud data synced to this device: wrote ${imported?.files_written || 0} files and ${imported?.memory_imported || 0} memories.`,
        ))
      await load()
    } catch (err: any) {
      setPullPreview(null)
      try {
        const status = await api.getLocalCloudStatus()
        setCloudStatus(status)
      } catch {}
      setError(friendlyCloudError(err?.message, tx) || tx('从云端同步到本机失败。', 'Failed to sync cloud data to this device.'))
    } finally {
      setPullLoading(false)
    }
  }

  const checkDesktopUpdate = async () => {
    if (!isTauri || desktopUpdateStatus === 'checking' || desktopUpdateStatus === 'downloading') return
    setError('')
    setMessage('')
    setDesktopUpdateStatus('checking')
    setDesktopUpdateDetail(tx('正在检查桌面版本...', 'Checking desktop version...'))
    setDesktopUpdateProgress(0)

    let updateHandle: any = null
    try {
      const { check } = await import('@tauri-apps/plugin-updater')
      updateHandle = await check()
      if (!updateHandle) {
        setDesktopUpdateStatus('up-to-date')
        setDesktopUpdateDetail(tx('当前已经是最新版本。', 'You are already on the latest version.'))
        return
      }

      const nextVersion = String(updateHandle.version || '')
      let downloaded = 0
      let contentLength = 0
      setDesktopUpdateStatus('downloading')
      setDesktopUpdateDetail(tx(`正在下载 v${nextVersion}...`, `Downloading v${nextVersion}...`))

      await updateHandle.downloadAndInstall((event: any) => {
        if (event.event === 'Started') {
          contentLength = Number(event.data?.contentLength || 0)
          downloaded = 0
          setDesktopUpdateProgress(0)
          return
        }
        if (event.event === 'Progress') {
          downloaded += Number(event.data?.chunkLength || 0)
          setDesktopUpdateProgress((current) => {
            if (contentLength > 0) {
              return Math.min(100, Math.round((downloaded / contentLength) * 100))
            }
            return Math.min(95, current + 1)
          })
          return
        }
        if (event.event === 'Finished') {
          setDesktopUpdateProgress(100)
        }
      })

      setDesktopUpdateStatus('ready')
      setDesktopUpdateDetail(tx(`v${nextVersion} 已安装，重启后生效。`, `v${nextVersion} is installed and will apply after restart.`))
    } catch (err: any) {
      setDesktopUpdateStatus('error')
      setDesktopUpdateDetail(err?.message || String(err || tx('更新检查失败。', 'Update check failed.')))
    } finally {
      if (updateHandle) {
        await updateHandle.close().catch(() => {})
      }
    }
  }

  const restartDesktopApp = async () => {
    try {
      const { relaunch } = await import('@tauri-apps/plugin-process')
      await relaunch()
    } catch (err: any) {
      setDesktopUpdateStatus('error')
      setDesktopUpdateDetail(err?.message || String(err || tx('重启失败。', 'Relaunch failed.')))
    }
  }

  if (loading) return <div className="page-loading">{tx('加载中...', 'Loading...')}</div>

  const cloudConnected = !!cloudStatus?.connected
  const cloudAccount = cloudStatus?.account || {}
  const cloudQuota = cloudStatus?.quota || null
  const cloudUsagePercent = quotaPercent(cloudStatus)
  const cloudAccountLabel = cloudAccount.email || cloudAccount.display_name || cloudAccount.slug || tx('未连接', 'Not connected')
  const profileName = values.display_name || userProfile.display_name || cloudAccount.display_name || cloudAccount.email || userProfile.slug || tx('本地用户', 'Local User')
  const profileInitials = initialsFromName(String(profileName))
  const accountId = String(cloudAccount.slug || userProfile.slug || cloudAccount.email || (localMode ? 'local-owner' : 'vola-user'))
  const cloudUpdatedLabel = formatStatusTime(cloudStatus?.updated_at, locale)
  const cloudStatusError = friendlyCloudError(cloudStatus?.error, tx)
  const localInventory = summarizeLocalInventory(entries)
  const effectiveStorageUsed = cloudQuota ? Number(cloudQuota.storage_used_bytes || 0) : localInventory.totalBytes
  const effectiveStorageLimit = cloudQuota ? Number(cloudQuota.effective_storage_quota_bytes || 0) : 0
  const storageBreakdown = [
    { key: 'skills', label: tx('Skill 与 MCP', 'Skills & MCP'), stat: localInventory.skills },
    { key: 'docs', label: tx('项目文档', 'Project docs'), stat: localInventory.docs },
    { key: 'memory', label: tx('Memory/Profile', 'Memory/Profile'), stat: localInventory.memory },
    { key: 'other', label: tx('其他/日志', 'Other/logs'), stat: localInventory.other },
  ]
  const storageSegments = cloudQuota && effectiveStorageLimit > 0 && localInventory.totalBytes > 0
    ? storageBreakdown.map((item) => ({
        key: item.key,
        percent: (item.stat.bytes / localInventory.totalBytes) * cloudUsagePercent,
      }))
    : []
  const activityItems = [
    {
      tone: cloudConnected ? 'primary' : 'muted',
      mark: 'C',
      title: cloudConnected ? tx('官方云账号已连接', 'Official cloud account connected') : tx('本机离线模式可用', 'Local-only mode available'),
      time: cloudUpdatedLabel,
      detail: cloudConnected
        ? tx(`账号 ${cloudAccountLabel} 可用于云端备份与团队同步。`, `Account ${cloudAccountLabel} can be used for cloud backup and team sync.`)
        : tx('资料继续保存在本机，需要多人同步时再连接云账号。', 'Data remains local; connect a cloud account when multi-device sync is needed.'),
    },
    {
      tone: lastPush ? 'primary' : 'muted',
      mark: 'U',
      title: lastPush ? tx('本机资料上传完成', 'Local upload completed') : tx('等待首次云端上传', 'Waiting for first cloud upload'),
      time: lastPush ? tx('刚刚', 'Just now') : tx('待执行', 'Pending'),
      detail: lastPush
        ? tx(`上传 ${lastPush.bundle_stats.total_files || 0} 个文件，包含 ${lastPush.bundle_stats.memory_items || 0} 条记忆。`, `Uploaded ${lastPush.bundle_stats.total_files || 0} files, including ${lastPush.bundle_stats.memory_items || 0} memories.`)
        : tx('连接账号后可以把当前 Hub 打包上传到官方云端。', 'After connecting an account, the current Hub can be uploaded to the official cloud.'),
    },
    {
      tone: lastPull ? 'primary' : 'muted',
      mark: 'D',
      title: lastPull ? tx('云端资料已同步到本机', 'Cloud data synced locally') : tx('等待首次云端同步到本机', 'Waiting for first cloud download'),
      time: lastPull ? tx('刚刚', 'Just now') : tx('待执行', 'Pending'),
      detail: lastPull
        ? tx(`写入 ${lastPull.import_result?.files_written || 0} 个文件，包含 ${lastPull.import_result?.memory_imported || 0} 条记忆。`, `Wrote ${lastPull.import_result?.files_written || 0} files, including ${lastPull.import_result?.memory_imported || 0} memories.`)
        : tx('新电脑连接同一云账号后，可以把 Hub 资料同步到本机。', 'After connecting the same cloud account on a new device, sync Hub data locally.'),
    },
    {
      tone: conflicts.length > 0 ? 'warn' : 'muted',
      mark: 'M',
      title: conflicts.length > 0 ? tx('有记忆冲突待处理', 'Memory conflicts need review') : tx('Memory 状态正常', 'Memory status is clear'),
      time: conflicts.length > 0 ? tx(`${conflicts.length} 项`, `${conflicts.length} items`) : tx('已检查', 'Checked'),
      detail: conflicts.length > 0
        ? tx('上方的记忆冲突卡片可以选择保留哪一侧内容。', 'Use the memory conflict card above to choose which content to keep.')
        : tx(`${localInventory.totalCount} 个本机 Hub 文件已纳入索引。`, `${localInventory.totalCount} local Hub files are indexed.`),
    },
  ]

  return (
    <div className="page profile-page secondary-page">
      <header className="workspace-page-header secondary-page-header profile-page-header">
        <div>
          <span className="workspace-page-kicker">Account</span>
          <h2>{tx('账号与云同步', 'Account and cloud sync')}</h2>
          <p>{tx('管理个人资料、云端连接、容量和桌面版本。', 'Manage your profile, cloud connection, storage, and desktop version.')}</p>
        </div>
        <div className="workspace-page-actions">
          <button className="btn" type="button" onClick={() => setProfileDialogOpen(true)}>{tx('编辑资料', 'Edit profile')}</button>
          {localMode && (
            <button className="btn btn-primary" type="button" onClick={() => setCloudDialogOpen(true)}>
              {cloudConnected ? tx('管理云账号', 'Manage cloud account') : tx('连接云账号', 'Connect cloud account')}
            </button>
          )}
        </div>
      </header>

      {message && <div className="alert alert-success">{message}</div>}
      {error && <div className="alert alert-warn">{error}</div>}

      <section className="card profile-main-card profile-summary-card">
        <div className="card-header">
          <div>
            <h3 className="card-title">{tx('Vola 了解你的信息', 'What Vola knows about you')}</h3>
          </div>
        </div>
        <div className="profile-summary-grid">
          <div className="profile-summary-item">
            <span>{tx('名称', 'Name')}</span>
            <strong>{values.display_name || userProfile.slug || tx('未填写', 'Not set')}</strong>
          </div>
          <div className="profile-summary-item">
            <span>{tx('语言偏好', 'Language preference')}</span>
            <strong>{commonLanguages.find((item) => item.value === (values.language || locale))?.label || values.language || locale}</strong>
          </div>
          {profileFields.map((field) => (
            <div key={field.key} className="profile-summary-item profile-summary-long">
              <span>{tx(field.label.zh, field.label.en)}</span>
              <p>{String(values[field.key] || '').trim() || tx('未填写', 'Not set')}</p>
            </div>
          ))}
        </div>
      </section>

      {conflicts.length > 0 && (
        <section className="card">
          <div className="card-header">
            <h3 className="card-title">{tx('记忆冲突', 'Memory conflicts')}</h3>
          </div>
          <div className="conflict-list">
            {conflicts.map((conflict) => (
              <div key={conflict.id} className="conflict-card">
                <strong>{conflict.category}</strong>
                <div className="conflict-options">
                  <div><span>{conflict.source_a}</span><p>{conflict.content_a}</p><button className="btn btn-outline" onClick={() => { void resolveConflict(conflict.id, 'keep_a') }}>{tx('保留', 'Keep')}</button></div>
                  <div><span>{conflict.source_b}</span><p>{conflict.content_b}</p><button className="btn btn-outline" onClick={() => { void resolveConflict(conflict.id, 'keep_b') }}>{tx('保留', 'Keep')}</button></div>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {localMode && (
        <section id="cloud-account" className="sync-status-section">
          <div className="sync-status-hero">
            <div>
              <span className="sync-status-kicker">{tx('Vola Cloud', 'Vola Cloud')}</span>
              <h3>{tx('同步与账号状态', 'Sync & account status')}</h3>
              <p>{tx('管理云端存储、Git 备份入口以及当前工作区资源使用情况。', 'Manage cloud storage, Git backup access, and current workspace usage.')}</p>
            </div>
            <div className={cloudConnected ? 'sync-status-pill active' : 'sync-status-pill'}>
              <span />
              {cloudConnected ? tx('云账号已连接', 'Cloud connected') : tx('本机离线模式', 'Local-only mode')}
            </div>
          </div>

          <div className="sync-status-grid">
            <div className="sync-status-stack">
              <article className="sync-panel sync-account-panel">
                <div className="sync-account-head">
                  <div className="sync-avatar">{profileInitials}</div>
                  <div>
                    <h4>{profileName}</h4>
                    <span className={cloudConnected ? 'sync-plan-badge active' : 'sync-plan-badge'}>
                      {cloudConnected ? tx('Cloud 账号', 'Cloud account') : tx('本地空间', 'Local workspace')}
                    </span>
                  </div>
                </div>
                <div className="sync-panel-divider" />
                <div className="sync-account-meta">
                  <span>{tx('账户 ID', 'Account ID')}</span>
                  <strong>{accountId}</strong>
                  <span>{tx('最近状态', 'Last status')}</span>
                  <strong>{cloudConnected ? cloudUpdatedLabel : tx('仅本机可用', 'Local only')}</strong>
                </div>
                <div className="sync-account-actions">
                  <button className="btn btn-outline" type="button" onClick={() => setProfileDialogOpen(true)}>
                    {tx('编辑个人资料', 'Edit profile')}
                  </button>
                  <button className={cloudConnected ? 'btn' : 'btn btn-primary'} type="button" onClick={() => setCloudDialogOpen(true)}>
                    {cloudConnected ? tx('管理云账号', 'Manage cloud account') : tx('连接云账号', 'Connect cloud account')}
                  </button>
                </div>
              </article>

              <article className="sync-panel">
                <div className="sync-panel-title-row">
                  <h4>{tx('连接状态', 'Connection status')}</h4>
                </div>
                <div className="sync-connection-list">
                  <button className="sync-connection-row" type="button" onClick={() => setCloudDialogOpen(true)}>
                    <span className="sync-connection-icon">C</span>
                    <span className="sync-connection-copy">
                      <strong>{tx('云端同步', 'Cloud sync')}</strong>
                      <small>{cloudConnected ? tx(`Vola Cloud · ${cloudAccountLabel}`, `Vola Cloud · ${cloudAccountLabel}`) : tx('尚未连接云账号', 'Cloud account not connected')}</small>
                    </span>
                    <span className={cloudConnected ? 'sync-switch on' : 'sync-switch'} aria-hidden="true"><span /></span>
                  </button>
                  <Link className="sync-connection-row" to="/sync-backup">
                    <span className="sync-connection-icon secondary">G</span>
                    <span className="sync-connection-copy">
                      <strong>{tx('Git 备份', 'Git backup')}</strong>
                      <small>{tx('管理本地代码库与远端备份设置', 'Manage local repository and remote backup settings')}</small>
                    </span>
                    <span className="sync-row-action">{tx('打开', 'Open')}</span>
                  </Link>
                </div>
              </article>
            </div>

            <div className="sync-status-stack sync-status-main">
              <article className="sync-panel sync-storage-panel">
                <div className="sync-storage-head">
                  <div>
                    <h4>{tx('存储容量使用情况', 'Storage capacity usage')}</h4>
                    <p>{cloudQuota ? tx('云端工作区总配额', 'Cloud workspace quota') : tx('本机 Hub 文件估算', 'Estimated from local Hub files')}</p>
                  </div>
                  <div className="sync-storage-number">
                    <strong>{formatBytes(effectiveStorageUsed, locale)}</strong>
                    <span>{cloudQuota
                      ? effectiveStorageLimit > 0
                        ? `/ ${formatBytes(effectiveStorageLimit, locale)}`
                        : tx('未返回配额', 'Quota unavailable')
                      : tx('本机估算', 'Local estimate')}</span>
                  </div>
                </div>
                {storageSegments.length > 0 && (
                  <div className="sync-storage-bar" aria-hidden="true">
                    {storageSegments.map((segment) => (
                      <span
                        key={segment.key}
                        className={`sync-storage-segment is-${segment.key}`}
                        style={{ width: `${Math.min(100, Math.max(segment.percent > 0 ? 2 : 0, segment.percent))}%` }}
                      />
                    ))}
                  </div>
                )}
                <div className="sync-storage-breakdown">
                  {storageBreakdown.map((item) => (
                    <div key={item.key} className="sync-storage-item">
                      <span className={`sync-storage-dot is-${item.key}`} />
                      <span>{item.label}</span>
                      <strong>{formatInventoryValue(item.stat, locale)}</strong>
                    </div>
                  ))}
                </div>
              </article>

              <article className="sync-panel sync-activity-panel">
                <div className="sync-panel-title-row">
                  <h4>{tx('最近同步活动', 'Recent sync activity')}</h4>
                  <button className="sync-text-button" type="button" onClick={() => { void load() }}>
                    {tx('刷新状态', 'Refresh')}
                  </button>
                </div>
                <div className="sync-activity-list">
                  {activityItems.map((item) => (
                    <div key={item.title} className="sync-activity-item">
                      <span className={`sync-activity-mark is-${item.tone}`}>{item.mark}</span>
                      <span>
                        <strong>{item.title}</strong>
                        <small>{item.detail}</small>
                      </span>
                      <em>{item.time}</em>
                    </div>
                  ))}
                </div>
              </article>

              {cloudStatusError && <div className="alert alert-warn">{cloudStatusError}</div>}

              <div className="sync-status-actions">
                {cloudConnected ? (
                  <>
                    <button className="btn btn-primary" type="button" onClick={() => { void handleCloudPush() }} disabled={pushLoading || pullLoading || syncLoading || !!pullPreview}>
                      {pushLoading ? tx('上传中...', 'Uploading...') : tx('上传本机资料到云端', 'Upload local data')}
                    </button>
                    <button className="btn" type="button" onClick={() => { void handleCloudPull() }} disabled={pullLoading || pushLoading || syncLoading}>
                      {pullLoading
                        ? tx('处理中...', 'Working...')
                        : pullPreview
                          ? tx('确认恢复到本机', 'Confirm local recovery')
                          : tx('预览云端恢复', 'Preview cloud recovery')}
                    </button>
                    <button className="btn btn-danger" type="button" onClick={handleCloudLogout} disabled={syncLoading || pushLoading || pullLoading}>
                      {syncLoading ? tx('解除绑定中...', 'Disconnecting...') : tx('解除云账号绑定', 'Disconnect')}
                    </button>
                  </>
                ) : (
                  <button className="btn btn-primary" type="button" onClick={() => setCloudDialogOpen(true)}>
                    {tx('连接云账号', 'Connect cloud account')}
                  </button>
                )}
              </div>
              {pullPreview && (
                <div className="cloud-pull-preview" role="status">
                  <div>
                    <strong>{tx('恢复预览', 'Recovery preview')}</strong>
                    <button type="button" onClick={() => setPullPreview(null)} disabled={pullLoading}>{tx('取消', 'Cancel')}</button>
                  </div>
                  <dl>
                    <div><dt>{tx('新增', 'Create')}</dt><dd>{pullPreview.preview.summary.create || 0}</dd></div>
                    <div><dt>{tx('更新', 'Update')}</dt><dd>{pullPreview.preview.summary.update || 0}</dd></div>
                    <div><dt>{tx('删除', 'Delete')}</dt><dd>{pullPreview.preview.summary.delete || 0}</dd></div>
                    <div><dt>{tx('不变', 'Unchanged')}</dt><dd>{pullPreview.preview.summary.skip || 0}</dd></div>
                    <div><dt>{tx('冲突', 'Conflict')}</dt><dd>{pullPreview.preview.summary.conflict || 0}</dd></div>
                  </dl>
                  {(pullPreview.local_only_skipped?.total || 0) > 0 && <p>{tx(
                    `${pullPreview.local_only_skipped?.total || 0} 个“仅本机”历史副本不会导入。`,
                    `${pullPreview.local_only_skipped?.total || 0} historical local-only copies will not be imported.`,
                  )}</p>}
                </div>
              )}
            </div>
          </div>

          {lastPush && (
            <div className="cloud-push-summary sync-status-upload-summary">
              <strong>{tx('上次上传', 'Last upload')}</strong>
              <span>
                {lastPush.import_result ? tx(
                  `上传 ${lastPush.bundle_stats.total_files || 0} 个文件，导入 ${lastPush.import_result.files_written || 0} 个文件、${lastPush.import_result.memory_imported || 0} 条记忆。`,
                  `Uploaded ${lastPush.bundle_stats.total_files || 0} files, imported ${lastPush.import_result.files_written || 0} files and ${lastPush.import_result.memory_imported || 0} memories.`
                ) : tx(
                  `上传 ${lastPush.bundle_stats.total_files || 0} 个文件，云端用量已变化，导入明细等待确认。`,
                  `Uploaded ${lastPush.bundle_stats.total_files || 0} files. Cloud usage changed; import details are pending confirmation.`
                )}
              </span>
            </div>
          )}
          {lastPull && (
            <div className="cloud-push-summary sync-status-upload-summary">
              <strong>{tx('上次同步到本机', 'Last local sync')}</strong>
              <span>{tx(
                `从云端读取 ${lastPull.bundle_stats.total_files || 0} 个文件，写入 ${lastPull.import_result?.files_written || 0} 个文件、${lastPull.import_result?.memory_imported || 0} 条记忆。`,
                `Read ${lastPull.bundle_stats.total_files || 0} cloud files and wrote ${lastPull.import_result?.files_written || 0} files and ${lastPull.import_result?.memory_imported || 0} memories locally.`
              )}</span>
              {(lastPull.local_only_skipped?.total || 0) > 0 && (
                <span>{tx(
                  `同步策略阻止导入 ${lastPull.local_only_skipped?.documents || 0} 个文档、${lastPull.local_only_skipped?.skills || 0} 个 Skill、${lastPull.local_only_skipped?.mcp || 0} 个 MCP 历史副本。`,
                  `Sync policy blocked ${lastPull.local_only_skipped?.documents || 0} documents, ${lastPull.local_only_skipped?.skills || 0} Skills, and ${lastPull.local_only_skipped?.mcp || 0} historical MCP copies.`,
                )}</span>
              )}
            </div>
          )}
        </section>
      )}

      {isTauri && (
        <section className="card desktop-update-card">
          <div className="card-header">
            <h3 className="card-title">{tx('桌面应用更新', 'Desktop App Update')}</h3>
          </div>
          <div className="card-body" style={{ padding: '20px' }}>
            <p className="data-record-secondary" style={{ marginBottom: '14px' }}>
              {desktopUpdateDetail || tx('当前桌面版会从 GitHub Release 获取签名更新包。', 'The desktop app checks signed updates from GitHub Releases.')}
            </p>
            {desktopUpdateStatus === 'downloading' && (
              <div style={{ height: '8px', maxWidth: '360px', borderRadius: '999px', background: 'rgba(63, 76, 133, 0.12)', overflow: 'hidden', marginBottom: '14px' }}>
                <div style={{ width: `${desktopUpdateProgress}%`, height: '100%', background: '#414d88', transition: 'width 0.18s ease' }} />
              </div>
            )}
            <div className="page-actions">
              <button
                className="btn btn-primary"
                type="button"
                disabled={desktopUpdateStatus === 'checking' || desktopUpdateStatus === 'downloading'}
                onClick={() => { void checkDesktopUpdate() }}
              >
                {desktopUpdateStatus === 'checking'
                  ? tx('检查中...', 'Checking...')
                  : desktopUpdateStatus === 'downloading'
                    ? tx('下载中...', 'Downloading...')
                    : tx('检查更新', 'Check for Updates')}
              </button>
              {desktopUpdateStatus === 'ready' && (
                <button className="btn btn-outline" type="button" onClick={() => { void restartDesktopApp() }}>
                  {tx('重启应用', 'Restart App')}
                </button>
              )}
            </div>
          </div>
        </section>
      )}

      <details className="secondary-disclosure privacy-actions">
        <summary>
          <span>
            <strong>{tx('隐私与数据操作', 'Privacy and data actions')}</strong>
            <small>{tx('导出、清理资料或撤销凭证', 'Export, clear data, or revoke credentials')}</small>
          </span>
        </summary>
        <div className="page-actions">
          <button className="btn btn-outline" onClick={() => { void exportAll() }}>{tx('导出全部数据', 'Export all data')}</button>
          <button className="btn btn-outline" onClick={() => { void deleteImportedConversations() }}>{tx('删除导入会话', 'Delete imported conversations')}</button>
          <button className="btn btn-outline" onClick={() => { void clearMemory() }}>{tx('清空记忆', 'Clear memory')}</button>
          <button className="btn btn-danger" onClick={() => { void revokeAllTokens() }}>{tx('撤销全部 token', 'Revoke all tokens')}</button>
        </div>
      </details>

      {profileDialogOpen && (
        <div className="materials-modal-backdrop" onClick={() => setProfileDialogOpen(false)}>
          <section
            className="materials-modal app-modal profile-edit-modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="profile-edit-title"
            onClick={(event) => event.stopPropagation()}
          >
            <div className="app-modal-head">
              <div>
                <div className="app-modal-kicker">Profile</div>
                <h3 id="profile-edit-title">{tx('编辑个人资料', 'Edit profile')}</h3>
              </div>
              <button className="modal-icon-btn" type="button" aria-label={tx('关闭', 'Close')} onClick={() => setProfileDialogOpen(false)}>×</button>
            </div>
            <div className="profile-field-grid modal-form-grid">
              <label className="profile-edit-field">
                <span>{tx('名称', 'Name')}</span>
                <input className="input" value={values.display_name || ''} onChange={(event) => setValues({ ...values, display_name: event.target.value })} />
              </label>
              <label className="profile-edit-field">
                <span>{tx('语言偏好', 'Language preference')}</span>
                <CustomSelect
                  value={values.language || locale}
                  onChange={(val) => setValues({ ...values, language: val })}
                  options={commonLanguages}
                  ariaLabel={tx('语言偏好', 'Language preference')}
                />
              </label>
              {profileFields.map((field) => (
                <label key={field.key} className="profile-edit-field profile-long-field">
                  <span>{tx(field.label.zh, field.label.en)}</span>
                  <textarea value={values[field.key] || ''} onChange={(event) => setValues({ ...values, [field.key]: event.target.value })} />
                </label>
              ))}
            </div>
            <div className="modal-actions">
              <button className="btn" type="button" onClick={() => setProfileDialogOpen(false)}>{tx('取消', 'Cancel')}</button>
              <button className="btn btn-primary" disabled={saving !== ''} onClick={() => { void saveProfile() }}>
                {saving ? tx('保存中...', 'Saving...') : tx('保存资料', 'Save profile')}
              </button>
            </div>
          </section>
        </div>
      )}

      {cloudDialogOpen && localMode && (
        <div className="materials-modal-backdrop" onClick={() => setCloudDialogOpen(false)}>
          <section
            className="materials-modal app-modal cloud-account-modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="cloud-account-title"
            onClick={(event) => event.stopPropagation()}
          >
            <div className="app-modal-head">
              <div>
                <div className="app-modal-kicker">Cloud</div>
                <h3 id="cloud-account-title">{tx('云账号', 'Cloud account')}</h3>
              </div>
              <button className="modal-icon-btn" type="button" aria-label={tx('关闭', 'Close')} onClick={() => setCloudDialogOpen(false)}>×</button>
            </div>

            {!cloudConnected ? (
              <div className="cloud-bind-flow">
                {cloudStatusError && <div className="alert alert-warn">{cloudStatusError}</div>}
                <div className="cloud-auth-tabs">
                  <button
                    type="button"
                    onClick={() => { setIsSignUpMode(false); setError('') }}
                    className={!isSignUpMode ? 'cloud-auth-tab active' : 'cloud-auth-tab'}
                  >
                    {tx('登录已有账号', 'Sign In')}
                  </button>
                  <button
                    type="button"
                    onClick={() => { setIsSignUpMode(true); setError('') }}
                    className={isSignUpMode ? 'cloud-auth-tab active' : 'cloud-auth-tab'}
                  >
                    {tx('创建新云账号', 'Create Account')}
                  </button>
                </div>

                <form onSubmit={(event) => { void (isSignUpMode ? handleCloudSignup(event) : handleCloudLogin(event)) }} className="cloud-auth-form">
                  <div className="form-group cloud-form-field">
                    <label className="form-label">{tx('邮箱地址', 'Email Address')}</label>
                    <input
                      className="input"
                      type="email"
                      placeholder="name@example.com"
                      value={email}
                      onChange={(event) => setEmail(event.target.value)}
                      required
                    />
                  </div>
                  <div className="form-group cloud-form-field">
                    <label className="form-label">{tx('登录密码', 'Password')}</label>
                    <input
                      className="input"
                      type="password"
                      placeholder={isSignUpMode ? tx('至少 8 位密码', 'At least 8 characters') : '••••••••'}
                      value={password}
                      onChange={(event) => setPassword(event.target.value)}
                      required
                      minLength={8}
                    />
                  </div>
                  {isSignUpMode && (
                    <>
                      <div className="form-group cloud-form-field">
                        <label className="form-label">{tx('确认密码', 'Confirm Password')}</label>
                        <input
                          className="input"
                          type="password"
                          placeholder={tx('再次输入密码', 'Repeat password')}
                          value={confirmPassword}
                          onChange={(event) => setConfirmPassword(event.target.value)}
                          required
                          minLength={8}
                        />
                        <small className="cloud-form-hint">
                          {tx('需要和上面的登录密码完全一致。', 'Must match the password above.')}
                        </small>
                      </div>
                      <div className="form-group cloud-form-field">
                        <label className="form-label">{tx('账户名 (Slug)', 'Account Name (Slug)')}</label>
                        <input
                          className="input"
                          type="text"
                          placeholder={slugFromEmail(email) || 'my-account'}
                          value={signupSlug}
                          onChange={(event) => setSignupSlug(event.target.value.toLowerCase().replace(/[^a-z0-9_-]/g, ''))}
                          minLength={3}
                          required
                        />
                      </div>
                      <div className="form-group cloud-form-field">
                        <label className="form-label">{tx('显示名称', 'Display Name')}</label>
                        <input
                          className="input"
                          type="text"
                          placeholder={tx('例如：张三', 'e.g. John Doe')}
                          value={signupDisplayName}
                          onChange={(event) => setSignupDisplayName(event.target.value)}
                        />
                      </div>
                    </>
                  )}
                  <div className="modal-actions">
                    <button className="btn" type="button" onClick={() => setCloudDialogOpen(false)}>{tx('取消', 'Cancel')}</button>
                    <button className="btn btn-primary" type="submit" disabled={syncLoading}>
                      {syncLoading
                        ? (isSignUpMode ? tx('注册中...', 'Registering...') : tx('登录中...', 'Signing in...'))
                        : (isSignUpMode ? tx('创建并连接', 'Create & Connect') : tx('登录并连接', 'Sign In & Connect'))}
                    </button>
                  </div>
                </form>
              </div>
            ) : (
              <div className="cloud-account-summary">
                <div className="cloud-status-head">
                  <span className="cloud-status-icon">C</span>
                  <div>
                    <div className="cloud-status-title">{tx('已连接官方云账号', 'Official Cloud Connected')}</div>
                    <div className="cloud-status-subtitle">{tx(`账号：${cloudAccountLabel}`, `Account: ${cloudAccountLabel}`)}</div>
                  </div>
                </div>
                <div className="cloud-quota-panel">
                  <div className="cloud-quota-row">
                    <span>{tx('官方云额度', 'Cloud quota')}</span>
                    <strong>
                      {cloudQuota
                        ? `${formatBytes(cloudQuota.storage_used_bytes, locale)} / ${formatBytes(cloudQuota.effective_storage_quota_bytes, locale)}`
                        : tx('等待云端返回', 'Waiting for cloud')}
                    </strong>
                  </div>
                  <div className="cloud-quota-bar" aria-hidden="true">
                    <div className="cloud-quota-fill" style={{ width: `${cloudUsagePercent}%` }} />
                  </div>
                  <div className="cloud-quota-meta">
                    <span>{cloudStatus?.api_base || ''}</span>
                    <span>{cloudQuota ? `${cloudUsagePercent.toFixed(cloudUsagePercent >= 10 ? 0 : 1)}%` : ''}</span>
                  </div>
                </div>
                <div className="modal-actions">
                  <button className="btn" type="button" onClick={() => setCloudDialogOpen(false)}>{tx('关闭', 'Close')}</button>
                  <button className="btn btn-danger" type="button" onClick={handleCloudLogout} disabled={syncLoading || pushLoading || pullLoading}>
                    {syncLoading ? tx('解除绑定中...', 'Disconnecting...') : tx('解除绑定', 'Disconnect')}
                  </button>
                </div>
              </div>
            )}
          </section>
        </div>
      )}
    </div>
  )
}

function slugFromEmail(value: string) {
  const prefix = value.trim().toLowerCase().split('@')[0] || ''
  return prefix.replace(/[^a-z0-9_-]/g, '').slice(0, 32)
}

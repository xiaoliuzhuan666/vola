import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  ArrowsClockwise,
  CaretDown,
  CaretRight,
  Check,
  FileText,
  FolderOpen,
  Lightning,
  ShieldCheck,
  WarningCircle,
  X,
} from '@phosphor-icons/react'
import {
  api,
  type ConversationArtifactReviewStatus,
  type ConversationStoragePolicy,
  type ConversationStoragePreferenceLevel,
  type ConversationStoragePreferenceResolution,
  type LocalConversation,
  type LocalConversationArtifact,
  type LocalConversationDetail,
  type LocalConversationDiscoveryStatus,
} from '../../api'
import { useI18n } from '../../i18n'
import './recent-conversations.css'

const STORAGE_OPTIONS: Array<{ value: Exclude<ConversationStoragePolicy, 'ASK'>; zh: string; en: string }> = [
  { value: 'LOCAL_INDEX_ONLY', zh: '仅本机索引', en: 'Local index only' },
  { value: 'HUB_INDEX', zh: '上传索引与产物关系', en: 'Upload index and artifact links' },
  { value: 'HUB_FULL', zh: '上传完整对话与产物关系', en: 'Upload full conversation and artifact links' },
]

function platformLabel(platform: string) {
  return platform === 'claude-code' ? 'Claude Code' : platform === 'codex' ? 'Codex' : platform
}

function formatActivity(value: string | undefined, locale: 'zh-CN' | 'en') {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString(locale === 'zh-CN' ? 'zh-CN' : 'en-US', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}

function formatBytes(value: number, locale: 'zh-CN' | 'en') {
  if (!value) return locale === 'zh-CN' ? '0 字节' : '0 bytes'
  if (value < 1024) return locale === 'zh-CN' ? `${value} 字节` : `${value} bytes`
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`
  return `${(value / 1024 / 1024).toFixed(1)} MB`
}

function relationshipLabel(value: string, tx: (zh: string, en: string) => string) {
  if (value === 'created') return tx('创建', 'Created')
  if (value === 'updated') return tx('修改', 'Updated')
  if (value === 'generated') return tx('生成', 'Generated')
  return tx('引用', 'Referenced')
}

function artifactGroupLabel(type: string, tx: (zh: string, en: string) => string) {
  if (type === 'skill') return tx('关联 Skill', 'Related Skills')
  if (type === 'decision') return tx('决策与经验', 'Decisions & Notes')
  if (type === 'report') return tx('关联报告', 'Related Reports')
  if (type === 'other') return tx('其他产物', 'Other Artifacts')
  return tx('关联文档', 'Related Documents')
}

function discoveryStateLabel(value: string, tx: (zh: string, en: string) => string) {
  if (value === 'running') return tx('扫描中', 'Scanning')
  if (value === 'done') return tx('已完成', 'Done')
  if (value === 'failed') return tx('失败', 'Failed')
  return tx('等待中', 'Pending')
}

function storagePolicyLabel(value: ConversationStoragePolicy, tx: (zh: string, en: string) => string) {
  if (value === 'LOCAL_INDEX_ONLY') return tx('仅本机索引', 'Local index only')
  if (value === 'HUB_INDEX') return tx('Hub 索引与产物关系', 'Hub index and artifact links')
  if (value === 'HUB_FULL') return tx('Hub 完整对话', 'Full Hub conversation')
  return tx('尚未设置', 'Not configured')
}

function preferenceScopeLabel(scope: string, tx: (zh: string, en: string) => string) {
  if (scope === 'account') return tx('本机账号默认', 'Local account default')
  if (scope === 'platform') return tx('平台默认', 'Platform default')
  if (scope === 'project') return tx('项目 + 平台', 'Project + platform')
  if (scope === 'conversation') return tx('当前对话', 'This conversation')
  return tx('未设置', 'Not configured')
}

function hubCopyModeLabel(mode: string, tx: (zh: string, en: string) => string) {
  if (mode === 'full') return tx('Hub 完整副本', 'Full Hub copy')
  if (mode === 'index') return tx('Hub 索引副本', 'Hub index copy')
  if (mode === 'partial') return tx('Hub 副本不完整', 'Partial Hub copy')
  if (mode === 'unknown') return tx('Hub 状态待确认', 'Hub state unknown')
  return tx('Hub 未保存副本', 'No Hub copy')
}

function displayArtifactsFor(detail: LocalConversationDetail | null) {
  if (!detail) return []
  const priority: Record<string, number> = { created: 4, updated: 3, generated: 2, referenced: 1 }
  const selected = new Map<string, LocalConversationArtifact>()
  for (const artifact of [...detail.confirmed_artifacts, ...detail.candidate_artifacts]) {
    const current = selected.get(artifact.source_path)
    const artifactScore = (priority[artifact.relationship] || 0) * 10 + artifact.confidence + (artifact.review_status === 'confirmed' ? 100 : 0)
    const currentScore = current
      ? (priority[current.relationship] || 0) * 10 + current.confidence + (current.review_status === 'confirmed' ? 100 : 0)
      : -1
    if (!current || artifactScore > currentScore) selected.set(artifact.source_path, artifact)
  }
  return Array.from(selected.values())
}

export default function RecentConversationsPage() {
  const { locale, tx } = useI18n()
  const [items, setItems] = useState<LocalConversation[]>([])
  const [selectedID, setSelectedID] = useState('')
  const [expandedID, setExpandedID] = useState('')
  const [detail, setDetail] = useState<LocalConversationDetail | null>(null)
  const [policyResolution, setPolicyResolution] = useState<ConversationStoragePreferenceResolution | null>(null)
  const [loading, setLoading] = useState(true)
  const [detailLoading, setDetailLoading] = useState(false)
  const [scan, setScan] = useState<LocalConversationDiscoveryStatus | null>(null)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [savingArtifact, setSavingArtifact] = useState('')
  const [savingPolicy, setSavingPolicy] = useState(false)
  const [savingPreference, setSavingPreference] = useState('')
  const [savingProject, setSavingProject] = useState(false)
  const [transcriptLoading, setTranscriptLoading] = useState(false)

  const loadList = useCallback(async (preferredID?: string) => {
    setLoading(true)
    setError('')
    try {
      const result = await api.listLocalConversations({ kind: 'user', limit: 100 })
      setItems(result.items || [])
      const nextID = preferredID || selectedID || result.items?.[0]?.id || ''
      setSelectedID(nextID)
      if (nextID) setExpandedID((current) => current || nextID)
    } catch (err: any) {
      setError(err?.message || tx('最近对话加载失败', 'Failed to load recent conversations'))
    } finally {
      setLoading(false)
    }
  }, [selectedID, tx])

  const loadDetail = useCallback(async (id: string) => {
    if (!id) {
      setDetail(null)
      setPolicyResolution(null)
      return
    }
    setDetailLoading(true)
    setError('')
    try {
      const [nextDetail, nextResolution] = await Promise.all([
        api.getLocalConversation(id),
        api.resolveLocalConversationStoragePreference(id),
      ])
      setDetail(nextDetail)
      setPolicyResolution(nextResolution)
    } catch (err: any) {
      setError(err?.message || tx('对话产物加载失败', 'Failed to load conversation artifacts'))
    } finally {
      setDetailLoading(false)
    }
  }, [tx])

  useEffect(() => { void loadList() }, [])
  useEffect(() => { void loadDetail(selectedID) }, [selectedID])

  useEffect(() => {
    if (!scan || scan.state !== 'running') return
    const timer = window.setInterval(async () => {
      try {
        const next = await api.getLocalConversationDiscovery(scan.job_id)
        setScan(next)
        if (next.state !== 'running') {
          window.clearInterval(timer)
          if (next.state === 'done') {
            const userCount = next.kind_counts?.user ?? next.discovered
            const relatedCount = (next.kind_counts?.subagent || 0) + (next.kind_counts?.automation || 0)
            setNotice(relatedCount
              ? tx(`已索引 ${userCount} 条主任务，另保留 ${relatedCount} 条子任务与自动任务。`, `Indexed ${userCount} primary conversations and retained ${relatedCount} subagent or automation conversations.`)
              : tx(`已索引 ${userCount} 条最近对话。`, `Indexed ${userCount} recent conversations.`))
            await loadList()
          } else {
            setError(Object.values(next.platform_errors || {}).join('；') || tx('最近对话整理失败', 'Conversation discovery failed'))
          }
        }
      } catch (err: any) {
        window.clearInterval(timer)
        setError(err?.message || tx('扫描状态读取失败', 'Failed to read discovery status'))
      }
    }, 1200)
    return () => window.clearInterval(timer)
  }, [scan?.job_id, scan?.state, loadList, tx])

  const startDiscovery = async (platform: 'codex' | 'claude-code' = 'codex') => {
    setError('')
    setNotice('')
    try {
      setScan(await api.startLocalConversationDiscovery({
        platforms: [platform],
        since_days: 30,
        include_artifact_analysis: true,
      }))
    } catch (err: any) {
      setError(err?.message || tx('最近对话扫描启动失败', 'Failed to start discovery'))
    }
  }

  const reviewArtifact = async (artifact: LocalConversationArtifact, reviewStatus: ConversationArtifactReviewStatus) => {
    if (!detail) return
    setSavingArtifact(artifact.id)
    setError('')
    try {
      await api.updateLocalConversationArtifact(detail.conversation.id, artifact.id, {
        review_status: reviewStatus,
        relationship: artifact.relationship,
        project_name: artifact.project_name,
      })
      await Promise.all([loadDetail(detail.conversation.id), loadList(detail.conversation.id)])
    } catch (err: any) {
      setError(err?.message || tx('产物关系更新失败', 'Failed to update artifact relation'))
    } finally {
      setSavingArtifact('')
    }
  }

  const savePolicy = async (policy: Exclude<ConversationStoragePolicy, 'ASK'>) => {
    if (!detail) return
    setSavingPolicy(true)
    setError('')
    try {
      const preview = await api.previewLocalConversationUpload({
        conversation_ids: [detail.conversation.id],
        policy,
      })
      if (preview.blocked) {
        throw new Error(preview.items.find((item) => item.blocked_reason)?.blocked_reason || tx('当前对话不能使用这个保存策略', 'This conversation cannot use the selected policy'))
      }
      const changes = [
        tx(`新增 ${preview.add_paths.length} 项`, `${preview.add_paths.length} additions`),
        tx(`更新 ${preview.update_paths.length} 项`, `${preview.update_paths.length} updates`),
        tx(`删除 ${preview.delete_paths.length} 项`, `${preview.delete_paths.length} deletions`),
        tx(`预计 ${formatBytes(preview.content_bytes, locale)}`, `Estimated ${formatBytes(preview.content_bytes, locale)}`),
      ]
      if (preview.sensitive_findings?.length) {
        changes.push(tx(`敏感提示：${preview.sensitive_findings.join('；')}`, `Sensitive findings: ${preview.sensitive_findings.join('; ')}`))
      }
      const confirmed = window.confirm(`${tx('确认应用保存策略？', 'Apply this storage policy?')}\n\n${changes.join('\n')}`)
      if (!confirmed) return
      await api.applyLocalConversationUpload(preview.preview_token)
      await Promise.all([loadDetail(detail.conversation.id), loadList(detail.conversation.id)])
      setNotice(policy === 'LOCAL_INDEX_ONLY'
        ? tx('Hub 副本已移除，本机索引仍保留。', 'The Hub copy was removed and the local index remains.')
        : policy === 'HUB_INDEX'
          ? tx('索引与产物关系已保存到 Hub，未保存完整对话。', 'The index and artifact links were saved to Hub without full conversation content.')
          : tx('完整对话与产物关系已保存到 Hub。', 'The full conversation and artifact links were saved to Hub.'))
    } catch (err: any) {
      setError(err?.message || tx('保存策略失败', 'Failed to save storage policy'))
    } finally {
      setSavingPolicy(false)
    }
  }

  const updatePreference = async (level: ConversationStoragePreferenceLevel, policy: string) => {
    if (!detail) return
    setSavingPreference(level.scope_type)
    setError('')
    try {
      const scope = {
        scope_type: level.scope_type,
        scope_key: level.scope_key,
        platform: level.platform,
      }
      if (policy) {
        await api.saveLocalConversationStoragePreference({
          ...scope,
          policy: policy as Exclude<ConversationStoragePolicy, 'ASK'>,
        })
      } else {
        await api.deleteLocalConversationStoragePreference(scope)
      }
      await Promise.all([loadDetail(detail.conversation.id), loadList(detail.conversation.id)])
      setNotice(tx('默认保存策略已更新；Hub 现有副本未自动改动。', 'The default storage policy was updated without changing the existing Hub copy.'))
    } catch (err: any) {
      setError(err?.message || tx('保存策略继承设置失败', 'Failed to update inherited storage policy'))
    } finally {
      setSavingPreference('')
    }
  }

  const updateProject = async (projectName: string) => {
    if (!detail) return
    const target = items.find((item) => item.project_name === projectName && item.project_root)
    if (!target?.project_root) return
    setSavingProject(true)
    setError('')
    try {
      await api.updateLocalConversationProject(detail.conversation.id, {
        project_name: projectName,
        project_root: target.project_root,
      })
      await Promise.all([loadList(detail.conversation.id), loadDetail(detail.conversation.id)])
      setNotice(tx('项目归属已人工修正，后续重新扫描会保留该选择。', 'Project assignment was corrected and will be preserved on future scans.'))
    } catch (err: any) {
      setError(err?.message || tx('项目归属更新失败', 'Failed to update project assignment'))
    } finally {
      setSavingProject(false)
    }
  }

  const loadHubTranscript = async () => {
    if (!detail) return
    setTranscriptLoading(true)
    setError('')
    try {
      setDetail(await api.getLocalConversation(detail.conversation.id, true))
    } catch (err: any) {
      setError(err?.message || tx('Hub 完整对话读取失败', 'Failed to load the full Hub conversation'))
    } finally {
      setTranscriptLoading(false)
    }
  }

  const selected = items.find((item) => item.id === selectedID) || null
  const projectName = selected?.project_name || tx('未归类项目', 'Unassigned project')
  const projectOptions = useMemo(() => {
    const options = new Map<string, string>()
    items.forEach((item) => {
      if (item.project_name && item.project_root && !options.has(item.project_name)) options.set(item.project_name, item.project_root)
    })
    return Array.from(options.entries()).map(([name, root]) => ({ name, root }))
  }, [items])
  const displayArtifacts = useMemo(() => displayArtifactsFor(detail), [detail])
  const expandedArtifacts = expandedID === selectedID
    ? displayArtifacts.slice(0, 6)
    : []
  const groupedArtifacts = useMemo(() => {
    const groups = new Map<string, LocalConversationArtifact[]>()
    displayArtifacts.forEach((artifact) => groups.set(artifact.artifact_type, [...(groups.get(artifact.artifact_type) || []), artifact]))
    return Array.from(groups.entries())
  }, [displayArtifacts])

  return (
    <div className="recent-conversations-page">
      <section className="recent-conversations-list-pane">
        <header className="recent-conversations-project-head">
          <div><strong>{projectName}</strong><span>{tx('项目资产总览', 'Project asset overview')}</span></div>
          <button type="button" title={tx('扫描 Codex 最近对话', 'Scan recent Codex conversations')} onClick={() => void startDiscovery('codex')} disabled={scan?.state === 'running'}>
            <ArrowsClockwise className={scan?.state === 'running' ? 'is-spinning' : ''} />
          </button>
        </header>
        <div className="recent-conversations-section-title">
          <span>{tx('最近任务', 'Recent conversations')}</span><em>{items.length}</em>
        </div>
        {scan ? (
          <div className="recent-conversations-scan-state">
            {scan.platforms.map((platform) => (
              <span className={scan.platform_states[platform] === 'failed' ? 'is-error' : ''} key={platform}>
                <strong>{platformLabel(platform)}</strong>
                {discoveryStateLabel(scan.platform_states[platform], tx)}{scan.discovered ? ` · ${scan.discovered}` : ''}
                {scan.platform_errors?.[platform] ? <small>{scan.platform_errors[platform]}</small> : null}
              </span>
            ))}
          </div>
        ) : null}
        <div className="recent-conversations-source-support">
          <span><strong>Codex</strong><em>{tx('支持扫描', 'Supported')}</em></span>
          <span><strong>Claude Code</strong><em>{tx('支持扫描', 'Supported')}</em></span>
          <span className="is-unsupported">
            <strong>Cursor</strong><em>{tx('当前版本暂不支持', 'Current version unsupported')}</em>
            <small>{tx('Cursor 尚未提供 Vola 可依赖的会话导出或本机数据格式；不会读取其数据库、缓存或内部文件。', 'Cursor does not provide a conversation export or local data contract Vola can rely on. Its databases, caches, and internal files are not read.')}</small>
          </span>
        </div>
        {loading ? <div className="recent-conversations-empty">{tx('正在读取本机索引...', 'Loading local index...')}</div> : null}
        {!loading && !items.length ? (
          <div className="recent-conversations-empty">
            <FolderOpen weight="duotone" />
            <strong>{tx('还没有最近对话索引', 'No recent conversation index')}</strong>
            <p>{tx('扫描 Codex 最近 30 天主任务。子任务和自动任务会保留关系，但不会占用主列表。扫描只写入本机索引。', 'Scan primary Codex conversations from the last 30 days. Subagent and automation relationships are retained without filling the primary list. Discovery only writes a local index.')}</p>
            <button className="btn btn-primary" type="button" onClick={() => void startDiscovery('codex')} disabled={scan?.state === 'running'}>
              {scan?.state === 'running' ? tx('扫描中...', 'Scanning...') : tx('扫描 Codex', 'Scan Codex')}
            </button>
          </div>
        ) : null}
        <div className="recent-conversations-list">
          {items.map((item) => {
            const active = item.id === selectedID
            const expanded = item.id === expandedID
            return (
              <article className={active ? 'is-active' : ''} key={item.id}>
                <button className="recent-conversations-row" type="button" onClick={() => {
                  setSelectedID(item.id)
                  setExpandedID(expanded ? '' : item.id)
                }}>
                  {expanded ? <CaretDown /> : <CaretRight />}
                  <span>
                    <strong>{item.title}</strong>
                    <small>{platformLabel(item.platform)} · {item.project_name || tx('未归类', 'Unassigned')} · {formatActivity(item.updated_at, locale)} · {item.document_count} {tx('文档', 'docs')} · {item.skill_count} Skill · {storagePolicyLabel(item.effective_policy || 'ASK', tx)}</small>
                  </span>
                  <em>{item.candidate_artifact_count ? tx('待整理', 'Review') : tx('已索引', 'Indexed')}</em>
                </button>
                {active && expanded && expandedArtifacts.length ? (
                  <div className="recent-conversations-expanded">
                    {expandedArtifacts.map((artifact) => <button type="button" key={artifact.id} title={artifact.source_path}><FileText /><span>{artifact.display_name}</span></button>)}
                  </div>
                ) : null}
              </article>
            )
          })}
        </div>
        <footer>
          <button type="button" onClick={() => void startDiscovery('codex')} disabled={scan?.state === 'running'}>
            <ArrowsClockwise /> {scan?.state === 'running' ? tx('正在扫描...', 'Scanning...') : tx('重新扫描 Codex', 'Refresh Codex')}
          </button>
          <button className="is-secondary" type="button" onClick={() => void startDiscovery('claude-code')} disabled={scan?.state === 'running'}>
            {tx('扫描 Claude Code', 'Scan Claude Code')}
          </button>
        </footer>
      </section>

      <section className="recent-conversations-detail-pane">
        {error ? <div className="recent-conversations-alert is-error"><WarningCircle />{error}</div> : null}
        {notice ? <div className="recent-conversations-alert"><Check />{notice}</div> : null}
        {!selected ? (
          <div className="recent-conversations-detail-empty"><FolderOpen weight="duotone" /><strong>{tx('选择一条最近对话', 'Select a recent conversation')}</strong></div>
        ) : (
          <>
            <header className="recent-conversations-detail-head">
              <div>
                <span>{projectName} / {tx('任务对话', 'Conversation artifacts')}</span>
                <h1>{selected.title}</h1>
                <p>{selected.summary || tx('展开查看这次对话产生、修改或引用的资料。', 'Review files created, updated, or referenced by this conversation.')}</p>
              </div>
              <div>
                <span className="recent-conversations-status">{selected.hub_content_available && !selected.content_available
                  ? tx('Hub 存档', 'Hub archive')
                  : selected.scan_status === 'missing'
                    ? tx('来源失效', 'Source missing')
                    : selected.content_available
                    ? tx('已索引', 'Indexed')
                      : tx('仅索引', 'Metadata only')}</span>
                <button className="btn btn-primary" type="button" disabled={!detail?.candidate_artifacts.length} onClick={() => detail?.candidate_artifacts[0] && void reviewArtifact(detail.candidate_artifacts[0], 'confirmed')}>
                  <ShieldCheck /> {tx('收纳本次经验', 'Review artifacts')}
                </button>
              </div>
            </header>

            <div className="recent-conversations-detail-content">
              <section>
                <h2>{tx('任务上下文', 'Conversation context')}</h2>
                <dl className="recent-conversations-context-card">
                  <div><dt>{tx('来源 Agent', 'Source agent')}</dt><dd>{platformLabel(selected.platform)}</dd></div>
                  <div><dt>{tx('最近活动', 'Latest activity')}</dt><dd>{formatActivity(selected.updated_at, locale)} · {selected.message_count} {tx('条消息', 'messages')}</dd></div>
                  <div className="recent-conversations-project-row"><dt>{tx('所属项目', 'Project')}</dt><dd>
                    <select value={selected.project_name || ''} disabled={savingProject || !projectOptions.length} onChange={(event) => void updateProject(event.target.value)}>
                      {!selected.project_name ? <option value="">{tx('未归类项目', 'Unassigned project')}</option> : null}
                      {projectOptions.map((option) => <option value={option.name} key={`${option.name}:${option.root}`}>{option.name}</option>)}
                    </select>
                    <small>{selected.project_origin === 'user' ? tx('人工修正', 'User corrected') : tx('来自会话工作目录', 'From conversation workspace')}</small>
                  </dd></div>
                  <div><dt>{tx('本机来源', 'Local source')}</dt><dd>{selected.content_available
                      ? tx('完整内容可读取', 'Full content available')
                      : selected.hub_content_available
                        ? tx('本机源不可用，Hub 完整副本可读取', 'Local source unavailable; full Hub copy available')
                        : selected.scan_status === 'missing'
                          ? tx('来源文件已失效', 'Source file missing')
                          : tx('已建立索引，完整内容未分析', 'Indexed; full content was not analyzed')}</dd></div>
                  <div><dt>{tx('索引来源', 'Index origin')}</dt><dd>{selected.import_origin?.includes('legacy_hub_archive')
                    ? tx('旧 Hub 会话自动回填', 'Backfilled from a legacy Hub archive')
                    : selected.import_origin?.includes('hub_sync') && !selected.import_origin?.includes('local_scan')
                      ? tx('从 Hub 同步到这台设备', 'Synced from Hub to this device')
                      : tx('本机 Agent 扫描', 'Local agent discovery')}</dd></div>
                  <div className="recent-conversations-policy-row">
                    <dt>{tx('Hub 当前状态', 'Current Hub state')}</dt>
                    <dd>
                      <strong>{hubCopyModeLabel(policyResolution?.hub_copy.mode || (selected.hub_bundle_path ? (selected.hub_content_available ? 'full' : 'index') : 'none'), tx)}</strong>
                      {selected.hub_content_available
                        ? <small>{tx('Hub 完整副本可用', 'Full Hub copy available')}</small>
                        : detail?.hub_uploaded
                          ? <small>{tx('Hub 索引可用', 'Hub index available')}</small>
                          : <small>{tx('Hub 未保存副本', 'No Hub copy')}</small>}
                      {selected.hub_content_available && !detail?.transcript ? (
                        <button type="button" disabled={transcriptLoading} onClick={() => void loadHubTranscript()}>
                          {transcriptLoading ? tx('读取中...', 'Loading...') : tx('查看完整对话', 'View full conversation')}
                        </button>
                      ) : null}
                    </dd>
                  </div>
                </dl>
              </section>

              {policyResolution ? (
                <section>
                  <h2>{tx('保存策略继承', 'Storage policy inheritance')}</h2>
                  <div className="recent-conversations-preference-card">
                    {policyResolution.levels.map((level) => (
                      <label className={!level.scope_key ? 'is-disabled' : ''} key={level.scope_type}>
                        <span>
                          <strong>{preferenceScopeLabel(level.scope_type, tx)}</strong>
                          <small>{level.scope_type === 'account'
                            ? tx('这台设备上所有 Agent 的默认值', 'Default for all agents on this device')
                            : level.scope_type === 'platform'
                              ? platformLabel(level.platform || selected.platform)
                              : level.scope_type === 'project'
                                ? (selected.project_name || tx('当前对话未归类项目', 'This conversation has no project'))
                                : tx('优先级最高，可恢复继承', 'Highest priority; can return to inheritance')}</small>
                        </span>
                        <select
                          value={level.configured ? level.policy : ''}
                          disabled={!level.scope_key || savingPreference === level.scope_type}
                          onChange={(event) => void updatePreference(level, event.target.value)}
                        >
                          <option value="">{level.scope_type === 'account' ? tx('未设置', 'Not configured') : tx('继承上一级', 'Inherit')}</option>
                          {STORAGE_OPTIONS.map((option) => <option value={option.value} key={option.value}>{tx(option.zh, option.en)}</option>)}
                        </select>
                      </label>
                    ))}
                    <div className="recent-conversations-effective-policy">
                      <span>
                        <strong>{tx('当前有效策略', 'Effective policy')}</strong>
                        <small>{storagePolicyLabel(policyResolution.effective_policy, tx)} · {preferenceScopeLabel(policyResolution.effective_origin, tx)}</small>
                      </span>
                      <button
                        className="btn btn-primary"
                        type="button"
                        disabled={savingPolicy || !policyResolution.needs_apply}
                        onClick={() => policyResolution.effective_policy !== 'ASK' && void savePolicy(policyResolution.effective_policy as Exclude<ConversationStoragePolicy, 'ASK'>)}
                      >
                        {tx('预览并应用到当前对话', 'Preview and apply to this conversation')}
                      </button>
                    </div>
                    <p>{tx('父级设置只决定默认值；已有 Hub 副本必须经过预览确认才会上传、降级或删除。', 'Parent settings only define defaults. Existing Hub copies require a confirmed preview before upload, downgrade, or deletion.')}</p>
                  </div>
                </section>
              ) : null}

              {detail?.transcript ? (
                <section>
                  <h2>{tx('Hub 完整对话', 'Full Hub conversation')}</h2>
                  <pre className="recent-conversations-transcript">{detail.transcript}</pre>
                </section>
              ) : null}

              {detailLoading ? <div className="recent-conversations-detail-empty">{tx('正在识别产物...', 'Loading artifacts...')}</div> : null}
              {!detailLoading && detail && !groupedArtifacts.length ? (
                <div className="recent-conversations-detail-empty"><FileText /><strong>{tx('未发现明确产物', 'No explicit artifacts found')}</strong><p>{tx('这条对话仍保留在本机索引中。', 'The conversation remains in the local index.')}</p></div>
              ) : null}
              {!detailLoading && groupedArtifacts.map(([type, artifacts]) => (
                <section key={type}>
                  <h2>{artifactGroupLabel(type, tx)}</h2>
                  <div className="recent-conversations-artifact-card">
                    {artifacts.map((artifact) => (
                      <div key={artifact.id}>
                        {type === 'skill' ? <Lightning /> : <FileText />}
                        <span title={artifact.source_path}><strong>{artifact.display_name}</strong><small>{relationshipLabel(artifact.relationship, tx)} · {artifact.available ? tx('原文可用', 'Source available') : tx('原文失效', 'Source unavailable')} · {Math.round(artifact.confidence * 100)}%</small></span>
                        {artifact.review_status === 'candidate' ? (
                          <div className="recent-conversations-artifact-actions">
                            <button type="button" disabled={savingArtifact === artifact.id} title={tx('确认关系', 'Confirm relation')} onClick={() => void reviewArtifact(artifact, 'confirmed')}><Check /></button>
                            <button type="button" disabled={savingArtifact === artifact.id} title={tx('移除关系', 'Reject relation')} onClick={() => void reviewArtifact(artifact, 'rejected')}><X /></button>
                          </div>
                        ) : <em>{tx('已确认', 'Confirmed')}</em>}
                      </div>
                    ))}
                  </div>
                </section>
              ))}
            </div>
          </>
        )}
      </section>
    </div>
  )
}

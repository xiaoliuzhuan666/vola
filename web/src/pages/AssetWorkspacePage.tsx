import { useEffect, useMemo, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { api, type DashboardStats, type LocalToolStatusResponse } from '../api'
import { useI18n } from '../i18n'

type AssetTab = 'skills' | 'mcp' | 'prompts'

const emptyStats: DashboardStats = {
  connections: 0,
  files: 0,
  projects: 0,
  conversations: 0,
  skills: 0,
  memory: 0,
  profile: 0,
  weekly_activity: [],
  pending: [],
}

const SHORT_FORM_PACKS = [
  {
    id: 'question-pack',
    titleZh: '问题卡',
    titleEn: 'Question card',
    body: `# 当前问题

- 我想解决：
- 现在约束：
- 先读这几份资料：
- 读完输出什么：`,
  },
  {
    id: 'decision-pack',
    titleZh: '决策卡',
    titleEn: 'Decision card',
    body: `# 决策

- 结论：
- 依据：
- 影响：
- 待验证：`,
  },
  {
    id: 'handoff-pack',
    titleZh: '交接卡',
    titleEn: 'Handoff card',
    body: `# 交接

- 当前进度：
- 关键路径：
- 风险：
- 下一步：`,
  },
]

function assetTabFromSearch(search: string): AssetTab {
  const tab = new URLSearchParams(search).get('tab')
  if (tab === 'mcp' || tab === 'prompts') return tab
  return 'skills'
}

function localToolModeLabel(item: LocalToolStatusResponse['platforms'][number], tx: (zh: string, en: string) => string) {
  if (item.auto_sync_supported) return tx('可自动同步', 'Auto sync')
  if (item.export_supported) return tx('只导出', 'Export only')
  return tx('手工处理', 'Manual')
}

function localToolStatusLabel(item: LocalToolStatusResponse['platforms'][number], tx: (zh: string, en: string) => string) {
  if (item.connected) return tx('已连接', 'Connected')
  if (item.installed) return tx('已安装', 'Installed')
  return tx('未检测', 'Not detected')
}

function localToolName(item: LocalToolStatusResponse['platforms'][number]) {
  if (item.id === 'claude-code') return 'Claude Code'
  if (item.id === 'gemini-cli') return 'Gemini CLI'
  if (item.id === 'cursor-agent') return 'Cursor'
  return item.name || item.id
}

export default function AssetWorkspacePage() {
  const { tx } = useI18n()
  const location = useLocation()
  const navigate = useNavigate()
  const [tab, setTab] = useState<AssetTab>(() => assetTabFromSearch(location.search))
  const [stats, setStats] = useState<DashboardStats>(emptyStats)
  const [localTools, setLocalTools] = useState<LocalToolStatusResponse | null>(null)
  const [pendingGrowthProposalCount, setPendingGrowthProposalCount] = useState(0)
  const [loading, setLoading] = useState(true)
  const [copiedPack, setCopiedPack] = useState('')

  useEffect(() => {
    setTab(assetTabFromSearch(location.search))
  }, [location.search])

  useEffect(() => {
    let active = true
    const load = async () => {
      setLoading(true)
      const [statsResult, toolsResult, proposalsResult] = await Promise.allSettled([
        api.getStats(),
        api.getLocalToolsStatus(),
        api.getGrowthProposals(undefined, 'pending_review'),
      ])
      if (!active) return
      if (statsResult.status === 'fulfilled') setStats(statsResult.value || emptyStats)
      if (toolsResult.status === 'fulfilled') setLocalTools(toolsResult.value || null)
      if (proposalsResult.status === 'fulfilled') setPendingGrowthProposalCount(proposalsResult.value?.proposals?.length || 0)
      setLoading(false)
    }
    void load()
    return () => {
      active = false
    }
  }, [])

  const toolItems = useMemo(() => (localTools?.platforms || []).slice().sort((left, right) => {
    const leftScore = Number(!!left.connected) * 2 + Number(!!left.installed)
    const rightScore = Number(!!right.connected) * 2 + Number(!!right.installed)
    return rightScore - leftScore
  }), [localTools])

  const connectedTools = toolItems.filter((item) => item.connected).length
  const managedTools = toolItems.filter((item) => item.auto_sync_supported).length
  const toolAttentionCount = toolItems.filter((item) => !item.connected && (item.installed || item.auto_sync_supported || item.export_supported)).length
  const longContextCount = (stats.memory || 0) + (stats.profile || 0) + (stats.projects || 0)
  const assetActionItems = [
    {
      key: 'save',
      stage: tx('保存', 'Save'),
      title: tx('把项目 Markdown 变成 Vola 资料', 'Turn project Markdown into Vola material'),
      body: tx(
        '扫描 Codex 项目，保留原路径和 Git 状态，再保存可云同步副本。',
        'Scan Codex projects, keep source paths and Git state, then save cloud-syncable copies.',
      ),
      metric: stats.projects || 0,
      metricLabel: tx('项目资料', 'project assets'),
      to: '/project-docs',
      primary: true,
    },
    {
      key: 'sync',
      stage: tx('同步', 'Sync'),
      title: tx('把可用 Skill 同步到 AI 工具', 'Sync usable skills to AI tools'),
      body: tx(
        '确认 Skill 来源、分配目标和本机写入边界，再同步到 Codex 或 Claude Code。',
        'Confirm source, assignment target, and local write boundary before syncing to Codex or Claude Code.',
      ),
      metric: managedTools,
      metricLabel: tx('自动同步工具', 'auto-sync tools'),
      to: '/skills?tab=assignments',
    },
    {
      key: 'mcp',
      stage: tx('识别', 'Identify'),
      title: tx('检查 MCP 连接和边界', 'Check MCP connections and boundaries'),
      body: tx(
        '看清哪些 MCP 已连接、哪些只适合导出说明、哪些需要人工处理。',
        'See which MCP connections are live, export-only, or need manual handling.',
      ),
      metric: toolAttentionCount,
      metricLabel: tx('需检查', 'to check'),
      to: '/mcp-hub',
    },
    {
      key: 'use',
      stage: tx('使用', 'Use'),
      title: tx('把长期上下文交给 AI 使用', 'Hand long-term context to AI'),
      body: tx(
        '用 profile、memory、项目资料和短知识包生成可直接给 Codex 的上下文。',
        'Use profile, memory, project material, and short packs as Codex-ready context.',
      ),
      metric: longContextCount,
      metricLabel: tx('上下文资产', 'context assets'),
      to: '/assets?tab=prompts',
    },
    {
      key: 'evolve',
      stage: tx('进化', 'Evolve'),
      title: tx('审查学习提案', 'Review learning proposals'),
      body: tx(
        '把使用痕迹转成待审提案，确认后再更新 Skill、MCP 说明或项目资料。',
        'Turn usage signals into proposals, then update skills, MCP notes, or project material after review.',
      ),
      metric: pendingGrowthProposalCount,
      metricLabel: tx('待审', 'pending'),
      to: '/growth-proposals?status=pending_review',
    },
  ]

  const updateTab = (nextTab: AssetTab) => {
    const params = new URLSearchParams(location.search)
    if (nextTab === 'skills') params.delete('tab')
    else params.set('tab', nextTab)
    navigate({ pathname: '/assets', search: params.toString() ? `?${params.toString()}` : '' }, { replace: true })
  }

  const copyPack = async (id: string, value: string) => {
    try {
      await navigator.clipboard.writeText(value)
      setCopiedPack(id)
      window.setTimeout(() => setCopiedPack(''), 1600)
    } catch {}
  }

  if (loading) {
    return <div className="page-loading">{tx('加载资产工作台中...', 'Loading assets...')}</div>
  }

  return (
    <div className="page asset-workspace-page">
      <div className="page-header compact-header">
        <div>
          <h2>{tx('资产工作台', 'Assets')}</h2>
          <p className="page-subtitle">
            {tx(
              'Vola 的核心不是另一个 AI 客户端，而是把 Skill、MCP、短格式知识包和团队沉淀放进同一个 Hub。',
              'Vola is not another AI client. It keeps skills, MCP, short knowledge packs, and team material in one hub.',
            )}
          </p>
        </div>
        <div className="page-actions">
          <Link className="btn" to="/team">{tx('打开团队资产', 'Open team assets')}</Link>
          <Link className="btn btn-primary" to={tab === 'mcp' ? '/mcp-hub' : '/skills'}>
            {tab === 'mcp' ? tx('进入 MCP 详情', 'Open MCP details') : tx('进入 Skill 详情', 'Open skill details')}
          </Link>
        </div>
      </div>

      <section className="asset-focus-strip" aria-label={tx('资产状态', 'Asset status')}>
        <div className="asset-focus-item">
          <span>{tx('Skill', 'Skills')}</span>
          <strong>{stats.skills}</strong>
          <small>{tx('已收进 Hub', 'stored in hub')}</small>
        </div>
        <div className="asset-focus-item">
          <span>{tx('AI 工具', 'AI tools')}</span>
          <strong>{connectedTools}</strong>
          <small>{tx('当前已连接', 'currently connected')}</small>
        </div>
        <div className="asset-focus-item">
          <span>{tx('本机同步', 'Local sync')}</span>
          <strong>{managedTools}</strong>
          <small>{tx('支持自动写入', 'support auto sync')}</small>
        </div>
        <div className="asset-focus-item">
          <span>{tx('项目文档', 'Project docs')}</span>
          <strong>{stats.projects}</strong>
          <small>{tx('可继续沉淀', 'ready to compile')}</small>
        </div>
      </section>

      <section className="agent-asset-action-board" aria-label={tx('资产行动队列', 'Asset action queue')}>
        <div className="agent-asset-action-board-head">
          <div>
            <span>{tx('待处理', 'Pending')}</span>
            <h3>{tx('资产操作', 'Asset actions')}</h3>
            <p>{tx('常用入口和需要处理的项目。', 'Common actions and items that need attention.')}</p>
          </div>
          <Link className="btn btn-sm" to="/skills?tab=learning">{tx('查看学习页', 'Open learning')}</Link>
        </div>
        <div className="agent-asset-action-grid">
          {assetActionItems.map((item) => (
            <Link key={item.key} className={item.primary ? 'agent-asset-action-card is-primary' : 'agent-asset-action-card'} to={item.to}>
              <div>
                <em>{item.stage}</em>
                <strong>{item.title}</strong>
                <p>{item.body}</p>
              </div>
              <span>
                <b>{item.metric}</b>
                <small>{item.metricLabel}</small>
              </span>
            </Link>
          ))}
        </div>
      </section>

      <section className="asset-tab-shell">
        <div className="asset-tabbar" role="tablist" aria-label={tx('资产类别', 'Asset tabs')}>
          <button type="button" role="tab" aria-selected={tab === 'skills'} className={tab === 'skills' ? 'is-active' : ''} onClick={() => updateTab('skills')}>
            Skill
          </button>
          <button type="button" role="tab" aria-selected={tab === 'mcp'} className={tab === 'mcp' ? 'is-active' : ''} onClick={() => updateTab('mcp')}>
            MCP
          </button>
          <button type="button" role="tab" aria-selected={tab === 'prompts'} className={tab === 'prompts' ? 'is-active' : ''} onClick={() => updateTab('prompts')}>
            {tx('短格式知识包', 'Short packs')}
          </button>
        </div>

        {tab === 'skills' ? (
          <div className="asset-panel-grid">
            <section className="materials-panel asset-panel">
              <div className="materials-panel-head">
                <div>
                  <h3>{tx('Skill 资产', 'Skill assets')}</h3>
                  <p>{tx('这里管理能被 Codex、Claude Code 和团队重复使用的工作方法。', 'Manage reusable operating methods for Codex, Claude Code, and your team.')}</p>
                </div>
              </div>
              <div className="asset-checklist">
                <div><strong>{stats.skills}</strong><span>{tx('Hub 里的 Skill 总数', 'skills currently in the hub')}</span></div>
                <div><strong>{tx('个人 + 团队', 'Personal + team')}</strong><span>{tx('先决定来源，再决定要不要同步到本机。', 'Choose the source first, then decide whether it should sync locally.')}</span></div>
                <div><strong>{tx('先小后大', 'Start small')}</strong><span>{tx('先确认一个 Skill 真能帮你完成任务，再继续堆更多。', 'Confirm one skill helps complete a task before collecting more.')}</span></div>
              </div>
              <div className="asset-action-row">
                <Link className="btn btn-primary" to="/skills">{tx('管理 Skill', 'Manage skills')}</Link>
                <Link className="btn" to="/import/skills">{tx('导入 Skill', 'Import skills')}</Link>
                <Link className="btn" to="/team">{tx('查看团队 Skill', 'View team skills')}</Link>
              </div>
            </section>

            <section className="materials-panel asset-panel">
              <div className="materials-panel-head">
                <div>
                  <h3>{tx('为什么这是 Vola 的核心', 'Why this is a Vola core')}</h3>
                  <p>{tx('市面上很多产品负责“让 AI 动起来”，Vola 更重要的是把你反复验证过的方法收好、共享好、同步好。', 'Many tools focus on making AI act. Vola focuses on storing, sharing, and syncing the methods you have already verified.')}</p>
                </div>
              </div>
              <div className="asset-compact-note-list">
                <span>{tx('Skill 不是素材卡片，而是可执行的方法。', 'A skill is not content, it is executable operating knowledge.')}</span>
                <span>{tx('团队共享的价值，不在于数量，而在于谁维护、谁在用、是否已同步。', 'Team value comes from ownership, adoption, and sync state, not quantity.')}</span>
                <span>{tx('每个 Skill 都要能回答：什么时候用、为什么用、交给哪个 AI 工具。', 'Every skill should say when to use it, why, and which AI tool should receive it.')}</span>
              </div>
            </section>
          </div>
        ) : null}

        {tab === 'mcp' ? (
          <div className="asset-panel-grid">
            <section className="materials-panel asset-panel">
              <div className="materials-panel-head">
                <div>
                  <h3>{tx('MCP 资产', 'MCP assets')}</h3>
                  <p>{tx('Vola 要帮你看清哪些连接是真的能用、同步到了哪里、哪些只适合导出说明。', 'Vola should make it obvious which connections really work, where they sync, and which remain export-only.')}</p>
                </div>
              </div>
              <div className="asset-tool-list">
                {toolItems.length ? toolItems.map((item) => (
                  <div key={item.id} className="asset-tool-row">
                    <div>
                      <strong>{localToolName(item)}</strong>
                      <small>{localToolModeLabel(item, tx)}</small>
                    </div>
                    <div className="asset-tool-meta">
                      <span>{localToolStatusLabel(item, tx)}</span>
                      <small>{item.next_action || item.status_label}</small>
                    </div>
                  </div>
                )) : (
                  <div className="asset-empty-note">{tx('当前环境还没有可展示的本机工具状态。', 'No local tool status is available yet.')}</div>
                )}
              </div>
              <div className="asset-action-row">
                <Link className="btn btn-primary" to="/mcp-hub">{tx('管理 MCP', 'Manage MCP')}</Link>
                <Link className="btn" to="/team">{tx('查看团队 MCP', 'View team MCP')}</Link>
              </div>
            </section>

            <section className="materials-panel asset-panel">
              <div className="materials-panel-head">
                <div>
                  <h3>{tx('同步边界', 'Sync boundary')}</h3>
                  <p>{tx('MCP 最容易让人糊涂的不是配置语法，而是边界。Vola 应该把边界讲短、讲清楚。', 'The confusing part of MCP is not syntax, it is boundary. Vola should keep that boundary short and explicit.')}</p>
                </div>
              </div>
              <div className="asset-compact-note-list">
                <span>{tx('这个 MCP 存在个人空间、团队空间，还是第三方服务。', 'Show whether an MCP lives in personal space, team space, or a third-party service.')}</span>
                <span>{tx('这个连接会不会写入本机配置，还是只生成导出说明。', 'Show whether a connection writes local config or only exports guidance.')}</span>
                <span>{tx('这个 MCP 是否能公开分享，还是只能团队内部使用。', 'Show whether it can be publicly shared or stays team-only.')}</span>
              </div>
            </section>
          </div>
        ) : null}

        {tab === 'prompts' ? (
          <div className="asset-panel-grid">
            <section className="materials-panel asset-panel">
              <div className="materials-panel-head">
                <div>
                  <h3>{tx('不要再写长篇总结', 'Stop defaulting to long summaries')}</h3>
                  <p>{tx('很多时候你需要的不是长文档，而是一张问题卡、一个决策卡，或者一段可直接贴给 Codex 的短提示词。', 'Often you do not need a long document. You need a question card, a decision card, or a short prompt you can paste into Codex.')}</p>
                </div>
              </div>
              <div className="asset-pack-list">
                {SHORT_FORM_PACKS.map((pack) => (
                  <div key={pack.id} className="asset-pack-card">
                    <div>
                      <strong>{tx(pack.titleZh, pack.titleEn)}</strong>
                      <pre>{pack.body}</pre>
                    </div>
                    <button className="btn btn-sm" type="button" onClick={() => void copyPack(pack.id, pack.body)}>
                      {copiedPack === pack.id ? tx('已复制', 'Copied') : tx('复制模板', 'Copy template')}
                    </button>
                  </div>
                ))}
              </div>
            </section>

            <section className="materials-panel asset-panel">
              <div className="materials-panel-head">
                <div>
                  <h3>{tx('更适合 Vola 的沉淀形式', 'A better Vola format')}</h3>
                  <p>{tx('Vola 更适合保存“可继续工作的最短上下文”，而不是把每次思考都变成长篇文档。', 'Vola works better when it stores the shortest context that still lets work continue.')}</p>
                </div>
              </div>
              <div className="asset-compact-note-list">
                <span>{tx('问题卡：当前问题、约束、先读哪些资料。', 'Question card: the problem, constraints, and what to read first.')}</span>
                <span>{tx('决策卡：结论、依据、影响、待验证。', 'Decision card: decision, evidence, impact, and what remains unverified.')}</span>
                <span>{tx('交接卡：当前进度、关键路径、风险、下一步。', 'Handoff card: current state, key paths, risks, and next action.')}</span>
              </div>
              <div className="asset-action-row">
                <Link className="btn btn-primary" to="/project-docs">{tx('打开项目文档', 'Open project docs')}</Link>
                <Link className="btn" to="/team">{tx('打开团队资料', 'Open team library')}</Link>
              </div>
            </section>
          </div>
        ) : null}
      </section>
    </div>
  )
}

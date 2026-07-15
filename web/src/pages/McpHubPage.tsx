import { useEffect, useState } from 'react'
import { useLocation } from 'react-router-dom'
import { CloudArrowDown, Key, Path, Plug, Plus } from '@phosphor-icons/react'
import { api, type LocalMCPServerConfig, type LocalMCPServersConfig, type LocalToolStatusResponse } from '../api'
import { useI18n } from '../i18n'

interface MCPClientStatus {
  id: string
  name: string
  installed: boolean
  registered: boolean
  config_path?: string
}

type ConfigMCPServer = LocalMCPServerConfig
type MCPServersConfig = LocalMCPServersConfig
type MCPAssetScope = 'local_only' | 'personal_devices' | 'team'

const MCP_ASSET_POLICY_PATH = '/projects/private-doc-library/.vola/asset-policies.json'

function pendingMCPAssetScope(search: string): MCPAssetScope | '' {
  const value = new URLSearchParams(search).get('scope') || ''
  return value === 'local_only' || value === 'personal_devices' || value === 'team' ? value : ''
}

function localPlatformLabel(platform: string) {
  if (platform === 'claude-code' || platform === 'claude') return 'Claude Code'
  if (platform === 'codex') return 'Codex'
  return platform
}

const localToolPlatformOrder = ['codex', 'claude-code', 'cursor-agent', 'gemini-cli']

function mcpServerNeedsDeviceSetup(server: ConfigMCPServer) {
  const envKeys = server.env_keys || Object.keys(server.env || {})
  const credentialKeys = new Set(server.credential_keys || [])
  const missingCredential = envKeys.some((key) => !credentialKeys.has(key) && !String(server.env?.[key] || '').trim())
  const hasPortablePath = [server.command, ...(server.args || [])]
    .some((value) => /\$\{VOLA_MCP_[A-Z0-9_]+\}/.test(String(value || '')))
  return server.ready_on_device === false || missingCredential || hasPortablePath
}

function localToolPlatformLabel(platform: string) {
  if (platform === 'codex') return 'Codex'
  if (platform === 'claude-code') return 'Claude Code'
  if (platform === 'cursor-agent') return 'Cursor'
  if (platform === 'gemini-cli') return 'Gemini CLI'
  return platform
}

export default function McpHubPage() {
  const { tx } = useI18n()
  const location = useLocation()

  // Clients Status State
  const [clients, setClients] = useState<MCPClientStatus[]>([])
  const [clientsLoading, setClientsLoading] = useState(true)

  // Config State
  const [config, setConfig] = useState<MCPServersConfig>({ version: '1.0.0', servers: [] })
  const [portableConfig, setPortableConfig] = useState<MCPServersConfig>({ version: 'vola.mcp-portable/v1', servers: [] })
  const [configLoading, setConfigLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [creating, setCreating] = useState(false)

  // Form State
  const [editingServer, setEditingServer] = useState<ConfigMCPServer | null>(null)
  const [formId, setFormId] = useState('')
  const [formName, setFormName] = useState('')
  const [formCommand, setFormCommand] = useState('')
  const [formArgsText, setFormArgsText] = useState('')
  const [formEnvText, setFormEnvText] = useState('')
  const [formEnabled, setFormEnabled] = useState(true)
  const [formError, setFormError] = useState('')

  // Messages
  const [message, setMessage] = useState<{ text: string; type: 'success' | 'error' } | null>(null)
  const [platformRefreshBusy, setPlatformRefreshBusy] = useState('')
  const [localToolsStatus, setLocalToolsStatus] = useState<LocalToolStatusResponse | null>(null)
  const [localToolsLoading, setLocalToolsLoading] = useState(true)
  const [activeSection, setActiveSection] = useState<'tools' | 'definitions'>('tools')

  const showMessage = (text: string, type: 'success' | 'error' = 'success') => {
    setMessage({ text, type })
    window.setTimeout(() => setMessage(null), 4000)
  }

  const loadLocalToolsStatus = () => {
    setLocalToolsLoading(true)
    return api.getLocalToolsStatus()
      .then((result) => setLocalToolsStatus(result))
      .catch((e) => {
        console.error('Failed to load local tools status:', e)
        setLocalToolsStatus(null)
      })
      .finally(() => setLocalToolsLoading(false))
  }

  const localToolPlatformMap = (localToolsStatus?.platforms || []).reduce<Record<string, LocalToolStatusResponse['platforms'][number]>>((acc, item) => {
    acc[item.id] = item
    return acc
  }, {})

  const localToolSyncModeLabel = (platform: LocalToolStatusResponse['platforms'][number]) => {
    if (platform.auto_sync_supported) return tx('可自动同步', 'Auto sync')
    if (platform.id === 'gemini-cli') return tx('手工处理', 'Manual')
    if (platform.export_supported) return tx('只导出', 'Export only')
    return tx('未支持', 'Unsupported')
  }

  const handleRefreshLocalPlatform = async (platform: 'codex' | 'claude-code') => {
    if (platformRefreshBusy) return
    setPlatformRefreshBusy(platform)
    try {
      const result = await api.refreshLocalPlatformConnection(platform)
      showMessage(tx(
        `${result.name || localPlatformLabel(result.platform)} 已刷新，本地配置会包含已发布的团队 MCP。`,
        `${result.name || localPlatformLabel(result.platform)} refreshed; the local config includes published team MCPs.`,
      ))
      void loadLocalToolsStatus()
    } catch (e: any) {
      showMessage(tx('刷新失败：', 'Refresh failed: ') + (e.message || e), 'error')
    } finally {
      setPlatformRefreshBusy('')
    }
  }

  // Load Claude clients status
  const loadClients = async () => {
    setClientsLoading(true)
    try {
      const data = await api.getLocalMCPClients()
      setClients(data)
    } catch (e) {
      console.error('Failed to load local MCP clients:', e)
    } finally {
      setClientsLoading(false)
    }
  }

  // Load runtime status through the device-local secret boundary.
  const loadConfig = async () => {
    setConfigLoading(true)
    try {
      const [runtimeConfig, portableResult] = await Promise.all([
        api.getLocalMCPServers(),
        api.getLocalMCPPortableServers(),
      ])
      setConfig(runtimeConfig)
      setPortableConfig({ version: portableResult.version || 'vola.mcp-portable/v1', servers: portableResult.servers || [] })
    } catch (e: any) {
      console.error('Failed to load mcp servers config:', e)
      showMessage(tx('无法读取当前设备的 MCP 配置。', 'Unable to load MCP configuration for this device.'), 'error')
    } finally {
      setConfigLoading(false)
    }
  }

  useEffect(() => {
    void loadClients()
    void loadConfig()
    void loadLocalToolsStatus()
  }, [])

  // The API encrypts credential values and returns only configured-key status.
  const saveConfig = async (newConfig: MCPServersConfig) => {
    setSaving(true)
    try {
      const saved = await api.updateLocalMCPServers(newConfig)
      setConfig(saved)
      showMessage(tx('配置保存成功！', 'Configuration saved successfully!'))
      return true
    } catch (e) {
      console.error('Failed to save config:', e)
      showMessage(tx('保存配置失败', 'Failed to save configuration'), 'error')
      return false
    } finally {
      setSaving(false)
    }
  }

  // Handle client register
  const handleRegister = async (clientId: string) => {
    try {
      const res = await api.registerLocalMCPClient(clientId)
      if (res.success) {
        showMessage(tx('成功注册到本地客户端！重启客户端即可生效。', 'Registered successfully! Restart the client to take effect.'))
        void loadClients()
      }
    } catch (e: any) {
      console.error('Register client failed:', e)
      showMessage(tx('注册失败：', 'Registration failed: ') + (e.message || e), 'error')
    }
  }

  // Handle client unregister
  const handleUnregister = async (clientId: string) => {
    try {
      const res = await api.unregisterLocalMCPClient(clientId)
      if (res.success) {
        showMessage(tx('注销成功！', 'Unregistered successfully!'))
        void loadClients()
      }
    } catch (e: any) {
      console.error('Unregister client failed:', e)
      showMessage(tx('注销失败：', 'Unregistration failed: ') + (e.message || e), 'error')
    }
  }

  // Toggle server enabled state
  const handleToggleServer = async (serverId: string) => {
    const updatedServers = config.servers.map((s) => {
      if (s.id === serverId) {
        if (!s.enabled && mcpServerNeedsDeviceSetup(s)) return s
        return { ...s, enabled: !s.enabled }
      }
      return s
    })
    const target = config.servers.find((server) => server.id === serverId)
    if (target && !target.enabled && mcpServerNeedsDeviceSetup(target)) {
      startEdit(target)
      showMessage(tx('请先填写当前设备的路径和凭证，再启用这个 MCP。', 'Fill in this device\'s paths and credentials before enabling this MCP.'), 'error')
      return
    }
    const newConfig = { ...config, servers: updatedServers }
    await saveConfig(newConfig)
  }

  // Delete server
  const handleDeleteServer = async (serverId: string) => {
    if (!window.confirm(tx(`确定要删除 MCP 服务 "${serverId}" 吗？`, `Are you sure you want to delete MCP server "${serverId}"?`))) {
      return
    }
    const updatedServers = config.servers.filter((s) => s.id !== serverId)
    const newConfig = { ...config, servers: updatedServers }
    await saveConfig(newConfig)
    if (editingServer?.id === serverId) {
      cancelEdit()
    }
  }

  // Start creating new server
  const startCreate = () => {
    setCreating(true)
    setEditingServer(null)
    setFormId('')
    setFormName('')
    setFormCommand('')
    setFormArgsText('')
    setFormEnvText('')
    setFormEnabled(true)
    setFormError('')
  }

  // Start editing existing server
  const startEdit = (server: ConfigMCPServer) => {
    setCreating(false)
    setEditingServer(server)
    setFormId(server.id)
    setFormName(server.name)
    setFormCommand(server.command)
    setFormArgsText(server.args.join('\n'))

    const envKeys = server.env_keys?.length ? server.env_keys : Object.keys(server.env || {})
    const envLines = envKeys
      .map((key) => `${key}=${server.credential_keys?.includes(key) ? '' : (server.env?.[key] || '')}`)
      .join('\n')
    setFormEnvText(envLines)
    setFormEnabled(server.enabled)
    setFormError('')
  }

  const cancelEdit = () => {
    setCreating(false)
    setEditingServer(null)
    setFormId('')
    setFormName('')
    setFormCommand('')
    setFormArgsText('')
    setFormEnvText('')
    setFormEnabled(true)
    setFormError('')
  }

  const persistMCPAssetScope = async (serverID: string, scope: MCPAssetScope) => {
    let policyNode: { content?: string; checksum?: string } | null = null
    try {
      policyNode = await api.getTree(MCP_ASSET_POLICY_PATH)
    } catch (err: any) {
      const detail = String(err?.message || err || '')
      if (err?.status !== 404 && !/not found|不存在/i.test(detail)) throw err
    }
    const parsed = JSON.parse(policyNode?.content || '{}')
    const policies = parsed?.policies && typeof parsed.policies === 'object' && !Array.isArray(parsed.policies)
      ? parsed.policies as Record<string, MCPAssetScope>
      : {}
    policies[`mcp:${serverID}`] = scope
    await api.writeTree(MCP_ASSET_POLICY_PATH, {
      content: `${JSON.stringify({ version: 'vola.asset-policies/v1', policies }, null, 2)}\n`,
      mimeType: 'application/json',
      expectedChecksum: policyNode?.checksum,
      metadata: {
        source: 'vola-mcp-hub',
        asset_type: 'sync_policy',
        sync_channel: 'vola-cloud',
        exclude_from_git: true,
        portable_copy: true,
      },
    })
  }

  // Submit form
  const handleSaveForm = async (e: React.FormEvent) => {
    e.preventDefault()
    setFormError('')

    const id = formId.trim()
    const name = formName.trim()
    const command = formCommand.trim()

    // Validation
    if (!id) {
      setFormError(tx('ID 不能为空', 'ID cannot be empty'))
      return
    }
    if (!/^[a-zA-Z0-9_-]+$/.test(id)) {
      setFormError(tx('ID 只能包含英文字母、数字、下划线和连字符', 'ID can only contain alphanumeric characters, underscores, and hyphens'))
      return
    }
    if (!name) {
      setFormError(tx('名称不能为空', 'Name cannot be empty'))
      return
    }
    if (!command) {
      setFormError(tx('执行命令不能为空', 'Command cannot be empty'))
      return
    }

    // Check duplicate ID
    const isNew = editingServer === null
    if (isNew && config.servers.some((s) => s.id === id)) {
      setFormError(tx('已存在相同 ID 的 MCP 服务', 'An MCP server with the same ID already exists'))
      return
    }

    // Parse args (split by newlines, filter empty)
    const args = formArgsText
      .split('\n')
      .map((line) => line.trim())
      .filter((line) => line.length > 0)

    // Parse env key-value pairs
    const env: Record<string, string> = {}
    const envLines = formEnvText.split('\n')
    for (const line of envLines) {
      const normalized = line.endsWith('\r') ? line.slice(0, -1) : line
      if (!normalized.trim()) continue
      const eqIdx = normalized.indexOf('=')
      if (eqIdx <= 0) {
        setFormError(tx(`环境变量格式错误: "${normalized}"。必须是 KEY=VALUE 格式。`, `Invalid environment variable format: "${normalized}". Must be KEY=VALUE.`))
        return
      }
      const k = normalized.substring(0, eqIdx).trim()
      const v = normalized.substring(eqIdx + 1)
      if (!k) {
        setFormError(tx(`环境变量的 Key 不能为空`, 'Environment variable Key cannot be empty'))
        return
      }
      if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(k)) {
        setFormError(tx(`环境变量名称无效：${k}`, `Invalid environment variable name: ${k}`))
        return
      }
      env[k] = v
    }

    const retainedCredentialKeys = new Set(editingServer?.credential_keys || [])
    const requiredEnvKeys = Array.from(new Set([...(editingServer?.env_keys || []), ...Object.keys(env)]))
    const missingEnvKeys = requiredEnvKeys.filter((key) => !String(env[key] || '').trim() && !retainedCredentialKeys.has(key))
    if (missingEnvKeys.length > 0) {
      setFormError(tx(
        `请填写当前设备的凭证：${missingEnvKeys.join(', ')}`,
        `Provide this device's credentials: ${missingEnvKeys.join(', ')}`,
      ))
      return
    }
    const pathValues = [command, ...args]
    if (pathValues.some((value) => /\$\{VOLA_MCP_[A-Z0-9_]+\}/.test(value))) {
      setFormError(tx('请把 VOLA_MCP 路径占位符替换为当前设备的真实命令或路径。', 'Replace every VOLA_MCP path placeholder with a command or path for this device.'))
      return
    }

    const newServer: ConfigMCPServer = {
      id,
      name,
      enabled: formEnabled,
      command,
      args,
      env,
      env_keys: Object.keys(env),
      credential_keys: editingServer?.credential_keys || [],
      required_bindings: [],
      ready_on_device: true,
    }

    let updatedServers: ConfigMCPServer[]
    if (isNew) {
      updatedServers = [...config.servers, newServer]
    } else {
      updatedServers = config.servers.map((s) => (s.id === editingServer.id ? newServer : s))
    }

    const newConfig = { ...config, servers: updatedServers }
    if (await saveConfig(newConfig)) {
      const scope = pendingMCPAssetScope(location.search)
      if (scope) {
        try {
          await persistMCPAssetScope(id, scope)
          window.sessionStorage.removeItem('vola.pending-sync-scope')
        } catch (err) {
          console.error('Failed to persist MCP asset scope', err)
          showMessage(tx('MCP 已保存，但同步范围记录失败；请到资料页重新选择。', 'The MCP was saved, but its sync scope could not be recorded. Choose it again in Library.'), 'error')
        }
      }
      cancelEdit()
    }
  }

  const restorePortableServer = async (server: ConfigMCPServer) => {
    const keys = server.env_keys?.length ? server.env_keys : Object.keys(server.env || {})
    const restored: ConfigMCPServer = {
      id: server.id,
      name: server.name,
      enabled: false,
      command: server.command,
      args: server.args || [],
      env: Object.fromEntries(keys.map((key) => [key, ''])),
      env_keys: keys,
      credential_keys: [],
      required_bindings: server.required_bindings || [],
      ready_on_device: false,
    }
    const existing = config.servers.some((item) => item.id === restored.id)
    const next = existing
      ? config.servers.map((item) => item.id === restored.id ? restored : item)
      : [...config.servers, restored]
    if (await saveConfig({ ...config, servers: next })) {
      startEdit(restored)
      showMessage(tx('MCP 定义已恢复到当前设备。请填写路径和凭证后再启用。', 'MCP definition restored to this device. Fill in paths and credentials before enabling it.'))
    }
  }

  const portableOnlyServers = portableConfig.servers.filter((server) => !config.servers.some((local) => local.id === server.id))

  useEffect(() => {
    if (new URLSearchParams(location.search).get('add') !== '1') return
    setActiveSection('definitions')
    setCreating(true)
    setEditingServer(null)
    setFormId('')
    setFormName('')
    setFormCommand('')
    setFormArgsText('')
    setFormEnvText('')
    setFormEnabled(true)
    setFormError('')
  }, [location.search])

  return (
    <div className="page materials-page mcp-hub-page">
      <header className="workspace-page-header mcp-page-header">
        <div>
          <span className="workspace-page-kicker">Vola</span>
          <h2>{tx('连接', 'Connections')}</h2>
          <p>
            {tx(
              '确认本机 AI 工具是否可用，并管理按设备配置的 MCP 定义。',
              'Check local AI tools and manage MCP definitions configured per device.'
            )}
          </p>
        </div>
      </header>

      {/* Global alert messages */}
      {message && (
        <div className={`notification-banner ${message.type === 'error' ? 'banner-error' : 'banner-success'}`}>
          <div className="banner-content">
            <span className="banner-icon">{message.type === 'error' ? <Key /> : <Plug />}</span>
            <p className="banner-text">{message.text}</p>
          </div>
        </div>
      )}

      <div className="workspace-tabs mcp-view-tabs" role="tablist" aria-label={tx('连接视图', 'Connection views')}>
        <button type="button" role="tab" aria-selected={activeSection === 'tools'} className={activeSection === 'tools' ? 'is-active' : ''} onClick={() => setActiveSection('tools')}>
          <span>{tx('AI 工具', 'AI tools')}</span><strong>{localToolsStatus?.platforms?.length || 0}</strong>
        </button>
        <button type="button" role="tab" aria-selected={activeSection === 'definitions'} className={activeSection === 'definitions' ? 'is-active' : ''} onClick={() => setActiveSection('definitions')}>
          <span>{tx('MCP 定义', 'MCP definitions')}</span><strong>{config.servers.length + portableOnlyServers.length}</strong>
        </button>
      </div>

      {activeSection === 'tools' && <>
      <section className="materials-panel mcp-platform-section">
        <div className="materials-panel-head">
          <div>
            <h3 className="card-title">{tx('本机 AI 工具', 'Local AI tools')}</h3>
            <p className="materials-section-copy">
              {tx(
                'Codex 和 Claude Code 可以直接刷新本机连接；Cursor 和 Gemini CLI 继续只导出，不会在这里改本机配置。',
                'Codex and Claude Code can refresh local connections directly; Cursor and Gemini CLI stay export-only and do not change local config here.',
              )}
            </p>
          </div>
          <div className="mcp-actions-wrap">
            <button className="btn btn-sm" type="button" disabled={platformRefreshBusy === 'codex'} onClick={() => { void handleRefreshLocalPlatform('codex') }}>
              {platformRefreshBusy === 'codex' ? tx('刷新中...', 'Refreshing...') : tx('刷新 Codex', 'Refresh Codex')}
            </button>
            <button className="btn btn-sm" type="button" disabled={platformRefreshBusy === 'claude-code'} onClick={() => { void handleRefreshLocalPlatform('claude-code') }}>
              {platformRefreshBusy === 'claude-code' ? tx('刷新中...', 'Refreshing...') : tx('刷新 Claude Code', 'Refresh Claude Code')}
            </button>
          </div>
        </div>
        <div className="local-tool-status-panel">
          {localToolsLoading ? (
            <div className="local-tool-status-card">
              <div className="local-tool-status-card-head">
                <strong>{tx('正在检测本机工具', 'Checking local tools')}</strong>
                <span className="materials-tile-pill">{tx('检测中', 'Checking')}</span>
              </div>
              <p>{tx('Vola 正在读取 Codex、Claude Code、Cursor 和 Gemini CLI 的连接状态。', 'Vola is reading Codex, Claude Code, Cursor, and Gemini CLI connection status.')}</p>
            </div>
          ) : (
            <div className="local-tool-status-grid">
              {localToolPlatformOrder.map((platformID) => {
                const platform = localToolPlatformMap[platformID]
                if (!platform) {
                  return (
                    <div key={platformID} className="local-tool-status-card">
                      <div className="local-tool-status-card-head">
                        <strong>{localToolPlatformLabel(platformID)}</strong>
                        <span className="materials-tile-pill team-skill-publication-pill is-draft">{tx('未检测', 'Unknown')}</span>
                      </div>
                      <p>{tx('当前环境没有返回这个工具的状态。', 'No status was returned for this tool in the current environment.')}</p>
                    </div>
                  )
                }
                return (
                  <div key={platform.id} className="local-tool-status-card">
                    <div className="local-tool-status-card-head">
                      <strong>{platform.name || localToolPlatformLabel(platform.id)}</strong>
                      <span className={`materials-tile-pill ${platform.auto_sync_supported ? 'team-skill-publication-pill is-published' : 'team-skill-publication-pill is-draft'}`}>
                        {localToolSyncModeLabel(platform)}
                      </span>
                    </div>
                    <div className="local-tool-status-line">
                      <span>{platform.status_label}</span>
                      <small>{platform.next_action}</small>
                    </div>
                    {platform.config_path ? <code>{platform.config_path}</code> : null}
                    {platform.entrypoint_path ? <code>{platform.entrypoint_path}</code> : null}
                    {platform.reasons?.length ? (
                      <ul className="local-tool-status-notes">
                        {platform.reasons.map((reason) => <li key={reason}>{reason}</li>)}
                      </ul>
                    ) : null}
                  </div>
                )
              })}
            </div>
          )}
        </div>
      </section>

      <details className="mcp-secondary-options">
        <summary>
          <span><strong>{tx('更多连接选项', 'More connection options')}</strong><small>{tx('客户端注册与资源建议', 'Client registration and resource recommendations')}</small></span>
          <Plus aria-hidden="true" />
        </summary>
        <div className="mcp-secondary-options-body">
      {localToolsStatus?.resource_recommendations?.length ? (
        <section className="materials-panel mcp-recommendation-section">
          <div className="materials-panel-head">
            <div>
              <h3 className="card-title">{tx('资源推荐预览', 'Resource Recommendations')}</h3>
              <p className="materials-section-copy">
                {tx('这些只是团队可参考的 Skill、MCP 和资料组织建议。Vola 不会在这里安装第三方 MCP server。', 'These are preview-only ideas for skills, MCP, and resource organization. Vola does not install third-party MCP servers here.')}
              </p>
            </div>
          </div>
          <div className="resource-recommendation-grid">
            {localToolsStatus.resource_recommendations.map((item) => (
              <div className="resource-recommendation-card" key={item.id}>
                <div className="local-tool-status-card-head">
                  <strong>{item.title}</strong>
                  <span className="materials-tile-pill">{item.preview_only ? tx('仅预览', 'Preview only') : item.category}</span>
                </div>
                <p>{item.description}</p>
                {item.platforms?.length ? (
                  <div className="resource-recommendation-platforms">
                    {item.platforms.map((platform) => (
                      <span key={platform}>{localToolPlatformLabel(platform)}</span>
                    ))}
                  </div>
                ) : null}
                {item.steps?.length ? (
                  <ol>
                    {item.steps.map((step) => <li key={step}>{step}</li>)}
                  </ol>
                ) : null}
              </div>
            ))}
          </div>
        </section>
      ) : null}

      {/* Part 1: Local Client Integration */}
      <section className="materials-panel mcp-client-section">
        <div className="materials-panel-head">
          <div>
            <h3 className="card-title">{tx('Vola MCP 接入', 'Vola MCP connection')}</h3>
            <p className="materials-section-copy">
              {tx(
                '在本地配置文件中注册/注销 Vola 的 MCP 端点。',
                'Register or unregister Vola\'s MCP endpoint in your local client configurations.'
              )}
            </p>
          </div>
          <button className="btn btn-sm" type="button" onClick={() => void loadClients()}>
            {tx('刷新状态', 'Refresh')}
          </button>
        </div>

        {clientsLoading ? (
          <div className="mcp-loader-container">
            <div className="loading-spinner" />
          </div>
        ) : (
          <div className="mcp-client-list">
            {clients.length === 0 ? (
              <p className="mcp-empty-text">
                {tx('未检测到本地兼容的客户端安装（例如 Claude Desktop）。', 'No compatible local clients (e.g. Claude Desktop) detected.')}
              </p>
            ) : (
              clients.map((client) => (
                <div className="mcp-client-item" key={client.id}>
                  <div className="mcp-client-info">
                    <div className="mcp-client-main">
                      <span className="mcp-client-name">{client.name}</span>
                      <div className="mcp-client-badges">
                        {client.installed ? (
                          <span className="badge badge-success">{tx('已安装', 'Installed')}</span>
                        ) : (
                          <span className="badge badge-secondary">{tx('未检测到安装', 'Not Installed')}</span>
                        )}
                        {client.registered ? (
                          <span className="badge badge-info">{tx('已注册', 'Registered')}</span>
                        ) : (
                          <span className="badge badge-warning">{tx('未注册', 'Not Registered')}</span>
                        )}
                      </div>
                    </div>
                    {client.config_path && (
                      <span className="mcp-client-path">
                        {tx('配置文件：', 'Config path: ')}<code>{client.config_path}</code>
                      </span>
                    )}
                  </div>
                  <div className="mcp-client-actions">
                    {!client.registered ? (
                      <button
                        className="btn btn-primary"
                        type="button"
                        disabled={!client.installed}
                        onClick={() => handleRegister(client.id)}
                      >
                        {tx('一键注册', 'One-click Register')}
                      </button>
                    ) : (
                      <button
                        className="btn btn-danger"
                        type="button"
                        onClick={() => handleUnregister(client.id)}
                      >
                        {tx('解除注册', 'Unregister')}
                      </button>
                    )}
                  </div>
                </div>
              ))
            )}
          </div>
        )}
      </section>
        </div>
      </details>
      </>}

      {/* Part 2: Third-party Server Configuration */}
      {activeSection === 'definitions' && (
      <section className="materials-panel mcp-definition-section">
        <div className="materials-panel-head">
          <div>
            <h3 className="card-title">{tx('MCP 定义', 'MCP definitions')}</h3>
            <p className="materials-section-copy">
              {tx(
                '定义可以进入个人 Hub；路径、凭证和运行依赖按设备确认。',
                'Definitions can live in the personal Hub; paths, credentials, and runtime dependencies are confirmed per device.'
              )}
            </p>
          </div>
          <div className="mcp-actions-wrap">
            <button
              className="btn btn-primary"
              type="button"
              onClick={startCreate}
            >
              <Plus /> {tx('新建 MCP', 'Add MCP Server')}
            </button>
          </div>
        </div>

        {configLoading ? (
          <div className="mcp-loader-container">
            <div className="loading-spinner" />
          </div>
        ) : (
          <div className="mcp-server-container">
            {portableOnlyServers.length > 0 && (
              <div className="mcp-portable-restore">
                <div className="mcp-portable-head">
                  <div><CloudArrowDown /><span><strong>{tx('其他设备带来的 MCP 定义', 'MCP definitions from other devices')}</strong><small>{tx('这些定义不含凭证值，需要在当前设备完成配置。', 'These definitions contain no credential values and need setup on this device.')}</small></span></div>
                </div>
                {portableOnlyServers.map((server) => (
                  <div className="mcp-portable-row" key={server.id}>
                    <span><strong>{server.name || server.id}</strong><code>{server.command}</code></span>
                    <span className="mcp-portable-needs"><Key />{tx(`${server.env_keys?.length || Object.keys(server.env || {}).length} 个凭证`, `${server.env_keys?.length || Object.keys(server.env || {}).length} credentials`)}</span>
                    <span className="mcp-portable-needs"><Path />{tx(`${server.required_bindings?.length || 0} 个路径`, `${server.required_bindings?.length || 0} paths`)}</span>
                    <button className="btn btn-sm" type="button" onClick={() => { void restorePortableServer(server) }}>{tx('恢复定义', 'Restore definition')}</button>
                  </div>
                ))}
              </div>
            )}
            {/* Servers List */}
            <div className="mcp-server-list">
              {config.servers.length === 0 ? (
                <div className="mcp-empty-state">
                  <span className="mcp-empty-icon"><Plug weight="duotone" /></span>
                  <p className="mcp-empty-title">{tx('还没有 MCP 定义', 'No MCP definitions yet')}</p>
                  <p className="mcp-empty-desc">
                    {tx(
                      '添加已有 MCP server 的启动命令。Vola 不会自动安装第三方 server。',
                      'Add the launch command for an existing MCP server. Vola does not install third-party servers.'
                    )}
                  </p>
                </div>
              ) : (
                config.servers.map((server) => {
                  const needsSetup = mcpServerNeedsDeviceSetup(server)
                  const configuredCredentialKeys = new Set(server.credential_keys || [])
                  return (
                  <div
                    key={server.id}
                    className={`mcp-server-item ${server.enabled ? 'enabled' : 'disabled'} ${
                      editingServer?.id === server.id ? 'editing' : ''
                    }`}
                  >
                    <div className="mcp-server-main-info">
                      <div className="mcp-server-head">
                        <span className="mcp-server-name">{server.name}</span>
                        <code className="mcp-server-id">ID: {server.id}</code>
                        <span className={`badge ${needsSetup ? 'badge-warning' : server.enabled ? 'badge-success' : 'badge-secondary'}`}>
                          {needsSetup ? tx('待配置', 'Needs setup') : server.enabled ? tx('已启用', 'Enabled') : tx('已禁用', 'Disabled')}
                        </span>
                      </div>
                      <div className="mcp-server-command">
                        <code>
                          {server.command} {server.args.join(' ')}
                        </code>
                      </div>
                      {Object.keys(server.env || {}).length > 0 && (
                        <div className="mcp-server-env-badges">
                          {Object.keys(server.env).map((k) => (
                            <span className={`badge-env ${configuredCredentialKeys.has(k) ? 'is-configured' : ''}`} key={k}>
                              {k} · {configuredCredentialKeys.has(k) ? tx('已加密', 'Encrypted') : tx('待填写', 'Required')}
                            </span>
                          ))}
                        </div>
                      )}
                    </div>

                    <div className="mcp-server-controls">
                      <div className="toggle-switch-container">
                        <label className="toggle-switch">
                          <input
                            type="checkbox"
                            checked={server.enabled}
                            onChange={() => handleToggleServer(server.id)}
                            disabled={saving || needsSetup}
                            title={needsSetup ? tx('填写当前设备的路径和凭证后才能启用', 'Configure paths and credentials before enabling') : undefined}
                          />
                          <span className="toggle-slider"></span>
                        </label>
                      </div>

                      <button
                        className="btn btn-sm btn-edit"
                        type="button"
                        onClick={() => startEdit(server)}
                      >
                        {tx('编辑', 'Edit')}
                      </button>

                      <button
                        className="btn btn-sm btn-danger"
                        type="button"
                        onClick={() => handleDeleteServer(server.id)}
                        disabled={saving}
                      >
                        {tx('删除', 'Delete')}
                      </button>
                    </div>
                  </div>
                  )
                })
              )}
            </div>

            {/* Server Editor Form (Inline sidebar/drawer or inline panel) */}
            {(creating || editingServer !== null) && (
              <div className="mcp-server-form-panel">
                <h4 className="card-title">
                  {editingServer ? tx(`编辑 MCP: ${editingServer.id}`, `Edit MCP: ${editingServer.id}`) : tx('新建 MCP 服务', 'New MCP Server')}
                </h4>

                <form onSubmit={(e) => void handleSaveForm(e)}>
                  {formError && <div className="form-error-banner">{formError}</div>}

                  <div className="form-group">
                    <label className="form-label">
                      {tx('服务 ID (前缀隔离标识)', 'Server ID (Prefix Identifier)')} <span className="req">*</span>
                    </label>
                    <input
                      className="form-control"
                      type="text"
                      placeholder="e.g. filesystem"
                      value={formId}
                      onChange={(e) => setFormId(e.target.value)}
                      disabled={editingServer !== null} // ID cannot be edited once created
                      required
                    />
                    <p className="form-helper">
                      {tx('此 ID 会作为 Tools 调用时的前缀（例如 filesystem__read_file），必须唯一，只能由字母数字、下划线及连字符组成。', 'Used as namespace prefix for your tools, e.g. serverid__toolname. Alphanumeric, underscores, hyphens only.')}
                    </p>
                  </div>

                  <div className="form-group">
                    <label className="form-label">{tx('展示名称', 'Display Name')} <span className="req">*</span></label>
                    <input
                      className="form-control"
                      type="text"
                      placeholder="e.g. Filesystem MCP"
                      value={formName}
                      onChange={(e) => setFormName(e.target.value)}
                      required
                    />
                  </div>

                  <div className="form-group">
                    <label className="form-label">{tx('执行命令', 'Command')} <span className="req">*</span></label>
                    <input
                      className="form-control"
                      type="text"
                      placeholder="e.g. npx or node"
                      value={formCommand}
                      onChange={(e) => setFormCommand(e.target.value)}
                      required
                    />
                  </div>

                  <div className="form-group">
                    <label className="form-label">{tx('命令行参数 (每行一个)', 'Arguments (one per line)')}</label>
                    <textarea
                      className="form-control code-textarea"
                      rows={4}
                      placeholder={tx("-y\n@modelcontextprotocol/server-filesystem\n/path/to/directory", "-y\n@modelcontextprotocol/server-filesystem\n/path/to/directory")}
                      value={formArgsText}
                      onChange={(e) => setFormArgsText(e.target.value)}
                    />
                  </div>

                  <div className="form-group">
                    <label className="form-label">{tx('环境变量 (每行一个，格式为 KEY=VALUE)', 'Environment Variables (KEY=VALUE)')}</label>
                    <textarea
                      className="form-control code-textarea"
                      rows={3}
                      placeholder="API_KEY=your_key_here&#10;PORT=3000"
                      value={formEnvText}
                      onChange={(e) => setFormEnvText(e.target.value)}
                    />
                    <p className="form-helper">
                      {tx('凭证会加密保存在当前设备，不会同步或回显。编辑时保留 KEY= 空值表示继续使用原凭证，删除整行表示移除该凭证。', 'Credentials are encrypted on this device and are never synced or revealed. When editing, keep KEY= blank to retain the stored value; remove the line to delete it.')}
                    </p>
                  </div>

                  <div className="form-group checkbox-group">
                    <label className="form-label-checkbox">
                      <input
                        type="checkbox"
                        checked={formEnabled}
                        onChange={(e) => setFormEnabled(e.target.checked)}
                      />
                      <span>{tx('立即启用该服务', 'Enable this server')}</span>
                    </label>
                  </div>

                  <div className="form-actions">
                    <button className="btn btn-primary" type="submit" disabled={saving}>
                      {saving ? tx('保存中...', 'Saving...') : tx('保存', 'Save')}
                    </button>
                    <button className="btn btn-secondary" type="button" onClick={cancelEdit}>
                      {tx('取消', 'Cancel')}
                    </button>
                  </div>
                </form>
              </div>
            )}
          </div>
        )}
      </section>
      )}
    </div>
  )
}

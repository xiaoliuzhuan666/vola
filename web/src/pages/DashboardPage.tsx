import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api, type ConnectionResponse, type DashboardStats, type FileNode, type OAuthGrantResponse } from '../api'
import { useI18n } from '../i18n'

interface DashboardPageProps {
  systemSettingsEnabled?: boolean
  localMode?: boolean
}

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

function normalizePlatform(value?: string) {
  return `${value || ''}`.trim().toLowerCase().replace(/[\s_]+/g, '-')
}

function hasConnectedPlatform(connections: ConnectionResponse[], grants: OAuthGrantResponse[], aliases: string[]) {
  const normalizedAliases = aliases.map(normalizePlatform)
  const manual = connections.some((connection) => {
    const platform = normalizePlatform(connection.platform || connection.name)
    const name = normalizePlatform(connection.name)
    return normalizedAliases.includes(platform) || normalizedAliases.includes(name)
  })
  const oauth = grants.some((grant) => {
    const values = [
      grant.app?.name,
      grant.app?.client_id,
      ...(grant.app?.redirect_uris || []),
    ].map(normalizePlatform)
    return values.some((value) => normalizedAliases.includes(value))
  })
  return manual || oauth
}

const brandPaths = {
  claude: 'm4.7144 15.9555 4.7174-2.6471.079-.2307-.079-.1275h-.2307l-.7893-.0486-2.6956-.0729-2.3375-.0971-2.2646-.1214-.5707-.1215-.5343-.7042.0546-.3522.4797-.3218.686.0608 1.5179.1032 2.2767.1578 1.6514.0972 2.4468.255h.3886l.0546-.1579-.1336-.0971-.1032-.0972L6.973 9.8356l-2.55-1.6879-1.3356-.9714-.7225-.4918-.3643-.4614-.1578-1.0078.6557-.7225.8803.0607.2246.0607.8925.686 1.9064 1.4754 2.4893 1.8336.3643.3035.1457-.1032.0182-.0728-.164-.2733-1.3539-2.4467-1.445-2.4893-.6435-1.032-.17-.6194c-.0607-.255-.1032-.4674-.1032-.7285L6.287.1335 6.6997 0l.9957.1336.419.3642.6192 1.4147 1.0018 2.2282 1.5543 3.0296.4553.8985.2429.8318.091.255h.1579v-.1457l.1275-1.706.2368-2.0947.2307-2.6957.0789-.7589.3764-.9107.7468-.4918.5828.2793.4797.686-.0668.4433-.2853 1.8517-.5586 2.9021-.3643 1.9429h.2125l.2429-.2429.9835-1.3053 1.6514-2.0643.7286-.8196.85-.9046.5464-.4311h1.0321l.759 1.1293-.34 1.1657-1.0625 1.3478-.8804 1.1414-1.2628 1.7-.7893 1.36.0729.1093.1882-.0183 2.8535-.607 1.5421-.2794 1.8396-.3157.8318.3886.091.3946-.3278.8075-1.967.4857-2.3072.4614-3.4364.8136-.0425.0304.0486.0607 1.5482.1457.6618.0364h1.621l3.0175.2247.7892.522.4736.6376-.079.4857-1.2142.6193-1.6393-.3886-3.825-.9107-1.3113-.3279h-.1822v.1093l1.0929 1.0686 2.0035 1.8092 2.5075 2.3314.1275.5768-.3218.4554-.34-.0486-2.2039-1.6575-.85-.7468-1.9246-1.621h-.1275v.17l.4432.6496 2.3436 3.5214.1214 1.0807-.17.3521-.6071.2125-.6679-.1214-1.3721-1.9246L14.38 17.959l-1.1414-1.9428-.1397.079-.674 7.2552-.3156.3703-.7286.2793-.6071-.4614-.3218-.7468.3218-1.4753.3886-1.9246.3157-1.53.2853-1.9004.17-.6314-.0121-.0425-.1397.0182-1.4328 1.9672-2.1796 2.9446-1.7243 1.8456-.4128.164-.7164-.3704.0667-.6618.4008-.5889 2.386-3.0357 1.4389-1.882.929-1.0868-.0062-.1579h-.0546l-6.3385 4.1164-1.1293.1457-.4857-.4554.0608-.7467.2307-.2429 1.9064-1.3114Z',
  openai: 'M22.2819 9.8211a5.9847 5.9847 0 0 0-.5157-4.9108 6.0462 6.0462 0 0 0-6.5098-2.9A6.0651 6.0651 0 0 0 4.9807 4.1818a5.9847 5.9847 0 0 0-3.9977 2.9 6.0462 6.0462 0 0 0 .7427 7.0966 5.98 5.98 0 0 0 .511 4.9107 6.051 6.051 0 0 0 6.5146 2.9001A5.9847 5.9847 0 0 0 13.2599 24a6.0557 6.0557 0 0 0 5.7718-4.2058 5.9894 5.9894 0 0 0 3.9977-2.9001 6.0557 6.0557 0 0 0-.7475-7.0729zm-9.022 12.6081a4.4755 4.4755 0 0 1-2.8764-1.0408l.1419-.0804 4.7783-2.7582a.7948.7948 0 0 0 .3927-.6813v-6.7369l2.02 1.1686a.071.071 0 0 1 .038.052v5.5826a4.504 4.504 0 0 1-4.4945 4.4944zm-9.6607-4.1254a4.4708 4.4708 0 0 1-.5346-3.0137l.142.0852 4.783 2.7582a.7712.7712 0 0 0 .7806 0l5.8428-3.3685v2.3324a.0804.0804 0 0 1-.0332.0615L9.74 19.9502a4.4992 4.4992 0 0 1-6.1408-1.6464zM2.3408 7.8956a4.485 4.485 0 0 1 2.3655-1.9728V11.6a.7664.7664 0 0 0 .3879.6765l5.8144 3.3543-2.0201 1.1685a.0757.0757 0 0 1-.071 0l-4.8303-2.7865A4.504 4.504 0 0 1 2.3408 7.872zm16.5963 3.8558L13.1038 8.364 15.1192 7.2a.0757.0757 0 0 1 .071 0l4.8303 2.7913a4.4944 4.4944 0 0 1-.6765 8.1042v-5.6772a.79.79 0 0 0-.407-.667zm2.0107-3.0231l-.142-.0852-4.7735-2.7818a.7759.7759 0 0 0-.7854 0L9.409 9.2297V6.8974a.0662.0662 0 0 1 .0284-.0615l4.8303-2.7866a4.4992 4.4992 0 0 1 6.6802 4.66zM8.3065 12.863l-2.02-1.1638a.0804.0804 0 0 1-.038-.0567V6.0742a4.4992 4.4992 0 0 1 7.3757-3.4537l-.142.0805L8.704 5.459a.7948.7948 0 0 0-.3927.6813zm1.0976-2.3654l2.602-1.4998 2.6069 1.4998v2.9994l-2.5974 1.4997-2.6067-1.4997Z',
  cursor: 'M11.503.131 1.891 5.678a.84.84 0 0 0-.42.726v11.188c0 .3.162.575.42.724l9.609 5.55a1 1 0 0 0 .998 0l9.61-5.55a.84.84 0 0 0 .42-.724V6.404a.84.84 0 0 0-.42-.726L12.497.131a1.01 1.01 0 0 0-.996 0M2.657 6.338h18.55c.263 0 .43.287.297.515L12.23 22.918c-.062.107-.229.064-.229-.06V12.335a.59.59 0 0 0-.295-.51l-9.11-5.257c-.109-.063-.064-.23.061-.23',
  windsurf: 'M23.55 5.067c-1.2038-.002-2.1806.973-2.1806 2.1765v4.8676c0 .972-.8035 1.7594-1.7597 1.7594-.568 0-1.1352-.286-1.4718-.7659l-4.9713-7.1003c-.4125-.5896-1.0837-.941-1.8103-.941-1.1334 0-2.1533.9635-2.1533 2.153v4.8957c0 .972-.7969 1.7594-1.7596 1.7594-.57 0-1.1363-.286-1.4728-.7658L.4076 5.1598C.2822 4.9798 0 5.0688 0 5.2882v4.2452c0 .2147.0656.4228.1884.599l5.4748 7.8183c.3234.462.8006.8052 1.3509.9298 1.3771.313 2.6446-.747 2.6446-2.0977v-4.893c0-.972.7875-1.7593 1.7596-1.7593h.003a1.798 1.798 0 0 1 1.4718.7658l4.9723 7.0994c.4135.5905 1.05.941 1.8093.941 1.1587 0 2.1515-.9645 2.1515-2.153v-4.8948c0-.972.7875-1.7594 1.7596-1.7594h.194a.22.22 0 0 0 .2204-.2202v-4.622a.22.22 0 0 0-.2203-.2203Z',
  gemini: 'M11.04 19.32Q12 21.51 12 24q0-2.49.93-4.68.96-2.19 2.58-3.81t3.81-2.55Q21.51 12 24 12q-2.49 0-4.68-.93a12.3 12.3 0 0 1-3.81-2.58 12.3 12.3 0 0 1-2.58-3.81Q12 2.49 12 0q0 2.49-.96 4.68-.93 2.19-2.55 3.81a12.3 12.3 0 0 1-3.81 2.58Q2.49 12 0 12q2.49 0 4.68.96 2.19.93 3.81 2.55t2.55 3.81',
  trae: 'M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm1 15h-2v-6H8V9h8v2h-3v6z',
  codebuddy: 'M9.4 16.6L4.8 12l4.6-4.6L8 6l-6 6 6 6 1.4-1.4zm5.2 0l4.6-4.6-4.6-4.6L16 6l6 6-6 6-1.4-1.4z',
  workbuddy: 'M12 12c2.21 0 4-1.79 4-4s-1.79-4-4-4-4 1.79-4 4 1.79 4 4 4zm0 2c-2.67 0-8 1.34-8 4v2h16v-2c0-2.66-5.33-4-8-4z',
}

function PlatformIcon({ id }: { id: string }) {
  if (id === 'browser') {
    return (
      <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
        <path d="M7.2 3.5h3.2c.5 0 .9.4.9.9v1.1c0 .7.6 1.3 1.3 1.3s1.3-.6 1.3-1.3V4.4c0-.5.4-.9.9-.9h2c1 0 1.8.8 1.8 1.8v4.1h-1.1c-1 0-1.9.8-1.9 1.9s.8 1.9 1.9 1.9h1.1v5.5c0 1-.8 1.8-1.8 1.8H5.3c-1 0-1.8-.8-1.8-1.8v-5.5h1.2c1 0 1.9-.8 1.9-1.9s-.8-1.9-1.9-1.9H3.5V5.3c0-1 .8-1.8 1.8-1.8h1.9Z" />
      </svg>
    )
  }
  if (id === 'mcp') {
    return (
      <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
        <path fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" d="M7 7h10M7 17h10M8 8l8 8M16 8l-8 8" />
        <circle cx="6" cy="6" r="3" />
        <circle cx="18" cy="6" r="3" />
        <circle cx="6" cy="18" r="3" />
        <circle cx="18" cy="18" r="3" />
      </svg>
    )
  }
  if (id === 'claude-code' || id === 'codex') {
    return (
      <svg viewBox="0 0 56 24" aria-hidden="true" focusable="false">
        <rect x="1.5" y="5" width="15" height="14" rx="3" fill="none" stroke="currentColor" strokeWidth="2" />
        <path d="M5.2 10.2 8 12l-2.8 1.8M9.6 15h3.2" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
        <path className={id === 'claude-code' ? 'icon-claude' : 'icon-openai'} d={id === 'claude-code' ? brandPaths.claude : brandPaths.openai} transform="translate(28 3.5) scale(.72)" />
      </svg>
    )
  }
  if (id === 'api') {
    return (
      <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
        <path fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" d="M8 7 3 12l5 5M16 7l5 5-5 5" />
        <path fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" d="m14 4-4 16" />
      </svg>
    )
  }
  const path = id === 'chatgpt'
    ? brandPaths.openai
    : id === 'gemini'
      ? brandPaths.gemini
      : brandPaths[id as keyof typeof brandPaths]
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path d={path} />
    </svg>
  )
}

function DashboardIcon({ name }: { name: 'bell' | 'help' | 'rocket' | 'extension' | 'history' | 'pulse' | 'plus' | 'arrow' | 'terminal' | 'data' | 'shield' | 'memory' | 'copy' | 'file' | 'folder' | 'scan' | 'cable' | 'refresh' | 'user' | 'dots' }) {
  const common = { fill: 'none', stroke: 'currentColor', strokeWidth: 2, strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const }
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      {name === 'bell' && (
        <>
          <path {...common} d="M15.2 18.2a3.2 3.2 0 0 1-6.4 0" />
          <path {...common} d="M5.7 16.8h12.6l-1.4-2.3V10a4.9 4.9 0 0 0-9.8 0v4.5l-1.4 2.3Z" />
        </>
      )}
      {name === 'help' && (
        <>
          <circle {...common} cx="12" cy="12" r="8.4" />
          <path {...common} d="M9.7 9.6a2.45 2.45 0 0 1 4.65 1.1c0 1.7-1.95 2.25-2.25 3.55" />
          <path {...common} d="M12 17.2h.01" />
        </>
      )}
      {name === 'rocket' && (
        <>
          <path {...common} d="M13.4 5.6c1.7-1 3.8-1.4 5.2-.8.6 1.4.2 3.5-.8 5.2l-5.5 5.5-3.9-3.9 5-6Z" />
          <path {...common} d="M9.3 10.8 6.5 11.3 4.7 13l3.1.9" />
          <path {...common} d="m13.2 14.7.9 3.1 1.7-1.8.5-2.8" />
          <circle cx="15.3" cy="8.4" r="1.2" fill="currentColor" />
          <path {...common} d="M7.4 16.6 5.8 18.2" />
        </>
      )}
      {name === 'extension' && (
        <>
          <path {...common} d="M8.2 5.4h7.6a1.8 1.8 0 0 1 1.8 1.8v3.1h-1.2a1.7 1.7 0 0 0 0 3.4h1.2v3.1a1.8 1.8 0 0 1-1.8 1.8H8.2a1.8 1.8 0 0 1-1.8-1.8v-3.1h1.1a1.7 1.7 0 1 0 0-3.4H6.4V7.2a1.8 1.8 0 0 1 1.8-1.8Z" />
        </>
      )}
      {name === 'history' && (
        <>
          <path {...common} d="M7.7 7.2A6.4 6.4 0 1 1 6.1 12" />
          <path {...common} d="M7.7 7.2H4.8V4.3" />
          <path {...common} d="M12 8.8v3.7l2.5 1.5" />
        </>
      )}
      {name === 'pulse' && (
        <>
          <path {...common} d="M3.8 12h3.4l1.6-3.6 3.2 7.3 2-4.8h6.2" />
          <rect {...common} x="4.6" y="5.6" width="14.8" height="12.8" rx="3" />
        </>
      )}
      {name === 'plus' && (
        <>
          <circle {...common} cx="12" cy="12" r="7.2" />
          <path {...common} d="M12 8.7v6.6M8.7 12h6.6" />
        </>
      )}
      {name === 'arrow' && <path {...common} d="M5 12h13M13 7l5 5-5 5" />}
      {name === 'terminal' && (
        <>
          <rect {...common} x="3.8" y="5" width="16.4" height="14" rx="3" />
          <path {...common} d="m7.5 10 2.4 2-2.4 2M11.5 15h4.6" />
        </>
      )}
      {name === 'data' && (
        <>
          <ellipse {...common} cx="12" cy="6.5" rx="6" ry="2.8" />
          <path {...common} d="M6 6.5v5c0 1.6 2.7 2.8 6 2.8s6-1.2 6-2.8v-5" />
          <path {...common} d="M6 11.5v5c0 1.6 2.7 2.8 6 2.8s6-1.2 6-2.8v-5" />
        </>
      )}
      {name === 'shield' && (
        <>
          <path {...common} d="M12 3.8 18.2 6v5.2c0 4-2.5 7.1-6.2 8.9-3.7-1.8-6.2-4.9-6.2-8.9V6L12 3.8Z" />
          <path {...common} d="m8.9 12.3 2.1 2.1 4.2-4.8" />
        </>
      )}
      {name === 'memory' && (
        <>
          <rect {...common} x="5.3" y="5.3" width="13.4" height="13.4" rx="2.6" />
          <path {...common} d="M9 3.4v2M12 3.4v2M15 3.4v2M9 18.6v2M12 18.6v2M15 18.6v2M3.4 9h2M3.4 12h2M3.4 15h2M18.6 9h2M18.6 12h2M18.6 15h2" />
        </>
      )}
      {name === 'copy' && (
        <>
          <rect {...common} x="8" y="8" width="10.5" height="10.5" rx="2" />
          <path {...common} d="M5.5 14.2V7.5c0-1.1.9-2 2-2h6.7" />
        </>
      )}
      {name === 'file' && (
        <>
          <path {...common} d="M7 3.8h6.3L18 8.5v11.7H7a2 2 0 0 1-2-2V5.8a2 2 0 0 1 2-2Z" />
          <path {...common} d="M13 4v5h5M8.5 13h7M8.5 16h5" />
        </>
      )}
      {name === 'folder' && (
        <>
          <path {...common} d="M3.8 7.4a2 2 0 0 1 2-2h4l2 2h6.4a2 2 0 0 1 2 2v8.8a2 2 0 0 1-2 2H5.8a2 2 0 0 1-2-2V7.4Z" />
        </>
      )}
      {name === 'scan' && (
        <>
          <path {...common} d="M5 8V5h3M16 5h3v3M19 16v3h-3M8 19H5v-3" />
          <path {...common} d="M8 10h8M8 14h5" />
        </>
      )}
      {name === 'cable' && (
        <>
          <path {...common} d="M7.5 7.5 5.7 5.7M16.5 16.5l1.8 1.8M8.9 5.1 5.1 8.9M18.9 15.1l-3.8 3.8" />
          <path {...common} d="M8.3 8.3 15.7 15.7M10.6 5.8l7.6 7.6M5.8 10.6l7.6 7.6" />
        </>
      )}
      {name === 'refresh' && (
        <>
          <path {...common} d="M7.2 7.2A6.6 6.6 0 0 1 18.7 11" />
          <path {...common} d="M18.7 6.2V11h-4.8M16.8 16.8A6.6 6.6 0 0 1 5.3 13" />
          <path {...common} d="M5.3 17.8V13h4.8" />
        </>
      )}
      {name === 'user' && (
        <>
          <circle {...common} cx="12" cy="8.8" r="3.4" />
          <path {...common} d="M5.8 19.5c.9-3 3.1-4.6 6.2-4.6s5.3 1.6 6.2 4.6" />
        </>
      )}
      {name === 'dots' && (
        <>
          <circle cx="6.5" cy="12" r="1.4" fill="currentColor" />
          <circle cx="12" cy="12" r="1.4" fill="currentColor" />
          <circle cx="17.5" cy="12" r="1.4" fill="currentColor" />
        </>
      )}
    </svg>
  )
}

function formatBytes(value: number) {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  if (value < 1024) return `${value} B`
  const kib = value / 1024
  if (kib < 1024) return `${kib.toFixed(kib >= 10 ? 0 : 1)} KiB`
  const mib = kib / 1024
  if (mib < 1024) return `${mib.toFixed(mib >= 10 ? 0 : 1)} MiB`
  const gib = mib / 1024
  return `${gib.toFixed(gib >= 10 ? 0 : 1)} GiB`
}

function entrySize(entry: FileNode) {
  if (entry.is_dir) return 0
  return Math.max(0, Number(entry.size || entry.content?.length || 0))
}

function latestTimestamp(entries: FileNode[]) {
  let latest = 0
  for (const entry of entries) {
    const value = new Date(entry.updated_at || entry.created_at || 0).getTime()
    if (Number.isFinite(value) && value > latest) latest = value
  }
  return latest
}

export default function DashboardPage({ localMode = false }: DashboardPageProps) {
  const { locale, tx } = useI18n()
  const navigate = useNavigate()
  const [stats, setStats] = useState<DashboardStats>(emptyStats)
  const [connections, setConnections] = useState<ConnectionResponse[]>([])
  const [grants, setGrants] = useState<OAuthGrantResponse[]>([])
  const [treeEntries, setTreeEntries] = useState<FileNode[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [teamNotifications, setTeamNotifications] = useState<any[]>([])
  const [mcpHealth, setMcpHealth] = useState<Record<string, { status: 'online' | 'offline'; latency_ms: number }>>({})
  const [contextCopied, setContextCopied] = useState(false)

  const loadOverview = async () => {
    setError('')
    const [statsResult, connectionsResult, grantsResult, treeResult, notificationsResult, healthResult] = await Promise.allSettled([
      api.getStats(),
      api.getConnections(),
      api.getOAuthGrants(),
      api.getTree('/'),
      api.getTree('/settings/personal-update-notifications.json'),
      api.getLocalMcpHealth(),
    ])
    if (statsResult.status === 'fulfilled') setStats(statsResult.value || emptyStats)
    else setError(statsResult.reason?.message || tx('加载概览失败', 'Failed to load overview'))
    if (connectionsResult.status === 'fulfilled') setConnections(connectionsResult.value || [])
    if (grantsResult.status === 'fulfilled') setGrants(grantsResult.value || [])
    if (treeResult.status === 'fulfilled') setTreeEntries(Array.isArray(treeResult.value.children) ? treeResult.value.children : [])
    if (healthResult.status === 'fulfilled') setMcpHealth(healthResult.value || {})
    
    if (notificationsResult.status === 'fulfilled') {
      const node = notificationsResult.value
      if (node && node.content) {
        try {
          const data = JSON.parse(node.content)
          if (data && Array.isArray(data.notifications)) {
            setTeamNotifications(data.notifications)
          } else {
            setTeamNotifications([])
          }
        } catch {
          setTeamNotifications([])
        }
      } else {
        setTeamNotifications([])
      }
    } else {
      setTeamNotifications([])
    }
  }

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      setLoading(true)
      await loadOverview()
      if (!cancelled) setLoading(false)
    }
    void load()

    const timer = setInterval(() => {
      api.getLocalMcpHealth()
        .then((res) => {
          if (!cancelled && res) setMcpHealth(res)
        })
        .catch(() => {})
    }, 15000)

    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [])

  const connectionMethods = useMemo(() => [
    {
      id: 'claude',
      name: 'Claude',
      description: tx('连接 Claude 到 Vola', 'Connect Claude to Vola'),
      to: '/setup/mcp',
      state: { platform: 'claude' },
      aliases: ['claude', 'claude.ai', 'claude.com', 'claude-web', 'claude-desktop', 'claude-connector'],
    },
    {
      id: 'chatgpt',
      name: 'ChatGPT',
      description: tx('连接 ChatGPT App', 'Connect ChatGPT app'),
      to: '/setup/mcp',
      state: { platform: 'chatgpt' },
      aliases: ['chatgpt', 'chatgpt-apps', 'openai'],
    },
    {
      id: 'cursor',
      name: 'Cursor',
      description: tx('连接 Cursor 编辑器', 'Connect Cursor editor'),
      to: '/setup/mcp',
      state: { platform: 'cursor' },
      aliases: ['cursor'],
    },
    {
      id: 'windsurf',
      name: 'Windsurf',
      description: tx('连接 Windsurf 编辑器', 'Connect Windsurf editor'),
      to: '/setup/mcp',
      state: { platform: 'windsurf' },
      aliases: ['windsurf'],
    },
    {
      id: 'trae',
      name: 'Trae',
      description: tx('连接 Trae 编辑器', 'Connect Trae editor'),
      to: '/setup/mcp',
      state: { platform: 'trae' },
      aliases: ['trae', 'trae-agent'],
    },
    {
      id: 'codebuddy',
      name: 'Codebuddy',
      description: tx('连接 Codebuddy 客户端', 'Connect Codebuddy client'),
      to: '/setup/mcp',
      state: { platform: 'codebuddy' },
      aliases: ['codebuddy', 'codebuddy-agent'],
    },
    {
      id: 'workbuddy',
      name: 'Workbuddy',
      description: tx('连接 Workbuddy 客户端', 'Connect Workbuddy client'),
      to: '/setup/mcp',
      state: { platform: 'workbuddy' },
      aliases: ['workbuddy', 'workbuddy-agent'],
    },
    {
      id: 'codex',
      name: 'Codex',
      description: tx('连接 Codex CLI', 'Connect Codex CLI'),
      to: '/setup/cli',
      state: { cloudPlatform: 'codex' },
      aliases: ['codex', 'codex-cli'],
    },
    {
      id: 'claude-code',
      name: 'Claude Code',
      description: tx('连接 Claude Code CLI', 'Connect Claude Code CLI'),
      to: '/setup/cli',
      state: { cloudPlatform: 'claude' },
      aliases: ['claude-code', 'claude code'],
    },
    {
      id: 'gemini',
      name: 'Gemini CLI',
      description: tx('连接 Gemini CLI', 'Connect Gemini CLI'),
      to: '/setup/cli',
      state: { cloudPlatform: 'gemini' },
      aliases: ['gemini'],
    },
    {
      id: 'mcp',
      name: tx('其他 MCP 客户端', 'Other MCP Client'),
      description: tx('连接其他 AI 工具', 'Connect another AI tool'),
      to: '/setup/mcp',
      state: { platform: 'claude' },
      aliases: ['mcp', 'mcp-client', 'other-mcp-client', 'custom', 'other'],
    },
    {
      id: 'api',
      name: 'REST API / SDK',
      description: tx('连接自定义 Agent', 'Connect custom agents'),
      to: '/settings/developer-access',
      aliases: ['api', 'sdk', 'rest', 'rest-api'],
    },
  ], [tx])

  const pending = Array.isArray(stats.pending) ? stats.pending : []
  const pendingCount = pending.reduce((total, item) => total + Math.max(0, item.count || 0), 0)
  const storageBytes = useMemo(() => treeEntries.reduce((total, entry) => total + entrySize(entry), 0), [treeEntries])
  const lastSyncTime = latestTimestamp(treeEntries)
  const lastSyncLabel = lastSyncTime
    ? new Intl.DateTimeFormat(locale === 'zh-CN' ? 'zh-CN' : 'en-US', {
        month: 'numeric',
        day: 'numeric',
        hour: 'numeric',
        minute: '2-digit',
      }).format(new Date(lastSyncTime))
    : tx('尚未索引', 'Not indexed yet')

  if (loading) return <div className="page-loading">{tx('加载中...', 'Loading...')}</div>

  const offlineMcps = Object.entries(mcpHealth).filter(([_, info]) => info.status === 'offline')
  const offlineCount = offlineMcps.length
  const connectedMethods = connectionMethods.filter((method) => hasConnectedPlatform(connections, grants, method.aliases))
  const connectedCount = Math.max(connectedMethods.length, Math.max(0, Number(stats.connections || 0)))
  const dataItemCount = Math.max(0, stats.files + stats.memory + stats.skills + stats.projects + stats.conversations)
  const hasImportedData = dataItemCount > 0 || treeEntries.length > 0
  const packagePath = localMode ? '/project-docs' : '/data/projects'
  const featuredConnectionIDs = localMode
    ? ['codex', 'claude-code', 'chatgpt']
    : ['claude', 'chatgpt', 'cursor']
  const featuredConnectionMethods = featuredConnectionIDs
    .map((id) => connectionMethods.find((method) => method.id === id))
    .filter(Boolean) as typeof connectionMethods
  const customConnectionMethod = connectionMethods.find((method) => method.id === 'api')
  const connectionCards = customConnectionMethod
    ? [...featuredConnectionMethods, customConnectionMethod]
    : featuredConnectionMethods
  const connectionDescriptions: Record<string, string> = {
    codex: tx('通过 CLI 或本地 MCP 连接，让 Codex 读取项目文档、Skill 与短上下文包。', 'Connect through CLI or local MCP so Codex can read project docs, skills, and short context packs.'),
    'claude-code': tx('连接 Claude Code，面向长上下文审查、代码库理解和文档生成。', 'Connect Claude Code for long-context review, repo understanding, and document generation.'),
    claude: tx('连接 Claude 到 Vola，验证 profile、memory 和团队资料授权。', 'Connect Claude to Vola to verify profile, memory, and team data access.'),
    chatgpt: tx('通过本地代理或应用连接，实现对话式查询和任务辅助。', 'Connect through the app or local bridge for conversational lookup and task help.'),
    cursor: tx('把 Cursor 接到同一份 Hub，用项目资料辅助编辑器内协作。', 'Connect Cursor to the same hub for editor-side project context.'),
    api: tx('为自定义 Agent、脚本或私有服务创建专用访问入口。', 'Create a dedicated access entry for custom agents, scripts, or private services.'),
  }
  const recentActivity = [
    ...teamNotifications.slice(0, 3).map((notification: any, index) => ({
      title: notification?.title || notification?.summary || tx('团队资料更新', 'Team update'),
      body: notification?.message || notification?.path || tx('有新的团队资料等待处理。', 'New team data is waiting.'),
      time: notification?.created_at || notification?.updated_at || `${index + 1}`,
    })),
    ...offlineMcps.slice(0, 2).map(([name]) => ({
      title: tx('共享 MCP 离线', 'Shared MCP offline'),
      body: name,
      time: tx('刚刚', 'Now'),
    })),
  ]
  const isConnectedWorkbench = connectedCount > 0
  const preferredConnectionOrder = ['codex', 'claude-code', 'claude', 'chatgpt', 'cursor']
  const connectedForDisplay = [...connectedMethods].sort((a, b) => {
    const aIndex = preferredConnectionOrder.indexOf(a.id)
    const bIndex = preferredConnectionOrder.indexOf(b.id)
    return (aIndex === -1 ? 99 : aIndex) - (bIndex === -1 ? 99 : bIndex)
  })
  const primaryConnectedLabel = connectedForDisplay.slice(0, 2)
    .map((method) => method.id === 'codex' ? 'Codex' : method.name)
    .join(' / ') || 'Codex / Claude Code'
  const indexedCount = dataItemCount || treeEntries.length
  const indexedLabel = indexedCount.toLocaleString(locale === 'zh-CN' ? 'zh-CN' : 'en-US')
  const healthScore = offlineCount > 0 ? Math.max(75, 100 - offlineCount * 8) : 99.8
  const healthScoreLabel = Number.isInteger(healthScore) ? `${healthScore}%` : `${healthScore.toFixed(1)}%`
  const healthPercent = Math.max(0, Math.min(100, Math.round(healthScore)))
  const contextPathItems = (treeEntries.length > 0
    ? treeEntries.slice(0, 2).map((entry) => ({
        label: entry.path || entry.name,
        meta: entry.is_dir ? tx('目录', 'Folder') : (entry.kind || entry.mime_type || tx('文件', 'File')),
        icon: entry.is_dir ? 'folder' : 'file',
      }))
    : [
        { label: packagePath, meta: tx('项目文档入口', 'Project docs entry'), icon: 'folder' },
        { label: '/skills', meta: tx('Skill 资料包', 'Skill bundles'), icon: 'folder' },
      ]) as Array<{ label: string; meta: string; icon: 'file' | 'folder' }>
  const activeContextTags = [
    primaryConnectedLabel,
    stats.skills > 0 ? tx(`${stats.skills} 个 Skill`, `${stats.skills} Skills`) : 'Skill Hub',
    stats.memory > 0 ? tx(`${stats.memory} 条记忆`, `${stats.memory} memories`) : 'Memory',
  ]
  const contextPrompt = locale === 'zh-CN'
    ? [
        '# Vola 当前上下文',
        `连接工具: ${primaryConnectedLabel}`,
        `已索引资料: ${indexedLabel} 项`,
        `最近索引: ${lastSyncLabel}`,
        '',
        '请优先读取 Vola Hub 中的项目文档、Skill、memory 和团队资料。',
        '执行任务前确认当前目录和资料来源；涉及本地配置时保持变更范围清晰。',
      ].join('\n')
    : [
        '# Current Vola Context',
        `Connected tools: ${primaryConnectedLabel}`,
        `Indexed assets: ${indexedLabel}`,
        `Last indexed: ${lastSyncLabel}`,
        '',
        'Prioritize project docs, skills, memory, and team material from the Vola Hub.',
        'Confirm the current workspace and source material before changing local configuration.',
      ].join('\n')
  const onlineActivity = [
    ...recentActivity.map((item) => ({ ...item, icon: 'refresh' as const })),
    {
      title: tx('上下文索引已更新', 'Context index refreshed'),
      body: tx(`${indexedLabel} 项资料可供已连接工具读取。`, `${indexedLabel} assets are available to connected tools.`),
      time: lastSyncLabel,
      icon: 'scan' as const,
    },
    {
      title: tx(`${primaryConnectedLabel} 已连接`, `${primaryConnectedLabel} connected`),
      body: tx('本地工作台处于在线状态。', 'The local workbench is online.'),
      time: tx('当前状态', 'Current state'),
      icon: 'terminal' as const,
    },
    ...(offlineCount > 0 ? [{
      title: tx('部分 MCP 服务离线', 'Some MCP services are offline'),
      body: offlineMcps.map(([name]) => name).join(', '),
      time: tx('需要检查', 'Needs attention'),
      icon: 'cable' as const,
    }] : []),
  ].slice(0, 4)
  const quickActions = [
    { label: tx('扫描本地 Markdown', 'Scan local Markdown'), to: packagePath, icon: 'scan' as const, primary: true },
    { label: tx('测试 MCP 连接', 'Test MCP connection'), to: '/connections', icon: 'cable' as const },
    { label: tx('查看团队上下文更新', 'View team context updates'), to: '/team', icon: 'refresh' as const },
  ]
  const copyContextPrompt = async () => {
    try {
      await navigator.clipboard.writeText(contextPrompt)
      setContextCopied(true)
      window.setTimeout(() => setContextCopied(false), 1600)
    } catch {
      setError(tx('复制失败，请检查浏览器剪贴板权限。', 'Copy failed. Check browser clipboard permissions.'))
    }
  }

  return (
    <div className="page home-page dashboard-redesign-page dashboard-stitch-page">
      {error && <div className="alert alert-warn">{error}</div>}

      <header className="dashboard-topbar">
        <div>
          {isConnectedWorkbench && (
            <div className="dashboard-online-kicker">
              <span aria-hidden="true" />
              <strong>SYSTEM ONLINE</strong>
            </div>
          )}
          <h2>{tx('工作台', 'Workbench')}</h2>
          <p>{isConnectedWorkbench
            ? tx('管理您的本地上下文环境、MCP 技能集，并快速将关键资产同步至 Codex 或 Claude Code。', 'Manage your local context, MCP skill set, and key assets for Codex or Claude Code.')
            : tx('系统已就绪，等待连接 AI 工具以启动项目索引。', 'System is ready. Connect an AI tool to start the project index.')}
          </p>
        </div>
        <div className="dashboard-topbar-actions" aria-label={tx('工作台操作', 'Workbench actions')}>
          <button className="dashboard-icon-button" type="button" aria-label={tx('通知', 'Notifications')}>
            <DashboardIcon name="bell" />
          </button>
          {isConnectedWorkbench ? (
            <Link className="dashboard-avatar-button" to="/settings/profile" aria-label={tx('个人资料', 'Profile')}>
              <DashboardIcon name="user" />
            </Link>
          ) : (
            <>
              <Link className="dashboard-icon-button" to="/settings/profile" aria-label={tx('帮助', 'Help')}>
                <DashboardIcon name="help" />
              </Link>
              <button className="btn btn-secondary btn-sm" type="button" onClick={() => { void loadOverview() }}>
                {tx('重新索引', 'Reindex')}
              </button>
              <Link className="btn btn-primary btn-sm" to={packagePath}>
                {tx('打开包', 'Open package')}
              </Link>
            </>
          )}
        </div>
      </header>

      {isConnectedWorkbench ? (
        <main className="dashboard-online-shell" aria-label={tx('在线工作台', 'Online workbench')}>
          <section className="dashboard-online-status-grid" aria-label={tx('工作台状态', 'Workbench status')}>
            <article className="dashboard-online-card is-connection">
              <div className="dashboard-online-card-glow" aria-hidden="true" />
              <div className="dashboard-online-card-top">
                <span>{tx('AI 节点连接状态', 'AI node connection')}</span>
                <em><span aria-hidden="true" />{tx('已连接', 'Connected')}</em>
              </div>
              <div className="dashboard-online-card-main">
                <span className="dashboard-online-card-icon" aria-hidden="true"><DashboardIcon name="terminal" /></span>
                <div>
                  <strong>{primaryConnectedLabel}</strong>
                  <small>{tx('本地宿主监听中 (端口 8080)', 'Local host listening on port 8080')}</small>
                </div>
              </div>
            </article>

            <article className="dashboard-online-card">
              <div className="dashboard-online-card-top">
                <span>{tx('已索引上下文资产', 'Indexed context assets')}</span>
                <span className="dashboard-card-soft-icon" aria-hidden="true"><DashboardIcon name="data" /></span>
              </div>
              <div className="dashboard-metric-block">
                <strong>{indexedLabel}</strong>
                <small>{tx('项', 'items')}</small>
              </div>
            </article>

            <article className="dashboard-online-card">
              <div className="dashboard-online-card-top">
                <span>{tx('知识库健康度', 'Knowledge base health')}</span>
                <span className="dashboard-card-soft-icon" aria-hidden="true"><DashboardIcon name="shield" /></span>
              </div>
              <div className="dashboard-metric-block">
                <strong>{healthScoreLabel}</strong>
                <small>{offlineCount > 0 ? tx(`${offlineCount} 个 MCP 需要检查`, `${offlineCount} MCP servers need attention`) : tx('同步状态正常', 'Sync state is healthy')}</small>
              </div>
              <div className="dashboard-health-track" aria-hidden="true">
                <span style={{ width: `${healthPercent}%` }} />
              </div>
            </article>
          </section>

          <section className="dashboard-context-card" aria-label={tx('当前聚合上下文', 'Current aggregated context')}>
            <div className="dashboard-context-head">
              <div className="dashboard-context-title">
                <span aria-hidden="true"><DashboardIcon name="memory" /></span>
                <h3>{tx('当前聚合上下文 (Prompt)', 'Current aggregated context (Prompt)')}</h3>
              </div>
              <button className="dashboard-copy-button" type="button" onClick={() => { void copyContextPrompt() }}>
                <DashboardIcon name="copy" />
                {contextCopied ? tx('已复制', 'Copied') : tx('复制到剪贴板', 'Copy to clipboard')}
              </button>
            </div>
            <div className="dashboard-context-body">
              <pre className="dashboard-prompt-preview">{contextPrompt}</pre>
              <aside className="dashboard-context-meta" aria-label={tx('上下文元数据', 'Context metadata')}>
                <div>
                  <span>{tx('已加载路径', 'Loaded paths')}</span>
                  <div className="dashboard-context-paths">
                    {contextPathItems.map((item) => (
                      <Link key={item.label} to={packagePath} className="dashboard-context-path">
                        <span aria-hidden="true"><DashboardIcon name={item.icon} /></span>
                        <div>
                          <strong>{item.label}</strong>
                          <small>{item.meta}</small>
                        </div>
                      </Link>
                    ))}
                  </div>
                </div>
                <div>
                  <span>{tx('活跃 MCP 技能', 'Active MCP skills')}</span>
                  <div className="dashboard-context-tags">
                    {activeContextTags.map((tag) => <em key={tag}>{tag}</em>)}
                  </div>
                </div>
              </aside>
            </div>
          </section>

          <div className="dashboard-activity-actions-grid">
            <section className="dashboard-rich-activity-panel" aria-label={tx('最近活动与扫描记录', 'Recent activity and scans')}>
              <div className="dashboard-panel-title-row">
                <h3>{tx('最近活动与扫描记录', 'Recent activity and scans')}</h3>
                <button type="button" onClick={() => navigate(packagePath)}>{tx('查看全部', 'View all')}</button>
              </div>
              <div className="dashboard-rich-activity-list">
                {onlineActivity.map((item, index) => (
                  <Link to={packagePath} className="dashboard-rich-activity-item" key={`${item.title}-${index}`}>
                    <span className="dashboard-rich-activity-icon" aria-hidden="true"><DashboardIcon name={item.icon} /></span>
                    <div>
                      <strong>{item.title}</strong>
                      <p>{item.body}</p>
                    </div>
                    <small>{item.time}</small>
                  </Link>
                ))}
              </div>
            </section>

            <aside className="dashboard-quick-actions" aria-label={tx('快捷操作', 'Quick actions')}>
              <h3>{tx('快捷操作', 'Quick actions')}</h3>
              <div>
                {quickActions.map((action) => (
                  <Link key={action.label} className={`dashboard-quick-action ${action.primary ? 'is-primary' : ''}`} to={action.to}>
                    <span>
                      <DashboardIcon name={action.icon} />
                      <strong>{action.label}</strong>
                    </span>
                    <DashboardIcon name="arrow" />
                  </Link>
                ))}
              </div>
            </aside>
          </div>
        </main>
      ) : (
        <>
          <section className="dashboard-ready-card" aria-label={tx('连接提示', 'Connection prompt')}>
            <span className="dashboard-ready-icon" aria-hidden="true"><DashboardIcon name="rocket" /></span>
            <div>
              <h3>{tx('尚未连接 AI 工具', 'No AI tool connected')}</h3>
              <p>{tx('连接后可读取项目文档、Skill 与上下文包。', 'Connected tools can read project docs, skills, and context packs.')}</p>
            </div>
          </section>

          <div className="dashboard-workbench-grid">
            <div className="dashboard-workbench-main">
              <section className="dashboard-connection-section" aria-label={tx('AI 工具连接', 'AI tool connections')}>
                <div className="dashboard-section-title-line">
                  <span className="dashboard-section-glyph" aria-hidden="true"><DashboardIcon name="extension" /></span>
                  <h3>{tx('AI 工具连接', 'AI tool connections')}</h3>
                </div>
                <div className="dashboard-tool-grid">
                  {connectionCards.map((method) => {
                    const connected = hasConnectedPlatform(connections, grants, method.aliases)
                    const isCustom = method.id === 'api'
                    return (
                      <Link
                        key={method.id}
                        to={method.to}
                        state={method.state}
                        className={`dashboard-tool-card ${connected ? 'is-connected' : ''} ${isCustom ? 'is-custom' : ''}`}
                      >
                        {isCustom ? (
                          <span className="dashboard-custom-plus" aria-hidden="true"><DashboardIcon name="plus" /></span>
                        ) : (
                          <>
                            <div className="dashboard-tool-card-head">
                              <div className="dashboard-tool-identity">
                                <span className={`dashboard-platform-icon platform-${method.id}`} aria-hidden="true">
                                  <PlatformIcon id={method.id} />
                                </span>
                                <div>
                                  <strong>{method.id === 'codex' ? 'OpenAI Codex' : method.id === 'chatgpt' ? 'ChatGPT Plus' : method.name}</strong>
                                  <span className={connected ? 'is-online' : ''}>
                                    {connected ? tx('已连接', 'Connected') : tx('未连接', 'Not connected')}
                                  </span>
                                </div>
                              </div>
                              <em>{connected ? tx('管理', 'Manage') : tx('连接', 'Connect')}</em>
                            </div>
                            <p>{connectionDescriptions[method.id] || method.description}</p>
                          </>
                        )}
                        {isCustom && <strong>{tx('添加自定义终点', 'Add custom endpoint')}</strong>}
                      </Link>
                    )
                  })}
                </div>
              </section>

            </div>

            <aside className="dashboard-activity-panel" aria-label={tx('最近活动', 'Recent activity')}>
              <div className="dashboard-activity-head">
                <span aria-hidden="true"><DashboardIcon name="history" /></span>
                <h3>{tx('最近活动', 'Recent activity')}</h3>
              </div>
              {recentActivity.length > 0 ? (
                <div className="dashboard-activity-list">
                  {recentActivity.map((item, index) => (
                    <div className="dashboard-activity-item" key={`${item.title}-${index}`}>
                      <strong>{item.title}</strong>
                      <p>{item.body}</p>
                      <small>{item.time}</small>
                    </div>
                  ))}
                </div>
              ) : (
                <div className="dashboard-activity-empty">
                  <span aria-hidden="true"><DashboardIcon name="pulse" /></span>
                  <strong>{tx('暂无活动记录', 'No activity yet')}</strong>
                  <p>{tx('索引记录会显示在这里。', 'Index history will appear here.')}</p>
                </div>
              )}
            </aside>
          </div>
        </>
      )}

      <footer className="dashboard-workbench-footer">
        <span>{tx('Vola Workspace v2.0.4-beta', 'Vola Workspace v2.0.4-beta')}</span>
        <div>
          <Link to="/cli">{tx('下载 CLI 工具', 'Download CLI tools')}</Link>
          <Link to="/connections">{tx('查看连接指南', 'View connection guide')}</Link>
          <button type="button" onClick={() => navigate(localMode ? '/imports/local-apps' : '/imports/claude-export')}>
            {hasImportedData ? tx(`${dataItemCount || treeEntries.length} 项资料`, `${dataItemCount || treeEntries.length} data items`) : tx('导入资料', 'Import data')}
          </button>
          <span>{tx('上次索引', 'Last index')}: {lastSyncLabel}</span>
          <span>{tx('存储', 'Storage')}: {formatBytes(storageBytes)}</span>
          {pendingCount > 0 && <span>{tx(`${pendingCount} 项待处理`, `${pendingCount} pending`)}</span>}
        </div>
      </footer>
    </div>
  )
}

import { useState } from 'react'
import { installCliTools, isTauri, type CliToolsInstallResult } from '../api'
import { useI18n } from '../i18n'

type CopyKey = 'login' | 'daily' | 'import' | 'backup' | 'install' | 'source'

const installCommand = `cd /path/to/Vola
./tools/install-vola.sh`
const loginCommand = `neu login --api-base https://your-vola.example`

const dailyCommands = `neu status
neu connect codex
neu platform ls
neu connect claude
neu browse`

const importCommands = `neu import claude --dry-run
neu import codex --dry-run
neu import skill ./demo-skill
neu import memory ./notes`

const backupCommands = `neu git init --output ./vola-export/git-mirror
neu git pull
neu sync pull --format archive --output vola-backup.ndrvz`

function CommandBlock({
  title,
  description,
  command,
  copyKey,
  copied,
  onCopy,
}: {
  title: string
  description: string
  command: string
  copyKey: CopyKey
  copied: CopyKey | ''
  onCopy: (key: CopyKey, command: string) => void
}) {
  const { tx } = useI18n()
  return (
    <details className="cli-command-item">
      <summary className="cli-command-item-head">
        <div>
          <h3 className="card-title">{title}</h3>
          <p className="materials-section-copy">{description}</p>
        </div>
        <span className="cli-command-open-label">{tx('查看命令', 'View command')}</span>
      </summary>
      <div className="cli-command-item-body">
        <pre className="cli-command-code"><code>{command}</code></pre>
        <button className="btn btn-sm" type="button" onClick={() => onCopy(copyKey, command)}>
          {copied === copyKey ? tx('已复制', 'Copied') : tx('复制命令', 'Copy command')}
        </button>
      </div>
    </details>
  )
}

export default function CommandLineToolsPage() {
  const { tx } = useI18n()
  const [copied, setCopied] = useState<CopyKey | ''>('')
  const [installing, setInstalling] = useState(false)
  const [installResult, setInstallResult] = useState<CliToolsInstallResult | null>(null)
  const [installError, setInstallError] = useState('')

  const copyCommand = async (key: CopyKey, command: string) => {
    try {
      await navigator.clipboard?.writeText(command)
      setCopied(key)
      window.setTimeout(() => setCopied((current) => current === key ? '' : current), 1500)
    } catch {
      setCopied('')
    }
  }

  const handleInstall = async () => {
    setInstalling(true)
    setInstallError('')
    try {
      const result = await installCliTools()
      setInstallResult(result)
    } catch (err: any) {
      setInstallError(err?.message || tx('安装失败', 'Install failed'))
    } finally {
      setInstalling(false)
    }
  }

  return (
    <div className="page materials-page cli-tools-page secondary-page">
      <header className="workspace-page-header secondary-page-header">
        <div>
          <span className="workspace-page-kicker">neu CLI</span>
          <h2>{tx('命令行工具', 'Command line tools')}</h2>
          <p>
            {tx(
              '安装 neu 后，可在终端中检查状态、连接 AI 工具、导入资料和执行备份。',
              'Install neu to check status, connect AI tools, import sources, and run backups from Terminal.',
            )}
          </p>
        </div>
      </header>

      <section className="materials-panel cli-install-panel">
        <div className="cli-install-copy">
          <div>
            <h3 className="card-title">{tx('先安装 neu 命令', 'Install the neu command first')}</h3>
            <p className="materials-section-copy">
              {tx(
                '安装后终端才能识别 neu。桌面版可以直接安装到 ~/.local/bin，并同时保留 vola、vol、neudrive 和 xlzdrive 兼容入口。',
                'After installation, Terminal can recognize neu. The desktop app installs it into ~/.local/bin and also keeps vola, vol, neudrive, and xlzdrive aliases.',
              )}
            </p>
          </div>
          <div className="cli-install-actions">
            {isTauri ? (
              <button className="btn btn-primary" type="button" disabled={installing} onClick={handleInstall}>
                {installing ? tx('安装中...', 'Installing...') : tx('一键安装到本机', 'Install locally')}
              </button>
            ) : (
              <button className="btn btn-primary" type="button" onClick={() => copyCommand('install', installCommand)}>
                {copied === 'install' ? tx('已复制', 'Copied') : tx('复制安装命令', 'Copy install command')}
              </button>
            )}
          </div>
        </div>

        {installResult && (
          <div className="alert alert-success cli-install-result">
            <strong>{tx('已安装 neu。', 'neu is installed.')}</strong>
            <span>{tx(`安装目录：${installResult.install_dir}`, `Install directory: ${installResult.install_dir}`)}</span>
            {installResult.shell_reload_command && (
              <span>
                {tx('当前终端如仍提示 command not found，执行：', 'If the current terminal still says command not found, run:')}
                <code>{installResult.shell_reload_command}</code>
                <button className="btn btn-sm" type="button" onClick={() => copyCommand('source', installResult.shell_reload_command || '')}>
                  {copied === 'source' ? tx('已复制', 'Copied') : tx('复制', 'Copy')}
                </button>
              </span>
            )}
          </div>
        )}

        {installError && <div className="alert alert-error">{installError}</div>}

        {!isTauri && (
          <CommandBlock
            title={tx('源码安装', 'Install from source')}
            description={tx('在项目目录运行安装脚本，会构建前端和本地命令。', 'Run this from the project checkout. It builds the frontend and local commands.')}
            command={installCommand}
            copyKey="install"
            copied={copied}
            onCopy={copyCommand}
          />
        )}
      </section>

      <section className="materials-panel cli-command-panel">
        <div className="cli-command-panel-head">
          <div>
            <h3 className="card-title">{tx('常用命令', 'Common commands')}</h3>
            <p className="materials-section-copy">
              {tx('从安装、登录到导入和备份，按需要复制对应命令。', 'Copy the command you need, from install and login to import and backup.')}
            </p>
            <p className="materials-section-copy">
              {tx(
                '推荐优先连接 Codex；团队已经在用 Claude Code 时，再选 Claude Code。vola、vol、neudrive 和 xlzdrive 只作为兼容入口保留。',
                'Connect Codex first. Choose Claude Code when the team already uses it. vola, vol, neudrive, and xlzdrive remain compatibility aliases.',
              )}
            </p>
          </div>
        </div>
        <div className="cli-command-list">
        <CommandBlock
          title={tx('登录 Vola 服务', 'Sign in to Vola')}
          description={tx('把示例地址替换成你的部署域名；登录完成后 CLI 会保存当前 profile。', 'Replace the example URL with your deployment domain. After sign-in, the CLI stores the current profile.')}
          command={loginCommand}
          copyKey="login"
          copied={copied}
          onCopy={copyCommand}
        />
        <CommandBlock
          title={tx('日常检查和连接', 'Daily checks and connection')}
          description={tx('检查本地运行状态，查看可连接的平台，并快速配置 Claude 等工具。', 'Check local status, list available platforms, and quickly configure tools such as Claude.')}
          command={dailyCommands}
          copyKey="daily"
          copied={copied}
          onCopy={copyCommand}
        />
        <CommandBlock
          title={tx('导入本地数据', 'Import local data')}
          description={tx('在本地模式下扫描 Claude、Codex、skills、memory 等内容；正式导入前推荐先 dry-run。', 'In local mode, scan Claude, Codex, skills, memory, and related content. Run dry-run before writing data.')}
          command={importCommands}
          copyKey="import"
          copied={copied}
          onCopy={copyCommand}
        />
        <CommandBlock
          title={tx('备份和同步', 'Backup and sync')}
          description={tx('初始化 GitHub 备份、刷新 Git mirror，或拉取 archive 备份包。', 'Initialize GitHub backup, refresh the Git mirror, or pull an archive backup bundle.')}
          command={backupCommands}
          copyKey="backup"
          copied={copied}
          onCopy={copyCommand}
        />
        </div>
      </section>
    </div>
  )
}

# Vola Agent 资产库主线

更新日期：2026-07-11

## 一句话定位

Vola 是我的私有 Agent 资产中心。它把不适合进入项目 Git 的 Skill、MCP、项目 Markdown 和长期上下文保存为来源明确的可移植资产，让它们跨电脑、跨工具使用。

## 为什么要统一这条线

过去一段时间里，Vola 同时做了 Skill、MCP、Codex Console、项目 Markdown、Team Library、云同步、Git mirror、学习报告和提案。功能方向看起来很多，但它们服务的是同一件事：把反复会被 AI 使用的资料变成可靠资产。

真正要避免的不是功能多，而是每个页面都在讲不同故事。统一后，用户看到的是一条资产生命周期。

## 七步生命周期

1. 添加资产

- 来源：Codex、Claude Code、本地项目、团队资料、手动导入。
- 资产：Skill、MCP、Markdown、memory、prompt、playbook。

2. 选择范围

- `仅本机`：不进入 Hub 同步。
- `我的设备`：保存 portable copy，通过 Vola Hub 使用。
- `团队共享`：进入团队空间和审查流程。

3. 保存来源和副本

- Vola Hub 保存原始内容和 metadata。
- 对项目 Markdown 保存 portable copy。
- 对 Skill 保存 bundle、manifest、转换报告。
- 对 MCP 保存脱敏定义、状态和设备配置边界，不保存凭证值。

4. 同步到设备

- Vola cloud 同步 Hub 资产，不依赖项目 Git。
- 新设备获取 portable copy 和来源 metadata。
- 项目原路径存在时优先读原文，不存在时读 Hub 副本。
- MCP 路径和凭证按设备恢复。

5. 安装并交给 Agent

- Codex Skill 同步到 `~/.agents/skills`，Claude Code Skill 同步到 `~/.claude/skills`。
- Cursor / Gemini CLI 继续使用导出和手工接入。
- 提供真实路径、Hub path、当前读取来源、短知识包和可复制 prompt。

6. 搜索与使用

- 关键词或自然语言检索发生在资产已经多端可用之后。
- 每次读取返回来源、checksum、原文或 Hub 状态。
- Agent 结果先作为候选，不直接覆盖权威来源。

7. 人工确认后更新

- 用户审查 growth proposal、candidate Skill、memory candidate、文档资料包。
- 确认后更新 Skill、MCP 说明、项目决策或 Markdown 资料包。
- Vola 不替用户自动发布，不越过 Git / MCP / 本机配置边界。

## 页面落地方式

生命周期是产品判断标准，不一定要在每个页面露出成说明区。2026-07-07 的页面减负已经移除首页上的主线宣讲、四类资料推荐和快速入门说明；后续页面也应优先显示状态和动作，少放概念解释。

设备台账：

- 负责告诉用户哪些资产在当前电脑可用、哪些只存在 Hub 副本、哪些缺少路径、安装或凭证。
- 首屏使用资产列表和来源详情，不使用统计卡片墙。
- 同步、恢复和 Agent 使用入口与资产状态放在同一处。

资产工作台：

- 负责管理 Skill、MCP、prompt、playbook 等可复用资产。
- 直接显示归属、状态、同步目标和下一步动作。
- 不做公开市场式页面。

项目文档：

- 负责 Markdown 资产的收集、Git 状态识别、Vola 副本和给 Codex 的上下文。
- 不做普通文档编辑器，不替用户提交项目 Git。
- 2026-07-07 后更准确的形态是 Agent Context Review：审查来源、当前读取位置、保存策略、Git 状态和下一步沉淀动作。

Skill 学习：

- 负责“使用痕迹 -> 学习报告 -> 待审提案 -> 审查后进化”。
- 不是单独报表页，而是资产生命周期的学习和进化阶段。

## 当前已接入页面

- `web/src/pages/DashboardPage.tsx`
- `web/src/pages/AssetWorkspacePage.tsx`
- `web/src/pages/CodexConsolePage.tsx`
- `web/src/pages/data/DataSkillsPage.tsx`

共用组件：

- `web/src/components/AgentAssetLifecycle.tsx` 已在 2026-07-07 页面减负中删除。生命周期仍保留在文档和产品判断里，不作为默认可见组件。

资产工作台新增“资产行动队列”，把零散入口串成同一套动作：

- 保存：扫描项目 Markdown，保存 Vola 可同步副本。
- 同步：把可用 Skill 分配并同步到 Codex / Claude Code。
- 识别：检查 MCP 连接状态和同步边界。
- 使用：把长期上下文、短知识包和项目资料交给 AI。
- 进化：审查 learning / growth proposal，再更新资产。

这条队列的判断标准是：

> 这个功能有没有让 Skill、MCP、项目 Markdown 或长期上下文更容易被保存、同步、使用、学习、进化？

## 后续 Agent 接手说明

本节把近期开发记录提炼成可复用资产，不搬运原始线程。状态含义：`APPROVED` 来自 README、核心原则或主线文档；`OBSERVED` 来自仓库文档、代码路径和已有验证记录；`UNKNOWN` 表示还没看到足够证据。

### 项目定位

- `APPROVED`：Vola 是个人和小团队的 Agent 资产 Hub，管理 profile、memory、projects、skills、MCP、prompt、playbook，并安全同步到 Codex、Claude Code 等本机工具。来源：`README.zh-CN.md`、`docs/core-principles.zh-CN.md`。
- `APPROVED`：Vola 不做另一个 Coding Agent、公开 Skill 市场、企业级审批平台或静默安装器。来源：`docs/core-principles.zh-CN.md`。
- `OBSERVED`：当前开发主线围绕“收集资产、识别边界、保存副本、同步到工具、交给 AI 使用、学习使用痕迹、审查后进化”。来源：本文和 `docs/agent-context-client-iteration-2026-07-06.zh-CN.md`。

### 关键模块

- Codex Console 与 Agent 资产入口：`internal/api/codex_console.go`、`web/src/pages/CodexConsolePage.tsx`、`web/src/api.ts`。
- 项目 Markdown、Agent Context Review 与本地文档库：`internal/api/local_codex_project_docs.go`、`internal/api/local_library.go`、`internal/api/local_library_roots.go`、`internal/api/local_knowledge_index.go`、`web/src/pages/CodexConsolePage.tsx`。
- Skill / MCP / 团队资产同步：`internal/services/sync_service.go`、`internal/platforms/codex_migration.go`、`internal/services/bundle_service.go`、`web/src/pages/data/DataSkillsPage.tsx`、`web/src/pages/AssetWorkspacePage.tsx`、`web/src/pages/TeamLibraryPage.tsx`。
- Git mirror 和云同步边界：`internal/localgitsync/service.go`、`internal/storage/sqlite/sync_repo.go`。
- Desktop 打包和运行检查：`desktop/scripts/build-backend-sidecar.mjs`、`desktop/scripts/check-desktop-runtime.mjs`、`desktop/tauri.conf.json`。

### 常用验证命令

完整 release candidate 仍以 `README.zh-CN.md` 为准：

```bash
go test ./...
cd web && npm run build
make build
```

近期桌面和项目文档主线常用的目标检查：

```bash
GOCACHE=/private/tmp/vola-go-cache go test ./internal/api -run 'TestSQLiteSharedServerLocalCodexConsole|TestSQLiteSharedServerLocalLibraryScan|TestSQLiteSharedServerLocalCodexProjectDocsImport|TestSQLiteSharedServerLocalDocumentLibraryUploadSharing|TestBuildLocalDocumentPreview|TestLocalKnowledgeGitStatusAndStaging|TestBuildLocalKnowledgeIndexLinksConceptsAndBacklinks'
GOCACHE=/private/tmp/vola-go-cache go test ./internal/localgitsync -run TestSyncActiveMirrorSkipsLocalDocumentLibraryEntriesMarkedCloudOnly
npm --prefix web run build
node desktop/scripts/build-backend-sidecar.mjs
(cd desktop && node node_modules/@tauri-apps/cli/tauri.js build --bundles app --config '{"build":{"beforeBuildCommand":""}}')
node desktop/scripts/check-desktop-runtime.mjs --require-new
git diff --check
```

桌面验证要点：

- 打开新包时使用完整路径：`/Users/zhongmoshu/Desktop/work/Vola/desktop/target/release/bundle/macos/Vola.app`。
- 不要只按应用名打开 `Vola`，历史记录里可能会拉起旧的 `src-tauri` 包。
- 不要在仓库根目录跑 Tauri 桌面构建；桌面包构建应在 `desktop/` 目录执行。
- macOS 权限弹窗不能只靠自动化断言。涉及本机目录扫描时，还需要人工观察是否触发 Music、Pictures、Documents、Desktop 等权限请求。

## 可沉淀资产清单

| 资产类别 | 用途 | 来源文件 | 适用场景 | 禁止事项 | 验证方式 |
| --- | --- | --- | --- | --- | --- |
| project context：Vola 产品边界 | 让后续 Codex / Claude Code 先理解 Vola 是私有 Agent 资产 Hub，而不是执行平台。 | `README.zh-CN.md`、`docs/core-principles.zh-CN.md`、本文 | 新 Agent 接手 Vola、写产品文案、设计入口、判断功能是否跑题。 | 不把 Vola 写成通用聊天客户端、公开 Skill 市场、企业审批后台或任务执行平台；不把代码现状直接当成已批准产品意图。 | 对照 README 和核心原则；新增功能说明必须能映射到资产保存、同步、审查或复用。 |
| handover：Codex Console 资产化流程 | 记录 Codex 资料如何进入 Vola：memory candidates、handover、artifact registry、skill candidates、automation health。 | `docs/codex-console-goal-gap-audit.zh-CN.md`、`docs/agent-context-client-iteration-2026-07-06.zh-CN.md` | 改 Codex Console、写交接摘要、处理成功线程里的 Skill 草稿、保存 artifact 索引。 | 不全量写入长期记忆；不自动安装 Skill Candidate；不从 Vola 自动启用 hook；不把自动 role 当成人工确认。 | 目标测试：`go test ./internal/api -run TestSQLiteSharedServerLocalCodexConsole`；前端：`npm --prefix web run build`；artifact / handover / skill 保存后检查 Hub 路径和 saved 状态。 |
| playbook：项目 Markdown 和 Agent Context Review | 把本机项目 Markdown 变成可审查、可同步、可交给 AI 的上下文包。 | `docs/codex-project-docs-sync-strategy.zh-CN.md`、`docs/codex-project-markdown-management-open-source-research-2026-07-03.zh-CN.md`、`docs/local-knowledge-index-llm-wiki.zh-CN.md`、`docs/agent-context-client-iteration-2026-07-06.zh-CN.md` | 扫描 Codex 项目、保存 Vola portable copy、展示 Git 状态、跨电脑读取 Hub 副本、复制审查交接给下个 AI。 | 不自动改原文；不自动 commit / push；不改 `.gitignore`；不把 Vola 副本写回项目目录；不自动扫描系统目录、整段用户目录或 symlink 目标。 | 目标测试：`TestSQLiteSharedServerLocalLibraryScan`、`TestSQLiteSharedServerLocalCodexProjectDocsImport`、`TestBuildLocalDocumentPreview`、`TestLocalKnowledgeGitStatusAndStaging`；检查 metadata：`sync_channel=vola-cloud`、`exclude_from_git=true`、`portable_read_policy`。 |
| release runbook：Vola Desktop 验证 | 避免桌面验证跑到旧包或只验证了 web 构建，保证新 `.app`、sidecar、运行检查一致。 | `docs/codex-console-goal-gap-audit.zh-CN.md`、`docs/agent-context-client-iteration-2026-07-06.zh-CN.md` | 修改桌面、Codex Console、项目文档页、Tauri capability 或内置前端产物后。 | 不用应用名启动；不在根目录跑 Tauri；不把 DMG 失败美化成 `.app` 验证通过；不忽略旧进程。 | `npm --prefix web run build`、`node desktop/scripts/build-backend-sidecar.mjs`、`(cd desktop && node node_modules/@tauri-apps/cli/tauri.js build --bundles app --config '{"build":{"beforeBuildCommand":""}}')`、`node desktop/scripts/check-desktop-runtime.mjs --require-new`，再人工打开新包确认页面。 |
| prompt template：短格式沉淀卡 | 把长文档或开发记录变成问题卡、决策卡、交接卡，方便下个 Agent 读少量关键资料后行动。 | `docs/vola-redesign-product-brief.zh-CN.md`、`docs/local-knowledge-index-llm-wiki.zh-CN.md` | 保存项目文档后、交接任务、审查文档是否值得变成 Skill / MCP 说明 / 项目决策。 | 不生成没有来源的长总结；不鼓励无限收藏；不把“加入 Skill 候选 / MCP / memory”写成已经完成。 | 每张卡至少包含问题、来源路径、适用边界、下一步动作；人工审查后才写入正式 Skill、MCP 说明或长期上下文。 |
| playbook：Vola 前端页面减负 | 让后续 UI 改动回到工作台体验：状态清楚、动作少、列表优先、少解释。 | `docs/vola-ui-style-guardrails.zh-CN.md`、`docs/desktop-agent-ui-open-source-research-2026-06-23.zh-CN.md`、`docs/agent-context-client-iteration-2026-07-06.zh-CN.md` | 改 Dashboard、资产页、项目文档页、团队页或新增页面。 | 不做营销 hero；不把首页做成多卡片看板；不让生命周期说明挤占主流程；不把 Skill / MCP / 团队资料做成卡片墙。 | `npm --prefix web run build`；源码检索关键可见文案；桌面或浏览器检查第一屏是否只显示状态和核心动作。 |
| MCP 说明：Stitch MCP Codex 连接 | 保存 Stitch MCP 的配置层、代理层、远端层、会话层检查方法，避免把会话未暴露工具误判为远端失败。 | `docs/stitch-mcp-codex-connection-2026-06-24.zh-CN.md` | 处理 Stitch MCP、API key 远程 MCP、Codex 当前会话没有 `mcp__stitch` namespace。 | 不展示 API key；不把配置存在当成当前会话可用；不保留临时 MCP alias；不把 Stitch 特例泛化成所有 MCP。 | 配置层看 `codex mcp list` 脱敏输出；代理层跑 `--self-test`；远端层验证 `initialize` / `tools/list`；会话层实际调用 `mcp__stitch.list_projects` 或 `mcp__stitch.list_screens`。 |
| playbook：安全扫描和大目录索引 | 扫描大量项目资料时保护本机隐私目录，避免页面卡住或触发系统权限弹窗。 | `docs/agent-context-client-iteration-2026-07-06.zh-CN.md` | Codex 项目文档导入、本地 library index task、大目录 Markdown 预览和分页。 | 不默认扫描 `~/Desktop`、`~/Documents`、`~/Downloads`、`~/Music`、`~/Pictures`、`~/Movies`、`~/Library`、`/Applications`、`/System`、`/Volumes`；不跟随 symlink 自动预览。 | 目标测试：`TestResolveLocalLibraryRootsDefaultAvoidsProtectedUserFolders`、`TestLocalLibraryScanSkipsProtectedUserRoots`、`TestLocalLibraryScanSkipsProjectFolderUnderDocuments`、`TestNormalizeLocalLibraryTrackedRootsSkipsProtectedRoots`；真实桌面观察权限弹窗。 |

## 候选 Skill

以下是候选，不代表已经安装到 Codex / Claude Code。需要进入正式 Skill 前，应由用户或维护者审查，再写入 Vola Hub 或项目内 `docs/skills/`。

### 候选 1：Vola 桌面运行验证

- 触发场景：修改 `web/`、`internal/web/dist`、`desktop/`、Codex Console、项目文档页、Tauri capability 或 sidecar 后，需要确认新桌面包真的运行。
- 输入资料：改动文件列表、`desktop/target/release/bundle/macos/Vola.app`、`desktop/scripts/check-desktop-runtime.mjs`、相关测试输出。
- 操作步骤：构建 web；构建 sidecar；在 `desktop/` 下构建 app-only；用完整 `.app` 路径启动；执行 runtime check；人工检查关键页面和权限弹窗。
- 验证命令：见上文 release runbook。
- 禁止事项：不用应用名启动；不验证旧 `src-tauri` 包；不把 DMG 失败说成完整桌面 release 已通过；不忽略 `check-desktop-runtime` 失败。
- 回退方式：关闭旧进程；重新从 `desktop/` 构建；如 DMG 失败但 `.app` 可用，只报告 `.app` 验证结果和 DMG 缺口。

### 候选 2：Codex 项目 Markdown 资产审查

- 触发场景：用户要把 Codex 项目资料、README、设计记录或开发日志整理成 Agent 可用资产。
- 输入资料：tracked roots、Markdown index task、原始路径、Hub path、Git 状态、AI 摘要和人工备注。
- 操作步骤：限制扫描范围；建立后台索引；预览少量关键文档；记录来源和读取策略；保存 Vola portable copy；生成问题卡、决策卡或交接卡；按审查结果建议 Skill / MCP 说明 / 项目资料 / 长期上下文。
- 验证命令：`go test ./internal/api -run 'TestSQLiteSharedServerLocalLibraryScan|TestSQLiteSharedServerLocalCodexProjectDocsImport|TestBuildLocalDocumentPreview|TestLocalKnowledgeGitStatusAndStaging'`，以及 `npm --prefix web run build`。
- 禁止事项：不改原文；不自动提交 Git；不把候选资产写成正式资产；不扫描受保护目录。
- 回退方式：索引任务失败时保留错误和已完成数量；内存结果丢失时用 `index-task/latest` 查看最近已完成任务；原路径不存在时读取 Hub 副本。

### 候选 3：Stitch MCP Codex 连接修复

- 触发场景：Codex 配置里有 Stitch MCP，但当前会话没有暴露 `mcp__stitch`，或远程 streamable HTTP 握手失败。
- 输入资料：脱敏后的 Codex MCP 配置、Stitch API key 所在环境变量、`connect-stitch-mcp` skill 脚本、自检输出。
- 操作步骤：检查配置层；运行 stdio proxy 自检；用同一份 key 验证远端 `initialize` 和 `tools/list`；新会话实际调用 `list_projects`；必要时用临时 alias 验证后删除。
- 验证命令：`node <connect-stitch-mcp>/scripts/stitch_http_stdio_proxy.mjs --self-test`，以及当前会话的 `mcp__stitch.list_projects` / `mcp__stitch.list_screens`。
- 禁止事项：不在仓库或日志里暴露 API key；不把 Stitch 特殊行为写成通用 MCP 规则；不把配置层成功当成会话层成功。
- 回退方式：说明“配置和远端可用，但当前 Codex 会话未暴露工具”；换新会话或临时 alias 验证；保留最终唯一 `stitch` 配置。

## 产品边界

Vola 做：

- 管理个人和小团队的 Agent 资产。
- 保存原始资产和 metadata。
- 同步到本机 AI 工具、团队和云端。
- 生成候选记忆、候选 Skill、学习报告和改进提案。
- 让用户确认后再改资产。

Vola 不做：

- 不变成另一个 Coding Agent。
- 不变成公开 Skill 市场。
- 不静默安装第三方 MCP server。
- 不自动提交或推送用户项目 Git。
- 不把所有 Markdown 当成同一种文件处理。

## 下一步建议

1. 把 Dashboard 的指标也按这七步归类，比如收集数、已识别数、已同步数、待学习数。
2. 让 MCP 资产也进入 learning summary，至少生成“配置说明缺失、健康检查失败、同步边界不清”这类提案。
3. 让项目 Markdown 进入 learning summary，生成“值得沉淀成 Skill / MCP 说明 / 项目决策”的建议。
4. 做一个统一的“待审改进”入口，汇总 memory candidate、skill candidate、growth proposal、Markdown 变化提示。

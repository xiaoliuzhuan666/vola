# Vola Agent 资产库迭代记录（2026-07-06）

## 当前主线

Vola 继续沿着“个人和小团队的 Agent 资产库”推进：Skill、MCP、项目 Markdown、长期上下文、团队资产，都围绕保存副本、同步到工具、交给 AI 使用、人工审查后继续演进。

本次吸收的外部启发是：Vola 不能只像备份工具，也要像一个本地优先的 Agent context client。它要能面对大量散落在本机的 Markdown 和项目资料，轻量扫描、保留原文路径、保存 Vola Hub 副本，并清楚告诉用户资料现在从哪里读、是否进入 Git、是否可以云端同步。

## 本次已开发

### 1. Memory 增加 people 目标

- Codex Console memory sync 现在支持 `target: "people"`。
- people 目标会写入 `/memory/people/<slug>.md`。
- 每条写入内容带 `<!-- codex-console-people-memory:<id> -->` marker，重复同步会跳过。
- 前端同步目标增加 People memory 选项，并显示 `/memory/people` 写入说明。

### 2. 项目文档多端体验增强

- 项目 Markdown 索引区增加“本次扫描状态”：找到多少 Markdown、当前展示多少 Markdown。
- 保存结果区增加“保存策略”：Hub 副本、云端可同步、默认跳过 Git。
- 当前文档详情继续显示原文路径、Vola Hub 副本、当前读取来源和重新绑定项目目录建议。

### 3. Codex Console artifact 审查更完整

- artifact registry 支持 `artifact_marks`，可把交付物标为 final、evidence、intermediate、log、ignored。
- registry 会保存 `review_status` 和 `marked_at`。
- GET Codex Console 会把已保存标记回填到 artifact 列表和详情。
- 项目 artifact handoff 排序会优先 final 和 evidence。
- 前端 artifact 详情页增加人工审查按钮，列表中显示已标记状态。

### 4. 自动化健康摘要增强

- Codex automation TOML 解析新增 `last_run_at`、`next_run_at`、`last_error`。
- Codex Console automation 响应新增 `health`、`last_run_at`、`next_run_at`、`last_error`。
- 前端 automation 列表和详情显示健康状态、最近运行、下次执行和最近错误。

### 5. 大目录导入防崩保护

- 本地 Markdown 扫描默认限制为 900 个 Markdown、160 个项目候选。
- 硬限制为 1500 个 Markdown、240 个项目候选、240 个扫描根目录。
- Codex 项目文档登记一次只处理前 160 个新项目目录，并返回提醒。
- 前端 Codex Console 和 Projects 页统一使用 900 / 160 请求数量。
- tracked roots UI 只展示前 160 个目录，并提示还有多少未显示。
- local knowledge index 的 Git 状态检查改成按 Git root 批量查询，减少大量 Markdown 时的 per-file Git 调用。

### 6. 大目录索引改为后台任务

- 新增 `/api/local/library/index-task`：启动本地 Markdown 索引后台任务。
- 新增 `/api/local/library/index-task/{id}`：查询任务状态、进度、开始/更新时间、完成数量和失败信息。
- 新增 `/api/local/library/index-task/{id}/cancel`：停止正在进行的索引任务。
- 新增 `/api/local/library/index-task/{id}/page`：任务完成后按页读取索引结果，默认每页 120 个 Markdown，服务端最大 300 个。
- 后台任务使用独立 context，不会因为前端 HTTP 请求断开就直接中止。
- 停止任务时会把 cancel 传给本地目录扫描和 Markdown 解析，减少大目录导入卡住或闪退的概率。
- 完成结果会在内存保留 6 小时，用户可以继续分页查看最近一次任务结果。
- 旧的 `/api/local/library/index` 同步接口保留，避免影响旧调用。

### 7. 项目 Markdown 页面改为任务体验

- Codex Console 项目 Markdown 扫描优先使用后台任务，不再等一个大请求一次性返回。
- 页面增加“后台任务”状态：排队中、扫描中、停止中、已完成、失败、已取消。
- 扫描时增加“停止扫描”按钮。
- 任务完成后前端按页读取结果，并在读取过程中逐步更新 Markdown 列表。
- Markdown 列表默认每组只挂载 36 条，用户点“继续显示”再增加一组数量。
- 这次做的是受控窗口渲染，还不是严格按滚动位置计算的虚拟列表；真实超长列表组件适合下一步处理。

## 本次验证

已通过：

```bash
GOCACHE=/private/tmp/vola-go-cache go test ./internal/api -run 'TestSQLiteSharedServerLocalCodexConsole|TestSQLiteSharedServerLocalLibraryScan|TestSQLiteSharedServerLocalCodexProjectDocsImport|TestSQLiteSharedServerLocalDocumentLibraryUploadSharing|TestLocalKnowledgeGitStatusAndStaging|TestBuildLocalKnowledgeIndexLinksConceptsAndBacklinks'
GOCACHE=/private/tmp/vola-go-cache go test ./internal/localgitsync -run TestSyncActiveMirrorSkipsLocalDocumentLibraryEntriesMarkedCloudOnly
npm --prefix web run build
node desktop/scripts/build-backend-sidecar.mjs
(cd desktop && node node_modules/@tauri-apps/cli/tauri.js build --bundles app --config '{"build":{"beforeBuildCommand":""}}')
open -n /Users/zhongmoshu/Desktop/work/Vola/desktop/target/release/bundle/macos/Vola.app
node desktop/scripts/check-desktop-runtime.mjs --require-new
```

覆盖到的新增测试：

- people memory 写入 `/memory/people`、重复同步跳过、Console 回填 synced 状态。
- artifact mark 写入 registry，并在 GET Codex Console 中回填。
- automation health 字段从 Codex automation 配置读出。
- local library 扫描过多 Markdown 时区分 found/shown，并返回 warning。

桌面端验证：

- 已重新打包 `/Users/zhongmoshu/Desktop/work/Vola/desktop/target/release/bundle/macos/Vola.app`。
- 已启动新 `.app`。
- `check-desktop-runtime.mjs --require-new` 确认 app 进程和 sidecar 进程都来自新打包路径。
- 已通过截图确认 Vola 主窗口渲染正常。

## 继续迭代验证

已通过：

```bash
GOCACHE=/private/tmp/vola-go-cache go test ./internal/api -run 'TestSQLiteSharedServerLocalCodexProjectDocsImport|TestSQLiteSharedServerLocalLibraryScan|TestBuildLocalKnowledgeIndexLinksConceptsAndBacklinks|TestLocalKnowledgeGitStatusAndStaging'
npm --prefix web run build
git diff --check -- internal/api/router.go internal/api/local_knowledge_index.go internal/api/local_platform_codex_test.go web/src/api.ts web/src/pages/CodexConsolePage.tsx web/src/index.css
node desktop/scripts/build-backend-sidecar.mjs
(cd desktop && node node_modules/@tauri-apps/cli/tauri.js build --bundles app --config '{"build":{"beforeBuildCommand":""}}')
open -n /Users/zhongmoshu/Desktop/work/Vola/desktop/target/release/bundle/macos/Vola.app
node desktop/scripts/check-desktop-runtime.mjs --require-new
```

新增覆盖：

- Codex 项目文档登记后，可以启动 local library index task。
- 任务可轮询到 `done`。
- 分页接口可按 `limit=1` 返回第一页索引文档，并保留完整任务状态。
- 前端 TypeScript 和生产构建通过。
- 已重新构建 sidecar 和 `.app`。
- 已启动新 `.app`，运行检查确认 app 进程和 sidecar 都来自 `/Users/zhongmoshu/Desktop/work/Vola/desktop/target/release/bundle/macos/Vola.app`。

本轮当时还没做，后续更新见下方 2026-07-07 记录：

- 没有用真实的大型 Codex 项目目录做导入复测；这次只确认了新 `.app` 能启动，且自动化测试覆盖了任务接口。
- 没有做跨重启的断点恢复；当前“继续查看”依赖后台任务完成后的内存结果。
- 没有引入严格滚动虚拟列表库；当前先用分页读取和受控窗口渲染降低一次性渲染压力。

## 后续建议

1. 做桌面端真实运行验证：打开新构建的 `.app`，用包含大量项目的真实 Codex 目录复测导入、扫描、保存、页面跳转。
2. 做跨重启恢复：把任务游标、已扫描 roots、已解析文档页、失败位置保存到本机任务表。
3. Codex Console artifact 增加文件预览和打开能力：图片、Markdown、PDF、HTML 至少要能在详情里预览或打开。
4. Automation health 接入真实运行记录：除了配置字段，还要读取最近执行结果、失败原因、下次调度时间。
5. 引入严格滚动虚拟列表：tracked roots、Markdown、artifact、runs 都适合按可视区域挂载。

## 2026-07-07 继续迭代

### 1. 真实 Codex 大目录复测结果

已用本机真实 Codex 项目记录做过一次桌面端压力复测：

- Codex project docs import 读取到 32 个 tracked roots。
- 本次自动新增 1 个 root，跳过 19 个无法登记或不符合项目目录规则的来源。
- 导入登记耗时约 37 秒。
- local library index task 完成后返回 1500 个 Markdown、240 个项目、240 个概念。
- 任务 warning 为 146 条，结果分 5 页读取，最终读取 1500 / 1500。
- `latest` task 接口可以返回同一个已完成任务。
- 测试脚本一开始轮询过快，触发过 API 429；任务本身继续完成。
- 当时观察 app 和 sidecar 内存占用没有异常上涨。

这次复测同时暴露出严重体验问题：自动扫描有机会触发 macOS 对 Music、Pictures、系统应用等目录的权限弹窗。这类弹窗会让用户感觉软件在越权读取电脑，必须优先修正。

### 2. 本机扫描权限保护

已完成服务端保护：

- 默认扫描范围移除 `~/Desktop`、`~/Documents`、`~/Downloads`。
- 默认扫描范围只保留 Codex / Agent 工具目录：`~/.agents/skills`、`~/.codex/skills`、`~/.codex/rules`、`~/.codex/memories`、`~/.codex/memories_extensions`、`~/.codex/plugins/cache`。
- 扫描前会拒绝 `/Applications`、`/System`、`/Library`、`/Network`、`/Volumes`。
- 扫描前会拒绝用户目录下的 `Music`、`Pictures`、`Movies`、`Library`、`Applications`。
- 直接扫描 `~/Desktop`、`~/Documents`、`~/Downloads` 会被拒绝；这类目录下的项目子目录也不再自动进入。
- 后续如果要支持这些位置，需要做“用户主动选择目录 + 清晰授权说明”，不能由 Codex 记录自动触发。
- 保存 tracked roots 时也会做同样检查，旧数据即使进入扫描请求，服务端仍会在读取前跳过。
- WalkDir 增加读取数量上限：单个 root 最多 60000 个文件系统条目，总任务最多 180000 个条目。
- 单个 root 超限时只停止该 root，继续处理后续项目；总任务超限时停止整个扫描。

前端也增加了显式说明：项目 Markdown 扫描不会自动展开音乐、图片、系统应用或整段用户目录；保存到 Vola 的仍是 Hub 副本，原文件不改动，默认不进入 Git。

### 3. 任务结果跨重启查看

已完成轻量持久化：

- index task 完成后会把任务状态和完整索引结果保存到本机 cache。
- 新增 `GET /api/local/library/index-task/latest`，用于恢复最近一次任务。
- `GET /api/local/library/index-task/{id}` 和分页接口在内存未命中时会尝试从本机 cache 读取。
- App 重启后可以继续查看最近一次已完成任务结果。
- 如果重启前任务还在 queued、running、canceling，恢复时会标记为 failed，并提示任务在完成前停止。

这不是“扫描任务断点续跑”。它解决的是跨重启继续查看已完成结果；真正的断点续跑还需要单独的任务游标和分段扫描状态。

### 4. Markdown 列表虚拟渲染

已把原来的“继续显示更多”改成按滚动位置计算的窗口渲染：

- Markdown 列表用固定行高和 overscan 控制挂载数量。
- 列表滚动时只渲染可视区域附近的行。
- 大结果集不再一次性挂载全部 Markdown 行。

当前实现是项目内轻量虚拟列表，没有引入第三方 virtual list 库。

### 5. 新增测试

新增覆盖：

- 默认扫描范围不包含 Desktop、Documents、Downloads、Music、Pictures、Movies、Library、Applications。
- Music、Pictures、Documents 作为扫描 root 时会被跳过，里面的 Markdown 不会被读取。
- Documents 下明确的项目目录也不会自动扫描，避免触发 macOS 文稿目录权限请求。
- 保存 tracked roots 时会跳过 Music 和 Documents，只保留安全项目目录。

已通过：

```bash
GOCACHE=/private/tmp/vola-go-cache go test ./internal/api -run 'TestResolveLocalLibraryRootsDefaultAvoidsProtectedUserFolders|TestLocalLibraryScanSkipsProtectedUserRoots|TestLocalLibraryScanSkipsProjectFolderUnderDocuments|TestNormalizeLocalLibraryTrackedRootsSkipsProtectedRoots|TestSQLiteSharedServerLocalCodexProjectDocsImport|TestSQLiteSharedServerLocalLibraryScan|TestSQLiteSharedServerLocalLibraryTrackedRoots|TestSQLiteSharedServerLocalLibraryScanLimitsWarnings|TestBuildLocalKnowledgeIndexLinksConceptsAndBacklinks|TestLocalKnowledgeGitStatusAndStaging'
```

### 6. 还需要重新验证

- 已重新构建 sidecar 和 `/Users/zhongmoshu/Desktop/work/Vola/desktop/target/release/bundle/macos/Vola.app`。
- 已启动新 `.app`，`check-desktop-runtime.mjs --require-new` 确认 app 和 sidecar 都来自新包路径。
- 桌面 API 直接扫描 `~/Music`、`~/Pictures`、`~/Documents`、`~/Desktop/work/Vola` 时，`roots_scanned=0`、`markdown_found=0`，四个 root 都在读取前跳过。
- Codex project docs import 用真实本机记录复测，耗时约 20.9 秒，当前 tracked roots 为 32，新增 0，跳过 32 个本次候选。
- local library index task 复测完成：32 个 tracked roots 中扫描 2 个，1500 个 Markdown，15 个项目，240 个概念，31 条 warnings。
- 分页接口返回第一页 300 个，总数 1500；`latest` task 与本次 task 一致。
- 本次轮询间隔为 2.5 秒，没有触发 429。
- 复测后进程 RSS：app 约 49MB，sidecar 约 170MB。

仍需人工观察：macOS 权限弹窗无法用当前脚本直接断言；这次 API 路径没有再卡在 Desktop/Documents 读取上，但还要在用户真实点击流程中观察是否仍有权限提示。

## 2026-07-07 Agent Context Review 视图

这次没有把项目文档区扩展成通用 Markdown 阅读器，而是改成更窄的 Agent Context Review 视图。它服务的是资料审查和 Agent 资产演进：用户确认来源、读的是原文还是 Hub 副本、是否进入 Git、该保存到哪里，AI 再基于这些确认生成 Skill、MCP 说明、项目资料或长期上下文。

### 1. 新增安全 Markdown 预览接口

- 新增 `GET /api/local/library/document-preview`。
- 只读取 Markdown，最大预览 256KB，超过会返回 truncated。
- 预览前继续使用本机扫描保护规则：不会自动读取系统目录、Music、Pictures、Movies、Library、Applications，也不会自动读取 Desktop、Documents、Downloads 下的宽泛路径。
- 路径含 symlink 时拒绝自动预览，避免跟随到用户没有预期的位置。
- 敏感命名的 Markdown 不自动预览。
- 返回标题、标题结构、摘要片段、mtime、size，供前端只读渲染。

### 2. Codex Console 项目文档区改为审查视图

- 左侧保留项目 / 文档列表、搜索、分类筛选、批量保存、Git 暂存操作。
- 中间新增 Markdown 只读预览，支持标题目录、代码块和链接渲染。
- 右侧集中显示：
  - 当前读的是原文还是 Vola Hub 副本。
  - 原始路径和 Hub 副本路径。
  - 保存策略：保存到 Vola 是 Hub 副本，可云端同步，默认不加入项目 Git。
  - 项目 Git 状态和单独的 stage / unstage 操作。
  - AI 提炼出的摘要、概念、链接关系和反向链接。
  - 人工审查动作：最终资料、Skill 候选、项目资料、MCP 资料、长期上下文、忽略。
- 审查备注只保存在本地 localStorage 的 review record，不自动改原文。
- “保存当前资料到 Vola”可以直接保存当前正在看的文档；批量保存仍保留。
- “复制审查交接”会生成给下个 AI 的简短 handoff，明确文档、原始路径、审查结论、保存策略、AI 摘要和人工备注。

### 3. 产品边界

- 当前视图不是完整 Markdown 编辑器。
- 不做原文自动改写。
- 不把“加入 Skill 候选 / MCP / memory”伪装成已经写入对应 Hub 资产；这一版先保存人工审查状态和 AI 交接文本。
- 真正写入 Skill、MCP 或长期上下文时，后续应接对应 Hub API，并在执行前明确写入路径和审查状态。

### 4. 验证

已通过：

```bash
npm --prefix web run build
GOCACHE=/private/tmp/vola-go-cache go test ./internal/api -run 'TestBuildLocalDocumentPreview|TestSQLiteSharedServerLocalDocumentPreview|TestResolveLocalLibraryRootsDefaultAvoidsProtectedUserFolders|TestLocalLibraryScanSkipsProtectedUserRoots|TestLocalLibraryScanSkipsProjectFolderUnderDocuments|TestNormalizeLocalLibraryTrackedRootsSkipsProtectedRoots|TestSQLiteSharedServerLocalCodexProjectDocsImport|TestSQLiteSharedServerLocalLibraryScan|TestBuildLocalKnowledgeIndexLinksConceptsAndBacklinks|TestLocalKnowledgeGitStatusAndStaging'
git diff --check -- web/src/pages/CodexConsolePage.tsx web/src/index.css web/src/api.ts internal/api/api_test.go internal/api/local_platform_codex_test.go internal/api/local_library.go internal/api/router.go internal/web/dist
```

新增测试覆盖：

- 安全 Markdown 可以预览，返回标题、内容和标题结构。
- `~/Music` 下的 Markdown 不会自动预览。
- symlink 路径不会自动预览。
- HTTP API 可以通过 `/api/local/library/document-preview` 返回预览内容。

已同步：

- `web/dist` 已重新构建。
- `internal/web/dist` 已更新为最新前端产物。

未做：

- 这次没有重新打包和打开 macOS `.app`。
- 还没有做真正写入 Skill / MCP / memory 的后端动作。

## 2026-07-07 工作台和项目文档页减负

这次用户反馈“越改越难用”，主要问题在于首页和项目文档页出现了过多解释型内容。Vola 的工作台不应该教育用户理解产品理念，而应该直接展示状态和操作入口。

### 1. 首页移除教育型区块

- 从工作台移除 `VOLA 主线 / 我的 Agent 资产库` 生命周期展示。
- 从工作台移除 `今天先看这四类资料` 的资产矩阵和推荐操作区。
- 移除 `快速入门指南`。
- 最近活动空状态不再显示“了解索引工作原理”。
- 未连接提示改为更短的状态文案：尚未连接 AI 工具，连接后可读取项目文档、Skill 与上下文包。

现在首页第一屏只保留：

- 工作台状态。
- AI 工具连接入口。
- 最近活动。
- 已有资料数量、最近索引时间、存储状态。

### 2. 项目文档页空状态减负

- 项目文档页顶部只保留两个主操作：扫描 Codex 项目 Markdown、扫描已登记目录。
- 移除顶部“打开短格式知识包”入口，避免第一屏按钮过多。
- 左侧扫描卡不再重复显示扫描按钮。
- 没有文档列表时，不提前显示右侧 Agent Context Review 细节、保存区和 AI 交接包。
- 有文档列表或选中文档后，再显示审查视图、保存到 Vola 和 AI 交接包。

### 2.1 继续清理同类文案

- 删除未使用的 `AgentAssetLifecycle` 组件，避免后续页面重新出现 `VOLA 主线 / 我的 Agent 资产库`。
- 资产工作台移除生命周期展示，`资产行动队列` 改为直接的 `资产操作`。
- Skill 学习页移除 `Skill 学习属于资产进化` 说明区。
- 源码检索确认前端已不再包含以下可见文案：
  - `VOLA 主线`
  - `我的 Agent 资产库`
  - `今天先看`
  - `快速入门`
  - `了解索引工作原理`
  - `Vola 要解决`
  - `Agent 资产生命周期`

### 3. 桌面打开权限收窄

- 移除未使用的 `tauri-plugin-opener`。
- 移除桌面 capability 里的 `opener:default`、`shell:default`、`shell:allow-open`。
- 保留 Rust 侧启动 Vola sidecar 所需的 `tauri-plugin-shell`，但不向前端开放 shell open 能力。
- 重新打包后的 `Info.plist` 没有 Music、Pictures、Apple Events 等隐私权限声明。

### 4. 验证

已通过：

```bash
npm --prefix web run build
node desktop/scripts/build-backend-sidecar.mjs
cd desktop && node node_modules/@tauri-apps/cli/tauri.js build --bundles app --config '{"build":{"beforeBuildCommand":""}}'
node desktop/scripts/check-desktop-runtime.mjs --require-new
GOCACHE=/private/tmp/vola-go-cache go test ./internal/api -run 'TestBuildLocalDocumentPreview|TestSQLiteSharedServerLocalDocumentPreview|TestResolveLocalLibraryRootsDefaultAvoidsProtectedUserFolders|TestLocalLibraryScanSkipsProtectedUserRoots|TestLocalLibraryScanSkipsProjectFolderUnderDocuments|TestNormalizeLocalLibraryTrackedRootsSkipsProtectedRoots|TestSQLiteSharedServerLocalCodexProjectDocsImport|TestSQLiteSharedServerLocalLibraryScan|TestBuildLocalKnowledgeIndexLinksConceptsAndBacklinks|TestLocalKnowledgeGitStatusAndStaging|TestSQLiteSharedServerLocalDocumentLibraryUploadSharing'
```

真实桌面验证：

- 已打开 `/Users/zhongmoshu/Desktop/work/Vola/desktop/target/release/bundle/macos/Vola.app`。
- 首页确认已移除主线宣讲、四类资料推荐、快速入门指南。
- 项目文档页空状态确认只显示扫描入口、扫描状态和文档列表空状态。
- 新桌面进程来自当前 bundle，sidecar 正常启动。

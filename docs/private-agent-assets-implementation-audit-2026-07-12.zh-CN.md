# Vola 私有 Agent 资产桌面端实施审计

更新日期：2026-07-12

## 审计目标

检查下面这项产品目标在当前工作区中的真实状态：

> 让不适合进入 Git 的私有 Agent 资料，在多台电脑上持续可用、来源明确、可以恢复，并能安全交给本地 Agent。

本文区分四种状态：

- `已验证`：本次已有可复查的构建、运行或浏览器验证证据。
- `已写入代码`：实现和对应测试代码已存在，但相关修改后还没有重新编译或运行验证。
- `待用户验证`：必须在 Tauri 或真实多电脑环境中确认。
- `后续能力`：当前方案明确不宣称已经具备。

## 要求与证据

| 要求 | 当前状态 | 代码或文档证据 |
| --- | --- | --- |
| 产品定位保持为私有 Agent 资产中心 | 已写入文档 | `docs/core-principles.zh-CN.md` |
| 市场调研与继续开发判断 | 已写入文档 | `docs/agent-data-hub-competitor-research.zh-CN.md`、`docs/private-agent-assets-multidevice-plan-2026-07-11.zh-CN.md` |
| Tauri 是正式产品入口 | 已验证 | release workflow、`src-tauri/tauri.conf.json`、正式 app-only 构建与启动 |
| 默认窗口 `1280×820`，最小窗口 `900×600` | 已写入代码 | `src-tauri/tauri.conf.json` |
| 设备台账式页面布局 | 已验证 | `web/src/pages/DashboardPage.tsx`、`web/src/device-ledger.css`；Playwright `900×600` 无页面级横向溢出 |
| 主导航聚焦总览、资料、Skills、MCP、设备、团队 | 已写入代码 | `web/src/App.tsx` |
| Markdown、Skill、MCP 选择同步范围 | 已写入代码 | `internal/api/local_asset_policies.go`、`web/src/pages/DashboardPage.tsx` |
| `local_only` 不进入 Hub | 已写入代码 | `applyLocalAssetPoliciesToBundle` 和对应测试 |
| 设备控制配置不进入 Hub 或 Git mirror | 已写入代码 | MCP runtime、tracked roots 路径级过滤；`internal/localgitsync/service.go` |
| 旧设备配置曾进入 Git 历史时明确告警 | 已写入代码 | Git mirror 检测历史路径；备份页列出具体文件并提示轮换凭证与人工处理历史 |
| 多设备身份和逐资产回执 | 已写入代码 | `internal/api/local_device_ledger.go`、`internal/api/local_device_assets.go` |
| 来源设备、原始路径、Hub 路径和 checksum | 已写入代码 | `internal/api/local_library.go`、台账来源链详情 |
| Hub 恢复必须先预览再确认 | 已写入代码 | `/api/local/cloud/pull/preview`、fingerprint 确认和桌面同步弹窗 |
| 预览后 Hub 变化时拒绝恢复 | 已写入代码 | expected fingerprint 校验 |
| 后台比较本机和 Hub | 已写入代码 | `internal/api/local_cloud_background.go` |
| 安全自动上传只处理单边本机变化 | 已写入代码 | 共同基线、`local_changed` 判断和条件 import revision |
| 自动获取不会覆盖本机 | 已写入代码 | 后台不调用 pull，恢复继续要求人工确认 |
| Skill 安装不覆盖手工目录 | 已有能力并保留 | managed marker 和本地同步预览 |
| MCP portable definition 不带凭证和本机路径 | 已写入代码 | `internal/api/local_mcp_portable.go` |
| MCP 凭证只保存在设备 Vault | 已写入代码 | `internal/api/local_mcp_secrets.go` |
| MCP Gateway 从 Vault 解析受约束引用 | 已写入代码 | `internal/mcp/gateway.go` |
| MCP 页面与 Gateway 使用相同的 Vault scope 校验 | 已写入代码 | 任意或伪造 scope 不会显示为当前设备可用 |
| 旧 MCP 明文配置在同步前迁移 | 已写入代码 | `prepareLocalMCPDeviceConfigForSync` |
| 本机 Markdown 关键词检索持久化 | 已写入代码 | `internal/services/local_context_service.go`、SQLite FTS |
| Agent 先搜索再读有限片段 | 已写入代码 | `search_local_context`、`read_local_context_snippets` |
| Agent 读取带路径、行号和读取校验 | 已写入代码 | snippet response 的 `source_mode`、行号、`read_checksum`、`checksum_scope` |
| 目录授权撤销后旧索引不可继续读取 | 已写入代码 | `invalidateLocalKnowledgeIndex`、`ClearIndex` |
| 主资料页选择 1-5 项并预览上下文包 | 已验证 | Playwright 已选择前 5 项并打开可滚动预览弹窗 |
| 未配置 MCP 不能交给 Agent | 已写入代码 | MCP 设备状态和上下文包选择限制 |
| 托盘驻留、关闭隐藏、登录时隐藏启动 | 部分验证 | 关闭隐藏、`--hidden` 启动和重新激活窗口通过；托盘菜单点击与真实登录重启未验证 |
| Tauri 与 Go sidecar 使用同一版前端 | 已验证 | 正式构建执行 `web/dist` 到 `internal/web/dist` 同步；sidecar 返回的 JS/CSS 资产名与内嵌产物一致 |
| MCP 空状态不产生 404 | 已验证 | 新构建中 `/api/local/mcp/portable` 通过应用认证返回空配置；MCP 页面 0 error、0 warning |

## 验证状态

- `gofmt` 已用于本次新增和修改的 Go 文件。
- `git diff --check` 已通过。
- 在最新三项修复之前，`GOCACHE=/private/tmp/vola-go-cache go test ./...`、`npm --prefix web run build`、`cargo fmt --check`、`cargo check` 和正式 app-only Tauri 构建均通过。
- 正式产物 `src-tauri/target/release/bundle/macos/Vola.app` 已启动；sidecar `/api/health` 返回 SQLite `status=ok`。
- 关闭窗口后应用和 sidecar 继续运行；`--hidden` 启动后健康检查通过，重新激活应用可恢复窗口。
- Playwright `900×600` 验证中，`body` 与 `main` 横向溢出均为 0；表格高度限制后 inspector 从视口内开始。上下文包可选择 5 项并打开。
- Skills、设备、团队页面没有 console error。MCP 页面原有的 portable definition 404 已修复，新构建验证为 0 error、0 warning。
- 最新修改已经重新执行前端 typecheck、Vite production build、Go sidecar build 和 Tauri release app 打包。应用使用 `--hidden` 启动后，app 与 sidecar 持续运行，`/api/health` 返回 SQLite `status=ok`。

## 待用户验证

- `1280×820` 与 `900×600` 的资料、MCP 等页面继续完成正式 Tauri 逐页检查。
- 托盘图标点击、托盘退出、明确退出和真实登录重启。
- 主资料页第 6 项限制与未配置 MCP 禁用状态。
- 两台真实电脑使用同一 Hub 完成上传、预览恢复、来源路径回退和设备回执。
- MCP 凭证保存、页面不回显、Gateway 启动、凭证删除和另一台设备重新配置。
- 断网、revision 冲突、双方变化和后台失败退避。

桌面验收步骤继续以根目录 `design-qa.md` 为准。

## 明确后续

- 系统 Keychain / Credential Manager 保护 Vault 主密钥。
- 文档内容级三方合并和持久 tombstone。
- 设备撤销、可信设备和远程清除本机安装副本。
- tracked roots 目录变化监听、低电量和 CPU 资源策略。
- `context.outline`、精确章节读取和独立来源状态工具。
- PDF、docx、epub、HTML 和邮件解析。
- 暂停项：本地语义检索、embedding 与复杂混合排序；2026-07-13 产品决定继续使用关键词、来源关系和有限片段读取。

这些后续能力不能出现在当前完成声明中，也不影响现有 Markdown、Skill、MCP 多端主流程的边界表达。

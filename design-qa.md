# Vola 设备台账桌面端 QA

更新日期：2026-07-12

## 视觉基准

- 产品形态：Tauri 桌面应用。
- 默认窗口：`1280×820`。
- 最小窗口：`900×600`。
- 视觉方向：设备台账；中性背景、低圆角、列表优先、来源链详情。
- 浏览器截图只能用于共用 React 界面检查，不能代替桌面验收。

## 已有界面证据

- 总览：`output/design-qa/device-ledger/overview-1280x720.png`
- 窄屏总览：`output/design-qa/device-ledger/overview-390x844.png`
- Skills：`output/design-qa/device-ledger/skills-1280x720.png`
- MCP：`output/design-qa/device-ledger/mcp-1280x720-v2.png`
- 设备空状态：`output/design-qa/device-ledger/devices-empty-1280x720.png`

这些截图来自浏览器开发环境，只能证明页面布局方向，不能证明 Tauri 窗口、托盘或本地 sidecar 行为。

## 桌面验收清单

- [ ] `1280×820` 打开总览、资料、Skills、MCP、设备和团队页面。
- [x] `900×600` 下主导航、资产列表、来源详情和主要操作可到达，无页面级横向溢出。共用 React 页面测得 `body 900/900`、`main 813/813`；表格只在自身区域横向滚动。
- [x] 关闭主窗口后窗口隐藏，Go 本地服务继续运行。
- [ ] 开启后台同步检查后，关闭主窗口并等待设定间隔，设备台账仍能显示新的最近检查时间。
- [ ] 后台发现 Hub 变化时显示待确认数量，不自动写入本机；关闭开关后不再更新下次检查时间。
- [ ] 未完成一次人工上传或恢复前，“安全自动上传”不可开启。
- [ ] 基线建立后只有本机变化、Hub 未变化时可自动上传，并更新“最近自动上传”；Hub 变化或双方变化时不自动写入任一侧。
- [ ] 断网时显示错误与下次重试时间，连续失败逐步延长间隔；网络恢复成功后失败次数清零。
- [ ] 开启“登录系统时启动”后重新登录，Vola 不弹出主窗口，托盘图标存在，Go sidecar 和后台检查可用。
- [ ] 关闭“登录系统时启动”后重新登录，Vola 不自动启动。
- [ ] 左键托盘图标或“打开 Vola”恢复并聚焦主窗口。
- [ ] 托盘“退出 Vola”和 macOS `Cmd+Q` 能退出应用并终止 Go sidecar。
- [ ] 总览显示资产来源、同步范围、当前设备状态和其他设备状态。
- [x] 主资料页可选择前 5 项并打开上下文包；本次已验证批量选择 5 项和预览弹窗。第 6 项限制与未配置 MCP 禁用仍需单独复验。
- [ ] 上下文包逐项显示实际读取路径、读取模式、原始来源、Hub 路径、来源设备、checksum、同步范围和当前设备状态。
- [ ] 原文存在时使用 `prefer_original` 路径；原文缺失时使用 `hub_fallback`，单条“复制路径”和上下文包结果一致。
- [x] `900×600` 下新增复选列、上下文按钮和预览弹窗可用，无页面级横向溢出。弹窗宽 `500px`、高 `556px`，内容区域可滚动。
- [ ] 没有逐资产设备回执时，“其他设备”只显示可获取或可恢复，不显示成已经安装或已经可用。
- [ ] 设备完成同步后显示回执时间，以及文档副本、Skill bundle、MCP 定义数量。
- [ ] MCP 设备回执只写“已有定义”，不写成已经连接或已经可用。
- [ ] 相同资产 ID 但 checksum 不同时显示“版本待更新”或“定义不同”，不显示版本一致。
- [ ] Markdown 能区分原文、Hub portable copy 和当前读取模式。
- [ ] Markdown 来源详情显示稳定设备 ID 和 SHA-256 checksum。
- [ ] 修改、暂停或删除 tracked root 后，旧索引立即不可搜索；完成新索引后 MCP 才能重新读取该设备的 Markdown。
- [ ] 另一台设备恢复 Hub 资产后不会自动得到本机 tracked roots，必须单独授权目录。
- [ ] 桌面 Vola MCP 能看到 `search_local_context` 和 `read_local_context_snippets`；托管 MCP 不显示这两个设备工具。
- [ ] Agent 搜索结果带原始路径和标题目录；片段结果带行号、截断状态、source mode、`read_checksum` 和准确的 checksum scope。
- [ ] 未索引路径、敏感命名文件、symlink 和受保护目录只返回警告，不返回正文。
- [ ] MCP 缺少路径或凭证时显示待配置，不显示为可用。
- [ ] MCP 已保存凭证只显示“已加密”，编辑框不回显原值；保留 `KEY=` 空值后状态仍为已配置。
- [ ] 删除环境变量整行后对应凭证状态消失，缺少必需凭证时服务自动禁用。
- [ ] 保存或迁移凭证后重新加载 MCP Gateway，已配置服务可运行；Vault scope 异常或凭证丢失时只禁用对应服务。
- [ ] Vault scope 异常时 MCP 页面与 Gateway 都显示不可用，不把任意 Vault 条目误认为 MCP 凭证。
- [ ] 从另一台设备恢复 MCP 定义时只得到环境变量名称和路径占位符，不得到凭证值。
- [ ] `仅本机` Markdown、Skill 和 MCP 不进入云端上传 bundle。
- [ ] Hub 中存在历史副本时，获取操作显示跳过数量，且不会覆盖当前设备的 `仅本机` 资产。
- [ ] 点击“预览从 Hub 获取”只显示新增、更新、删除、不变、冲突和策略跳过数量，不写入本机。
- [ ] 点击“确认恢复到本机”后才写入；预览后云端内容变化时拒绝写入并提示重新预览。
- [ ] 从“我的设备”改为“仅本机”后，上传结果包含受限删除清单；Hub 旧副本消失，`.vola` 控制文件保持存在。
- [ ] Skills 仍遵守 `.vola-managed.json`，不覆盖同名手工目录。
- [ ] Git mirror 当前工作区不包含 MCP runtime 或 tracked roots；若测试仓库的旧提交曾包含这些路径，GitHub Backup 和高级设置页都列出路径并提示轮换凭证，不自动改写历史。

## 当前结论

正式 Tauri 应用已完成一次构建与本机启动验证；关闭隐藏、`--hidden` 启动、sidecar 健康检查和重新激活窗口通过。共用 React 页面在 `900×600` 下完成总览、上下文包、Skills、设备和团队检查，均无页面级横向溢出；Skills、设备和团队没有 console error。

验证中发现的 MCP 空状态 404 已改为本地专用接口；正式构建脚本也已增加 `web/dist` 到 Go 内嵌资源的同步。最新 `.app` 已重新构建并隐藏启动，sidecar 健康检查通过；sidecar 返回的 JS/CSS 资产与内嵌产物一致，MCP 页面为 0 error、0 warning。托盘图标实际点击、托盘退出、真实登录重启和两台电脑恢复尚未验证。

---

# Mission Orbit 独立交互原型 QA

更新日期：2026-07-12

## 对比证据

- source visual truth path：`output/imagegen/vola-ai-native-mission-orbit-1440x1024.png`
- implementation screenshot path：`prototypes/vola-mission-orbit/prototype-final-1440x1024-v2.png`
- 最小窗口截图：`prototypes/vola-mission-orbit/prototype-900x600-v2.png`
- full-view comparison evidence：`prototypes/vola-mission-orbit/comparison-source-vs-prototype-v2.png`
- focused region comparison evidence：`prototypes/vola-mission-orbit/comparison-focused-graph-dock-v2.png`
- viewport：`1440×1024`；另检查 `900×600`
- state：初始任务状态，已选择 4 项资料，`filesystem` 缺少当前设备凭证，目标 Agent 为 Codex

## Findings

- [P3] 星图画布边框比视觉稿更明确
  - Location：任务轨道主画布。
  - Evidence：视觉稿用点阵背景直接承接星图；原型增加了低对比边框与圆角。
  - Impact：略微增加容器感，但能提示缩放和拖动区域，不影响任务层级。
  - Fix：当前作为交互画布边界保留；正式迁移到 Vola 时可再降低边框透明度。
- [P3] Context Dock 比视觉稿更宽
  - Location：窗口底部 Context Dock。
  - Evidence：视觉稿为约半屏宽的浮动条；原型需要同时容纳 4–5 个可移除资料、目标 Agent 和交接按钮，因此扩展到主区大部分宽度。
  - Impact：视觉更接近工作台工具条，空间感略弱，但资料名称和交接目标更清楚。
  - Fix：保留当前交互优先方案；正式页面可根据真实名称长度决定是否改为两行或折叠列表。

## 五项视觉检查

- Fonts and typography：沿用 Inter、系统中文字体和 Vola 正式项目的层级；节点标题、状态文字、导航和按钮在两个窗口下无截断。超长任务标题允许在圆形任务节点内换行。
- Spacing and layout rhythm：1440×1024 下星图、阶段线和 Context Dock 不重叠；900×600 下主导航收窄，页面 `scrollWidth === clientWidth`、`scrollHeight === clientHeight`。
- Colors and visual tokens：继续使用克制蓝色、Hub 绿色、设备缺失橙色和中性灰；未加入渐变或装饰性高饱和背景。
- Image quality and asset fidelity：Vola 图标使用项目现有位图；功能图标使用 Phosphor；没有用 emoji、CSS 图形或手绘 SVG 替代可见资产。
- Copy and content：保留来源、Hub、当前设备、凭证缺失、原文优先 / Hub fallback、人工确认等产品关键语义。

## Patches made since previous QA pass

- 任务输入现在同步更新星图中心任务节点。
- 非当前原型范围的导航只提示，不再伪装成已切换页面。
- 未来阶段不能在前置流程完成前直接点亮。
- 交接完成后可选择决策卡、交接卡或 Skill 更新，并执行人工确认。
- 设备凭证输入框不再预填看似真实的示例值。
- 收紧星图纵向分布，并修复 CSS 文件末尾多余括号。

## 交互检查

- 已完成：预览交接 → 确认交给 Codex → Agent 执行完成 → 选择决策卡 → 确认沉淀。
- 最终状态：Agent 显示“已沉淀 / 已人工确认”，决策卡保持选中，人工确认条关闭。
- `1440×1024` 和 `900×600` 均无页面级横向或纵向溢出。
- 本次只检查独立 Web 原型，不代表正式 Tauri 应用已经迁移或通过桌面验收。

## Implementation Checklist

- [x] 视觉稿与实现放入同一对比图检查。
- [x] 重点检查星图、设备状态、缺失凭证路径和 Context Dock。
- [x] 完成人工确认流程。
- [x] 检查 1440×1024 与 900×600。

final result: passed

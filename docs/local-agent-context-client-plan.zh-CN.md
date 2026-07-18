# Vola 本地 Agent Context Client 计划

更新日期：2026-07-13

## 背景

Vola 的新诉求来自一个很具体的使用场景：用户长期积累了大量本机资料，分散在笔记、项目、报告、电子书、邮件和各种应用里。用户不愿意把这些资料整体上传到第三方知识库，也不想每天把路径、片段和背景反复复制给不同 AI 工具。

Vola 已经是个人和小团队的 Agent 资料中心。这个计划不改变核心定位，而是在现有 Hub 之上增加一条本地优先的上下文客户端路线：把用户明确授权的本机资料整理成 Agent 能搜索、引用和逐步阅读的上下文。

## 与核心定位的关系

Vola 继续管理 profile、memory、projects、skills、MCP、prompt 和 playbook。本地 Agent Context Client 是 `projects`、`memory` 和 MCP 工具面的扩展，不是一个新的通用网盘，也不是另一个聊天客户端。

定位可以这样表达：

> Vola 是本地优先的 Agent 资料中心。它把 profile、memory、projects、skills、MCP、prompt 和 playbook 放进私有 Hub，也把用户明确选择的本机资料整理成 Agent 可读取、可引用、可审查的上下文。

## 2026-07-13 范围调整

- 当前路线只继续安全目录授权、Markdown 来源管理、SQLite FTS、来源引用和有限片段读取。
- 知识图谱、自动记忆、复杂语义搜索、embedding 和向量索引产品化暂停。
- Basic Memory 是用户可选采用的外部产品，不是 Vola 的必需依赖。
- Vola 后续只在真实需求出现时考虑可选连接：识别 Basic Memory 项目目录、把上下文交给其 MCP、导入或导出 Markdown。
- 同一目录只能有一个同步负责人，Vola Hub 和 Basic Memory Cloud 不能同时写入同一批 Markdown。

## 当前已有基础

- 桌面端已采用 Tauri + Go sidecar，本地模式可以在用户电脑上运行。
- 本地 Markdown 索引已有后台任务、分页读取、任务取消、最近任务恢复和安全扫描限制。
- 项目文档页已能扫描 Markdown、解析标题、标签、普通链接、`[[WikiLink]]`、概念和反向链接。
- 选中文档可以保存到 Vola 私有文档库，并保留 original path、Hub path、Git 状态和读取策略。
- Codex / Claude Code 已经是主要本机工具入口，Vola MCP 和 Skill 同步链路已有基础。

## 当前缺口

- 已具备托盘驻留、登录时隐藏启动和 Hub 差异定时检查；本机资料目录仍缺少变更监听、低资源索引调度和任务暂停/继续。
- 当前主要处理 Markdown 与 AI 工具目录，还没有统一处理 PDF、epub、docx、html、邮件归档等资料。
- 当前索引偏结构化解析；稳定的全文检索和可追踪片段引用继续推进，复杂自然语言检索不再作为当前缺口。
- MCP 已支持先搜索、再读取有限片段；文档目录、章节读取和独立来源状态工具仍需继续设计。
- 云同步和团队共享需要更细的资料分级，不能默认把本机原文上传或分享。

## 产品边界

### 做

- 只索引用户主动选择或已登记的目录。
- 默认保留原始文件不变，Vola 保存索引、metadata、Hub 副本或用户确认后的短上下文。
- 清楚记录来源路径、mtime、hash、解析版本、Hub path 和读取策略。
- 让 Agent 通过 MCP/API 搜索、读取摘要、读取片段、拿到来源引用。
- 在写入 Skill、MCP 说明、memory 或项目资料前保留人工审查。

### 不做

- 不静默扫描整台电脑。
- 不默认读取 `Desktop`、`Documents`、`Downloads`、`Music`、`Pictures`、`Movies`、`Library`、系统目录或应用目录。
- 不默认上传 PDF、电子书、邮件或大文件原文。
- 不把解析结果伪装成原文。
- 不自动改写用户原始文件，不自动提交用户项目 Git。

## 开发计划

### 阶段 0：文档与产品入口

目标：

- 保持“Agent 个人数据 Hub”核心表达。
- 把本地 Agent Context Client 写成后续路线，而不是已完成能力。
- 在 README、核心原则和本地知识索引文档中明确当前支持范围。

交付：

- 本计划文档。
- README 增加本地上下文索引说明与边界。
- 核心原则增加本机资料授权和索引边界。
- 本地 Markdown 知识索引文档指向本计划。

验收：

- 用户能看懂：Vola 现在已支持 Markdown 项目资料，后续会扩展更多文档类型。
- 文档不会暗示 Vola 已经能自动读取邮件、PDF、电子书或整台电脑。

### 阶段 1：安全目录授权与后台任务

目标：

- 让用户明确选择可索引目录。
- 让索引任务适合长期运行，不影响日常使用。

交付：

- 桌面端目录选择入口。
- 每个目录记录授权时间、标签、扫描策略、排除规则和最近任务状态。
- 后台任务支持暂停、继续、取消、资源上限、错误记录和最近成功时间。
- 任务结果持久化到本机 cache，重启后可查看最近结果。

验收：

- 默认扫描范围仍只包含已支持的 AI 工具目录。
- 用户选择普通项目目录后，Vola 能记录来源并建立 Markdown 索引。
- 扫描受保护目录时给出明确提示，不触发不必要的系统权限弹窗。

当前进展（2026-07-12）：

- tracked root 已增加 `disabled`、`exclude_patterns`、`last_error`。
- 本地扫描和后台 Markdown 索引任务已改为读取 tracked root 配置。
- 暂停目录不会进入后续扫描；排除规则支持目录名、文件名和简单路径 glob。
- 项目文档页已支持暂停 / 启用目录；排除规则后端和 API 已支持，编辑入口继续推进。
- tracked roots 授权配置已改为严格设备本地，不进入 Hub、Hub 恢复或 Git mirror；另一台电脑必须单独授权自己的目录。
- 用户保存新的目录、暂停状态或排除规则时会取消旧索引任务并清空持久 FTS，防止已撤销目录继续被本机 Agent 搜索；重新索引后才恢复读取。
- 已补测试覆盖配置保存、暂停目录过滤和排除规则扫描。
- 已通过 `go test ./internal/api`、`npm --prefix web run build` 和 `git diff --check`。

### 阶段 2：统一索引模型与全文检索

目标：

- 把 Markdown 结构索引升级为通用资料索引模型。
- 提供可靠关键词检索和可追踪来源，不进入复杂语义检索。

交付：

- 新增统一索引对象：source、document、section、chunk、concept、link、backlink、metadata。
- SQLite FTS 检索，支持标题、路径、正文片段、标签和项目过滤。
- 检索结果返回来源路径、Hub path、片段、mtime、hash、文件类型和敏感标记。
- 索引版本和 extractor 版本进入 metadata，方便后续重建。

验收：

- Markdown 文档可以通过关键词搜索找到。
- 检索结果能指向原始文件和 Vola Hub 副本。
- 大目录检索不需要一次性加载所有文档到前端。

当前进展（2026-07-09）：

- 已新增本地上下文搜索 API：`POST /api/local/library/context/search`。
- 后台索引任务完成后会把最近索引写入本机 SQLite FTS 库。
- 搜索 API 优先查询本机 SQLite FTS；FTS 不可用或无结果时，回到最近一次索引缓存。
- 搜索支持 query、limit、project 和 category。
- 搜索结果返回标题、路径、项目、分类、分数、摘要片段、概念和更新时间。
- Codex Console 的项目 Markdown 区已增加“搜索最近索引”入口，可打开或选择搜索结果。
- 当前 FTS 保存的是最近一次完成的 Markdown 索引；多任务历史、增量更新和更细的 chunk 表仍是后续任务。

### 阶段 3：Agent 阅读工具

目标：

- 让 MCP/API 更适合 Agent 阅读大量文档。
- 避免把大量全文一次性交给模型。

交付：

- `context.search`：按问题、关键词、项目、类型搜索资料。
- `context.outline`：读取文档目录、章节和摘要。
- `context.read_snippets`：按搜索结果读取有限片段。
- `context.read_section`：按文档 ID 和章节读取内容。
- `context.source_status`：返回原文是否存在、Hub 副本是否存在、读取策略和敏感提示。

验收：

- Codex / Claude Code 能通过 MCP 先找资料，再按需读取少量内容。
- 每次读取都有来源路径和片段范围。
- 工具返回内容受 token 和文件大小限制控制。

当前进展（2026-07-09）：

- 已新增片段读取 API：`POST /api/local/library/context/read-snippets`。
- 片段读取只允许读取最近索引中存在的 Markdown 文件。
- 返回原始路径、标题、片段内容、起止行号、截断状态、source mode、`read_checksum` 和 `checksum_scope`；超过读取上限时明确标记为前缀校验，不冒充完整文件 SHA-256。
- 读取前继续使用 Markdown、安全路径、敏感命名和 symlink 检查。
- Vola Desktop MCP 已增加 `search_local_context` 与 `read_local_context_snippets`，沿用 `read:tree` 权限，只在本地模式暴露；托管 Hub 不读取桌面 FTS。
- 搜索结果同时返回最多 24 个已索引标题，Agent 可以先判断文档结构，再决定是否读取片段。
- MCP 初始化说明和内置 Vola Skill 要求 Agent 先搜索，再读取搜索结果中的有限片段，不允许猜测本机路径。
- `context.outline`、`context.read_section` 和独立 `context.source_status` 仍是后续任务；当前搜索结果与片段结果已经返回原路径、行号、截断状态和 source mode。

### 阶段 4：文档类型扩展

目标：

- 在 Markdown 稳定后扩展更多本机资料类型。
- 每种格式都保留来源、解析质量和引用位置。

优先顺序：

1. `txt`、`mdx`、`rst`、`html`。
2. PDF。
3. docx。
4. epub。
5. 邮件归档。

交付：

- extractor 接口。
- 每类格式的文本抽取、标题/章节识别、文件大小限制和错误记录。
- PDF 页码、epub 章节、docx 标题等引用信息。
- 对扫描失败、加密文件、图片型 PDF 给出可读状态。

验收：

- 非 Markdown 文件不会影响现有 Markdown 索引稳定性。
- 解析失败不会中断整个任务。
- Agent 拿到的是带来源信息的片段，不是无法追溯的长文本。

### 阶段 5：自然语言检索（暂停）

状态：

- 2026-07-13 起不进入当前开发计划。
- 恢复本阶段需要新的产品决定和真实用户需求证据。

暂停内容：

- embedding provider 配置。
- 向量索引及模型切换。
- 关键词和语义混合排序。
- 自动生成知识关系或长期记忆。

保留边界：

- SQLite FTS、来源路径、Hub path、片段范围和 checksum 继续维护。
- 未安装 Basic Memory 或 embedding 服务时，核心流程必须完整可用。

### 阶段 6：常驻桌面体验

目标：

- 让 Vola 像本机资料层一样安静运行。
- 用户随时能看到索引状态和 Agent 可用状态。

交付：

- 系统托盘入口：打开 Hub、查看索引状态、暂停后台任务、刷新 Codex / Claude Code。
- 目录变更监听，优先处理小变更，定期做完整复查。
- 资源策略：低电量、CPU 占用、文件数量、单文件大小、任务并发数。
- 最近活动：哪些资料被索引、哪些资料被 Agent 读取、哪些资料进入 Hub 副本。

验收：

- 常驻进程不会明显影响日常使用。
- 大目录索引有进度、可停止、有错误说明。
- 用户能看懂当前哪些资料已经可被 Agent 读取。

当前进展（2026-07-12）：

- 产品入口明确为 Tauri 桌面应用，浏览器页面只作为共用前端调试和托管管理补充。
- Tauri 默认窗口设为 `1280×820`，最小窗口为 `900×600`。
- 已写入系统托盘、关闭主窗口后隐藏、托盘恢复窗口和明确退出应用的代码。
- 托盘菜单目前包含打开和退出；索引状态、暂停任务、刷新 Agent 配置尚未加入托盘菜单。
- Go sidecar 已支持托盘驻留期间定时比较本机与 Hub，保存共同基线，并可在仅本机变化且 Hub revision 未变化时执行用户主动开启的安全自动上传；Hub 恢复仍需预览和人工确认。
- 正式 `src-tauri/` 已接入登录系统时隐藏启动开关。
- 目录变更监听、本机索引定时任务、低电量/CPU/并发资源策略尚未实现，当前后台定时任务只负责 Hub 差异检查。
- 本次按用户要求未编译和运行桌面应用，以上桌面行为仍需用户侧验证。

## 推荐优先级

近期优先做阶段 1 到阶段 3：安全目录授权、统一索引模型、Agent 阅读工具。这样能把现有 Markdown 能力从页面功能升级为 Agent 可直接使用的上下文能力。

PDF、电子书和邮件排在后面。语义检索、知识图谱和自动记忆已经暂停，不再作为阶段 1 到阶段 3 完成后的默认下一步。

## 文档引用

- [Vola 核心原则](core-principles.zh-CN.md)
- [Vola 本地 Markdown 知识索引设计](local-knowledge-index-llm-wiki.zh-CN.md)
- [Vola Agent 个人数据 Hub 迭代计划](agent-data-hub-iteration-plan.zh-CN.md)
- [Vola Agent 资产库主线](agent-asset-lifecycle-mainline.zh-CN.md)

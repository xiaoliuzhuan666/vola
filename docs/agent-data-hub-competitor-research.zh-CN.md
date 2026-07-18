# Agent 数据 Hub 相似产品调研与优化建议

更新日期：2026-07-12

## 2026-07-11 产品判断更新

此前研究把“连接第一个 AI 工具”放在首次流程的起点。结合用户最初的多电脑问题，这个顺序已经调整：

> Vola 先把不适合进入项目 Git 的 Markdown、Skill 和 MCP 保存为来源明确的 portable asset，并通过 Hub 带到其他电脑；连接和使用 Codex / Claude Code 是资产可用后的动作。

新的直接对比不只是 memory 或 MCP 产品，还包括 Obsidian Sync、Syncthing 这类多端文件工具。它们能复制文件，但不理解来源链、Skill 安装、MCP 凭证和 Agent 使用边界；这正是 Vola 适合继续开发的差异。

完整评估和技术方案见 `docs/private-agent-assets-multidevice-plan-2026-07-11.zh-CN.md`。

## 2026-07-12 自研还是组合现有产品

### 先给判断

Vola 不应该因为市场已有相似产品就整体停止，也不应该继续把每一类能力都自己实现。

更准确的判断是：

- 只需要“Markdown 长期记忆 + 多端同步 + MCP 读取”的用户，可以直接使用 Basic Memory，Vola 没必要再造一套通用知识图谱和 Agent memory 产品。
- 只需要“多台电脑同步文件或配置”的技术用户，可以用 Syncthing、chezmoi、密码管理器和少量脚本完成，不一定需要 Vola。
- 只需要“搜索、安装、同步公开 Skill”的用户，可以使用 SkillHub Desktop。
- 只需要“管理模型 provider、代理、Coding Agent 配置”的用户，可以使用 cc-switch。
- 只需要“安全运行和治理 MCP server”的团队，可以使用 ToolHive，Vola 不应自己扩展成企业 MCP 平台。
- 如果需求是把项目 Git 之外的 Markdown、私有 Skill、MCP 定义统一资产化，保留原始来源、Hub 副本、设备状态、安装位置和设备凭证边界，再经过预览交给 Codex / Claude Code，目前核对的产品仍没有完整覆盖这条流程。

因此 Vola 继续开发的前提是守住“私有 Agent 资产台账与交付层”，停止扩张为通用记忆、公开市场、provider manager、Coding Agent 或企业 MCP 治理平台。

### 2026-07-13 已确认的采用方式

这里的“采用 Basic Memory”指用户可以独立选择该产品，不表示 Vola 要迁移到 Basic Memory，也不表示两个项目现在必须对接。

- Basic Memory 不作为 Vola 的必需依赖。
- Vola 继续管理 Markdown 的来源、Hub portable copy、同步范围和设备状态。
- 暂停开发知识图谱、自动记忆和复杂语义搜索；现有手工审查的 memory 文件和 Memory Sync 继续维护。
- 需要高级长期记忆的用户可以单独安装 Basic Memory。
- 后续只有出现真实用户需求时，才提供可选连接，例如识别 Basic Memory 项目目录、把上下文交给其 MCP、导入或导出 Markdown。
- 同一批 Markdown 只能由一个系统负责同步；Vola Hub 和 Basic Memory Cloud 不能同时写同一目录。

### 本次官方资料核对后的重要变化

Basic Memory 的能力已经比此前文档记录的更完整。其官方仓库在 2026-07-12 明确列出：

- 本地 Markdown 为数据源；
- 人和 AI 双向读写；
- 知识图谱与语义搜索；
- MCP 接入 Claude、Codex、Cursor、ChatGPT 等客户端；
- Cloud 提供跨设备同步、移动端、快照和备份；
- Teams 提供共享 workspace；
- 同一仓库还提供 Claude Code plugin 和共享 Skills。

这意味着“个人知识库 / memory / Markdown 多端同步”已经不是 Vola 值得重点自研的差异。Vola 真正剩下的产品空间必须落在 Basic Memory 没有按同一资产台账表达的部分：任意私有 Skill 的安装状态、通用 MCP 定义与设备凭证分离、原文与 Hub portable copy 的来源链、多种资产统一的同步范围，以及交给本机 Agent 前后的人工确认。

### 单产品与组合替代

| 用户真正要的结果 | 可直接采用的产品 | 是否还需要 Vola |
| --- | --- | --- |
| AI 能跨会话记住 Markdown 知识，并在多设备和团队间共享 | [Basic Memory](https://github.com/basicmachines-co/basic-memory) | 通常不需要；除非还要统一管理私有 Skill、通用 MCP 和设备恢复 |
| 多台电脑实时同步普通文件夹 | [Syncthing](https://syncthing.net/) | 不需要 Vola 做底层文件复制；仍缺资产类型、来源和 Agent 安装语义 |
| 多台电脑管理不同的配置文件、模板和秘密引用 | [chezmoi](https://www.chezmoi.io/) | 技术用户可以不用 Vola；普通用户仍需要可视化资产状态和安全预览 |
| 发现、安装并同步公开 Agent Skills | [SkillHub Desktop](https://github.com/skillhub-club/skillhub-desktop) | 不需要 Vola 建公开市场；Vola 只管理私有和团队 Skill |
| Coding Agent provider、代理、配置切换 | [cc-switch](https://github.com/farion1231/cc-switch) | 不需要 Vola 实现 provider manager 和成本统计 |
| MCP 容器隔离、Registry、Gateway、身份策略、审计和 Kubernetes | [ToolHive](https://github.com/stacklok/toolhive) | 不需要 Vola 自研企业基础设施；按需集成其 runtime 或连接状态 |
| 一处查看私有 Markdown、Skill、MCP 在 Hub 和各设备上的真实可用状态，并安全交给本机 Agent | 暂无单一产品完整覆盖 | 这是 Vola 应继续验证的范围 |

组合 `Basic Memory + SkillHub Desktop + chezmoi/Syncthing + ToolHive` 可以覆盖 Vola 的大部分单项能力，但用户需要分别维护四套数据模型、同步状态和权限。Vola 的价值不能只是把四个入口放在一个侧栏，而应提供跨资产一致的来源、范围、设备和交付语义。若做不到这一点，组合现有产品更合理。

### 模块级决策

| Vola 模块 | 决策 | 具体边界 |
| --- | --- | --- |
| 总览 / 任务轨道 | 继续自研 | 显示任务相关资料、来源、设备状态、缺失能力、交接和人工确认；不执行 Agent 任务 |
| 资料 / Markdown | 聚焦自研 | 保留来源链、portable copy、同步范围、设备状态和上下文包；Basic Memory 只作为用户可选的外部长期记忆产品 |
| Skills | 核心继续、生态集成 | 私有和团队 Skill 的来源、版本、安装位置继续由 Vola 管；公开发现和安装接 SkillHub，不建公开市场 |
| MCP | 只做个人设备边界 | 继续管理定义、路径占位符、Vault 引用和设备可用性；容器隔离、企业 Gateway、SSO、审计和 Kubernetes 交给 ToolHive 等产品 |
| 设备 / 恢复 | 继续自研 | 这是跨 Markdown、Skill、MCP 的共同状态层，也是现有单项产品之间最明显的空缺 |
| 团队资料库 | 保留小团队范围 | 提供私有资产分享、版本和成员安装状态；不扩展企业审批、复杂 RBAC 和合规平台 |
| Agent 连接 | 集成现有工具 | 检测 Codex、Claude Code 等目标和安全写入路径；不做模型 provider、代理和计费管理 |
| 搜索 / memory | 关键词继续、复杂能力暂停 | 继续使用 SQLite FTS、来源引用和有限片段读取；暂停知识图谱、自动记忆和复杂语义搜索，不把 Basic Memory 设为依赖 |
| 同步传输 | 复用基础设施 | Vola 自研资产 revision、来源 metadata、冲突预览和恢复规则；对象存储、加密和普通文件传输使用成熟能力 |
| Agent 执行 / 聊天 | 停止扩张 | 直接交给 Codex、Claude Code、OpenHands 等执行工具，不在 Vola 内再建一套对话和代码执行工作台 |

### 是否继续投入的验证条件

先用三类真实资产在两台电脑上验证，而不是继续增加模块：

1. 一份不进入 Git 的项目 Markdown，在原电脑读原文，在另一台电脑读 Hub 副本，并能看懂来源差异。
2. 一个私有 Skill 能在 Codex 与 Claude Code 的安全目录中安装、更新、冲突停止和恢复。
3. 一个 MCP 定义能跨设备同步，但路径和凭证必须分别配置，页面不能把“定义已同步”显示成“服务可用”。

若测试用户最终只使用第一项，用户可以独立采用 Basic Memory，Vola 仍保持私有资产台账定位，不转成 Basic Memory 的配套工具。只有当用户持续需要第二、第三项以及统一设备台账时，Vola 才有独立产品价值。

### 页面是否全部改成 Mission Orbit 风格

需要统一视觉语言，不需要把所有页面都改成星图。

| 页面 | 建议交互 |
| --- | --- |
| 总览 | 使用 Mission Orbit；任务、资料、设备、Agent 和沉淀之间的关系适合空间化表达 |
| 资料 | 默认列表与来源详情；增加“来源关系”视图，不强迫用户在星图里批量管理文件 |
| Skills | 库、版本、安装目标和冲突状态优先；只在详情中显示 Hub → 设备 → Agent 的安装路径 |
| MCP | 服务列表、设备配置和健康状态优先；单个 MCP 详情可以使用来源与设备关系图 |
| 设备 | 保持设备台账和待处理列表；图形化只用于恢复路径或冲突解释 |
| 团队 | 保持资料库、成员可用状态和活动记录；不使用装饰性星图 |
| 设置 | 继续使用标准表单、开关和说明，不采用 Mission Orbit 布局 |

统一部分应是字体、颜色、状态词、来源链、Context Dock、交接预览和人工确认；页面结构按任务选择图、列表、台账或表单。

### 2026-07-12 已核对来源

- [Basic Memory 官方仓库](https://github.com/basicmachines-co/basic-memory)
- [cc-switch 官方仓库](https://github.com/farion1231/cc-switch)
- [SkillHub Desktop 官方仓库](https://github.com/skillhub-club/skillhub-desktop)
- [Syncthing 官网](https://syncthing.net/)
- [chezmoi 官方文档](https://www.chezmoi.io/)
- [ToolHive 官方仓库](https://github.com/stacklok/toolhive)

## 调研范围

这份文档关注和 Vola 功能相近的公开项目与产品。信息来自项目官网、官方文档、GitHub 仓库，以及仓库内已有研究文档 `docs/codex-console-open-source-research.zh-CN.md`。

本次只把能打开到官方站点、官方文档或 GitHub 仓库的对象写入重点样本。搜索结果里出现但无法确认主页、仓库或维护状态的名称，暂不作为确定对标对象。

## Vola 的位置

Vola 更适合被理解为个人 Agent 数据 Hub：

- 多个 AI 工具共用同一份 profile、memory、projects、skills 和 vault 权限；
- 用户能导入、整理、备份、迁移自己的 Agent 数据资产；
- MCP、API 和本地同步是接入方式，不是产品全部；
- Vola 不应正面竞争 OpenHands、Cline、Roo Code 这类执行型 coding agent，也不应只停留在 MCP gateway。

更清楚的表达是：

> 把不适合进入项目 Git 的私有 Agent 资产安全带到多台电脑，再交给 Codex、Claude Code 等本机工具。

最新核心原则见 `docs/core-principles.zh-CN.md`：

> Vola 是给个人和小团队用的 Agent 资料中心：把 profile、memory、projects、skills、MCP、prompt 和 playbook 放在一个私有 Hub 里，再安全同步到 Codex、Claude Code 等本机工具。

## 相似产品分组

| 类别 | 代表产品 | 他们解决的问题 | 对 Vola 的启发 |
| --- | --- | --- | --- |
| 长期记忆 / 共享上下文 | [Mem0](https://github.com/mem0ai/mem0)、[Zep](https://github.com/getzep/zep)、[Graphiti](https://github.com/getzep/graphiti)、[Basic Memory](https://github.com/basicmachines-co/basic-memory) | 给 agent 提供长期记忆、知识图谱、Markdown 或 API 形式的可复用上下文 | Vola 的 memory 需要强调“用户拥有、可备份、可迁移”，但 Vola 还要管理 skills、projects、conversations、vault 和连接权限 |
| MCP 网关 / 工具治理 | [IBM Context Forge](https://github.com/IBM/mcp-context-forge)、[ToolHive](https://github.com/stacklok/toolhive)、[MCP Gateway Registry](https://github.com/agentic-community/mcp-gateway-registry)、[Gate22](https://github.com/aipotheosis-labs/gate22) | 管理 MCP server、registry、权限、安全、审计和运行环境 | MCP 管理会基础设施化，Vola 不能只讲“MCP Hub”，需要把个人数据资产和授权记录放到更前面 |
| 浏览器 / 桌面控制 | [Agentify Desktop](https://github.com/agentify-sh/desktop)、[QuickDesk](https://github.com/barry-ran/QuickDesk)、[Windows-MCP](https://github.com/CursorTouch/Windows-MCP) | 让 agent 控制已登录网页会话或桌面应用 | 这类产品负责“让 agent 做动作”。Vola 更应该负责动作之后留下的资料、记录、记忆和可复用 skill |
| Agent 工作台 | [OpenHands](https://github.com/OpenHands/OpenHands)、[Cline](https://github.com/cline/cline)、[Roo Code](https://github.com/RooCodeInc/Roo-Code)、[Archon](https://github.com/coleam00/Archon)、[Hermes Studio](https://github.com/JPeetz/Hermes-Studio) | 任务执行、代码修改、终端、审批、多 agent 协作、运行记录 | Vola 应服务这些 agent，而不是把自己做成另一个执行平台 |
| 多 Agent 配置 / Skill 分发 | [gaal](https://getgaal.com/)、[skill-depot](https://github.com/Ruhal-Doshi/skill-depot)、[Arcweld](https://arcweld.ai/) | 用统一配置或 workspace 管理多个 AI 工具的 rules、skills、MCP、文件和共享上下文 | 这组最接近 Vola。Vola 需要把导入、转换、权限、备份、审计和迁移讲清楚，和“写配置文件”拉开距离 |

## 2026-06-17 补充：cc-switch、SkillHub 与 Vola 的差异

本次补充聚焦用户近期提到的 cc-switch、SkillHub、SkillHub MCP 等项目。

| 项目 | 主要定位 | 值得关注的能力 | 和 Vola 的区别 |
| --- | --- | --- | --- |
| [cc-switch](https://github.com/farion1231/cc-switch) | 多 AI 编程工具的桌面管理器，覆盖 Claude Code、Claude Desktop、Codex、Gemini CLI、OpenCode、OpenClaw、Hermes 等 | provider presets、本地代理、热切换、MCP / Skills 管理、system tray、使用量和成本统计、配置备份与跨设备同步 | cc-switch 重点管理工具配置、模型 provider、代理和切换体验。Vola 重点管理 Agent 资料资产：profile、memory、projects、skills、MCP、prompt、playbook，以及它们如何安全进入本机工具 |
| [SkillHub.club](https://www.skillhub.club/) / [SkillHub Desktop](https://github.com/skillhub-club/skillhub-desktop) | 面向 Agent Skill 的公开发现、安装和桌面管理 | Skill 搜索、目录浏览、一键安装、多工具同步、集合、AI 辅助创建和改写、命令面板 | SkillHub 更像公开 Skill 目录和桌面安装器。Vola 不以公开市场为主，而是保存个人和小团队的私有资料、团队经验、权限和备份 |
| [iflytek SkillHub](https://github.com/iflytek/skillhub) | 面向组织内部的自托管企业 Skill registry | 发布与版本、namespace、角色、review、全局推广、audit log、CLI、对象存储 | iflytek SkillHub 是企业级私有 registry。Vola 的 Team Library 当前只服务小团队资料共享，不承诺企业治理平台能力 |
| [skillhub-club/mcp-server](https://github.com/skillhub-club/mcp-server) | 通过 MCP 搜索、发现、安装 SkillHub 里的 Agent Skills | 让 Agent 通过 MCP 获取 Skill 发现和安装能力 | 它把外部 Skill 目录暴露给 Agent。Vola 的 MCP 重点是读写用户自己的 Hub 资料和团队资产 |
| [artuntan/skillhub-mcp](https://github.com/artuntan/skillhub-mcp) | AI 资源推荐 MCP server | 推荐 skills、tools、agents、rules、MCP servers 等资源 | 它更像外部资源推荐器。Vola 可以借鉴“按问题推荐资源”，但安装和同步仍要经过用户确认和安全路径 |

这些项目说明市场已经把几个方向分开了：

- provider / 模型 / 代理管理会继续由 cc-switch 这类工具做深；
- 公开 Skill 发现会由 SkillHub.club 这类目录型产品推进；
- 企业 Skill registry 会有 namespace、review、audit 和合规要求；
- MCP server 可以成为资源发现入口；
- Vola 更适合守住个人和小团队的私有 Agent 资料中心定位。

## 可以吸收到 Vola 的做法

| 来源 | 可吸收做法 | Vola 中的产品形态 |
| --- | --- | --- |
| cc-switch | 首次启动自动检测本机工具，展示每个工具的配置状态 | 连接页显示 Codex、Claude Code、Cursor、Gemini CLI 的可用状态、配置路径和最近一次同步结果 |
| cc-switch | 配置修改前有备份和状态提示 | 继续坚持 `SafeUpdateMcpConfig`、配置锁、同步预览、冲突提示和 Vola 管理标记 |
| cc-switch | system tray 和快速切换降低日常操作成本 | 桌面版可以把“打开 Hub”“刷新 Codex”“刷新 Claude Code”“查看同步状态”放进常驻入口 |
| SkillHub.club / Desktop | Skill 搜索、标签、集合和命令面板 | Vola 可为个人和团队 Skill 增加标签、集合、推荐目录和搜索排序 |
| SkillHub.club / Desktop | 一条命令或一个按钮安装 Skill | Team Library 中保留“安装到个人空间”“同步到 Codex / Claude Code”的直接入口 |
| SkillHub.club | Skill Stack / 套装概念 | Vola 可提供小团队入门资料包，例如“研发团队评审包”“客服知识包”“发布流程包”，内容放在私有 Hub 内 |
| iflytek SkillHub | 发布状态、版本、tag、namespace | Team Library 可继续强化 `draft`、`published`、`archived`、版本说明、负责人和更新提醒 |
| iflytek SkillHub | CLI-first 和安装说明清楚 | `neu` 可以提供更短的引导命令，例如检测、连接、测试、同步四个状态放在同一条状态输出里 |
| SkillHub MCP | 通过 MCP 做资源推荐 | Vola 可以增加“推荐可导入资源”视图，但只生成预览和说明，不自动安装第三方 MCP server |

## 降低使用成本的产品建议

这些建议不要求改变 Vola 的安全边界，适合排进后续迭代：

1. **首页只推荐一个主路径**

   新用户默认看到“添加一份私有 Agent 资料”，完成 portable copy 后再推荐 Codex，旁边给出 Claude Code。Cursor 和 Gemini CLI 作为导出型平台展示，不放在同等优先级。

2. **资产可用后直接给测试指令**

   成功连接后显示一条可复制的句子：`请读取这份 Vola 上下文包，并告诉我每项资料来自原文还是 Hub 副本。`

3. **把状态拆成用户能理解的几项**

   页面和 CLI 分别显示：`neu` 是否安装、Hub 是否运行、账号是否登录、Codex / Claude Code 是否已连接、团队 Skill / MCP 是否有待同步。

4. **团队资产路径可视化**

   Team Library 显示“团队 Skill / MCP -> 个人空间或本机配置 -> Codex / Claude Code”这条路径。成员不需要知道背后是否重新执行了 `neu connect codex` 或 `neu connect claude`。

5. **导出型平台明确提示**

   Cursor 和 Gemini CLI 卡片直接显示“可导出，不自动改配置”，并提供导出包、说明文件和目标路径建议。

6. **空状态给模板**

   空团队资料库默认给 `/team/mcp`、`/team/prompts`、`/team/playbooks`、`/skills/<name>` 的模板。用户不用自己设计目录。

7. **同步前后都有可读结果**

   同步前显示新增、更新、冲突；同步后显示写入了哪里、哪些内容没有处理、下一步在 Codex / Claude Code 里如何验证。

8. **保留高级入口，但视觉降级**

   GitHub Backup、外部备份、Skill 转换、Codex Console、MCP Gateway 等能力仍保留，但首次使用优先完成一份私有资料的资产化和设备可用性确认。

9. **用角色化资料包帮助起步**

   小团队可从“研发团队评审包”“发布流程包”“客户支持知识包”开始，再按自己的团队经验改。资料包仍保存到私有 Hub，不变成公开市场。

10. **所有自动动作都能解释**

   凡是写本机目录或配置的动作，都要说明目标平台、目标路径、是否由 Vola 管理、遇到冲突时为什么停下。

## 需要借鉴的地方

1. **默认从一个入口开始**

   Basic Memory、gaal 这类产品的可理解性来自“一个目录”或“一个配置”。Vola 现在能力更完整，但首页会让用户同时看到 AI 连接、资料导入、备份、Demo、沙盒和设备状态等多条路线。首次使用只推荐一个动作：添加一份不适合进入 Git 的资料，并选择 `仅本机`、`我的设备` 或 `团队共享`。

2. **把资产可用后的第一句话写出来**

   Memory 和 MCP 项目经常用一个可复制的命令或 prompt 建立信心。Vola 应在资料形成 portable copy 并连接 Agent 后给出可直接发送的一句话，例如“请读取这份 Vola 上下文包，并告诉我每项资料来自原文还是 Hub 副本”。用户不用先理解所有数据模型，也能确认来源链是否真实可用。

3. **把高级能力延后**

   示例数据、网页沙盒、备份、团队共享、Codex Console 都有价值，但不应该在第一份资产可用之前争抢注意力。首屏只回答三件事：添加什么、在哪些设备使用、当前读取的是原文还是 Hub 副本。

4. **强调数据所有权，而不是工具数量**

   同类项目大多在讲 memory、MCP 或 agent 执行。Vola 的差异是“用户的 Agent 数据资产在一处，并且能备份、迁移和授权”。连接数量可以做状态，不应成为首屏标题。

5. **把 Vola 当数据层，不当执行平台**

   OpenHands、Cline、Roo Code、Hermes Studio 已经覆盖“让 agent 执行任务”。Vola 首页不宜像控制台总览那样把所有模块摊开，更应该让用户感受到：先把私有 Agent 资产放到可追溯、可恢复的位置，再安全交给已经在使用的本机 Agent。

## 应避免的方向

- 不把 Vola 改成另一个 coding agent 工作台；
- 不把 MCP gateway 当唯一卖点；
- 不在首次进入时同时展示所有功能入口；
- 不让 Demo 数据和沙盒压过真实连接路径；
- 不用“添加资料”“连接 Agent”“设置备份”三个主操作并列竞争；首次只突出添加一份资产。

## 对当前项目的优化建议

### 首页

- 首屏标题围绕“不进入 Git 的 Agent 资料如何在多台电脑安全使用”；
- 主操作只保留一个：添加资料或选择项目来源；
- 连接 Agent、备份和团队共享在 portable copy 建立后出现；
- 状态区优先显示当前设备、Hub 副本和其他设备是否可用；
- 已有资产的用户进入 Mission Orbit，通过任务选择资料并交给 Agent。

### 接入页

- 默认推荐 Codex，Claude Code 为第二入口；
- Cursor 和 Gemini CLI 明确标成预览 / 导出路径，不暗示全部自动写入；
- 复制 URL / 配置和测试 prompt 仍保留三步，但每步文案更短；
- Demo 数据和网页沙盒移到页面下方的可展开区域；
- 连接状态以轻量提示呈现，不再占用大块视觉空间。

### 对外表达

建议持续使用这类句子：

- “把不适合进入 Git 的私有 Agent 资料安全带到多台电脑。”
- “原文、Hub 副本、设备安装位置和凭证边界都看得见。”
- “Vola 不替你执行任务，它把可信上下文交给 Codex、Claude Code 等本机 Agent。”

不建议继续把首屏写成：

- “先把 AI、资料和备份三件事理顺。”
- “完成下面三步，再进入高级配置。”
- “连接、导入、备份同等重要。”

## 后续前端调整建议

优先处理首次资产流程和 Mission Orbit 验证：

- 首页的单一“添加资产”入口；
- 资料来源、同步范围和设备可用性；
- 上下文包预览、目标 Agent 和人工确认；
- Mission Orbit 作为总览工作台，而不是替换所有管理页面。

不在本次改动中处理：

- 后端权限模型；
- MCP 协议实现；
- 本地平台写入规则；
- 备份与恢复逻辑；
- Codex Console 数据模型。

## 参考项目索引

### 长期记忆 / 共享上下文

- [Mem0](https://github.com/mem0ai/mem0)
- [Zep](https://github.com/getzep/zep)
- [Graphiti](https://github.com/getzep/graphiti)
- [Basic Memory](https://github.com/basicmachines-co/basic-memory)
- [Origin](https://useorigin.app/)
- [Dory](https://dory.deeflect.com/)
- [AI Workspace](https://github.com/lee-to/ai-workspace)
- [Awareness-Local](https://github.com/edwin-hao-ai/Awareness-Local)
- [cortex-hub](https://github.com/lktiep/cortex-hub)

### MCP 网关 / 工具治理

- [IBM Context Forge](https://github.com/IBM/mcp-context-forge)
- [ToolHive](https://github.com/stacklok/toolhive)
- [MCP Gateway Registry](https://github.com/agentic-community/mcp-gateway-registry)
- [Gate22](https://github.com/aipotheosis-labs/gate22)

### 浏览器 / 桌面控制

- [Agentify Desktop](https://github.com/agentify-sh/desktop)
- [QuickDesk](https://github.com/barry-ran/QuickDesk)
- [Windows-MCP](https://github.com/CursorTouch/Windows-MCP)

### Agent 工作台

- [OpenHands](https://github.com/OpenHands/OpenHands)
- [Cline](https://github.com/cline/cline)
- [Roo Code](https://github.com/RooCodeInc/Roo-Code)
- [Archon](https://github.com/coleam00/Archon)
- [Hermes Studio](https://github.com/JPeetz/Hermes-Studio)
- [Accomplish](https://github.com/accomplish-ai/accomplish)
- [Mission Control](https://github.com/builderz-labs/mission-control)

### 多 Agent 配置 / Skill 分发

- [gaal](https://getgaal.com/)
- [skill-depot](https://github.com/Ruhal-Doshi/skill-depot)
- [Arcweld](https://arcweld.ai/)
- [cc-switch](https://github.com/farion1231/cc-switch)
- [SkillHub.club](https://www.skillhub.club/)
- [SkillHub Desktop](https://github.com/skillhub-club/skillhub-desktop)
- [iflytek SkillHub](https://github.com/iflytek/skillhub)
- [SkillHub MCP Server](https://github.com/skillhub-club/mcp-server)
- [skillhub-mcp](https://github.com/artuntan/skillhub-mcp)

### 相关公开资料

- [OpenAI Codex use cases](https://developers.openai.com/codex/use-cases)
- [OpenAI Codex Chronicle](https://developers.openai.com/codex/memories/chronicle)

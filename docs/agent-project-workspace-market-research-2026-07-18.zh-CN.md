# Vola 项目工作台与 Agent 资产市场研究

更新日期：2026-07-18

## 1. 执行摘要

用户提出的新结构是可行的：左侧以项目为中心，项目下包含最近对话、文档、项目 Skill、决策与经验；通用 Skill 作为独立资产库；设备、Hub、同步和来源关系转为详情信息或设置能力。最近对话只用于定位某次项目迭代产生或引用的资料，不表示 Vola 会执行或续接任务。

这个结构符合 2026 年主流 AI 编程工具的发展方向。OpenAI ChatGPT/Codex、Cursor、VS Code、Cline、Roo Code、Windsurf/Devin 都已经在用“项目或 workspace + 对话或任务 + 项目规则/Skill + 用户级资产”的组合。用户不需要先理解 Vola 的 Hub 副本、设备回执和安装路径，才能开始一次日常工作。

Vola 仍有继续迭代的价值，但必须满足条件：

- 不把自己做成另一个 IDE、Coding Agent 或通用聊天工具；
- 不把“项目列表、最近对话、项目 Skill”当成独特卖点，这些能力正在成为平台标准；
- 把项目和资料作为日常入口，把真正的产品差异放在跨 Agent、跨设备、私有资产、来源、恢复和经验再利用上；
- 最近对话只导入必要的索引信息，展开后显示相关 Markdown、Skill、决策和产出；Vola 不继续对话、不创建任务，也不提供代码执行、终端、diff 和模型调度；
- 以“收纳本次经验”为核心动作，把对话产生或引用的资料整理为项目文档、项目 Skill 或通用 Skill，并由用户确认分类和同步范围。

产品决策建议为 **有条件继续（Conditional Go）**。先用 90 天验证“经验是否会被再次使用、是否真实跨 Agent、是否真实跨设备恢复”。若用户只是偶尔把文件备份一次，之后不再使用，Vola 不值得继续产品化。

## 2. 研究方法和判断标记

本报告优先使用产品官方文档、官方仓库和官方产品页。正文使用三类标记：

- **已观察**：官方资料或当前 Vola 界面直接确认的事实；
- **推断**：基于多个已观察事实形成的产品判断；
- **建议**：针对 Vola 的取舍，不代表竞品官方表述。

本次还参考了 Vola 已有研究和审查：

- `docs/agent-data-hub-competitor-research.zh-CN.md`
- `docs/codex-project-docs-open-source-landscape.zh-CN.md`
- `docs/private-agent-assets-multidevice-plan-2026-07-11.zh-CN.md`
- `docs/vola-ui-style-guardrails.zh-CN.md`
- `docs/vola-core-workspace-ui-direction.zh-CN.md`
- 本地 Vola 实际页面审查报告 `vola-audit/audit.md`

## 3. 市场变化

### 3.1 项目、任务和共享上下文已经成为标准结构

**已观察：OpenAI Projects。** OpenAI 官方文档把 Project 定义为组织相关 chats 并提供共享上下文的容器。ChatGPT project 在多个 chat 之间携带项目文件与上下文；local project 连接本机文件夹或代码库；官方建议不同结果使用独立 chat，同时保留项目级组织和上下文。

**已观察：Cursor Agents Window。** Cursor 把 Agent Window 定义为面向 Agent 的统一工作区，可跨仓库和环境管理 Agent，包含多 workspace、并行 Agent、diff/PR、cloud/local handoff 和 worktree。

**已观察：VS Code Agents。** VS Code Agent memory 已经区分 user、repository、session 三个范围；Agent Skills 区分 workspace Skill 和 user Skill，并提供统一发现和创建界面。

**推断。** “左侧项目 + 项目内最近对话”不是 Vola 的新市场空白，而是新的基础交互方式。Vola 可以采用这个结构帮助用户找到某次迭代的产物资料，但不能把它扩展为任务执行或任务续接能力。

### 3.2 项目 Skill 与通用 Skill 已经标准化

**已观察：Cursor。** Cursor 自动发现项目级 `.agents/skills/`、`.cursor/skills/`，用户级 `~/.agents/skills/`、`~/.cursor/skills/`，并兼容 `.claude/skills/`、`.codex/skills/`。它支持嵌套分类目录、monorepo 子目录作用域、GitHub 安装和迁移命令。

**已观察：Roo Code。** Roo Code 官方文档同时支持项目 Skill 和全局 Skill。项目 Skill 可放入 `.roo/skills/` 或跨 Agent 的 `.agents/skills/`；用户级 Skill 可放入 `~/.roo/skills/` 或 `~/.agents/skills/`；项目 Skill 可覆盖全局 Skill。

**已观察：Cline。** Cline Rules 支持项目上下文和全局规则，并兼容多个工具的规则来源。其产品导航已经把 Rules、Skills、Plugins、MCP、Hooks、Scheduling 作为独立自定义能力。

**已观察：skills.sh。** skills.sh 已经成为开放 Agent Skills 目录，公开 Skill 可通过统一命令安装。公开发现和安装正在被目录服务商品化。

**推断。** Vola 不应把“显示 Skill 列表、从 GitHub 安装、识别项目级/用户级目录”作为核心差异。Vola 的机会是管理同一个私有 Skill 在来源文件、portable copy、本机 Agent 安装位置、设备状态和历史版本之间的关系。

### 3.3 记忆和知识库竞争已经很拥挤

**已观察：Windsurf/Devin Desktop。** 官方文档区分 Rules、AGENTS.md、Workflows、Skills 和 Memories，并提供 global、workspace 等作用域。持久知识建议写入 Rules 或 AGENTS.md，而不是只依赖自动 Memory。

**已观察：Basic Memory。** Basic Memory 使用用户拥有的 Markdown，支持项目目录、MCP、Codex、Claude、Cursor、VS Code、Obsidian、Cloud、Teams、历史、快照和恢复；其 Agent Skills 已覆盖 capture、continue、curate、reflect、ingest 等记忆工作流。

**已观察：Pieces。** PiecesOS 在本机持续捕获代码、屏幕和音频等工作流上下文，提供 Timeline、Conversational Search 和 Summaries，并把数据保存在本地设备。

**推断。** Vola 不适合与 Basic Memory、Pieces 正面竞争通用长期记忆、知识图谱、语义搜索和自动捕获。Vola 应处理“这次项目迭代和最近对话产生或引用了什么可复用资料，以及这些资料如何在多个 Agent 和设备间使用”。

### 3.4 配置与多工具管理已经有专门产品

**已观察：cc-switch。** cc-switch 覆盖 Claude Code、Codex、Gemini CLI 等工具的 provider、代理、MCP、Prompts、Skills、用量、成本、会话和 workspace 管理。

**已观察：Continue。** Continue 已经提供 user-level 和 workspace-level 配置，组合 models、MCP servers、rules、prompts 和 Agent Chat。

**推断。** Vola 不应扩展 provider 切换、代理、计费、模型配置等能力。此方向已有明确专门产品，且与 Vola 的私有资产和恢复能力没有直接关系。

## 4. 产品对比矩阵

| 产品 | 项目/Workspace | 任务对话 | 项目文档/来源 | 项目 Skill | 通用 Skill | 跨工具 | 跨设备/恢复 | 主要位置 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| OpenAI ChatGPT/Codex | 强 | 强 | 强，Project Sources 与本机目录 | 强，Skill/Plugin | 强 | 中，主要围绕 OpenAI/Codex | 中 | 项目与执行工作台 |
| Cursor | 强 | 强 | 强，仓库上下文 | 强 | 强 | 中，兼容多种 Skill 路径 | 云/本地交接较强 | Coding Agent 工作台 |
| VS Code Agents | 强 | 强 | 强，repository context | 强 | 强 | 中 | 以本机和账号能力为主 | IDE 原生 Agent |
| Windsurf/Devin Desktop | 强 | 强 | Rules/AGENTS/Memory | 强 | 强 | 中 | 中 | Agent 执行与知识范围 |
| Cline / Roo Code | 强 | 强 | Rules/Memory Bank | 强 | 强 | Roo 兼容跨 Agent 路径 | 弱到中 | IDE 内 Agent |
| Basic Memory | 项目目录 | 对话不是主入口 | 很强，Markdown/MCP | 以记忆 Skill 为主 | 强 | 很强 | 很强，Cloud/Team/快照 | 通用记忆与知识库 |
| Pieces | 工作流/Timeline | Agent Chat | 自动上下文捕获 | 弱 | 弱 | MCP 与多产品 | 本地为主 | 自动长期记忆 |
| cc-switch | Workspace/Session | 有会话管理 | 弱 | 强 | 强 | 很强 | 配置备份/同步 | 多工具配置管理 |
| skills.sh / SkillHub | 弱 | 无 | 无 | 可安装 | 很强 | 很强 | 安装分发 | 公开 Skill 目录 |
| Vola 当前 | 有项目和资料，但入口分散 | Codex 发现/资料轨道复杂 | 有来源、Hub 副本、设备状态 | 有，但路径模型冲突 | 有 | 有潜力 | 是现有优势 | 私有 Agent 资产中心 |
| Vola 建议方向 | 强，作为日常入口 | 最近对话只作为产物索引，不续接任务 | 强，按项目组织且来源可查 | 强 | 强，独立资产库 | 核心能力 | 核心能力 | 跨 Agent 项目资产工作台 |

## 5. Vola 当前值得保留的能力

### 5.1 跨 Agent 私有资产

Vola 可以同时处理 Codex、Claude、Cursor、VS Code 等目标，不要求用户把私有 Skill 和经验放入某个工具专属云端，也不要求全部进入项目 Git。

这项价值成立的前提是：页面必须明确显示每个 Agent 的真实安装状态，不能只显示 Hub 中存在一份副本。

### 5.2 来源、portable copy 和安装副本

Vola 已经在表达原始来源、Hub portable copy、本机安装副本、设备和 Agent 目标。大多数 Skill UI 只显示“已安装”，Basic Memory 更关注 Markdown 与记忆，不会完整表达私有 Skill 的多位置生命周期。

这项能力适合保留，但不应成为用户首次进入产品时必须学习的概念。日常工作只显示简短状态，详细来源关系放入资产详情和恢复页面。

### 5.3 跨设备恢复

同一份项目外 Markdown、私有 Skill 和 MCP 定义能在另一台电脑恢复，同时区分设备路径和凭证，是 Vola 相对普通文件同步工具更有意义的能力。

恢复必须能回答四个问题：

1. 原始来源在哪里；
2. Hub 中保存了哪个版本；
3. 当前设备安装到了哪里；
4. 哪些凭证或本机路径仍需单独配置。

### 5.4 从最近对话中找到可复用资产

这是本次方案最值得验证的产品动作。Vola 导入最近对话的有限索引信息，展开后显示这次对话产生或引用的项目文档、项目 Skill、通用 Skill、决策和报告，由用户确认分类和同步范围。

它把多个现有能力组织成一个用户能理解的结果：

> 这次对话产生了哪些资料？它们在项目哪里？哪些内容值得保存并在其他 Agent 和设备中使用？

## 6. 已经被平台原生能力覆盖的部分

以下内容应采用或兼容，不应投入大量资源形成自有体系：

- 单一工具内的项目列表、任务对话和任务搜索；
- AGENTS.md、项目 Rules 和项目 Instructions；
- 项目级 Skill 与用户级 Skill 的基础发现；
- `.agents/skills`、`.codex/skills`、`.cursor/skills` 等路径识别；
- 公开 Skill 搜索与安装；
- 单工具本地 Memory；
- MCP 列表、provider 切换、代理和用量统计；
- 代码执行、终端、diff、PR、worktree 和云 Agent 调度。

## 7. 新定位

建议使用以下产品定义：

> Vola 是个人和小团队的私有 Agent 资产中心：以项目资料为主入口，用最近对话帮助用户找到迭代过程中产生或引用的 Markdown、Skill、决策和报告，并在多台设备和多个 Agent 工具之间保持来源明确、可恢复。

这个定义中的“最近任务”和“任务对话”有明确边界：

- Vola 可以在用户授权后导入、索引、搜索 Codex、Claude、Cursor 的最近对话元数据；
- 展开对话后，可以显示它产生或引用的文档、Skill、决策、报告和其他产物；
- 可以保存产物的项目归属、来源、关联关系和 portable copy；
- 可以查询、预览、复制路径或复制 prompt，让用户在 Agent 中使用这些资料；
- 是否上传完整对话由用户决定，可选仅本机索引、Hub 索引与产物关系、Hub 完整对话；
- 不向原对话发送消息，不打开或继续原任务，不创建新任务；
- 不在 Vola 内实现聊天输入、模型调用、终端、diff、PR 或完整 Coding Agent。

## 8. 建议信息架构

### 左侧主导航

```text
首页 / 最近

项目
  数字餐饮
    任务对话（最近 Agent 对话及产物索引）
    文档
    项目 Skill
    决策与经验
  Vola
  其他项目

通用 Skill
待整理

同步与设备
设置
```

### 中间列表

根据左侧入口显示当前项目的最近对话、文档、Skill 或决策。对话行显示标题、来源 Agent、时间和产物数量；展开后显示相关 Markdown、Skill、决策和报告。

### 主内容区

显示对话的产物摘要、文档内容、Skill 详情或经验确认。这里不提供聊天输入和任务执行。Hub、设备、来源链、安装位置放入详情的次级区域，不单独占据日常主界面。

### 通用 Skill

通用 Skill 与项目分离，支持分类、搜索、兼容 Agent、安装目标和最近使用。项目 Skill 可以经过用户确认提升为通用 Skill；通用 Skill 也可以被某个项目引用，但不复制成多个没有关系的版本。

## 9. 两套设计方向

### Figma：Library First

- 浅色、蓝灰、弱阴影，保持 Vola 当前视觉；
- 左侧项目与资源，中间最近对话和资料，右侧内容；
- 强调文档、项目 Skill、通用 Skill 的清晰归属；
- 适合日常整理和低学习成本；
- 可交互原型已经验证项目入口、通用 Skill 页面和“收纳本次经验”抽屉。

### Google Stitch：Agent First

- 深海军蓝项目栏，浅蓝灰内容区，信息密度更接近开发工具；
- 强调任务上下文、相关资产和 Agent 兼容状态；
- 已生成主工作区、项目资料、通用 Skill 库、经验收纳抽屉；
- 更适合高频使用多个 Coding Agent、需要整理其产物资料的用户。

建议下一轮用户测试不问“哪套更好看”，而是分别完成三个任务：找到某次最近对话、查看它产生的 Markdown、把其中一个项目 Skill 保存为通用 Skill。记录完成时间、误点和用户是否理解项目/通用范围。

## 10. 推荐 MVP

### 必须完成

1. 左侧项目树与最近对话；
2. 项目内的对话产物索引、文档、项目 Skill、决策与经验；
3. 独立通用 Skill 库；
4. 只导入用户授权范围内的最近对话索引，不默认扫描或上传全部 Agent 历史；
5. “收纳本次经验”确认流程；
6. 显示当前 Agent 的真实可用状态；
7. 跨设备同步、版本和恢复继续由后台处理；
8. 对话不能继续或创建，只能查看其产物关系；Vola 不执行代码任务。

### 暂不开发

- 通用知识图谱；
- 自动采集全部屏幕和浏览历史；
- 自有 Coding Agent、终端、diff 和 PR；
- provider、代理、费用管理；
- 公开 Skill 市场；
- 企业 MCP Gateway、复杂 RBAC 和合规平台；
- 默认全量扫描所有 Agent 历史；
- 在未经用户确认时自动把内容升级为通用 Skill。

## 11. 90 天验证计划

### 用户范围

- 10–20 名每周多次使用 Coding Agent 的用户；
- 至少 5 人同时使用两种 Agent 工具；
- 至少 5 人在两台设备上工作。

### 核心事件

- 打开一条项目最近对话；
- 从对话展开其产物文档或 Skill；
- 保存项目文档、项目 Skill 或通用 Skill；
- 在另一个任务中再次调用资产；
- 在另一个 Agent 中使用同一资产；
- 在另一台设备恢复并使用资产。

### 建议指标

| 指标 | 90 天目标 |
| --- | --- |
| 活跃用户每周保存资产 | 至少 3 次 |
| 保存后 30 天内再次使用 | 至少 30% |
| 同时使用两种 Agent 工具 | 至少 5 名用户 |
| 完成跨设备恢复 | 至少 5 名用户 |
| 用户能正确区分项目 Skill / 通用 Skill | 任务测试成功率至少 80% |
| “收纳本次经验”完成时间 | 中位数低于 60 秒 |

### 停止条件

满足任一情况，应停止扩大产品范围：

- 大多数用户只做一次备份，之后不再打开；
- 资产再次使用率低于 15%；
- 用户主要需求只是公开 Skill 搜索或 provider 切换；
- 用户不需要跨 Agent 或跨设备；
- 最近对话只是另一个聊天列表，没有帮助用户找到或再次使用产物资料；
- 为维持多种 Agent 路径兼容，开发维护成本持续高于实际使用价值。

## 12. 最终判断

Vola 适合继续，但产品规模需要缩小，日常入口需要改变。

项目工作台可以解决当前“不直观、概念太多”的问题；项目 Skill 与通用 Skill 的分离也符合用户习惯和主流工具标准。它们属于必要的交互基础，不是独特竞争优势。

Vola 是否有独立价值，取决于以下链条能否真正发生：

```text
外部 Agent 对话产生或引用资料
  → Vola 导入最近对话的有限索引
  → 用户展开对话查看 Markdown、Skill、决策和报告
  → 用户确认项目或通用范围
  → 多个 Agent 可以使用
  → 多台设备可以恢复
  → 后续工作再次使用
```

如果只能完成“左侧显示项目、文档和 Skill”，继续开发的价值不高，Codex、Cursor、VS Code、Cline、Roo Code 和 Basic Memory 已经覆盖大部分能力。若能完成上述资产生命周期，并且用户反复使用，Vola 仍有清晰的位置。

## 13. 资料来源

资料访问日期：2026-07-18。

- [OpenAI Projects and chats](https://learn.chatgpt.com/docs/projects)
- [OpenAI Use ChatGPT — Keep related work in a project](https://learn.chatgpt.com/docs/use-chatgpt)
- [VS Code Agent Memory](https://code.visualstudio.com/docs/agents/memory)
- [VS Code Agent Skills](https://code.visualstudio.com/docs/agent-customization/agent-skills)
- [Cursor Agents Window](https://cursor.com/cn/docs/agent/agents-window)
- [Cursor Agent Skills](https://cursor.com/cn/docs/skills)
- [Windsurf / Devin Desktop Memories](https://docs.devin.ai/desktop/cascade/memories)
- [Basic Memory](https://docs.basicmemory.com/welcome)
- [Basic Memory Agent Skills](https://docs.basicmemory.com/integrations/skills)
- [Cline Rules](https://docs.cline.bot/customization/cline-rules)
- [Roo Code Skills](https://roocodeinc.github.io/Roo-Code/features/skills/)
- [Continue Configuration](https://docs.continue.dev/customize/deep-dives/configuration)
- [PiecesOS](https://docs.pieces.app/products/core-dependencies/pieces-os)
- [cc-switch](https://github.com/farion1231/cc-switch)
- [skills.sh](https://www.skills.sh/)
- [SkillHub Desktop](https://github.com/skillhub-club/skillhub-desktop)

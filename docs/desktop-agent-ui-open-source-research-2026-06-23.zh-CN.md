# AI Agent 桌面端应用 UI 调研与 Vola 优化报告

更新日期：2026-06-23

## 这次调研要回答什么

结合 [docs/account-storage-mobile-sync.zh-CN.md](/Users/zhongmoshu/Desktop/work/Vola/docs/account-storage-mobile-sync.zh-CN.md) 里提到的账号、额度、云同步、多电脑和私密文档场景，这次调研主要回答三个问题：

1. 现在全网做得顺手的 AI agent 桌面端工具，界面上到底在坚持什么。
2. 跟 Vola 相近的开源项目，是怎么组织 Skill、MCP、文档、同步和团队共享的。
3. Vola 现在为什么会让人觉得“不太好上手”，接下来应该先改哪里。

## 先说结论

Vola 现在的问题，不是颜色不够好看，也不是功能不够多。

主要问题是：

- 主对象不够聚焦，页面里同时在讲工具连接、资料整理、团队共享、同步、备份、导入、审查、额度。
- 同一层级的名词太多，用户第一次进来不容易判断“我现在先做什么”。
- 复杂资产没有用桌面工具更常见的 `树 / 列表 / 详情 / 状态` 结构承载，而是还保留了不少卡片式表达。
- 同步、本地、云端、团队、公开分享这些边界没有被统一放到一个地方讲明白。

如果只看方向，Vola 应该更接近：

- Codex app 的项目工作台。
- Raycast Teams 的共享资产模型。
- Tolaria / Basic Memory 这种文件优先、索引优先的文档工作台。

不应该继续往下面几类产品靠：

- Cherry Studio 这种功能面很宽、模型和会话很多的大型 AI 客户端。
- AI dashboard 模板式的多卡片首页。
- 公开技能市场式首页。

一句话判断：

> Vola 应该像“私有 Agent 资产工作台”，不是“会很多 AI 功能的综合平台”。

## 调研范围

### 商业 / 官方产品

- OpenAI Codex app
- Anthropic Claude / Claude Desktop / Claude Code
- Raycast / Raycast Teams

### 开源项目

- cc-switch
- SkillHub Desktop
- Cherry Studio
- OpenHands
- Basic Memory
- Tolaria
- ClawHub

### 为什么要看这些

- Codex / Claude / Raycast：看高质量桌面工具怎么处理导航、主流程、状态、共享能力。
- cc-switch / SkillHub Desktop：看多工具、Skill、MCP 管理怎么做才不乱。
- Cherry Studio / OpenHands：看功能很宽的 AI 工具哪里容易变重。
- Basic Memory / Tolaria：看 Markdown、知识索引、文件优先的工作台怎么组织。
- ClawHub：看技能仓库 / 目录产品如何表达安装、版本、来源和发现。

## 样本里值得学的地方

### 1. 做得顺手的桌面工具，都会围绕一个主对象组织界面

Codex app 的主对象是 `Project / Thread / Review`。官方文档直接把它描述成一个 focused desktop experience，支持多项目、并行线程、review pane 和 worktree。[OpenAI Codex app](https://developers.openai.com/codex/app) [OpenAI Codex app features](https://developers.openai.com/codex/app/features)

Claude 的主对象是 `Project / Chat / Artifact / Knowledge`。官方帮助中心把 Project 定义为 self-contained workspace，里面有自己的 chat history 和 knowledge base，Artifact 又是单独窗口里的可分享内容。[Claude Projects](https://support.anthropic.com/en/articles/9517075-what-are-projects) [Claude Artifacts](https://support.anthropic.com/en/articles/9487310-what-are-artifacts-and-how-do-i-use-them)

Raycast 的主对象是 `Command / Quicklink / Snippet / Extension`。它不是把所有能力平铺，而是把分享对象讲得很清楚，所以团队共享很容易理解。[Raycast Teams](https://www.raycast.com/blog/bringing-raycast-to-teams)

对 Vola 的启发：

- Vola 不能同时把“连接工具”“Skill”“MCP”“文档”“团队”“备份”“导入”“设置”都当成第一层主对象。
- 更合适的是把主对象收成三类：`资产`、`项目文档`、`团队共享`。
- 连接、同步、额度、备份属于状态层，不应该抢主对象的位置。

### 2. 高质量桌面工具更喜欢分栏，而不是卡片墙

Codex app 的公开图示一直在强调 `sidebar + active thread + review pane` 这种结构。[Codex app](https://developers.openai.com/codex/app)

Tolaria 在自己的架构文档里直接写了 four-panel UI，来源是本地 Markdown vault，文件是 source of truth。[Tolaria](https://github.com/refactoringhq/tolaria) [Tolaria Architecture](https://github.com/refactoringhq/tolaria/blob/main/docs/ARCHITECTURE.md)

Basic Memory 的文档把重点放在 projects 列表、command palette、三种编辑模式和实时更新，而不是大卡片入口。[Basic Memory Web App](https://docs.basicmemory.com/cloud/web-app)

对 Vola 的启发：

- Skill 页面更适合 `列表 / 筛选 / 详情 / 同步状态`。
- MCP 页面更适合 `表格 / 详情 / 测试结果 / 写入目标路径`。
- 项目文档页更适合 `索引树 / 文档列表 / 文档详情 / 复制动作`。
- 团队页更适合 `Tab + 目录 + 列表 + 右侧规则`。

### 3. 第一次上手时，主动作都很少

SkillHub 首页把第一步说得很直白：找到 Skill，复制或一键安装。桌面版强调 one-click install 和本地 collections。[SkillHub](https://www.skillhub.club/) [SkillHub Skills](https://www.skillhub.club/skills) [SkillHub Desktop](https://github.com/skillhub-club/skillhub-desktop)

Codex app 的第一层也是很明确的：选项目、开线程、看结果。[Codex app features](https://developers.openai.com/codex/app/features)

Raycast Teams 的表达也很直接：每个成员都能创建和分享 Command、Quicklink、Snippet。[Bringing Raycast to Teams](https://www.raycast.com/blog/bringing-raycast-to-teams)

对 Vola 的启发：

- 首页只该有一个主动作。
- 这个主动作在本地模式下应该是“连接并验证第一个 AI 工具”或者“把本地 Markdown 交给 Codex”。
- 导入、备份、团队更新、离线告警都不该和主动作抢第一视觉层。

### 4. 同步和共享一定要讲清楚边界

Claude 的项目共享文档把“谁能看见项目、知识和 artifacts”讲得很清楚。[Claude Project Sharing](https://support.anthropic.com/en/articles/9519189-project-visibility-and-sharing)

Claude 的 connectors 目录和技能目录也都在告诉用户“这是什么、能做什么、读写能力是什么”。[Claude Connectors](https://support.anthropic.com/en/articles/11176164-pre-built-web-connectors-using-remote-mcp) [Claude Skills / Personalization](https://support.anthropic.com/en/articles/10185728-understanding-claude-s-personalization-features)

cc-switch 直接把 cloud sync、tray、provider、MCP、skills 放到统一产品叙事里。[cc-switch README](https://github.com/farion1231/cc-switch) [cc-switch settings](https://github.com/farion1231/cc-switch/blob/main/docs/user-manual/en/1-getting-started/1.5-settings.md)

对 Vola 的启发：

- 每个资产都应该直接显示：`存在哪里`、`是否同步到本机`、`是否共享给团队`、`是否可以公开分享`。
- 同步状态不该只出现在某个独立页面里。
- 额度和最近同步记录应该贴近账号与资产，不该分散解释。

### 5. 文件优先的文档工作台，比“知识大屏”更适合 Vola

Tolaria 的定位非常接近 Vola 的文档方向：管理 Markdown knowledge bases，文件是 source of truth，本地文件夹和 frontmatter 驱动 UI。[Tolaria](https://github.com/refactoringhq/tolaria) [How Tolaria Turns Markdown Files into the App UI](https://github.com/refactoringhq/tolaria/discussions/853)

Basic Memory 也是类似思路，只是更偏 agent memory 和项目笔记。[Basic Memory Web App](https://docs.basicmemory.com/cloud/web-app)

对 Vola 的启发：

- 项目文档页不该再像“从 Codex Console 里额外长出来的一块功能”。
- 它应该成为一个独立、稳定、文件优先的页面。
- 默认心智应是：`扫描文件 -> 建立索引 -> 复制路径 / prompt -> 生成沉淀文件`。

### 6. 共享资产的表达方式，比“团队文件树”更重要

Raycast Teams 用共享 Command、Quicklink、Snippet 这种可安装对象表达团队价值。[Bringing Raycast to Teams](https://www.raycast.com/blog/bringing-raycast-to-teams)

SkillHub 用 collections、本地管理和 one-click install 表达技能复用。[SkillHub](https://www.skillhub.club/skills) [SkillHub Desktop](https://github.com/skillhub-club/skillhub-desktop)

ClawHub 则把 skill registry、publish、version、search 这些能力说得很清楚。[ClawHub](https://github.com/openclaw/clawhub)

对 Vola 的启发：

- 团队页默认应该先展示“可安装资产”，而不是先展示“团队文件树”。
- 文档是团队资产的一种，但不是团队页的唯一主角。
- 更好的默认顺序是：`Assets -> Docs -> Sync -> Files`。

## 不该照搬的地方

### 1. 不要学 Cherry Studio 的功能面扩张

Cherry Studio 很强，但它的定位是 AI productivity studio，包含 smart chat、autonomous agents、assistants、global search、topic management、透明窗口、主题等很多能力。[Cherry Studio](https://github.com/cherryhq/cherry-studio)

从公开 issues 也能看出，当会话、模型、知识、Agent、助手越来越多，UI 很容易变重。比如：

- 删除消息后又重新出现在上下文里。[Cherry issue #16301](https://github.com/CherryHQ/cherry-studio/issues/16301)
- 历史会话无法完整滚动查看，需要重启恢复。[Cherry issue #16291](https://github.com/CherryHQ/cherry-studio/issues/16291)
- 用户继续提出自动记忆、文件夹知识库等更宽的能力诉求。[Cherry issue #14738](https://github.com/CherryHQ/cherry-studio/issues/14738) [Cherry issue #15652](https://github.com/CherryHQ/cherry-studio/issues/15652)

对 Vola 的提醒：

- 不要把聊天、模型切换、助手市场、知识库、技能、MCP、团队协作全都收进同一个主界面。
- Vola 的边界一定要窄。

### 2. 不要学 cc-switch 的“大总管式首页”

cc-switch 很能打，支持多工具、provider、MCP、skills、tray、cloud sync，甚至支持 deep link、lightweight mode 和各种 provider presets。[cc-switch README](https://github.com/farion1231/cc-switch) [cc-switch changelog](https://ccswitch.io/en/changelog/3.16.0)

但从 issues 也能看出来，它一旦能力继续加宽，很多问题会变成高级用户问题：

- 要不要 headless mode。[cc-switch issue #3986](https://github.com/farion1231/cc-switch/issues/3986)
- 需要 shared project memory across agents。[cc-switch issue #3123](https://github.com/farion1231/cc-switch/issues/3123)
- 某些高级设置入口不够清楚，比如 proxy address 只读。[cc-switch issue #3970](https://github.com/farion1231/cc-switch/issues/3970)

对 Vola 的提醒：

- Vola 不该做 provider 大总管。
- 技术上相似，不代表交互上应该继续往 cc-switch 那种大而全方向走。

## Vola 现在为什么让人觉得不好上手

结合当前代码，我觉得问题主要在下面几件事。

### 1. 首页同时在讲太多事情

[web/src/pages/DashboardPage.tsx](/Users/zhongmoshu/Desktop/work/Vola/web/src/pages/DashboardPage.tsx) 现在同时承载了：

- 连接 AI 工具
- 导入资料
- 备份与同步
- 团队更新提醒
- MCP 离线提醒
- 存储、同步时间、待处理统计

而且其中还有紫色和红色的渐变提醒条，这种表达更像“系统告警中心”，不太像一个安静的长期工作台。

用户第一次进入时，会被迫同时理解：

- 我现在要接哪个工具。
- 我有没有团队更新。
- MCP 有没有离线。
- 我要不要先备份。
- 我到底在本地模式还是云端模式。

信息都是真的，但第一次上手时太满了。

### 2. 主导航虽然已经简化，但心智还是被切散了

[web/src/App.tsx](/Users/zhongmoshu/Desktop/work/Vola/web/src/App.tsx) 里的主导航现在比之前清楚很多，但仍然存在两个问题：

- 一级有 `工作台 / Skill / MCP / 团队 / 项目文档`，二级还有 `导入资料 / 云端账号 / 备份与同步 / 命令行工具 / Codex Console / 系统设置 / Token 与 API`。
- “项目文档”挂在主导航里，但更深的文档整理能力又长在 `Codex Console` 里，用户会不确定这两处关系。

也就是说，导航上已经收了一层，但内容对象还没有完全收。

### 3. Skill、MCP、部分团队页面仍然保留了很多 panel / card 组织方式

从 [web/src/index.css](/Users/zhongmoshu/Desktop/work/Vola/web/src/index.css) 和页面结构看，`materials-panel`、`data-summary-card`、`resource-recommendation-card` 这类卡片式容器在很多页面里还是核心骨架。

这会带来两个结果：

- 横向比较很弱，用户不容易快速扫描状态差异。
- 页面看起来“块很多”，但真正高频操作不够集中。

对于 Skill 和 MCP 这种资产管理页面，更高效的还是：

- 顶部筛选
- 左侧列表或表格
- 右侧详情
- 固定动作区

### 4. 项目文档能力已经有方向了，但入口心智还不够独立

[web/src/pages/CodexConsolePage.tsx](/Users/zhongmoshu/Desktop/work/Vola/web/src/pages/CodexConsolePage.tsx) 里已经有很不错的本地文档索引能力，包括：

- `Project Docs` 视图
- 索引树
- 保存所选文档
- 同步到团队文档
- 公开只读分享

但它还长在 `Codex Console` 这个更大的集合页面里，而且 Console 里本身还有 `简报 / 记忆候选 / 项目交接 / Skill 草稿 / 执行记录 / 原始线程 / 交付物 / 自动化 / Hook 审查` 这么多视图。

这会让“项目文档”这个非常关键的能力，在认知上显得像一个子功能，而不是一个独立工作台。

### 5. 团队文档页已经开始对了，但团队首页主对象还可以更聚焦

[web/src/pages/TeamLibraryPage.tsx](/Users/zhongmoshu/Desktop/work/Vola/web/src/pages/TeamLibraryPage.tsx) 里团队文档库这块，其实已经开始接近正确方向了：

- 有目录树
- 有文件列表
- 有右侧使用建议

这是比卡片式更适合长期使用的结构。

但团队页整体上，还是容易给人一种“这里东西不少”的感觉。团队应该优先让用户看见：

- 有哪些资产可安装
- 哪些已发布
- 哪些我已同步到个人空间
- 哪些文档值得先读

而不是先让用户在多个管理区之间来回跳。

## 这次调研后，我建议 Vola 的界面往哪个方向改

## 方向一：把 `Skill` 和 `MCP` 合成一个“资产工作台”

主导航改成：

1. 工作台
2. 资产
3. 项目文档
4. 团队
5. 设置

然后在“资产”页面里用 Tab 分开：

- Skill
- MCP
- Prompt / Playbook

好处：

- 一级导航名词减少。
- 用户更容易理解：这些都是“可以被 AI 使用和共享的资产”。
- 团队页也更容易和个人资产页形成对应关系。

## 方向二：把“状态层”从“功能层”里拿出来

状态层统一收进右上角的账号 / 工作空间抽屉，或者工作台上方的紧凑状态条。

统一展示：

- 当前空间：个人 / 团队 / 本地 / 云端
- 当前额度：总量、已用、最近变化
- 最近同步：时间、结果、失败数
- 本机连接：Codex、Claude Code、Cursor、Gemini CLI

不要把这些状态分散成：

- 首页告警条
- 导航 badge
- 独立同步页
- 云端账号页面
- 某些局部提醒

## 方向三：项目文档页独立升级成“文件优先工作台”

可以直接借鉴 Tolaria / Basic Memory 的结构，但只保留和 Vola 主线有关的部分。

建议结构：

- 左一：项目 / 概念 / 链接关系切换树
- 左二：文档列表
- 右一：当前文档详情
- 右二：动作区

动作区只保留最核心的几个：

- 复制真实路径
- 复制给 Codex 的 prompt
- 保存到文档库
- 同步到团队文档
- 生成公开只读分享

这个页面不需要大卡片，不需要讲很多“AI 能力”，只要把资料和动作做好。

## 方向四：团队页默认先看“资产”，不是先看“文件”

团队页建议默认 Tab 顺序：

1. Assets
2. Docs
3. Sync
4. Files

其中 Assets 页要像“可安装清单”，每一行直接回答：

- 这是什么
- 由谁维护
- 当前状态
- 我是否已同步
- 我下一步能做什么

Docs 页再做目录树和文档阅读规则。

Files 页保留给高级用户。

## 方向五：工作台只做一件事

首页应该只围绕一个问题：

> 我下一步把哪份资产交给哪个 AI 工具使用？

所以首页建议只保留三块：

- `Ready for Codex`：已经可用的 Skill、MCP、文档集合
- `Need attention`：失败同步、离线 MCP、待确认分享
- `Recent work`：最近项目文档、最近团队资产

不再让首页承担完整导入入口、备份讲解、团队提醒总览、MCP 离线总览、额度故事等所有任务。

## 最值得先做的优化顺序

### 第一批

- 首页重新收束，只保留一个主动作和一条状态层。
- 把 Skill 和 MCP 改成列表 / 详情型资产页。
- 项目文档从 Codex Console 里进一步独立出来。

### 第二批

- 团队页默认切到资产视角。
- 账号、额度、同步状态做成统一空间抽屉。
- 增加 command palette / quick action。

### 第三批

- 桌面版加 lightweight mode 或 tray quick actions。
- 加深文档沉淀文件，如 `decisions.md`、`open-questions.md`、`concepts/`。
- 继续把公开分享、团队同步和本机同步状态打通。

## 最后一句判断

如果只用一句话描述这轮调研后的设计方向，我会这样说：

> Vola 接下来要学的是 `Codex 的项目工作台 + Raycast Teams 的共享资产模型 + Tolaria 的文件优先文档结构`，而不是继续把自己做成一个功能越来越多的 AI 综合客户端。

## 主要参考资料

- OpenAI Codex app: [https://developers.openai.com/codex/app](https://developers.openai.com/codex/app)
- OpenAI Codex app features: [https://developers.openai.com/codex/app/features](https://developers.openai.com/codex/app/features)
- OpenAI Codex worktrees: [https://developers.openai.com/codex/app/worktrees](https://developers.openai.com/codex/app/worktrees)
- Anthropic Claude projects: [https://support.anthropic.com/en/articles/9517075-what-are-projects](https://support.anthropic.com/en/articles/9517075-what-are-projects)
- Anthropic Claude artifacts: [https://support.anthropic.com/en/articles/9487310-what-are-artifacts-and-how-do-i-use-them](https://support.anthropic.com/en/articles/9487310-what-are-artifacts-and-how-do-i-use-them)
- Anthropic Claude project sharing: [https://support.anthropic.com/en/articles/9519189-project-visibility-and-sharing](https://support.anthropic.com/en/articles/9519189-project-visibility-and-sharing)
- Anthropic Claude Code overview: [https://docs.anthropic.com/en/docs/claude-code/overview](https://docs.anthropic.com/en/docs/claude-code/overview)
- Anthropic Claude Code skills: [https://docs.anthropic.com/en/docs/claude-code/skills](https://docs.anthropic.com/en/docs/claude-code/skills)
- Anthropic connectors: [https://support.anthropic.com/en/articles/11176164-pre-built-web-connectors-using-remote-mcp](https://support.anthropic.com/en/articles/11176164-pre-built-web-connectors-using-remote-mcp)
- Raycast Teams: [https://www.raycast.com/blog/bringing-raycast-to-teams](https://www.raycast.com/blog/bringing-raycast-to-teams)
- Raycast architecture update: [https://www.raycast.com/blog/a-technical-deep-dive-into-the-new-raycast](https://www.raycast.com/blog/a-technical-deep-dive-into-the-new-raycast)
- SkillHub Desktop: [https://github.com/skillhub-club/skillhub-desktop](https://github.com/skillhub-club/skillhub-desktop)
- SkillHub marketplace: [https://www.skillhub.club/skills](https://www.skillhub.club/skills)
- cc-switch: [https://github.com/farion1231/cc-switch](https://github.com/farion1231/cc-switch)
- cc-switch changelog: [https://ccswitch.io/en/changelog/3.16.0](https://ccswitch.io/en/changelog/3.16.0)
- Cherry Studio: [https://github.com/cherryhq/cherry-studio](https://github.com/cherryhq/cherry-studio)
- Basic Memory web app: [https://docs.basicmemory.com/cloud/web-app](https://docs.basicmemory.com/cloud/web-app)
- Tolaria: [https://github.com/refactoringhq/tolaria](https://github.com/refactoringhq/tolaria)
- Tolaria architecture: [https://github.com/refactoringhq/tolaria/blob/main/docs/ARCHITECTURE.md](https://github.com/refactoringhq/tolaria/blob/main/docs/ARCHITECTURE.md)
- ClawHub: [https://github.com/openclaw/clawhub](https://github.com/openclaw/clawhub)

# Codex 项目文档整理能力开源调研

更新日期：2026-06-30

## 这份文档在看什么

这次只看一类能力：

- 能识别本地项目目录里的 Markdown 或相关文档；
- 不强迫用户迁移原始文件；
- 能做索引、整理、知识页或持续演进；
- 最好还能和 Agent / MCP 工作流接起来。

不把“纯聊天产品”“通用 coding agent”“完整笔记软件大战”当主对标。这里更关心的是 Vola 现在这条线：`导入 Codex -> 找到项目目录 -> 扫描 Markdown -> 建索引 -> 后续持续整理`。

## 结论

- 最接近 Vola 当前方向的是 [MinerU Document Explorer](https://github.com/OpenDataLab/MinerU-Document-Explorer)。它已经把 `retrieve / deep read / ingest / wiki_log / wiki_lint / wiki_index` 这条链做出来了。
- 最值得借的“本地文件仍然是准绳”思路来自 [Foam](https://github.com/foambubble/foam)、[SilverBullet](https://github.com/silverbulletmd/silverbullet)、[Logseq](https://github.com/logseq/logseq) 和 [CollabMD](https://github.com/andes90/collabmd)。
- 最值得借的“持续演进、时间和来源追踪”思路来自 [Graphiti](https://github.com/getzep/graphiti)。
- [Dendron](https://github.com/dendronhq/dendron) 仍然有参考价值，但官方已经写明进入 maintenance only，只适合看设计，不适合当现役主对标。

没有一个开源项目完整覆盖 Vola 现在要做的整条链。Vola 还保留了自己的差异点：Codex 导入、tracked roots、本地 Hub 副本、团队同步和后续可分享的文档资产。

## 功能矩阵

| 项目 | 定位 | 原始文件还是 source of truth | Markdown / 链接能力 | 索引 / 检索 / wiki | 持续整理能力 | Agent / MCP | License | 对 Vola 的启发 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| [MinerU Document Explorer](https://github.com/OpenDataLab/MinerU-Document-Explorer) | Agent-native knowledge engine | 是。基于原始 Markdown、PDF、DOCX、PPTX 建知识层，不要求改原文 | 支持从原文生成 wiki 结构；重点不在手工双链编辑 | 很强。官方直接提供 Retrieve、Deep Read、Ingest，README 还明确提到 `wiki_lint`、`wiki_log`、`wiki_index` | 很强。已经把 ingest、lint、log、index 拆成独立动作 | 很强。就是按 Agent / MCP 设计的 | MIT | 最适合参考整体流程设计，尤其是“先索引，再深读，再生成 wiki，再做 lint / log” |
| [Foam](https://github.com/foambubble/foam) | VS Code 里的个人知识图谱 | 是。用户拥有 Markdown 文件，GitHub / VS Code 只是工作台 | 很强。wiki links、graph、references、rename 同步、section link 都比较完整 | 中等。更偏手工组织与图谱浏览，不是自动 ingest 引擎 | 中等。模板和诊断不错，但没有成熟的 wiki 编译流水线 | 弱。没有 MCP / Agent 作为一等对象 | MIT | 很适合参考“普通 Markdown 工作区怎么保持顺手”，尤其是链接修复、引用和 source-of-truth 原则 |
| [SilverBullet](https://github.com/silverbulletmd/silverbullet) | 自托管、可编程的 Markdown 知识库 | 基本是。内容以 Markdown Pages 组织，强调 private、self-hosted | 强。wiki-style linking、bi-directional links | 强。内建 database、query language、Lua 脚本层 | 中等偏强。更像“可编程知识库”，不是专门的 ingest 产品 | 弱。没有把 MCP 作为主入口 | MIT | 适合参考“索引出来以后，怎么让知识层可查询、可脚本化” |
| [Logseq](https://github.com/logseq/logseq) | privacy-first 的知识管理与协作平台 | 基本是。官方强调 privacy、longevity、user control，支持 Markdown 和 Org-mode | 强。图谱、块级组织、日记流这类能力成熟 | 中等偏强。搜索和插件生态较强，但不主打自动 wiki 编译 | 中等。更擅长项目日记、任务和回顾，不是 ingest pipeline | 弱。没有 MCP 主线 | AGPL-3.0 | 适合参考“项目文档整理”之外的演进层，比如 daily log、review、任务和文档共存 |
| [CollabMD](https://github.com/andes90/collabmd) | 现有 Markdown 文件夹的实时协作层 | 是。README 直接写明 filesystem stays the source of truth | 中等偏强。Markdown、图表、评论、presence 很完整 | 中等。更偏文件浏览和全文协作，不是智能索引引擎 | 弱到中等。更像协作界面，不负责知识演化 | 弱。没有 MCP 主线 | MIT | 很适合参考“不给用户迁文件，也能做浏览器协作和注释”的产品边界 |
| [Khoj](https://github.com/khoj-ai/khoj) | self-hostable AI second brain | 基本是。对本地和在线文档建能力层，不强迫迁移内容 | 中等。支持 Markdown 等多种文档，但重点是“问答”和“agent” | 很强。面向 docs + web 的搜索、聊天、agents、automations 比较完整 | 中等偏强。能做自动化，但不以 wiki 演进为主 | 强。自定义 agent、自动化都比较成熟 | AGPL-3.0 | 适合参考“文档索引怎么直接服务 Agent 使用”，但不适合拿来当 wiki 工作流模板 |
| [Graphiti](https://github.com/getzep/graphiti) | temporal context graph engine for AI agents | 不直接管理 Markdown 工作区；它把源数据作为 episodes / provenance | 不主打 wiki link；重点是实体、关系、时间有效性 | 很强。hybrid retrieval、历史查询、provenance 都很强 | 很强。最适合表示“知识怎么变化了” | 强。官方有 MCP server | Apache-2.0 | 适合给 Vola 的 `evolution.md`、memory candidate、来源追踪提供结构参考 |
| [Dendron](https://github.com/dendronhq/dendron) | 面向开发者的 local-first Markdown PKM | 是 | 强，层级化组织很有特点 | 中等。更偏 PKM，而不是自动整理流水线 | 现在不建议深跟。仓库已标注 maintenance only | 弱 | Apache-2.0 | 只适合参考层级命名、开发者友好的信息组织方式 |

## 我们可以直接借什么

### 1. 先借 MinerU 的流程分层

Vola 现在已经有：

- `tracked roots`
- 本地 Markdown 扫描
- 索引结果展示
- 保存到私有文档库
- `index.md` 和 `evolution.md`
- “导入 Codex -> 自动登记目录 -> 建索引”的一键流程

下一步最自然的方向不是重做编辑器，而是把整理链条拆得更清楚：

- `scan`：从 tracked roots 找原文
- `ingest`：把选中文档编进 `.vola/index/`
- `index`：更新目录和概念页
- `log`：记录这次整理做了什么
- `lint`：找孤立页、坏链接、重复概念、过时结论

这点和 MinerU 的公开能力最像。

### 2. 保留 Foam / CollabMD 这条“原始文件不迁移”原则

这一条很重要。Vola 现在的方向是对的：

- 原文继续放在项目目录；
- Vola 生成的是索引和副本；
- 切机器时优先用 Hub 副本兜住可读性；
- 不要求用户把文档先搬进某个新格式。

Foam 和 CollabMD 都在说明，用户对“文件还在我手里”这件事很在意。这个前提不要改。

### 3. 把 SilverBullet 的“可查询知识层”补上

Vola 现在已经能扫和存，但“整理后怎么查、怎么继续追问”还不够强。

值得补的是：

- 概念页之间的查询入口；
- 按项目、时间、标签、来源路径筛选；
- 从 `index.md` 进入具体概念页，而不是只停在树状列表；
- 后续让 Codex 直接读取 `.vola/index/` 里的整理结果，而不是每次都回到原文全量扫描。

### 4. 用 Graphiti 的思路把“演进”做实

现在的 `evolution.md` 更像一个约束文件，还不是完整的演进记录。

后面如果继续做，建议每次整理至少留下这些信息：

- 本次来源文档有哪些；
- 新增了哪些概念页；
- 哪些结论被更新了；
- 哪些结论互相冲突，还没人工确认；
- 这些变化来自哪次 Codex 线程或哪次人工整理。

这一步不一定要真的引入图数据库，但数据模型可以先学 Graphiti 的 provenance 和时间语义。

## 对 Vola 的推进顺序建议

### 第一优先级

- 把 `.vola/index/` 当成正式产物目录，而不只是 prompt 里的约定。
- 补一个本地 `log.md` 追加机制，每次 ingest / reindex 都写一条记录。
- 补一个 `lint` 动作，先做最便宜的三类检查：孤立页、坏链接、重复概念名。

### 第二优先级

- 在项目文档页展示“原文索引”和“整理产物索引”两层视图。
- 允许按 tracked roots 或项目单独重建 wiki。
- 让 Codex Console 里的项目文档页可以直接打开当前项目的 `.vola/index/index.md`。

### 第三优先级

- 再考虑团队协作、批注、分享视图。
- 这一步更适合参考 CollabMD 和 Logseq，不适合提前做成一个大编辑器。

## 资料来源

以下判断只基于 2026-06-30 可公开读取到的官方仓库、官网或官方文档：

- [MinerU Document Explorer](https://github.com/OpenDataLab/MinerU-Document-Explorer)
- [Foam GitHub](https://github.com/foambubble/foam)
- [Foam 官网](https://foam.md/)
- [SilverBullet GitHub](https://github.com/silverbulletmd/silverbullet)
- [Logseq GitHub](https://github.com/logseq/logseq)
- [CollabMD GitHub](https://github.com/andes90/collabmd)
- [Khoj GitHub](https://github.com/khoj-ai/khoj)
- [Graphiti GitHub](https://github.com/getzep/graphiti)
- [Dendron GitHub](https://github.com/dendronhq/dendron)

其中有些表格判断不是项目自己原话，而是根据 README 和官方说明做的归纳，我在文中已经尽量只写能从官方资料支撑出来的结论。

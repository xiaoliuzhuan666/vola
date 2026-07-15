# Vola 本地 Markdown 知识索引设计

## 背景

用户期望的不是普通文件扫描，而是接近 Karpathy “LLM Wiki” 的个人知识库工作流：

- 原始资料保持不变，作为可信来源。
- LLM 把原材料整理成结构化 Markdown wiki。
- wiki 包含摘要、概念页、反向链接、概念分类和内容间链接。
- `index.md` 负责内容目录，`log.md` 负责时间线记录。
- 后续问答、整理、lint 结果可以继续写回 wiki，让知识库持续变丰富。

参考资料：Karpathy 的公开 gist《LLM Wiki》。

相关开源调研见 `docs/codex-project-docs-open-source-landscape.zh-CN.md`。
多端同步和 Git 分流规则见 `docs/codex-project-docs-sync-strategy.zh-CN.md`。
本地上下文客户端路线见 `docs/local-agent-context-client-plan.zh-CN.md`。

## 当前实现

Vola 已先做本地结构化索引层，入口在“项目文档”页：

- 新增 `POST /api/local/library/index`。
- 新增 `POST /api/local/library/upload`，把选中的 Markdown 保存到 Vola 私有文档库。
- 新增 `POST /api/local/codex/project-docs/import`，把“导入 Codex -> 自动登记项目目录 -> 建立 Markdown 索引”接成一键流程。
- 新增公开只读分享接口 `GET /api/public/document-shares/{owner_slug}/{share_id}`。
- 扫描本地 Markdown，并跳过疑似敏感文件。
- 解析 Markdown 标题结构。
- 解析普通 Markdown 链接和 `[[WikiLink]]`。
- 解析 frontmatter/inline tags。
- 生成项目、概念、链接关系、反向链接和索引树。
- 前端展示“项目 / 概念 / 链接关系”三类树。
- 右侧展示当前文档摘要、标题结构、概念、链接出去、反向链接。
- 可复制真实文件路径给 Codex。
- 可复制“编译提示词”，交给 Codex/LLM 在 `.vola/index/` 下生成结构化 Markdown。
- 可把所选 Markdown 保存到 `/projects/private-doc-library`，并自动生成 `index.md` 与 `evolution.md`。
- 可选同步到团队目录 `/team/documents`，团队侧也会保留 `index.md` 与 `evolution.md`。
- 可选生成公开只读快照，用于分享给 Vola 外部的人。

这一步不自动改写用户原始文件。本地原文仍然是可信来源；Vola 保存的是可跨设备、可团队共享、可被 Agent 读取的副本和索引。

## 文档库流程

当前流程：

0. 可选直接使用“一键整理 Codex 项目文档”，先导入 Codex 项目，再自动登记本机真实 workspace root，并立刻建立 Markdown 索引。
1. 扫描本机 Markdown。
2. 用户选择与当前任务相关的文档。
3. 保存到私有文档库。
4. 生成 `index.md`，记录标题、项目、Hub path、original path。
5. 生成 `evolution.md`，约束后续整理方式。
6. 可选同步到团队 `/team/documents`。
7. 可选生成公开只读分享。
8. 复制 Codex prompt，让 Codex 先判断问题，再只读最关键的 3-5 篇。

这个流程覆盖“多电脑、多项目、部分资料不进 Git”的场景：同一台电脑优先读 original path；换电脑或原路径不存在时，读 Vola Hub path。多电脑可用性依赖 Vola 云同步或 Git 同步，纯本地模式只在当前电脑可用。

## 防止文档越多越不思考

Vola 不应该鼓励用户无限收藏文档。文档库默认规则是：

- 读文档前先写当前问题。
- 每次最多选择 3-5 篇关键文档。
- 读完必须产出一个动作：更新 Skill、补 MCP 说明、记录项目决策、写待验证问题，或归档过时资料。
- 如果只是继续收集资料，应先写“我现在还不知道什么”。

产品上，文档库不是阅读器，也不是网盘。它服务于 Codex 工作流：把散乱资料变成可引用、可验证、可沉淀的上下文。

## 下一阶段

下一阶段分成两条相互配合的线。

第一条是真正的 LLM Wiki 编译器：

- 用户选择项目或文档集合。
- Vola 生成编译计划。
- Codex/LLM 读取源文件。
- 在 `.vola/index/` 下生成：
  - `README.md`
  - `index.md`
  - `log.md`
  - `concepts.md`
  - `backlinks.md`
  - `orphans.md`
  - 独立概念页
- 每次 ingest/query/lint 都追加到 `log.md`。
- Lint 检查孤立页、缺链接、重复概念、过时结论和矛盾说法。

结合这次调研，优先顺序建议是：

- 先把 `.vola/index/` 变成正式产物目录，而不只是 prompt 约定。
- 先补 `log.md` 和基础 `lint`，把“整理过什么、哪里有问题”留下来。
- 继续坚持“原始文件不改，Vola 只生成索引和整理副本”。
- 等整理产物稳定以后，再考虑协作和更重的编辑能力。

第二条是本地 Agent Context Client：

- 把 Markdown 索引从“项目文档页能力”升级为 Agent 可通过 MCP/API 使用的上下文来源。
- 增加安全目录授权、后台任务状态、全文检索、片段引用和来源状态。
- 先做好 Markdown 的关键词检索和 Agent 阅读工具，再扩展 PDF、docx、epub、html 和邮件归档。
- 2026-07-13 起语义检索、知识图谱和自动记忆暂停；恢复需要新的产品决定。当前只继续关键词检索、来源引用和片段读取。

## 产品边界

Vola 的核心仍然是简洁地管理 Skill、MCP、团队共享资料和项目 Markdown。知识索引不应该变成另一个复杂编辑器，它应该服务于一个动作：让用户在使用 Codex 时更快拿到正确上下文。

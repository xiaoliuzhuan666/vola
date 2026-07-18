# Codex 项目 Markdown 管理调研与方案

日期：2026-07-03

## 核心目标

Vola 要管理的是 Codex 参与过的项目里的 Markdown，而不是再做一个普通 Markdown 编辑器。

目标状态：

- 扫描 Codex 使用过的项目目录，找到 `.md` / `.mdx`。
- 保留每篇文档的原始路径、项目路径、Git root、Git 相对路径。
- 显示每篇文档是否被项目 Git 管理、是否被忽略、是否在暂存区、是否有本地改动。
- 用户可以手动把某篇或所选 Markdown 加入项目 Git 暂存区，也可以移出暂存区。
- Vola 保存一份可云同步副本，带上原路径、Git 状态、sha1、项目名和读取策略。
- Vola 不自动 commit、不 push、不改 `.gitignore`，不把 Vola 副本写回项目 Git。

一句话方案：

Vola 扫描 Codex 项目 Markdown，保留原项目路径和 Git 状态；用户决定哪些文件进入项目 Git 暂存区；Vola 另存一份可云同步资料副本。

## 开源项目调研

### 本地优先 Markdown 知识库

| 项目 | 链接 | 值得借鉴 | 不适合照搬 |
| --- | --- | --- | --- |
| Foam | https://github.com/foambubble/foam | VS Code + Markdown + wikilink/backlink，用户保留自己的文件 | 依赖 VS Code 工作流，不负责 Codex 项目来源和 Vola 云同步 |
| Logseq | https://github.com/logseq/logseq | 本地优先、隐私优先、知识图谱、block/outline 思路 | 更像个人笔记系统，不处理项目 Git 暂存区 |
| Joplin | https://github.com/laurent22/joplin | 应用内同步、多端、加密、冲突处理 | 默认是笔记应用，不关心原项目文件和项目 Git |
| SilverBullet | https://github.com/silverbulletmd/silverbullet | 本地 Markdown 空间、双链、脚本化 | 更像个人 knowledge workspace，不是 Codex 项目资料管理 |

判断：

Vola 应该学习“本地文件仍属于用户”和“应用保存可同步副本”的思路。不要替用户重写原项目 Markdown。

### Git-backed Markdown / Wiki

| 项目 | 链接 | 值得借鉴 | 不适合照搬 |
| --- | --- | --- | --- |
| Gollum | https://github.com/gollum/gollum | Git-backed wiki，Markdown 修改天然有 Git 历史 | 默认把资料放进 Git 仓库，和“不要误传项目 Git”冲突 |
| GitJournal | https://github.com/GitJournal/GitJournal | Markdown 笔记和 Git 同步结合，移动端也能工作 | 它把 Git 作为同步通道，Vola 这里要把“项目 Git”和“Vola 云同步”分开 |
| Dendron | https://github.com/dendronhq/dendron | 层级化 Markdown 知识库、schema、VS Code 工作流 | 项目当前维护状态和 Vola 桌面本地资料库方向不完全一致 |

判断：

Git 可以作为“项目发布边界”，但不应该作为 Vola 文档库默认同步方式。Vola 可以操作暂存区，但不能替用户提交。

### Docs-as-code / 文档站

| 项目 | 链接 | 值得借鉴 | 不适合照搬 |
| --- | --- | --- | --- |
| MkDocs | https://github.com/mkdocs/mkdocs | `docs/` + Markdown + 站点生成，适合项目文档发布 | 偏发布，不是本地资产管理 |
| Material for MkDocs | https://github.com/squidfunk/mkdocs-material | 高质量文档站体验、搜索、导航 | 适合未来导出，不适合做 Vola 核心资料库 |
| Docusaurus | https://github.com/facebook/docusaurus | Markdown/MDX、front matter、版本化文档 | 偏公开/团队文档站，不解决本地 Codex 项目来源 |
| Quartz | https://github.com/jackyzha0/quartz | Markdown digital garden、反向链接、发布体验 | 偏发布和个人站点，不处理项目 Git 暂存区 |
| VitePress | https://github.com/vuejs/vitepress | Markdown 文档站、开发者体验好 | 同样偏站点生成 |

判断：

这些项目适合作为“Vola 资料包导出成文档站”的后续方向，不应该成为当前默认模型。

### AI 文档索引 / RAG

| 项目 | 链接 | 值得借鉴 | 不适合照搬 |
| --- | --- | --- | --- |
| LlamaIndex | https://github.com/run-llama/llama_index | 文档加载、metadata、chunk、Markdown heading 拆分 | 它是框架，不是最终产品体验 |
| AnythingLLM | https://github.com/Mintplex-Labs/anything-llm | Workspace + document library + AI 查询 | 更偏 RAG 应用，不管理项目 Git 状态 |
| Khoj | https://github.com/khoj-ai/khoj | 个人 AI second brain，可连接多种资料源 | 重点是检索/问答，不是项目文档生命周期 |
| Open WebUI | https://github.com/open-webui/open-webui | 知识库、文档上传、AI 聊天入口 | 不负责原项目路径、Git 状态和暂存区 |

判断：

Vola 后续可以借鉴这些项目做检索和摘要，但第一阶段应该先把文件级索引、Git 状态、Vola 副本和多电脑读取规则做稳。

## Vola 方案

### 数据模型

每篇 Markdown 至少需要这些字段：

- `source_path`：原始绝对路径。
- `project_name`：所属项目名。
- `project_path`：项目根目录。
- `git_root`：所属 Git 仓库根目录。
- `git_relative_path`：在仓库内的相对路径。
- `git_tracked`：是否被项目 Git 管理。
- `git_ignored`：是否被项目 Git 忽略。
- `git_staged`：是否在暂存区。
- `git_worktree_status`：工作区状态。
- `git_index_status`：index 状态。
- `hub_path`：Vola 保存副本路径。
- `sha1`：保存时的内容 hash。
- `sync_channel=vola-cloud`：Vola 云同步通道。
- `exclude_from_git=true`：Vola 副本不进入项目 Git。
- `portable_read_policy=prefer_original_then_hub`：同电脑优先读原文，换电脑可读 Vola 副本。

### 操作边界

Vola 可以做：

- 扫描 Codex 项目目录。
- 读取 Markdown 标题、摘要、链接、反向链接。
- 显示 Git 状态。
- 对用户选择的 Markdown 执行 `git add -- <path>`。
- 对用户选择的 Markdown 执行 `git restore --staged -- <path>`。
- 保存 Vola Hub 副本、index、evolution、wiki source 卡片。

Vola 不做：

- 不自动 commit。
- 不自动 push。
- 不改原项目 `.gitignore`。
- 不强制加入已忽略文件。
- 不把 Vola 副本写入原项目目录。
- 不把本机项目目录同步到云端。

### 多电脑规则

- A 电脑有项目：Vola 读原项目 Markdown，保存副本到 Vola。
- 云端同步：同步 Vola 副本、索引和 metadata。
- B 电脑没有项目：Vola 仍可读 Hub 副本。
- B 电脑有同项目但路径不同：用户登记 tracked root 后，Vola 可以优先读 B 电脑原文。
- 原文发生变化：后续应提示 hash 变化，由用户确认是否刷新 Vola 副本。

## 当前实现状态

已实现：

- Codex 项目目录自动登记 tracked roots。
- Markdown 索引优先使用 tracked roots。
- 页面显示当前扫描范围。
- Markdown 索引返回 Git 状态字段。
- 页面显示每篇 Markdown 的 Git 状态。
- 页面支持单篇/所选 Markdown 加入项目 Git 暂存区。
- 页面支持单篇/所选 Markdown 移出项目 Git 暂存区。
- 保存到 Vola 的副本写入 `original_path`、项目路径、sha1、同步通道和不进 Git 标记。
- 保存到 Vola 的副本补充 Git root、Git 相对路径、tracked/staged/ignored/worktree/index 状态。
- 资料包 `index.md` 和 wiki source 卡片显示保存时的 Git 状态。
- 给 Codex 的提示词包含 Vola Hub path、原路径、项目和 Git 状态。

待继续：

- 增加“只看未跟踪 / 只看已暂存 / 只看已保存到 Vola”的筛选。
- 对已保存过的 Markdown 显示“Vola 副本是否最新”。
- 增加原文 hash 变化提示。
- 增加轻量 watcher，只监听 tracked roots 下已保存过的 Markdown。
- 增加按项目维度的 Markdown 资产面板：项目、文档数、未跟踪数、已保存数、最近变化。

## 推荐产品路径

第一阶段：项目 Markdown 管理

- 目标：让用户知道 Codex 项目里有哪些 Markdown，它们和项目 Git 的关系是什么。
- 关键 UI：文档列表、Git 状态、stage/unstage、保存到 Vola。

第二阶段：Vola 资料资产

- 目标：保存可同步副本，生成资料包、index、evolution 和给 Codex 的阅读提示。
- 关键 UI：已保存资料包、读取来源、跨电脑提示、重新绑定项目目录。

第三阶段：项目融合

- 目标：让 Vola 资料能反向辅助项目开发，但不越权。
- 关键 UI：项目资料面板、变化提示、建议提交哪些 Markdown、建议沉淀哪些 Skill/MCP/决策。

第四阶段：检索和生成

- 目标：在 Vola 内对项目 Markdown 做 AI 检索、问答、摘要、决策卡生成。
- 借鉴：LlamaIndex、AnythingLLM、Khoj。

## 参考链接

- Foam: https://github.com/foambubble/foam
- Logseq: https://github.com/logseq/logseq
- Joplin: https://github.com/laurent22/joplin
- SilverBullet: https://github.com/silverbulletmd/silverbullet
- Gollum: https://github.com/gollum/gollum
- GitJournal: https://github.com/GitJournal/GitJournal
- Dendron: https://github.com/dendronhq/dendron
- MkDocs: https://github.com/mkdocs/mkdocs
- Material for MkDocs: https://github.com/squidfunk/mkdocs-material
- Docusaurus: https://github.com/facebook/docusaurus
- Quartz: https://github.com/jackyzha0/quartz
- VitePress: https://github.com/vuejs/vitepress
- LlamaIndex: https://github.com/run-llama/llama_index
- AnythingLLM: https://github.com/Mintplex-Labs/anything-llm
- Khoj: https://github.com/khoj-ai/khoj
- Open WebUI: https://github.com/open-webui/open-webui
- Git status porcelain: https://git-scm.com/docs/git-status
- Git add: https://git-scm.com/docs/git-add
- Git restore staged: https://git-scm.com/docs/git-restore

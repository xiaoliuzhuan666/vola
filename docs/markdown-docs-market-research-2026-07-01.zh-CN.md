# Markdown 文档处理方式调研

日期：2026-07-01

2026-07-03 更新：Codex 项目 Markdown 管理、Git 暂存区和开源项目调研已整理成独立方案文档：`docs/codex-project-markdown-management-open-source-research-2026-07-03.zh-CN.md`。

## 结论

Vola 不应该把 Codex 项目文档做成“目录登记列表”。用户真正需要的是：

1. 自动发现 Codex 里用过的项目目录。
2. 扫描这些目录里的 Markdown。
3. 把有价值的 Markdown 复制成 Vola 资料副本。
4. 保留原始路径、hash、更新时间、项目归属。
5. 在其他电脑上，如果原项目也存在，就读原文；如果不存在，就读 Vola 副本。
6. Vola 副本走 Vola 云同步，不默认写回原项目，也不进入项目 Git。
7. 用户看到的是“可使用的资料包、搜索、问答上下文、打开原文/打开副本”，不是一排项目目录。

## 市面主流模式

### 1. 本地 Markdown 库

代表：Obsidian、Logseq、Foam、Zettlr、SilverBullet。

主流做法：

- 用一个本地文件夹作为知识库。
- Markdown 是一等公民，文件本身可被其他编辑器读取。
- 建索引、反向链接、图谱、搜索、标签都是派生数据。
- 同步通常通过官方云同步、第三方云盘、Syncthing 或 Git。
- 优点是用户拥有文件，迁移成本低。
- 缺点是多端冲突、项目目录映射、权限隔离要处理清楚。

对 Vola 的启发：

- Vola 应该保留“源文件路径 + Vola 副本”两套信息。
- 不要强行把所有项目 Markdown 搬进一个 Git 仓库。
- 页面要显示“资料是否可读、是否已保存副本、是否已同步”，而不是只显示项目根目录。

参考：

- Obsidian data storage: https://obsidian.md/help/data-storage
- Obsidian Sync: https://obsidian.md/help/sync-notes
- Logseq GitHub: https://github.com/logseq/logseq
- Foam GitHub: https://github.com/foambubble/foam
- Zettlr: https://www.zettlr.com/

### 2. Git 文档站

代表：MkDocs、Docusaurus、GitBook、Mintlify。

主流做法：

- Markdown/MDX 放在项目仓库里。
- Git 是主数据源。
- 通过配置文件组织导航、侧边栏、页面顺序、站点发布。
- GitBook/Mintlify 也提供 Web 编辑器和 Git 同步。
- 优点是适合产品文档、API 文档、团队公开文档。
- 缺点是私有个人资料、项目过程文档、跨电脑本地项目资料不适合全部进 Git。

对 Vola 的启发：

- 项目 README、docs、AGENTS.md 可以被识别为源资料。
- 但 Vola 不应默认修改项目仓库，也不应默认提交到项目 Git。
- 如果用户明确选择“发布成文档站”，再走 GitBook/Mintlify/MkDocs 类似路径。

参考：

- MkDocs: https://www.mkdocs.org/
- MkDocs Writing Docs: https://www.mkdocs.org/user-guide/writing-your-docs/
- Docusaurus Markdown: https://docusaurus.io/docs/markdown-features
- GitBook Git Sync: https://gitbook.com/docs/getting-started/git-sync
- Mintlify Quickstart: https://www.mintlify.com/docs/quickstart

### 3. AI 知识库 / RAG

代表：Dify、AnythingLLM、LlamaIndex、LangChain、Haystack。

主流做法：

- 导入文件或目录。
- 转成 Document。
- 按标题、段落、大小、语义拆成 chunks。
- 给每个 chunk 存 metadata：来源路径、标题层级、更新时间、hash、项目、标签。
- 建全文索引和向量索引。
- 文档变化后重新索引或重新 embedding。
- 用户使用时不是看文件树，而是搜索、问答、引用来源、选上下文。

对 Vola 的启发：

- Markdown 索引不能只列文件，要按标题层级拆分。
- Vola 至少需要“文件级索引 + 标题级片段索引 + 来源引用”。
- 界面应让用户一键生成“给 Codex 的上下文包”，并能看到引用了哪些原文。
- 初期不一定要上向量库，先做确定性的标题/关键词/链接索引会更可靠。

参考：

- Dify chunk settings: https://docs.dify.ai/en/cloud/use-dify/knowledge/create-knowledge/chunking-and-cleaning-text
- Dify maintain knowledge documents: https://docs.dify.ai/en/cloud/use-dify/knowledge/manage-knowledge/maintain-knowledge-documents
- AnythingLLM automatic document sync: https://docs.anythingllm.com/beta-preview/active-features/live-document-sync
- LlamaIndex SimpleDirectoryReader: https://developers.llamaindex.ai/python/framework/module_guides/loading/simpledirectoryreader/
- LlamaIndex MarkdownNodeParser: https://developers.llamaindex.ai/python/framework-api-reference/node_parsers/markdown/
- LangChain MarkdownHeaderTextSplitter: https://docs.langchain.com/oss/python/integrations/splitters/markdown_header_metadata_splitter
- Haystack MarkdownToDocument: https://docs.haystack.deepset.ai/docs/markdowntodocument

### 4. 应用数据库 + Markdown 导入导出

代表：Joplin。

主流做法：

- 应用内部有自己的数据库和同步协议。
- Markdown 是内容格式，但用户不一定直接操作本地 `.md` 文件。
- 优点是同步、加密、移动端体验更容易控制。
- 缺点是用户对真实文件的掌控感较弱，项目文档和代码仓库之间关系不自然。

对 Vola 的启发：

- Vola 可以有内部资料库，但不能让用户失去原项目路径。
- 对 Codex 项目文档，必须同时提供“打开原文”和“打开 Vola 副本”。

参考：

- Joplin GitHub: https://github.com/laurent22/joplin
- Joplin Markdown Guide: https://www.markdownguide.org/tools/joplin/

## Vola 应采用的产品形态

### 名称

不要叫“导入 Codex 项目文档”。

建议改成：

- “同步 Codex 项目资料”
- “扫描项目 Markdown”
- “生成 Codex 上下文包”

### 页面结构

建议分成四块：

1. 项目来源

- 显示 Codex 发现的项目。
- 每个项目显示：Markdown 数、已保存副本数、最近更新时间、是否可读原文。

2. Markdown 资料

- 显示可用文档，而不是只显示目录。
- 默认推荐 README、AGENTS、docs、handover、design、requirements、release、verification。
- 每个文档显示：标题、项目、路径、更新时间、是否已保存到 Vola。

3. 资料包

- 用户选择文档后点“保存为资料包”。
- Vola 复制内容到 `/projects/private-doc-library/...`。
- 保存 `index.md`、`evolution.md`、`.vola/index/index.md`。
- 默认 `exclude_from_git=true`，走 Vola 云同步。

4. 给 Codex 使用

- 一键复制提示词。
- 内容包括：先读哪些 Vola 副本、哪些原文可用、当前电脑缺哪些原项目。
- Codex 看到的是可执行的阅读清单，不是用户自己猜路径。

## 多端同步规则

### 单机

- 原项目 Markdown 是 source。
- Vola 保存副本是 portable copy。
- 索引记录 `original_path`、`project_root`、`sha1`、`mtime`、`hub_path`。

### 云端

- 同步 Vola 副本、索引、项目映射。
- 不同步原项目目录本身。
- 不把资料副本写进项目 Git。

### 第二台电脑

- 如果同路径原项目存在：显示“可读原文”。
- 如果路径不存在：显示“使用 Vola 副本”。
- 如果用户本机有同名项目但路径不同：允许“映射到这个目录”。

### Git 区分

- 原项目自己的 Markdown 是否进 Git，由原项目 `.gitignore` 和用户提交决定。
- Vola 复制出来的资料副本默认不进入 Git mirror。
- 如果用户明确选择“发布/团队共享到 Git 文档站”，再创建单独的 docs repo。

## 下一步建议

1. 页面从“项目目录列表”改成“可用文档列表”。
2. “导入”按钮改成一个流程：发现项目 -> 扫描 Markdown -> 显示可保存文档。
3. 默认不复制全部 Markdown，只推荐重要文档，用户可全选。
4. 增加“保存为 Vola 资料包”按钮。
5. 每个资料包给出“复制给 Codex 的阅读提示”。
6. 第二台电脑打开时，先显示 Vola 副本，再提示用户映射本地项目目录。

## 2026-07-01 补充调研：可借鉴项目

### Obsidian / Logseq / Foam：本地库优先

这类产品最适合 Vola 当前问题。

- Obsidian 把笔记保存为本机文件夹里的 Markdown 文本文件，并维护本地 metadata cache；同步可以用官方同步、云盘、Syncthing 或 Git。
- Logseq 是 privacy-first、open-source 的知识管理项目，支持 Markdown / Org-mode，并强调用户控制。
- Foam 基于 VS Code 和 GitHub，笔记是标准 Markdown，提供 wikilink、backlink、graph、template、tag 等能力。

对 Vola 的判断：

- Vola 应该像本地库产品一样，让用户保留原项目文件的所有权。
- Vola 不应该直接替用户改原项目 `.md`。
- Vola 应该把索引、推荐、资料包、阅读提示作为派生结果保存。

参考：

- https://obsidian.md/help/data-storage
- https://obsidian.md/help/sync-notes
- https://github.com/logseq/logseq
- https://foambubble.github.io/foam/

### MkDocs / Docusaurus / Quartz：Git 文档站

这类产品适合“我要发布文档站”，不适合默认承载用户的 Codex 项目资料。

- MkDocs 默认项目结构是 `mkdocs.yml` + `docs/`，Markdown 放在项目仓库里并生成站点。
- Docusaurus 用 Markdown / MDX 作为内容格式，front matter 用来承载文档 metadata。
- Quartz 把 Markdown 变成 digital garden 或静态网站。

对 Vola 的判断：

- Git 文档站可以作为未来“发布资料包”的出口。
- 当前不应该默认把 Codex 项目 Markdown 转成 Git 文档站，因为用户明确说这些资料不想跟项目 Git 一起上传。
- 如果后续要做团队公开文档，应创建单独 docs repo，而不是混进用户原项目 repo。

参考：

- https://www.mkdocs.org/user-guide/writing-your-docs/
- https://docusaurus.io/docs/markdown-features
- https://quartz.jzhao.xyz/

### Joplin：应用同步协议

Joplin 的方向是应用内部同步，不绑定某一家云服务，支持 Joplin Cloud、Nextcloud、S3、WebDAV、Dropbox、OneDrive、本地文件系统等目标，并可在后台同步。

对 Vola 的判断：

- Vola 可以学习“应用自己管理同步记录”的方式。
- 但 Vola 不能只保留应用内部记录，还要保留原项目路径和可重新绑定能力。

参考：

- https://joplinapp.org/help/apps/sync/

### AnythingLLM / LlamaIndex：AI 文档库

这类产品的重点不是文件树，而是把文件变成 AI 可使用的 Document / Node。

- AnythingLLM 的 live document sync 会 watch 已导入文件，变化后更新 embeddings；官方也提醒要只 watch 少量相关文件，因为会增加资源或费用。
- LlamaIndex 的 `SimpleDirectoryReader` 会读取本地目录文件，并为文档附带 `file_path`、`file_name`、`file_type`、`file_size`、时间等 metadata。
- LlamaIndex 的 `MarkdownNodeParser` 会按 Markdown heading 拆成节点，并保留 heading path。

对 Vola 的判断：

- Vola 第一阶段不必马上做向量库，先做文件级索引、标题级结构、链接关系、推荐选择。
- 后续做 AI 检索时，每个 chunk 必须带 `original_path`、`hub_path`、`project_root`、`sha1`、`mtime`、`source_of_truth`。

参考：

- https://docs.anythingllm.com/beta-preview/active-features/live-document-sync
- https://developers.llamaindex.ai/python/framework/module_guides/loading/simpledirectoryreader/
- https://developers.llamaindex.ai/python/framework-api-reference/node_parsers/markdown/

## Vola 应该采用的同步边界

### 哪些进项目 Git

只由原项目自己决定。

- 原项目里的 `README.md`、`docs/*.md`、`AGENTS.md` 是否提交，由原项目 `.gitignore` 和用户自己的 Git 操作决定。
- Vola 不自动修改原项目 `.gitignore`。
- Vola 不自动把资料副本写回原项目。

### 哪些进 Vola 云同步

用户点“保存所选到 Vola”之后，Vola 保存副本和派生文件。

- 原始 Markdown 副本：保存到 `/projects/private-doc-library/...`。
- 资料包索引：`index.md`。
- 迭代说明：`evolution.md`。
- 给 Codex 的阅读清单：保存为资料包结果里的 prompt。
- 派生 wiki 索引：`.vola/index/index.md`、`.vola/index/log.md`。
- metadata：`original_path`、`project_root`、`sha1`、`mtime`、`sync_channel=vola-cloud`、`exclude_from_git=true`、`portable_read_policy=prefer_original_then_hub`。

### 多电脑怎么同步

核心原则：同步 Vola 资料，不同步用户电脑上的项目目录本身。

- A 电脑有项目：Vola 读取原项目 Markdown，保存副本。
- 云端保存：同步 Vola 副本、索引、metadata、资料包结果。
- B 电脑没有项目：Vola 显示“原目录不在这台电脑”，但仍可读取 Vola 副本。
- B 电脑有同项目不同路径：用户可以把 tracked root 绑定到本机目录，后续优先读本机原文。
- 如果原文 hash 变化：标记“原文已变化”，用户确认后再刷新 Vola 副本，不自动覆盖。

## 已开始的产品调整

本次按上面的判断开始改 Codex Console 页面：

- 顶部动作从“导入 Codex 项目文档”改为“扫描 Codex 项目 Markdown”。
- 点击一次后执行：读取 Codex 项目 -> 登记 tracked roots -> 扫描 Markdown -> 推荐可保存资料。
- 普通“扫描已登记目录”会优先使用 tracked roots。
- 页面直接显示当前扫描范围，也显示每个 root 是否在本机可读。
- 文档列表上方新增“所选资料包”，用户可直接“保存所选到 Vola”。
- 保存后的资料仍走 Vola 文档库副本，原项目文件不改，默认不进 Git。

## 2026-07-03 补充：Git 状态管理方案

用户现在的核心诉求不是“展示 Markdown”，而是把 Codex 参与过的项目 Markdown 变成可管理资料，同时不要误传到项目 Git。

本次产品边界如下：

- Vola 扫描 Codex 使用过的项目目录，列出每个 `.md` / `.mdx`。
- 每个 Markdown 显示它在原项目 Git 里的状态：是否在 Git 仓库内、是否被 Git 管理、是否被 `.gitignore` 忽略、是否在暂存区、是否有本地改动。
- 页面可以把单篇或所选 Markdown 加入项目 Git 暂存区，也可以从暂存区移出。
- Vola 只操作暂存区，不自动 commit，不自动 push，不自动改 `.gitignore`。
- “保存所选到 Vola”仍然是保存副本和整理产物，走 Vola 云同步；它和项目 Git 是两条线。

### Git 状态含义

- `Git 管理中`：文件已经在原项目 Git index 里，当前没有可暂存改动。
- `未跟踪`：文件在项目目录里，但原项目 Git 还没管理它。用户可以选择是否加入暂存区。
- `已暂存`：文件已进入项目 Git 暂存区，下一次项目 commit 会包含它。
- `有改动`：文件已被 Git 管理，但本地内容和 Git 记录不同。
- `已忽略`：项目 `.gitignore` 忽略了它。Vola 默认不强制加入，避免违背原项目规则。
- `非 Git 项目`：文件不在 Git 仓库中，只能作为 Vola 本地/云端资料保存。

### 多电脑同步方式

Vola 同步的是资料副本、索引和 metadata，不同步每台电脑的项目目录。

- A 电脑有项目：读取原项目 Markdown，用户选择后保存到 Vola。
- 云端保存：同步 Vola 副本、资料包索引、原路径、项目名、文件 hash、读取策略。
- B 电脑没有项目：仍可读 Vola 副本，页面提示原项目目录缺失。
- B 电脑有同项目但路径不同：用户登记本机 tracked root 后，Vola 可以优先读本机原文。
- 如果原文变化：后续应提示“原文已变化”，用户确认后再刷新 Vola 副本。

### 后续建议

- 在列表增加“只看未跟踪 / 只看已暂存 / 只看 Vola 已保存”筛选。
- 保存到 Vola 后记录 `git_root`、`git_relative_path`、`git_tracked`、`git_staged`，用于以后对比。
- 增加“这篇文档为什么推荐保存”的解释，减少用户面对大量 Markdown 时的选择成本。
- 增加轻量 watcher，只监听 tracked roots 下已保存过的 Markdown，发现变化时提示用户刷新副本。

### 实现合规边界

- 读取 Git 状态使用 `git status --porcelain=v1 -z --ignored -- <path>`，因为 Git 官方说明 porcelain v1 输出适合脚本解析，且不受用户颜色配置影响。
- 判断是否被 Git 管理使用 `git ls-files --stage --error-unmatch -- <path>`，只查询单个文件，不扫描整个仓库历史。
- 加入暂存区使用 `git add -- <path>`，只把用户选择的 Markdown 加入 index。
- 移出暂存区优先使用 `git restore --staged -- <path>`，旧版 Git 不支持时再用 `git reset -- <path>`。
- 所有 Git 命令都在文件所属 Git root 内执行，路径通过 `--` 传入，避免把路径当成命令参数。
- 页面只提供 stage / unstage，不提供 commit / push，避免 Vola 替用户发布项目内容。
- 被 `.gitignore` 忽略的 Markdown 默认不强制加入暂存区，除非以后做一个明确的高级操作。

调研依据：

- Git status porcelain v1：`https://git-scm.com/docs/git-status`
- Git add index/staging area：`https://git-scm.com/docs/git-add`
- Git restore staged：`https://git-scm.com/docs/git-restore`
- Joplin 同步目标：`https://joplinapp.org/help/apps/sync/`
- Obsidian Markdown 导入和本地文件模型：`https://obsidian.md/help/import/markdown`
- LlamaIndex 本地目录读取和 metadata：`https://developers.llamaindex.ai/python/framework/module_guides/loading/simpledirectoryreader/`
- Docusaurus Markdown front matter：`https://docusaurus.io/docs/create-doc`

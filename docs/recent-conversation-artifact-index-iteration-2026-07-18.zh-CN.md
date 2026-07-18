# Vola 最近对话与产物索引迭代规格

状态：Implementation，核心 MVP 已进入代码
更新日期：2026-07-18
适用范围：Vola Desktop、本机平台扫描、项目资料工作台、Hub 可选同步
视觉基线：已确认的 Figma `Vola Project Workspace — Library First`

## 0. 2026-07-18 实施进展

本规格中的核心 MVP 已开始实现，当前代码已具备：

- Codex、Claude Code 最近对话本机发现任务；
- 与 Hub FileTree 分离的本机 SQLite 对话索引；
- 对话—产物关系、证据类型、置信度及人工确认/拒绝；
- 最近对话列表、详情与分页 API；
- 保持 Figma 信息结构的最近对话与产物页面；
- `LOCAL_INDEX_ONLY / HUB_INDEX / HUB_FULL` 三种策略的预览和确认；
- `HUB_INDEX` 只写 `index.json` 与 `artifacts.json`；
- `HUB_FULL` 增加规范化 JSON 和 Markdown 转录；
- 完整对话降级、删除 Hub 副本并保留本机索引；
- 预览 revision 变化检查、敏感字段提示和 Git mirror 触发边界；
- 自动测试证明本机发现不会写入 `/conversations`。
- Codex 扫描优先读取只读 `state_5.sqlite` metadata catalog，并在结构不兼容时退回 session JSONL；
- Codex 使用 `recency_at`、thread kind 和 parent edge，主列表默认不被 subagent/automation 占满；
- 扫描改为 metadata-first，source checksum 未变化时跳过完整 turns 和产物重复分析；
- 旧 `/conversations` bundle 可幂等回填本机索引，不重写原 Hub 内容；
- 另一台设备同步 Hub 后可回填 `artifacts.json`；`HUB_FULL` 转录通过 `include_content=true` 按需读取；
- 账号、平台、项目、单对话四级策略继承与恢复继承 UI；
- 有效策略与 Hub 实际副本状态分开显示，父级设置不自动改动 Hub；
- 对话项目归属支持从已知本机项目中人工修正，重新扫描保留 `project_origin=user`；
- Cursor 当前版本显示为不支持，不读取未知数据库、缓存或内部文件。

当前仍未完成：

- Claude subagent 父子关系展示；
- 多设备真实环境验收和自动过期策略。

Cursor 本机 2.4.21 已完成支持边界核对。官方当前没有 Vola 可依赖的会话导出、本机历史 API 或稳定文件格式，因此自动扫描继续保持 unsupported；这不是实现遗漏，而是 AC-08 的安全要求。`conversation_storage_preferences` 当前仍是每台设备独立设置，不能把“本机账号默认”描述成跨设备账号策略。

上述未完成项继续按里程碑 5、6 及发布门槛执行，不在界面中提前声明为已支持。

## 1. 本次迭代要解决的问题

用户在 Codex、Claude、Cursor 中持续迭代项目，会产生大量 Markdown、Skill、决策记录、报告和其他文件。文件仍在项目目录或 Agent 工具目录中，但数量增加以后，用户很难快速回答：

- 某次对话产生了哪些 Markdown；
- 某份文档来自哪次项目迭代；
- 哪些 Skill 是项目专用，哪些已经可以跨项目使用；
- 某个产物当前在原路径、Vola Hub 和其他设备上是否可用；
- 最近改过的资料之间有什么关系；
- 哪些内容值得保存到 Vola，哪些只应留在当前电脑。

本次迭代把 Codex、Claude、Cursor 最近对话作为“查找项目产物的入口”，而不是把 Vola 变成任务执行工具。

## 2. 产品定义

Vola 的核心定位保持不变：

> Vola 是给个人和小团队用的私有 Agent 资产中心：把不适合进入项目 Git 的 Markdown、Skill、MCP、memory、prompt 和 playbook 保存为来源明确的可移植资产，通过 Vola Hub 在多台电脑间使用，再安全交给 Codex、Claude Code 等本机工具。

最近对话能力只增加一条查找资料的路径：

```text
Codex / Claude / Cursor 最近对话
  → Vola 建立本机索引
  → 识别对话产生或引用的 Markdown / Skill / 决策 / 报告
  → 用户展开对话查看产物
  → 用户确认归属、关系和同步策略
  → 资料进入既有项目资产流程
```

## 3. 已确认的产品边界

### 3.1 Vola 可以做

- 在用户授权后读取 Codex、Claude、Cursor 最近对话；
- 保存对话标题、来源平台、所属项目、时间、消息数量等索引信息；
- 展开一条对话，显示它产生、修改或引用的 Markdown、Skill、决策、报告和其他文件；
- 把对话与产物、项目、Skill 建立来源明确的关系；
- 对产物执行搜索、预览、复制路径、复制 prompt、保存 portable copy、同步和恢复；
- 允许用户决定对话是否上传到 Hub，以及上传索引还是完整内容；
- 允许用户修正错误的项目归属和产物关系。

### 3.2 Vola 不做

- 不向 Codex、Claude、Cursor 对话发送消息；
- 不打开或继续原任务；
- 不创建带项目上下文的新任务；
- 不提供聊天输入框、模型选择、消息发送或 Agent 执行；
- 不提供终端、代码修改、diff、PR、worktree 或云 Agent 调度；
- 不把对话摘要自动升级为正式项目事实；
- 不把低可信度文件猜测直接显示成“对话产物”；
- 不在用户没有选择上传策略时自动改变对话的保存范围；
- 不因为支持最近对话而改变 Markdown、Skill、MCP 的现有资产模型。

## 4. 界面含义

Figma 页面布局和视觉内容保持不变，不重新设计三栏结构。

### 4.1 左栏

- `最近任务`：显示最近 Agent 对话，不表示 Vola 任务；
- `任务对话`：项目内最近对话及产物索引；
- `文档`：项目 Markdown 与其他已支持资料；
- `项目 Skill`：当前项目范围内的 Skill；
- `决策与经验`：人工确认后的决策、经验和阶段记录；
- `通用 Skill`：独立于单个项目的个人 Skill 库；
- `待整理`：待确认项目归属、待确认产物关系、待决定同步策略的条目。

### 4.2 中栏

中栏继续显示对话标题和关联资料，数据语义调整为：

| 页面元素 | 实际含义 |
| --- | --- |
| 标题 | Agent 对话标题或由首条用户消息生成的可读标题 |
| 日期 | 对话最近活动时间 |
| `3 文档` | 已确认或高可信度关联的 3 份文档 |
| `2 Skill` | 已确认或高可信度关联的 2 个 Skill |
| `进行中 / 待处理` | 来源对话状态或 Vola 整理状态，只读展示，不表示 Vola 正在执行任务 |

中栏行支持展开。展开后只显示产物摘要，不显示完整聊天消息流。

### 4.3 右栏

右栏显示：

- 对话摘要和来源平台；
- 项目归属；
- 产物文档；
- 相关 Skill；
- 人工确认的决策与经验；
- 当前对话保存策略；
- 资产的本机、Hub 和设备状态；
- `收纳本次经验`，用于确认产物归属和资产关系。

右栏不显示聊天输入框、继续任务按钮或创建 Agent 任务按钮。

## 5. 用户场景

### 场景 A：只在当前电脑建立索引

1. 用户连接 Codex 和 Claude Code；
2. Vola 预览最近 30 天对话，不写入 Hub；
3. 用户选择 `仅本机索引`；
4. Vola 保存标题、平台、项目、时间和产物关系；
5. 用户展开对话查看产生的 Markdown；
6. 对话完整内容仍留在原 Agent 数据目录。

### 场景 B：只同步索引和产物关系

1. 用户在另一台电脑也想看到项目最近活动；
2. 用户选择 `上传索引与产物关系`；
3. Vola 预览即将上传的字段；
4. Hub 保存标题、时间、项目、来源平台和产物关系，不保存完整 turns；
5. 另一台电脑可以看到对话和产物列表；
6. 原始产物不存在时，是否可读取取决于该产物自身的 portable copy 策略。

### 场景 C：同步完整对话

1. 用户希望多设备查看完整历史；
2. 用户选择 `上传完整对话与产物关系`；
3. 页面显示消息数、大小、敏感项检查和目标范围；
4. 用户确认后，Vola 写入规范化 JSON 和 Markdown 转录；
5. 其他设备按权限读取完整对话和关联产物。

### 场景 D：纠正产物关系

1. Vola 把一份只被引用的 Markdown 标记为“可能修改”；
2. 用户进入 `待整理`；
3. 用户改为“引用”，或者移除关系；
4. Vola 保存人工确认结果；
5. 后续重新扫描不得覆盖人工确认。

### 场景 E：产物已移动

1. 原始 Markdown 被重命名或移动；
2. Vola 根据 checksum、文件标识和项目根目录查找候选；
3. 页面显示“原路径失效，发现 1 个可能的新位置”；
4. 用户确认后更新来源关系；
5. 未确认前不修改原记录。

## 6. 对话保存策略

### 6.1 三种内容策略

| 策略 | 本机保存 | Hub 保存 | 其他设备可见 | 完整 turns |
| --- | --- | --- | --- | --- |
| `LOCAL_INDEX_ONLY` | 对话索引、产物关系、确认状态 | 无 | 无 | 不复制 |
| `HUB_INDEX` | 同上 | 索引、项目归属、产物关系 | 是 | 否 |
| `HUB_FULL` | 同上 | 索引、产物关系、完整规范化对话和 Markdown 转录 | 是 | 是 |

用户第一次启用某个平台时，状态为 `ASK`。`ASK` 不是保存策略，只表示还没有作出选择。页面必须要求用户选择后才执行上传。

### 6.2 策略继承

优先级从高到低：

1. 单条对话；
2. 项目 + 平台；
3. 平台；
4. 账号默认；
5. `ASK`。

单条对话覆盖设置后，页面显示“已覆盖项目设置”，并提供恢复继承的操作。

### 6.3 内容策略与资产同步范围分离

对话上传和产物同步是两个独立决定：

- 对话可以只保留本机索引，但其中一份 Markdown 可以同步到 `我的设备`；
- 对话可以上传完整内容，但关联的私密 Skill 仍可以保持 `仅本机`；
- 对话的产物关系不能自动改变 Markdown 或 Skill 的同步范围；
- MVP 不提供“完整对话团队共享”。团队只共享用户明确选择的产物资产；完整对话团队共享放入后续评估。

### 6.4 策略变更

| 变更 | 系统行为 |
| --- | --- |
| `LOCAL_INDEX_ONLY → HUB_INDEX` | 上传索引和产物关系 |
| `LOCAL_INDEX_ONLY → HUB_FULL` | 预览后上传索引、关系和完整内容 |
| `HUB_INDEX → HUB_FULL` | 增加完整转录，不重建产物关系 |
| `HUB_FULL → HUB_INDEX` | 预览删除内容，确认后删除 Hub turns 和转录，保留索引与关系 |
| `HUB_INDEX/HUB_FULL → LOCAL_INDEX_ONLY` | 预览 Hub 删除项，确认后移除 Hub 对话副本，本机索引保留 |

降级操作必须可审查，不得只改变状态字段而保留旧内容。

## 7. 当前代码现状

以下能力已经存在，可以复用：

- `internal/platforms/codex_migration.go` 可以扫描 Codex 会话并生成 `ClaudeConversation`；
- `internal/platforms/claude_migration.go` 可以扫描 Claude Code `.jsonl` 会话；
- `internal/services/import_service.go` 支持 Claude 官方导出 ZIP 中的 `conversations.json`；
- `internal/storage/sqlite/client_agent_export.go` 已有 `ClaudeConversation`、`NormalizedConversation`、`NormalizedTurn`、`NormalizedPart`；
- `internal/storage/sqlite/conversation_portability.go` 已有规范化文档和会话 bundle metadata；
- `internal/api/local_platform_codex.go` 与 `internal/api/local_platform_claude.go` 会生成 `conversation.md`、`conversation.json` 和平台索引；
- `POST /api/local/platform/preview-task`、`GET /api/local/platform/preview-cache` 和 `POST /api/local/platform/import` 已提供本机平台预览与导入框架；
- `web/src/pages/data/DataConversationsPage.tsx` 已能浏览导入会话、打开转录、关联项目和删除。

当前缺少：

- 与 Hub FileTree 分离的本机对话索引；
- 用户可选的 `LOCAL_INDEX_ONLY / HUB_INDEX / HUB_FULL`；
- 正式的对话—产物关系表；
- 产物证据、置信度和人工确认状态；
- 按项目聚合最近对话的工作台接口；
- Cursor 最近对话扫描适配器；
- Hub 内容降级和删除验证；
- Figma 工作台与真实数据的接入。

当前导入会把完整会话写入 `/conversations/.../conversation.md` 和 `conversation.json`。新实现不能直接在这条写入流程上增加一个布尔开关；需要把“本机发现与索引”和“写入 Hub”分成两个步骤。

## 8. 数据模型

### 8.1 本机对话索引

建议新增本机专用表 `local_conversation_index`。该表只存在当前设备的 local SQLite，不进入 Hub FileTree。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | UUID | Vola 本机记录 ID |
| `platform` | TEXT | `codex`、`claude-code`、后续 `cursor` |
| `source_conversation_id` | TEXT | 来源工具的会话 ID |
| `title` | TEXT | 可读标题 |
| `project_name` | TEXT | 解析或人工确认的项目名称 |
| `project_root` | TEXT | 本机项目根目录，只留本机 |
| `source_path` | TEXT | 原始会话文件路径，只留本机 |
| `started_at` | DATETIME | 开始时间 |
| `updated_at` | DATETIME | 最近活动时间 |
| `message_count` | INTEGER | 消息数量 |
| `model` | TEXT | 可获得时保存 |
| `summary` | TEXT | 有限摘要；不得替代原始资料 |
| `content_available` | BOOLEAN | 当前设备是否仍能读取完整来源 |
| `source_checksum` | TEXT | 去重和变化检测 |
| `storage_policy` | TEXT | `ASK` 或三种内容策略 |
| `policy_origin` | TEXT | `conversation/project/platform/account` |
| `hub_bundle_path` | TEXT | 已上传时记录 Hub bundle 路径 |
| `scan_status` | TEXT | `active/missing/unsupported/error` |
| `last_scanned_at` | DATETIME | 最近扫描时间 |
| `created_at` | DATETIME | 本机记录创建时间 |
| `deleted_at` | DATETIME | 软删除时间 |

唯一约束：`(platform, source_conversation_id)`。

### 8.2 对话产物关系

建议新增本机表 `local_conversation_artifacts`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | UUID | 关系 ID |
| `conversation_id` | UUID | 对应本机对话 |
| `artifact_type` | TEXT | `markdown/skill/decision/report/other` |
| `relationship` | TEXT | `created/updated/referenced/generated` |
| `source_path` | TEXT | 原始本机路径 |
| `hub_path` | TEXT | 已保存到 Hub 时的路径 |
| `display_name` | TEXT | 展示名称 |
| `project_name` | TEXT | 项目归属 |
| `evidence_type` | TEXT | 证据类型 |
| `evidence_ref` | TEXT | turn、tool call 或人工操作引用 |
| `confidence` | REAL | `0.0–1.0` |
| `review_status` | TEXT | `candidate/confirmed/rejected` |
| `reviewed_by` | TEXT | `user/system`，MVP 只允许 user 变为 confirmed |
| `checksum` | TEXT | 文件内容校验 |
| `available` | BOOLEAN | 原路径当前是否可读 |
| `detected_at` | DATETIME | 首次发现时间 |
| `updated_at` | DATETIME | 最近更新 |

唯一约束建议：`(conversation_id, source_path, relationship)`。

### 8.3 保存策略

建议新增 `conversation_storage_preferences`：

| 字段 | 说明 |
| --- | --- |
| `scope_type` | `account/platform/project/conversation` |
| `scope_key` | 对应范围 ID |
| `platform` | 平台，可空 |
| `policy` | `ASK/LOCAL_INDEX_ONLY/HUB_INDEX/HUB_FULL` |
| `updated_at` | 修改时间 |

### 8.4 Hub bundle

继续使用 `/conversations/{platform}/{bundle}/`，根据策略写不同内容：

```text
HUB_INDEX
  index.json
  artifacts.json

HUB_FULL
  index.json
  artifacts.json
  conversation.md
  conversation.json
```

平台级 `/conversations/{platform}/index.json` 继续保留，用于列出 Hub 中可见对话。

metadata 增加：

- `storage_policy`
- `artifact_count`
- `confirmed_artifact_count`
- `content_included`
- `policy_updated_at`
- `local_source_available_at_upload`

`HUB_INDEX` 的 `conversation.json` 不得伪装成完整对话。索引字段应单独放入 `index.json`。

## 9. 平台适配器

### 9.1 统一接口

平台扫描器新增对话发现接口：

```go
type ConversationDiscoveryAdapter interface {
    DiscoverRecentConversations(ctx context.Context, req ConversationDiscoveryRequest) ([]ConversationIndexCandidate, error)
    ReadConversation(ctx context.Context, sourceID string) (*NormalizedConversation, error)
    ExtractArtifactCandidates(ctx context.Context, conversation *NormalizedConversation) ([]ArtifactCandidate, error)
}
```

`DiscoverRecentConversations` 只返回索引候选，不应写入 FileTree。`ReadConversation` 只在以下情况调用：

- 本机产物分析需要读取 turns；
- 用户打开本机完整转录；
- 用户预览或执行 `HUB_FULL`；
- 用户主动重新分析产物。

### 9.2 Codex

第一批支持。复用现有 session 扫描和 `NormalizedPart` 解析。

要求：

- 保留 16 MiB 单会话读取限制；
- 超限会话只建立索引并显示“完整内容未分析”；
- tool call 参数被截断时不得生成高可信度文件关系；
- 项目名称优先使用来源元数据，其次使用工作目录和 tracked root 映射；
- 不根据聊天标题猜项目路径。

### 9.3 Claude Code

第一批支持。复用现有 `.jsonl` 扫描。

要求：

- 兼容项目目录与 `subagents` 层级；
- 主对话与 subagent 对话分别建立索引，可在 UI 中显示父子关系；
- 仅有文本引用而没有工具证据时，产物关系保持 candidate；
- Claude 官方 ZIP 导入继续作为手工导入来源，但也必须进入相同保存策略流程。

### 9.4 Cursor

第二批支持。当前仓库没有可确认的 Cursor 会话扫描器，不在第一阶段声称已经支持。

开始实现前必须完成：

1. 核对 Cursor 当前官方导出能力；
2. 核对用户明确授权下可读取的本机数据位置和格式；
3. 确认不同 Cursor 版本的兼容范围；
4. 增加 fixtures 和解析测试；
5. 无法确认的版本显示“暂不支持”，不扫描未知数据库或缓存文件。

## 10. 产物识别规则

### 10.1 证据等级

| 等级 | 证据 | 默认状态 | 可直接计入产物数量 |
| --- | --- | --- | --- |
| A | 明确文件写入、创建、patch、生成工具事件，包含完整路径 | `confirmed` | 是 |
| B | Agent 结构化输出提供明确 `file_name` 或 artifact 记录 | `confirmed` | 是 |
| C | 文件在对话时间窗口内变化，并位于已确认项目根目录 | `candidate` | 否 |
| D | 对话文本只提到一个路径或文件名 | `candidate` | 否 |
| E | 用户手工关联 | `confirmed` | 是 |

系统不得把 C、D 自动显示为“已产生”。它们进入 `待整理`。

### 10.2 关系类型

- `created`：对话期间新建；
- `updated`：对话期间明确修改；
- `generated`：工具或 Agent 明确报告生成文件；
- `referenced`：只读取、提及或作为上下文使用。

同一文件可以同时存在 `referenced` 和 `updated` 证据，UI 取最高等级关系展示，但详情保留全部证据。

### 10.3 文件分类

| 条件 | 分类 |
| --- | --- |
| 文件名为 `SKILL.md` 或位于有效 Skill 目录 | `skill` |
| `.md` 且路径或 metadata 标记 decision/ADR | `decision` |
| `.md` 且路径或 metadata 标记 report/audit/research | `report` |
| 其他 `.md` | `markdown` |
| 非 Markdown、非 Skill | `other`，默认折叠 |

分类只影响展示和筛选，不自动改变资产保存位置。

### 10.4 项目归属

按以下顺序确定：

1. 对话来源记录中的项目根目录；
2. 文件路径位于用户已确认的 tracked root；
3. 现有 Vola project 与本机路径映射；
4. 用户手工指定；
5. `未归类`。

低可信度推断不得创建新项目。

## 11. API 规格

新能力使用独立本机 API，避免复用当前会直接写入 Hub 的 `/api/local/platform/import`。

### 11.1 启动发现任务

`POST /api/local/conversations/discovery-task`

```json
{
  "platforms": ["codex", "claude-code"],
  "since_days": 30,
  "project_names": ["数字餐饮"],
  "include_artifact_analysis": true
}
```

响应：

```json
{
  "job_id": "uuid",
  "state": "running",
  "platforms": ["codex", "claude-code"]
}
```

### 11.2 获取发现任务

`GET /api/local/conversations/discovery-task/{job_id}`

返回扫描进度、发现数量、候选产物数量、错误平台和完成时间。

### 11.3 列出最近对话

`GET /api/local/conversations?project=数字餐饮&platform=codex&limit=50&cursor=...`

响应只包含索引与产物计数，不返回完整 turns。

### 11.4 获取对话详情

`GET /api/local/conversations/{id}`

默认返回：

- 索引；
- 项目归属；
- 保存策略；
- 已确认产物；
- 待确认产物；
- 原始内容是否可用；
- Hub 副本状态。

只有 `?include_content=true` 且来源在当前设备可读，或存在用户有权读取的 `HUB_FULL`，才返回完整内容。

### 11.5 确认产物关系

`PATCH /api/local/conversations/{id}/artifacts/{artifact_id}`

```json
{
  "review_status": "confirmed",
  "relationship": "updated",
  "project_name": "数字餐饮"
}
```

### 11.6 保存策略预览

`POST /api/local/conversations/upload-preview`

```json
{
  "conversation_ids": ["uuid-1", "uuid-2"],
  "policy": "HUB_FULL"
}
```

响应包含：

- 将新增、更新、删除的 Hub 路径；
- 消息数与字节数；
- 敏感项提示；
- 产物关系数量；
- 当前策略与目标策略；
- 被阻止的条目及原因。

### 11.7 应用保存策略

`POST /api/local/conversations/upload`

请求必须携带 preview token 或 preview revision，防止预览后来源已变化。

### 11.8 删除 Hub 副本

`DELETE /api/local/conversations/{id}/hub-copy`

只删除 Hub 中的对话索引、关系或完整内容。本机索引是否删除由另一个操作控制。

## 12. 后端实现要求

### 12.1 发现与写入分离

- 扫描器只能写本机索引表；
- Hub 写入只能通过用户确认后的 upload 流程；
- `LOCAL_INDEX_ONLY` 不得调用 FileTree 写入；
- API 返回必须明确 `local_indexed` 与 `hub_uploaded`，不能用统一的 `imported` 混淆；
- Git mirror 不应因为本机索引变化而运行；只有 Hub FileTree 变化才触发既有 Git mirror 流程。

### 12.2 幂等与更新

- 使用 `(platform, source_conversation_id)` 去重；
- source checksum 未变化时不重复解析完整 turns；
- 产物关系重新扫描时保留 user-confirmed 和 rejected 状态；
- 原始会话删除后，记录变为 `missing`，不立即删除本机索引；
- 同一对话标题变化不创建新记录；
- source ID 缺失时使用平台、source path 和开始时间生成稳定指纹，并标记 `synthetic_id=true`。

### 12.3 性能

- 对话列表分页；
- 初次扫描默认最近 30 天，可由用户调整；
- 先读文件 metadata，再按需读内容；
- 完整内容分析放入后台任务；
- 大文件沿用平台现有读取限制；
- UI 不等待所有平台完成，逐个平台显示结果。

### 12.4 权限

- 只在 Tauri/local mode 读取本机 Agent 数据；
- 每个平台首次扫描前显示数据来源和读取范围；
- 不跟随不受信任 symlink；
- 项目根目录沿用本机 tracked roots 授权；
- Hub upload 要求现有写权限和用户确认；
- 团队资产权限不能自动扩展到完整对话。

## 13. 前端规格

### 13.1 第一次连接

每个平台显示：

- 是否检测到；
- 可读取的对话数量预估；
- 最近活动时间；
- 当前保存策略；
- `预览最近对话`；
- `修改保存策略`。

### 13.2 保存策略选择

使用单选：

1. `仅本机索引`：只在这台电脑看最近对话和产物；
2. `上传索引与产物关系`：其他设备可看到对话和产物列表；
3. `上传完整对话与产物关系`：其他设备可查看完整内容。

选择第三项后增加消息数量、预计大小、敏感内容说明和删除方式。

### 13.3 最近对话列表

保持 Figma 结构。每行至少包含：

- 标题；
- 来源平台；
- 最近时间；
- 项目；
- 已确认文档数；
- 已确认 Skill 数；
- 待确认数量；
- 保存策略图标。

### 13.4 展开产物

产物分为：

- 文档；
- 项目 Skill；
- 通用 Skill；
- 决策与经验；
- 其他。

每项显示：

- 文件名；
- 关系类型；
- 原始路径；
- 最近修改；
- 当前可用状态；
- 本机/Hub 状态；
- 证据等级；
- `确认`、`修正`、`移除关系`。

### 13.5 空状态和错误

| 状态 | 文案方向 |
| --- | --- |
| 未检测到工具 | 显示支持范围和重新检测，不诱导创建 Agent 任务 |
| 没有最近对话 | 显示时间范围筛选和手工导入入口 |
| 有对话无产物 | 显示“未发现明确产物”，允许手工关联 |
| 对话源已删除 | 显示本机来源失效和 Hub 副本状态 |
| 平台格式不支持 | 显示版本信息和支持状态，不尝试未知解析 |
| 上传被敏感检查阻止 | 显示具体条目和本机处理建议，不自动删改原文 |

## 14. 迁移与兼容

### 14.1 现有 `/conversations` 数据

- 现有同时包含 `conversation.md` 和 `conversation.json` 的 bundle 迁移标记为 `HUB_FULL`；
- 不删除、不重写现有转录；
- 从现有 metadata 回填本机索引时标记 `import_origin=legacy_hub_archive`；
- 如果当前设备找不到原始 source path，`content_available=false`，Hub 完整内容仍可读；
- 现有平台 `index.json` 保持兼容。

### 14.2 现有会话页面

- `DataConversationsPage` 在第一阶段保留；
- 新项目工作台读取本机 conversation index API；
- `Replay 到另一个 Agent` 不进入新工作台主流程；
- `转为记忆` 保持人工操作，不自动执行；
- 等新工作台验收后，再决定旧页面是保留为高级页还是逐步合并。

### 14.3 导入接口

- `/api/local/platform/import` 继续兼容旧导入；
- 新工作台不得直接调用旧接口导入最近对话；
- 后续可以在旧接口前增加明确策略参数，但不能改变已有调用的存储行为；
- Claude 官方 ZIP 在新页面导入时必须先进入 preview 和策略选择。

## 15. 迭代顺序

复杂度用 `S/M/L` 表示，不代表固定工期。

### 里程碑 0：产品与数据决策（S）

交付：

- 确认三种保存策略；
- 确认团队不共享完整对话；
- 确认 Figma 页面保持不变；
- 确认最近 30 天是否作为首次预览值；
- 确认旧 `/conversations` 数据按 `HUB_FULL` 迁移。

完成标准：本规格中的待确认项有负责人决定。

### 里程碑 1：本机对话索引（L）

范围：Codex、Claude Code。

交付：

- local SQLite migration；
- ConversationDiscoveryAdapter；
- 后台发现任务；
- 列表与详情 API；
- 幂等、source checksum、missing 状态；
- 不写 Hub 的测试。

完成标准：用户可以在断网状态下预览 Codex 和 Claude 最近对话，并确认 Hub FileTree 没有新增路径。

### 里程碑 2：产物关系（L）

交付：

- artifact 表；
- Codex/Claude 结构化工具事件解析；
- A–E 证据等级；
- candidate/confirmed/rejected；
- 项目归属；
- 手工修正 API；
- 文件移动与失效状态。

完成标准：一条测试对话能够显示明确创建的 Markdown、明确修改的 Skill 和只引用的文档，三者关系正确。

### 里程碑 3：Figma 工作台接入（L）

交付：

- 左栏最近对话；
- 中栏对话与产物计数；
- 右栏产物详情；
- 待整理；
- 收纳本次经验；
- 项目/通用 Skill 归属确认；
- loading、empty、missing、unsupported 状态。

完成标准：不进入旧会话页，用户能在 30 秒内从最近对话找到指定 Markdown。

### 里程碑 4：用户控制的 Hub 上传（L）

交付：

- 保存策略继承；
- upload preview；
- `HUB_INDEX` bundle；
- `HUB_FULL` 复用现有规范化转录；
- 升级、降级和删除 Hub 副本；
- 敏感项提示；
- 其他设备读取验证。

完成标准：同一条对话分别以三种策略测试，Hub 中实际内容与策略完全一致。

### 里程碑 5：Cursor 调研与适配（M/L）

交付：

- 官方能力和版本矩阵；
- 合法可读数据源；
- fixtures；
- 解析器；
- 不支持版本提示；
- 与 Codex、Claude 相同的索引与产物接口。

完成标准：只对已验证版本显示“可导入最近对话”。

### 里程碑 6：恢复与质量（M）

交付：

- 现有 Hub conversation 迁移；
- 产物路径修复；
- 扫描性能统计；
- 错误恢复；
- 多设备回归；
- 使用指标。

完成标准：升级旧用户数据后不丢失会话和转录，降级策略可以删除 Hub 完整内容。

## 16. 验收场景

### AC-01 本机索引不上传

```text
Given 用户选择 LOCAL_INDEX_ONLY
When Vola 扫描 Codex 最近对话
Then 本机索引可以看到对话和产物
And Hub /conversations 不新增文件
And Git mirror 不运行
```

### AC-02 只上传索引

```text
Given 用户选择 HUB_INDEX
When 用户确认上传预览
Then Hub 保存 index.json 和 artifacts.json
And 不保存 conversation.md
And 不保存包含 turns 的 conversation.json
```

### AC-03 上传完整对话

```text
Given 用户选择 HUB_FULL
When 敏感检查通过且用户确认
Then Hub 保存完整规范化 JSON、Markdown 转录和产物关系
And 另一台已授权设备可以读取
```

### AC-04 降级删除内容

```text
Given 对话当前是 HUB_FULL
When 用户预览并确认改为 HUB_INDEX
Then Hub 删除完整 turns 和转录
And 保留索引与产物关系
And 页面不再显示完整内容可用
```

### AC-05 人工确认优先

```text
Given 用户已把候选关系改为 rejected
When Vola 重新扫描同一来源
Then 该关系保持 rejected
And 不再次进入已确认产物数量
```

### AC-06 只引用不算产出

```text
Given 对话文本提到 production-sql-runbook.md
And 没有文件写入或修改证据
When Vola 分析产物
Then 关系是 referenced candidate
And 不显示为已产生文档
```

### AC-07 Vola 不执行任务

```text
Given 用户打开最近对话详情
Then 页面没有聊天输入框
And 没有继续任务或新建 Agent 任务按钮
And API 没有消息发送或任务执行端点
```

### AC-08 Cursor 未验证版本

```text
Given 当前 Cursor 版本没有已验证解析器
When 用户打开平台连接页
Then 页面显示暂不支持该版本
And Vola 不扫描未知数据库、缓存或内部文件
```

## 17. 测试清单

### 后端单元测试

- Codex 对话去重；
- Claude 对话与 subagent 层级；
- source checksum 未变化跳过全文解析；
- A/B 证据自动 confirmed；
- C/D 证据保持 candidate；
- 人工 rejected 不被覆盖；
- tracked root 项目归属；
- synthetic ID 稳定；
- 16 MiB 限制；
- 不跟随不受信任 symlink；
- 三种保存策略写入路径；
- `HUB_FULL → HUB_INDEX` 删除完整内容；
- Hub preview revision 变化阻止写入；
- legacy bundle 迁移。

### API 测试

- 本机模式限制；
- 未授权返回 401/403；
- 分页与 cursor；
- include_content 权限；
- upload preview 与 apply 一致；
- 单条策略覆盖；
- 删除 Hub 副本但保留本机索引；
- 平台部分失败不隐藏其他平台结果。

### 前端测试

- Figma 三栏布局；
- 最近对话筛选；
- 展开产物；
- candidate 确认和拒绝；
- 保存策略选择；
- 上传预览；
- 降级删除确认；
- 原路径失效；
- 空状态；
- Cursor 未支持状态；
- 900×600 最小窗口不遮挡主操作。

### 人工验收

- 用一个真实 Codex 项目生成 2 份 Markdown 和 1 个 Skill；
- 用一个真实 Claude Code 项目修改 1 份 Markdown，并引用另一份文档；
- 检查 Figma 工作台中的数量和关系；
- 分别使用三种保存策略；
- 在第二台电脑检查 `HUB_INDEX` 与 `HUB_FULL` 差异；
- 删除原始会话文件后检查 missing 状态；
- 降级并确认 Hub 完整转录已删除。

## 18. 指标

只记录产品行为，不记录用户对话正文。

| 指标 | 说明 |
| --- | --- |
| `conversation_discovery_success_rate` | 各平台发现成功率 |
| `conversation_to_artifact_open_rate` | 用户从对话打开产物的比例 |
| `artifact_confirmation_rate` | candidate 被确认或拒绝的比例 |
| `artifact_reuse_30d` | 产物 30 天内再次被查询或复制的比例 |
| `storage_policy_distribution` | 三种策略选择分布 |
| `hub_full_downgrade_rate` | 完整对话降级比例 |
| `time_to_find_artifact` | 从进入项目到打开目标产物的时间 |
| `project_assignment_correction_rate` | 用户修正项目归属的比例 |

禁止采集：

- 消息正文；
- 文件正文；
- 完整本机路径；
- prompt 内容；
- Token、密码、cookie 或 Vault 值。

## 19. 风险与处理

| 风险 | 处理方式 |
| --- | --- |
| Agent 本机格式变化 | 平台适配器版本化；fixtures 覆盖；未知版本停止解析 |
| tool args 被截断 | 降低证据等级，不猜路径 |
| 对话包含敏感信息 | 上传预览、敏感检查、用户确认、可降级删除 |
| 文件移动导致关系失效 | checksum 候选 + 人工确认，不自动改来源 |
| 同名文件误关联 | 使用绝对来源、project root、checksum 和工具证据组合 |
| 扫描大量历史变慢 | 最近时间窗口、分页、metadata-first、后台任务 |
| Hub 索引与本机来源不一致 | 分别显示来源可用性和 Hub 策略，不显示统一“已同步” |
| 用户误以为可以继续任务 | 页面无聊天输入和继续按钮；文案统一写“查看产物” |
| 完整对话删除不彻底 | 降级验收检查 FileTree、对象存储、Git mirror 和设备副本 |

## 20. 发布门槛

以下条件全部满足后，最近对话入口才可以替代旧会话页成为默认入口：

1. Codex 和 Claude Code 本机索引通过真实数据验收；
2. `LOCAL_INDEX_ONLY` 有自动测试证明不会写 Hub；
3. 对话产物关系支持人工确认和拒绝；
4. 三种保存策略与实际 Hub 文件一致；
5. 完整对话降级可以删除 Hub 内容；
6. 新工作台没有任务执行或续接入口；
7. 旧会话数据完成兼容验证；
8. Figma 布局在 `1280×820` 和 `900×600` 可用；
9. Cursor 未验证版本不会被显示成已支持；
10. 第二台设备能正确区分索引和完整内容。

## 21. 本次需要确认的产品决定

以下决定不阻止阅读本规格，但开始里程碑 1 前需要确认：

1. 第一次预览是否默认显示最近 30 天；
2. 是否允许用户把 `HUB_FULL` 作为平台默认，还是必须逐项目确认；
3. 完整对话是否长期只支持 `我的设备`，不支持团队；
4. `最近任务` 是否保留当前名称，还是后续只改成 `最近对话`；
5. 产物关系中的 `created/updated/generated/referenced` 是否全部对用户可见；
6. 旧页面的 `Replay 到另一个 Agent` 是否保留为高级操作；
7. Hub 完整对话的保留期限是否永久，还是允许 30/90/365 天自动过期。

## 22. 推荐决定

为保持 Figma 页面和 Vola 定位，建议采用：

- 首次预览最近 30 天，可切换 7/90/全部；
- 平台默认状态为 `ASK`，用户一次选择后可按项目或单条覆盖；
- `HUB_FULL` MVP 只支持个人 `我的设备`；
- Figma 中保留 `最近任务` 和 `任务对话`，帮助文案解释它们是 Agent 最近对话；
- 关系类型全部可见，但默认只展开已确认产物；
- `Replay 到另一个 Agent` 不进入新工作台；
- 完整对话默认永久保存，用户可以随时降级或删除；自动过期作为后续设置。

这些建议不改变核心定位，也不要求修改已经确认的 Figma 页面布局。

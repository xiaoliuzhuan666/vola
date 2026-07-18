# Vola 私有 Agent 资产多端方案

更新日期：2026-07-12

## 要解决的问题

用户在多台电脑和多个项目中积累了 Markdown、Skill、MCP、Prompt 和 Memory。这些内容经常包含个人经验、客户资料、本机路径或运行配置，不适合提交到项目 Git，也不应该为了使用 AI 而全部上传到普通知识库。

Vola 要提供的结果是：

> 不适合进入 Git 的私有 Agent 资料，在多台电脑上持续可用、来源明确、可以恢复，并能安全交给本地 Agent。

## 2026-07-13 范围决定

- Vola 继续管理 Markdown 的原始来源、Hub portable copy、同步范围、checksum、读取策略和设备状态。
- Basic Memory 是用户可选采用的外部长期记忆产品，不是 Vola 的必需依赖，也不要求当前项目与其对接。
- 暂停开发通用知识图谱、自动记忆和复杂语义搜索；SQLite FTS、来源引用和片段读取继续服务 Markdown 资产使用。
- 用户需要高级长期记忆时可以单独安装 Basic Memory。后续可选连接只考虑项目目录识别、MCP 上下文交付和 Markdown 导入 / 导出。
- 同一批 Markdown 只能由一个系统负责同步。使用 Basic Memory Cloud 同步时，Vola 只记录引用和可用状态；使用 Vola Hub 同步时，不得再让 Basic Memory Cloud 写同一目录。

## 市场与开源项目观察

本表基于仓库内 2026-06-17 至 2026-07-03 的研究记录，并结合 2026-07-12 对 Basic Memory、cc-switch、SkillHub Desktop、Syncthing、chezmoi 和 ToolHive 官方资料的重新核对。详细自研 / 集成判断见 `docs/agent-data-hub-competitor-research.zh-CN.md`。

| 产品或项目 | 解决的问题 | 与 Vola 的重叠 | Vola 仍有空间的部分 |
| --- | --- | --- | --- |
| Basic Memory | 本地 Markdown、知识图谱、语义搜索、MCP、Cloud / Teams 多端同步和共享 | 本地优先、Agent memory、Codex 等客户端接入、跨设备和团队知识 | 用户可独立选用；Vola 不依赖它，继续聚焦私有 Skill、通用 MCP 设备凭证、来源链和跨资产统一设备台账 |
| Pieces for Developers | 本地开发上下文、长期记忆、AI 辅助 | 本地上下文和跨工作流使用 | 不是面向 Markdown、Skill、MCP 的可审查资产台账 |
| cc-switch | 多 AI 工具配置、provider、MCP、Skill 和云同步 | 多工具管理、MCP/Skill 配置 | 重心是 provider 与工具配置，不是项目私有资料和来源链 |
| SkillHub Desktop | Skill 发现、安装、集合和多工具使用 | Skill 安装与同步 | 公开目录优先，不负责私有项目资料和 MCP 本机边界 |
| Obsidian Sync | Markdown vault 的端到端同步和版本历史 | 私有 Markdown 多端使用 | 不理解 Agent Skill、MCP、目标工具安装和来源策略 |
| Syncthing | 设备间点对点文件同步 | 不依赖 Git 的多端文件复制 | 不理解资产类型、来源、凭证、Agent 安装和审查流程 |
| AnythingLLM Desktop | 本地文档 RAG、Agent 和模型接入 | 本地资料检索和 Agent 使用 | 重点是聊天/RAG workspace，不是跨工具资产管理 |
| Tolaria | 文件优先的 Markdown knowledge workspace | 文件树、索引、来源优先 | 不负责多 Agent Skill/MCP 分发和设备恢复 |
| Raycast Teams | 可复用命令、Snippet、Quicklink 的团队共享 | 可安装资产和团队复用 | 不管理项目 Markdown、MCP 安全配置和本地 Agent 目录 |

已有产品分别覆盖了文件同步、本地知识库、Skill 市场、MCP 管理或 Agent memory，但很少把下面四件事放在同一条产品流程里：

1. 私有资料不进入项目 Git。
2. 原始来源和 Hub portable copy 同时存在。
3. Skill、MCP 和 Markdown 使用同一套设备可用性表达。
4. 资产到达设备后，再按 Codex、Claude Code 等工具的安全规则安装或绑定。

## 是否值得继续开发

判断：适合继续开发，但必须缩小叙事范围。

值得继续的理由：

- 仓库已经有 Hub 文件树、bundle sync、云账号、备份恢复、Skill bundle、Agent 分配、本地安装、MCP 安全写入和项目 Markdown portable copy，不是从零开始。
- 用户问题真实且持续存在，Git、网盘、知识库和公开 Skill 市场都只能解决其中一部分。
- Vola 的差异不在“支持多少 AI”，而在“私有 Agent 资产如何离开项目 Git 后仍可追溯、恢复和使用”。

继续开发的条件：

- 不扩展成聊天客户端、provider manager、公开市场或企业治理后台。
- 多端同步、来源链、设备状态和安全恢复是当前主线；通用知识图谱、自动记忆和复杂语义搜索暂停。
- MCP 定义与凭证分离；任何页面都不能把“已经同步定义”写成“已经可以连接”。
- GitHub Backup 继续作为可选备份，不作为普通用户的默认同步流程。

## 产品主流程

1. **添加**：选择项目目录、Markdown、Skill 或 MCP。
2. **分级**：选择 `仅本机`、`我的设备` 或 `团队共享`。
3. **资产化**：保留原文，生成 portable copy、checksum 和来源 metadata。
4. **同步**：通过 Vola Hub 传递 portable copy，不依赖项目 Git。
5. **恢复**：新设备预览 Hub 资产差异，确认新增、更新、删除和跳过项后写入本机，再重新绑定原项目、安装 Skill、配置 MCP 路径和凭证。
6. **使用**：优先读原文，缺少原文时读 Hub 副本；复制路径或 prompt 给本地 Agent。
7. **沉淀**：人工确认 Agent 结果，再更新项目资料、Skill、MCP 或 Memory。

## 产品载体

- Tauri 桌面应用是个人用户的主产品，负责本机目录、原文、Agent 安装目录、MCP 设备配置和设备身份。
- React Web 代码是桌面端共用界面，也可用于开发调试和托管 Hub 管理；浏览器不是本地资产流程的最终验收环境。
- 桌面布局按默认窗口 `1280×820` 设计，并在最小窗口 `900×600` 保持主要操作可用。
- 桌面端关闭主窗口后隐藏到系统托盘，Go 本地服务继续运行；用户从托盘重新打开或明确退出。
- 桌面 sidecar 可以在托盘驻留期间定时检查 Hub 差异，并把待确认数量写入本机状态；用户可开启“登录系统时启动”，Vola 会带 `--hidden` 参数进入托盘。恢复写入始终由用户确认；上传可手动执行，也可在共同基线证明只有本机变化时按用户开关自动执行。

## 页面信息架构：设备台账

主导航：

- 总览
- 资料
- Skills
- MCP
- 设备
- 团队
- 设置

总览与资料页使用列表和详情分栏：

- 列表字段：名称、类型、范围、当前设备、其他设备、来源。
- 详情来源链：原始文件 -> Hub portable copy -> 当前设备读取位置 -> Agent 安装位置。
- 设备状态：原文可用、Hub 副本、已安装、待安装、缺少路径、缺少凭证、同步失败。
- 同步范围：仅本机、我的设备、团队共享。
- 主要操作：打开来源、复制路径、同步到设备、交给 Agent。

首页不再使用统计卡片墙，也不把搜索放在唯一主入口。用户打开 Vola 时，首先看到哪些资产可以使用、哪些需要处理。

当前已有逐资产设备回执：成功上传或获取后，设备写入只包含资产 ID、类型、checksum 和到达状态的 manifest。文档回执表示 portable copy 存在，Skill 回执表示 Hub bundle 存在，MCP 回执只表示 portable definition 存在。它们都不等同于 Skill 已安装到 Agent 或 MCP 已完成路径与凭证配置。

没有回执时，“其他设备”列只显示 `可供 N 台设备获取`、`Hub 可恢复`、`需逐台配置` 或 `不跨设备`。其他设备完成下一次同步后，页面按 checksum 显示 `N 台版本一致`、`N 台版本待更新`、`N 台定义一致`、`N 台定义不同` 或 `N 台有历史回执`。

## 技术方案

### 1. 统一资产描述

建议所有可移植资产逐步收敛到下面的 metadata：

```json
{
  "asset_id": "stable-id",
  "asset_type": "document | skill | mcp | memory | prompt | playbook",
  "source_of_truth": "local_project | vola_hub",
  "source_device_id": "device-id",
  "original_path": "/absolute/path/on/source-device",
  "hub_path": "/projects/private-doc-library/...",
  "sync_scope": "local_only | personal_devices | team",
  "sync_channel": "vola-cloud",
  "exclude_from_git": true,
  "portable_copy": true,
  "portable_read_policy": "prefer_original_then_hub",
  "checksum": "sha256",
  "secret_policy": "none | device_local"
}
```

### 2. 设备记录

每台桌面端生成稳定 `device_id`，记录设备名称、平台、App 版本、最近活动、最近上传和最近获取时间。设备记录本身不包含 Token、路径凭证或系统隐私信息。

设备记录作为 Vola portable document 保存，并随现有 bundle transport 合并到 Hub。这样不需要复用仓库里历史的智能硬件 `devices` 表，也不会混淆两个领域。

每台设备同时维护 `/projects/private-doc-library/.vola/device-assets/<device_id>.json`：

- 只记录资产 ID、资产类型、checksum、到达状态和生成时间。
- 不记录原始绝对路径、MCP 凭证值、Token、密码或 Agent 配置正文。
- 上传成功后记录本机发送的 portable 资产；获取成功后记录当前设备实际收到的 portable 资产。
- 旧设备 manifest 通过后续 bundle 同步传播，因此状态是最终一致，不是实时在线状态。

### 3. Markdown

- 原始文件继续由项目管理。
- portable copy 保存到 `/projects/private-doc-library`。
- portable copy metadata 记录稳定 `source_device_id`、设备名称、原始绝对路径、SHA-256 和 `checksum`，来源链不只依赖可变的主机名。
- 当前设备读取顺序：原文 -> Hub 副本。
- 其他设备没有原项目时只读 Hub 副本；重新绑定必须由用户确认。

### 4. Skill

- Hub 保存完整 bundle、manifest、脚本、依赖和资源。
- Codex 和 Claude Code 使用现有 managed marker 安装。
- 同名非 Vola 管理目录保持冲突状态，不覆盖。
- 设备台账显示每个 Agent 的安装状态和目标路径。

### 5. MCP

- `/settings/mcp-servers.json` 是当前设备运行配置，只保存环境变量名称和 Vault scope 引用，不保存凭证明文，并标记为 `local_only` 与 `exclude_from_git`。
- `GET /api/local/mcp/servers` 只返回环境变量名称、`credential_keys` 和 `ready_on_device`，不返回 Vault scope 或凭证值；读取旧明文配置时会自动迁移到设备 Vault，页面可用状态与 Gateway 使用同一套确定性 scope 校验。
- `PUT /api/local/mcp/servers` 将新凭证写入加密 Vault。编辑时提交空值表示保留原凭证，删除环境变量整行表示删除对应 Vault 记录。
- MCP Gateway 启动或刷新服务前按确定性 scope 从 Vault 解析凭证；scope 不匹配、凭证缺失或路径仍是占位符时自动禁用该服务，不读取任意 Vault 条目。
- 手动上传和后台比较都会先执行相同的迁移与 metadata 检查，避免旧明文配置在用户尚未打开 MCP 页面时进入同步 bundle。
- 同步前生成脱敏 portable definition：保留可移植的 command、args 模板和 env key，去掉 env value；绝对路径和用户目录路径替换成 `VOLA_MCP_*` 设备绑定占位符。
- 其他设备恢复定义后进入 `等待路径绑定` 或 `等待凭证`。
- 本机配置更新继续使用 `platforms.SafeUpdateMcpConfig`，不能直接无锁写目标 Agent 配置。

### 6. 同步与恢复

- 现阶段复用 Bundle Sync 的 merge transport，覆盖 profile、memory、skills 和 portable documents。
- 云端上传前读取 `/projects/private-doc-library/.vola/asset-policies.json`；标记为 `local_only` 的文档、Skill 和 MCP 定义不会进入 bundle，并在过滤后重新计算 bundle 统计。
- `/settings/mcp-servers.json` 无条件从上传和恢复 bundle 中移除，即使旧版本文件没有 `local_only` metadata，也不能进入 Hub 或从 Hub 覆盖设备配置。
- `local_only` metadata 只有位于 `/projects/private-doc-library/` 且不属于 `.vola` 控制区的文档才能生成云端删除命令；MCP 运行配置和 tracked roots 只过滤，不进入 `deleted_documents`。
- 对曾经进入 Hub、后来改为 `local_only` 的文档和 Skill，上传 bundle 同时携带 `deleted_documents` 与 `deleted_skills`。服务端只允许删除私有文档库路径和合法 Skill 名称，并拒绝删除 `.vola` 控制文件。
- 显式删除是桌面上传到 Hub 的单次命令，Hub export 不应返回；桌面获取如果收到 `deleted_documents` 或 `deleted_skills` 会拒绝导入，不允许云端响应删除本机资产。
- 从 Hub 获取 bundle 时同时读取当前设备策略和 bundle 内策略；任一侧标记为 `local_only` 的文档、Skill 和 MCP 历史副本都会在导入前移除，本机策略不会被较旧的云端策略改回可同步。
- 获取结果返回被策略阻止的文档、Skill 和 MCP 数量，桌面页面会明确显示本次未导入的历史副本。
- 从 Hub 恢复采用两阶段操作：`POST /api/local/cloud/pull/preview` 只读取并比较本机状态，显示新增、更新、删除、不变和冲突数量；用户确认后，`POST /api/local/cloud/pull` 必须携带本次预览指纹才允许导入。
- 预览指纹覆盖策略过滤后的实际 Bundle 内容，不包含每次导出都会变化的 `created_at`。确认时云端内容或本机同步策略发生变化，桌面端会拒绝导入并要求重新预览。
- Bundle 预览覆盖 Profile、Memory、Skills 和 private document library；显式删除也会出现在预览结果中。`.vola` 控制文件不会被 mirror 删除。
- 每次人工确认上传或恢复后保存共同内容基线。后台比较本机、Hub 与基线，区分 `local_changed`、`cloud_changed`、`both_changed` 和 `unclassified`。
- 用户可开启安全自动上传；只有 Hub 指纹仍等于基线、且只有本机指纹变化时才上传。首次差异、Hub 变化和双方变化都保持待确认。
- 自动上传使用云端条件 import：export revision 与写入前 revision 不一致时返回 409，并改为双方变化待确认，不会退回无条件上传。
- 基线指纹排除设备心跳、设备 manifest、导出时间、MCP `generated_at` 和一次性删除命令，保留用户文档、Profile、Memory、Skill、同步策略与 MCP portable definition。
- Memory 当前仍沿用现有 bundle 级整体同步，页面不得把它显示成已经支持单项 `local_only`；细粒度 Memory policy 需要等稳定资产 ID 后再实现。
- 云同步与 Git mirror 分离；`exclude_from_git=true` 的 portable document 不进入 Git mirror，MCP runtime 和 tracked roots 还受路径级禁止规则保护。若旧版本曾把这些路径提交到 Git，备份页会列出历史路径并提示轮换凭证与人工处理历史；Vola 不自动改写用户仓库历史。
- 恢复优先级：原路径 -> Hub portable copy -> 外部备份。
- 同步冲突未具备可靠三方合并前，不做无提示的后台覆盖。页面显示变化和待确认状态。

### 7. Agent 使用边界

- 交给 Agent 的文档 Prompt 包含实际读取路径、原始来源、Hub 路径、来源设备、checksum 和当前读取模式，并要求引用实际读取来源。
- Vola Desktop MCP 提供 `search_local_context` 和 `read_local_context_snippets`：只搜索当前设备已授权的持久 FTS，只读取搜索索引中的 Markdown，并返回原路径、行号、截断状态、source mode、读取内容 SHA-256 与校验范围；托管 MCP 不暴露这两项工具。
- tracked roots、暂停状态和排除规则是设备授权，不作为 portable 资产同步。授权修改后旧 FTS 和旧任务缓存失效，避免被移除的目录继续通过 MCP 读取。
- MCP 只暴露已在当前设备配置完成的连接。
- MCP 仍处于路径或凭证待配置状态时，桌面的“交给 Agent”入口不可用。
- 写回项目文件、安装 Skill、启用 MCP、共享团队资料都需要明确动作或已有受控规则。

## 本次实施范围

- 更新核心定位和主流程文档。
- 增加本机设备身份和 portable device record。
- 云同步前生成不含凭证值的 MCP portable definition。
- 新增设备台账式总览、资料和设备页面。
- 重设桌面端导航、颜色、间距、列表、详情面板和状态样式。
- 保留现有 Skill、MCP、项目文档和团队能力，并纳入新的页面结构。
- Tauri 产品名统一为 Vola，窗口使用 `1280×820` 默认尺寸和 `900×600` 最小尺寸。
- 增加系统托盘、关闭窗口后隐藏、托盘恢复窗口和明确退出应用的桌面行为。

## 当前实施状态

| 项目 | 状态 | 说明 |
| --- | --- | --- |
| 核心定位、竞品判断和技术方案 | 已写入文档 | 以私有 Agent 资产多端使用为主线 |
| 设备身份和设备记录 API | 已写入代码 | 记录不包含 Token、密码和 MCP 凭证 |
| 逐资产设备 manifest | 已写入代码 | 记录 checksum 和到达状态，不含路径与凭证 |
| Markdown 稳定来源标识 | 已写入代码 | 保存来源设备 ID、原路径和 SHA-256 checksum |
| Markdown / Skill / MCP `local_only` 上传过滤 | 已写入代码 | 上传 bundle 前过滤并重新计算统计 |
| `local_only` 历史副本拉取保护 | 已写入代码 | 合并本机与云端策略，导入前过滤并返回数量 |
| `local_only` 云端旧副本清理 | 已写入代码 | merge bundle 支持受限显式删除文档和 Skill |
| Hub 恢复预览与确认 | 已写入代码 | 桌面端显示 create/update/delete/skip/conflict，确认时校验 Bundle 指纹 |
| MCP portable definition | 已写入代码 | 环境变量值移除，本机路径替换为占位符 |
| MCP 设备凭证 Vault | 已写入代码 | 凭证加密存储，运行配置只保留受约束引用，页面不回显；旧明文配置在页面读取或云同步前迁移 |
| Git mirror 历史设备配置告警 | 已写入代码 | 当前工作区强制排除；旧提交命中时列出路径，提示轮换凭证和人工处理历史 |
| 设备台账式总览、资料、设备页 | 已写入代码 | 列表、来源链、同步范围和待配置状态 |
| Skills 与 MCP 页面重排 | 已写入代码 | 资产与 portable 定义优先，安装状态后置 |
| 主资料页上下文包 | 已写入代码 | 台账可选 1-5 项，预览实际读取路径、来源设备、checksum、同步范围和设备状态后复制给 Agent |
| Tauri 托盘和关闭隐藏 | 已写入代码 | 本次按用户要求未编译和运行验证 |
| 托盘后台差异检查 | 已写入代码 | 可设置 5/15/30/60 分钟，发现变化后进入恢复预览，不自动覆盖 |
| 登录系统时隐藏启动 | 已写入代码 | Tauri autostart plugin，桌面开关由用户控制 |
| 共同基线与安全自动上传 | 已写入代码 | 仅 `local_changed` 且 Hub 未变化时执行，首次差异和双方变化不自动写入 |
| 自动恢复、内容级三方合并、系统 Keychain、设备撤销 | 未实现 | Keychain 指 Vault 主密钥保护；MCP 凭证已经进入设备加密 Vault |

## 后续技术任务

以下能力仍需要独立迭代和真实多电脑环境验证：

- 文档内容级三方合并；当前共同基线只负责方向判断，`both_changed` 仍交给用户处理。
- 持久 tombstone：显式删除可以清理更新后 Hub 服务中的旧副本，但删除事件不会作为独立历史永久传播；离线设备已有旧文件仍依赖同步策略阻止使用。
- 自动恢复；当前 Hub 变化仍必须查看预览并人工确认，后台不会写入本机。
- 更细的网络状态判断；当前连续失败已经按用户间隔指数退避并封顶 6 小时，错误会记录到设备状态。
- 使用系统 Keychain / Credential Manager 保护设备 Vault 主密钥；当前 MCP secret 已由 Vault 加密，但主密钥仍沿用现有本机配置方式。
- 设备撤销、远程清除本机安装副本和设备可信状态。
- Agent 安装回执：现有 manifest 只确认 Hub 副本或定义到达；Skill 安装路径、managed marker 和 MCP 配置完成状态仍需独立回执。
- PDF、epub、docx 和邮件解析。
- SQLite FTS 之外的自然语言检索与混合排序。

## 验收标准

- 首页能看到资产来源、同步范围和设备状态。
- 从 Hub 获取前能看到恢复影响；未经预览确认不能写入本机，预览后数据变化必须重新确认。
- 项目 Markdown 能明确区分原文与 Hub 副本。
- 项目 Markdown 详情能显示来源设备和 SHA-256 checksum，交给 Agent 的路径来自当前实际读取模式。
- MCP portable definition 不包含凭证值、绝对路径或用户目录路径。
- MCP 设备运行配置不包含凭证明文，只保存由 server ID 与 env key 确定生成的 Vault scope；读取 API 不返回 scope 或原值。
- 旧明文 MCP 配置在页面读取或云同步前迁移；设备配置路径不进入 Hub、Hub 恢复或 Git mirror。
- Gateway 只在当前设备凭证和路径均已配置时启用服务，任意 Vault scope 引用不能被解析为 MCP 凭证。
- 标记为 `仅本机` 的 Markdown、Skill 和 MCP 不进入云端上传 bundle。
- 云端存在旧副本时，获取操作不会覆盖或重新导入本机标记为 `仅本机` 的资产，并显示跳过数量。
- 资产从“我的设备”改成“仅本机”后，下一次上传包含受限删除清单，Hub 端旧文档或 Skill 被删除；`.vola` 控制文件不能通过该清单删除。
- 另一台设备缺少路径或凭证时显示待配置，不显示可用。
- 只有存在设备 manifest 且 checksum 一致时才显示其他设备版本一致；MCP manifest 只比较 portable definition，不代表连接可用。
- Skill 安装仍遵守 managed marker 和同名目录保护。
- 私有 portable documents 默认不进入 Git mirror。
- MCP runtime 或 tracked roots 曾进入 Git 历史时，备份页列出具体路径；当前工作区不再保留文件，历史不会被自动改写。
- 页面使用列表和详情分栏，不回到卡片墙和营销式布局。
- 主资料页可以勾选最多 5 项，未配置 MCP 不能加入；上下文包复制前能看到实际读取路径、来源、checksum、同步范围和设备状态。

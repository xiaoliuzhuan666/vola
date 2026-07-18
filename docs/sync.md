# Bundle Sync 指南

Vola 现在有两条并行通道：

- MCP：适合小而智能的在线操作
- Bundle Sync：适合迁移、备份、恢复、大体积 skill 和二进制资源

Bundle Sync 支持两种文件格式：

| 格式 | 何时使用 | 特点 |
| --- | --- | --- |
| `.ndrv` | 小体积、调试、想直接看 JSON 内容 | 结构直观，便于 review 和脚本处理 |
| `.ndrvz` | 大 bundle、二进制、需要 session/resume | zip 容器，支持 archive session 上传 |

## Token 与权限

推荐在 Web 管理后台的“数据同步”页面生成短命 Sync Token。

- 默认 TTL：30 分钟
- 可选 TTL：1 小时、2 小时
- `read:bundle`：允许导出 bundle、读取 sync history
- `write:bundle`：允许 preview、JSON import、archive session upload/commit
- `both`：同时拥有上面两组能力

建议：

- 只做导出时用 `pull`
- 只做导入时用 `push`
- 做 round-trip 验收时用 `both`

## CLI 配置与登录

`neu` 现在支持统一的本地 / hosted target 配置。默认 target 是 `local`；登录一次 hosted profile 后，根命令和 `sync` 的常用子命令都会默认跟随当前 target，不需要每次重复传 `--token` 和 `--api-base`。

默认配置文件位置：

- macOS：`~/.config/vola/config.json`
- Linux：`$XDG_CONFIG_HOME/vola/config.json`
- Linux（无 XDG 时）：`~/.config/vola/config.json`

配置里会保存：

- `current_target`
- `current_profile`（兼容旧版本字段）
- `profiles.<name>.api_base`
- `profiles.<name>.token`
- `profiles.<name>.refresh_token`
- `profiles.<name>.expires_at`
- `profiles.<name>.scopes`
- `profiles.<name>.auth_mode`
- `local.git_mirror_path`（首次初始化本地 Git Mirror 时优先使用的默认目录）

例如：

```json
{
  "current_target": "local",
  "local": {
    "git_mirror_path": "~/vola/git-mirror"
  }
}
```

参数优先级：

1. CLI 显式参数
2. 环境变量
3. 当前 target / profile 配置
4. 内建默认值

相关环境变量：

- `VOLA_SYNC_CONFIG`
- `VOLA_SYNC_PROFILE`
- `VOLA_SYNC_API_BASE` 或 `VOLA_API_BASE`
- `VOLA_SYNC_TOKEN` 或 `VOLA_TOKEN`

首次登录 hosted 推荐直接走浏览器：

```bash
neu login
neu profiles
neu whoami
```

也支持手工粘贴 token：

```bash
neu login \
  --profile <profile-name> \
  --api-base <hub-url> \
  --token ndt_xxx
```

多 profile / target 切换：

```bash
neu use official
neu use local
neu logout --profile official
```

如果你已经拿到了一个短效 sync token，也可以直接用顶层 `login` 手工写入 profile：

```bash
neu login --profile prod --api-base <hub-url> --token ndt_xxx
```

## `merge` 与 `mirror`

- `merge`：只 upsert bundle 里出现的数据，不删除现有额外文件
- `mirror`：只会清理 bundle 中声明的 skill 里未出现的额外文件，不会全局删除其他 skill

推荐默认使用 `merge`。只有在你明确要把某个 skill 的 Hub 状态“对齐到 bundle”时，才使用 `mirror`，并且先做 `preview`。

`merge` JSON bundle 也支持受限的显式删除字段：

```json
{
  "deleted_skills": ["private-old"],
  "deleted_documents": ["/projects/private-doc-library/old.md"]
}
```

- 只接受合法 Skill 名称和 `/projects/private-doc-library/` 下的文档。
- `.vola` 控制文件不能通过显式删除清单删除。
- 同一 bundle 不能同时写入和删除同一 Skill 或文档。
- `write:bundle` 本来就允许 mirror 删除；显式删除不增加新的权限范围。
- 当前显式删除用于桌面端把资产从“我的设备”改成“仅本机”后清理 Hub 旧副本，不等于持久 tombstone 协议。
- 显式删除是 import 命令，不应出现在 Hub export；桌面端会拒绝包含这些字段的云端导出 bundle。

桌面端从 Hub 恢复采用两阶段操作：

- `POST /api/local/cloud/pull/preview` 比较策略过滤后的云端 bundle 与本机 Hub，只返回新增、更新、删除、不变、冲突和策略跳过数量，不写入数据。
- `POST /api/local/cloud/pull` 必须传入 `confirmed: true` 和预览返回的 `expected_fingerprint`。
- 指纹不包含每次导出都会变化的 `created_at`。云端内容或本机同步策略在确认前发生变化时，导入会被拒绝并要求重新预览。
- 预览包含 private document library 和显式删除项；mirror 模式保留 `.vola` 控制文件。

桌面端后台检查：

- `GET /api/local/cloud/background` 返回开关、间隔、最近检查、下次检查、错误和待确认摘要。
- `PUT /api/local/cloud/background` 设置是否启用、是否允许安全自动上传，以及 5 到 1440 分钟的检查间隔。
- `POST /api/local/cloud/background/check` 立即执行一次只读差异检查。
- 设置和状态保存在本机 `config.json`，不进入 Hub 和项目 Git。
- Tauri 主窗口隐藏后 Go sidecar 继续检查；明确退出应用后检查停止。
- 用户可通过设备台账开启“登录系统时启动”。正式 `src-tauri/` 使用 Tauri autostart plugin 注册，启动参数为 `--hidden`，不会主动弹出主窗口。
- 人工确认上传或恢复会保存共同内容基线。后台比较本机、Hub 和基线：`local_changed` 表示只有本机变化，`cloud_changed` 表示只有 Hub 变化，`both_changed` 表示双方变化，`unclassified` 表示尚未建立基线。
- 安全自动上传必须由用户单独开启，并且只在 `local_changed` 时执行。`cloud_changed`、`both_changed` 和 `unclassified` 不调用 push；后台永远不自动调用 pull。
- 自动上传使用 `/agent/import/bundle/conditional` 并携带 export 返回的 `X-Vola-Bundle-Revision`。云端在互斥区内重新计算 revision；不一致返回 409，桌面改为 `both_changed`，不会退回普通 import。
- 基线指纹排除设备心跳、设备 manifest、导出时间、MCP `generated_at` 和一次性删除命令，避免运行状态被当成用户资产变化。
- 后台检查连续失败时按检查间隔执行指数退避，最长 6 小时；成功后恢复用户选择的固定间隔。

MCP 设备凭证不属于同步内容：

- `/settings/mcp-servers.json` 标记为 `local_only` 和 `exclude_from_git`，只保存环境变量名称与 Vault scope 引用。
- Bundle 上传和恢复还会按路径硬性排除 `/settings/mcp-servers.json`，用于阻止旧版本中 metadata 不完整的历史设备配置。
- Git mirror 同样按路径禁止 `/settings/mcp-servers.json`，不依赖旧文件是否已经带上 `exclude_from_git`。
- 本机目录授权文件 `tracked-roots.json` / `tracked-roots.md` 也按路径从 Bundle 和 Git mirror 排除。它们描述当前设备可以读取的绝对路径，不允许跨设备恢复。
- Git mirror 同步和配置读取会检查这些设备路径是否曾进入历史提交；命中时备份页列出具体路径，提示轮换相关凭证并由仓库管理员决定是否清理历史。Vola 不会静默改写用户仓库历史。
- 设备控制文件即使带有 `local_only` metadata，也不会生成 `deleted_documents`；显式云端删除仍只允许私有文档库中的用户资料，并排除 `.vola`。
- `/api/local/mcp/servers` 是桌面页面读写 MCP 运行配置的入口。写入时把非空凭证加密到设备 Vault；读取时只返回 `credential_keys` 和设备可用状态，不回显凭证或 scope。
- 旧配置中的明文 `env` 值在首次读取或任何云同步准备阶段迁移到 Vault，并重新写入 `local_only` / `exclude_from_git` metadata。
- portable definition 只保留 `${ENV_KEY}` 与 `VOLA_MCP_*` 路径占位符。另一台设备必须重新提供凭证并绑定路径后才可启用。
- MCP 页面与 Gateway 都只接受由 server ID 与 env key 确定生成的 Vault scope；任意 scope 引用、缺失凭证和未绑定路径都不会显示为可用，对应服务保持禁用。
- 系统 Keychain / Credential Manager 尚未用于保护 Vault 主密钥，不能把当前状态描述成操作系统钥匙串集成。

## 标准流程

### 1. 本地导出

```bash
neu sync export --source /path/to/skills -o backup.ndrv
neu sync export --source /path/to/skills --format archive -o backup.ndrvz
```

### 2. 预览

```bash
neu sync preview --bundle backup.ndrv
neu sync preview --bundle backup.ndrvz --mode mirror
```

### 3. 导入

```bash
neu sync push --bundle backup.ndrv --transport json
neu sync push --bundle backup.ndrvz --transport auto
```

`auto` 的规则：

- JSON 编码后不超过 8 MiB：直接走 `/agent/import/bundle`
- 超过 8 MiB，或输入本身就是 `.ndrvz`：走 session + parts + commit

### 4. 导出回本地

```bash
neu sync pull -o pulled.ndrv
neu sync pull --format archive -o pulled.ndrvz
```

### 5. 继续未完成上传

如果 archive 上传中断，CLI 会在 bundle 同目录写一个 sidecar：

- `backup.ndrvz.session.json`

继续时：

```bash
neu sync resume --bundle backup.ndrvz
```

前提是你重新选择原始 `.ndrvz` 文件，而不是一个新的 archive。

### 6. 查看历史

```bash
neu sync history
```

### 7. 比对结果

```bash
neu sync diff --left backup.ndrvz --right pulled.ndrvz
neu sync diff --left backup.ndrv --right pulled.ndrvz --format json
```

退出码：

- `0`：完全一致
- `1`：存在差异
- `2`：参数或解析错误

## Selective Sync

可以按 domain 和 skill 过滤：

```bash
neu sync export \
  --source /path/to/skills \
  --format archive \
  --include-domain skills \
  --include-skill atlas-brief \
  --exclude-skill atlas-layout \
  -o partial.ndrvz
```

支持的 domain：

- `profile`
- `memory`
- `skills`

## Web UI

管理后台“数据同步”页面提供四块能力：

- 临时 Sync Token
- 导入上传
- 导出下载
- 最近同步历史

如果页面是由 CLI 打开的，还会直接把生成的 token 回填到本地 profile。

archive 导入时，页面会自动：

- 读取 manifest
- 创建或续接 session
- 上传缺失 parts
- commit

`mirror` preview 里所有 delete 项都会单独高亮，并明确提示只影响 bundle 中声明的 skill。

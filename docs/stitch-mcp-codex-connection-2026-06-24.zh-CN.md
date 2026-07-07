# Stitch MCP 连接与热加载记录

日期：2026-06-24

## 结论

本次已把 Stitch MCP 接入 Codex；在当时的验证会话里 `mcp__stitch.list_projects` 可用。当前 Codex 会话是否热加载出 `mcp__stitch` 需要单独检查，配置存在不等于本会话已暴露工具。

实际可用的 Stitch 项目：

| 项目 | Project ID | 更新时间 |
| --- | --- | --- |
| Desktop Interaction Redesign | `16321013514470772136` | 2026-06-24T08:13:14Z |

本机最终保留的 Codex MCP 配置是 stdio 代理方式。2026-06-25 已把脚本路径统一到 `connect-stitch-mcp` skill 内，避免 `~/.codex/bin/` 旧副本和 skill 新版脚本分叉：

```toml
[mcp_servers.stitch]
command = "node"
args = ["/Users/zhongmoshu/.codex/skills/connect-stitch-mcp/scripts/stitch_http_stdio_proxy.mjs"]

[mcp_servers.stitch.env]
STITCH_API_KEY = "<redacted>"
```

代理脚本位置：

```text
/Users/zhongmoshu/.codex/skills/connect-stitch-mcp/scripts/stitch_http_stdio_proxy.mjs
```

## 2026-06-25 复盘

这次“看得到配置，但一开始用不了 `mcp__stitch`”不是 Stitch 项目权限、API key 或远端服务的问题。

已验证：

- `~/.codex/config.toml` 里存在 `mcp_servers.stitch`，API key 在 env 中，未写入仓库。
- 本地 stdio 代理脚本 `--self-test` 通过。
- 用配置里的 API key 手动发送 MCP `initialize`，Stitch 远端返回 `StatelessServer` 和 `tools` capability。
- 2026-06-25 的一次验证会话里，`mcp__stitch.list_projects` 能返回 `Desktop Interaction Redesign`。
- 后续续跑的当前会话里，`tool_search` 能看到 `codex mcp list` 中的 `stitch` 配置，但没有暴露 `mcp__stitch` namespace；同一份配置通过本地 stdio 代理手动调用 `initialize`、`tools/list`、`list_projects` 均正常。

实际问题在 Codex 当前会话的 MCP 工具暴露层：配置变更和远端可用不等于当前会话已经注册出 `mcp__stitch` namespace。之前同名 `stitch` server 发生过 handshake 失败后，当前会话可能继续保留失败状态；需要重新读取配置、开新会话，或临时用别名验证。

以后处理 Stitch MCP 任务时按这四层判断：

1. 配置层：先读 `~/.codex/config.toml`，敏感值只显示 `<redacted>`。
2. 代理层：`node ~/.codex/skills/connect-stitch-mcp/scripts/stitch_http_stdio_proxy.mjs --self-test`。
3. 远端层：用同一份 key 发送 `initialize`，确认 Stitch 返回 server info。
4. 会话层：必须在当前会话里实际调用 `mcp__stitch.list_projects` 或 `mcp__stitch.list_screens` 成功，才能说当前工具可用。

如果第 1-3 层都正常，但当前会话没有 `mcp__stitch`，不要把问题说成 Stitch 连接失败；应说明“配置和远端是通的，但当前 Codex 会话还没有暴露工具”，然后重新读取配置、换新会话，或用临时 MCP alias 做当次验证。

## 背景

用户提供的 Stitch 远程 MCP 配置如下，API key 已在本文中省略：

```toml
[mcp_servers.stitch]
url = "https://stitch.googleapis.com/mcp"

[mcp_servers.stitch.http_headers]
"X-Goog-Api-Key" = "<redacted>"
```

本机原先已有 `stitch` 配置，形态是 `npx @_davideast/stitch-mcp proxy`，依赖 OAuth / gcloud 项目。用户这次明确提供 API key，因此按 key-based 方式处理。

## 操作记录

### 1. 写入远程 HTTP MCP 配置

先备份：

```bash
cp ~/.codex/config.toml ~/.codex/config.toml.backup-stitch-20260624-1608
```

随后把 `mcp_servers.stitch` 改成 `url + http_headers`。`codex mcp get stitch` 能识别：

```text
transport: streamable_http
url: https://stitch.googleapis.com/mcp
http_headers: X-Goog-Api-Key=*****
```

### 2. 远程端点验证

用同一份本机配置里的 key 直接请求 Stitch MCP 端点。

`initialize`：

```text
HTTP_STATUS=200
protocolVersion=2025-03-26
serverInfo.name=StatelessServer
capabilities.tools.listChanged=false
```

`tools/list`：

```text
HTTP_STATUS=200
TOOLS=14
create_project
get_project
list_projects
list_screens
get_screen
generate_screen_from_text
edit_screens
generate_variants
upload_design_md
create_design_system
create_design_system_from_design_md
update_design_system
list_design_systems
apply_design_system
```

`tools/call list_projects`：

```text
HTTP_STATUS=200
RPC_ERROR=false
TOOL_ERROR=false
PROJECTS=1
```

这一步说明远程 API key 与 Stitch MCP 服务端本身是可用的。

### 3. 当前会话热加载遇到的问题

当前 Codex 会话里直接请求 `stitch` server 时，MCP runtime 报：

```text
MCP startup failed: handshaking with MCP server failed: connection closed: initialize response
```

随后尝试 `mcp-remote` 桥接：

```bash
npx -y mcp-remote https://stitch.googleapis.com/mcp \
  --header 'X-Goog-Api-Key:${STITCH_API_KEY}' \
  --transport http-only
```

`mcp-remote` 能连上远端，但没有把可用的初始化响应稳定传回当前 runtime，因此没有作为最终方案。

### 4. 本地 stdio 代理

为避开当前 runtime 对远程 streamable HTTP 的握手问题，创建了一个很薄的本地代理：

```text
/Users/zhongmoshu/.codex/bin/stitch-http-stdio-proxy.mjs
```

职责：

- 从 `STITCH_API_KEY` 环境变量读取 API key。
- 支持 newline JSON 与 `Content-Length` 两种 stdio framing。
- 把 Codex stdio MCP 消息转发到 `https://stitch.googleapis.com/mcp`。
- 对 Stitch 返回的 JSON-RPC 响应按 JSON-RPC 处理，不只看 HTTP 状态码。

代理验证：

```text
newline initialize: ok
Content-Length initialize: ok
```

随后把本机 `stitch` MCP 改为：

```bash
codex mcp remove stitch
codex mcp add --env "STITCH_API_KEY=<redacted>" \
  stitch -- node /Users/zhongmoshu/.codex/bin/stitch-http-stdio-proxy.mjs
```

测试期间临时添加过 `stitch_hot` / `stitch_hot2` 别名，收尾时已经删除。本机 `codex mcp list` 现在只保留 `stitch`。

### 5. 验证会话结果

验证会话里能调用：

```text
mcp__stitch.list_projects
```

返回了 `Desktop Interaction Redesign` 项目，说明那一次验证会话里的 Stitch MCP 工具可用。后续新会话仍可能需要重新热加载。

## 注意事项

- 不要在文档、仓库文件、终端回执里展示 API key。
- `codex mcp list` 会把 env 与 header 显示为 `*****`，适合做状态检查。
- 如果当前会话已经缓存过失败的同名 MCP server，改同名配置后可能仍看到旧失败状态。可以换临时别名验证新方案，但收尾时要删除别名。
- Stitch 对 `resources/list` 这类请求可能返回 JSON-RPC 的空资源列表，同时 HTTP 状态码不是 200。代理不应只按 HTTP 状态判断失败。
- `tool_search` 不一定能发现已经在当前工具面板里的静态 namespace；遇到 Stitch 时也要直接检查是否存在 `mcp__stitch`。

## 是否适合沉淀为 skill

适合沉淀，但不建议新建一个泛泛的“MCP 配置 skill”。更合适的方式是增强现有 `connect-stitch-mcp` skill。

原因：

- 这个流程高度绑定 Stitch：`stitch.googleapis.com/mcp`、`X-Goog-Api-Key`、Stitch 工具名、`resources/list` 行为都不是通用 MCP 经验。
- 现有 `connect-stitch-mcp` 已覆盖 Stitch OAuth、API key、Codex 配置、工具不出现、`list_projects` / `list_screens` 验证等场景。
- 本次新增价值主要是“API key 远程 MCP 在当前 Codex 会话无法直接握手时，用本地 stdio 代理接入”，属于该 skill 的一个分支流程。

建议增强内容：

| 位置 | 建议 |
| --- | --- |
| `SKILL.md` | 增加 API key direct HTTP 的验证步骤，以及失败后使用 stdio proxy 的判断。 |
| `scripts/` | 加入 `stitch_http_stdio_proxy.mjs`，脚本只读环境变量，不内置 key。 |
| `references/` | 增加一篇短 runbook，记录 direct HTTP、`mcp-remote`、自定义 stdio proxy 三种路径的适用条件。 |
| 验证命令 | 加入 `initialize`、`tools/list`、`list_projects` 三个低风险检查。 |

不建议做成通用 MCP skill 的原因：

- 通用 MCP 配置差异很大：stdio、SSE、streamable HTTP、OAuth、Bearer token、API key header、代理环境各不相同。
- 过早抽成通用 skill 容易把 Stitch 的特殊行为带到其它 MCP。
- 等出现 2-3 个其它远程 MCP 也需要类似 stdio 桥接时，再抽一个 `remote-mcp-codex-bridge` 之类的通用 skill 会更合适。

## 建议后续动作

1. 把 `/Users/zhongmoshu/.codex/bin/stitch-http-stdio-proxy.mjs` 复制进 `connect-stitch-mcp/scripts/`，去掉任何本机路径假设。
2. 更新 `connect-stitch-mcp/SKILL.md`：API key 模式先验证远程端点，当前会话失败时启用本地 stdio proxy。
3. 为代理脚本补一个自检命令，至少覆盖 newline 与 `Content-Length` 两种 framing。
4. 用新会话验证 `mcp__stitch.list_projects` 和 `mcp__stitch.list_screens`。

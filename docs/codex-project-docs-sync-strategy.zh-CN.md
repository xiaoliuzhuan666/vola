# Codex 项目文档多端同步策略

更新日期：2026-07-11

## 适用范围

本文最初只描述项目 Markdown。2026-07-11 起，这套规则扩展为 Vola 私有 Agent 资产的通用多端模型：

- 项目 Markdown：同步 portable copy，不要求进入项目 Git。
- Skill：Hub 保存完整 bundle，再按设备安装到 Codex、Claude Code 等目标目录。
- MCP：同步脱敏后的定义，不同步凭证值；绝对路径和用户目录路径替换为设备绑定占位符，运行时依赖按设备重新配置。
- Memory、Prompt、Playbook：以 Vola Hub 为来源，可按个人设备或团队范围使用。

## 你现在这个诉求，Vola 应该怎么理解

核心不是“把项目里的 Markdown 全搬到 Git”。

核心是三件事同时成立：

1. 项目目录里的原始 Markdown 继续留在本机，不强迫跟项目 Git 一起上传。
2. 这些资料能被 Vola 整理成本地共享资料，并且能同步到云端。
3. 换电脑以后，就算项目路径不一样、项目集合也不一样，这批资料仍然能继续用。

这三件事要分层，不然一定会混。

## 三层模型

### 1. 原始项目文件

这是用户自己项目目录里的真实文件，比如：

- `/Users/.../work/project-a/docs/*.md`
- `/Users/.../work/project-b/README.md`

这一层的规则：

- Vola 不改原文。
- 是否进项目 Git，仍然由项目自己的 `.gitignore` 和仓库规则决定。
- Vola 不替项目仓库做决定。

### 2. Vola Hub 副本

这是 Vola 保存的可迁移资料层，比如：

- `/projects/private-doc-library/sources/...`
- `/projects/private-doc-library/index.md`
- `/projects/private-doc-library/evolution.md`
- `/projects/private-doc-library/.vola/index/...`

这一层的规则：

- 它是“给 Agent 和多端继续用”的 portable copy。
- 它不依赖原项目 Git。
- 它应该走 Vola 自己的 Hub 同步和云端同步。

### 3. Git mirror / GitHub Backup

这一层是备份和版本历史，不是多端资料同步主通道。

对这批“从本地项目抽出来、但不想跟项目 Git 走”的资料，默认规则应该是：

- 进 Vola Hub
- 可以进 Vola 云端
- 默认不进 Git mirror

不然它又会被写回另一个 Git 仓库，和“我不想让这些资料跟 Git 走”这个目标冲突。

## 两类来源关系

Vola 不能把所有资产都当成同一种文件。

| 资产关系 | 权威来源 | 其他电脑的行为 |
| --- | --- | --- |
| 项目附属资料 | 原项目文件 | 原路径存在时读原文；不存在时读 Hub 副本；修改进入待确认状态 |
| Vola 管理资产 | Vola Hub | 可多端编辑、安装和恢复；设备安装目录不是权威来源 |

项目 Markdown 通常属于第一类。个人 Skill、Memory、Prompt 和脱敏 MCP 定义通常属于第二类。

## MCP 多端规则

MCP 需要把“可以同步的定义”和“只能留在设备上的配置”分开：

可同步：

- 名称、用途说明、transport；
- command 和 args 模板；
- URL、header 名称、环境变量名称；
- 目标 Agent、启用状态、版本和维护说明。

仅本机：

- Token、密码、cookie、私钥和 header 值；
- 设备绝对路径；
- 只在当前机器存在的 executable、runtime 和 socket；
- 本机 Agent 配置中非 Vola 管理的内容。

另一台电脑恢复 MCP 时，Vola 应显示 `等待路径绑定` 或 `等待凭证`，不能把“定义已经同步”显示成“连接已经可用”。

## 现在这版规则

这次改动以后，`local-document-library` 生成的资料会带上这些元数据：

- `sync_channel = vola-cloud`
- `exclude_from_git = true`
- `source_of_truth = local_project`
- `portable_copy = true`
- `portable_read_policy = prefer_original_then_hub` 或 `hub_only`

这代表：

- 原始项目文件是来源；
- Vola Hub 里这份是可跨电脑继续用的副本；
- 默认不要写进 Git mirror；
- 读取时优先原路径，找不到再读 Hub 副本。

## 怎么区分“哪些要传 Git，哪些不传”

不要按“是不是 Markdown”来区分。

应该按“这份文件属于哪一层”来区分：

| 类型 | 去哪 | 默认是否进 Git mirror |
| --- | --- | --- |
| 项目原始文件 | 留在项目目录 | 由项目仓库自己决定 |
| Vola 导入出的 portable copy | 进 Vola Hub / 云端 | 默认不进 |
| Skills、普通 memory、普通项目笔记 | 进 Vola Hub | 目前大多会进 |

判断标准不要让用户手写复杂规则，先用来源元数据判断：

- `source = local-document-library` 并且 `exclude_from_git = true`
- 这一类直接从 Git mirror 排除

后面如果要继续扩展，再加显式策略页：

- `只本机`
- `Hub + 云端`
- `Hub + 云端 + Git 备份`

但这不是第一步必须品。

## 多台电脑项目不一样时，怎么同步

这里最重要的是不要假设“另一台电脑也有同样路径”。

正确读取顺序应该是：

1. 先看文档元数据里的 `original_path`
2. 如果本机存在这个路径，优先读原文
3. 如果路径不存在，退回读 `hub_path`
4. 如果当前电脑也有同名项目但不是同一路径，只把它当候选，不自动替换来源

也就是说，多端同步同步的是：

- 文档副本
- 整理产物
- 来源元数据
- 项目名、来源项目根、摘要、整理记录

不是同步“本机一定能打开同一个绝对路径”。

## 为什么这样更适合多项目、多电脑

因为现实里经常会这样：

- 电脑 A 有 `project-a` 和 `project-b`
- 电脑 B 只有 `project-a`
- 电脑 C 有 `project-c`，但没有前两者

如果把“继续可用”建立在原始路径必须存在上，这个能力就没法用。

如果把“继续可用”建立在 Vola Hub 副本和整理产物上，就可以做到：

- 在有原文的电脑上，继续读原文；
- 在没原文的电脑上，至少还能读副本和整理结果；
- 等用户真的需要，再决定是否重新把某个项目目录登记成新的 tracked root。

## 现在已经成立的部分

- 可以从 Codex 导入项目并自动登记 tracked roots。
- 可以扫描项目 Markdown。
- 可以把所选 Markdown 保存到 Vola 文档库。
- 会生成 `.vola/index/` 整理产物和 `log.md`。
- 这批文档库资料默认会被标成 `exclude_from_git = true`。
- Git mirror 已经按这个标记跳过它们。
- 本地模式下可以把整个 Hub 推到官方云端。

## 还没完全做完的部分

- 还没有单独的 UI 告诉用户“这份资料当前只走 Hub/云端，不走 Git”。
- 还没有“按资料集或项目切换同步策略”的显式设置页。
- 还没有在另一台电脑上做“自动重连相似项目目录”的匹配流程。
- 还没有做“这台电脑缺原文，只能读 Hub 副本”的醒目提示。

## 下一步建议

### 第一优先级

- 用统一设备台账显示：当前设备原文、Hub 副本、其他设备可用状态。
- 在资料详情里显示 `source_of_truth`、`original_path`、`hub_path` 和 `portable_read_policy`。
- 为 MCP 生成不含凭证值和设备路径的 portable definition，并标出每台设备缺少的路径或凭证。

### 第二优先级

- 增加资料同步策略字段：
  - `local_only`
  - `hub_cloud`
  - `hub_cloud_git_backup`

### 第三优先级

- 做“缺原始项目目录时的重新绑定向导”
- 根据项目名、README 标题、仓库名、目录 marker 给出候选匹配，但不自动替换

## 产品主流程

> 添加本机 Agent 资产 -> 选择同步范围 -> 保存来源明确的 portable copy -> 通过 Vola Hub 带到其他电脑 -> 按设备恢复路径、Skill 安装和 MCP 凭证 -> 搜索并交给 Agent -> 人工确认后继续沉淀。

## 一句话定规则

项目里的原始 Markdown 继续归项目自己管理；Vola 保存来源明确的 portable copy。Skill 以 Hub bundle 跨设备安装，MCP 只同步脱敏定义。私有 Agent 资产默认走 Vola Hub，不默认进入 Git mirror。

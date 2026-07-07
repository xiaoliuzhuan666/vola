# Codex 项目文档多端同步策略

更新日期：2026-06-30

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

- 在文档库结果区直接显示：`原文不进 Git，当前走 Vola Hub / 云端同步`
- 在资料详情里显示 `portable_read_policy`
- 在多端读取时明确提示：当前读的是原文还是 Hub 副本

### 第二优先级

- 增加资料同步策略字段：
  - `local_only`
  - `hub_cloud`
  - `hub_cloud_git_backup`

### 第三优先级

- 做“缺原始项目目录时的重新绑定向导”
- 根据项目名、README 标题、仓库名、目录 marker 给出候选匹配，但不自动替换

## 一句话定规则

项目里的原始 Markdown 继续归项目自己管理；Vola 只保存 portable copy 和整理产物，这批资料默认走 Hub 和云端同步，不默认进 Git mirror。

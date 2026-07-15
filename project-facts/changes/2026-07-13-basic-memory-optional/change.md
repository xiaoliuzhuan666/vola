# Basic Memory 可选采用与 Vola 记忆能力边界

状态：`APPROVED`

确认日期：2026-07-13

来源：项目 Owner 在本次产品讨论中确认。

## 目的

明确 Vola 继续聚焦个人和小团队的私有 Agent 资产多端管理，避免把“用户可以采用 Basic Memory”误写成 Vola 必须迁移、嵌入或依赖 Basic Memory。

## 需求

| ID | 要求 | 状态 | 来源 |
| --- | --- | --- | --- |
| BM-001 | Vola 继续管理 Markdown 原始来源、Hub portable copy、同步范围、checksum、读取方式和设备状态 | APPROVED | Owner decision 2026-07-13 |
| BM-002 | Basic Memory 是可选外部产品，不是 Vola 的必需依赖 | APPROVED | Owner decision 2026-07-13 |
| BM-003 | 暂停通用知识图谱、自动记忆、自动沉淀和复杂语义搜索开发 | APPROVED | Owner decision 2026-07-13 |
| BM-004 | 现有人工审查的 memory 文件、Memory Candidate、Memory Sync、SQLite FTS、来源引用和片段读取继续维护 | APPROVED | Owner decision 2026-07-13 |
| BM-005 | 后续 Basic Memory 可选连接只考虑目录识别、MCP 上下文交付和 Markdown 导入 / 导出 | APPROVED | Owner decision 2026-07-13 |
| BM-006 | 同一批 Markdown 只能有一个同步负责人；Vola Hub 与 Basic Memory Cloud 不得同时写同一目录 | APPROVED | Owner decision 2026-07-13 |

## 不包含

- 当前不实现 Basic Memory 连接器。
- 当前不迁移 Vola Markdown 或 memory 数据。
- 当前不删除现有 Memory Sync、Memory Candidate 或关键词检索能力。
- 当前不引入 Basic Memory 源码、服务、账号或授权流程。

## 文档任务

- [x] 更新核心原则和 `AGENTS.md`。
- [x] 更新竞品判断和私有资产多端方案。
- [x] 更新迭代计划与本地 Context Client 计划。
- [x] 将旧的自动学习与语义检索方案标记为暂停或历史调研。

## 未决事项

- `UNKNOWN`：是否会有足够用户需要 Basic Memory 目录识别或 MCP 交付连接。
- `UNKNOWN`：未来连接采用只读目录发现、MCP 配置生成还是导入 / 导出，需要单独产品决定。
- 以上未知项不阻断当前 Vola 私有资产主线。

# Current Handover

更新日期：2026-07-13

## 当前产品决定

- Vola 聚焦个人和小团队的私有 Agent 资产多端管理。
- Basic Memory 是用户可选采用的外部产品，不是 Vola 依赖。
- Vola 继续管理 Markdown 来源、Hub portable copy、同步范围和设备状态。
- 知识图谱、自动记忆和复杂语义搜索暂停。
- 现有手工审查 memory、Memory Sync、SQLite FTS、来源引用和片段读取继续维护。
- 同一目录只能有一个同步负责人。

## Read first

1. `docs/core-principles.zh-CN.md`
2. `project-facts/changes/2026-07-13-basic-memory-optional/change.md`
3. `docs/private-agent-assets-multidevice-plan-2026-07-11.zh-CN.md`
4. `docs/agent-data-hub-iteration-plan.zh-CN.md`

## 当前实现状态

- 本次只更新产品事实与计划，没有实现 Basic Memory 连接器。
- 没有迁移或删除任何 Markdown、memory、Skill 或 MCP 数据。

## Verification

- 见 `project-facts/changes/2026-07-13-basic-memory-optional/evidence.md`。
- 文档一致性扫描和 `git diff --check` 已通过。
- Build / unit tests 未执行；本次没有代码或运行时行为变更。

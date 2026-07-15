# Handover For Next Maintainer

开始新功能前先读取 `project-facts/changes/2026-07-13-basic-memory-optional/change.md`。

## 不要直接开始的工作

- Basic Memory 代码级嵌入或必需依赖。
- 通用知识图谱。
- 自动记忆或自动沉淀。
- embedding / 向量索引 / 复杂语义搜索产品化。
- 让 Vola Hub 与 Basic Memory Cloud 同时同步同一目录。

## 可以继续的工作

- Markdown 来源、Hub portable copy、同步范围和设备状态。
- 私有 Skill 安装与多 Agent 安全同步。
- MCP 定义与设备路径 / 凭证分离。
- SQLite FTS、来源引用、有限片段读取和上下文包。
- Mission Orbit 中的安全交付与人工确认。

## 新连接器门槛

只有出现经过确认的真实用户需求后，才为 Basic Memory 建立新的 change record。连接器范围优先考虑目录识别、MCP 上下文交付和 Markdown 导入 / 导出，并先确定每个目录的唯一同步负责人。

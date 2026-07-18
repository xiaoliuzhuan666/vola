# Verification Evidence

## Changed behavior

- Basic Memory 在产品文档中统一定义为可选外部产品。
- Vola 继续拥有 Markdown 来源、Hub 副本、同步范围和设备状态。
- 知识图谱、自动记忆和复杂语义搜索统一标记为暂停。
- 现有人工审查 memory 流程与关键词检索明确保留。
- 新增单一同步负责人规则。

## Sources

- `AGENTS.md`
- `README.md`
- `README.zh-CN.md`
- `docs/core-principles.zh-CN.md`
- `docs/agent-data-hub-competitor-research.zh-CN.md`
- `docs/private-agent-assets-multidevice-plan-2026-07-11.zh-CN.md`
- `docs/agent-data-hub-iteration-plan.zh-CN.md`
- `docs/local-agent-context-client-plan.zh-CN.md`
- `docs/local-knowledge-index-llm-wiki.zh-CN.md`
- `docs/model-provider-learning-engine-research.zh-CN.md`
- `docs/design.md`
- `docs/reference.zh-CN.md`
- `docs/codex-console-product-decision-log.zh-CN.md`
- `docs/private-agent-assets-implementation-audit-2026-07-12.zh-CN.md`

## Verification

- Consistency scan: Passed. No active product document contains `优先接 Basic Memory`、`转为 Basic Memory 的配套工具` or `迁移到 Basic Memory`.
- Scope scan: Passed. Core documents state that Basic Memory is optional, Vola owns Markdown provenance / Hub copy / scope / device status, and complex memory work is paused.
- Markdown diff check: Passed with `git diff --check`.
- Build / unit tests: Not run; this change only updates product scope documents and agent instructions.

## Remaining verification

- No runtime behavior changed.
- Any future Basic Memory connector requires a new change record and separate verification.

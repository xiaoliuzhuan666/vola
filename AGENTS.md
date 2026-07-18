# Vola Agent Collaboration Framework

This document serves as the entrypoint for agents and multi-model collaboration within the Vola project.

## Agent Roles & Guidelines

Vola is a personal agentic data hub. When building features:
0. **Product Principle**: Vola is a private Agent asset hub for individuals and small teams. It keeps Markdown provenance, Hub portable copies, sync scopes, device availability, private Skills, MCP definitions, prompts, playbooks, and reviewed memory in one Hub, then safely hands supported assets to local tools such as Codex and Claude Code. See `docs/core-principles.zh-CN.md`.
   - Basic Memory is an optional external product, not a required Vola dependency.
   - Do not start or expand knowledge-graph, automatic-memory, or complex semantic-search work without a new reviewed owner decision.
   - Vola continues to own Markdown source records, Hub copies, sync scope, and device state. If an optional Basic Memory connection is added later, one directory must have exactly one sync owner.
1. **Scope Safety**: Respect scopes (`ScopeReadSkills`, `ScopeWriteSkills`, `ScopeAdmin`). Never bypass authentication.
2. **Path Mapping Rules**: Ensure all path mappings are absolute and physically resolved without resolving arbitrary symlinks to sensitive locations.
3. **Configuration Locking**: Avoid direct, lock-free file writing. Use `platforms.SafeUpdateMcpConfig` for all local configuration updates to prevent conflicts.

## Sync & Export Conventions

- **Claude Code**: Syncs to `~/.claude/skills`.
- **Codex**: Syncs to `~/.agents/skills`.
- **Cursor**: Export-only rules mapping `SKILL.md` to `<skill-name>.mdc` with frontmatter:
  ```yaml
  ---
  description: "Vola managed skill: <name>"
  globs: "*"
  ---
  ```
- **Gemini CLI**: Export-only guidance for manual `GEMINI.md` references.

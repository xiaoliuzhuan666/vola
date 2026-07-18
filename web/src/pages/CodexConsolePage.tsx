import { lazy, Suspense, useEffect, useMemo, useRef, useState } from "react";
import { Link, useLocation } from "react-router-dom";
import "@uiw/react-markdown-preview/markdown.css";
import {
  api,
  pickLocalDirectory,
  type CodexConsoleAutomation,
  type CodexConsoleArtifact,
  type CodexConsoleArtifactReviewRequest,
  type CodexConsoleArtifactRegistrySaveResponse,
  type CodexConsoleArtifactRegistrySummary,
  type CodexConsoleHandoverItem,
  type CodexConsoleHandoverSaveResponse,
  type CodexConsoleHandoverSummary,
  type CodexConsoleHookRisk,
  type CodexConsoleMemoryCandidate,
  type CodexConsoleMemoryConflictResolution,
  type CodexConsoleResponse,
  type CodexConsoleRun,
  type CodexConsoleSkillCandidate,
  type CodexConsoleSkillCandidateAssignPreviewResponse,
  type CodexConsoleSkillCandidateSaveResponse,
  type CodexConsoleThread,
  type LocalCodexProjectDocsImportResponse,
  type LocalContextSearchResult,
  type LocalDocumentReadStatusResponse,
  type LocalDocumentPreviewResponse,
  type LocalKnowledgeConcept,
  type LocalKnowledgeDocument,
  type LocalKnowledgeDocumentGitStatus,
  type LocalKnowledgeHeading,
  type LocalKnowledgeIndexResponse,
  type LocalKnowledgeIndexTaskResponse,
  type LocalKnowledgeTreeNode,
  type LocalDocumentLibraryUploadResponse,
  type LocalLibraryTrackedRoot,
  type LocalSkillSyncAgentPlan,
  type SkillAgentTarget,
  type Team,
} from "../api";
import { useI18n } from "../i18n";
import ProjectDocsWorkspace from "../components/ProjectDocsWorkspace";

const MarkdownPreview = lazy(() => import("@uiw/react-markdown-preview/nohighlight"));

type ConsoleView = "brief" | "context_index" | "threads" | "runs" | "automations" | "artifacts" | "hooks" | "memory" | "handovers" | "skill_candidates";
type LocalDocumentSyncScope = "local_only" | "personal_devices" | "team";
type SkillCandidateAgentID = "claude-code" | "codex" | "cursor" | "gemini-cli";
type CodexConsoleMemorySyncTarget = "profile" | "project" | "people";
type CodexConsoleArtifactReviewStatus = "final" | "handoff" | "intermediate" | "evidence" | "log" | "ignored";
type LocalContextCategory = "important" | "project" | "skills" | "mcp" | "handoff" | "research" | "docs" | "other";
type LocalContextProgress = {
  percent: number;
  title: string;
  detail: string;
  tone?: "idle" | "running" | "done" | "error";
};
type LocalContextProgressStep = LocalContextProgress & {
  delayMs?: number;
};
type LocalGitStageAction = "stage" | "unstage";
type LocalContextReviewDecision = "unreviewed" | "final" | "skill" | "project" | "mcp" | "memory" | "ignored";
type SkillCandidateAgentOption = {
  id: SkillCandidateAgentID;
  name: string;
  modeZh: string;
  modeEn: string;
  noteZh: string;
  noteEn: string;
};

const SKILL_CANDIDATE_AGENT_OPTIONS: SkillCandidateAgentOption[] = [
  {
    id: "codex",
    name: "Codex",
    modeZh: "本地同步预览",
    modeEn: "Local sync preview",
    noteZh: "面向 ~/.agents/skills，当前不会写入本地。",
    noteEn: "Targets ~/.agents/skills; nothing is written locally here.",
  },
  {
    id: "claude-code",
    name: "Claude Code",
    modeZh: "本地同步预览",
    modeEn: "Local sync preview",
    noteZh: "面向 ~/.claude/skills，当前不会写入本地。",
    noteEn: "Targets ~/.claude/skills; nothing is written locally here.",
  },
  {
    id: "cursor",
    name: "Cursor",
    modeZh: "导出预览",
    modeEn: "Export preview",
    noteZh: "保留分配关系，生成规则素材导出预览。",
    noteEn: "Keeps the assignment and previews an export package.",
  },
  {
    id: "gemini-cli",
    name: "Gemini CLI",
    modeZh: "导出预览",
    modeEn: "Export preview",
    noteZh: "保留分配关系，供 GEMINI.md 等说明文件引用。",
    noteEn: "Keeps the assignment for manual use from GEMINI.md-style guidance.",
  },
];

const LOCAL_CONTEXT_MAX_MARKDOWN = 900;
const LOCAL_CONTEXT_MAX_PROJECTS = 160;
const LOCAL_CONTEXT_INDEX_PAGE_SIZE = 120;
const LOCAL_CONTEXT_DOC_ROW_HEIGHT = 108;
const LOCAL_CONTEXT_DOC_ROW_OVERSCAN = 6;
const LOCAL_CONTEXT_REVIEW_DECISIONS_KEY = "vola.local_context_review.decisions.v1";
const LOCAL_CONTEXT_REVIEW_NOTES_KEY = "vola.local_context_review.notes.v1";
const LOCAL_ASSET_POLICY_PATH = "/projects/private-doc-library/.vola/asset-policies.json";
const LOCAL_CONTEXT_REVIEW_OPTIONS: Array<{ decision: LocalContextReviewDecision; zh: string; en: string }> = [
  { decision: "final", zh: "标记最终资料", en: "Mark final" },
  { decision: "skill", zh: "加入 Skill 候选", en: "Skill candidate" },
  { decision: "project", zh: "加入项目资料", en: "Project material" },
  { decision: "mcp", zh: "加入 MCP 资料", en: "MCP material" },
  { decision: "memory", zh: "加入长期上下文", en: "Long-term context" },
  { decision: "ignored", zh: "忽略", en: "Ignore" },
];

function readLocalContextReviewRecord(key: string): Record<string, string> {
  if (typeof window === "undefined") return {};
  try {
    const parsed = JSON.parse(window.localStorage.getItem(key) || "{}");
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    return parsed as Record<string, string>;
  } catch {
    return {};
  }
}

function localDocumentScopeFromSearch(search: string): LocalDocumentSyncScope {
  const value = new URLSearchParams(search).get("scope");
  if (value === "local_only" || value === "personal_devices" || value === "team") return value;
  return "personal_devices";
}

function writeLocalContextReviewRecord(key: string, value: Record<string, string>) {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(key, JSON.stringify(value));
  } catch {}
}

function localContextReviewDecisionLabel(decision: LocalContextReviewDecision, tx: (zh: string, en: string) => string) {
  switch (decision) {
    case "final":
      return tx("最终资料", "Final material");
    case "skill":
      return tx("Skill 候选", "Skill candidate");
    case "project":
      return tx("项目资料", "Project material");
    case "mcp":
      return "MCP";
    case "memory":
      return tx("长期上下文", "Long-term context");
    case "ignored":
      return tx("忽略", "Ignored");
    default:
      return tx("待审查", "Unreviewed");
  }
}

function normalizeLocalContextReviewDecision(value: string | undefined): LocalContextReviewDecision {
  switch (value) {
    case "final":
    case "skill":
    case "project":
    case "mcp":
    case "memory":
    case "ignored":
      return value;
    default:
      return "unreviewed";
  }
}

function consoleViewFromSearch(search: string): ConsoleView {
  const value = new URLSearchParams(search).get("view");
  if (
    value === "context_index" ||
    value === "threads" ||
    value === "runs" ||
    value === "automations" ||
    value === "artifacts" ||
    value === "hooks" ||
    value === "memory" ||
    value === "handovers" ||
    value === "skill_candidates"
  ) {
    return value;
  }
  return "brief";
}

function getAgentOptionsFromTarget(target: SkillAgentTarget, tx: (zh: string, en: string) => string): SkillCandidateAgentOption {
  let modeZh = "导出预览";
  let modeEn = "Export preview";
  if (target.supports_apply) {
    modeZh = "本地同步预览";
    modeEn = "Local sync preview";
  }

  let noteZh = "";
  let noteEn = "";
  if (target.supports_apply) {
    const pathHint = target.install_path_hint || "";
    noteZh = `面向 ${pathHint}，当前不会写入本地。`;
    noteEn = `Targets ${pathHint}; nothing is written locally here.`;
  } else {
    if (target.id === "cursor") {
      noteZh = "保留分配关系，生成规则素材导出预览。";
      noteEn = "Keeps the assignment and previews an export package.";
    } else if (target.id === "gemini-cli") {
      noteZh = "保留分配关系，供 GEMINI.md 等说明文件引用。";
      noteEn = "Keeps the assignment for manual use from GEMINI.md-style guidance.";
    } else {
      noteZh = target.auto_apply_reason || "保留分配关系。";
      noteEn = target.auto_apply_reason || "Keeps the assignment.";
    }
  }

  return {
    id: target.id as SkillCandidateAgentID,
    name: target.name,
    modeZh,
    modeEn,
    noteZh,
    noteEn,
  };
}

function formatDateTime(value: string | undefined, locale: "zh-CN" | "en") {
  if (!value) return "—";
  const time = new Date(value);
  if (Number.isNaN(time.getTime())) return value;
  return time.toLocaleString(locale === "zh-CN" ? "zh-CN" : "en-US");
}

function metricLabel(value: number | undefined) {
  return Number.isFinite(value) ? String(value || 0) : "0";
}

function countLabel(value: number | undefined) {
  const safeValue = Number.isFinite(value) ? value || 0 : 0;
  return safeValue.toLocaleString("en-US");
}

function sourceShortPath(path: string | undefined) {
  if (!path) return "";
  const parts = path.split("/").filter(Boolean);
  if (parts.length <= 4) return path;
  return `…/${parts.slice(-4).join("/")}`;
}

function fileNameFromPath(path: string | undefined) {
  if (!path) return "";
  return path.split("/").filter(Boolean).pop() || path;
}

function dirnameFromPath(path: string | undefined) {
  if (!path) return "";
  const parts = path.split("/").filter(Boolean);
  if (parts.length <= 1) return path.startsWith("/") ? "/" : "";
  return `${path.startsWith("/") ? "/" : ""}${parts.slice(0, -1).join("/")}`;
}

function classifyMarkdownCandidate(doc: LocalKnowledgeDocument): LocalContextCategory {
  const path = (doc.path || "").toLowerCase();
  const name = fileNameFromPath(path);
  const category = (doc.category || "").toLowerCase();
  if (name === "agents.md" || name === "claude.md" || name === "readme.md" || name === "skill.md" || name === "memory.md") return "important";
  if (path.includes("/project-facts/") || path.includes("/changes/") || path.includes("requirements") || path.includes("design.md")) return "project";
  if (path.includes("/skills/") || name.includes("skill")) return "skills";
  if (path.includes("/mcp/") || name.includes("mcp")) return "mcp";
  if (path.includes("handover") || path.includes("release") || path.includes("verification") || path.includes("验收")) return "handoff";
  if (path.includes("research") || path.includes("调研") || category.includes("research")) return "research";
  if (path.includes("/docs/") || category.includes("doc")) return "docs";
  return "other";
}

function localContextCategoryLabel(category: LocalContextCategory, tx: (zh: string, en: string) => string) {
  switch (category) {
    case "important":
      return tx("入口文件", "Entry files");
    case "project":
      return tx("项目事实", "Project facts");
    case "skills":
      return "Skills";
    case "mcp":
      return "MCP";
    case "handoff":
      return tx("交接与验收", "Handoff and checks");
    case "research":
      return tx("调研资料", "Research");
    case "docs":
      return tx("文档", "Docs");
    default:
      return tx("其他 Markdown", "Other Markdown");
  }
}

function localContextCategoryOrder(category: LocalContextCategory) {
  const order: Record<LocalContextCategory, number> = {
    important: 0,
    project: 1,
    skills: 2,
    mcp: 3,
    handoff: 4,
    research: 5,
    docs: 6,
    other: 7,
  };
  return order[category];
}

function isRecommendedMarkdown(doc: LocalKnowledgeDocument) {
  const category = classifyMarkdownCandidate(doc);
  if (category === "important" || category === "project" || category === "handoff") return true;
  return (doc.score || 0) >= 0.72 && !doc.sensitive_candidate;
}

function recommendedLocalContextPaths(docs: LocalKnowledgeDocument[]) {
  const visible = docs.filter((doc) => !doc.sensitive_candidate);
  const candidates = [...visible].sort((left, right) => {
    const categoryPriority = (doc: LocalKnowledgeDocument) => {
      switch (classifyMarkdownCandidate(doc)) {
        case "important": return 4;
        case "project": return 3;
        case "handoff": return 2;
        case "docs": return 1;
        default: return 0;
      }
    };
    const recommendedDiff = Number(isRecommendedMarkdown(right)) - Number(isRecommendedMarkdown(left));
    if (recommendedDiff !== 0) return recommendedDiff;
    const priorityDiff = categoryPriority(right) - categoryPriority(left);
    if (priorityDiff !== 0) return priorityDiff;
    const scoreDiff = (right.score || 0) - (left.score || 0);
    if (scoreDiff !== 0) return scoreDiff;
    const rightUpdated = Date.parse(right.updated_at || "");
    const leftUpdated = Date.parse(left.updated_at || "");
    return (Number.isNaN(rightUpdated) ? 0 : rightUpdated) - (Number.isNaN(leftUpdated) ? 0 : leftUpdated);
  });
  const selected: LocalKnowledgeDocument[] = [];
  const projectCounts = new Map<string, number>();
  candidates.forEach((doc) => {
    if (selected.length >= 5) return;
    const projectKey = doc.project_path || doc.project_name || dirnameFromPath(doc.path);
    const count = projectCounts.get(projectKey) || 0;
    if (count >= 3) return;
    selected.push(doc);
    projectCounts.set(projectKey, count + 1);
  });
  candidates.forEach((doc) => {
    if (selected.length >= 5 || selected.some((item) => item.path === doc.path)) return;
    selected.push(doc);
  });
  return selected.map((doc) => doc.path);
}

function buildLocalContextPrompt(
  docs: LocalKnowledgeDocument[],
  tx: (zh: string, en: string) => string,
) {
  const uniquePaths = Array.from(new Set(docs.map((doc) => doc.path).filter(Boolean)));
  if (!uniquePaths.length) return "";
  const lines = [
    tx(
      "请先读取下面这些本地 Markdown 文档作为上下文：",
      "Read these local Markdown files as context first:",
    ),
    "",
    ...uniquePaths.map((path) => `- ${path}`),
    "",
    tx(
      "读取后先说明你理解到的项目约束、当前状态、相关 Skill/MCP 和未验证项，再继续我的任务。",
      "After reading them, explain the project constraints, current state, relevant Skill/MCP material, and unverified items before continuing my task.",
    ),
  ];
  return lines.join("\n");
}

function summarizeLines(items: string[], limit = 4) {
  const cleaned = Array.from(new Set(items.map((item) => `${item || ""}`.trim()).filter(Boolean)));
  return cleaned.slice(0, limit);
}

function buildQuestionCard(
  docs: LocalKnowledgeDocument[],
  concepts: LocalKnowledgeConcept[],
  tx: (zh: string, en: string) => string,
) {
  const docLines = summarizeLines(docs.map((doc) => `- ${doc.path}`), 5);
  const conceptLines = summarizeLines(concepts.map((concept) => `- ${concept.name}`), 5);
  return [
    tx("# 问题卡", "# Question card"),
    "",
    tx("- 我想解决：", "- I want to solve:"),
    tx("- 现在约束：", "- Current constraints:"),
    tx("- 先读这几份资料：", "- Read these docs first:"),
    ...(docLines.length ? docLines : [tx("- 暂无已选文档", "- No selected docs yet")]),
    ...(conceptLines.length ? [tx("- 先记住这些概念：", "- Keep these concepts in mind:"), ...conceptLines] : []),
    tx("- 读完输出什么：", "- What should the AI produce after reading:"),
  ].join("\n");
}

function buildDecisionCard(
  docs: LocalKnowledgeDocument[],
  activeDoc: LocalKnowledgeDocument | null,
  tx: (zh: string, en: string) => string,
) {
  const evidenceLines = summarizeLines(
    docs.map((doc) => `- ${doc.title || fileNameFromPath(doc.path)}`),
    4,
  );
  return [
    tx("# 决策卡", "# Decision card"),
    "",
    tx("- 当前结论：", "- Current decision:"),
    tx("- 依据资料：", "- Evidence:"),
    ...(evidenceLines.length ? evidenceLines : [tx("- 暂无已选资料", "- No selected evidence yet")]),
    activeDoc?.summary ? `${tx("- 当前文档提醒：", "- Active doc note:")} ${shortPreview(activeDoc.summary, 88)}` : tx("- 当前文档提醒：", "- Active doc note:"),
    tx("- 影响范围：", "- Impact:"),
    tx("- 待验证：", "- Still unverified:"),
  ].join("\n");
}

function buildHandoffCard(
  docs: LocalKnowledgeDocument[],
  uploadResult: LocalDocumentLibraryUploadResponse | null,
  tx: (zh: string, en: string) => string,
) {
  const pathLines = summarizeLines(
    [
      ...(uploadResult?.index_path ? [`- ${uploadResult.index_path}`] : []),
      ...(uploadResult?.evolution_path ? [`- ${uploadResult.evolution_path}`] : []),
      ...(uploadResult?.wiki_index_path ? [`- ${uploadResult.wiki_index_path}`] : []),
      ...(uploadResult?.wiki_log_path ? [`- ${uploadResult.wiki_log_path}`] : []),
      ...docs.map((doc) => `- ${doc.path}`),
    ],
    5,
  );
  const progressLine = uploadResult
    ? tx(
        `- 当前进度：已保存 ${uploadResult.files.length} 篇文档到 Vola 文档库。`,
        `- Current progress: ${uploadResult.files.length} docs saved to the Vola document library.`,
      )
    : tx(
        `- 当前进度：已选 ${docs.length} 篇文档，还没保存到 Vola 文档库。`,
        `- Current progress: ${docs.length} docs selected and not yet saved to the Vola document library.`,
      );
  return [
    tx("# 交接卡", "# Handoff card"),
    "",
    progressLine,
    tx("- 关键路径：", "- Key paths:"),
    ...(pathLines.length ? pathLines : [tx("- 暂无关键路径", "- No key paths yet")]),
    tx("- 风险：", "- Risks:"),
    tx("- 下一步：", "- Next step:"),
  ].join("\n");
}

function buildLibraryResultCard(
  uploadResult: LocalDocumentLibraryUploadResponse | null,
  tx: (zh: string, en: string) => string,
) {
  if (!uploadResult) return "";
  const lines = [
    tx("# 文档库结果", "# Library result"),
    "",
    `${tx("- 文档库目录：", "- Library root:")} ${uploadResult.destination_root}`,
    uploadResult.team_root ? `${tx("- 团队目录：", "- Team root:")} ${uploadResult.team_root}` : "",
    uploadResult.index_path ? `${tx("- index.md：", "- index.md:")} ${uploadResult.index_path}` : "",
    uploadResult.evolution_path ? `${tx("- evolution.md：", "- evolution.md:")} ${uploadResult.evolution_path}` : "",
    uploadResult.wiki_root_path ? `${tx("- 整理产物目录：", "- Wiki root:")} ${uploadResult.wiki_root_path}` : "",
    uploadResult.wiki_index_path ? `${tx("- .vola/index/index.md：", "- .vola/index/index.md:")} ${uploadResult.wiki_index_path}` : "",
    uploadResult.wiki_log_path ? `${tx("- .vola/index/log.md：", "- .vola/index/log.md:")} ${uploadResult.wiki_log_path}` : "",
    tx("- 同步规则：这批资料默认保存在 Vola，并可同步到云端；不会加入 Git 备份。", "- Sync rule: this batch is saved in Vola and can sync to the cloud; it is not added to Git backup."),
    uploadResult.public_share?.url ? `${tx("- 公开分享：", "- Public share:")} ${uploadResult.public_share.url}` : "",
    tx("- 给 Codex：复制给 Codex 的说明。", "- For Codex: copy the instructions for Codex."),
  ].filter(Boolean);
  return lines.join("\n");
}

function friendlyLocalContextError(err: any, fallback: string, tx: (zh: string, en: string) => string) {
  const message = String(err?.message || "");
  if (/Load failed|Failed to fetch|NetworkError|Network request failed/i.test(message)) {
    return tx(
      "这次请求被系统中断了。Vola 本地服务可能仍在运行，请刷新后重试；如果连续出现，再重新打开 Vola。",
      "This request was interrupted. The Vola local service may still be running; refresh and retry. If it repeats, reopen Vola.",
    );
  }
  if (/session expired|unauthorized|401/i.test(message)) {
    return tx(
      "本机访问授权已过期。请重新打开 Vola，应用会自动刷新本机访问权限。",
      "Local access expired. Reopen Vola so the app can refresh local access automatically.",
    );
  }
  if (/local mode|only available in local mode/i.test(message)) {
    return tx(
      "项目文档导入只能在 Vola 桌面版使用。请确认现在打开的是桌面 App，不是浏览器里的网页版本。",
      "Project docs import is only available in the Vola desktop app. Make sure you are using the desktop app, not the browser version.",
    );
  }
  if (/storage quota exceeded|user storage quota exceeded/i.test(message)) {
    return tx(
      "Vola 本机资料库空间不足。请先连接云账号同步资料，或到设置里提高本机资料库容量后再导入项目文档。",
      "Vola local library storage is full. Sync to a cloud account first, or raise the local library storage limit in settings before importing project docs.",
    );
  }
  return message || fallback;
}

function friendlyLocalDocumentPreviewError(err: any, fallback: string, tx: (zh: string, en: string) => string) {
  const message = String(err?.message || "");
  if (/Desktop, Documents, and Downloads|protected media or app folder|system or application folders/i.test(message)) {
    return tx(
      "这篇资料在系统保护目录或过宽的个人目录下。Vola 不会自动预览这些位置，避免触发音乐、图片、应用等系统权限弹窗；请把明确要审查的项目目录登记到 Vola 后再读。",
      "This file is in a protected system folder or a broad personal folder. Vola will not auto-preview it to avoid macOS media, app, or system permission prompts. Register a specific project folder before reading it.",
    );
  }
  if (/symlinked/i.test(message)) {
    return tx(
      "这条路径包含符号链接，Vola 不会自动跟随它预览，避免读到预期外的位置。",
      "This path contains a symlink. Vola will not follow it automatically because it could point somewhere unexpected.",
    );
  }
  if (/only Markdown files/i.test(message)) {
    return tx("当前只支持预览 Markdown 文件。", "Only Markdown files can be previewed here.");
  }
  if (/sensitive-looking Markdown/i.test(message)) {
    return tx(
      "这篇 Markdown 看起来可能包含敏感信息，Vola 不会自动预览。需要保存时请先人工确认内容。",
      "This Markdown looks sensitive, so Vola will not auto-preview it. Review it manually before saving.",
    );
  }
  return friendlyLocalContextError(err, fallback, tx);
}

function waitLocalContext(ms: number) {
  return new Promise<void>((resolve) => window.setTimeout(resolve, ms));
}

function localKnowledgeTaskProgress(
  task: LocalKnowledgeIndexTaskResponse | null,
  tx: (zh: string, en: string) => string,
): LocalContextProgress {
  if (!task) {
    return {
      percent: 8,
      title: tx("准备索引", "Preparing index"),
      detail: tx("任务正在创建。", "Creating the task."),
      tone: "running",
    };
  }
  if (task.status === "done") {
    return {
      percent: 100,
      title: tx("Markdown 已整理好", "Markdown is ready"),
      detail: tx(
        `已建立 ${task.document_count || 0} 个 Markdown 的索引，可以分页查看和保存。`,
        `Indexed ${task.document_count || 0} Markdown files. You can page through and save them now.`,
      ),
      tone: "done",
    };
  }
  if (task.status === "failed") {
    return {
      percent: 100,
      title: tx("整理目录失败", "Folder organization failed"),
      detail: task.error || task.progress?.detail || tx("本地索引任务失败。", "The local index task failed."),
      tone: "error",
    };
  }
  if (task.status === "canceled") {
    return {
      percent: 100,
      title: tx("已取消扫描", "Scan canceled"),
      detail: tx("本次 Markdown 索引任务已停止，可以重新扫描。", "This Markdown index task stopped. You can scan again."),
      tone: "idle",
    };
  }
  if (task.status === "canceling") {
    return {
      percent: Math.max(10, Math.min(98, task.progress?.percent || 20)),
      title: tx("正在停止扫描", "Stopping scan"),
      detail: tx("已收到停止请求，正在结束当前文件处理。", "Stop requested; finishing the current file operation."),
      tone: "running",
    };
  }
  return {
    percent: Math.max(8, Math.min(92, task.progress?.percent || 18)),
    title: tx("扫描 Markdown", "Scanning Markdown"),
    detail: tx(
      task.root_count
        ? `正在读取 ${task.root_count} 个项目目录，结果会分批返回。`
        : "正在读取项目目录，结果会分批返回。",
      task.root_count
        ? `Reading ${task.root_count} project folders. Results will be returned in pages.`
        : "Reading project folders. Results will be returned in pages.",
    ),
    tone: "running",
  };
}

function localKnowledgeTaskStatusLabel(
  status: LocalKnowledgeIndexTaskResponse["status"] | undefined,
  tx: (zh: string, en: string) => string,
) {
  switch (status) {
    case "queued":
      return tx("排队中", "Queued");
    case "running":
      return tx("扫描中", "Running");
    case "canceling":
      return tx("停止中", "Stopping");
    case "done":
      return tx("已完成", "Done");
    case "failed":
      return tx("失败", "Failed");
    case "canceled":
      return tx("已取消", "Canceled");
    default:
      return tx("未开始", "Not started");
  }
}

function mergeLocalKnowledgeIndexPage(
  current: LocalKnowledgeIndexResponse | null,
  page: LocalKnowledgeIndexResponse,
) {
  if (!current) {
    return {
      ...page,
      documents: [...(page.documents || [])],
    };
  }
  const seen = new Set(current.documents.map((doc) => doc.path));
  const nextDocuments = [...current.documents];
  for (const doc of page.documents || []) {
    if (!seen.has(doc.path)) {
      seen.add(doc.path);
      nextDocuments.push(doc);
    }
  }
  return {
    ...page,
    documents: nextDocuments,
  };
}

function buildLocalContextGroups(docs: LocalKnowledgeDocument[]) {
  const groups = docs.reduce<Record<LocalContextCategory, LocalKnowledgeDocument[]>>((acc, doc) => {
    const category = classifyMarkdownCandidate(doc);
    if (!acc[category]) acc[category] = [];
    acc[category].push(doc);
    return acc;
  }, {} as Record<LocalContextCategory, LocalKnowledgeDocument[]>);
  return (Object.keys(groups) as LocalContextCategory[])
    .sort((left, right) => localContextCategoryOrder(left) - localContextCategoryOrder(right))
    .map((category) => ({
      category,
      docs: groups[category].sort((left, right) => {
        if (Number(!!right.project_name) !== Number(!!left.project_name)) {
          return Number(!!right.project_name) - Number(!!left.project_name);
        }
        return (right.score || 0) - (left.score || 0);
      }),
    }));
}

function selectedKnowledgeDocument(index: LocalKnowledgeIndexResponse | null, path: string) {
  if (!index || !path) return null;
  return index.documents.find((doc) => doc.path === path) || null;
}

function localKnowledgeConceptsForPaths(index: LocalKnowledgeIndexResponse | null, paths: string[]) {
  if (!index || !paths.length) return [];
  const selected = new Set(paths);
  return index.concepts
    .filter((concept) => (concept.document_paths || []).some((path) => selected.has(path)))
    .sort((left, right) => {
      if (right.count !== left.count) return right.count - left.count;
      return left.name.localeCompare(right.name);
    });
}

function mergeLocalKnowledgeGitStatuses(
  index: LocalKnowledgeIndexResponse | null,
  statuses: LocalKnowledgeDocumentGitStatus[],
) {
  if (!index || !statuses.length) return index;
  const byPath = new Map(statuses.map((status) => [status.path, status]));
  return {
    ...index,
    documents: index.documents.map((doc) => {
      const status = byPath.get(doc.path);
      if (!status) return doc;
      return {
        ...doc,
        git_root: status.git_root,
        git_relative_path: status.git_relative_path,
        git_tracked: status.git_tracked,
        git_ignored: status.git_ignored,
        git_staged: status.git_staged,
        git_worktree_status: status.git_worktree_status,
        git_index_status: status.git_index_status,
        git_error: status.git_error,
      };
    }),
  };
}

function localKnowledgeGitLabel(doc: LocalKnowledgeDocument, tx: (zh: string, en: string) => string) {
  if (doc.git_error) return tx("Git 状态未知", "Git status unknown");
  if (!doc.git_root) return tx("非 Git 项目", "Not in Git");
  if (doc.git_ignored) return tx("已忽略", "Ignored");
  if (doc.git_staged) return tx("已暂存", "Staged");
  if (!doc.git_tracked) return tx("未跟踪", "Untracked");
  if (doc.git_worktree_status) return tx("有改动", "Modified");
  return tx("Git 管理中", "Tracked");
}

function localKnowledgeGitDetail(doc: LocalKnowledgeDocument, tx: (zh: string, en: string) => string) {
  if (doc.git_error) return doc.git_error;
  if (!doc.git_root) return tx("这篇 Markdown 不在项目 Git 仓库里。", "This Markdown file is not inside a project Git repository.");
  if (doc.git_ignored) return tx("项目 .gitignore 已忽略它，Vola 不会强制加入暂存区。", "The project .gitignore ignores it; Vola will not force-stage it.");
  if (doc.git_staged) return tx("已经在项目 Git 暂存区。", "Already in the project Git staging area.");
  if (!doc.git_tracked) return tx("项目 Git 还没有管理这个文件。", "Project Git does not track this file yet.");
  if (doc.git_worktree_status) return tx("文件有本地改动，可以加入项目 Git 暂存区。", "The file has local changes and can be staged in project Git.");
  return tx("项目 Git 已管理，当前没有可暂存改动。", "Tracked by project Git with no stageable changes.");
}

function localKnowledgeGitSavePolicy(doc: LocalKnowledgeDocument, tx: (zh: string, en: string) => string) {
  if (!doc.git_root) return tx("保存到 Vola 不会写入任何项目 Git。", "Saving to Vola will not write to any project Git repository.");
  if (doc.git_ignored) return tx("项目 Git 已忽略它；保存到 Vola 仍只保存 Hub 副本。", "Project Git ignores it; saving to Vola still creates a Hub copy only.");
  if (doc.git_staged) return tx("它已经在项目 Git 暂存区；保存到 Vola 不会改变暂存状态。", "It is already staged in project Git; saving to Vola does not change that state.");
  return tx("保存到 Vola 只创建 Hub 副本；是否加入项目 Git 由你单独决定。", "Saving to Vola creates a Hub copy only; project Git staging is a separate decision.");
}

function localKnowledgeGitTone(doc: LocalKnowledgeDocument) {
  if (doc.git_error || doc.git_ignored) return "warn";
  if (doc.git_staged) return "ok";
  if (doc.git_root && !doc.git_tracked) return "new";
  if (doc.git_worktree_status) return "changed";
  if (doc.git_tracked) return "tracked";
  return "plain";
}

function canStageLocalKnowledgeDoc(doc: LocalKnowledgeDocument) {
  if (!doc.git_root || doc.git_error || doc.git_ignored || doc.git_staged) return false;
  return !doc.git_tracked || !!doc.git_worktree_status;
}

function canUnstageLocalKnowledgeDoc(doc: LocalKnowledgeDocument) {
  return !!doc.git_root && !doc.git_error && !!doc.git_staged;
}

function markdownPreviewAnchor(heading: LocalKnowledgeHeading) {
  return heading.anchor || heading.text.toLowerCase().trim().replace(/[^\p{Letter}\p{Number}\s-]/gu, "").replace(/\s+/g, "-");
}

function scrollMarkdownPreviewToHeading(heading: LocalKnowledgeHeading) {
  if (typeof document === "undefined") return;
  const anchor = markdownPreviewAnchor(heading);
  const escaped = typeof CSS !== "undefined" && CSS.escape ? CSS.escape(anchor) : anchor.replace(/"/g, '\\"');
  const target = document.querySelector(`#${escaped}, a[href="#${escaped}"]`) as HTMLElement | null;
  const headingEl = target?.id === anchor ? target : target?.parentElement;
  headingEl?.scrollIntoView({ block: "start", behavior: "smooth" });
}

function localContextReviewSuggestedDecision(doc: LocalKnowledgeDocument | null): LocalContextReviewDecision {
  if (!doc) return "unreviewed";
  const category = classifyMarkdownCandidate(doc);
  if (category === "skills") return "skill";
  if (category === "mcp") return "mcp";
  if (category === "project" || category === "handoff" || category === "important") return "project";
  if ((doc.concepts || []).some((concept) => /memory|preference|profile|长期|记忆/i.test(concept))) return "memory";
  if (isRecommendedMarkdown(doc)) return "project";
  return "unreviewed";
}

function localContextReviewHandoffText(
  doc: LocalKnowledgeDocument | null,
  decision: LocalContextReviewDecision,
  note: string,
  tx: (zh: string, en: string) => string,
) {
  if (!doc) return "";
  const label = localContextReviewDecisionLabel(decision, tx);
  const lines = [
    tx("# Agent Context Review", "# Agent Context Review"),
    "",
    `${tx("- 文档：", "- Document:")} ${doc.title || fileNameFromPath(doc.path)}`,
    `${tx("- 原始路径：", "- Original path:")} ${doc.path}`,
    `${tx("- 审查结论：", "- Review decision:")} ${label}`,
    `${tx("- 保存策略：", "- Save policy:")} ${tx("原文不自动改写；保存到 Vola 时创建 Hub 副本，默认不加入项目 Git。", "Do not auto-edit the original file; saving to Vola creates a Hub copy and does not add it to project Git by default.")}`,
    doc.summary ? `${tx("- AI 摘要：", "- AI summary:")} ${doc.summary}` : "",
    doc.concepts?.length ? `${tx("- 概念：", "- Concepts:")} ${doc.concepts.slice(0, 8).join(", ")}` : "",
    note.trim() ? `${tx("- 人工备注：", "- Human note:")} ${note.trim()}` : "",
    tx("- 下一步：请按审查结论把这份资料转成对应的 Agent 资产，执行前说明会写入哪里。", "- Next step: turn this document into the matching Agent asset and state where it will be written before acting."),
  ].filter(Boolean);
  return lines.join("\n");
}

function findFirstTreeDocument(node: LocalKnowledgeTreeNode): string {
  if (node.kind === "document" && node.path) return node.path;
  for (const child of node.children || []) {
    const path = findFirstTreeDocument(child);
    if (path) return path;
  }
  return "";
}

function statusTone(status: string | undefined) {
  const value = (status || "").toLowerCase();
  if (["active", "ok", "succeeded", "synced", "accepted", "low", "final", "handoff", "evidence", "observed"].includes(value)) return "ok";
  if (["paused", "warning", "deferred", "review_required", "manual_required", "possible", "medium", "intermediate", "log", "scheduled_unverified"].includes(value)) return "warn";
  if (["failed", "error", "high", "ignored", "needs_attention"].includes(value)) return "bad";
  return "neutral";
}

function confidenceLabel(value: number | undefined) {
  return Number.isFinite(value) ? `${Math.round((value || 0) * 100)}%` : "—";
}

function confidenceTone(value: number | undefined) {
  if (!Number.isFinite(value)) return "neutral";
  if ((value || 0) >= 0.75) return "ok";
  if ((value || 0) >= 0.6) return "warn";
  return "neutral";
}

function cleanPreviewText(value: string | undefined) {
  return (value || "")
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => line && !line.includes("\uFFFD"))
    .join("\n")
    .trim();
}

function shortPreview(value: string | undefined, limit = 150) {
  const text = cleanPreviewText(value);
  if (!text) return "";
  const runes = Array.from(text);
  if (runes.length <= limit) return text;
  return `${runes.slice(0, limit - 1).join("").trim()}…`;
}

function isMemoryActionable(item: CodexConsoleMemoryCandidate) {
  const status = (item.review_status || "review_required").toLowerCase();
  return status === "review_required" || status === "accepted" || status === "deferred";
}

function skillCandidateSaveMessage(
  result: CodexConsoleSkillCandidateSaveResponse,
  tx: (zh: string, en: string) => string,
) {
  if (result.status === "exists") {
    return result.message || tx("目标路径已有 Skill 草稿，Vola 没有覆盖。", "A skill draft already exists at the target path; Vola did not overwrite it.");
  }
  if (result.message?.includes("already saved")) {
    return tx(`Skill 草稿已存在：${result.skill_path}`, `Skill draft already exists: ${result.skill_path}`);
  }
  if (result.edited) {
    return tx(`已保存编辑后的 Skill 草稿：${result.skill_path}`, `Saved edited skill draft: ${result.skill_path}`);
  }
  return tx(`已保存为 Vola Skill 草稿：${result.skill_path}`, `Saved as Vola skill draft: ${result.skill_path}`);
}

function skillCandidateAssignMessage(
  result: CodexConsoleSkillCandidateAssignPreviewResponse,
  tx: (zh: string, en: string) => string,
) {
  if (result.status !== "assigned") {
    return result.message || tx("请先保存 Skill 草稿，再生成分配预览。", "Save the skill draft before creating an assignment preview.");
  }
  const agents = result.sync_preview?.agents || [];
  const managed = agents.filter((agent) => agent.supported).length;
  const exportOnly = agents.filter((agent) => !agent.supported || agent.support_status === "export_only").length;
  const conflict = agents.reduce((total, agent) => total + (agent.summary.conflict || 0), 0);
  return tx(
    `已加入 ${result.agent_ids.length || agents.length} 个 Agent 分配：${managed} 个可本地同步预览，${exportOnly} 个导出预览，冲突 ${conflict}。尚未写入本地目录。`,
    `Assigned to ${result.agent_ids.length || agents.length} Agent targets: ${managed} local sync preview, ${exportOnly} export preview, ${conflict} conflict. Nothing was written locally.`,
  );
}

function skillCandidateAgentName(agentID: string) {
  return SKILL_CANDIDATE_AGENT_OPTIONS.find((agent) => agent.id === agentID)?.name || agentID;
}

function orderedSkillCandidateAgentIDs(agentIDs: string[]) {
  const selected = new Set(agentIDs);
  return SKILL_CANDIDATE_AGENT_OPTIONS.filter((agent) => selected.has(agent.id)).map((agent) => agent.id);
}

function isArchivedSkillCandidate(item: CodexConsoleSkillCandidate) {
  return (item.status || "").toLowerCase() === "archived";
}

function skillCandidateStatusLabel(item: CodexConsoleSkillCandidate, tx: (zh: string, en: string) => string) {
  const status = (item.status || "").toLowerCase();
  if (!item.skill_path) return tx("未保存", "Not saved");
  if (status === "ready") return tx("已确认", "Ready");
  if (status === "archived") return tx("已归档", "Archived");
  if (item.edited) return tx("已编辑草稿", "Edited draft");
  return tx("Vola 草稿", "Vola draft");
}

function skillCandidateStatusTone(item: CodexConsoleSkillCandidate) {
  const status = (item.status || "").toLowerCase();
  if (status === "ready") return "ok";
  if (status === "archived") return "neutral";
  if (item.skill_path) return "warn";
  return "neutral";
}

function syncActionLabel(action: string, tx: (zh: string, en: string) => string) {
  if (action === "add") return tx("新增", "add");
  if (action === "update") return tx("更新", "update");
  if (action === "unchanged") return tx("相同", "same");
  if (action === "missing") return tx("本地多出", "extra");
  if (action === "conflict") return tx("冲突", "conflict");
  if (action === "delete") return tx("清理", "clean");
  if (action === "export") return tx("导出", "export");
  return action;
}

function handoverSaveMessage(
  result: CodexConsoleHandoverSaveResponse,
  tx: (zh: string, en: string) => string,
) {
  if (result.edited) {
    return tx(`已保存编辑后的项目交接文件：${result.path}`, `Saved edited project handover: ${result.path}`);
  }
  return result.message || tx(`已保存项目交接文件：${result.path}`, `Saved project handover: ${result.path}`);
}

function artifactRegistrySaveMessage(
  result: CodexConsoleArtifactRegistrySaveResponse,
  tx: (zh: string, en: string) => string,
) {
  if (result.message?.includes("already saved")) {
    return tx(`交付物索引已存在：${result.path}`, `Artifact registry already exists: ${result.path}`);
  }
  return result.message || tx(`已保存交付物索引：${result.path}`, `Saved artifact registry: ${result.path}`);
}

function artifactRegistryStatusLabel(
  status: string | undefined,
  tx: (zh: string, en: string) => string,
) {
  switch ((status || "not_saved").toLowerCase()) {
    case "saved":
      return tx("已保存到 Vola", "Saved to Vola");
    case "invalid":
      return tx("索引文件需要重建", "Registry file needs rebuilding");
    case "unsupported":
      return tx("索引版本不兼容", "Registry version is unsupported");
    case "exists":
      return tx("已有索引文件", "Registry file exists");
    case "failed":
      return tx("保存失败", "Save failed");
    default:
      return tx("尚未保存", "Not saved");
  }
}

function artifactRoleLabel(role: string | undefined, tx: (zh: string, en: string) => string) {
  switch ((role || "").toLowerCase()) {
    case "handoff-document":
      return tx("交接文档", "Handoff document");
    case "visual-evidence":
      return tx("视觉证据", "Visual evidence");
    case "preview-output":
      return tx("预览输出", "Preview output");
    case "structured-data":
      return tx("结构化数据", "Structured data");
    case "run-evidence":
      return tx("执行证据", "Run evidence");
    case "attachment":
      return tx("附件", "Attachment");
    default:
      return tx("项目文件", "Project file");
  }
}

function artifactReviewStatusLabel(status: string | undefined, tx: (zh: string, en: string) => string) {
  switch ((status || "").toLowerCase()) {
    case "final":
      return tx("最终交付物", "Final deliverable");
    case "handoff":
      return tx("交接材料", "Handoff material");
    case "evidence":
      return tx("验证证据", "Evidence");
    case "intermediate":
      return tx("中间文件", "Intermediate");
    case "log":
      return tx("运行记录", "Run log");
    case "ignored":
      return tx("忽略", "Ignored");
    default:
      return tx("未标记", "Unmarked");
  }
}

function artifactPreviewKindLabel(kind: string | undefined, tx: (zh: string, en: string) => string) {
  switch ((kind || "").toLowerCase()) {
    case "image":
      return tx("图片", "Image");
    case "html":
      return tx("HTML 预览", "HTML preview");
    case "markdown":
      return tx("Markdown", "Markdown");
    case "pdf":
      return tx("PDF", "PDF");
    case "document":
      return tx("文档", "Document");
    case "presentation":
      return tx("演示文稿", "Presentation");
    case "spreadsheet":
      return tx("表格", "Spreadsheet");
    case "data":
      return tx("数据文件", "Data file");
    case "text":
      return tx("文本", "Text");
    default:
      return tx("未知类型", "Unknown type");
  }
}

function artifactOpenStatusLabel(status: string | undefined, tx: (zh: string, en: string) => string) {
  switch ((status || "").toLowerCase()) {
    case "copy_path":
      return tx("可复制本机路径", "Local path can be copied");
    case "copy_relative_path":
      return tx("可复制项目相对路径", "Project-relative path can be copied");
    case "source_record_only":
      return tx("只有来源记录路径", "Only source record path is available");
    case "unavailable":
      return tx("不可打开", "Cannot be opened");
    default:
      return tx("未确认", "Unknown");
  }
}

function artifactOpenReason(item: CodexConsoleArtifact, tx: (zh: string, en: string) => string) {
  switch ((item.open_status || "").toLowerCase()) {
    case "copy_path":
      return tx(
        "Vola 记录了这个本机 artifact 路径。复制后用浏览器、预览或对应应用打开；Vola 不会自动读取任意本机文件。",
        "Vola recorded this local artifact path. Copy it and open it with a browser, preview app, or the matching local app. Vola does not auto-read arbitrary local files.",
      );
    case "copy_relative_path":
      return tx(
        "Codex 只留下项目相对路径。复制后到对应项目目录里打开；如果项目目录没有登记到 Vola，这里不会直接预览。",
        "Codex only captured a project-relative path. Copy it and open it from the matching project folder; Vola will not preview it directly unless that project is registered.",
      );
    case "source_record_only":
      return tx(
        "这条记录只有 Codex session 或来源记录路径，没有 artifact 文件路径。可以先复制来源记录路径，再人工追溯文件。",
        "This item only has a Codex session or source record path, not an artifact file path. Copy the source record path and trace the file manually.",
      );
    case "unavailable":
      return tx(
        "Codex 记录里没有可用的本机 artifact 路径，所以这里不能打开或预览。",
        "The Codex record does not include a usable local artifact path, so Vola cannot open or preview it here.",
      );
    default:
      return item.open_reason || tx("没有足够信息判断打开方式。", "There is not enough information to decide how to open it.");
  }
}

function artifactCopyPath(item: CodexConsoleArtifact) {
  return item.artifact_path || item.source_path || "";
}

function artifactCopyPathLabel(item: CodexConsoleArtifact, tx: (zh: string, en: string) => string) {
  if (item.artifact_path) return tx("复制 artifact 路径", "Copy artifact path");
  if (item.source_path) return tx("复制来源记录路径", "Copy source record path");
  return tx("没有可复制路径", "No path to copy");
}

const ARTIFACT_REVIEW_OPTIONS: Array<{
  status: CodexConsoleArtifactReviewStatus;
  zh: string;
  en: string;
}> = [
  { status: "final", zh: "最终交付物", en: "Final" },
  { status: "handoff", zh: "交接材料", en: "Handoff" },
  { status: "evidence", zh: "验证证据", en: "Evidence" },
  { status: "intermediate", zh: "中间文件", en: "Intermediate" },
  { status: "log", zh: "运行记录", en: "Log" },
  { status: "ignored", zh: "忽略", en: "Ignore" },
];

function automationHealthLabel(health: string | undefined, tx: (zh: string, en: string) => string) {
  switch ((health || "").toLowerCase()) {
    case "observed":
      return tx("最近运行过", "Recently observed");
    case "scheduled_unverified":
      return tx("有计划，待观察", "Scheduled, unverified");
    case "needs_attention":
      return tx("需要处理", "Needs attention");
    case "paused":
      return tx("已暂停", "Paused");
    default:
      return tx("未知", "Unknown");
  }
}

function artifactHandoffPrompt(item: CodexConsoleArtifact, tx: (zh: string, en: string) => string) {
  if (item.agent_instruction) return item.agent_instruction;
  const role = artifactRoleLabel(item.role, tx);
  return tx(
    `请先查看交付物「${item.name}」，把它当作${role}使用。继续任务前说明它是否是最终交付物、验证证据还是中间文件。`,
    `Review artifact "${item.name}" as ${role}. Before continuing, explain whether it is a final deliverable, verification evidence, or intermediate file.`,
  );
}

export default function CodexConsolePage() {
  const { locale, tx } = useI18n();
  const location = useLocation();
  const standaloneProjectDocs = location.pathname.startsWith("/project-docs");
  const [data, setData] = useState<CodexConsoleResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [consoleLoadAttempted, setConsoleLoadAttempted] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState("");
  const [view, setView] = useState<ConsoleView>(() => standaloneProjectDocs ? "context_index" : consoleViewFromSearch(location.search));
  const [selectedThreadID, setSelectedThreadID] = useState("");
  const [selectedRunID, setSelectedRunID] = useState("");
  const [selectedAutomationID, setSelectedAutomationID] = useState("");
  const [selectedArtifactID, setSelectedArtifactID] = useState("");
  const [selectedHookID, setSelectedHookID] = useState("");
  const [selectedMemoryID, setSelectedMemoryID] = useState("");
  const [selectedHandoverID, setSelectedHandoverID] = useState("");
  const [selectedSkillCandidateID, setSelectedSkillCandidateID] = useState("");
  const [copied, setCopied] = useState("");
  const [memorySyncing, setMemorySyncing] = useState<"" | "selected" | "all">("");
  const [memorySyncTarget, setMemorySyncTarget] = useState<CodexConsoleMemorySyncTarget>("profile");
  const [memorySyncProject, setMemorySyncProject] = useState("");
  const [memoryDraftContent, setMemoryDraftContent] = useState("");
  const [memoryConflictDraft, setMemoryConflictDraft] = useState("");
  const [memoryReviewing, setMemoryReviewing] = useState("");
  const [memoryConflictResolving, setMemoryConflictResolving] = useState<"" | CodexConsoleMemoryConflictResolution>("");
  const [memorySyncMessage, setMemorySyncMessage] = useState("");
  const [memorySyncError, setMemorySyncError] = useState("");
  const [noticeTarget, setNoticeTarget] = useState<"" | "memory" | "skills" | "projects" | "platforms" | "team">("");
  const [artifactSaving, setArtifactSaving] = useState(false);
  const [artifactReviewNote, setArtifactReviewNote] = useState("");
  const [handoverSaving, setHandoverSaving] = useState("");
  const [handoverDraftContent, setHandoverDraftContent] = useState("");
  const [skillSaving, setSkillSaving] = useState("");
  const [skillStatusUpdating, setSkillStatusUpdating] = useState("");
  const [skillDraftContent, setSkillDraftContent] = useState("");
  const [skillAssigning, setSkillAssigning] = useState("");
  const [skillAssignPreview, setSkillAssignPreview] = useState<CodexConsoleSkillCandidateAssignPreviewResponse | null>(null);
  const [skillAssignAgentIDs, setSkillAssignAgentIDs] = useState<SkillCandidateAgentID[]>(["codex"]);
  const [showArchivedSkillCandidates, setShowArchivedSkillCandidates] = useState(false);
  const [localKnowledgeIndex, setLocalKnowledgeIndex] = useState<LocalKnowledgeIndexResponse | null>(null);
  const [codexProjectDocsImport, setCodexProjectDocsImport] = useState<LocalCodexProjectDocsImportResponse | null>(null);
  const [localContextTrackedRoots, setLocalContextTrackedRoots] = useState<LocalLibraryTrackedRoot[]>([]);
  const [localContextScanning, setLocalContextScanning] = useState(false);
  const [localContextProgress, setLocalContextProgress] = useState<LocalContextProgress | null>(null);
  const [localContextTaskID, setLocalContextTaskID] = useState("");
  const [localContextTaskStatus, setLocalContextTaskStatus] = useState<LocalKnowledgeIndexTaskResponse | null>(null);
  const [localContextTaskCanceling, setLocalContextTaskCanceling] = useState(false);
  const [localGitStageUpdating, setLocalGitStageUpdating] = useState<"" | LocalGitStageAction>("");
  const [localContextError, setLocalContextError] = useState("");
  const [localContextQuery, setLocalContextQuery] = useState("");
  const [localContextSearchQuery, setLocalContextSearchQuery] = useState("");
  const [localContextSearchResults, setLocalContextSearchResults] = useState<LocalContextSearchResult[]>([]);
  const [localContextSearching, setLocalContextSearching] = useState(false);
  const [localContextCategory, setLocalContextCategory] = useState<LocalContextCategory | "all">("all");
  const [selectedLocalContextPaths, setSelectedLocalContextPaths] = useState<string[]>([]);
  const [activeLocalContextPath, setActiveLocalContextPath] = useState("");
  const [teams, setTeams] = useState<Team[]>([]);
  const [localDocumentUpload, setLocalDocumentUpload] = useState<LocalDocumentLibraryUploadResponse | null>(null);
  const [localDocumentUploading, setLocalDocumentUploading] = useState(false);
  const [localDocumentScope, setLocalDocumentScope] = useState<LocalDocumentSyncScope>(() => localDocumentScopeFromSearch(location.search));
  const [localDocumentPublicShare, setLocalDocumentPublicShare] = useState(false);
  const [localDocumentTeamID, setLocalDocumentTeamID] = useState("");
  const [activeDocumentReadStatus, setActiveDocumentReadStatus] = useState<LocalDocumentReadStatusResponse | null>(null);
  const [activeDocumentReadStatusLoading, setActiveDocumentReadStatusLoading] = useState(false);
  const [activeDocumentPreview, setActiveDocumentPreview] = useState<LocalDocumentPreviewResponse | null>(null);
  const [activeDocumentPreviewLoading, setActiveDocumentPreviewLoading] = useState(false);
  const [activeDocumentPreviewError, setActiveDocumentPreviewError] = useState("");
  const [localContextReviewDecisions, setLocalContextReviewDecisions] = useState<Record<string, string>>(() =>
    readLocalContextReviewRecord(LOCAL_CONTEXT_REVIEW_DECISIONS_KEY),
  );
  const [localContextReviewNotes, setLocalContextReviewNotes] = useState<Record<string, string>>(() =>
    readLocalContextReviewRecord(LOCAL_CONTEXT_REVIEW_NOTES_KEY),
  );
  const [availableAgents, setAvailableAgents] = useState<SkillAgentTarget[]>([
    { id: "codex", name: "Codex", platform: "codex", install_path_hint: "~/.agents/skills", supports_apply: true, export_supported: true },
    { id: "claude-code", name: "Claude Code", platform: "claude-code", install_path_hint: "~/.claude/skills", supports_apply: true, export_supported: true },
    { id: "cursor", name: "Cursor", platform: "cursor", install_path_hint: ".cursor/rules", supports_apply: false, export_supported: true },
    { id: "gemini-cli", name: "Gemini CLI", platform: "gemini-cli", install_path_hint: "Export package; manual GEMINI.md integration", supports_apply: false, export_supported: true },
  ]);
  const localDocumentShareToTeam = localDocumentScope === "team";

  useEffect(() => {
    if (!standaloneProjectDocs) return;
    setLocalDocumentScope(localDocumentScopeFromSearch(location.search));
  }, [location.search, standaloneProjectDocs]);
  const localContextProgressTimer = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (localContextProgressTimer.current) {
        window.clearTimeout(localContextProgressTimer.current);
      }
    };
  }, []);

  const clearLocalContextProgressTimer = () => {
    if (localContextProgressTimer.current) {
      window.clearTimeout(localContextProgressTimer.current);
      localContextProgressTimer.current = null;
    }
  };

  const setLocalContextProgressStep = (step: LocalContextProgress) => {
    clearLocalContextProgressTimer();
    setLocalContextProgress(step);
  };

  const startLocalContextProgress = (steps: LocalContextProgressStep[]) => {
    clearLocalContextProgressTimer();
    if (!steps.length) {
      setLocalContextProgress(null);
      return;
    }
    let index = 0;
    setLocalContextProgress(steps[0]);
    const schedule = () => {
      const delayMs = steps[index].delayMs;
      if (!delayMs || index >= steps.length - 1) return;
      localContextProgressTimer.current = window.setTimeout(() => {
        index += 1;
        setLocalContextProgress(steps[index]);
        schedule();
      }, delayMs);
    };
    schedule();
  };

  const agentOptions = useMemo(() => {
    return availableAgents.map((agent) => getAgentOptionsFromTarget(agent, tx));
  }, [availableAgents, locale]);

  useEffect(() => {
    setView(standaloneProjectDocs ? "context_index" : consoleViewFromSearch(location.search));
  }, [location.search, standaloneProjectDocs]);

  const localContextDocs = useMemo(() => {
    const docs = localKnowledgeIndex?.documents || [];
    const query = localContextQuery.trim().toLowerCase();
    return docs
      .filter((doc) => !doc.sensitive_candidate)
      .filter((doc) => localContextCategory === "all" || classifyMarkdownCandidate(doc) === localContextCategory)
      .filter((doc) => {
        if (!query) return true;
        return [
          doc.title,
          doc.path,
          doc.project_name,
          doc.project_path,
          doc.category,
          ...(doc.headings || []),
        ].join("\n").toLowerCase().includes(query);
      })
      .sort((left, right) => {
        const leftRecommended = isRecommendedMarkdown(left) ? 1 : 0;
        const rightRecommended = isRecommendedMarkdown(right) ? 1 : 0;
        if (rightRecommended !== leftRecommended) return rightRecommended - leftRecommended;
        if (localContextCategory === "all") {
          const orderDiff = localContextCategoryOrder(classifyMarkdownCandidate(left)) - localContextCategoryOrder(classifyMarkdownCandidate(right));
          if (orderDiff !== 0) return orderDiff;
        }
        return (right.score || 0) - (left.score || 0);
      });
  }, [localContextCategory, localContextQuery, localKnowledgeIndex]);

  const selectedLocalContextDocs = useMemo(() => {
    const selected = new Set(selectedLocalContextPaths);
    return (localKnowledgeIndex?.documents || []).filter((doc) => selected.has(doc.path));
  }, [localKnowledgeIndex?.documents, selectedLocalContextPaths]);

  const standaloneRecommendedPaths = useMemo(
    () => recommendedLocalContextPaths(localKnowledgeIndex?.documents || []),
    [localKnowledgeIndex?.documents],
  );

  const activeLocalContextDoc = useMemo(
    () => selectedKnowledgeDocument(localKnowledgeIndex, activeLocalContextPath) || localContextDocs[0] || null,
    [activeLocalContextPath, localContextDocs, localKnowledgeIndex],
  );

  const selectedLocalContextConcepts = useMemo(
    () => localKnowledgeConceptsForPaths(localKnowledgeIndex, selectedLocalContextPaths),
    [localKnowledgeIndex, selectedLocalContextPaths],
  );

  const selectedLocalContextPrompt = useMemo(
    () => buildLocalContextPrompt(selectedLocalContextDocs, tx),
    [selectedLocalContextDocs, locale],
  );
  const activeLocalContextReviewDecision = normalizeLocalContextReviewDecision(
    activeLocalContextDoc?.path ? localContextReviewDecisions[activeLocalContextDoc.path] : "",
  );
  const activeLocalContextReviewNote = activeLocalContextDoc?.path ? localContextReviewNotes[activeLocalContextDoc.path] || "" : "";

  const loadContextIndexShell = async () => {
    setError("");
    setLocalContextError("");
    try {
      const nextTeams = await api.getTeams();
      const writableTeams = (nextTeams || []).filter((team) => team.can_write);
      setTeams(writableTeams);
      setLocalDocumentTeamID((current) => writableTeams.some((team) => team.id === current) ? current : writableTeams[0]?.id || "");
    } catch {
      setTeams([]);
      setLocalDocumentTeamID("");
    }
    try {
      const trackedRootsResponse = await api.getLocalLibraryRoots();
      setLocalContextTrackedRoots(trackedRootsResponse?.roots || []);
    } catch {
      setLocalContextTrackedRoots([]);
    }
    try {
      await restoreLatestLocalContextIndex();
    } catch {
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  };

  const load = async (quiet = false) => {
    if (view === "context_index") {
      if (quiet) setRefreshing(true);
      else setLoading(true);
      await loadContextIndexShell();
      return;
    }
    if (quiet) setRefreshing(true);
    else setLoading(true);
    setConsoleLoadAttempted(true);
    setError("");
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort(), 15000);
    try {
      const next = await api.getCodexConsole(controller.signal);
      window.clearTimeout(timeout);
      setData(next);
      try {
        const assignmentsData = await api.getSkillAssignments();
        if (assignmentsData && assignmentsData.agents) {
          setAvailableAgents(assignmentsData.agents);
        }
      } catch (e) {
        console.warn("Failed to load skill assignments in CodexConsole", e);
      }
      try {
        const nextTeams = await api.getTeams();
        const writableTeams = (nextTeams || []).filter((team) => team.can_write);
        setTeams(writableTeams);
        setLocalDocumentTeamID((current) => writableTeams.some((team) => team.id === current) ? current : writableTeams[0]?.id || "");
      } catch (e) {
        setTeams([]);
        setLocalDocumentTeamID("");
      }
      setSelectedThreadID((current) => current || next.threads[0]?.id || "");
      setSelectedRunID((current) => current || next.runs[0]?.id || "");
      setSelectedAutomationID((current) => current || next.automations[0]?.id || "");
      setSelectedArtifactID((current) => current || next.artifacts[0]?.id || "");
      setSelectedHookID((current) => current || next.hooks[0]?.id || "");
      setSelectedMemoryID((current) => current || next.memory_candidates[0]?.id || "");
      setSelectedHandoverID((current) => current || next.handovers[0]?.id || "");
      setSelectedSkillCandidateID((current) => current || next.skill_candidates.find((item) => !isArchivedSkillCandidate(item))?.id || next.skill_candidates[0]?.id || "");
    } catch (err: any) {
      setError(err?.name === "AbortError"
        ? tx("整理本机 Codex 资料超时。可以重试，或先进入“项目文档”处理 Markdown。", "Organizing local Codex data timed out. Retry, or use Project Docs to work with Markdown first.")
        : err?.message || tx("加载 Codex Console 失败", "Failed to load Codex Console"));
    } finally {
      window.clearTimeout(timeout);
      setLoading(false);
      setRefreshing(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  useEffect(() => {
    if (view === "context_index" || data || loading || consoleLoadAttempted) return;
    void load();
  }, [view, data, loading, consoleLoadAttempted]);

  const selectedThread = useMemo(
    () => data?.threads.find((item) => item.id === selectedThreadID) || data?.threads[0] || null,
    [data?.threads, selectedThreadID],
  );
  const selectedRun = useMemo(
    () => data?.runs.find((item) => item.id === selectedRunID) || data?.runs[0] || null,
    [data?.runs, selectedRunID],
  );
  const selectedAutomation = useMemo(
    () => data?.automations.find((item) => item.id === selectedAutomationID) || data?.automations[0] || null,
    [data?.automations, selectedAutomationID],
  );
  const selectedArtifact = useMemo(
    () => data?.artifacts.find((item) => item.id === selectedArtifactID) || data?.artifacts[0] || null,
    [data?.artifacts, selectedArtifactID],
  );
  useEffect(() => {
    setArtifactReviewNote(selectedArtifact?.review_note || "");
  }, [selectedArtifact?.id, selectedArtifact?.review_note]);
  const selectedHook = useMemo(
    () => data?.hooks.find((item) => item.id === selectedHookID) || data?.hooks[0] || null,
    [data?.hooks, selectedHookID],
  );
  const selectedMemory = useMemo(
    () => data?.memory_candidates.find((item) => item.id === selectedMemoryID) || data?.memory_candidates[0] || null,
    [data?.memory_candidates, selectedMemoryID],
  );
  useEffect(() => {
    setMemoryDraftContent(cleanPreviewText(selectedMemory?.content));
  }, [selectedMemory?.id, selectedMemory?.content]);
  useEffect(() => {
    setMemoryConflictDraft(selectedMemory?.conflict ? buildMemoryConflictDraft(selectedMemory, tx) : "");
  }, [
    selectedMemory?.id,
    selectedMemory?.conflict?.existing_content,
    selectedMemory?.conflict?.candidate_content,
    selectedMemory?.content,
    locale,
  ]);
  const selectedHandover = useMemo(
    () => data?.handovers.find((item) => item.id === selectedHandoverID) || data?.handovers[0] || null,
    [data?.handovers, selectedHandoverID],
  );
  useEffect(() => {
    setHandoverDraftContent(selectedHandover ? buildHandoverDraft(selectedHandover, tx) : "");
  }, [
    selectedHandover?.id,
    selectedHandover?.saved_content,
    selectedHandover?.summary,
    selectedHandover?.latest_activity,
    locale,
  ]);
  const visibleSkillCandidates = useMemo(
    () => (data?.skill_candidates || []).filter((item) => showArchivedSkillCandidates || !isArchivedSkillCandidate(item)),
    [data?.skill_candidates, showArchivedSkillCandidates],
  );
  const archivedSkillCandidateCount = useMemo(
    () => (data?.skill_candidates || []).filter(isArchivedSkillCandidate).length,
    [data?.skill_candidates],
  );
  const selectedSkillCandidate = useMemo(
    () => visibleSkillCandidates.find((item) => item.id === selectedSkillCandidateID) || visibleSkillCandidates[0] || null,
    [visibleSkillCandidates, selectedSkillCandidateID],
  );
  useEffect(() => {
    setSkillDraftContent(cleanSkillDraftText(selectedSkillCandidate?.draft));
    setSkillAssignPreview(null);
  }, [selectedSkillCandidate?.id, selectedSkillCandidate?.draft]);
  const copySource = async (path: string | undefined) => {
    if (!path) return;
    await navigator.clipboard?.writeText(path);
    setCopied(path);
    window.setTimeout(() => setCopied(""), 1400);
  };

  const copyDraft = async (id: string, value: string) => {
    if (!value) return;
    const marker = `skill-draft:${id}`;
    await navigator.clipboard?.writeText(value);
    setCopied(marker);
    window.setTimeout(() => setCopied(""), 1400);
  };

  const copyText = async (marker: string, value: string) => {
    if (!value) return;
    await navigator.clipboard?.writeText(value);
    setCopied(marker);
    window.setTimeout(() => setCopied(""), 1400);
  };

  const clearLocalDocumentUploadResult = () => {
    if (!localDocumentUpload) return;
    setLocalDocumentUpload(null);
    setMemorySyncMessage("");
    setNoticeTarget("");
  };

  const applyLocalContextIndexSelection = (index: LocalKnowledgeIndexResponse) => {
    clearLocalDocumentUploadResult();
    const recommendedPaths = Array.from(new Set(recommendedLocalContextPaths(index.documents)));
    setSelectedLocalContextPaths(recommendedPaths);
    setActiveLocalContextPath(recommendedPaths[0] || index.documents[0]?.path || "");
    return recommendedPaths;
  };

  const loadLocalContextIndexTaskPages = async (taskID: string, restore = false) => {
    let index: LocalKnowledgeIndexResponse | null = null;
    let offset = 0;
    while (true) {
      const page = await api.getLocalLibraryIndexTaskPage(taskID, offset, LOCAL_CONTEXT_INDEX_PAGE_SIZE);
      setLocalContextTaskStatus(page.task);
      index = mergeLocalKnowledgeIndexPage(index, page.index);
      setLocalKnowledgeIndex(index);
      const loaded = index.documents.length;
      const total = Math.max(page.total || loaded, 1);
      setLocalContextProgressStep({
        percent: Math.min(99, 88 + Math.round((loaded / total) * 10)),
        title: restore ? tx("读取最近索引", "Loading recent index") : tx("读取索引结果", "Loading index results"),
        detail: tx(
          `已读取 ${loaded} / ${page.total} 个 Markdown，列表正在分批更新。`,
          `Loaded ${loaded} / ${page.total} Markdown files. The list is updating in pages.`,
        ),
        tone: "running",
      });
      if (page.next_offset === undefined || page.next_offset === null) break;
      offset = page.next_offset;
    }
    if (!index) {
      throw new Error(tx("建立本地知识索引失败", "Failed to build local knowledge index"));
    }
    return index;
  };

  const restoreLatestLocalContextIndex = async () => {
    if (localKnowledgeIndex || localContextScanning) return;
    try {
      const latest = await api.getLatestLocalLibraryIndexTask();
      setLocalContextTaskID(latest.id);
      setLocalContextTaskStatus(latest);
      if (latest.status !== "done") {
        setLocalContextProgressStep(localKnowledgeTaskProgress(latest, tx));
        return;
      }
      const index = await loadLocalContextIndexTaskPages(latest.id, true);
      const recommendedPaths = applyLocalContextIndexSelection(index);
      setLocalContextProgressStep({
        percent: 100,
        title: tx("已恢复最近索引", "Recent index restored"),
        detail: tx(
          `已恢复 ${index.documents.length} 个 Markdown，已选中 ${recommendedPaths.length} 个推荐文档。`,
          `Restored ${index.documents.length} Markdown files and selected ${recommendedPaths.length} recommended files.`,
        ),
        tone: "done",
      });
    } catch {
      setLocalContextTaskID("");
      setLocalContextTaskStatus(null);
    }
  };

  const buildLocalContextIndexFromRoots = async (rootsList: LocalLibraryTrackedRoot[]) => {
    const trackedRoots = rootsList
      .filter((root) => !root.disabled)
      .map((root) => `${root.path || ""}`.trim())
      .filter(Boolean);
    const scanRoots = trackedRoots.slice(0, LOCAL_CONTEXT_MAX_PROJECTS);
    const request = { max_markdown: LOCAL_CONTEXT_MAX_MARKDOWN, max_projects: LOCAL_CONTEXT_MAX_PROJECTS };
    setLocalKnowledgeIndex(null);
    const started = await api.startLocalLibraryIndexTask(request);
    setLocalContextTaskID(started.id);
    setLocalContextTaskStatus(started);
    setLocalContextProgressStep(localKnowledgeTaskProgress(started, tx));
    let task = started;
    while (task.status !== "done") {
      if (task.status === "failed") {
        throw new Error(task.error || tx("建立本地知识索引失败", "Failed to build local knowledge index"));
      }
      if (task.status === "canceled") {
        const err = new Error(tx("扫描已取消", "Scan canceled"));
        (err as any).localContextCanceled = true;
        throw err;
      }
      await waitLocalContext(700);
      task = await api.getLocalLibraryIndexTask(started.id);
      setLocalContextTaskStatus(task);
      setLocalContextProgressStep(localKnowledgeTaskProgress(task, tx));
    }
    const index = await loadLocalContextIndexTaskPages(started.id);
    const recommendedPaths = applyLocalContextIndexSelection(index);
    return { index, trackedRoots: scanRoots, recommendedPaths };
  };

  const scanLocalContextIndex = async () => {
    setLocalContextScanning(true);
    setLocalContextError("");
    setMemorySyncMessage("");
    setNoticeTarget("");
    setLocalContextTaskID("");
    setLocalContextTaskStatus(null);
    setLocalContextTaskCanceling(false);
    startLocalContextProgress([
      {
        percent: 12,
        title: tx("读取扫描范围", "Reading scan scope"),
        detail: tx("正在读取 Vola 已登记的项目目录。", "Reading project folders registered in Vola."),
        tone: "running",
        delayMs: 600,
      },
      {
        percent: 38,
        title: tx("读取项目 Markdown", "Reading project Markdown"),
        detail: tx("优先读取已登记项目目录；自动扫描不读桌面、文稿、下载、音乐、图片和系统应用。", "Reading registered project folders first; automatic scanning skips Desktop, Documents, Downloads, Music, Pictures, and system apps."),
        tone: "running",
        delayMs: 1200,
      },
      {
        percent: 68,
        title: tx("建立 Markdown 索引", "Building Markdown index"),
        detail: tx("提取标题、概念、链接和反向链接。", "Extracting headings, concepts, links, and backlinks."),
        tone: "running",
        delayMs: 1400,
      },
      {
        percent: 86,
        title: tx("推荐可保存资料", "Recommending files to save"),
        detail: tx("正在生成文档列表和推荐选择。", "Generating the document list and recommended selection."),
        tone: "running",
      },
    ]);
    try {
      const trackedRootsResponse = await api.getLocalLibraryRoots().catch(() => null);
      const trackedRootsList = trackedRootsResponse?.roots || [];
      setLocalContextTrackedRoots(trackedRootsList);
      const { index, trackedRoots } = await buildLocalContextIndexFromRoots(trackedRootsList);
      setMemorySyncMessage(tx(
        trackedRoots.length
          ? `已按 ${trackedRoots.length} 个已登记目录建立 ${index.documents.length} 个 Markdown 的知识索引，识别 ${index.concepts.length} 个概念。`
          : `已建立 ${index.documents.length} 个 Markdown 的知识索引，识别 ${index.concepts.length} 个概念。`,
        trackedRoots.length
          ? `Indexed ${index.documents.length} Markdown files from ${trackedRoots.length} registered project folders and detected ${index.concepts.length} concepts.`
          : `Indexed ${index.documents.length} Markdown files and detected ${index.concepts.length} concepts.`,
      ));
      setLocalContextProgressStep({
        percent: 100,
        title: tx("Markdown 已整理好", "Markdown is ready"),
        detail: tx(
          `已建立 ${index.documents.length} 个 Markdown 的索引，可以保存所选资料到 Vola。`,
          `Indexed ${index.documents.length} Markdown files.`,
        ),
        tone: "done",
      });
    } catch (err: any) {
      if (err?.localContextCanceled) {
        setLocalContextError("");
        setLocalContextProgressStep({
          percent: 100,
          title: tx("已取消扫描", "Scan canceled"),
          detail: tx("本次 Markdown 索引任务已停止，可以重新扫描。", "This Markdown index task stopped. You can scan again."),
          tone: "idle",
        });
        return;
      }
      const message = friendlyLocalContextError(err, tx("建立本地知识索引失败", "Failed to build local knowledge index"), tx);
      setLocalContextError(message);
      setLocalContextProgressStep({
        percent: 100,
        title: tx("整理目录失败", "Folder organization failed"),
        detail: message,
        tone: "error",
      });
    } finally {
      setLocalContextScanning(false);
    }
  };

  const importCodexProjectDocs = async () => {
    setLocalContextScanning(true);
    setLocalContextError("");
    setMemorySyncMessage("");
    setNoticeTarget("");
    setLocalContextTaskID("");
    setLocalContextTaskStatus(null);
    setLocalContextTaskCanceling(false);
    startLocalContextProgress([
      {
        percent: 10,
        title: tx("读取 Codex 项目", "Reading Codex projects"),
        detail: tx("正在读取 Codex 记录里的项目目录。", "Reading project folders from Codex records."),
        tone: "running",
        delayMs: 700,
      },
      {
        percent: 28,
        title: tx("登记扫描范围", "Registering scan scope"),
        detail: tx("只登记非保护区里的项目目录；桌面、文稿、下载、音乐、图片和系统目录会跳过。", "Registering only project folders outside protected areas; Desktop, Documents, Downloads, Music, Pictures, and system folders are skipped."),
        tone: "running",
        delayMs: 900,
      },
      {
        percent: 46,
        title: tx("扫描 Markdown", "Scanning Markdown"),
        detail: tx("读取已登记项目目录里的 Markdown；原始文件保持不变，受保护目录不会自动展开。", "Reading Markdown from registered project folders; source files stay untouched and protected folders are not expanded automatically."),
        tone: "running",
        delayMs: 1300,
      },
      {
        percent: 76,
        title: tx("推荐资料包", "Preparing doc pack"),
        detail: tx("正在挑出 README、AGENTS、docs、交接和验收类文档。", "Finding README, AGENTS, docs, handoff, and verification files."),
        tone: "running",
      },
    ]);
    try {
      const result = await api.importCodexProjectDocs({ max_markdown: LOCAL_CONTEXT_MAX_MARKDOWN, max_projects: LOCAL_CONTEXT_MAX_PROJECTS });
      const payload = result.data;
      setLocalContextTrackedRoots(payload.tracked_roots || []);
      setLocalContextProgressStep({
        percent: 52,
        title: tx("扫描项目 Markdown", "Scanning project Markdown"),
        detail: tx(
          `已登记 ${payload.tracked_roots.length} 个目录，正在建立 Markdown 索引。`,
          `Registered ${payload.tracked_roots.length} folders; building the Markdown index now.`,
        ),
        tone: "running",
      });
      const { index, trackedRoots, recommendedPaths } = await buildLocalContextIndexFromRoots(payload.tracked_roots || []);
      setCodexProjectDocsImport({ ...payload, knowledge_index: index });
      setMemorySyncMessage(tx(
        `已从 Codex 登记 ${payload.added_roots.length} 个新项目目录，并从 ${trackedRoots.length || "默认"} 个扫描范围找到 ${index.documents.length} 个 Markdown。已推荐 ${recommendedPaths.length} 个，可直接保存到 Vola。`,
        `Registered ${payload.added_roots.length} new Codex project folders and found ${index.documents.length} Markdown files from ${trackedRoots.length || "default"} scan scope. ${recommendedPaths.length} are recommended and ready to save to Vola.`,
      ));
      setLocalContextProgressStep({
        percent: 100,
        title: tx("Markdown 已整理好", "Markdown is ready"),
        detail: tx(
          `当前共有 ${payload.tracked_roots.length} 个已登记目录，已选中 ${recommendedPaths.length} 个推荐文档。现在可以保存到 Vola 文档库。`,
          `${payload.tracked_roots.length} folders are registered, with ${recommendedPaths.length} recommended files selected. You can save them to the Vola document library now.`,
        ),
        tone: "done",
      });
      setNoticeTarget("");
    } catch (err: any) {
      if (err?.localContextCanceled) {
        setLocalContextError("");
        setLocalContextProgressStep({
          percent: 100,
          title: tx("已取消扫描", "Scan canceled"),
          detail: tx("本次 Markdown 索引任务已停止，可以重新扫描。", "This Markdown index task stopped. You can scan again."),
          tone: "idle",
        });
        return;
      }
      const message = friendlyLocalContextError(err, tx("整理 Codex 项目文档失败", "Failed to organize Codex project docs"), tx);
      setLocalContextError(message);
      setLocalContextProgressStep({
        percent: 100,
        title: tx("导入失败", "Import failed"),
        detail: message,
        tone: "error",
      });
    } finally {
      setLocalContextScanning(false);
    }
  };

  const cancelLocalContextIndexTask = async () => {
    if (!localContextTaskID) return;
    setLocalContextTaskCanceling(true);
    setLocalContextError("");
    try {
      const task = await api.cancelLocalLibraryIndexTask(localContextTaskID);
      setLocalContextTaskStatus(task);
      setLocalContextProgressStep(localKnowledgeTaskProgress(task, tx));
    } catch (err: any) {
      setLocalContextError(friendlyLocalContextError(err, tx("取消扫描失败", "Failed to cancel scan"), tx));
    } finally {
      setLocalContextTaskCanceling(false);
    }
  };

  const toggleLocalContextPath = (path: string) => {
    clearLocalDocumentUploadResult();
    if (selectedLocalContextPaths.includes(path)) {
      setSelectedLocalContextPaths((current) => current.filter((item) => item !== path));
      setLocalContextError("");
      return;
    }
    if (selectedLocalContextPaths.length >= 5) {
      setLocalContextError(tx("一次最多选择 5 篇资料。先取消一篇，再选择其他资料。", "Choose up to 5 files at a time. Deselect one before choosing another."));
      return;
    }
    setSelectedLocalContextPaths((current) => current.includes(path) ? current : [...current, path].slice(0, 5));
    setLocalContextError("");
  };

  const updateLocalContextReviewDecision = (path: string, decision: LocalContextReviewDecision) => {
    if (!path) return;
    setLocalContextReviewDecisions((current) => {
      const next = { ...current };
      if (decision === "unreviewed") delete next[path];
      else next[path] = decision;
      writeLocalContextReviewRecord(LOCAL_CONTEXT_REVIEW_DECISIONS_KEY, next);
      return next;
    });
  };

  const updateLocalContextReviewNote = (path: string, note: string) => {
    if (!path) return;
    setLocalContextReviewNotes((current) => {
      const next = { ...current };
      const cleanNote = note.slice(0, 2000);
      if (cleanNote.trim()) next[path] = cleanNote;
      else delete next[path];
      writeLocalContextReviewRecord(LOCAL_CONTEXT_REVIEW_NOTES_KEY, next);
      return next;
    });
  };

  const selectRecommendedLocalContext = () => {
    clearLocalDocumentUploadResult();
    const recommended = recommendedLocalContextPaths(localContextDocs);
    setSelectedLocalContextPaths(Array.from(new Set(recommended)));
    setLocalContextError("");
  };

  const selectVisibleLocalContext = () => {
    clearLocalDocumentUploadResult();
    setSelectedLocalContextPaths(Array.from(new Set(localContextDocs.slice(0, 5).map((doc) => doc.path))));
    setLocalContextError("");
  };

  const persistLocalDocumentScope = async (result: LocalDocumentLibraryUploadResponse, scope: LocalDocumentSyncScope) => {
    let policyNode: { content?: string; checksum?: string } | null = null;
    try {
      policyNode = await api.getTree(LOCAL_ASSET_POLICY_PATH);
    } catch (err: any) {
      const message = String(err?.message || err || "");
      if (err?.status === 404 || /not found|不存在/i.test(message)) policyNode = null;
      else throw err;
    }
    let policies: Record<string, LocalDocumentSyncScope> = {};
    const parsed = JSON.parse(policyNode?.content || "{}");
    if (parsed?.policies && typeof parsed.policies === "object" && !Array.isArray(parsed.policies)) {
      policies = parsed.policies;
    }
    result.files.forEach((file) => {
      policies[`document:${file.hub_path}`] = scope;
    });
    await api.writeTree(LOCAL_ASSET_POLICY_PATH, {
      content: `${JSON.stringify({ version: "vola.asset-policies/v1", policies }, null, 2)}\n`,
      mimeType: "application/json",
      expectedChecksum: policyNode?.checksum,
      metadata: {
        source: "vola-project-docs",
        asset_type: "sync_policy",
        sync_channel: "vola-cloud",
        exclude_from_git: true,
        portable_copy: true,
      },
    });
  };

  const saveSelectedLocalDocuments = async (explicitDocs?: LocalKnowledgeDocument[]) => {
    const docsToSave = explicitDocs?.length ? explicitDocs : selectedLocalContextDocs;
    if (!docsToSave.length) {
      setLocalContextError(tx("先选择要保存的 Markdown。", "Select Markdown files to save first."));
      return;
    }
    if (docsToSave.length > 5) {
      setLocalContextError(tx("一次最多保存 5 篇项目资料。", "Save up to 5 project files at a time."));
      return;
    }
    if (localDocumentShareToTeam && !localDocumentTeamID) {
      setLocalContextError(tx("选择一个团队后再分享。", "Choose a team before sharing."));
      return;
    }
    setLocalDocumentUploading(true);
    setLocalContextError("");
    setMemorySyncMessage("");
    setMemorySyncError("");
    setNoticeTarget("");
    try {
      const result = await api.uploadLocalDocuments({
        paths: docsToSave.map((doc) => doc.path),
        share_to_team: localDocumentShareToTeam,
        team_id: localDocumentShareToTeam ? localDocumentTeamID : undefined,
        create_public_share: localDocumentPublicShare,
        share_title: docsToSave.length === 1
          ? docsToSave[0].title
          : tx("Vola Markdown 文档分享", "Vola Markdown document share"),
      });
      let scopeWarning = "";
      try {
        await persistLocalDocumentScope(result, localDocumentScope);
        window.sessionStorage.removeItem("vola.pending-sync-scope");
      } catch (err: any) {
        scopeWarning = tx(
          " 文档副本已保存，但同步范围记录失败；请到资料页重新选择范围。",
          " The document copies were saved, but the sync scope could not be recorded. Choose it again in Library.",
        );
        console.error("Failed to persist local document scope", err);
      }
      setLocalDocumentUpload(result);
      setMemorySyncMessage(tx(
        `已保存 ${result.files.length} 个 Markdown 到 Vola 文档库${localDocumentScope === "local_only" ? "，范围为仅本机" : result.team_root ? "，范围为团队共享" : "，范围为我的设备"}${result.public_share ? "，公开只读分享已生成" : ""}。`,
        `Saved ${result.files.length} Markdown files to the Vola document library for ${localDocumentScope === "local_only" ? "this device only" : result.team_root ? "the team" : "your devices"}${result.public_share ? ", and created a public read-only share" : ""}.`,
      ) + scopeWarning);
      setNoticeTarget(result.team_root ? "team" : "projects");
    } catch (err: any) {
      setLocalContextError(friendlyLocalContextError(err, tx("保存到文档库失败", "Failed to save to the document library"), tx));
    } finally {
      setLocalDocumentUploading(false);
    }
  };

  const updateLocalGitStage = async (paths: string[], action: LocalGitStageAction) => {
    const cleanPaths = Array.from(new Set(paths.map((path) => `${path || ""}`.trim()).filter(Boolean)));
    if (!cleanPaths.length) {
      setLocalContextError(tx("请选择要处理的 Markdown。", "Select Markdown files first."));
      return;
    }
    setLocalGitStageUpdating(action);
    setLocalContextError("");
    setMemorySyncMessage("");
    setMemorySyncError("");
    setNoticeTarget("");
    try {
      const result = await api.updateLocalLibraryGitStage({ paths: cleanPaths, action });
      setLocalKnowledgeIndex((current) => mergeLocalKnowledgeGitStatuses(current, result.files));
      const stagedCount = result.files.filter((item) => item.git_staged).length;
      const warningText = result.warnings?.length
        ? tx(`其中 ${result.warnings.length} 个提醒：${result.warnings[0]}`, `${result.warnings.length} warning(s): ${result.warnings[0]}`)
        : "";
      setMemorySyncMessage(tx(
        action === "stage"
          ? `已处理 ${cleanPaths.length} 个 Markdown，当前 ${stagedCount} 个在项目 Git 暂存区。${warningText ? ` ${warningText}` : ""}`
          : `已处理 ${cleanPaths.length} 个 Markdown，已从项目 Git 暂存区移出。${warningText ? ` ${warningText}` : ""}`,
        action === "stage"
          ? `Processed ${cleanPaths.length} Markdown file(s); ${stagedCount} are now staged in project Git.${warningText ? ` ${warningText}` : ""}`
          : `Processed ${cleanPaths.length} Markdown file(s); they were removed from the project Git staging area.${warningText ? ` ${warningText}` : ""}`,
      ));
    } catch (err: any) {
      setLocalContextError(friendlyLocalContextError(err, tx("更新项目 Git 暂存区失败", "Failed to update project Git staging"), tx));
    } finally {
      setLocalGitStageUpdating("");
    }
  };

  const openLocalKnowledgePath = (path: string) => {
    if (!path) return;
    setActiveLocalContextPath(path);
  };

  useEffect(() => {
    if (!activeLocalContextDoc?.path) {
      setActiveDocumentReadStatus(null);
      return;
    }
    let cancelled = false;
    setActiveDocumentReadStatusLoading(true);
    api.getLocalDocumentReadStatus(activeLocalContextDoc.path)
      .then((status) => {
        if (!cancelled) setActiveDocumentReadStatus(status);
      })
      .catch(() => {
        if (!cancelled) setActiveDocumentReadStatus(null);
      })
      .finally(() => {
        if (!cancelled) setActiveDocumentReadStatusLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [activeLocalContextDoc?.path]);

  useEffect(() => {
    if (!activeLocalContextDoc?.path) {
      setActiveDocumentPreview(null);
      setActiveDocumentPreviewError("");
      setActiveDocumentPreviewLoading(false);
      return;
    }
    let cancelled = false;
    setActiveDocumentPreviewLoading(true);
    setActiveDocumentPreviewError("");
    api.getLocalDocumentPreview(activeLocalContextDoc.path)
      .then((preview) => {
        if (!cancelled) setActiveDocumentPreview(preview);
      })
      .catch((err: any) => {
        if (cancelled) return;
        setActiveDocumentPreview(null);
        setActiveDocumentPreviewError(friendlyLocalDocumentPreviewError(err, tx("预览 Markdown 失败", "Failed to preview Markdown"), tx));
      })
      .finally(() => {
        if (!cancelled) setActiveDocumentPreviewLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [activeLocalContextDoc?.path, locale]);

  const addTrackedRootSuggestion = async (path: string, label?: string) => {
    const current = localContextTrackedRoots || [];
    if (current.some((item) => item.path === path)) {
      setMemorySyncMessage(tx("这个项目目录已经登记过了。", "This project folder is already registered."));
      setNoticeTarget("projects");
      return;
    }
    try {
      const response = await api.updateLocalLibraryRoots({
        roots: [
          ...current.map((item) => ({
            path: item.path,
            label: item.label || "",
            disabled: !!item.disabled,
            exclude_patterns: item.exclude_patterns || [],
          })),
          { path, label: label || "", disabled: false, exclude_patterns: [] },
        ],
      });
      setLocalContextTrackedRoots(response.roots || []);
      await scanLocalContextIndex();
      setMemorySyncMessage(tx("已登记项目目录，并重新整理 Markdown 索引。", "Registered the project folder and rebuilt the Markdown index."));
      setNoticeTarget("projects");
      if (activeLocalContextDoc?.path) {
        try {
          const status = await api.getLocalDocumentReadStatus(activeLocalContextDoc.path);
          setActiveDocumentReadStatus(status);
        } catch {}
      }
    } catch (err: any) {
      setLocalContextError(friendlyLocalContextError(err, tx("保存项目目录失败", "Failed to save project folder"), tx));
    }
  };

  const pickTrackedRootDirectory = async () => {
    setLocalContextError("");
    try {
      const selected = await pickLocalDirectory();
      if (!selected) return;
      await addTrackedRootSuggestion(selected, fileNameFromPath(selected));
    } catch (err: any) {
      setLocalContextError(err?.message || tx("选择目录失败。请在桌面端使用这个功能。", "Failed to choose a directory. Use this feature in the desktop app."));
    }
  };

  const searchLatestLocalContext = async () => {
    const query = localContextSearchQuery.trim();
    if (!query) {
      setLocalContextError(tx("请输入要搜索的本地资料问题或关键词。", "Enter a local material question or keyword to search."));
      return;
    }
    setLocalContextSearching(true);
    setLocalContextError("");
    try {
      const response = await api.searchLocalContext({ query, limit: 8 });
      setLocalContextSearchResults(response.results || []);
    } catch (err: any) {
      setLocalContextError(friendlyLocalContextError(err, tx("搜索本地上下文失败", "Failed to search local context"), tx));
    } finally {
      setLocalContextSearching(false);
    }
  };

  const saveArtifactRegistry = async (artifactReviews?: Record<string, CodexConsoleArtifactReviewRequest>) => {
    setArtifactSaving(true);
    setMemorySyncMessage("");
    setNoticeTarget("");
    setMemorySyncError("");
    try {
      const result = await api.saveCodexConsoleArtifacts({
        overwrite: true,
        ...(artifactReviews ? { artifact_reviews: artifactReviews } : {}),
      });
      setMemorySyncMessage(artifactRegistrySaveMessage(result, tx));
      setNoticeTarget("platforms");
      await load(true);
    } catch (err: any) {
      setMemorySyncError(err?.message || tx("保存交付物索引失败", "Failed to save artifact registry"));
    } finally {
      setArtifactSaving(false);
    }
  };

  const markArtifact = async (id: string, status: CodexConsoleArtifactReviewStatus) => {
    if (!id) return;
    await saveArtifactRegistry({
      [id]: {
        review_status: status,
        review_note: artifactReviewNote.trim(),
      },
    });
  };

  const saveArtifactReviewNote = async (id: string, status: string | undefined, note: string) => {
    if (!id) return;
    await saveArtifactRegistry({
      [id]: {
        review_status: status || undefined,
        review_note: note.trim(),
      },
    });
  };

  const saveSkillCandidate = async (id: string, draftOverride: string) => {
    if (!id) return;
    setSkillSaving(id);
    setMemorySyncMessage("");
    setNoticeTarget("");
    setMemorySyncError("");
    try {
      const result = await api.saveCodexConsoleSkillCandidate({
        id,
        draft_override: cleanSkillDraftText(draftOverride),
        overwrite: !!selectedSkillCandidate?.skill_path,
      });
      setMemorySyncMessage(skillCandidateSaveMessage(result, tx));
      setNoticeTarget("skills");
      await load(true);
    } catch (err: any) {
      setMemorySyncError(err?.message || tx("保存 Skill 草稿失败", "Failed to save skill draft"));
    } finally {
      setSkillSaving("");
    }
  };

  const updateSkillCandidateStatus = async (id: string, status: "draft" | "ready" | "archived") => {
    if (!id) return;
    setSkillStatusUpdating(status);
    setMemorySyncMessage("");
    setNoticeTarget("");
    setMemorySyncError("");
    try {
      const result = await api.updateCodexConsoleSkillCandidateStatus({ id, status });
      if (result.status === "not_saved") {
        setMemorySyncError(result.message || tx("请先保存 Skill 草稿。", "Save the skill draft first."));
        return;
      }
      const message =
        status === "ready"
          ? tx("已标记为可分配 Skill。", "Marked as ready for assignment.")
          : status === "archived"
            ? tx("已归档。默认列表会隐藏这条草稿，但不会删除文件。", "Archived. The default list hides this draft without deleting files.")
            : tx("已恢复为草稿状态。", "Restored to draft status.");
      setMemorySyncMessage(message);
      setNoticeTarget("skills");
      await load(true);
    } catch (err: any) {
      setMemorySyncError(err?.message || tx("更新 Skill 草稿状态失败", "Failed to update skill draft status"));
    } finally {
      setSkillStatusUpdating("");
    }
  };

  const toggleSkillAssignAgent = (agentID: SkillCandidateAgentID) => {
    setSkillAssignPreview(null);
    setSkillAssignAgentIDs((current) => {
      if (current.includes(agentID)) {
        if (current.length <= 1) return current;
        return current.filter((id) => id !== agentID);
      }
      return orderedSkillCandidateAgentIDs([...current, agentID]) as SkillCandidateAgentID[];
    });
  };

  const assignSkillCandidateToAgents = async (id: string, agentIDs: string[]) => {
    if (!id) return;
    const selectedAgentIDs = orderedSkillCandidateAgentIDs(agentIDs);
    if (selectedAgentIDs.length === 0) {
      setMemorySyncError(tx("至少选择一个 Agent。", "Select at least one Agent."));
      return;
    }
    setSkillAssigning(id);
    setMemorySyncMessage("");
    setNoticeTarget("");
    setMemorySyncError("");
    try {
      const result = await api.assignCodexConsoleSkillCandidate({ id, agent_ids: selectedAgentIDs });
      setSkillAssignPreview(result);
      setMemorySyncMessage(skillCandidateAssignMessage(result, tx));
      setNoticeTarget("skills");
    } catch (err: any) {
      setMemorySyncError(err?.message || tx("生成 Skill 分配预览失败", "Failed to create skill assignment preview"));
    } finally {
      setSkillAssigning("");
    }
  };

  const saveHandover = async (id: string, contentOverride: string) => {
    if (!id) return;
    setHandoverSaving(id);
    setMemorySyncMessage("");
    setNoticeTarget("");
    setMemorySyncError("");
    try {
      const result = await api.saveCodexConsoleHandover({ id, content_override: cleanHandoverDraftText(contentOverride) });
      setMemorySyncMessage(handoverSaveMessage(result, tx));
      setNoticeTarget("projects");
      await load(true);
    } catch (err: any) {
      setMemorySyncError(err?.message || tx("保存项目交接文件失败", "Failed to save project handover"));
    } finally {
      setHandoverSaving("");
    }
  };

  const syncMemoryCandidates = async (all: boolean) => {
    if (!all && !selectedMemory?.id) return;
    const project = memorySyncProject.trim();
    const draft = memoryDraftContent.trim();
    const original = cleanPreviewText(selectedMemory?.content).trim();
    if (memorySyncTarget === "project" && !project) {
      setMemorySyncError(tx("同步到项目时需要填写项目名。", "Project name is required when syncing to project context."));
      return;
    }
    if (!all && !draft) {
      setMemorySyncError(tx("候选记忆内容不能为空。", "Memory candidate content cannot be empty."));
      return;
    }
    setMemorySyncing(all ? "all" : "selected");
    setMemorySyncMessage("");
    setNoticeTarget("");
    setMemorySyncError("");
    try {
      const result = await api.syncCodexConsoleMemory({
        ...(all ? { all: true } : { ids: [selectedMemory?.id || ""] }),
        target: memorySyncTarget,
        ...(memorySyncTarget === "project" ? { project } : {}),
        ...(!all && selectedMemory?.id && draft !== original ? { content_overrides: { [selectedMemory.id]: draft } } : {}),
      });
      const skipped = result.skipped > 0 ? tx(`，${result.skipped} 条跳过`, `, ${result.skipped} skipped`) : "";
      const failed = result.failed > 0 ? tx(`，${result.failed} 条失败`, `, ${result.failed} failed`) : "";
      const targetText = memorySyncTarget === "project"
        ? tx("项目上下文", "project context")
        : memorySyncTarget === "people"
          ? tx("People memory", "people memory")
          : tx("长期记忆", "profile memory");
      setMemorySyncMessage(tx(
        `已同步 ${result.synced} 条到${targetText}${skipped}${failed}。`,
        `Synced ${result.synced} items to ${targetText}${skipped}${failed}.`,
      ));
      setNoticeTarget("memory");
      const firstIssue = result.items.find((item) => item.status !== "synced" && item.message);
      if (firstIssue?.message) {
        setMemorySyncError(firstIssue.message);
      }
      await load(true);
    } catch (err: any) {
      setMemorySyncError(err?.message || tx("同步记忆失败", "Failed to sync memory"));
    } finally {
      setMemorySyncing("");
    }
  };

  const reviewMemoryCandidate = async (status: "accepted" | "ignored" | "deferred" | "review_required") => {
    if (!selectedMemory?.id) return;
    setMemoryReviewing(status);
    setMemorySyncMessage("");
    setNoticeTarget("");
    setMemorySyncError("");
    try {
      const result = await api.reviewCodexConsoleMemory({ ids: [selectedMemory.id], status });
      const failed = result.failed > 0 ? tx(`，${result.failed} 条失败`, `, ${result.failed} failed`) : "";
      setMemorySyncMessage(tx(`已更新 ${result.updated} 条记忆候选${failed}。`, `Updated ${result.updated} memory candidates${failed}.`));
      setNoticeTarget("memory");
      const firstIssue = result.items.find((item) => item.status === "failed" && item.message);
      if (firstIssue?.message) setMemorySyncError(firstIssue.message);
      await load(true);
    } catch (err: any) {
      setMemorySyncError(err?.message || tx("更新记忆候选失败", "Failed to update memory candidate"));
    } finally {
      setMemoryReviewing("");
    }
  };

  const resolveMemoryConflict = async (resolution: CodexConsoleMemoryConflictResolution) => {
    if (!selectedMemory?.id || !selectedMemory.conflict) return;
    const mergedContent = memoryConflictDraft.trim();
    if (resolution === "merge" && !mergedContent) {
      setMemorySyncError(tx("合并后的记忆内容不能为空。", "Merged memory content cannot be empty."));
      return;
    }
    setMemoryConflictResolving(resolution);
    setMemorySyncMessage("");
    setNoticeTarget("");
    setMemorySyncError("");
    try {
      const result = await api.resolveCodexConsoleMemoryConflict({
        id: selectedMemory.id,
        resolution,
        ...(resolution === "merge" ? { merged_content: mergedContent } : {}),
      });
      const labels: Record<CodexConsoleMemoryConflictResolution, string> = {
        keep_existing: tx("保留已有", "kept existing"),
        use_candidate: tx("采用候选", "used candidate"),
        keep_both: tx("两者共存", "kept both"),
        merge: tx("合并", "merged"),
      };
      setMemorySyncMessage(result.message || tx(`已处理记忆冲突：${labels[resolution]}。`, `Resolved memory conflict: ${labels[resolution]}.`));
      setNoticeTarget("memory");
      await load(true);
    } catch (err: any) {
      setMemorySyncError(err?.message || tx("处理记忆冲突失败", "Failed to resolve memory conflict"));
    } finally {
      setMemoryConflictResolving("");
    }
  };

  if (loading) return <CodexConsoleLoading tx={tx} />;

  const overview = data?.overview;
  const hasConsoleData = !!data && (
    data.threads.length > 0 ||
    data.automations.length > 0 ||
    data.artifacts.length > 0 ||
    data.hooks.length > 0 ||
    (data.handovers || []).length > 0 ||
    (data.skill_candidates || []).length > 0 ||
    data.memory_candidates.length > 0 ||
    data.runs.length > 0
  );
  const primaryConsoleTabs: Array<[ConsoleView, string, number]> = [
    ["brief", tx("简报", "Brief"), 0],
    ["context_index", tx("项目文档", "Project Docs"), localKnowledgeIndex?.documents.length || 0],
    ["memory", tx("记忆候选", "Memory"), data?.memory_candidates.length || 0],
    ["handovers", tx("项目交接", "Handovers"), data?.handovers?.length || 0],
    ["skill_candidates", tx("Skill 草稿", "Skill Drafts"), visibleSkillCandidates.length],
  ];
  const recordConsoleTabs: Array<[ConsoleView, string, number]> = [
    ["runs", tx("执行记录", "Runs"), data?.runs.length || 0],
    ["threads", tx("原始线程", "Threads"), data?.threads.length || 0],
    ["artifacts", tx("交付物", "Artifacts"), data?.artifacts.length || 0],
    ["automations", tx("自动化", "Automations"), data?.automations.length || 0],
    ["hooks", tx("Hook 审查", "Hooks"), data?.hooks.length || 0],
  ];
  const recordTabCount = recordConsoleTabs.reduce((total, [, , count]) => total + count, 0);
  const recordTabActive = recordConsoleTabs.some(([key]) => key === view);
  const pageTitle = standaloneProjectDocs ? tx("项目资料", "Project Sources") : "Codex Console";
  const pageSubtitle = standaloneProjectDocs
    ? tx("选择项目目录，保存来源明确且不进入项目 Git 的 Markdown 副本。", "Choose project folders and save provenanced Markdown copies outside project Git.")
    : tx("把最近 Codex 工作整理成待确认项、交接材料和可复用提示词。", "Turn recent Codex work into review items, handoff context, and reusable prompts.");
  const showLocalContextDetail = view !== "context_index" || !!localKnowledgeIndex || !!activeLocalContextDoc || selectedLocalContextDocs.length > 0 || !!localDocumentUpload;

  if (standaloneProjectDocs) {
    const importNotice = codexProjectDocsImport?.knowledge_index
      ? tx(
          `本次自动登记 ${codexProjectDocsImport.added_roots.length} 个目录，当前索引 ${codexProjectDocsImport.knowledge_index.documents.length} 个 Markdown。`,
          `This run registered ${codexProjectDocsImport.added_roots.length} project folders and indexed ${codexProjectDocsImport.knowledge_index.documents.length} Markdown files.`,
        )
      : "";
    return (
      <div className="page project-docs-page">
        <ProjectDocsWorkspace
          index={localKnowledgeIndex}
          trackedRoots={localContextTrackedRoots}
          recommendedPaths={standaloneRecommendedPaths}
          selectedPaths={selectedLocalContextPaths}
          activePath={activeLocalContextDoc?.path || ""}
          teams={teams}
          selectedTeamID={localDocumentTeamID}
          syncScope={localDocumentScope}
          createPublicShare={localDocumentPublicShare}
          uploadResult={localDocumentUpload}
          scanning={localContextScanning}
          taskStatus={localContextTaskStatus}
          taskCanceling={localContextTaskCanceling}
          uploading={localDocumentUploading}
          progress={localContextProgress}
          error={localContextError}
          notice={memorySyncMessage}
          importNotice={importNotice}
          activeReadStatus={activeDocumentReadStatus}
          activeReadStatusLoading={activeDocumentReadStatusLoading}
          preview={activeDocumentPreview}
          previewLoading={activeDocumentPreviewLoading}
          previewError={activeDocumentPreviewError}
          agentPrompt={localDocumentUpload?.codex_prompt || selectedLocalContextPrompt}
          copied={copied}
          locale={locale}
          tx={tx}
          onPickRoot={pickTrackedRootDirectory}
          onImportCodex={importCodexProjectDocs}
          onScan={scanLocalContextIndex}
          onCancelScan={() => void cancelLocalContextIndexTask()}
          onTogglePath={toggleLocalContextPath}
          onOpenPath={openLocalKnowledgePath}
          onClearSelection={() => {
            clearLocalDocumentUploadResult();
            setSelectedLocalContextPaths([]);
            setLocalContextError("");
          }}
          onTeamChange={(teamID) => {
            clearLocalDocumentUploadResult();
            setLocalDocumentTeamID(teamID);
          }}
          onSyncScopeChange={(scope) => {
            clearLocalDocumentUploadResult();
            setLocalDocumentScope(scope);
          }}
          onCreatePublicShareChange={(enabled) => {
            clearLocalDocumentUploadResult();
            setLocalDocumentPublicShare(enabled);
          }}
          onSave={() => void saveSelectedLocalDocuments()}
          onCopyAgentPrompt={() => void copyText("local-context-prompt", localDocumentUpload?.codex_prompt || selectedLocalContextPrompt)}
          onCopySelectedPaths={() => void copyText("local-context-paths", selectedLocalContextDocs.map((doc) => doc.path).join("\n"))}
        />
      </div>
    );
  }

  return (
    <div className="page codex-console-page">
      <header className="workspace-page-header codex-page-header">
        <div>
          <h2>{pageTitle}</h2>
          <p>{pageSubtitle}</p>
        </div>
        <div className="workspace-page-actions">
          {standaloneProjectDocs ? (
            <>
              <button className="btn" type="button" disabled={localContextScanning} onClick={() => void scanLocalContextIndex()}>
                {localContextScanning ? tx("扫描中...", "Scanning...") : tx("重新扫描", "Rescan")}
              </button>
              <button className="btn" type="button" disabled={localContextScanning} onClick={() => void importCodexProjectDocs()}>{tx("从 Codex 发现", "Discover from Codex")}</button>
              <button className="workspace-primary-button" type="button" disabled={localContextScanning} onClick={() => void pickTrackedRootDirectory()}>{tx("添加项目目录", "Add project folder")}</button>
            </>
          ) : (
            <>
              <button className="btn" type="button" onClick={() => setView("context_index")}>
                {tx("本地上下文", "Local context")}
              </button>
              <button className="btn" type="button" disabled={refreshing} onClick={() => void load(true)}>
                {refreshing ? tx("整理中...", "Refreshing...") : tx("重新整理", "Refresh")}
              </button>
              <Link className="btn btn-primary" to="/imports/local-apps?platform=codex">
                {tx("导入 Codex 数据", "Import Codex data")}
              </Link>
            </>
          )}
        </div>
      </header>

      {error && !standaloneProjectDocs ? <div className="alert alert-warn">{error}</div> : null}
      {memorySyncMessage ? (
        <div className="alert alert-success">
          {memorySyncMessage}
          {noticeTarget === "memory" ? <> <Link to="/memory">{tx("查看长期记忆", "View profile memory")}</Link></> : null}
          {noticeTarget === "skills" ? <> <Link to="/skills">{tx("查看 Skills", "View skills")}</Link></> : null}
          {noticeTarget === "projects" ? <> <Link to="/projects">{tx("查看项目", "View projects")}</Link></> : null}
          {noticeTarget === "platforms" ? <> <Link to="/">{tx("查看数据概览", "View data overview")}</Link></> : null}
          {noticeTarget === "team" ? <> <Link to="/team">{tx("查看团队文档", "View team documents")}</Link></> : null}
        </div>
      ) : null}
      {memorySyncError ? <div className="alert alert-warn">{memorySyncError}</div> : null}
      {standaloneProjectDocs && codexProjectDocsImport?.knowledge_index ? (
        <div className="alert alert-success">
          {tx(
            `本次自动登记 ${codexProjectDocsImport.added_roots.length} 个目录，当前索引 ${codexProjectDocsImport.knowledge_index.documents.length} 个 Markdown。`,
            `This run registered ${codexProjectDocsImport.added_roots.length} project folders and indexed ${codexProjectDocsImport.knowledge_index.documents.length} Markdown files.`,
          )}
        </div>
      ) : null}

      {!hasConsoleData && view !== "context_index" ? (
        <div className="empty-action-state">
          <p>{tx("还没有可展示的 Codex 本地资料。", "No local Codex data is available yet.")}</p>
          <button className="btn" type="button" onClick={() => setView("context_index")}>
            {tx("整理本地 Markdown", "Organize local Markdown")}
          </button>
          <Link className="btn btn-primary" to="/imports/local-apps?platform=codex">
            {tx("扫描 Codex", "Scan Codex")}
          </Link>
        </div>
      ) : (
        <>
          {view === "brief" && !standaloneProjectDocs ? (
            <section className="codex-console-brief-shell">
              <BriefDashboard
                data={data}
                overview={overview}
                tx={tx}
                onOpenAdvanced={(nextView, selectedID) => {
                  if (nextView === "memory" && selectedID) setSelectedMemoryID(selectedID);
                  if (nextView === "skill_candidates" && selectedID) setSelectedSkillCandidateID(selectedID);
                  if (nextView === "handovers" && selectedID) setSelectedHandoverID(selectedID);
                  if (nextView === "artifacts" && selectedID) setSelectedArtifactID(selectedID);
                  if (nextView === "hooks" && selectedID) setSelectedHookID(selectedID);
                  if (nextView === "runs" && selectedID) setSelectedRunID(selectedID);
                  if (nextView === "automations" && selectedID) setSelectedAutomationID(selectedID);
                  setView(nextView);
                }}
              />
            </section>
          ) : (
            <section className={[
              "codex-console-layout",
              view === "context_index" ? "is-context-review" : "",
              view === "context_index" && !showLocalContextDetail ? "is-context-empty" : "",
            ].filter(Boolean).join(" ")}>
              <div className="codex-console-main">
                {!standaloneProjectDocs ? (
                  <div className="codex-console-tabs" aria-label="Codex Console views">
                    {primaryConsoleTabs.map(([key, label, count]) => (
                      <button key={key} type="button" aria-current={view === key ? "page" : undefined} className={view === key ? "is-active" : ""} onClick={() => setView(key)}>
                        <span>{label}</span>
                        {key === "brief" ? null : <strong>{count}</strong>}
                      </button>
                    ))}
                    <details className={recordTabActive ? "codex-console-tab-more is-active" : "codex-console-tab-more"}>
                      <summary>
                        <span>{tx("更多记录", "More records")}</span>
                        <strong>{recordTabCount}</strong>
                      </summary>
                      <div>
                        {recordConsoleTabs.map(([key, label, count]) => (
                          <button key={key} type="button" className={view === key ? "is-active" : ""} onClick={() => setView(key)}>
                            <span>{label}</span>
                            <strong>{count}</strong>
                          </button>
                        ))}
                      </div>
                    </details>
                  </div>
                ) : null}
                {view === "context_index" ? (
                  <LocalContextIndex
                    index={localKnowledgeIndex}
                    docs={localContextDocs}
                    trackedRoots={localContextTrackedRoots}
                    selectedPaths={selectedLocalContextPaths}
                    activePath={activeLocalContextDoc?.path || ""}
                    query={localContextQuery}
                    searchQuery={localContextSearchQuery}
                    searchResults={localContextSearchResults}
                    searching={localContextSearching}
                    category={localContextCategory}
                    scanning={localContextScanning}
                    taskStatus={localContextTaskStatus}
                    taskCanceling={localContextTaskCanceling}
                    uploading={localDocumentUploading}
                    gitUpdating={localGitStageUpdating}
                    progress={localContextProgress}
                    error={localContextError}
                    tx={tx}
                    locale={locale}
                    copied={copied}
                    standalone={standaloneProjectDocs}
                    onScan={() => void scanLocalContextIndex()}
                    onImportCodex={() => void importCodexProjectDocs()}
                    onCancelScan={() => void cancelLocalContextIndexTask()}
                    onQueryChange={setLocalContextQuery}
                    onSearchQueryChange={setLocalContextSearchQuery}
                    onSearchLatest={() => void searchLatestLocalContext()}
                    onCategoryChange={setLocalContextCategory}
                    onTogglePath={toggleLocalContextPath}
                    onOpenPath={openLocalKnowledgePath}
                    onSelectRecommended={selectRecommendedLocalContext}
                    onSelectVisible={selectVisibleLocalContext}
                    onClearSelection={() => setSelectedLocalContextPaths([])}
                    onSaveLibrary={() => void saveSelectedLocalDocuments()}
                    onGitStage={(paths, action) => void updateLocalGitStage(paths, action)}
                    onCopySelectedPaths={() => void copyText("local-context-paths", selectedLocalContextDocs.map((doc) => doc.path).join("\n"))}
                    onCopyPath={(path) => void copySource(path)}
                  />
                ) : null}
                {view === "threads" ? (
                  <ThreadTable items={data?.threads || []} selectedID={selectedThread?.id || ""} onSelect={setSelectedThreadID} tx={tx} locale={locale} />
                ) : null}
                {view === "runs" ? (
                  <RunTable items={data?.runs || []} selectedID={selectedRun?.id || ""} onSelect={setSelectedRunID} tx={tx} locale={locale} />
                ) : null}
                {view === "automations" ? (
                  <AutomationList items={data?.automations || []} selectedID={selectedAutomation?.id || ""} onSelect={setSelectedAutomationID} tx={tx} />
                ) : null}
                {view === "artifacts" ? (
                  <ArtifactList items={data?.artifacts || []} selectedID={selectedArtifact?.id || ""} onSelect={setSelectedArtifactID} tx={tx} />
                ) : null}
                {view === "hooks" ? (
                  <HookList items={data?.hooks || []} selectedID={selectedHook?.id || ""} onSelect={setSelectedHookID} tx={tx} />
                ) : null}
                {view === "memory" ? (
                  <MemoryList items={data?.memory_candidates || []} selectedID={selectedMemory?.id || ""} onSelect={setSelectedMemoryID} tx={tx} />
                ) : null}
                {view === "handovers" ? (
                  <HandoverList items={data?.handovers || []} selectedID={selectedHandover?.id || ""} onSelect={setSelectedHandoverID} tx={tx} locale={locale} />
                ) : null}
                {view === "skill_candidates" ? (
                  <SkillCandidateList
                    items={visibleSkillCandidates}
                    selectedID={selectedSkillCandidate?.id || ""}
                    onSelect={setSelectedSkillCandidateID}
                    tx={tx}
                    locale={locale}
                    archivedCount={archivedSkillCandidateCount}
                    showArchived={showArchivedSkillCandidates}
                    onShowArchivedChange={setShowArchivedSkillCandidates}
                  />
                ) : null}
              </div>

              {showLocalContextDetail ? (
              <aside className="codex-console-detail">
                {view === "context_index" ? (
                  <LocalContextDetail
                    index={localKnowledgeIndex}
                    activeDoc={activeLocalContextDoc}
                    selectedDocs={selectedLocalContextDocs}
                    selectedConcepts={selectedLocalContextConcepts}
                    prompt={selectedLocalContextPrompt}
                    teams={teams}
                    selectedTeamID={localDocumentTeamID}
                    syncScope={localDocumentScope}
                    createPublicShare={localDocumentPublicShare}
                    uploadResult={localDocumentUpload}
                    uploading={localDocumentUploading}
                    gitUpdating={localGitStageUpdating}
                    activeReadStatus={activeDocumentReadStatus}
                    activeReadStatusLoading={activeDocumentReadStatusLoading}
                    preview={activeDocumentPreview}
                    previewLoading={activeDocumentPreviewLoading}
                    previewError={activeDocumentPreviewError}
                    reviewDecision={activeLocalContextReviewDecision}
                    reviewNote={activeLocalContextReviewNote}
                    tx={tx}
                    copied={copied}
                    standalone={standaloneProjectDocs}
                    onTeamChange={setLocalDocumentTeamID}
                    onSyncScopeChange={setLocalDocumentScope}
                    onCreatePublicShareChange={setLocalDocumentPublicShare}
                    onSaveLibrary={() => void saveSelectedLocalDocuments()}
                    onSaveActiveDoc={() => activeLocalContextDoc && void saveSelectedLocalDocuments([activeLocalContextDoc])}
                    onGitStage={(paths, action) => void updateLocalGitStage(paths, action)}
                    onCopyPrompt={() => void copyText("local-context-prompt", selectedLocalContextPrompt)}
                    onCopyPaths={() => void copyText("local-context-paths", selectedLocalContextDocs.map((doc) => doc.path).join("\n"))}
                    onCopyCompilePrompt={() => void copyText("local-context-compile-prompt", localKnowledgeIndex?.compile?.prompt || "")}
                    onCopyText={(marker, value) => void copyText(marker, value)}
                    onCopyPath={(path) => void copySource(path)}
                    onReviewDecisionChange={(path, decision) => updateLocalContextReviewDecision(path, decision)}
                    onReviewNoteChange={(path, note) => updateLocalContextReviewNote(path, note)}
                    onAddTrackedRootSuggestion={(path, label) => void addTrackedRootSuggestion(path, label)}
                    onPickTrackedRootDirectory={() => void pickTrackedRootDirectory()}
                  />
                ) : null}
                {view === "threads" && selectedThread ? (
                  <ThreadDetail item={selectedThread} locale={locale} tx={tx} copied={copied} onCopy={copySource} />
                ) : null}
                {view === "runs" && selectedRun ? (
                  <RunDetail item={selectedRun} locale={locale} tx={tx} copied={copied} onCopy={copySource} />
                ) : null}
                {view === "automations" && selectedAutomation ? (
                  <AutomationDetail item={selectedAutomation} locale={locale} tx={tx} copied={copied} onCopy={copySource} />
                ) : null}
                {view === "artifacts" && selectedArtifact ? (
                  <ArtifactDetail
                    item={selectedArtifact}
                    registry={data?.artifact_registry}
                    locale={locale}
                    tx={tx}
                    copied={copied}
                    saving={artifactSaving}
                    reviewNote={artifactReviewNote}
                    onReviewNoteChange={setArtifactReviewNote}
                    onCopy={copySource}
                    onSave={() => void saveArtifactRegistry()}
                    onSaveReviewNote={() => void saveArtifactReviewNote(selectedArtifact.id, selectedArtifact.review_status, artifactReviewNote)}
                    onMark={(status) => void markArtifact(selectedArtifact.id, status)}
                  />
                ) : null}
                {view === "hooks" && selectedHook ? (
                  <HookDetail item={selectedHook} tx={tx} copied={copied} onCopy={copySource} />
                ) : null}
                {view === "memory" && selectedMemory ? (
                  <MemoryDetail
                    item={selectedMemory}
                    tx={tx}
                    locale={locale}
                    copied={copied}
                    syncing={memorySyncing}
                    syncTarget={memorySyncTarget}
                    syncProject={memorySyncProject}
                    draftContent={memoryDraftContent}
                    conflictDraftContent={memoryConflictDraft}
                    reviewing={memoryReviewing}
                    conflictResolving={memoryConflictResolving}
                    onCopy={copySource}
                    onSyncTargetChange={setMemorySyncTarget}
                    onSyncProjectChange={setMemorySyncProject}
                    onDraftContentChange={setMemoryDraftContent}
                    onDraftReset={() => setMemoryDraftContent(cleanPreviewText(selectedMemory.content))}
                    onConflictDraftChange={setMemoryConflictDraft}
                    onConflictDraftReset={() => setMemoryConflictDraft(buildMemoryConflictDraft(selectedMemory, tx))}
                    onSyncSelected={() => void syncMemoryCandidates(false)}
                    onSyncAll={() => void syncMemoryCandidates(true)}
                    onReview={(status) => void reviewMemoryCandidate(status)}
                    onResolveConflict={(resolution) => void resolveMemoryConflict(resolution)}
                  />
                ) : null}
                {view === "handovers" && selectedHandover ? (
                  <HandoverDetail
                    item={selectedHandover}
                    tx={tx}
                    locale={locale}
                    saving={handoverSaving === selectedHandover.id}
                    draftContent={handoverDraftContent}
                    onDraftChange={setHandoverDraftContent}
                    onDraftReset={() => setHandoverDraftContent(buildHandoverDraft(selectedHandover, tx))}
                    onSave={(id) => void saveHandover(id, handoverDraftContent)}
                  />
                ) : null}
                {view === "skill_candidates" && selectedSkillCandidate ? (
                  <SkillCandidateDetail
                    item={selectedSkillCandidate}
                    tx={tx}
                    locale={locale}
                    copied={copied}
                    saving={skillSaving === selectedSkillCandidate.id}
                    statusUpdating={skillStatusUpdating}
                    draftContent={skillDraftContent}
                    assigning={skillAssigning === selectedSkillCandidate.id}
                    assignPreview={skillAssignPreview?.id === selectedSkillCandidate.id ? skillAssignPreview : null}
                    agentOptions={agentOptions}
                    selectedAgentIDs={skillAssignAgentIDs}
                    onDraftChange={setSkillDraftContent}
                    onDraftReset={() => setSkillDraftContent(cleanSkillDraftText(selectedSkillCandidate.draft))}
                    onSave={(id) => void saveSkillCandidate(id, skillDraftContent)}
                    onAgentToggle={toggleSkillAssignAgent}
                    onAssignAgents={(id, agentIDs) => void assignSkillCandidateToAgents(id, agentIDs)}
                    onStatusUpdate={(id, status) => void updateSkillCandidateStatus(id, status)}
                    onCopyDraft={copyDraft}
                    onCopy={copySource}
                  />
                ) : null}
              </aside>
              ) : null}
            </section>
          )}

          {!standaloneProjectDocs && view !== "brief" && hasConsoleData ? (
            <section className="codex-console-overview">
              <div className="dashboard-section-head compact">
                <div>
                  <h3>{tx("工作区", "Workspaces")}</h3>
                  <p>{tx("专业用户追溯原始 Codex session 时使用。", "For expert tracing of raw Codex sessions.")}</p>
                </div>
                <span className="dashboard-card-link-muted">{formatDateTime(overview?.last_activity, locale)}</span>
              </div>
              <div className="codex-console-workspaces">
                {(overview?.workspaces || []).slice(0, 6).map((workspace) => (
                  <div key={workspace.name} className="codex-console-workspace">
                    <strong>{workspace.name}</strong>
                    <span>{tx(`${workspace.threads} 条线程`, `${workspace.threads} threads`)}</span>
                    <small>{formatDateTime(workspace.last_activity, locale)}</small>
                  </div>
                ))}
              </div>
            </section>
          ) : null}
        </>
      )}
    </div>
  );
}

function CodexConsoleLoading({ tx }: { tx: (zh: string, en: string) => string }) {
  return (
    <div className="page codex-console-page">
      <section className="codex-console-loading">
        <div>
          <strong>{tx("正在整理本地 Codex 资料", "Organizing local Codex material")}</strong>
          <p>{tx("Vola 正在读取会话、项目 Markdown、Skill 草稿和交接记录。资料多时可能需要十几秒。", "Vola is reading sessions, project Markdown, skill drafts, and handoff records. Large local archives can take a little while.")}</p>
        </div>
        <div className="codex-console-loading-grid" aria-hidden="true">
          <span />
          <span />
          <span />
          <span />
          <span />
        </div>
      </section>
    </div>
  );
}

function LocalContextIndex({
  index,
  docs,
  trackedRoots,
  selectedPaths,
  activePath,
  query,
  searchQuery,
  searchResults,
  searching,
  category,
  scanning,
  taskStatus,
  taskCanceling,
  uploading,
  gitUpdating,
  progress,
  error,
  tx,
  locale,
  copied,
  standalone,
  onScan,
  onCancelScan,
  onQueryChange,
  onSearchQueryChange,
  onSearchLatest,
  onCategoryChange,
  onTogglePath,
  onOpenPath,
  onSelectRecommended,
  onSelectVisible,
  onClearSelection,
  onSaveLibrary,
  onGitStage,
  onCopySelectedPaths,
  onCopyPath,
  onImportCodex,
}: {
  index: LocalKnowledgeIndexResponse | null;
  docs: LocalKnowledgeDocument[];
  trackedRoots: LocalLibraryTrackedRoot[];
  selectedPaths: string[];
  activePath: string;
  query: string;
  searchQuery: string;
  searchResults: LocalContextSearchResult[];
  searching: boolean;
  category: LocalContextCategory | "all";
  scanning: boolean;
  taskStatus: LocalKnowledgeIndexTaskResponse | null;
  taskCanceling: boolean;
  uploading: boolean;
  gitUpdating: "" | LocalGitStageAction;
  progress: LocalContextProgress | null;
  error: string;
  tx: (zh: string, en: string) => string;
  locale: "zh-CN" | "en";
  copied: string;
  standalone?: boolean;
  onScan: () => void;
  onCancelScan: () => void;
  onQueryChange: (value: string) => void;
  onSearchQueryChange: (value: string) => void;
  onSearchLatest: () => void;
  onCategoryChange: (value: LocalContextCategory | "all") => void;
  onTogglePath: (path: string) => void;
  onOpenPath: (path: string) => void;
  onSelectRecommended: () => void;
  onSelectVisible: () => void;
  onClearSelection: () => void;
  onSaveLibrary: () => void;
  onGitStage: (paths: string[], action: LocalGitStageAction) => void;
  onCopySelectedPaths: () => void;
  onCopyPath: (path: string) => void;
  onImportCodex: () => void;
}) {
  const groups = buildLocalContextGroups(docs);
  const categories: Array<LocalContextCategory | "all"> = ["all", "important", "project", "skills", "mcp", "handoff", "research", "docs", "other"];
  const selectedDocsForGit = (index?.documents || []).filter((doc) => selectedPaths.includes(doc.path));
  const selectedCanStage = selectedDocsForGit.some(canStageLocalKnowledgeDoc);
  const selectedCanUnstage = selectedDocsForGit.some(canUnstageLocalKnowledgeDoc);
  const visibleTrackedRoots = trackedRoots.slice(0, LOCAL_CONTEXT_MAX_PROJECTS);
  return (
    <div className="local-context-index">
      <div className="local-context-toolbar">
        <div>
          <strong>{tx("选择 Markdown", "Choose Markdown")}</strong>
          <p>{tx("只显示已添加项目目录中的 Markdown；原始文件不会被改写。", "Only Markdown from added project folders is shown; source files are not modified.")}</p>
        </div>
        {!standalone || scanning ? (
          <div className="local-context-toolbar-actions">
            {!standalone ? (
              <>
                <button className="btn btn-sm btn-primary" type="button" disabled={scanning} onClick={onImportCodex}>
                  {scanning ? tx("扫描中...", "Scanning...") : tx("扫描 Codex 项目 Markdown", "Scan Codex project Markdown")}
                </button>
                <button className="btn btn-sm" type="button" disabled={scanning} onClick={onScan}>
                  {scanning ? tx("索引中...", "Indexing...") : index ? tx("重新扫描 Markdown", "Rescan Markdown") : tx("扫描已登记目录", "Scan registered folders")}
                </button>
              </>
            ) : null}
            {scanning ? (
              <button className="btn btn-sm" type="button" disabled={!taskStatus || taskCanceling || taskStatus.status === "canceling"} onClick={onCancelScan}>
                {taskCanceling || taskStatus?.status === "canceling" ? tx("停止中...", "Stopping...") : tx("停止扫描", "Stop scan")}
              </button>
            ) : null}
            {!standalone && selectedPaths.length ? (
              <button className="btn btn-sm btn-primary" type="button" disabled={uploading || scanning} onClick={onSaveLibrary}>
                {uploading ? tx("保存中...", "Saving...") : tx("保存所选到 Vola", "Save selected to Vola")}
              </button>
            ) : null}
          </div>
        ) : null}
      </div>

      {(scanning || progress || taskStatus) ? <LocalContextProgressBar progress={progress || {
        percent: 0,
        title: tx("准备扫描", "Ready to scan"),
        detail: tx("点击“扫描 Codex 项目 Markdown”后，只读取非保护区里的项目目录；桌面、文稿、下载、音乐、图片和系统应用会跳过。", "Click Scan Codex project Markdown to read project folders outside protected areas only; Desktop, Documents, Downloads, Music, Pictures, and system apps are skipped."),
        tone: "idle",
      }} tx={tx} /> : null}
      {taskStatus ? (
        <div className="local-context-task-note">
          <span>{tx("后台任务", "Background task")}: {localKnowledgeTaskStatusLabel(taskStatus.status, tx)}</span>
          <span>{tx(`${taskStatus.root_count || 0} 个目录`, `${taskStatus.root_count || 0} folders`)}</span>
          {taskStatus.document_count ? <span>{tx(`${taskStatus.document_count} 个 Markdown`, `${taskStatus.document_count} Markdown files`)}</span> : null}
          <span>{tx(`每批读取 ${LOCAL_CONTEXT_INDEX_PAGE_SIZE} 个`, `${LOCAL_CONTEXT_INDEX_PAGE_SIZE} per page`)}</span>
        </div>
      ) : null}
      {error ? <div className="alert alert-warn">{error}</div> : null}

      {index ? (
        <div className="local-context-stats">
          <span>{tx(`${index.stats.projects_shown} 个项目`, `${index.stats.projects_shown} projects`)}</span>
          <span>{tx(`${index.documents.length} 个 Markdown`, `${index.documents.length} Markdown files`)}</span>
          <span>{tx(`${selectedPaths.length} 个已选择`, `${selectedPaths.length} selected`)}</span>
          {index.stats.sensitive_files ? <span>{tx(`${index.stats.sensitive_files} 个敏感候选已隐藏`, `${index.stats.sensitive_files} sensitive candidates hidden`)}</span> : null}
        </div>
      ) : null}

      {index?.warnings?.length ? (
        <div className="alert alert-warn">
          <strong>{tx("扫描提醒", "Scan warnings")}</strong>
          <ul>
            {index.warnings.slice(0, 4).map((warning) => <li key={warning}>{warning}</li>)}
          </ul>
        </div>
      ) : null}

      {index ? (
        <details className="local-context-advanced-panel">
          <summary><span><strong>{tx("项目 Git", "Project Git")}</strong><small>{tx("暂存与移出暂存区", "Stage or unstage source files")}</small></span></summary>
        <div className="local-context-git-note is-inside">
          <div>
            <strong>{tx("项目 Git 状态", "Project Git status")}</strong>
            <span>{tx("这里管理原项目的 Git 暂存区；保存到 Vola 会生成独立副本，不会自动提交到项目仓库。", "This controls the source project's Git staging area. Saving to Vola creates separate copies and does not commit them to the project repository.")}</span>
          </div>
          <div>
            <button className="btn btn-sm" type="button" disabled={!selectedPaths.length || !selectedCanStage || scanning || !!gitUpdating} onClick={() => onGitStage(selectedPaths, "stage")}>
              {gitUpdating === "stage" ? tx("加入中...", "Staging...") : tx("所选加入项目 Git 暂存区", "Stage selected in project Git")}
            </button>
            <button className="btn btn-sm" type="button" disabled={!selectedPaths.length || !selectedCanUnstage || scanning || !!gitUpdating} onClick={() => onGitStage(selectedPaths, "unstage")}>
              {gitUpdating === "unstage" ? tx("移出中...", "Unstaging...") : tx("所选移出暂存区", "Unstage selected")}
            </button>
          </div>
        </div>
        </details>
      ) : null}

      {index && !standalone ? (
        <div className="local-context-package-action">
          <div>
            <strong>{tx("所选资料包", "Selected doc pack")}</strong>
            <span>{tx(
              selectedPaths.length
                ? `已选 ${selectedPaths.length} 个 Markdown。保存后会生成 Vola 副本、index.md、evolution.md 和给 Codex 的阅读说明。`
                : "选择 3-5 个关键 Markdown 后保存，Vola 会生成可同步资料包。",
              selectedPaths.length
                ? `${selectedPaths.length} Markdown files selected. Saving creates Vola copies, index.md, evolution.md, and Codex reading instructions.`
                : "Select 3-5 key Markdown files, then save them as a syncable Vola doc pack.",
            )}</span>
          </div>
          <button className="btn btn-primary" type="button" disabled={!selectedPaths.length || uploading || scanning} onClick={onSaveLibrary}>
            {uploading ? tx("保存中...", "Saving...") : tx("保存所选到 Vola", "Save selected to Vola")}
          </button>
        </div>
      ) : null}

      {index ? (
        <details className="local-context-advanced-panel">
          <summary><span><strong>{tx("索引搜索", "Index search")}</strong><small>{tx("在最近一次扫描结果中查找", "Search the latest scan")}</small></span></summary>
        <div className="local-context-git-note is-inside">
          <div>
            <strong>{tx("搜索最近索引", "Search latest index")}</strong>
            <span>{tx("按问题或关键词搜索最近一次完成的本地 Markdown 索引。", "Search the latest completed local Markdown index by question or keyword.")}</span>
            {searchResults.length ? (
              <div className="project-bundle-paths" style={{ marginTop: 8 }}>
                {searchResults.map((result) => (
                  <div key={result.path} className="project-bundle-path-row">
                    <span className="project-bundle-path-label">{result.title || fileNameFromPath(result.path)}</span>
                    <div className="project-bundle-path-value">
                      <div>{result.snippet || result.path}</div>
                      <small>{sourceShortPath(result.path)} · {tx(`分数 ${result.score}`, `score ${result.score}`)}</small>
                    </div>
                    <div className="project-bundle-path-actions">
                      <button className="btn btn-sm" type="button" onClick={() => onOpenPath(result.path)}>
                        {tx("打开", "Open")}
                      </button>
                      <button className="btn btn-sm" type="button" onClick={() => onTogglePath(result.path)}>
                        {selectedPaths.includes(result.path) ? tx("取消选择", "Unselect") : tx("选择", "Select")}
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            ) : null}
          </div>
          <div className="project-bundle-path-actions">
            <input
              className="form-control"
              type="text"
              value={searchQuery}
              onChange={(event) => onSearchQueryChange(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter") onSearchLatest();
              }}
              placeholder={tx("例如：桌面端发布验证", "Example: desktop release verification")}
              disabled={searching}
            />
            <button className="btn btn-sm" type="button" disabled={searching || !searchQuery.trim()} onClick={onSearchLatest}>
              {searching ? tx("搜索中...", "Searching...") : tx("搜索", "Search")}
            </button>
          </div>
        </div>
        </details>
      ) : null}

      {index ? (
        <div className="local-context-filters">
          <input
            value={query}
            onChange={(event) => onQueryChange(event.target.value)}
            placeholder={tx("搜索项目、路径、标题", "Search projects, paths, titles")}
          />
          <select
            value={category}
            onChange={(event) => onCategoryChange(event.target.value as LocalContextCategory | "all")}
          >
            {categories.map((item) => (
              <option key={item} value={item}>
                {item === "all" ? tx("全部类型", "All types") : localContextCategoryLabel(item, tx)}
              </option>
            ))}
          </select>
          <button className="btn btn-sm" type="button" onClick={onSelectRecommended}>{tx("推荐选择", "Recommended")}</button>
          <button className="btn btn-sm" type="button" disabled={!docs.length} onClick={onSelectVisible}>{tx("选择当前列表", "Select visible")}</button>
          <button className="btn btn-sm" type="button" disabled={!selectedPaths.length} onClick={onCopySelectedPaths}>
            {copied === "local-context-paths" ? tx("已复制路径", "Paths copied") : tx("复制所选路径", "Copy selected paths")}
          </button>
          <button className="btn btn-sm" type="button" disabled={!selectedPaths.length} onClick={onClearSelection}>{tx("清空", "Clear")}</button>
        </div>
      ) : null}

      {index && trackedRoots.length ? (
        <div className="local-context-tracked-roots">
          <div className="local-context-tracked-roots-head">
            <strong>{tx("当前扫描范围", "Current scan scope")}</strong>
            <span>{tx(`${visibleTrackedRoots.length} / ${trackedRoots.length} 个 tracked roots`, `${visibleTrackedRoots.length} / ${trackedRoots.length} tracked roots`)}</span>
          </div>
          <div className="local-context-tracked-roots-list">
            {visibleTrackedRoots.map((root) => (
              <span key={root.path} className={!root.exists || root.disabled ? "local-context-tracked-root-chip is-missing" : "local-context-tracked-root-chip"}>
                <span>
                  {root.label?.trim() || fileNameFromPath(root.path)}
                  <em>{root.disabled ? tx("已暂停", "Paused") : root.exists ? tx("可读取原文", "Original available") : tx("本机缺项目", "Missing here")}</em>
                </span>
                <small>{sourceShortPath(root.path)}</small>
              </span>
            ))}
          </div>
          {trackedRoots.length > visibleTrackedRoots.length ? (
            <small>{tx(`还有 ${trackedRoots.length - visibleTrackedRoots.length} 个目录未显示，本次扫描只读取前 ${LOCAL_CONTEXT_MAX_PROJECTS} 个。`, `${trackedRoots.length - visibleTrackedRoots.length} more folders are hidden; this scan reads the first ${LOCAL_CONTEXT_MAX_PROJECTS}.`)}</small>
          ) : null}
        </div>
      ) : null}

      {!index ? (
        <div className="local-context-empty">
          <strong>{tx("还没有文档列表", "No document list yet")}</strong>
          <p>{tx("点击上方扫描按钮后，这里会显示可审查的 Markdown。", "Use the scan buttons above to show Markdown files for review.")}</p>
        </div>
      ) : groups.length ? (
        <div className="local-knowledge-layout">
          <div className="local-knowledge-tree">
            <div className="local-knowledge-column-head">
              <strong>{tx("索引树", "Index tree")}</strong>
              <span>{tx("按项目展开", "By project")}</span>
            </div>
            {(index.tree || []).map((node) => (
              <KnowledgeTreeNodeView
                key={node.id}
                node={node}
                depth={0}
                activePath={activePath}
                selectedPaths={selectedPaths}
                onOpenPath={onOpenPath}
                onTogglePath={onTogglePath}
                tx={tx}
              />
            ))}
          </div>
          <div className="local-context-groups">
            <div className="local-knowledge-column-head">
              <strong>{tx("Markdown 列表", "Markdown list")}</strong>
              <span>{tx("可搜索、筛选、勾选", "Search, filter, select")}</span>
            </div>
            {groups.map((group) => (
              <section key={group.category} className="local-context-group">
                <div className="local-context-group-head">
                  <strong>{localContextCategoryLabel(group.category, tx)}</strong>
                  <span>{tx(`${group.docs.length} 个文件`, `${group.docs.length} files`)}</span>
                </div>
                <VirtualLocalContextDocList
                  docs={group.docs}
                  selectedPaths={selectedPaths}
                  activePath={activePath}
                  scanning={scanning}
                  gitUpdating={gitUpdating}
                  copied={copied}
                  locale={locale}
                  tx={tx}
                  onTogglePath={onTogglePath}
                  onOpenPath={onOpenPath}
                  onCopyPath={onCopyPath}
                  onGitStage={onGitStage}
                />
              </section>
            ))}
          </div>
        </div>
      ) : (
        <div className="local-context-empty">
          <strong>{tx("没有匹配的 Markdown", "No matching Markdown")}</strong>
          <p>{tx("换一个关键词或类型再看。", "Try another keyword or type.")}</p>
        </div>
      )}
    </div>
  );
}

function VirtualLocalContextDocList({
  docs,
  selectedPaths,
  activePath,
  scanning,
  gitUpdating,
  copied,
  locale,
  tx,
  onTogglePath,
  onOpenPath,
  onCopyPath,
  onGitStage,
}: {
  docs: LocalKnowledgeDocument[];
  selectedPaths: string[];
  activePath: string;
  scanning: boolean;
  gitUpdating: "" | LocalGitStageAction;
  copied: string;
  locale: "zh-CN" | "en";
  tx: (zh: string, en: string) => string;
  onTogglePath: (path: string) => void;
  onOpenPath: (path: string) => void;
  onCopyPath: (path: string) => void;
  onGitStage: (paths: string[], action: LocalGitStageAction) => void;
}) {
  const scrollerRef = useRef<HTMLDivElement | null>(null);
  const [viewport, setViewport] = useState({ top: 0, height: LOCAL_CONTEXT_DOC_ROW_HEIGHT * 6 });

  useEffect(() => {
    const node = scrollerRef.current;
    if (!node) return;
    const update = () => setViewport({ top: node.scrollTop, height: node.clientHeight || LOCAL_CONTEXT_DOC_ROW_HEIGHT * 6 });
    update();
    if (typeof ResizeObserver === "undefined") {
      window.addEventListener("resize", update);
      return () => window.removeEventListener("resize", update);
    }
    const observer = new ResizeObserver(update);
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  const docsWindowKey = useMemo(() => {
    const first = docs[0]?.path || "";
    const last = docs[docs.length - 1]?.path || "";
    return `${docs.length}:${first}:${last}`;
  }, [docs]);

  useEffect(() => {
    const node = scrollerRef.current;
    if (!node) return;
    node.scrollTop = 0;
    setViewport({ top: 0, height: node.clientHeight || LOCAL_CONTEXT_DOC_ROW_HEIGHT * 6 });
  }, [docsWindowKey]);

  const selected = useMemo(() => new Set(selectedPaths), [selectedPaths]);
  const start = Math.max(0, Math.floor(viewport.top / LOCAL_CONTEXT_DOC_ROW_HEIGHT) - LOCAL_CONTEXT_DOC_ROW_OVERSCAN);
  const end = Math.min(
    docs.length,
    Math.ceil((viewport.top + viewport.height) / LOCAL_CONTEXT_DOC_ROW_HEIGHT) + LOCAL_CONTEXT_DOC_ROW_OVERSCAN,
  );
  const visibleDocs = docs.slice(start, end);

  return (
    <div
      className="local-context-doc-list is-virtual"
      ref={scrollerRef}
      onScroll={(event) => {
        const node = event.currentTarget;
        setViewport({ top: node.scrollTop, height: node.clientHeight || LOCAL_CONTEXT_DOC_ROW_HEIGHT * 6 });
      }}
    >
      <div className="local-context-doc-virtual-spacer" style={{ height: docs.length * LOCAL_CONTEXT_DOC_ROW_HEIGHT }}>
        {visibleDocs.map((doc, index) => (
          <div
            key={doc.path}
            className="local-context-doc-virtual-row"
            style={{
              height: LOCAL_CONTEXT_DOC_ROW_HEIGHT,
              transform: `translateY(${(start + index) * LOCAL_CONTEXT_DOC_ROW_HEIGHT}px)`,
            }}
          >
            <LocalContextDocRow
              doc={doc}
              selected={selected.has(doc.path)}
              active={activePath === doc.path}
              scanning={scanning}
              gitUpdating={gitUpdating}
              copied={copied}
              locale={locale}
              tx={tx}
              onTogglePath={onTogglePath}
              onOpenPath={onOpenPath}
              onCopyPath={onCopyPath}
              onGitStage={onGitStage}
            />
          </div>
        ))}
      </div>
    </div>
  );
}

function LocalContextDocRow({
  doc,
  selected,
  active,
  scanning,
  gitUpdating,
  copied,
  locale,
  tx,
  onTogglePath,
  onOpenPath,
  onCopyPath,
  onGitStage,
}: {
  doc: LocalKnowledgeDocument;
  selected: boolean;
  active: boolean;
  scanning: boolean;
  gitUpdating: "" | LocalGitStageAction;
  copied: string;
  locale: "zh-CN" | "en";
  tx: (zh: string, en: string) => string;
  onTogglePath: (path: string) => void;
  onOpenPath: (path: string) => void;
  onCopyPath: (path: string) => void;
  onGitStage: (paths: string[], action: LocalGitStageAction) => void;
}) {
  const recommended = isRecommendedMarkdown(doc);
  return (
    <div className={active ? "local-context-doc is-active" : selected ? "local-context-doc is-selected" : "local-context-doc"}>
      <input
        type="checkbox"
        checked={selected}
        aria-label={tx("选择文档", "Select document")}
        onChange={() => onTogglePath(doc.path)}
      />
      <button className="local-context-doc-main" type="button" onClick={() => onOpenPath(doc.path)}>
        <strong>{doc.title || fileNameFromPath(doc.path)}</strong>
        <small>{sourceShortPath(doc.path)}</small>
        {doc.summary || doc.excerpt ? <p>{shortPreview(doc.summary || doc.excerpt || "", 140)}</p> : null}
      </button>
      <span className="local-context-doc-meta">
        {doc.project_name ? <b>{doc.project_name}</b> : null}
        <LocalKnowledgeGitBadge doc={doc} tx={tx} />
        {doc.concepts?.length ? <em>{tx(`${doc.concepts.length} 概念`, `${doc.concepts.length} concepts`)}</em> : null}
        {recommended ? <em>{tx("推荐", "Recommended")}</em> : null}
        <small>{formatDateTime(doc.updated_at, locale)}</small>
      </span>
      <div className="local-context-doc-actions">
        <button className="btn btn-sm" type="button" onClick={() => onCopyPath(doc.path)}>
          {copied === doc.path ? tx("已复制", "Copied") : tx("路径", "Path")}
        </button>
        {canUnstageLocalKnowledgeDoc(doc) ? (
          <button className="btn btn-sm" type="button" disabled={scanning || !!gitUpdating} onClick={() => onGitStage([doc.path], "unstage")}>
            {gitUpdating === "unstage" ? tx("移出中", "Unstaging") : tx("移出暂存区", "Unstage")}
          </button>
        ) : (
          <button className="btn btn-sm" type="button" disabled={scanning || !!gitUpdating || !canStageLocalKnowledgeDoc(doc)} onClick={() => onGitStage([doc.path], "stage")}>
            {gitUpdating === "stage" ? tx("加入中", "Staging") : tx("加入暂存区", "Stage")}
          </button>
        )}
      </div>
    </div>
  );
}

function LocalKnowledgeGitBadge({
  doc,
  tx,
}: {
  doc: LocalKnowledgeDocument;
  tx: (zh: string, en: string) => string;
}) {
  const tone = localKnowledgeGitTone(doc);
  const detail = localKnowledgeGitDetail(doc, tx);
  return (
    <em className={`local-context-git-badge is-${tone}`} title={detail}>
      {localKnowledgeGitLabel(doc, tx)}
    </em>
  );
}

function LocalContextProgressBar({
  progress,
  tx,
}: {
  progress: LocalContextProgress;
  tx: (zh: string, en: string) => string;
}) {
  const safePercent = Math.max(0, Math.min(100, Math.round(progress.percent || 0)));
  const tone = progress.tone || "running";
  return (
    <div className={`local-context-progress is-${tone}`} role="status" aria-live="polite">
      <div className="local-context-progress-head">
        <strong>{progress.title}</strong>
        <span>{safePercent}%</span>
      </div>
      <div className="local-context-progress-track" aria-label={tx("导入进度", "Import progress")}>
        <span style={{ width: `${safePercent}%` }} />
      </div>
      <p>{progress.detail}</p>
    </div>
  );
}

function KnowledgeTreeNodeView({
  node,
  depth,
  activePath,
  selectedPaths,
  onOpenPath,
  onTogglePath,
  tx,
}: {
  node: LocalKnowledgeTreeNode;
  depth: number;
  activePath: string;
  selectedPaths: string[];
  onOpenPath: (path: string) => void;
  onTogglePath: (path: string) => void;
  tx: (zh: string, en: string) => string;
}) {
  const firstPath = node.path || findFirstTreeDocument(node);
  const isDocument = node.kind === "document" && !!node.path;
  const selected = isDocument && selectedPaths.includes(node.path || "");
  const active = isDocument && activePath === node.path;
  return (
    <div className="knowledge-tree-node">
      <div
        className={[
          "knowledge-tree-row",
          `is-${node.kind}`,
          active ? "is-active" : "",
          selected ? "is-selected" : "",
        ].filter(Boolean).join(" ")}
        style={{ paddingLeft: `${depth * 14 + 8}px` }}
      >
        {isDocument ? (
          <input
            type="checkbox"
            checked={selected}
            aria-label={tx("选择文档", "Select document")}
            onChange={() => onTogglePath(node.path || "")}
          />
        ) : (
          <span className="knowledge-tree-mark" />
        )}
        <button type="button" onClick={() => firstPath && onOpenPath(firstPath)}>
          <span>{node.label}</span>
          {node.count ? <small>{node.count}</small> : null}
        </button>
      </div>
      {node.children?.length ? (
        <div className="knowledge-tree-children">
          {node.children.slice(0, 36).map((child) => (
            <KnowledgeTreeNodeView
              key={child.id}
              node={child}
              depth={depth + 1}
              activePath={activePath}
              selectedPaths={selectedPaths}
              onOpenPath={onOpenPath}
              onTogglePath={onTogglePath}
              tx={tx}
            />
          ))}
          {node.children.length > 36 ? (
            <div className="knowledge-tree-more" style={{ paddingLeft: `${(depth + 1) * 14 + 26}px` }}>
              {tx(`还有 ${node.children.length - 36} 项`, `${node.children.length - 36} more`)}
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

function LocalContextDetail({
  index,
  activeDoc,
  selectedDocs,
  selectedConcepts,
  prompt,
  teams,
  selectedTeamID,
  syncScope,
  createPublicShare,
  uploadResult,
  uploading,
  gitUpdating,
  activeReadStatus,
  activeReadStatusLoading,
  preview,
  previewLoading,
  previewError,
  reviewDecision,
  reviewNote,
  tx,
  copied,
  standalone,
  onTeamChange,
  onSyncScopeChange,
  onCreatePublicShareChange,
  onSaveLibrary,
  onSaveActiveDoc,
  onGitStage,
  onCopyPrompt,
  onCopyPaths,
  onCopyCompilePrompt,
  onCopyText,
  onCopyPath,
  onReviewDecisionChange,
  onReviewNoteChange,
  onAddTrackedRootSuggestion,
  onPickTrackedRootDirectory,
}: {
  index: LocalKnowledgeIndexResponse | null;
  activeDoc: LocalKnowledgeDocument | null;
  selectedDocs: LocalKnowledgeDocument[];
  selectedConcepts: LocalKnowledgeConcept[];
  prompt: string;
  teams: Team[];
  selectedTeamID: string;
  syncScope: LocalDocumentSyncScope;
  createPublicShare: boolean;
  uploadResult: LocalDocumentLibraryUploadResponse | null;
  uploading: boolean;
  gitUpdating: "" | LocalGitStageAction;
  activeReadStatus: LocalDocumentReadStatusResponse | null;
  activeReadStatusLoading: boolean;
  preview: LocalDocumentPreviewResponse | null;
  previewLoading: boolean;
  previewError: string;
  reviewDecision: LocalContextReviewDecision;
  reviewNote: string;
  tx: (zh: string, en: string) => string;
  copied: string;
  standalone?: boolean;
  onTeamChange: (value: string) => void;
  onSyncScopeChange: (value: LocalDocumentSyncScope) => void;
  onCreatePublicShareChange: (value: boolean) => void;
  onSaveLibrary: () => void;
  onSaveActiveDoc: () => void;
  onGitStage: (paths: string[], action: LocalGitStageAction) => void;
  onCopyPrompt: () => void;
  onCopyPaths: () => void;
  onCopyCompilePrompt: () => void;
  onCopyText: (marker: string, value: string) => void;
  onCopyPath: (path: string) => void;
  onReviewDecisionChange: (path: string, decision: LocalContextReviewDecision) => void;
  onReviewNoteChange: (path: string, note: string) => void;
  onAddTrackedRootSuggestion: (path: string, label?: string) => void;
  onPickTrackedRootDirectory: () => void;
}) {
  const selectedProjects = Array.from(new Set(selectedDocs.map((doc) => doc.project_name || dirnameFromPath(doc.path)).filter(Boolean)));
  const questionCard = buildQuestionCard(selectedDocs, selectedConcepts, tx);
  const decisionCard = buildDecisionCard(selectedDocs, activeDoc, tx);
  const handoffCard = buildHandoffCard(selectedDocs, uploadResult, tx);
  const libraryResultCard = buildLibraryResultCard(uploadResult, tx);
  const suggestedDecision = localContextReviewSuggestedDecision(activeDoc);
  const effectiveDecision = reviewDecision === "unreviewed" ? suggestedDecision : reviewDecision;
  const reviewHandoff = localContextReviewHandoffText(activeDoc, effectiveDecision, reviewNote, tx);
  const previewSource = preview?.content || activeDoc?.excerpt || "";
  const previewHeadings = preview?.heading_items?.length ? preview.heading_items : activeDoc?.heading_items || [];
  const readModeLabel = activeReadStatus?.mode === "prefer_original"
    ? tx("当前读原文", "Reading original")
    : activeReadStatus?.mode === "hub_fallback"
      ? tx("当前读 Hub 副本", "Reading Hub copy")
      : activeReadStatus?.mode === "hub_only"
        ? tx("只读 Hub 副本", "Hub copy only")
        : tx("当前读原文", "Reading original");
  const hasReviewContext = !!activeDoc || selectedDocs.length > 0 || !!uploadResult;
  return (
    <div className={standalone ? "local-context-detail is-standalone" : "local-context-detail"}>
      <div className="agent-context-review-head">
        <div>
          <h3>{tx("Agent Context Review", "Agent Context Review")}</h3>
          <p>{tx("只审查资料如何进入 Vola 和 Agent 资产，不自动改写原文。", "Review how a document becomes Vola and Agent context; the original file is not edited automatically.")}</p>
        </div>
        {activeDoc ? (
          <span className={`agent-context-review-state is-${effectiveDecision}`}>
            {localContextReviewDecisionLabel(effectiveDecision, tx)}
          </span>
        ) : null}
      </div>
      {hasReviewContext ? (
        <div className="local-context-detail-stats">
          <span><strong>{selectedDocs.length}</strong>{tx("已选文件", "files")}</span>
          <span><strong>{selectedProjects.length}</strong>{tx("相关项目", "projects")}</span>
          <span><strong>{selectedConcepts.length}</strong>{tx("相关概念", "concepts")}</span>
          <span><strong>{index?.warnings?.length || 0}</strong>{tx("提醒", "warnings")}</span>
        </div>
      ) : null}

      {activeDoc ? (
        <section className="agent-context-review">
          <div className="agent-context-review-preview">
            <div className="agent-context-review-preview-head">
              <div>
                <strong>{activeDoc.title || fileNameFromPath(activeDoc.path)}</strong>
                <small>{activeDoc.path}</small>
              </div>
              <div className="agent-context-review-preview-actions">
                <span>{readModeLabel}</span>
                {preview?.truncated ? <span>{tx("预览已截断", "Preview truncated")}</span> : null}
                <button className="btn btn-sm" type="button" onClick={() => onCopyPath(activeDoc.path)}>
                  {copied === activeDoc.path ? tx("已复制", "Copied") : tx("复制路径", "Copy path")}
                </button>
              </div>
            </div>
            {previewHeadings.length ? (
              <div className="agent-context-review-outline" aria-label={tx("标题目录", "Outline")}>
                {previewHeadings.slice(0, 14).map((heading, index) => (
                  <button
                    key={`${heading.level}:${heading.anchor || heading.text}:${index}`}
                    type="button"
                    style={{ paddingLeft: `${Math.max(0, heading.level - 1) * 12 + 10}px` }}
                    onClick={() => scrollMarkdownPreviewToHeading(heading)}
                  >
                    {heading.text}
                  </button>
                ))}
              </div>
            ) : null}
            <div className="agent-context-review-markdown" data-color-mode="light">
              {previewLoading ? (
                <div className="agent-context-review-placeholder">
                  <strong>{tx("正在读取 Markdown 预览...", "Loading Markdown preview...")}</strong>
                  <span>{tx("只读取安全的 Markdown 内容，系统保护目录不会自动展开。", "Only safe Markdown content is read; protected system folders are not expanded automatically.")}</span>
                </div>
              ) : previewError ? (
                <div className="agent-context-review-placeholder is-warning">
                  <strong>{tx("无法自动预览", "Preview unavailable")}</strong>
                  <span>{previewError}</span>
                </div>
              ) : previewSource ? (
                <Suspense
                  fallback={(
                    <div className="agent-context-review-placeholder">
                      <strong>{tx("正在准备阅读内容...", "Preparing reading content...")}</strong>
                    </div>
                  )}
                >
                  <MarkdownPreview
                    source={previewSource}
                    className="agent-context-review-rendered"
                    style={{ background: "transparent" }}
                  />
                </Suspense>
              ) : (
                <div className="agent-context-review-placeholder">
                  <strong>{tx("还没有可读预览", "No readable preview yet")}</strong>
                  <span>{tx("选择左侧 Markdown 后，这里显示只读预览和标题目录。", "Select a Markdown file on the left to show a read-only preview and outline.")}</span>
                </div>
              )}
            </div>
          </div>

          <aside className="agent-context-review-side">
            <section className="agent-context-review-panel">
              <div className="agent-context-review-panel-head">
                <strong>{tx("来源与副本", "Source and copy")}</strong>
                <span>{activeReadStatusLoading ? tx("检查中", "Checking") : readModeLabel}</span>
              </div>
              {activeReadStatusLoading ? (
                <p>{tx("正在检查原文和 Vola 保存的副本。", "Checking the original file and Vola saved copy.")}</p>
              ) : activeReadStatus ? (
                <>
                  <p>{activeReadStatus.message || tx("Vola 优先说明当前读取来源。", "Vola shows the current reading source first.")}</p>
                  <div className="local-document-read-status-pills">
                    <span>{activeReadStatus.original_exists ? tx("原文可用", "Original available") : tx("原文缺失", "Original missing")}</span>
                    <span>{activeReadStatus.hub_exists ? tx("Hub 副本可用", "Hub copy available") : tx("还未保存 Hub 副本", "No Hub copy yet")}</span>
                  </div>
                  <div className="local-document-read-status-paths">
                    {activeReadStatus.original_path ? (
                      <button type="button" onClick={() => onCopyPath(activeReadStatus.original_path || "")}>
                        <span>{tx("原始路径", "Original path")}</span>
                        <small>{activeReadStatus.original_path}</small>
                      </button>
                    ) : null}
                    {activeReadStatus.hub_path ? (
                      <button type="button" onClick={() => onCopyPath(activeReadStatus.hub_path || "")}>
                        <span>{tx("Vola Hub 副本", "Vola Hub copy")}</span>
                        <small>{activeReadStatus.hub_path}</small>
                      </button>
                    ) : null}
                  </div>
                  {activeReadStatus.original_path && !activeReadStatus.original_exists ? (
                    <div className="local-document-read-status-suggestions">
                      <strong>{tx("重新绑定项目目录", "Reconnect project root")}</strong>
                      {(activeReadStatus.suggestions || []).map((item) => (
                        <button key={item.path} type="button" onClick={() => onAddTrackedRootSuggestion(item.path, item.label)}>
                          <span>{item.label || fileNameFromPath(item.path)}</span>
                          <small>{item.reason || item.path}</small>
                        </button>
                      ))}
                      <button className="btn btn-sm" type="button" onClick={onPickTrackedRootDirectory}>
                        {tx("手动选择目录", "Choose directory")}
                      </button>
                    </div>
                  ) : null}
                </>
              ) : (
                <>
                  <p>{tx("这篇资料还没有保存到 Vola。当前预览读取的是原始 Markdown 文件。", "This document has not been saved to Vola yet. The preview reads the original Markdown file.")}</p>
                  <div className="local-document-read-status-pills">
                    <span>{tx("当前读原文", "Reading original")}</span>
                    <span>{tx("尚无 Hub 副本", "No Hub copy yet")}</span>
                  </div>
                </>
              )}
            </section>

            <section className="agent-context-review-panel">
              <div className="agent-context-review-panel-head">
                <strong>{tx("保存策略", "Save policy")}</strong>
                <span>{tx("原文不改", "Original unchanged")}</span>
              </div>
              <p>{localKnowledgeGitSavePolicy(activeDoc, tx)}</p>
              <div className="agent-context-review-policy-pills">
                <span>{tx("保存 Hub 副本", "Hub copy")}</span>
                <span>{tx("可云端同步", "Cloud syncable")}</span>
                <span>{tx("不自动进 Git", "No auto Git")}</span>
              </div>
              <div className="local-document-git-status">
                <div>
                  <strong>{tx("项目 Git", "Project Git")}</strong>
                  <LocalKnowledgeGitBadge doc={activeDoc} tx={tx} />
                  <span>{localKnowledgeGitDetail(activeDoc, tx)}</span>
                  {activeDoc.git_root ? <small>{sourceShortPath(activeDoc.git_root)} / {activeDoc.git_relative_path}</small> : null}
                </div>
                {canUnstageLocalKnowledgeDoc(activeDoc) ? (
                  <button className="btn btn-sm" type="button" disabled={!!gitUpdating} onClick={() => onGitStage([activeDoc.path], "unstage")}>
                    {gitUpdating === "unstage" ? tx("处理中...", "Working...") : tx("移出暂存区", "Unstage")}
                  </button>
                ) : (
                  <button className="btn btn-sm" type="button" disabled={!!gitUpdating || !canStageLocalKnowledgeDoc(activeDoc)} onClick={() => onGitStage([activeDoc.path], "stage")}>
                    {gitUpdating === "stage" ? tx("处理中...", "Working...") : tx("加入暂存区", "Stage")}
                  </button>
                )}
              </div>
            </section>

            <section className="agent-context-review-panel">
              <div className="agent-context-review-panel-head">
                <strong>{tx("AI 提炼", "AI extraction")}</strong>
                <span>{activeDoc.concepts?.length ? tx(`${activeDoc.concepts.length} 个概念`, `${activeDoc.concepts.length} concepts`) : tx("待补充", "Pending")}</span>
              </div>
              <p>{activeDoc.summary || activeDoc.excerpt || tx("这篇资料还没有摘要。保存后可让 AI 提炼为项目决策、Skill、MCP 说明或长期上下文。", "No summary yet. After saving, AI can turn it into a project decision, Skill, MCP note, or long-term context.")}</p>
              {activeDoc.concepts?.length ? (
                <div className="local-knowledge-chip-list">
                  {activeDoc.concepts.slice(0, 12).map((concept, index) => <span key={`${concept}:${index}`}>{concept}</span>)}
                </div>
              ) : null}
            </section>

            <section className="agent-context-review-panel">
              <div className="agent-context-review-panel-head">
                <strong>{tx("人工审查", "Human review")}</strong>
                <span>{reviewDecision === "unreviewed" && suggestedDecision !== "unreviewed" ? tx("已有建议", "Suggested") : localContextReviewDecisionLabel(effectiveDecision, tx)}</span>
              </div>
              {suggestedDecision !== "unreviewed" ? (
                <button
                  className="agent-context-review-suggestion"
                  type="button"
                  onClick={() => onReviewDecisionChange(activeDoc.path, suggestedDecision)}
                >
                  <span>{tx("建议归类", "Suggested classification")}</span>
                  <strong>{localContextReviewDecisionLabel(suggestedDecision, tx)}</strong>
                </button>
              ) : null}
              <div className="agent-context-review-actions">
                {LOCAL_CONTEXT_REVIEW_OPTIONS.map((option) => (
                  <button
                    key={option.decision}
                    type="button"
                    className={effectiveDecision === option.decision ? "is-active" : ""}
                    onClick={() => onReviewDecisionChange(activeDoc.path, option.decision)}
                  >
                    {tx(option.zh, option.en)}
                  </button>
                ))}
              </div>
              <textarea
                className="agent-context-review-note"
                value={reviewNote}
                maxLength={2000}
                placeholder={tx("只写审查备注或 AI 建议确认，不改原文。", "Write review notes or confirm AI suggestions; the original file stays untouched.")}
                onChange={(event) => onReviewNoteChange(activeDoc.path, event.target.value)}
              />
              <div className="agent-context-review-panel-actions">
                <button className="btn btn-primary btn-sm" type="button" disabled={uploading} onClick={onSaveActiveDoc}>
                  {uploading ? tx("保存中...", "Saving...") : tx("保存当前资料到 Vola", "Save current to Vola")}
                </button>
                <button className="btn btn-sm" type="button" disabled={!reviewHandoff} onClick={() => onCopyText("local-context-review-handoff", reviewHandoff)}>
                  {copied === "local-context-review-handoff" ? tx("已复制", "Copied") : tx("复制审查交接", "Copy review handoff")}
                </button>
              </div>
            </section>

            <section className="agent-context-review-panel">
              <div className="agent-context-review-panel-head">
                <strong>{tx("链接关系", "Linked context")}</strong>
                <span>{tx("给 AI 找上下文", "For AI context")}</span>
              </div>
              <div className="local-knowledge-relations">
                <div>
                  <strong>{tx("反向链接", "Backlinks")}</strong>
                  {activeDoc.backlinks?.length ? activeDoc.backlinks.slice(0, 6).map((backlink) => (
                    <button key={`${backlink.source_path}:${backlink.text}`} type="button" onClick={() => onCopyPath(backlink.source_path)}>
                      <span>{backlink.source_title || fileNameFromPath(backlink.source_path)}</span>
                      <small>{sourceShortPath(backlink.source_path)}</small>
                    </button>
                  )) : <small>{tx("暂时没有其他文档链接到它", "No document links to it yet")}</small>}
                </div>
                <div>
                  <strong>{tx("链接出去", "Outgoing")}</strong>
                  {activeDoc.outgoing_links?.length ? activeDoc.outgoing_links.slice(0, 6).map((link) => (
                    <button key={`${link.kind}:${link.target}:${link.text}`} type="button" onClick={() => link.target_path ? onCopyPath(link.target_path) : undefined}>
                      <span>{link.text || link.target}</span>
                      <small>{link.resolved ? sourceShortPath(link.target_path) : link.kind}</small>
                    </button>
                  )) : <small>{tx("没有检测到链接", "No links detected")}</small>}
                </div>
              </div>
            </section>
          </aside>
        </section>
      ) : (
        <section className="agent-context-review-empty">
          <strong>{tx("还没有可审查的 Markdown", "No Markdown selected for review")}</strong>
          <p>{tx("扫描后从左侧选择一篇资料，再确认来源、Hub 副本和保存策略。", "After scanning, choose a document on the left to review source, Hub copy, and save policy.")}</p>
        </section>
      )}

      {hasReviewContext ? (
      <section className="local-document-library-panel">
        <div className="local-document-library-head">
          <div>
            <strong>{tx("保存到 Vola 文档库", "Save to Vola document library")}</strong>
            <p>{tx("原始文件保持不变；Vola 会保存副本，并生成 index.md、evolution.md 和给 Codex 的下一步提示词。这批资料可以同步到云端，默认不会加入 Git 备份。", "Source files stay untouched; Vola saves copies and creates index.md, evolution.md, and a next prompt for Codex. This batch can sync to the cloud and is not added to Git backup by default.")}</p>
          </div>
          <button className="btn btn-primary btn-sm" type="button" disabled={!selectedDocs.length || uploading} onClick={onSaveLibrary}>
            {uploading ? tx("保存中...", "Saving...") : tx("保存所选文档", "Save selected")}
          </button>
        </div>
        <div className="local-document-scope-block">
          <div className="local-document-scope-head">
            <strong>{tx("同步范围", "Sync scope")}</strong>
            <span>{tx("保存前确认", "Confirm before saving")}</span>
          </div>
          <div className="local-document-scope-options" role="group" aria-label={tx("同步范围", "Sync scope")}>
            <button type="button" className={syncScope === "local_only" ? "is-active" : ""} onClick={() => onSyncScopeChange("local_only")}>
              <strong>{tx("仅本机", "This device")}</strong><span>{tx("云同步会跳过", "Skipped by cloud sync")}</span>
            </button>
            <button type="button" className={syncScope === "personal_devices" ? "is-active" : ""} onClick={() => onSyncScopeChange("personal_devices")}>
              <strong>{tx("我的设备", "My devices")}</strong><span>{tx("通过 Hub 使用", "Available through Hub")}</span>
            </button>
            <button type="button" disabled={!teams.length} className={syncScope === "team" ? "is-active" : ""} onClick={() => onSyncScopeChange("team")}>
              <strong>{tx("团队共享", "Team")}</strong><span>{teams.length ? tx("发布到团队空间", "Publish to team workspace") : tx("暂无团队", "No team available")}</span>
            </button>
          </div>
          {syncScope === "team" ? (
            <select value={selectedTeamID} disabled={!teams.length} onChange={(event) => onTeamChange(event.target.value)} aria-label={tx("选择团队", "Select team")}>
              {teams.length ? teams.map((team) => (
                <option key={team.id} value={team.id}>{team.name} / {team.slug}</option>
              )) : <option value="">{tx("暂无团队", "No teams")}</option>}
            </select>
          ) : null}
          <details className="local-document-share-advanced">
            <summary>{tx("公开分享", "Public sharing")}</summary>
            <label>
              <input type="checkbox" checked={createPublicShare} onChange={(event) => onCreatePublicShareChange(event.target.checked)} />
              <span>{tx("生成公开只读链接", "Create a public read-only link")}</span>
            </label>
          </details>
        </div>
        {!standalone ? <div className="local-document-thinking-rule">
          <strong>{tx("防止只收藏不思考", "Avoid passive collecting")}</strong>
          <span>{tx("保存后先写当前问题，只读 3-5 篇，最后必须产出 Skill、MCP 说明、项目决策或待验证问题。", "After saving, state the current question, read only 3-5 docs, then produce a Skill, MCP note, project decision, or verification question.")}</span>
        </div> : null}
        {uploadResult ? (
          <div className="local-document-result">
            <div className="local-document-result-policy">
              <strong>{tx("保存策略", "Save policy")}</strong>
              <span>{syncScope === "local_only"
                ? tx("副本只保存在当前电脑，云同步会跳过，原项目 Git 保持不变。", "The copies stay on this computer, cloud sync skips them, and the source project Git remains unchanged.")
                : syncScope === "team"
                  ? tx("副本已发布到所选团队空间，原项目 Git 保持不变。", "The copies were published to the selected team workspace, and the source project Git remains unchanged.")
                  : tx("副本可通过 Vola Hub 在我的设备间使用，原项目 Git 保持不变。", "The copies can be used across my devices through Vola Hub, and the source project Git remains unchanged.")}</span>
              <div className="local-document-read-status-pills">
                <span>{tx("Vola 副本", "Vola copy")}</span>
                <span>{syncScope === "local_only" ? tx("仅本机", "This device") : syncScope === "team" ? tx("团队共享", "Team") : tx("我的设备", "My devices")}</span>
                <span>{tx("跳过 Git", "Skips Git")}</span>
              </div>
            </div>
            <div className="local-document-result-paths">
              {uploadResult.index_path ? <button type="button" onClick={() => onCopyPath(uploadResult.index_path || "")}><span>index.md</span><small>{uploadResult.index_path}</small></button> : null}
              {uploadResult.evolution_path ? <button type="button" onClick={() => onCopyPath(uploadResult.evolution_path || "")}><span>evolution.md</span><small>{uploadResult.evolution_path}</small></button> : null}
              {uploadResult.wiki_index_path ? <button type="button" onClick={() => onCopyPath(uploadResult.wiki_index_path || "")}><span>.vola/index/index.md</span><small>{uploadResult.wiki_index_path}</small></button> : null}
              {uploadResult.wiki_log_path ? <button type="button" onClick={() => onCopyPath(uploadResult.wiki_log_path || "")}><span>.vola/index/log.md</span><small>{uploadResult.wiki_log_path}</small></button> : null}
              {uploadResult.public_share?.url ? <button type="button" onClick={() => onCopyText("local-document-public-share", uploadResult.public_share?.url || "")}><span>{copied === "local-document-public-share" ? tx("已复制公开链接", "Public link copied") : tx("公开分享", "Public share")}</span><small>{uploadResult.public_share.url}</small></button> : null}
            </div>
            <div className="local-document-result-actions">
              <button className="btn btn-sm" type="button" onClick={() => onCopyText("local-document-codex-prompt", uploadResult.codex_prompt)}>
                {copied === "local-document-codex-prompt" ? tx("已复制", "Copied") : tx("复制给 Codex 的说明", "Copy instructions for Codex")}
              </button>
              <button className="btn btn-sm" type="button" onClick={() => onCopyText("local-document-thinking-prompt", uploadResult.thinking_prompt)}>
                {copied === "local-document-thinking-prompt" ? tx("已复制", "Copied") : tx("复制思考提示词", "Copy thinking prompt")}
              </button>
            </div>
            {uploadResult.warnings?.length ? (
              <div className="local-document-warnings">
                {uploadResult.warnings.slice(0, 3).map((warning) => <span key={warning}>{warning}</span>)}
              </div>
            ) : null}
          </div>
        ) : null}
      </section>
      ) : null}

      {hasReviewContext ? (
      <section className="local-context-short-pack-shell">
        <div className="local-context-short-pack-head">
          <div>
            <strong>{tx("AI 交接包", "AI handoff pack")}</strong>
            <p>{tx("把已审查的资料、路径和结论交给下个 AI，继续生成 Skill、MCP 说明、项目决策或长期上下文。", "Hand reviewed documents, paths, and decisions to the next AI so it can create Skills, MCP notes, project decisions, or long-term context.")}</p>
          </div>
          <div className="local-context-copy-actions">
            <button className="btn btn-primary btn-sm" type="button" disabled={!prompt} onClick={onCopyPrompt}>
              {copied === "local-context-prompt" ? tx("已复制提示词", "Prompt copied") : tx("复制提示词", "Copy prompt")}
            </button>
            <button className="btn btn-sm" type="button" disabled={!selectedDocs.length} onClick={onCopyPaths}>
              {copied === "local-context-paths" ? tx("已复制路径", "Paths copied") : tx("只复制路径", "Copy paths")}
            </button>
            <button className="btn btn-sm" type="button" disabled={!index?.compile?.prompt} onClick={onCopyCompilePrompt}>
              {copied === "local-context-compile-prompt" ? tx("已复制编译提示词", "Compile prompt copied") : tx("复制编译提示词", "Copy compile prompt")}
            </button>
          </div>
        </div>
        <div className="local-context-short-pack-grid">
          <LocalContextShortPackCard
            title={tx("问题卡", "Question card")}
            hint={tx("先问问题，再读资料。", "Question first, then read.")}
            body={questionCard}
            copied={copied === "local-context-question-card"}
            copyLabel={tx("复制问题卡", "Copy question card")}
            copiedLabel={tx("已复制", "Copied")}
            onCopy={() => onCopyText("local-context-question-card", questionCard)}
          />
          <LocalContextShortPackCard
            title={tx("决策卡", "Decision card")}
            hint={tx("沉淀结论和依据。", "Capture the decision and evidence.")}
            body={decisionCard}
            copied={copied === "local-context-decision-card"}
            copyLabel={tx("复制决策卡", "Copy decision card")}
            copiedLabel={tx("已复制", "Copied")}
            onCopy={() => onCopyText("local-context-decision-card", decisionCard)}
          />
          <LocalContextShortPackCard
            title={tx("交接卡", "Handoff card")}
            hint={tx("换会话也能继续。", "Keep the next session moving.")}
            body={handoffCard}
            copied={copied === "local-context-handoff-card"}
            copyLabel={tx("复制交接卡", "Copy handoff card")}
            copiedLabel={tx("已复制", "Copied")}
            onCopy={() => onCopyText("local-context-handoff-card", handoffCard)}
          />
          {reviewHandoff ? (
            <LocalContextShortPackCard
              title={tx("审查交接", "Review handoff")}
              hint={tx("说明这篇资料该进哪里。", "Show where this document should go.")}
              body={reviewHandoff}
              copied={copied === "local-context-review-handoff"}
              copyLabel={tx("复制审查交接", "Copy review handoff")}
              copiedLabel={tx("已复制", "Copied")}
              onCopy={() => onCopyText("local-context-review-handoff", reviewHandoff)}
            />
          ) : null}
          {libraryResultCard ? (
            <LocalContextShortPackCard
              title={tx("文档库结果", "Library result")}
              hint={tx("保存后给下个 AI。", "Hand this to the next AI after saving.")}
              body={libraryResultCard}
              copied={copied === "local-context-library-card"}
              copyLabel={tx("复制结果包", "Copy result pack")}
              copiedLabel={tx("已复制", "Copied")}
              onCopy={() => onCopyText("local-context-library-card", libraryResultCard)}
            />
          ) : null}
        </div>
        <pre className="local-context-prompt-preview">{prompt || tx("选择 Markdown 后，这里会生成可直接贴给 Codex 的提示词。", "Select Markdown files to generate a prompt you can paste into Codex.")}</pre>
        {selectedConcepts.length ? (
          <div className="local-knowledge-concepts">
            <strong>{tx("已选概念", "Selected concepts")}</strong>
            <div className="local-knowledge-chip-list">
              {selectedConcepts.slice(0, 20).map((concept, index) => <span key={`${concept.slug}:${index}`}>{concept.name}<small>{concept.count}</small></span>)}
            </div>
          </div>
        ) : null}
        {selectedDocs.length ? (
          <div className="local-context-selected-list">
            {selectedDocs.slice(0, 14).map((doc) => (
              <div key={doc.path}>
                <strong>{doc.title || fileNameFromPath(doc.path)}</strong>
                <small>{doc.path}</small>
              </div>
            ))}
            {selectedDocs.length > 14 ? <p>{tx(`还有 ${selectedDocs.length - 14} 个文件未展示。`, `${selectedDocs.length - 14} more files not shown.`)}</p> : null}
          </div>
        ) : null}
      </section>
      ) : null}
    </div>
  );
}

function LocalContextShortPackCard({
  title,
  hint,
  body,
  copied,
  copyLabel,
  copiedLabel,
  onCopy,
}: {
  title: string;
  hint: string;
  body: string;
  copied: boolean;
  copyLabel: string;
  copiedLabel: string;
  onCopy: () => void;
}) {
  return (
    <div className="local-context-short-pack-card">
      <div className="local-context-short-pack-meta">
        <strong>{title}</strong>
        <span>{hint}</span>
      </div>
      <pre>{body}</pre>
      <button className="btn btn-sm" type="button" onClick={onCopy}>
        {copied ? copiedLabel : copyLabel}
      </button>
    </div>
  );
}

function codexBriefStats(data: CodexConsoleResponse | null) {
  const memoryCandidates = data?.memory_candidates || [];
  const runs = data?.runs || [];
  const hooks = data?.hooks || [];
  const failedRuns = runs.filter((item) => item.errors > 0);
  const failedProjects = new Set(failedRuns.map((item) => item.project || item.thread_title).filter(Boolean));
  const artifactProjects = data?.artifact_registry?.project_count || new Set((data?.artifacts || []).map((item) => item.project).filter(Boolean)).size;
  return {
    pendingMemory: memoryCandidates.filter((item) => !item.conflict && isMemoryActionable(item)).length,
    memoryConflicts: memoryCandidates.filter((item) => item.conflict && isMemoryActionable(item)).length,
    failedRuns: failedRuns.length,
    failedProjects: failedProjects.size,
    hookReview: hooks.filter((item) => item.status === "manual_required" || item.risk_level === "high").length,
    skillDrafts: data?.skill_candidates.length || 0,
    handovers: data?.handovers.length || 0,
    artifacts: data?.artifacts.length || 0,
    artifactProjects,
    artifactRegistrySaved: data?.artifact_registry?.status === "saved",
    threads: data?.threads.length || 0,
  };
}

function codexBriefRecentText(data: CodexConsoleResponse | null) {
  const chunks: string[] = [];
  for (const thread of (data?.threads || []).slice(0, 20)) {
    chunks.push(thread.title, thread.summary || "", thread.project || "");
  }
  for (const run of (data?.runs || []).slice(0, 20)) {
    chunks.push(run.thread_title, run.project || "");
    for (const event of (run.events || []).slice(0, 4)) {
      chunks.push(event.title, event.detail || "");
    }
  }
  return chunks.join("\n").toLowerCase();
}

function BriefDashboard({
  data,
  overview,
  tx,
  onOpenAdvanced,
}: {
  data: CodexConsoleResponse | null;
  overview: CodexConsoleResponse["overview"] | undefined;
  tx: (zh: string, en: string) => string;
  onOpenAdvanced: (view: ConsoleView, selectedID?: string) => void;
}) {
  const stats = codexBriefStats(data);
  const latestProject = overview?.workspaces?.[0];
  const promptSuggestions = buildPromptSuggestions(data, stats, tx);
  const memoryHighlights = (data?.memory_candidates || [])
    .filter(isMemoryActionable)
    .sort((left, right) => Number(!!right.conflict) - Number(!!left.conflict))
    .slice(0, 1);
  const preparedItems = buildPreparedAgentItems(data, stats, latestProject?.name, tx);
  const allTaskItems = buildBriefTaskItems(data, stats, tx);
  const taskItems = allTaskItems.slice(0, 4);
  const actionableTaskCount = allTaskItems.filter((item) => !item.disabled && !item.isEmpty).length;
  const nextPromptTemplate = tx(
    `请先读取 Vola 里${latestProject?.name ? ` ${latestProject.name} 的` : ""}项目交接、长期记忆候选和交付物索引；如果目标是桌面端，请验证 macOS Vola.app。完成后说明改了哪些文件、验证结果和未验证项。`,
    `Read Vola${latestProject?.name ? ` ${latestProject.name}` : ""} project handoff, memory candidates, and artifact registry first. If the target is desktop, verify the macOS Vola.app. Finish with changed files, verification results, and anything not verified.`,
  );
  return (
    <div className="codex-console-brief-board">
      <section className="codex-console-workbench" aria-label={tx("Codex Console 工作台", "Codex Console workbench")}>
        <div className="codex-console-action-queue">
          <div className="codex-console-action-head">
            <div>
              <h3>{tx("现在要处理的事", "What needs attention")}</h3>
              <p>{tx("只放会影响后续 AI 使用效果的项目。", "Only items that affect later AI usefulness are shown here.")}</p>
            </div>
            <span>{actionableTaskCount ? tx(`${countLabel(actionableTaskCount)} 项待处理`, `${countLabel(actionableTaskCount)} to review`) : tx("暂无待处理", "Nothing pending")}</span>
          </div>
          <div className="codex-console-task-list">
            {taskItems.map((item) => (
              <BriefTaskCard
                key={item.title}
                title={item.title}
                body={item.body}
                meta={item.meta}
                result={item.result}
                action={item.action}
                tone={item.tone}
                disabled={item.disabled}
                isEmpty={item.isEmpty}
                onAction={() => onOpenAdvanced(item.view, item.selectedID)}
              />
            ))}
          </div>
        </div>

        <aside className="codex-console-next-panel">
          <div className="dashboard-section-head compact">
            <div>
              <h3>{tx("给下个 AI 的提示词", "Prompt for the next AI")}</h3>
              <p>{tx("复制后直接贴到新会话，先让它读取 Vola 已整理的资料。", "Copy this into a new session so it reads the context Vola already organized.")}</p>
            </div>
          </div>
          <PromptTemplateBox text={nextPromptTemplate} tx={tx} />
          <div className="codex-console-brief-metrics" aria-label={tx("资料概览", "Context overview")}>
            <button type="button" onClick={() => onOpenAdvanced("memory")}>
              <strong>{countLabel(stats.memoryConflicts + stats.pendingMemory)}</strong>
              <span>{tx("记忆候选", "Memory")}</span>
            </button>
            <button type="button" onClick={() => onOpenAdvanced("handovers")}>
              <strong>{countLabel(stats.handovers)}</strong>
              <span>{tx("交接材料", "Handovers")}</span>
            </button>
            <button type="button" onClick={() => onOpenAdvanced("artifacts")}>
              <strong>{countLabel(stats.artifacts)}</strong>
              <span>{tx("交付物", "Artifacts")}</span>
            </button>
            <button type="button" onClick={() => onOpenAdvanced("skill_candidates")}>
              <strong>{countLabel(stats.skillDrafts)}</strong>
              <span>{tx("Skill 草稿", "Skill drafts")}</span>
            </button>
          </div>
        </aside>
      </section>

      <section className="codex-console-brief-section is-compact">
        <div className="dashboard-section-head compact">
          <div>
            <h3>{tx("常用资料入口", "Common context")}</h3>
            <p>{tx("需要交接、保存索引或审查候选时从这里进入。", "Use these when you need handoff context, saved indexes, or candidate review.")}</p>
          </div>
        </div>
        <div className="codex-console-prepared-list is-compact">
          {preparedItems.map((item) => (
            <BriefPreparedItem
              key={item.title}
              title={item.title}
              body={item.body}
              state={item.state}
              action={item.action}
              disabled={item.disabled}
              onAction={() => onOpenAdvanced(item.view)}
            />
          ))}
        </div>
      </section>

      <div className="codex-console-brief-secondary-grid">
        <section className="codex-console-brief-section">
          <div className="dashboard-section-head compact">
            <div>
              <h3>{tx("提示词改进建议", "Prompt improvements")}</h3>
              <p>{tx("保留最容易影响结果的几条。", "The few points most likely to affect the result.")}</p>
            </div>
          </div>
          <div className="codex-console-prompt-list">
            {promptSuggestions.map((item) => (
              <PromptSuggestionCard
                key={item.title}
                title={item.title}
                body={item.body}
                example={item.example}
                source={item.source}
                tx={tx}
              />
            ))}
          </div>
        </section>

        <section className="codex-console-brief-section">
          <div className="dashboard-section-head compact">
            <div>
              <h3>{tx("长期记忆", "Long-term memory")}</h3>
              <p>{tx("确认前不会写入长期记忆。", "Nothing is saved as long-term memory before review.")}</p>
            </div>
            <span className="dashboard-card-link-muted">{stats.memoryConflicts ? tx("有相似记忆", "possible overlap") : stats.pendingMemory ? tx("值得确认", "worth reviewing") : tx("暂无新建议", "nothing new")}</span>
          </div>
          <div className="codex-console-memory-value-list">
            {memoryHighlights.length ? (
              memoryHighlights.map((item) => <MemoryValueCard key={item.id} item={item} tx={tx} />)
            ) : (
              <MemoryValueCard tx={tx} />
            )}
          </div>
        </section>
      </div>

      <section className="codex-console-brief-section is-expert">
        <details className="codex-console-expert-details">
          <summary>
            <span>
              <strong>{tx("专业资料和编辑入口", "Expert records and editing")}</strong>
              <small>{tx("需要审查、编辑或追溯时再打开。", "Open only when you need review, editing, or traceability.")}</small>
            </span>
          </summary>
          <AdvancedViewButtons data={data} tx={tx} onOpen={onOpenAdvanced} />
          <div className="codex-console-brief-guardrails">
            <strong>{tx("自动处理边界", "Automation boundary")}</strong>
            <p>{tx("Vola 会整理、预览和生成草稿；长期记忆写入、Skill 安装、Hook 启用仍需要人工确认。", "Vola organizes, previews, and drafts; saving long-term memory, installing skills, and enabling hooks still require human approval.")}</p>
          </div>
        </details>
      </section>
    </div>
  );
}

type BriefTaskTone = "bad" | "warn" | "neutral" | "ok";

type BriefTaskItem = {
  title: string;
  body: string;
  meta: string;
  result: string;
  action: string;
  view: ConsoleView;
  selectedID?: string;
  tone: BriefTaskTone;
  disabled: boolean;
  isEmpty?: boolean;
};

function buildBriefTaskItems(
  data: CodexConsoleResponse | null,
  stats: ReturnType<typeof codexBriefStats>,
  tx: (zh: string, en: string) => string,
): BriefTaskItem[] {
  const items: BriefTaskItem[] = [];
  const memoryCandidates = data?.memory_candidates || [];
  const memoryConflict = memoryCandidates.find((item) => item.conflict && isMemoryActionable(item));
  const pendingMemory = memoryCandidates.find((item) => !item.conflict && isMemoryActionable(item));
  const skillDrafts = (data?.skill_candidates || []).filter((item) => {
    if (isArchivedSkillCandidate(item)) return false;
    const status = (item.status || "").toLowerCase();
    return status !== "ready" || !item.skill_path;
  });
  const unsavedHandover = (data?.handovers || []).find((item) => !item.path);
  const hookReview = (data?.hooks || []).find((item) => item.status === "manual_required" || item.risk_level === "high");
  const failedRun = (data?.runs || []).find((item) => item.errors > 0);

  if (memoryConflict) {
    items.push({
      title: tx("处理相似记忆", "Review overlapping memory"),
      body: tx("有候选记忆和已有长期记忆相似。确认合并方式后，再让后续 AI 使用这些背景。", "A candidate overlaps with existing long-term memory. Choose how to merge it before later AI uses the context."),
      meta: tx(`${countLabel(stats.memoryConflicts)} 条需要确认`, `${countLabel(stats.memoryConflicts)} need review`),
      result: tx("后续 AI 不会读到互相打架的背景。", "Later AI will not read conflicting context."),
      action: tx("处理记忆", "Review memory"),
      view: "memory",
      selectedID: memoryConflict.id,
      tone: "bad",
      disabled: false,
    });
  }

  if (pendingMemory) {
    items.push({
      title: tx("确认长期记忆候选", "Review memory candidates"),
      body: tx("这些内容可能是稳定偏好、项目背景或固定流程。确认前不会写入长期记忆。", "These may be stable preferences, project context, or repeat workflows. Nothing is saved before review."),
      meta: tx(`${countLabel(stats.pendingMemory)} 条可确认`, `${countLabel(stats.pendingMemory)} reviewable`),
      result: tx("后续 AI 会少问背景，少按旧前提处理任务。", "Later AI can ask less and avoid stale assumptions."),
      action: tx("查看候选", "View candidates"),
      view: "memory",
      selectedID: pendingMemory.id,
      tone: "warn",
      disabled: false,
    });
  }

  if (hookReview) {
    items.push({
      title: tx("审查 Hook 风险", "Review hook risk"),
      body: tx("发现需要人工确认的 Hook 或高风险脚本。Vola 不会自动启用它们。", "A hook or high-risk script needs human review. Vola will not enable it automatically."),
      meta: tx(`${countLabel(stats.hookReview)} 项需审查`, `${countLabel(stats.hookReview)} to review`),
      result: tx("启用脚本前先确认权限和影响范围。", "Permissions and impact are reviewed before scripts are enabled."),
      action: tx("查看 Hook", "View hooks"),
      view: "hooks",
      selectedID: hookReview.id,
      tone: "bad",
      disabled: false,
    });
  }

  if (failedRun) {
    items.push({
      title: tx("查看失败执行记录", "Check failed run"),
      body: tx("最近执行记录里有失败信号。继续同类任务前，建议先看失败发生在哪里。", "A recent run has failure signals. Check where it failed before continuing similar work."),
      meta: tx(`${countLabel(stats.failedRuns)} 条失败记录`, `${countLabel(stats.failedRuns)} failed runs`),
      result: tx("继续同类任务时可以避开已知失败点。", "Similar work can avoid known failure points."),
      action: tx("查看记录", "View run"),
      view: "runs",
      selectedID: failedRun.id,
      tone: "warn",
      disabled: false,
    });
  }

  if (skillDrafts.length) {
    items.push({
      title: tx("审查 Skill 草稿", "Review skill drafts"),
      body: tx("先看命名、适用范围和同步目标，再决定是否分配给 Codex、Claude Code、Cursor 或 Gemini CLI。", "Review the name, scope, and sync target before assigning it to Codex, Claude Code, Cursor, or Gemini CLI."),
      meta: tx(`${countLabel(skillDrafts.length)} 条待审查`, `${countLabel(skillDrafts.length)} to review`),
      result: tx("常用流程会变成可复用规则，不用每次重讲。", "Repeat workflows become reusable rules."),
      action: tx("查看草稿", "View drafts"),
      view: "skill_candidates",
      selectedID: skillDrafts[0]?.id,
      tone: "warn",
      disabled: false,
    });
  }

  if (unsavedHandover) {
    items.push({
      title: tx("保存项目交接", "Save project handoff"),
      body: tx(`${unsavedHandover.project} 已生成交接摘要，保存后后续 AI 可以直接读取项目状态。`, `${unsavedHandover.project} has a handoff summary. Save it so later AI can read the project state directly.`),
      meta: tx(`${countLabel(stats.handovers)} 份交接材料`, `${countLabel(stats.handovers)} handoffs`),
      result: tx("换会话或换同事时不用翻旧记录。", "New sessions and teammates can start without digging through old records."),
      action: tx("查看交接", "View handoff"),
      view: "handovers",
      selectedID: unsavedHandover.id,
      tone: "neutral",
      disabled: false,
    });
  }

  if (stats.artifacts > 0 && !stats.artifactRegistrySaved) {
    items.push({
      title: tx("保存交付物索引", "Save artifact registry"),
      body: tx("报告、截图、文档和生成文件已经识别出来。保存索引后，后续 AI 更容易区分结果和验证证据。", "Reports, screenshots, documents, and generated files were found. Saving the registry helps later AI distinguish outputs from evidence."),
      meta: tx(`${countLabel(stats.artifacts)} 个交付物`, `${countLabel(stats.artifacts)} artifacts`),
      result: tx("下次接手能直接知道哪些文件能交付。", "The next session can tell which files are deliverables."),
      action: tx("查看交付物", "View artifacts"),
      view: "artifacts",
      selectedID: data?.artifacts[0]?.id,
      tone: "neutral",
      disabled: false,
    });
  }

  if (!items.length) {
    items.push({
      title: tx("暂无必须处理的项", "Nothing needs review"),
      body: tx("可以直接复制右侧提示词开始新会话；需要追溯时再打开下面的专业入口。", "You can copy the prompt on the right into a new session. Open expert views only when tracing details."),
      meta: tx("资料已整理", "Context organized"),
      result: tx("当前不需要额外审查。", "No extra review is needed now."),
      action: tx("无需操作", "No action needed"),
      view: "brief",
      tone: "ok",
      disabled: true,
      isEmpty: true,
    });
  }

  return items;
}

function BriefTaskCard({
  title,
  body,
  meta,
  result,
  action,
  tone,
  disabled,
  isEmpty,
  onAction,
}: {
  title: string;
  body: string;
  meta: string;
  result: string;
  action: string;
  tone: BriefTaskTone;
  disabled: boolean;
  isEmpty?: boolean;
  onAction: () => void;
}) {
  return (
    <article className={`codex-console-task-card tone-${tone}${isEmpty ? " is-empty" : ""}`}>
      <small>{meta}</small>
      <strong>{title}</strong>
      <p>{body}</p>
      <span className="codex-console-task-result">{result}</span>
      {isEmpty ? (
        <b>{action}</b>
      ) : (
        <button type="button" disabled={disabled} onClick={onAction}>
          {action}
        </button>
      )}
    </article>
  );
}

function buildPromptSuggestions(
  data: CodexConsoleResponse | null,
  stats: ReturnType<typeof codexBriefStats>,
  tx: (zh: string, en: string) => string,
) {
  const recentText = codexBriefRecentText(data);
  const hasDesktopSignals = recentText.includes("desktop") ||
    recentText.includes("桌面") ||
    recentText.includes("vola.app") ||
    recentText.includes("tauri");
  const hasVerificationSignals = recentText.includes("验证") ||
    recentText.includes("test") ||
    recentText.includes("build") ||
    recentText.includes("screenshot") ||
    stats.failedRuns > 0;
  const items: Array<{
    title: string;
    body: string;
    example: string;
    source: string;
  }> = [];
  items.push({
    title: hasDesktopSignals ? tx("你最近在区分桌面端和网页版", "You are distinguishing desktop from web") : tx("先说明要验证哪个端", "Name the target surface first"),
    body: hasDesktopSignals
      ? tx("最近记录里出现桌面端 / Tauri / Vola.app 相关工作，下次提示词直接点名桌面端，可以减少测错对象。", "Recent records mention desktop / Tauri / Vola.app work. Naming the desktop app directly reduces wrong-surface checks.")
      : tx("如果任务涉及桌面或网页，开头就写清楚目标端，AI 更不容易测错地方。", "If a task involves desktop or web, name the target surface up front so the AI checks the right place."),
    example: hasDesktopSignals
      ? tx("请以桌面端为准，打开新构建的 macOS Vola.app 验证，不要只验证网页版。", "Use the desktop app as the source of truth. Open the newly built macOS Vola.app, not just the web page.")
      : tx("请先确认本次要验证的是桌面端、网页版还是两者都要。", "First confirm whether this should be verified on desktop, web, or both."),
    source: hasDesktopSignals ? tx("依据：最近 Codex 记录里有桌面端相关信号", "Based on recent desktop-related Codex signals") : tx("依据：当前工作包含多端入口", "Based on the multi-surface app context"),
  });
  items.push({
    title: tx("把长期事实交给 Vola 记忆", "Put long-term facts into Vola memory"),
    body: stats.memoryConflicts > 0
      ? tx("当前有相似记忆，提示词里可以要求先展示候选和冲突，再由你确认。", "There is overlapping memory now; ask the AI to show candidates and conflicts before saving.")
      : tx("项目背景、个人偏好和固定工作方式适合写成候选记忆，后续 AI 会少问很多。", "Project context, personal preferences, and stable workflows are good memory candidates and reduce repeated questions."),
    example: tx("如果发现长期偏好、项目背景或固定流程，请作为 Vola 记忆候选展示；冲突时先让我确认。", "If you find stable preferences, project context, or repeatable workflows, show them as Vola memory candidates; ask me before resolving conflicts."),
    source: stats.pendingMemory || stats.memoryConflicts
      ? tx("依据：当前已有可审查的记忆候选", "Based on current memory candidates")
      : tx("依据：Vola 会持续从 Codex 记录里提取长期事实", "Based on Vola's long-term fact extraction"),
  });
  if (hasVerificationSignals) {
    items.push({
      title: tx("把验收标准写清楚", "State the acceptance check"),
      body: stats.failedRuns > 0
        ? tx("历史执行里有失败信号，提示词最好写明要跑哪些测试、看哪个端、哪些没验证必须说明。", "Past runs contain failure signals. Specify tests, target surface, and unverified areas.")
        : tx("最近记录里有验证、构建或截图相关工作，提示词里写清验收方式会减少返工。", "Recent records include verification, build, or screenshot work. Stating acceptance checks reduces rework."),
      example: tx("完成后请列出验证命令、实际结果、桌面端截图或观察，以及没有验证的部分。", "After finishing, list verification commands, results, desktop observations or screenshots, and anything not verified."),
      source: stats.failedRuns > 0
        ? tx("依据：当前执行记录里有失败信号", "Based on failure signals in runs")
        : tx("依据：最近 Codex 记录里有验证相关信号", "Based on recent verification-related Codex signals"),
    });
  }
  if (stats.artifacts > 0) {
    items.push({
      title: tx("要求说明交付物用途", "Ask for artifact purpose"),
      body: tx("让 AI 最后说明改了哪些文件、哪些是最终交付物，后续接手会容易很多。", "Ask the AI to explain changed files and final deliverables so later handoff is easier."),
      example: tx("最后请说明生成或修改了哪些文件，每个文件给用户或下一个 Agent 的用途是什么。", "At the end, explain which files were created or changed and how each one helps the user or next agent."),
      source: tx("依据：Codex 记录里已识别到交付物引用", "Based on artifact references found in Codex records"),
    });
  }
  return items.slice(0, 3);
}

function BriefPreparedItem({
  title,
  body,
  state,
  action,
  disabled,
  onAction,
}: {
  title: string;
  body: string;
  state: string;
  action: string;
  disabled: boolean;
  onAction: () => void;
}) {
  return (
    <article className="codex-console-prepared-item">
      <div>
        <strong>{title}</strong>
        <p>{body}</p>
      </div>
      <div>
        <small>{state}</small>
        <button type="button" disabled={disabled} onClick={onAction}>{action}</button>
      </div>
    </article>
  );
}

function PromptSuggestionCard({
  title,
  body,
  example,
  source,
  tx,
}: {
  title: string;
  body: string;
  example: string;
  source: string;
  tx: (zh: string, en: string) => string;
}) {
  return (
    <article className="codex-console-prompt-card">
      <div className="codex-console-prompt-card-head">
        <span>{tx("建议", "Advice")}</span>
        <strong>{title}</strong>
      </div>
      <p>{body}</p>
      <div className="codex-console-prompt-example">
        <span>{tx("可以这样写", "Try this wording")}</span>
        <p>{example}</p>
      </div>
      <small>{source}</small>
    </article>
  );
}

function cleanMemoryValuePreview(
  value: string | undefined,
  fallback: string | undefined,
  tx: (zh: string, en: string) => string,
) {
  const raw = cleanPreviewText(value || fallback);
  const taskGroup = raw.match(/Task Group:\s*([^#\n]+?)(?:\s+scope:|$)/i);
  if (taskGroup?.[1]) {
    const group = shortPreview(taskGroup[1].replace(/\s+/g, " ").trim(), 90);
    return tx(
      `这条记录描述了 ${group} 的项目背景和处理范围。`,
      `This records project context and workflow scope for ${group}.`,
    );
  }
  if (/ad-hoc notes/i.test(raw) || /memories\/extensions/i.test(raw)) {
    return tx(
      "这条记录来自 Codex 记忆扩展，包含某个项目的长期说明；确认后可以合并进 Vola 记忆。",
      "This comes from a Codex memory extension and contains long-term project notes; after review it can be merged into Vola memory.",
    );
  }
  const text = raw
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/`([^`]+)`/g, "$1")
    .replace(/#{1,6}\s*/g, "")
    .replace(/\/Users\/[^\s，。；,;]+/g, "本机项目路径")
    .replace(/\b[\w.-]+\/(?:[\w.@-]+\/){1,}[\w.@-]+\b/g, "相关资料")
    .replace(/\s+/g, " ")
    .trim();
  return shortPreview(text, 180);
}

function memoryValueReason(item: CodexConsoleMemoryCandidate, tx: (zh: string, en: string) => string) {
  if (item.conflict) {
    return tx("它和已有长期记忆相似，先确认合并方式，可以避免后续 AI 读到互相冲突的背景。", "It overlaps with existing memory. Reviewing the merge avoids later AI reading conflicting context.");
  }
  if (item.kind === "chronicle") {
    return tx("它记录的是反复出现的工作方式，写入后后续 AI 可以直接沿用，不用每次重新解释。", "It captures a repeated workflow, so later AI can reuse it without asking again.");
  }
  return tx("它像项目背景或稳定偏好，写入后后续 AI 会少问一次，也更不容易按错误前提处理任务。", "It looks like project context or a stable preference, so later AI can ask less and avoid wrong assumptions.");
}

function buildMemoryConflictDraft(
  item: CodexConsoleMemoryCandidate,
  tx: (zh: string, en: string) => string,
) {
  const title = cleanPreviewText(item.title) || tx("Codex 记忆", "Codex memory");
  const existing = cleanPreviewText(item.conflict?.existing_content);
  const candidate = cleanPreviewText(item.conflict?.candidate_content || item.content);
  const lines = [
    `# ${tx("长期记忆：", "Long-term memory: ")}${title}`,
    "",
    `## ${tx("已确认背景", "Confirmed context")}`,
    "",
    existing || tx("这里填写已经确认的旧记忆。", "Add the confirmed existing memory here."),
    "",
    `## ${tx("这次新增背景", "New context from this candidate")}`,
    "",
    candidate || tx("这里填写这次候选里值得保留的内容。", "Add the useful candidate content here."),
    "",
    `## ${tx("后续 AI 应该怎么用", "How later AI should use this")}`,
    "",
    tx(
      "- 后续处理相关任务时先读取这条长期记忆；如果任务和本条不相关，不要强行套用。",
      "- Later AI should read this memory for related tasks; if the task is unrelated, do not force it.",
    ),
  ];
  return lines.join("\n").trim();
}

function MemoryValueCard({
  item,
  tx,
}: {
  item?: CodexConsoleMemoryCandidate;
  tx: (zh: string, en: string) => string;
}) {
  if (!item) {
    return (
      <div className="codex-console-memory-value-card is-empty">
        <strong>{tx("暂无新的长期记忆建议", "No new memory suggestions")}</strong>
        <p>{tx("当 Codex 记录里出现稳定偏好、项目背景或工作方式时，Vola 会把它放到候选池。", "When Codex records stable preferences, project context, or work habits, Vola will put them in the candidate pool.")}</p>
        <small>{tx("不用操作。", "No action needed.")}</small>
      </div>
    );
  }
  const value = memoryValueReason(item, tx);
  return (
    <article className={item.conflict ? "codex-console-memory-value-card has-conflict" : "codex-console-memory-value-card"}>
      <div className="codex-console-memory-value-head">
        <span>{item.conflict ? tx("需要确认", "Needs review") : tx("值得记住", "Worth saving")}</span>
        <strong>{item.conflict ? tx("有一条候选记忆和旧记忆相似", "One candidate overlaps with existing memory") : tx("建议确认一条长期记忆", "Suggested long-term memory")}</strong>
      </div>
      <p>{cleanMemoryValuePreview(item.content, item.title, tx) || item.title}</p>
      <div className="codex-console-memory-reason">
        <span>{tx("为什么有用", "Why it matters")}</span>
        <p>{value}</p>
      </div>
    </article>
  );
}

function buildPreparedAgentItems(
  data: CodexConsoleResponse | null,
  stats: ReturnType<typeof codexBriefStats>,
  latestProject: string | undefined,
  tx: (zh: string, en: string) => string,
) {
  return [
    {
      title: tx("项目接手材料", "Project handoff"),
      body: latestProject
        ? tx(`已把 ${latestProject} 的线程、执行记录和交付物整理成接手摘要，后续 AI 可以先读这里。`, `Threads, runs, and artifacts for ${latestProject} are organized into a handoff the next AI can read first.`)
        : tx("已把最近项目的线程、执行记录和交付物整理成接手摘要，后续 AI 可以先读这里。", "Recent project threads, runs, and artifacts are organized into handoffs the next AI can read first."),
      state: stats.handovers ? tx("已准备好", "Prepared") : tx("等待更多记录", "Waiting for more records"),
      action: tx("查看交接", "View handovers"),
      view: "handovers" as ConsoleView,
      disabled: stats.handovers === 0,
    },
    {
      title: tx("交付物用途说明", "Artifact usage"),
      body: tx("已把报告、截图、HTML、文档和生成文件按用途归类，后续 AI 可以知道哪些是结果、哪些是验证证据。", "Reports, screenshots, HTML, documents, and generated files are grouped by purpose so later AI can tell outputs from evidence."),
      state: stats.artifacts ? (stats.artifactRegistrySaved ? tx("索引已保存", "Registry saved") : tx("已识别交付物", "Artifacts found")) : tx("暂无交付物", "No artifacts yet"),
      action: tx("查看交付物", "View artifacts"),
      view: "artifacts" as ConsoleView,
      disabled: stats.artifacts === 0,
    },
    {
      title: tx("长期记忆候选", "Long-term memory candidates"),
      body: stats.memoryConflicts
        ? tx("发现和旧记忆相似的候选。Vola 会先展示差异，避免后续 AI 读到互相冲突的背景。", "Overlapping memory candidates were found. Vola shows the differences first so later AI does not read conflicting context.")
        : tx("发现可能会长期有用的项目背景、偏好或流程。确认后，后续 AI 可以少问、少误解。", "Potentially useful project context, preferences, or workflows were found. After review, later AI can ask less and avoid misunderstanding."),
      state: stats.memoryConflicts ? tx("需要确认", "Needs review") : stats.pendingMemory ? tx("可确认", "Reviewable") : tx("暂无新建议", "Nothing new"),
      action: tx("查看记忆", "View memory"),
      view: "memory" as ConsoleView,
      disabled: stats.pendingMemory === 0 && stats.memoryConflicts === 0,
    },
    {
      title: tx("可复用流程草稿", "Reusable workflow drafts"),
      body: tx("成功完成的 Codex 线程会变成 Skill 草稿，专业用户审查后再分配给 Codex、Claude Code、Cursor 或 Gemini CLI。", "Successful Codex threads become skill drafts that experts can review before assigning to Codex, Claude Code, Cursor, or Gemini CLI."),
      state: stats.skillDrafts ? tx("待审查", "Needs review") : tx("暂无草稿", "No drafts yet"),
      action: tx("查看草稿", "View drafts"),
      view: "skill_candidates" as ConsoleView,
      disabled: stats.skillDrafts === 0,
    },
    {
      title: tx("自动化和 Hook 风险", "Automations and hook risks"),
      body: tx("自动化和 hook 只进入清单与风险审查。Vola 不会自动启用脚本，也不会替用户授权高风险行为。", "Automations and hooks only enter inventory and risk review. Vola does not enable scripts or authorize high-risk actions automatically."),
      state: (data?.hooks.length || 0) > 0 || (data?.automations.length || 0) > 0 ? tx("已纳入审查", "In review") : tx("暂无风险项", "No risk items"),
      action: (data?.hooks.length || 0) > 0 ? tx("查看 Hook", "View hooks") : tx("查看自动化", "View automations"),
      view: ((data?.hooks.length || 0) > 0 ? "hooks" : "automations") as ConsoleView,
      disabled: (data?.hooks.length || 0) === 0 && (data?.automations.length || 0) === 0,
    },
  ];
}

function PromptTemplateBox({
  text,
  tx,
}: {
  text: string;
  tx: (zh: string, en: string) => string;
}) {
  const [copiedTemplate, setCopiedTemplate] = useState(false);
  const copy = async () => {
    await navigator.clipboard?.writeText(text);
    setCopiedTemplate(true);
    window.setTimeout(() => setCopiedTemplate(false), 1400);
  };
  return (
    <div className="codex-console-prompt-template">
      <p>{text}</p>
      <button className="btn btn-outline" type="button" onClick={() => void copy()}>
        {copiedTemplate ? tx("已复制", "Copied") : tx("复制提示词", "Copy prompt")}
      </button>
    </div>
  );
}

function AdvancedViewButtons({
  data,
  tx,
  onOpen,
  compact = false,
}: {
  data: CodexConsoleResponse | null;
  tx: (zh: string, en: string) => string;
  onOpen: (view: ConsoleView) => void;
  compact?: boolean;
}) {
  const items: Array<[ConsoleView, string, number]> = [
    ["memory", tx("记忆候选", "Memory"), data?.memory_candidates.length || 0],
    ["handovers", tx("项目交接", "Handovers"), data?.handovers.length || 0],
    ["skill_candidates", tx("Skill 草稿", "Skill drafts"), data?.skill_candidates.length || 0],
    ["runs", tx("执行记录", "Runs"), data?.runs.length || 0],
    ["threads", tx("原始线程", "Threads"), data?.threads.length || 0],
    ["artifacts", tx("交付物", "Artifacts"), data?.artifacts.length || 0],
    ["automations", tx("自动化", "Automations"), data?.automations.length || 0],
    ["hooks", tx("Hook 审查", "Hooks"), data?.hooks.length || 0],
  ];
  return (
    <div className={compact ? "codex-console-advanced-buttons is-compact" : "codex-console-advanced-buttons"}>
      {items.map(([view, label, count]) => (
        <button key={view} type="button" onClick={() => onOpen(view)}>
          <span>{label}</span>
          <strong>{advancedViewStatus(view, count, data, tx)}</strong>
        </button>
      ))}
    </div>
  );
}

function advancedViewStatus(
  view: ConsoleView,
  count: number,
  data: CodexConsoleResponse | null,
  tx: (zh: string, en: string) => string,
) {
  if (!count) return tx("暂无", "None");
  if (view === "memory") {
    const stats = codexBriefStats(data);
    if (stats.memoryConflicts) return tx("需确认", "Review");
    return tx("可查看", "Ready");
  }
  if (view === "handovers") return tx("可接手", "Ready");
  if (view === "skill_candidates") return tx("待审查", "Review");
  if (view === "artifacts") return tx("已整理", "Organized");
  if (view === "hooks") return tx("需审查", "Review");
  return tx("可追溯", "Traceable");
}

function ThreadTable({
  items,
  selectedID,
  onSelect,
  tx,
  locale,
}: {
  items: CodexConsoleThread[];
  selectedID: string;
  onSelect: (id: string) => void;
  tx: (zh: string, en: string) => string;
  locale: "zh-CN" | "en";
}) {
  if (!items.length) return <div className="empty-action-state"><p>{tx("还没有线程。", "No threads yet.")}</p></div>;
  return (
    <table className="codex-console-table">
      <thead>
        <tr>
          <th>{tx("线程", "Thread")}</th>
          <th>{tx("项目", "Project")}</th>
          <th>{tx("事件", "Events")}</th>
          <th>{tx("更新时间", "Updated")}</th>
        </tr>
      </thead>
      <tbody>
        {items.map((item) => (
          <tr key={item.id} className={selectedID === item.id ? "is-selected" : ""} onClick={() => onSelect(item.id)}>
            <td><strong>{item.title}</strong><small>{shortPreview(item.summary, 110) || sourceShortPath(item.source_path)}</small></td>
            <td>{item.project || "—"}</td>
            <td>{item.tool_calls + item.tool_results} · {item.message_count}</td>
            <td>{formatDateTime(item.updated_at || item.started_at, locale)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function RunTable({
  items,
  selectedID,
  onSelect,
  tx,
  locale,
}: {
  items: CodexConsoleRun[];
  selectedID: string;
  onSelect: (id: string) => void;
  tx: (zh: string, en: string) => string;
  locale: "zh-CN" | "en";
}) {
  if (!items.length) return <div className="empty-action-state"><p>{tx("还没有 Runs。", "No runs yet.")}</p></div>;
  return (
    <table className="codex-console-table">
      <thead>
        <tr>
          <th>{tx("Run", "Run")}</th>
          <th>{tx("工具", "Tools")}</th>
          <th>{tx("浏览器 / 电脑", "Browser / Computer")}</th>
          <th>{tx("更新时间", "Updated")}</th>
        </tr>
      </thead>
      <tbody>
        {items.map((item) => (
          <tr key={item.id} className={selectedID === item.id ? "is-selected" : ""} onClick={() => onSelect(item.id)}>
            <td><strong>{item.thread_title}</strong><small>{item.project || sourceShortPath(item.source_path)}</small></td>
            <td>{item.tool_calls} / {item.tool_results}</td>
            <td>{item.browser_actions} / {item.computer_actions}</td>
            <td>{formatDateTime(item.updated_at || item.started_at, locale)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function AutomationList({
  items,
  selectedID,
  onSelect,
  tx,
}: {
  items: CodexConsoleAutomation[];
  selectedID: string;
  onSelect: (id: string) => void;
  tx: (zh: string, en: string) => string;
}) {
  if (!items.length) return <div className="empty-action-state"><p>{tx("还没有自动化。", "No automations.")}</p></div>;
  return (
    <div className="codex-console-card-list">
      {items.map((item) => (
        <button key={item.id} type="button" className={selectedID === item.id ? "is-selected" : ""} onClick={() => onSelect(item.id)}>
          <span className={`codex-console-pill tone-${statusTone(item.health || item.status)}`}>{automationHealthLabel(item.health, tx)}</span>
          <span className={`codex-console-pill tone-${statusTone(item.status)}`}>{item.status || "unknown"}</span>
          <strong>{item.name}</strong>
          <small>{item.kind || "automation"} · {item.next_run_at || item.schedule || item.id}</small>
        </button>
      ))}
    </div>
  );
}

function ArtifactList({
  items,
  selectedID,
  onSelect,
  tx,
}: {
  items: CodexConsoleArtifact[];
  selectedID: string;
  onSelect: (id: string) => void;
  tx: (zh: string, en: string) => string;
}) {
  const [projectFilter, setProjectFilter] = useState("all");
  const [roleFilter, setRoleFilter] = useState("all");
  const [query, setQuery] = useState("");
  const projectOptions = useMemo(() => {
    const projects = new Set(items.map((item) => item.project || "unassigned"));
    return Array.from(projects).sort((left, right) => left.localeCompare(right));
  }, [items]);
  const roleOptions = useMemo(() => {
    const roles = new Set(items.map((item) => item.role || "file-reference"));
    return Array.from(roles).sort((left, right) => artifactRoleLabel(left, tx).localeCompare(artifactRoleLabel(right, tx)));
  }, [items, tx]);
  const filteredItems = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return items.filter((item) => {
      const project = item.project || "unassigned";
      const role = item.role || "file-reference";
      if (projectFilter !== "all" && project !== projectFilter) return false;
      if (roleFilter !== "all" && role !== roleFilter) return false;
      if (!needle) return true;
      return [
        item.name,
        item.project,
        item.thread_title,
        item.handoff_note,
        item.agent_instruction,
        item.review_note,
        item.artifact_path,
        item.source_path,
      ].some((value) => (value || "").toLowerCase().includes(needle));
    });
  }, [items, projectFilter, query, roleFilter]);
  if (!items.length) return <div className="empty-action-state"><p>{tx("还没有交付物。", "No artifacts.")}</p></div>;
  const visibleItems = filteredItems.slice(0, 300);
  return (
    <div className="codex-console-card-list">
      <div className="codex-console-artifact-filters">
        <input
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder={tx("搜索交付物、项目或用途", "Search artifacts, projects, or usage")}
        />
        <select value={projectFilter} onChange={(event) => setProjectFilter(event.target.value)}>
          <option value="all">{tx("全部项目", "All projects")}</option>
          {projectOptions.map((project) => (
            <option key={project} value={project}>{project === "unassigned" ? tx("未归属项目", "Unassigned") : project}</option>
          ))}
        </select>
        <select value={roleFilter} onChange={(event) => setRoleFilter(event.target.value)}>
          <option value="all">{tx("全部用途", "All roles")}</option>
          {roleOptions.map((role) => (
            <option key={role} value={role}>{artifactRoleLabel(role, tx)}</option>
          ))}
        </select>
      </div>
      {filteredItems.length > visibleItems.length || filteredItems.length !== items.length ? (
        <div className="dashboard-card-link-muted">
          {tx(`显示 ${visibleItems.length} / ${filteredItems.length} 条，来源 ${items.length} 条`, `Showing ${visibleItems.length} / ${filteredItems.length}, from ${items.length}`)}
        </div>
      ) : null}
      {!filteredItems.length ? (
        <div className="empty-action-state"><p>{tx("没有符合条件的交付物。", "No artifacts match the filters.")}</p></div>
      ) : null}
      {visibleItems.map((item) => (
        <button key={item.id} type="button" className={selectedID === item.id ? "is-selected" : ""} onClick={() => onSelect(item.id)}>
          <span className="codex-console-pill tone-neutral">{artifactRoleLabel(item.role, tx)}</span>
          {item.review_status ? <span className={`codex-console-pill tone-${statusTone(item.review_status)}`}>{artifactReviewStatusLabel(item.review_status, tx)}</span> : null}
          <strong>{item.name}</strong>
          <small>{item.handoff_note || item.project || item.thread_title || sourceShortPath(item.source_path)}</small>
        </button>
      ))}
    </div>
  );
}

function HookList({
  items,
  selectedID,
  onSelect,
  tx,
}: {
  items: CodexConsoleHookRisk[];
  selectedID: string;
  onSelect: (id: string) => void;
  tx: (zh: string, en: string) => string;
}) {
  if (!items.length) return <div className="empty-action-state"><p>{tx("还没有 hook 风险资产。", "No hook risk assets.")}</p></div>;
  return (
    <div className="codex-console-card-list">
      {items.map((item) => (
        <button key={item.id} type="button" className={selectedID === item.id ? "is-selected" : ""} onClick={() => onSelect(item.id)}>
          <span className={`codex-console-pill tone-${statusTone(item.risk_level || item.status)}`}>{item.risk_level || item.status}</span>
          <strong>{item.name}</strong>
          <small>{item.risk_signals?.length ? item.risk_signals.join(", ") : item.bundle || item.kind}</small>
        </button>
      ))}
    </div>
  );
}

function memoryReviewStatusLabel(status: string | undefined, tx: (zh: string, en: string) => string) {
  const value = (status || "review_required").toLowerCase();
  if (value === "accepted") return tx("已接受", "Accepted");
  if (value === "ignored") return tx("已忽略", "Ignored");
  if (value === "deferred") return tx("已延后", "Deferred");
  return tx("待确认", "Needs review");
}

function memoryCandidateDisplayTitle(item: CodexConsoleMemoryCandidate) {
  const raw = cleanPreviewText(item.content);
  const taskGroup = raw.match(/Task Group:\s*([^#\n]+?)(?:\s+scope:|$)/i);
  if (taskGroup?.[1]) return shortPreview(taskGroup[1].replace(/\s+/g, " ").trim(), 96);

  const frontmatterName = raw.match(/^---[\s\S]*?\nname:\s*["']?([^"'\n]+)["']?/i);
  if (frontmatterName?.[1]) return shortPreview(frontmatterName[1].replace(/[_-]+/g, " ").trim(), 96);

  const heading = raw.match(/^\s{0,3}#{1,3}\s+(.+)$/m);
  if (heading?.[1]) {
    const cleanHeading = heading[1].replace(/`/g, "").replace(/\s+/g, " ").trim();
    if (cleanHeading && !/^raw memories$/i.test(cleanHeading) && !/^ad-hoc notes$/i.test(cleanHeading)) {
      return shortPreview(cleanHeading, 96);
    }
  }

  const title = cleanPreviewText(item.title)
    .replace(/^memories\/(?:rollout_summaries|extensions\/ad_hoc\/notes|skills)\//, "")
    .replace(/^memories\//, "")
    .replace(/\/SKILL$/, "")
    .replace(/^20\d{2}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}-[A-Za-z0-9]+-/, "")
    .split("/")
    .pop();
  return shortPreview((title || item.title || "Memory candidate").replace(/[_-]+/g, " ").trim(), 96);
}

function MemoryList({
  items,
  selectedID,
  onSelect,
  tx,
}: {
  items: CodexConsoleMemoryCandidate[];
  selectedID: string;
  onSelect: (id: string) => void;
  tx: (zh: string, en: string) => string;
}) {
  const [query, setQuery] = useState("");
  const [mode, setMode] = useState<"actionable" | "conflict" | "all">("actionable");
  const entries = useMemo(() => {
    return items
      .map((item) => ({
        item,
        title: memoryCandidateDisplayTitle(item),
        summary: cleanMemoryValuePreview(item.content, item.title, tx),
      }))
      .sort((left, right) => {
        const leftPriority = Number(!!left.item.conflict) * 2 + Number(isMemoryActionable(left.item));
        const rightPriority = Number(!!right.item.conflict) * 2 + Number(isMemoryActionable(right.item));
        if (rightPriority !== leftPriority) return rightPriority - leftPriority;
        return left.title.localeCompare(right.title);
      });
  }, [items, tx]);
  const filteredEntries = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return entries.filter((entry) => {
      if (mode === "actionable" && !isMemoryActionable(entry.item)) return false;
      if (mode === "conflict" && !entry.item.conflict) return false;
      if (!needle) return true;
      return [
        entry.title,
        entry.summary,
        entry.item.title,
        entry.item.kind,
        entry.item.source_path,
      ].some((value) => (value || "").toLowerCase().includes(needle));
    });
  }, [entries, mode, query]);
  if (!items.length) return <div className="empty-action-state"><p>{tx("还没有记忆候选。", "No memory candidates.")}</p></div>;
  return (
    <>
      <div className="codex-console-list-tools is-stacked">
        <div>
          <strong>{tx("记忆候选", "Memory candidates")}</strong>
          <span>{tx("确认前不会写入长期记忆。", "Nothing is saved as long-term memory before review.")}</span>
        </div>
        <div className="codex-console-memory-filters">
          <input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={tx("搜索候选、项目或关键词", "Search candidates, projects, or keywords")}
          />
          <select value={mode} onChange={(event) => setMode(event.target.value as "actionable" | "conflict" | "all")}>
            <option value="actionable">{tx("待处理", "Actionable")}</option>
            <option value="conflict">{tx("相似记忆", "Overlaps")}</option>
            <option value="all">{tx("全部", "All")}</option>
          </select>
        </div>
      </div>
      <div className="codex-console-card-list">
        {!filteredEntries.length ? (
          <div className="empty-action-state"><p>{tx("没有符合条件的记忆候选。", "No memory candidates match the filters.")}</p></div>
        ) : null}
        {filteredEntries.map(({ item, title, summary }) => (
          <button key={item.id} type="button" className={selectedID === item.id ? "is-selected" : ""} onClick={() => onSelect(item.id)}>
            <span className={`codex-console-pill tone-${statusTone(item.review_status)}`}>{memoryReviewStatusLabel(item.review_status, tx)}</span>
            {item.conflict ? <span className="codex-console-pill tone-warn">{tx("相似记忆", "Overlap")}</span> : null}
            <strong>{title}</strong>
            <small>{item.conflict ? item.conflict.message : summary}</small>
          </button>
        ))}
      </div>
    </>
  );
}

function SkillCandidateList({
  items,
  selectedID,
  onSelect,
  tx,
  locale,
  archivedCount,
  showArchived,
  onShowArchivedChange,
}: {
  items: CodexConsoleSkillCandidate[];
  selectedID: string;
  onSelect: (id: string) => void;
  tx: (zh: string, en: string) => string;
  locale: "zh-CN" | "en";
  archivedCount: number;
  showArchived: boolean;
  onShowArchivedChange: (value: boolean) => void;
}) {
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<"open" | "unsaved" | "draft" | "ready" | "archived" | "all">("open");
  const [projectFilter, setProjectFilter] = useState("all");
  const projectOptions = useMemo(() => {
    const projects = new Set(items.map((item) => item.project || "unassigned"));
    return Array.from(projects).sort((left, right) => left.localeCompare(right));
  }, [items]);
  const visibleItems = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return items.filter((item) => {
      const status = (item.status || "").toLowerCase();
      const project = item.project || "unassigned";
      if (projectFilter !== "all" && project !== projectFilter) return false;
      if (statusFilter === "open" && (status === "ready" || status === "archived")) return false;
      if (statusFilter === "unsaved" && item.skill_path) return false;
      if (statusFilter === "draft" && (!item.skill_path || status === "ready" || status === "archived")) return false;
      if (statusFilter === "ready" && status !== "ready") return false;
      if (statusFilter === "archived" && status !== "archived") return false;
      if (!needle) return true;
      return [
        item.title,
        item.name,
        item.project,
        item.thread_title,
        ...(item.signals || []),
      ].some((value) => (value || "").toLowerCase().includes(needle));
    });
  }, [items, projectFilter, query, statusFilter]);
  useEffect(() => {
    if (!showArchived && statusFilter === "archived") {
      setStatusFilter("open");
    }
  }, [showArchived, statusFilter]);
  useEffect(() => {
    if (showArchived && statusFilter === "open" && items.length > 0 && items.every(isArchivedSkillCandidate)) {
      setStatusFilter("archived");
    }
  }, [items, showArchived, statusFilter]);
  useEffect(() => {
    if (!visibleItems.length) return;
    if (!visibleItems.some((item) => item.id === selectedID)) {
      onSelect(visibleItems[0].id);
    }
  }, [onSelect, selectedID, visibleItems]);
  if (!items.length) {
    return (
      <div className="empty-action-state">
        <p>{archivedCount ? tx("当前只剩已归档草稿。", "Only archived drafts remain.") : tx("还没有候选 Skill。", "No skill candidates.")}</p>
        {archivedCount ? (
          <button className="btn btn-outline" type="button" onClick={() => onShowArchivedChange(true)}>
            {tx("显示已归档", "Show archived")}
          </button>
        ) : null}
      </div>
    );
  }
  return (
    <>
      <div className="codex-console-list-tools is-stacked">
        <div>
          <strong>{tx("Skill 草稿", "Skill drafts")}</strong>
          <span>
            {archivedCount && !showArchived
              ? tx(`当前显示 ${countLabel(items.length)} 条，另有 ${countLabel(archivedCount)} 条归档草稿隐藏`, `Showing ${countLabel(items.length)} drafts, with ${countLabel(archivedCount)} archived hidden`)
              : tx(`当前显示 ${countLabel(items.length)} 条草稿`, `Showing ${countLabel(items.length)} drafts`)}
          </span>
        </div>
        <div className="codex-console-skill-filters">
          <input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={tx("搜索草稿、项目或信号", "Search drafts, projects, or signals")}
          />
          <select value={statusFilter} onChange={(event) => setStatusFilter(event.target.value as "open" | "unsaved" | "draft" | "ready" | "archived" | "all")}>
            <option value="open">{tx("待审查", "Needs review")}</option>
            <option value="unsaved">{tx("未保存", "Not saved")}</option>
            <option value="draft">{tx("已保存草稿", "Saved drafts")}</option>
            <option value="ready">{tx("已确认", "Ready")}</option>
            {showArchived ? <option value="archived">{tx("已归档", "Archived")}</option> : null}
            <option value="all">{tx("全部状态", "All statuses")}</option>
          </select>
          <select value={projectFilter} onChange={(event) => setProjectFilter(event.target.value)}>
            <option value="all">{tx("全部项目", "All projects")}</option>
            {projectOptions.map((project) => (
              <option key={project} value={project}>{project === "unassigned" ? tx("未归属项目", "Unassigned") : project}</option>
            ))}
          </select>
          {archivedCount ? (
            <button className="btn btn-outline" type="button" onClick={() => onShowArchivedChange(!showArchived)}>
              {showArchived ? tx("隐藏归档", "Hide archived") : tx("显示归档", "Show archived")}
            </button>
          ) : null}
        </div>
      </div>
      <div className="codex-console-card-list">
        {visibleItems.length !== items.length ? (
          <div className="dashboard-card-link-muted">
            {tx(`显示 ${countLabel(visibleItems.length)} / ${countLabel(items.length)} 条草稿`, `Showing ${countLabel(visibleItems.length)} / ${countLabel(items.length)} drafts`)}
          </div>
        ) : null}
        {!visibleItems.length ? (
          <div className="empty-action-state"><p>{tx("没有符合条件的 Skill 草稿。", "No skill drafts match the filters.")}</p></div>
        ) : null}
        {visibleItems.map((item) => (
          <button key={item.id} type="button" className={selectedID === item.id ? "is-selected" : ""} onClick={() => onSelect(item.id)}>
            <span className={`codex-console-pill tone-${confidenceTone(item.confidence)}`}>{confidenceLabel(item.confidence)}</span>
            <span className={`codex-console-pill tone-${skillCandidateStatusTone(item)}`}>{skillCandidateStatusLabel(item, tx)}</span>
            <strong>{item.title || item.name}</strong>
            <small>
              {tx(
                `${item.project || "unassigned"} · ${item.tool_calls} 次工具调用 · ${item.artifact_count} 个交付物 · ${formatDateTime(item.updated_at, locale)}`,
                `${item.project || "unassigned"} · ${item.tool_calls} tool calls · ${item.artifact_count} artifacts · ${formatDateTime(item.updated_at, locale)}`,
              )}
            </small>
            {item.signals?.length ? <small>{item.signals.join(" · ")}</small> : null}
          </button>
        ))}
      </div>
    </>
  );
}

function HandoverList({
  items,
  selectedID,
  onSelect,
  tx,
  locale,
}: {
  items: CodexConsoleHandoverSummary[];
  selectedID: string;
  onSelect: (id: string) => void;
  tx: (zh: string, en: string) => string;
  locale: "zh-CN" | "en";
}) {
  if (!items.length) return <div className="empty-action-state"><p>{tx("还没有项目交接摘要。", "No project handover summaries.")}</p></div>;
  return (
    <div className="codex-console-card-list">
      {items.map((item) => (
        <button key={item.id} type="button" className={selectedID === item.id ? "is-selected" : ""} onClick={() => onSelect(item.id)}>
          <span className="codex-console-pill tone-neutral">{item.project}</span>
          {item.path ? <span className="codex-console-pill tone-ok">{tx("已保存", "Saved")}</span> : null}
          <strong>{item.project}</strong>
          <small>
            {tx(
              `${item.thread_count} 线程 · ${item.run_count} 执行 · ${item.artifact_count} 交付物 · ${formatDateTime(item.latest_activity, locale)}`,
              `${item.thread_count} threads · ${item.run_count} runs · ${item.artifact_count} artifacts · ${formatDateTime(item.latest_activity, locale)}`,
            )}
          </small>
        </button>
      ))}
    </div>
  );
}

function ThreadDetail({
  item,
  locale,
  tx,
  copied,
  onCopy,
}: {
  item: CodexConsoleThread;
  locale: "zh-CN" | "en";
  tx: (zh: string, en: string) => string;
  copied: string;
  onCopy: (path?: string) => void;
}) {
  return (
    <>
      <h3>{item.title}</h3>
      <p>{cleanPreviewText(item.summary) || tx("没有摘要。", "No summary.")}</p>
      <dl className="preview-meta">
        <div><dt>Project</dt><dd>{item.project || "—"}</dd></div>
        <div><dt>Messages</dt><dd>{item.message_count}</dd></div>
        <div><dt>Tools</dt><dd>{item.tool_calls} / {item.tool_results}</dd></div>
        <div><dt>Artifacts</dt><dd>{item.artifact_count}</dd></div>
        <div><dt>Updated</dt><dd>{formatDateTime(item.updated_at || item.started_at, locale)}</dd></div>
        <div><dt>Source</dt><dd><code>{sourceShortPath(item.source_path) || "—"}</code></dd></div>
      </dl>
      <div className="drawer-actions">
        <button className="btn btn-outline" type="button" disabled={!item.source_path} onClick={() => onCopy(item.source_path)}>
          {copied === item.source_path ? tx("已复制", "Copied") : tx("复制来源路径", "Copy source path")}
        </button>
      </div>
    </>
  );
}

function RunDetail({
  item,
  locale,
  tx,
  copied,
  onCopy,
}: {
  item: CodexConsoleRun;
  locale: "zh-CN" | "en";
  tx: (zh: string, en: string) => string;
  copied: string;
  onCopy: (path?: string) => void;
}) {
  return (
    <>
      <h3>{item.thread_title}</h3>
      <p>{item.project || formatDateTime(item.updated_at || item.started_at, locale)}</p>
      <dl className="preview-meta">
        <div><dt>Tool calls</dt><dd>{item.tool_calls}</dd></div>
        <div><dt>Tool results</dt><dd>{item.tool_results}</dd></div>
        <div><dt>Browser</dt><dd>{item.browser_actions}</dd></div>
        <div><dt>Computer</dt><dd>{item.computer_actions}</dd></div>
        <div><dt>Errors</dt><dd>{item.errors}</dd></div>
      </dl>
      <div className="codex-console-event-list">
        {(item.events || []).map((event, index) => (
          <div key={`${event.type}-${event.title}-${index}`} className="codex-console-event">
            <strong>{event.title}</strong>
            <span>{event.type} · {formatDateTime(event.at, locale)}</span>
            {event.detail ? <p>{cleanPreviewText(event.detail)}</p> : null}
          </div>
        ))}
      </div>
      <div className="drawer-actions">
        <button className="btn btn-outline" type="button" disabled={!item.source_path} onClick={() => onCopy(item.source_path)}>
          {copied === item.source_path ? tx("已复制", "Copied") : tx("复制来源路径", "Copy source path")}
        </button>
      </div>
    </>
  );
}

function AutomationDetail({
  item,
  locale,
  tx,
  copied,
  onCopy,
}: {
  item: CodexConsoleAutomation;
  locale: "zh-CN" | "en";
  tx: (zh: string, en: string) => string;
  copied: string;
  onCopy: (path?: string) => void;
}) {
  return (
    <>
      <h3>{item.name}</h3>
      <p>{item.prompt || tx("没有 prompt 摘要。", "No prompt summary.")}</p>
      <dl className="preview-meta">
        <div><dt>Kind</dt><dd>{item.kind || "—"}</dd></div>
        <div><dt>Status</dt><dd>{item.status || "—"}</dd></div>
        <div><dt>Health</dt><dd>{automationHealthLabel(item.health, tx)}</dd></div>
        <div><dt>Schedule</dt><dd>{item.schedule || "—"}</dd></div>
        <div><dt>Last run</dt><dd>{formatDateTime(item.last_run_at, locale)}</dd></div>
        <div><dt>Next run</dt><dd>{formatDateTime(item.next_run_at, locale)}</dd></div>
        <div><dt>Last error</dt><dd>{item.last_error || "—"}</dd></div>
        <div><dt>Source</dt><dd><code>{sourceShortPath(item.source_path) || "—"}</code></dd></div>
      </dl>
      <div className="drawer-actions">
        <button className="btn btn-outline" type="button" disabled={!item.source_path} onClick={() => onCopy(item.source_path)}>
          {copied === item.source_path ? tx("已复制", "Copied") : tx("复制来源路径", "Copy source path")}
        </button>
      </div>
    </>
  );
}

function ArtifactDetail({
  item,
  registry,
  locale,
  tx,
  copied,
  saving,
  reviewNote,
  onReviewNoteChange,
  onCopy,
  onSave,
  onSaveReviewNote,
  onMark,
}: {
  item: CodexConsoleArtifact;
  registry: CodexConsoleArtifactRegistrySummary | undefined;
  locale: "zh-CN" | "en";
  tx: (zh: string, en: string) => string;
  copied: string;
  saving: boolean;
  reviewNote: string;
  onReviewNoteChange: (value: string) => void;
  onCopy: (path?: string) => void;
  onSave: () => void;
  onSaveReviewNote: () => void;
  onMark: (status: CodexConsoleArtifactReviewStatus) => void;
}) {
  const registryStatus = registry?.status || "not_saved";
  const canSave = (registry?.artifact_count || 0) > 0;
  const handoffPrompt = artifactHandoffPrompt(item, tx);
  const copyPath = artifactCopyPath(item);
  const copyLabel = artifactCopyPathLabel(item, tx);
  const canCopyPath = !!copyPath;
  return (
    <>
      <h3>{item.name}</h3>
      <p>{item.handoff_note || item.detail || item.thread_title || tx("没有详情。", "No detail.")}</p>
      <div className="codex-console-artifact-guidance">
        <strong>{tx("给下一个 Agent 的用法", "How the next agent should use this")}</strong>
        <p>{item.handoff_note || tx("先确认它是最终交付物、验证证据还是中间文件，再继续任务。", "Confirm whether it is a final deliverable, verification evidence, or intermediate file before continuing.")}</p>
        <PromptTemplateBox text={handoffPrompt} tx={tx} />
      </div>
      <div className="codex-console-artifact-access">
        <div>
          <strong>{tx("打开 / 预览", "Open / preview")}</strong>
          <span className={`codex-console-pill tone-${canCopyPath ? "ok" : "warn"}`}>{artifactOpenStatusLabel(item.open_status, tx)}</span>
        </div>
        <p>{artifactOpenReason(item, tx)}</p>
        <dl className="preview-meta">
          <div><dt>{tx("Artifact 路径", "Artifact path")}</dt><dd><code>{item.artifact_path || "—"}</code></dd></div>
          <div><dt>{tx("预览类型", "Preview type")}</dt><dd>{artifactPreviewKindLabel(item.preview_kind, tx)}</dd></div>
          <div><dt>{tx("来源记录", "Source record")}</dt><dd><code>{sourceShortPath(item.source_path) || "—"}</code></dd></div>
        </dl>
        <div className="drawer-actions">
          <button className="btn btn-outline" type="button" disabled={!canCopyPath} onClick={() => onCopy(copyPath)}>
            {copied === copyPath ? tx("已复制", "Copied") : copyLabel}
          </button>
        </div>
      </div>
      <div className="codex-console-artifact-review">
        <div>
          <strong>{tx("人工审查标记", "Human review mark")}</strong>
          <span className={`codex-console-pill tone-${statusTone(item.review_status)}`}>{artifactReviewStatusLabel(item.review_status, tx)}</span>
        </div>
        <p>{tx("标记后会写回 Vola 的 Codex 交付物索引，后续 Agent 会优先看到最终交付物和验证证据。", "Marks are saved to Vola's Codex artifact registry so later agents see final deliverables and evidence first.")}</p>
        <label className="codex-console-review-note">
          <span>{tx("审查备注", "Review note")}</span>
          <textarea
            value={reviewNote}
            onChange={(event) => onReviewNoteChange(event.target.value)}
            rows={3}
            placeholder={tx("例如：最终报告，先读它；或：仅作为验证截图。", "For example: final report, read this first; or: verification screenshot only.")}
          />
        </label>
        <div className="drawer-actions">
          {ARTIFACT_REVIEW_OPTIONS.map((option) => (
            <button
              key={option.status}
              className={item.review_status === option.status ? "btn btn-primary" : "btn btn-outline"}
              type="button"
              disabled={saving}
              onClick={() => onMark(option.status)}
            >
              {tx(option.zh, option.en)}
            </button>
          ))}
          <button
            className="btn btn-outline"
            type="button"
            disabled={saving || (!item.review_status && !reviewNote.trim() && !item.review_note)}
            onClick={onSaveReviewNote}
          >
            {saving ? tx("保存中...", "Saving...") : tx("保存备注", "Save note")}
          </button>
        </div>
      </div>
      <dl className="preview-meta">
        <div><dt>Kind</dt><dd>{item.kind}</dd></div>
        <div><dt>Role</dt><dd>{artifactRoleLabel(item.role, tx)}</dd></div>
        <div><dt>Review</dt><dd>{artifactReviewStatusLabel(item.review_status, tx)}</dd></div>
        <div><dt>Reviewed</dt><dd>{formatDateTime(item.reviewed_at || item.marked_at, locale)}</dd></div>
        <div><dt>Marked</dt><dd>{formatDateTime(item.marked_at, locale)}</dd></div>
        <div><dt>Project</dt><dd>{item.project || "—"}</dd></div>
        <div><dt>Thread</dt><dd>{item.thread_title || "—"}</dd></div>
        <div><dt>Artifact path</dt><dd><code>{item.artifact_path || "—"}</code></dd></div>
        <div><dt>Source</dt><dd><code>{sourceShortPath(item.source_path) || "—"}</code></dd></div>
        <div><dt>Registry</dt><dd>{artifactRegistryStatusLabel(registryStatus, tx)}</dd></div>
        <div><dt>Registry path</dt><dd><code>{sourceShortPath(registry?.path) || "—"}</code></dd></div>
        <div><dt>Saved</dt><dd>{formatDateTime(registry?.saved_at, locale)}</dd></div>
        <div><dt>Indexed</dt><dd>{tx(`${registry?.artifact_count || 0} 个交付物 / ${registry?.project_count || 0} 个项目 / ${registry?.reviewed_count || 0} 个已审查`, `${registry?.artifact_count || 0} artifacts / ${registry?.project_count || 0} projects / ${registry?.reviewed_count || 0} reviewed`)}</dd></div>
      </dl>
      <div className="drawer-actions">
        <button className="btn btn-primary" type="button" disabled={!canSave || saving} onClick={onSave}>
          {saving
            ? tx("保存中...", "Saving...")
            : registryStatus === "saved"
              ? tx("更新交付物索引", "Update artifact registry")
              : tx("保存交付物索引", "Save artifact registry")}
        </button>
        <button className="btn btn-outline" type="button" disabled={!canCopyPath} onClick={() => onCopy(copyPath)}>
          {copied === copyPath ? tx("已复制", "Copied") : copyLabel}
        </button>
      </div>
    </>
  );
}

function HookDetail({
  item,
  tx,
  copied,
  onCopy,
}: {
  item: CodexConsoleHookRisk;
  tx: (zh: string, en: string) => string;
  copied: string;
  onCopy: (path?: string) => void;
}) {
  return (
    <>
      <h3>{item.name}</h3>
      <p>{item.detail || tx("需要人工审查。", "Manual review required.")}</p>
      <dl className="preview-meta">
        <div><dt>Kind</dt><dd>{item.kind}</dd></div>
        <div><dt>Status</dt><dd>{item.status}</dd></div>
        <div><dt>Risk</dt><dd>{item.risk_level || "—"}</dd></div>
        <div><dt>Shebang</dt><dd><code>{item.shebang || "—"}</code></dd></div>
        <div><dt>Bundle</dt><dd>{item.bundle || "—"}</dd></div>
        <div><dt>Source</dt><dd><code>{sourceShortPath(item.source_path) || "—"}</code></dd></div>
      </dl>
      <div className="codex-console-event-list">
        <HookSignalBlock title="Signals" values={item.risk_signals || []} empty="—" />
        <HookSignalBlock title="Env vars" values={item.env_vars || []} empty="—" />
        <HookSignalBlock title="Write paths" values={item.write_path_hints || []} empty="—" />
      </div>
      <div className="drawer-actions">
        <button className="btn btn-outline" type="button" disabled={!item.source_path} onClick={() => onCopy(item.source_path)}>
          {copied === item.source_path ? tx("已复制", "Copied") : tx("复制来源路径", "Copy source path")}
        </button>
      </div>
    </>
  );
}

function HookSignalBlock({ title, values, empty }: { title: string; values: string[]; empty: string }) {
  return (
    <div className="codex-console-event">
      <strong>{title}</strong>
      <span>{values.length ? values.join(", ") : empty}</span>
    </div>
  );
}

function MemoryDetail({
  item,
  tx,
  locale,
  copied,
  syncing,
  syncTarget,
  syncProject,
  draftContent,
  conflictDraftContent,
  reviewing,
  conflictResolving,
  onCopy,
  onSyncTargetChange,
  onSyncProjectChange,
  onDraftContentChange,
  onDraftReset,
  onConflictDraftChange,
  onConflictDraftReset,
  onSyncSelected,
  onSyncAll,
  onReview,
  onResolveConflict,
}: {
  item: CodexConsoleMemoryCandidate;
  tx: (zh: string, en: string) => string;
  locale: "zh-CN" | "en";
  copied: string;
  syncing: "" | "selected" | "all";
  syncTarget: CodexConsoleMemorySyncTarget;
  syncProject: string;
  draftContent: string;
  conflictDraftContent: string;
  reviewing: string;
  conflictResolving: "" | CodexConsoleMemoryConflictResolution;
  onCopy: (path?: string) => void;
  onSyncTargetChange: (target: CodexConsoleMemorySyncTarget) => void;
  onSyncProjectChange: (project: string) => void;
  onDraftContentChange: (content: string) => void;
  onDraftReset: () => void;
  onConflictDraftChange: (content: string) => void;
  onConflictDraftReset: () => void;
  onSyncSelected: () => void;
  onSyncAll: () => void;
  onReview: (status: "accepted" | "ignored" | "deferred" | "review_required") => void;
  onResolveConflict: (resolution: CodexConsoleMemoryConflictResolution) => void;
}) {
  const busy = !!syncing || !!reviewing || !!conflictResolving;
  const profileConflict = syncTarget === "profile" && !!item.conflict;
  return (
    <>
      <h3>{item.title}</h3>
      <p>{cleanMemoryValuePreview(item.content, item.title, tx)}</p>
      {item.conflict ? (
        <div className="codex-console-conflict-review">
          <div className="alert alert-warn">
            {tx("Profile memory 已有不同来源内容。", "Profile memory already has content from another source.")}
          </div>
          <div className="codex-console-conflict-grid">
            <div>
              <strong>{tx("已有内容", "Existing")}</strong>
              <pre>{item.conflict.existing_content || "—"}</pre>
            </div>
            <div>
              <strong>{tx("候选内容", "Candidate")}</strong>
              <pre>{item.conflict.candidate_content || item.content || "—"}</pre>
            </div>
          </div>
          <div className="codex-console-memory-editor is-conflict">
            <div>
              <strong>{tx("合并后写入内容", "Merged memory to save")}</strong>
              <button className="btn btn-outline" type="button" disabled={busy} onClick={onConflictDraftReset}>
                {tx("恢复合并草稿", "Reset merge draft")}
              </button>
            </div>
            <textarea
              value={conflictDraftContent}
              disabled={busy}
              onChange={(event) => onConflictDraftChange(event.target.value)}
              rows={10}
            />
            <small>{tx("点击“合并并保存”时，这段内容会写入 Profile memory；旧记忆和 Codex 原始记录不会被直接改写。", "When you choose merge and save, this content is written to profile memory; the old memory and original Codex record are not edited directly.")}</small>
          </div>
          <div className="drawer-actions">
            <button className="btn btn-outline" type="button" disabled={busy} onClick={() => onResolveConflict("keep_existing")}>
              {conflictResolving === "keep_existing" ? tx("处理中...", "Resolving...") : tx("保留已有", "Keep existing")}
            </button>
            <button className="btn btn-outline" type="button" disabled={busy} onClick={() => onResolveConflict("use_candidate")}>
              {conflictResolving === "use_candidate" ? tx("处理中...", "Resolving...") : tx("采用候选", "Use candidate")}
            </button>
            <button className="btn btn-outline" type="button" disabled={busy} onClick={() => onResolveConflict("keep_both")}>
              {conflictResolving === "keep_both" ? tx("处理中...", "Resolving...") : tx("两者共存", "Keep both")}
            </button>
            <button className="btn btn-primary" type="button" disabled={busy || !conflictDraftContent.trim()} onClick={() => onResolveConflict("merge")}>
              {conflictResolving === "merge" ? tx("处理中...", "Resolving...") : tx("合并并保存", "Merge and save")}
            </button>
          </div>
        </div>
      ) : null}
      <dl className="preview-meta">
        <div><dt>Kind</dt><dd>{item.kind}</dd></div>
        <div><dt>Status</dt><dd>{item.review_status || "review_required"}</dd></div>
        <div><dt>Confidence</dt><dd>{item.confidence ? `${Math.round(item.confidence * 100)}%` : "—"}</dd></div>
        <div><dt>Memory path</dt><dd><code>{item.memory_path || "—"}</code></dd></div>
        <div><dt>Conflict</dt><dd>{item.conflict ? item.conflict.category : "—"}</dd></div>
        <div><dt>Reviewed</dt><dd>{item.reviewed_at ? formatDateTime(item.reviewed_at, locale) : "—"}</dd></div>
        <div><dt>Source</dt><dd><code>{sourceShortPath(item.source_path) || "—"}</code></dd></div>
      </dl>
      {item.review_note ? <p>{item.review_note}</p> : null}
      <div className="codex-console-memory-editor">
        <div>
          <strong>{tx("写入前可编辑", "Edit before saving")}</strong>
          <button className="btn btn-outline" type="button" disabled={busy} onClick={onDraftReset}>
            {tx("恢复候选原文", "Reset candidate")}
          </button>
        </div>
        <textarea
          value={draftContent}
          disabled={busy}
          onChange={(event) => onDraftContentChange(event.target.value)}
          rows={8}
        />
        <small>{tx("只影响这次同步，不会改 Codex 原始记录。", "Only affects this sync; it does not change the original Codex record.")}</small>
      </div>
      <div className="codex-console-sync-target">
        <label>
          <span>{tx("同步目标", "Sync target")}</span>
          <select value={syncTarget} onChange={(event) => onSyncTargetChange(event.target.value as CodexConsoleMemorySyncTarget)}>
            <option value="profile">{tx("Profile memory", "Profile memory")}</option>
            <option value="project">{tx("Project context", "Project context")}</option>
            <option value="people">{tx("People memory", "People memory")}</option>
          </select>
        </label>
        {syncTarget === "project" ? (
          <label>
            <span>{tx("项目名", "Project")}</span>
            <input value={syncProject} onChange={(event) => onSyncProjectChange(event.target.value)} placeholder="vola" />
          </label>
        ) : null}
        {syncTarget === "people" ? (
          <div className="codex-console-sync-target-note">
            <strong>/memory/people</strong>
            <span>{tx("会保存为人物长期上下文 Markdown，重复候选会被识别并跳过。", "Saved as person-level long-term context Markdown; duplicate candidates are detected and skipped.")}</span>
          </div>
        ) : null}
      </div>
      <div className="drawer-actions">
        <button className="btn btn-outline" type="button" disabled={busy} onClick={() => onReview("accepted")}>
          {reviewing === "accepted" ? tx("更新中...", "Updating...") : tx("接受候选", "Accept")}
        </button>
        <button className="btn btn-outline" type="button" disabled={busy} onClick={() => onReview("deferred")}>
          {reviewing === "deferred" ? tx("更新中...", "Updating...") : tx("延后", "Defer")}
        </button>
        <button className="btn btn-outline" type="button" disabled={busy} onClick={() => onReview("ignored")}>
          {reviewing === "ignored" ? tx("更新中...", "Updating...") : tx("忽略", "Ignore")}
        </button>
        {(item.review_status || "review_required") !== "review_required" ? (
          <button className="btn btn-outline" type="button" disabled={busy} onClick={() => onReview("review_required")}>
            {reviewing === "review_required" ? tx("更新中...", "Updating...") : tx("重新待审", "Mark pending")}
          </button>
        ) : null}
        <button className="btn btn-primary" type="button" disabled={busy || profileConflict} onClick={onSyncSelected}>
          {syncing === "selected" ? tx("同步中...", "Syncing...") : tx("同步选中到长期记忆", "Sync selected")}
        </button>
        <button className="btn btn-outline" type="button" disabled={busy} onClick={onSyncAll}>
          {syncing === "all" ? tx("同步中...", "Syncing...") : tx("同步全部候选", "Sync all")}
        </button>
        <button className="btn btn-outline" type="button" disabled={!item.source_path} onClick={() => onCopy(item.source_path)}>
          {copied === item.source_path ? tx("已复制", "Copied") : tx("复制来源路径", "Copy source path")}
        </button>
      </div>
    </>
  );
}

function cleanHandoverDraftText(value: string | undefined) {
  return (value || "")
    .replace(/\uFFFD/g, "")
    .trim();
}

function cleanSkillDraftText(value: string | undefined) {
  return (value || "")
    .replace(/\uFFFD/g, "")
    .trim();
}

function buildHandoverDraft(item: CodexConsoleHandoverSummary, tx: (zh: string, en: string) => string) {
  if (cleanHandoverDraftText(item.saved_content)) {
    return cleanHandoverDraftText(item.saved_content);
  }
  const lines = [
    `# Codex handover: ${item.project || "unassigned"}`,
    "",
    "## Next agent briefing",
    "",
    cleanPreviewText(item.summary) || tx("请在这里写清楚当前项目状态、已完成内容和下一步要注意的地方。", "Describe current project status, completed work, and what the next agent should watch."),
    "",
    "## Current state",
    "",
    `- Latest activity: ${item.latest_activity || "unknown"}`,
    `- Threads: ${item.thread_count}`,
    `- Runs: ${item.run_count}`,
    `- Artifacts: ${item.artifact_count}`,
    `- Memory candidates: ${item.memory_candidate_count}`,
    "",
  ];
  appendHandoverDraftGroup(lines, "Recent threads", item.recent_threads || [], "No recent threads.");
  appendHandoverDraftGroup(lines, "Runs", item.recent_runs || [], "No runs.");
  appendHandoverDraftGroup(lines, "Artifacts", item.recent_artifacts || [], "No artifacts.");
  appendHandoverDraftGroup(lines, "Memory candidates", item.memory_candidates || [], "No memory candidates.");
  lines.push(
    "## Manual notes",
    "",
    tx("这里写给下一个 Agent 的人工说明，例如不要重复验证什么、先看哪个文件、哪些判断还没确认。", "Add human notes for the next agent, such as what not to re-check, which file to read first, and which assumptions are still open."),
  );
  return lines.join("\n").trim();
}

function appendHandoverDraftGroup(lines: string[], title: string, items: CodexConsoleHandoverItem[], empty: string) {
  lines.push(`## ${title}`, "");
  if (!items.length) {
    lines.push(`- ${empty}`, "");
    return;
  }
  for (const item of items) {
    const parts = [item.kind, item.at].filter(Boolean).join(", ");
    lines.push(`- ${cleanPreviewText(item.title) || item.id}${parts ? ` (${parts})` : ""}`);
    if (cleanPreviewText(item.detail)) lines.push(`  - Detail: ${cleanPreviewText(item.detail)}`);
    if (item.source_path) lines.push(`  - Source: \`${item.source_path.replace(/`/g, "'")}\``);
  }
  lines.push("");
}

function HandoverDetail({
  item,
  tx,
  locale,
  saving,
  draftContent,
  onDraftChange,
  onDraftReset,
  onSave,
}: {
  item: CodexConsoleHandoverSummary;
  tx: (zh: string, en: string) => string;
  locale: "zh-CN" | "en";
  saving: boolean;
  draftContent: string;
  onDraftChange: (value: string) => void;
  onDraftReset: () => void;
  onSave: (id: string) => void;
}) {
  return (
    <>
      <h3>{item.project}</h3>
      <p>{cleanPreviewText(item.summary)}</p>
      <dl className="preview-meta">
        <div><dt>Threads</dt><dd>{item.thread_count}</dd></div>
        <div><dt>Runs</dt><dd>{item.run_count}</dd></div>
        <div><dt>Artifacts</dt><dd>{item.artifact_count}</dd></div>
        <div><dt>Memory</dt><dd>{item.memory_candidate_count}</dd></div>
        <div><dt>Latest</dt><dd>{formatDateTime(item.latest_activity, locale)}</dd></div>
        <div><dt>Status</dt><dd>{item.path ? tx("已保存", "Saved") : tx("未保存", "Not saved")}</dd></div>
        <div><dt>Version</dt><dd>{item.version ? String(item.version) : "—"}</dd></div>
        <div><dt>Path</dt><dd><code>{item.path || "—"}</code></dd></div>
        <div><dt>Saved</dt><dd>{formatDateTime(item.saved_at, locale)}</dd></div>
      </dl>
      <div className="codex-console-memory-editor">
        <div>
          <strong>{tx("交接文件内容", "Handover file content")}</strong>
          <button className="btn btn-outline" type="button" onClick={onDraftReset}>{tx("恢复当前草稿", "Reset draft")}</button>
        </div>
        <textarea
          value={draftContent}
          onChange={(event) => onDraftChange(event.target.value)}
          aria-label={tx("编辑项目交接文件内容", "Edit project handover file content")}
        />
        <small>{tx("保存后会写入项目资料，并保留 FileTree 版本记录。", "Saving writes this into project data and keeps FileTree version history.")}</small>
      </div>
      <div className="codex-console-event-list">
        <HandoverItemGroup title={tx("最近线程", "Recent threads")} items={item.recent_threads || []} locale={locale} empty={tx("没有线程。", "No threads.")} />
        <HandoverItemGroup title={tx("执行记录", "Runs")} items={item.recent_runs || []} locale={locale} empty={tx("没有执行记录。", "No runs.")} />
        <HandoverItemGroup title={tx("交付物", "Artifacts")} items={item.recent_artifacts || []} locale={locale} empty={tx("没有交付物。", "No artifacts.")} />
        <HandoverItemGroup title={tx("记忆候选", "Memory candidates")} items={item.memory_candidates || []} locale={locale} empty={tx("没有记忆候选。", "No memory candidates.")} />
      </div>
      <div className="drawer-actions">
        <button className="btn btn-primary" type="button" disabled={saving || !item.id || !cleanHandoverDraftText(draftContent)} onClick={() => onSave(item.id)}>
          {saving ? tx("保存中...", "Saving...") : item.path ? tx("保存编辑后的交接文件", "Save edited handover") : tx("保存为项目交接文件", "Save project handover")}
        </button>
      </div>
    </>
  );
}

function SkillCandidateDetail({
  item,
  tx,
  locale,
  copied,
  saving,
  statusUpdating,
  draftContent,
  assigning,
  assignPreview,
  agentOptions,
  selectedAgentIDs,
  onDraftChange,
  onDraftReset,
  onSave,
  onAgentToggle,
  onAssignAgents,
  onStatusUpdate,
  onCopyDraft,
  onCopy,
}: {
  item: CodexConsoleSkillCandidate;
  tx: (zh: string, en: string) => string;
  locale: "zh-CN" | "en";
  copied: string;
  saving: boolean;
  statusUpdating: string;
  draftContent: string;
  assigning: boolean;
  assignPreview: CodexConsoleSkillCandidateAssignPreviewResponse | null;
  agentOptions: SkillCandidateAgentOption[];
  selectedAgentIDs: SkillCandidateAgentID[];
  onDraftChange: (value: string) => void;
  onDraftReset: () => void;
  onSave: (id: string) => void;
  onAgentToggle: (agentID: SkillCandidateAgentID) => void;
  onAssignAgents: (id: string, agentIDs: string[]) => void;
  onStatusUpdate: (id: string, status: "draft" | "ready" | "archived") => void;
  onCopyDraft: (id: string, draft: string) => void;
  onCopy: (path?: string) => void;
}) {
  const draftMarker = `skill-draft:${item.id}`;
  const saved = !!item.skill_path;
  const selectedCount = selectedAgentIDs.length;
  const currentStatus = (item.status || "").toLowerCase();
  return (
    <>
      <h3>{item.title || item.name}</h3>
      <p>{cleanPreviewText(item.rationale) || tx("来自成功完成的 Codex 线程，安装前需要人工审查。", "Generated from a successful Codex thread and needs review before installation.")}</p>
      <dl className="preview-meta">
        <div><dt>Name</dt><dd><code>{item.name || "—"}</code></dd></div>
        <div><dt>Status</dt><dd>{skillCandidateStatusLabel(item, tx)}</dd></div>
        <div><dt>Skill path</dt><dd><code>{item.skill_path || "—"}</code></dd></div>
        <div><dt>Project</dt><dd>{item.project || "—"}</dd></div>
        <div><dt>Thread</dt><dd>{item.thread_title || item.thread_id || "—"}</dd></div>
        <div><dt>Confidence</dt><dd>{confidenceLabel(item.confidence)}</dd></div>
        <div><dt>Tool calls</dt><dd>{item.tool_calls}</dd></div>
        <div><dt>Artifacts</dt><dd>{item.artifact_count}</dd></div>
        <div><dt>Updated</dt><dd>{formatDateTime(item.updated_at, locale)}</dd></div>
        <div><dt>Saved</dt><dd>{formatDateTime(item.saved_at, locale)}</dd></div>
        <div><dt>Source</dt><dd><code>{sourceShortPath(item.source_path) || "—"}</code></dd></div>
      </dl>
      <div className="codex-console-event-list">
        <HookSignalBlock title="Signals" values={item.signals || []} empty="—" />
      </div>
      <div className="codex-console-skill-draft">
        <div className="codex-console-skill-draft-head">
          <strong>{tx("Skill 草稿内容", "Skill draft content")}</strong>
          <button className="btn btn-outline" type="button" disabled={saving} onClick={onDraftReset}>
            {tx("恢复当前草稿", "Reset draft")}
          </button>
        </div>
        <textarea
          value={draftContent}
          disabled={saving}
          onChange={(event) => onDraftChange(event.target.value)}
          aria-label={tx("编辑 Skill 草稿内容", "Edit skill draft content")}
          rows={16}
        />
        <small>{tx("保存后会写入 Hub 候选 Skill，不会自动安装到 Codex 或启用给 Agent。", "Saving writes this into Hub skill candidates; it is not installed into Codex or enabled for any Agent automatically.")}</small>
      </div>
      <div className="codex-console-skill-review">
        <div>
          <strong>{tx("审查状态", "Review status")}</strong>
          <span>{saved ? skillCandidateStatusLabel(item, tx) : tx("先保存草稿", "Save draft first")}</span>
        </div>
        <p>{tx("确认有价值的草稿可以标为可分配；不值得继续看的草稿可以归档。归档只隐藏默认列表，不删除 Hub 文件。", "Useful drafts can be marked ready; low-value drafts can be archived. Archiving only hides them from the default list and does not delete Hub files.")}</p>
        {item.status_note ? <small>{item.status_note}</small> : null}
        {item.status_updated_at ? <small>{tx(`状态更新时间：${formatDateTime(item.status_updated_at, locale)}`, `Status updated: ${formatDateTime(item.status_updated_at, locale)}`)}</small> : null}
        <div className="drawer-actions">
          <button className="btn btn-outline" type="button" disabled={!saved || saving || !!statusUpdating || currentStatus === "ready"} onClick={() => onStatusUpdate(item.id, "ready")}>
            {statusUpdating === "ready" ? tx("更新中...", "Updating...") : tx("标为可分配", "Mark ready")}
          </button>
          <button className="btn btn-outline" type="button" disabled={!saved || saving || !!statusUpdating || currentStatus === "draft" || !currentStatus} onClick={() => onStatusUpdate(item.id, "draft")}>
            {statusUpdating === "draft" ? tx("更新中...", "Updating...") : tx("恢复草稿", "Restore draft")}
          </button>
          <button className="btn btn-outline" type="button" disabled={!saved || saving || !!statusUpdating || currentStatus === "archived"} onClick={() => onStatusUpdate(item.id, "archived")}>
            {statusUpdating === "archived" ? tx("归档中...", "Archiving...") : tx("归档草稿", "Archive draft")}
          </button>
        </div>
      </div>
      <div className="codex-console-skill-assignment">
        <div>
          <strong>{tx("Agent 分配预览", "Agent assignment preview")}</strong>
          <span>{saved ? tx(`已选择 ${selectedCount} 个目标`, `${selectedCount} selected`) : tx("先保存草稿", "Save draft first")}</span>
        </div>
        <p>{tx("Vola 会把这份 Skill 作为同一份资产分配给所选 Agent。Codex 和 Claude Code 生成本地同步预览，Cursor 和 Gemini CLI 生成导出预览；这里不会写入本机目录。", "Vola assigns this Skill asset to the selected Agents. Codex and Claude Code get local sync previews; Cursor and Gemini CLI get export previews. Nothing is written locally here.")}</p>
        <div className="codex-console-agent-options" role="group" aria-label={tx("选择 Agent 目标", "Select Agent targets")}>
          {agentOptions.map((agent) => {
            const checked = selectedAgentIDs.includes(agent.id);
            const disableLastChecked = checked && selectedAgentIDs.length <= 1;
            return (
              <label className={`codex-console-agent-option${checked ? " selected" : ""}`} key={agent.id}>
                <input
                  type="checkbox"
                  checked={checked}
                  disabled={assigning || disableLastChecked}
                  onChange={() => onAgentToggle(agent.id)}
                />
                <span>
                  <strong>{agent.name}</strong>
                  <em>{tx(agent.modeZh, agent.modeEn)}</em>
                  <small>{tx(agent.noteZh, agent.noteEn)}</small>
                </span>
              </label>
            );
          })}
        </div>
        {assignPreview ? <SkillCandidateAssignPreview result={assignPreview} tx={tx} /> : null}
        <div className="drawer-actions">
          <button className="btn btn-outline" type="button" disabled={!saved || saving || assigning || selectedCount === 0} onClick={() => onAssignAgents(item.id, selectedAgentIDs)}>
            {assigning ? tx("预览中...", "Previewing...") : tx("加入所选 Agent 分配并预览", "Assign selected Agents and preview")}
          </button>
          <Link className="btn btn-outline" to="/skills">
            {tx("打开 Skill 分配页", "Open skill assignments")}
          </Link>
        </div>
      </div>
      <div className="drawer-actions">
        <button className="btn btn-primary" type="button" disabled={saving || !item.id || !cleanSkillDraftText(draftContent)} onClick={() => onSave(item.id)}>
          {saving ? tx("保存中...", "Saving...") : saved ? tx("保存编辑后的 Skill 草稿", "Save edited skill draft") : tx("保存为 Vola Skill 草稿", "Save as Vola skill draft")}
        </button>
        <button className="btn btn-outline" type="button" disabled={!cleanSkillDraftText(draftContent)} onClick={() => onCopyDraft(item.id, cleanSkillDraftText(draftContent))}>
          {copied === draftMarker ? tx("已复制", "Copied") : tx("复制草稿", "Copy draft")}
        </button>
        <button className="btn btn-outline" type="button" disabled={!item.source_path} onClick={() => onCopy(item.source_path)}>
          {copied === item.source_path ? tx("已复制", "Copied") : tx("复制来源路径", "Copy source path")}
        </button>
      </div>
    </>
  );
}

function SkillCandidateAssignPreview({
  result,
  tx,
}: {
  result: CodexConsoleSkillCandidateAssignPreviewResponse;
  tx: (zh: string, en: string) => string;
}) {
  const agents = result.sync_preview?.agents || [];
  if (agents.length === 0) {
    return <div className="alert alert-warn">{result.message || tx("没有生成 Agent 预览。", "No Agent preview was generated.")}</div>;
  }
  return (
    <div className="codex-console-skill-preview">
      <div className="codex-console-skill-preview-head">
        <strong>{tx("已生成多 Agent 预览", "Multi-Agent preview ready")}</strong>
        <span>{tx(result.sync_preview?.applied ? "已写入" : "未写入本地", result.sync_preview?.applied ? "Applied" : "Not written locally")}</span>
      </div>
      <div className="codex-console-skill-agent-preview-list">
        {agents.map((agent) => (
          <SkillCandidateAgentPreview agent={agent} tx={tx} key={agent.agent_id} />
        ))}
      </div>
      <small>{tx("这里只更新 Vola 的分配关系并展示结果。要写入 Codex 或 Claude Code 的本地目录，请到 Skill 分配页执行本地同步；Cursor 和 Gemini CLI 走导出包。", "This updates Vola's assignment state and shows the result. Use the Skill assignments page to write Codex or Claude Code local directories; Cursor and Gemini CLI use export packages.")}</small>
    </div>
  );
}

function SkillCandidateAgentPreview({
  agent,
  tx,
}: {
  agent: LocalSkillSyncAgentPlan;
  tx: (zh: string, en: string) => string;
}) {
  const visibleChanges = agent.changes.filter((change) => change.action !== "marker").slice(0, 5);
  const mode = agent.supported ? tx("本地同步", "Local sync") : tx("导出包", "Export package");
  const target = agent.target_root || agent.export_file_name || agent.detected_roots?.[0]?.path || "—";
  const manual = agent.summary.manual_required || 0;
  return (
    <section className="codex-console-skill-agent-preview">
      <div className="codex-console-skill-agent-preview-head">
        <strong>{agent.name || skillCandidateAgentName(agent.agent_id)}</strong>
        <span>{mode}</span>
      </div>
      <dl className="preview-meta">
        <div><dt>{tx("目标", "Target")}</dt><dd><code>{target}</code></dd></div>
        <div><dt>{tx("新增", "Add")}</dt><dd>{agent.summary.add}</dd></div>
        <div><dt>{tx("更新", "Update")}</dt><dd>{agent.summary.update}</dd></div>
        <div><dt>{tx("导出", "Export")}</dt><dd>{agent.summary.export}</dd></div>
        <div><dt>{tx("冲突", "Conflict")}</dt><dd>{agent.summary.conflict}</dd></div>
        <div><dt>{tx("人工审查", "Review")}</dt><dd>{manual}</dd></div>
      </dl>
      {!agent.supported && agent.auto_apply_reason ? (
        <p>{agent.auto_apply_reason}</p>
      ) : null}
      {agent.summary.conflict > 0 ? (
        <div className="alert alert-warn">{tx("存在同名本地内容。Vola 预览不会覆盖未由它管理的目录。", "A local name conflict exists. Vola will not overwrite directories it does not manage.")}</div>
      ) : null}
      {visibleChanges.length > 0 ? (
        <div className="codex-console-skill-preview-list">
          {visibleChanges.map((change, index) => (
            <div key={`${agent.agent_id}-${change.action}-${change.rel_path || change.target_path || index}`}>
              <span>{syncActionLabel(change.action, tx)}</span>
              <code>{[change.skill_path, change.rel_path].filter(Boolean).join("/") || change.target_path || "—"}</code>
            </div>
          ))}
        </div>
      ) : (
        <small>{agent.message || tx("没有需要展示的变更。", "No changes to show.")}</small>
      )}
      {agent.errors?.length ? (
        <div className="alert alert-error">{agent.errors.join("; ")}</div>
      ) : null}
    </section>
  );
}

function HandoverItemGroup({
  title,
  items,
  locale,
  empty,
}: {
  title: string;
  items: CodexConsoleHandoverItem[];
  locale: "zh-CN" | "en";
  empty: string;
}) {
  return (
    <div className="codex-console-event">
      <strong>{title}</strong>
      {items.length ? (
        <div className="codex-console-handover-items">
          {items.map((item) => (
            <div key={item.id} className="codex-console-handover-item">
              <span>{item.title}</span>
              <small>{[item.kind, formatDateTime(item.at, locale), item.detail].filter(Boolean).join(" · ")}</small>
              {item.source_path ? <code>{sourceShortPath(item.source_path)}</code> : null}
            </div>
          ))}
        </div>
      ) : (
        <span>{empty}</span>
      )}
    </div>
  );
}

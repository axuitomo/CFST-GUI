#!/usr/bin/env node
// Antigravity PreInvocation hook: selectively reminds the model of AGENTS.MD
// Core Principles 6-9 with strict trigger conditions and anti-repeat gating.
//
// Trigger & anti-repeat invariants:
//   1. Turn-start only: runs only when `invocationNum === 0` (never mid-turn).
//   2. Noise filter: skips empty prompts, short acks, and non-design slash commands.
//   3. Prompt-hash dedup: identical normalized `lastUserInput` never re-injects.
//   4. Once per conversation per rule: `systemMessage` persists in trajectory, so
//      each rule fires at most once per `conversationId` (state stored under
//      `<artifactDirectoryPath>/scratch/.methodology-hook-state.json`).
//   5. Explicit re-trigger / rewind: a rule fires again only when the user names
//      it explicitly in a new prompt, or when `initialNumSteps` decreases.
//   6. Fail-open: always exits 0 with strict-protojson stdout (`{}` on skip/error).

import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";

const STATE_VERSION = 1;
const MAX_CONVERSATIONS = 100;
const TTL_MS = 14 * 24 * 60 * 60 * 1000;

const TRIVIAL_ACK_RE =
  /^(?:ok|okay|yes|no|y|n|yep|nope|sure|thanks|thank you|thx|lgtm|done|continue|go ahead|proceed|ship it|commit|push|好|好的|可以|行|没问题|同意|确认|继续|是|是的|不是|否|谢谢|感谢|算了|跳过|不用|提交|提交吧|推送|推送吧|开始|执行|按这个来|就这样)[!！。.~，,\s]*$/i;

const DESIGN_SLASH_RE = /^\/(?:plan|grill-me|boost|teamwork|goal)\b/i;

const RULES = [
  {
    id: "first-principles",
    label: "First Principles (第一性原理)",
    reason: "涉及根因诊断、架构/契约/不变量或从零重设计",
    guidance:
      "从基本需求、数据不变量与已验证运行时事实出发推导，避免沿用未经验证的假设或历史惯性。",
    explicitRe: /第一性原理|first[\s-]*principles?/i,
    triggerRe:
      /(?:根因|本质|从零|重写|重构|重新设计|重做|底层|核心机制|不变量|架构|边界条件|契约|为什么(?:总是|会|不|一直|报错|失败)|排查.{0,12}(?:原因|bug|问题)|root[\s-]*cause|from\s+scratch|fundamental|invariant|re-?architect|rewrite|redesign|refactor|architecture|contract|why\s+(?:does|is|do|did)\b)/i,
  },
  {
    id: "direct-manipulation",
    label: "Direct Manipulation (直接操纵)",
    reason: "涉及 UI/UX、前端组件或用户交互流程",
    guidance:
      "让真实对象与状态直接可见并可就地、可逆地操作，减少不必要的模态弹窗、中转层与隐藏模式。",
    explicitRe: /直接操纵|direct[\s-]*manipulation/i,
    triggerRe:
      /(?:\b(?:UI|UX|frontend|webui|vue|tailwind|layout|modal|dialog|drawer|tooltip|popover|toast|drag(?:gable|\s+and\s+drop)|inline[\s-]*edit|button|input|form|dropdown|menu|sidebar|navbar|panel|shortcut|keybinding)\b|界面|交互|前端|页面|组件|弹窗|模态|对话框|抽屉|拖拽|拖动|按钮|表单|布局|操作流程|交互流程|菜单|筛选|排序|内联编辑|预览|面板|快捷键)/i,
  },
  {
    id: "occam-razor",
    label: "Occam's Razor (奥卡姆剃刀)",
    reason: "涉及新增抽象/依赖/配置、简化删减或复杂度取舍",
    guidance:
      "在等价正确的设计中选择概念、分层、依赖和假设最少的方案，避免为假设场景提前引入抽象。",
    explicitRe: /奥卡姆剃刀|occam(?:'s)?[\s-]*razor/i,
    triggerRe:
      /(?:抽象|封装|(?:新建|新增|拆出|拆分|添加)(?:模块|层|包|文件|服务|工具类)|加一层|引入(?:依赖|库|框架|插件)|(?:新增|添加|引入|加个?)(?:配置|开关|参数|选项|概念|中间件)|精简|简化|删除?(?:多余|冗余|无用|死代码)|去重|过度设计|冗余|太复杂|复杂度|架构|重构|重写|方案|设计|\b(?:abstract(?:ion)?|wrapper|middleware|dependency|plugin|config\s+flag|feature\s+flag|simplify|over-?engineer(?:ed|ing)?|bloat|dead\s+code|dedup(?:licate)?|yagni|kiss|minimal|refactor|re-?architect|rewrite|redesign)\b)/i,
  },
  {
    id: "bidirectional-steelman",
    label: "Bidirectional Steelmanning (双向钢人论证)",
    reason: "涉及方案对比、权衡取舍、破坏性/迁移风险或评审质疑",
    guidance:
      "先各自给出己方方案与最强替代方案（含维持现状）的最强论证与致命风险，再做取舍；禁止稻草人反驳或为单路径小改强行凑辩论。",
    explicitRe: /双向钢人|钢人论证|steel[\s-]*man(?:ning)?/i,
    triggerRe:
      /(?:还是(?!算了|先不|先算了)|对比|比较|权衡|利弊|优缺点|选哪个|哪种(?:更好|合适)|哪一种|哪条路|方案\s*(?:[ab12一二]|对比|选择|评估|评审)|争论|正反|反方|反对|质疑|风险评估|破坏性|兼容性?\s*(?:风险|迁移|影响)|迁移方案|取舍|值不值得|应不应该|要不要|是否(?:应该|需要|值得)|评审|审查.{0,12}(?:方案|设计|架构|rfc|pr)|\b(?:trade-?offs?|versus|vs\.?|compare|comparison|which\s+(?:one|approach|option|way)|pros?\s+and\s+cons?|should\s+(?:we|i)|worth\s+it|breaking\s+change|migration\s+plan|debate|evaluate\s+(?:options?|approaches?|designs?)|design\s+review|rfc\s+review|alternatives?)\b)/i,
  },
];

function emit(payload) {
  process.stdout.write(JSON.stringify(payload));
}

function readStdin() {
  try {
    return fs.readFileSync(0, "utf8");
  } catch {
    return "";
  }
}

function hashPrompt(text) {
  return crypto.createHash("sha256").update(text.replace(/\s+/g, " ").trim().toLowerCase()).digest("hex").slice(0, 16);
}

function stateFilePath(input) {
  if (typeof input.artifactDirectoryPath !== "string" || !input.artifactDirectoryPath.trim()) {
    return "";
  }
  return path.join(input.artifactDirectoryPath, "scratch", ".methodology-hook-state.json");
}

function loadState(filePath) {
  if (!filePath) return { version: STATE_VERSION, conversations: {} };
  try {
    const raw = JSON.parse(fs.readFileSync(filePath, "utf8"));
    if (raw && raw.version === STATE_VERSION && raw.conversations && typeof raw.conversations === "object") {
      return raw;
    }
  } catch {
    // Missing or corrupt state file; start fresh.
  }
  return { version: STATE_VERSION, conversations: {} };
}

function saveState(filePath, state) {
  if (!filePath) return;
  const now = Date.now();
  const entries = Object.entries(state.conversations)
    .filter(([, entry]) => entry && typeof entry.updatedAt === "number" && now - entry.updatedAt <= TTL_MS)
    .sort((a, b) => b[1].updatedAt - a[1].updatedAt)
    .slice(0, MAX_CONVERSATIONS);
  state.conversations = Object.fromEntries(entries);

  fs.mkdirSync(path.dirname(filePath), { recursive: true });
  const tmpPath = `${filePath}.${process.pid}.tmp`;
  fs.writeFileSync(tmpPath, JSON.stringify(state), "utf8");
  fs.renameSync(tmpPath, filePath);
}

function main() {
  const raw = readStdin();
  if (!raw.trim()) {
    emit({});
    return;
  }

  let input;
  try {
    input = JSON.parse(raw);
  } catch {
    emit({});
    return;
  }

  if (!input || typeof input !== "object") {
    emit({});
    return;
  }

  // Gate 1: Only fire at the start of a user turn, never on follow-up tool rounds.
  const invocationNum = typeof input.invocationNum === "number" ? input.invocationNum : -1;
  if (invocationNum !== 0) {
    emit({});
    return;
  }

  // Gate 2: Skip empty input, trivial acknowledgements, and non-design slash commands.
  const prompt = typeof input.lastUserInput === "string" ? input.lastUserInput.trim() : "";
  if (!prompt || TRIVIAL_ACK_RE.test(prompt)) {
    emit({});
    return;
  }
  if (prompt.startsWith("/") && !DESIGN_SLASH_RE.test(prompt)) {
    emit({});
    return;
  }

  const conversationId =
    typeof input.conversationId === "string" && input.conversationId.trim() ? input.conversationId.trim() : "";
  const filePath = conversationId ? stateFilePath(input) : "";
  const state = loadState(filePath);
  const conv =
    conversationId && state.conversations[conversationId] && typeof state.conversations[conversationId] === "object"
      ? state.conversations[conversationId]
      : { injected: {}, lastPromptHash: "", lastInitialNumSteps: null, updatedAt: Date.now() };

  if (!conv.injected || typeof conv.injected !== "object") {
    conv.injected = {};
  }

  // Detect conversation rewind/branch reset via decreasing initialNumSteps.
  const initialNumSteps = Number.isFinite(input.initialNumSteps) ? input.initialNumSteps : null;
  let stateDirty = false;
  if (initialNumSteps !== null && Number.isFinite(conv.lastInitialNumSteps) && initialNumSteps < conv.lastInitialNumSteps) {
    conv.injected = {};
    conv.lastPromptHash = "";
    stateDirty = true;
  }

  // Gate 3: Deduplicate identical prompts (retries / repeated invocationNum === 0).
  const promptHash = hashPrompt(prompt);
  if (conv.lastPromptHash === promptHash) {
    emit({});
    return;
  }

  // Gate 4 & 5: Match explicit mentions or first-time triggers per conversation.
  const triggered = [];
  for (const rule of RULES) {
    const isExplicit = rule.explicitRe.test(prompt);
    const alreadyInjected = Boolean(conv.injected[rule.id]);
    if (isExplicit || (!alreadyInjected && rule.triggerRe.test(prompt))) {
      triggered.push({ ...rule, explicit: isExplicit });
    }
  }

  if (triggered.length === 0) {
    if (stateDirty && conversationId) {
      conv.lastInitialNumSteps = initialNumSteps;
      conv.updatedAt = Date.now();
      state.conversations[conversationId] = conv;
      saveState(filePath, state);
    }
    emit({});
    return;
  }

  const now = Date.now();
  for (const rule of triggered) {
    conv.injected[rule.id] = now;
  }
  conv.lastPromptHash = promptHash;
  if (initialNumSteps !== null) {
    conv.lastInitialNumSteps = initialNumSteps;
  }
  conv.updatedAt = now;

  if (conversationId) {
    state.conversations[conversationId] = conv;
    saveState(filePath, state);
  }

  const message = [
    "[methodology-hook] 本轮按触发条件注入方法论提醒（每会话每条默认仅注入一次；仅在显式点名或对话回退时重触发）：",
    ...triggered.map((rule) => {
      const reason = rule.explicit ? "显式点名" : rule.reason;
      return `- ${rule.label}（触发：${reason}）：${rule.guidance}`;
    }),
  ].join("\n");

  emit({
    injectSteps: [
      {
        systemMessage: {
          systemMessage: message,
        },
      },
    ],
    terminationBehavior: "",
  });
}

try {
  main();
} catch {
  emit({});
}

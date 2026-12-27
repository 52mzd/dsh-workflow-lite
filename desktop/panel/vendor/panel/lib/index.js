// SpecRune 面板 —— 宿主半侧（Node）：同源 HTTP 路由 + ctx.subprocess 调 specrune CLI。

import { relative, isAbsolute, resolve, dirname, join, basename, delimiter } from "node:path";

const SPAWN_TIMEOUT_MS = 15_000;

// 终端能力查询的应答，预置进子进程 stdin（见 runExe 的 stdio 注释）。
// 三段依次对应 bubbletea 启动时会发的探测：DECRQM 2026（同步输出）、
// DECRQM 2027（括号粘贴）、kitty 键盘协议查询。格式与真终端一致；多喂
// 无害——CLI 读不到就继续等，所以宁可多给。
const TTY_REPLIES = "\x1b[?2026;1$y\x1b[?2027;1$y\x1b[?1;1u";

// 升级运行台账：runId → { logFile, exitCode, startedAt }。升级异步执行 +
// 轮询日志（见 update 路由），进程结束前 exitCode 为 null。只留最近 20 条，
// 面板重开旧 run 也就没人问了。
const updateRuns = new Map();
const UPDATE_RUN_KEEP = 20;

// CLI 定位顺序（与宿主桥 locate.js 同一契约）。双分发形态并存：壳注入的
// SPECRUNE_BIN_APP 只在 Harness 壳里存在，纯插件形态从 SPECRUNE_BIN 起。
// 标准组合包把 `specrune` 声明成精确版本的依赖，平台二进制随依赖树落进 profile 的
// node_modules——所以依赖树排在 PATH 之前：包管理器保证它与插件同版本，而 PATH 会
// 漂到用户自装的旧代 CLI（v0.8.0-1085 实录）。
// 旧版的「安装期状态文件 cliPath」「中立目录 bin 副本」「$DSH_HOME/specrune/bin」
// 都是自定义安装器的产物，随安装器一起删除。
// 映射表是 npm/cli/lib/platforms.cjs 的镜像，locate.js 同款。
// 放模块顶层：warm 回调可能在 apply 体内的定义点之前执行，const 不 hoist（TDZ）。
const NPM_PLATFORM_PACKAGES = {
  "linux-x64": "specrune-linux-x64",
  "linux-arm64": "specrune-linux-arm64",
  "darwin-x64": "specrune-darwin-x64",
  "darwin-arm64": "specrune-darwin-arm64",
  "win32-x64": "specrune-windows-x64",
  "win32-arm64": "specrune-windows-arm64",
};
// 自身依赖树里的平台包。两种布局都要认：提升布局
// `<dir>/node_modules/<pkg>/bin/<BIN>`，以及 pnpm 的 `.pnpm` 兄弟布局
// `<dir>/<pkg>/bin/<BIN>`（dir 已经是某个 node_modules）。
// 不用 createRequire().resolve：DSH host 是 Electron main（asar 感知模块系统），
// 对裸包名子路径 resolve 抛 "Invalid URL"。
const locateViaDependencyTree = () => {
  const pkg = NPM_PLATFORM_PACKAGES[`${process.platform}-${process.arch}`];
  if (!pkg) return "";
  const binName = process.platform === "win32" ? "specrune.exe" : "specrune";
  for (let dir = dirname(fileURLToPath(import.meta.url)); ; dir = dirname(dir)) {
    for (const candidate of [join(dir, pkg, "bin", binName), join(dir, "node_modules", pkg, "bin", binName)]) {
      if (existsSync(candidate)) return candidate;
    }
    const parent = dirname(dir);
    if (parent === dir) return ""; // 走到文件系统根仍未命中（非实装形态）
  }
};
// findOnPathExe 在 PATH 上找 specrune 的**真二进制**：面板走 subSvc 的
// resolveExecutable，不包 cmd.exe，所以只认 .exe / 无扩展名的可执行文件；
// PATH 上只有 npm 的 specrune.cmd 时落回裸名，由 resolveExecutable 自己按
// PATHEXT 解。名字不做 PATHEXT 展开，命中即绝对路径。
const findOnPathExe = () => {
  const raw = process.env.PATH ?? process.env.Path ?? "";
  for (const dir of raw.split(delimiter)) {
    if (!dir) continue;
    const candidate = join(dir, process.platform === "win32" ? "specrune.exe" : "specrune");
    try {
      if (statSync(candidate).isFile()) return candidate;
    } catch {
      /* 单个坏目录项不该让整条 PATH 解析失败 */
    }
  }
  return "";
};
const specruneExe = () => {
  const fromApp = process.env.SPECRUNE_BIN_APP?.trim();
  if (fromApp) return fromApp;
  const fromEnv = process.env.SPECRUNE_BIN?.trim();
  if (fromEnv) return fromEnv;
  // 依赖树由包管理器保证与插件同版本；PATH 是用户唯一能自己拨动的杆杆。
  const fromTree = locateViaDependencyTree();
  if (fromTree) return fromTree;
  const fromPath = findOnPathExe();
  if (fromPath) return fromPath;
  return "specrune";
};

// 平台目录名（旧契约时代 init 装的项目级平台文件）：服务 inspect 的已装
// 检测（存量项目与安装器新装的 .pi/.opencode/... 都算）。宿主适配新契约
// 走各平台安装器的项目级形态（见 init 路由），不由 init 旗标安装。
const PLATFORM_DIRS = {
  pi: ".pi",
  opencode: ".opencode",
  claude: ".claude",
  codex: ".codex",
  // --dsh 落的是 .specrune/ 与 .agents/skills/（DSH 从 .agents 读技能），
  dsh: ".agents",
};

// 可在项目级装配的宿主安装器：四平台安装器都支持
// `--scope project --dir <根>`（codex 只有项目级形态）。DSH 不在其中——
// 它的适配是机器级中立目录，与项目无关。
const PROJECT_HOST_INSTALLERS = {
  pi: true,
  opencode: true,
  claude: true,
  codex: true,
};

// 面板上可管理的宿主。init 只建核心。
//   - scope 写死而不是让安装器纠正：codex 只有 project（纠正会白多一条告警）
//   - scope=project 的宿主（codex）入口挂项目卡，其余挂全局区。
const HOSTS = {
  pi: { scope: "global", manageable: true },
  opencode: { scope: "global", manageable: true },
  claude: { scope: "global", manageable: true },
  codex: { scope: "project", manageable: true },
};
// 全局区列这三个；codex 走项目卡。dsh 不列——能打开面板就证明它在。
const GLOBAL_HOSTS = ["pi", "opencode", "claude"];
// 经 npx 取安装器时的 npm 包名。宿主包与适配器名不同名，拼错就是一条跑不通的
// npx 命令，所以列成表而不是现拼。
// dsh 不在这张表里：本插件自己就是 DSH 的宿主适配，安装/更新/卸载归 DSH 的
// 插件管理器（Plugins 页或 dsh plugin add/remove），不能再经 npx 取安装器。
const HOST_PKG = {
  pi: "specrune-pi",
  opencode: "specrune-opencode",
  claude: "specrune-claude",
  codex: "specrune-codex",
};
// 分支命名规范：派生新分支必须是 `<type>/<slug>`。
// 为什么管在这里而不是只在前端：前端归一只是引导，直接调 HTTP 能绕过；
// 闸门必须落在真正执行 `worktree add -b` 的 handler 里。
// attach 形态（分支已存在）不校验——那个名字不是本次操作创造的，
// 挂 master 或历史遗留分支是合法用法。
const BRANCH_TYPES = ["feature", "bugfix", "hotfix", "chore", "refactor", "docs", "test"];
// slug 规则（用户给的字符规范）：全小写字母/数字/连字符，不出现连续
// 连字符、不以连字符结尾。长度上限 50 按「类型/slug」整体算——用户
// 看到的、复制走的就是整体。
const BRANCH_SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const BRANCH_MAX_LEN = 50;

/**
 * 校验派生分支名是否合规范。
 * @param {string} branch - 完整分支名（含类型前缀）。
 * @returns {string} 错误文案；合规时返回空串。
 */
const validateNewBranch = (branch) => {
  if (branch.length > BRANCH_MAX_LEN) {
    return `分支名过长（${branch.length} > ${BRANCH_MAX_LEN} 字符）`;
  }
  const slash = branch.indexOf("/");
  if (slash <= 0) {
    return `分支名须为 <类型>/<名称>，类型取 ${BRANCH_TYPES.join(" / ")}；例如 feature/add-user-profile`;
  }
  const type = branch.slice(0, slash);
  const slug = branch.slice(slash + 1);
  if (!BRANCH_TYPES.includes(type)) {
    return `未知类型「${type}」，可用：${BRANCH_TYPES.join(" / ")}`;
  }
  if (!BRANCH_SLUG_RE.test(slug)) {
    return "名称只能用全小写字母、数字与连字符，且不能以连字符开头或结尾、不能出现连续连字符";
  }
  return "";
};

// 任务产物与上下文清单：docs
// 文档、1MiB 字节生切；context = implement/check 两个 jsonl 的条目。
const MAX_DOC_BYTES = 1 << 20;
// 任务产物六维：research.md 是调研结论的
// 落点，review.md 是评审台账，与四件套同权限同截断口径；缺文件时 files[key]=false，
// 前端据此决定要不要给入口。
const DOC_FILES = [
  ["prd", "prd.md"],
  ["design", "design.md"],
  ["implement", "implement.md"],
  ["record", "record.md"],
  ["research", "research.md"],
  ["review", "review.md"],
];
// jsonl 逐行解析：坏行跳过；_example 行是模板占位，
// 保留为 example 标记行（面板显示为「示例」而不是当成真实条目）。
const readCtxRows = (file) => {
  let text;
  try { text = readFileSync(file, "utf8"); } catch { return []; }
  const rows = [];
  for (const line of text.split("\n")) {
    const s = line.trim();
    if (!s) continue;
    let obj;
    try { obj = JSON.parse(s); } catch { continue; }
    if (!obj || typeof obj !== "object") continue;
    if ("_example" in obj) { rows.push({ file: "", reason: "", example: true }); continue; }
    const f = String(obj.file || obj.path || "").trim();
    if (!f) continue;
    rows.push({ file: f, reason: String(obj.reason || obj.description || "").trim(), example: false });
  }
  return rows;
};
// 时间戳：task.json 的 createdAt/completedAt 只有日期（YYYY-MM-DD），
// 面板要精确到时分秒，只能取文件系统时间。口径写死在这里，前端不猜：
//   dirAt   = 任务目录 birthtime（不可用时退 mtime）→ 任务建立时刻
//   dirEnd  = 任务目录 mtime（最后被写过）→ 任务收尾/最近活动时刻
//   files.* = 对应文档文件的 mtime（不存在的文档省键）
// 全部转成本地时区的 ISO 秒级字符串，前端只做展示。
const isoOf = (d) => {
  const t = d instanceof Date ? d.getTime() : Number.NaN;
  if (!Number.isFinite(t)) return "";
  const off = d.getTimezoneOffset() * 60000;
  return new Date(t - off).toISOString().slice(0, 19).replace("T", " ");
};
const statTimes = (dir) => {
  let dirAt = "";
  let dirEnd = "";
  try {
    const st = statSync(dir);
    dirAt = isoOf(st.birthtime && st.birthtime.getTime() ? st.birthtime : st.mtime);
    dirEnd = isoOf(st.mtime);
  } catch { /* 目录不可读：留空，前端退日期 */ }
  const files = {};
  for (const [key, name] of DOC_FILES) {
    try { files[key] = isoOf(statSync(join(dir, name)).mtime); } catch { /* 缺失 */ }
  }
  return { dirAt, dirEnd, files };
};
// 调研文件清单：聚合任务根 research.md、任务根
// research-<slug>.md（历史旧命名，面板兼容展示）与 research/ 第一层 .md；
// 缺 research/ 时根目录文件照读。按 mtime 降序（新的在前）、同名去重（research/
// 优先），每个 1 MiB 字节生切，与单文件文档同口径。
const ROOT_RESEARCH_RE = /^research(?:-[^/]+)?\.md$/i;
const readResearchPiece = (abs, name) => {
  let st;
  try { st = statSync(abs); } catch { return null; }
  if (!st.isFile()) return null;
  let raw;
  try { raw = readFileSync(abs); } catch { return null; }
  return {
    name,
    at: isoOf(st.mtime),
    mtime: st.mtimeMs,
    bytes: raw.length,
    truncated: raw.length > MAX_DOC_BYTES,
    content: raw.subarray(0, MAX_DOC_BYTES).toString("utf8"),
  };
};
export const readResearchFiles = (dir) => {
  // 先收根目录、再收 research/：同名键后写覆盖，保证目录内版本优先。
  const rows = new Map();
  let rootNames = [];
  try { rootNames = readdirSync(dir); } catch { /* 任务目录不可读：仍试 research/ */ }
  for (const name of rootNames) {
    if (!ROOT_RESEARCH_RE.test(name)) continue;
    const row = readResearchPiece(join(dir, name), name);
    if (row) rows.set(name, row);
  }
  let names = [];
  try { names = readdirSync(join(dir, "research")); } catch { /* research/ 可缺省 */ }
  for (const name of names) {
    if (!/\.md$/i.test(name)) continue;
    const row = readResearchPiece(join(dir, "research", name), name);
    if (row) rows.set(name, row);
  }
  return [...rows.values()].sort((a, b) => b.mtime - a.mtime).map(({ mtime, ...rest }) => rest);
};
// 会话记录清单：扫 .specrune/sessions/*.md，按 frontmatter task 匹配
// 任务目录名；历史记录只写短名时去掉 NN-MM- 前缀兜底。文件名是 UTC 时间戳，
// 按 name 倒序即时间序。每个 1 MiB 字节生切，与文档同口径。
export const readSessionRecords = (repo, taskRef) => {
  const dir = join(repo, ".specrune", "sessions");
  let names;
  try { names = readdirSync(dir); } catch { return []; }
  const rows = [];
  for (const name of names) {
    if (!/\.md$/i.test(name)) continue;
    const abs = join(dir, name);
    let raw, st;
    try { st = statSync(abs); raw = readFileSync(abs); } catch { continue; }
    if (!st.isFile()) continue;
    const text = raw.toString("utf8");
    const m = text.match(/^---\r?\n([\s\S]*?)\r?\n---/);
    if (!m) continue;
    // 只用水平空白：\s* 会跨行，空值 id/task 会把下一行吞成自己的值。
    const task = (m[1].match(/^task:[ \t]*(.*)$/m) || [])[1]?.trim() || "";
    const id = (m[1].match(/^id:[ \t]*(.*)$/m) || [])[1]?.trim() || "";
    if (!task || !id) continue;
    const short = taskRef.replace(/^\d{2}-\d{2}-/, "");
    if (task !== taskRef && task !== short) continue;
    // content 保留全文（含 frontmatter，兼容既有字段）；body 去掉 frontmatter 段
    // 供展开区渲染；meta 是结构化键值，供展开区顶部一行小字展示（空值省略）。
    const field = (k) => (m[1].match(new RegExp(`^${k}:[ \\t]*(.*)$`, "m")) || [])[1]?.trim() || "";
    const meta = {};
    for (const k of ["title", "status", "created", "developer", "platform", "branch"]) {
      const v = field(k);
      if (v) meta[k] = v;
    }
    const content = raw.subarray(0, MAX_DOC_BYTES).toString("utf8");
    const body = content.slice(m[0].length).replace(/^(?:\r?\n)+/, "");
    rows.push({
      name,
      at: isoOf(st.mtime),
      bytes: raw.length,
      truncated: raw.length > MAX_DOC_BYTES,
      content,
      body,
      meta,
    });
  }
  rows.sort((a, b) => String(b.name).localeCompare(String(a.name)));
  return rows;
};
const readTaskDocs = (dir) => {
  const files = {};
  const docs = {};
  for (const [key] of DOC_FILES) files[key] = false;
  for (const [key, name] of DOC_FILES) {
    let raw;
    try { raw = readFileSync(join(dir, name)); } catch { continue; }
    files[key] = true;
    docs[key] = {
      content: raw.subarray(0, MAX_DOC_BYTES).toString("utf8"),
      bytes: raw.length,
      truncated: raw.length > MAX_DOC_BYTES,
    };
  }
  return { files, docs };
};

// 运行时状态在 <DSH_HOME>/specrune/state（见 ../../state-dir.mjs）：与包目录解耦，
// 插件升级/重装不会丢。active-repo 由注入插件每轮写（last-write-wins），是「面板
// 自动跟随当前工作项目」的信号源——见 plugin.js 的 recordActiveRepo。
import { appendFileSync, existsSync, mkdirSync, readdirSync, readFileSync, renameSync, statSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { activeRepoFile, uiStateFile } from "../../state-dir.mjs";
// 包版本：/specrune/version 的 panel，也是 CLI 版本读不出时的回退值。读主包清单
// （0.3.0 起面板与宿主桥同包，panel/ 下没有自己的 package.json）。
// 直接读文件，理由同 locateViaDependencyTree（asar 下裸包名子路径 resolve 会抛）。
const readPanelVersion = () => {
  try {
    return String(JSON.parse(readFileSync(fileURLToPath(new URL("../../package.json", import.meta.url)), "utf8")).version || "");
  } catch {
    return "";
  }
};
// 会话 → 任务指针：**直接用 SpecRune CLI 自己的会话文件**，
// 不另起一套。CLI 每轮把当前任务写进
//   <repo>/.specrune/.runtime/sessions/dsh_<sessionId>.json
// 内容形如 { current_task: ".specrune/tasks/10-19-xxx", platform: "dsh", ... }。
// 这是任务的权威指针（task start/finish 维护），比插件自己记一份可靠得多。
const readSessionTask = (repo, sessionId) => {
  const id = String(sessionId || "").trim();
  if (!id || !repo) return null;
  const key = `dsh_${id.replace(/[^A-Za-z0-9._-]+/g, "_").replace(/^[._-]+|[._-]+$/g, "")}`;
  let raw;
  try {
    raw = JSON.parse(readFileSync(join(repo, ".specrune", ".runtime", "sessions", key + ".json"), "utf8"));
  } catch {
    return null;
  }
  const cur = String((raw && raw.current_task) || "").trim();
  if (!cur) return null;
  // current_task 是相对仓库根的路径（.specrune/tasks/<dir>，归档则是
  // .specrune/tasks/archive/<月>/<dir>）——取最后一段即目录名。
  const dir = cur.replace(/\/+$/, "").split("/").pop();
  return dir ? { taskRef: dir, raw: cur } : null;
};
const readActiveRepo = () => {
  try {
    return readFileSync(activeRepoFile(), "utf8").trim() || "";
  } catch {
    return "";
  }
};

// ── 面板 UI 状态持久化 ──
// 展开/收起集合、滚动位置存服务端文件而非 localStorage：DSH 的 webview
// 存储在会话切换时不保证落盘（实录：切对话回来状态全丢），状态目录与
// active-repo 同处，一直活着。结构就是一张 key→value 表，
// key 由客户端拼（含项目根时也只是一段字符串，不当路径用）。
const readUiState = () => {
  try {
    const j = JSON.parse(readFileSync(uiStateFile(), "utf8"));
    return j && typeof j === "object" ? j : {};
  } catch {
    return {};
  }
};
const writeUiState = (next) => {
  try {
    // 原子写：先 tmp 再 rename，读的一方永远不会看到半截 JSON。
    const file = uiStateFile();
    mkdirSync(dirname(file), { recursive: true });
    const tmp = `${file}.tmp`;
    writeFileSync(tmp, JSON.stringify(next));
    renameSync(tmp, file);
  } catch {
    /* 状态记不住只是退化回默认，不值得打扰路由 */
  }
};
// worktree 的 .git 是文件（`gitdir: <root>/.git/worktrees/<name>`），主仓
// 的 .git 是目录。返回该目录所属的主仓根——仅当主仓也在工作区列表里时
// 才算「某项目的分支工作树」（用户反馈：开对话把 bug-fix 注册成
// 工作区后，面板多出一个不该存在的项目）。
const worktreeRootOf = (dir, roots) => {
  try {
    const gi = join(dir, ".git");
    if (!statSync(gi).isFile()) return null;
    const m = readFileSync(gi, "utf8").match(/^gitdir:\s*(.+)$/m);
    if (!m) return null;
    // <root>/.git/worktrees/<name> → 上两级到 .git，再上一级到仓库根。
    const root = resolve(dir, m[1].trim(), "..", "..", "..");
    return roots.has(root) ? root : null;
  } catch {
    return null;
  }
};

export function apply(ctx) {
  // workspaceRegistry 是可选增强：组合里没有它时 inject 永不回调，projects
  // 退化为「仅活跃信号」。不能并进下面的 inject——缺服务会把路由注册整个挂死。
  let registry = null;
  // 项目级预热只跑一次（inject 回调可能重入；ref 防重入用）。
  let projectsWarmed = false;
  try {
    ctx.inject(["workspaceRegistry"], (wsSvc) => {
      registry = wsSvc?.workspaceRegistry ?? null;
      // 项目级真预热：只预热 `version` 不够
      // ——Go 二进制按页加载，task list 的代码路径 + 任务目录遍历 + git 调用
      // 全没热到；实测「进面板立刻退 app」仍卡 10s（等在飞 CLI 收尾），
      // 等 10s 再退只要 2s。这里按项目清单各发一次真实的 task list，把面板
      // 最常走的 CLI 路径页进内存（worktree 列表走 git，不经 CLI）。
      // fire-and-forget。
      if (projectsWarmed || !registry?.list) return;
      projectsWarmed = true;
      ctx.inject(["subprocess"], async (subSvc) => {
        const exe = specruneExe();
        // exe 来自 specruneExe()（绝对路径或裸名 "specrune" 兜底）：裸名不能
        // 直接塞 argv[0]，原因见 runExe。解析失败就让预热整体跳过。
        let bin = exe;
        try {
          if (!isAbsolute(exe)) bin = await subSvc.subprocess.resolveExecutable(exe);
        } catch { return; }
        const roots = new Set();
        for (const w of registry.list()) {
          try {
            const dir = resolve(w?.path || "");
            if (!dir || !existsSync(join(dir, ".specrune", "workflow.md"))) continue;
            roots.add(dir);
          } catch { /* 单项失败跳过 */ }
        }
        for (const dir of roots) {
          // worktree 归一到主仓根再预热（与 projects 路由同过滤口径）。
          const main = worktreeRootOf(dir, roots) || dir;
          for (const args of [["task", "list", "--json"]]) {
            try {
              subSvc.subprocess.spawn({
                argv: [bin, ...args],
                cwd: main,
                stdio: {
                  stdin: "ignore",
                  stdout: { maxBytes: 4 * 1024 * 1024 },
                  stderr: { maxBytes: 64 * 1024 },
                },
                graceMs: 10_000,
              });
            } catch { /* 预热失败静默 */ }
          }
        }
      });
    });
  } catch {
    /* 可选服务，捕获失败不影响路由面 */
  }
  // webServer / subprocess 都是 Cordis 服务：必须 ctx.inject 声明后访问，
  // 否则静默 "cannot get ... without inject"。
  ctx.inject(["webServer", "subprocess"], (svc) => {
    const subprocess = svc.subprocess;

    // 预热线程：app 冷启动后第一次进面板，每个
    // /specrune/* 路由的 CLI 子进程都是冷页缓存（实测首跑 0.5-1.3s，warm
    // 仅 40ms）——宿主退出要等在飞请求收尾，用户看到「退 app 卡几秒」。
    // 插件装配时发一个最小命令把二进制与运行时页进内存，用户点开面板时
    // 全走 warm 路径。fire-and-forget：失败不影响路由面。
    //
    // apply 是同步的，解析要 await；resolveExecutable
    // 的拒绝也一并进 catch。
    const warmExe = specruneExe();
    (isAbsolute(warmExe) ? Promise.resolve(warmExe) : subprocess.resolveExecutable(warmExe))
      .then((bin) => subprocess.spawn({
        argv: [bin, "version"],
        cwd: process.cwd(),
        // stdio 形态照抄 runExe 的已知可用写法，避免运行时才炸的 API 猜测。
        stdio: {
          stdin: "ignore",
          stdout: { maxBytes: 4 * 1024 },
          stderr: { maxBytes: 4 * 1024 },
        },
        graceMs: 5_000,
      }))
      .catch(() => { /* 预热是纯优化，任何失败都静默 */ });

    const reply = (res, code, payload) => {
      // no-store：面板路由全是动态数据，浏览器/内存缓存会在面板重挂载时
      // 回放旧响应——ui-state 水合到旧值，表现就是「状态记不住」
      // （实录：文件一直在写新值，界面永远是旧的）。
      res.writeHead(code, { "content-type": "application/json; charset=utf-8", "cache-control": "no-store" });
      res.end(JSON.stringify(payload));
    };

    // timeoutMs 可选：长命令（update 写备份 + 多文件合并）需要超出默认查询
    // 预算，不传走 SPAWN_TIMEOUT_MS。
    //
    // logFile 可选，是**修死锁**的关键。DSH 的 stdio 只认对象形态（数组会炸在
    // `stdio.stdout.maxBytes`），收集器又只在结束后 readFrom——
    // 运行期没人抽干管道，unix socket 缓冲只有 4KB 级，update 光扫描摘要就
    // 3-6KB，写满即阻塞。给 logFile 时起一个泵，按偏移
    // 增量 readFrom 并追加进文件：既抽干了管道，又让文件可被轮询出实时进度。
    const runExe = async (cwd, exe, args, timeoutMs = SPAWN_TIMEOUT_MS, logFile) => {
      const handle = subprocess.spawn({
        // subprocess.spawn 不自动解析 argv[0]：裸名要求宿主进程的 PATH 里
        // 找得到，找不到在真 spawn 时才抛。宿主进程 PATH 常与登录 shell 不同
        // （GUI 启动、npm 全局 bin 不在 PATH），裸名一抛，所有状态查询就塌成
        // 「安装器不可用」。这里统一兜一层：裸名先解析，解析不了交给调用方
        // 的 catch 拿可读消息。
        argv: [isAbsolute(exe) ? exe : await subprocess.resolveExecutable(exe), ...args],
        cwd,
        stdio: {
          // stdin 预置终端能力查询的应答（见 TTY_REPLIES）：/dev/null 是
          // 字符设备，CLI 的 TTY 判据据此认为「有终端」，bubbletea 于是发
          // DECRQM / kitty 键盘协议探测并等回复，而 /dev/null 永不回应——
          // 它就在那里空转刷 ESC[J（18001 个 / 10 分钟不结束）。
          // 把应答直接喂进 stdin 后同一命令 3.4KB、零清屏、秒级完成。
          // -y 已免交互，这里的内容不会被当成用户输入。
          stdin: { data: TTY_REPLIES },
          stdout: { maxBytes: 4 * 1024 * 1024 },
          stderr: { maxBytes: 64 * 1024 },
        },
        // NO_COLOR 只是附加：关掉颜色转义，日志在弹层里更好读（真解是上面的
        // stdin 应答）。显式铺满 process.env 再叠：env 若整体替换会丢 PATH，
        // CLI 自己 spawn git 就找不到了。
        env: { ...process.env, NO_COLOR: "1" },
        graceMs: 10_000,
      });
      let pump = null;
      const offsets = { out: 0, err: 0 };
      // readFrom(0) 返回 {text, nextOffset, lossy}，文本在 .text。
      const pumpOnce = () => {
        for (const [key, stream] of [["out", handle.collected.stdout], ["err", handle.collected.stderr]]) {
          try {
            const r = stream?.readFrom(offsets[key]);
            if (r && r.text) {
              offsets[key] += r.text.length;
              appendFileSync(logFile, r.text);
            }
          } catch { /* 单个流读失败不影响另一个 */ }
        }
      };
      if (logFile) pump = setInterval(pumpOnce, 150);
      const stop = () => { if (pump) clearInterval(pump); pump = null; };
      // 兜底超时：graceMs 只在终止时生效，done 本身可能永挂。
      //
      // 超时必须**终止进程**，不能只放弃等待：update 在写盘，放弃后它还在改
      // 文件，用户再点一次就是两个 update 并发（CreateBackup 用秒级时间戳做
      // 目录名，同一秒内的两次会落进同一个备份目录）。handle.terminate() 是
      // SIGTERM → graceMs → SIGKILL，终止后再取一次全量输出（CLI 至少走到
      // 备份/写盘中途，输出对判断卡在哪一步有用）。
      let timer = null;
      const timeout = new Promise((_, reject) => {
        timer = setTimeout(() => {
          handle.terminate();
          reject(new Error(`命令超时(${timeoutMs / 1000}s)，已终止`));
        }, timeoutMs);
      });
      try {
        let done;
        try {
          done = await Promise.race([handle.done, timeout]);
        } catch (e) {
          // 等它真死再收尾：管道没关就 readFrom 会读到半截。terminate 自己
          // 有 graceMs 兜底，这里只是尽量等到退出事件。
          await handle.waitForExit().catch(() => {});
          if (logFile) {
            pumpOnce();
            let text = "";
            try { text = readFileSync(logFile, "utf8"); } catch { /* 读不到留空 */ }
            throw Object.assign(e, { out: text });
          }
          throw Object.assign(e, {
            out: handle.collected.stdout?.readFrom(0)?.text ?? "",
            err: handle.collected.stderr?.readFrom(0)?.text ?? "",
          });
        } finally {
          clearTimeout(timer);
        }
        if (logFile) {
          pumpOnce();
          let text = "";
          try { text = readFileSync(logFile, "utf8"); } catch { /* 读不到留空 */ }
          // stderr 不并进日志文件：文件是「进度」通道，前端轮询按字节偏移
          // 取增量，混进另一条流会把偏移算错。错误由调用方单独取。
          return { exitCode: done.exitCode, out: text, err: handle.collected.stderr?.readFrom(0)?.text ?? "" };
        }
        return {
          exitCode: done.exitCode,
          out: handle.collected.stdout?.readFrom(0)?.text ?? "",
          err: handle.collected.stderr?.readFrom(0)?.text ?? "",
        };
      } finally {
        stop();
      }
    };

    // 二进制定位用模块顶层的 specruneExe()
    // （与宿主桥 plugin.js 同一契约，见顶层注释）。
    const run = async (cwd, args, timeoutMs, logFile) => {
      const exe = specruneExe();
      return runExe(cwd, exe, args, timeoutMs, logFile);
    };

    // ── 宿主管理 ──
    // 装宿主与升项目是两件事：宿主是机器级的（codex 除外），装完对所有项目
    // 生效；项目升级只升项目自己的文件。
    //
    // 安装器不常驻：每次经 `npx --yes <包>@<本机 CLI 版本>` 现取现用，
    // 与 specrune upgrade 同一条路，npm 全局只留 specrune。npx 先解析/下载
    // 安装器再跑命令（实测暖缓存 1.2–2.6 s，冷缓存更久）：状态查询
    // 60 s，装/卸 300 s。
    const STATUS_TIMEOUT_MS = 60_000;
    const INSTALLER_TIMEOUT_MS = 300_000;
    const NO_CLI_ERROR = "没找到 specrune CLI，无法管理宿主适配。先安装 CLI：npx specrune init";
    // Windows 上是 npx.cmd，显式带后缀更稳（resolveExecutable 走 PATHEXT 未必
    // 命中）；非 Windows 给裸名。面板把绝对路径的 .cmd 交给 subprocess.spawn 是
    // 既有通路（见 specruneExe 的说明），不额外包 cmd.exe。
    const npxExe = () => subprocess.resolveExecutable(process.platform === "win32" ? "npx.cmd" : "npx");

    const lastLine = (text) => String(text || "").trim().split("\n").filter(Boolean).slice(-1)[0] || "";

    // 钉安装器版本：取本机 specrune 的版本（输出形如 v0.13.0，前导 v 去掉）。
    // 一个请求只钉一次，各宿主共用。结果二者取一：
    // - error：定位不到 CLI，版本无从钉起，叫用户先装 CLI；
    // - version：CLI 的版本；CLI 在但 version 跑挂或读不出时回退面板包自身
    //   版本，宿主管理照常可用（两边同发同卸，默认对齐）。
    const pinInstaller = async (dir) => {
      let bin = specruneExe();
      if (!isAbsolute(bin)) {
        try {
          bin = await subprocess.resolveExecutable(bin);
        } catch {
          return { version: "", error: NO_CLI_ERROR };
        }
      }
      try {
        const r = await runExe(dir || process.cwd(), bin, ["version"]);
        const m = r.exitCode === 0 ? r.out.match(/\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?/) : null;
        if (m) {
          // 开发构建的 git describe 版本（如 0.14.0-120-g99cdbf6e）没有对应的
          // 安装器包——安装器只随正式 tag 发布，按它钉 npx 必然 ETARGET。去掉
          // -<n>-g<sha> 回退到同代基线版本（0.14.0），开发机上也能装/卸；正式
          // 版本原样钉住，不受影响。
          const base = m[0].replace(/-(?:\d+)-g[0-9a-f]{4,}(?:\+[0-9A-Za-z.-]+)?$/i, "");
          return { version: base, error: "" };
        }
      } catch {
        /* 跑挂了走下面的回退 */
      }
      const panel = readPanelVersion();
      return panel ? { version: panel, error: "" }
        : { version: "", error: "读不到 specrune CLI 的版本，面板包也没带版本号，无法确定安装器版本" };
    };

    // 经 npx 取安装器并跑一条命令。旗标在包名之前；带 @<精确版本> 的包名不会被
    // 当前目录的本地依赖截胡。npx 定位不到时抛一句带手动命令的话，调用方落进 error。
    const runInstaller = async (host, args, dir, timeoutMs, version) => {
      const manual = `npx --yes ${HOST_PKG[host]}@${version} ${args.join(" ")}`;
      let exe;
      try {
        exe = await npxExe();
      } catch {
        throw new Error(`找不到 npx（需要 Node.js）；手动执行: ${manual}`);
      }
      return runExe(dir, exe, ["--yes", `${HOST_PKG[host]}@${version}`, ...args], timeoutMs);
    };

    // 查一个宿主的安装状态。dir 只在 codex（project scope）时有意义。
    // 失败只有一个落点：installed=false 加 error——前端据此给「重试」与原因。
    // 「PATH 上没有安装器」不是独立状态，安装器本来就不常驻。
    const hostStatus = async (host, dir, pin, projectScope) => {
      const spec = HOSTS[host];
      // 项目级动作之后必须按项目级重查：pi/opencode/claude 的 spec.scope 是
      // global（默认全局安装），不跟着动作的 scope 走就会查错账。
      const project = projectScope || spec.scope === "project";
      const scopeArgs = project ? ["--scope", "project", "--dir", dir] : ["--scope", "global"];
      if (pin.error) return { host, installed: false, error: pin.error };
      try {
        const r = await runInstaller(host, ["status", ...scopeArgs, "--json"], dir || process.cwd(), STATUS_TIMEOUT_MS, pin.version);
        if (r.exitCode !== 0) return { host, installed: false, error: lastLine(r.err || r.out).slice(0, 200) || `退出码 ${r.exitCode}` };
        const j = JSON.parse(r.out);
        return { host, installed: !!j.installed, files: j.files || [] };
      } catch (e) {
        return { host, installed: false, error: String(e?.message || e).slice(0, 200) };
      }
    };

    // 跑一次宿主动作（install / uninstall），返回 {host, ok, exitCode, out, err, steps}。
    // 单项失败由调用方记录，不抛。
    //
    // dry 必须在这里拼上 --dry-run：确认弹窗写着「未做任何改动」
    // npx 在 dry 时照跑——它只取包，
    // 不往全局装东西。
    // projectScope：向导的项目级装配用（pi/opencode/claude 默认全局，但上游
    // 支持项目模式）；与全局安装二选一，调用方负责先查全局态。
    const runHost = async (host, verb, dir, force, dry, projectScope, pin) => {
      const spec = HOSTS[host];
      const args = [verb, ...((projectScope || spec.scope === "project") ? ["--scope", "project", "--dir", dir] : ["--scope", "global"])];
      if (force) args.push("--force");
      if (dry) args.push("--dry-run");
      const steps = [];
      const fail = (err, exitCode = -1) => ({ host, ok: false, exitCode, out: "", err: String(err).slice(0, 500), steps });
      if (pin.error) return fail(pin.error);
      try {
        const r = await runInstaller(host, args, dir || process.cwd(), INSTALLER_TIMEOUT_MS, pin.version);
        // 命令回给前端，与实际执行的同形，照着抄就能手动重跑。
        steps.push({ step: `npx --yes ${HOST_PKG[host]}@${pin.version} ${args.join(" ")}`, ok: r.exitCode === 0, out: r.out.slice(-800), err: r.err.slice(-400) });
        return { host, ok: r.exitCode === 0, exitCode: r.exitCode, out: r.out.slice(-2000), err: r.err.slice(-500), steps };
      } catch (e) {
        return fail(e?.message || e);
      }
    };

    const runGit = async (cwd, ...args) => {
      const exe = await subprocess.resolveExecutable("git");
      return runExe(cwd, exe, args);
    };
    // runGitLong 用于网络型长命令（clone/fetch/push）：默认 15s 查询超时会把
    // 大仓库/慢网络 clone 掐断（症状：命令超时(15s)，已终止），这里放宽到 300s。
    const GIT_NET_TIMEOUT_MS = 300_000;
    const runGitLong = async (cwd, ...args) => {
      const exe = await subprocess.resolveExecutable("git");
      return runExe(cwd, exe, args, GIT_NET_TIMEOUT_MS);
    };
    // listDirNames(dir)：列 dir 下的子目录名（只读、纯查询）。clone 路由用它做
    // 前后差集判定真实落点；列不出（目录不存在/无权限）按空集处理。
    const listDirNames = (dir) => {
      try {
        return readdirSync(dir, { withFileTypes: true })
          .filter((e) => e.isDirectory() || e.isSymbolicLink())
          .map((e) => e.name);
      } catch {
        return [];
      }
    };
    // runJson 跑 CLI 并把 stdout 解析为 JSON；非零退出或坏 JSON 都归一成错误对象。
    const runJson = async (repo, args) => {
      const r = await run(repo, args);
      if (r.exitCode !== 0) {
        return { ok: false, error: `specrune 退出码 ${r.exitCode}`, stderr: r.err.slice(0, 2000) };
      }
      try {
        return { ok: true, data: JSON.parse(r.out) };
      } catch {
        return { ok: false, error: "CLI 输出不是合法 JSON", stderr: r.out.slice(0, 500) };
      }
    };

    const repoOf = (url) => url.searchParams.get("repo") || "";
    // 不需要 repo 的路由：项目列表是「填 repo 之前」的首屏数据源，宿主管理
    // 只看全局。必须带 method 前缀，避免同名路径的其它方法被一并放行。
    const REPO_FREE_ROUTES = new Set([
      "GET /specrune/projects",
      "GET /specrune/version",
      "GET /specrune/hosts",
      "POST /specrune/host",
      // 项目还没进注册表时就得能跑：初始化整条链（探测、建目录、git init、
      // 落 init、登记、导入）。它们各自校验 dir / parent，不吃 repo 参数。
      "GET /specrune/project/inspect",
      "POST /specrune/project/init",
      "POST /specrune/project/import",
      "POST /specrune/project/clone",
      "POST /specrune/project/create",
      "POST /specrune/project/gitinit",
      "POST /specrune/project/register",
      "POST /specrune/project/remove",
      // 升级进度轮询只带 runId（服务端自己的运行表 + 日志文件），不涉及
      // 任意路径；漏豁免会把轮询全部 400，升级明明在跑却报「缺 repo」退出。
      "GET /specrune/project/update-status",
      "GET /specrune/ui-state",
      "POST /specrune/ui-state",
    ]);

    // ── worktree 编排 ──
    // 安全纪律三条——删除
    // 全程不 force、merge 拒 detached 基准、path 必须命中本仓 porcelain
    // 列表（防越仓删任意目录）。非 git 仓一律静默空集合。

    // porcelain 解析：块以空行分隔，字段行 worktree <path> /
    // branch refs/heads/<名> / detached / bare；bare 块跳过；首块即主检出。
    const parsePorcelain = (out) => {
      const rows = [];
      let cur = null;
      const flush = () => {
        if (cur && !cur.bare) rows.push(cur);
        cur = null;
      };
      for (const raw of out.split("\n")) {
        const line = raw.trim();
        if (!line) { flush(); continue; }
        if (line.startsWith("worktree ")) {
          flush();
          cur = { path: line.slice(9).trim(), branch: "", detached: false, bare: false };
        } else if (line.startsWith("branch ") && cur) {
          cur.branch = line.slice(7).trim().replace(/^refs\/heads\//, "");
        } else if (line === "detached" && cur) {
          cur.detached = true;
        } else if (line === "bare" && cur) {
          cur.bare = true;
        }
        // 未知字段行按 porcelain 契约向后兼容地忽略
      }
      flush();
      return rows;
    };
    const porcelainRows = async (repo) => {
      const r = await runGit(repo, "worktree", "list", "--porcelain");
      return r.exitCode === 0 ? parsePorcelain(r.out) : [];
    };

    // 列表装配：dirty（status --porcelain 非空）、
    // ahead/behind（仅非主非 detached 行，rev-list left-right count）、
    // lastCommit（log -1，失败省键）。单项探测失败不拖垮整行（键缺省）。
    // 派生关系推导（用户需求「在 bug-fix 下开的分支显示关系」）
    // 挂靠标记的集中存储（.git/specrune-bases.json）：键=分支名，值=基准。
    // 两个翻过车的载体：git config（仓库共享键互覆）与 worktree 内文件
    // （untracked 弄脏 status → 删除被拒）。.git/ 内 git 永不跟踪，零污染。
    // 必须用 --git-common-dir 的绝对路径：--git-dir 在 worktree 里是相对
    // 路径（`.git`），按宿主进程 cwd 解析会落到 profile 目录（实测
    // ENOENT：读写全跑偏，bases 恒空）；common dir 同时让所有 worktree
    // 共享同一份记录。
    const baseStore = async (repo) => {
      const gd = (await runGit(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")).out.trim();
      return gd ? resolve(gd, "specrune-bases.json") : null;
    };
    const readBases = async (repo) => {
      const f = await baseStore(repo);
      if (!f || !existsSync(f)) return {};
      try { return JSON.parse(readFileSync(f, "utf8")); } catch { return {}; }
    };
    const writeBase = async (repo, branch, base) => {
      const f = await baseStore(repo);
      if (!f) return;
      const m = await readBases(repo);
      m[branch] = base;
      writeFileSync(f, JSON.stringify(m, null, 2) + "\n");
    };
    const removeBase = async (repo, branch) => {
      const f = await baseStore(repo);
      if (!f || !existsSync(f)) return;
      const m = await readBases(repo);
      if (!(branch in m)) return;
      delete m[branch];
      writeFileSync(f, JSON.stringify(m, null, 2) + "\n");
    };

    const deriveChildren = async (repo) => {
      const rows = await porcelainRows(repo);
      const refs = (await runGit(repo, "for-each-ref", "refs/heads", "--format=%(refname:short)")).out
        .split("\n").map((l) => l.trim()).filter(Boolean);
      const mounted = rows.filter((w) => !w.detached && w.branch);
      const out = new Map(); // parent branch -> [child branches]
      // 零提交分支也有确定父。
      const bases = await readBases(repo);
      for (const [child, base] of Object.entries(bases)) {
        if (base !== child && refs.includes(base) && refs.includes(child)) {
          if (!out.has(base)) out.set(base, []);
          out.get(base).push(child);
        }
      }
      // （merge-base==tip 对「从 m
      // 分叉」与「m 已被合并进后代」形状相同，dsh-client/master 全被误挂。
      // 语义收敛为：面板创建的分支显示挂靠，
      // 仓库里已有的分支不猜关系、收进「其他分支」。）
      return out;
    };

    const listWorktrees = async (repo) => {
      const rows = await porcelainRows(repo);
      const mainBranch = rows[0] && !rows[0].detached && rows[0].branch ? rows[0].branch : null;
      const childrenBy = await deriveChildren(repo);
      return Promise.all(rows.map(async (w, i) => {
        const row = { path: w.path, branch: w.branch, detached: w.detached, main: i === 0 };
        if (!w.detached && w.branch && childrenBy.has(w.branch)) {
          row.children = childrenBy.get(w.branch);
        }
        const st = await runGit(w.path, "status", "--porcelain");
        row.dirty = st.exitCode === 0 && st.out.trim() !== "";
        if (i > 0 && mainBranch && !w.detached && w.branch) {
          const rv = await runGit(repo, "rev-list", "--left-right", "--count", `${mainBranch}...${w.branch}`);
          if (rv.exitCode === 0) {
            const [l, r2] = rv.out.trim().split("\t");
            const behind = parseInt(l, 10), ahead = parseInt(r2, 10);
            if (Number.isFinite(ahead) && Number.isFinite(behind)) {
              row.ahead = ahead; row.behind = behind;
            }
          }
        }
        const lg = await runGit(w.path, "log", "-1", "--format=%h %s");
        if (lg.exitCode === 0 && lg.out.trim()) row.lastCommit = lg.out.trim().slice(0, 80);
        return row;
      }));
    };

    // git stderr 首行中文化映射（仅高频断言类，兜底原样）。
    const mapGitErr = (stderr) => {
      const lines = (stderr || "").split("\n").filter((l) => l.trim());
      // git 的进度输出（Preparing worktree…）也走 stderr——错误文案优先取
      // 真错误行，取不到再退首行（实录：attach 成功后的失败重试里
      // 首行是 Preparing，红字显示成"假错误"）。
      const first = lines.find((l) => /fatal|error/i.test(l)) || lines[0] || "git 命令失败";
      const low = first.toLowerCase();
      if (low.includes("modified or untracked") || low.includes("contains modified")) {
        return "worktree 有未提交改动，请先提交或暂存（不提供强制删除）";
      }
      if (low.includes("not fully merged")) return "分支有未合并提交（不提供强制删除）";
      if (low.includes("conflict") || low.includes("merge abort")) return "合并冲突";
      return first;
    };
    // 行命中查找：双侧 resolve 归一后比较（外部调用者拼路径的 /tmp 前缀差异）。
    const findRow = (rows, path) => {
      const want = resolve(path);
      return rows.find((w) => resolve(w.path) === want);
    };

    // register 经 svc.effect 包裹以便卸载。
    svc.effect(() => svc.webServer.register({
      // prefix 匹配规则（webserver 源码）：pathname === prefix 或 startsWith(prefix + "/")。
      // 必须注册不带尾斜杠的 "/specrune"，注册 "/specrune/" 会查 "/specrune//" 永不命中。
      kind: "prefix",
      path: "/specrune",
      handler: async (req, res) => {
        let url;
        try {
          url = new URL(req.url, "http://localhost");
        } catch {
          return reply(res, 400, { error: "坏 URL" });
        }
        const route = `${req.method} ${url.pathname}`;
        try {
          // 其余路由都依赖 repo；缺 repo 统一 400（面板负责引导填写）。
          // 项目列表是「填 repo 之前」的首屏数据源，宿主管理只看全局。
          const isRepoFree = REPO_FREE_ROUTES.has(`${req.method} ${url.pathname}`);
          const repo = isRepoFree ? "" : repoOf(url);
          if (!isRepoFree && !repo) return reply(res, 400, { error: "缺 repo：在面板顶部填写仓库路径" });
          if (route === "GET /specrune/version") {
            // 版本面：CLI 构建戳 + 面板包版本。CLI 不可用时 cli 留 null，前端
            // 降级显示面板版本——标题徽标永远不空白（版本是「我在跑哪一版」的
            // 唯一线索，空着比显示旧值更糟）。
            let cli = null;
            try {
              const r = await run(process.cwd(), ["version"]);
              if (r.exitCode === 0) cli = (r.out || "").trim().split(/\r?\n/)[0] || null;
            } catch {
              /* 无 CLI 或超时：保留 null，面板版本仍可显示 */
            }
            // 读不到（打包形态缺 manifest）留 null，前端降级。
            const panel = readPanelVersion() || null;
            // 第三套坐标系：项目版本戳（updater 用，与 CLI 的 git 代际不同源）。
            // cwd 是宿主进程的当前项目根；非 SpecRune 项目下读不到留 null。
            let project = null;
            try {
              project = (readFileSync(join(process.cwd(), ".specrune", ".version"), "utf8") || "").trim() || null;
            } catch {
              /* 非项目 cwd 或无版本戳：留 null */
            }
            // 代际对账：stamp 是铺装 CLI 写的
            // 版本戳（中立目录清单外文件），cli 是当前 spawn 到的版本。两者
            // 不一致=资产与 CLI 跨代组合（半失效风险），徽标悬停显式告警。
            // stamp 缺失（dev 铺装/旧版装）时 parity 为 null——不算错，降级。
            let stamped = null;
            try {
              stamped = (readFileSync(fileURLToPath(new URL("../../.cli-version-stamp", import.meta.url)), "utf8") || "").trim() || null;
            } catch {
              /* 无 stamp：dev 铺装或旧版装配，降级不告警 */
            }
            const parity = stamped && cli ? (stamped === cli ? "ok" : "stale") : null;
            return reply(res, 200, { cli, panel, project, stamped, parity });
          }
          if (route === "GET /specrune/projects") {
            // 项目列表 = DSH 工作区注册表（与侧栏同一本账）+ 活跃信号。
            // hasSpecrune 让面板只列真正装了 SpecRune 的项目；version 顺手
            // 静态读 .specrune/.version（零 spawn），给卡头徽标用——注意它只是
            // updater 的标记戳，可能落后于文件真实内容（强同步场景），「可升级」
            // 的权威判定走 update-check 的 dry-run，别拿它做字符串比对。
            const rows = [];
            if (registry?.list) {
              for (const w of registry.list()) {
                try {
                  const dir = w?.path;
                  if (!dir) continue;
                  const abs = resolve(dir);
                  let version = null;
                  try {
                    version = (readFileSync(join(abs, ".specrune", ".version"), "utf8") || "").trim() || null;
                  } catch {
                    /* 无版本戳：非项目或老版本装的，留 null */
                  }
                  // 平台接入：目录存在即视为已接入，与 project/inspect 同口径
                  // （零 spawn、一次取全；真实安装状态只在动作后经安装器重查）。
                  const platforms = {};
                  for (const [key, sub] of Object.entries(PLATFORM_DIRS)) {
                    platforms[key] = existsSync(join(abs, sub));
                  }
                  rows.push({
                    title: w?.title || basename(dir),
                    dir: abs,
                    hasSpecrune: existsSync(join(abs, ".specrune", "workflow.md")),
                    version,
                    platforms,
                  });
                } catch {
                  /* 单个工作区投影失败不拖垮整张列表 */
                }
              }
            }
            // 分支工作树不是独立项目：它是列表里主仓的子分支（开对话会把
            // worktree 注册成工作区，直接照抄注册表会多出 bug-fix 之类的
            // 重复项）。活跃信号同理归一到主仓根。
            const roots = new Set(rows.map((p) => p.dir));
            const projects = rows.filter((p) => !worktreeRootOf(p.dir, roots));
            const activeRaw = readActiveRepo();
            const activeDir = activeRaw ? resolve(activeRaw) : "";
            const active = activeDir ? (worktreeRootOf(activeDir, roots) || activeDir) : "";
            return reply(res, 200, { projects, active: active || null });
          }
          // ── 版本升级 ──
          // 守卫纪律与 project 系路由同源：repo 先判空再 resolve（防 resolve("")
          // 落宿主 cwd），再按「存在 workflow.md → 命中工作区注册表」两道查。
          // 存在性只证明「像项目」，注册表才是面板认的项目本账；update 会写盘，
          // 不能让任意能连到面板端口的进程对任意目录跑（面板是 localhost HTTP）。
          const resolveSpecRepo = async (u) => {
            const rawRepo = (u.searchParams.get("repo") || "").trim();
            if (!rawRepo) return { error: "缺少 repo 参数" };
            const repo = resolve(rawRepo);
            if (!existsSync(join(repo, ".specrune", "workflow.md"))) {
              return { error: "不是 SpecRune 项目", repo };
            }
            if (!registry?.resolveByPath) return { error: "工作区注册表不可用", repo };
            const w = await registry.resolveByPath(repo).catch(() => null);
            if (!w) return { error: "该项目不在工作区清单中", repo };
            return { repo };
          };
          // 真检与执行必须用同一组旗标，否则预览会承诺执行不做的事：
          // - update 默认执行迁移。
          // - `--allow-downgrade` 决定降级方向能不能继续扫文件：不带它时 CLI
          //   在扫描前就 return，预览只剩一句「低于项目版本」，没有清单。
          // --dry-run 在写盘前提前返回，两者都不会真执行迁移。
          const DRY_RUN_ARGS = ["update", "--dry-run", "-y", "--allow-downgrade"];
          if (route === "GET /specrune/project/update-check") {
            const g = await resolveSpecRepo(url);
            if (g.error) return reply(res, 400, { error: g.error, repo: g.repo });
            // 真检：dry-run 比文件内容与当前 CLI 内嵌模板，不经过 .version
            // 标记（标记会滞后，见 projects 路由注释）。解析失败降级 unknown
            // 而非回退字符串比对——后者会复活幽灵提示（标记旧但内容已新时，
            // 常驻「可升级」且点了也洗不掉的假提示）。
            try {
              const r = await run(g.repo, DRY_RUN_ARGS, 60_000);
              const out = r.out || "";
              // 降级方向必须是可执行的升级（只是方向朝下），不是判定失败——
              // 排在退出码判定之前认出来。「低于项目版本」那句是不带
              // --allow-downgrade 时的出口（exit 1，停在扫描前），带上旗标后
              // 走「这将降级」且带完整清单，所以按后者优先、前者兜底。
              const down = out.match(/工具版本（(\S+)）低于项目版本（(\S+)/);
              if (down) {
                return reply(res, 200, {
                  status: "downgrade",
                  summary: `${down[2]} → ${down[1]}`,
                  detail: out,
                });
              }
              if (r.exitCode !== 0) {
                return reply(res, 200, { status: "unknown", error: `specrune 退出码 ${r.exitCode}`, stderr: r.err.slice(0, 500) });
              }
              // 方向文案先于一切：devBuild 时 CLI 跳过降级判定，方向
              // 只能从这两行认。误报方向比漏报更糟——用户会照着点。
              const up = out.match(/这将升级：\s*(\S+)\s*→\s*(\S+)/);
              const dl = out.match(/这将降级：\s*(\S+)\s*→\s*(\S+)/);
              // 版本戳没动（devBuild 恒真：CLI 跳过写入）。这种
              // 形态点完重查还是同一结果，标出来让前端照实说「点完状态不变」，
              // 而不是让徽标永远挂着不给解释。
              const stampPinned = /版本戳保持 \S+ 不变/.test(out);
              const common = { detail: out, ...(stampPinned ? { stampPinned: true } : {}) };
              if (up) return reply(res, 200, { status: "upgradable", summary: `${up[1]} → ${up[2]}`, ...common });
              if (dl) return reply(res, 200, { status: "downgrade", summary: `${dl[1]} → ${dl[2]}`, ...common });
              // 「已经是最新的」只在所有桶为空时打印。版本相等但文件
              // 有改动时 CLI 两句方向文案都不打，直接进分桶清单。
              if (out.includes("已经是最新的")) {
                return reply(res, 200, { status: "latest" });
              }
              // 没有方向文案 = 工具与项目版本相等（CompareVersions 遇 - 截断，
              // 同 tag 不同 commit 也算相等）。还有分桶标题就说明文件确有差异，
              // 正是 -n 冲突另存设计的场景，照样可执行。
              // 除了文件内容差异，还有两类活：废弃文件清理（× 删除）与自动
              // 迁移（+ 改名）。版本相等时它们才是唯一信号——漏认就落到
              // unknown，卡片只显示「差异判定不可用」，明明有活可干。
              const buckets = out.match(
                /新文件（将新增）|模板已升级（将自动更新）|被你改过（需要决定）|废弃文件清理|将自动迁移/);
              if (buckets) {
                return reply(res, 200, {
                  status: "upgradable",
                  summary: "有文件差异",
                  ...common,
                  // 「无需改动任何文件」只在版本不等时打印，那次只有版本戳会动
                  // （CLI 的 WriteInstalledVersion），备份还没建——前端文案据此
                  // 不提备份。
                  stampOnly: /无需改动任何文件/.test(out),
                });
              }
              // 一句方向文案都没有的「无需改动任何文件」：版本戳已到 CLI 却不落盘
              // （devBuild 的收尾分支）。执行不会有任何变化，
              // 归 latest 徽标才会消停。
              if (/无需改动任何文件/.test(out)) {
                const noop = out.match(/(\S+) → (\S+) 无需改动任何文件/);
                return reply(res, 200, {
                  status: stampPinned ? "latest" : "upgradable",
                  summary: noop ? `${noop[1]} → ${noop[2]}` : "",
                  ...common,
                  stampOnly: true,
                });
              }
              return reply(res, 200, { status: "unknown", error: "无法解析 dry-run 输出", ...common });
            } catch (e) {
              // 超时会带上已跑出来的输出：detail 让卡片悬停就能看到卡在哪一步。
              return reply(res, 200, { status: "unknown", error: String(e?.message || e), detail: e?.out || "" });
            }
          }
          if (route === "POST /specrune/project/update") {
            const g = await resolveSpecRepo(url);
            if (g.error) return reply(res, 400, { error: g.error, repo: g.repo });
            // -y 跳过「继续？」；
            // 迁移由新版 update
            // 默认执行（破坏性版本也照常纳入计划）；
            // 非交互下逐条确认自动落「先备份再执行」，同样不丢内容；
            // --allow-downgrade 让「项目戳比宿主 CLI 新」的项目也能执行
            // （否则 exit 1），预览已展示方向。
            // **异步 + 日志落盘**（死锁修法见 runExe 的 logFile 注释）：
            // 立即回 runId，前端轮询 update-status 增量显示。超时不等于白跑
            // ——进程还在，日志还在长，用户能继续看、也能判断卡在哪一步。
            const runId = `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
            const runtimeDir = join(g.repo, ".specrune", ".runtime");
            const logFile = join(runtimeDir, `update-${runId}.log`);
            try {
              mkdirSync(runtimeDir, { recursive: true });
              writeFileSync(logFile, "");
            } catch (e) {
              return reply(res, 500, { error: `建日志失败：${String(e?.message || e)}` });
            }
            updateRuns.set(runId, { logFile, exitCode: null, startedAt: Date.now() });
            while (updateRuns.size > UPDATE_RUN_KEEP) {
              updateRuns.delete(updateRuns.keys().next().value);
            }
            // 不 await：路由立刻返回，前端马上开始轮询。
            // 冲突一律 -f 覆盖：每次升级都有全量备份（.backup-<ts>/），旧内容
            // 可回捞；-n 每轮都重生成 .new、冲突永不消、提示反复。
            //
            // 升级只跑 update：宿主目录的清理/重装不在面板职责里——上游会出
            // 专门的清理功能，宿主管理区只管装/卸。
            //
            // 技能收拢是收尾的最后一步：项目级技能副本与全局重复时（0.6 代
            // 项目装的遗留），update 有意不搬。只在「全局已齐 + 纯删项目副本」
            // 这个零风险形态自动执行——dry-run 报「目标已一致」且「从源删除
            // N>0」才动真格；全局缺东西（项目模式用户）只提示不搬。
            const dedupeSkills = async (repo) => {
              const dr = await run(repo, ["skills", "migrate", "--scope", "global", "--dry-run"], 60_000);
              if (dr.exitCode !== 0) return 0;
              // 没东西可搬（清单不存在/无需迁移）就是干净状态，别当不一致提示。
              if (/没有可迁移|无需迁移/.test(dr.out)) return 0;
              if (!/目标已一致/.test(dr.out)) {
                try { appendFileSync(logFile, `\n[面板] 项目技能与全局未完全一致，未自动收拢（可用 specrune skills migrate 手动切换）\n`); } catch { }
                return 0;
              }
              const n = Number((dr.out.match(/从源删除:\s*(\d+)/) || [0, 0])[1]);
              if (!n) return 0;
              try { appendFileSync(logFile, `\n\n—— 技能收拢（项目 ${n} 项与全局重复，删除项目副本）——\n`); } catch { }
              const mr = await run(repo, ["skills", "migrate", "--scope", "global"], 120_000, logFile);
              return mr.exitCode;
            };
            run(g.repo, ["update", "-y", "-f", "--allow-downgrade"], 300_000, logFile)
              .then(async (r) => {
                let worst = r.exitCode;
                if (r.exitCode === 0) worst = (await dedupeSkills(g.repo)) || 0;
                const e = updateRuns.get(runId);
                if (e) e.exitCode = worst;
              })
              .catch(async (err) => {
                const e = updateRuns.get(runId);
                if (!e) return;
                e.exitCode = -1;
                try {
                  appendFileSync(e.logFile, `\n[面板] ${String(err?.message || err)}\n`);
                } catch { /* 日志写不进就算了 */ }
              });
            return reply(res, 200, { runId });
          }
          if (route === "GET /specrune/project/update-status") {
            // 增量轮询：offset 是前端已收到的字节数，只回新内容。
            const runId = (url.searchParams.get("runId") || "").trim();
            const from = Number(url.searchParams.get("offset") || 0) || 0;
            const entry = updateRuns.get(runId);
            if (!entry) return reply(res, 404, { error: "运行记录已过期" });
            let text = "";
            let size = from;
            try {
              const raw = readFileSync(entry.logFile, "utf8");
              size = Buffer.byteLength(raw, "utf8");
              if (from < size) text = raw.slice(from);
            } catch { /* 读不到就空 */ }
            return reply(res, 200, {
              offset: size,
              text,
              done: entry.exitCode !== null,
              exitCode: entry.exitCode,
            });
          }
          if (route === "GET /specrune/project/inspect") {
            const rawDir = (url.searchParams.get("dir") || "").trim();
            if (!rawDir) return reply(res, 400, { error: "目录不存在" });
            const dir = resolve(rawDir);
            if (!existsSync(dir)) return reply(res, 400, { error: "目录不存在" });
            // 各平台已装检测：向导据此把已装的勾选项标出来，避免重复装配。
            const platforms = {};
            for (const [key, sub] of Object.entries(PLATFORM_DIRS)) {
              platforms[key] = existsSync(join(dir, sub));
            }
            return reply(res, 200, {
              dir,
              hasSpecrune: existsSync(join(dir, ".specrune", "workflow.md")),
              hasTrellis: existsSync(join(dir, ".trellis")),
              isGit: existsSync(join(dir, ".git")),
              platforms,
            });
          }
          if (route === "POST /specrune/project/init") {
            // 原始参数先判空再 resolve：resolve("") 会返回宿主进程的 cwd，
            // 后续 `!dir` 永远不成立，空 dir 会被当成「当前项目」静默执行。
            const rawDir = (url.searchParams.get("dir") || "").trim();
            const developer = (url.searchParams.get("developer") || "").trim();
            if (!rawDir || !developer) return reply(res, 400, { error: "缺 dir 或 developer" });
            const dir = resolve(rawDir);
            // init 只建核心，不装任何宿主：装宿主是独立操作，
            // 在面板的宿主管理区做，init 只管 `.specrune/`。`platforms` 参数
            // 保留下来只为校验拼错的平台名——勾选本身不触发安装器。
            // `dsh` 单列剔除而不是报未知平台：旧客户端默认勾 dsh 且恒传
            // platforms=dsh，宿主侧热更新而页面还挂着旧副本时会直接 400。
            const wanted = (url.searchParams.get("platforms") || "")
              .split(",").map((s) => s.trim()).filter((p) => p && p !== "dsh");
            const bad = wanted.filter((p) => !PROJECT_HOST_INSTALLERS[p]);
            if (bad.length) return reply(res, 400, { error: `未知平台：${bad.join(", ")}` });
            // --json：脚本化重初始化不弹交互菜单（非交互环境下弹菜单会卡住）；
            // 输出也是结构化的，面板能拿到「建了什么/跳过了什么」而不是一段文本。
            const r = await run(dir, ["init", "--developer", developer, "--json"]);
            const body = { exitCode: r.exitCode, out: r.out.slice(-4000), err: r.err.slice(-2000) };
            // init 的 ScaffoldVersion 恒为 0.1.0（上游有意：不伪装实现版本），
            // 卡头徽标会立刻挂「可升级」。模板是本 CLI 刚落的，这里紧接着跑
            // 一次 update 对齐版本戳——零文件改动、秒级，用户不必再手点。
            if (r.exitCode === 0) {
              try {
                const u = await run(dir, ["update", "-y", "-f", "--allow-downgrade"], 120_000);
                body.versionAligned = u.exitCode === 0;
                if (u.exitCode !== 0) body.err = `${body.err}
版本对齐失败：${u.err.slice(-300)}`.trim();
              } catch (e) {
                body.versionAligned = false;
              }
            }
            // 已初始化目录重跑时 CLI 会「保留已有内容」并以非零码收尾——那不是失败，
            // 而是「没覆盖用户文件」。把 skipped 挑出来，面板据此显示中性提示。
            try {
              const j = JSON.parse(r.out);
              body.created = j.Created ?? [];
              body.skipped = j.Skipped ?? j.Preserved ?? [];
              body.initTask = typeof j.InitTask === "string" && j.InitTask ? j.InitTask : null;
              body.ok = true;
            } catch {
              body.ok = r.exitCode === 0;
            }
            return reply(res, 200, body);
          }
          if (route === "POST /specrune/project/import") {
            // step=preview（dry-run 文本）| commit（--yes 执行）
            const rawDir = (url.searchParams.get("dir") || "").trim();
            if (!rawDir) return reply(res, 400, { error: "缺 dir" });
            const dir = resolve(rawDir);
            const step = url.searchParams.get("step") === "commit" ? "commit" : "preview";
            const r = await run(process.cwd(), ["import", dir, ...(step === "commit" ? ["--yes"] : ["--dry-run"])]);
            return reply(res, r.exitCode === 0 ? 200 : 500, {
              step, exitCode: r.exitCode, out: r.out.slice(-6000), err: r.err.slice(-2000),
            });
          }
          if (route === "POST /specrune/project/clone") {
            const url_ = url.searchParams.get("url") || "";
            const rawParent = (url.searchParams.get("parent") || "").trim();
            if (!url_ || !rawParent) return reply(res, 400, { error: "缺 url 或 parent" });
            // url 是 git clone 的位置参数：`-` 开头会被 git 当成选项（参数注入）。
            if (url_.startsWith("-")) return reply(res, 400, { error: "url 不能以 - 开头" });
            const parent = resolve(rawParent);
            // clone 前后对 parent 做一次 readdir 差集，作为「真实落点」的兜底：
            // clone 成功但 rev-parse 不可用（bare/特殊情况）时，用新增目录名判定。
            const before = new Set(listDirNames(parent));
            const r = await runGitLong(parent, "clone", url_);
            if (r.exitCode !== 0) {
              // 失败必须带 ok:false + error：前端 chain 的判定是
              // `r.ok === false || r.error`，而 api.post 不看 HTTP 状态码。
              // 只回 { exitCode, out, err } 会被当成成功——clone 失败照样记
              // 「✓ Clone 仓库」，落点保持 cloneDirOf() 的猜测值，init 可能
              // 铺进已有目录。
              return reply(res, 500, {
                ok: false,
                error: `clone 失败（git 退出码 ${r.exitCode}）：${(r.err || r.out).trim().split("\n").slice(-3).join(" ")}`,
                exitCode: r.exitCode, out: r.out.slice(-4000), err: r.err.slice(-2000),
              });
            }
            // 真实落点必须来自事实，不能按 URL 尾段猜（仓库名可与 URL 尾段不同）。
            // ① 优先：readdir 差集里唯一的新增目录（clone 直接落在 parent 下时最准）。
            const added = listDirNames(parent).filter((n) => !before.has(n));
            // ② 兜底：对新增目录跑 `git rev-parse --show-toplevel` 拿到 worktree 根
            //    （clone 落在已有子目录 / 仓库根不等于目录名时修正）。
            let dir;
            if (added.length === 1) {
              dir = resolve(parent, added[0]);
            } else if (added.length > 1) {
              // 多个新增无法确定唯一落点——宁可报错也不 init 到错目录。
              return reply(res, 500, {
                ok: false,
                error: `clone 完成但无法确定落点（parent 下新增多个目录：${added.join(", ")}），请手动选择项目目录`,
                exitCode: r.exitCode, out: r.out.slice(-4000), err: r.err.slice(-2000),
              });
            }
            if (dir) {
              const rp = await runGit(dir, "rev-parse", "--show-toplevel");
              const top = (rp.exitCode === 0 ? rp.out : "").trim().split("\n")[0];
              if (top) dir = resolve(top);
            }
            if (!dir) {
              return reply(res, 500, {
                ok: false,
                // clone 进已存在的空目录时 parent 下不会有新增目录——落点判定
                // 失败不代表 clone 没成功，文案要点明这一可能，别让用户重跑。
                error: "clone 完成但无法从磁盘判定落点目录（目录可能已 clone），请手动选择项目目录",
                exitCode: r.exitCode, out: r.out.slice(-4000), err: r.err.slice(-2000),
              });
            }
            return reply(res, 200, { ok: true, dir, exitCode: r.exitCode, out: r.out.slice(-4000), err: r.err.slice(-2000) });
          }
          if (route === "POST /specrune/project/create") {
            const rawParent = (url.searchParams.get("parent") || "").trim();
            const name = (url.searchParams.get("name") || "").trim();
            const origin = (url.searchParams.get("origin") || "").trim();
            // name 只能是单段目录名：`/`、`\` 是路径分隔符，`.`/`..` 与空段
            // 会把落点带出 parent（Windows 上 `\` 与 `..` 都能越界）。
            const badName = !name || name === "." || name === ".."
              || name.includes("/") || name.includes("\\");
            if (!rawParent || badName) {
              return reply(res, 400, { error: "缺 parent/name，或 name 含路径分隔符/空段/.." });
            }
            const parent = resolve(rawParent);
            const target = join(parent, name);
            try { mkdirSync(target, { recursive: true }); } catch (e) {
              return reply(res, 500, { error: `建目录失败：${e?.message || e}` });
            }
            const r = await runGit(target, "init");
            if (r.exitCode !== 0) return reply(res, 500, { exitCode: r.exitCode, err: r.err.slice(-2000) });
            if (origin) {
              const ro = await runGit(target, "remote", "add", "origin", origin);
              if (ro.exitCode !== 0) return reply(res, 500, { exitCode: ro.exitCode, err: ro.err.slice(-2000) });
            }
            return reply(res, 200, { ok: true, dir: target });
          }
          if (route === "POST /specrune/project/gitinit") {
            const rawDir = (url.searchParams.get("dir") || "").trim();
            if (!rawDir) return reply(res, 400, { error: "缺 dir" });
            const dir = resolve(rawDir);
            const r = await runGit(dir, "init");
            if (r.exitCode !== 0) return reply(res, 500, { exitCode: r.exitCode, err: r.err.slice(-2000) });
            // 空初始提交：worktree 面板与很多 git 操作需要至少一个提交。
            const rc = await runGit(dir, "commit", "--allow-empty", "-m", "init");
            return reply(res, rc.exitCode === 0 ? 200 : 500, {
              exitCode: rc.exitCode, out: (r.out + rc.out).slice(-4000), err: rc.err.slice(-2000),
            });
          }
          if (route === "POST /specrune/project/register") {
            const rawDir = (url.searchParams.get("dir") || "").trim();
            if (!rawDir) return reply(res, 400, { error: "缺 dir" });
            const dir = resolve(rawDir);
            if (!registry?.create) return reply(res, 503, { error: "工作区注册表不可用" });
            try {
              await registry.create(dir, basename(dir));
              return reply(res, 200, { ok: true, dir });
            } catch (e) {
              return reply(res, 500, { error: `登记失败：${e?.message || e}` });
            }
          }
          if (route === "POST /specrune/project/remove") {
            // 仅从工作区清单移除：目录、文件、会话历史都不动（registry.delete
            // 的语义就是保留一切只删注册行）。重新添加走 register 即可。
            const rawDir = (url.searchParams.get("dir") || "").trim();
            if (!rawDir) return reply(res, 400, { error: "缺 dir" });
            const dir = resolve(rawDir);
            if (!registry?.resolveByPath || !registry?.delete) {
              return reply(res, 503, { error: "工作区注册表不可用" });
            }
            try {
              const w = await registry.resolveByPath(dir);
              if (!w) return reply(res, 404, { error: "该项目不在工作区清单中" });
              await registry.delete(w.id);
              return reply(res, 200, { ok: true, dir });
            } catch (e) {
              return reply(res, 500, { error: `移除失败：${e?.message || e}` });
            }
          }
          // ── 面板 UI 状态：展开集合 / 滚动位置 / 宿主卡折叠 ──
          // GET 回整张表（很小），POST 合并一个键。值走 query 而不是 body：
          // 值都是几十字节的数字/短字符串数组，省掉前端一套 body 编码。
          if (route === "GET /specrune/ui-state") {
            return reply(res, 200, readUiState());
          }
          if (route === "POST /specrune/ui-state") {
            const key = (url.searchParams.get("key") || "").slice(0, 512);
            if (!key) return reply(res, 400, { error: "缺 key" });
            let value = null;
            try {
              value = JSON.parse(url.searchParams.get("value") ?? "null");
            } catch {
              return reply(res, 400, { error: "value 不是合法 JSON" });
            }
            const next = readUiState();
            next[key] = value;
            writeUiState(next);
            return reply(res, 200, { ok: true });
          }
          // ── 宿主管理 ──
          // 全局宿主的安装状态与当前项目无关，没有项目时
          // 也得能查、能装。codex 自带 dir 参数，不用 repo。
          // 状态路由：全局三个 + 指定项目的 codex。
          // 一次返回全部，前端不必逐个请求。
          if (route === "GET /specrune/hosts") {
            const rawDir = (url.searchParams.get("dir") || "").trim();
            const dir = rawDir ? resolve(rawDir) : "";
            // 版本一个请求只钉一次，各宿主共用。
            const pin = await pinInstaller(dir);
            const rows = await Promise.all([
              ...GLOBAL_HOSTS.map((h) => hostStatus(h, "", pin)),
              ...(dir ? [hostStatus("codex", dir, pin)] : []),
            ]);
            return reply(res, 200, { hosts: rows.map((r) => ({ ...r, scope: HOSTS[r.host].scope, manageable: HOSTS[r.host].manageable, dir: HOSTS[r.host].scope === "project" ? dir : "" })) });
          }
          // 动作路由：verb=install|uninstall，host 必须可管理。
          // dry=1 走 --dry-run 出计划（卸载确认弹层用），force=1 才带 --force。
          // 卸载默认不强制：改过的文件保留并告警；升级的 -f 不同——那是覆盖且有备份。
          if (route === "POST /specrune/host") {
            const host = (url.searchParams.get("host") || "").trim();
            const verb = url.searchParams.get("verb") === "uninstall" ? "uninstall" : "install";
            const rawDir = (url.searchParams.get("dir") || "").trim();
            const spec = HOSTS[host];
            if (!spec) return reply(res, 400, { error: `未知宿主：${host || "(空)"}` });
            if (!spec.manageable) return reply(res, 400, { error: `${host} 不支持面板管理` });
            if (spec.scope === "project" && !rawDir) return reply(res, 400, { error: `${host} 需要 dir 参数` });
            const dir = rawDir ? resolve(rawDir) : "";
            if (spec.scope === "project" && !existsSync(join(dir, ".specrune"))) {
              return reply(res, 400, { error: "不是 SpecRune 项目" });
            }
            const pscope = url.searchParams.get("pscope") === "1";
            if (pscope && !rawDir) return reply(res, 400, { error: "项目级安装需要 dir 参数" });
            // 版本：互斥闸、动作、动作后的重查共用同一次解析。
            const pin = await pinInstaller(dir);
            // 全局/项目二选一（上游铁律：两处并存会重复加载）：项目级安装前
            // 查全局态，已装全局直接拒绝并给出路。codex 无全局模式，跳过此查。
            if (!pin.error && pscope && verb === "install" && host !== "codex") {
              try {
                const g = await runInstaller(host, ["status", "--scope", "global", "--json"], dir, STATUS_TIMEOUT_MS, pin.version);
                let globalOn = false;
                try { globalOn = !!JSON.parse(g.out).installed; } catch { /* 读不懂按未装 */ }
                if (globalOn) return reply(res, 400, { error: `${host} 本机已是全局安装，项目级会重复加载；要项目级请先在「宿主适配」区卸载全局` });
              } catch { /* 查不到全局态走正常安装链路 */ }
            }
            if (url.searchParams.get("dry") === "1") {
              const r = await runHost(host, verb, dir, false, true, pscope, pin);
              return reply(res, 200, { dry: true, ...r });
            }
            const r = await runHost(host, verb, dir, url.searchParams.get("force") === "1", false, pscope, pin);
            // 动作后立刻重查，前端拿到的是新状态而不是自己猜的。
            const fresh = await hostStatus(host, dir, pin, pscope);
            return reply(res, r.ok ? 200 : 500, { ...r, status: fresh });
          }
          if (route === "GET /specrune/session-task") {
            const sessionId = url.searchParams.get("session") || "";
            if (!sessionId) return reply(res, 400, { error: "缺 session" });
            const entry = readSessionTask(repo, sessionId);
            return reply(res, 200, { entry });
          }
          if (route === "GET /specrune/tasks") {
            const r = await runJson(repo, ["task", "list", "--json"]);
            if (!r.ok) return reply(res, 500, r);
            // 给每条任务补上目录时间（秒级）。
            const root = resolve(repo);
            const stamp = (t) => {
              const dir = resolve(String(t.path || ""));
              const rel = relative(root, dir);
              if (!t.path || rel.startsWith("..") || isAbsolute(rel)) return t;
              try { const st = statSync(dir); return { ...t, at: isoOf(st.mtime), born: isoOf(st.birthtime && st.birthtime.getTime() ? st.birthtime : st.mtime) }; }
              catch { return t; }
            };
            const data = r.data || {};
            return reply(res, 200, {
              ...data,
              tasks: (data.tasks || []).map(stamp),
              archive: (data.archive || []).map(stamp),
            });
          }
          if (route === "GET /specrune/task") {
            const ref = url.searchParams.get("ref") || "";
            if (!ref) return reply(res, 400, { error: "缺 ref" });
            const r = await runJson(repo, ["task", "show", ref, "--json"]);
            if (!r.ok) return reply(res, 500, r);
            // 详情 = CLI 摘要 + 产物正文 + 上下文清单。
            const dir = resolve(String(r.data.path || ""));
            const rel = relative(resolve(repo), dir);
            if (!r.data.path || rel.startsWith("..") || isAbsolute(rel)) {
              return reply(res, 403, { error: "任务目录不在仓库内" });
            }
            const { files, docs } = readTaskDocs(dir);
            const times = statTimes(dir);
            return reply(res, 200, {
              ...r.data,
              files,
              docs,
              // 精确时间（本地时区、秒级）与调研/会话清单：前端排序/展示的唯一来源。
              times,
              researchFiles: readResearchFiles(dir),
              // 会话记录按任务目录名匹配；归档任务 dir 为纯目录名，同样适用。
              sessionRecords: readSessionRecords(repo, r.data.dir || basename(dir)),
              context: {
                implement: readCtxRows(join(dir, "implement.jsonl")),
                check: readCtxRows(join(dir, "check.jsonl")),
              },
            });
          }
          if (route === "GET /specrune/spec") {
            // 规范正文（任务详情「规范引用」就地展开用）：只放行仓库
            // .specrune/spec/ 下的相对路径，1MiB 字节生切与产物文档同口径。
            const rel = (url.searchParams.get("path") || "").trim();
            const root = resolve(repo);
            const abs = resolve(root, rel);
            const within = relative(root, abs).replace(/\\/g, "/");
            if (!rel || within.startsWith("..") || isAbsolute(within)
              || !within.startsWith(".specrune/spec/")) {
              return reply(res, 403, { error: "只能读取仓库 .specrune/spec/ 下的文件" });
            }
            let raw;
            try { raw = readFileSync(abs); } catch { return reply(res, 404, { error: "文件不存在" }); }
            return reply(res, 200, {
              path: within,
              content: raw.subarray(0, MAX_DOC_BYTES).toString("utf8"),
              bytes: raw.length,
              truncated: raw.length > MAX_DOC_BYTES,
            });
          }
          if (route === "GET /specrune/open") {
            const target = resolve(url.searchParams.get("path") || "");
            // 只放行 repo 内路径：面板是本地工具，防的是误开，不是攻防。
            const rel = relative(resolve(repo), target);
            if (rel.startsWith("..") || isAbsolute(rel)) {
              return reply(res, 403, { error: "路径不在仓库内", path: target });
            }
            // 目录在 Finder（macOS）/资源管理器（Windows）打开。
            const exe = await subprocess.resolveExecutable(
              process.platform === "win32" ? "explorer" : "open");
            const handle = subprocess.spawn({
              argv: [exe, target],
              cwd: repo,
              stdio: { stdin: "ignore", stdout: "ignore", stderr: "ignore" },
              graceMs: 5_000,
            });
            await Promise.race([
              handle.done,
              new Promise((r2) => setTimeout(r2, 5_000)),
            ]);
            return reply(res, 200, { opened: target });
          }
          if (route === "GET /specrune/worktrees") {
            // 非 git 仓 → 静默空集合（不阻塞面板）。
            // bases 是挂靠关系的权威映射（child→parent）：前端据此渲染
            // 多级树——纯分支作父、多级派生都不依赖「父行已挂载」。
            return reply(res, 200, {
              worktrees: await listWorktrees(repo),
              bases: await readBases(repo),
            });
          }
          if (route === "GET /specrune/refs") {
            const r = await runGit(repo, "for-each-ref", "refs/heads", "--format=%(refname:short)");
            const refs = r.exitCode === 0
              ? r.out.split("\n").map((s) => s.trim()).filter(Boolean)
              : [];
            return reply(res, 200, { refs });
          }
          if (route === "POST /specrune/worktrees/base") {
            // 手动修正挂靠（用户需求：仓库里已有分支没有创建记录，
            // 需要能指定父子）。base 为空 = 清除记录（回到「其他分支」）。
            const branch = (url.searchParams.get("branch") || "").trim();
            const base = (url.searchParams.get("base") || "").trim();
            if (!branch || branch.startsWith("-")) {
              return reply(res, 400, { error: "缺 branch 或 branch 以 - 开头" });
            }
            const refs = (await runGit(repo, "for-each-ref", "refs/heads", "--format=%(refname:short)")).out
              .split("\n").map((s) => s.trim()).filter(Boolean);
            if (!refs.includes(branch)) return reply(res, 400, { error: `分支不存在：${branch}` });
            if (base === branch) return reply(res, 400, { error: "父分支不能是自身" });
            if (base && !refs.includes(base)) return reply(res, 400, { error: `父分支不存在：${base}` });
            if (base) await writeBase(repo, branch, base);
            else await removeBase(repo, branch);
            return reply(res, 200, { ok: true, bases: await readBases(repo) });
          }
          if (route === "POST /specrune/worktrees") {
            // 双形态创建：形态以后端 rev-parse 判定（防前端预检的
            // TOCTOU）——分支已存在 → attach（base 语义矛盾，拒）；不存在
            // → -b 派生（base 缺省 HEAD）。
            const branch = (url.searchParams.get("branch") || "").trim();
            const base = (url.searchParams.get("base") || "").trim();
            const pathParam = (url.searchParams.get("path") || "").trim();
            if (!branch || branch.startsWith("-")) {
              return reply(res, 400, { error: "缺 branch 或 branch 以 - 开头" });
            }
            // base 会作为 `git worktree add` 的位置参数：`-` 开头会被 git 当成
            // 选项（参数注入），不存在于本仓的 ref 则让 add 以难读的 git 错误
            // 收场。与 /worktrees/base 路由同口径——只认本仓已有分支。
            if (base) {
              if (base.startsWith("-")) return reply(res, 400, { error: "base 不能以 - 开头" });
              const baseRefs = (await runGit(repo, "for-each-ref", "refs/heads", "--format=%(refname:short)")).out
                .split("\n").map((s) => s.trim()).filter(Boolean);
              if (!baseRefs.includes(base)) return reply(res, 400, { error: `基准分支不存在：${base}` });
            }
            const exists = (await runGit(repo, "rev-parse", "--verify", "--quiet", `refs/heads/${branch}`)).exitCode === 0;
            if (exists && base) {
              return reply(res, 200, { error: "分支已存在：attach 形态不支持指定 base" });
            }
            // 命名规范闸门（只约束派生形态）。放在 exists 判定
            // 之后、任何写操作之前——attach 挂的是别人已有的分支名，不该
            // 被规范拦；且校验失败时 .gitignore 与 .worktrees/ 都没动过。
            if (!exists) {
              const namingError = validateNewBranch(branch);
              if (namingError) return reply(res, 400, { error: namingError });
            }
            // 落点缺省：repo 内 .worktrees/<分支名安全化>（/ 与 \ 换 -，
            // feature/x 不至于变成嵌套目录）。住项目内（用户实录：
            // 同级落点在无关的上级目录建 .worktrees，用户误以为出错）；
            // 首次建池时把 .worktrees/ 追加进 repo 的 .gitignore。
            const safe = branch.replace(/[\\/]/g, "-");
            const repoRoot = resolve(repo);
            const wtPath = pathParam ? resolve(pathParam) : join(repoRoot, ".worktrees", safe);
            if (!pathParam) {
              const gi = join(repoRoot, ".gitignore");
              const cur = existsSync(gi) ? readFileSync(gi, "utf8") : "";
              if (!cur.split("\n").some((l) => l.trim() === ".worktrees/" || l.trim() === ".worktrees")) {
                writeFileSync(gi, (cur.endsWith("\n") || cur === "" ? cur : cur + "\n") + ".worktrees/\n");
              }
            }
            const r = exists
              ? await runGit(repo, "worktree", "add", wtPath, branch)
              : await runGit(repo, "worktree", "add", "-b", branch, wtPath, ...(base ? [base] : []));
            if (r.exitCode !== 0) return reply(res, 200, { error: mapGitErr(r.err) });
            // 记录派生基准：挂靠关系的权威来源——merge-base 推导在零提交
            // 分支上失效（ahead=0 无法区分父），而创建时基准是明确知道的。
            if (!exists && base) {
              await writeBase(repo, branch, base);
            }
            return reply(res, 200, { worktrees: await listWorktrees(repo) });
          }
          if (route === "POST /specrune/worktrees/merge") {
            const path = (url.searchParams.get("path") || "").trim();
            if (!path) return reply(res, 400, { error: "缺 path" });
            const rows = await porcelainRows(repo);
            const hit = findRow(rows, path);
            if (!hit) return reply(res, 200, { error: `path 不是本仓的 worktree: ${path}` });
            // 合并目标 = 挂靠父分支（bases 记录）；没有父才回落到主检出
            // 分支。在目标分支的 worktree 目录里执行 merge，
            // 移动的是该 worktree 的分支指针。
            if (!rows[0] || rows[0].detached || !rows[0].branch) {
              return reply(res, 200, { error: "主工作树处于 detached 状态，无法确定合并基准" });
            }
            if (hit.detached || !hit.branch) {
              return reply(res, 200, { error: "detached 或无分支的 worktree 不能合并" });
            }
            const bases = await readBases(repo);
            const targetBranch = bases[hit.branch] || rows[0].branch;
            const targetRow = rows.find((w) => !w.detached && w.branch === targetBranch);
            if (!targetRow) {
              return reply(res, 200, {
                error: `目标分支 ${targetBranch} 没有检出 worktree，无法合并（先在终端检出它或改用主检出）`,
              });
            }
            if (targetRow === hit) return reply(res, 200, { error: "合并目标不能是自身" });
            const r = await runGit(targetRow.path, "merge", "--no-ff", hit.branch, "-m",
              `Merge ${hit.branch} into ${targetBranch}`);
            if (r.exitCode !== 0) {
              // 冲突/失败：abort 回退，不留半合并 staged 态。
              await runGit(targetRow.path, "merge", "--abort");
              return reply(res, 200, { error: `合并到 ${targetBranch} 失败（已回退）：${mapGitErr(r.err || r.out)}` });
            }
            // no-op 要如实回报：分支没有新提交时 git 只输出 Already up to
            // date，面板若只显示「合并完成」会让人以为按钮没生效。
            const noop = /already up[- ]?to[- ]?date/i.test(r.out || "");
            return reply(res, 200, {
              worktrees: await listWorktrees(repo),
              mergedInto: targetBranch,
              merged: !noop,
            });
          }
          // 主检出切换（用户需求）：主仓 git checkout 到目标分支。
          // 脏主仓/分支已被别处检出时 git 拒绝——错误原样映射返回。
          if (route === "POST /specrune/worktrees/checkout") {
            const branch = (url.searchParams.get("branch") || "").trim();
            if (!branch || branch.startsWith("-")) return reply(res, 400, { error: "缺 branch 或 branch 以 - 开头" });
            const r = await runGit(repo, "checkout", branch);
            if (r.exitCode !== 0) return reply(res, 200, { error: mapGitErr(r.err) });
            return reply(res, 200, { worktrees: await listWorktrees(repo) });
          }
          if (route === "POST /specrune/worktrees/delete") {
            const path = (url.searchParams.get("path") || "").trim();
            if (!path) return reply(res, 400, { error: "缺 path" });
            const rows = await porcelainRows(repo);
            // 防任意目录删除：path 必须命中本仓 porcelain 列表。
            const hit = findRow(rows, path);
            if (!hit) return reply(res, 200, { error: `path 不是本仓的 worktree: ${path}` });
            if (hit === rows[0]) return reply(res, 200, { error: "主工作树不可删除" });
            // 绝不加 --force：脏 worktree 在这里失败，错误文案引导先提交。
            const rm = await runGit(repo, "worktree", "remove", resolve(path));
            // base 记录只在删除成功后清：删除失败时 worktree 还在，挂靠关系
            // 必须保留，否则重试前合并目标会悄悄回落主检出。
            if (rm.exitCode !== 0) return reply(res, 200, { error: mapGitErr(rm.err) });
            if (!hit.detached && hit.branch) await removeBase(repo, hit.branch);
            if (!hit.detached && hit.branch) {
              const bd = await runGit(repo, "branch", "-d", hit.branch);
              // 中间态不回滚（无孤儿目录，可重试）：点名说明现状并引导终端处置。
              if (bd.exitCode !== 0) {
                return reply(res, 200, {
                  warning: `worktree 已删，分支 ${hit.branch} 保留：${mapGitErr(bd.err)}；确认不再需要请在终端 git branch -d ${hit.branch}`,
                  worktrees: await listWorktrees(repo),
                });
              }
            }
            return reply(res, 200, { worktrees: await listWorktrees(repo) });
          }
          return reply(res, 404, { error: `未知路由 ${route}` });
        } catch (e) {
          return reply(res, 500, { error: String(e?.message || e) });
        }
      },
    }), "specrune-panel: /specrune/ 路由");
  });
}

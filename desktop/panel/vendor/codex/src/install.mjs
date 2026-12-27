// 通用编排在包内 lib/installer-core.mjs；
// 这里只保留 Codex 的落点、agents/*.toml、hooks.json 键级合并/擦除、
// scope 强制 project 与旧 agent 警告。
import { existsSync, readFileSync, readdirSync, rmSync, unlinkSync } from "node:fs";
import { homedir } from "node:os";
import { basename, dirname, isAbsolute, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { goalStatus, prepareHostGoal } from "./goal-install.mjs";

// 共享安装核心随插件包发布：stage 把仓库里的 npm/cli/lib/installer-core.mjs 复制成
// 包内 lib/installer-core.mjs。插件不依赖 specrune 包——CLI 是机器上的全局共享
// 二进制，不由每个插件各带一份。源码仓库里没有这份副本，回退到仓库内父包；
// 两档都解析不到说明插件包缺文件，给可操作错误而不是裸 ERR_MODULE_NOT_FOUND 堆栈。
const BUNDLED_CORE = new URL("../lib/installer-core.mjs", import.meta.url);

async function loadInstallerCore() {
  try {
    return await import(BUNDLED_CORE.href);
  } catch (err) {
    if (!err || err.code !== "ERR_MODULE_NOT_FOUND") throw err;
    try {
      return await import("../../../npm/cli/lib/installer-core.mjs");
    } catch (fallbackErr) {
      if (!fallbackErr || fallbackErr.code !== "ERR_MODULE_NOT_FOUND") throw fallbackErr;
      throw new Error(
        "无法加载共享安装核心：插件包不完整（缺少 lib/installer-core.mjs 或 lib/platforms.cjs）。" +
          "请重新安装本插件（npx specrune-codex install；想把安装器常驻时用 npm i -g specrune-codex）。" +
          `\n原始错误: ${err.message}`,
      );
    }
  }
}

const core = await loadInstallerCore();
const {
  DEFAULT_COMMAND_NOTE,
  createInstaller,
  contentHash,
  hashContent,
  loadState,
  rawHash,
  readIfExists,
  readTemplateExisting,
  resolveWithin,
} = core;

const HERE = dirname(fileURLToPath(import.meta.url));
const PKG_ROOT = resolve(HERE, "..");
const PKG = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

// protocol 是后端钩子帧协议的版本，不是产品版本。插件只检查它，产品命令可以
// 自由演进而不打断已装插件（.specrune/spec/guides/agent-plugin-contract.md）。
export const PROTOCOL = 1;

// 插件声明编写时依赖的 installer-core API 版本。必须写字面量：从核心导入
// 会让声明永远等于当前核心，旧插件在新核心上就无法被拦下。
const REQUIRED_CORE_VERSION = 1;

export const AGENTS_REL = "agents";
export const HOOKS_REL = "hooks.json";

// 与 CLI 的 codex-hook 命令逐字一致：它是合并幂等判据，也是卸载摘除判据——
// hooks.json 里认领本工具条目的唯一标识。
export const HOOK_COMMAND = "specrune codex-hook";
export const HOOK_SUBCOMMAND = "codex-hook";
export const HOOK_DESCRIPTION = "SpecRune session context and task workflow for Codex";

export const STATE_REL = ".specrune/.state/plugins/codex.json";

const USAGE = `specrune-codex — 把 SpecRune 的 Codex 适配装进项目

用法:
  specrune-codex install   [-g | --scope project|global] [--dir <项目根>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
  specrune-codex uninstall [-g | --scope project|global] [--dir <项目根>] [--dry-run] [--force]
  specrune-codex status    [-g | --scope project|global] [--dir <项目根>] [--json]
  specrune-codex bundle --out <新目录> [--cli <specrune 绝对路径>]  导出本机插件（不注册、不改全局配置）

选项:
  -g                       等价 --scope global；Codex 只支持项目级，会纠正为 project 并提示
  --scope project|global   只支持项目级：显式传 global 会纠正为 project 并提示
  --dir <路径>             项目根（默认自动识别）
  --developer <名字>       自动初始化 .specrune/ 时传给 specrune init
  --tracker local|online  自动初始化时确定任务追踪（缺省 local）；online 需同时给三件套
  --tracker-type <类型>    github / gitlab / azure-devops
  --tracker-owner <名称>   GitHub owner / GitLab group / Azure organization
  --tracker-project <名>  GitHub repo / GitLab project / Azure project
  --tracker-token-env <V>  读 token 的 env 变量名（缺省按平台）
  --tracker-base-url <URL>  自托管实例的 API base（缺省按平台）
  --dry-run                只打印计划，不写盘、不改状态文件、不自动 init
  --force                  install 覆盖已修改的 agents，并在检测到全局 ~/.codex 痕迹时继续；
                           uninstall 连改过的文件一起删
  --json                   status 以机器可读 JSON 输出
  -h, --help               显示本帮助

安装内容:
  <项目根>/.codex/agents/specrune-*.toml   implement / check / research 子代理
  <项目根>/.codex/skills/specrune-goal/    Codex 专用 Goal 技能和 Go 程序（macOS、Linux 的 x64 或 arm64）
  <项目根>/.codex/hooks.json               只增删本工具的 hook 组

Goal 随宿主安装、更新、查询和卸载。运行时需明确授权，安装不会启动任务。

hooks.json 是混合所有权文件：用户自己的分组、事件与顶层键原样保留；只替换
本工具的条目（裸命令，或旧版 .codex/specrune/bin/ 下的绝对路径 + codex-hook）。
project 模式不复制 CLI 二进制（CLI 全局唯一），命令写为解析到的全局 CLI 绝对
路径 + codex-hook；找不到时保留裸 "specrune codex-hook" 并回退 PATH。非法 JSON
或结构不可控时不动并告警。状态写在 <项目根>/.specrune/.state/plugins/codex.json。
技能由 'specrune skills install --adapter codex --scope project --dir <项目根>'
统一落位。${DEFAULT_COMMAND_NOTE}
project 模式缺 .specrune/workflow.md 时先自动运行 specrune init
--dir <项目根>；初始化失败则不写宿主文件。技能安装失败时状态仍写入，但 install
退出非 0 并给出重跑命令。

安装器不写 ~/.codex/config.toml，也不判断 hooks 是否已被信任；首次运行请在
Codex 的 /hooks 中审阅并信任。

退出码: 0 成功，1 运行失败，2 用法错误。
`;

// locateBundledBinary 以本模块为锚解析平台二进制：适配器自己的依赖树决定
// 查找起点，不能换成共享核心的位置。
export function locateBundledBinary() {
  return core.locateBundledBinary({ anchor: import.meta.url });
}

export { contentHash, rawHash };

// bundledRel 是旧版自带 CLI 的落点（`<项目根>/.codex/specrune/bin/`），不
// 往里写东西，只用于识别/擦除旧命令与卸载清场。
export function bundledRel() {
  return process.platform === "win32" ? "specrune/bin/specrune.exe" : "specrune/bin/specrune";
}

function isBinaryRel(rel) {
  return rel === bundledRel();
}

// 解析到的路径存在但
// 读不到，与「压根没解析到」是两种故障：前者多半是 SPECRUNE_BIN 指错，必须把
// 用户填的路径回显出来，否则他会去重装依赖。
function missingBinaryWarning(bundledBinary) {
  const tail =
    "hook 命令保留裸 `specrune codex-hook`，运行时回退 PATH 上的 specrune。" +
    "请用 `npm i -g specrune` 装上共享 CLI，或设置 SPECRUNE_BIN 指向它的绝对路径。";
  if (bundledBinary) return `解析到的 specrune CLI 读不到（${bundledBinary}）。${tail}`;
  return `未找到本机上的 specrune CLI。${tail}`;
}

// templateAgents 读包内 agents/*.toml，返回安装后的 POSIX 相对路径与正文。
// 排序让安装计划与状态文件稳定：每次 install 给出不同顺序会让「这次改了什么」
// 没法用 diff 看。
//
// 文件名用连字符（specrune-implement.toml），与旧 CLI 写的下划线
// （specrune_implement.toml）区分开：旧 CLI 只写下划线文件，
// 不会把插件当前安装误判成旧装配再删掉。Codex 以 TOML 内的 name 字段为身份，
// 文件名只影响磁盘可读性。
export function templateAgents() {
  const abs = join(PKG_ROOT, AGENTS_REL);
  return readdirSync(abs)
    .filter((name) => name.endsWith(".toml"))
    .sort()
    .map((name) => ({
      rel: `${AGENTS_REL}/${name}`,
      content: readFileSync(join(abs, name), "utf8"),
    }));
}

// agents 走共享核心的文件清单。Goal 沿用组件清单，先检查活动线程与用户修改，
// 避免宿主已卸载 agents 和共享技能后才发现 Goal 仍在运行。
//
// CLI 全局唯一：Codex 没有全局安装，任何模式都不复制二进制；hook 指向
// 解析到的全局 CLI（或裸 specrune 回退 PATH）。<root>/specrune/ 仍按旧版
// 安装痕迹处理，卸载时整目录清掉。
export function templateFiles(_binary, ctx) {
  if (ctx?.targets && ["install", "uninstall"].includes(ctx.command)) {
    ctx.goal = prepareHostGoal(ctx);
  }
  return templateAgents();
}

// hookCommandFor 是 hooks.json 里本工具的完整命令。路径加引号：项目目录可以
// 在含空格的路径下（Windows 的 `C:\Users\John Doe`），裸路径会被 shell 拆成
// 两个参数；引号不影响不含空格的路径。
export function hookCommandFor(root) {
  if (!root) return HOOK_COMMAND;
  return hookCommandForBinary(join(resolve(root), ...bundledRel().split("/")));
}

// hookCommandForBinary 把「要执行的 CLI 路径」写成 hook 命令。空路径表示
// 解析不到 CLI，保留裸命令回退 PATH。
export function hookCommandForBinary(binary) {
  if (!binary) return HOOK_COMMAND;
  return `${JSON.stringify(resolve(binary))} ${HOOK_SUBCOMMAND}`;
}

// defaultHooks 直接取包内 hooks.json：命令等于裸命令时逐字节返回，保持全新
// 安装与包内模板一致；把模板里的裸命令
// 换成共享 CLI 的绝对路径，返回结构与 merge 产物同形。
export function defaultHooks(command = HOOK_COMMAND) {
  const raw = readFileSync(join(PKG_ROOT, HOOKS_REL), "utf8");
  if (command === HOOK_COMMAND) return raw;
  const doc = JSON.parse(raw);
  for (const groups of Object.values(doc.hooks ?? {})) {
    if (!Array.isArray(groups)) continue;
    for (const group of groups) {
      if (!Array.isArray(group?.hooks)) continue;
      for (const entry of group.hooks) {
        if (entry && typeof entry === "object" && entry.command === HOOK_COMMAND) {
          entry.command = command;
        }
      }
    }
  }
  return JSON.stringify(doc, null, 2) + "\n";
}

function parseHooksDoc(raw) {
  let doc;
  try {
    doc = JSON.parse(raw);
  } catch (err) {
    return { error: `不是合法 JSON: ${err.message}` };
  }
  if (doc === null) return { doc: {} };
  if (typeof doc !== "object" || Array.isArray(doc)) {
    return { error: "顶层不是 JSON 对象" };
  }
  return { doc };
}

function normalizePathForCompare(path) {
  const abs = resolve(path);
  return process.platform === "win32" ? abs.replace(/\//g, "\\").toLowerCase() : abs;
}

// commandExecutable 拆出「命令首段」：带引号路径与裸命令都可能出现。
// 返回 null 表示这条命令不是 `... codex-hook` 的形状。
function commandExecutable(command) {
  const text = String(command).trim();
  if (!text.endsWith(` ${HOOK_SUBCOMMAND}`)) return null;
  let head = text.slice(0, -HOOK_SUBCOMMAND.length).trim();
  if (head.length >= 2 && head.startsWith('"') && head.endsWith('"')) {
    head = head.slice(1, -1);
  }
  return head;
}

// isOurHookCommand 认三类命令：
//   - 裸 `specrune codex-hook`（旧安装，或没有依赖时的 PATH 回退）；
//   - `<root>/specrune/bin/` 下的绝对路径 + codex-hook（旧版把二进制复制
//     进项目时的安装，只剩清场用途）；
//   - 当前解析到的共享 CLI 或状态文件里记录的 cliPath（任何模式都不复制
//     二进制，hook 直接指向它）。
// 第三类必须显式传入，避免把用户自己指向别处 specrune 的 hook 当成我们的。
export function isOurHookCommand(command, root = "", ownedExecutables = []) {
  if (typeof command !== "string") return false;
  if (command.trim() === HOOK_COMMAND) return true;
  const executable = commandExecutable(command);
  if (!executable || !isAbsolute(executable)) return false;
  const candidate = normalizePathForCompare(executable);
  for (const owned of ownedExecutables) {
    if (owned && normalizePathForCompare(owned) === candidate) return true;
  }
  if (!root) return false;
  const expectedDir = normalizePathForCompare(join(resolve(root), "specrune", "bin"));
  return normalizePathForCompare(dirname(executable)) === expectedDir;
}

function isOursCommand(value, root = "", ownedExecutables = []) {
  return (
    value !== null &&
    typeof value === "object" &&
    !Array.isArray(value) &&
    typeof value.command === "string" &&
    isOurHookCommand(value.command, root, ownedExecutables)
  );
}

function isOursGroup(group, root = "", ownedExecutables = []) {
  if (!group || typeof group !== "object" || Array.isArray(group)) return false;
  return (
    Array.isArray(group.hooks) &&
    group.hooks.some((entry) => isOursCommand(entry, root, ownedExecutables))
  );
}

// withoutOurs 保留分组元数据与相邻的用户命令，只摘掉本工具的命令。
// 分组里只剩我们的命令时返回 null（调用方据此丢弃整个分组）。
function withoutOurs(group, root = "", ownedExecutables = []) {
  if (!isOursGroup(group, root, ownedExecutables)) return group;
  const kept = group.hooks.filter(
    (entry) => !isOursCommand(entry, root, ownedExecutables),
  );
  if (kept.length === 0) return null;
  return { ...group, hooks: kept };
}

// upsertOursCommand 把分组内的本工具条目收敛成一条当前命令：命中旧命令
// （裸命令或旧路径）时原地替换，保留 timeout 等其它字段；重复命中的后续条目
// 删除。这样升级只改命令字符串，不会越追加越多。
function upsertOursCommand(group, command, root, ownedExecutables = []) {
  const kept = [];
  let found = false;
  let changed = false;
  for (const entry of group.hooks) {
    if (isOursCommand(entry, root, ownedExecutables)) {
      if (found) {
        changed = true;
        continue;
      }
      found = true;
      if (entry.command !== command) {
        entry.command = command;
        changed = true;
      }
      kept.push(entry);
      continue;
    }
    kept.push(entry);
  }
  group.hooks = kept;
  return changed;
}

// sameMatcher：模板里 SessionStart /
// UserPromptSubmit 没有 matcher（undefined），SubagentStart 是字符串。
function sameMatcher(a, b) {
  return JSON.stringify(a ?? null) === JSON.stringify(b ?? null);
}

// 只替换本工具的 hook 组：用户分组与其它事件原样保留；同一事件里已有本工具
// 组且 matcher 与模板一致时只更新命令，避免重复安装叠加。结构不可控（hooks 或
// 事件不是预期形态）时拒绝整个文件，由调用方给出可执行指引。
export function mergeHooks(raw, root = "", command = "", ownedExecutables = []) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return { error: parsed.error };
  const doc = parsed.doc;
  const wanted = command || (root ? hookCommandFor(root) : HOOK_COMMAND);
  const generated = JSON.parse(defaultHooks(wanted));
  const ours = generated.hooks;

  let hooks = doc.hooks;
  if (hooks !== undefined && hooks !== null) {
    if (typeof hooks !== "object" || Array.isArray(hooks)) {
      return { error: "hooks 不是对象" };
    }
  } else {
    hooks = {};
  }

  let changed = false;
  for (const event of Object.keys(ours)) {
    const value = hooks[event];
    if (value !== undefined && value !== null && !Array.isArray(value)) {
      return { error: `${event} 不是数组` };
    }
    const groups = Array.isArray(value) ? value : [];
    const expected = ours[event];
    const match = groups.find(
      (group) =>
        isOursGroup(group, root, ownedExecutables) &&
        sameMatcher(group.matcher, expected[0].matcher),
    );

    if (match) {
      // 同 matcher 的自有组：只改命令，保留分组内用户条目与 timeout。
      if (upsertOursCommand(match, wanted, root, ownedExecutables)) changed = true;
      // 其它分组里若还有本工具条目（旧 matcher、重复安装），一并摘掉。
      const kept = [];
      for (const group of groups) {
        if (group === match) {
          kept.push(group);
          continue;
        }
        const remaining = withoutOurs(group, root, ownedExecutables);
        if (remaining === null && isOursGroup(group, root, ownedExecutables)) changed = true;
        else if (remaining !== group) changed = true;
        if (remaining !== null || !isOursGroup(group, root, ownedExecutables)) {
          kept.push(remaining);
        }
      }
      if (changed) hooks[event] = kept;
      continue;
    }

    const kept = [];
    for (const group of groups) {
      const remaining = withoutOurs(group, root, ownedExecutables);
      if (remaining !== null || !isOursGroup(group, root, ownedExecutables)) kept.push(remaining);
    }
    hooks[event] = [...kept, ...expected];
    changed = true;
  }

  if (!changed) return { content: raw, changed: false };
  doc.hooks = hooks;
  if (!("description" in doc)) doc.description = generated.description;
  return { content: JSON.stringify(doc, null, 2) + "\n", changed: true };
}

// updateHooksTemplate 升级时把本工具
// 的组整体替换为当前模板（不比较 matcher），用户组与其它事件保留。无法安全
// 合并时返回 ok=false，调用方不得写回。
export function updateHooksTemplate(raw, root = "", command = "", ownedExecutables = []) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return { content: raw, ok: false };
  const doc = parsed.doc;
  const wanted = command || (root ? hookCommandFor(root) : HOOK_COMMAND);
  const generated = JSON.parse(defaultHooks(wanted));
  const ours = generated.hooks;
  const hooks = doc.hooks;
  if (!hooks || typeof hooks !== "object" || Array.isArray(hooks)) {
    return { content: raw, ok: false };
  }
  for (const event of Object.keys(ours)) {
    const value = hooks[event];
    if (value !== undefined && value !== null && !Array.isArray(value)) {
      return { content: raw, ok: false };
    }
  }

  let changed = false;
  for (const event of Object.keys(ours)) {
    const groups = Array.isArray(hooks[event]) ? hooks[event] : [];
    const expected = ours[event];
    const kept = [];
    for (const group of groups) {
      const remaining = withoutOurs(group, root, ownedExecutables);
      if (remaining !== null || !isOursGroup(group, root, ownedExecutables)) {
        kept.push(remaining);
      }
    }
    const next = [...kept, ...expected];
    if (JSON.stringify(groups) === JSON.stringify(next)) continue;
    hooks[event] = next;
    changed = true;
  }

  if (!changed) return { content: raw, ok: true };
  doc.hooks = hooks;
  if (!("description" in doc)) doc.description = generated.description;
  return { content: JSON.stringify(doc, null, 2) + "\n", ok: true };
}

// scrubHooks 只摘本工具的命令（裸命令或
// `<root>/specrune/bin/` 下的绝对路径）。分组里只剩我们的条目时删分组、事件
// 数组空了删事件键、hooks 对象空了删 hooks 键；顶层 description 只在仍是模板
// 原文时删。
export function scrubHooks(raw, root = "", ownedExecutables = []) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return { error: parsed.error };
  const doc = parsed.doc;
  let changed = false;

  const hooks = doc.hooks;
  if (hooks && typeof hooks === "object" && !Array.isArray(hooks)) {
    for (const event of Object.keys(hooks)) {
      const groups = hooks[event];
      if (!Array.isArray(groups)) continue;
      const kept = [];
      for (const group of groups) {
        if (isOursGroup(group, root, ownedExecutables)) changed = true;
        const remaining = withoutOurs(group, root, ownedExecutables);
        if (remaining !== null || !isOursGroup(group, root, ownedExecutables)) {
          kept.push(remaining);
        }
      }
      if (groups.length && kept.length === 0) {
        delete hooks[event];
      } else {
        hooks[event] = kept;
      }
    }
    if (changed && Object.keys(hooks).length === 0) {
      delete doc.hooks;
    }
  }

  if (doc.description === HOOK_DESCRIPTION) {
    delete doc.description;
    changed = true;
  }

  if (!changed) return { content: raw, changed: false, fullyEmpty: false };
  const fullyEmpty = Object.keys(doc).length === 0;
  return {
    // 即便对象已空也返回规范 JSON，由调用方按
    // fullyEmpty 决定删文件；返回值本身永远是可解析的 JSON 字节。
    content: JSON.stringify(doc, null, 2) + "\n",
    changed: true,
    fullyEmpty,
  };
}

// hooksHaveOurHook 判断 hooks.json 里有没有本工具的 hook 条目。
export function hooksHaveOurHook(raw, root = "", ownedExecutables = []) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return false;
  const hooks = parsed.doc.hooks;
  if (!hooks || typeof hooks !== "object" || Array.isArray(hooks)) return false;
  for (const value of Object.values(hooks)) {
    if (
      Array.isArray(value) &&
      value.some((group) => isOursGroup(group, root, ownedExecutables))
    ) {
      return true;
    }
  }
  return false;
}

function resolveTargets(opts, ctx) {
  if (ctx) ctx.command = opts.command;
  // 只支持项目级：--dir 是项目根，默认当前目录。这里不做向上查找——
  // 安装位置必须由用户显式所在的项目决定，猜祖先仓库只会写错地方。
  const projectRoot = resolve(opts.dir || process.cwd());
  return {
    scope: "project",
    projectRoot,
    root: join(projectRoot, ".codex"),
    statePath: join(projectRoot, ...STATE_REL.split("/")),
  };
}

function binaryUsable(path) {
  if (!path) return false;
  try {
    readFileSync(path);
    return true;
  } catch {
    return false;
  }
}

function ownedCliPaths(bundledBinary, state) {
  return [bundledBinary, state?.cliPath].filter(
    (path) => typeof path === "string" && path !== "",
  );
}

// Codex 只能项目级：显式传 global 时纠正为 project，并让调用方输出实际 scope。
function actualScope(requested) {
  return { scope: "project", correctedFrom: requested === "global" ? "global" : "" };
}

// 互斥检测的另一 scope：Codex 没有全局安装，但用户可能手工留过 ~/.codex
// 的 agents/hooks；两处都在会让 Codex 看到重复子代理与 hook。
function detectOtherScope(targets, ctx) {
  const bundledBinary = ctx?.locateBinary ? ctx.locateBinary() : locateBundledBinary();
  const ownedPaths = ownedCliPaths(bundledBinary, loadState(targets.statePath).state);
  const root = join(homedir(), ".codex");
  const found = [];
  for (const file of templateAgents()) {
    try {
      if (existsSync(resolveWithin(root, file.rel))) found.push(file.rel);
    } catch {
      /* 越界，跳过 */
    }
  }
  const raw = readIfExists(join(root, HOOKS_REL));
  if (raw !== null && hooksHaveOurHook(raw, root, ownedPaths)) found.push(HOOKS_REL);
  if (existsSync(join(root, ...bundledRel().split("/")))) found.push(bundledRel());
  return { scope: "global", root, found, installed: found.length > 0 };
}

function otherScopeError(other) {
  return (
    `specrune-codex: 检测到全局 ~/.codex 已有 Codex 安装痕迹` +
    `（${other.found.length} 个，位于 ${other.root}）；继续安装会重复定义子代理/hook。` +
    `请先清理这些全局文件；确认要并存时加 --force。\n`
  );
}

function forceWarning(other) {
  return `已按 --force 忽略全局 ~/.codex 的既有安装痕迹（${other.root}）；两处并存会重复加载，请尽快清理。`;
}

function scopeCorrectionWarning() {
  return "已按 project 安装（Codex 适配只支持项目级，不写全局配置）";
}

function hookInfo(bundledBinary) {
  const cliUsable = binaryUsable(bundledBinary);
  // CLI 全局唯一：任何模式都不复制二进制，hook 指向解析到的那份 CLI。
  return {
    cliUsable,
    cliPath: cliUsable ? resolve(bundledBinary) : "",
    command: hookCommandForBinary(cliUsable ? resolve(bundledBinary) : ""),
  };
}

function mergeOwnedConfig(targets, templates, opts, ctx) {
  const bundledBinary = ctx.bundledBinary ?? (ctx.locateBinary ? ctx.locateBinary() : "");
  if (bundledBinary) ctx.bundledBinary = bundledBinary;
  const info = hookInfo(bundledBinary);
  const ownedPaths = ownedCliPaths(bundledBinary, ctx.state);

  // hooks.json 是混合所有权文件：只增删本工具条目，绝不整体替换。
  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = ctx.goal ? ctx.goal.after : ctx.readIfExists(hooksAbs);
  let action = "unchanged";
  let content = null;
  if (hooksRaw === null || hooksRaw.trim() === "") {
    action = "created";
    content = defaultHooks(info.command);
  } else {
    const merged = mergeHooks(hooksRaw, targets.root, info.command, ownedPaths);
    if (merged.error) {
      ctx.warn(
        `${HOOKS_REL}: ${merged.error}，已保留原文件未改动；请手工把 ` +
          `"${info.command}" 加进对应事件。`,
      );
      action = "skipped";
    } else if (merged.changed) {
      action = "updated";
      content = merged.content;
    }
  }
  if (ctx.goal && action !== "skipped") {
    const result = content ?? hooksRaw;
    action = ctx.goal.before === result ? "unchanged" : ctx.goal.before === null ? "created" : "updated";
    ctx.goal.commit(result);
  } else if (content !== null && !opts.dryRun) {
    ctx.atomicWriteFile(hooksAbs, content);
  }
  const goal = action === "skipped" ? "skipped" : ctx.goal?.action;
  return { label: "hooks", action, path: hooksAbs, goal };
}

function scrubOwnedConfig(targets, state, opts, ctx) {
  const bundledBinary = ctx.locateBinary ? ctx.locateBinary() : locateBundledBinary();
  const ownedPaths = ownedCliPaths(bundledBinary, state);

  // hooks.json 走键级擦除：用户其它分组、事件与顶层键必须原样留下。
  // 擦完为空才删文件。
  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = ctx.goal ? ctx.goal.after : ctx.readIfExists(hooksAbs);
  if (hooksRaw === null) {
    if (ctx.goal) {
      ctx.goal.commit(null);
      return { label: "hooks", action: "removed", path: hooksAbs, removedRel: HOOKS_REL, goal: ctx.goal.action };
    }
    return { label: "hooks", action: "absent", path: hooksAbs };
  }
  const scrubbed = scrubHooks(hooksRaw, targets.root, ownedPaths);
  if (scrubbed.error) {
    ctx.warn(`${HOOKS_REL}: ${scrubbed.error}，未改动；请手工移除本工具的 hook 条目。`);
    return { label: "hooks", action: "skipped", path: hooksAbs };
  }
  if (ctx.goal) {
    const result = scrubbed.fullyEmpty ? null : scrubbed.content;
    ctx.goal.commit(result);
    const action = result === null ? "removed" : result === ctx.goal.before ? "unchanged" : "updated";
    return { label: "hooks", action, path: hooksAbs, removedRel: result === null ? HOOKS_REL : undefined, goal: ctx.goal.action };
  }
  if (!scrubbed.changed) {
    return { label: "hooks", action: "unchanged", path: hooksAbs };
  }
  if (scrubbed.fullyEmpty) {
    if (!opts.dryRun) unlinkSync(hooksAbs);
    return {
      label: "hooks",
      action: "removed",
      path: hooksAbs,
      removedRel: HOOKS_REL,
    };
  }
  if (!opts.dryRun) ctx.atomicWriteFile(hooksAbs, scrubbed.content);
  return { label: "hooks", action: "updated", path: hooksAbs };
}

function installPlanLines(result) {
  const { targets, bundledBinary, skills, stats, merge } = result;
  const info = hookInfo(bundledBinary);
  const lines = [];
  lines.push(`[dry-run] specrune CLI: ${bundledBinary || "（未找到，运行时回退 PATH）"}`);
  if (skills) lines.push(`[dry-run] 技能: ${skills.scope} ${skills.sharedRoot}`);
  lines.push(`[dry-run] hook 命令: ${info.command}`);
  lines.push(`[dry-run] specrune-goal: ${merge?.goal ?? "skipped"} ${join(targets.root, "skills/specrune-goal")}`);
  for (const rel of stats.created) {
    lines.push(`[dry-run] 写入 ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.updated) {
    lines.push(`[dry-run] 更新 ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.unchanged) {
    lines.push(`[dry-run] 未变 ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.skipped) {
    lines.push(`[dry-run] 保留 ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.stale) {
    lines.push(`[dry-run] 删除 ${join(targets.root, ...rel.split("/"))}`);
  }
  if (merge && (merge.action === "created" || merge.action === "updated")) {
    lines.push(`[dry-run] ${merge.action === "created" ? "写入" : "更新"} ${merge.path}`);
  }
  lines.push(`[dry-run] 写状态 ${targets.statePath}`);
  return lines.join("\n") + "\n";
}

function installSummary(result) {
  const { targets, bundledBinary, skills, stats, merge, opts } = result;
  const info = hookInfo(bundledBinary);
  const prefix = opts.dryRun ? "[dry-run] " : "";
  const stale = stats.stale.length > 0 ? ` / 清理 ${stats.stale.length}` : "";
  return (
    `${prefix}specrune-codex ${PKG.version}（scope=project）\n` +
    `  项目根: ${targets.projectRoot}\n` +
    `  状态文件: ${targets.statePath}\n` +
    `  CLI: global（${info.cliUsable ? info.cliPath : "PATH 回退"}）\n` +
    `  技能: ${skills ? `${skills.scope} ${skills.sharedRoot}` : "未安装（CLI 不可用或失败）"}\n` +
    `  specrune-goal: ${merge?.goal ?? "skipped"}（在 Codex /hooks 中审阅项目 Hook）\n` +
    `  hook 命令: ${info.command}\n` +
    `  新增 ${stats.created.length} / 更新 ${stats.updated.length} / 未变 ${stats.unchanged.length} / 保留 ${stats.skipped.length}${stale}\n` +
    `  hooks: ${merge ? merge.action : "unchanged"}\n`
  );
}

function uninstallSummary(result) {
  const { targets, skill, scrub, removed, kept, opts } = result;
  const prefix = opts.dryRun ? "[dry-run] " : "";
  const lines = [
    `${prefix}specrune-codex 卸载（scope=project）`,
    `  项目根: ${targets.projectRoot}`,
    `  技能: ${skill.record ? `${skill.record.scope} ${skill.record.sharedRoot}` : "未变更（CLI 不可用或失败）"}`,
    `  删除 ${removed.length} / 保留 ${kept.length}`,
    `  hooks: ${scrub ? scrub.action : "absent"}`,
    `  specrune-goal: ${scrub?.goal ?? (scrub?.action === "skipped" ? "skipped" : "absent")}`,
  ];
  if (opts.dryRun && result.extra?.binDirExists) {
    lines.push(`  [dry-run] 删除 ${result.extra.binDir}`);
  }
  for (const rel of removed) lines.push(`  - ${rel}`);
  return lines.join("\n") + "\n";
}

// 原宿主字段顺序保持不变。Goal 单独报告实际文件和 Hook，兼容旧版组件清单。
function statusPayload(targets, state, ctx, payload) {
  const bundledBinary = ctx.locateBinary ? ctx.locateBinary() : locateBundledBinary();
  const ownedPaths = ownedCliPaths(bundledBinary, state);

  // 二进制即使不在状态里（旧版状态、手工删过状态）也要单独报告：它决定 hook
  // 绝对路径是否还指向一个真实可执行文件。
  const binaryAbs = join(targets.root, ...bundledRel().split("/"));
  const binaryExisting = readTemplateExisting(binaryAbs, true);
  const binaryEntry = (state?.files ?? []).find((entry) => isBinaryRel(entry.path));
  let binaryState = "missing";
  if (binaryExisting !== null) {
    binaryState = !binaryEntry
      ? "present"
      : hashContent(binaryExisting) === binaryEntry.sha256
        ? "ok"
        : "modified";
  }
  const binary = { path: binaryAbs, present: binaryExisting !== null, state: binaryState };

  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = ctx.readIfExists(hooksAbs);
  let hooksCommand = null;
  if (hooksRaw !== null) {
    const parsed = parseHooksDoc(hooksRaw);
    if (!parsed.error) {
      outer: for (const groups of Object.values(parsed.doc.hooks ?? {})) {
        if (!Array.isArray(groups)) continue;
        for (const group of groups) {
          if (!Array.isArray(group?.hooks)) continue;
          for (const entry of group.hooks) {
            if (isOursCommand(entry, targets.root, ownedPaths)) {
              hooksCommand = entry.command;
              break outer;
            }
          }
        }
      }
    }
  }
  const hooks = {
    path: hooksAbs,
    present: hooksRaw !== null,
    hook: hooksRaw !== null && hooksHaveOurHook(hooksRaw, targets.root, ownedPaths),
    command: hooksCommand,
  };

  return {
    scope: "project",
    projectRoot: targets.projectRoot,
    root: payload.root,
    statePath: payload.statePath,
    installed: Boolean(payload.installed) || hooks.hook,
    protocol: payload.protocol,
    version: payload.version,
    cli: payload.cli,
    cliPath: state?.cliPath ?? null,
    files: payload.files,
    binary,
    hooks,
    skills: payload.skills,
    otherScope: payload.otherScope,
    goal: goalStatus(targets.projectRoot, ctx),
  };
}

function statusSummary(payload, targets, ctx) {
  const other = payload.otherScope || {
    scope: "global",
    root: null,
    installed: false,
    found: [],
  };
  const hooks = payload.hooks;
  const goal = payload.goal;
  const lines = [
    `scope: project`,
    `项目根: ${payload.projectRoot}`,
    `宿主根: ${payload.root}`,
    `状态文件: ${payload.statePath}`,
    `CLI: ${payload.cli ?? "unknown"}${payload.cliPath ? `（${payload.cliPath}）` : ""}`,
    `技能: ${core.skillsLabel(payload.skills)}`,
    `specrune-goal: ${goal.error ?? (goal.installed ? "已安装" : "未安装")}，PreToolUse ${goal.hook ? "已挂载" : "未挂载"}${goal.supported ? "" : "（当前平台暂无原生程序）"}`,
    `其它 scope: ${other.scope} ${other.root} — ${
      other.installed ? `已安装（${other.found.length} 个文件）` : "未安装"
    }`,
    `旧版宿主目录二进制: ${
      payload.binary.present
        ? `${payload.binary.path}（${payload.binary.state}）`
        : "缺失（新版不复制，hook 指向全局 CLI）"
    }`,
    `hook 命令: ${hooks.command ?? "未挂载"}`,
  ];
  if (!payload.installed) {
    const suffix = ctx.state === null && !ctx.stateError ? "（无状态文件）" : "";
    lines.push(`状态: 未安装${suffix}`);
    return lines.join("\n") + "\n";
  }
  lines.push(
    `状态: 已安装（specrune-codex ${payload.version ?? "-"}，protocol ${payload.protocol ?? "-"}）`,
  );
  for (const file of payload.files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state] || file.state;
    lines.push(`  ${file.path}: ${label}`);
  }
  lines.push(`  ${HOOKS_REL}: ${hooks.hook ? "已挂载" : "未挂载"}`);
  return lines.join("\n") + "\n";
}

// legacyAgentRels 报旧 CLI 写的下划线文件落位。它们与插件当前安装的连字符
// 文件同名（TOML 的 name 字段相同），两套都在会让 Codex 看到重复子代理定义。
//
// 命名不合 `specrune-<role>.toml` 约定的文件推导不出旧落位：跳过而不是原样
// 保留相对路径，否则刚装好的当前文件会被当成 legacy 误报。
function legacyAgentRels() {
  const out = [];
  for (const file of templateAgents()) {
    const match = /^specrune-([a-z0-9]+)\.toml$/.exec(basename(file.rel));
    if (match) out.push({ rel: `${AGENTS_REL}/specrune_${match[1]}.toml` });
  }
  return out;
}

function warnLegacyAgents(targets, warnings) {
  const found = [];
  for (const file of legacyAgentRels()) {
    if (existsSync(resolveWithin(targets.root, file.rel))) found.push(file.rel);
  }
  if (found.length > 0) {
    warnings.push(
      `检测到旧 CLI 写过的 Codex 子代理（${found.join(", ")}）；它们会与本次安装重复定义同名子代理。` +
        `请手工删除这些旧文件（保留内容已改过的）。`,
    );
  }
}

// 解析到的路径存在但读不到时，核心不会替你告警（它只按「解析结果为空」判断），
// 这里补上同一条可行动提示。
function legacyWarnings(targets, warnings, ctx) {
  const bundledBinary = ctx.bundledBinary ?? (ctx.locateBinary ? ctx.locateBinary() : "");
  if (bundledBinary && !binaryUsable(bundledBinary)) {
    warnings.push(missingBinaryWarning(bundledBinary));
  }
  warnLegacyAgents(targets, warnings);
}

// `<root>/specrune/` 整个目录归本工具：即便状态文件丢了、二进制被改过，
// 卸载语义也是清场。只删这一个目录，不碰宿主根下其它内容。
function uninstallExtra(targets, state, opts, ctx) {
  const binDir = join(targets.root, "specrune");
  const binDirExists = existsSync(binDir);
  if (binDirExists && !opts.dryRun) {
    rmSync(binDir, { recursive: true, force: true });
  }
  return { binDir, binDirExists };
}

const adapter = {
  name: "codex",
  displayName: "specrune-codex",
  command: "specrune-codex",
  packageName: "specrune-codex",
  version: PKG.version,
  protocol: PROTOCOL,
  coreVersion: REQUIRED_CORE_VERSION,
  moduleUrl: import.meta.url,
  usage: USAGE,
  rootLabel: "宿主根",
  defaultScope: "project",
  scopeHint: "Codex 只装项目级，global 会纠正为 project",
  resolveTargets,
  templateFiles,
  actualScope,
  detectOtherScope,
  otherScopeError,
  forceWarning,
  scopeCorrectionWarning,
  missingBinaryWarning,
  mergeOwnedConfig,
  scrubOwnedConfig,
  stateFields(result) {
    const info = hookInfo(result.bundledBinary);
    return { cli: "global", cliPath: info.cliPath };
  },
  installPlanLines,
  installSummary,
  uninstallExtra,
  uninstallSummary,
  statusPayload,
  statusSummary,
  legacyWarnings,
};

export const { install, uninstall, status, parse, main } = createInstaller(adapter);
export { adapter };

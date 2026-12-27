// 安装器共享核心：五个宿主安装器只保留 adapter 差异，通用编排集中在这里。
//
// 本文件的唯一出处是仓库的 npm/cli/lib/，两个消费者各自拿一份：父包按
// npm/cli/package.json 的 files 发布 lib/；五个插件包由 npm/stage.mjs 复制成
// `<插件包>/lib/installer-core.mjs`，插件从包内相对路径导入——插件不再依赖
// `specrune` 包，CLI 是机器上的全局共享二进制。只依赖 Node 标准库。
//
// adapter 契约（只有 name/version/protocol/resolveTargets/templateFiles 必填）：
//   name                  适配器短名（也用作 skills --adapter 的默认值）
//   version               宿主安装器包版本，写进状态文件与输出
//   protocol              后端钩子帧协议版本，写进状态文件
//   defaultScope          默认安装 scope，缺省 project；只支持单 scope 的适配器
//                         用 actualScope 纠正（codex → project，dsh → global）
//   resolveTargets(opts, ctx)           → { scope?, projectRoot?, root, statePath, ... }
//   templateFiles(binary, ctx)          → [{ rel, content, binary? }]（content 可为 Buffer）
//                                        调用前 ctx.targets 已解析；project scope 的文件
//                                        通常随仓库提交，adapter 不应写入本机绝对路径
//   actualScope(requested)              → "global" | "project" | { scope, correctedFrom }
//   requireProject(targets, ctx)        → 错误文案（null 表示通过）
//   detectOtherScope(targets, ctx)      → { scope, root, found, installed }
//   mergeOwnedConfig(targets, templates, opts, ctx)    混合所有权配置（settings/hooks/profile）
//   scrubOwnedConfig(targets, state, opts, ctx)        卸载时擦除混合配置；可返回 { removedRel }
//                                                      ctx.existedBeforeRemove 是文件删除前的路径集合
//   installExtra(targets, opts, ctx)    状态写入后的附加编排（如 DSH pnpm link）
//   uninstallExtra(targets, state, opts, ctx)
//   legacyWarnings(targets, warnings, ctx)
//   stateFields(result, ctx)            追加/覆盖状态字段（cliPath/home/profile）
//   statusExtra(targets, state, ctx, payload)    追加/覆盖 status payload 字段
//   statusPayload(targets, state, ctx, payload)  返回完整 status payload（控制字段顺序）
//   statusFiles(targets, state, ctx)            覆盖状态文件条目的读盘/越界处理
//   installPlanLines/installSummary/uninstallSummary/statusSummary  逐字控制输出
//   installDoneHint                     安装成功后「下一步」提示（如重启宿主）
//   skillsArgs(sub, targets, opts)      覆盖 skills 子命令参数（如 DSH --skills-dir）
//   isBinaryRel(rel)                    状态里某个相对路径是否二进制（读盘按字节哈希）
//   loadState(path)                     覆盖状态文件解析（如 DSH 的条目形状校验）
//   missingBinaryWarning/forceWarning/otherScopeError/scopeCorrectionWarning  覆盖默认告警
//   moduleUrl                           适配器模块 URL，locateBundledBinary 的查找起点
//   packageName                        安装器自身的 npm 包名；经 npx 运行时，提示里用它拼 npx <包名>
//   options                            额外 CLI 选项定义，如 [{ name: "--home", key: "home" }]
//
// 编排顺序：落盘文件 → 合并混合配置 → skills（install 失败退非 0；uninstall 仅告警）→
// 写状态 → installExtra（DSH 的 pnpm link 在状态写入之后）。
import { createHash } from "node:crypto";
import { spawnSync } from "node:child_process";
import {
  chmodSync,
  closeSync,
  existsSync,
  fsyncSync,
  mkdirSync,
  openSync,
  readFileSync,
  renameSync,
  rmdirSync,
  statSync,
  unlinkSync,
  writeSync,
} from "node:fs";
import { createRequire } from "node:module";
import { homedir } from "node:os";
import { basename, delimiter, dirname, isAbsolute, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

// 共享核心的 API 版本。适配器可声明 coreVersion；不匹配时直接报错，避免旧
// 插件在新核心上静默降级。
export const INSTALLER_CORE_VERSION = 1;

// 「不带子命令等价 install」在核心 fallback 与五个 adapter 的 usage 里都要出现。
// 措辞只留这一份：adapter 的 USAGE 用插值引用，改文案不会漏掉某几处
// （testing-guidelines §surface-wording 记过文案副本漂移）。
export const DEFAULT_COMMAND_NOTE =
  "不带子命令时等价 install，安装前会打印本次 scope 与目标目录。";

// 平台包名与 CLI 文件名不在本文件里定义：出处是 lib/platforms.cjs，四份宿主运行时
// （pi / opencode 的 .ts 扩展、DSH 的 locate.js 与面板）也对着同一张表走。它们各自
// 留一份极小镜像而不 import——仓库内 link 形态从源码目录加载，`lib/` 那时还不存在。
// 本文件不 import npm/cli/lib/launcher.js ——那是启动器，插件包不该带它；
// 漂移由 npm/stage.test.mjs 的逐项对账兜住（测试期失败，而不是运行时探不到）。
import { cliBinaryName, platformPackageName } from "./platforms.cjs";

export { cliBinaryName, platformPackageName };

const CORE_HERE = dirname(fileURLToPath(import.meta.url));

// contentHash 与 Go 侧 ComputeHash 同口径：先把 CRLF 归一成 LF 再哈希。
// 安装器用这个哈希判断「这份文件是不是旧模板」，
// 两边不归一化的话，Windows 上同一份逻辑内容会被判成「用户改过」。
export function contentHash(text) {
  return createHash("sha256").update(text.replace(/\r\n/g, "\n"), "utf8").digest("hex");
}

// rawHash 用于二进制：可执行文件没有「CRLF 归一」的语义，按原始字节记哈希，
// 复制前后逐字节相等才算未变。文本文件仍走 contentHash。
export function rawHash(bytes) {
  return createHash("sha256").update(bytes).digest("hex");
}

export function hashContent(content) {
  return Buffer.isBuffer(content) ? rawHash(content) : contentHash(content);
}

export function readIfExists(path) {
  try {
    return readFileSync(path, "utf8");
  } catch (err) {
    if (err && err.code === "ENOENT") return null;
    throw err;
  }
}

export function readTemplateExisting(path, binary) {
  try {
    return binary ? readFileSync(path) : readFileSync(path, "utf8");
  } catch (err) {
    if (err && err.code === "ENOENT") return null;
    throw err;
  }
}

export function resolveWithin(root, rel) {
  const rootAbs = resolve(root);
  const abs = resolve(rootAbs, rel);
  if (abs !== rootAbs && !abs.startsWith(rootAbs + sep)) {
    throw new Error(`状态文件里的路径越界：${rel}`);
  }
  return abs;
}

// atomicWriteFile 先写同目录临时文件、fsync，再 rename 覆盖目标。
// 同目录保证 rename 不跨卷；rename 的替换语义在 POSIX 与 Windows 上都成立，
// 崩溃最多留下一个临时文件，不会留下半截正文。
//
// Buffer 按字节写入并补可执行位：二进制不能走 utf8 编码参数（fd 写入的第三/四
// 个参数是 offset/length，不是编码），否则写出的不是原字节。
export function atomicWriteFile(path, content) {
  const binary = Buffer.isBuffer(content);
  mkdirSync(dirname(path), { recursive: true });
  const tmp = join(
    dirname(path),
    `.${basename(path)}.${process.pid}.${Math.random().toString(16).slice(2)}.tmp`,
  );
  let fd;
  try {
    fd = openSync(tmp, "w", binary ? 0o755 : 0o644);
    if (binary) writeSync(fd, content);
    else writeSync(fd, content, null, "utf8");
    fsyncSync(fd);
    closeSync(fd);
    fd = undefined;
    renameSync(tmp, path);
    if (binary && process.platform !== "win32") {
      // umask 可能剥掉执行位；rename 之后显式补一次（Windows 没有执行位语义）。
      try {
        chmodSync(path, 0o755);
      } catch {
        /* 文件系统不支持执行位 */
      }
    }
  } catch (err) {
    if (fd !== undefined) {
      try {
        closeSync(fd);
      } catch {
        /* 已关闭 */
      }
    }
    try {
      unlinkSync(tmp);
    } catch {
      /* 临时文件可能没建出来 */
    }
    throw err;
  }
}

// pruneEmptyDirs 从最深的目录往上删空目录，只到 root 为止（含 root）。
// 非空目录 rmdir 会失败，忽略即可——那说明那里还有用户自己的东西。
export function pruneEmptyDirs(root, rels) {
  const rootAbs = resolve(root);
  const dirs = new Set();
  for (const rel of rels) {
    let dir = dirname(resolveWithin(rootAbs, rel));
    while (dir === rootAbs || dir.startsWith(rootAbs + sep)) {
      dirs.add(dir);
      if (dir === rootAbs) break;
      dir = dirname(dir);
    }
  }
  for (const dir of [...dirs].sort((a, b) => b.length - a.length)) {
    try {
      rmdirSync(dir);
    } catch {
      /* 非空或已不存在 */
    }
  }
}

function findUpPlatformBinary(pkg, binName, startDir) {
  for (let dir = startDir; ; dir = dirname(dir)) {
    const bin = join(dir, "node_modules", pkg, "bin", binName);
    try {
      if (existsSync(bin)) return bin;
    } catch {
      /* 单个坏目录项继续向上，不让整条查找失败。 */
    }
    const parent = dirname(dir);
    if (parent === dir) return "";
  }
}

function binaryFromPackageJson(manifest, binName) {
  const bin = join(dirname(manifest), "bin", binName);
  try {
    return existsSync(bin) ? bin : "";
  } catch {
    return "";
  }
}

// 全局安装默认是嵌套布局：npm i -g 把平台包放进
// <prefix>/node_modules/specrune/node_modules/，不提升到 <prefix>/node_modules 同级。
// 以 specrune/package.json 为锚解析，嵌套与提升两种布局都能认。
function platformBinaryUnderRoot(root, pkg, binName) {
  if (!root || !pkg) return "";
  try {
    const req = createRequire(join(root, "specrune", "package.json"));
    return binaryFromPackageJson(req.resolve(`${pkg}/package.json`), binName);
  } catch {
    return "";
  }
}

function anchorDirectory(anchor) {
  if (!anchor) return CORE_HERE;
  if (anchor instanceof URL) return dirname(fileURLToPath(anchor));
  const text = String(anchor);
  if (text.startsWith("file:")) return dirname(fileURLToPath(text));
  return dirname(resolve(text));
}

// locateBundledBinary 解析本机平台的 specrune 二进制：
//   ① SPECRUNE_BIN —— 开发/测试覆盖；
//   ② 以 specrune 依赖为锚解析平台包（npm 在版本冲突时会把平台包塞进
//      node_modules/specrune/node_modules/，只从本包目录出发会漏掉）；
//   ③ 直接从自身依赖树解析（平台包被提升到与本包同级）；
//   ④ 沿 node_modules 向上 fs 查找（pnpm / 非标准安装布局）。
// 找不到返回空串：安装器仍会落盘插件，但注入空路径，运行时回退 PATH。
//
// anchor 默认是核心自身位置；适配器传入自己的 moduleUrl 可保持原查找起点。
export function locateBundledBinary(options = {}) {
  const anchor = options.anchor || import.meta.url;
  const fromEnv = (process.env["SPECRUNE_BIN"] || "").trim();
  if (fromEnv) return fromEnv;
  const pkg = platformPackageName(process.platform, process.arch);
  const binName = cliBinaryName(process.platform);
  const req = createRequire(anchor);

  try {
    const specruneRoot = dirname(req.resolve("specrune/package.json"));
    // paths 指向 specrune 包根：先查 specrune/node_modules，再沿祖先查提升后的平台包。
    const manifest = req.resolve(`${pkg}/package.json`, { paths: [specruneRoot] });
    const bin = binaryFromPackageJson(manifest, binName);
    if (bin) return bin;
  } catch {
    // specrune 依赖解析不到（或平台包没装），继续下一档。
  }

  try {
    const manifest = req.resolve(`${pkg}/package.json`);
    const bin = binaryFromPackageJson(manifest, binName);
    if (bin) return bin;
  } catch {
    // 解析不到就交给下面的 fs 兜底。
  }
  return findUpPlatformBinary(pkg, binName, anchorDirectory(anchor));
}

// 机器上那份共享 CLI
//
// 插件包不再自带二进制，安装期要找到（必要时装上）机器上唯一那份 specrune。
// 版本比较与占位符判定与 Go 侧同语义：core/internal/specrune/manifestprune.go
// 的 IsPlaceholderVersion（空串 / unknown / -dev 后缀）与 GO 的版本比较。

const PLACEHOLDER_VERSION_DEV_SUFFIX = "-dev";

// 逐字对齐 Go 的 IsPlaceholderVersion（core/internal/specrune/manifestprune.go）：
// 空串 / 恰好 "unknown"（大小写敏感）/ "-dev" 后缀。别顺手放宽——放宽会让
// git-describe 版本（v0.3.0-2-g4d09c2d）被判成占位符，于是永远不升级。
export function isPlaceholderVersion(version) {
  const text = String(version ?? "").trim();
  return text === "" || text === "unknown" || text.endsWith(PLACEHOLDER_VERSION_DEV_SUFFIX);
}

function versionSegments(version) {
  return String(version ?? "")
    .trim()
    .replace(/^v/i, "")
    .split(/[+-]/)[0]
    .split(".")
    .map((part) => (/^\d+$/.test(part) ? Number(part) : 0));
}

// compareVersions 只比较数字段（与 Go 侧 CompareVersions 同语义的面）：
// 返回 <0 / 0 / >0。预发布后缀不参与比较——插件与 CLI 同版本发布，同版本
// 就算满足，后缀差异交给 isPlaceholderVersion 单独拦。
export function compareVersions(left, right) {
  const a = versionSegments(left);
  const b = versionSegments(right);
  const length = Math.max(a.length, b.length);
  for (let index = 0; index < length; index += 1) {
    const diff = (a[index] || 0) - (b[index] || 0);
    if (diff !== 0) return diff;
  }
  return 0;
}

function isCmdPath(file) {
  return /\.(cmd|bat)$/i.test(String(file || ""));
}

// windowsCmdTarget 把交给 cmd.exe 的 .cmd/.bat 裸命令名换成 PATH 里的绝对路径。
//
// cmd /d /s /c 里被引号包住的裸命令名不会展开成解析后的路径：%0 保持字面量，
// 批处理里的 %~dp0 于是退化成当前工作目录。npm.cmd 靠 %~dp0 找自己的
// node_modules/npm，退化后就跑 <cwd>\node_modules\npm\bin 去并 MODULE_NOT_FOUND。
// 先解析成绝对路径再拼命令行，%~dp0 才是脚本所在目录。
function windowsCmdTarget(command, env, platform) {
  if (platform !== "win32" || !isCmdPath(command)) return command;
  if (isAbsolute(command) || /[\\/]/.test(command)) return command;
  const sep = platform === "win32" ? ";" : delimiter;
  for (const dir of String((env && (env.PATH || env.Path)) || "").split(sep)) {
    if (!dir) continue;
    const candidate = join(dir, command);
    try {
      if (existsSync(candidate)) return resolve(candidate);
    } catch {
      /* 权限/竞态，继续找 */
    }
  }
  return command;
}

// spawnCapture 是“只取输出”的 spawn：npm 与 CLI 探测都走它，Windows 上
// 对 .cmd/.bat 走 cmd /d /s /c（与 runInitCli 同一套参数）。
// options.stdio === "inherit" 时改成“只等结果”：npm i -g 的进度与权限报错要直接
// 落到用户的终端上，不捕获。
function spawnCapture(spawn, command, args, options = {}) {
  const env = options.env || process.env;
  const platform = options.platform || process.platform;
  const inherit = options.stdio === "inherit";
  const spawnOptions = {
    encoding: "utf8",
    timeout: options.timeout ?? 5000,
    windowsHide: true,
    env,
  };
  if (inherit) {
    delete spawnOptions.encoding;
    spawnOptions.stdio = "inherit";
  }
  try {
    if (platform === "win32" && isCmdPath(command)) {
      const line = [windowsCmdTarget(command, env, platform), ...args].map(quoteCmdArg).join(" ");
      return spawn(env.ComSpec || "cmd.exe", ["/d", "/s", "/c", `"${line}"`], {
        ...spawnOptions,
        windowsVerbatimArguments: true,
      });
    }
    return spawn(command, args, spawnOptions);
  } catch (error) {
    return { error, status: null, stdout: "", stderr: "" };
  }
}

function npmCommand(platform) {
  return platform === "win32" ? "npm.cmd" : "npm";
}

// npm root -g 给的是全局 node_modules 的绝对路径（Windows 实测
// C:\Users\<用户>\scoop\persist\nodejs\bin\node_modules），不必再拼 prefix。
// 探测失败就静默跳过：没有 npm 的机器上 CLI 只能靠 PATH 或 SPECRUNE_BIN。
function npmGlobalRoot({ env, platform, spawn }) {
  const result = spawnCapture(spawn, npmCommand(platform), ["root", "-g"], {
    env,
    platform,
    timeout: 5000,
  });
  if (!result || result.error || result.status !== 0) return "";
  // 取第一条像绝对路径的行，而不是最后一行：npm 版本/包装器会在 stdout 追加
  // 提示行，最后一行随时会被污染。
  for (const raw of String(result.stdout || "").split("\n")) {
    const line = raw.trim();
    if (line && isAbsolute(line)) return line;
  }
  return "";
}

// 缺省 DSH home 与 dsh 适配器一致：DSH_HOME → $HOME/.dsh。$HOME 优先从注入的
// env 取（测试与自定义布局要靠它隔离），只有都没有时才问 os.homedir()。
function dshHome({ env }) {
  const explicit = String(env.DSH_HOME || "").trim();
  if (explicit) return explicit;
  const home = String(env.HOME || env.USERPROFILE || "").trim();
  return join(home || homedir(), ".dsh");
}

function legacyDshCliPath({ env, platform }) {
  return join(dshHome({ env }), "specrune", "bin", cliBinaryName(platform));
}

// resolveGlobalCli 只做探测，不写盘、不装包；返回 { path, viaCmd, source } 或 null。
//   ① SPECRUNE_BIN            开发期覆盖，值可能是 .cmd
//   ② PATH 上的 specrune          PATHEXT 展开
//   ③ <npm root -g>/specrune-<os>-<arch>/bin/specrune[.exe]（提升布局）或
//      <npm root -g>/specrune/node_modules/<pkg>/bin/…（npm i -g 默认嵌套布局）
//       GUI 宿主不继承终端 PATH 时的确定性档
//   ④ <DSH_HOME>/specrune/bin/…   旧中立目录，迁移期不打断
// 与旧 locateBundledBinary 的差别：包名不再抄表，按命名规则现算（platforms.cjs）；
// 但未知 platform-arch（FreeBSD 自编等）仍直接跳过第三档——否则 join() 会把空包名吃掉，
// 变成 `<npm root>/bin/specrune` 这种碰巧存在的路径被误判成命中。
// 第三档会 spawn 一次 npm（实测 200-500ms）；运行时探测链
// 由宿主自己实现，不得每轮 hook 都拉一次 npm。
export function resolveGlobalCli(options = {}) {
  const env = options.env || process.env;
  const platform = options.platform || process.platform;
  const arch = options.arch || process.arch;
  const spawn = typeof options.spawnSync === "function" ? options.spawnSync : spawnSync;
  const exists = typeof options.exists === "function" ? options.exists : existsSync;
  const warn = typeof options.warn === "function" ? options.warn : () => {};

  // SPECRUNE_BIN 指错时不静默当"找到"：那样会拿一个坏路径去读版本，读不出就当
  // 占位符，于是既不升级也不告警。报出来，再继续找下一档。
  const fromEnv = String(env.SPECRUNE_BIN || "").trim();
  if (fromEnv) {
    if (exists(fromEnv)) return { path: fromEnv, viaCmd: isCmdPath(fromEnv), source: "env" };
    warn(`SPECRUNE_BIN 指向的路径不存在（${fromEnv}），已跳过。`);
  }

  const onPath = findCommandOnPath("specrune", { env, platform, exists });
  if (onPath) return { path: onPath, viaCmd: isCmdPath(onPath), source: "path" };

  const root = npmGlobalRoot({ env, platform, spawn });
  const pkg = platformPackageName(platform, arch);
  if (root && pkg) {
    const binName = cliBinaryName(platform);
    // 提升布局（<root>/<pkg>）与 npm i -g 默认的嵌套布局（<root>/specrune/node_modules/<pkg>）都认。
    const hoisted = join(root, pkg, "bin", binName);
    if (exists(hoisted)) return { path: hoisted, viaCmd: false, source: "npm-root" };
    const nested = platformBinaryUnderRoot(root, pkg, binName);
    if (nested && exists(nested)) return { path: nested, viaCmd: false, source: "npm-root" };
  }

  const legacy = legacyDshCliPath({ env, platform });
  if (legacy && exists(legacy)) return { path: legacy, viaCmd: false, source: "legacy" };

  return null;
}

// readCliVersion 跑一次 `<cli> --version`（Go 侧 version 命令原样打印版本号）。
// 读不出来返回空串，按占位符处理——不因为一次探测失败就去装包。
function readCliVersion(cli, ctx) {
  const spawn = typeof ctx.spawnSync === "function" ? ctx.spawnSync : spawnSync;
  const result = spawnCapture(spawn, cli.path, ["--version"], {
    env: ctx.env,
    platform: ctx.platform,
    // 非交互自动升级链路每次安装都会走这里；超时给 3s，别让一次探测把安装拖住
    // 十几秒（npm root -g 另有 5s）。
    timeout: 3000,
  });
  if (!result || result.error) return "";
  const lines = String(result.stdout || "")
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
  // 从末行倒序找第一条「整行就是版本号」的输出（Go 侧 `specrune version` 原样打印
  // 版本，但包装器可能追加提示行，所以不能只看第一行）。
  // 后缀形态（-rc.1 / -2-g4d09c2d）要保留下来：它决定 isPlaceholderVersion 的
  // 判定，剥掉就会把 git-describe 版本误当占位符。
  for (let index = lines.length - 1; index >= 0; index -= 1) {
    const match = /^v?(\d+\.\d+(?:\.\d+)*(?:[-+][0-9A-Za-z.-]+)?)$/.exec(lines[index]);
    if (match) return match[1];
  }
  return "";
}

const NPM_SPEC_VERSION = /^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?$/;

// 版本串会拼进 npm spec，Windows 上还要过一层 cmd 引号处理。ensureGlobalCli 是
// 导出 API，不能只信 adapter：`1.0;rm -rf /` 这类串在 compareVersions 里会被算成
// [1,0] 而提前 return，永远走不到安装分支，所以入口就校验一次。
function assertInstallableVersion(version) {
  if (!NPM_SPEC_VERSION.test(version)) {
    throw new Error(`插件版本号形如 x.y.z（收到 ${JSON.stringify(version)}），无法拼成 npm 包名。`);
  }
}

function installGlobalCli(version, ctx) {
  assertInstallableVersion(version);
  const spec = `specrune@${version}`;
  // 首次补装要下载几十 MB，被捕获的 stdio 让安装器在这期间一声不响，用户会以为
  // 挂死。先打一行，再等。
  ctx.stdout.write(`正在安装共享 CLI ${version}（npm i -g ${spec}）…\n`);
  const spawn = typeof ctx.spawnSync === "function" ? ctx.spawnSync : spawnSync;
  const result = spawnCapture(spawn, npmCommand(ctx.platform), ["install", "-g", spec], {
    env: ctx.env,
    platform: ctx.platform,
    timeout: 300000,
  });
  if (result && !result.error && result.status === 0) return;
  const stderr = String((result && result.stderr) || "").trim();
  const detail = stderr.split("\n").filter(Boolean).slice(-3).join("\n");
  const permission = /EACCES|EPERM/i.test(stderr);
  throw new Error(
    `安装共享 CLI 失败：npm i -g ${spec}\n` +
      (detail ? `${detail}\n` : "") +
      (permission
        ? "全局 npm 目录不可写，请在权限足够的终端里手动执行该命令后重跑安装器。"
        : "请手动执行该命令后重跑安装器。"),
  );
}

function missingCliMessage(version) {
  const command =
    isPlaceholderVersion(version) ? "" : `请先执行：npm i -g specrune@${version}\n`;
  return (
    `未找到可用的共享 CLI（PATH、npm 全局目录里都没有 specrune）。\n` +
    command +
    `或把已有的 specrune 加入 PATH，或设置 SPECRUNE_BIN 指向它。`
  );
}

// installAndReprobe 装完必须验版本再说"成功"：重探到某个路径只证明探测链
// 有东西，PATH / SPECRUNE_BIN 仍指向旧二进制时，不验版本就会打出假的"已安装"。
function installAndReprobe(required, options, ctx) {
  installGlobalCli(required, ctx);
  const retried = resolveGlobalCli(options);
  if (!retried) throw new Error(missingCliMessage(required));
  const installed = readCliVersion(retried, ctx);
  if (!isPlaceholderVersion(installed) && compareVersions(installed, required) < 0) {
    ctx.warn(
      `已装到 ${required}，但 ${retried.path} 指向的仍是 ${installed}（${retried.source}）；` +
        `请调整 PATH 或 SPECRUNE_BIN，否则继续用旧版本。`,
    );
  } else {
    ctx.stdout.write(`已安装共享 CLI ${required} → ${retried.path}\n`);
  }
  return retried;
}

function staleCliWarning(required, found, current, ctx) {
  if (ctx.dryRun) {
    ctx.warn(
      `共享 CLI ${found.path} 的版本 ${current} 低于本插件要求的 ${required}；` +
        `--dry-run 不自动升级，继续使用现有版本。`,
    );
    return;
  }
  const why = ctx.env.CI ? "当前是 CI 环境" : "当前不是交互环境";
  ctx.warn(
    `共享 CLI ${found.path} 的版本 ${current} 低于本插件要求的 ${required}；` +
      `${why}，不自动升级，继续使用现有版本。`,
  );
}

// ensureGlobalCli 在安装期保证机器上有一份够新的 CLI：
//   找到且够新                 → 直接用
//   找到但过旧：交互且非 dry-run → 装插件同版本后重探并验版本；否则警告并用旧的
//   找不到：交互且非 dry-run     → 装后重探，仍没有就失败；否则输出手打命令并失败
// 过旧不失败的那一格是必须的：自动升级是 detached spawn（必然非 TTY），那条
// 链路上 CLI 明明存在，失败会把项目安装搞挂。占位版本（-dev / unknown / 空串）
// 既不比较也不补装——那套版本号不存在于 npm 上，装了只会污染环境。
// CI=1 即使带伪终端也算非交互：那里装全局包会联网写 prefix，权限不足就把 CI 打红。
export function ensureGlobalCli(requiredVersion, ctx) {
  const required = String(requiredVersion || "").trim();
  // ctx 由宿主各适配器提供，字段缺省时不能直接读 `.CI` / `.warn`：这是导出 API，
  // 裸调用（排障脚本、测试）不该抛 TypeError。
  const env = ctx.env || process.env;
  const options = {
    env,
    platform: ctx.platform,
    arch: ctx.arch,
    exists: ctx.exists,
    spawnSync: ctx.spawnSync,
    warn: (message) => (typeof ctx.warn === "function" ? ctx.warn(message) : undefined),
  };
  const known = !isPlaceholderVersion(required);
  if (known) assertInstallableVersion(required);
  const interactive = Boolean(ctx.stdout && ctx.stdout.isTTY) && !env.CI;
  const canInstall = known && !ctx.dryRun && interactive;
  const found = resolveGlobalCli(options);
  const planLine = () => ctx.stdout.write(`[dry-run] 将执行 npm i -g specrune@${required}\n`);

  if (found) {
    const current = readCliVersion(found, ctx);
    if (!known || isPlaceholderVersion(current) || compareVersions(current, required) >= 0) {
      return found;
    }
    if (!canInstall) {
      if (ctx.dryRun) planLine();
      staleCliWarning(required, found, current, ctx);
      return found;
    }
    return installAndReprobe(required, options, ctx);
  }

  // 占位版本连"将会装什么"都不该报：那个版本号不存在于 npm 上。
  if (ctx.dryRun && known) planLine();
  if (!canInstall) throw new Error(missingCliMessage(required));
  return installAndReprobe(required, options, ctx);
}

// npx 运行识别 ----------------------------------------------------------------
//
// npx 把包装进 <npm cache>/_npx/<hash>/node_modules，并把那份 node_modules/.bin
// 前置进 PATH；命令结束后那份副本只是缓存，随时会被清。钩子按 PATH 找 specrune，
// 一份只存在于 _npx 缓存里的 CLI 对它等于不存在——所以 specrune 经 npx 运行时由
// 启动器用 ensureGlobalPackage 落成全局安装。宿主安装器不落全局：它只在装、卸、
// 查状态时用到，每次经 npx <包名> 现取（selfCommand）。
//
// 三个信号任一命中即 npx 运行：两个 env 的名字随 npm 大版本变过，路径段跨版本
// 稳定——与 Go 侧 IsNpxTempPath 同一判据（core/internal/specrune/installchannel.go）。
export function isNpxRun({ env, moduleUrl } = {}) {
  const source = env || process.env;
  if (String(source.npm_lifecycle_event || "").trim() === "npx") return true;
  if (String(source.npm_command || "").trim() === "exec") return true;
  if (!moduleUrl) return false;
  let file = String(moduleUrl);
  if (/^file:/i.test(file)) {
    try {
      file = fileURLToPath(file);
    } catch {
      return false;
    }
  }
  return hasPathSegment(file, "_npx");
}

function hasPathSegment(file, segment) {
  return String(file || "")
    .split(/[\\/]+/)
    .some((part) => part.toLowerCase() === segment);
}

function readPackageVersion(dir) {
  try {
    const manifest = JSON.parse(readFileSync(join(dir, "package.json"), "utf8"));
    return String((manifest && manifest.version) || "");
  } catch {
    return "";
  }
}

// ensureGlobalPackage 是 npx 运行的收尾：把本次用的包落成稳定的 npm 全局安装。
// 调用方只有启动器（npm/cli/lib/launcher.js），落的是 specrune CLI；宿主安装器不走这里。
//   present    机器上已有不旧于本次版本的副本（版本读不出按已存在：宁可不升，不重复装）
//   installed  交互终端里当场 npm i -g <name>@<version>，装完复探到
//   hinted     非交互 / CI / dry-run：只给手打命令（req:npm/npm-distribution#anti-patterns）
//   failed     npm 非零退出，或装完仍找不到
//   skipped    版本是占位符或拼不成 npm spec：npm 上不存在那个版本
// 只写 ctx.stderr 的进度行、返回提示文案；不抛错、不改调用方退出码——这是主命令
// 之外的附加动作，不能把已完成的安装拖成失败，也不能污染 `--json` 的 stdout。
// probeVersion：PATH 上那份的 --version 可读时才传（CLI）；宿主安装器的 shim 在
// 支持 --version 之前不能拿它探测——未知旗标会被当成 install 执行。
// binEnv：环境变量名（启动器传 "SPECRUNE_BIN"）：它指向的那份就是「就要这一份」，
// 存在即认（不比版本、不探测、不装），排在 PATH 之前；不存在则照常往下找
// （安装器自己的 ensureSharedCli 会告警）。
export function ensureGlobalPackage({ name, version, bin, probeVersion = false, binEnv }, ctx = {}) {
  const want = String(version || "").trim();
  const command = bin || name;
  const manual = `npm i -g ${name}@${want}`;
  // 0.0.0 系是仓库模板与 Taskfile 本地试打包（`--tag v0.0.0-test`）的版本，npm 上没有它。
  if (/^0\.0\.0(?:-|$)/.test(want) || isPlaceholderVersion(want) || !NPM_SPEC_VERSION.test(want)) {
    return {
      status: "skipped",
      message:
        `本次运行的 ${name} 是开发版本（${want || "空"}），npm 上没有它，不自动落全局；` +
        `要长期使用请手动 npm i -g ${name}。`,
    };
  }
  const env = ctx.env || process.env;
  const platform = ctx.platform || process.platform;
  const spawn = typeof ctx.spawnSync === "function" ? ctx.spawnSync : spawnSync;
  const exists = typeof ctx.exists === "function" ? ctx.exists : existsSync;
  const skipNpx = (dir) => hasPathSegment(dir, "_npx");
  const fromEnv = binEnv ? String(env[binEnv] || "").trim() : "";

  // 稳定副本只认三处：SPECRUNE_BIN 指的那份、PATH 上不在 _npx 里的条目、npm 全局目录下的同名包。
  const find = () => {
    if (fromEnv && exists(fromEnv)) {
      return { path: fromEnv, source: "env", version: "" };
    }
    const onPath = findCommandOnPath(command, { env, platform, exists, skipDir: skipNpx });
    if (onPath) {
      return {
        path: onPath,
        source: "path",
        version: probeVersion ? readCliVersion({ path: onPath }, ctx) : "",
      };
    }
    const root = npmGlobalRoot({ env, platform, spawn });
    const dir = root ? join(root, name) : "";
    if (dir && exists(join(dir, "package.json"))) {
      return { path: dir, source: "npm-root", version: readPackageVersion(dir) };
    }
    return null;
  };
  const upToDate = (found) =>
    !found.version ||
    isPlaceholderVersion(found.version) ||
    compareVersions(found.version, want) >= 0;

  const found = find();
  if (found && upToDate(found)) return { status: "present", path: found.path, message: "" };
  const interactive = Boolean(ctx.stdout && ctx.stdout.isTTY) && !env.CI;
  if (ctx.dryRun || !interactive) {
    const where = found
      ? `机器上的 ${command} 是 ${found.version || "未知版本"}（${found.source === "npm-root" ? "npm 全局目录" : "PATH"}），旧于本次运行的 ${want}`
      : `${command} 未进 PATH`;
    return { status: "hinted", message: `本次经 npx 运行，${where}；要长期使用请执行：${manual}` };
  }

  if (ctx.stderr && typeof ctx.stderr.write === "function") {
    ctx.stderr.write(`正在安装 ${name}@${want} 到 npm 全局（${manual}）…\n`);
  }
  const result = spawnCapture(spawn, npmCommand(platform), ["install", "-g", `${name}@${want}`], {
    env,
    platform,
    timeout: 300000,
  });
  if (!result || result.error || result.status !== 0) {
    const stderr = String((result && result.stderr) || "").trim();
    const detail = stderr.split("\n").filter(Boolean).slice(-3).join("\n");
    const permission = /EACCES|EPERM/i.test(stderr);
    return {
      status: "failed",
      message:
        `${manual} 失败。\n` +
        (detail ? `${detail}\n` : "") +
        (permission
          ? "全局 npm 目录不可写，请在权限足够的终端里手动执行该命令。"
          : "请手动执行该命令。"),
    };
  }
  const after = find();
  if (!after) {
    return {
      status: "failed",
      message: `已执行 ${manual}，但仍找不到 ${command}；请确认 npm 全局 bin 目录在 PATH 里。`,
    };
  }
  if (!upToDate(after)) {
    return {
      status: "installed",
      path: after.path,
      message: `已执行 ${manual}，但 PATH 上的 ${command} 仍是 ${after.version}；请调整 PATH 顺序。`,
    };
  }
  const message =
    after.source === "npm-root"
      ? `已全局安装 ${name}@${want} 到 ${after.path}；npm 全局 bin 目录不在 PATH 里，加进 PATH 后运行 ${command}。`
      : `已全局安装 ${name}@${want}，之后可直接运行 ${command}。`;
  return { status: "installed", path: after.path, message };
}

export class UsageError extends Error {}

function failUsage(message) {
  throw new UsageError(message);
}

function commandName(adapter) {
  return adapter.command || `specrune-${adapter.name}`;
}

// 经 npx 运行时用户没有 specrune-<host> 这个命令，提示里只能给 npx 形式。
// pinVersion：重跑类提示钉本次运行的版本（必须还是这份代码）；事后的 status /
// uninstall 不钉。
function selfCommand(adapter, ctx, { pinVersion = false } = {}) {
  if (adapter.packageName && isNpxRun({ env: ctx.env, moduleUrl: adapter.moduleUrl })) {
    return ["npx", adapter.packageName + (pinVersion ? "@" + adapter.version : "")];
  }
  return [commandName(adapter)];
}

// 经 npx 运行的安装器成功后不再把自己落成全局安装：这份副本只是 npx 缓存，事后的
// status / uninstall 要再经 npx 取一次，所以成功后在 stderr 末尾留一行。只写 stderr，
// stdout 留给安装结果；失败或非 npx 运行都不提示。
function hintNpxFollowUp(adapter, ctx) {
  const command = selfCommand(adapter, ctx);
  if (command[0] !== "npx") return;
  ctx.stderr.write(`安装器经 npx 取用，未装进 npm 全局；之后：${command.join(" ")} status | uninstall\n`);
}

function displayName(adapter) {
  return adapter.displayName || commandName(adapter);
}

function rootLabel(adapter) {
  return adapter.rootLabel || "配置根";
}

function adapterOptions(adapter) {
  return Array.isArray(adapter.options) ? adapter.options : [];
}

// TRACKER_FLAGS 是 init 的追踪旗标（形态与 init 逐字同名）。
//
// 为什么放在共享核心而不是 adapter.options：adapter.options 是**宿主私有**旗标的
// 位置（dsh 的 --home / --profile），而这六个跨五个适配器同义。放在共享核心
// 才能守住一条纪律：**安装器只透传，解析与落盘都在 init**（--developer 已有的先例）。
const TRACKER_FLAGS = [
  { name: "--tracker", key: "tracker" },
  { name: "--tracker-type", key: "trackerType" },
  { name: "--tracker-owner", key: "trackerOwner" },
  { name: "--tracker-project", key: "trackerProject" },
  { name: "--tracker-token-env", key: "trackerTokenEnv" },
  { name: "--tracker-base-url", key: "trackerBaseUrl" },
];

const TRACKER_MODES = ["local", "online"];

// trackerInitArgs 把已解析的追踪旗标拼成 init 参数（不含 init/--dir/--developer）。
// 不传任何追踪旗标时返回空数组——**参数数组必须逐字不变**，
// 否则既有用例（installer-core.test.mjs 与各插件 install.test.mjs）全红。
function trackerInitArgs(opts) {
  const args = [];
  for (const def of TRACKER_FLAGS) {
    const value = opts[def.key];
    if (value !== undefined && value !== null && value !== "") {
      args.push(def.name, String(value));
    }
  }
  return args;
}

// validateTrackerOptions 在写盘前把明显的用法错误挡下（退出码 2，且不调用 init）。
//
// 只做形态校验：`--tracker` 值域、online 时三件套齐不齐。平台/owner 的语义合法性
// 仍归 init 的 tracker.Config.Validate()——两处都改会多一个漂移面。
function validateTrackerOptions(opts) {
  // 与 init 同一判据：Go 侧 strings.ToLower(strings.TrimSpace(...))。安装器比语义权威
  // 更严会让同一组旗标在两条入口上一次成功、一次退出 2。
  const mode = String(opts.tracker || "")
    .trim()
    .toLowerCase();
  if (mode !== "" && !TRACKER_MODES.includes(mode)) {
    failUsage(`--tracker 取值无效：${mode}（可选 local / online）`);
  }
  const platformField = (name, key) => {
    if (String(opts[key] || "").trim() === "") {
      failUsage(`追踪配置缺少 ${name}（online 需要 --tracker-type / --tracker-owner / --tracker-project）`);
    }
  };
  // 只给了平台字段没给 --tracker 时，init 会按 online 推断，安装器不等它报错。
  // token-env / base-url 也算平台字段：单给它们同样隐含 online，不在这里拦下，init 会
  // 因缺三件套报错、安装器只剩退出码 1，与「形态错就是 2」的分工矛盾。
  const wantsOnline =
    mode === "online" ||
    (mode === "" &&
      [
        opts.trackerType,
        opts.trackerOwner,
        opts.trackerProject,
        opts.trackerTokenEnv,
        opts.trackerBaseUrl,
      ].some((v) => String(v || "").trim() !== ""));
  if (!wantsOnline) return;
  platformField("--tracker-type", "trackerType");
  platformField("--tracker-owner", "trackerOwner");
  platformField("--tracker-project", "trackerProject");
}

function commandUsage(adapter) {
  if (adapter.usage) return adapter.usage;
  const name = commandName(adapter);
  const extra = adapterOptions(adapter)
    .map((def) => (def.takesValue === false ? ` [${def.name}]` : ` [${def.name} <值>]`))
    .join("");
  return `${name} — SpecRune ${adapter.name} 安装器

用法:
  ${name} install   [-g | --scope global|project] [--dir <路径>] [--developer <名字>]${extra} [--dry-run] [--force]
  ${name} uninstall [-g | --scope global|project] [--dir <路径>]${extra} [--dry-run] [--force]
  ${name} status    [-g | --scope global|project] [--dir <路径>]${extra} [--json]
  ${name} --version

选项:
  -g                      等价 --scope global；不能与 --scope 同时出现
  --scope global|project  安装范围，默认 ${adapter.defaultScope || "project"}
  --dir <路径>            项目根或宿主根（project 默认自动识别项目根）
  --developer <名字>      project 自动初始化 .specrune/ 时传给 specrune init
  --tracker <模式>        local / online；online 时把任务正文放远端 issue
  --tracker-type <类型>   github / gitlab / azure-devops（online 必填）
  --tracker-owner <owner> GitHub owner / GitLab group / Azure organization
  --tracker-project <名>  GitHub repo / GitLab project / Azure project
  --tracker-token-env <V> 读 token 的 env 变量名（缺省按平台）
  --tracker-base-url <URL> 自托管实例的 API base（缺省按平台）
  --dry-run               只打印计划，不写盘、不改状态文件、不自动 init
  --force                 覆盖已修改的目标文件（覆盖前备份为 .bak），并忽略另一 scope 的安装检测
  --json                  status 以机器可读 JSON 输出
  -h, --help              显示本帮助

${DEFAULT_COMMAND_NOTE}
不属于上面任何子命令、也不带 -h/--help 的调用同样按 install 执行。

project 安装缺 .specrune/workflow.md 时，安装器先运行 specrune init --dir <项目根>；
初始化失败则不写宿主文件。不带 scope 时沿用已安装的 project，否则沿用已安装的
global，两处都没有才按 project 新建。

退出码: 0 成功，1 运行失败，2 用法错误。
`;
}

function scopeError(adapter, value) {
  const hint = adapter.scopeHint ? `；${adapter.scopeHint}` : "";
  return `--scope 取值无效：${value}（可选 global / project${hint}）`;
}

function parseArgs(adapter, argv) {
  const opts = {
    command: "",
    scope: adapter.defaultScope || "project",
    scopeExplicit: false,
    dir: "",
    dirExplicit: false,
    developer: "",
    tracker: "",
    trackerType: "",
    trackerOwner: "",
    trackerProject: "",
    trackerTokenEnv: "",
    trackerBaseUrl: "",
    dryRun: false,
    force: false,
    json: false,
    help: false,
    // defaultCommand 标记「子命令是补出来的 install」。只有它才打印
    // 「按 install 执行」的计划行；显式 install 不打印，避免重复噪音。
    defaultCommand: false,
  };
  const extraByName = new Map(TRACKER_FLAGS.map((def) => [def.name, def]));
  const extras = new Map();
  for (const def of adapterOptions(adapter)) {
    if (
      !def ||
      typeof def.name !== "string" ||
      !def.name.startsWith("--") ||
      typeof def.key !== "string" ||
      def.key === ""
    ) {
      throw new Error(`adapter.options 配置无效：${JSON.stringify(def)}`);
    }
    // 宿主私有旗标不能覆盖共享追踪旗标：同名即错，否则「谁生效」随代码顺序漂。
    if (extraByName.has(def.name)) {
      throw new Error(`adapter.options 不能重定义共享旗标 ${def.name}`);
    }
    extras.set(def.name, def);
    opts[def.key] = def.default;
  }
  for (const def of TRACKER_FLAGS) extras.set(def.name, def);

  // 不带子命令等价 install：`npm i -g <包> && <命令>` 一条链装完，不用记第二条命令。
  // 以选项开头的调用（`<命令> --dry-run`）同样补 install；help 三个入口保持原义。
  let args = argv;
  if (args.length === 0) {
    args = ["install"];
    opts.defaultCommand = true;
  } else if (args[0].startsWith("-") && args[0] !== "-h" && args[0] !== "--help") {
    args = ["install", ...args];
    opts.defaultCommand = true;
  }
  const [command, ...rest] = args;
  if (command === "help" || command === "-h" || command === "--help") {
    opts.help = true;
    return opts;
  }
  if (!["install", "uninstall", "status"].includes(command)) {
    failUsage(`未知子命令：${command}`);
  }
  opts.command = command;

  let sawShortGlobal = false;
  let sawScopeFlag = false;
  for (let i = 0; i < rest.length; i += 1) {
    const arg = rest[i];
    if (arg === "--dry-run") {
      opts.dryRun = true;
    } else if (arg === "--force") {
      opts.force = true;
    } else if (arg === "--json") {
      opts.json = true;
    } else if (arg === "-h" || arg === "--help") {
      opts.help = true;
    } else if (arg === "-g") {
      if (sawScopeFlag) failUsage("-g 与 --scope 不能同时使用");
      sawShortGlobal = true;
      opts.scope = "global";
      opts.scopeExplicit = true;
    } else if (arg === "--scope" || arg === "--dir" || arg === "--developer") {
      if (arg === "--dir" && adapter.allowDir === false) failUsage(`未知参数：${arg}`);
      if (arg === "--scope" && sawShortGlobal) failUsage("-g 与 --scope 不能同时使用");
      const value = rest[i + 1];
      if (value === undefined || value.startsWith("-")) {
        failUsage(`${arg} 需要一个值`);
      }
      i += 1;
      if (arg === "--scope") {
        if (value !== "global" && value !== "project") {
          failUsage(scopeError(adapter, value));
        }
        sawScopeFlag = true;
        opts.scope = value;
        opts.scopeExplicit = true;
      } else if (arg === "--dir") {
        opts.dir = value;
        opts.dirExplicit = true;
      } else {
        opts.developer = value;
      }
    } else if (arg.startsWith("--scope=")) {
      if (sawShortGlobal) failUsage("-g 与 --scope 不能同时使用");
      const value = arg.slice("--scope=".length);
      if (value !== "global" && value !== "project") {
        failUsage(scopeError(adapter, value));
      }
      sawScopeFlag = true;
      opts.scope = value;
      opts.scopeExplicit = true;
    } else if (arg.startsWith("--dir=")) {
      if (adapter.allowDir === false) failUsage(`未知参数：--dir`);
      const value = arg.slice("--dir=".length);
      if (value === "") failUsage("--dir 需要一个值");
      opts.dir = value;
      opts.dirExplicit = true;
    } else if (arg.startsWith("--developer=")) {
      const value = arg.slice("--developer=".length);
      if (value === "") failUsage("--developer 需要一个值");
      opts.developer = value;
    } else if (extras.has(arg)) {
      const def = extras.get(arg);
      if (def.takesValue === false) {
        opts[def.key] = true;
      } else {
        const value = rest[i + 1];
        if (value === undefined || value === "" || value.startsWith("-")) {
          failUsage(`${arg} 需要一个值`);
        }
        i += 1;
        opts[def.key] = value;
      }
    } else if (arg.startsWith("--") && extras.has(arg.split("=")[0])) {
      const def = extras.get(arg.split("=")[0]);
      const value = arg.slice(def.name.length + 1);
      if (value === "") failUsage(`${def.name} 需要一个值`);
      opts[def.key] = value;
    } else {
      failUsage(`未知参数：${arg}`);
    }
  }

  if (opts.help) return opts;

  validateTrackerOptions(opts);

  // 追踪旗标只在会初始化项目核心的运行里才有落点。两类情况必须报错而不是静默接受：
  // 显式 --scope global（用户就是要装宿主，不碰项目），以及根本不支持 project 的适配器
  // （dsh，裸跑 install 就是 global）。**不能**按「scope 是 global」一刀切：裸跑 install
  // 时 scope 先按 defaultScope 预置，真实落点要等 detectMode 才知道。
  if (
    trackerInitArgs(opts).length > 0 &&
    opts.scope === "global" &&
    (opts.scopeExplicit || !scopeSupported(adapter, "project"))
  ) {
    failUsage(
      "追踪旗标只在 project 安装（自动初始化 .specrune/）时生效；global 安装不碰项目核心。先跑项目级 install，或直接运行 specrune init --tracker …",
    );
  }
  // 只有 install 会初始化项目核心；status / uninstall 带上追踪旗标只能是误用，
  // 静默忽略会让人以为那一步改了配置。
  if (trackerInitArgs(opts).length > 0 && opts.command !== "install") {
    failUsage(`追踪旗标只对 install 生效，${opts.command} 不初始化项目核心`);
  }
  if (opts.command === "status") {
    if (opts.dryRun) failUsage("status 不支持 --dry-run");
    if (opts.force) failUsage("status 不支持 --force");
  } else if (opts.json) {
    failUsage(`${opts.command} 不支持 --json`);
  }
  return opts;
}

export function loadState(path) {
  const raw = readIfExists(path);
  if (raw === null) return { state: null, error: null };
  try {
    const state = JSON.parse(raw);
    if (!state || typeof state !== "object" || !Array.isArray(state.files)) {
      return { state: null, error: `${path} 不是有效的安装状态（缺 files 数组）` };
    }
    return { state, error: null };
  } catch (err) {
    return { state: null, error: `${path} 不是合法 JSON: ${err.message}` };
  }
}

function loadStateFor(adapter, path) {
  if (typeof adapter.loadState === "function") return adapter.loadState(path);
  return loadState(path);
}

function pushOptionalWarning(ctx, message) {
  if (typeof message === "string" && message !== "") ctx.warnings.push(message);
}

function pruneStateDirs(targets) {
  if (targets.scope !== "project" || !targets.projectRoot) return;
  const stateDir = join(targets.projectRoot, ".specrune", ".state");
  try {
    rmdirSync(join(stateDir, "plugins"));
  } catch {
    /* 非空或已不存在 */
  }
  try {
    rmdirSync(stateDir);
  } catch {
    /* 非空或已不存在 */
  }
}

// findProjectRoot 从 start 向上找到最近的 .specrune/ 目录。detectProjectRoot
// 用它决定 project scope 的落点；互斥检测也会用它推断「另一 scope」的位置。
export function findProjectRoot(start) {
  const origin = resolve(start);
  let dir = origin;
  for (;;) {
    if (existsSync(join(dir, ".specrune"))) return dir;
    const parent = dirname(dir);
    if (parent === dir) return origin;
    dir = parent;
  }
}

function gitToplevel(start, ctx) {
  let result;
  try {
    result = spawnSync("git", ["rev-parse", "--show-toplevel"], {
      cwd: start,
      encoding: "utf8",
      windowsHide: true,
      env: ctx.env || process.env,
    });
  } catch {
    return "";
  }
  if (!result || result.error || result.status !== 0) return "";
  const text = String(result.stdout || "").trim();
  if (!text) return "";
  try {
    return statSync(text).isDirectory() ? resolve(text) : "";
  } catch {
    return "";
  }
}

// detectProjectRoot 决定 project scope 的落点，顺序固定：
// 显式 --dir → 最近的 .specrune/ 祖先 → git worktree 根 → 起始目录。
// 不使用 SPECRUNE_REPO，避免“在 A 执行、写到 B 项目”的隐式行为。
export function detectProjectRoot(start, opts = {}, ctx = {}) {
  if (opts.dirExplicit && opts.dir) return resolve(opts.dir);
  const origin = resolve(start || process.cwd());
  const found = findProjectRoot(origin);
  if (existsSync(join(found, ".specrune"))) return found;
  const gitRoot = gitToplevel(origin, ctx);
  if (gitRoot) return gitRoot;
  return origin;
}

function scopeSupported(adapter, scope) {
  try {
    return resolveActualScope(adapter, scope).scope === scope;
  } catch {
    return true;
  }
}

function probeInstall(adapter, scope, probeOpts, ctx) {
  if (!scopeSupported(adapter, scope)) {
    return { scope, supported: false, installed: false, root: null, statePath: null };
  }
  const probeCtx = {
    ...ctx,
    command: "status",
    dryRun: false,
    state: null,
    warnings: [],
    warn() {},
  };
  let targets;
  try {
    targets = adapter.resolveTargets(
      { ...probeOpts, command: "status", scope },
      probeCtx,
    );
  } catch {
    return { scope, supported: true, installed: false, root: null, statePath: null };
  }
  if (!targets || !targets.root || !targets.statePath) {
    return { scope, supported: true, installed: false, root: null, statePath: null };
  }
  return {
    scope,
    supported: true,
    installed: existsSync(targets.statePath),
    root: targets.root,
    statePath: targets.statePath,
    dir: probeOpts.dir || "",
  };
}

// global 落点探测：--dir 在 global 下是宿主根覆盖（测试与隔离安装都靠它），
// 没有显式 --dir 时用适配器的默认全局位置。两者都查，避免“装了 global 但
// 因为当前目录没有状态文件而误判成全新 project 安装”。
function probeGlobalInstall(adapter, opts, ctx) {
  const candidates = [];
  if (opts.dirExplicit && opts.dir && adapter.allowDir !== false) {
    candidates.push(resolve(opts.dir));
  }
  candidates.push("");
  const seen = new Set();
  for (const dir of candidates) {
    const key = dir === "" ? "<default>" : dir;
    if (seen.has(key)) continue;
    seen.add(key);
    const result = probeInstall(adapter, "global", { ...opts, dir, dirExplicit: dir !== "" }, ctx);
    if (result.installed) return result;
    if (dir === "" && result.supported) return result;
  }
  return { scope: "global", supported: scopeSupported(adapter, "global"), installed: false, root: null };
}

// resolveAutoMode 只在用户没给 -g / --scope 时运行：
//   install: project 已装 → project；否则 global 已装 → global；否则 project。
//   status/uninstall: 两处都装 → 冲突；否则优先 project，其次 global。
function resolveAutoMode(adapter, opts, ctx, command) {
  const projectRoot = detectProjectRoot(ctx.cwd || process.cwd(), opts, ctx);
  const project = probeInstall(
    adapter,
    "project",
    { ...opts, dir: projectRoot, dirExplicit: true },
    ctx,
  );
  const global = probeGlobalInstall(adapter, opts, ctx);
  const preferred = adapter.defaultScope || "project";
  const fallback = scopeSupported(adapter, preferred)
    ? preferred
    : project.supported
      ? "project"
      : "global";

  if (command === "install") {
    if (project.installed) return { scope: "project", projectRoot, inherited: "" };
    if (global.installed) return { scope: "global", projectRoot, inherited: "global", global };
    return { scope: fallback, projectRoot, inherited: "" };
  }
  if (project.installed && global.installed) {
    return { conflict: true, project, global, projectRoot };
  }
  if (project.installed) return { scope: "project", projectRoot, inherited: "" };
  if (global.installed) return { scope: "global", projectRoot, inherited: "global", global };
  return { scope: fallback, projectRoot, inherited: "" };
}

function autoConflictError(adapter, mode, ctx) {
  const name = commandName(adapter);
  const self = selfCommand(adapter, ctx).join(" ");
  const globalDir =
    adapter.allowDir === false || !mode.global.root ? "" : ` --dir ${shellArg(mode.global.root)}`;
  return (
    `${name}: 检测到 project 与 global 两处都有安装，本次不会自动删除任何一处。\n` +
    `请先清理其中一处后重试：\n` +
    `  ${self} uninstall --scope project --dir ${shellArg(mode.projectRoot)}\n` +
    `  ${self} uninstall --scope global${globalDir}\n` +
    `或显式指定 --scope global|project。\n`
  );
}

function findCommandOnPath(name, ctx) {
  const env = ctx.env || process.env;
  const pathEnv = env.PATH || "";
  const existsFn = typeof ctx.exists === "function" ? ctx.exists : existsSync;
  const statFn = typeof ctx.stat === "function" ? ctx.stat : statSync;
  const exts =
    (ctx.platform || process.platform) === "win32"
      ? (env.PATHEXT || ".COM;.EXE;.BAT;.CMD").split(";").filter(Boolean)
      : [""];
  for (const dir of pathEnv.split(delimiter)) {
    // skipDir：npx 运行时 node_modules/.bin 的缓存副本被前置进 PATH，找稳定副本时要跳过。
    if (!dir || (typeof ctx.skipDir === "function" && ctx.skipDir(dir))) continue;
    for (const ext of exts) {
      const candidate = join(dir, name + ext);
      if (!existsFn(candidate)) continue;
      try {
        if (!statFn(candidate).isDirectory()) return candidate;
      } catch {
        /* 权限/竞态，继续找 */
      }
    }
  }
  return "";
}

function initBinary(ctx) {
  const fromLocate = ctx.locateBinary();
  if (fromLocate) return fromLocate;
  const fromEnv = String((ctx.env || process.env).SPECRUNE_BIN || "").trim();
  if (fromEnv) return fromEnv;
  return findCommandOnPath("specrune", ctx) || "specrune";
}

function runInitCli(ctx, command, args) {
  if (typeof ctx.spawnInit === "function") return ctx.spawnInit(command, args);
  const options = { stdio: "inherit", windowsHide: true, env: ctx.env };
  if ((ctx.platform || process.platform) === "win32" && /\.(cmd|bat)$/i.test(command)) {
    const target = windowsCmdTarget(command, ctx.env || process.env, "win32");
    const line = [target, ...args].map(quoteCmdArg).join(" ");
    return spawnSync(ctx.env.ComSpec || "cmd.exe", ["/d", "/s", "/c", `"${line}"`], {
      ...options,
      windowsVerbatimArguments: true,
    });
  }
  return spawnSync(command, args, options);
}

function initHint(root, developer, opts) {
  const argv = ["init", "--dir", root];
  if (developer) argv.push("--developer", developer);
  argv.push(...trackerInitArgs(opts || {}));
  const developerFlag = developer ? `--developer ${shellArg(developer)}` : "--developer <名字>";
  return (
    `可先手动运行 ${rerunCommand(argv)}，` + `或给安装器加 ${developerFlag} 后重试`
  );
}

// ensureProjectCore 在写任何宿主文件之前补齐 .specrune/：
//   workflow.md 存在 → 跳过；--dry-run → 只打印计划；否则调用自带 CLI 的 init。
// init 是唯一实现开发者身份解析的地方，安装器只透传 --developer。
function ensureProjectCore(root, opts, ctx) {
  const specruneDir = join(root, ".specrune");
  if (existsSync(join(specruneDir, "workflow.md"))) {
    // 已初始化：安装器不碰 config.yaml。但追踪旗标必须可见地落空——静默丢弃会让
    // 「带了 --tracker 却什么都没配」看起来像成功，而重跑安装器恰恰是最常见的形态。
    // 不报错是因为 install 必须可重复执行：同一行命令重跑不该突然退出 2。
    if (trackerInitArgs(opts).length > 0) {
      ctx.warnings.push(
        `项目已初始化（${specruneDir}），追踪旗标本次未生效；` +
          `改用 ${rerunCommand(["init", "--tracker", "<local|online>"])} 或 ` +
          `specrune task tracker init --type … 配置`,
      );
    }
    return { ok: true, needed: false, root };
  }
  const developer = opts.developer || "";
  const args = ["init", "--dir", root];
  if (developer) args.push("--developer", developer);
  args.push(...trackerInitArgs(opts));

  if (opts.dryRun) {
    ctx.stdout.write(`[dry-run] 初始化项目核心: ${specruneDir}（${rerunCommand(args)}）\n`);
    return { ok: true, needed: true, planned: true, root, args };
  }

  const command = initBinary(ctx);
  let result;
  try {
    result = runInitCli(ctx, command, args);
  } catch (err) {
    return {
      ok: false,
      needed: true,
      root,
      error: `自动初始化项目失败（${err.message}）；${initHint(root, developer, opts)}；本次未写入任何宿主文件。`,
    };
  }
  if (result && result.error) {
    return {
      ok: false,
      needed: true,
      root,
      error: `自动初始化项目失败（${result.error.message}）；${initHint(root, developer, opts)}；本次未写入任何宿主文件。`,
    };
  }
  if (!result || result.status !== 0) {
    const code = result && typeof result.status === "number" ? `，退出码 ${result.status}` : "";
    return {
      ok: false,
      needed: true,
      root,
      error: `自动初始化项目失败（${command}${code}）；${initHint(root, developer, opts)}；本次未写入任何宿主文件。`,
    };
  }
  ctx.stdout.write(`已初始化项目核心: ${specruneDir}\n`);
  return { ok: true, needed: true, root, args };
}

function defaultRequireProject(targets) {
  if (targets.scope !== "project") return null;
  if (!targets.projectRoot) {
    return "项目级安装缺少 projectRoot（adapter.resolveTargets 配置错误），本次未写入任何文件。";
  }
  const dir = join(targets.projectRoot, ".specrune");
  try {
    if (statSync(dir).isDirectory()) return null;
  } catch {
    /* 缺目录 */
  }
  return `项目未初始化：${dir} 不存在。自动初始化未创建该目录，请手动运行 \`specrune init\`，本次未写入任何文件。`;
}

function defaultDetectOtherScope(targets) {
  return {
    scope: targets.scope === "project" ? "global" : "project",
    root: null,
    found: [],
    installed: false,
    supported: false,
  };
}

function resolveActualScope(adapter, requested) {
  if (typeof adapter.actualScope !== "function") {
    return { scope: requested, correctedFrom: "" };
  }
  const value = adapter.actualScope(requested);
  if (typeof value === "string") {
    return { scope: value, correctedFrom: value === requested ? "" : requested };
  }
  const scope = value && value.scope;
  if (scope !== "global" && scope !== "project") {
    throw new Error(`adapter.actualScope 返回了无效 scope：${JSON.stringify(scope)}`);
  }
  return {
    scope,
    correctedFrom: value.correctedFrom ?? (scope === requested ? "" : requested),
  };
}

function quoteCmdArg(arg) {
  return `"${String(arg).replace(/"/g, '""')}"`;
}

function shellArg(arg) {
  const text = String(arg);
  return /\s/.test(text) ? `"${text}"` : text;
}

function rerunCommand(args) {
  return `specrune ${args.map(shellArg).join(" ")}`;
}

function normalizeSkillsState(raw) {
  if (!raw || typeof raw !== "object") {
    return { scope: "unknown", sharedRoot: null, extraRoots: [], version: null };
  }
  return {
    scope: typeof raw.scope === "string" && raw.scope !== "" ? raw.scope : "unknown",
    sharedRoot:
      typeof raw.sharedRoot === "string" && raw.sharedRoot !== "" ? raw.sharedRoot : null,
    extraRoots: Array.isArray(raw.extraRoots) ? raw.extraRoots : [],
    version: typeof raw.version === "string" && raw.version !== "" ? raw.version : null,
  };
}

function skillsRecord(adapter, parsed, targets) {
  if (!parsed || typeof parsed !== "object") return null;
  return {
    scope: typeof parsed.scope === "string" && parsed.scope !== "" ? parsed.scope : targets.scope,
    sharedRoot: typeof parsed.sharedRoot === "string" ? parsed.sharedRoot : "",
    extraRoots: Array.isArray(parsed.extraRoots) ? parsed.extraRoots : [],
    // CLI 的 skills --json 不带版本；记录安装器版本，至少能判断由哪一版写入。
    version:
      typeof parsed.version === "string" && parsed.version !== ""
        ? parsed.version
        : adapter.version,
  };
}

function skillsArgs(adapter, sub, targets, opts) {
  if (typeof adapter.skillsArgs === "function") {
    return adapter.skillsArgs(sub, targets, opts);
  }
  const args = ["skills", sub, "--adapter", adapter.skillsAdapter || adapter.name, "--scope", targets.scope];
  if (targets.scope === "project") args.push("--dir", targets.projectRoot);
  if (opts.dryRun) args.push("--dry-run");
  if (opts.force) args.push("--force");
  args.push("--json");
  return args;
}

function runSkillsCli(ctx, bundledBinary, args) {
  if (typeof ctx.spawnSkills === "function") {
    return ctx.spawnSkills(bundledBinary, args);
  }
  const options = { encoding: "utf8", windowsHide: true, env: ctx.env };
  const command = bundledBinary || "specrune";
  if (ctx.platform === "win32" && (!bundledBinary || /\.(cmd|bat)$/i.test(command))) {
    const target = windowsCmdTarget(command, ctx.env || process.env, "win32");
    const line = [target, ...args].map(quoteCmdArg).join(" ");
    return spawnSync(ctx.env.ComSpec || "cmd.exe", ["/d", "/s", "/c", `"${line}"`], {
      ...options,
      windowsVerbatimArguments: true,
    });
  }
  return spawnSync(command, args, options);
}

function listLength(value) {
  return Array.isArray(value) ? value.length : 0;
}

function skillsCounts(parsed) {
  return {
    created: listLength(parsed.created),
    updated: listLength(parsed.updated),
    skipped: listLength(parsed.skipped),
    kept: listLength(parsed.kept),
    removed: listLength(parsed.removed),
  };
}

// runSkills 执行 install / remove。技能失败不回滚已写入的插件文件，但返回
// ok=false：install 据此以非 0 退出，避免“插件装好、技能没装”被当成成功。
function runSkills(ctx, sub, targets, bundledBinary, opts) {
  const adapter = ctx.adapter;
  const args = skillsArgs(adapter, sub, targets, opts);
  const label = sub === "install" ? "安装" : "移除";
  let result;
  try {
    result = runSkillsCli(ctx, bundledBinary, args);
  } catch (err) {
    return {
      ok: false,
      record: null,
      counts: null,
      warnings: [`技能${label}失败（${err.message}）；重跑: ${rerunCommand(args)}`],
    };
  }
  if (result.error) {
    return {
      ok: false,
      record: null,
      counts: null,
      warnings: [
        `技能${label}失败（${result.error.message}）；重跑: ${rerunCommand(args)}`,
      ],
    };
  }
  if (result.status !== 0) {
    const detail = String(result.stderr || result.stdout || "").trim();
    return {
      ok: false,
      record: null,
      counts: null,
      warnings: [
        `技能${label}失败（退出码 ${result.status}${detail ? `：${detail}` : ""}）；` +
          `重跑: ${rerunCommand(args)}`,
      ],
    };
  }
  let parsed;
  try {
    parsed = JSON.parse(String(result.stdout || ""));
  } catch (err) {
    return {
      ok: false,
      record: null,
      counts: null,
      warnings: [
        `技能${label}返回的 JSON 解析失败（${err.message}）；重跑: ${rerunCommand(args)}`,
      ],
    };
  }
  return {
    ok: true,
    record: skillsRecord(adapter, parsed, targets),
    counts: skillsCounts(parsed),
    warnings: Array.isArray(parsed.warnings) ? parsed.warnings : [],
  };
}

// querySkillsStatus 合并 CLI 的实时状态与状态文件里的落点记录。CLI 不可用时
// 退回状态文件；旧状态没有 skills 字段时显示 unknown，而不是报错。
function querySkillsStatus(ctx, targets, bundledBinary, state) {
  const adapter = ctx.adapter;
  const recorded = normalizeSkillsState(state?.skills);
  const fallback = {
    ...recorded,
    source: recorded.scope === "unknown" ? "unknown" : "state",
    managed: null,
    files: null,
    missing: [],
    drifted: [],
  };
  // 旧状态没有 skills 字段：按 unknown 处理，不再用实时 CLI 覆盖这份未知。
  if (
    state !== null &&
    (state.skills === undefined ||
      state.skills === null ||
      typeof state.skills !== "object")
  ) {
    return fallback;
  }
  let result;
  try {
    result = runSkillsCli(ctx, bundledBinary, skillsArgs(adapter, "status", targets, {}));
  } catch {
    return fallback;
  }
  if (result.error || result.status !== 0) return fallback;
  let parsed;
  try {
    parsed = JSON.parse(String(result.stdout || ""));
  } catch {
    return fallback;
  }
  return {
    scope: typeof parsed.scope === "string" ? parsed.scope : targets.scope,
    sharedRoot:
      typeof parsed.sharedRoot === "string" ? parsed.sharedRoot : recorded.sharedRoot,
    extraRoots: Array.isArray(parsed.extraRoots) ? parsed.extraRoots : recorded.extraRoots,
    version: recorded.version ?? (typeof parsed.version === "string" ? parsed.version : null),
    managed: Boolean(parsed.managed),
    files: typeof parsed.files === "number" ? parsed.files : 0,
    missing: Array.isArray(parsed.missing) ? parsed.missing : [],
    drifted: Array.isArray(parsed.drifted) ? parsed.drifted : [],
    source: "cli",
  };
}

function isBinaryRel(adapter, rel) {
  return typeof adapter.isBinaryRel === "function" ? Boolean(adapter.isBinaryRel(rel)) : false;
}

// loadLegacyTemplateHashes 读取项目根的 .specrune/.template-hashes.json。
//
// v0.9 之前宿主文件由 init/update 直接管理，所有权记在这份清单里；插件安装器
// 自己的状态文件是后来才有的。没有自家状态时，这份清单是「这是旧版模板、
// 用户没改过」的唯一证据。没有它，升级会把每个模板内容变过的旧文件都判成
// 用户改动，逼用户对整个宿主目录用 --force——覆盖的却是用户没碰过的文件。
function loadLegacyTemplateHashes(targets) {
  if (targets.scope !== "project" || !targets.projectRoot) return new Map();
  const path = join(targets.projectRoot, ".specrune", ".template-hashes.json");
  const raw = readIfExists(path);
  if (raw === null) return new Map();
  let parsed;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return new Map();
  }
  // schema v2 是当前契约；其它版本宁可当作没有基线，也不能误认所有权。
  if (!parsed || typeof parsed !== "object" || Number(parsed.__version) !== 2) {
    return new Map();
  }
  const hashes = parsed.hashes;
  if (!hashes || typeof hashes !== "object" || Array.isArray(hashes)) {
    return new Map();
  }
  const out = new Map();
  for (const [rel, hash] of Object.entries(hashes)) {
    if (typeof hash === "string" && hash !== "") {
      out.set(String(rel).replace(/\\/g, "/"), hash);
    }
  }
  return out;
}

// 安装器状态里的路径相对宿主根（如 .opencode/），旧版清单的键相对项目根
// （如 .opencode/plugins/specrune.ts）；比较前先补上宿主根前缀。
function legacyTemplateKey(targets, rel) {
  if (!targets.projectRoot) return rel;
  const rootRel = relative(targets.projectRoot, targets.root).split(sep).join("/");
  return rootRel ? `${rootRel}/${rel}` : rel;
}

// 就地备份而不是另建目录：用户要拿自己的改动和新模板对照时，文件就在旁边。
function backupPathFor(path) {
  let candidate = `${path}.bak`;
  for (let i = 1; existsSync(candidate); i += 1) {
    candidate = `${path}.bak.${i}`;
  }
  return candidate;
}

function reconcileFiles(adapter, targets, templates, state, opts, legacyHashes = new Map()) {
  const owned = new Map((state?.files ?? []).map((f) => [f.path, f.sha256]));
  const nextFiles = [];
  const created = [];
  const updated = [];
  const unchanged = [];
  const skipped = [];
  const forced = [];
  const backups = new Map();
  const templateRels = new Set(templates.map((f) => f.rel));
  const warnings = [];

  for (const file of templates) {
    if (!file || typeof file.rel !== "string" || file.rel === "") {
      throw new Error("adapter.templateFiles 返回了缺少 rel 的条目");
    }
    const binary = file.binary ?? Buffer.isBuffer(file.content);
    const abs = resolveWithin(targets.root, file.rel);
    const existing = readTemplateExisting(abs, binary);
    const wanted = hashContent(file.content);

    if (existing === null) {
      if (!opts.dryRun) atomicWriteFile(abs, file.content);
      created.push(file.rel);
      nextFiles.push({ path: file.rel, sha256: wanted });
      continue;
    }

    const current = hashContent(existing);
    if (current === wanted) {
      unchanged.push(file.rel);
      nextFiles.push({ path: file.rel, sha256: wanted });
      continue;
    }

    // 状态里记录的哈希与磁盘一致，说明这是我们上一版写的、用户没动过：
    // 升级直接覆盖。没有自家状态时，旧版 init/update 留在项目清单里的哈希
    // 提供同一份基线。两处都对不上才是用户改过，默认保留（--force 才覆盖）。
    const basis = owned.has(file.rel)
      ? owned.get(file.rel)
      : legacyHashes.get(legacyTemplateKey(targets, file.rel));
    const oursUnmodified = basis !== undefined && basis === current;
    if (oursUnmodified || opts.force) {
      if (opts.force && !oursUnmodified) {
        forced.push(file.rel);
        if (!opts.dryRun) {
          const backup = backupPathFor(abs);
          atomicWriteFile(backup, existing);
          backups.set(file.rel, backup);
        }
      }
      if (!opts.dryRun) atomicWriteFile(abs, file.content);
      updated.push(file.rel);
      nextFiles.push({ path: file.rel, sha256: wanted });
      continue;
    }

    skipped.push(file.rel);
  }

  // 状态里登记过、但当前模板已不再产出的文件：只删「我们写的且没被改过」的，
  // 改过的留在原地并告警。这一步让升级能清掉被删除的命令，又不会误删用户改动。
  const stale = [];
  for (const entry of state?.files ?? []) {
    if (templateRels.has(entry.path)) continue;
    const abs = resolveWithin(targets.root, entry.path);
    const existing = readTemplateExisting(abs, isBinaryRel(adapter, entry.path));
    if (existing === null) continue;
    if (hashContent(existing) === entry.sha256 || opts.force) {
      if (!opts.dryRun) unlinkSync(abs);
      stale.push(entry.path);
      continue;
    }
    warnings.push(`${entry.path}: 旧版本文件已被修改，保留原文件（--force 才删除）。`);
  }

  return { nextFiles, created, updated, unchanged, skipped, forced, backups, stale, warnings };
}

function makeContext(adapter, overrides, opts) {
  const stdout = overrides.stdout || process.stdout;
  const stderr = overrides.stderr || process.stderr;
  const env = overrides.env || process.env;
  const cwd = overrides.cwd || process.cwd();
  const platform = overrides.platform || process.platform;
  const arch = overrides.arch || process.arch;
  const ctx = {
    adapter,
    coreVersion: INSTALLER_CORE_VERSION,
    stdout,
    stderr,
    env,
    cwd,
    platform,
    arch,
    runSkillsCli: (bundledBinary, args) => runSkillsCli(ctx, bundledBinary, args),
    dryRun: Boolean(opts && opts.dryRun),
    warnings: [],
    state: null,
    previousState: null,
    warn(message) {
      ctx.warnings.push(message);
    },
    readIfExists,
    readFile: (path) => readFileSync(path, "utf8"),
    exists: (path) => existsSync(path),
    resolveWithin,
    atomicWriteFile,
    contentHash,
    rawHash,
    hashContent,
    // 提示里「怎么称呼自己」：经 npx 运行给 npx <包名>，否则给 specrune-<host>。
    selfCommand: (options) => selfCommand(adapter, ctx, options).join(" "),
    // 只做解析：先找机器上那份共享 CLI，探不到再退回插件包内的平台包（大版本内
    // 保留兜底，见 design.md 的迁移安排）。uninstall / status 走这里，因此它们
    // 永远不装包。
    locateBinary: () =>
      overrides.locateBinary
        ? overrides.locateBinary()
        : resolveGlobalCli({ env, platform, arch, spawnSync: overrides.spawnSync })?.path ||
          locateBundledBinary({ anchor: adapter.moduleUrl }),
    // 安装期才用：缺了或过旧就补装，装不出来直接抛错（由 install() 转成退出码 1）。
    ensureSharedCli: () =>
      overrides.locateBinary
        ? overrides.locateBinary()
        : ensureGlobalCli(adapter.version, ctx).path,
  };
  if (typeof overrides.spawnSkills === "function") ctx.spawnSkills = overrides.spawnSkills;
  if (typeof overrides.spawnInit === "function") ctx.spawnInit = overrides.spawnInit;
  if (typeof overrides.spawnSync === "function") ctx.spawnSync = overrides.spawnSync;
  return ctx;
}

// applyProjectDir 把自动识别出的项目根写回 opts，后续 adapter.resolveTargets
// 与 skills --dir 都用同一个落点。
function applyProjectDir(opts, scope, mode, ctx) {
  if (scope !== "project") return opts;
  if (opts.dirExplicit && opts.dir) return { ...opts, dir: resolve(opts.dir) };
  const root = mode?.projectRoot || detectProjectRoot(ctx.cwd || process.cwd(), opts, ctx);
  return { ...opts, dir: root };
}

// 自动识别到 global 时，--dir 只有在它就是命中的全局根时才保留；否则它多半
// 是用户给的项目路径，不能被当成 global 宿主根覆盖。
function applyAutoDir(opts, scope, mode) {
  if (!mode || mode.inherited !== "global" || scope !== "global") return opts;
  const matched = mode.global?.dir || "";
  return { ...opts, dir: matched, dirExplicit: matched !== "" };
}

function rerunInstallCommand(adapter, targets, opts, ctx) {
  // 重跑必须还是本次这份代码：经 npx 运行时钉本次版本。
  const parts = [...selfCommand(adapter, ctx, { pinVersion: true }), "install", "--scope", targets.scope];
  if (targets.scope === "project" && targets.projectRoot) {
    parts.push("--dir", targets.projectRoot);
  } else if (opts.dirExplicit && opts.dir) {
    parts.push("--dir", opts.dir);
  }
  for (const def of adapterOptions(adapter)) {
    const value = opts[def.key];
    if (def.takesValue === false) {
      if (value) parts.push(def.name);
    } else if (value !== undefined && value !== null && value !== "") {
      parts.push(def.name, String(value));
    }
  }
  if (opts.developer) parts.push("--developer", opts.developer);
  parts.push(...trackerInitArgs(opts));
  return parts.map(shellArg).join(" ");
}

function printWarnings(ctx) {
  for (const warning of ctx.warnings) ctx.stderr.write(`! ${warning}\n`);
}

// printModifiedFiles 把「哪些文件因为与新版模板不同被跳过 / 被 --force 覆盖」
// 放在安装结果附近。只留在 warnings 里时，用户看到的是散落的路径，
// 既不知道能不能继续用，也不知道 --force 会动哪些文件。
function printModifiedFiles(ctx, targets, stats) {
  if (stats.forced.length > 0) {
    ctx.stdout.write(`\n按 --force 覆盖了 ${stats.forced.length} 个原有文件，原内容已备份：\n`);
    for (const rel of stats.forced) {
      const backup = stats.backups.get(rel);
      const shown = backup
        ? relative(targets.root, backup).split(sep).join("/")
        : `${rel}.bak`;
      ctx.stdout.write(`  - ${rel}（备份 ${shown}）\n`);
    }
  }
  if (stats.skipped.length > 0) {
    ctx.stdout.write(
      `\n${stats.skipped.length} 个文件未更新` +
        "（与新版模板不同，可能是你的修改或旧版安装遗留）：\n",
    );
    for (const rel of stats.skipped) ctx.stdout.write(`  - ${rel}\n`);
    ctx.stdout.write(
      "如果你没改过这些文件（常见于旧版升级），可以直接加 --force 更新；覆盖前会备份原文件。\n",
    );
  }
}

function defaultMissingBinaryWarning(adapter) {
  return (
    "未找到本机上的 specrune CLI。插件已写入，但运行时会回退 PATH 上的 specrune；" +
    "请用 `npm i -g specrune` 装上共享 CLI，或设置 SPECRUNE_BIN 指向它的绝对路径。"
  );
}

function defaultOtherScopeError(adapter, other, ctx) {
  return (
    `${commandName(adapter)}: 检测到 ${other.scope} scope 已有 ${adapter.name} 安装` +
    `（${other.found.length} 个文件，位于 ${other.root}）；继续安装会重复加载 hook。` +
    `请先卸载: ${selfCommand(adapter, ctx).join(" ")} uninstall --scope ${other.scope}；` +
    `确认要并存时加 --force。\n`
  );
}

function defaultForceWarning(other) {
  return `已按 --force 忽略 ${other.scope} scope 的既有安装（${other.root}）；两处并存会重复加载，请尽快清理。`;
}

function defaultScopeCorrectionWarning(adapter, actual) {
  return `已按 ${actual.scope} 安装（${adapter.name} 不支持 ${actual.correctedFrom} scope）`;
}

function scopeLabel(scope) {
  return scope === "project" ? "项目级" : "全局";
}

function defaultInstallPlan(adapter, result) {
  const { targets, bundledBinary, skills, stats } = result;
  const lines = [];
  lines.push(`[dry-run] specrune CLI: ${bundledBinary || "（未找到，运行时回退 PATH）"}`);
  if (skills) lines.push(`[dry-run] 技能: ${skills.scope} ${skills.sharedRoot}`);
  const forced = new Set(stats.forced);
  for (const rel of stats.created) {
    lines.push(`[dry-run] 新增 ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.updated) {
    const abs = join(targets.root, ...rel.split("/"));
    lines.push(`[dry-run] ${forced.has(rel) ? "覆盖（已有内容）" : "更新"} ${abs}`);
  }
  for (const rel of stats.unchanged) {
    lines.push(`[dry-run] 未变 ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.skipped) {
    lines.push(`[dry-run] 保留（与新版不同） ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.stale) {
    lines.push(`[dry-run] 删除 ${join(targets.root, ...rel.split("/"))}`);
  }
  lines.push(`[dry-run] 写状态 ${targets.statePath}`);
  return lines.join("\n") + "\n";
}

// defaultInstallSummary 先回答「装好了没有」，再给计数和下一步。
// 路径与状态文件属于排障细节，留在 specrune-<host> status 里，不占安装结果。
function defaultInstallSummary(adapter, result) {
  const { targets, skills, stats, skill, opts } = result;
  const prefix = opts.dryRun ? "[dry-run] " : "";
  const skillKept = skill?.counts?.kept ?? 0;
  const kept = stats.skipped.length + skillKept;
  const changed =
    stats.created.length +
    stats.updated.length +
    (skill?.counts?.created ?? 0) +
    (skill?.counts?.updated ?? 0);
  const headline =
    kept > 0 ? `已完成，${kept} 个文件未更新` : changed > 0 ? "已完成" : "已是最新";
  const title = opts.dryRun
    ? `${prefix}${displayName(adapter)} ${adapter.version} · 安装计划`
    : `${prefix}${displayName(adapter)} ${adapter.version} · ${scopeLabel(targets.scope)}安装 ${headline}`;
  const lines = [title, `  安装位置: ${targets.root}`];
  if (skills) lines.push(`  技能位置: ${skills.sharedRoot}`);

  const parts = [];
  if (stats.created.length) parts.push(`新增 ${stats.created.length}`);
  if (stats.updated.length) parts.push(`更新 ${stats.updated.length}`);
  if (stats.unchanged.length) parts.push(`未变 ${stats.unchanged.length}`);
  if (stats.skipped.length) parts.push(`未更新 ${stats.skipped.length}`);
  if (stats.stale.length) parts.push(`清理 ${stats.stale.length}`);
  lines.push(`  文件: ${parts.length > 0 ? parts.join(" / ") : "无变化"}`);

  if (!skill || !skill.ok) {
    lines.push("  技能: 未安装");
  } else if (skill.counts) {
    const skillParts = [];
    if (skill.counts.created) skillParts.push(`新增 ${skill.counts.created}`);
    if (skill.counts.updated) skillParts.push(`更新 ${skill.counts.updated}`);
    if (skill.counts.kept) skillParts.push(`未更新 ${skill.counts.kept}`);
    lines.push(`  技能: ${skillParts.length > 0 ? skillParts.join(" / ") : "已是最新"}`);
  }
  lines.push(
    `  下一步: ${
      opts.dryRun
        ? "确认无误后去掉 --dry-run 执行。"
        : adapter.installDoneHint || "重启宿主后生效。"
    }`,
  );
  return `${lines.join("\n")}\n`;
}

function defaultUninstallSummary(adapter, result) {
  const { targets, skill, removed, kept, opts } = result;
  const prefix = opts.dryRun ? "[dry-run] " : "";
  const lines = [
    `${prefix}${displayName(adapter)} 卸载（scope=${targets.scope}）`,
    `  ${rootLabel(adapter)}: ${targets.root}`,
    `  技能: ${skill.record ? `${skill.record.scope} ${skill.record.sharedRoot}` : "未变更（CLI 不可用或失败）"}`,
    `  删除 ${removed.length} / 保留 ${kept.length}`,
  ];
  for (const rel of removed) lines.push(`  - ${rel}`);
  return lines.join("\n") + "\n";
}

export function skillsLabel(skills) {
  if (skills.source === "unknown") return "未知（状态文件缺少 skills 字段）";
  return (
    `${skills.scope} ${skills.sharedRoot ?? "?"}` +
    (skills.managed === true
      ? `（受管 ${skills.files} 个文件）`
      : skills.managed === false
        ? "（未受管）"
        : "")
  );
}

function defaultStatusSummary(adapter, payload, meta = {}) {
  const other = payload.otherScope || { scope: "unknown", root: null, installed: false, found: [] };
  const where = other.root ? ` ${other.root}` : "";
  const otherState =
    other.supported === false
      ? "不支持"
      : other.installed
        ? `已安装（${other.found.length} 个文件）`
        : "未安装";
  const lines = [
    `scope: ${payload.scope}`,
    `${rootLabel(adapter)}: ${payload.root}`,
    `状态文件: ${payload.statePath}`,
    `技能: ${skillsLabel(payload.skills)}`,
    `其它 scope: ${other.scope}${where} — ${otherState}`,
  ];
  if (!payload.installed) {
    const suffix = meta.state === null && !meta.error ? "（无状态文件）" : "";
    lines.push(`状态: 未安装${suffix}`);
    return lines.join("\n") + "\n";
  }
  lines.push(
    `状态: 已安装（${displayName(adapter)} ${payload.version ?? "-"}，protocol ${payload.protocol ?? "-"}）`,
  );
  for (const file of payload.files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state] || file.state;
    lines.push(`  ${file.path}: ${label}`);
  }
  return lines.join("\n") + "\n";
}

function assertAdapter(adapter) {
  if (!adapter || typeof adapter !== "object") {
    throw new TypeError("createInstaller(adapter)：缺少 adapter");
  }
  for (const key of ["name", "version", "protocol"]) {
    if (adapter[key] === undefined || adapter[key] === null || adapter[key] === "") {
      throw new TypeError(`createInstaller(adapter)：adapter.${key} 是必填字段`);
    }
  }
  for (const key of ["resolveTargets", "templateFiles"]) {
    if (typeof adapter[key] !== "function") {
      throw new TypeError(`createInstaller(adapter)：adapter.${key} 必须是函数`);
    }
  }
  if (
    adapter.coreVersion !== undefined &&
    adapter.coreVersion !== INSTALLER_CORE_VERSION
  ) {
    // 两个方向的可操作动作不同：插件比核心新要换 CLI，插件比核心旧要换插件。
    // 只写「升级 CLI」在反向场景里会把用户引到更糟的组合。
    const hint =
      adapter.coreVersion > INSTALLER_CORE_VERSION
        ? "请升级 specrune CLI（npm i -g specrune@latest）后重试。"
        : `请升级 ${adapter.packageName || adapter.name} 插件后重试。`;
    throw new Error(
      `安装器 adapter 需要 installer-core 版本 ${adapter.coreVersion}，当前是 ${INSTALLER_CORE_VERSION}；${hint}`,
    );
  }
}

// createInstaller 返回一个安装器的完整命令面。overrides 只用于测试与宿主集成，
// 生产入口不需要传。
export function createInstaller(adapter, overrides = {}) {
  assertAdapter(adapter);

  function install(opts) {
    const ctx = makeContext(adapter, overrides, opts);
    const mode = opts.scopeExplicit ? null : resolveAutoMode(adapter, opts, ctx, "install");
    opts = { ...opts, scope: mode ? mode.scope : opts.scope };

    const actual = resolveActualScope(adapter, opts.scope);
    opts = { ...opts, scope: actual.scope };
    ctx.dryRun = Boolean(opts.dryRun);
    opts = applyProjectDir(opts, actual.scope, mode, ctx);
    opts = applyAutoDir(opts, actual.scope, mode);

    if (mode && mode.inherited === "global") {
      ctx.stdout.write(
        `${commandName(adapter)}: 检测到已有 global 安装，本次沿用 global，` +
          `不写项目宿主文件与项目技能。\n` +
          `  要改为项目级安装：先 ${ctx.selfCommand()} uninstall -g，再 ${ctx.selfCommand()} install。\n`,
      );
    }

    const targets = adapter.resolveTargets(opts, ctx);
    if (!targets || typeof targets !== "object" || !targets.root || !targets.statePath) {
      throw new Error("adapter.resolveTargets 必须返回包含 root 与 statePath 的对象");
    }
    if (!targets.scope) targets.scope = actual.scope;
    if (actual.correctedFrom) {
      pushOptionalWarning(
        ctx,
        typeof adapter.scopeCorrectionWarning === "function"
          ? adapter.scopeCorrectionWarning(actual, ctx)
          : defaultScopeCorrectionWarning(adapter, actual),
      );
    }
    // 补出来的子命令先亮出会往哪写：用户以为只是看一眼，实际改盘最伤。
    // 放在互斥检测之前，让冲突退出时也能看到本次 scope 与目标目录。
    if (opts.defaultCommand) {
      ctx.stdout.write(
        `${displayName(adapter)}: 未指定子命令，按 install 执行` +
          `（scope=${targets.scope}，目标 ${targets.root}）。` +
          (opts.dryRun ? "本次只打印计划，不写盘。\n" : "加 --dry-run 可先看计划。\n"),
      );
    }

    // 互斥检测必须先于自动 init：显式 --scope project 且 global 已装时，
    // 不能留下“项目被 init 了但安装失败”的副作用。allowDir=false 的适配器
    // （dsh）不支持 project，另一 scope 的探测本来就不会命中，不受顺序影响。
    const other = (
      typeof adapter.detectOtherScope === "function" ? adapter.detectOtherScope : defaultDetectOtherScope
    )(targets, ctx) || defaultDetectOtherScope(targets);
    if (other.installed && !opts.force) {
      const message =
        typeof adapter.otherScopeError === "function"
          ? adapter.otherScopeError(other, opts, ctx)
          : null;
      ctx.stderr.write(
        typeof message === "string" && message !== ""
          ? message
          : defaultOtherScopeError(adapter, other, ctx),
      );
      return 1;
    }

    // project 安装先补齐 .specrune/；global 自动识别分支也在当前项目补 core，
    // 但不写 project 宿主文件、不重复装技能。
    let coreInit = null;
    if (targets.scope === "project" && targets.projectRoot) {
      coreInit = ensureProjectCore(targets.projectRoot, opts, ctx);
    } else if (mode && mode.inherited === "global" && scopeSupported(adapter, "project")) {
      // --dir 命中 global 时它是宿主根，不是项目根；此时按 cwd 识别当前项目。
      // 只支持 global 的适配器（dsh）没有项目级安装，不补 .specrune/。
      const coreRoot = mode.global?.dir
        ? detectProjectRoot(ctx.cwd || process.cwd(), { ...opts, dirExplicit: false }, ctx)
        : mode.projectRoot;
      coreInit = ensureProjectCore(coreRoot, opts, ctx);
    }
    if (coreInit && !coreInit.ok) {
      ctx.stderr.write(`${commandName(adapter)}: ${coreInit.error}\n`);
      return 1;
    }

    let initError = (
      typeof adapter.requireProject === "function" ? adapter.requireProject : defaultRequireProject
    )(targets, ctx);
    // dry-run 不 init 也不写盘：缺 .specrune 只代表“计划会初始化”，不是失败。
    if (initError && opts.dryRun && coreInit && coreInit.needed) initError = null;
    if (initError) {
      ctx.stderr.write(`${commandName(adapter)}: ${initError}\n`);
      return 1;
    }

    // 安装期要的是"确实可用"的 CLI：缺了或过旧就补装，补不出来就停下——继续装
    // 会写出一个指向不存在路径的 hook，用户要等到下一轮对话才发现。
    // 显式接管定位的调用方（测试、嵌入方）自己负责，安装器不探测也不补装。
    let bundledBinary;
    try {
      bundledBinary = ctx.ensureSharedCli();
    } catch (error) {
      ctx.stderr.write(`${commandName(adapter)}: ${error.message}\n`);
      return 1;
    }
    ctx.targets = targets;
    const templates = adapter.templateFiles(bundledBinary, ctx);
    if (!Array.isArray(templates)) {
      throw new Error("adapter.templateFiles 必须返回数组");
    }
    ctx.templates = templates;
    const { state, error } = loadStateFor(adapter, targets.statePath);
    ctx.state = state;
    if (error) {
      ctx.warnings.push(`${error}；按无状态处理，已修改的文件不会被覆盖。`);
    }
    if (!bundledBinary) {
      pushOptionalWarning(
        ctx,
        typeof adapter.missingBinaryWarning === "function"
          ? adapter.missingBinaryWarning(bundledBinary, ctx)
          : defaultMissingBinaryWarning(adapter),
      );
    }
    if (other.installed && opts.force) {
      pushOptionalWarning(
        ctx,
        typeof adapter.forceWarning === "function"
          ? adapter.forceWarning(other, ctx)
          : defaultForceWarning(other),
      );
    }

    const stats = reconcileFiles(
      adapter,
      targets,
      templates,
      state,
      opts,
      loadLegacyTemplateHashes(targets),
    );
    ctx.warnings.push(...stats.warnings);

    const merge =
      typeof adapter.mergeOwnedConfig === "function"
        ? adapter.mergeOwnedConfig(targets, templates, opts, ctx)
        : null;

    const skill = runSkills(ctx, "install", targets, bundledBinary, opts);
    ctx.warnings.push(...skill.warnings);
    const previousSkills = normalizeSkillsState(state?.skills);
    const skills =
      skill.record ?? (previousSkills.scope === "unknown" ? undefined : previousSkills);

    const result = {
      targets,
      templates,
      bundledBinary,
      state,
      stats,
      merge,
      other,
      skill,
      skills,
      opts,
    };

    let nextState = {
      protocol: adapter.protocol,
      version: adapter.version,
    };
    if (typeof adapter.stateFields === "function") {
      const fields = adapter.stateFields(result, ctx);
      if (fields && typeof fields === "object") nextState = { ...nextState, ...fields };
    }
    // cli 由核心兜底，且放在 adapter 字段之后：没有 stateFields 的适配器仍是
    // protocol/version/cli/files 的旧键序；DSH 把 home/profile 放在 cli 前，
    // 也与迁移前的状态文件逐键一致。
    if (!("cli" in nextState)) nextState.cli = bundledBinary ? "global" : "path";
    // files 永远以本次落盘清单为准，adapter 只能追加其它字段。
    nextState.files = stats.nextFiles;
    if (skills) nextState.skills = skills;
    result.stateNext = nextState;

    if (opts.dryRun) {
      let plan =
        typeof adapter.installPlanLines === "function"
          ? adapter.installPlanLines(result, ctx)
          : null;
      if (typeof plan !== "string") plan = defaultInstallPlan(adapter, result);
      if (plan !== "") ctx.stdout.write(plan);
    } else {
      atomicWriteFile(targets.statePath, `${JSON.stringify(nextState, null, 2)}\n`);
      if (stats.stale.length > 0) pruneEmptyDirs(targets.root, stats.stale);
    }

    ctx.previousState = state;
    ctx.state = nextState;
    let exitCode = 0;
    if (typeof adapter.installExtra === "function") {
      const extra = adapter.installExtra(targets, opts, ctx);
      result.extra = extra;
      if (extra && typeof extra.exitCode === "number") exitCode = extra.exitCode;
    }

    if (typeof adapter.legacyWarnings === "function") {
      adapter.legacyWarnings(targets, ctx.warnings, ctx);
    }

    let summary =
      typeof adapter.installSummary === "function"
        ? adapter.installSummary(result, ctx)
        : null;
    if (typeof summary !== "string") summary = defaultInstallSummary(adapter, result);
    if (summary !== "") ctx.stdout.write(summary);
    if (!opts.dryRun) printModifiedFiles(ctx, targets, stats);
    printWarnings(ctx);
    // 状态文件已写入：重跑时宿主文件仍被视为本安装器产物，不会误判为用户改动。
    if (!opts.dryRun && !skill.ok) {
      ctx.stderr.write(
        `安装未完成：技能未安装。重跑：${rerunInstallCommand(adapter, targets, opts, ctx)}\n`,
      );
      if (exitCode === 0) exitCode = 1;
    }
    if (exitCode === 0) hintNpxFollowUp(adapter, ctx);
    return exitCode;
  }

  function uninstall(opts) {
    const ctx = makeContext(adapter, overrides, opts);
    const mode = opts.scopeExplicit ? null : resolveAutoMode(adapter, opts, ctx, "uninstall");
    if (mode && mode.conflict) {
      ctx.stderr.write(autoConflictError(adapter, mode, ctx));
      return 1;
    }
    opts = { ...opts, scope: mode ? mode.scope : opts.scope };
    const actual = resolveActualScope(adapter, opts.scope);
    opts = { ...opts, scope: actual.scope };
    ctx.dryRun = Boolean(opts.dryRun);
    opts = applyProjectDir(opts, actual.scope, mode, ctx);
    opts = applyAutoDir(opts, actual.scope, mode);

    const targets = adapter.resolveTargets(opts, ctx);
    if (!targets || typeof targets !== "object" || !targets.root || !targets.statePath) {
      throw new Error("adapter.resolveTargets 必须返回包含 root 与 statePath 的对象");
    }
    if (!targets.scope) targets.scope = actual.scope;

    const bundledBinary = ctx.locateBinary();
    ctx.targets = targets;
    const templates = adapter.templateFiles(bundledBinary, ctx);
    if (!Array.isArray(templates)) {
      throw new Error("adapter.templateFiles 必须返回数组");
    }
    ctx.templates = templates;
    const { state, error } = loadStateFor(adapter, targets.statePath);
    ctx.state = state;
    // 状态文件损坏时 loadState 返回 state=null，但文件本身仍是本安装器写的。
    // 只按 state 判断会让一份坏状态在 uninstall 之后永远留在磁盘上，之后每次
    // install/status 都继续告警——卸载必须能清掉自己的状态。
    const stateFileExists = existsSync(targets.statePath);
    if (error) {
      ctx.warnings.push(`${error}；按无状态处理，只删与当前模板一致的文件。`);
    }

    // 先摘技能再删插件文件：共享技能只在该 adapter 是最后一个使用者时被 CLI 删除。
    const skill = runSkills(ctx, "remove", targets, bundledBinary, opts);
    ctx.warnings.push(...skill.warnings);

    const templateHashes = new Map(templates.map((f) => [f.rel, hashContent(f.content)]));
    const legacyHashes = loadLegacyTemplateHashes(targets);
    const known = state?.files ?? templates.map((f) => ({ path: f.rel, sha256: null }));
    const removed = [];
    const kept = [];

    // 删除前的存在性快照：adapter 的 scrubOwnedConfig 在文件删完后才运行，
    // 而混合配置的擦除证据（例如 Pi 的 `./prompts` 是否由本工具挂载）可能
    // 依赖「磁盘上曾经有这个文件」。没有状态文件时这是唯一证据。
    const existedBeforeRemove = new Set();

    for (const entry of known) {
      let abs;
      try {
        abs = resolveWithin(targets.root, entry && entry.path);
      } catch (err) {
        // 状态文件在仓库外、可被手工改：越界条目不能阻断卸载。跳过并保留
        // 告警，让用户知道有一项没有处理，而不是留下半截安装。
        kept.push(entry && entry.path);
        ctx.warnings.push(`${entry && entry.path}: ${err.message}；未处理。`);
        continue;
      }
      const existing = readTemplateExisting(abs, isBinaryRel(adapter, entry.path));
      if (existing === null) continue;
      existedBeforeRemove.add(entry.path);
      const current = hashContent(existing);
      const safe =
        opts.force ||
        current === entry.sha256 ||
        (entry.sha256 === null && current === templateHashes.get(entry.path)) ||
        // 旧版 init/update 管理的文件：项目清单能证明它没被用户改过。
        current === legacyHashes.get(legacyTemplateKey(targets, entry.path));
      if (safe) {
        if (!opts.dryRun) unlinkSync(abs);
        removed.push(entry.path);
        continue;
      }
      kept.push(entry.path);
      ctx.warnings.push(
        `${entry.path}: 内容已被修改，未删除（确认不再需要后手动删除，或用 --force）。`,
      );
    }

    ctx.existedBeforeRemove = existedBeforeRemove;
    const scrub =
      typeof adapter.scrubOwnedConfig === "function"
        ? adapter.scrubOwnedConfig(targets, state, opts, ctx)
        : null;

    if (stateFileExists && !opts.dryRun) {
      try {
        unlinkSync(targets.statePath);
      } catch (err) {
        if (!err || err.code !== "ENOENT") throw err;
      }
    }

    if (!opts.dryRun) {
      const pruned = [...removed];
      if (scrub && typeof scrub.removedRel === "string") pruned.push(scrub.removedRel);
      if (pruned.length > 0) pruneEmptyDirs(targets.root, pruned);
      pruneStateDirs(targets);
    }

    const result = {
      targets,
      state,
      templates,
      bundledBinary,
      skill,
      scrub,
      removed,
      kept,
      opts,
    };

    if (typeof adapter.uninstallExtra === "function") {
      const extra = adapter.uninstallExtra(targets, state, opts, ctx);
      result.extra = extra;
      if (extra && typeof extra.exitCode === "number") {
        // 卸载结果先记录，输出照常，最后再采用退出码。
        result.exitCode = extra.exitCode;
      }
    }

    let summary =
      typeof adapter.uninstallSummary === "function"
        ? adapter.uninstallSummary(result, ctx)
        : null;
    if (typeof summary !== "string") summary = defaultUninstallSummary(adapter, result);
    if (summary !== "") ctx.stdout.write(summary);
    printWarnings(ctx);
    return typeof result.exitCode === "number" ? result.exitCode : 0;
  }

  function status(opts) {
    const ctx = makeContext(adapter, overrides, opts);
    const mode = opts.scopeExplicit ? null : resolveAutoMode(adapter, opts, ctx, "status");
    if (mode && mode.conflict) {
      ctx.stderr.write(autoConflictError(adapter, mode, ctx));
      return 1;
    }
    opts = { ...opts, scope: mode ? mode.scope : opts.scope };
    const actual = resolveActualScope(adapter, opts.scope);
    opts = { ...opts, scope: actual.scope };
    ctx.dryRun = false;
    opts = applyProjectDir(opts, actual.scope, mode, ctx);
    opts = applyAutoDir(opts, actual.scope, mode);

    const targets = adapter.resolveTargets(opts, ctx);
    if (!targets || typeof targets !== "object" || !targets.root || !targets.statePath) {
      throw new Error("adapter.resolveTargets 必须返回包含 root 与 statePath 的对象");
    }
    if (!targets.scope) targets.scope = actual.scope;

    const { state, error } = loadStateFor(adapter, targets.statePath);
    ctx.state = state;
    ctx.stateError = error;
    if (error) ctx.warnings.push(error);

    const files =
      typeof adapter.statusFiles === "function"
        ? adapter.statusFiles(targets, state, ctx)
        : (state?.files ?? []).map((entry) => {
            const abs = resolveWithin(targets.root, entry.path);
            const existing = readTemplateExisting(abs, isBinaryRel(adapter, entry.path));
            let stateName = "missing";
            if (existing !== null) {
              stateName = hashContent(existing) === entry.sha256 ? "ok" : "modified";
            }
            return { path: entry.path, sha256: entry.sha256, state: stateName };
          });

    const bundledBinary = ctx.locateBinary();
    const skills = querySkillsStatus(ctx, targets, bundledBinary, state);
    const other = (
      typeof adapter.detectOtherScope === "function" ? adapter.detectOtherScope : defaultDetectOtherScope
    )(targets, ctx) || defaultDetectOtherScope(targets);

    let payload = {
      scope: targets.scope,
      root: targets.root,
      statePath: targets.statePath,
      installed: state !== null && files.some((f) => f.state !== "missing"),
      protocol: state?.protocol ?? null,
      version: state?.version ?? null,
      cli: state?.cli ?? "unknown",
      files,
      skills,
      otherScope: other,
    };
    if (typeof adapter.statusPayload === "function") {
      const replaced = adapter.statusPayload(targets, state, ctx, payload);
      if (replaced && typeof replaced === "object") payload = replaced;
    } else if (typeof adapter.statusExtra === "function") {
      const extra = adapter.statusExtra(targets, state, ctx, payload);
      if (extra && typeof extra === "object") payload = { ...payload, ...extra };
    }

    if (opts.json) {
      ctx.stdout.write(`${JSON.stringify(payload, null, 2)}\n`);
      printWarnings(ctx);
      return 0;
    }

    let summary =
      typeof adapter.statusSummary === "function"
        ? adapter.statusSummary(payload, targets, ctx)
        : null;
    if (typeof summary !== "string") {
      summary = defaultStatusSummary(adapter, payload, { state, error });
    }
    if (summary !== "") ctx.stdout.write(summary);
    printWarnings(ctx);
    return 0;
  }

  async function main(argv = process.argv.slice(2)) {
    const ctx = makeContext(adapter, overrides, null);
    // --version 在 parseArgs 之前：它不是子命令也不是 install 的选项。
    if (argv.length > 0 && (argv[0] === "--version" || argv[0] === "-v")) {
      ctx.stdout.write(`${adapter.version}\n`);
      return 0;
    }
    let opts;
    try {
      opts = parseArgs(adapter, argv);
    } catch (err) {
      if (err instanceof UsageError) {
        ctx.stderr.write(`${commandName(adapter)}: ${err.message}\n\n${commandUsage(adapter)}`);
        return 2;
      }
      ctx.stderr.write(`${commandName(adapter)}: ${err.message}\n`);
      return 1;
    }

    if (opts.help) {
      ctx.stdout.write(commandUsage(adapter));
      return 0;
    }

    try {
      switch (opts.command) {
        case "install":
          return install(opts);
        case "uninstall":
          return uninstall(opts);
        case "status":
          return status(opts);
        default:
          // parse 已经挡掉未知子命令；这里留一道结构性兜底。
          ctx.stderr.write(`${commandName(adapter)}: 内部错误：未知子命令 ${opts.command}\n`);
          return 1;
      }
    } catch (err) {
      ctx.stderr.write(`${commandName(adapter)}: ${err.message}\n`);
      return 1;
    }
  }

  return { install, uninstall, status, parse: (argv) => parseArgs(adapter, argv), main, adapter };
}

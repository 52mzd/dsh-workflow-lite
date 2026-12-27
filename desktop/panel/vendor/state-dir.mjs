// 运行时状态目录。
//
// 状态必须与包目录解耦：标准组合包装进 profile 的 node_modules，由 DSH 插件管理器
// 负责升级与卸载，包目录随时会被整体替换。把 active-repo / ui-state 写在包目录里
// 等于每次更新都丢一次面板状态。
//
// 根位置沿用旧安装器的中立目录（<DSH_HOME>/specrune/state）：老用户的状态原地可用，
// 迁移成本为零。

import { homedir } from "node:os";
import { join } from "node:path";

/** DSH 的 home 目录。DSH_HOME 权威；宿主没给时按桌面版的默认值回退。 */
export function dshHome() {
  const fromEnv = (process.env["DSH_HOME"] || "").trim();
  if (fromEnv) return fromEnv;
  const home = homedir();
  // 连家目录都取不到时不返回相对路径：那会把状态写进任意 cwd。
  return home ? join(home, ".dsh") : "";
}

/** 插件在 DSH home 下的私有根（状态与旧安装备份都在这里）。 */
export function specruneHome() {
  const home = dshHome();
  return home ? join(home, "specrune") : "";
}

/** 面板状态目录：`<DSH_HOME>/specrune/state`。取不到 home 时返回空串。 */
export function stateDir() {
  const root = specruneHome();
  return root ? join(root, "state") : "";
}

/** 宿主桥逐轮写入的「最近活跃仓库」信号文件。 */
export function activeRepoFile() {
  const dir = stateDir();
  return dir ? join(dir, "active-repo") : "";
}

/** 面板 UI 状态（收起集合、滚动位置等）。 */
export function uiStateFile() {
  const dir = stateDir();
  return dir ? join(dir, "ui-state.json") : "";
}

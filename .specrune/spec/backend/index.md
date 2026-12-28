# Backend Specs

> Only what the source cannot answer: why it is done this way, what is forbidden,
> and what breaks when a rule is crossed. Signatures, fields, env keys, error
> codes and counts are read from the code — copying them here only creates
> something that rots.

---

## Block shape

One constraint per heading; the heading ends in an anchor (`{#slug}`) so
`req:<file>#<slug>` can point at it. Two parts only:

- **Trigger** — when the block applies.
- **Constraint** — what must hold, and what breaks when someone crosses it.

## Example: atomic write {#atomic-write}

**Trigger** any path that writes a spec file or a build artifact.

**Constraint**
- Write a sibling temp file and rename it into place; never overwrite in place.
  A failure halfway leaves half a file, and the reader cannot tell it from an old
  one — there is no error to observe afterwards.

## Example: no leftovers on failure {#no-leftovers}

**Trigger** any failure path of a writer.

**Constraint**
- Remove the temp file when the write fails. A leftover reads as corruption, and
  req:backend/index#atomic-write is why the temp file exists at all.

## Sample assertion

A number a machine can re-check goes in an assert fence next to the prose, so
drift fails `specs --check` instead of reading like a fact:

```assert
has-count .specrune/spec/backend/index.md {#no-leftovers} 2
```

It counts non-overlapping occurrences of the literal in the target file. This
literal appears twice here — the heading above, and this line — which is why the
expected count is 2. Replace the path, the literal and the count with a fact this
project depends on, or delete the fence while there is no such fact.

## Files in this layer

One file until it stops fitting. Split after 16 KB, or when a second unrelated
subject shows up — and delete first: most of the time what goes is worth more
than what comes. Adding a file means adding a row here, and the row must
**link** the file, not merely name it in backticks: the gate reads markdown
links, so a backticked cell is not a row. Once this table has any row, a sibling
file that no row links is reported as an `index-orphan`.

| File | Covers | Status |
|------|--------|--------|
| [桌面会话](desktop-sessions.md) | 活跃项目预览、派发回执、共享会话归属与托管交接 | Active |

---

## How to Fill This File

1. Write what this project **actually does**, not what it should do. Quote real
   code as the example.
2. Delete any section this project has no answer for, and delete the example
   block once you have replaced it. If an assertion below counts an anchor of a
   block you removed, delete that assertion with it: a leftover count fails
   `specs --check` forever. An empty heading with "To be filled" under it is worse
   than a missing one — it teaches every reader that the file is not maintained.
3. Point at the file that owns a fact and state the rule; never copy a signature,
   a field list, an error table or a count. Those are source facts with no gate
   behind them: they read fine long after they stopped being true.
4. State a number a machine can re-check (a limit, a default) in an assertion
   fence next to the prose, so drift fails `specrune specs --check` instead of
   reading like a fact.
5. Keep history out of the body: the file's **last** section may be `## 附录` (or `## Appendix`);
   it is cut out on injection and left as a one-line pointer, so background and
   provenance stay in the file without costing every reader. Put the heading
   anywhere else and nothing is cut — the whole file is injected with a warning.

## 桌面宿主的安装来源 {#desktop-host-source}

**Trigger** 修改桌面版全局宿主的资源打包、状态检查或安装确认。

**Constraint** 把选择在线来源视为一次安装的明确授权。预览和应用须使用同一来源和版本，失败后由用户选择重试方式。只查看状态、卸载或更新共享技能不应触发下载，否则初次断网会连检查已安装插件都失败。原生服务控制包来源，按构建时的同一份摘要校验。注册给客户端的程序必须位于稳定的用户目录，避免移动应用或清理临时文件后 Hooks 和 DSH 链接失效。变更时联测 `native/internal/hostkit/kit_test.go`、`native/internal/panel/routing_test.go` 和 `native/internal/panel/hosts_integration_test.go`。

已装版本以本地安装记录为准。手工卸载可能留下停用标记，原生插件和宿主也可能独立升级。无法核实版本时显示未知，清单损坏时单独报告该宿主的错误，避免把内置版本当成已装版本，或将损坏的安装误判为空目录。回归见 `desktop/panel/host.test.mjs` 和 `desktop/panel/codex-plugin.test.mjs`。

来源为 desktop-host-access（2026-12-24）和 desktop-host-recovery（2026-12-25）。

卸载时，清单、选用状态和实际链接可能在不同时间消失。旧版标记包围的区段、共享设置和同名目录都不能证明整块内容属于宿主。旧版恢复要按项识别，预览与确认绑定同一配置快照，写入前备份，遇到未知归属、冲突或并发修改时停下。清理与重装分别确认，不能把保留冲突入口的安装报告为成功。旧版和其他插件混装的验证见 `native/internal/webstudio/dsh_legacy_integration_test.go` 与 `native/internal/panel/hosts_integration_test.go`。

来源为 dsh-legacy-host-compat（2026-12-26）。

DSH 解析组合包时可能先找到全局同名包。即使配置里的链接和版本完全正确，实际运行的仍可能是另一份插件。更换宿主包或客户端时，用隔离配置核对实际加载来源和模型可见的工具。核对全局与当前配置中的直接补丁，已确认归属的包也要另查当前客户端是否支持。pnpm 增删无命令的包也会清理同一配置中其他命令的链接，调用前需重新检查命令目录。遇到冲突时保留共享安装和用户配置。验证见 `native/internal/webstudio/dsh_plugin_integration_test.go` 与 `native/internal/webstudio/dsh_bundle_runtime_test.go`。

来源为 dsh-bridge-only（2026-12-26）。

Pi 和 OpenCode 的回执版尚未发布。构建时仅从指定的离线归档或版本缓存选择。安装器与工作流读取器核验同一套插件及平台 CLI，单独保留旧版安装资源。缺件、损坏或确认期间版本变化时停止，不能换用在线包或降级。升级前核实原安装来源。全局插件可注入稳定 CLI 路径，项目模板只能在本机安装记录中引用它。插件仍优先解析客户端的环境变量和 PATH，安装清单及模板匹配都不能证明实际加载、信任或活动。验证见 `native/internal/hostkit/receipts_test.go` 和 `native/internal/panel/hosts_integration_test.go`。

来源为 app-follow-integration（2026-12-27）。补充 req:backend/desktop-sessions#receipt-source。

旧 CLI 能成功输出阶段指南，却可能漏记步骤。工作台带有增强包时，任务绑定、关联操作和回执读取要使用同一套已校验的程序。关联任务的 Pi、OpenCode 子进程中，插件和直接输入的命令都要找到该程序。单独启动的客户端保留用户设置。只有未携带增强包的构建可沿用外部 CLI。确认期间程序更换或校验失败时停止操作。验证见 `native/internal/webstudio/task_program_test.go` 与 `native/internal/runner/interactive_env_test.go`。

来源为 12-28-studio-cli-binding（2026-12-28）。

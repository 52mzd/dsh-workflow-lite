# Review ledger

## Findings

### F1 · blocker · desktop/panel/codex-plugin.mjs:238-245,313-315
Evidence: PRD 要求保留用户设置。用真实 Codex CLI 和 170e1a5 的安装器在隔离目录安装旧版，在旧市场表或旧插件表新增 `custom_setting = "personal"`，或在 `[plugins."specrune@workflow-lite-local".settings]` 增加 `custom = "keep"`。调用本次安装器的 install() 均成功，但新增的用户设置消失。
- R1 open: 迁移前应检查两张表及其子表，遇到不属于安装器的内容时在执行 remove 前停止，保留原配置。
- Fix1 fixed: 市场和插件表只接受可核对的字段，遇到额外设置或子表时在调用 CLI 前停止。
  Proof: desktop/panel/codex-plugin.test.mjs:266 在修复前给旧市场增加 custom_setting，迁移未拒绝，断言 Missing expected exception。修正后同一用例连同插件键、子表均通过。
- R2 verified: 旧市场和插件上的额外设置、插件子表均触发保护。分别在隔离目录验证，原配置逐字节未变。

### F2 · blocker · desktop/panel/codex-plugin.mjs:119-129
Evidence: 真实 Codex CLI 接受 `["marketplaces".specrune]` 加 `source_type = "local"` 和 `source = "/foreign"`。当前表识别漏掉此写法，install() 改写了外部路径后报回退失败。相反，已有 `[mcp_servers.specrune.env]` 的用户可以正常安装旧版，迁移时却报「无法核对 Codex 配置」，因为冲突匹配没有限定所在的表。
- R1 open: 仅按所属表识别插件和市场键，识别或安全拒绝等价的 TOML 引用、内联和点分写法，避免改动外部登记及误拒无关设置。
- Fix1 fixed: 按所属表判断冲突，拒绝同名市场的非标准写法，同时允许同名 MCP 服务。
  Proof: desktop/panel/codex-plugin.test.mjs:256 在修复前用带引号的外部市场运行，断言 Missing expected exception。修复后拒绝覆盖并保留原文，同名 MCP 环境配置可正常安装。
- R2 verified: 带引号和点分的外部市场写法均在修改前被拒绝。同名 MCP 的 env 表不再阻止旧市场迁移，配置保持原样。

### F3 · major · desktop/panel/codex-plugin.mjs:392-400
Evidence: design.md 第 1 步要求其他来源的启用项阻止重复安装。隔离配置中已有 `[plugins."specrune@other-supplier"]` 和 `enabled = true`，真实 CLI 追加 `specrune@specrune` 后两个启用项并存。当前检查只覆盖独立安装器使用的一个固定来源。
- R1 open: 预览与执行时核实其他市场的同名插件，已启用时停止，孤立的已禁用登记不应阻止操作。
- Fix1 fixed: 核对任意来源的同名启用项，保留已禁用的独立条目。
  Proof: 在隔离副本中禁用 desktop/panel/codex-plugin.mjs:173 的其他来源检查，desktop/panel/codex-plugin.test.mjs:256 在 other-supplier 条目报 Missing expected exception。原文件测试通过且暂存差异未变。
- R2 verified: 其他来源的同名启用项阻止操作。单独禁用项保留，目标插件可正常启用。

## Rounds

### Round 1 — 2026-12-26
Diff: git diff --cached 170e1a5
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3
Verified: none
Notes: 已读 PRD、设计与核查清单。git diff --cached --check 和四个模块的 Prettier 检查通过。启用真实 Codex CLI 的插件和宿主 Node 测试 18 项通过。隔离实测旧信任项保留且未转移到新 ID。以上三项由额外隔离用例复现。仅在 macOS 运行，未独立实测 Windows。
Verdict: red

### Round 2 — 2026-12-26
Diff: git diff --cached 170e1a5 (codex-plugin.mjs d70375a, codex-plugin.test.mjs 235f8ca)
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3
Notes: 核对三项修复证据。以真实 Codex CLI 在 10 个独立临时目录复验旧设置、外部市场、同名 MCP 与其他来源、旧信任项，符合预期。Node 插件及宿主测试 20 项通过，无跳过。Go TestInstallRoutes、四个模块的 Prettier 检查和 git diff --cached --check 均通过。仅在 macOS 执行，Windows 交由 CI 核验。
Verdict: green

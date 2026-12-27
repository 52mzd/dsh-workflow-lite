# Review ledger

## Findings

### F1 · major · Ring Desktop/main.js:152,206-208
Evidence: PRD 验收 2、4 要求离开能收起且移回能再次展开。Chromium 1440 × 900，初始小环中心 (1351,432)，悬停展开后移至 (9,100) 停 1110 ms，直接返回小环中心再停 1140 ms，仍为 rest。Esc 时鼠标已经移到环外也会复现。每次收回都把 blocked 设为 true，收回后必须多收到一次环外移动事件才解锁。回到小环过程中若仍在收起动画里也不会安排新的展开。
- R1 open: 按收回时指针是否仍在目标小环上决定是否抑制，并在动画结束时重新检查中途进入的指针。回归要覆盖直接移回和停留不动时不立即重开。

### F2 · major · Ring Desktop/main.js:117-118,185
Evidence: PRD 验收 3 要求回看不强跳。点 Workflow Lite → 全部 9 次 → 1.1 需求探索 → 步骤对话 → 时间轴「收起」，正文从 19:31:59 的 Codex 需求直接跳到 19:42:36 的 DSH 复审。收起分支在所选记录早于最后四条时主动 select(current.k)。
- R1 open: 收起时间轴仅调整显示条目，保留正在查看的执行及原文。明确点「回到实时」再转到最新记录。

## Rounds

### Round 1 — 2026-12-22
Diff: 独立原型 Ring Desktop 及 preview.html，对照 Ring Observatory 原型和本任务 PRD。仓库中已有的应用改动不在范围内。
Reviewer: specrune-check
Candidate: red
New: F1, F2
Verified: none
Notes: Node 语法检查通过。Chromium 实测短暂移入不触发，三态可操作，点击项目后 Esc 可回锚点，快速切换可反向收起，首审与复审对话有别，拖动转自由视角且滚轮缩放有效。674 × 800 减少动态效果可换边后再次打开并按 Esc 回位。无真实会话访问，设计决策保留在原型任务。

### 修复记录
- F1 fixed · main.js:143,198-225。收回动画中允许重新进入，按实际指针决定阻止状态。regress.py 在 1440 × 900 直接移回、动画中移回、Esc 后保持不动均通过。
- F2 fixed · main.js:116-125,186。最近四条随选中项移动，收起只改变可见窗口。regress.py 实际比较收起前后 1.1 的对话正文相同，手动回到实时达到复审。

Proof: F1 在修复前的 HTML 中执行 regress.py 第 4 行，直接移回后等待 4 秒仍未出现 peek，修复后同一用例通过。F2 初轮 Chromium 实测收起导致 19:31:59 的 1.1 被替换为 19:42:36 的复审，修复后用同一操作逐字校验对话正文并确认仍为 1.1。
Proof: F1 · Ring Desktop/regress.py:4，修复前在同一浏览器实例直接移回小环，断言 4 秒内应出现 peek，实测 Locator.wait_for 超时。修复后同一用例通过。
Proof: F2 · Ring Desktop/main.js:185（修复前）和 Ring Desktop/regress.py:8-12，首轮实测收起时预期保留 19:31:59 的 1.1 对话，实际变成 19:42:36 的 2.2 复审，正文不相等。修复后显示原时间和原文，手动回到实时才跳转。

### Round 2 — 2026-12-22
Diff: 独立原型 Ring Desktop/main.js 和 preview.html，对照首轮问题及修复证据。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2
- F1 R2 verified · main.js:143,198-225。regress.py:2-4,13-17 直接重入、收起途中再次进入、Esc 后原地停留均符合预期。Esc 后锚点与初始坐标一致。
- F2 R2 verified · main.js:116-126,185-186。regress.py:6-12 收起时间轴前后的 1.1 正文逐字相同，点击回到实时后显示第二轮。
Notes: Node 模块语法检查通过。在临时目录使用同一预览与测试脚本运行 python3 -u verify.py 1440 900 regress.py，Chromium 返回 reopen and hold OK，退出码 0。未发现新增 blocker 或 major。交互提案仍属独立原型，保留在任务记录中。

Verdict: green

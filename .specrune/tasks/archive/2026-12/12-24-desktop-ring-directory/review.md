# Review ledger

## Findings

### F1 · major · native/internal/launcher/observatory_directory.go:111
Evidence: design.md 要求导航不修改保存的模式。点「伴随」→「所有项目」→任意项目行，`o.enter` 在 `native/internal/launcher/arc_desktop.go:372` 调用 `o.switchTo(replay)`，第 48 行将 `modeKey` 持久化为 `replay`。重启时第 41 行读取的模式已丢失「伴随」。右侧「查看流程图」、项目刻字和放大已选预览也经过 `o.enter`。现有 `TestDirectoryOverflowAndModes` 只在打开后直接关闭索引。
- R1 open: 将进入项目所需的临时回溯视图与用户明确选择模式时的存储写入分开。回归测试应在选项目后检查 `app.Storage().GetItem(modeKey)`。

### F2 · blocker · native/internal/launcher/orbit_gesture.go:87
Evidence: PRD 要求保留原生降级，按所选项目进入。无 WebView 的初始预览，两个项目 A、B，当前项目 A。悬停 B 超过 135 ms 后双击星环圆心。圆心没有项目目标，初始倾角 0.26 时最近星团距圆心约 0.332 个半径，大于 `native/internal/launcher/stellar_scene_draw.go:127` 的 0.24。第一击在 `native/internal/launcher/stellar_scene.go:132-137` 将空目标替换为 A，`native/internal/launcher/stellar_scene_desktop.go:69-72` 与 `orbit_gesture.go:62-63` 立即调用 `choosePeek(A)`，清掉 B 的轮次。第二击 `expandPreview` 第 102–115 行打开 A。若从未预览过项目，也会误入 A，绕过第 118–120 行索引分支。Web 预览在 `native/internal/launcher/orbit_scene.go:111-115` 对空目标不改变选择。
- R1 open: 原生预览的空点应保留现有选择。补充含项目的原生圆心双击、选中轮次及无选择回到索引的回归测试。现有 `TestOrbitPreviewGripAndAnchor` 和 `TestOrbitPreviewSnapAndContinuousZoom` 使用空项目列表。

## Rounds

### Round 1 — 2026-12-24
Diff: working tree vs HEAD ad1d090, native/internal/launcher only, including observatory_{directory,now}{,_test}.go
Reviewer: specrune-check
Candidate: red
New: F1, F2
Verified: none
Notes: 无既有审查记录。已读 prd.md、design.md、check.jsonl 所列规范及 folios.js 的 overview 分支。未提供独立 implement.md。包内 `go test -tags=upstream -count=1 .`、`go vet -tags=upstream .`、相关场景 `go test -race`、`gofmt -l` 和 `git diff --check HEAD` 通过。两项问题依据事件路径与拾取几何复核。依委派范围未操作 GUI，运行中 App 的验收由主会话核实。

### Fix1 — 主会话提供的修复前测试记录

以下断言摘自修复方提供的 `/tmp/index-followup.log`，对应 `native/internal/launcher` 包。行号保留当时版本。

- F1 Fix1 fixed: 项目导航临时显示回溯，只有模式按钮保存偏好（needs a fresh round）。
  Proof: `TestDirectorySelectionDoesNotSaveMode` 在修复前失败，`observatory_directory_test.go:183: navigation replaced preferred layout with "replay"`。
- F2 Fix1 fixed: 原生预览收到空目标时保留项目和轮次（needs a fresh round）。
  Proof: `TestDirectoryNativeExpandPreview` 的 none、project、visit 三种情形在修复前均失败，`observatory_directory_test.go:219: expanded to page "list" project "/project" visit ""`。

### Round 2 — 2026-12-24
Diff: working tree vs HEAD ad1d090, native/internal/launcher only, 18 tracked files plus observatory_{directory,now}{,_test}.go
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2

- F1 R2 verified: `native/internal/launcher/arc_desktop.go:46-60,379,393` 将项目导航与模式保存分开，收起时恢复保存值。新跑 `TestDirectorySelectionDoesNotSaveMode`，选项目后显示回溯步骤，存储仍为 ambient。
- F2 R2 verified: `native/internal/launcher/stellar_scene.go:132-135` 将空拾取原样传递，`stellar_scene_desktop.go:69-76` 在预览时忽略空拾取。新跑 `TestDirectoryNativeExpandPreview` 的 none、project、visit 均通过，双击分别打开索引、第二个项目和该项目的指定轮次。现断言在 `observatory_directory_test.go:222-223`。

Notes: 已读更新后的 PRD、设计及 check.jsonl 所列两份规范。对照 folios.js 的 overview、moon.js 的 emblem(0, phase) 与 peek.css，复核了只读会话、长列表、小屏及超宽屏、满月前后细节和横排双列渐隐层。画布禁用指针事件，叠排不加衬底。包内 `go test -tags=upstream -count=1 .`、`go vet -tags=upstream .`、目录、月相、悬停及投影拾取相关 `go test -race`、`gofmt -l` 和 `git diff --check HEAD` 通过。未操作 GUI，运行中 App 的实际穿透和外观由主会话验收。

## 主会话验收

Verdict: green

macOS arm64 签名校验通过。在运行的 App 内实际收起并查看月相，再展开中星环，核对项目菜单衬底，进入「所有项目」查看透明双栏，点击「查看流程图」后看到当前 Codex 任务的八个步骤。执行轨迹有实现、审查、修复和复审。再次收起后月相图标可见。
全量 Go 测试、launcher 的 vet 和重点竞态测试、五项宿主集成测试通过。DSH 跟随使用隔离目录中的会话记录。第二列衬底、渐隐范围和点击区域用 NSGo 渲染与事件属性测试核对，未在其他操作系统手动验收。

# 星环对话连续阅读审查

## Findings

### F1 · blocker · native/internal/webstudio/launcher_dialogue.go:66

Evidence: PRD 要求每次新选择独立验证，旧访问和计时器不能延续到新选择，阻塞时必须能退出加载。按当前差异追踪有两条路径。

- 从最近记录打开 2.2 的某个时间点，该次记录已失效，另有可读的 2.2。此时 `ring/step_dialogue.go:127–132` 返回带提示的空轮次，`launcher_dialogue.go:144–148` 将界面的 Round 和 At 都写成 0，轮询闭包还保留原来的 At 或 Token。点击对话标题（`launcher/observatory_reader.go:55`）会选取这个步骤的最新轮（`webstudio/launcher_actions.go:188–189,219–221`），其 Round 和 At 同为 0。第 66 行提前返回，重试仍查原记录，无法打开已存在的最新轮。
- 用 `previewGate.drain` 阻塞首次 `step 2.2`，推进 12 秒至超时，再点同一标题并继续阻塞 12 秒。第 104 行已结束旧计时器，第二次选择把 Loading 设回 true，第 66 行跳过新计时器，旧读取返回前第 148 行也不会安排重试。此时界面会一直停在加载中。
- R1 open: 区分用户主动重选和项目刷新，重选时取消原选择并重新计时，继续复用同任务解析器。补测失效访问后重选最新轮，以及超时后原请求仍阻塞时重选。以上为代码路径核对，现有测试未覆盖这两次重选。
- Fix1 fixed: `native/internal/webstudio/launcher_actions.go:221` 在有效点击后直接调用 `launcher_dialogue.go:70–93`。每次取消上次选择、保留同任务读取器，重新验证访问并启动独立的 12 秒计时。即使加载状态完全相同也会发起新选择，监控刷新仅核对当前选择是否仍然有效。
  Proof: red first — 修复前运行 `cd native && go test ./internal/webstudio -run '^TestLauncherDialogueReselect' -count=1 -v`。`native/internal/webstudio/launcher_dialogue_test.go:149` 的 `TestLauncherDialogueReselectAfterStaleVisit` 要求重选后显示第 2 轮「复审中」且只投影一次，实际仍为第 0 轮、无消息。`launcher_dialogue_test.go:184` 的 `TestLauncherDialogueReselectBlockedStep/after-timeout` 要求重选 12 秒后退出加载且提示超时，实际 Loading=true。`launcher_dialogue_test.go:175` 的 `while-loading` 要求重选后第 11 秒仍在加载，实际已被旧计时器判为超时。修复后三处断言在 `-race -count=20` 下均通过。

- R2 verified: 已对照 Fix1 的三处失败断言和 carry2 → carry3 差异。主动重选经 `native/internal/webstudio/launcher_actions.go:221` 进入 `launcher_dialogue.go:70–93`，取消旧选择并独立设置请求和计时器。项目刷新只按第 55–65 行核验选择。快照上独立运行 `go test -race ./internal/webstudio -run '^TestLauncherDialogueReselect' -count=20` 全部通过。失效记录可重选最新轮，首次加载中和超时后重选均获得完整的 12 秒等待时间。

## Rounds

### Round 1 — 2026-12-24
Diff: 981fe6513d2306cce65e102379e551465e90ef6c → f772fec9f9f3015df63baa3246503ac453c7fc4e（已与 carry2.diff 比对，共 5 个文件）
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none
Notes: gofmt、git diff --check、go vet 通过。开启竞态检测后，预览与完整对话定向用例通过 5 次，MonitorDialogue 和带 upstream 标签的 TestLauncherDialogueThroughWorkflowHost 各通过 3 次。复核 carry2-go.log 及 Codex、DSH 实测日志，Codex 预览后打开与换轮耗时 97–169 毫秒，DSH 耗时 65–74 毫秒。只写入本评审记录。

Verdict: red
已确认 F1 的两个路径，需要补测主动重选并复核。

### Round 2 — 2026-12-24
Diff: 981fe6513d2306cce65e102379e551465e90ef6c → b8a4ae9912266bd2acc593dc35e43f599b31c3aa（已核对 carry3.diff、快照及工作区内的 6 个任务文件）
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1
Notes: gofmt、git diff --check、go vet ./internal/webstudio 和 specrune specs --check 通过。开启竞态检测后，预览与完整对话用例随机顺序通过 10 次，MonitorDialogue 通过 5 次，带 upstream 标签的 TestLauncherDialogueThroughWorkflowHost 通过 3 次。复核 carry-reselect.log 与 carry-dsh-reselect.log，Codex 预览后打开和换轮用时 100–162 毫秒，DSH 用时 9–67 毫秒，收起后无残留消息和对话读取器。carry3-go.log 中 TestWKWebViewRing 首次报告 ResizeObserver 循环，repeat-wkview.log 的独立复跑连续通过 4 次，carry3-verify.log 的整套复跑也通过。本轮只写入评审记录。

Verdict: green
主会话确认修复与复核快照一致。整套 Go、vet、竞态、上游和 WebKit 集成复测通过。已在最终签名构建中由第二轮读取中点击标题进入最新一轮，再次往返第二、第三轮，确认无消息提示与对话正文互不残留。

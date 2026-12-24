# Review ledger

## Findings

### F1 · major · native/internal/webstudio/spring.go:97–116

Evidence: PRD 要求按任意键入场，长按不能把输入传给工作区。NSGo v0.7.0 的 `internal/platform/windows/services.go:271–283,316–326,473–498` 和 `internal/driver/keycodes.go:79–81` 表明 Windows 可以只报告物理键码，例如 Insert 和 Pause。`core/tree.go:4031` 将空键名和物理键码原样交给视图，`core/keys.go:173–177` 在键名为空时也返回空快捷键。开屏将其视作单独的修饰键，消费后直接返回，没有开始入场。另一个症状是主键盘和数字键盘的回车同名，按住两者再松开其中之一会提前删除唯一的 `held["enter"]` 条目。

- R1 open: 在已收到 `studio_chrome` 的开屏上向 `keyDown` 和 `keyUp` 传入 `core.KeyEvent{Code: "Insert"}`，当前代码在第 103 行直接返回，播放和等待状态保持不变。建议显式识别修饰键，按物理键码跟踪按下和释放，缺失时回退至键名。补测仅有键码的普通按键、两个回车的交叠按下与分别释放，保留系统退出。
- Fix1 fixed: `native/internal/webstudio/spring.go:97–137` 按物理键码跟踪按下与释放，缺少键码时用键名。单独按修饰键仍停留在开屏，系统快捷键和长按超时处理保持原样。待复审。
  Proof: red first — 在 `native` 运行 `go test -count=1 -run '^TestSpringPhysicalKeys$' -v ./internal/webstudio`，修复前 `spring_test.go:179` 的 Insert、Pause 仅有键码时均未触发入场，`spring_test.go:194` 在小键盘回车仍按住时已解除输入保护。修复后重跑同一命令，以上三项和修饰键用例均通过。开屏专项测试及同范围 `-race` 通过，覆盖长按、按键释放丢失和系统退出。

## Rounds

### Round 1 — 2026-12-25

Diff: 仅核对本任务 11 个文件的增量，`changes.diff` SHA-256 为 `fdc34ebd82ba0b1c2d623ef925ded5c8f4cce14e754adf51c435b059d19be217`，工作树与 `scope.sha256` 全部相符。未计入此前其他改动。
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none

检查记录

- 本轮独立执行 `go test -count=1 -run '^TestSpring' ./internal/webstudio` 及同范围 `-race`，均通过。启动与并发计数测试额外连跑 25 次通过。`go vet ./internal/webstudio`、改动 Go 文件的 gofmt 核对、构建脚本语法及 Prettier 检查通过。
- ffprobe 确认影片含 8 秒 1920×1080、60 fps 的 H.264 画面及 8 秒 48 kHz 双声道 AAC，贺图尺寸一致。源文件、开发资源与 macOS arm64、Windows x64 和 arm64 打包资源摘要一致。macOS 包通过 `codesign --verify --deep --strict`。媒体位于编辑器和监控的网页资源目录之外，未变更网页访问权限。
- 查看主会话已有的隔离启动、按键和星环检查记录。四次启动的计数文件数为 1、2、3、3，第一次托盘唤回后仍为 1。本轮未启动 GUI 或重新打包，Windows 原生画面未验证。F1 的证据来自实际依赖和调用路径，现有专项用例未覆盖仅有物理键码的事件。

Verdict: red

### Round 2 — 2026-12-25

Diff: 仅核对开屏 11 个文件的增量。独立比对基线工作树的 `git diff` 与 `changes.diff`，SHA-256 均为 `0d3841c57af114038582f1dba9a51b6677bdcb8da1b476fc3a2b7e41b24f5e9a`，当前 11 个文件逐一通过 `scope.sha256` 校验。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1

- F1 · R2 verified: 核对 Fix1 的失败断言、NSGo v0.7.0 的 Windows 事件分发和 `native/internal/webstudio/spring.go:97–137`。按下、释放都优先取物理键码，缺失时回退至键名，单独的修饰键保持开屏。独立运行 `TestSpringPhysicalKeys`，`spring_test.go:162–216` 的 Insert、Pause、两种回车交叠和修饰键共四组通过。
- 在 `native` 独立执行 `go test -count=1 -run '^TestSpring' ./internal/webstudio` 及同范围 `-race`，均通过。启动上限、并发计数和物理按键用例另连跑 10 次通过。`go vet ./internal/webstudio`、gofmt、构建脚本语法、Prettier 和限定增量的 `git diff --check` 均通过。
- 核对正式入口、托盘、退出和两种工作区的调用链。第四次在访问媒体前返回。ffprobe 检出 8 秒 1920×1080、60 fps H.264 和 8 秒 48 kHz 双声道 AAC。源文件、开发目录与 macOS arm64、Windows x64 和 arm64 的影片及贺图摘要相符。macOS 包通过 `codesign --verify --strict --deep`。
- 复查主会话隔离环境的 `jinrong.log`、贺图与转场截图、`keys.log` 和媒体故障记录，四次启动分别保留 1、2、3、3 个标记，首次唤回仍为 1。Windows 两架构的 CrossOver 专项测试日志均通过。本轮未启动 GUI 或重打包。macOS 实机使用静音副本，未实听正式包音轨，Windows 原生画面未验证。

Verdict: green

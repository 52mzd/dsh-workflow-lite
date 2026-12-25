# Review ledger

## Findings

### F1 · blocker · native/internal/launcher/orbit_gesture.go:89

Evidence: PRD 要求未钉住时移出自动收为月相。双击从回溯返回中等星环时，原生降级路径会卸载旧环，未经过新环或面板直接移出时，预览仍会一直展开。见 `arc_desktop.go:212–223`，回溯的原生环未绑定预览移出回调。切换页面时 `ring_hover.go:105–116` 取消原定时器，离开时需要的收起定时器仅在 `ring_hover.go:76–88` 建立。现有 `orbit_gesture_test.go:211–225` 仅用 WebView，并在移出前先悬停图钉。

- R1 open: 在独立 HOME 用 `go test -overlay` 注入 `TestReviewReturnWithoutReenteringPreview`，模拟 WebView 报错降级。初始未钉住，悬停回溯环，间隔 250 毫秒双击，等 420 毫秒后直接移出，等待超过收起延迟和动画时间。常规和减少动态效果两种设置各复测两次，图钉均显示「固定预览」，夹具 `zz_return_review_test.go:53` 均得到 `[peek]`，预期 `[peek compact]`。正常 WebView 对照均通过。建议覆盖离开旧环后未进入新面板的路径，保留移入取消和显式钉住的行为。
- Fix1 fixed: `native/internal/launcher/orbit_gesture.go:77–98` 在双击离开仍有鼠标悬停的原生回溯环时，由持续存在的星环视图启动原有收起计时。旧环卸载不会取消计时，进入新环或面板会取消计时。已钉住时保持展开，WebView 仍沿用自身的鼠标进出事件。待复审。
  Proof: 隔离 HOME 下，修复前 `TestReviewReturnWithoutReenteringPreview` 的 native-reduced 和 native-animated 均只收到 `[peek]`，新增 `TestOrbitNativeReturnHover/leave_directly` 模拟 WebView 报错降级后也停留在 `peek`。修复后两组共 8 个子用例通过，含直接移出、移入新环、移入面板、固定及正常 WebView 对照。`go test -mod=readonly -count=1 ./internal/launcher` 和两轮定向 `-race` 测试通过。记录见 `pin-f1-before.log`、`pin-f1-after.log`、`pin-f1-race.log`。

## Rounds

### Round 1 — 2026-12-25

Diff: 逐文件重建调度方提供的基线差异，与 `full.patch` 的 20 个文件完全一致。
Reviewer: specrune-check
Candidate: red
New: F1
Verified: none

检查记录

- 独立 HOME 下，`go test -mod=readonly -count=1` 的 launcher、webstudio 节日和监控专项用例通过。变更中的 Go 文件通过 `gofmt -l` 检查，打包脚本通过 `node --check`。上述临时降级复现用例单独执行。
- 复核 `splash-before.log`、`splash-after.log`、`pin-before.log`、`anchor-before.log`、`anchor-after.log` 的回归证据。复核 `pin3-final.log`、`final-capture.log` 和 `quota.log` 的 Mac 隔离启动、播放及计次记录。
- macOS ARM64 与 Windows x64、ARM64 构建目录和暂存目录均仅包含同一份新年影片、贺图，SHA-256 与仓库原件逐一吻合。影片包含 8 秒 H.264 视频及 AAC 音轨。核对程序架构、Mac 签名和 `zip-current.log` 的两份 Windows 压缩包验证记录。未运行 Windows 实机界面。

Promote: 全桌面监控只有显式图钉操作改变持久偏好。临时展开与窗口层级独立，重开按偏好恢复月相或中等预览。补充现有约定 → frontend/index#studio-appearance，关联 frontend/index#monitor-hover。

Verdict: red

主审复测：独立复跑降级夹具，常规与减少动态效果均停在 [peek]，确认 F1。

### Round 2 — 2026-12-25

Diff: 对照 baseline 逐文件重建的 20 个变更与 full.patch 相同，inputs-before.sha 所列 20 项全部匹配。同时复查 clean/ 中不依赖托盘的独立版本。
Reviewer: specrune-check
Candidate: red
New: F2
Verified: F1

#### F1 · R2 verified · native/internal/launcher/orbit_gesture.go:77–98

已核对 Fix1 的 Proof、pin-f1-before.log、pin-f1-after.log 及 r1after.log。在独立 HOME 复跑原夹具 TestReviewReturnWithoutReenteringPreview 及新增 TestOrbitNativeReturnHover，8 个子用例全部通过。原生回溯环卸载时，双击路径在仍存活的场景上启动离开计时。直接移出可收起，移入新环或面板可取消，钉住时保持展开。

#### F2 · blocker · native/internal/launcher/ring_hover.go:35–38

Evidence: PRD 要求未钉住时移出自动收为月相。已展开的预览内，当前悬停的面板或星环被刷新卸载后，直接移出仍停在 peek。面板只通过 OnMouseLeave 通知收起，原生和 WebView 的命中区域也仅在离开或拖动结束时通知。旧节点卸载会丢失离开事件，悬停时取消的收起计时没有重新启动。见 ring_hover.go:62–88、orbit_gesture.go:174–195。此路径没有双击或页面切换。

- R2 open: 在独立 HOME 中从月相悬停展开，指针停留 1 秒，确认图钉标签为「固定预览」。触发下列刷新后直接 HoverOut，再等 1560 毫秒。8 个子用例均得到 peek，预期 compact。常规与减少动态效果都已复现。
  - TestR2Refresh 在第二个临时项目上悬停后移除该项目。旧行范围为 y=201–262，新列表到 y=201 结束。WebView 和原生各两例失败。peek_menu.go:39–54 会按项目列表重建面板。实际项目消失的入口见 webstudio/launcher.go:294–311。
  - TestR2RefreshRing 在原生中等星环上悬停后移除临时项目，扇区命中区域随之重建，见 stellar_scene_desktop.go:47–64,86–87。两例失败。保留命中区域的 WebView 对照通过。
  - TestR2RendererFailure 在已有有效投影的 WebView 环上悬停，发送 error 切到原生环，见 arc_desktop.go:208–224。两例失败。
  - 未刷新或重新移入其他面板再离开的对照均通过。建议在悬停目标卸载时释放当前悬停状态，复用现有延迟和钉住判断，并允许移入新目标取消计时。避免给透明根容器加监听。
  - 临时夹具保留供下轮复验。在 native 目录使用隔离 HOME 运行 `go test -mod=readonly -count=1 -overlay "$R2_FIXTURES/r2all.json" -run '^TestR2(Refresh|RendererFailure)' -v ./internal/launcher`。断言在 zz_review_r2_test.go:77、zz_review_r2_ring_test.go:77 和 zz_review_r2_error_test.go:80。

检查记录

- 独立 HOME 下，launcher 全套与 webstudio 的节日、图钉、监控专项测试通过。clean/ 同类定向测试通过，已复查 clean-native.log。go vet、gofmt -l、node --check 通过。上述临时复现另行执行。
- 核对 newdefault-before/after.log、pin-default.log、pin-restored.log 和拖动测试。默认月相按预览中心下移，在 1920×974 工作区中窗口位于 (1836,222)，自选位置 (1576,275) 重启后保留。新锚点仅适用于未保存位置的月相。
- 核对 final-capture.log、quota.log、zip-current.log。逐一验证构建暂存目录、三份构建目录、交付 Mac 应用和两个 Windows ZIP 均只有新年影片和贺图，SHA-256 与仓库原件相同。影片含 8 秒 H.264 与 AAC 音轨。Mac ARM64 签名、两份 ZIP 的 CRC、PE 架构及交付清单校验通过。未运行 Windows 真机界面。

Promote: 沿用 R1 的 frontend/index#studio-appearance 与 frontend/index#monitor-hover 建议。

Verdict: red

主审复测 R2 的两组夹具确认六例失败。另将移出提前到刷新前 140 毫秒，六例仍停在 peek，说明启动过的定时器也会随被替换的视图销毁。需覆盖这两种顺序。

- Fix2 fixed: `native/internal/launcher/ring_hover.go` 由持续存在的菜单作用域持有计时器。只有当前悬停的面板、相机或星环移出或卸载时才启动宽限，移入其他目标会取消，已钉住时保持展开。项目、轨迹、对话列与原生星环在内容刷新时保留命中区域，WebView 降级时释放旧环和相机的悬停状态。待复审。
  Proof: 隔离 HOME 下，修复前 R2 原夹具失败 8 例，先移出 140 毫秒再刷新失败 6 例，轨迹与对话夹具失败 5 例。修复后三组分别通过 20、16、10 例，原夹具另有 4 个不适用的原生对照按设计跳过。新增 `TestPeekHoverAcrossRefresh`、`TestPeekRendererUnmountReleasesHover` 在修复前的代码上失败 7 例，修复后 10 例均通过，覆盖保留行、移除行、原 560 毫秒期限、钉住和跨目标重入。F1 两组共 8 例、工作树与独立版本的 launcher 全套、两轮定向 `-race`、`go vet` 和格式检查通过。记录见 `pin-f2-before.log`、`pin-f2-regression-before.log`、`pin-f2-after.log`、`pin-f2-package.log` 和 `pin-f2-race.log`。

### Round 3 — 2026-12-25

Diff: 按 baseline 逐文件重建 26 个文件的差异，与 full.patch 逐字节相同。inputs-before.sha 的 26 项全部匹配。另检查 clean/ 中独立于工作区托盘的版本。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2

#### F1 · R3 verified · native/internal/launcher/orbit_gesture.go:77–98

核对 Fix1 的 Proof 和 pin-f1-before.log、pin-f1-after.log。独立 HOME 复跑 TestReviewReturnWithoutReenteringPreview 与 TestOrbitNativeReturnHover，8 例均通过。原生降级后双击返回，直接移出会收起，移入新环或面板可取消收起，已钉住时保持展开。

#### F2 · R3 verified · native/internal/launcher/ring_hover.go:42–72,87–134

核对 Fix2 的 Proof 和 pin-f2-before.log、pin-f2-regression-before.log、pin-f2-after.log。收起计时由菜单作用域持有，卸载当前悬停目标会释放悬停，跨目标移入可取消计时。独立 HOME 下用 go test -count=1 -mod=readonly -overlay 复跑原夹具，项目刷新与渲染降级通过 20 例，4 个不适用的原生对照按设计跳过。先移出再刷新通过 16 例，轨迹与对话通过 10 例。仓库新增 TestPeekHoverAcrossRefresh 和 TestPeekRendererUnmountReleasesHover 的 10 例均通过。

检查记录

- 工作区与 clean/ 的 launcher 全套、webstudio 节日与监控专项、go vet 均通过。工作区定向 -race、变更文件 gofmt -l 和 node --check 通过。复查 clean-native.log、clean-race.log、repeat-final.log。工作区覆盖模拟托盘，独立版本覆盖关闭与侧栏重开。
- 核对 updated-*.log、pin-default.log、pin-restored.log 的 Mac 隔离验证。原生暂停按钮重挂时，无窗口模拟器需补同坐标命中才能模拟系统的静止指针复查。按同一位置复查后，原生与 WebView 的 6 个测试均通过。qa-pause.log 和前后截图证实 Mac 原生按钮由暂停切到播放，静止时保持展开，移出后恢复原月相位置。
- 核对 delivered-capture.log、delivered-quota.log 的隔离播放和计次记录，实际用户记录未变。复核构建暂存目录、三个构建目录、交付 Mac 应用与两份 Windows ZIP 的节日资源，均仅含新年影片和贺图，SHA-256 与仓库原件一致。影片含 8 秒 H.264 和双声道 AAC 音轨。Mac ARM64 签名与交付清单通过，两份 ZIP 各 100 个文件与构建目录逐一相同，CRC 和 PE 架构正确。复查 windows-final.log 和 monitor-every.log，Windows x64、ARM64 在兼容环境下通过测试，未验证 Windows 真机界面。

Promote: 沿用 R1 的 frontend/index#studio-appearance 和 frontend/index#monitor-hover 建议。透明监控的收起定时器应由持续存在的菜单持有，当前悬停目标卸载时也要释放悬停。

Verdict: green

主审确认 F1、F2 已通过复验。另用两组位置运行六次 Mac 启动测试，并验证项目消失、保留行悬停、快速重入、原生暂停后停留与移出。最终包的四次开屏测试依次产生 1、2、3、3 条独立计次记录。完整范围与限制见 verification.md。

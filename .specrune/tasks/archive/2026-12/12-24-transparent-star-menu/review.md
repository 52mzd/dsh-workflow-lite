# Review ledger

## Findings

### F1 · minor · native/internal/launcher/peek_menu.go:40

Evidence: 空项目时「添加项目」的加号仍用 `glyph`，普通模式下颜色为 `#cedce8`，与纯白桌面的对比度约 1.40∶1。`TestMoonColdToolsAndEdgeClearance` 确认空项目预览会显示这个按钮。其余预览图标已采用 `o.peekGlyph`。

- R1 open: 建议加号也使用 `o.peekGlyph`，并在 `TestPreviewMenuIconContrast` 中覆盖 `launcher-standby`。
- R1 deferred: 该图标旁的操作文字保留黑色字影，点击入口可用，未影响去除整片底色的验收。若本轮修复，需重新审查更新后的差异。

## Rounds

### Round 1 — 2026-12-24

Diff: `127d770` 与工作区指定的五个文件，SHA-256 `c2d5ab5544ca9de1b62034830d23d0e5766f29627cbe2a4d2271b8c166e2254d`，与首轮 menu.diff 一致。
Reviewer: specrune-check
Candidate: green
New: F1
Verified: none
Notes: 两个椭圆绘制入口和绘制函数均已移除。详细对话仍透明，文字、分隔线、布局、指针和预览偏好逻辑保持原样。git diff --check、gofmt -l、go vet -mod=readonly -tags=upstream ./internal/launcher 和隔离缓存下的整个 launcher 包测试通过，含子测试共 187 项。清理清单列出 138 个旧构建和 1 个临时测试目录，唯一仍存在的目标目录只保留 ZIP。运行中目录、正式构建和发行包未列入删除清单，51 份保留包的 SHA-256 复验均通过。initial-free 至 post-clean 记录可用空间增加 41.73 GiB。
Verdict: green

- F1 reopened: 主审确认空项目时同样需要保证透明菜单可读性，合入相同的图标处理后再复核。

- F1 Fix1 fixed: 无活跃项目时「添加项目」加号也沿用 o.peekGlyph，增强对比度保留原样。
  Proof: red → green — native/internal/launcher/observatory_directory_test.go:276,285 原先仅 launcher-standby 的图标欠缺黑色阴影，改后普通与增强模式下的 TestPreviewMenuIconContrast、TestPreviewMenuReadability 与 TestMoonColdToolsAndEdgeClearance 都通过。

- F1 R2 verified: `native/internal/launcher/peek_menu.go:40` 的空项目加号已使用 `o.peekGlyph`。核对 Fix1 Proof 与两轮补丁，`observatory_directory_test.go:276,285` 的断言确实覆盖 `launcher-standby`。独立复跑图标、菜单与空项目用例通过，普通模式仅图标带黑影，增强对比度下无图标滤镜。

### Round 2 — 2026-12-24

Diff: `127d770` 与工作区指定的五个文件，SHA-256 `9fc35bf63880e4757768f7dc2fcd19179fb1bbf279cb3d796735414716f7e429`，与 menu.diff 一致。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1
Notes: 项目、轨迹的椭圆及绘制调用已移除，详细对话仅改箭头图标。无新增整片底色或指针区域。git diff --check、gofmt -l、go vet 和隔离缓存下的 launcher 定向测试通过，覆盖定位、展开、高亮、可选对话、倾斜标签点击、拖动和旋转。核对 final-all.log、清理清单与空间记录，清理后可用空间增加 41.73 GiB，51 份保留包的 SHA-256 复验通过。实机对照由主审执行。
Verdict: green

## 主审验收

- 旧版中一个项目也能复现从标题上方延至项目下方的深色椭圆。新版 macOS arm64 签名应用经工作台打开、收起为月相、再次展开，在同一位置看到项目与执行轨迹已无整片底色。用浅色背景检查标题栏的四个图标，保留了贴近笔画的阴影。点击项目进入对应全桌面工作流。
- 验证范围包含 Go 全包默认和 upstream 测试、go vet、launcher 的竞态检查、透明窗口配置、原生预览、WKWebView 和会话集成。NSGo 测试覆盖标题与执行轨迹的透明区域、选中色、偏好、拖动与命中。原生自动化未能完成跨窗口的物理鼠标拖动验证，未改动该处逻辑。
- 缓存清理前后 go-build 从 44223216 KiB 降为 8 KiB。native/dist 从 22130648 KiB 降至 2534492 KiB。清理前排除了运行中的构建，签名新版验证后才移除已退出的测试版。旧试验目录中的截图、用户文件、依赖和各版本发行包保留，各 releases 目录内的 51 个包逐个核对 SHA-256 一致。测试使用临时 GOCACHE，结束后已释放。
- 文件系统可用空间从 9584968 KiB 增至约 52941252 KiB。期间系统生成了一份可清除的 Time Machine 快照，未操作备份。实际空间按 df 读取，不把目录体积降幅直接相加。

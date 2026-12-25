# Review ledger

## Findings

本轮未发现需要修复的问题。

## Rounds

### Round 1 — 2026-12-25

Diff: 工作区本次开屏增量，基于 6468c2c1d8987a74447461f950b674534497acfe 上已有的未提交改动。核对主会话提供的 `changes.diff`，四个文本文件和四份新资源的 Git 对象摘要与当前工作区一致，旧版随包媒体已移除。
Reviewer: specrune-check
Candidate: green
New: none
Verified: none

#### 依据

- `native/internal/webstudio/window.go:74-89` 和 `spring.go:23-90` 在主窗口首次成功挂载时读取本地日期。按年份和节日排他创建三个标记，先判断日期及本期有效文件。旧版记录不参与计数。两套工作区沿用同一开屏及原生模态。
- 在 `native/` 运行 `go vet ./internal/webstudio` 和 `go test -count=1 -race -shuffle=on -v -run '^Test(Spring|Tray)' ./internal/webstudio` 通过。覆盖七个日期、同一时刻的不同时区、圣诞两天共享三次、元旦独立、年度重置、旧记录保留、并发、跨午夜托盘与系统唤回、按键点击、两种外观、退出和媒体降级。修改的 Go 文件通过格式检查，`node --check desktop/scripts/build-go-studio.mjs` 与定向 `git diff --check` 通过。
- `desktop/scripts/build-go-studio.mjs:72-88` 先将两套影片和贺图装配到临时目录，再清理旧资源并改名。核对现有 `.studio`、macOS arm64、Windows x64 与 arm64 产物，四份媒体 SHA-256 均和源文件一致，无旧版 `spring` 或临时目录残留。未自行打包。
- 每半秒抽帧核对冰面滑行、星光树与「圣诞快乐 / MERRY CHRISTMAS」，以及屋脊、远处孔明灯和「恭贺新年」。抽帧中未见屋顶悬灯、梅枝和花瓣。两片均为 H.264 1920×1080、60 fps、480 帧，内嵌 48 kHz 双声道 AAC，音画均长 8 秒。两条音轨有声，摘要彼此及与旧版均不同。末帧与贺图 SSIM 分别为 0.972799 和 0.974311。
- 本轮未启动 GUI 或试听。实际窗口、播放节奏和最终构建验收由主会话负责。

#### 主会话复核

- 核对本轮差异，未再更改受审的程序代码和媒体。Mac 隔离环境实测两片入场，播放中和片尾均可点击或按键，确认实际窗口、贺词、安全区和音乐。两份 Windows 压缩包逐文件校验通过，原生测试在 CrossOver 下通过，未覆盖 Windows 真机上的系统解码器。
- 复核全部验收项，未发现需跟进的问题。详见同目录的验证记录。

Verdict: green

### 试映反馈 — 2026-12-25

- M1 · major · open · `native/media/holidays/christmas/film.mp4` 开场约一秒为单鞋特写。第一版动作脚本以 28 张姿势直接替换来覆盖 1.013 到 4.509 秒，片段末尾同一姿势保持 0.43 秒。用户指出不流畅并明确取消鞋的特写。

#### M1 处理

- M1 · fixed · `native/media/holidays/christmas/film.mp4` 已替换。开头改为侧面蹬冰，连续生成关节动作直至转身接星，移除后段两次突兀的表情和围巾切换。启动逻辑未改。
- Proof · 同一滑行段的画面突变从 15 处降至 0，逐帧复看剩余 5 个围巾分布标记。片源时间戳、音轨、静帧、三份应用包和 Mac 实际窗口均已复核，见 verification.md 的 M1 一节。等待新一轮独立复审。

Proof: `Xiaoyan-Holidays/source/qa/check-glide.mjs:11` 用交付目录的 `History/christmas-v1/christmas.mp4` 回放旧片时触发 AssertionError，报告第 75、83、90 至 245 帧共 15 处突变。对交付影片和应用源目录中的新版分别运行，206 次相邻帧检查均通过。

### Round 2 — 2026-12-25

Diff: 首版 `History/christmas-v1/christmas.mp4` 对照 `native/media/holidays/christmas/film.mp4`，本轮受审影片 SHA-256 为 `b1b99c9f4eca290dcddabcd2d1bd183e09e03d80f9b74296bdc6588456453d27`。沿用第一轮的启动逻辑。
Reviewer: specrune-check
Candidate: red
New: F1
Verified: M1

#### M1 · major · verified

- 第 0 帧起能看见侧面屈膝、换脚和蹬冰，镜头拉开至全身。复看第 124–131、166–173、226–279 帧和围巾分布标出的 5 处，推进、腾空、落冰和接星时未见整身换姿势或重心突跳。第 271 帧跟随星光切至近景，片尾保留「圣诞快乐 / MERRY CHRISTMAS」。
- 核实 `source/qa/check-glide.mjs:11` 的失败依据，重跑两版 `cadence.mjs`。第 63–268 帧的 206 次相邻变化中，达到邻域中位数两倍的次数从 15 降至 0，第 95 百分位从 2.64831 降至 1.10871。新版断言通过。`kinematics.cjs` 的 1,083 个姿态无冰刀穿透，168 个腾空采样均未触冰。

#### F1 · minor · Xiaoyan-Holidays/source/motion/ice/skater.cjs:22

- R2 open: `native/media/holidays/christmas/film.mp4` 第 237 帧（从 0 起算，3.950 秒）转头时重叠两套眼睛和嘴型。原尺寸抽取第 235–239 帧，裁切 `crop=300:276:1244:0` 可复现。依据为 `prd.md:39` 的逐帧衔接检查。
- `source/motion/ice/exposure.cjs:21-31` 在这一帧取样 3.947848、3.950000、3.952152 秒。第三次越过 3.952 秒的正脸切换点，导致画稿索引为 3、3、4。核算 0–270 帧，仅此帧跨过画稿切换点。建议同一帧按中心时刻选择同一张脸部画稿，保留关节的分时采样，再复查转头画面和所有交付副本。

#### 媒体与应用核对

- 两篇均有 480 个互异的解码帧，时间戳从 0 起按 1/60 秒递增。新旧圣诞片的 376 个 AAC 包逐包摘要及时间戳一致。圣诞静帧、元旦影片和静帧与试映前逐字节相同。新版圣诞末帧与静帧 SSIM 为 0.973132。
- 仓库、独立预览、暂存目录、Mac arm64 应用和两个 Windows 包内的四份媒体逐字节一致。Mac 签名严格校验通过，两个 Windows 包各 102 个文件，CRC 和 PE 架构正确，对照旧包仅圣诞影片有变化。首版回退文件也通过摘要校验。
- 查看隔离 Mac 实测截图和记录，入场提示没有遮挡动作。重算该次窗口采样的相邻亮度差，479 次最佳匹配均按原片帧序排列。已核对 20 项开屏和托盘测试通过记录。本轮未启动应用、试听或在 Windows 真机验证，仅追加此审查记录。

#### 主会话复核

确认 3.950 秒特写中有重叠眼睛和嘴型。保留 M1 通过结论，采纳 F1 并在交付前修复。

Verdict: red

#### F1 处理

- Fix1 fixed · `source/motion/ice/exposure.cjs` 只在每个输出帧的中心选一次画稿。`skater.cjs` 用同一画稿跟随每次曝光取样的脖颈位置和角度。已重新渲染、替换媒体和更新三个应用包。

Proof: `Xiaoyan-Holidays/source/qa/check-turn.cjs:23` 以修复前的制作工程运行，在 3.950 秒第 237 帧因画稿不一致触发 AssertionError。修复后通过五次切换附近的 25 次曝光和 75 次取样。重新解码第 237 帧可见单一面部，详见 verification.md。

### Round 3 — 2026-12-25

Diff: 对照第二轮的 `pre-face-source/motion/ice`、`pre-face.mp4` 与交付工程、`native/media/holidays/christmas/film.mp4`。本次受审影片 SHA-256 为 `ac431f3ab4fbee4a03b6688073da7e14a09995fd19b0d8144eb1862bae456817`。
Reviewer: specrune-check
Candidate: green
Verified: F1
New: none

#### F1 · minor · verified

- `source/motion/ice/exposure.cjs:23–32` 在每帧中心选一次画稿，`skater.cjs:20–31,44` 仍按每次采样的位置和角度绘制。独立记录滑行段第 0–270 帧的全部 927 次面部绘制，每帧仅用一张画稿，帧内颈部坐标各异。五次切换落在第 216、227、232、238、247 帧。第 237 帧三次均取 `0,512,513,512`，颈部纵坐标依次为 256.928、256.705、256.485 像素。
- 复跑 `source/qa/check-turn.cjs:23`，旧工程在 3.950 秒第 237 帧报混画，新工程通过 25 次曝光、75 次采样。用 `crop=300:276:1244:0` 对比前后两版第 235–239 帧，旧片的双重眼睛和嘴型已消失。另复看五处切换各自前后四帧，未见叠画。

#### 运动和交付核对

- 首镜可见双腿屈伸蹬冰，随后拉开至全身。复查起跳、落冰、接星和片尾，以及围巾分布标出的五处，未见重心突跳。`check-glide.mjs` 的 206 次相邻变化和 `kinematics.cjs` 的 1,083 个姿态通过，M1 结论保持。
- 完整解码圣诞影片，480 帧互异，时间戳从 0 起每次递增 1/60 秒。与首版和第二轮影片相比，376 个 AAC 包的摘要、时长和时间戳均相同。独立预览、仓库、构建暂存、隔离工程、Mac 应用和两份 Windows 压缩包中的四份媒体逐字节一致。交付摘要和 Mac 严格签名校验通过，Windows 两包各 102 项，CRC 和可执行文件架构正确。
- 核对隔离 Mac 播放日志，479 次相邻变化均按原片顺序匹配。从采样时间戳复算首末帧间隔 7.9816 秒。本轮未另启应用、试听或在 Windows 真机试播，仅追加本轮审查记录。

#### 主会话复核

已确认 F1 和 M1 关闭，无新发现。复核 3.950 秒解码画面、五处转头采样及最终 Mac 窗口播放记录，核对两版影片和音轨摘要。试映原版与制作工具留在独立交付目录，生产应用只带本期两部影片及对应静帧。Windows x64 和 arm64 验收覆盖包内容与视频解码检查，未在 Windows 真机复现播放。

Verdict: green

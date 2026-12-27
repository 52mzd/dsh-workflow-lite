---
status: VERIFIED
sources:
  - path: desktop/src/workflow/ring/scene/orbit.js
    lines: 12-36,80-144,177-210,244-263,543-554,1194-1296,1510-1578,1699-1803,1899-1939,2044-2181,2185-2615
  - path: desktop/src/workflow/ring/scene/monitor.js
    lines: 713-779,826-858,1032-1045
  - path: .specrune/spec/frontend/index.md
    lines: 83-87,97-103
revision: 2b0163f
---

# 全桌面原型如何沿用符文星环

## 源码事实

- `orbit.js:12–36,2547–2614` 导出 `createOrbit(host, SR, ui, signal)`。公共对象提供 `AG`、`sendSignal`、`drawRing`、`drawTape`、`slotVals`、`chanN`、`tape`、`focus`、`needsT`、`play` 等。`chooseCamera`、`screenOf`、`sendRay` 和 `scanAt` 属于内部函数。
- `monitor.js:713–779` 将中心映射为 AG[0]，周边映射为 AG[1..12]，设置 item、k、zh、label、role、cur、prog。使用 chanN 汇总六阶段，tape 填访次、客户端和轮次，slotVals 赋予 72 个能量格。三层环形文字经 `orbit.js:1699–1803` 绘制。
- `monitor.js:826–843` 的 animateVisit 由前后两次实际执行决定光束方向。首访从中心出发，排除并发歧义、同一位置、无目标和暂停状态。目标先设 hitT=1，调用 `sendSignal(origin, dest, AG[dest].col, () => {}, 'pulse')`，回修使用 BAD 和 bad。`orbit.js:177–204,543–553,1209–1259,1899–1932` 说明中心与周边、相邻周边有曲线束，其余为直线。抵达时目标自动闪光。设置 `focus` 可提亮相关突触、压暗其他星团。外圈发射及局部扫描见 1261–1296。
- `orbit.js:1510–1578,2253–2374,2435–2485` 提供环绕、正视、斜看、贴近，拖拽进入自由镜头，滚轮和双指控制缩放。可使用同一 SR 下的 data-act=mode、reset、pause 或 V、0、空格。reset 恢复正视并清空焦点。
- `orbit.js:2185–2252,2309–2327` 先以 44 像素半径找最近三维投影星团，再以反变换射线求半径 2.3–2.63 的扇区。中心点调用 back()，填入 item 的外围星团调用 pickRow(i-1)。提示使用 role 和 label。代码直接将视口指针坐标用于局部命中。
- `orbit.js:2054–2098,2128–2181,2487–2545` 由布局函数设置镜头偏移与尺寸。play(false) 停止下一帧，终止 signal 释放 WebGL。暂停时更改聚焦需要重新赋予 needsT。模板、画布和按钮对接需要保留现有选择器。

## 原型建议

维持全屏画布，改镜头偏移完成新构图，详情以覆盖层显示，关闭只恢复原焦点。若移动或缩放画布，应同步换算指针到画布局部坐标。独立对比器占用左右键时，ui.acceptsSceneKey 排除这两个键。切页时同步更新 AG、chanN、slotVals 和 tape，刷新环纹与滚动带。重访位置用访次索引，不能只记步骤号。使用标明为演示的本地数据，沿用原场景渲染，不接入生产会话或修改应用。

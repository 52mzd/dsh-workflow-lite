# 实施与验证

1. 原版在 view.go 的 floating 以及独立动效模块里协调月相、整窗和定位。检查左右贴边与底部、反向、减弱动效和最终停留位置。沿用星环原有动效。
2. 在 ring_hover.go 与顶栏组件处理本次固定按钮。验证标签、按下、取消、移出、手动收回、重入、切页和拖动。
3. 在 native 运行 go test -count=1 ./... 和 go vet ./internal/launcher ./internal/webstudio。用独立窗口和真实时钟检查实际开合、固定与退出，更新说明并启动体验版。无需变更用户的安装包和偏好。

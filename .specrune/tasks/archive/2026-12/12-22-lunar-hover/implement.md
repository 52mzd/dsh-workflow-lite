1. 核对桌面监控显示和悬停边界，重写月相绘制并验证月相方向、纯色与换日。
2. 覆盖慢首帧、原位停留、移出和取消，衔接现有预览与缩放。回退可独立恢复入口绘制及预览过渡。
3. 在 native 运行 go test ./internal/launcher、go vet ./internal/launcher 和桌面应用构建。重点验证 WebView 与实际窗口调整顺序。

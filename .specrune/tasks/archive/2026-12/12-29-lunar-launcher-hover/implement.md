# 实施和验证

1. 保留已有箭头圆形高亮及其回归断言。抽取月相交互并按外观选定尺寸、目标和悬停策略，注意原版和全桌面窗口定位差异。
2. 覆盖原版悬停、移出、快速重入、拖动、回收、待处理及弧光独有设置，验证全桌面现有行为。更新原版说明。
3. 在 native 运行 go test -count=1 ./internal/launcher 以及 webstudio 的相关测试，go vet ./internal/launcher。用独立 macOS 测试界面核对展示。

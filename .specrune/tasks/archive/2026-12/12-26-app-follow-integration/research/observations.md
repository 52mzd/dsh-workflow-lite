# 验证记录 · 联调插件安装与双宿主实时跟随

| 证据项 | 内容 |
| --- | --- |
| 状态 | VERIFIED · 仅覆盖下述基线事实和隔离试验 |
| 基线 | dsh-workflow-lite `2ce46cd62f` 的本地工作树，含当时尚未提交的改动 |
| 时间 | 2026-12-26 |
| 来源 | 下列源码入口和上次调研的隔离实验 |

## 源码入口

- `desktop/scripts/go-hosts.mjs:18` 读取 `native/internal/hostkit/packages.json`，安装入口位于 `native/internal/panel/hosts.go:16`。
- `desktop/src/workflow/GoStudio.tsx:438` 维护自动和固定模式，`native/internal/webstudio/launcher_activity.go:71` 负责桌面目标。

## 已观察到的行为

同仓两个测试会话通过真实 CLI 创建任务、绑定并交错读取 1.4、2.1、2.2、2.3、2.2。临时外部适配器驱动随包工作流服务时两个图的实例分别保持稳定，均显示二审。该组没有启动两个宿主的真实模型，无法替代端到端验收。

## 证据边界

实验用临时项目和合成数据。进度回放、真实 CLI 测试和真实宿主加载分别记录。此处没有对计划中的功能作验收结论。

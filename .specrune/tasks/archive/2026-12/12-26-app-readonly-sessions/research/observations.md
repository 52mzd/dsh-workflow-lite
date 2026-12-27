# 验证记录 · 让画布接收 OpenCode 和 Pi 的只读会话

| 证据项 | 内容 |
| --- | --- |
| 状态 | VERIFIED · 仅覆盖下述基线事实和隔离试验 |
| 基线 | dsh-workflow-lite `2ce46cd62f` 的本地工作树，含当时尚未提交的改动 |
| 时间 | 2026-12-26 |
| 来源 | 下列源码入口和上次调研的隔离实验 |

## 源码入口

- `desktop/workflow-host/workspaces.ts:8` 的 Client 是受管类型，`desktop/workflow-host/workspaces.ts:95` 在判断 external 之前就过滤了新宿主。
- `desktop/workflow-host/sessions.ts:13` 有执行客户端名单，`desktop/workflow-host/runtime.ts:120` 已接入原有跟随服务。

## 已观察到的行为

在临时副本中，只允许带 external 的两个新增宿主通过过滤，真实绘图服务各自产生一个实例并正确展示 2.1、2.2、2.3、2.2。控制会话数为零。用同一批输入运行原版，新增宿主的实例数为零。

## 证据边界

实验用临时项目和合成数据。进度回放、真实 CLI 测试和真实宿主加载分别记录。此处没有对计划中的功能作验收结论。

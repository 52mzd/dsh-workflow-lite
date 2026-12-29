# 单步读取的独立验证

- 工作区的单步调用在只含项目 workflow.md 的独立快照中取原文，普通步骤、同号不同源、重复、无效、迟到、长文和临时清理见 workflow_step_test.go 和 workflowGuide.spec.ts。第一次测试时处理器未接入，TestWorkflowStepRPC 报 unhandled studio_workflow_step，接入之后通过。
- 用 go test -overlay 在隔离的 executionHarness 里调用 studio_workflow_doc 和 studio_workflow_step。桌面基础包、增强包、本机及候选平台程序均按原版本读取，用相同版本在不同目录直接执行 context --mode phase --step 逐字节比对。项目 14 步加自定义两步，包含 CRLF 和转存，一共 64 次匹配。未执行真实客户端。
- 根目录构建、类型检查、lint 通过，原主机代码存在 5 条既有警告。173 文件 1420 项通过。桌面 tsc、typecheck:host、69 文件 650 项通过，8 项环境测试跳过。执行验证覆盖临时 CLI 用户目录和真实版本，不调用图形窗口。
- F1 修复后按四版真实 CLI 重跑同一组 RPC，额外覆盖全角和半角冒号、紧贴中文、无标题、仅标记和点号后缀。4 × 22 共 88 次原文字节匹配，工作流与运行目录未被预览改动。
- 终版通过真实 CLI 下的 go test ./internal/webstudio -count=1，桌面类型检查、28 项桌面定向测试、根目录 74 项定向测试和 Biome。Windows amd64 与 Linux amd64 的 Go 测试包交叉编译通过，平台实际运行限 macOS arm64。

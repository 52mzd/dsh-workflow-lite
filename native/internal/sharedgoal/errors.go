package sharedgoal

import (
	"errors"
	"strings"
)

// DriverError translates known categories only. Raw stderr can include paths,
// run identifiers, user-supplied text and command arguments.
func DriverError(stderr string) error {
	const fallback = "共享 Goal 查询失败，请核对任务绑定、Git 状态和内置 CLI"
	msg, ok := strings.CutPrefix(strings.TrimSpace(stderr), "SpecRune Goal 停止 ")
	if !ok {
		return errors.New(fallback)
	}
	msg, _, _ = strings.Cut(msg, "\n")
	code, _, _ := strings.Cut(msg, " ")
	switch code {
	case "identity", "binding":
		return errors.New("共享 Goal 无法核实当前任务和会话绑定，请在原会话核对")
	case "changed", "stale":
		return errors.New("共享 Goal 的绑定、材料或进度已改变，请重新查询")
	case "legacy":
		return errors.New("检测到 Codex 原生 Goal 或 Persistent 记录，请在原会话继续")
	case "busy":
		return errors.New("工作树正忙，请稍后查询原运行状态")
	case "plan":
		return errors.New("请核对本地 PRD 和内置 native 或 TDD 流程，自定义流程请手动处理")
	case "ledger":
		return errors.New("无法开始新预览，请核对已有评审记录和原运行状态")
	case "corrupt", "storage":
		return errors.New("无法核实共享 Goal 记录，请保留现场并检查存储和备份")
	case "pending", "unresolved", "revoked":
		return errors.New("原操作已撤权或尚未确认，请核对工作树和原运行状态，勿重复操作")
	}
	// Only match driver diagnostics on the first line, never text printed by
	// a subprocess or embedded in an error after a filename.
	switch {
	case strings.HasPrefix(msg, "当前宿主驱动需要 POSIX"):
		return errors.New("此平台暂不支持共享 Goal，请使用手动流程")
	case strings.HasPrefix(msg, "当前 CLI"), strings.HasPrefix(msg, "自动收尾需要"), strings.HasPrefix(msg, "hook-serve"):
		return errors.New("共享 Goal 与当前 CLI 不兼容，请检查增强包版本或使用手动流程")
	case strings.HasPrefix(msg, "父任务或依赖"), strings.HasPrefix(msg, "无法核实父任务"):
		return errors.New("父任务或依赖未就绪，请先核对依赖清单")
	case strings.HasPrefix(msg, "当前会话未绑定"):
		return errors.New("当前会话未绑定目标任务，请重新选择会话")
	case strings.HasPrefix(msg, "需要已批准"), strings.HasPrefix(msg, "任务与当前分支"), strings.HasPrefix(msg, "需要在原任务"):
		return errors.New("共享 Goal 需要已批准的叶任务，请切换到任务对应的独立工作分支")
	case strings.HasPrefix(msg, "派发"), strings.HasPrefix(msg, "规范正文"), strings.HasPrefix(msg, "缺少内联规范"):
		return errors.New("角色材料缺失、被截断或含有警告，请核对实现和复审清单")
	case strings.HasPrefix(msg, "TDD "), strings.HasPrefix(msg, "只有 TDD"):
		return errors.New("请核对项目模板，只有 TDD 流程需要测试文件和失败断言标识")
	case strings.HasPrefix(msg, "AC"), strings.HasPrefix(msg, "交付声明"), strings.HasPrefix(msg, "deliverables "):
		return errors.New("交付要求与可写范围冲突，请核对 PRD、交付文件和测试文件")
	case strings.HasPrefix(msg, "验证配置"), strings.HasPrefix(msg, "checks "), strings.HasPrefix(msg, "请只在一处"), strings.HasPrefix(msg, "请用 --verify"):
		return errors.New("请核对验证配置中的命令、失败标识和验收编号")
	case strings.HasPrefix(msg, "检测到 Git 钩子"), strings.HasPrefix(msg, "配置含项目钩子"):
		return errors.New("检测到项目或 Git 钩子，请取消相应选项并手动收尾")
	case strings.HasPrefix(msg, "授权文件已有"), strings.HasPrefix(msg, "文件与 HEAD"), strings.HasPrefix(msg, "索引标记"), strings.HasPrefix(msg, "目标被 Git"):
		return errors.New("可写文件已有修改或无法核实 Git 状态，请检查工作树")
	case strings.HasPrefix(msg, "不支持链接"), strings.HasPrefix(msg, "仅支持普通小文件"), strings.HasPrefix(msg, "不支持二进制"), strings.HasPrefix(msg, "文件总量"):
		return errors.New("请选择项目内普通文本文件，避免链接并缩小文件范围")
	}
	return errors.New(fallback)
}

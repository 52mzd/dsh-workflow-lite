/**
 * 计划正文与段序。独立桌面端也直接使用这里的纯函数，不依赖主机的内容寻址。
 */

import { type Dialect, PORTABLE_DIALECT } from '../dialect.ts'
import type { GraphAnalysis } from '../graph.ts'
import { PLAN_SECTIONS } from '../limits.ts'
import type { PlanFacts, PlanResult, ValidationProblem } from '../types.ts'
import { buildContext, isSolo, stepOrder } from './context.ts'
import { flowSection } from './flow.ts'
import type { PlanOptions } from './options.ts'
import { beforeSection, overviewSection, runSection } from './preface.ts'
import { compileProblemsOf, planNotes } from './problems.ts'
import { resourcesSection } from './resources.ts'
import { conventionsSection, executionSection } from './rules.ts'
import { bodySection } from './tasks.ts'

/**
 * 整卷版：**同一份段结构**，但把"路径引用"换成"内联正文"（给人和存档）。
 *
 * 「流程」表不再有「任务描述」列（路径是本机私有的、带不走），资源逐项带上说明，
 * 末尾追加「步骤正文」，按执行顺序逐步骤内联 `data.prompt` 原文。
 * 有编译级问题时返回空串（与派发版的失败姿态一致——不替它编内容、也不给空正文放行）。
 */
export function buildFullText(
  facts: PlanFacts,
  analysis: GraphAnalysis,
  options?: PlanOptions,
): string {
  if (compileProblemsOf(facts, options).length > 0) return ''
  return renderPlan(facts, analysis, options, true)
}

/**
 * 独立客户端直接派发整卷计划。由客户端管理会话和运行状态，
 * 不假定有插件工具、解包后的 skill 目录或任务描述文件。
 */
export function buildPortablePlan(
  facts: PlanFacts,
  analysis: GraphAnalysis,
  issues: readonly ValidationProblem[] = [],
): PlanResult {
  const options = { problems: issues }
  const problems = compileProblemsOf(facts, options)
  if (problems.length > 0) return { plan: '', problems }
  return { plan: renderPlan(facts, analysis, options, true, PORTABLE_DIALECT), problems }
}

// ─────────────────────────────────────────────────────────────
// 段结构
// ─────────────────────────────────────────────────────────────

/**
 * 段序：先说这是什么（概览）、这次的事实（本次执行）、动手前要做的（开始之前），
 * 再给规矩与定义（怎么执行、约定），然后是图本身（流程）和供查阅的总览（资源），最后是警告与运行状态。
 * 定义都在用到它之前；同一件事只在一处说完。
 */
export function renderPlan(
  facts: PlanFacts,
  analysis: GraphAnalysis,
  options: PlanOptions | undefined,
  inline: boolean,
  dialect?: Dialect,
): string {
  const ctx = buildContext(facts, analysis, options?.skill, dialect)
  const sections: string[] = [
    overviewSection(facts, ctx, inline),
    runSection(facts, ctx, inline),
    beforeSection(facts, ctx, options),
    executionSection(facts, ctx, inline),
    conventionsSection(ctx, inline, options),
    flowSection(facts, ctx, inline, options),
    resourcesSection(ctx, inline),
  ]
  // 只放影响执行的警告；提示（hint）是写给画图的人的修图建议，执行者用不上。
  const notes = planNotes(ctx.analysis, options).filter((note) => note.level === 'warning')
  if (notes.length > 0) {
    sections.push([PLAN_SECTIONS.notes, ...notes.map((note) => `- ${note.message}`)].join('\n'))
  }
  if (options?.runState !== undefined) {
    const run = {
      instance: options.runState.instance,
      workflow: facts.name,
      steps: stepOrder(ctx),
      solo: isSolo(ctx),
    }
    sections.push(ctx.dialect.runState(run).join('\n'))
  }
  if (inline) sections.push(bodySection(ctx))
  return `${sections.filter((section) => section !== '').join('\n\n')}\n`
}

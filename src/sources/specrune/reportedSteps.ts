import { implicitStepIds, SPECRUNE_STEP_PRESETS } from './projection.ts'
import type { WorkflowStep } from './stepDefinitions.ts'

/**
 * 旧客户端只能从任务命令得到部分步骤。还原这些命令的含义时以项目指南为准。
 * 明确报告的步骤保留原编号、时间和顺序。
 */
export function reportedSteps<T extends { id: string; signal?: boolean }>(
  steps: T[],
  defs: readonly WorkflowStep[],
): T[] {
  if (!steps.some((step) => step?.signal === true)) return steps
  const ids = implicitStepIds(defs)
  return steps.flatMap((step) => {
    // 旧版 DSH 也可以直接报告项目自有编号，不属于默认信号表。
    if (step?.signal !== true || !SPECRUNE_STEP_PRESETS[step.id]) return [step]
    const id = ids.get(step.id)
    return id ? [{ ...step, id }] : []
  })
}

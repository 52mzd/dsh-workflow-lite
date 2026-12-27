import { canLink, type TaskRow } from './model'

// A single user-pasted Codex command. Never install hooks or start a second
// continuation driver when the user is configuring the desktop coordinator.
export function codexGoal(task: TaskRow, goal: string, maxRepairs = 2): string {
  if (
    !canLink(task) ||
    task.status !== 'in_progress' ||
    !task.id ||
    task.ref !== '.specrune/tasks/' + task.id ||
    /[\u0000-\u001f\u007f]/.test(task.id)
  )
    throw Error('请选择已绑定且进行中的 SpecRune 任务。')
  if (!goal.trim() || goal.length > 4096) throw Error('请填写 1 至 4096 字的目标。')
  if (![0, 1, 2].includes(maxRepairs)) throw Error('回修上限须为 0 至 2 次。')
  const limit = ['最多一轮审查，不自动回修', '最多两轮审查和一次回修', '最多三轮审查和两次回修'][
    maxRepairs
  ]
  return [
    '/goal 在当前 Codex 会话中独立完成 SpecRune 任务 ' +
      JSON.stringify(task.ref) +
      ' 的已批准范围。',
    '本次目标为 ' + JSON.stringify(goal.trim()) + '。',
    '每轮先运行 specrune task current --json 与 specrune context --mode volatile，校验工作区、原任务绑定与状态，读取 prd.md、review.md 和当前阶段指引。绑定变化、父任务未拆清、已有其他托管或目标冲突时报告并等待人工处理，不另建目标或切换任务。',
    '按项目 workflow.md 选择下一步并用 specrune context --mode phase --step 加实际步骤编号读取指令。逐项验证验收标准、记录可复现证据。每轮独立审查，保留审查记录，' +
      limit +
      '。缺少证据、权限或需要决策时说明阻塞原因，不绕过审批或重复执行。',
    '仅当所有验收标准有证据、最终审查通过且所需检查通过，才按工作流收尾。只在已有明确授权时提交、推送、完成或归档任务。若需归档，先记录会话，再完成任务并核实归档。最后报告改动、验证、风险和待人工处理项。未满足目标不得标记完成。',
  ]
    .join(' ')
    .replace(/[\u2028\u2029]/g, ' ')
}

import {
  parseWorkflowSteps,
  type WorkflowStep,
} from '../../../../src/sources/specrune/stepDefinitions'
import { displayStepTitle } from '../../../shared/specRuneSteps'
import { newNode, uid, type Flow, type Role, type Stage } from '../../model'
import { invoke } from '../../shell'
import { checkPlan } from './relayPlans'
import type { TaskRow } from './model'

export type RelayPlan = { name: string; stages: Stage[]; guideRevision?: string }
export type Guide = { steps: WorkflowStep[]; revision: string; markdown: string }

export async function readGuide(root: string): Promise<Guide> {
  const { markdown, revision } = await invoke<{ markdown: string; revision: string }>(
    'studio_workflow_doc',
    { root, withRevision: true },
  )
  const steps = parseWorkflowSteps(markdown)
  if (!steps.length || !revision) throw Error('当前项目的 workflow.md 中没有可用的编号步骤。')
  return { steps, revision, markdown }
}

function defaultRole(title: string): Role {
  if (/^(修复|修正|fix\b)/i.test(title)) return 'implement'
  if (/审查|复审|验收|检查|review|\bcheck\b/i.test(title)) return 'check'
  if (/需求|研究|调研|探索|规划|research|explor|\bplan\b|retrospective/i.test(title))
    return 'research'
  return 'implement'
}

export function flowFromSteps(steps: WorkflowStep[]): Flow {
  return {
    id: uid(),
    name: 'SpecRune · ' + displayStepTitle(steps[0]),
    nodes: steps.map((phase) => {
      const role = defaultRole(phase.title)
      const prompt =
        role === 'check'
          ? '独立复核任务要求和改动，记录结论、证据和待修复的问题。'
          : /^(修复|修正|fix\b)/i.test(phase.title)
            ? '只处理审查中仍未解决的问题，验证修复结果。没有遗留问题时说明并结束。'
            : '按当前步骤说明完成任务，交接时列出结果、证据和仍需确认的事项。'
      return {
        ...newNode(
          role,
          role === 'implement' ? 'codex' : 'dsh',
          phase.id + ' ' + displayStepTitle(phase),
          prompt,
        ),
        // The workflow revision check needs the exact original heading.
        phase,
      }
    }),
  }
}

export const usesGuide = (flow: Flow) => flow.nodes.some((n) => n.phase !== undefined)

// Re-read on both preview and launch. Keep task, goal and consent out of
// reusable drafts. Only a successful command observed by the runner advances the graph.
export async function preparePlan(
  flow: Flow,
  task: TaskRow | undefined,
  goal: string,
  read: () => Promise<Guide>,
  intent: 'preview' | { expectedRevision: string | undefined },
): Promise<{ plan: RelayPlan; guide?: Guide }> {
  if (!usesGuide(flow)) return { plan: { name: flow.name, stages: checkPlan(flow) } }
  if (!task) throw Error('请先选择要接力的 SpecRune 任务。')
  const guide = await read()
  const nodes = flow.nodes.map((node) => {
    const step = node.phase
    if (step && !guide.steps.some((s) => s.id === step.id && s.title === step.title))
      throw Error(
        `项目的步骤「${step.id} ${displayStepTitle(step)}」已变更，请重新选择 SpecRune 步骤。`,
      )
    if (!node.prompt.trim()) return node
    const prompt = [
      step &&
        `先单独执行以下命令读取 SpecRune 步骤「${step.id} ${step.title}」。只执行该步骤，命令失败或前提不满足时停止并说明原因。\nspecrune context --mode phase --step ${step.id}`,
      goal.trim() && '本次目标\n' + goal.trim(),
      node.prompt,
    ]
      .filter(Boolean)
      .join('\n\n')
    return { ...node, prompt }
  })
  if (intent !== 'preview') {
    if (!intent.expectedRevision) throw Error('请先预览计划，确认当前项目的 SpecRune 工作流。')
    if (intent.expectedRevision !== guide.revision)
      throw Error('项目的 SpecRune 工作流已变更，请重新预览计划并核对步骤说明。')
  }
  return {
    plan: { name: flow.name, stages: checkPlan({ ...flow, nodes }), guideRevision: guide.revision },
    guide,
  }
}

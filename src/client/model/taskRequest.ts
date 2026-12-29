/** SpecRune 步骤的需求只在界面上分开。存盘、复制步骤和编译始终使用完整的 prompt。 */
import { isStep } from '../../shared/model.ts'
import type { NodeData } from '../../shared/types.ts'
import { en, type T, zh } from '../i18n.ts'
import {
  BASIC_PRESETS,
  presetData,
  type StepPreset,
  TASK_PRESETS,
  tasksStarterGraph,
} from './library.ts'

// 读取时按底稿原来的语言识别，切换界面语言不会改写工作流。
const originals = new Map<
  string,
  {
    preset: StepPreset
    separator: string
    example?: { id: string; label?: string }
  }
>()
for (const dictionary of [zh, en]) {
  const t: T = (key) => dictionary[key]
  const separator = `\n\n## ${t('step.requestHeading')}\n\n`
  for (const preset of TASK_PRESETS)
    originals.set(presetData(preset, t).prompt, { preset, separator })
  for (const node of tasksStarterGraph(t).nodes) {
    if (!isStep(node) || !node.data.prompt) continue
    const preset = TASK_PRESETS.find(({ task }) => task?.number === node.id)
    if (!preset) continue
    // 示例的 2.1 和基础「实现」共用正文，不能把普通实现的提示词藏起来。
    const shared = BASIC_PRESETS.some((preset) => t(preset.promptKey) === node.data.prompt)
    originals.set(node.data.prompt, {
      preset,
      separator,
      example: shared ? { id: node.id, label: node.data.label } : undefined,
    })
  }
}

/** 只接受完整原文，或完整原文紧接约定的需求标题。用户自行改写、追加的正文照常编辑。 */
export function taskRequest(data: NodeData, id?: string) {
  const prompt = data.prompt ?? ''
  const start = prompt.indexOf('\n\n## ')
  const original = start < 0 ? prompt : prompt.slice(0, start)
  const match = originals.get(original)
  if (!match) return null
  const { separator, example } = match
  if (example && (id !== example.id || data.label !== example.label || data.output !== undefined)) {
    return null
  }
  if (start >= 0 && !prompt.startsWith(separator, start)) return null
  return {
    preset: match.preset,
    text: start < 0 ? '' : prompt.slice(start + separator.length),
    withText: (text: string) => (text === '' ? original : original + separator + text),
  }
}

/** 只读图由宿主按项目指南确认角色。展示标识不属于可保存的工作流，也不能从编号推断。 */
export function stepDetails(data: NodeData, id?: string, readOnly = false) {
  const request = readOnly ? null : taskRequest(data, id)
  const preset =
    readOnly && 'taskPreset' in data
      ? TASK_PRESETS.find(({ task }) => task?.appearance === data.taskPreset)
      : request?.preset
  // 已确认的只读步骤没有可编辑需求。用 null 区别于用户留空的需求。
  const text = readOnly && preset ? null : (request?.text ?? data.prompt ?? '')
  return { request, preset, text, readOnly }
}

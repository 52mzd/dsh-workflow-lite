/** 标准步骤的调用说明，仅用于展示。步骤身份由步骤库或已核实的项目角色提供。 */
import type { LocaleKey, T } from '../i18n.ts'
import type { StepPreset } from './library.ts'

type Call = {
  kind: 'skill' | 'agent'
  shortName: string
  name: string
  purpose: LocaleKey
}

function skill(shortName: string, purpose: LocaleKey): Call {
  return { kind: 'skill', shortName, name: `specrune-${shortName}`, purpose }
}

function agent(shortName: 'research' | 'implement' | 'check', purpose: LocaleKey): Call {
  return { kind: 'agent', shortName, name: `specrune_${shortName}`, purpose }
}

function cliGroup(
  kind: 'direct' | 'helper',
  ...entries: [command: string, args: string, purpose: LocaleKey][]
) {
  return { entries, commands: kind === 'direct' ? entries.map(([command]) => command) : [] }
}

type Invocations = {
  /** 第一项是步骤旁的短名。其余调用连同使用条件一起列在详情中。 */
  calls?: readonly Call[]
  cli?: ReturnType<typeof cliGroup>
}

const invocations = new Map<string, Invocations>([
  [
    'tasks-create-task',
    {
      cli: cliGroup('direct', [
        'specrune task create',
        '"<title>" --slug <slug> --description "<description>"',
        'step.cliCreate',
      ]),
    },
  ],
  ['tasks-explore', { calls: [skill('brainstorm', 'step.callBrainstorm')] }],
  [
    'tasks-research',
    {
      calls: [agent('research', 'step.callResearch')],
      cli: cliGroup('helper', ['specrune dispatch', '<slug> [--codex]', 'step.cliDispatch']),
    },
  ],
  [
    'tasks-context',
    {
      cli: cliGroup('direct', [
        'specrune task add-context',
        '<task> <implement|check> <file>',
        'step.cliContext',
      ]),
    },
  ],
  [
    'tasks-activate',
    { cli: cliGroup('direct', ['specrune task start', '<task>', 'step.cliStart']) },
  ],
  [
    'tasks-implement',
    {
      calls: [skill('before-dev', 'step.callBeforeDev'), agent('implement', 'step.callImplement')],
    },
  ],
  [
    'tasks-review',
    { calls: [skill('review', 'step.callReview'), agent('check', 'step.callCheck')] },
  ],
  [
    'tasks-fix',
    { calls: [agent('implement', 'step.callFix'), skill('before-dev', 'step.callFixPrep')] },
  ],
  ['tasks-retrospective', { calls: [skill('break-loop', 'step.callBreakLoop')] }],
  ['tasks-spec-update', { calls: [skill('update-spec', 'step.callUpdateSpec')] }],
  [
    'tasks-archive',
    {
      calls: [skill('finish-work', 'step.callFinishWork')],
      cli: cliGroup(
        'direct',
        ['specrune task finish', '', 'step.cliFinish'],
        ['specrune session record', '--title "<title>"', 'step.cliRecord'],
        ['specrune task archive', '<task>', 'step.cliArchive'],
      ),
    },
  ],
])

function callsFor(preset: StepPreset | null | undefined) {
  return preset?.task ? invocations.get(preset.id) : undefined
}

const NO_CALLS: readonly never[] = []
const NO_COMMANDS: readonly string[] = []

export function presetCallDetails(preset: StepPreset | null | undefined, t: T) {
  return callsFor(preset)?.calls?.map((call) => ({ ...call, purpose: t(call.purpose) })) ?? NO_CALLS
}

/** 只标记直接完成该步的命令。调研的派发底单不代表执行了调研。 */
export function presetCliCommands(preset: StepPreset | null | undefined): readonly string[] {
  return callsFor(preset)?.cli?.commands ?? NO_COMMANDS
}

export function presetCliDetails(preset: StepPreset, t: T) {
  const group = callsFor(preset)?.cli
  if (!group) return null
  return {
    title: t(group.commands.length ? 'step.cliCommands' : 'step.cliHelper'),
    entries: group.entries.map(([command, args, purpose]) => ({
      usage: args ? `${command} ${args}` : command,
      purpose: t(purpose),
    })),
  }
}

/** 短名只取首项，悬停和读屏列出这一步所有技能、子代理和使用条件。 */
export function stepBadges(t: T, preset: StepPreset | undefined) {
  if (!preset?.task) return null
  const commands = presetCliCommands(preset)
  const calls = presetCallDetails(preset, t)
  const primary = calls.at(0)
  if (!commands.length && !primary) return null
  return {
    cli: commands.length ? [t('step.cliLabel'), ...commands].join('\n') : null,
    call: primary && {
      kind: primary.kind,
      shortName: primary.shortName,
      tip: calls
        .map(({ kind, name, purpose }) => {
          const label = t(kind === 'skill' ? 'step.callSkill' : 'step.callAgent')
          return `${label} · ${name}\n${purpose}`
        })
        .join('\n\n'),
    },
  }
}

export type StepBadges = ReturnType<typeof stepBadges>

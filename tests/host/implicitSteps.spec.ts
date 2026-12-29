import { describe, expect, it } from 'vitest'
import {
  clearSessionCache,
  parseWorkflowSteps,
  readObservedSteps,
  readTriggeredSteps,
  type WorkflowStep,
} from '../../src/sources/specrune/steps.ts'

const taskDir = '/repo/.specrune/tasks/12-01-demo'
const call = (time: number, name: string, args: Record<string, string> = {}) => ({
  type: 'tool/call',
  time,
  data: { name, arguments: JSON.stringify(args) },
})
const run = (time: number, command: string) => call(time, 'bash', { command })
const phase = (time: number, id: string) => run(time, `specrune context --mode phase --step ${id}`)
const write = (time: number, file: string) =>
  call(time, 'write', { file_path: `${taskDir}/${file}` })
async function observed(defs: WorkflowStep[], events: unknown[]) {
  const visits: unknown[] = []
  const steps = await readObservedSteps(
    { cwd: '/repo', scoped: true, events, defs },
    taskDir,
    (id, at, explicit, via, unconfirmed) => visits.push({ id, at, explicit, via, unconfirmed }),
  )
  return { steps, visits }
}

describe('项目指南约束隐式会话信号', () => {
  it('启动、文档、技能、派发和回滚不证明同号的项目操作，显式步骤保留原时间', async () => {
    const defs = parseWorkflowSteps(`#### 1.0
#### 1.1发布页面
#### 1.2 送审
#### 1.3推送生产
#### 1.4备份数据库
#### 2.1 发布
#### 2.2更新说明
#### 2.3 打包
#### 2.4 写报告
#### 3.1 关单
#### 3.2 记录
#### 3.3 上传
#### 3.4 发送邮件`)
    const events = [
      run(1, 'specrune task create --slug demo'),
      run(2, 'specrune task start 12-01-demo'),
      write(3, 'prd.md'),
      run(4, 'specrune task add-context demo implement specs'),
      write(5, 'review.md'),
      call(6, 'specrune_research'),
      call(7, 'specrune_check'),
      call(8, 'specrune_implement'),
      run(9, 'git reset --hard HEAD'),
      call(10, 'skill', { name: 'specrune-update-spec' }),
      {
        type: 'user/message',
        time: 11,
        data: { content: [{ type: 'text', text: '/specrune-break-loop' }] },
      },
      run(12, 'git commit -m done'),
      run(13, 'specrune task finish demo'),
    ]
    expect(await observed(defs, events)).toEqual({ steps: [], visits: [] })
    expect(await observed(defs, [...events, phase(14, '1.4')])).toEqual({
      steps: [{ id: '1.4', at: 14, via: 'main' }],
      visits: [{ id: '1.4', at: 14, explicit: true, via: 'main' }],
    })
  })

  it('标准激活仍有命令访问，随后显式阶段保留自己的时间', async () => {
    const defs = parseWorkflowSteps('#### 1.4 激活任务')
    const events = [run(1, 'specrune task start 12-01-demo'), phase(2, '1.4')]
    expect(await observed(defs, events)).toEqual({
      steps: [{ id: '1.4', at: 2, via: 'main' }],
      visits: [
        { id: '1.4', at: 1, explicit: false, via: 'main' },
        { id: '1.4', at: 2, explicit: true, via: 'main' },
      ],
    })
  })

  it('子会话文件不能抢占后到的自定义显式编号，标准文件保留子会话时间', async () => {
    clearSessionCache()
    const defs = parseWorkflowSteps('#### 1.1 PRD\n#### 1.4备份数据库\n#### 2.2更新说明')
    const query = {
      readSession: async (id: string) =>
        id === 'owner'
          ? [run(1, 'specrune task start 12-01-demo')]
          : [write(2, 'review.md'), write(3, 'prd.md'), phase(4, '2.2')],
      traceSession: async () => ({
        descendants: [{ session: { header: { id: 'helper' } }, descendants: [] }],
      }),
    }
    expect(
      await readTriggeredSteps(query, 'owner', taskDir, { defs, requireScoped: true }),
    ).toEqual([
      { id: '1.1', at: 3, via: 'subagent', signal: true },
      { id: '2.2', at: 4, via: 'subagent' },
    ])
  })

  it('被过滤的审查不会把实现变成修复，派发的确认标志跟随原事件', async () => {
    const defs = parseWorkflowSteps('#### 2.1 Work\n#### 2.2 更新说明\n#### 2.3 Repair')
    const events = [
      write(1, 'review.md'),
      call(2, 'specrune_check'),
      { ...call(3, 'specrune_implement'), unconfirmed: true },
      call(4, 'write', { file_path: '/repo/src/code.ts' }),
    ]
    expect(await observed(defs, events)).toEqual({
      steps: [{ id: '2.1', at: 3, signal: true, via: 'subagent' }],
      visits: [{ id: '2.1', at: 3, explicit: false, via: 'subagent', unconfirmed: true }],
    })
  })

  it('TDD 根据项目角色映射命令、文件和派发，显式 Green 不是审查', async () => {
    const defs = parseWorkflowSteps(`#### 1.2 Configure context
#### 1.3 Activate task
#### 2.1 Red
#### 2.2 Green — implement to pass
#### 2.3 Refactor
#### 2.4 Review
#### 2.5 Fix
#### 3.1 Update spec
#### 3.2 Commit
#### 3.3 Finish`)
    const { steps, visits } = await observed(defs, [
      run(1, 'specrune task start 12-01-demo'),
      write(2, 'implement.jsonl'),
      phase(3, '2.2'),
      call(4, 'specrune_implement'),
      run(5, 'git reset --hard HEAD'),
      call(6, 'specrune_check'),
      call(7, 'specrune_implement'),
      run(8, 'git commit -m done'),
      run(9, 'specrune task finish demo'),
    ])
    expect(steps.map(({ id }) => id)).toEqual(['1.3', '2.2', '2.4', '2.5', '3.2', '3.3', '1.2'])
    expect(visits).toContainEqual({ id: '2.2', at: 4, via: 'subagent', explicit: false })
  })

  it('旧标题 Plan 保留 brainstorm 的实际访问，Plan deployment 不匹配', async () => {
    const events = [call(7, 'skill', { name: 'specrune-brainstorm' })]
    expect(await observed(parseWorkflowSteps('#### 1.1 Plan'), events)).toEqual({
      steps: [{ id: '1.1', at: 7, via: 'main', signal: true }],
      visits: [{ id: '1.1', at: 7 }],
    })
    expect(await observed(parseWorkflowSteps('#### 1.1 Plan deployment'), events)).toEqual({
      steps: [],
      visits: [],
    })
  })
})

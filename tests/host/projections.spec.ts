/**
 * 投影缓存（J）：读写、坏文件回退、`graph/load` 读投影不读会话。
 */

import { mkdir, mkdtemp, readdir, rm, symlink, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { dispatchGraph } from '../../src/host/rpc/graph.ts'
import { DerivedRuns } from '../../src/host/runs/derived.ts'
import { createFileSource } from '../../src/host/sources/files.ts'
import { GraphRegistry } from '../../src/host/sources/registry.ts'
import { createRepository } from '../../src/host/store/repository.ts'
import { isStep } from '../../src/shared/model.ts'
import type { WorkflowDocument } from '../../src/shared/types.ts'
import {
  listProjectionSlugs,
  PROJECTION_VERSION,
  projectionPath,
  projectionSlug,
  readProjection,
  SIGNALS_REV,
  saveProjection,
} from '../../src/sources/specrune/cache.ts'
import { deriveDocument } from '../../src/sources/specrune/graph.ts'
import { createSpecruneSource } from '../../src/sources/specrune/index.ts'
import { recordedStepIds } from '../../src/sources/specrune/projection.ts'
import { ensureDerived } from '../../src/sources/specrune/task.ts'
import type { FollowTask } from '../../src/sources/specrune/tasks.ts'

let dataDir: string
let taskDir: string
let repository: ReturnType<typeof createRepository>
let index: { tasks: FollowTask[]; byName: Map<string, FollowTask> }

const followTask = (): FollowTask => ({
  name: '演示任务',
  fact: {
    taskRef: '.specrune/tasks/12-03-demo',
    taskDir,
    repoRoot: taskDir,
    title: '演示任务',
    status: 'in_progress',
    phase: 'execute',
    stale: false,
  },
  steps: [
    { id: '1.0', title: '创建任务' },
    { id: '1.4', title: '激活任务' },
    { id: '2.1', title: '实现' },
    { id: '2.2', title: '审查' },
  ],
  nodeCount: 4,
  updatedAt: 1,
  archived: false,
  workspace: taskDir,
})

beforeEach(async () => {
  dataDir = await mkdtemp(join(tmpdir(), 'wl-projection-data-'))
  taskDir = await mkdtemp(join(tmpdir(), 'wl-projection-task-'))
  repository = createRepository({ dataDir, validate: () => [] })
  const task = followTask()
  index = { tasks: [task], byName: new Map([[task.name, task]]) }
})

afterEach(async () => {
  await rm(dataDir, { recursive: true, force: true })
  await rm(taskDir, { recursive: true, force: true })
})

const projection = () => {
  const task = followTask().fact
  return {
    task,
    cursor: { seq: 42, time: 1796000000000 },
    steps: [{ id: '1.0', title: '创建任务' }],
    document: deriveDocument({
      task,
      steps: [
        { id: '1.0', title: '创建任务' },
        { id: '2.1', title: '实现' },
        { id: '2.2', title: '审查' },
      ],
    }),
    savedAt: '2026-12-03T00:00:00.000Z',
  }
}

const makeDeps = (readSession: () => Promise<unknown>) => {
  const derived = new DerivedRuns()
  const follow = { index: async () => index }
  const sessionQuery = () => ({ readSession: vi.fn(readSession) })
  // 核心只经注册表取图：这里把内置文件图来源与 SpecRune 来源都挂上（与装配时一致）。
  const graphs = new GraphRegistry()
  graphs.register(
    createFileSource(
      () => repository,
      () => dataDir,
    ),
  )
  graphs.register(createSpecruneSource({ follow, derived, dataDir: () => dataDir, sessionQuery }))
  return {
    repository,
    dataDir: () => dataDir,
    limits: () => ({ maxNodes: 200, saveDebounceMs: 400 }),
    runs: {} as never,
    graphs,
    derived,
    triggers: {} as never,
    sessions: {} as never,
    follow,
    sessionQuery,
    config: {} as never,
    pack: {} as never,
  }
}

describe('projections', () => {
  it('无时间回执只信已核实的受管游标或明确只保存执行记录的版本', () => {
    const steps = [
      { id: '1.4', title: 'Activate task' },
      { id: '1.5', title: 'Completion criteria', inferred: true as const, at: 1500 },
      { id: '2.1', title: 'Implement' },
      { id: '2.2', title: 'Review', at: 2000 },
      { id: '2.3', title: 'Fix', via: 'subagent' as const },
    ]
    const old = { version: 6, signals: 6, steps }
    const proven = ['2.2', '2.3']
    const managed = ['1.4', '2.1', ...proven]
    expect([...recordedStepIds({ steps })]).toEqual(proven)
    expect([...recordedStepIds(old)]).toEqual(proven)
    expect([...recordedStepIds({ ...old, currentStep: '1.5' })]).toEqual(proven)
    expect([...recordedStepIds({ ...old, currentStep: '7.7' })]).toEqual(proven)
    expect([...recordedStepIds({ ...old, currentStep: '2.1' })]).toEqual(managed)
    expect([...recordedStepIds({ ...old, signals: SIGNALS_REV })]).toEqual(managed)
    expect([...recordedStepIds({ ...old, signals: SIGNALS_REV + 1 })]).toEqual(proven)
    expect([...recordedStepIds({ ...old, version: 99, signals: SIGNALS_REV })]).toEqual(proven)
    for (const at of [0, -1, Number.NaN, 1e18]) {
      expect(recordedStepIds({ steps: [{ id: '1.4', title: '', at }] }).size).toBe(0)
    }
  })

  it('旧受管任务能凭有效游标恢复无时间回执，保留图上独有的待执行步骤', async () => {
    const old = projection()
    await mkdir(join(dataDir, 'projections'), { recursive: true })
    await writeFile(
      projectionPath(dataDir, old.task),
      JSON.stringify({
        ...old,
        version: 6,
        signals: 6,
        currentStep: '2.1',
        steps: [...old.steps, { id: '2.1', title: '实现' }],
      }),
    )
    const source = createSpecruneSource({
      follow: { index: async () => index },
      dataDir: () => dataDir,
      derived: new DerivedRuns(),
      restoreAsHistory: true,
    })
    const [summary] = (await source.instances?.(undefined, true)) ?? []
    const view = source.instance?.(summary.id)
    expect(view?.state?.nodes['1.0']?.status).toBe('done')
    expect(view?.state?.nodes['2.1']?.status).toBe('running')
    expect(view?.state?.nodes['2.2']).toEqual({ status: 'pending' })
  })

  it('首次加载只有文档和阶段预览，不能用会话末尾时间创建历史投影', async () => {
    const { task } = projection()
    await writeFile(join(taskDir, 'review.md'), 'review')
    const deps = makeDeps(async () => [{ type: 'message', seq: 7, time: 3500 }])
    const current = await ensureDerived(deps, task, 'session-preview', { owner: true })
    expect(current?.steps.map((step) => step.id)).toEqual(['2.1', '2.2'])
    expect(await readProjection(dataDir, task)).toBeNull()
    expect(deps.derived.list(undefined, true)[0]?.done).toBe(0)
  })

  it('保存时保留旧图与真回执，撤回的文档卡不能变成历史节点', async () => {
    const { task } = projection()
    const old = [{ id: '1.0', title: '创建任务' }]
    await saveProjection(dataDir, {
      ...projection(),
      steps: [],
      document: deriveDocument({ task, steps: old }),
    })
    const report = join(taskDir, 'review.md')
    await writeFile(report, 'review')
    const deps = makeDeps(async () => [
      {
        type: 'tool/call',
        seq: 42,
        time: 2200,
        data: { name: 'bash', arguments: { command: 'specrune context --mode phase --step 2.1' } },
      },
    ])
    const current = await ensureDerived(deps, task, 'owner', {
      owner: true,
      history: 'session-f1-managed',
    })
    expect(current?.steps.map((step) => step.id)).toEqual(['1.0', '2.1', '2.2'])
    const saved = await readProjection(dataDir, task)
    expect(saved?.steps.map((step) => step.id)).toEqual(['2.1'])
    expect(saved?.document.nodes.filter(isStep).map((step) => step.id)).toEqual(['1.0', '2.1'])
    await rm(report)
    const restored = await ensureDerived(deps, task, 'owner', {
      owner: false,
      history: 'session-f1-managed',
    })
    expect(restored?.steps.map((step) => step.id)).toEqual(['1.0', '2.1'])
  })

  it('旧文件未记目录身份时只恢复无歧义的任务，同路径重建不套用旧投影', async () => {
    const value = projection()
    const { task } = value
    const generation = 'current'
    const identity = {
      generation,
      key: projectionSlug(task, generation),
      reused: false,
      created: Date.parse(value.savedAt) - 1,
    }
    await saveProjection(dataDir, value)
    expect((await readProjection(dataDir, task, undefined, identity))?.task).toEqual(task)
    expect(await readProjection(dataDir, task, undefined, { ...identity, reused: true })).toBeNull()
    expect(
      await readProjection(dataDir, task, undefined, {
        ...identity,
        created: Date.parse(value.savedAt) + 1,
      }),
    ).toBeNull()
    await saveProjection(dataDir, { ...value, generation, session: 'current' })
    const other = {
      ...identity,
      generation: 'other',
      key: projectionSlug(task, 'other'),
      reused: true,
    }
    expect(await readProjection(dataDir, task, undefined, other)).toBeNull()
    expect(
      (await readProjection(dataDir, task, undefined, { ...identity, reused: true }))?.session,
    ).toBe('current')
  })

  it('工作区别名读同一份投影，同名任务跨工作区互不覆盖', async () => {
    const first = projection()
    const alias = join(dataDir, 'alias')
    await symlink(taskDir, alias, 'junction')
    const second = { ...first, task: { ...first.task, repoRoot: dataDir }, session: 'second' }
    await saveProjection(dataDir, first)
    await saveProjection(dataDir, second)
    const slugs = await listProjectionSlugs(dataDir)
    expect(slugs.size).toBe(2)
    expect((await readProjection(dataDir, second.task, slugs))?.session).toBe('second')
    const viaAlias = { repoRoot: alias, taskRef: 'tasks/12-03-demo' }
    expect((await readProjection(dataDir, viaAlias, slugs))?.task).toEqual(first.task)
    expect((await readProjection(dataDir, { ...viaAlias, taskRef: '12-03-demo' }))?.task).toEqual(
      first.task,
    )
  })

  it('旧文件和新文件都要核对项目及引用，缺少归属时不采用', async () => {
    const value = projection()
    await mkdir(join(dataDir, 'projections'), { recursive: true })
    for (const task of [
      undefined,
      { taskRef: value.task.taskRef },
      { ...value.task, repoRoot: dataDir },
      { ...value.task, taskRef: '.specrune/tasks/other' },
    ]) {
      const raw = JSON.stringify({ ...value, task })
      await writeFile(projectionPath(dataDir, value.task.taskRef), raw)
      await writeFile(projectionPath(dataDir, value.task), raw)
      expect(await readProjection(dataDir, value.task)).toBeNull()
    }
  })

  it('归档优先使用原项目更新的投影，仍有同名活跃任务时不借用', async () => {
    const value = projection()
    await saveProjection(dataDir, { ...value, session: 'latest' })
    await writeFile(projectionPath(dataDir, value.task.taskRef), JSON.stringify(value))
    const archived = { ...value.task, taskRef: '.specrune/tasks/archive/2026-12/12-03-demo' }
    expect((await readProjection(dataDir, archived))?.session).toBe('latest')
    await mkdir(join(taskDir, value.task.taskRef), { recursive: true })
    expect(await readProjection(dataDir, archived)).toBeNull()
  })

  it('slug 用完整 taskRef 归一：归档与活跃同名不冲突（需求 2）', () => {
    expect(projectionSlug('.specrune/tasks/12-03-demo')).toBe('12-03-demo')
    expect(projectionSlug('.specrune/tasks/archive/2026-12/12-03-demo')).toBe(
      'archive-2026-12-12-03-demo',
    )
    expect(projectionPath('/d', '.specrune/tasks/archive/2026-12/foo')).toBe(
      '/d/projections/archive-2026-12-foo.json',
    )
    // 活跃与归档同名：两个不同的文件。
    expect(projectionSlug('.specrune/tasks/foo')).not.toBe(
      projectionSlug('.specrune/tasks/archive/2026-12/foo'),
    )
  })

  it('旧 basename slug 的投影仍能读（兼容旧文件）', async () => {
    const value = projection()
    // 手写一份旧命名的文件（只取最后一段），格式仍是当前版本。
    await mkdir(join(dataDir, 'projections'), { recursive: true })
    await writeFile(
      join(dataDir, 'projections', '12-03-demo.json'),
      JSON.stringify({ ...value, version: PROJECTION_VERSION, signals: SIGNALS_REV }),
      'utf8',
    )
    const read = await readProjection(dataDir, {
      ...value.task,
      taskRef: '.specrune/tasks/archive/2026-12/12-03-demo',
    })
    expect(read?.cursor).toEqual(value.cursor)
  })

  it('旧格式投影（没有 version 字段）：document 与 steps 都保留，标 stale（时间要重算）', async () => {
    const value = projection()
    await mkdir(join(dataDir, 'projections'), { recursive: true })
    await writeFile(projectionPath(dataDir, value.task.taskRef), JSON.stringify(value), 'utf8')
    const read = await readProjection(dataDir, value.task)
    // 整份作废会让跨会话打开归档任务退回 phase 单步（R1-1）：图与 steps 都仍可用，只是缺 `at`。
    expect(read).not.toBeNull()
    expect(read?.document).toEqual(value.document)
    expect(read?.steps).toEqual(value.steps)
    expect(read?.stale).toBe(true)
  })

  it('listProjectionSlugs：列出有投影的任务 slug（没有目录回空集）', async () => {
    expect(await listProjectionSlugs(dataDir)).toEqual(new Set())
    const value = projection()
    await saveProjection(dataDir, value)
    expect(await listProjectionSlugs(dataDir)).toEqual(new Set([projectionSlug(value.task)]))
  })

  it('信号版本不符（signals 缺失或过旧）也按「要重算」处理：改了识别逻辑旧缓存自动失效', async () => {
    const value = projection()
    for (const signals of [undefined, SIGNALS_REV - 1]) {
      await mkdir(join(dataDir, 'projections'), { recursive: true })
      await writeFile(
        projectionPath(dataDir, value.task.taskRef),
        JSON.stringify({
          ...value,
          version: PROJECTION_VERSION,
          ...(signals === undefined ? {} : { signals }),
        }),
        'utf8',
      )
      const read = await readProjection(dataDir, value.task)
      expect(read?.stale, String(signals)).toBe(true)
      expect(read?.steps).toEqual(value.steps)
    }
  })

  it('旧版本（version: 2）也按「要重算」处理：steps 保留 + stale', async () => {
    const value = projection()
    await mkdir(join(dataDir, 'projections'), { recursive: true })
    await writeFile(
      projectionPath(dataDir, value.task.taskRef),
      JSON.stringify({ ...value, version: 2, signals: SIGNALS_REV }),
      'utf8',
    )
    const read = await readProjection(dataDir, value.task)
    expect(read?.stale).toBe(true)
    expect(read?.steps).toEqual(value.steps)
  })

  it('新格式：saveProjection 写当前版本（PROJECTION_VERSION），读回 steps/document 正常（需求 1）', async () => {
    const value = projection()
    await saveProjection(dataDir, value)
    const read = await readProjection(dataDir, value.task)
    expect(read?.version).toBe(PROJECTION_VERSION)
    expect(read?.steps).toEqual(value.steps)
    expect(read?.document).toEqual(value.document)
  })

  it('ensureDerived 对 stale 投影仍重算：steps 带 at，并把新投影写回（需求 2）', async () => {
    const value = projection()
    // 旧格式：没有 version，steps 也没有 at（甘特条改动前写的）。
    await mkdir(join(dataDir, 'projections'), { recursive: true })
    await writeFile(projectionPath(dataDir, value.task.taskRef), JSON.stringify(value), 'utf8')
    // 读出带 `stale` 标记、但 steps 仍保留——`ensureDerived` 据此走重算（而不是当没有投影）。
    const stale = await readProjection(dataDir, value.task)
    expect(stale?.stale).toBe(true)
    expect(stale?.steps).toEqual(value.steps)
    // 会话游标与旧投影一致：没有版本校验时会被 fast path 直接复用（历史任务甘特条零宽）。
    const deps = makeDeps(async () => [
      {
        type: 'tool/call',
        seq: 41,
        time: 1000,
        data: {
          name: 'bash',
          arguments: JSON.stringify({ command: 'specrune task create --title 演示任务' }),
        },
      },
      {
        type: 'tool/call',
        seq: 42,
        time: 1796000000000,
        data: {
          name: 'bash',
          arguments: JSON.stringify({ command: 'specrune context --mode phase --step 2.1' }),
        },
      },
    ])
    const result = await ensureDerived(deps, value.task, 'session-a', { owner: true })
    expect(result?.steps.map((step) => step.id)).toEqual(['1.0', '2.1', '2.2'])
    expect(result?.steps.at(-1)).toEqual({ id: '2.2', title: '审查', inferred: true })
    expect(result?.steps.some((step) => step.at !== undefined)).toBe(true)
    expect(result?.steps.find((step) => step.id === '2.1')?.at).toBe(1796000000000)
    // 重算后写回新投影：下次打开走 fast path。
    const saved = await readProjection(dataDir, value.task)
    expect(saved?.version).toBe(PROJECTION_VERSION)
    expect(saved?.steps).toEqual(result?.steps.filter((step) => !step.inferred))
    expect(saved?.document.nodes.filter(isStep).map((node) => node.id)).toEqual([
      '1.0',
      '2.1',
      '2.2',
    ])
  })

  it('saveProjection 写的是新 slug 的文件名（R1-3）', async () => {
    const value = projection()
    const archived = {
      ...value,
      task: { ...value.task, taskRef: '.specrune/tasks/archive/2026-12/12-03-demo' },
    }
    await saveProjection(dataDir, archived)
    const files = await readdir(join(dataDir, 'projections'))
    expect(files).toContain(`${projectionSlug(archived.task)}.json`)
    expect(files).not.toContain(`${projectionSlug(value.task)}.json`)
    expect(files).not.toContain('12-03-demo.json')
  })

  it('save → read 往返；读不到 / 坏文件都回 null', async () => {
    const value = projection()
    await saveProjection(dataDir, value)
    const read = await readProjection(dataDir, value.task)
    expect(read?.cursor).toEqual(value.cursor)
    expect(read?.document).toEqual(value.document)
    expect(
      await readProjection(dataDir, { ...value.task, taskRef: '.specrune/tasks/12-99-none' }),
    ).toBeNull()

    await writeFile(projectionPath(dataDir, value.task), '{ broken', 'utf8')
    expect(await readProjection(dataDir, value.task)).toBeNull()
  })

  it('graph/load 读投影：有投影时 0 次 readSession，图就是投影里的图（J）', async () => {
    const value = projection()
    await saveProjection(dataDir, value)
    const readSession = vi.fn(async () => {
      throw new Error('graph/load 不该读会话')
    })
    const deps = makeDeps(readSession)
    const result = await dispatchGraph(deps, 'graph/load', { name: '演示任务' })
    expect(result.ok).toBe(true)
    const got = (result as { ok: true; value: { document: WorkflowDocument } }).value.document
    // 图的结构按**当前** `taskDir` 重新生成（归档后资源路径要跟着走），
    // 所以不比整份 document：步骤节点、连线、设置一致即可。
    expect(got.nodes.filter((node) => isStep(node)).map((node) => node.id)).toEqual(
      value.document.nodes.filter((node) => isStep(node)).map((node) => node.id),
    )
    expect(got.edges.map((edge) => edge.id)).toEqual(value.document.edges.map((edge) => edge.id))
    expect(readSession).not.toHaveBeenCalled()
  })

  it('没有投影：phase 回退且同样不读会话', async () => {
    const readSession = vi.fn(async () => {
      throw new Error('graph/load 不该读会话')
    })
    const deps = makeDeps(readSession)
    const result = await dispatchGraph(deps, 'graph/load', { name: '演示任务' })
    expect(result.ok).toBe(true)
    const got = (result as { ok: true; value: { document: WorkflowDocument } }).value.document
    expect(got.nodes.map((node) => node.id)).toEqual(['2.1'])
    expect(readSession).not.toHaveBeenCalled()
  })
})

/**
 * 只读图来源的**契约**：注册表怎么选来源、怎么转发实例、版本不兼容时怎么办。
 *
 * 这些是核心与外部来源之间唯一的约定（`prd.md` 验收 #5：快照缺失 / 事件缺 `at` / 未知
 * `apiVersion` 降级都要有单测），改了注册表或来源形状先跑这个文件。
 */

import { readFileSync } from 'node:fs'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createFileSource, FILE_SOURCE_ID } from '../../src/host/sources/files.ts'
import { GraphRegistry } from '../../src/host/sources/registry.ts'
import { createRepository } from '../../src/host/store/repository.ts'
import type { GraphEvent, GraphSource, ReadonlyGraph } from '../../src/shared/graphSource.ts'
import { GRAPH_SOURCE_API } from '../../src/shared/graphSource.ts'
import type { WorkflowDocument } from '../../src/shared/types.ts'

const doc = (): WorkflowDocument => ({
  nodes: [],
  edges: [],
  viewport: { x: 0, y: 0, zoom: 1 },
})

const graph = (
  key: string,
  readonly: boolean,
  extra: Partial<ReadonlyGraph> = {},
): ReadonlyGraph => ({
  key,
  title: key,
  document: doc(),
  readonly,
  sourceId: 'test',
  sourceLabel: '测试来源',
  ...extra,
})

/** 一个最小的来源：只认 `names` 里的图，其余回 `undefined`。 */
function source(
  id: string,
  names: readonly string[],
  overrides: Partial<GraphSource> = {},
): GraphSource {
  const known = new Set(names)
  return {
    id,
    apiVersion: GRAPH_SOURCE_API,
    async list() {
      return names.map((name) => ({ name, nodeCount: 0, updatedAt: 0 }))
    },
    async graphOf(name: string) {
      return known.has(name) ? graph(name, false, { sourceId: id }) : undefined
    },
    ...overrides,
  }
}

describe('装配：来源都要接上（漏一个 = 整类图消失）', () => {
  const source = readFileSync(new URL('../../src/index.ts', import.meta.url), 'utf8')

  it('文件图与 SpecRune 都注册成了来源', () => {
    // 2026-12-10 的真事故：适配器写好了、也 import 了，但 `index.ts` 里只注册了文件图来源，
    // 派生图（跟随任务）整块从列表里消失，而所有单测都是绿的——它们只测注册表本身。
    // 纯函数测试看不见装配，所以这里直接钉源码。
    expect(source).toMatch(/graphs\.register\(createFileSource\(/)
    expect(source).toMatch(/graphs\.register\(\s*createSpecruneSource\(/)
  })

  it('对外扩展点真的 provide 了', () => {
    expect(source).toMatch(/ctx\.provide\(GRAPH_SOURCE_SERVICE/)
  })
})

describe('GraphRegistry：注册与选来源', () => {
  it('先注册的先认领；注销后回 undefined', async () => {
    const registry = new GraphRegistry()
    const off = registry.register(source('a', ['共享图']))
    registry.register(source('b', ['共享图', 'b 图']))
    expect((await registry.graphOf('共享图'))?.sourceId).toBe('a')
    expect((await registry.graphOf('b 图'))?.sourceId).toBe('b')
    off()
    expect((await registry.graphOf('共享图'))?.sourceId).toBe('b')
  })

  it('没有来源认领 → graphOf 回 undefined，isReadonly 回 false', async () => {
    const registry = new GraphRegistry()
    registry.register(source('a', ['已知']))
    expect(await registry.graphOf('不存在')).toBeUndefined()
    expect(await registry.isReadonly('不存在')).toBe(false)
    await expect(registry.labelOf('不存在')).resolves.toBeUndefined()
  })

  it('readonlyOf 给了就优先用（不再读图）；回 undefined 才回退到 graphOf', async () => {
    const registry = new GraphRegistry()
    const graphOf = vi.fn(async (name: string) => graph(name, true))
    registry.register(
      source('a', ['只读图'], {
        readonlyOf: (name) => (name === '只读图' ? true : undefined),
        graphOf,
      }),
    )
    expect(await registry.isReadonly('只读图')).toBe(true)
    // 命中 readonlyOf：没有为了一个布尔值去读图。
    expect(graphOf).not.toHaveBeenCalled()
    // 未命中（回 undefined）→ 回退 graphOf，用它声明的 readonly。
    expect(await registry.isReadonly('别的图')).toBe(true)
    expect(graphOf).toHaveBeenCalledTimes(1)
  })
})

describe('GraphRegistry：版本兼容', () => {
  it('版本高于核心的来源仍注册（图能看），但不订阅它的事件', async () => {
    const registry = new GraphRegistry()
    const subscribe = vi.fn(() => () => {})
    registry.register(source('v2', ['新版图'], { apiVersion: GRAPH_SOURCE_API + 1, subscribe }))
    // 图照样能取到（只读展示降级）。
    expect((await registry.graphOf('新版图'))?.sourceId).toBe('v2')
    expect(subscribe).not.toHaveBeenCalled()
  })

  it('版本兼容的来源才订阅，事件原样转给订阅者（`at` 缺省也照转）', async () => {
    const registry = new GraphRegistry()
    let emit: ((event: GraphEvent) => void) | undefined
    registry.register(
      source('v1', ['图'], {
        apiVersion: GRAPH_SOURCE_API,
        subscribe(listener) {
          emit = listener
          return () => {}
        },
      }),
    )
    const seen: GraphEvent[] = []
    registry.subscribe((event) => seen.push(event))
    emit?.({ key: '图', graph: graph('图', true) })
    emit?.({ key: '图', graph: graph('图', true), at: 1700000000000 })
    expect(seen).toHaveLength(2)
    // 事件缺 `at`：注册表不改写它（核心消费时自己退到 now）。
    expect(seen[0]?.at).toBeUndefined()
    expect(seen[1]?.at).toBe(1700000000000)
  })

  it('没实现 subscribe 的来源照常工作（接口是可选的）', async () => {
    const registry = new GraphRegistry()
    registry.register(source('无订阅', ['图']))
    expect((await registry.graphOf('图'))?.key).toBe('图')
    expect(registry.subscribe(() => {})).toBeTypeOf('function')
  })
})

describe('GraphRegistry：实例转发', () => {
  it('实例查询转给认领它的来源', async () => {
    const registry = new GraphRegistry()
    const instance = {
      summary: { id: 'i1', workflow: '图' },
      document: doc(),
      state: {},
      issues: [],
      mtime: 0,
      files: [],
      answers: {},
    }
    registry.register(
      source('a', ['图'], {
        instances: async () => [{ id: 'i1', workflow: '图' } as never],
        instance: (id: string) => (id === 'i1' ? (instance as never) : undefined),
        instanceSourceOf: (id: string) =>
          id === 'i1' ? { document: doc(), cwd: '/tmp' } : undefined,
        instanceSessionOf: () => 'session-a',
        instanceRestoredOf: () => true,
        instanceIdOf: (name: string) => (name === '图' ? 'i1' : undefined),
        removeInstance: (id: string) => id === 'i1',
        instanceClosedOf: (id: string) => id === 'i1',
        workflowClosedOf: async (name: string) => name === '图',
        hintOf: async (_name: string, session: string) => `继续 ${session}`,
        ensureInstance: async () => 'i1',
      }),
    )

    await expect(registry.instances('s', true)).resolves.toHaveLength(1)
    expect(registry.instance('i1')?.summary.id).toBe('i1')
    expect(registry.instanceSourceOf('i1')?.cwd).toBe('/tmp')
    expect(registry.instanceSessionOf('i1')).toBe('session-a')
    expect(registry.instanceRestoredOf('i1')).toBe(true)
    expect(registry.instanceIdOf('图')).toBe('i1')
    expect(registry.instanceClosedOf('i1')).toBe(true)
    await expect(registry.workflowClosedOf('图')).resolves.toBe(true)
    await expect(registry.hintOf('图', 'session-a')).resolves.toBe('继续 session-a')
    await expect(registry.ensureInstance('图', undefined)).resolves.toBe('i1')
    expect(registry.removeInstance('i1')).toBe(true)
  })

  it('没有实例能力的来源：查询一律回空，不抛', async () => {
    const registry = new GraphRegistry()
    registry.register(source('无实例', ['图']))
    await expect(registry.instances('s', true)).resolves.toEqual([])
    expect(registry.instance('i1')).toBeUndefined()
    expect(registry.instanceIdOf('图')).toBeUndefined()
    await expect(registry.workflowClosedOf('图')).resolves.toBe(false)
    expect(registry.removeInstance('i1')).toBe(false)
  })
})

describe('文件图来源', () => {
  let dataDir: string
  let repository: ReturnType<typeof createRepository>

  beforeEach(async () => {
    dataDir = await mkdtemp(join(tmpdir(), 'wl-graph-source-'))
    repository = createRepository({ dataDir })
    await repository.ensureLayout()
  })

  afterEach(async () => {
    await rm(dataDir, { recursive: true, force: true })
  })

  it('盘上有 = 可写；盘上没有 = 不归它管（回 undefined）', async () => {
    await repository.create('文件图')
    const files = createFileSource(
      () => repository,
      () => dataDir,
    )
    expect(files.readonlyOf?.('文件图')).toBe(false)
    expect(files.readonlyOf?.('没有这张')).toBeUndefined()
  })

  it('graphOf 给出图与变更标识；没有这张回 undefined', async () => {
    await repository.create('文件图')
    const files = createFileSource(
      () => repository,
      () => dataDir,
    )
    const found = await files.graphOf('文件图')
    expect(found).toMatchObject({ key: '文件图', readonly: false, sourceId: FILE_SOURCE_ID })
    expect(found?.version).toBeTypeOf('string')
    expect(await files.graphOf('没有这张')).toBeUndefined()
  })

  it('文件在但读不出：仍给图（空壳 + 保存级 problems），与「没有这张」区分开', async () => {
    await writeFile(join(dataDir, 'workflows', '坏图.json'), '{ 不是 JSON')
    const files = createFileSource(
      () => repository,
      () => dataDir,
    )
    const found = await files.graphOf('坏图')
    expect(found).toBeDefined()
    expect(found?.document.nodes).toEqual([])
    expect(found?.problems?.some((problem) => problem.level === 'save')).toBe(true)
  })

  it('list 就是仓储的列表（文件图条目带 triggers / versions 那些字段）', async () => {
    await repository.create('文件图')
    const files = createFileSource(
      () => repository,
      () => dataDir,
    )
    const listed = await files.list()
    expect(listed.map((entry) => entry.name)).toEqual(['文件图'])
  })
})

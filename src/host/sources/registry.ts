/**
 * dsh-workflow-lite — 图来源注册表（核心侧的 {@link GraphSourceRegistry} 实现）。
 *
 * 核心**只经这里**取图、取实例、判只读：`graph/load` / `graph/list` / `plan/build` / `run/*` /
 * `follow/control` / 触发器投递前检查，全部走 {@link GraphRegistry}，不再直接知道任何具体来源。
 *
 * 注册表本身不缓存：来源自己负责缓存（文件图来源读仓储、外部来源读自己的投影）。
 * 这样「什么时候算图」由来源决定，核心不会替它做错的假设。
 *
 * @module @xiaoso/dsh-workflow-lite/host/sources/registry
 */

import type {
  GraphEvent,
  GraphInstanceSource,
  GraphSource,
  ReadonlyGraph,
} from '../../shared/graphSource.ts'
import { GRAPH_SOURCE_API, type GraphQuery } from '../../shared/graphSource.ts'
import type { InstanceSummary, InstanceView } from '../../shared/runState.ts'
import type { WorkflowEntry } from '../../shared/types.ts'

/** 核心对外用的注册表（唯一入口）。 */
export class GraphRegistry {
  private readonly sources: GraphSource[] = []
  private readonly offs = new Map<GraphSource, () => void>()
  private readonly listeners = new Set<(event: GraphEvent) => void>()

  /**
   * 注册一个来源，返回注销函数。
   *
   * 版本不兼容（`apiVersion` 比核心认识的更高）的来源**仍注册**，只是不订阅它：
   * 图还能只读展示，事件不会撞坏画布的旧形状。
   */
  register(source: GraphSource): () => void {
    if (this.sources.includes(source)) return () => {}
    this.sources.push(source)
    if (source.apiVersion <= GRAPH_SOURCE_API && source.subscribe !== undefined) {
      const off = source.subscribe((event) => {
        for (const listener of this.listeners) listener(event)
      })
      this.offs.set(source, off)
    }
    return () => this.unregister(source)
  }

  /** 注册表的全部来源（按注册顺序：先注册的优先——内置的文件图来源排第一）。 */
  all(): readonly GraphSource[] {
    return this.sources
  }

  /** 所有来源的图入口（`graph/list` 的追加项）。 */
  async list(query?: GraphQuery): Promise<WorkflowEntry[]> {
    const lists = await Promise.all(this.sources.map((source) => source.list(query)))
    return lists.flatMap((entries) => [...entries])
  }

  /** 按图名取图：第一个认领它的来源说了算；没有来源认领回 `undefined`。 */
  async graphOf(name: string, query?: GraphQuery): Promise<ReadonlyGraph | undefined> {
    for (const source of this.sources) {
      const graph = await source.graphOf(name, query)
      if (graph !== undefined) return graph
    }
    return undefined
  }

  /**
   * 这个图名是不是只读来源的图（核心据此禁用改图 / 执行 / 触发器）。
   *
   * 走 {@link GraphSource.readonlyOf} 的轻量路径：判只读是热路径（保存、执行、触发器投递前都问），
   * 不能为了一个布尔值去读盘或读会话。来源给不出时退回 `graphOf` 的 `readonly`。
   */
  async isReadonly(name: string): Promise<boolean> {
    for (const source of this.sources) {
      const explicit = source.readonlyOf?.(name)
      if (explicit !== undefined) return explicit
    }
    return (await this.graphOf(name))?.readonly === true
  }

  /** 图名 → 它所属来源的展示名（没有来源认领时回 `undefined`）。 */
  async labelOf(name: string): Promise<string | undefined> {
    return (await this.graphOf(name))?.sourceLabel
  }

  /**
   * 订阅所有来源的变化；返回取消订阅。
   *
   * **当前没有消费者**（画布走 RPC 轮询），见 `GraphEvent` 的「已定义、未接线」。
   */
  subscribe(listener: (event: GraphEvent) => void): () => void {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  /** 所有来源的实例（`run/list`）；`session` / `all` 的语义与磁盘实例一致。 */
  async instances(session: string | undefined, all: boolean): Promise<InstanceSummary[]> {
    const lists = await Promise.all(
      this.sources.map(async (source) => (await source.instances?.(session, all)) ?? []),
    )
    return lists.flatMap((entries) => [...entries])
  }

  /** 按 id 取实例详情（`run/load`）；第一个认领它的来源说了算。 */
  instance(id: string): InstanceView | undefined {
    for (const source of this.sources) {
      const view = source.instance?.(id)
      if (view !== undefined) return view
    }
    return undefined
  }

  /** 实例属于哪个来源（`run/file` 等按来源读文件）。 */
  instanceSourceOf(id: string): GraphInstanceSource | undefined {
    for (const source of this.sources) {
      const found = source.instanceSourceOf?.(id)
      if (found !== undefined) return found
    }
    return undefined
  }

  /** 实例的归属会话（暂停 / 继续落在它上面）。 */
  instanceSessionOf(id: string): string | undefined {
    for (const source of this.sources) {
      const session = source.instanceSessionOf?.(id)
      if (session !== undefined) return session
    }
    return undefined
  }

  /** 这个实例是从历史恢复的。 */
  instanceRestoredOf(id: string): boolean {
    return this.sources.some((source) => source.instanceRestoredOf?.(id) === true)
  }

  /** 图名 → 实例 id（`run/latest` 按图名找实例）。 */
  instanceIdOf(name: string): string | undefined {
    for (const source of this.sources) {
      const id = source.instanceIdOf?.(name)
      if (id !== undefined) return id
    }
    return undefined
  }

  /** 删掉来源里这个实例（`run/delete`）；没有来源认领回 `false`。 */
  removeInstance(id: string): boolean {
    return this.sources.some((source) => source.removeInstance?.(id) === true)
  }

  /** 这个实例已经关掉了（暂停 / 继续无意义）。 */
  instanceClosedOf(id: string): boolean {
    return this.sources.some((source) => source.instanceClosedOf?.(id) === true)
  }

  /** 这张图对应的工作已经关掉了（按图名判，没有实例也要能给）。 */
  async workflowClosedOf(name: string): Promise<boolean> {
    for (const source of this.sources) {
      const closed = await source.workflowClosedOf?.(name)
      if (closed !== undefined) return closed
    }
    return false
  }

  /** 「继续」时来源的进度补充；没有来源给就用通用的。 */
  async hintOf(name: string, session: string): Promise<string | undefined> {
    for (const source of this.sources) {
      const hint = await source.hintOf?.(name, session)
      if (hint !== undefined) return hint
    }
    return undefined
  }

  /** 按图名现场补一个实例（`run/latest`）；来源没有这个能力时回 `undefined`。 */
  async ensureInstance(name: string, session: string | undefined): Promise<string | undefined> {
    for (const source of this.sources) {
      const id = await source.ensureInstance?.(name, session)
      if (id !== undefined) return id
    }
    return undefined
  }

  private unregister(source: GraphSource): void {
    const index = this.sources.indexOf(source)
    if (index >= 0) this.sources.splice(index, 1)
    this.offs.get(source)?.()
    this.offs.delete(source)
  }
}

/** ctx 上注册表用的服务名。 */
export const GRAPH_SOURCE_SERVICE = 'readonly-graph-source' as const

/**
 * dsh-workflow-lite — 「只读图来源」扩展点（**核心与外部来源之间唯一的契约**）。
 *
 * 核心只认这里的三样：一张图（{@link ReadonlyGraph}）、一个变化事件（{@link GraphEvent}）、
 * 一个来源（{@link GraphSource}）。**核心不认识任何具体来源**（外部任务系统…），
 * 也不解析 `document` 的内容——图的业务语义（有哪些步骤、怎么连边）全部由来源自己算。
 *
 * 四条边界：
 * - **文件图也是来源**（内置来源）：核心不再有「图 = 一个 JSON 文件」的隐含假设，
 *   「图从哪来」只有一条路——问来源。
 * - **只读由来源声明**：`readonly` 为真的图，核心禁用改图 / 执行 / 触发器；
 *   写操作只保留「用户的摆位与设置」（那是用户数据，不是图内容）。
 * - **实例归来源**：{@link GraphSource.instances} / {@link GraphSource.instance} 是可选的；
 *   有实例的来源（跟随外部任务的那种）让 `run/*` 与暂停 / 继续先问它，没有就走核心自己的磁盘实例。
 * - **异步只在读图这一侧**：来源可能读盘（文件图）或读会话（外部来源），`list` / `graphOf` 是异步；
 *   判只读（{@link GraphSource.readonlyOf}）与实例查询保持同步——它们是界面的热路径。
 *
 * @experimental 接口版本见 {@link GRAPH_SOURCE_API}；字段**只增不删**，未知版本降级为「只读展示、不订阅」。
 * @module @xiaoso/dsh-workflow-lite/shared/graphSource
 */

import type { InstanceSummary, InstanceView } from './runState.ts'
import type { ValidationProblem, WorkflowDocument, WorkflowEntry } from './types.ts'

/**
 * 扩展点的接口版本。
 *
 * 演进规则：只升不降、字段只增不删。核心按 `>= 1` 兼容；来源报出核心不认识的更高版本时，
 * 核心只用 `list` / `graphOf` 做只读展示，**不订阅**它的事件（避免事件形状变了撞坏画布）。
 */
export const GRAPH_SOURCE_API = 1

/** 一张只读图：核心需要的全部信息，不含任何业务语义。 */
export interface ReadonlyGraph {
  /** 图的稳定身份（核心用它做缓存键、布局键、设置键）。 */
  key: string
  /** 展示名（工作流中心与画布标题）。 */
  title: string
  /** 节点与边——就是普通的 `WorkflowDocument`，核心不解析内容、只做形状校验。 */
  document: WorkflowDocument
  /**
   * 这张图能不能改 / 能不能执行。
   *
   * - `true`：核心禁用改图、执行、触发器（只留摆位与设置）；
   * - `false`：磁盘上的普通文件图。
   */
  readonly: boolean
  /** 来源身份（日志与解绑用；同一来源的所有图共用）。 */
  sourceId: string
  /**
   * 来源的展示名（来源自己给自己的名字）。
   *
   * i18n 文案由来源给：核心的界面文案里不写死任何具体来源的名字。
   */
  sourceLabel: string
  /**
   * 这张图的**变更标识**（来源自己给：文件哈希、事件序号、任务 mtime…）。
   *
   * 核心只用它做缓存键（触发卡片等「读一次就缓存」的地方），**不解析它的含义**。
   * 不给就等于「每次都可能变」。
   */
  version?: string
  /**
   * 来源算这张图时读入阶段的问题（`compile` 级会挡住触发 / 计划）。
   *
   * 与 `warnings` 的分工：`problems` 是「这张图本身读不干净」（来源从磁盘 / 来源读来的），
   * `warnings` 是「算出来后形状可疑」的提示。
   */
  problems?: readonly ValidationProblem[]
  /**
   * 来源算图时发现的结构问题（给人看的提示）。
   *
   * 级别只用 `hint`：图是来源自己算的、用户改不了，这类提示是给排查用的，不该像保存级问题那样拦人。
   */
  warnings?: readonly GraphWarning[]
}

/** 来源算图时给的一条提示。 */
export interface GraphWarning {
  level: 'hint' | 'warning'
  /** 机器可读的分类（界面上按它归组，如 `derived_shape`）。 */
  code: string
  /** 人读的一句话。 */
  message: string
}

/**
 * 一个事件：告诉核心「这张图变了」。
 *
 * **当前状态：已定义、未接线。** 核心还没有订阅者，两个内置来源也都还没实现 `subscribe`
 *（画布的刷新走 RPC 轮询，够用）。留它在契约里是因为上游建议 2 明确要求
 *「对外订阅或被动接收外部事件」——将来接实时刷新时改这里，不改形状。
 * 「没实现 `subscribe` 的来源照常工作」由 `tests/host/graphSource.spec.ts` 钉住。
 */
export interface GraphEvent {
  /** 变化的是哪张图（{@link ReadonlyGraph.key}）。 */
  key: string
  /** 变化后的完整图。核心**不做增量合并**——图归来源算。 */
  graph: ReadonlyGraph
  /** 事件时刻（epoch ms）：甘特与排序用它；缺席时核心用 `now`。 */
  at?: number
}

/**
 * 一个来源：核心暴露给外部的唯一入口。
 *
 * 最小实现只需 {@link list} / {@link graphOf}；变化的来源再加 {@link subscribe}；
 * 有实例的来源（跟随外部任务的）再加 {@link instances} / {@link instance} 那一组。
 */
export interface GraphSource {
  /** 来源身份（同一来源的所有图共用；也是日志里的前缀）。 */
  id: string
  /** 实现的接口版本（{@link GRAPH_SOURCE_API}）。 */
  apiVersion: number
  /**
   * 来源里的所有图入口（`graph/list` 的追加项）。
   *
   * 只给入口的形状（名字、步数、只读、展示名），**不解算图**：列表会被界面频繁调用，
   * 详细内容由 {@link graphOf} 按名取。
   */
  list(query?: GraphQuery): Promise<readonly WorkflowEntry[]>
  /**
   * 这个图名归不归本来源管、只读还是可写；**不读图、不解算**（判只读的热路径用它）。
   *
   * 不归本来源管回 `undefined`（由下一个来源接管）。给不出轻量判断的来源可以不实现，
   * 注册表退回 {@link graphOf} 的 `readonly`（代价是读一次图）。
   */
  readonlyOf?(name: string): boolean | undefined
  /** 按图名取一张图；不归这个来源管就回 `undefined`。 */
  graphOf(name: string, query?: GraphQuery): Promise<ReadonlyGraph | undefined>
  /**
   * 订阅变化；返回取消订阅。**可选**——没必要订阅的来源可以不给（现在两个内置来源都不给）。
   *
   * 见 {@link GraphEvent} 的「已定义、未接线」。
   */
  subscribe?(listener: (event: GraphEvent) => void): () => void
  /**
   * 实例列表（`run/list` 的追加项）；没有实例的来源不给。
   *
   * 可以是异步：从历史恢复实例（读投影、按当前任务目录重建图）是来源自己的事。
   */
  instances?(session: string | undefined, all: boolean): Promise<InstanceSummary[]>
  /** 实例详情（`run/load`）；不在时回 `undefined`。 */
  instance?(id: string): InstanceView | undefined
  /** 这个实例属于哪个来源（`run/file` 等按来源读文件）；不在时回 `undefined`。 */
  instanceSourceOf?(id: string): GraphInstanceSource | undefined
  /** 实例的归属会话（暂停 / 继续落在它上面）；没有回 `undefined`。 */
  instanceSessionOf?(id: string): string | undefined
  /** 这个实例是从历史恢复的（没有正在跟随的会话，暂停 / 继续无意义）。 */
  instanceRestoredOf?(id: string): boolean
  /** 图名对应的实例 id（`run/latest` 按图名找实例）；没有回 `undefined`。 */
  instanceIdOf?(name: string): string | undefined
  /** 删掉来源里这个实例（`run/delete`）；不是本来源的实例回 `false`。 */
  removeInstance?(id: string): boolean
  /**
   * 这个实例已经「关掉」了（来源那一侧的工作已完成 / 归档）：暂停与继续都没有意义。
   *
   * 核心据此拒绝 `follow/control`，免得把已完成的工作再跑一轮。没有这个概念的回 `false`。
   */
  instanceClosedOf?(id: string): boolean
  /**
   * 这张图对应的工作已经关掉了（按**图名**判，不需要实例）：已完成 / 已归档。
   *
   * 没有实例的图也要能给出这个判断——暂停 / 继续的第一道门就是这个。
   */
  workflowClosedOf?(name: string): Promise<boolean>
  /**
   * 「继续」时发给会话的正文补充（比如来源自己的「进行到第几步」）。
   *
   * 核心只发一句通用的话；来源能说出更具体的进度时用这个补上，回 `undefined` 就用通用的。
   */
  hintOf?(name: string, session: string): Promise<string | undefined>
  /** 按图名现场补一个实例（`run/latest` 打开从没建过实例的图）；没有这种能力的来源不给。 */
  ensureInstance?(name: string, session: string | undefined): Promise<string | undefined>
}

/** 查图 / 列图时由核心带下去的上下文（来源自己决定用不用得上）。 */
export interface GraphQuery {
  /** 调用方会话的工作目录（扫工作区、算标题用）。 */
  cwd?: string
  /** 调用方会话（没有实例的图现场算要读它的会话记录）。 */
  session?: string
}

/** 一个实例的读取源：图 + 工作区（按来源读文件 / 列目录时用）。 */
export interface GraphInstanceSource {
  document: WorkflowDocument
  cwd?: string
}

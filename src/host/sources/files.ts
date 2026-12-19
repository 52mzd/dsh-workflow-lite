/**
 * dsh-workflow-lite — 内置的**文件图来源**（`graphs/<name>.json`）。
 *
 * 有了它，「图从哪来」只剩一条路：核心向注册表要图，文件图与外部来源走同一套契约。
 * 它自己不做缓存——仓储本来就有；它只负责把仓储的形状翻译成 {@link ReadonlyGraph}。
 *
 * **只读为假**：文件图是用户能改能跑的那种，写操作照旧走仓储。
 *
 * @module @xiaoso/dsh-workflow-lite/host/sources/files
 */

import { existsSync } from 'node:fs'
import { GRAPH_SOURCE_API, type GraphSource, type ReadonlyGraph } from '../../shared/graphSource.ts'
import type { WorkflowDocument, WorkflowEntry } from '../../shared/types.ts'
import { workflowFile } from '../store/paths.ts'
import type { Repository } from '../store/repository.ts'

/**
 * 图读不出来时交出去的空壳（带上 `problems`，调用方据此判「保存级问题」）。
 *
 * 形状与 `graph/load` 给破损图的那个空壳一致。
 */
function emptyDocument(): WorkflowDocument {
  return { nodes: [], edges: [], viewport: { x: 0, y: 0, zoom: 1 } }
}

/** 内置文件图来源的身份（日志里用的前缀）。 */
export const FILE_SOURCE_ID = 'files'

/** 文件图来源的展示名。 */
export const FILE_SOURCE_LABEL = '本地工作流'

/**
 * 文件图来源。
 *
 * `list` 与仓储的列表一一对应（文件图的入口形状由仓储算）；`graphOf` 只在**能加载**时给图——
 * 保存级破损的文件图仍由 `graph/load` 的原始路径返回（错误态要它回原文与问题清单，
 * 那是「读一份坏文件」的界面语义，不是「来源给一张图」）。
 */
export function createFileSource(repository: () => Repository, dataDir: () => string): GraphSource {
  return {
    id: FILE_SOURCE_ID,
    apiVersion: GRAPH_SOURCE_API,
    async list(): Promise<WorkflowEntry[]> {
      const listed = await repository().list()
      // 文件图的入口原样给；`source` 缺省就是文件图，标识留给外部来源。
      return listed.workflows
    },
    readonlyOf(name: string): boolean | undefined {
      // 盘上有这个图 = 文件图 = 可写；没有就不归我管（交给外部来源）。
      // 用 `existsSync` 而不是读文件：判只读是保存 / 执行 / 触发器投递前的热路径。
      return existsSync(workflowFile(dataDir(), name)) ? false : undefined
    },
    async graphOf(name: string): Promise<ReadonlyGraph | undefined> {
      const load = await repository().load(name)
      // 文件不在 = 不归我管；**在但读不出**也要给图（空壳 + 问题清单），
      // 否则调用方分不清「没有这张图」与「这张图坏了」。
      if (!load.exists) return undefined
      return {
        key: load.name,
        title: load.name,
        document: load.document ?? emptyDocument(),
        readonly: false,
        sourceId: FILE_SOURCE_ID,
        sourceLabel: FILE_SOURCE_LABEL,
        // 整图哈希就是变更标识：触发卡片按它缓存，不必再 `stat` 一次文件。
        ...(load.hash === null ? {} : { version: load.hash }),
        problems: load.problems,
      }
    },
  }
}

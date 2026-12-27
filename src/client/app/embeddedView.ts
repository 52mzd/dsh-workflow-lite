/** Optional integration for windows that own their workspace and navigation. */
import { createContext, type PointerEvent, type RefObject } from 'react'
import type { Point, ResourceItem, WorkflowEntry } from '../../shared/types.ts'
import type { GraphView } from '../../shared/wire/graph.ts'
import type { StepSource } from '../model/library.ts'
import type { RunWorkspace } from './runWorkspace.ts'

export interface EditorActions {
  flush(): Promise<boolean>
  /** 从执行对话框换工作区时，保留即将执行的可编辑模板。 */
  preferTemplate(workspace: string): void
  workflows(): Promise<WorkflowEntry[]>
  openInstance(id: string, current?: () => boolean): Promise<boolean>
  /** 只在当前图已核对过读取结果时返回 true。 */
  refreshProgress(sourceKey: string, current?: () => boolean): Promise<boolean>
  openTemplate(
    name: string,
    sourceKey?: string,
    view?: GraphView,
    current?: () => boolean,
  ): Promise<boolean>
  create(): Promise<void>
  add(source: StepSource, client?: Point): void
}

export interface EditorLocation {
  workflow: string | null
  instance: string | null
  readOnly: boolean
  sourceKey?: string
  view?: GraphView
}

export interface EmbeddedView {
  workspace: RunWorkspace
  /** 跟随操作仅适用于此来源。null 表示仅查看，省略沿用宿主行为。 */
  followSource?: string | null
  /** 仅切换展示卡的来源，保留编辑状态和视口。 */
  displayScope?: string | undefined
  /** 可编辑模板中占位文件的实际去向，仅供显示。普通资源沿用原路径。 */
  templateFile?(node: string, item: ResourceItem, outputRoot?: string): string | undefined
  /** 在桌面小窗口按可用空间显示整张小图，不改变大图的裁剪策略。 */
  fitSmall?: boolean
  actions: RefObject<EditorActions | null>
  /** 用户在画布内主动选图或选实例，即使来源没变，也要停止先前的跟随。 */
  onUserNavigation?(): void
  onLocation(location: EditorLocation): void
  startDrag(event: PointerEvent<HTMLButtonElement>, source: StepSource): void
}

export const EmbeddedViewContext = createContext<EmbeddedView | null>(null)

// A new source can reach the editor before onLocation reaches the shell.
// Check the graph being rendered. The host still verifies session ownership.
export function showFollowTools(scope: EmbeddedView['followSource'], sourceKey?: string) {
  return scope === undefined || (!!scope && scope === sourceKey)
}

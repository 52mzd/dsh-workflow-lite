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
  refreshProgress(sourceKey: string): Promise<void>
  openTemplate(name: string, sourceKey?: string, view?: GraphView): Promise<void>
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

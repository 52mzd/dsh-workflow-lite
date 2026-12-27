import '@xyflow/react/dist/base.css'
import { memo, useLayoutEffect, useMemo, useRef } from 'react'
import { attachDownload } from '../../../src/client/app/download'
import { EmbeddedViewContext, type EmbeddedView } from '../../../src/client/app/embeddedView'
import { folderName } from '../../../src/client/model/hostPath'
import { type T, zh } from '../../../src/client/i18n'
import { WorkflowView } from '../../../src/client/ui/shell/WorkflowView'
import { resolveOutputPath } from '../../../src/shared/outputPaths'
import { artifact } from '../../shared/taskArtifact'
import { createStepDrag } from './stepDrag'
import { studioHost, type StudioProps } from './StudioHost'

export type { StudioLaunch, StudioProps } from './StudioHost'
export type { EditorLocation, EditorActions } from '../../../src/client/app/embeddedView'

// Workflow and version lists count every node, including resources and inputs.
const labels: Partial<Record<Parameters<T>[0], string>> = {
  'wf.steps': '张卡片',
  'ver.steps': '{n} 张卡片',
  'pack.wayDownload': '保存到本机',
  'pack.wayDownloadDesc': '生成 .wflite.zip 工作流包，选择保存位置。',
  'pack.downloading': '正在准备文件 {done} / {total}',
  'skillExport.download': '保存 ZIP',
  'plan.download': '保存到本机',
  'run.notifyTip': '开启后，下次继续该会话时会附上改动说明。保存不会自动启动客户端。',
  'run.savedPending': '已保存，下次继续该会话时会发送改动说明。',
  'starter.tasks.documentNote':
    '关联 SpecRune 任务时读取任务文档，未关联时使用本次执行的产物。保留已有内容。',
  'plan.forModelHint':
    '预览发给客户端的工作流正文。执行时会填入实例编号和回答，并附上所关联的任务资料。',
}
const t: T = (key) => labels[key] ?? zh[key]
const Editor = memo(WorkflowView)

type Props = StudioProps &
  Pick<EmbeddedView, 'actions' | 'onLocation' | 'onUserNavigation'> & {
    recent: string[]
    openWorkspace(path?: string): Promise<string | null>
  }

// Each trusted workspace owns a separate editor. Keep it mounted across tab
// changes so unsaved edits, history, and the viewport survive client activity.
export default function Studio(props: Props) {
  const { root, active, actions, recent, onLocation, onUserNavigation } = props
  const host = useMemo(() => studioHost(props), [root])
  const place = useMemo(() => ({ kind: 'page' as const, workspace: root }), [root])
  const drag = useMemo(() => createStepDrag(actions), [actions])
  const open = useRef(props.openWorkspace)
  useLayoutEffect(() => {
    host.update(props)
    open.current = props.openWorkspace
  })
  useLayoutEffect(() => attachDownload(host.download), [host])
  useLayoutEffect(() => drag.cancel, [drag, active, root])
  const view = useMemo<EmbeddedView>(
    () => ({
      actions,
      onLocation,
      onUserNavigation,
      followSource: props.followSource,
      startDrag: drag.startDrag,
      displayScope: props.linkedTask ?? '',
      templateFile(node, item, outputRoot) {
        const file = item.kind === 'file' && artifact(node, item.value)
        if (!file) return undefined
        return resolveOutputPath(
          props.linkedTask ? '.specrune/tasks/' + props.linkedTask : outputRoot,
          file,
        )
      },
      fitSmall: true,
      workspace: {
        cwd: root || undefined,
        unchosen: !root,
        choosable: true,
        choices: recent.map((path) => ({ path, name: folderName(path), updatedAt: 0 })),
        choose(path) {
          if (root !== path) void open.current(path)
        },
        browse() {
          void open.current()
        },
      },
    }),
    [
      root,
      recent,
      drag,
      actions,
      onLocation,
      onUserNavigation,
      props.linkedTask,
      props.followSource,
    ],
  )
  return (
    <div
      className="original-studio"
      hidden={!active}
      style={{ width: '100%', height: '100%', minHeight: 0 }}
    >
      <EmbeddedViewContext.Provider value={view}>
        <Editor
          key={root}
          t={t}
          place={place}
          rpc={host.rpc}
          sessions={host.sessions}
          desktop={host.desktop}
        />
      </EmbeddedViewContext.Provider>
    </div>
  )
}

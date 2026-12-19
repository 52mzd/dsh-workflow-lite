import '@xyflow/react/dist/base.css'
import { useLayoutEffect, useMemo, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useShowPrefs } from '../../../src/client/app/showPrefs'
import { type T, zh } from '../../../src/client/i18n'
import type { ShowLegendKey } from '../../../src/client/model/showLegend'
import { ZoomDock } from '../../../src/client/ui/chrome/Dock'
import dock from '../../../src/client/ui/chrome/dock.module.css'
import top from '../../../src/client/ui/chrome/topbar.module.css'
import { BoardThemeContext } from '../../../src/client/ui/files/boardFrame'
import { DocViewer } from '../../../src/client/ui/files/DocViewer'
import { Icon } from '../../../src/client/ui/kit/Icon'
import { itemName, KIND_ICON, KIND_LABEL } from '../../../src/client/ui/kit/resourceUi'
import ui from '../../../src/client/ui/kit/ui.module.css'
import { CanvasSession, CanvasSessionProvider } from '../../../src/client/ui/motion/canvasSession'
import { TipLayer } from '../../../src/client/ui/shell/TipLayer'
import shell from '../../../src/client/ui/shell/shell.module.css'
import { useViewTheme } from '../../../src/client/ui/shell/workflowView/useViewTheme'
import { ShowCanvas } from '../../../src/client/ui/show/ShowCanvas'
import { ShowPicker } from '../../../src/client/ui/show/ShowControls'
import { analyzeGraph } from '../../../src/shared/graph'
import { isResource } from '../../../src/shared/model'
import type { ResourceItem, WorkflowDocument } from '../../../src/shared/types'
import { native } from '../client'
import type { Workflow } from './document'
import css from './OriginalView.module.css'

const t: T = (key) =>
  key === 'keys.showToggle' || key === 'keys.showBack' ? '退出原版画布' : zh[key]
const insets = { left: 0, right: 0 }

// Upstream always asks a live host for SKILL.md. Show the template's reference instead.
// This projection is private to the viewer. Export and execution use the original graph.
function previewDocument(doc: WorkflowDocument): WorkflowDocument {
  return {
    ...doc,
    nodes: doc.nodes.map((node) => {
      if (!isResource(node) || !node.data.items.some((entry) => entry.kind === 'skill')) return node
      const items = node.data.items.map((entry): ResourceItem =>
        entry.kind === 'skill'
          ? {
              kind: 'text',
              value: ['Skill · ' + entry.value, entry.note].filter(Boolean).join('\n\n'),
            }
          : entry,
      )
      return { ...node, data: { ...node.data, items } }
    }),
  }
}

function ResourceViewer({ item, close }: { item: ResourceItem; close: () => void }) {
  const kind = t(KIND_LABEL[item.kind])
  const text = item.kind === 'text'
  const path = item.kind === 'file' || item.kind === 'folder'
  return (
    <DocViewer
      t={t}
      name={itemName(item) || kind}
      badge={<Icon name={KIND_ICON[item.kind]} size={18} />}
      meta={text ? kind : kind + ' · 模板引用'}
      body={{
        kind: 'text',
        text: [item.value, item.note].filter(Boolean).join('\n\n'),
        format: text ? 'markdown' : 'plain',
      }}
      copyPath={item.value}
      copyLabel={path ? t('file.copyPath') : '复制内容'}
      openPath={null}
      desktop={undefined}
      testId="original-resource"
      onClose={close}
    />
  )
}

export default function OriginalView({
  workflow,
  close,
}: {
  workflow: Workflow
  close: () => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const rootRef = useRef<HTMLDivElement>(null)
  const initialFocus = useRef<HTMLElement | null>(null)
  const fitRef = useRef<(() => void) | null>(null)
  const [session] = useState(() => new CanvasSession())
  const [keysOpen, setKeysOpen] = useState(false)
  const [legend, setLegend] = useState<readonly ShowLegendKey[]>()
  const [resource, showResource] = useState<ResourceItem>()
  const [toolbar, setToolbar] = useState<HTMLDivElement | null>(null)
  const [tips, setTips] = useState<HTMLDivElement | null>(null)
  const { theme, themeVars, look, board } = useViewTheme({ rootRef })
  const { pick, setPick } = useShowPrefs(workflow.name, 'template')
  const doc = useMemo(() => previewDocument(workflow.document), [workflow.document])
  const analysis = useMemo(() => analyzeGraph(doc), [doc])
  const display = useMemo(
    () => ({
      run: null,
      open(id: string, index: number) {
        const node = workflow.document.nodes.find((entry) => entry.id === id)
        if (node && isResource(node)) showResource(node.data.items[index])
      },
    }),
    [workflow.document],
  )
  const mac = native && /Mac/.test(navigator.platform)

  useLayoutEffect(() => {
    const el = dialog.current!
    el.showModal()
    initialFocus.current =
      document.activeElement instanceof HTMLElement ? document.activeElement : null
    return () => {
      el.close()
      session.dispose()
    }
  }, [session])

  return createPortal(
    <dialog
      ref={dialog}
      className={css.preview}
      aria-label={'原版画布 · ' + workflow.name}
      onCancel={(event) => {
        event.preventDefault()
        close()
      }}
      onKeyDownCapture={(event) => {
        // Escape first belongs to the upstream popover, card, or interactive board.
        if (event.key !== 'Escape') return
        event.preventDefault()
        // Return focus before a popover removes the focused control during its exit.
        if (event.target instanceof Element && event.target.closest('[role="dialog"]'))
          initialFocus.current?.focus({ preventScroll: true })
      }}
      onKeyDown={(event) => {
        event.stopPropagation()
        if (event.metaKey || event.altKey || event.ctrlKey || event.nativeEvent.isComposing) return
        const key = event.key.toLowerCase()
        if (key === 'escape' || key === 'e') close()
        if (key === 'f') fitRef.current?.()
      }}
    >
      <CanvasSessionProvider value={session}>
        <BoardThemeContext.Provider value={board}>
          <div
            ref={rootRef}
            className={shell.root + ' ' + dock.root}
            style={themeVars}
            data-workflow-lite-view=""
            data-light-theme={theme.light}
            data-dark-theme={theme.dark}
            data-look={look}
            data-library="closed"
            data-panel="closed"
            data-mode="template"
          >
            <ShowCanvas
              t={t}
              doc={doc}
              analysis={analysis}
              pick={pick}
              loadKey={workflow.name}
              insets={insets}
              display={display}
              from={doc.viewport}
              fitRef={fitRef}
              onLegend={setLegend}
              onExit={close}
            />
            <div className={shell.top} data-mac={mac || undefined}>
              <div ref={setToolbar} className={[ui.panel, top.pill, css.title].join(' ')}>
                <Icon name="eye" size={16} />
                <strong data-wl-tip={workflow.name} data-wl-tip-overflow="">
                  {workflow.name}
                </strong>
                <span className={ui.divider} />
                <ShowPicker t={t} pick={pick} onPick={setPick} layer={toolbar} active />
              </div>
              {mac && <div data-tauri-drag-region="" className={css.drag} />}
              <div className={[ui.panel, top.pill, css.exit].join(' ')}>
                <button
                  type="button"
                  className={ui.btn}
                  onClick={close}
                  data-wl-tip="退出原版画布  Esc"
                >
                  <Icon name="x" size={14} />
                  退出展示
                </button>
              </div>
            </div>
            <ZoomDock
              t={t}
              keysOpen={keysOpen}
              setKeysOpen={setKeysOpen}
              onFit={() => fitRef.current?.()}
              show
              legend={legend}
            />
            {resource && <ResourceViewer item={resource} close={() => showResource(undefined)} />}
            <div ref={setTips} className={css.tips} />
            <TipLayer
              root={rootRef.current}
              layer={tips && rootRef.current && { root: rootRef.current, tips }}
            />
          </div>
        </BoardThemeContext.Provider>
      </CanvasSessionProvider>
    </dialog>,
    document.body,
  )
}

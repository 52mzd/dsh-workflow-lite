// The bundler's stylesheet preload listeners can outlive the first import.
// Keep their closure outside the scene so they cannot pin a detached ring,
// its session, or the geometry buffers when returning to the workbench.
const loadSurface = () => import('../surface')

// The workbench owns ordinary workflow edits. This slot is exclusively for
// one authorized SpecRune snapshot and its linked, read-only documents.
export function createSurface(state) {
  const { $, host, api, signal, button, el, hint, sheet } = state
  const status = $('#graphStatus'),
    toggle = $('#defineView')
  let studio,
    loading,
    observer,
    displayed,
    request = 0
  function lazy() {
    return (loading ??= loadSurface()
      .then(({ connect }) => {
        if (signal.aborted) throw Error()
        studio = connect({
          holder: host,
          get: api,
          onStep(id, owner) {
            if (state.graphMode && owner === state.task?.id) state.taskReader.canvasPick(id)
          },
        })
        const canvas = host.querySelector('[data-workspace=task]')
        observer = new MutationObserver(() => {
          toggle.textContent = canvas.dataset.view === 'definition' ? '返回进度图' : '完整流程'
        })
        observer.observe(canvas, { attributes: true, attributeFilter: ['data-view'] })
        return studio
      })
      .catch((error) => {
        loading = null
        throw error
      }))
  }
  toggle.onclick = async () => {
    toggle.disabled = true
    try {
      await studio?.toggleDefinition()
    } catch {
      hint('暂时无法切换流程图，请重试。')
    } finally {
      toggle.disabled = false
    }
  }
  async function update(task) {
    if (!task || !state.graphMode || signal.aborted || sheet.inert) return
    const ticket = ++request
    if (displayed !== task.id) {
      studio?.hide()
      status.textContent = '正在读取流程图…'
      status.hidden = false
      toggle.hidden = true
    }
    try {
      const [view, graph] = await Promise.all([lazy(), state.taskReader.graph(task)])
      if (ticket !== request) return
      await view.project(task, graph)
      if (ticket !== request) return
      displayed = task.id
      view.highlight(state.activeStep || '')
      status.hidden = true
      toggle.hidden = !view.hasDefinition()
    } catch {
      if (ticket !== request) return
      displayed = null
      toggle.hidden = true
      status.hidden = false
      status.replaceChildren(
        el('span', '暂时无法显示工作流。'),
        button('重试', () => update(task)),
      )
    }
  }
  function setFlowVisible(show) {
    sheet.inert = !show
    if (!show) return
    // A second click cancels a pending fade without remounting the canvas.
    request++
    sheet.hidden = false
    sheet.removeAttribute('data-leaving')
  }
  function release() {
    request++
    displayed = null
    studio?.hide()
  }
  function hide() {
    if (sheet.hidden) return
    const ticket = ++request
    sheet.setAttribute('data-leaving', '')
    function finish() {
      if (ticket !== request) return
      sheet.hidden = true
      sheet.removeAttribute('data-leaving')
      release()
    }
    const fade = sheet.getAnimations().find((a) => a.transitionProperty === 'opacity')
    if (fade) fade.finished.then(finish, finish)
    else finish()
  }
  async function docs(source) {
    try {
      ;(await lazy()).docs(source)
    } catch {
      hint('暂时无法读取文档。')
    }
  }
  return {
    update,
    setFlowVisible,
    hide,
    docs,
    lazy,
    highlight: (id) => studio?.highlight(id),
    clearPane: () => studio?.pane.clear(),
    suspend() {
      if (!sheet.hidden) {
        sheet.hidden = true
        sheet.inert = true
        sheet.removeAttribute('data-leaving')
        release()
      }
    },
    dispose() {
      request++
      observer?.disconnect()
      studio?.dispose()
    },
  }
}

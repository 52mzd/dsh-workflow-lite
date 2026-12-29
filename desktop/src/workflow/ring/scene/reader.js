import { zh } from '../../../../../src/client/i18n/library'
import {
  presetCallDetails,
  presetCliDetails,
  presetPathNote,
  TASK_PRESETS,
} from '../../../../../src/client/model/library'
import { currentStep } from '../selection'

// The ring has its own plain-text detail pane. Use the same verified
// guide role, call and command references and file notes as the original canvas.
export function stepGuidance(data, inferred = false) {
  const preset = TASK_PRESETS.find(({ task }) => task?.appearance === data?.taskPreset)
  const description = data?.description || data?.desc
  if (!preset) return { description, section: ['步骤提示词', data?.prompt] }
  const t = (key) => zh[key]
  const cli = presetCliDetails(preset, t)
  const paths = presetPathNote(preset, t)
  const notes = [zh[preset.task.artifactsKey], paths, zh['step.taskGuide']]
  return {
    description: inferred ? zh[preset.descKey] : description,
    calls: presetCallDetails(preset, t),
    commands: cli && [
      cli.title,
      cli.entries.map(({ usage, purpose }) => `${usage}\n${purpose}`).join('\n\n'),
    ],
    section: [zh['step.taskArtifacts'], notes.filter(Boolean).join('\n').replaceAll('`', '')],
  }
}

export function createTaskReader(state) {
  const {
    $,
    $$,
    AG,
    api,
    badge,
    button,
    chart,
    client,
    closeChat,
    el,
    host,
    hostsOf,
    inspect,
    leaveTask,
    nameOf,
    set,
    size,
    timeOf,
  } = state

  const strip = $('#visits'),
    tabs = $$('#readerTabs button'),
    positions = new Map()
  const compact = matchMedia('(max-width: 1119px), (aspect-ratio < 21/20)')
  let owner = '',
    key = '',
    paneMode = 'chat',
    browse = false,
    focusKey = 0,
    pick = '',
    source = null,
    pending = null,
    epoch = 0,
    lastStep = '',
    lastVisit = '',
    loadedInfo = '',
    readerKey = ''
  const graphKey = (t) => t.id + '@' + t.revision
  function graph(t) {
    const k = graphKey(t)
    if (pending?.key !== k) {
      const request = api('workflow', { id: t.id })
        .then((g) => {
          if (!g.document?.nodes || !g.progress) throw Error()
          if (pending?.key === k) source = g
          return g
        })
        .catch((e) => {
          if (pending?.key === k) pending = null
          throw e
        })
      pending = { key: k, request }
    }
    return pending.request
  }
  function reset() {
    epoch++
    focusKey++
    owner = key = pick = lastStep = lastVisit = loadedInfo = readerKey = ''
    source = pending = null
    browse = false
    applyTab('chat')
    set('#relatedCount', '')
    positions.clear()
    chart.clearPane()
    strip.replaceChildren()
    set('#taskName', '')
    $('#taskName').removeAttribute('title')
    set('#stepCode', '')
    delete $('#stepInfo').dataset.step
    $('#stepInfo').replaceChildren()
    $('#docStatus').hidden = true
    zoom('')
  }
  // Keep the title and execution trail in the left column. The narrow view
  // and classic layout render the same controls outside the scaled board.
  function arrange(compactView) {
    const rail = $('.lt'),
      bar = $('#taskBar'),
      lens = $('#lens'),
      list = $('#taskList')
    const trail = $('#playback'),
      overlay = $('#flow')
    const docked = !compactView && !host.classList.contains('classic')
    if (docked) {
      const heading = rail.querySelector('.sec-h')
      if (lens.parentElement !== heading) heading.append(lens)
      if (bar.parentElement !== rail) heading.after(bar)
      if (trail.parentElement !== rail) rail.append(trail)
    } else {
      if (lens.previousElementSibling !== list) list.after(lens)
      if (bar.parentElement !== overlay.parentElement) overlay.before(bar)
      if (trail.parentElement !== overlay.parentElement) overlay.after(trail)
    }
  }
  function layout() {
    const exists = !!state.task
    host.classList.toggle('in-task', exists)
    arrange(state.narrow)
    $('#lens').hidden = $('#taskBar').hidden = $('#playback').hidden = !exists
    $('#readActions').hidden = !exists || !!state.activeStep
    if (!exists) return
    set('#taskName', state.task.title)
    $('#taskName').title = state.task.title
    set(
      '#sequenceState',
      (state.task.live ? 'LIVE' : state.task.archived ? 'ARCHIVE' : 'HISTORY') +
        ' / ' +
        hostsOf(state.task),
    )
    set('#sequenceLabel', state.task.live ? '正在跟随' : '执行路径')
    const k = graphKey(state.task)
    if (k !== key) {
      const old = strip.scrollLeft,
        followEnd = strip.scrollWidth - old - strip.clientWidth < 24
      const labels = new Map(state.task.steps.map((s) => [s.id, nameOf(s)]))
      const list = state.task.visits.map((v, i) => {
        const b = button('', () => inspect(v.id, i), 'trail-step')
        b.append(el('span', v.id), el('b', labels.get(v.id) || ''))
        if (v.tied) b.append(el('small', '同刻'))
        if (v.round > 1) b.append(el('small', '×' + v.round))
        b.title =
          (v.tied ? '同刻 · 顺序未知 · ' : '') +
          (labels.get(v.id) || v.id) +
          ' · ' +
          client(v.host) +
          ' · ' +
          timeOf(v.at) +
          ' · 第 ' +
          v.round +
          ' 轮'
        b.setAttribute('aria-label', b.title)
        b.dataset.token = v.token
        b.style.setProperty(
          '--tone',
          AG[1 + (state.task.steps.findIndex((s) => s.id === v.id) % size)]?.col || 'var(--ice)',
        )
        return b
      })
      strip.replaceChildren(...list)
      if (!list.length) strip.textContent = '暂无会话执行记录'
      strip.scrollLeft = owner !== state.task.id || followEnd ? strip.scrollWidth : old
      key = k
      owner = state.task.id
    }
    const i = state.task.visits.findIndex((v) => v.token === state.chosen)
    set('#visitPosition', (i < 0 ? '–' : i + 1) + ' / ' + state.task.visits.length)
    $('#playback [data-act=prev]').disabled = i <= 0
    $('#playback [data-act=next]').disabled = i < 0 || i + 1 >= state.task.visits.length
    const changed = lastVisit !== state.chosen
    lastVisit = state.chosen
    for (const b of strip.children) {
      if (b.dataset.token === state.chosen) {
        b.setAttribute('aria-current', 'step')
        if (changed) {
          const r = b.getBoundingClientRect(),
            s = strip.getBoundingClientRect()
          if (r.left < s.left || r.right > s.right)
            strip.scrollLeft += r.left - s.left - (s.width - r.width) / 2
        }
      } else b.removeAttribute('aria-current')
    }
    for (const r of $$('#cls [data-step]')) {
      const picked = r.dataset.step === state.activeStep
      r.setAttribute('aria-pressed', String(picked))
      if (picked && changed) {
        const list = $('#cls'),
          a = r.getBoundingClientRect(),
          b = list.getBoundingClientRect()
        if (a.top < b.top || a.bottom > b.bottom) list.scrollTop += a.top - b.top - 12
      }
    }
  }
  function fileOf(id, g = source) {
    return g && Object.hasOwn(g.files || {}, id) ? g.files[id] + '.md' : ''
  }
  // Direction matters. Artifacts produced by a step precede the inputs it used.
  function neighbors(g, id, inputsFirst = false) {
    const ids = new Set()
    for (const doc of [g.document, g.definition]) {
      if (!doc) continue
      // On a document card, go upstream to its author before its consumers.
      for (const incoming of [inputsFirst, !inputsFirst]) {
        for (const edge of doc.edges) {
          if (incoming && edge.target === id) ids.add(edge.source)
          if (!incoming && edge.source === id) ids.add(edge.target)
        }
      }
    }
    return Array.from(ids)
  }
  function resolveStep(id) {
    const step = state.task?.steps.find((s) => s.id === id)
    if (step) return step
    const declared = source?.definition?.nodes.find((n) => n.id === id)
    if (declared && !fileOf(id)) return { id, title: declared.data.label, definitionOnly: true }
  }
  function canvasPick(id) {
    const file = fileOf(id)
    if (!file) {
      inspect(id)
      if (resolveStep(id)?.definitionOnly) select('info')
      return
    }
    const steps = state.task.steps.map((s) => s.id)
    const connected = neighbors(source, id, true).filter((k) => steps.includes(k))
    const step = connected[0]
    if (step && step !== state.activeStep) inspect(step)
    if (!state.activeStep) chooseDefault()
    browse = false
    pick = file
    focusKey++
    select('docs')
  }
  function detail(t, g, related) {
    const info = $('#stepInfo'),
      k = graphKey(t) + state.activeStep
    if (loadedInfo === k) return
    loadedInfo = k
    const step = t.steps.find((s) => s.id === state.activeStep)
    const data = (
      g.document.nodes.find((n) => n.id === state.activeStep) ||
      g.definition?.nodes.find((n) => n.id === state.activeStep)
    )?.data
    const blocks = []
    const section = (title, text) => {
      if (typeof text !== 'string' || !text.trim()) return
      blocks.push(el('h3', title), el('p', text))
    }
    const guidance = stepGuidance(data, step?.inferred)
    section('步骤说明', guidance.description)
    section(
      '执行依据',
      step
        ? step.inferred
          ? '根据任务产物推断，暂无会话记录。'
          : badge(step)
        : '当前流程未包含这一步',
    )
    if (related.length) {
      blocks.push(el('h3', '关联文档'))
      for (const path of related)
        blocks.push(
          button(
            path,
            () => {
              pick = path
              focusKey++
              select('docs')
            },
            'inline-doc',
          ),
        )
    }
    if (guidance.calls?.length) {
      const calls = el('section')
      calls.dataset.testid = 'wl-step-calls'
      calls.setAttribute('aria-label', zh['step.calls'])
      for (const { kind, name, purpose } of guidance.calls) {
        const title = zh[kind === 'skill' ? 'step.callSkillTitle' : 'step.callAgentTitle']
        const text = el('p')
        text.append(el('code', name), '\n', purpose)
        calls.append(el('h3', title), text)
      }
      blocks.push(calls)
    }
    if (guidance.commands) section(...guidance.commands)
    section(...guidance.section)
    const vs = t.visits.filter((v) => v.id === state.activeStep)
    if (vs.length) blocks.push(el('h3', '执行记录'))
    for (const v of vs)
      blocks.push(
        button(
          '第 ' + v.round + ' 轮　' + client(v.host) + '　' + timeOf(v.at),
          () => {
            const i = state.task.visits.findIndex((x) => x.token === v.token)
            if (i >= 0) {
              inspect(v.id, i)
              select('chat')
            }
          },
          'inline-doc',
        ),
      )
    info.dataset.step = state.activeStep
    info.replaceChildren(...blocks)
    info.scrollTop = positions.get('info:' + state.activeStep) || 0
  }
  function chooseDefault() {
    const id = currentStep(state.task) || (!state.task?.visits.length && state.task?.steps[0]?.id)
    if (id && !state.activeStep) inspect(id)
  }
  function openDocs() {
    if (!state.task) return
    chooseDefault()
    if (state.activeStep) {
      browse = true
      select('docs')
    } else
      chart.docs({
        root: state.task.root,
        id: state.task.id,
        title: state.task.title,
        kind: 'task',
      })
  }
  async function update() {
    layout()
    const n = ++epoch,
      t = state.task,
      id = state.activeStep
    chart.highlight(id || '')
    if (!t || !id) return
    const isNew = id !== lastStep
    if (isNew) {
      browse = false
      lastStep = id
      focusKey++
      pick = ''
      set('#relatedCount', '')
    }
    const step = resolveStep(id)
    set('#stepCode', id)
    set('#dialogue h2', nameOf(step) || id)
    const visit = t.visits.find((v) => v.token === state.chosen)
    set(
      '#stepHint',
      step?.definitionOnly
        ? '仅流程定义'
        : visit
          ? client(visit.host) + ' · 第 ' + visit.round + ' 轮'
          : badge(step || {}),
    )
    const docStatus = $('#docStatus')
    if (paneMode === 'docs' && readerKey !== t.id + '|' + focusKey) {
      docStatus.hidden = false
      docStatus.textContent = '正在定位文档…'
    }
    try {
      const g = await graph(t)
      if (n !== epoch || t.id !== state.task?.id || state.activeStep !== id) return
      const related = neighbors(g, id)
        .map((k) => fileOf(k, g))
        .filter(Boolean)
      set('#relatedCount', related.length ? String(related.length) : '')
      if (paneMode === 'info') {
        rememberInfo()
        detail(t, g, related)
        return
      }
      if (paneMode !== 'docs') return
      const studio = await chart.lazy()
      if (n !== epoch || t.id !== state.task?.id || state.activeStep !== id) return
      studio.pane.update({
        root: t.root,
        id: t.id,
        revision: t.revision,
        step: id,
        browse,
        related,
        pick: pick || undefined,
        focusKey,
      })
      readerKey = t.id + '|' + focusKey
      docStatus.hidden = true
    } catch {
      if (n !== epoch || paneMode === 'chat') return
      loadedInfo = ''
      const dest = paneMode === 'docs' ? docStatus : $('#stepInfo')
      dest.hidden = false
      dest.replaceChildren(el('p', '暂时无法读取任务。'), button('重试', update))
    }
  }
  function applyTab(pane) {
    paneMode = pane
    for (const b of tabs) {
      const active = pane === b.dataset.pane
      b.setAttribute('aria-pressed', String(active))
      $('#' + b.getAttribute('aria-controls')).hidden = !active
    }
  }
  function select(pane) {
    remember()
    applyTab(pane)
    if (pane === 'chat') restoreChat()
    update()
  }
  function zoom(next) {
    host.classList.toggle('wide-reader', next === 'reader')
    host.classList.toggle('wide-canvas', next === 'canvas')
    const labels = [
      ['#expandReader', next === 'reader' ? '还原阅读栏' : '展开阅读'],
      ['#focusCanvas', next === 'canvas' ? '还原画布' : '放大画布'],
    ]
    for (const [sel, label] of labels) {
      $(sel).title = label
      $(sel).setAttribute('aria-label', label)
      $(sel).setAttribute('aria-pressed', String(label.startsWith('还原')))
    }
  }
  function minimize() {
    if (!host.classList.contains('wide-reader') && !host.classList.contains('wide-canvas'))
      return false
    zoom('')
    return true
  }
  function init() {
    $('#exitTask').onclick = () => leaveTask()
    $('#viewChat').onclick = () => {
      chooseDefault()
      select('chat')
    }
    $('#closeReader').onclick = closeChat
    $('#expandReader').onclick = () => zoom(host.classList.contains('wide-reader') ? '' : 'reader')
    $('#focusCanvas').onclick = () => zoom(host.classList.contains('wide-canvas') ? '' : 'canvas')
    for (const b of tabs) b.onclick = () => select(b.dataset.pane)
    for (const b of tabs) b.setAttribute('aria-pressed', String(b.dataset.pane === 'chat'))
    strip.addEventListener(
      'wheel',
      (e) => {
        if (!e.deltaX && e.deltaY && strip.scrollWidth > strip.clientWidth) {
          e.preventDefault()
          strip.scrollLeft += e.deltaY
        }
      },
      { passive: false },
    )
  }
  function rememberInfo() {
    const info = $('#stepInfo')
    if (info.clientHeight && info.dataset.step)
      positions.set('info:' + info.dataset.step, info.scrollTop)
  }
  function remember() {
    rememberInfo()
    const sc = $('#conversation .messages')
    if (sc?.clientHeight && state.chosen && state.oldChat)
      positions.set('chat:' + state.chosen, sc.scrollTop)
  }
  function restoreChat() {
    const sc = $('#conversation .messages')
    if (sc?.clientHeight && state.chosen && state.oldChat)
      sc.scrollTop = positions.get('chat:' + state.chosen) || 0
  }
  return {
    init,
    update,
    openDocs,
    reset,
    layout,
    arrange,
    graph,
    canvasPick,
    chooseDefault,
    minimize,
    remember,
    restoreChat,
    resolveStep,
    close() {
      epoch++
      zoom('')
      select('chat')
    },
    compact: () => compact.matches,
  }
}

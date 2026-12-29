import { relayHosts } from '../../../clientHosts'
import { currentStep } from '../selection'
import {
  activateRow,
  chatRow,
  client,
  createHistoryActivity,
  hostCount,
  hostsOf,
  liveDirectory,
  readVisitChat,
} from './live'
import { createOrbit } from './orbit'
import { watchPage } from './orbitLifecycle'
import { createSurface } from './chart'
import { createTaskReader } from './reader'
export function mount(host, SR, api, navigate) {
  const $ = (sel) => SR.querySelector(sel),
    $$ = (sel) => SR.querySelectorAll(sel)
  const lifetime = new AbortController(),
    { signal } = lifetime
  let enabled = false,
    timer,
    clock

  const el = (name, text, cls = '') => {
    const n = document.createElement(name)
    n.className = cls
    if (text != null) n.textContent = text
    return n
  }
  const button = (text, fn, cls = 'tb') => {
    const b = el('button', text, cls)
    b.type = 'button'
    b.addEventListener('click', fn)
    return b
  }
  const set = (selector, text) => {
    const n = $(selector)
    if (n && n.textContent !== String(text)) n.textContent = text
  }
  const timeOf = (n) => (n ? hms(new Date(n)) : '—')
  const dateOf = (n) => {
    const d = new Date(n)
    return n ? `${d.getFullYear()}.${pad(d.getMonth() + 1)}.${pad(d.getDate())}` : '—'
  }
  const cut = (s, n) =>
    Array.from(s || '')
      .slice(0, n)
      .join('')
  const nameOf = (s) => s?.title?.replace(/^\d+\.\d+\s*/, '') || ''
  const statusOf = (t, live = t.live) =>
    live
      ? '跟随中'
      : t.archived
        ? '已归档'
        : { in_progress: '未完成', completed: '已完成', planning: '规划中', canceled: '已取消' }[
            t.status
          ] || '历史'
  const badge = (s) =>
    s.inferred
      ? '文档推断'
      : s.status === 'running'
        ? '执行中'
        : s.status === 'failed'
          ? '失败'
          : s.status === 'skipped'
            ? '跳过'
            : s.status === 'done' || s.status === 'completed'
              ? '已完成'
              : s.recorded || s.status === 'seen'
                ? '有记录'
                : s.status === 'waiting'
                  ? '等待中'
                  : '待执行'
  const stateKey = (t) => t?.id || ''
  const modal = $('#dialogue'),
    drawer = $('#drawer'),
    sheet = $('#flow')
  const orbit = createOrbit(
    host,
    SR,
    {
      back,
      closeChat,
      goHome,
      jump,
      leaveTask,
      liveN,
      pageBy,
      paintHeat,
      paintRows,
      paintStats,
      pickRow,
      resizeUI,
      setFlow,
      toggleList,
      acceptsSceneKey,
      escapeScene,
      get task() {
        return task
      },
      get graphMode() {
        return graphMode
      },
      get listOpen() {
        return listOpen
      },
      get activeStep() {
        return activeStep
      },
    },
    signal,
  )
  const {
    AG,
    CJK,
    MODES,
    MONO,
    NEU,
    NSEG,
    SYN,
    chanN,
    clamp,
    clearHint,
    clsEl,
    drawRing,
    drawTape,
    feedEl,
    fmt,
    heatX,
    hms,
    pad,
    rows,
    slotVals,
    syncButtons,
    tape,
    workers,
  } = orbit
  const chart = createSurface({
    $,
    host,
    api,
    button,
    el,
    hint,
    sheet,
    signal,
    get taskReader() {
      return taskReader
    },
    get task() {
      return task
    },
    get graphMode() {
      return graphMode
    },
    get activeStep() {
      return activeStep
    },
  })

  let active = liveDirectory(),
    archives = [],
    roots = [],
    mode = 'live',
    task = null,
    activeStep = null,
    chosen = '',
    page = 0,
    selectedRoot = '',
    listOpen = false,
    graphMode = false
  let checked = 0,
    ready = false,
    pollBusy = false,
    aim = '',
    switchSeq = 0,
    archiveSeq = 0,
    chatSeq = 0,
    firstLoad = true,
    manualHome = false,
    returnList = null
  let lastRevision = '',
    oldChat = '',
    items = [],
    viewPage = 0,
    records = [],
    latest = '',
    noticeTimer = 0
  const historyActivity = createHistoryActivity(),
    summaries = new Map(),
    size = 12
  function hint(msg) {
    if (signal.aborted) return
    const n = $('#notice')
    n.textContent = msg
    n.hidden = !msg
    clearTimeout(noticeTimer)
    if (msg)
      noticeTimer = setTimeout(() => {
        n.hidden = true
      }, 4500)
  }
  function clearSelection() {
    activeStep = null
    chosen = ''
    chatSeq++
    oldChat = ''
    orbit.focus = -1
    orbit.needsT = 0.6
    modal.hidden = true
    $('#conversation').replaceChildren()
    host.classList.remove('reading')
  }
  function leaveTask() {
    goHome(mode)
  }
  function closeChat() {
    taskReader.remember()
    clearSelection()
    taskReader.close()
    if (task) {
      host.dataset.view = 'steps'
      if (graphMode) chart.update(task, '')
      paintRows()
    }
  }
  // Anchor unscaled content to the actual screen bounds of the scaled HUD.
  // Selection never changes the board dimensions or the 3D projection.
  function resizeUI() {
    taskReader.arrange(orbit.narrow)
    const left = $('.lt').getBoundingClientRect()
    const right = $('.rc').getBoundingClientRect()
    if (orbit.narrow) {
      const top = $('.m-top').getBoundingClientRect(),
        bottom = $('.mini > div:last-child').getBoundingClientRect()
      host.style.setProperty('--mini-head', top.bottom + 6 + 'px')
      // Short graph views hide the summary row. Its zero rect would
      // otherwise reserve the entire viewport below the graph.
      host.style.setProperty('--mini-foot', (bottom.height ? orbit.H - bottom.top + 6 : 0) + 'px')
      host.style.setProperty('--bottom', '96px')
      return
    }
    if (!right.width || !left.width) return
    const offsets = {
      left: left.right + 20 * orbit.bs,
      right: orbit.W - right.left + 20 * orbit.bs,
      bottom: orbit.H - right.bottom,
      'column-top': right.top,
      'column-inset': orbit.W - right.right,
      'column-width': right.width,
    }
    for (const [key, value] of Object.entries(offsets))
      host.style.setProperty('--' + key, value + 'px')
    return orbit.W - 2 * Math.max(offsets.left, offsets.right)
  }
  function setFlow(on) {
    graphMode = !!task && on
    paintStats()
    if (!graphMode) host.classList.remove('wide-canvas')
    host.classList.toggle('flat', graphMode)
    if (orbit.narrow) resizeUI()
    chart.setFlowVisible(graphMode)
    $('#lens').dataset.act = graphMode ? 'orbit' : 'graph'
    set('#lens b', graphMode ? '返回星环' : '流程图')
    if (graphMode) {
      clearHint()
      orbit.needsT = 0
      chart.update(task, activeStep)
    } else {
      chart.hide()
      orbit.needsT = 0.8
    }
  }
  function back() {
    if (taskReader.minimize()) return
    if (listOpen) {
      toggleList()
      return
    }
    if (activeStep) {
      closeChat()
      return
    }
    if (task) goHome(mode)
    else if (mode === 'history') goHome('live')
  }
  function toggleList() {
    listOpen = !listOpen
    drawer.hidden = !listOpen
    if (listOpen) {
      drawDrawer()
    }
  }
  function focusProject(id) {
    const index = items.findIndex((row) => row.obj.id === id)
    if (index < 0) return
    const target = listOpen ? drawer.querySelectorAll('.item')[index] : rows[index + 1].el
    target?.focus({ preventScroll: true })
  }
  function drawDrawer() {
    if (!listOpen) return
    // Polling can replace a focused row after returning to a historical task.
    const previous = SR.activeElement?.closest?.('#drawer .item')
    const scroll = drawer.scrollTop
    const top = el('div', null, 'title')
    top.append(
      button(task ? '‹ 全部项目' : mode === 'history' ? '‹ 活跃' : '历史任务', () => {
        toggleList()
        goHome(task ? mode : mode === 'history' ? 'live' : 'history')
      }),
      button('关闭', toggleList),
    )
    drawer.replaceChildren(top)
    if (mode === 'history' && !task) {
      const d = $('#roots').cloneNode(true)
      d.removeAttribute('id')
      d.value = selectedRoot
      d.onchange = () => {
        selectRoot(d.value)
      }
      const q = $('#find').cloneNode(true)
      q.removeAttribute('id')
      q.value = $('#find').value
      q.oninput = () => {
        $('#find').value = q.value
        page = 0
        display()
        const f = drawer.querySelector('input')
        f.focus()
        f.setSelectionRange(f.value.length, f.value.length)
      }
      drawer.append(d, q)
    }
    items.forEach((item, i) => {
      const b = button(
        '',
        () => {
          pickRow(i)
        },
        'item',
      )
      b.style.setProperty('--c', AG[i + 1].col)
      b.append(el('b', item.main), el('em', item.status), el('span', item.detail))
      b.dataset[task ? 'step' : 'project'] = item.obj.id
      drawer.append(b)
    })
    if (!items.length) drawer.append(el('p', ready ? '暂时没有记录' : '正在本机读取…'))
    if (records.length > size)
      drawer.append(
        button('‹ 上一页', () => pageBy(-1)),
        button('下一页 ›', () => pageBy(1)),
      )
    if (previous) {
      const key = task ? 'step' : 'project'
      const target = Array.from(drawer.querySelectorAll('.item')).find(
        (b) => b.dataset[key] === previous.dataset[key],
      )
      target?.focus({ preventScroll: true })
      drawer.scrollTop = scroll
    }
  }
  async function selectRoot(id, restore) {
    const seq = ++archiveSeq
    selectedRoot = id
    $('#roots').value = id
    // Refresh a restored list in place. A late response must never reset a new search.
    if (restore?.root !== id) {
      archives = []
      page = 0
      $('#find').value = ''
      display()
    }
    try {
      const applyList = historyActivity.begin()
      const data = await api('list', { root: id })
      if (seq !== archiveSeq) return
      applyList()
      archives = data
      if (!task && mode === 'history') display()
    } catch {
      if (seq === archiveSeq) hint('项目暂时不可访问')
    }
  }
  async function historyList(restore) {
    const seq = ++archiveSeq
    try {
      const projects = await api('roots')
      if (seq !== archiveSeq || mode !== 'history' || task || signal.aborted) return
      roots = projects
      const options = roots.map((root) => {
        const option = el('option', root.name)
        option.value = root.id
        option.title = root.path
        return option
      })
      $('#roots').replaceChildren(...options)
      const id =
        roots.find((r) => r.id === (restore?.root || selectedRoot))?.id ||
        roots.find((r) => r.current)?.id ||
        roots[0]?.id
      if (id) await selectRoot(id, restore)
      else {
        selectedRoot = ''
        archives = []
        display()
      }
    } catch {
      hint('无法读取项目列表')
    }
  }
  function goHome(which, automatic = false) {
    host.removeAttribute('data-checking')
    if (!automatic) manualHome = true
    switchSeq++
    archiveSeq++
    aim = ''
    const restore =
      task &&
      returnList?.mode === which &&
      (which !== 'history' || selectedRoot === returnList.root)
        ? returnList
        : null
    returnList = null
    task = null
    taskReader.reset()
    mode = which
    page = restore?.page || 0
    if (restore) $('#find').value = restore.query
    lastRevision = ''
    latest = ''
    clearSelection()
    clearHint()
    setFlow(false)
    listOpen = false
    drawer.hidden = true
    display()
    $('#cls').scrollTop = restore?.scroll || 0
    if (which === 'history') historyList(restore)
    if (orbit.narrow && !automatic && (which === 'history' || restore?.drawer)) {
      toggleList()
      drawer.scrollTop = restore?.drawerScroll || 0
    }
    if (restore?.focus) focusProject(restore.focus)
  }
  function pageBy(n) {
    const next = Math.max(0, Math.min(Math.max(0, Math.ceil(records.length / size) - 1), page + n))
    if (page !== next) {
      page = next
      display()
    }
  }
  function pickRow(i) {
    if (!enabled || host.hasAttribute('data-checking')) return
    const row = items[i]
    if (!row) return
    if (row.chat) {
      switchSeq++
      aim = ''
      hint('绑定 SpecRune 任务后，星环会自动跟随已确认的步骤。')
      return
    }
    if (task) inspect(row.obj.id)
    else enter(row.obj.id)
  }
  async function enter(id, showFlow = false) {
    const seq = ++switchSeq
    aim = id
    hint('正在读取工作流…')
    try {
      const t = await api('task', { id })
      if (seq !== switchSeq) return
      hint('')
      if (!task) {
        const origin = SR.activeElement?.closest?.('[data-project]')
        returnList = {
          mode,
          root: selectedRoot,
          page,
          query: $('#find').value,
          scroll: $('#cls').scrollTop,
          drawer: listOpen,
          drawerScroll: drawer.scrollTop,
          focus: origin || listOpen ? t.id : null,
        }
      }
      taskReader.reset()
      task = t
      clearSelection()
      clearHint()
      listOpen = false
      drawer.hidden = true
      page = Math.floor(
        Math.max(
          0,
          t.steps.findIndex((s) => s.id === t.current),
        ) / size,
      )
      latest = t.visits.at(-1)?.token || ''
      lastRevision = t.revision
      setFlow(showFlow)
      display()
      $('#cls').scrollTop = 0
      if (!taskReader.compact()) taskReader.chooseDefault()
      if (returnList?.focus) $('#exitTask').focus({ preventScroll: true })
      return t
    } catch (e) {
      if (seq === switchSeq) {
        hint(e.message)
        aim = stateKey(task)
      }
    }
  }
  // Returning from project management must re-authorize even an archived
  // selection before restoring its cached documents or canvas.
  let generation = 0
  function discardSelection(directory = liveDirectory()) {
    chart.suspend()
    archives = []
    roots = []
    active = directory
    summaries.clear()
    $('#roots').replaceChildren()
    goHome(mode, true)
    hint('任务已移除、解绑或会话已结束。')
  }
  function disconnected(message) {
    if (task) suspendSelection('连接中断，重连后重新核实对话。')
    set('#connection', '连接中断 · 尝试重连')
    host.classList.add('offline')
    if (!ready) hint(message)
  }
  async function tick() {
    if (pollBusy || !enabled || document.hidden) return
    const ticket = generation
    const revalidate = host.hasAttribute('data-checking')
    pollBusy = true
    try {
      const applyLive = historyActivity.begin()
      const data = await api('live'),
        prior = JSON.stringify(active)
      if (generation !== ticket) return
      ready = data.ready
      active = liveDirectory(data)
      const live = new Set(active.tasks.map((item) => item.id))
      if (ready && applyLive(live) && mode === 'history' && !task) refreshHistoryRows()
      for (const id of summaries.keys()) if (!live.has(id)) summaries.delete(id)
      checked = data.checked
      if (!orbit.glOK || graphMode || orbit.paused) paintStats()
      const changed = JSON.stringify(active) !== prior
      if (firstLoad && ready) {
        firstLoad = false
        if (!active.total && !manualHome && !task && !aim) goHome('history', true)
        else if (!task) display()
      }
      if (!task && mode === 'live' && changed) display()
      if (!manualHome && !task && !aim && mode === 'history' && active.total) goHome('live', true)
      set('#connection', ready ? '本机只读 · 已连接' : '正在发现会话')
      host.classList.remove('offline')
      set('#liveTab', '活跃 ' + active.total)

      const id = task?.id
      if (
        id &&
        id === aim &&
        (revalidate || task.live || live.has(id) || !task.archived || (chosen && !oldChat))
      ) {
        const selection = switchSeq
        let reply
        try {
          reply = await api('task-refresh', { id })
        } catch (error) {
          if (selection !== switchSeq) return
          throw error
        }
        if (ticket !== generation || selection !== switchSeq) return
        if (aim === id && task?.id === id) {
          // Absence from the live list says nothing about history access.
          // Only the native recheck can retire a previously issued ID.
          if (reply?.state !== 'ready' && reply?.state !== 'missing')
            return disconnected('工作流暂时无法读取。')
          const fresh = reply.task
          if (reply.state === 'missing' || fresh?.id !== id || fresh.root !== task.root) {
            discardSelection(active)
            return
          }
          if (revalidate || fresh.revision !== lastRevision) {
            const prev = latest
            task = fresh
            lastRevision = fresh.revision
            latest = fresh.visits.at(-1)?.token || ''
            display()
            if (latest && prev !== latest) animateVisit(task.visits.length - 1)
            if (activeStep) {
              const idx = task.visits.findIndex((v) => v.id === activeStep && v.token === chosen)
              if (!taskReader.resolveStep(activeStep) || (chosen && idx < 0)) {
                closeChat()
                hint('执行记录已更新，请重新选择要查看的步骤。')
              } else inspect(activeStep, idx, true)
            }
          } else if (activeStep && chosen && (task.live || !oldChat)) fetchChat(task, chosen, true)
          if (revalidate && graphMode) {
            chart.setFlowVisible(true)
            chart.update(task)
          }
          if (revalidate) host.removeAttribute('data-checking')
        }
      } else if (!task && mode === 'live') {
        let renew = false
        for (const p of active.tasks.slice(page * size, page * size + size)) {
          if (generation !== ticket || !enabled || task || mode !== 'live') break
          const before = summaries.get(p.id)
          if (before && before.updated === p.updated && Date.now() - before.sampled < 5000) continue
          try {
            const t = await api('task', { id: p.id })
            if (generation !== ticket || !enabled || task || mode !== 'live') break
            summaries.set(p.id, { ...t, sampled: Date.now(), updated: p.updated })
            renew ||= before?.revision !== t.revision
          } catch {}
        }
        if (renew && !task && mode === 'live') display()
      }
    } catch (e) {
      if (ticket !== generation) return
      disconnected(e?.message || '暂时无法连接。')
    } finally {
      if (ticket === generation) pollBusy = false
    }
  }
  function projectStatus(t, step) {
    const hosts = hostsOf(t)
    const history = mode === 'history'
    const status = step || statusOf(t, history ? historyActivity.isLive(t) : t.live)
    return {
      detail: history
        ? [dateOf(t.updated), hosts, status].join(' · ')
        : [hosts, step, t.title].filter(Boolean).join(' · '),
      label: [hosts, status].join(' · '),
      status,
    }
  }
  function paintStatus(j, row) {
    const a = AG[j],
      r = rows[j]
    a.label = cut(row.label, 20)
    r.el.title = row.main + ' · ' + row.detail
    r.pc.textContent = row.status
    r.st.textContent = row.detail
    return `${a.k} ${a.role} · ${a.label}`
  }
  // Leave the search field, pagination, drawer and focused controls mounted.
  function refreshHistoryRows() {
    let changed = false
    const buttons = listOpen ? drawer.querySelectorAll('.item') : null
    items.forEach((row, i) => {
      const next = projectStatus(row.obj)
      if (next.status === row.status) return
      Object.assign(row, next)
      tape[i] = paintStatus(i + 1, row)
      const button = buttons?.[i]
      if (button) {
        button.querySelector('em').textContent = row.status
        button.querySelector('span').textContent = row.detail
      }
      changed = true
    })
    if (changed) {
      drawRing()
      drawTape()
    }
  }
  function makeRows() {
    if (task)
      return task.steps.map((s) => {
        const vs = task.visits.filter((v) => v.id === s.id),
          last = vs.at(-1)
        const hostName = last
          ? client(last.host)
          : s.inferred
            ? '暂无会话记录'
            : s.recorded
              ? '已有步骤证据'
              : '尚无执行记录'
        const note = last
          ? `${timeOf(last.at)} · ${vs.length} 轮 · ${s.via === 'subagent' ? '子代理' : last.kind === 'signal' ? '步骤信号' : '会话记录'}`
          : ''
        return {
          obj: s,
          code: s.id,
          zh: nameOf(s),
          main: nameOf(s),
          detail: [hostName, note].filter(Boolean).join(' · '),
          label: last ? client(last.host) + ' · ' + badge(s) : badge(s),
          status: badge(s),
          lit: !!last || s.recorded,
          progress: s.status === 'running' ? 0.7 : s.status === 'done' || last ? 1 : 0,
        }
      })
    const q = $('#find').value.trim().toLowerCase()
    const list =
      mode === 'live'
        ? active.tasks
        : archives.filter(
            (t) => !q || (t.title + ' ' + t.name + ' ' + hostsOf(t)).toLowerCase().includes(q),
          )
    const rows = list.map((t, i) => {
      const g = mode === 'live' ? summaries.get(t.id) : null,
        last = g?.visits.at(-1)
      const s = g?.steps.find((s) => s.id === currentStep(g))
      const step = s ? s.id + ' ' + nameOf(s) : last?.tied ? '同刻执行' : ''
      return {
        obj: t,
        code: mode === 'live' ? cut(t.name.toUpperCase(), 7) : pad(i + 1),
        zh: cut(t.title, 8),
        main: mode === 'live' ? t.name : t.title,
        ...projectStatus(t, step),
        lit: true,
        progress: g?.steps.length
          ? g.steps.filter((s) => s.status === 'done').length / g.steps.length
          : 0,
      }
    })
    if (mode === 'live')
      for (const chat of active.chats)
        rows.push(chatRow(chat, hostsOf(chat), cut(chat.name.toUpperCase(), 7)))
    return rows
  }
  function display() {
    records = makeRows()
    viewPage = Math.max(1, Math.ceil(records.length / size))
    page = clamp(page, 0, viewPage - 1)
    items = records.slice(page * 12, page * 12 + 12)
    host.dataset.view = task ? (activeStep ? 'detail' : 'steps') : mode
    const hist = mode === 'history',
      pick = hist && !task
    $('#filter').hidden = !pick
    taskReader.layout()
    $('#liveTab').setAttribute('aria-pressed', String(!hist))
    $('#oldTab').setAttribute('aria-pressed', String(hist))
    set('#liveTab', '活跃 ' + active.total)
    const projectButton = $('.m-btns [data-act="list"],.m-btns [data-act="return-list"]')
    projectButton.dataset.act = task ? 'return-list' : 'list'
    projectButton.textContent = hist ? '历史' : '项目'
    $$('.tools [data-act="history"]').forEach((b) => {
      b.dataset.view = hist ? 'history' : 'live'
      b.textContent = '历史任务'
    })
    set(
      '.sub',
      task
        ? hostsOf(task) + ' · ' + task.name
        : pick
          ? '本机历史任务 · 选择项目回看'
          : active.chats.length
            ? '对话绑定任务后自动显示工作流'
            : '点击项目或外圈扇区查看工作流',
    )
    $('.sub').title = $('.sub').textContent
    set('.lt h2', task ? 'STEPS / 步骤' : pick ? 'HISTORY / 历史任务' : 'PROJECTS / 活跃项目')
    set('#ltMeta', task ? String(records.length).padStart(2, '0') : records.length + ' 项')
    set(
      '.cap-l',
      task
        ? task.live
          ? 'LIVE · 正在跟随'
          : 'HISTORY · 历史回看'
        : pick
          ? 'LOCAL ARCHIVE · 历史回看'
          : 'LIVE · 活跃会话',
    )
    const recent = task?.visits.at(-1)
    const badgeTitle = task?.steps.find((s) => s.id === currentStep(task))
    set(
      '#capK',
      task
        ? hostsOf(task)
        : pick
          ? $('#roots').selectedOptions[0]?.textContent || 'HISTORY'
          : 'SPECRUNE',
    )
    set('#capV', task ? statusOf(task) : pick ? '历史' : '活跃')
    set(
      '#capT',
      task
        ? badgeTitle
          ? badgeTitle.id + ' ' + nameOf(badgeTitle)
          : recent?.tied
            ? '同刻执行 · 顺序未知'
            : statusOf(task)
        : pick
          ? records.length + ' 项任务'
          : active.caption,
    )
    set('#mCap', $('#capT').textContent)
    const hub = AG[0]
    hub.k = task ? 'TASK' : pick ? 'PAST' : 'LIVE'
    hub.zh = task ? '任务' : pick ? '回看' : '活跃项目'
    hub.label = cut(task?.title || $('#capT').textContent, 14)
    const notes = []
    const counts = Array(6).fill(0)
    const vs = task?.visits || []
    const groups = (id) =>
      id === '1.0'
        ? 0
        : id.startsWith('1.')
          ? 1
          : id === '2.1'
            ? 2
            : id === '2.2'
              ? 3
              : id.startsWith('2.')
                ? 4
                : 5
    for (const v of vs) counts[groups(v.id)]++
    for (let i = 0; i < 6; i++) chanN[i] = counts[i]
    for (let j = 1; j <= 12; j++) {
      const a = AG[j],
        row = items[j - 1]
      a.item = row
      a.k = row?.code || ''
      a.zh = row?.zh || ''
      a.label = ''
      a.role = row?.main || ''
      a.cur = row?.lit ? { id: a.k, name: a.zh } : null
      a.prog = row?.progress || 0
      const r = rows[j],
        b = r.el
      b.hidden = !row
      delete b.dataset.project
      delete b.dataset.step
      if (!row) continue
      b.dataset[task ? 'step' : 'project'] = task ? row.obj.id : page * 12 + j - 1
      b.querySelector('.k').textContent = a.k
      b.querySelector('.z').textContent = a.role
      r.bar.style.width = 100 * a.prog + '%'
      notes.push(paintStatus(j, row))
    }
    if (task && vs.length) {
      notes.splice(
        0,
        notes.length,
        ...vs
          .slice(-20)
          .reverse()
          .map(
            (v) =>
              `${timeOf(v.at)} ${client(v.host)} · ${v.id} ${nameOf(task.steps.find((s) => s.id === v.id))} · 第 ${v.round} 轮`,
          ),
      )
    }
    tape.splice(0, tape.length, ...notes)
    for (let j = 0; j < NSEG; j++) {
      const p = items[j % 12]
      slotVals[j] = p?.lit ? 0.42 + 0.38 * (p.progress || 0.1) : p ? 0.22 : 0.1
    }
    const footer = $('#pagebar')
    footer.hidden = !!task && viewPage <= 1
    footer.replaceChildren()
    if (viewPage > 1) {
      const prev = button('‹', () => pageBy(-1)),
        next = button('›', () => pageBy(1))
      prev.disabled = !page
      next.disabled = page >= viewPage - 1
      footer.append(prev, el('span', `${page + 1} / ${viewPage}`), next)
    } else
      footer.textContent = task
        ? task.visits.length + ' 次执行记录'
        : pick
          ? '已结束会话不计入活跃'
          : '自动发现本机活跃会话'
    const blank = $('#blank')
    blank.hidden = !!records.length
    blank.textContent = task
      ? '暂无步骤记录'
      : !ready
        ? '正在查找本机会话…'
        : pick
          ? '未找到匹配的任务'
          : '暂无活跃项目，可切换到历史查看。'
    syncButtons()
    paintRows()
    paintHistory()
    paintHeat()
    // Recount when the directory or task changes, not on each animation tick.
    for (const name of relayHosts) {
      set('#count-' + name, hostCount(name, records, task?.visits))
      set('#count-' + name + '-scope', task ? '执行次数' : pick ? '关联任务' : '活跃任务与对话')
    }
    paintStats()
    drawRing()
    drawTape()
    orbit.needsT = 0.8
    if (graphMode && task) chart.update(task, activeStep)
    if (listOpen) drawDrawer()
  }
  function paintRows() {
    for (let i = 1; i <= 12; i++) {
      const a = AG[i]
      if (!a.item) continue
      const name =
        'cl ' +
        (a.cur ? 'work' : 'idle') +
        (orbit.focus === i ? ' foc' : '') +
        (a.hitT > 0 ? ' hit' : '')
      if (rows[i].el.className !== name) rows[i].el.className = name
    }
  }
  function animateVisit(i) {
    if (!task) return
    const v = task.visits[i],
      before = task.visits[i - 1]
    if (!v || v.tied) return
    const node = (id) => items.findIndex((x) => x.obj.id === id) + 1
    const dest = node(v.id),
      origin = before && !before.tied ? node(before.id) : 0
    if (!dest || dest === origin) return
    orbit.pulseVisit(origin, dest, v.id === '2.3')
  }
  function clockTick() {
    set('#clock', hms(new Date()))
  }
  function liveN() {
    return workers.filter((a) => a.cur).length
  }

  function timeline() {
    if (task)
      return task.visits.map((v, i) => ({
        ...v,
        index: i,
        label: nameOf(task.steps.find((s) => s.id === v.id)),
        slot: items.findIndex((r) => r.obj.id === v.id),
      }))
    const list = []
    items.forEach(({ obj, chat }, j) => {
      if (chat) return
      const g = mode === 'live' && summaries.get(obj.id)
      if (!g || !g.visits.length)
        list.push({
          at: obj.updated,
          project: obj.id,
          label: obj.title,
          id: cut(obj.name, 9),
          slot: j,
          summary: true,
          who: hostsOf(obj),
        })
      else
        g.visits.forEach((v) =>
          list.push({
            ...v,
            project: obj.id,
            label: nameOf(g.steps.find((s) => s.id === v.id)) + ' · ' + obj.title,
            slot: j,
          }),
        )
    })
    return list.sort((a, b) => a.at - b.at)
  }
  function paintHeat() {
    const ctx = heatX,
      [w, h] = orbit.heatWH
    if (w < 4 || h < 4) return
    const list = timeline().slice(-12)
    const left = task ? 38 : Math.min(76, Math.round(w * 0.38)),
      dx = (w - left) / 12,
      n = Math.max(4, items.length),
      legend = h >= 13 * n + 24,
      dy = (h - (legend ? 24 : 0)) / n
    ctx.clearRect(0, 0, w, h)
    ctx.textBaseline = 'middle'
    ctx.textAlign = 'left'
    ctx.font = '600 ' + Math.min(12, Math.floor(dy)) + 'px ' + MONO
    for (let i = 0; i < n; i++) {
      const a = AG[i + 1]
      ctx.fillStyle = a.item ? a.col : '#384457'
      ctx.fillText(a.item ? a.k : '·', 1, (i + 0.5) * dy, left - 8)
      for (let j = 0; j < 12; j++) {
        const v = list[j - 12 + list.length]
        ctx.fillStyle = v?.slot === i ? a.col : v ? '#15202b' : '#0d141e'
        ctx.fillRect(left + j * dx + 1, i * dy + 1, dx - 2, dy - 2)
      }
    }
    if (!legend) return
    ctx.fillStyle = '#90a2b7'
    ctx.font = '11px ' + CJK
    ctx.fillText(mode === 'history' && !task ? '任务更新时间' : '执行次序', 0, h - 9)
    ctx.textAlign = 'right'
    ctx.fillStyle = '#a6f1ff'
    ctx.fillText('最近 →', w - 1, h - 9)
  }
  function paintStats() {
    const list = task?.visits || [],
      n = task ? task.steps.length : records.length
    set('#bTopo', fmt(NEU))
    set('#bTopoS', fmt(SYN) + ' 条突触 · ' + (orbit.software ? '轻量绘制' : '三维场景'))
    const live = !task && mode === 'live'
    const scopeCount = live ? active.tasks.length : n
    const recorded = task ? task.steps.filter((s) => s.recorded).length : scopeCount
    set('#bRate', task ? list.length : active.total)
    set('#bRateS', task ? '有时间记录的执行次数' : '活跃任务与对话中项目')
    set('#bOut', scopeCount)
    set(
      '#bOutS',
      task
        ? recorded + ' 步有执行证据'
        : mode === 'history'
          ? '本机任务 · 含归档'
          : '已绑定 SpecRune 任务',
    )
    $('#bOutBar').style.width = (100 * recorded) / Math.max(1, n) + '%'
    set(
      '#bFps',
      !orbit.glOK ? '—' : graphMode ? 'FLOW' : orbit.paused ? '暂停' : orbit.fps + ' fps',
    )
    set(
      '#bFpsS',
      graphMode
        ? '工作流图'
        : (orbit.manual ? '自由' : MODES[orbit.modeI].zh) +
            ' · ' +
            (orbit.pr || 1).toFixed(2) +
            '×',
    )
    set('#cwP', active.total)
    set('#cwB', task ? list.filter((s) => s.id === '2.2').length : '—')
    set('#cwF', task ? list.filter((s) => s.id === '2.3').length : '—')
    set('#cwNow', ready ? '最近检查 · ' + timeOf(checked) + ' · 本机只读' : '正在识别活跃会话…')
    set('#mOut', active.total)
    set('#mLive', n)
  }
  function paintHistory() {
    const position = feedEl.scrollTop
    const list = timeline()
    set('#feedMeta', list.length + ' 条记录')
    set('#cwR', list.length)
    set('#mTok', task || mode === 'live' ? list.length : '—')
    feedEl.replaceChildren()
    if (!list.length) {
      const empty = task
        ? '未找到带时间的执行记录'
        : mode === 'history'
          ? '暂无匹配的任务'
          : active.chats.length
            ? '对话绑定任务后自动显示执行记录'
            : '等待会话开始'
      feedEl.append(el('li', empty, 'emptylist'))
    }
    for (const v of list.reverse()) {
      const li = el('li'),
        b = button(
          '',
          () => {
            if (task) inspect(v.id, v.index)
            else enter(v.project)
          },
          'log-entry',
        )
      const step = el('b', v.id)
      step.style.color = v.slot < 0 ? '#c6d5ef' : AG[v.slot + 1].col
      const text =
        (v.tied ? '同刻 · ' : '') + (v.round > 1 ? '第 ' + v.round + ' 轮 · ' : '') + v.label
      b.title = text
      b.append(
        el('time', v.summary ? dateOf(v.at).slice(5) : timeOf(v.at)),
        step,
        el('em', v.who || client(v.host)),
        el('span', text),
      )
      if (v.token) b.dataset.token = v.token
      li.append(b)
      feedEl.append(li)
    }
    feedEl.scrollTop = position
  }
  function jump(d) {
    if (!task || !activeStep) return
    const i = task.visits.findIndex((v) => v.token === chosen),
      j = i + d
    if (i < 0 || !task.visits[j]) return
    inspect(task.visits[j].id, j)
  }
  function inspect(id, index, restore = false) {
    if (!task) return
    const step = taskReader.resolveStep(id)
    if (!step) return
    let i = index
    if (i == null && id === activeStep && chosen)
      i = task.visits.findIndex((r) => r.token === chosen)
    taskReader.remember()
    if (i == null || i < 0 || task.visits[i]?.id !== id)
      i = task.visits.findLastIndex((v) => v.id === id)
    const v = task.visits[i],
      token = v?.token || '',
      same = activeStep === id && token === chosen
    const sc = modal.querySelector('.messages')
    activeStep = id
    chosen = token
    chatSeq++
    if (!same) oldChat = ''
    if (!restore) host.classList.remove('wide-canvas')
    if (listOpen) toggleList()
    const j = task.steps.indexOf(step)
    if (!restore && j >= 0 && Math.floor(j / size) !== page) {
      page = Math.floor(j / size)
      display()
    }
    orbit.focus = items.findIndex((r) => r.obj.id === id) + 1
    if (!orbit.focus) orbit.focus = -1
    host.dataset.view = 'detail'
    host.classList.add('reading')
    modal.hidden = false
    clearHint()
    modal.style.setProperty('--c', AG[orbit.focus]?.col || '#a6f1ff')
    const rounds = el('div', null, 'rounds')
    task.visits.forEach((r, n) => {
      if (r.id !== id) return
      const b = button('第 ' + r.round + ' 轮', () => inspect(id, n), 'round')
      b.dataset.visit = r.round - 1
      b.title = timeOf(r.at)
      b.setAttribute('aria-pressed', String(n === i))
      rounds.append(b)
    })
    const body = same && sc ? sc : el('div', null, 'messages')
    const meta = el(
      'div',
      v
        ? client(v.host) +
            ' · ' +
            dateOf(v.at) +
            ' ' +
            timeOf(v.at) +
            (v.tied ? ' · 同刻' : '') +
            (v.kind === 'dispatch' ? ' · 子代理派发' : v.kind === 'signal' ? ' · 步骤信号' : '')
        : step.definitionOnly
          ? '仅流程定义'
          : badge(step),
      'meta',
    )
    if (same && sc) {
      $('#conversation .rounds').replaceWith(rounds)
      $('#conversation .meta').replaceWith(meta)
    } else $('#conversation').replaceChildren(rounds, meta, body)
    taskReader.update()
    if (!v) {
      body.replaceChildren(
        el(
          'p',
          step.inferred
            ? '由任务文档推断。没有会话证据，无法显示对话。'
            : step.recorded
              ? '有步骤记录，但缺少可核实的会话时刻。'
              : '未找到这一步的执行记录。',
          'empty',
        ),
      )
    } else {
      if (!same) body.textContent = '正在读取这次执行的对话…'
      fetchChat(task, token, same)
    }
    paintRows()
    orbit.needsT = 0.5
    if (!restore && v) animateVisit(i)
    if (graphMode) chart.update(task, id)
  }
  function forgetChat(message) {
    chatSeq++
    if (!chosen) return
    taskReader.remember()
    oldChat = ''
    set('#conversation .messages', message)
  }
  async function fetchChat(t, token, keep) {
    const seq = ++chatSeq
    try {
      const { messages, note } = await readVisitChat(api, t, token)
      if (seq !== chatSeq || chosen !== token || task?.id !== t.id) return
      const sig = JSON.stringify([messages, note])
      if (sig === oldChat) return
      const area = modal.querySelector('.messages')
      const pinned =
        keep &&
        oldChat &&
        area.clientHeight &&
        area.scrollHeight - area.clientHeight - area.scrollTop < 14
      taskReader.remember()
      oldChat = sig
      area.replaceChildren()
      const v = t.visits.find((x) => x.token === token)
      for (const m of messages) {
        const a = el('article', null, 'speech'),
          by = el('small', m.role === 'user' ? '用户' : client(v.host))
        by.append(el('time', timeOf(m.at)))
        a.append(by, el('p', m.text))
        area.append(a)
      }
      if (note) area.append(el('p', note, 'empty'))
      if (pinned) area.scrollTop = area.scrollHeight
      else taskReader.restoreChat()
    } catch {
      if (seq === chatSeq) forgetChat('本机日志暂不可读。')
    }
  }
  function boot() {
    const liveBtn = button('活跃 0', () => goHome('live')),
      pastBtn = button('历史任务', () => goHome('history'))
    liveBtn.id = 'liveTab'
    pastBtn.id = 'oldTab'
    $('#switch').append(liveBtn, pastBtn)
    const empty = el('div', '', 'emptylist')
    empty.id = 'blank'
    clsEl.after(empty)
    rows[0].el.hidden = true
    rows[13].el.hidden = true
    $('#roots').onchange = (e) => selectRoot(e.target.value)
    $('#find').oninput = () => {
      page = 0
      display()
    }
    for (let i = 1; i <= 12; i++) {
      const b = rows[i].el
      b.setAttribute('role', 'button')
      b.tabIndex = 0
      b.addEventListener('click', () => pickRow(i - 1))
      b.addEventListener('keydown', (e) => activateRow(e, () => pickRow(i - 1)))
      b.addEventListener('pointerenter', () => {
        if (!activeStep) {
          orbit.focus = i
          orbit.needsT = 0.5
        }
      })
      b.addEventListener('pointerleave', () => {
        if (!activeStep) {
          orbit.focus = -1
          orbit.needsT = 0.5
        }
      })
    }
    const viewStat = $('#bFps').parentElement
    for (const name of relayHosts) {
      const stat = el('div', null, 'bc')
      const count = el('span', '0', 'v')
      const scope = el('span', '', 's')
      count.id = 'count-' + name
      scope.id = count.id + '-scope'
      stat.append(el('span', client(name).toUpperCase(), 'l'), count, scope)
      viewStat.before(stat)
    }
    $$('.cw span').forEach((n, i) => (n.textContent = ['活跃', '记录', '审查', '回修'][i]))
    $$('.m-stats span').forEach((n, i) => (n.textContent = ['活跃', '项目 / 步骤', '执行记录'][i]))
    set('.p-crawl h2', 'FOLLOW / 会话跟随')
    set('.p-crawl .sec-h span', '本机')
    display()
  }

  function acceptsSceneKey(e) {
    if (!enabled || e.defaultPrevented || e.isComposing || document.querySelector('dialog[open]'))
      return false
    if (host.hasAttribute('data-checking')) return e.key === 'Escape'
    const path = e.composedPath(),
      target = path[0]
    if (e.key === ' ' && target?.closest?.('button')) return false
    if (target?.isContentEditable || target?.matches?.('input, textarea, select')) return false
    if (
      path.some(
        (node) =>
          node.classList?.contains('ring-task-pane') || node.classList?.contains('original-studio'),
      )
    )
      return e.key === 'Escape' && !!task
    return true
  }
  function escapeScene(e) {
    e.preventDefault()
    e.stopImmediatePropagation()
    if (e.repeat) return
    if (host.hasAttribute('data-checking')) return goHome(mode)
    if (listOpen) return toggleList()
    if (graphMode && !e.composedPath().includes(modal)) {
      if (taskReader.minimize()) return
      setFlow(false)
      $('#lens').focus({ preventScroll: true })
      return
    }
    back()
  }
  const taskReader = createTaskReader({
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
    get narrow() {
      return orbit.narrow
    },
    get activeStep() {
      return activeStep
    },
    get task() {
      return task
    },
    get chosen() {
      return chosen
    },
    get oldChat() {
      return oldChat
    },
  })
  taskReader.init()
  boot()
  const manage = button('项目管理', () => navigate('projects'))
  manage.id = 'manageTab'
  $('#switch').append(manage)
  SR.addEventListener(
    'click',
    (e) => {
      const b = e.target.closest('button')
      if (!b) return
      const { work, viewmode } = b.dataset
      if (viewmode === 'classic') navigate('classic')
      if (work === 'manage') navigate('projects')
      if (work === 'flows') navigate('studio')
      if (work === 'console') navigate('console')
      if (work === 'taskdocs') taskReader.openDocs()
    },
    { signal },
  )
  let visible = false
  const resume = watchPage(signal, refresh, dispose)
  function suspendSelection(message) {
    switchSeq++
    archiveSeq++
    forgetChat(message)
    aim = stateKey(task)
    chart.suspend()
    if (task) host.setAttribute('data-checking', '')
  }
  function refresh(pageVisible) {
    const next = visible && pageVisible
    if (enabled === next) return
    generation++
    pollBusy = false
    enabled = next
    orbit.play(enabled)
    clearInterval(timer)
    clearInterval(clock)
    if (!enabled) {
      suspendSelection('正在重新核实这次执行…')
      return
    }
    clockTick()
    if (!firstLoad && !task && mode === 'history') historyList({ root: selectedRoot })
    tick()
    timer = setInterval(tick, 1500)
    clock = setInterval(clockTick, 1000)
  }
  function dispose() {
    if (signal.aborted) return
    visible = false
    resume()
    lifetime.abort()
    switchSeq++
    archiveSeq++
    chatSeq++
    clearTimeout(noticeTimer)
    chart.dispose()
  }
  return {
    show(value) {
      visible = value
      resume()
    },
    dispose,
  }
}

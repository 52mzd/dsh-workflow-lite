// Both of Workflow Lite's renderers sit inside the same host. A dock's data-id
// is a layout id, whereas its data-box is the resource id in the original graph.
const cardSelector = [
  '.react-flow__node[data-id]',
  '[data-testid="wl-show-step"][data-step]',
  '[data-testid="wl-show-board"][data-box]',
  '[data-testid="wl-show-dock"][data-box]',
].join(',')
const idOf = (node: HTMLElement) => node.dataset.box || node.dataset.step || node.dataset.id

/** Bound once to the lifetime of the derived canvas, never to the ordinary editor. */
export function bindTaskCanvas(host: HTMLElement, onPick: (id: string) => void) {
  let selected = ''

  function sync(card: HTMLElement) {
    const current = !!selected && idOf(card) === selected
    card.toggleAttribute('data-ring-current', current)
    if (current) card.setAttribute('aria-current', 'step')
    else card.removeAttribute('aria-current')
  }

  function highlight(id: string) {
    if (id === selected) return
    selected = id
    host.querySelectorAll<HTMLElement>(cardSelector).forEach(sync)
  }

  // Do not consume pointerdown/move/up, wheel, or React Flow's gesture capture.
  // A click on the body opens the shared reader. Dedicated controls (e.g.
  // interactive Markdown, display appearance) keep their own native handlers.
  function activate(event: MouseEvent | KeyboardEvent) {
    const hit = event.target
    if (!(hit instanceof Element) || host.hidden || host.inert) return
    const card = hit.closest<HTMLElement>(cardSelector)
    if (!card || !host.contains(card)) return
    if (hit.closest('a,input,textarea,select,[contenteditable="true"],.nowheel')) return
    const button = hit.closest('button')
    if (
      button &&
      !button.matches('[data-testid="wl-display-open"],[data-testid="wl-show-board-open"]')
    )
      return
    const id = idOf(card)
    if (!id) return
    if (event instanceof KeyboardEvent) {
      if (event.key !== 'Enter' && event.key !== ' ') return
      if (event.ctrlKey || event.altKey || event.metaKey) return
    }
    event.preventDefault()
    event.stopPropagation()
    if (event.type === 'dblclick' || event.detail > 1) return
    if (event instanceof KeyboardEvent && event.repeat) return
    highlight(id)
    onPick(id)
  }
  host.addEventListener('click', activate, true)
  host.addEventListener('dblclick', activate, true)
  host.addEventListener('keydown', activate, true)

  // Canvas.onNodeDragStop selects the moved node even without a click. Close
  // that inspector via its real dismiss control, so the upstream layout never
  // keeps a phantom right inset. A drag must not change the chosen conversation.
  function dismissInspector() {
    host
      .querySelector<HTMLButtonElement>('[data-testid="wl-inspector"] > header > button:last-child')
      ?.click()
  }
  function prepare(card: HTMLElement) {
    card.tabIndex = 0
    sync(card)
  }
  host.querySelectorAll<HTMLElement>(cardSelector).forEach(prepare)
  // Culling, mode transitions and live follow can all replace individual
  // cards. Inspect inserted subtrees only, never React Flow's viewport style.
  const observer = new MutationObserver((records) => {
    for (const record of records) {
      if (record.type === 'attributes') {
        if ((record.target as HTMLElement).dataset.panel === 'open') dismissInspector()
        continue
      }
      for (const added of record.addedNodes) {
        if (!(added instanceof HTMLElement)) continue
        if (added.matches(cardSelector)) prepare(added)
        else added.querySelectorAll<HTMLElement>(cardSelector).forEach(prepare)
      }
    }
  })
  observer.observe(host, { subtree: true, childList: true, attributeFilter: ['data-panel'] })
  return {
    highlight,
    dispose() {
      observer.disconnect()
      host.removeEventListener('click', activate, true)
      host.removeEventListener('dblclick', activate, true)
      host.removeEventListener('keydown', activate, true)
    },
  }
}

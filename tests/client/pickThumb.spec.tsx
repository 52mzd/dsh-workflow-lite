import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import { PickThumb } from '../../src/client/ui/motion/thumb.tsx'

let root: Root

afterEach(() => {
  act(() => root.unmount())
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

// 用真实 React 提交和 afterLayout，只模拟单选组、底块和排版通知。
function mount() {
  vi.useFakeTimers()
  const observers = new Set<() => void>()
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private notify: () => void) {}
      observe() {
        observers.add(this.notify)
      }
      disconnect() {
        observers.delete(this.notify)
      }
    },
  )
  const resize = () =>
    act(() => {
      // 同一轮只通知排版前已注册的观察者。
      for (const notify of [...observers]) notify()
    })
  vi.stubGlobal('requestAnimationFrame', (run: () => void) => setTimeout(run, 16))
  vi.stubGlobal('cancelAnimationFrame', clearTimeout)
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  vi.stubGlobal('HTMLElement', EventTarget)
  vi.stubGlobal('getComputedStyle', () => ({ getPropertyValue: () => '' }))
  const doc = Object.assign(new EventTarget(), { nodeType: 9 })
  vi.stubGlobal('document', doc)
  vi.stubGlobal('window', { document: doc, HTMLIFrameElement: class {} })
  const item = {
    offsetLeft: 4,
    offsetTop: 2,
    offsetWidth: 60,
    offsetHeight: 24,
    querySelectorAll: () => [],
  }
  const container = Object.assign(new EventTarget(), {
    nodeType: 1,
    tagName: 'DIV',
    ownerDocument: doc,
  })
  const group = Object.assign(container, {
    isConnected: true,
    appendChild: vi.fn(),
    removeChild: vi.fn(),
    querySelector: vi.fn(() => item),
  })
  const thumb = {
    parentElement: group,
    isConnected: true,
    setAttribute: vi.fn(),
    style: {},
    dataset: {},
    animate: vi.fn(),
  }
  Object.assign(doc, { createElement: () => thumb })
  root = createRoot(container as HTMLElement)
  const render = (layout: string) =>
    act(() => root.render(<PickThumb layout={layout} item=':scope > [aria-pressed="true"]' />))
  render('a')
  return { group, item, thumb, observers, render, resize }
}

it('首次排版直接定位，不在同一轮通知里重新注册量取，切换时仍从原位滑动', () => {
  const { group, item, thumb, observers, render, resize } = mount()
  expect(group.querySelector).not.toHaveBeenCalled()
  resize()
  expect(thumb.style).toMatchObject({ left: '4px', width: '60px' })
  expect(thumb.dataset).toMatchObject({ on: 'true' })
  expect(observers.size).toBe(1)
  vi.advanceTimersByTime(20)
  expect(thumb.dataset).toMatchObject({ live: 'true' })
  expect(group.querySelector).toHaveBeenCalledTimes(1)
  expect(thumb.animate).not.toHaveBeenCalled()
  item.offsetLeft = 64
  render('b')
  resize()
  expect(observers.size).toBe(1)
  expect(thumb.style).toMatchObject({ left: '64px' })
  expect(thumb.animate).toHaveBeenCalledWith(
    [{ transform: 'translate(-60px, 0px) scale(1, 1)' }, { transform: 'none' }],
    expect.anything(),
  )
})

it('隐藏挂载时画后兜底量到零，首次可见及后续缩放仍重新定位', () => {
  const { item, thumb, resize } = mount()
  item.offsetWidth = 0
  item.offsetHeight = 0
  vi.advanceTimersByTime(20)
  item.offsetHeight = 24
  for (const width of [60, 90]) {
    item.offsetWidth = width
    resize()
    vi.advanceTimersByTime(20)
    expect(thumb.style).toMatchObject({ width: `${width}px`, height: '24px' })
  }
  expect(thumb.animate).not.toHaveBeenCalled()
})

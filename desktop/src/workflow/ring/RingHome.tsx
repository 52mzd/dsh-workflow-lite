import { useLayoutEffect, useRef, useState } from 'react'
import { invoke } from '../../shell'
import { mount, type RingAction } from './scene/monitor.js'
import template from './scene/template.html?raw'
import ring from './scene/ring.css?raw'
import task from './scene/task.css?raw'
import canvas from './scene/canvas.css?raw'
import license from './LICENSE.txt?raw'
import './scene/fonts.css'

type Props = { active: boolean; navigate(action: RingAction): void }

export default function RingHome({ active, navigate }: Props) {
  const holder = useRef<HTMLDivElement>(null)
  const scene = useRef<ReturnType<typeof mount> | null>(null)
  const [failed, setFailed] = useState(false)
  const returnTo = useRef<HTMLElement | null>(null)
  const onNavigate = useRef(navigate)
  useLayoutEffect(() => {
    onNavigate.current = navigate
  })
  useLayoutEffect(() => {
    const host = holder.current!
    const shadow = host.shadowRoot ?? host.attachShadow({ mode: 'open' })
    const content = document.createElement('template')
    // All HTML and styles are static, local build inputs. Session text uses textContent.
    content.innerHTML = template
    const style = document.createElement('style')
    style.textContent = [ring, canvas, task].join('\n')
    shadow.replaceChildren(style, content.content.cloneNode(true))
    shadow.querySelector('#about pre')!.textContent = license
    for (const item of shadow.querySelectorAll<HTMLElement>('[data-art]')) {
      const svg = shadow.querySelector<HTMLTemplateElement>('#art-' + item.dataset.art)
      if (svg) item.replaceChildren(svg.content.cloneNode(true))
    }
    try {
      scene.current = mount(
        host,
        shadow,
        (route, params) => invoke('studio_ring', { route, ...params }),
        (action) => {
          if (shadow.activeElement instanceof HTMLElement) returnTo.current = shadow.activeElement
          onNavigate.current(action)
        },
      )
    } catch (error) {
      console.error('符文星环初始化失败', error)
      setFailed(true)
    }
    return () => {
      scene.current?.dispose()
      scene.current = null
    }
  }, [])
  useLayoutEffect(() => {
    scene.current?.show(active)
    if (active) {
      returnTo.current?.focus({ preventScroll: true })
      returnTo.current = null
    }
  }, [active])
  if (failed)
    return active ? (
      <button onClick={() => navigate('classic')}>无法显示星环，返回经典工作台</button>
    ) : null
  return <div ref={holder} id="host-neural" aria-label="符文星环" inert={!active} />
}

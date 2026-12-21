import { useLayoutEffect, useRef } from 'react'
import { createPortal } from 'react-dom'
import css from './Eclipse.module.css'

type Props = { entering: boolean; onSwap(): void; onDone(): void }
type Context = CanvasRenderingContext2D
const duration = 1100
const handoff = 0.56
const tau = Math.PI * 2

// All distances in lens space use a 100-unit event horizon. Project the
// near side of the disc flat, bend the far side over the dark silhouette.
function orbit(ctx: Context, radius: number, from: number, length: number, far: boolean) {
  ctx.beginPath()
  const x = far ? 100 + radius * 0.21 : radius
  const y = far ? 96 + radius * 0.12 : radius * 0.157
  ctx.ellipse(0, 0, x, y, 0, from, from + length)
  ctx.stroke()
}

function glow(ctx: Context, radius: number, ...stops: [number, string][]) {
  const color = ctx.createRadialGradient(0, 0, 0, 0, 0, radius)
  for (const [offset, value] of stops) color.addColorStop(offset, value)
  ctx.fillStyle = color
  ctx.fillRect(-radius, -radius, radius * 2, radius * 2)
}

// Bake the diffuse light once. Only the moving filaments and dust are drawn
// each frame. The effect never reads back either view or allocates WebGL.
function lens() {
  const texture = document.createElement('canvas')
  texture.width = 1536
  texture.height = 896
  const ctx = texture.getContext('2d')
  if (!ctx) return
  ctx.translate(768, 448)
  ctx.scale(1.5, 1.5)
  glow(
    ctx,
    290,
    [0, '#000'],
    [0.34, '#cafaff'],
    [0.36, '#589aca'],
    [0.54, '#285a9444'],
    [1, '#18334c00'],
  )
  ctx.fillStyle = '#010205'
  ctx.beginPath()
  ctx.arc(0, 0, 99, 0, tau)
  ctx.fill()

  ctx.globalCompositeOperation = 'lighter'
  ctx.save()
  ctx.scale(1, 0.157)
  glow(
    ctx,
    500,
    [0, '#060a14'],
    [0.23, '#203545'],
    [0.36, '#87cfea'],
    [0.46, '#35649a'],
    [0.68, '#365f8644'],
    [1, '#09182a00'],
  )
  ctx.restore()

  // Occult the rear half of the projection inside the photon ring.
  ctx.save()
  ctx.globalCompositeOperation = 'source-over'
  const shadow = ctx.createLinearGradient(0, -5, 0, 24)
  shadow.addColorStop(0, '#010205')
  shadow.addColorStop(1, '#01020500')
  ctx.fillStyle = shadow
  ctx.beginPath()
  ctx.arc(0, 0, 99, 0, tau)
  ctx.fill()
  ctx.restore()

  const light = ctx.createLinearGradient(-350, 0, 350, 0)
  light.addColorStop(0, '#3588cb')
  light.addColorStop(0.33, '#c7faff')
  light.addColorStop(0.62, '#e4a059')
  light.addColorStop(1, '#f28347')
  ctx.strokeStyle = light
  for (let i = 0; i < 500; i++) {
    const radius = 132 + 290 * Math.random() ** 2
    const far = i % 2 === 0
    ctx.lineWidth = 0.4 + Math.random() * 3
    ctx.globalAlpha = (far ? 0.09 : 0.18) * (1 - (radius - 132) / 290)
    orbit(ctx, radius, (far ? Math.PI : 0) + Math.random() * 2.6, 0.2 + Math.random() * 0.45, far)
  }
  ctx.globalAlpha = 0.9
  ctx.lineWidth = 1.7
  ctx.beginPath()
  ctx.arc(0, 0, 100, 0, tau)
  ctx.stroke()
  ctx.translate(136, 0)
  glow(ctx, 156, [0, '#ff985ecc'], [0.38, '#e369371a'], [1, '#ffa24500'])
  ctx.scale(1, 0.045)
  glow(ctx, 360, [0, '#fff4c3'], [0.25, '#ffa96940'], [1, '#ffa24500'])
  return texture
}

function renderer(canvas: HTMLCanvasElement) {
  const ctx = canvas.getContext('2d')
  const texture = lens()
  if (!ctx || !texture) return
  const dust = Array.from({ length: 280 }, () => ({
    angle: Math.random() * tau,
    distance: Math.random(),
  }))

  return (progress: number) => {
    const resolution = Math.min(devicePixelRatio, 1920 / Math.max(innerWidth, innerHeight))
    const w = Math.round(innerWidth * resolution)
    const h = Math.round(innerHeight * resolution)
    if (canvas.width !== w || canvas.height !== h) {
      canvas.width = w
      canvas.height = h
    }
    ctx.resetTransform()
    ctx.clearRect(0, 0, w, h)
    ctx.translate(w / 2, h / 2)
    const size = Math.min(w, h)
    const edge = Math.hypot(w, h) / 2
    const t = Math.min(1, progress / handoff)
    const expansion = (progress - handoff) / (1 - handoff)
    const radius = (0.06 + 0.1 * (1 - (1 - t) ** 3)) * size + edge * t ** 10

    if (expansion < 0) {
      ctx.save()
      ctx.rotate(-0.26 + 0.15 * t)
      ctx.scale(radius / 100, radius / 100)
      ctx.globalAlpha = 1 - t ** 16
      ctx.drawImage(texture, -512, -448 / 1.5, 1024, 896 / 1.5)
      ctx.globalCompositeOperation = 'lighter'
      ctx.strokeStyle = '#c6f6ff'
      ctx.lineWidth = 0.8
      for (const { angle, distance } of dust) {
        const phase = (angle + (1.5 + t * 4) / (0.55 + distance)) % tau
        ctx.globalAlpha = distance * (1 - distance) * 1.6 * (1 - t ** 16)
        orbit(ctx, 135 + distance * 230, phase, 0.15 + distance * 0.3, phase > Math.PI)
      }
      ctx.restore()
    } else {
      ctx.save()
      ctx.globalAlpha = 1 - expansion
      glow(
        ctx,
        size * (0.12 + expansion * 0.54),
        [0, '#fff'],
        [0.1, '#acebff'],
        [0.24, '#437dad66'],
        [1, '#4265a100'],
      )
      ctx.restore()
    }
    ctx.strokeStyle = '#bfeaff'
    for (const { angle, distance } of dust) {
      const r =
        expansion < 0 ? edge * (distance + 0.65 * (1 - t)) : expansion * edge * (0.5 + distance)
      if (expansion < 0 && r < radius) continue
      const a = angle + 0.25 * t
      const x = r * Math.cos(a),
        y = r * Math.sin(a)
      const trail = expansion < 0 ? 0.004 + t ** 4 * 0.09 : 0.12 * (1 - expansion)
      ctx.globalAlpha = distance * 0.88
      ctx.beginPath()
      ctx.moveTo(x, y)
      ctx.lineTo(x * (1 + trail), y * (1 + trail))
      ctx.stroke()
    }
    ctx.globalAlpha = 1
    canvas.style.opacity = String(
      Math.min(1, (1 - (1 - t) ** 5) * 1.08, (1 - Math.max(0, expansion) ** 2) * 1.08),
    )
  }
}

export default function Eclipse({ entering, onSwap, onDone }: Props) {
  const frame = useRef<HTMLCanvasElement>(null)
  const callbacks = useRef({ onSwap, onDone })
  useLayoutEffect(() => {
    callbacks.current = { onSwap, onDone }
  })
  useLayoutEffect(() => {
    const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
    const skip = () => motion.matches || document.hidden
    const paint = !skip() && renderer(frame.current!)
    let swapped = false
    let finished = false
    let request = 0
    const start = performance.now()
    function tick(now: number) {
      if (finished) return
      const t = !paint || skip() ? 1 : Math.min(1, Math.max(0, now - start) / duration)
      if (paint && t < 1) paint(entering ? t : 1 - t)
      if (!swapped && t >= (entering ? handoff : 1 - handoff)) {
        swapped = true
        callbacks.current.onSwap()
      }
      if (t === 1) {
        finished = true
        callbacks.current.onDone()
      } else request = requestAnimationFrame(tick)
    }
    // A background WKWebView can suspend rAF mid-transition.
    function finish() {
      cancelAnimationFrame(request)
      tick(start + duration + 1)
    }
    if (paint) request = requestAnimationFrame(tick)
    const timeout = window.setTimeout(finish, paint ? duration + 100 : 0)
    document.addEventListener('visibilitychange', finish)
    return () => {
      clearTimeout(timeout)
      cancelAnimationFrame(request)
      document.removeEventListener('visibilitychange', finish)
    }
  }, [entering])
  return createPortal(
    <canvas className={css.eclipse} ref={frame} aria-hidden="true" />,
    document.body,
  )
}

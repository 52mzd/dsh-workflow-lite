import { ShaderPass } from 'three/examples/jsm/postprocessing/ShaderPass.js'
import { createOrbit } from './orbit.js'
import { watchPage } from './orbitLifecycle.js'
import {
  monitorTitle,
  placements,
  paintRows,
  projectLabels,
  pulseVisit,
} from './desktopOrbitModel.js'
import { createRim } from './desktopOrbitRim.js'
import template from './template.html?raw'
import './fonts.css'
import './desktopOrbit.css'

// Only the local display channel. The studio host and its filesystem/session
// actions are intentionally absent from this window.
const post = (message) => window.nsgo?.postMessage(JSON.stringify(message))
const life = new AbortController()
const { signal } = life
function fail() {
  if (signal.aborted) return
  post({ type: 'error' })
  life.abort()
}

function mount() {
  const host = document.getElementById('orbit')
  const disc = document.getElementById('disc')
  host.innerHTML = template
  const canvas = host.querySelector('#gl')
  canvas.setAttribute('aria-label', monitorTitle + '，本机项目与步骤，拖动旋转，点选查看')
  const empty = () => {}
  // Bloom discards the original alpha. Convert its black-backed light
  // into premultiplied color so only the visible signals reach the desktop.
  const composite = new ShaderPass({
    uniforms: { tDiffuse: { value: null } },
    vertexShader: `varying vec2 vUv;
      void main() { vUv = uv; gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.); }`,
    fragmentShader: `uniform sampler2D tDiffuse;
      varying vec2 vUv;
      void main() {
        vec3 c = texture2D(tDiffuse, vUv).rgb;
        float light = max(c.r, max(c.g, c.b));
        gl_FragColor = vec4(c, light) * smoothstep(0.014, 0.031, light);
      }`,
  })
  const desktop = { title: monitorTitle, fps: 50, sectorCount: 13, composite, onProjection }
  let positions = placements('peek', 0)
  let rev,
    cameraPreset,
    rim,
    lastVisit,
    nativeVisible = true,
    active = false,
    lastProjection = -Infinity
  const o = createOrbit(
    host,
    host,
    {
      desktop,
      back: empty,
      resizeUI: empty,
      liveN: () => positions.slots.length,
      paintStats: empty,
      paintHeat: empty,
      paintRows: empty,
      acceptsSceneKey: () => false,
    },
    signal,
  )
  if (!o.glOK) return fail()
  canvas.addEventListener('webglcontextlost', fail, { signal })
  const normalized = (slot, radius) => {
    const [x, y] = o.project(slot, radius)
    return [Math.round((x / o.W) * 10000) / 10000, Math.round((y / o.H) * 10000) / 10000]
  }

  function onProjection(camera) {
    // Perspective displaces the projected centre as the ring turns. Fit
    // the rim before rendering so picking and the native hit bands agree.
    const outline = Array.from({ length: 48 }, (_, i) =>
      o.project((i * positions.sectors) / 48, 2.81),
    )
    const xs = outline.map(([x]) => x),
      ys = outline.map(([, y]) => y)
    const minX = Math.min(...xs),
      minY = Math.min(...ys)
    const w = Math.max(...xs) - minX,
      h = Math.max(...ys) - minY
    const scale = Math.max(1, w / o.W / 0.957, h / o.H / 0.957)
    const x = minX + (w - o.W * scale) / 2,
      y = minY + (h - o.H * scale) / 2
    camera.setViewOffset(o.W, o.H, x, y, o.W * scale, o.H * scale)
    // Follow the moving engraving even between native projection updates.
    rim.project()
    for (const pt of outline) {
      pt[0] = Math.round(((pt[0] - x) / (o.W * scale)) * 10000) / 10000
      pt[1] = Math.round(((pt[1] - y) / (o.H * scale)) * 10000) / 10000
    }
    disc.style.clipPath =
      'polygon(' +
      outline.map(([x, y]) => (x * 100).toFixed(2) + '% ' + (y * 100).toFixed(2) + '%').join(',') +
      ')'
    const now = performance.now()
    if (now - lastProjection < 100) return
    lastProjection = now
    post({ type: 'projection', rev, outline, ...projectLabels(positions, normalized) })
  }

  function update(scene) {
    const mode = scene.mode
    const rows = scene.rows || []
    // Project and step labels share the full-size camera. Selecting a
    // preset also resets the user's rotation and zoom.
    const preset = mode === 'peek' ? 0 : 2
    if (preset !== cameraPreset) {
      cameraPreset = preset
      o.chooseCamera(preset)
    }
    if (o.paused !== !!scene.paused) o.action('pause')
    rev = scene.rev
    positions = placements(mode, rows.length)
    desktop.sectorCount = positions.sectors
    rim = createRim(o, scene, positions, post)
    desktop.engrave = rim.engrave
    paintRows(o, mode, rows, positions, scene.trail)
    lastVisit = pulseVisit(o, positions, scene, lastVisit)
    lastProjection = -Infinity
    refresh()
  }

  function receive(message) {
    const { type, x, y, delta } = message
    if (type === 'visibility') {
      if (typeof message.visible !== 'boolean' || message.visible === nativeVisible) return
      nativeVisible = message.visible
      return refresh()
    }
    if (type === 'scene') return update(message)
    if (!active || (message.rev != null && message.rev !== rev)) return
    if (type === 'focus' || type === 'hover') {
      if (message.rev === rev) rim.receive(message)
      return
    }
    if (type === 'leave' || type === 'down') rim.receive(message)
    if (type === 'camera' || type === 'reset') return o.action(type === 'camera' ? 'mode' : 'reset')
    const clientX = x * o.W,
      clientY = y * o.H
    if (type === 'click') {
      o.clearHint()
      post({ type: 'pick', rev, ...rim.pick(clientX, clientY) })
      return
    }
    if (type === 'wheel') {
      canvas.dispatchEvent(new WheelEvent('wheel', { deltaY: delta }))
      return
    }
    // The host supplies a distinct click after a short tap. End a drag
    // without synthesizing another click inside the shared camera controller.
    const pointer = {
      down: 'pointerdown',
      move: 'pointermove',
      up: 'pointercancel',
      leave: 'pointerleave',
    }[type]
    if (pointer)
      canvas.dispatchEvent(
        new PointerEvent(pointer, {
          pointerId: 1,
          pointerType: 'mouse',
          clientX: clientX || 0,
          clientY: clientY || 0,
        }),
      )
  }

  window.addEventListener(
    'message',
    ({ source, origin, data }) => {
      if (source !== null || origin !== '' || typeof data !== 'string') return
      let message
      try {
        message = JSON.parse(data)
      } catch {
        return
      }
      if (message && typeof message === 'object') receive(message)
    },
    { signal },
  )
  const refresh = watchPage(
    signal,
    (visible) => {
      // Native occlusion and document visibility are independent. Neither
      // should change the user's pause setting or discard the latest scene.
      const next = !!rim && visible && nativeVisible
      if (next && !active) lastProjection = -Infinity
      active = next
      o.play(active)
      if (!active) rim?.receive({ type: 'focus', index: -1, rank: -1 })
    },
    () => life.abort(),
  )
  post({ type: 'ready' })
}
window.addEventListener('error', fail, { signal })
try {
  mount()
} catch (error) {
  console.error(error)
  fail()
}

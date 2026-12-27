import { Vector2, WebGLRenderer } from 'three'

// The scene is entirely additive with depthWrite=false. RenderPass and the
// bloom passes need only colour. The on-screen framebuffer receives a single
// full-screen quad, so multisampling it does not smooth the scene itself.
const orbitContext = {
  antialias: false,
  depth: false,
  stencil: false,
  powerPreference: 'high-performance',
}

export function webGLContext(canvas) {
  for (const type of ['webgl2', 'webgl']) {
    try {
      const gl = canvas.getContext(type, { ...orbitContext, alpha: true })
      if (gl) return gl
    } catch {
      // A restricted host may throw instead of returning null.
    }
  }
  return null
}

export function createOrbitSurface(canvas, desktop) {
  const gl = webGLContext(canvas)
  let failure
  if (gl) {
    let renderer
    try {
      if (!gl.isContextLost()) {
        renderer = new WebGLRenderer({ canvas, context: gl })
        renderer.setClearColor(desktop ? 0x000000 : 0x03050a, desktop ? 0 : 1)
        if (!gl.isContextLost()) return { canvas, renderer }
      }
    } catch (error) {
      // A driver can return a context but fail Three's shader precision query.
      failure = error
    }
    try {
      renderer?.dispose()
      gl.getExtension('WEBGL_lose_context')?.loseContext()
    } catch {
      // A lost context may already reject extension queries.
    }
  }

  // The transparent monitor delegates failure to its native renderer.
  if (!desktop) {
    const surface = createCanvasSurface(canvas, !!gl)
    if (surface) return surface
  }
  throw failure ?? new Error('无法初始化星环画布')
}

// A canvas that acquired WebGL cannot switch to 2D. Keep its attributes
// but replace it only once we know the new surface can draw.
export function createCanvasSurface(canvas, replace) {
  const target = replace ? canvas.cloneNode(false) : canvas
  if (replace) target.width = target.height = 1
  let ctx
  try {
    ctx = target.getContext('2d', { alpha: false })
  } catch {
    // Leave the original canvas eligible for a later WebGL recovery.
    return null
  }
  if (!ctx) return null
  if (replace) canvas.replaceWith(target)
  return { canvas: target, ctx }
}

// Layout can continue while WebGL is lost. On recovery the last DOM rect
// already matches the new window, but the renderer still has its old size.
export function syncOrbitSize(renderer, composer, width, height, ratio) {
  const size = renderer.getSize(new Vector2())
  const resized = size.x !== width || size.y !== height
  const ratioChanged = renderer.getPixelRatio() !== ratio
  if (!resized && !ratioChanged) return
  renderer.setDrawingBufferSize(width, height, ratio)
  if (ratioChanged) composer?.setPixelRatio(ratio)
  if (resized) composer?.setSize(width, height)
}

export function manageTargets(composer, bloom, signal) {
  const targets = [
    composer.renderTarget1,
    composer.renderTarget2,
    bloom.renderTargetBright,
    ...bloom.renderTargetsHorizontal,
    ...bloom.renderTargetsVertical,
  ]
  for (const target of targets) target.depthBuffer = false
  return parkWhenHidden(signal, () => {
    // Three re-creates the storage on the first frame after resuming.
    for (const target of targets) target.dispose()
  })
}

// A visible but paused ring keeps its last frame. When the editor or another
// page covers it, give quick round trips a grace period before evicting buffers.
export function parkWhenHidden(signal, release) {
  let visible = true
  let timer
  signal.addEventListener('abort', () => clearTimeout(timer), { once: true })
  return (next) => {
    if (visible === next || signal.aborted) return
    visible = next
    clearTimeout(timer)
    if (!visible) timer = setTimeout(release, 1500)
  }
}

// Moving the same CSS-sized window between monitors need not trigger
// ResizeObserver. Each media query watches the ratio we just left.
export function watchDensity(signal, change) {
  let query
  function watch() {
    query = matchMedia(`(resolution: ${window.devicePixelRatio || 1}dppx)`)
    query.addEventListener('change', onChange, { once: true })
  }
  function onChange() {
    watch()
    change()
  }
  watch()
  signal.addEventListener('abort', () => query.removeEventListener('change', onChange), {
    once: true,
  })
}

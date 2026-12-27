import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { CDP_PORT } from '../../tests/lib/cdp-endpoint.mjs'
import { waitFor } from '../../tests/lib/cdp-session.mjs'

const url = 'http://127.0.0.1:1420/'
const port = Number(process.argv[2] || CDP_PORT)

// The real shell asks the editor to flush before it destroys the WebView.
// Keep this stub inside each isolated test page, including after reloads.
export function installEvents() {
  const bridge = window.__TAURI_INTERNALS__
  if (!bridge) return
  let id = 0
  const handlers = new Map()
  const listeners = new Map()
  const request = bridge.invoke
  bridge.transformCallback = (fn) => {
    handlers.set(++id, fn)
    return id
  }
  window.__TAURI_EVENT_PLUGIN_INTERNALS__ = {
    unregisterListener: (event, handler) => {
      handlers.delete(handler)
      listeners.delete(event)
    },
  }
  window.testNativeEvent = (event, payload) =>
    handlers.get(listeners.get(event))?.({ event, payload })
  bridge.invoke = async (command, args) => {
    if (command === 'plugin:event|listen') {
      listeners.set(args.event, args.handler)
      return args.handler
    }
    if (command === 'plugin:event|unlisten') return
    if (command === 'workflow_close_result') {
      window.testCloseResult = args
      return false
    }
    return request(command, args)
  }
}

// openPage() defaults to the first page in the browser. Attach by target ID here
// so that another concurrent desktop smoke test keeps its own page and fixture.
export async function newTab(prefix, onBinding) {
  const version = await fetch('http://127.0.0.1:' + port + '/json/version').then((r) => r.json())
  const ws = new WebSocket(version.webSocketDebuggerUrl)
  await new Promise((resolve, reject) => {
    ws.onopen = resolve
    ws.onerror = () => reject(Error('无法连接测试浏览器'))
  })
  let id = 0
  const pending = new Map()
  const errors = []
  const call = (method, params = {}, sessionId) =>
    new Promise((resolve, reject) => {
      const key = ++id
      const timeout = setTimeout(() => reject(Error('CDP timeout ' + method)), 10000)
      pending.set(key, (reply) => {
        clearTimeout(timeout)
        pending.delete(key)
        if (reply.error) reject(Error(method + ' ' + reply.error.message))
        else resolve(reply.result)
      })
      ws.send(JSON.stringify({ method, params, sessionId, id: key }))
    })
  ws.onmessage = ({ data }) => {
    const message = JSON.parse(data)
    pending.get(message.id)?.(message)
    if (message.method === 'Runtime.bindingCalled' && onBinding)
      onBinding(message.params).catch((err) => errors.push(err.message))
    if (message.method === 'Runtime.exceptionThrown') {
      const d = message.params.exceptionDetails
      errors.push(d.exception?.description || d.text)
    }
    if (message.method === 'Runtime.consoleAPICalled' && message.params.type === 'error')
      errors.push(message.params.args.map((a) => a.value ?? a.description).join(' '))
  }
  try {
    const { browserContextId } = await call('Target.createBrowserContext', {
      disposeOnDetach: true,
    })
    const { targetId } = await call('Target.createTarget', { browserContextId, url: 'about:blank' })
    const { sessionId } = await call('Target.attachToTarget', { targetId, flatten: true })
    const send = (method, params) => call(method, params, sessionId)
    await send('Runtime.enable')
    await send('Page.enable')
    async function evaluate(expression) {
      const { result, exceptionDetails } = await send('Runtime.evaluate', {
        expression,
        returnByValue: true,
        awaitPromise: true,
      })
      if (exceptionDetails)
        throw Error(exceptionDetails.exception?.description || exceptionDetails.text)
      return result.value
    }
    const page = {
      send,
      evaluate,
      errors,
      close: async () => {
        try {
          await call('Target.disposeBrowserContext', { browserContextId })
        } finally {
          ws.close()
        }
      },
    }
    return controls(page, prefix)
  } catch (error) {
    ws.close()
    throw error
  }
}

function controls(page, prefix) {
  const { send, evaluate } = page
  const until = (expression) => waitFor(page, expression, { timeoutMs: 8000, intervalMs: 60 })
  const find = (selector, text) =>
    text
      ? '[...document.querySelectorAll(' +
        JSON.stringify(selector) +
        ')].find(e=>e.textContent.trim()===' +
        JSON.stringify(text) +
        ')'
      : 'document.querySelector(' + JSON.stringify(selector) + ')'
  async function click(selector, text) {
    const el = find(selector, text)
    await until('!!' + el)
    await evaluate(el + '.scrollIntoView({block:"nearest",inline:"nearest"})')
    // Sheet motion can move a button between pointerdown and pointerup.
    // Wait for a stationary, real hit target across animation frames.
    const point = await until(`(async () => {
      const e = ${el}
      if (!e || e.disabled) return false
      const before = e.getBoundingClientRect()
      await new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))
      const r = e.getBoundingClientRect()
      if (Math.abs(before.x - r.x) + Math.abs(before.y - r.y) > .5) return false
      const x = r.left + r.width/2, y = r.top + r.height/2
      return e.contains(document.elementFromPoint(x,y)) && {x,y}
    })()`)
    await send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
    for (const type of ['mousePressed', 'mouseReleased'])
      await send('Input.dispatchMouseEvent', { type, button: 'left', clickCount: 1, ...point })
  }
  async function shot(name, settleMs = 550) {
    const dir = process.env.WF_SHOTS
    if (!dir) return
    await send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 })
    await delay(settleMs)
    mkdirSync(dir, { recursive: true })
    const { data } = await send('Page.captureScreenshot', { format: 'png' })
    writeFileSync(join(dir, prefix + '-' + name + '.png'), Buffer.from(data, 'base64'))
  }

  async function visit(fixture, params = null) {
    await send('Page.addScriptToEvaluateOnNewDocument', {
      source:
        '(' +
        fixture.toString() +
        ')(' +
        JSON.stringify(params) +
        ');(' +
        installEvents.toString() +
        ')()',
    })
    await send('Emulation.setDeviceMetricsOverride', {
      width: 1320,
      height: 840,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await send('Emulation.setEmulatedMedia', {
      features: [{ name: 'prefers-color-scheme', value: 'light' }],
    })
    await send('Page.navigate', { url })
  }
  return { ...page, click, until, find, shot, visit }
}

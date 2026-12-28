import { afterEach, describe, expect, it, vi } from 'vitest'

async function page(href = 'workflow://localhost/index.html') {
  vi.resetModules()
  const postMessage = vi.fn<(message: string) => void>()
  const target = Object.assign(new EventTarget(), { location: { href }, nsgo: { postMessage } })
  vi.stubGlobal('window', target)
  const shell = await import('./shell')
  const request = (index = 0) => JSON.parse(postMessage.mock.calls[index][0])
  const receive = (message: object, origin = '', source: MessagePort | null = null) =>
    target.dispatchEvent(
      new MessageEvent('message', { data: JSON.stringify(message), origin, source }),
    )
  return { ...shell, request, receive, postMessage }
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

describe('Desktop shell', () => {
  it.each([
    'http://127.0.0.1:1420/',
    'workflow://other/index.html',
    'workflow://localhost/monitor.html',
    'workflow://localhost/index.html?preview=1',
  ])('refuses native actions from %s even when a bridge exists', async (href) => {
    const browser = await page(href)
    expect(browser.isNative()).toBe(false)
    await expect(browser.invoke('studio_state')).rejects.toThrow('桌面应用')
    expect(browser.postMessage).not.toHaveBeenCalled()
    expect(browser.onCloseRequest(vi.fn())).toBeUndefined()
    expect(browser.onStudioAction(vi.fn())).toBeUndefined()
  })

  it('reports a missing NSGo bridge on the bundled page', async () => {
    vi.stubGlobal('window', { location: { href: 'workflow://localhost/index.html' } })
    const browser = await import('./shell')
    expect(browser.isNative()).toBe(false)
    await expect(browser.invoke('studio_state')).rejects.toThrow('桌面应用')
  })

  it('routes out-of-order replies and ignores messages from other pages', async () => {
    const app = await page()
    expect(app.isNative()).toBe(true)
    const first = app.invoke('recent_projects')
    const second = app.invoke('open_project', { root: '/项目' })
    const { id } = app.request()
    const next = app.request(1)
    expect(app.request()).toEqual({ id, cmd: 'recent_projects', args: {} })
    expect(next.args).toEqual({ root: '/项目' })
    expect(next.id).not.toBe(id)
    app.receive({ id, result: 'foreign' }, 'https://example.org')
    app.receive({ id: next.id, error: '找不到文件夹' })
    await expect(second).rejects.toBe('找不到文件夹')
    app.receive({ id, result: [] })
    await expect(first).resolves.toEqual([])

    const reload = await page()
    const request = reload.invoke('choose_project')
    expect(reload.request().id).not.toBe(id)
    reload.receive({ id, result: '/old' })
    reload.receive({ id: reload.request().id, result: null })
    await expect(request).resolves.toBeNull()
  })

  it('acknowledges close after the editor flushes and unlocks after cancellation', async () => {
    vi.stubGlobal('document', { body: { inert: false } })
    const app = await page()
    const { closeHandler } = await import('./close')
    const flush = vi.fn(async () => true)
    const handler = closeHandler({ current: { flush } }, vi.fn())
    let finished: Promise<void> | undefined
    const remove = app.onCloseRequest((id) => {
      finished = handler(id)
    })
    app.receive({ event: 'workflow-close', payload: 'close-1' })
    expect(flush).toHaveBeenCalledOnce()
    expect(app.postMessage).not.toHaveBeenCalled()
    await vi.waitFor(() => expect(app.postMessage).toHaveBeenCalledOnce())
    expect(app.request()).toMatchObject({
      cmd: 'workflow_close_result',
      args: { id: 'close-1', saved: true },
    })
    expect(document.body.inert).toBe(true)
    app.receive({ id: app.request().id, result: false })
    await finished
    expect(document.body.inert).toBe(false)
    remove?.()
    app.receive({ event: 'workflow-close', payload: 'close-2' })
    expect(flush).toHaveBeenCalledOnce()
  })

  it('rejects all outstanding requests when the host exits and handles send errors', async () => {
    const app = await page()
    const responses = Promise.allSettled([
      app.invoke('studio_state'),
      app.invoke('recent_projects'),
    ])
    app.receive({ event: 'host-error', payload: '本机服务已退出' })
    expect(await responses).toEqual(Array(2).fill({ status: 'rejected', reason: '本机服务已退出' }))
    app.postMessage.mockImplementationOnce(() => {
      throw Error('closed')
    })
    await expect(app.invoke('studio_state')).rejects.toThrow('closed')
  })

  it('generates valid UUIDs when WebKit omits randomUUID', async () => {
    vi.stubGlobal('crypto', { getRandomValues: crypto.getRandomValues.bind(crypto) })
    const { uid } = await import('./uid')
    const id = uid()
    expect(id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
    expect(uid()).not.toBe(id)
  })

  it('uses the native picker for JSON or ZIP and dispatches one complete File', async () => {
    class Input extends EventTarget {
      isConnected = true
      type = 'file'
      accept = '.json,.zip'
      files: File[] = []
    }
    class Transfer {
      files: File[] = []
      items = { add: (file: File) => this.files.push(file) }
    }
    const input = new Input()
    vi.stubGlobal('document', input)
    vi.stubGlobal('Element', EventTarget)
    vi.stubGlobal('HTMLInputElement', Input)
    vi.stubGlobal('DataTransfer', Transfer)
    const notify = vi.fn()
    const change = vi.fn()
    input.addEventListener('change', change)
    const app = await page()
    const detach = app.attachShellActions(notify)
    const click = () => input.dispatchEvent(new Event('click', { cancelable: true }))
    expect(click()).toBe(false)
    expect(app.request()).toMatchObject({ cmd: 'pick_import', args: { allowJSON: true } })
    app.receive({
      id: app.request().id,
      result: { name: '工作流.json', data: btoa('{'), next: 'part' },
    })
    await vi.waitFor(() => expect(app.postMessage).toHaveBeenCalledTimes(2))
    expect(change).not.toHaveBeenCalled()
    expect(app.request(1)).toMatchObject({ cmd: 'read_import', args: { token: 'part' } })
    app.receive({
      id: app.request(1).id,
      result: { name: '工作流.json', data: btoa('}'), next: '' },
    })
    await vi.waitFor(() => expect(change).toHaveBeenCalledOnce())
    expect(input.files[0].name).toBe('工作流.json')
    expect(await input.files[0].text()).toBe('{}')
    input.accept = '.wflite.zip,.zip,application/zip'
    click()
    expect(app.request(2)).toMatchObject({ cmd: 'pick_import', args: { allowJSON: false } })
    app.receive({ id: app.request(2).id, result: null })
    await Promise.resolve()
    expect(change).toHaveBeenCalledOnce()
    expect(notify).not.toHaveBeenCalled()
    detach?.()
  })

  it('opens only trusted HTTP links outside the app', async () => {
    const listen = vi.fn()
    vi.stubGlobal('document', { addEventListener: listen, removeEventListener: vi.fn() })
    vi.stubGlobal('Element', EventTarget)
    vi.stubGlobal('HTMLInputElement', class {})
    const app = await page()
    const notify = vi.fn()
    const detach = app.attachShellActions(notify)
    const click = listen.mock.calls[0][1]
    const link = { protocol: 'file:', href: 'file:///secret', hasAttribute: () => false }
    const target = Object.assign(new EventTarget(), { closest: () => link })
    const event = { target, isTrusted: true, preventDefault: vi.fn() }
    click(event)
    link.protocol = 'https:'
    link.href = 'https://example.com/'
    click({ ...event, isTrusted: false })
    expect(app.postMessage).not.toHaveBeenCalled()
    click(event)
    expect(app.request()).toMatchObject({ cmd: 'open_external', args: { url: link.href } })
    app.receive({ id: app.request().id, error: '无法打开浏览器。' })
    await vi.waitFor(() => expect(notify).toHaveBeenCalledWith('无法打开浏览器。'))
    detach?.()
  })
})

it('accepts navigation only from NSGo and releases subscribers on workspace changes', async () => {
  const app = await page()
  const receive = vi.fn()
  const unlisten = app.onStudioAction(receive)
  const command = { event: 'studio-action', action: 'task', value: '.specrune/tasks/a' }
  const { port1, port2 } = new MessageChannel()
  app.receive(command, '', port1)
  port1.close()
  port2.close()
  app.receive(command, 'https://example.org')
  app.receive({ ...command, value: 123 })
  expect(receive).not.toHaveBeenCalled()
  app.receive(command)
  expect(receive).toHaveBeenCalledExactlyOnceWith('task', command.value)
  unlisten?.()
  app.receive(command)
  expect(receive).toHaveBeenCalledOnce()
})

import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { ClientGroup, Clients } from './Clients'

vi.mock('../../shell', () => ({ invoke: vi.fn() }))

const dsh = {
  host: 'dsh' as const,
  path: '/bin/dsh',
  available: true,
  custom: false,
  provider: 'studio-sdk',
  model: 'family/local-v2',
}

function render(client: Parameters<typeof ClientGroup>[0]['client']) {
  return renderToStaticMarkup(<ClientGroup client={client} disabled={false} update={vi.fn()} />)
}

it('shows the active SDK pair, distinguishes overrides, and allows resetting to inheritance', () => {
  const inherited = render({ ...dsh, source: 'sdk' })
  expect(inherited).toContain('跟随本机 SDK')
  expect(inherited).toContain('family/local-v2')
  expect(inherited).toContain('studio-sdk')
  expect(inherited).not.toContain('deepseek-official')
  expect(inherited).toMatch(/aria-label="DSH 恢复跟随本机 SDK"[^>]+disabled/)
  const manual = render({ ...dsh, source: 'override' })
  expect(manual).toContain('已手动指定')
  expect(manual).not.toMatch(/aria-label="DSH 恢复跟随本机 SDK"[^>]+disabled/)
})

it('keeps manual configuration available if the SDK probe fails', () => {
  const html = render({
    ...dsh,
    source: 'sdk',
    model: '',
    provider: '',
    sdkError: '无法读取本机配置',
  })
  expect(html).toContain('无法读取本机配置')
  expect(html).not.toContain('deepseek-flash')
  expect(html).not.toMatch(/<input[^>]*disabled/)
  expect(html).toMatch(/disabled=""[^>]+aria-label="保存 DSH 模型设置"/)
})

it('starts settings with the selected default client and keeps local client detection', () => {
  const html = renderToStaticMarkup(
    <Clients host="codex" running={false} changeHost={vi.fn()} notify={vi.fn()} />,
  )
  expect(Array.from(html.matchAll(/<h2>(.*?)<\/h2>/g), ([, title]) => title)).toEqual([
    '默认执行客户端',
    '本地客户端',
  ])
  expect(html).toContain('aria-pressed="true">Codex</button>')
  expect(html).toContain('重新检测')
})

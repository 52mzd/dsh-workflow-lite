import { expect, it } from 'vitest'
import { currentStep } from './selection'
import { rememberRing, ringPreferred } from './preference'
import { vi, afterEach } from 'vitest'

afterEach(() => vi.unstubAllGlobals())
it('does not assign the latest step by client order for simultaneous visits', () => {
  const visits = [
    { id: '2.1', tied: true },
    { id: '2.2', tied: true },
  ]
  expect(currentStep({ visits })).toBeUndefined()
  expect(currentStep({ visits: [...visits].reverse() })).toBeUndefined()
  expect(currentStep({ visits: [...visits, { id: '2.3' }] })).toBe('2.3')
  expect(currentStep({ current: '1.4', visits: [] })).toBe('1.4')
})
it('keeps the home mode independent of the editor and launcher', () => {
  const values = new Map<string, string>()
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => values.get(key),
    setItem: (key: string, value: string) => values.set(key, value),
  })
  expect(ringPreferred()).toBe(false)
  rememberRing(true)
  expect(ringPreferred()).toBe(true)
  rememberRing(false)
  expect(ringPreferred()).toBe(false)
  expect(values.size).toBe(1)
})

it.each(['pi', 'opencode'])('does not turn settled %s receipts into an active step', (host) => {
  const visits = [{ id: '2.2', host }]
  expect(currentStep({ visits })).toBeUndefined()
  expect(currentStep({ current: '2.3', visits })).toBe('2.3')
  expect(currentStep({ visits: [...visits, { id: '2.4', host: 'codex' }] })).toBe('2.4')
})

import { afterEach, expect, it, vi } from 'vitest'
import { findProjects, projectIndex, type Project } from './catalog'
import {
  projectTimeField,
  moveProject,
  readProjectOrder,
  saveProjectOrder,
  sortProjects,
  validTimestamp,
} from './order'

const roots = (rows: Project[]) => rows.map((p) => p.root)

it('sorts a copy by natural name or path without changing the recent and scanned order', () => {
  const folder = { root: '/a', projects: ['/a/App10', '/a/App2'], skipped: 0 }
  const { all } = projectIndex(['/z/App2', '/b/App1'], [folder])
  const names = ['/b/App1', '/a/App2', '/z/App2', '/a/App10']
  expect(roots(sortProjects(all, { sort: 'name', paths: [] }))).toEqual(names)
  expect(roots(sortProjects(all, { sort: 'name-desc', paths: [] }))).toEqual(names.reverse())
  expect(roots(sortProjects(all, { sort: 'path', paths: [] }))).toEqual([
    '/a/App2',
    '/a/App10',
    '/b/App1',
    '/z/App2',
  ])
  const recent = ['/z/App2', '/b/App1', '/a/App2', '/a/App10']
  expect(roots(sortProjects(all, { sort: 'recent', paths: names }))).toEqual(recent)
  expect(roots(all)).toEqual(recent)
})

it('only orders existing projects, appending newly discovered roots in catalog order', () => {
  const { all } = projectIndex(['/new', '/p/App', '/p/app', '/other'], [])
  const paths = ['/removed', '/p/app', '/p/app', '/p/App']
  const sorted = sortProjects(all, { sort: 'custom', paths })
  expect(roots(sorted)).toEqual(['/p/app', '/p/App', '/new', '/other'])
  expect(sorted[0]).toBe(all[2])
})

it('orders both timestamps independently, breaking ties by name and path with missing values last', () => {
  const paths = ['/z/App', '/Missing', '/a/App', '/Other', '/Partial']
  const { all } = projectIndex(paths, [])
  const times = {
    '/z/App': { created: 10, modified: 80 },
    '/a/App': { created: 10, modified: 40 },
    '/Other': { created: 30, modified: 60 },
    '/Partial': { modified: 60 },
    '/Removed': { created: 20, modified: 100 },
  }
  for (const [sort, indices] of [
    ['created-asc', [2, 0, 3, 1, 4]],
    ['created-desc', [3, 2, 0, 1, 4]],
    ['modified-asc', [2, 3, 4, 0, 1]],
    ['modified-desc', [0, 3, 4, 2, 1]],
  ] as const) {
    expect(projectTimeField(sort)).toBe(sort.split('-')[0])
    expect(sortProjects(all, { sort, paths: [] })).toBe(all)
    const result = sortProjects(all, { sort, paths: [] }, times)
    expect(roots(result)).toEqual(indices.map((i) => paths[i]))
    indices.forEach((i, pos) => expect(result[pos]).toBe(all[i]))
  }
  expect(roots(all)).toEqual(paths)
  expect(projectTimeField('name-desc')).toBeUndefined()
})

it('keeps invalid timestamps behind readable dates in both directions', () => {
  const { all } = projectIndex(['/A', '/B', '/C'], [])
  for (const created of [0, NaN, Infinity, 8.64e15 + 1, undefined]) {
    expect(validTimestamp(created)).toBe(false)
    const times = { '/A': { created }, '/B': { created: 10 }, '/C': { created: -10 } }
    for (const sort of ['created-asc', 'created-desc'] as const) {
      expect(sortProjects(all, { sort, paths: [] }, times).at(-1)).toBe(all[0])
    }
  }
})

it('starts a custom order from the displayed sort and moves only visible slots either way', () => {
  const folder = { root: '/a', projects: ['/a/App2', '/a/App4', '/a/App6', '/a/Other'], skipped: 0 }
  const index = projectIndex(['/z/App5', '/b/App3', '/b/App1'], [folder])
  const all = sortProjects(index.all, { sort: 'name', paths: [] })
  expect(index.inScope('all', all)).toBe(all)
  expect(roots(index.inScope('recent', all))).toEqual(['/b/App1', '/b/App3', '/z/App5'])
  const visible = findProjects(index.inScope(folder, all), 'app')
  const moved = moveProject(all, visible, 0, 2)
  expect(moved.sort).toBe('custom')
  expect(moved.paths).toEqual([
    '/b/App1',
    '/a/App4',
    '/b/App3',
    '/a/App6',
    '/z/App5',
    '/a/App2',
    '/a/Other',
  ])
  const reordered = sortProjects(index.all, moved)
  const filtered = findProjects(index.inScope(folder, reordered), 'app')
  expect(moveProject(reordered, filtered, 2, 0).paths).toEqual(roots(all))
  expect(roots(visible)).toEqual(['/a/App2', '/a/App4', '/a/App6'])
})

afterEach(() => vi.unstubAllGlobals())

it('retains custom paths while using a preset sort across visits', () => {
  let raw: string | null = null
  vi.stubGlobal('localStorage', {
    getItem: () => raw,
    setItem: (_key: string, value: string) => {
      raw = value
    },
  })
  expect(readProjectOrder()).toEqual({ sort: 'recent', paths: [] })
  const { all } = projectIndex(['/z/App', '/b/App'], [])
  const order = moveProject(all, all, 1, 0)
  for (const sort of [
    'recent',
    'created-desc',
    'created-asc',
    'modified-desc',
    'modified-asc',
    'custom',
  ] as const) {
    saveProjectOrder({ ...order, sort })
    expect(readProjectOrder()).toEqual({ sort, paths: ['/b/App', '/z/App'] })
  }
})

it('falls back to the default when storage is invalid or access is blocked', () => {
  for (const raw of ['grid', '{"sort":"unknown","paths":[]}', '{"sort":"custom","paths":[3]}']) {
    vi.stubGlobal('localStorage', { getItem: () => raw })
    expect(readProjectOrder()).toEqual({ sort: 'recent', paths: [] })
  }
  vi.stubGlobal('localStorage', undefined)
  expect(readProjectOrder()).toEqual({ sort: 'recent', paths: [] })
  expect(() => saveProjectOrder({ sort: 'name', paths: [] })).not.toThrow()
})

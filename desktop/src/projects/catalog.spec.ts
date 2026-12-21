import { expect, it } from 'vitest'
import { findProjects, projectIndex, qualifiedNames } from './catalog'

it('keeps project names short until an additional path segment is needed', () => {
  const names = qualifiedNames(['/src/one/apps/Orbital', '/src/two/apps/Orbital', '/src/Atlas'])
  expect([...names.values()]).toEqual(['one / apps / Orbital', 'two / apps / Orbital'])
  expect(qualifiedNames(['D:\\src\\app', 'C:\\src\\app']).get('C:\\src\\app')).toBe(
    'C: / src / app',
  )
  expect(qualifiedNames(['/repo/a\\b', '/repo/a/b']).get('/repo/a\\b')).toBe('/repo/a\\b')
})

it('shows each canonical workspace once and keeps separate folder memberships', () => {
  const first = '/code/client/App'
  const second = '/code/server/App'
  const parent = { root: '/code', projects: [first, second, '/code/server/app'], skipped: 0 }
  const nested = { root: '/code/server', projects: [second, '/code/server/app'], skipped: 0 }
  const index = projectIndex([second, '/local'], [parent, nested])
  expect(index.all.map((p) => p.root)).toEqual([second, '/local', first, '/code/server/app'])
  expect(index.inScope('recent').map((p) => p.listed)).toEqual([true, false])
  expect(index.inScope(nested).map((p) => p.root)).toEqual(nested.projects)
  expect(index.inScope(parent)).toHaveLength(3)
  expect(findProjects(index.all, 'app CLIENT').map((p) => p.root)).toEqual([first])
  expect(findProjects(index.all, 'App')).toHaveLength(3)
  expect(index.all[0].parent).toBe('/code/server')
  expect(index.all[2].parent).toBe('/code/client')
  expect(projectIndex([second], []).all[0].listed).toBe(false)
})

it('matches pasted Windows paths, Unicode composed names and natural numbers', () => {
  const root = 'D:\\项目'
  const folder = {
    root,
    projects: ['App11', 'App2', 'Cafe\u0301'].map((p) => root + '\\' + p),
    skipped: 0,
  }
  const rows = projectIndex([], [folder]).all
  expect(rows.map((p) => p.name)).toEqual(['App2', 'App11', 'Cafe\u0301'])
  expect(findProjects(rows, 'd:/项目/café')[0].root).toBe(folder.projects[2])
  expect(findProjects(rows, 'D:\\项目\\APP2')[0].parent).toBe(root)
  expect(findProjects(rows, '  ')).toBe(rows)
  expect(findProjects(rows, 'other')).toEqual([])
})

it('does not silently limit large folders or replace recent roots', () => {
  const folder = {
    root: '/src',
    projects: Array.from({ length: 2000 }, (_, i) => '/src/' + i),
    skipped: 0,
  }
  const index = projectIndex(['/manual'], [folder])
  expect(index.inScope('all')).toHaveLength(2001)
  expect(index.inScope(folder).at(-1)?.name).toBe('1999')
  expect(index.inScope('recent').map((p) => p.root)).toEqual(['/manual'])
})

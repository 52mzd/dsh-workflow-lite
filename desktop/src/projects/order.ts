import { compareProjectNames, compareProjectPaths, type Project } from './catalog'

const storageKey = 'workflow-lite.projects.order'
const timeSorts = ['created-desc', 'created-asc', 'modified-desc', 'modified-asc'] as const
const sorts = ['recent', 'name', 'name-desc', 'path', 'custom', ...timeSorts] as const
export type ProjectSort = (typeof sorts)[number]
export type ProjectTimes = Record<string, { created?: number; modified?: number }>
export interface ProjectOrder {
  sort: ProjectSort
  paths: string[]
}

export function readProjectOrder(): ProjectOrder {
  try {
    const value = JSON.parse(localStorage.getItem(storageKey) ?? 'null')
    if (
      sorts.includes(value?.sort) &&
      Array.isArray(value.paths) &&
      value.paths.every((path: unknown) => typeof path === 'string')
    ) {
      return { sort: value.sort, paths: value.paths }
    }
  } catch {
    // A damaged preference or unavailable storage leaves the catalog order intact.
  }
  return { sort: 'recent', paths: [] }
}

export function saveProjectOrder(order: ProjectOrder) {
  try {
    localStorage.setItem(storageKey, JSON.stringify(order))
  } catch {
    // Keep the order in the current view even when the WebView denies storage.
  }
}

export function projectTimeField(sort: ProjectSort) {
  if (sort === 'created-desc' || sort === 'created-asc') return 'created'
  if (sort === 'modified-desc' || sort === 'modified-asc') return 'modified'
}

export function validTimestamp(value: number | undefined): value is number {
  // Zero is the native unknown marker. JS Date can represent ±100 million days.
  return typeof value === 'number' && value !== 0 && Math.abs(value) <= 8.64e15
}

export function sortProjects(all: Project[], order: ProjectOrder, times?: ProjectTimes): Project[] {
  const field = projectTimeField(order.sort)
  if (field && times) {
    const direction = order.sort.endsWith('-asc') ? 1 : -1
    return all.slice().sort((a, b) => {
      const left = times[a.root]?.[field]
      const right = times[b.root]?.[field]
      if (!validTimestamp(left)) return validTimestamp(right) ? 1 : compareProjectNames(a, b)
      if (!validTimestamp(right)) return -1
      return direction * (left - right) || compareProjectNames(a, b)
    })
  }
  switch (order.sort) {
    case 'name':
      return all.slice().sort(compareProjectNames)
    case 'name-desc':
      return all.slice().sort((a, b) => compareProjectNames(b, a))
    case 'path':
      return all.slice().sort(compareProjectPaths)
    case 'custom': {
      // Only the live catalog supplies projects. Unknown and repeated paths are ignored.
      const remaining = new Map(all.map((p) => [p.root, p]))
      const sorted: Project[] = []
      for (const path of order.paths) {
        const project = remaining.get(path)
        if (!project) continue
        sorted.push(project)
        remaining.delete(path)
      }
      return sorted.concat([...remaining.values()])
    }
    default:
      // Preserve catalog order for recent projects and while waiting for dates.
      return all
  }
}

export function moveProject(
  sortedAll: Project[],
  visible: Project[],
  from: number,
  to: number,
): ProjectOrder {
  // Move within the visible slots so that clearing a filter preserves all other positions.
  const moved = visible.map((p) => p.root)
  const [path] = moved.splice(from, 1)
  moved.splice(to, 0, path)
  const slots = new Map(visible.map((p, i) => [p.root, moved[i]]))
  return { sort: 'custom', paths: sortedAll.map((p) => slots.get(p.root) ?? p.root) }
}

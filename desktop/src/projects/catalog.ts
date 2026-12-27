import { base } from '../model'

/** Paths from the index are shortcuts, not workspaces for the host. */
export type ProjectFolder = { root: string; projects: string[]; skipped: number }
export type Project = {
  root: string
  name: string
  parent: string
  listed: boolean
  searchable: string
}
export type ProjectScope = 'all' | 'recent' | ProjectFolder
export type Destination = 'studio' | 'tasks' | 'panel'

const collator = new Intl.Collator('zh', { numeric: true, sensitivity: 'base' })

export function compareProjectPaths(a: Project, b: Project) {
  return collator.compare(a.root, b.root)
}

export function compareProjectNames(a: Project, b: Project) {
  return collator.compare(a.name, b.name) || compareProjectPaths(a, b)
}

function fold(path: string) {
  return path.normalize('NFC').toLowerCase().replaceAll('\\', '/')
}

/** Only qualify ambiguous names. Keep display labels out of IPC and saved state. */
export function qualifiedNames(paths: string[]) {
  const groups = new Map<string, string[]>()
  const labels = new Map<string, string>()
  for (const path of paths) {
    const name = base(path)
    const group = groups.get(name)
    if (group) group.push(path)
    else groups.set(name, [path])
  }
  for (const group of groups.values()) {
    if (group.length < 2) continue
    const parts = group.map((path) => path.split(/[\\/]/))
    for (let depth = 2; ; depth++) {
      const suffixes = parts.map((path) => path.slice(-depth).join(' / '))
      if (new Set(suffixes).size === group.length) {
        group.forEach((path, i) => labels.set(path, suffixes[i].trim()))
        break
      }
      if (parts.every((path) => path.length <= depth)) {
        group.forEach((path) => labels.set(path, path))
        break
      }
    }
  }
  return labels
}

export function projectIndex(recent: string[], folders: ProjectFolder[]) {
  const listed = new Set(folders.flatMap((folder) => folder.projects))
  function row(root: string): Project {
    const name = base(root)
    const parent = root.slice(0, -name.length).replace(/[\\/]$/, '') || root
    return { root, name, parent, listed: listed.has(root), searchable: fold(root) }
  }
  // Preserve the native spelling of each path. Search may fold case or
  // separators, but two names on a case-sensitive volume can differ by case.
  const byPath = new Set(recent)
  const last = [...byPath].map(row)
  const rest = [...listed].filter((path) => !byPath.has(path)).map(row)
  rest.sort(compareProjectNames)
  const all = [...last, ...rest]
  return {
    all,
    recent: last,
    inScope(scope: ProjectScope, ordered: Project[] = all) {
      if (scope === 'all') return ordered
      const members = scope === 'recent' ? byPath : new Set(scope.projects)
      return ordered.filter((p) => members.has(p.root))
    },
  }
}

export function findProjects(rows: Project[], text: string) {
  const terms = fold(text).trim().split(/\s+/).filter(Boolean)
  return terms.length
    ? rows.filter((p) => terms.every((term) => p.searchable.includes(term)))
    : rows
}

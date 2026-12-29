// The plugin imports node:fs and node:fs/promises. Both resolve here inside
// the Go app. Nothing here can access the host filesystem.
import { join } from 'pathe'

const files = new Map()
let researchDir
export const hasResearchReport = dir => dir === researchDir
export function mount(dir, input) {
  files.clear()
  researchDir = input?.HasResearch ? dir : undefined
  if (!input) return
  // inferCompletionCriteria needs only "at least one nonblank line".
  // Represent this predicate without passing actual JSONL data to the VM.
  const contents = new Map([
    ['prd.md', input.PRD],
    ['implement.jsonl', input.HasImplement ? '{}' : ''],
    ['check.jsonl', input.HasCheck ? '{}' : ''],
  ])
  for (const [file, size] of Object.entries(input.Sizes ?? {})) {
    if (file && !/[\\/]/u.test(file) && size >= 0) {
      files.set(join(dir, file), { size, text: size ? contents.get(file) : '' })
    }
  }
}
export const existsSync = path => files.has(path)
export function statSync(path) {
  if (!files.has(path)) throw new Error('Missing artifact')
  return { size: files.get(path).size }
}
export async function readFile(path) {
  const text = files.get(path)?.text
  if (text === undefined) throw new Error('Content unavailable')
  return text
}

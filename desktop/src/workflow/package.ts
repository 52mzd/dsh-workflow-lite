import {
  isSafeRelative,
  PACK_MAX_BYTES,
  PACK_MAX_FILES,
  PACK_PATHS,
  readManifest,
} from '../../../src/shared/pack.ts'
import { maxDocumentBytes, parseWorkflow, readJson, type Workflow } from './document'

export { fromBase64 } from '../../../src/client/model/pack'

/**
 * Read only the selected version into memory. No scripts, keys, skills or assets
 * are extracted. Both the original single-folder bundle and a flat ZIP work.
 */
export async function parsePackage(bytes: Uint8Array): Promise<Workflow> {
  if (bytes.byteLength > PACK_MAX_BYTES) throw new Error('工作流包超过 200 MB')
  const { unzipSync } = await import('fflate')
  const names = new Set<string>()
  let total = 0
  // Inspect the index first, before inflating any data.
  unzipSync(bytes, {
    filter({ name, originalSize }) {
      if (name.endsWith('/')) return false
      if (!isSafeRelative(name) || names.has(name)) throw new Error('工作流包包含无效或重复路径')
      names.add(name)
      total += originalSize
      if (total > PACK_MAX_BYTES || names.size > PACK_MAX_FILES)
        throw new Error('工作流包解压后过大或文件过多')
      return false
    },
  })
  const prefix = names.has(PACK_PATHS.manifest) ? '' : `${[...names][0]?.split('/')[0]}/`
  if (
    !names.has(prefix + PACK_PATHS.manifest) ||
    ![...names].every((name) => name.startsWith(prefix))
  )
    throw new Error('未找到唯一的工作流包根目录')

  const decoder = new TextDecoder('utf-8', { fatal: true })
  function readText(path: string) {
    const selected = prefix + path
    if (!names.has(selected)) throw new Error(`工作流包缺少 ${path}`)
    const entries = unzipSync(bytes, {
      filter({ name, originalSize }) {
        if (name !== selected) return false
        if (originalSize > maxDocumentBytes) throw new Error('工作流文档超过 8 MB')
        return true
      },
    })
    return decoder.decode(entries[selected])
  }
  const read = readManifest(readJson(readText(PACK_PATHS.manifest)))
  if (!read.ok) throw new Error(read.message)
  const { workflow, current } = read.manifest
  return parseWorkflow(readText(PACK_PATHS.version(current)), workflow.name)
}

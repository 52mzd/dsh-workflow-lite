import { lstatSync, opendirSync, realpathSync } from 'node:fs'
import { isAbsolute, join } from 'node:path'

/** 宿主为一次只读投影限定的文件读取面。不可用的文件没有大小，读取时抛错。 */
export interface ProjectFiles {
  readText(path: string, encoding: 'utf8'): Promise<string>
  size(path: string): number | undefined
  /** 未授权列举报告时不提供。只返回有无报告，不返回文件名或内容。 */
  hasResearch?(taskDir: string): boolean
}

/** 只核实本任务 research/ 下的非空常规文件，不递归、不读正文。 */
export function hasResearchReport(taskDir: string): boolean {
  const path = join(taskDir, 'research')
  try {
    if (!isAbsolute(taskDir) || realpathSync(path) !== path) return false
    const dir = opendirSync(path)
    try {
      for (let count = 0; count < 256; count++) {
        const entry = dir.readSync()
        if (!entry) break
        if (!entry.isFile() || !/^[^/\\]+\.md$/iu.test(entry.name)) continue
        const file = join(path, entry.name)
        const info = lstatSync(file)
        if (info.isFile() && info.nlink === 1 && info.size > 0 && realpathSync(file) === file)
          return true
      }
    } finally {
      dir.closeSync()
    }
  } catch {
    // 任务已移动、报告尚未写入或目录不可读。
  }
  return false
}

import { existsSync, realpathSync } from 'node:fs'
import { dirname, resolve } from 'node:path'

// Both shells ship a private copy of Node, including its distribution license.
export function nodeRuntime(binary = process.execPath, notice) {
  const exe = realpathSync(binary)
  const bin = dirname(exe)
  const license = notice
    ? realpathSync(notice)
    : ['LICENSE', '../LICENSE', '../LICENSE.txt', 'LICENSE.txt']
        .map((file) => resolve(bin, file))
        .find(existsSync)
  if (!license) throw Error('请使用附带 LICENSE 的官方 Node.js 发行包构建桌面应用。')
  return { exe, license }
}

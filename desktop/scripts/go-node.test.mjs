import { expect, it, vi } from 'vitest'
import { nodeArchive } from './go-node.mjs'

// Exercise a Windows build host on every CI platform.
vi.mock('node:path', async (original) => (await original()).win32)

it.each(['x64', 'arm64'])('selects portable Node archive members for %s', (arch) => {
  for (const [target, platform, suffix, binary] of [
    ['windows', 'win', '.zip', 'node.exe'],
    ['macos', 'darwin', '.tar.gz', 'bin/node'],
    ['linux', 'linux', '.tar.xz', 'bin/node'],
  ]) {
    const archive = nodeArchive(target + '_' + arch)
    const dir = archive.file.slice(0, -suffix.length)
    expect(archive.file.endsWith('-' + platform + '-' + arch + suffix)).toBe(true)
    expect(archive.exe).toBe(dir + '/' + binary)
    expect(archive.license).toBe(dir + '/LICENSE')
  }
})

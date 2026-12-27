// The original workflow service uses node:sqlite. Fetch only the platform
// runtime and its license. No npm installation or network at application start.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import {
  chmodSync,
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  rmSync,
} from 'node:fs'
import { join } from 'node:path'

// https://nodejs.org/dist/v24.24.0/SHASUMS256.txt
const version = 'v24.24.0'
const checksums = {
  'darwin-arm64.tar.gz': 'a729e07b7a04780eaf657544ab0a6d6c25a64a06f835cbc4caf50d9fe4126e14',
  'darwin-x64.tar.gz': '584e8ea7a28ae61bd74d550c23883026b6febf7c0def35588a0ff62128875272',
  'linux-arm64.tar.xz': '1d72b6c0f94bed300f455af7a57c373b1b899cf6768c51176b336a200db5de31',
  'linux-x64.tar.xz': 'e18f625c59096773a08eabc889e41a9b44a265478ca3ad36441b66f8216dde17',
  'win-arm64.zip': 'e182bd1026a6811c5ef22d8380dcc0bbb78006f752ee911f830f9b418e0da22f',
  'win-x64.zip': '97cde0e6f2bfc44422cdb37ea507ca06f257b8bd70852ee532d44684e46561fc',
}

export function nodeArchive(target) {
  const [os, arch] = target.split('_')
  const platform = { macos: 'darwin', windows: 'win', linux: 'linux' }[os]
  const zip = os === 'windows'
  const variant = platform + '-' + arch
  const suffix = Object.keys(checksums).find((s) => s.startsWith(variant + '.'))
  if (!suffix) throw Error('不支持的 Node 目标 ' + target)
  const dir = 'node-' + version + '-' + variant
  // Archive members use forward slashes even when tar runs on Windows.
  return {
    file: 'node-' + version + '-' + suffix,
    checksum: checksums[suffix],
    exe: dir + (zip ? '/node.exe' : '/bin/node'),
    license: dir + '/LICENSE',
    zip,
  }
}

export function installNode(cache, target, bin, resources) {
  const { file, checksum, exe, license, zip } = nodeArchive(target)
  mkdirSync(cache, { recursive: true })
  const source = join(cache, file)
  const temp = mkdtempSync(join(cache, 'extract-'))
  try {
    const download = join(temp, file)
    const local = existsSync(source)
    if (!local)
      execFileSync(
        'curl',
        [
          '-fsSL',
          '--retry',
          '2',
          '--max-time',
          '180',
          '-o',
          download,
          'https://nodejs.org/dist/' + version + '/' + file,
        ],
        { stdio: 'inherit' },
      )
    if (
      createHash('sha256')
        .update(readFileSync(local ? source : download))
        .digest('hex') !== checksum
    )
      throw Error('Node 发行包校验失败 ' + file)
    if (!local) renameSync(download, source)
    if (zip && process.platform === 'linux')
      execFileSync('unzip', ['-q', source, exe, license, '-d', temp])
    else execFileSync('tar', ['-xf', source, '-C', temp, exe, license])
    const destination = join(bin, zip ? 'wl-node.exe' : 'wl-node')
    copyFileSync(join(temp, exe), destination)
    chmodSync(destination, 0o755)
    copyFileSync(join(temp, license), join(resources, 'NODE_LICENSE'))
  } finally {
    rmSync(temp, { recursive: true, force: true })
  }
}

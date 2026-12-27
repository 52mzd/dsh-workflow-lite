// Native-independent host bundle. No global DSH, root node_modules, or running
// server is required. Keep package metadata and the upstream trigger kit together.
import { build } from 'esbuild'
import { copyFileSync, cpSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { buildCodex } from './specrune-codex.mjs'
const dir = fileURLToPath(new URL('../', import.meta.url))
const root = resolve(dir, '..'),
  runtime = resolve(dir, 'runtime')
const pkg = JSON.parse(readFileSync(resolve(root, 'package.json')))
await buildCodex()
mkdirSync(runtime, { recursive: true })
const dependencies = ['yaml', 'fflate', 'pathe', 'elkjs', '@xyflow/react']
const result = await build({
  absWorkingDir: dir,
  entryPoints: ['workflow-host/main.ts'],
  outfile: 'runtime/workflow.mjs',
  bundle: true,
  platform: 'node',
  format: 'esm',
  target: 'node24',
  metafile: true,
  alias: Object.fromEntries(dependencies.map((key) => [key, resolve(dir, 'node_modules', key)])),
  banner: {
    js: 'import {createRequire as nodeRequire} from "node:module";const require=nodeRequire(import.meta.url);',
  },
})
const bundled = Object.keys(result.metafile.inputs)
if (bundled.some((name) => name.includes('@deepseek-ai/')))
  throw Error('意外引入 DSH 运行时，请检查主机适配层')
console.log(
  '已打包上游主机，复用 ' +
    bundled.filter((name) => name.startsWith('../src/')).length +
    ' 个源码模块',
)
writeFileSync(
  resolve(runtime, 'package.json'),
  JSON.stringify({ name: pkg.name, version: pkg.version, type: 'module', license: pkg.license }),
)
for (const name of ['LICENSE', 'THIRD_PARTY_NOTICES.md'])
  copyFileSync(resolve(root, name), resolve(runtime, name))
cpSync(resolve(root, 'skills/workflow-trigger'), resolve(runtime, 'skills/workflow-trigger'), {
  recursive: true,
})

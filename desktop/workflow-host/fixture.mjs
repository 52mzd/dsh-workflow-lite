import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { cpSync, mkdirSync, mkdtempSync, realpathSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { createInterface } from 'node:readline'
import { fileURLToPath } from 'node:url'
import { build } from 'esbuild'
export const { test } = process.env.VITEST ? await import('vitest') : await import('node:test')
const desktop = fileURLToPath(new URL('../', import.meta.url))

// Exercise the actual bundled JSONL program with no global packages, system
// profiles, remote model, inherited credentials or server port.
export async function fixture(run, deliver = () => undefined) {
  const tmp = realpathSync.native(mkdtempSync(join(tmpdir(), 'workflow desktop ')))
  const dir = (name) => {
    const path = join(tmp, name)
    mkdirSync(path, { recursive: true })
    return path
  }
  const home = dir('home'),
    data = dir('data'),
    root = dir('我的项目'),
    other = dir('unrelated')
  const outfile = join(tmp, 'workflow.mjs')
  let processHost
  try {
    await build({
      absWorkingDir: desktop,
      entryPoints: ['workflow-host/main.ts'],
      outfile,
      platform: 'node',
      bundle: true,
      format: 'esm',
      alias: Object.fromEntries(
        ['yaml', 'fflate', 'pathe', 'elkjs', '@xyflow/react'].map((k) => [
          k,
          join(desktop, 'node_modules', k),
        ]),
      ),
      banner: {
        js: 'import {createRequire as __cr} from "node:module";const require=__cr(import.meta.url);',
      },
    })
    cpSync(join(desktop, '../package.json'), join(tmp, 'package.json'))
    cpSync(join(desktop, '../skills'), join(tmp, 'skills'), { recursive: true })
    const events = []
    const context = { root, roots: [root], sessions: [] }
    async function restart() {
      if (processHost) await processHost.stop()
      const child = spawn(process.execPath, [outfile], {
        cwd: data,
        env: {
          HOME: home,
          USERPROFILE: home,
          WF_DATA_DIR: data,
          DSH_HOME: join(home, '.dsh'),
          CODEX_HOME: join(home, '.codex'),
          PATH: process.env.PATH,
          SystemRoot: process.env.SystemRoot,
        },
      })
      const lines = createInterface({ input: child.stdout })
      const waiting = new Map()
      let id = 0,
        diagnostics = ''
      child.stderr.on('data', (chunk) => {
        diagnostics += chunk
      })
      const ended = once(child, 'close')
      const send = (message) => child.stdin.write(JSON.stringify(message) + '\n')
      lines.on('line', (line) => {
        const result = JSON.parse(line)
        if (result.event) {
          events.push(result)
          const error = deliver(result)
          if (result.delivery && child.stdin.writable)
            send({ id: ++id, method: 'delivery', delivery: result.delivery, ok: !error, error })
          return
        }
        const reply = waiting.get(result.id)
        if (!reply) {
          assert.equal(result.error, undefined)
          return
        }
        waiting.delete(result.id)
        if (result.error) reply.reject(new Error(result.error))
        else reply.resolve(result.result)
      })
      lines.once('close', () => {
        for (const reply of waiting.values()) reply.reject(new Error(diagnostics || 'host exited'))
      })
      processHost = {
        async request(fields) {
          const reply = Promise.withResolvers()
          waiting.set(++id, reply)
          send({ ...context, ...fields, id })
          return reply.promise
        },
        async disconnect(batch, side = 'both') {
          const payload = batch.map((fields) => JSON.stringify({ ...context, ...fields, id: ++id }))
          if (side !== 'input') child.stdout.destroy()
          if (payload.length) child.stdin.write(payload.join('\n') + '\n')
          if (side !== 'output') child.stdin.end()
          const timeout = setTimeout(() => child.kill('SIGKILL'), 4000)
          try {
            const [code, signal] = await ended
            processHost = undefined
            return { code, signal, diagnostics }
          } finally {
            clearTimeout(timeout)
          }
        },
        async stop() {
          child.stdin.end()
          const [code] = await ended
          assert.equal(code, 0, diagnostics)
        },
      }
    }
    await restart()
    const request = (fields) => processHost.request(fields)
    const rpc = async (target, args = {}) => {
      const reply = await request({ method: 'rpc', target, args })
      if (!reply.ok) throw new Error(reply.error.message)
      return reply.value
    }
    const graph = async (name, nodes = [], settings = { runState: true }) => {
      await rpc('graph/create', { name })
      const previous = await rpc('graph/load', { name })
      const document = {
        nodes: [{ id: 'work', data: { prompt: '用铅笔写下今天的计划。' } }, ...nodes],
        edges: [],
        settings,
      }
      await rpc('graph/save', { name, baseHash: previous.hash, document })
    }
    const disconnect = (...args) => processHost.disconnect(...args)
    await run({ dir, root, other, context, events, request, rpc, graph, restart, disconnect })
  } finally {
    try {
      await processHost?.stop()
    } finally {
      rmSync(tmp, { recursive: true, force: true })
    }
  }
}

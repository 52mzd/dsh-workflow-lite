import { randomUUID } from 'node:crypto'
import { createInterface } from 'node:readline'
import { runtime } from './runtime.ts'
import { DELIVERY_TIMEOUT, DELIVERY_TIMEOUT_REASON } from './sessions.ts'

// Stdout belongs only to the line protocol. Never forward logs as RPC replies.
let outputClosed = false
const write = (message: Record<string, unknown>) => {
  if (outputClosed) return
  if (!process.stdout.writable) return closeOutput()
  const line = JSON.stringify(message) + '\n'
  try {
    process.stdout.write(line)
  } catch (error) {
    closeOutput(error)
  }
}
const pending = new Map<string, (error?: string) => void>()
let closing = false
const host = await runtime(process.env.WF_DATA_DIR ?? '', (event) => {
  if (closing) return Promise.reject(new Error('工作流服务已关闭'))
  const delivery = randomUUID()
  return new Promise<void>((resolve, reject) => {
    const finish = (error?: string) => {
      clearTimeout(timeout)
      pending.delete(delivery)
      if (error) reject(new Error(error))
      else resolve()
    }
    const timeout = setTimeout(() => finish(DELIVERY_TIMEOUT_REASON), DELIVERY_TIMEOUT)
    pending.set(delivery, finish)
    write({ ...event, delivery })
  })
})
const input = createInterface({ input: process.stdin, crlfDelay: Infinity })
// Either pipe can go away first. Stop accepting work and unblock the queue
// immediately, but leave the runtime alive until all accepted requests finish.
function disconnect() {
  if (closing) return
  closing = true
  input.close()
  for (const finish of pending.values()) finish('桌面端已断开')
}
function brokenPipe(error: unknown) {
  const code = (error as NodeJS.ErrnoException)?.code
  return code === 'EPIPE' || code === 'ECONNRESET' || code === 'EOF'
}
// Input EOF alone still permits final replies on the other pipe.
function closeOutput(error?: unknown) {
  outputClosed = true
  if (error && !brokenPipe(error)) {
    console.error(error)
    process.exitCode = 1
  }
  disconnect()
}
process.stdout.on('error', closeOutput)
process.stdout.once('close', () => closeOutput())
process.once('SIGTERM', disconnect)
let requests = Promise.resolve()
try {
  for await (const line of input) {
    try {
      const message = JSON.parse(line)
      const { id } = message
      // A receipt can unblock the request at the head of the queue. It never
      // replaces the active workspace/session snapshot or runs another RPC.
      if (message.method === 'delivery') {
        const finish = pending.get(message.delivery)
        finish?.(message.ok === true ? undefined : message.error || '桌面端拒绝了请求')
        write({ id, result: !!finish })
        continue
      }
      requests = requests.then(async () => {
        try {
          write({ id, result: await host.request(message) })
        } catch (error) {
          write({ id, error: error instanceof Error ? error.message : String(error) })
        }
      })
    } catch (error) {
      write({ id: null, error: error instanceof Error ? error.message : String(error) })
    }
  }
} catch (error) {
  if (!brokenPipe(error)) throw error
} finally {
  disconnect()
  await requests.finally(() => host.close())
}

import { createInterface } from 'node:readline'
import { runtime } from './runtime.ts'

// Stdout belongs only to the line protocol. Never forward logs as RPC replies.
const write = (message: Record<string, unknown>) => {
  process.stdout.write(JSON.stringify(message) + '\n')
}
const host = await runtime(process.env.WF_DATA_DIR ?? '', write)
const input = createInterface({ input: process.stdin, crlfDelay: Infinity })
process.once('SIGTERM', () => input.close())
try {
  for await (const line of input) {
    let id: unknown = null
    try {
      const message = JSON.parse(line)
      id = message.id
      write({ id, result: await host.request(message) })
    } catch (error) {
      write({ id, error: error instanceof Error ? error.message : String(error) })
    }
  }
} finally {
  await host.close()
}

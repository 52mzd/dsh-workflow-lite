// Test-only reference. Run the plugin sources directly under Node against
// the temporary directory created by upstream_test.go. No bundling or shims.
import { basename } from 'node:path'
import { readFileSync } from 'node:fs'
import { deriveDocument, resolveHistorySteps } from '../../../../src/sources/specrune/graph.ts'
import {
  parseWorkflowSteps, readCurrentStepAt, readTriggeredSteps,
} from '../../../../src/sources/specrune/steps.ts'

const input = JSON.parse(readFileSync(0, 'utf8'))
const task = {
  repoRoot: input.Root, taskDir: input.Dir, taskRef: input.Ref, title: input.Title,
  status: input.Status, phase: input.Phase, stale: false,
}
const query = {
  readSession: async () => ({
    session: { cwd: input.Root },
    events: input.Events.map(({ command, at }) => ({
      type: 'tool/call', time: at, data: { name: 'bash', arguments: { command } },
    })),
  }),
}
const defs = parseWorkflowSteps(input.Markdown)
const { steps } = await resolveHistorySteps({
  defs,
  phase: input.Phase,
  projection: { steps: input.Previous },
  fresh: await readTriggeredSteps(query, 'test', input.Dir, { defs }),
  taskDir: input.Dir,
})
const cursor = await readCurrentStepAt(query, 'test', input.Dir)
const { nodes, edges } = deriveDocument({ task, steps })
process.stdout.write(JSON.stringify({
  steps, cursor: cursor?.id, cursorAt: cursor?.at,
  nodes: nodes.map(({ id, position, data }) => ({
    id, ...position, label: data.label, description: data.description, prompt: data.prompt,
    file: data.items && basename(data.items[0].value),
  })),
  edges: edges.map(({ source, target, data }) => ({ from: source, to: target, when: data?.when })),
}))

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { zh, en } from '../../src/client/i18n.ts'
import { initialState, reduce } from '../../src/client/model/editor.ts'
import { legacyTasksStarterGraph, tasksStarterGraph } from '../../src/client/model/library.ts'
import { withoutWorkflowId } from '../../src/shared/model.ts'
import { fixture, test } from './fixture.mjs'

function sample(build, locale) {
  const doc = { nodes: [], edges: [], viewport: { x: 0, y: 0, zoom: 1 } }
  const template = build((key) => locale[key])
  return reduce({ ...initialState, phase: 'ready', doc }, { type: 'addGraph', ...template }).doc
}

async function save(rpc, name, document) {
  await rpc('graph/create', { name })
  const { hash } = await rpc('graph/load', { name })
  await rpc('graph/save', { name, document, baseHash: hash })
}

test('opening an untouched older task example uses the current cards and routing, including on launch', () =>
  fixture(async ({ dir, rpc, root, restart }) => {
    for (const [name, locale] of [
      ['旧示例', zh],
      ['old', en],
    ]) {
      await save(rpc, name, sample(legacyTasksStarterGraph, locale))
      const path = join(dir('data/workflows'), name + '.json')
      const before = readFileSync(path, 'utf8')
      const expected = sample(tasksStarterGraph, locale)
      const { hash, document } = await rpc('graph/load', { name })
      assert.equal(document.nodes.find((n) => n.id === 'task-design').data.view?.height, 200)
      assert.deepEqual(withoutWorkflowId(document), expected)
      const { instance } = await rpc('run/start', { workflow: name, cwd: root, session: name })
      await restart()
      const snapshot = (await rpc('run/load', { id: instance.id })).document
      assert.deepEqual(snapshot.edges, expected.edges)
      assert.equal(
        snapshot.nodes.find((n) => n.id === 'task-design').data.items[0].value,
        'design.md',
      )
      assert.equal(readFileSync(path, 'utf8'), before)
      document.nodes[0].data.label = '自行调整'
      await rpc('graph/save', { name, document, baseHash: hash })
      assert.equal((await rpc('graph/load', { name })).document.nodes[0].data.label, '自行调整')
    }
  }))

test('any edit to the old example prevents an implicit template upgrade', () =>
  fixture(async ({ rpc }) => {
    const variants = [
      (doc) => {
        doc.nodes[0].data.prompt += ' 改动'
      },
      (doc) => {
        doc.nodes.at(-1).data.items[0].value = 'mine.md'
      },
      (doc) => {
        doc.nodes[1].position.x += 1
      },
      (doc) => {
        doc.edges.pop()
      },
      (doc) => {
        doc.settings.outputRoot = 'output'
      },
    ]
    for (const [index, change] of variants.entries()) {
      const name = '自定义' + index
      const document = sample(legacyTasksStarterGraph, zh)
      change(document)
      await save(rpc, name, document)
      assert.deepEqual(withoutWorkflowId((await rpc('graph/load', { name })).document), document)
    }
  }))

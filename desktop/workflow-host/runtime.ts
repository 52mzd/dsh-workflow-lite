/** Assemble the same services as src/index.ts, replacing only Cordis ports. */
import { existsSync, realpathSync } from 'node:fs'
import { homedir } from 'node:os'
import { join } from 'node:path'
import { dispatch } from '../../src/host/rpc/dispatch.ts'
import {
  asRecord,
  fail,
  optionalString,
  requireString,
  type RpcDeps,
} from '../../src/host/rpc/shared.ts'
import { RunService } from '../../src/host/runs/service.ts'
import { createFileSource } from '../../src/host/sources/files.ts'
import { GraphRegistry } from '../../src/host/sources/registry.ts'
import { ensureDir } from '../../src/host/store/atomic.ts'
import { DATABASE_FILE, PluginDatabase } from '../../src/host/store/database.ts'
import { upgradeWorkflowIdentity } from '../../src/host/store/migrations/workflowIdentity.ts'
import { memoryMetaFile } from '../../src/host/store/paths.ts'
import { createRepository, reportProblems } from '../../src/host/store/repository.ts'
import { createFireClaims } from '../../src/host/triggers/claims.ts'
import {
  createTriggerGraphs,
  followWorkflows,
  wakeOnGraphWrites,
} from '../../src/host/triggers/graphs.ts'
import { OwnerLock } from '../../src/host/triggers/owner.ts'
import { TriggerService } from '../../src/host/triggers/service.ts'
import { pluginVersion } from '../../src/host/version.ts'
import { planIdOf } from '../../src/shared/compile.ts'
import { checkName } from '../../src/shared/naming.ts'
import type { WorkflowDocument } from '../../src/shared/types.ts'
import { validateDocument } from '../../src/shared/validate.ts'
import type { GraphListResponse, GraphLoadResponse } from '../../src/shared/wire/graph.ts'
import type {
  RunListResponse,
  RunLoadResponse,
  RunStartResponse,
} from '../../src/shared/wire/run.ts'
import {
  API_CHANNEL,
  endpointName,
  WORKFLOW_LITE_ENDPOINTS,
  type WorkflowLiteEndpoint,
} from '../../src/shared/wire.ts'
import { managedFollow } from './follow.ts'
import { launcherGraph } from './launcher.ts'
import { Plans } from './plans.ts'
import { DesktopFires, sessionPorts, type Emit } from './sessions.ts'
import { settings } from './settings.ts'
import { skillsFor } from './skills.ts'
import { bindArtifacts, latestArtifacts } from './taskArtifacts.ts'
import { taskDefinition } from './taskDefinition.ts'
import { withTaskExample } from './taskExample.ts'
import { Workspaces, type Context } from './workspaces.ts'

type Request = Context & { method: string; target?: unknown; args?: unknown }
function endpoint(target: unknown): WorkflowLiteEndpoint {
  const value =
    typeof target === 'string'
      ? target
      : asRecord(target).channel === API_CHANNEL
        ? asRecord(target).endpoint
        : null
  const key = WORKFLOW_LITE_ENDPOINTS.find((e) => value === e || value === endpointName(e))
  if (!key) throw new Error('未知工作流接口')
  return key
}

export async function runtime(home: string, emit: Emit) {
  const config = await settings(home)
  const { live } = config
  await ensureDir(live().dataDir)
  const folder = realpathSync(live().dataDir)
  const dataDir = () => folder
  const validate = (document: WorkflowDocument, workflow: string) =>
    reportProblems(
      validateDocument(document, {
        workflowName: workflow,
        maxNodes: live().maxNodes,
        hasMemory: (id) => existsSync(memoryMetaFile(folder, id)),
      }),
    )
  const roots = new Workspaces()
  const sessions = sessionPorts(roots, emit)
  const database = new PluginDatabase(() => join(folder, DATABASE_FILE))
  const workflows = withTaskExample(createRepository({ dataDir: folder, validate }), validate)
  const store = new DesktopFires(workflows, database)
  const warn = (message: string) => console.warn('[workflow-lite]', message)
  const stored = followWorkflows(workflows, store, warn)
  const layout = await stored.ensureLayout()
  if (!layout.ok) throw new Error(layout.error.message)
  await upgradeWorkflowIdentity(folder)
  const runs: RunService = new RunService({
    dataDir,
    validate,
    origins: createFireClaims(store),
    planFile: (record, document, answers) => plans.file(record, document, answers),
  })
  const graphs = new GraphRegistry()
  const triggers = new TriggerService({
    dataDir,
    store,
    runs,
    sessions: sessions.triggers,
    graphs: roots.scope(
      createTriggerGraphs(stored, (name) => graphs.graphOf(name)),
      folder,
    ),
    listen: () => ({ host: live().triggerHost, port: live().triggerPort }),
    defaultShell: () => live().triggerShell,
    outputLines: () => live().triggerOutputLines,
    lock: new OwnerLock({ database }),
    isFollow: (name) => graphs.isReadonly(name),
    warn,
  })
  const repository = wakeOnGraphWrites(stored, () => triggers.graphsChanged())
  graphs.register(createFileSource(() => repository, dataDir))
  const follow = managedFollow(
    roots,
    dataDir,
    async () => (await repository.list()).workflows.map((entry) => entry.name),
    sessions.follow,
    warn,
  )
  graphs.register(follow.source)
  const deps: RpcDeps = {
    repository,
    dataDir,
    runs,
    graphs,
    triggers,
    sessions: sessions.triggers,
    limits: () => ({ maxNodes: live().maxNodes, saveDebounceMs: live().saveDebounceMs }),
    executors: () => ({ available: false, preset: false, model: false }),
    config,
    skills: skillsFor(roots, live().installSkill),
    pack: { skillsRoot: join(homedir(), '.agents', 'skills'), plugin: pluginVersion(), validate },
  }
  const plans = new Plans(deps, roots, store)
  store.prepare = (detail) => sessions.prepare(detail, plans)
  let started = false

  // Registration allows background work in several projects. An interactive
  // request can only address instances in the workspace that issued it.
  function requireCurrent(
    root: string | undefined,
    owner: string | undefined,
  ): asserts root is string {
    if (!root || owner !== root) throw new Error('此记录属于其他工作区，请先切换到对应项目')
  }

  async function requireInstance(root: string | undefined, id: string, path?: string) {
    const source = graphs.instanceSourceOf(id)
    if (source) {
      requireCurrent(root, source.cwd)
      await follow.requireSource(id, path)
      return
    }
    const record = await plans.record(id)
    requireCurrent(root, record.cwd)
    return record.session
  }

  // A restored instance can still show a running step from its last session.
  // Only project the live badges and edges, never the log or other run details.
  function attachProgress(graph: GraphLoadResponse, id: string, workspace: string) {
    const live = graphs.instance(id)
    if (
      !live?.state ||
      live.summary.restored ||
      live.summary.cwd !== workspace ||
      !graph.sourceKey ||
      live.summary.sourceKey !== graph.sourceKey
    )
      return
    const taken = follow.observedEdges(live.summary.workflow, graph.document, live.state)
    graph.progress = {
      nodes: Object.fromEntries(
        Object.entries(live.state.nodes).map(([id, { status, round }]) => [
          id,
          { status, round: round ?? 0 },
        ]),
      ),
      taken: [...taken],
    }
  }

  async function start(input: Record<string, unknown>, root?: string) {
    const session = requireString(input, 'session')
    const existing = roots.target(session)
    const cwd = roots.runRoot(optionalString(input, 'cwd') ?? existing?.cwd ?? root)
    requireCurrent(root, cwd)
    if (existing && cwd !== existing.cwd) throw new Error('会话工作区不匹配')
    const task = await follow.linked(root, optionalString(input, 'linkedTask'))
    const scoped = {
      ...repository,
      async load(name: string) {
        const loaded = await repository.load(name)
        if (!loaded.document) return loaded
        const document = bindArtifacts(loaded.document, task)
        if (document === loaded.document) return loaded
        return { ...loaded, document, problems: validate(document, name) }
      },
    }
    const result = await dispatch({ ...deps, repository: scoped }, 'run/start', { ...input, cwd })
    if (!result.ok) return result
    const { instance } = result.value as RunStartResponse
    try {
      const plan = await plans.load(instance.id)
      return { ok: true as const, value: { instance, prompt: plan.prompt }, plan }
    } catch (error) {
      await runs.remove(instance.id, true)
      throw error
    }
  }

  async function rpc(key: WorkflowLiteEndpoint, input: Record<string, unknown>, root?: string) {
    if (
      input.session !== undefined &&
      (typeof input.session !== 'string' ||
        input.session.length > 512 ||
        /[\r\n\0]/u.test(input.session) ||
        Object.hasOwn(Object.prototype, input.session))
    )
      throw new Error('会话标识无效')
    if (key === 'run/start') {
      const reply = await start(input, root)
      return reply.ok ? { ok: true, value: reply.value } : reply
    }
    if (key === 'host/prepareSession' || key === 'run/save') {
      const session = optionalString(input, 'session')
      if (session) roots.target(session, root)
    }
    if (key === 'trigger/of-instance') await requireInstance(root, requireString(input, 'instance'))
    const named =
      key === 'graph/load' || key === 'graph/save' || key === 'plan/build'
        ? requireString(input, 'name')
        : key === 'run/latest' || key === 'follow/control'
          ? requireString(input, 'workflow')
          : undefined
    const task = named && follow.task(named)
    const definition = key === 'graph/load' && input.view === 'definition'
    if (definition && (!task || !task.identity || task.identity.key !== input.sourceKey))
      return fail('blocked', '任务来源已变更，请重新打开任务流')
    let sourceInstance: string | undefined
    if (named) {
      const expected = optionalString(input, 'sourceKey')
      if (expected !== undefined && (!task || task.identity?.key !== expected))
        return fail('blocked', '任务来源已变更，请重新打开任务流')
      if (task) {
        requireCurrent(root, task.workspace)
        if (definition && !task.steps.length)
          return fail('blocked', '未在项目的 .specrune/workflow.md 中找到步骤定义')
        if ((key === 'graph/load' && !definition) || key === 'run/latest')
          await follow.refreshArtifacts(task)
      }
      sourceInstance = graphs.instanceIdOf(named)
      if (sourceInstance) await requireInstance(root, sourceInstance)
    }
    if (key === 'trigger/try') {
      if (!roots.roots.size) throw new Error('请先选择工作区')
      for (const field of ['workflow', 'node']) {
        const issue = checkName(requireString(input, field))
        if (issue) throw new Error(issue.message)
      }
      roots.command(
        folder,
        requireString(input, 'workflow'),
        optionalString(input, 'workspace'),
        optionalString(input, 'cwd'),
      )
    } else if (input.cwd) {
      roots.require(requireString(input, 'cwd'))
    }
    const linked = () => follow.linked(root, optionalString(input, 'linkedTask'))
    if (key === 'run/latest') {
      if (task) return dispatch({ ...deps, runWorkspace: root ?? '' }, key, input)
      return latestArtifacts({ ...deps, runWorkspace: root ?? '' }, input, linked)
    }
    if (key === 'plan/build') {
      const result = await dispatch(deps, 'graph/load', { name: requireString(input, 'name') })
      if (!result.ok) return result
      const graph = result.value as GraphLoadResponse
      if (!graph.readonly) graph.document = bindArtifacts(graph.document, await linked())
      const invalid = graph.problems.filter((problem) => problem.level === 'save')
      if (invalid.length)
        return fail('blocked', invalid.map((problem) => problem.message).join('；'))
      return {
        ok: true as const,
        value: plans.preview(graph, root, optionalString(input, 'goal'), input.full === true),
      }
    }
    if (key === 'follow/control') {
      const workflow = requireString(input, 'workflow')
      if (!follow.owner(workflow)) return fail('blocked', '没有可控制的受管任务会话')
      if (!task || !task.identity || input.sourceKey !== task.identity.key)
        return fail('blocked', '任务来源已失效，请重新打开任务流')
      return dispatch({ ...deps, sessions: sessions.follow }, key, input)
    }
    if (key === 'run/bind') {
      const id = requireString(input, 'id')
      const next = requireString(input, 'session')
      const summary = await plans.record(id)
      requireCurrent(root, summary.cwd)
      const expected = optionalString(input, 'expectedSession')
      if (expected && summary.session !== expected) throw new Error('实例已转交其他会话')
      roots.target(next, summary.cwd)
      if (summary.session) roots.target(summary.session, summary.cwd)
      const result = await dispatch(deps, key, input)
      if (result.ok && summary.session) {
        sessions.bind(summary.session, next, root)
        const node = summary.origin?.trigger?.id
        if (node && summary.workflowId) store.bindSession(id, summary.workflowId, node, next)
      }
      return result
    }
    if (key.startsWith('run/') && input.id !== undefined) {
      const id = requireString(input, 'id')
      const owner = await requireInstance(root, id, optionalString(input, 'path'))
      if (key === 'run/load' && input.since === undefined) await follow.refreshInstance(id)
      if (key === 'run/save' && owner && input.notify !== false) roots.target(owner, root)
    }
    const result = await dispatch({ ...deps, runWorkspace: root ?? '' }, key, input)
    if (result.ok && key === 'run/load') {
      const view = result.value as RunLoadResponse
      // A live task can gain steps without changing instance ID. RunView
      // caches its graph by planId, which upstream leaves empty on derived runs.
      if ('summary' in view && view.summary.sourceKey && view.summary.planId === '') {
        view.summary.planId = planIdOf(view.document)
      }
    }
    if (result.ok && key === 'graph/load' && task) {
      const graph = result.value as GraphLoadResponse
      if (graph.readonly) {
        graph.sourceKey = task.identity?.key
        if (definition) {
          graph.document = taskDefinition(task)
          graph.view = 'definition'
          graph.warnings = []
        } else {
          if (task.steps.length) graph.view = 'progress'
          if (sourceInstance && !task.archived)
            attachProgress(graph, sourceInstance, task.workspace)
        }
      }
    }
    // Templates belong to the application. Task projections and run data
    // belong to the active project, even if other projects remain registered.
    if (result.ok && key === 'graph/list') {
      const list = result.value as GraphListResponse
      // The native task list and this scan may straddle a directory replacement.
      // Pair the opaque key with its own generation only on the desktop transport.
      list.workflows = list.workflows
        .filter((entry) => !entry.workspace || entry.workspace === root)
        .map((entry) => {
          const identity =
            entry.readonly && entry.sourceKey ? follow.task(entry.name)?.identity : undefined
          return identity && identity.key === entry.sourceKey
            ? { ...entry, sourceGeneration: identity.generation }
            : entry
        })
    }
    if (result.ok && key === 'run/list') {
      const list = result.value as RunListResponse
      list.instances = list.instances.filter((entry) => entry.cwd === root)
      if (!list.instances.some((entry) => entry.id === list.current)) delete list.current
    }
    return result
  }

  async function request(message: Request) {
    if (message.method === 'launcher') {
      const input = asRecord(message.args)
      const ref = requireString(input, 'ref')
      const generation = requireString(input, 'generation')
      if (input.ring !== true)
        return launcherGraph(message, folder, ref, generation, { diagram: input.diagram === true })
      try {
        return await launcherGraph(message, folder, ref, generation, {
          ring: { live: input.live === true },
        })
      } catch {
        // Native filesystem errors can contain private absolute paths.
        throw new Error('工作流来源已变更或不可用')
      }
    }
    const changed = roots.update(message)
    const root = message.root ? roots.require(message.root) : undefined
    if (!started) {
      triggers.start()
      started = true
    } else if (changed) triggers.graphsChanged()
    const args = asRecord(
      Array.isArray(message.args) ? (message.args[0] ?? {}) : (message.args ?? {}),
    )
    if (message.method !== 'rpc') {
      const session = optionalString(args, 'session')
      if (session) roots.target(session, root)
    }
    switch (message.method) {
      case 'rpc':
        try {
          const key = endpoint(message.target)
          const refresh =
            key === 'graph/list' ||
            key === 'graph/load' ||
            key === 'run/list' ||
            // A reopened task should reflect guide edits. Incremental
            // status polls still use the normal scan interval.
            (key === 'run/load' &&
              args.since === undefined &&
              typeof args.id === 'string' &&
              !!graphs.instanceSourceOf(args.id)) ||
            key === 'follow/control' ||
            !!args.sourceKey ||
            (!!args.linkedTask &&
              (key === 'plan/build' || key === 'run/start' || key === 'run/latest'))
          await follow.sync(changed, refresh ? root : undefined)
          return await rpc(key, args, root)
        } catch (error) {
          return fail('invalid_args', error instanceof Error ? error.message : String(error))
        }
      case 'launch': {
        const id = optionalString(args, 'instance')
        if (id) {
          const owner = await requireInstance(root, id)
          if (owner) roots.target(owner, root)
          if (args.resume === true) return plans.resume(id, requireString(args, 'session'))
          return plans.load(id)
        }
        await follow.sync(changed, root)
        const result = await start(args, root)
        if (!result.ok) throw new Error(result.error.message)
        return result.plan
      }
      case 'notice/ack': {
        const id = requireString(args, 'instance')
        await requireInstance(root, id)
        return plans.acknowledge(id, requireString(args, 'session'), requireString(args, 'receipt'))
      }
      case 'lifecycle': {
        const id = requireString(args, 'instance')
        const event = requireString(args, 'event')
        const reason = optionalString(args, 'reason')
        const fire = optionalString(args, 'fire')
        const session = optionalString(args, 'session')
        const record = await plans.owner(id, root, session)
        if (record.session) roots.target(record.session, root)
        // Only pre-acceptance failures carry a fire ID. Finish delivery
        // bookkeeping independently of the client's editable state file.
        if (fire && (event === 'failed' || event === 'cancelled')) {
          const receipt = store.rejected(record, fire, reason ?? '客户端没有接收触发指令')
          if (!receipt) return { ignored: true }
          if (receipt.stopped) triggers.graphsChanged()
        } else if (event === 'returned' || event === 'failed' || event === 'cancelled') {
          store.accepted(record)
        }
        return plans.lifecycle(record, event, session, reason)
      }
      case 'state': {
        const id = requireString(args, 'instance')
        const owner = await requireInstance(root, id)
        if (owner) roots.target(owner, root)
        const { summary } = await plans.view(id)
        if (!summary.statePath) return { tracked: false }
        const state = await runs.state(
          id,
          { id: summary.session, cwd: summary.cwd },
          asRecord(args.patch),
        )
        if (!state.ok) throw new Error(state.error.message)
        await plans.desktopHeader(await plans.view(id))
        return state.result
      }
      default:
        throw new Error('Unknown host method')
    }
  }
  return {
    request,
    async close() {
      if (started) await triggers.stop()
      database.close()
    },
  }
}

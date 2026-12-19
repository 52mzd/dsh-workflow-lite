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
import { checkName } from '../../src/shared/naming.ts'
import type { WorkflowDocument } from '../../src/shared/types.ts'
import { validateDocument } from '../../src/shared/validate.ts'
import type { RunStartResponse } from '../../src/shared/wire/run.ts'
import {
  API_CHANNEL,
  endpointName,
  WORKFLOW_LITE_ENDPOINTS,
  type WorkflowLiteEndpoint,
} from '../../src/shared/wire.ts'
import { managedFollow } from './follow.ts'
import { Plans } from './plans.ts'
import { DesktopFires, sessionPorts, type Emit } from './sessions.ts'
import { settings } from './settings.ts'
import { skillsFor } from './skills.ts'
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
  const workflows = createRepository({ dataDir: folder, validate })
  const store = new DesktopFires(workflows, database)
  const warn = (message: string) => console.warn('[workflow-lite]', message)
  const stored = followWorkflows(workflows, store, warn)
  const layout = await stored.ensureLayout()
  if (!layout.ok) throw new Error(layout.error.message)
  await upgradeWorkflowIdentity(folder)
  const runs = new RunService({ dataDir, validate, origins: createFireClaims(store) })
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
  const plans = new Plans(deps, roots)
  store.prepare = (detail) => sessions.prepare(detail, plans)
  let started = false

  async function start(input: Record<string, unknown>, root?: string) {
    const session = requireString(input, 'session')
    const existing = roots.sessions.get(session)
    const cwd = roots.runRoot(optionalString(input, 'cwd') ?? existing?.cwd ?? root)
    if (existing && cwd !== existing.cwd) throw new Error('会话工作区不匹配')
    const result = await dispatch(deps, 'run/start', { ...input, cwd })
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
    if (key === 'follow/control') {
      const workflow = requireString(input, 'workflow')
      if (!follow.owner(workflow)) return fail('blocked', '没有可控制的受管任务会话')
      return dispatch({ ...deps, sessions: sessions.follow }, key, input)
    }
    if (key === 'run/bind') {
      const id = requireString(input, 'id')
      const next = requireString(input, 'session')
      const summary = await plans.record(id)
      const peer = roots.sessions.get(next)
      if (peer && peer.cwd !== summary.cwd) throw new Error('会话工作区不匹配')
      const result = await dispatch(deps, key, input)
      if (result.ok && summary.session) {
        sessions.bind(summary.session, next)
        const node = summary.origin?.trigger?.id
        if (node && summary.workflowId) {
          store.runs.updateOne(summary.workflowId, node, (run) => {
            if (run.lastSession === summary.session) run.lastSession = next
          })
        }
      }
      return result
    }
    if (key.startsWith('run/') && input.id !== undefined) {
      const id = requireString(input, 'id')
      if (!graphs.instance(id)) await plans.record(id)
    }
    const result = await dispatch(deps, key, input)
    // An active client checks the plan ID on each step. Never auto-start a
    // billable client turn simply because the user saved an instance.
    if (key === 'run/save' && result.ok && input.graph) {
      const id = requireString(input, 'id')
      const [fire] = await store.ofInstance(id)
      const detail = fire ? await store.detail(fire.id) : undefined
      await plans.load(id, detail ?? undefined, true).catch((error) => warn(String(error)))
    }
    return result
  }

  async function request(message: Request) {
    const changed = roots.update(message)
    const root = message.root ? roots.require(message.root) : undefined
    if (!started) {
      triggers.start()
      started = true
    } else if (changed) triggers.graphsChanged()
    await follow.sync(changed).catch((error) => warn(String(error)))
    const args = asRecord(
      Array.isArray(message.args) ? (message.args[0] ?? {}) : (message.args ?? {}),
    )
    switch (message.method) {
      case 'rpc':
        try {
          return await rpc(endpoint(message.target), args, root)
        } catch (error) {
          return fail('invalid_args', error instanceof Error ? error.message : String(error))
        }
      case 'launch': {
        const id = optionalString(args, 'instance')
        if (id) return plans.load(id)
        const result = await start(args, root)
        if (!result.ok) throw new Error(result.error.message)
        return result.plan
      }
      case 'state': {
        const id = requireString(args, 'instance')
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

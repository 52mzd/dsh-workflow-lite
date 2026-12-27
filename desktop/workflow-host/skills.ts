import { readdir, readFile, stat } from 'node:fs/promises'
import { homedir } from 'node:os'
import { join } from 'node:path'
import { parse } from 'yaml'
import { registerAuthoringSkill } from '../../src/host/authoringSkill.ts'
import { registerBoardSkill } from '../../src/host/boardSkill.ts'
import type { SkillLister, SkillViewer } from '../../src/host/hostFs.ts'
import { registerRunStateSkill } from '../../src/host/runs/skill.ts'
import { registerTriggerSkill } from '../../src/host/triggerSkill.ts'
import { inside, type Workspaces } from './workspaces.ts'

type Skill = NonNullable<Awaited<ReturnType<SkillLister['get']>>>

function bundledSkills() {
  const bundled = new Map<string, Skill>()
  const registry = {
    skills: {
      register(skill: Omit<Skill, 'invocation'>) {
        bundled.set(skill.name, { ...skill, invocation: { modelInvocable: true } })
        return () => bundled.delete(skill.name)
      },
    },
  }
  for (const register of [
    registerAuthoringSkill,
    registerRunStateSkill,
    registerBoardSkill,
    registerTriggerSkill,
  ]) {
    register(registry as unknown as Parameters<typeof register>[0])
  }
  return bundled
}

async function localSkill(base: string, name: string, source: string): Promise<Skill | undefined> {
  const path = join(base, name, 'SKILL.md')
  try {
    if (!inside(base, path)) return
    const info = await stat(path)
    if (!info.isFile() || info.size > 2 * 1024 * 1024) return
    const file = await readFile(path, 'utf8')
    const front = /^---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/u.exec(file)
    const metadata = front ? parse(front[1], { maxAliasCount: 10, logLevel: 'silent' }) : {}
    return {
      name: typeof metadata?.name === 'string' && metadata.name ? metadata.name : name,
      description: typeof metadata?.description === 'string' ? metadata.description : '',
      whenToUse: typeof metadata?.when_to_use === 'string' ? metadata.when_to_use : undefined,
      source,
      path,
      metadata,
      invocation: { modelInvocable: metadata?.['disable-model-invocation'] !== true },
      content: file.slice(front?.[0].length ?? 0),
    }
  } catch {
    return
  }
}

export function skillsFor(workspaces: Workspaces, bundled: boolean): SkillViewer {
  const builtin = bundled ? bundledSkills() : new Map<string, Skill>()
  async function catalog(cwd?: string) {
    const skills = new Map(builtin)
    const places = [[homedir(), 'user']]
    if (cwd) places.push([workspaces.require(cwd), 'project'])
    for (const [base, scope] of places) {
      for (const client of ['agents', 'codex', 'dsh']) {
        const folder = join(base, '.' + client, 'skills')
        const names = await readdir(folder, { withFileTypes: true }).catch(() => [])
        if (!names.length || !inside(base, folder)) continue
        for (const file of names) {
          if (!file.isDirectory()) continue
          const skill = await localSkill(folder, file.name, scope + '-' + client)
          if (skill) skills.set(skill.name, skill)
        }
      }
    }
    return skills
  }
  return async () => ({
    skills: {
      list: async ({ cwd }) => [...(await catalog(cwd)).values()],
      get: async (name, { cwd }) => (await catalog(cwd)).get(name),
    },
  })
}

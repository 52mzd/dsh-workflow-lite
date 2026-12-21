import { request, type ResponseData } from '../../panel/bridge'

export interface ProjectInfo {
  dir: string
  isGit: boolean
  hasSpecrune: boolean
  hasTrellis: boolean
  platforms?: Record<string, boolean>
}

type ProjectReply = ResponseData &
  Partial<ProjectInfo> & {
    exitCode?: number
    versionAligned?: boolean
  }

type Operation = 'inspect' | 'create' | 'clone' | 'gitinit' | 'init' | 'import' | 'register'

// The plugin uses different success signals for Git, CLI and registry operations.
// Only accept a concrete destination returned by the host, never infer it from a URL.
export async function projectRequest(
  active: string,
  action: Operation,
  params: Record<string, string>,
): Promise<ProjectReply> {
  const reply: ProjectReply = await request(
    active,
    '/specrune/project/' + action + '?' + new URLSearchParams(params),
    action === 'inspect' ? 'GET' : 'POST',
  )
  if (!reply || reply.error || reply.ok === false || (reply.exitCode && !reply.ok)) {
    throw Error(reply?.error || reply?.err || reply?.out || '操作未完成，请检查项目目录。')
  }
  if (action === 'register' && (!reply.ok || reply.dir !== params.dir)) {
    throw Error('未能确认项目位置，请从本地重新选择文件夹。')
  }
  if ((action === 'import' || action === 'gitinit') && reply.exitCode !== 0) {
    throw Error('没有收到命令的执行结果，请重新检查项目。')
  }
  if (action === 'init' && !reply.ok) throw Error(reply.err || '初始化未完成。')
  return reply
}

export async function inspectProject(active: string, dir: string): Promise<ProjectInfo> {
  const r = await projectRequest(active, 'inspect', { dir })
  if (
    !r.dir ||
    typeof r.hasSpecrune !== 'boolean' ||
    typeof r.isGit !== 'boolean' ||
    typeof r.hasTrellis !== 'boolean'
  )
    throw Error('无法确认项目状态，请重新选择文件夹。')
  return {
    dir: r.dir,
    isGit: r.isGit,
    hasSpecrune: r.hasSpecrune,
    hasTrellis: r.hasTrellis,
    platforms: r.platforms,
  }
}

export async function createProject(
  active: string,
  source: 'create' | 'clone',
  parent: string,
  name: string,
  remote: string,
) {
  const url = remote.trim()
  const params = { parent, name: name.trim() }
  const result =
    source === 'clone'
      ? await projectRequest(active, 'clone', { parent, url })
      : await projectRequest(active, 'create', url ? { ...params, origin: url } : params)
  if (!result.ok || !result.dir) throw Error('未能确认项目位置，请从本地重新选择文件夹。')
  return result.dir
}

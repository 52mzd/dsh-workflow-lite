/** 在不挂载宿主的渲染测试中提供执行位置。 */
import { vi } from 'vitest'
import { createHostAccess } from '../../src/client/app/host.ts'
import { placeSession, type ViewPlace } from '../../src/client/app/viewPlace.ts'
import type { Where } from '../../src/client/ui/shell/workflowView/useWhere.ts'

export function launchWhere(place: ViewPlace): Where {
  const session = placeSession(place)
  const choosable = place.kind === 'page'
  return {
    place,
    session,
    sessionRows: [],
    workspace: { cwd: undefined, choosable, unchosen: choosable, choices: [], choose: vi.fn() },
    host: createHostAccess({ call: vi.fn() }, { session }),
  }
}

export const isNative = () => false

export const recent = [
  '/codes/Workflow Lite',
  '/lab/Project 10',
  '/codes/Project 2',
  '/lab/插画工作室',
  '/codes/文档站',
  '/lab/文档站',
  ...Array.from({ length: 28 }, (_, i) => '/clients/Studio ' + (i + 1)),
]

export async function invoke(cmd, args) {
  if (cmd === 'project_times') {
    const { field } = args
    window.timeRequests.push(field)
    if (window.delayTimes) {
      window.delayTimes = false
      await new Promise((resolve) => (window.releaseTimes = resolve))
    }
    return Object.fromEntries(
      recent.map((path, i) => {
        const created = i === 4 ? undefined : new Date(2026, 10, 1 + i, 9, 30).getTime()
        const modified = i === 5 ? undefined : new Date(2026, 11, 20, 16, 55 - i).getTime()
        const times = {
          created,
          modified: i === window.edited ? new Date(2026, 11, 21, 10).getTime() : modified,
        }
        return [path, { [field]: times[field] }]
      }),
    )
  }
  if (cmd === 'cancel_project_times') {
    window.cancellations++
    return
  }
  if (cmd === 'project_folders')
    return [
      {
        root: '/codes',
        projects: recent.filter((p) => p.startsWith('/codes/')),
        skipped: 0,
      },
    ]
  if (cmd === 'panel_request')
    return { dir: args.active, hasSpecrune: true, isGit: true, hasTrellis: false }
  if (cmd === 'studio_project_tasks') return []
  throw Error(cmd)
}

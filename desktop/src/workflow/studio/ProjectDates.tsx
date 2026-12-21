import { memo, useEffect, useState } from 'react'
import { invoke } from '../../shell'
import type { Project } from '../../projects/catalog'
import { validTimestamp, type ProjectTimes } from '../../projects/order'
import css from './Library.module.css'

// Request once per catalog revision, not on every search, reorder or workspace preview.
// The host chooses the paths. A slow or offline volume must not block the directory UI.
export function useProjectTimes(catalog?: Project[]) {
  const [times, setTimes] = useState<ProjectTimes>({})
  useEffect(() => {
    if (!catalog?.length) return
    let disposed = false
    invoke<ProjectTimes>('project_times')
      .then((result) => {
        if (!disposed) setTimes(result ?? {})
      })
      .catch(() => {
        if (!disposed) setTimes({})
      })
    return () => {
      disposed = true
    }
  }, [catalog])
  return times
}

const localDate = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
})

function stamp(value?: number) {
  if (!validTimestamp(value)) return '—'
  return <time dateTime={new Date(value).toISOString()}>{localDate.format(value)}</time>
}

export const ProjectDates = memo(function ProjectDates({
  times,
}: {
  times?: ProjectTimes[string]
}) {
  return (
    <span className={css.projectDates}>
      <span title="项目根目录的创建时间">创建 {stamp(times?.created)}</span>
      <span title="项目根目录的修改时间">修改 {stamp(times?.modified)}</span>
    </span>
  )
})
